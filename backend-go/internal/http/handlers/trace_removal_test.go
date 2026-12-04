package handlers

import (
	"encoding/json"
	"strings"
	"testing"

	"novel-backend-go/internal/service"
)

func TestTraceRemovalModeCompatibility(t *testing.T) {
	for _, mode := range []string{"", "normal", "strong"} {
		got, err := traceRemovalMode(map[string]any{"traceMode": mode})
		if err != nil || (mode == "strong") != (got == "strong") {
			t.Fatalf("mode %q: %q, %v", mode, got, err)
		}
	}
	if _, err := traceRemovalMode(map[string]any{"traceMode": "invalid"}); err == nil {
		t.Fatal("invalid mode accepted")
	}
	content := "    原文。\r\n\r\n第二段。"
	got, err := buildTraceRemovalPrompt("原有模板", content, "normal")
	if err != nil || got != "原有模板\n\n【待处理文本】\n"+content {
		t.Fatalf("normal mode changed: %q, %v", got, err)
	}
	if _, err := buildTraceRemovalPrompt("模板", " \r\n　", "strong"); err == nil {
		t.Fatal("blank input accepted")
	}
}

func TestStrongTraceRemovalNumberedParagraphs(t *testing.T) {
	content := "    张三道：\"进来。\"\r\n\r\n　　李四推门。\r\n\r第三段。"
	prompt, err := buildTraceRemovalPrompt(service.DefaultTraceRemovalStrongPrompt(), content, "strong")
	if err != nil {
		t.Fatal(err)
	}
	for _, required := range []string{"先锁住事实", "重新组织普通叙述", "删掉空套壳", "JSON Lines", "text 内部不得换行", "不得合并拆分遗漏"} {
		if !strings.Contains(prompt, required) {
			t.Fatalf("missing instruction %q", required)
		}
	}
	parts := strings.Split(prompt, "【待改写的编号段落】\n")
	if len(parts) != 2 {
		t.Fatalf("missing numbered input")
	}
	lines := strings.Split(parts[1], "\n")
	want := []string{"张三道：\"进来。\"", "李四推门。", "第三段。"}
	if len(lines) != len(want) {
		t.Fatalf("wrong paragraph count: %d", len(lines))
	}
	for i, line := range lines {
		var row struct {
			ID   int    `json:"id"`
			Text string `json:"text"`
		}
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			t.Fatal(err)
		}
		if row.ID != i+1 || row.Text != want[i] {
			t.Fatalf("paragraph %d: %+v", i+1, row)
		}
	}
}

func TestTraceRemovalModelOverride(t *testing.T) {
	if got := traceRemovalModelOverride("strong", " gpt-5.6-luna ", "user-model"); got != "gpt-5.6-luna" {
		t.Fatalf("configured strong model = %q, want gpt-5.6-luna", got)
	}
	if got := traceRemovalModelOverride("strong", "", "user-model"); got != "user-model" {
		t.Fatalf("empty strong model = %q, want user-model", got)
	}
	if got := traceRemovalModelOverride("normal", "gpt-5.6-luna", "user-model"); got != "user-model" {
		t.Fatalf("normal model = %q, want user-model", got)
	}
}
