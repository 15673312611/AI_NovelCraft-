package handlers

import (
	"encoding/json"
	"strings"
	"testing"

	"novel-backend-go/internal/service"
)

func TestMemoryBatchPlanBoundsPaidWork(t *testing.T) {
	status := service.StoryMemoryStatus{PendingCount: 96}
	status.Chapters = append(status.Chapters, service.MemoryChapterStatus{ChapterNumber: 4, State: "ready", ContentChars: 3000})
	for number := 5; number <= 100; number++ {
		status.Chapters = append(status.Chapters, service.MemoryChapterStatus{ChapterNumber: number, State: "stale", ContentChars: 3000})
	}
	plan, err := storyMemoryBatchPlan(status, manualMemoryChapterLimit, manualMemoryBodyLimit)
	if err != nil || len(plan) != 5 || plan[0].ChapterNumber != 5 || plan[4].ChapterNumber != 9 {
		t.Fatalf("unexpected batch: %+v %v", plan, err)
	}
	plan, err = storyMemoryBatchPlan(status, 5, 6000)
	if err != nil || len(plan) != 2 {
		t.Fatalf("body budget was not respected: %+v %v", plan, err)
	}
	status.Chapters[1].ContentChars = manualMemoryBodyLimit + 1
	if _, err := storyMemoryBatchPlan(status, 5, manualMemoryBodyLimit); err == nil {
		t.Fatal("oversized chapter allowed")
	}
	status.Chapters[1].ContentChars = 3000
	status.Chapters[1].State = "running"
	if _, err := storyMemoryBatchPlan(status, 5, manualMemoryBodyLimit); err == nil {
		t.Fatal("parallel rebuild allowed")
	}
	if err := checkStoryMemoryPromptSize(strings.Repeat("字", 64001)); err == nil {
		t.Fatal("oversized extraction prompt allowed")
	}
	if err := checkStoryMemoryPromptSize(strings.Repeat("字", 64000)); err != nil {
		t.Fatal(err)
	}
}

func TestDecodeStoryLedgerRejectsInvalidResults(t *testing.T) {
	for _, raw := range []string{"", "模型出错", `{"protagonist":`, `{"protagonist":{"name":""}}`, "[]", "null"} {
		if _, err := decodeStoryLedger(raw); err == nil {
			t.Fatalf("invalid result accepted: %q", raw)
		}
	}
	ledger, err := decodeStoryLedger("```json\n{\"protagonist\":{\"name\":\"林川\"},\"characters\":{}}\n```")
	if err != nil || ledger.Protagonist.Name != "林川" {
		t.Fatalf("valid result rejected: %v", err)
	}
}

func TestArchiveRecoversDormantCharactersAndResolvedSeeds(t *testing.T) {
	previous := NarrativeLedger{
		Characters: map[string]CharacterLedger{"赵有财": {Status: "DORMANT", KnownTruth: "不知道秘密"}},
		SeedBank:   []SeedLedger{{ID: "jade", Clue: "掌柜留下玉佩", Status: "PENDING", PlantedChapter: 3}},
		Facts:      []StoryFact{{Entity: "赵有财", Aliases: []string{"赵掌柜"}, Kind: "知情度", Value: "不知道秘密", Evidence: "他还不知道真相。", Certainty: "explicit"}},
	}
	current := NarrativeLedger{Characters: map[string]CharacterLedger{}, SeedBank: []SeedLedger{{ID: "jade", Clue: "掌柜留下玉佩", Status: "RESOLVED", PlantedChapter: 3}}, Facts: []StoryFact{{Entity: "赵有财", Kind: "知情度", Value: "知道秘密", Evidence: "模型杜撰的证据", Certainty: "explicit"}}}
	merged := mergeStoryArchive(previous, current, "玉佩的秘密已经揭晓。")
	if merged.Characters["赵有财"].KnownTruth != "不知道秘密" {
		t.Fatal("dormant state was lost")
	}
	if len(merged.Facts) != 1 || merged.Facts[0].Value != "不知道秘密" {
		t.Fatal("unsupported evidence replaced confirmed fact")
	}
	if merged.SeedBank[0].Status != "RESOLVED" {
		t.Fatal("resolved seed reverted to pending")
	}
	bytes, _ := json.Marshal(merged)
	recalled := recallStoryItems([]service.StoryMemoryArchive{{ChapterNumber: 30, StateJSON: string(bytes)}}, "赵掌柜回来了")
	found := false
	for _, item := range recalled {
		if strings.Contains(item.Content, "不知道秘密") {
			found = true
		}
	}
	if !found {
		t.Fatal("alias did not recover historical fact")
	}
}

func TestArchiveFactChangesOverrideOldStateAndCanBeRemoved(t *testing.T) {
	before := NarrativeLedger{Characters: map[string]CharacterLedger{}, Facts: []StoryFact{{Entity: "玉佩", Kind: "持有者", Value: "林川", Evidence: "林川拿到了玉佩。", Certainty: "explicit"}}}
	after := NarrativeLedger{Characters: map[string]CharacterLedger{}, Facts: []StoryFact{{Entity: "玉佩", Kind: "持有者", Value: "苏棠", Evidence: "他把玉佩交给苏棠。", Certainty: "explicit"}}}
	merged := mergeStoryArchive(before, after, "他把玉佩交给苏棠。")
	bytes, _ := json.Marshal(merged)
	items := recallStoryItems([]service.StoryMemoryArchive{{ChapterNumber: 8, StateJSON: string(bytes)}}, "使用玉佩")
	if len(items) != 1 || !strings.Contains(items[0].Content, "苏棠") {
		t.Fatalf("wrong ownership recalled: %+v", items)
	}
	removed := NarrativeLedger{Characters: map[string]CharacterLedger{}, Facts: []StoryFact{{Entity: "玉佩", Kind: "持有者", Removed: true, Evidence: "玉佩被彻底毁掉了。", Certainty: "explicit"}}}
	merged = mergeStoryArchive(merged, removed, "玉佩被彻底毁掉了。")
	bytes, _ = json.Marshal(merged)
	items = recallStoryItems([]service.StoryMemoryArchive{{ChapterNumber: 9, StateJSON: string(bytes)}}, "使用玉佩")
	if len(items) != 0 {
		t.Fatal("removed ownership reappeared")
	}
}

func TestArchiveRetainsFactsBeyondShortSnapshotCapacity(t *testing.T) {
	previous := NarrativeLedger{Characters: map[string]CharacterLedger{}, VolumeAnchors: []string{"1", "2", "3", "4", "5", "6"}}
	current := NarrativeLedger{Characters: map[string]CharacterLedger{}, VolumeAnchors: []string{"7"}}
	merged := mergeStoryArchive(previous, current, "")
	if len(merged.VolumeAnchors) != 7 {
		t.Fatal("long-term archive lost seventh anchor")
	}
}
