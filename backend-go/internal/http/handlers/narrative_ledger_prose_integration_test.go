package handlers

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"

	"novel-backend-go/internal/service"
)

func TestProseLedgerFinalMessagesKeepMemoryGatesAndTaskContext(t *testing.T) {
	s := ledgerTestServices(t)
	h := &CompatHandler{services: s}
	ledger := NarrativeLedger{SchemaVersion: 2, Complete: true,
		Protagonist: ProtagonistLedger{Name: "秦烈"},
		Characters:  map[string]CharacterLedger{"苏棠": {KnownTruth: "尚不知神磨的完整用途", LifeState: "ALIVE", LastAppearedChapter: 1}},
		Facts: []StoryFact{
			{Entity: "秦烈", Kind: "经过:旧茶馆", Value: "秦烈在旧茶馆喝过茶", MemoryType: "EVENT", Certainty: "explicit", SourceChapter: 1},
			{Entity: "秦烈", Kind: "伤势:左肩", Value: "左肩未愈，不能举重", MemoryType: "CONSTRAINT", Certainty: "explicit", SourceChapter: 1},
		},
	}
	// Make the event old enough that participant recency cannot select it.
	for number := 1; number <= 4; number++ {
		prose := "秦烈来到渡口，苏棠接过玉佩。"
		if err := s.DB.Table("chapters").Create(map[string]any{"id": number, "novel_id": 1, "chapter_number": number, "content": prose}).Error; err != nil {
			t.Fatal(err)
		}
		ledger.SourceChapter, ledger.SourceHash = number, service.ContentHash(prose)
		putLedgerFact(&ledger, StoryFact{Entity: "玉佩", Kind: "持有者", Value: "苏棠", Certainty: "explicit", SourceChapter: 1})
		attempt, err := s.ClaimStoryMemoryIfNeeded(1, number, prose)
		if err != nil || attempt == 0 {
			t.Fatalf("claim: %d %v", attempt, err)
		}
		state, _ := json.Marshal(ledger)
		projection, _ := json.Marshal(projectNarrativeLedger(ledger, number+1, ""))
		if err := s.CommitStoryMemory(1, number, prose, string(projection), string(state), "来到渡口", 0, attempt); err != nil {
			t.Fatal(err)
		}
	}
	for _, task := range []string{"writing", "continuation", "editing", "review"} {
		context, err := h.buildStoryContext(1, 5, task, map[string]any{"chapterContent": "秦烈向苏棠索回玉佩。"})
		if err != nil {
			t.Fatalf("%s: %v", task, err)
		}
		var text strings.Builder
		total, resourceTotal := 0, 0
		for _, msg := range context.Messages {
			text.WriteString(msg.Content)
			total += utf8.RuneCountInString(msg.Content)
		}
		for _, resource := range context.Resources {
			resourceTotal += utf8.RuneCountInString(resource.Content)
		}
		for _, want := range []string{"左肩未愈，不能举重", "尚不知神磨的完整用途", "玉佩（持有者）：苏棠", "秦烈来到渡口，苏棠接过玉佩。"} {
			if !strings.Contains(text.String(), want) {
				t.Fatalf("%s lost %q", task, want)
			}
		}
		if strings.Contains(text.String(), "旧茶馆") || strings.Count(text.String(), "【前情核心账本】") != 1 || strings.Count(text.String(), "玉佩（持有者）：苏棠") != 1 {
			t.Fatalf("%s repeated/irrelevant memory: %s", task, text.String())
		}
		if total != resourceTotal || total != context.Stats.Characters {
			t.Fatalf("%s stats/preview disagree with actual request", task)
		}
	}
	// Planning still uses broader historical recall and retains its evidence.
	if broad := h.storyRecallBlock(1, 5, "秦烈"); !strings.Contains(broad, "旧茶馆") {
		t.Fatal("prose filtering unexpectedly narrowed planning memory")
	}
}
