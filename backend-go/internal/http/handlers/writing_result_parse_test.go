package handlers

import "testing"

func TestWritingAnalysisDistinguishesNoFindingsFromInvalidOutput(t *testing.T) {
	for _, raw := range []string{"[]", "```json\n[]\n```", `{"errors":[]}`} {
		items, err := parseAIJSONObjectArray(raw)
		if err != nil || len(items) != 0 {
			t.Fatalf("valid empty analysis rejected: %q, %v", raw, err)
		}
	}
	for _, raw := range []string{"", "model unavailable", "[broken]", "null", "{}"} {
		if _, err := parseAIJSONObjectArray(raw); err == nil {
			t.Fatalf("invalid analysis reported as clean: %q", raw)
		}
	}
	items, err := parseAIJSONObjectArray("```json\n[{\"original\":\"错字\",\"corrected\":\"正字\"}]\n```")
	if err != nil || len(items) != 1 || items[0]["corrected"] != "正字" {
		t.Fatalf("valid findings lost: %+v %v", items, err)
	}
}

func TestWritingSuggestionsDoNotMoveUnlocatedInsertionsToStart(t *testing.T) {
	items := normalizeSmartSuggestions([]map[string]any{
		{"action": "insert", "suggested": "补充"},
		{"action": "insert", "position": 99, "suggested": "补充"},
		{"action": "insert", "position": 2, "suggested": "结尾"},
		{"action": "replace", "original": "文", "suggested": "字"},
	}, "正文")
	for index, want := range []int{-1, -1, 2, 1} {
		if got := items[index]["position"]; got != want {
			t.Fatalf("suggestion %d moved: got %v, want %d", index, got, want)
		}
	}
}
