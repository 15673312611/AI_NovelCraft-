package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// RewriteTracePlainBatch keeps successful batches, but regenerates invalid
// batches one original paragraph per request. Ambiguous prose is never mapped
// to source IDs by guessing where the model merged or omitted paragraphs.
// Fallback requests run sequentially inside the existing bounded batch worker.
func RewriteTracePlainBatch(ctx context.Context, source []TraceParagraph, generate func(context.Context, []TraceParagraph, string) (string, error)) ([]TraceParagraph, error) {
	if len(source) == 0 {
		return nil, fmt.Errorf("待改写段落不能为空")
	}
	hint := ""
	for attempt := 0; attempt < 2; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		raw, err := generate(ctx, append([]TraceParagraph(nil), source...), hint)
		var rejected *AIOutputValidationError
		if err != nil && !errors.As(err, &rejected) {
			return nil, err
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		rows, parseErr := ParseTracePlainBatch(raw, source)
		if parseErr == nil {
			return rows, nil
		}
		if len(source) > 1 {
			// Retry from the immutable originals, not the malformed batch output.
			result := make([]TraceParagraph, 0, len(source))
			for _, original := range source {
				revised, err := RewriteTracePlainBatch(ctx, []TraceParagraph{original}, generate)
				if err != nil {
					return nil, err
				}
				result = append(result, revised...)
			}
			return result, nil
		}
		if attempt == 1 {
			return nil, fmt.Errorf("第 %d 段单独改写失败: %w", source[0].ID, parseErr)
		}
		hint = "\n【上次正文未通过校验】\n" + parseErr.Error() + "\n本次只有一个原自然段，请只返回这一段完整改写正文，不换行、不加编号、字段或解释。"
	}
	return nil, fmt.Errorf("改写未完成")
}

// The model returns prose only. Request ownership and paragraph IDs remain
// on the server; paragraph order, rather than model-supplied metadata, maps it.
func ParseTracePlainBatch(raw string, source []TraceParagraph) ([]TraceParagraph, error) {
	raw = strings.TrimSpace(strings.TrimPrefix(raw, "\uFEFF"))
	if len(source) == 0 || raw == "" {
		return nil, fmt.Errorf("模型未返回改写正文")
	}
	if strings.HasPrefix(raw, strings.Repeat(string(rune(96)), 3)) || strings.ContainsRune(raw, 0) {
		return nil, fmt.Errorf("请只返回正文，不加代码块或控制字符")
	}
	// Reject the previous wire formats instead of displaying them as prose.
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if (strings.HasPrefix(line, "{") || strings.HasPrefix(line, "[")) && json.Valid([]byte(line)) {
			return nil, fmt.Errorf("请直接返回正文，不要返回结构化字段")
		}
	}
	paragraphs := SplitTraceParagraphs(raw)
	if len(paragraphs) != len(source) {
		return nil, fmt.Errorf("本批原文有 %d 个自然段，改写返回 %d 个，请保留段落边界", len(source), len(paragraphs))
	}
	for i := range paragraphs {
		paragraphs[i].ID = source[i].ID
	}
	return paragraphs, nil
}

// NormalizeTracePunctuation converts semicolons and internal periods (not at
// paragraph end or before a closing quote) into commas to break AI sentence-boundary rhythm.
func NormalizeTracePunctuation(text string) string {
	s := strings.ReplaceAll(text, "；", "，")
	runes := []rune(s)
	for i := 0; i < len(runes); i++ {
		if runes[i] != '。' {
			continue
		}
		if i == len(runes)-1 {
			continue
		}
		next := runes[i+1]
		if next == '\n' || next == '\r' || next == '”' || next == '"' || next == '」' {
			continue
		}
		runes[i] = '，'
	}
	return string(runes)
}

// ParseTraceJSONLBatch parses JSON Lines {"id":number,"text":"..."} returned by Stage 1,
// tolerating optional markdown code fences, and maps each ID back to source.
func ParseTraceJSONLBatch(raw string, source []TraceParagraph) ([]TraceParagraph, error) {
	raw = strings.TrimSpace(strings.TrimPrefix(raw, "\uFEFF"))
	if len(source) == 0 || raw == "" {
		return nil, fmt.Errorf("模型未返回改写正文")
	}
	parsed := make(map[int]string, len(source))
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "```") || line == "[" || line == "]" {
			continue
		}
		line = strings.TrimSuffix(line, ",")
		start := strings.IndexByte(line, '{')
		end := strings.LastIndexByte(line, '}')
		if start < 0 || end <= start {
			continue
		}
		var row TraceParagraph
		if err := json.Unmarshal([]byte(line[start:end+1]), &row); err != nil {
			continue
		}
		if row.ID > 0 && traceSingleLine(row.Text) {
			parsed[row.ID] = strings.TrimSpace(row.Text)
		}
	}
	if len(parsed) == 0 {
		return nil, fmt.Errorf("未解析到有效的 JSON Lines 段落")
	}
	out := make([]TraceParagraph, 0, len(source))
	var missing []int
	for _, src := range source {
		txt, ok := parsed[src.ID]
		if !ok || txt == "" {
			missing = append(missing, src.ID)
			continue
		}
		out = append(out, TraceParagraph{ID: src.ID, Text: NormalizeTracePunctuation(txt)})
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("缺少段落编号: %v", missing)
	}
	return out, nil
}

// RewriteTraceJSONLBatch runs Stage 1 in JSON Lines batches and falls back only
// for missing/invalid lines rather than discarding valid lines.
func RewriteTraceJSONLBatch(ctx context.Context, source []TraceParagraph, generate func(context.Context, []TraceParagraph, string) (string, error)) ([]TraceParagraph, error) {
	if len(source) == 0 {
		return nil, fmt.Errorf("待改写段落不能为空")
	}
	hint := ""
	for attempt := 0; attempt < 2; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		raw, err := generate(ctx, append([]TraceParagraph(nil), source...), hint)
		var rejected *AIOutputValidationError
		if err != nil && !errors.As(err, &rejected) {
			return nil, err
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		rows, parseErr := ParseTraceJSONLBatch(raw, source)
		if parseErr == nil {
			return rows, nil
		}
		if len(source) > 1 {
			result := make([]TraceParagraph, 0, len(source))
			for _, original := range source {
				revised, err := RewriteTraceJSONLBatch(ctx, []TraceParagraph{original}, generate)
				if err != nil {
					return nil, err
				}
				result = append(result, revised...)
			}
			return result, nil
		}
		if attempt == 1 {
			return nil, fmt.Errorf("第 %d 段单独改写失败: %w", source[0].ID, parseErr)
		}
		hint = "\n【上次输出未通过校验】\n" + parseErr.Error() + "\n请严格输出单行 JSON：{\"id\":" + fmt.Sprintf("%d", source[0].ID) + ",\"text\":\"改写后正文\"}，不要代码块或解释。"
	}
	return nil, fmt.Errorf("改写未完成")
}
