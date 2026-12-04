package handlers

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"novel-backend-go/internal/service"
)

func importedTestResult(chapters []service.ImportedMemoryChapter) string {
	p := ledgerTestChange("protagonist", "")
	p.Protagonist = &LedgerProtagonistChange{Name: ledgerTestString("林川")}
	f := ledgerTestChange("fact", "")
	f.Fact = &StoryFact{Entity: "玉佩", Kind: "持有者", Value: "苏棠"}
	raw, _ := json.Marshal(importedLedgerResult{SchemaVersion: 2, ChapterSummary: "林川在渡口等船，苏棠拿着玉佩。", Changes: []LedgerChange{p, f}})
	return string(raw)
}

func TestImportedMemoryReductionKeepsSourceChaptersAndPriorFacts(t *testing.T) {
	chapters := []service.ImportedMemoryChapter{{ChapterNumber: 1, Content: "林川把玉佩交给苏棠。"}, {ChapterNumber: 2, Content: "林川继续赶路。"}, {ChapterNumber: 3, Content: "林川在渡口等船，苏棠拿着玉佩。"}}
	prior := NarrativeLedger{Protagonist: ProtagonistLedger{Name: "林川"}, Facts: []StoryFact{{Entity: "铜钥匙", Kind: "持有者", Value: "张伯", Certainty: "explicit", SourceChapter: 1}}}
	state, summaries, err := reduceImportedMemory(prior, importedTestResult(chapters), chapters)
	if err != nil {
		t.Fatal(err)
	}
	if state.SourceChapter != 3 || !state.Complete || len(summaries) != 1 || summaries[3] == "" {
		t.Fatalf("invalid endpoint: %+v, %v", state, summaries)
	}
	var batch strings.Builder
	for _, chapter := range chapters {
		fmt.Fprintf(&batch, "\n【第%d章：%s】\n%s\n", chapter.ChapterNumber, chapter.Title, chapter.Content)
	}
	if len(state.Facts) != 2 || state.Facts[0].Entity != "铜钥匙" || state.Facts[1].SourceChapter != 3 || state.Facts[1].SourceHash != service.ContentHash(batch.String()) {
		t.Fatalf("lost provenance/history: %+v", state.Facts)
	}
	prompt := buildImportedMemoryPrompt(prior, chapters)
	for _, c := range chapters {
		if !strings.Contains(prompt, c.Content) {
			t.Fatal("prompt dropped full chapter prose")
		}
	}
	if !strings.Contains(prompt, "最后3章") {
		t.Fatal("missing continuation focus")
	}
}

func TestImportedBatchAllowsCharacterIntroducedEarlierThanItsLaterState(t *testing.T) {
	chapters := []service.ImportedMemoryChapter{
		{ChapterNumber: 16, Title: "初遇", Content: "黄时雨在渡口拦下林川。"},
		{ChapterNumber: 17, Title: "离别", Content: "林川独自踏上山路，没有再遇见黄时雨。"},
	}
	change := ledgerTestChange("character", "黄时雨在渡口拦下林川。")
	change.Character = &LedgerCharacterChange{Name: "黄时雨", Status: ledgerTestString("DORMANT"), Location: ledgerTestString("渡口")}
	raw, _ := json.Marshal(importedLedgerResult{SchemaVersion: 2, ChapterSummary: "黄时雨在渡口出现，林川随后独自离开。", Changes: []LedgerChange{change}})
	state, summaries, err := reduceImportedMemory(NarrativeLedger{Protagonist: ProtagonistLedger{Name: "林川"}}, string(raw), chapters)
	if err != nil {
		t.Fatalf("same-batch character appearance was rejected: %v", err)
	}
	if _, ok := state.Characters["黄时雨"]; !ok || summaries[17] == "" {
		t.Fatalf("batch ledger omitted its character or endpoint summary: %+v, %+v", state.Characters, summaries)
	}
}

func TestImportedMemoryContextErrorClassification(t *testing.T) {
	for _, message := range []string{"maximum context length exceeded", "prompt is too long", "input token count (180000) exceeds the maximum number", "输入过长"} {
		if !importedContextLimitError(fmt.Errorf("%s", message)) {
			t.Fatalf("missed context rejection: %s", message)
		}
	}
	for _, message := range []string{"rate limit exceeded", "HTTP 503 provider unavailable", "invalid JSON result"} {
		if importedContextLimitError(fmt.Errorf("%s", message)) {
			t.Fatalf("ordinary failure must not trigger extra reads: %s", message)
		}
	}
}

func TestImportedMemoryRejectsFutureProvenanceAndMissingEnding(t *testing.T) {
	chapters := []service.ImportedMemoryChapter{{ChapterNumber: 10, Content: "林川来到渡口。"}, {ChapterNumber: 11, Content: "林川在渡口等船。"}}
	for _, raw := range []string{
		`{"schemaVersion":2,"chapterSummary":"","changes":[]}`,
		`{"schemaVersion":2,"chapterSummary":"抵达渡口","changes":null}`,
		`{"schemaVersion":2,"chapterSummary":"等船","changes":[{"type":"character","scene":"PRESENT","certainty":"claim","character":{"name":"苏棠","lifeState":"DEAD"}}]}`,
	} {
		if _, _, err := reduceImportedMemory(NarrativeLedger{Protagonist: ProtagonistLedger{Name: "林川"}}, raw, chapters); err == nil {
			t.Fatalf("accepted invalid memory: %s", raw)
		}
	}
}
