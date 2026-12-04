package handlers

import (
	"context"
	"strings"
	"testing"
)

func TestLedgerContextPreservesLongConstraints(t *testing.T) {
	knowledge := strings.Repeat("已知的普通线索。", 900) + "但仍不知道幕后主使是谁。"
	clue := strings.Repeat("玉佩上的纹路尚未破解。", 250) + "尚未回收，不能视作已解谜。"
	crisis := strings.Repeat("渡口仍有危险。", 900) + "追兵尚未离开。"
	fact := strings.Repeat("玉佩的鉴定记录。", 1600) + "真玉佩仍由苏棠持有。"
	archive := NarrativeLedger{
		Protagonist: ProtagonistLedger{Name: "林川"},
		Characters: map[string]CharacterLedger{
			"苏棠": {KnownTruth: knowledge, RoleType: "CORE", LastAppearedChapter: 1},
			"张伯": {LifeState: "DEAD", LastAppearedChapter: 1},
		},
		Crises:        []CrisisLedger{{ID: "danger", Description: crisis, Status: "OPEN"}},
		SeedBank:      []SeedLedger{{ID: "jade", Clue: clue, Status: "PENDING", RelatedEntities: []string{"苏棠"}}},
		Facts:         []StoryFact{{Entity: "苏棠", Kind: "持有物", Value: fact, Certainty: "explicit"}},
		VolumeAnchors: []string{"城门已经封闭，不可直接出城。"},
	}
	query := "苏棠带着玉佩去找张伯。"
	projection := projectNarrativeLedger(archive, 100, query)
	if projection.Characters["苏棠"].KnownTruth != knowledge || len(projection.SeedBank) != 1 || projection.SeedBank[0].Clue != clue {
		t.Fatal("long character knowledge or clue was dropped from the projection")
	}
	previous := "上一章开头的关键约定。" + strings.Repeat("赶路。", 300)
	prose := renderLedgerForProse(projection, 100, query, previous)
	for _, want := range []string{knowledge, crisis, previous, "仅可提及/回忆", archive.VolumeAnchors[0]} {
		if !strings.Contains(prose, want) {
			t.Fatal("prose context omitted or truncated a selected constraint")
		}
	}
	outline := renderLedgerForOutline(projection, 99)
	for _, want := range []string{knowledge, crisis, clue, "仅可提及/回忆", archive.VolumeAnchors[0]} {
		if !strings.Contains(outline, want) {
			t.Fatal("outline context omitted or truncated a selected constraint")
		}
	}
	extraction := ledgerExtractionContext(archive, 100, query)
	if len(extraction.Facts) != 1 || extraction.Facts[0].Value != fact {
		t.Fatal("extraction omitted a long related fact")
	}
}

func TestOutlineContextPreservesLongPlanningAndLegacyMemory(t *testing.T) {
	text := strings.Repeat("前置剧情的重要细节。", 250) + "最后约定：尚未公开真正身份。"
	h := &VolumeHandler{}
	got := h.previousOutlinesContext(0, []map[string]any{{"chapter_in_volume": 1, "direction": text}}, 2, 2)
	if !strings.Contains(got, text) {
		t.Fatal("prior outline was truncated")
	}
	formats := map[string]string{
		"characters":    formatVolumeCharacterStates([]map[string]any{{"name": "苏棠", "character_info": text}}),
		"relationships": formatVolumeRelationshipStates([]map[string]any{{"character_a": "苏棠", "character_b": "林川", "description": text}}),
		"quests":        formatVolumeOpenQuests([]map[string]any{{"quest_id": "gate", "description": text}}),
		"seeds":         formatVolumeForeshadows([]map[string]any{{"content": text}}),
	}
	for name, got := range formats {
		if !strings.Contains(got, text) {
			t.Errorf("legacy %s context was truncated", name)
		}
	}
}

func TestLedgerExtractionPassesLongPromptToModel(t *testing.T) {
	prompt := strings.Repeat("历史记忆。", 15000)
	calls := 0
	_, err := extractValidatedNarrativeLedger(context.Background(), NarrativeLedger{}, 1, "渡口", "苏棠持有玉佩。", prompt, func(_ int, actual string) (string, error) {
		calls++
		if !strings.HasPrefix(actual, prompt) {
			t.Fatal("long extraction prompt was truncated")
		}
		return extractionTestJSON("苏棠持有玉佩。", "苏棠"), nil
	})
	if err != nil || calls != 1 {
		t.Fatalf("long prompt was blocked: calls=%d, err=%v", calls, err)
	}
}
