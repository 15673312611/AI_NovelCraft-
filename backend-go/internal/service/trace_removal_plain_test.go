package service

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestTracePlainBatchRecoversTwelveToTen(t *testing.T) {
	var source []TraceParagraph
	for id := 37; id <= 48; id++ {
		source = append(source, TraceParagraph{ID: id, Text: fmt.Sprintf("原文%d。", id)})
	}
	before := append([]TraceParagraph(nil), source...)
	calls := 0
	rows, err := RewriteTracePlainBatch(context.Background(), source, func(_ context.Context, input []TraceParagraph, hint string) (string, error) {
		calls++
		if calls == 1 {
			if !reflect.DeepEqual(input, source) || hint != "" {
				t.Fatal(input, hint)
			}
			return strings.Repeat("合并或遗漏后的正文。\n\n", 10), nil
		}
		if len(input) != 1 || input[0] != source[calls-2] || hint != "" {
			t.Fatal("fallback must use one untouched original", input, hint)
		}
		return "改写" + input[0].Text, nil
	})
	if err != nil || calls != 13 || len(rows) != 12 {
		t.Fatal(rows, calls, err)
	}
	for i, row := range rows {
		if row.ID != source[i].ID || row.Text != "改写"+source[i].Text {
			t.Fatal("wrong paragraph mapping", rows)
		}
	}
	if !reflect.DeepEqual(source, before) {
		t.Fatal("source mutated")
	}
}

func TestTracePlainBatchFallbackLimits(t *testing.T) {
	source := []TraceParagraph{{1, "第一段。"}, {2, "第二段。"}}
	t.Run("valid batch makes one request", func(t *testing.T) {
		calls := 0
		rows, err := RewriteTracePlainBatch(context.Background(), source, func(context.Context, []TraceParagraph, string) (string, error) {
			calls++
			return "改写一。\n\n改写二。", nil
		})
		if err != nil || calls != 1 || len(rows) != 2 {
			t.Fatal(rows, calls, err)
		}
	})
	t.Run("single paragraph format retry", func(t *testing.T) {
		calls := 0
		rows, err := RewriteTracePlainBatch(context.Background(), source[:1], func(_ context.Context, input []TraceParagraph, hint string) (string, error) {
			calls++
			if len(input) != 1 || input[0] != source[0] {
				t.Fatal(input)
			}
			if calls == 1 {
				return "多出一段。\n正文。", nil
			}
			if hint == "" {
				t.Fatal("missing retry instruction")
			}
			return "改写一。", nil
		})
		if err != nil || calls != 2 || len(rows) != 1 {
			t.Fatal(rows, calls, err)
		}
	})
	t.Run("invalid fallback stops without partial result", func(t *testing.T) {
		calls := 0
		rows, err := RewriteTracePlainBatch(context.Background(), source, func(context.Context, []TraceParagraph, string) (string, error) {
			calls++
			return "", nil
		})
		if err == nil || rows != nil || calls != 3 || !strings.Contains(err.Error(), "第 1 段单独改写失败") {
			t.Fatal(rows, calls, err)
		}
	})
	t.Run("provider error does not fan out", func(t *testing.T) {
		calls := 0
		providerErr := errors.New("provider failed")
		rows, err := RewriteTracePlainBatch(context.Background(), source, func(context.Context, []TraceParagraph, string) (string, error) {
			calls++
			return "", providerErr
		})
		if !errors.Is(err, providerErr) || rows != nil || calls != 1 {
			t.Fatal(rows, calls, err)
		}
	})
	t.Run("cancel before fallback", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		calls := 0
		rows, err := RewriteTracePlainBatch(ctx, source, func(context.Context, []TraceParagraph, string) (string, error) {
			calls++
			cancel()
			return "仅剩一段。", nil
		})
		if !errors.Is(err, context.Canceled) || rows != nil || calls != 1 {
			t.Fatal(rows, calls, err)
		}
	})
}

func TestTracePlainBatchMapping(t *testing.T) {
	source := []TraceParagraph{{13, "听烛关门。"}, {14, "咚——"}}
	rows, err := ParseTracePlainBatch("\uFEFF    听烛把门关上了。\r\n\r\n　　咚——\r\n", source)
	if err != nil || len(rows) != 2 || rows[0].ID != 13 || rows[0].Text != "听烛把门关上了。" || rows[1] != source[1] {
		t.Fatal(rows, err)
	}
	if source[0].Text != "听烛关门。" {
		t.Fatal("source mutated")
	}
	for _, raw := range []string{"", "　", "只有一段。", "第一段。\n第二段。\n额外段。", "{\"id\":13,\"text\":\"正文\"}\n咚——", "{\"i\":13,\"src\":\"原文\",\"out\":\"正文\"}\n咚——", strings.Repeat(string(rune(96)), 3) + "text\n正文\n" + strings.Repeat(string(rune(96)), 3), "正文\x00\n咚——"} {
		if _, err := ParseTracePlainBatch(raw, source); err == nil {
			t.Errorf("invalid prose accepted: %q", raw)
		}
	}
	if _, err := ParseTracePlainBatch("正文", nil); err == nil {
		t.Fatal("missing source accepted")
	}
}

func TestStrongTracePlainBatchesAndReview(t *testing.T) {
	source := SplitTraceParagraphs("一。\n二。\n三。")
	var emitted []TraceParagraph
	calls := 0
	final, err := RunStrongTraceRemovalBatches(context.Background(), source, 1, 2, func(_ context.Context, batch []TraceParagraph) ([]TraceParagraph, error) {
		calls++
		text := make([]string, len(batch))
		for i, row := range batch {
			text[i] = "改写" + row.Text
		}
		return ParseTracePlainBatch(strings.Join(text, "\n\n"), batch)
	}, func(_ context.Context, original, draft []TraceParagraph) (string, error) {
		if len(draft) != 3 || len(emitted) != 3 || original[2].Text != "三。" {
			return "", fmt.Errorf("review before complete")
		}
		return TraceClaudeReviewPatches(traceTestJSON(map[string]any{"i": 2, "out": "精修二。"}), draft)
	}, func(event TraceEvent) error {
		if event.Type == "paragraphs" {
			emitted = append(emitted, event.Paragraphs...)
		}
		return nil
	})
	if err != nil || calls != 2 || len(final) != 3 || final[1].Text != "精修二。" || final[2].Text != "改写三。" {
		t.Fatal(final, calls, err)
	}
	for i, row := range emitted {
		if row.ID != i+1 {
			t.Fatal("wrong assembly order", emitted)
		}
	}
}

func TestTracePlainPromptUpgrade(t *testing.T) {
	for _, old := range []string{previousTraceRemovalPlainPrompt, strings.ReplaceAll(normalizeTracePrompt(previousTraceRemovalPlainPrompt), "\n", "\r\n")} {
		if CurrentTraceRemovalPrompt("editing.trace_removal.strong.v1", old) != DefaultTraceRemovalStrongPrompt() {
			t.Fatal("v4 plain prompt not upgraded")
		}
		custom := old + "\n管理员新增规则"
		if CurrentTraceRemovalPrompt("editing.trace_removal.strong.v1", custom) != custom {
			t.Fatal("custom v4 prompt overwritten")
		}
	}
	current := CurrentTraceRemovalPrompt("editing.trace_removal.strong.v1", previousTraceRemovalClaudeJSONPrompt)
	if current != DefaultTraceRemovalStrongPrompt() {
		t.Fatal("previous JSON prompt not upgraded")
	}
	for _, field := range []string{"JSON", "kind", "keep", "\"out\"", "\"src\""} {
		if strings.Contains(current, field) {
			t.Fatalf("metadata remains in prompt: %s", field)
		}
	}
	if !strings.Contains(current, "把小说转述成普通白话") || !strings.Contains(current, "直接返回改写后的完整正文") {
		t.Fatal("editing rules or prose output missing")
	}
	custom := previousTraceRemovalClaudeJSONPrompt + "\n定制内容"
	if CurrentTraceRemovalPrompt("editing.trace_removal.strong.v1", custom) != custom {
		t.Fatal("custom template overwritten")
	}
}
