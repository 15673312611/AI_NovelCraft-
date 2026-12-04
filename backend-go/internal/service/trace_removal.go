package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"
)

type TraceParagraph struct {
	ID   int    `json:"id"`
	Text string `json:"text"`
}

type TracePatch struct {
	ID     int    `json:"id"`
	Before string `json:"before"`
	After  string `json:"after"`
}

// Only the coordinator emits events. Worker goroutines never touch an HTTP writer.
type TraceEvent struct {
	Type       string
	Phase      string
	Done       int
	Total      int
	Paragraphs []TraceParagraph
	Changes    []TracePatch
}

type TraceRewriteFunc func(context.Context, TraceParagraph, string, string) (string, error)
type TraceReviewFunc func(context.Context, []TraceParagraph, []TraceParagraph) (string, error)
type TraceBatchRewriteFunc func(context.Context, []TraceParagraph) ([]TraceParagraph, error)

func SplitTraceParagraphs(content string) []TraceParagraph {
	normalized := strings.ReplaceAll(strings.ReplaceAll(content, "\r\n", "\n"), "\r", "\n")
	var rows []TraceParagraph
	for _, line := range strings.Split(normalized, "\n") {
		if text := strings.TrimSpace(line); text != "" {
			rows = append(rows, TraceParagraph{ID: len(rows) + 1, Text: text})
		}
	}
	return rows
}

func traceSingleLine(text string) bool {
	return strings.TrimSpace(text) != "" && !strings.ContainsAny(text, "\r\n\x00")
}

// Accept a single Markdown code fence, but never arbitrary prefixes, truncated
// JSON, extra objects or prose. Malformed model output must not become a draft.
func decodeTraceJSON(raw string, out any) error {
	raw = strings.TrimSpace(strings.TrimPrefix(raw, "\uFEFF"))
	if strings.HasPrefix(raw, "```") {
		end := strings.Index(raw, "\n")
		if end < 0 || !strings.HasSuffix(raw, "```") {
			return fmt.Errorf("模型返回的 JSON 代码块不完整")
		}
		raw = strings.TrimSpace(raw[end+1 : len(raw)-3])
	}
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(out); err != nil {
		return fmt.Errorf("模型返回格式错误: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return fmt.Errorf("模型返回了多余内容")
	}
	return nil
}

func ParseTraceRewrite(raw string, expectedID int) (TraceParagraph, error) {
	var row TraceParagraph
	if err := decodeTraceJSON(raw, &row); err != nil {
		return row, err
	}
	if row.ID != expectedID || !traceSingleLine(row.Text) {
		return row, fmt.Errorf("第 %d 段返回的编号或正文无效", expectedID)
	}
	row.Text = strings.TrimSpace(row.Text)
	return row, nil
}

// Validate the entire batch before making any changes. An invalid patch never
// partially applies, deletes a paragraph or matches against an outdated draft.
func ApplyTraceReview(raw string, draft []TraceParagraph) ([]TraceParagraph, []TracePatch, error) {
	var response struct {
		Patches *[]TracePatch `json:"patches"`
	}
	if err := decodeTraceJSON(raw, &response); err != nil {
		return nil, nil, err
	}
	if response.Patches == nil {
		return nil, nil, fmt.Errorf("校对结果缺少 patches 数组")
	}
	seen := make(map[int]bool)
	for _, patch := range *response.Patches {
		if patch.ID < 1 || patch.ID > len(draft) || seen[patch.ID] {
			return nil, nil, fmt.Errorf("校对补丁的段落编号无效或重复: %d", patch.ID)
		}
		seen[patch.ID] = true
		current := draft[patch.ID-1]
		if current.ID != patch.ID || current.Text != patch.Before {
			return nil, nil, fmt.Errorf("第 %d 段校对补丁与当前初稿不一致", patch.ID)
		}
		if !traceSingleLine(patch.After) {
			return nil, nil, fmt.Errorf("第 %d 段校对补丁不能删除或拆分段落", patch.ID)
		}
	}
	result := append([]TraceParagraph(nil), draft...)
	var changes []TracePatch
	for _, patch := range *response.Patches {
		patch.After = strings.TrimSpace(patch.After)
		result[patch.ID-1].Text = patch.After
		if patch.Before != patch.After {
			changes = append(changes, patch)
		}
	}
	return result, changes, nil
}

func RunStrongTraceRemoval(ctx context.Context, source []TraceParagraph, concurrency int, rewrite TraceRewriteFunc, review TraceReviewFunc, emit func(TraceEvent) error) ([]TraceParagraph, error) {
	return RunStrongTraceRemovalBatches(ctx, source, concurrency, 1, func(ctx context.Context, batch []TraceParagraph) ([]TraceParagraph, error) {
		row := batch[0]
		previous, next := "", ""
		if row.ID > 1 {
			previous = traceContextTail(source[row.ID-2].Text, 600)
		}
		if row.ID < len(source) {
			next = traceContextHead(source[row.ID].Text, 600)
		}
		raw, err := rewrite(ctx, row, previous, next)
		if err != nil {
			return nil, err
		}
		revised, err := ParseTraceRewrite(raw, row.ID)
		if err != nil {
			return nil, err
		}
		return []TraceParagraph{revised}, nil
	}, review, emit)
}

// Each batch is an independent request with global IDs; no neighboring batch
// or generated context is injected. The coordinator publishes contiguous rows
// only, then runs review once after all batches have completed successfully.
func RunStrongTraceRemovalBatches(ctx context.Context, source []TraceParagraph, concurrency, batchSize int, rewrite TraceBatchRewriteFunc, review TraceReviewFunc, emit func(TraceEvent) error) ([]TraceParagraph, error) {
	if len(source) == 0 {
		return nil, fmt.Errorf("待消痕文本不能为空")
	}
	for i, row := range source {
		if row.ID != i+1 || !traceSingleLine(row.Text) {
			return nil, fmt.Errorf("原文段落编号或内容无效")
		}
	}
	if concurrency < 1 {
		concurrency = 1
	}
	if concurrency > 16 {
		concurrency = 16
	}
	if batchSize < 1 {
		batchSize = 12
	}
	batchCount := (len(source) + batchSize - 1) / batchSize
	if concurrency > batchCount {
		concurrency = batchCount
	}
	ctx, cancel := context.WithCancel(ctx)
	var workers sync.WaitGroup
	defer func() { cancel(); workers.Wait() }()
	if err := emit(TraceEvent{Type: "progress", Phase: "rewrite", Total: len(source)}); err != nil {
		return nil, err
	}
	type completion struct {
		row  TraceParagraph
		rows []TraceParagraph
		err  error
	}
	jobs := make(chan int, batchCount)
	results := make(chan completion, concurrency)
	for i := 0; i < batchCount; i++ {
		jobs <- i
	}
	close(jobs)
	for i := 0; i < concurrency; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for index := range jobs {
				if ctx.Err() != nil {
					return
				}
				start, end := index*batchSize, (index+1)*batchSize
				if end > len(source) {
					end = len(source)
				}
				batch := append([]TraceParagraph(nil), source[start:end]...)
				rows, err := rewrite(ctx, batch)
				if err == nil {
					if len(rows) != len(batch) {
						err = fmt.Errorf("批次返回行数不完整")
					} else {
						for i, row := range rows {
							if row.ID != source[start+i].ID || !traceSingleLine(row.Text) {
								err = fmt.Errorf("批次返回的行号或正文无效")
								break
							}
						}
					}
				}
				if err != nil {
					err = fmt.Errorf("第 %d—%d 行改写失败: %w", source[start].ID, source[end-1].ID, err)
				}
				select {
				case results <- completion{rows: rows, err: err}:
				case <-ctx.Done():
					return
				}
				if err != nil {
					return
				}
			}
		}()
	}
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	draft := make([]TraceParagraph, len(source))
	done, sent := 0, 0
	for done < len(source) {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-ticker.C:
			if err := emit(TraceEvent{Type: "progress", Phase: "rewrite", Done: done, Total: len(source)}); err != nil {
				return nil, err
			}
		case item := <-results:
			if item.err != nil {
				return nil, item.err
			}
			for _, row := range item.rows {
				draft[row.ID-1] = row
				done++
			}
			if err := emit(TraceEvent{Type: "progress", Phase: "rewrite", Done: done, Total: len(source)}); err != nil {
				return nil, err
			}
			start := sent
			for sent < len(draft) && draft[sent].ID != 0 {
				sent++
			}
			if sent > start {
				if err := emit(TraceEvent{Type: "paragraphs", Phase: "rewrite", Paragraphs: append([]TraceParagraph(nil), draft[start:sent]...)}); err != nil {
					return nil, err
				}
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := emit(TraceEvent{Type: "progress", Phase: "review", Total: len(source)}); err != nil {
		return nil, err
	}
	reviewResult := make(chan completion, 1)
	workers.Add(1)
	go func() {
		defer workers.Done()
		raw, err := review(ctx, append([]TraceParagraph(nil), source...), append([]TraceParagraph(nil), draft...))
		reviewResult <- completion{row: TraceParagraph{Text: raw}, err: err}
	}()
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-ticker.C:
			if err := emit(TraceEvent{Type: "progress", Phase: "review", Total: len(source)}); err != nil {
				return nil, err
			}
		case item := <-reviewResult:
			if item.err != nil {
				return nil, fmt.Errorf("全文校对失败，当前显示的是未完成校对的初稿: %w", item.err)
			}
			final, changes, err := ApplyTraceReview(item.row.Text, draft)
			if err != nil {
				return nil, fmt.Errorf("全文校对补丁无效，初稿已保留: %w", err)
			}
			if err := emit(TraceEvent{Type: "snapshot", Phase: "review", Done: len(source), Total: len(source), Paragraphs: final, Changes: changes}); err != nil {
				return nil, err
			}
			return final, nil
		}
	}
}

func traceContextHead(text string, limit int) string {
	runes := []rune(text)
	if len(runes) > limit {
		return string(runes[:limit])
	}
	return text
}
func traceContextTail(text string, limit int) string {
	runes := []rune(text)
	if len(runes) > limit {
		return string(runes[len(runes)-limit:])
	}
	return text
}
