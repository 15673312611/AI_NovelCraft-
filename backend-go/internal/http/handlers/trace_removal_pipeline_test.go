package handlers

import (
	"encoding/json"
	"strings"
	"testing"

	"novel-backend-go/internal/service"
)

func TestStrongTraceRemovalParagraphScope(t *testing.T) {
	row := service.TraceParagraph{ID: 17, Text: "听烛道：\"别过去。\""}
	prompt := traceBatchPrompt("管理员改写规则", []service.TraceParagraph{row})
	for _, text := range []string{"管理员改写规则", "【待改写的编号段落】", "\"id\":17", "JSON Lines"} {
		if !strings.Contains(prompt, text) {
			t.Fatalf("missing %q", text)
		}
	}
	for _, field := range []string{"[17]", "JSONL", "\"kind\"", "\"keep\"", "\"src\"", "\"out\""} {
		if strings.Contains(prompt, field) {
			t.Fatalf("first-stage metadata still present: %s", field)
		}
	}
	original := []service.TraceParagraph{row}
	draft := []service.TraceParagraph{{ID: 17, Text: "改写稿"}}
	review := traceReviewPrompt("校对规则", original, draft)
	for _, text := range []string{"校对规则", "<待精修的行>", "\"src\"", "\"out\"", "</待精修的行>"} {
		if !strings.Contains(review, text) {
			t.Fatalf("missing %q", text)
		}
	}
	input := strings.Split(strings.Split(review, "<待精修的行>\n")[1], "\n</待精修的行>")[0]
	var aligned struct {
		I   int
		Src string
		Out string
	}
	if err := json.Unmarshal([]byte(input), &aligned); err != nil || aligned.I != 17 || aligned.Src != row.Text || aligned.Out != "改写稿" {
		t.Fatal(aligned, err)
	}
	for _, stale := range []string{"A至H", "\"type\"", "\"cut\"", "不重新润色", "不引入新词"} {
		if strings.Contains(review, stale) {
			t.Fatalf("old review restriction remains: %s", stale)
		}
	}
	for _, required := range []string{"通读全文", "校准原意", "清除空套话与重复", "保留通顺白话", "未返回的段落保留初改稿", "不合并、拆分、移动或删除自然段"} {
		if !strings.Contains(review, required) {
			t.Fatalf("review contract missing: %s", required)
		}
	}
}

func TestStrongTraceRemovalInputLimits(t *testing.T) {
	for _, source := range [][]service.TraceParagraph{
		nil, make([]service.TraceParagraph, 501),
		{{ID: 1, Text: strings.Repeat("字", 4001)}},
		service.SplitTraceParagraphs(strings.Repeat(strings.Repeat("字", 4000)+"\n", 6)),
	} {
		if err := validateStrongTraceSource(source); err == nil {
			t.Fatal("unbounded request accepted")
		}
	}
	if err := validateStrongTraceSource(service.SplitTraceParagraphs("第一段。\n第二段。")); err != nil {
		t.Fatal(err)
	}
}
