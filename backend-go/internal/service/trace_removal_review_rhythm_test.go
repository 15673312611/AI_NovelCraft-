package service

import (
	"reflect"
	"strings"
	"testing"
)

func TestTraceRhythmReviewSparseParagraphs(t *testing.T) {
	draft := []TraceParagraph{{1, "他拔出刀。他往前冲了两步。他一刀劈向桌角。"}, {2, "门开了。"}, {3, "他用眼睛看着门外。"}}
	original := append([]TraceParagraph(nil), draft...)
	// Unordered sparse output must preserve IDs and untouched paragraphs.
	raw := traceTestJSON(map[string]any{"i": 3, "out": "他看着门外。"}) + "\n" + traceTestJSON(map[string]any{"i": 1, "out": "他拔刀往前冲了两步，一刀劈向桌角。"})
	patches, err := TraceClaudeReviewPatches(raw, draft)
	if err != nil {
		t.Fatal(err)
	}
	final, changes, err := ApplyTraceReview(patches, draft)
	if err != nil || len(changes) != 2 || final[0].Text != "他拔刀往前冲了两步，一刀劈向桌角。" || final[1] != draft[1] || final[2].ID != 3 || final[2].Text != "他看着门外。" || !reflect.DeepEqual(original, draft) {
		t.Fatal(final, changes, err)
	}
	for _, bad := range []string{
		raw + "\n" + traceTestJSON(map[string]any{"i": 1, "out": "重复编号"}),
		raw + "\n" + traceTestJSON(map[string]any{"i": 4, "out": "越界"}),
		raw + "\n" + traceTestJSON(map[string]any{"i": 2, "out": ""}),
		traceTestJSON(map[string]any{"i": 1, "out": "两段\n正文"}),
		traceTestJSON(map[string]any{"i": 1, "out": "正文", "explanation": "说明"}),
		traceTestJSON(map[string]any{"i": 1, "out": "正文", "type": []string{"B"}}),
		"{\"none\":true}\n" + raw,
	} {
		if _, err := TraceClaudeReviewPatches(bad, draft); err == nil {
			t.Errorf("invalid review accepted: %s", bad)
		}
		if !reflect.DeepEqual(original, draft) {
			t.Fatal("draft mutated on invalid output")
		}
	}
}

func TestTraceRhythmReviewPromptMigration(t *testing.T) {
	key := "editing.trace_removal.review.v1"
	for _, old := range []string{previousTraceRemovalReviewPrompt, previousTraceRemovalClaudeReviewPrompt, previousTraceRemovalRhythmPrompt, strings.ReplaceAll(normalizeTracePrompt(previousTraceRemovalRhythmPrompt), "\n", "\r\n")} {
		if CurrentTraceRemovalPrompt(key, old) != DefaultTraceRemovalReviewPrompt() {
			t.Fatal("old review prompt not upgraded")
		}
		custom := old + "\n管理员自定义规则"
		if CurrentTraceRemovalPrompt(key, custom) != custom {
			t.Fatal("custom prompt overwritten")
		}
	}
	current := DefaultTraceRemovalReviewPrompt()
	for _, required := range []string{"小说对照审校编辑", "修忠实度", "修表达", "死一样的寂静压了下来", "附骨黑土", "正要拔刀", "不合并、拆分、移动或删除自然段", "仅含 i 和 out"} {
		if !strings.Contains(current, required) {
			t.Fatalf("new review rule missing: %s", required)
		}
	}
	for _, stale := range []string{"不引入新词", "不润色", "每 10 行", "A【", "F【", "type", "cut"} {
		if strings.Contains(current, stale) {
			t.Fatalf("old review rule remains: %s", stale)
		}
	}
}
