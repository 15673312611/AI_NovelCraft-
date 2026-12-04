package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"novel-backend-go/internal/service"
)

func TestImportedSamplesPreserveCompleteEndingScenes(t *testing.T) {
	chapters := make([]importedChapterRow, 50)
	for i := range chapters {
		chapters[i] = importedChapterRow{ChapterNumber: i + 1, Title: "旧事", Content: strings.Repeat("旧事经过。", 450)}
	}
	chapters[49].Content += "\n一个月后，听烛已被任命为山官，众人乘舟抵达九层戏楼。\n另一边，帝后正在商议第三国教。"
	samples := buildImportedChapterSamples(chapters, 32000)
	if len([]rune(samples)) > 32000 {
		t.Fatal("sampling exceeded the input budget")
	}
	if !strings.Contains(samples, chapters[49].Content) {
		t.Fatal("the latest chapter's complete ending scenes were not retained")
	}
	for _, marker := range []string{"开头抽样", "中间抽样一", "中间抽样二", "结尾抽样"} {
		if !strings.Contains(samples, marker) {
			t.Fatalf("four-region sample omitted %s", marker)
		}
	}
	oversized := "【第50章】开篇场景\n" + strings.Repeat("中间经过。", 12000) + "\n最后抵达戏楼，另一边朝廷议事。"
	sample := sampleImportedChapter(oversized, 1000)
	if len([]rune(sample)) > 1000 || !strings.HasPrefix(sample, "【第50章】") || !strings.Contains(sample, "最后抵达戏楼，另一边朝廷议事。") || !strings.Contains(sample, "中段省略") {
		t.Fatal("oversized chapter sampling hid its truncation or dropped its final scene")
	}
	if got := buildImportedChapterSamples(nil, 32000); got != "" {
		t.Fatal("empty import produced samples")
	}
	for limit := 0; limit <= 100; limit++ {
		if got := sampleImportedChapter(oversized, limit); len([]rune(got)) > limit {
			t.Fatalf("small sampling budget %d exceeded: %d", limit, len([]rune(got)))
		}
		if got := buildImportedChapterSamples(chapters, max(1, limit)); len([]rune(got)) > max(1, limit) {
			t.Fatalf("small import budget %d exceeded: %d", max(1, limit), len([]rune(got)))
		}
	}
}

func TestGenerationMaxTokensDefaultsToLongFormLimit(t *testing.T) {
	if got := generationMaxTokens(nil); got == nil || *got != defaultAIGenerationMaxTokens {
		t.Fatalf("nil payload defaulted to %v, want %d", got, defaultAIGenerationMaxTokens)
	}
	if got := generationMaxTokens(map[string]any{}); got == nil || *got != 25000 {
		t.Fatalf("empty payload defaulted to %v, want 25000", got)
	}
	if got := generationMaxTokens(map[string]any{"maxTokens": 8192}); got == nil || *got != 8192 {
		t.Fatalf("explicit maxTokens was not preserved: %v", got)
	}
	if got := generationMaxTokens(map[string]any{"maxTokens": 0}); got == nil || *got != 25000 {
		t.Fatalf("invalid maxTokens did not use default: %v", got)
	}
}

func TestImportedMemoryPromptIncludesAllPriorCrises(t *testing.T) {
	prior := NarrativeLedger{Protagonist: ProtagonistLedger{Name: "林川"}}
	for i := 0; i < 5; i++ {
		prior.Crises = append(prior.Crises, CrisisLedger{ID: fmt.Sprintf("crisis-%d", i), Description: fmt.Sprintf("旧危机%d", i), Status: "OPEN", Urgency: "HIGH", LastChangedChapter: 10 - i})
	}
	prompt := buildImportedMemoryPrompt(prior, []service.ImportedMemoryChapter{{ChapterNumber: 11, Content: "敌人死亡，围困解除。"}})
	for _, crisis := range prior.Crises {
		if !strings.Contains(prompt, crisis.ID) {
			t.Fatalf("import reconciliation lost prior crisis %s", crisis.ID)
		}
	}
}

func TestContinuityRenderUsesLatestChapterSummary(t *testing.T) {
	ledger := NarrativeLedger{SourceChapter: 50, ChapterSummary: "主角乘舟抵达戏楼；另一边朝廷正在议事。", Protagonist: ProtagonistLedger{Name: "林川"}}
	for name, text := range map[string]string{
		"writing": renderLedgerForProse(ledger, 51, "", ""),
		"outline": renderLedgerForOutline(ledger, 50),
	} {
		if !strings.Contains(text, ledger.ChapterSummary) {
			t.Fatalf("%s ignored the latest verified chapter summary", name)
		}
	}
	if strings.Contains(renderLedgerForProse(ledger, 50, "", ""), ledger.ChapterSummary) || strings.Contains(renderLedgerForOutline(ledger, 49), ledger.ChapterSummary) {
		t.Fatal("future summary leaked into earlier writing")
	}
}

func TestFirstProseMemoryDoesNotInheritPlannedCharacters(t *testing.T) {
	s, chapters := importedMemoryTestServices(t, 1)
	for _, sql := range []string{
		`CREATE TABLE characters (id BIGINT PRIMARY KEY, novel_id BIGINT, name TEXT, role TEXT, identity TEXT)`,
		`INSERT INTO characters VALUES (1,1,'林川','PROTAGONIST','未来才会登基的仙帝'),(2,1,'白晞（假身）','ANTAGONIST','未来才会揭晓的假身')`,
	} {
		if err := s.DB.Exec(sql).Error; err != nil {
			t.Fatal(err)
		}
	}
	h := &CompatHandler{services: s}
	mockImportedMemoryAI(t, s, func(prompt string) (string, int) {
		if strings.Contains(prompt, "未来才会") || strings.Contains(prompt, "白晞（假身）") {
			t.Error("planning profiles leaked into factual extraction")
		}
		p := ledgerTestChange("protagonist", "")
		p.Protagonist = &LedgerProtagonistChange{Name: ledgerTestString("林川"), PublicIdentity: ledgerTestString("渡口旅人")}
		raw, _ := json.Marshal(LedgerDelta{SchemaVersion: 2, ChapterSummary: "林川在渡口等船。", Changes: []LedgerChange{p}})
		return string(raw), 200
	})
	if err := h.rollNarrativeLedgerForChapter(context.Background(), 1, 1, 1, chapters[0].Title, chapters[0].Content, "1", false); err != nil {
		t.Fatal(err)
	}
	archive, err := h.readStoryArchive(1, 2)
	if err != nil || archive.Protagonist.PublicIdentity != "渡口旅人" || len(archive.Characters) != 0 {
		t.Fatalf("memory inherited unwritten planning state: %+v %v", archive, err)
	}
}
