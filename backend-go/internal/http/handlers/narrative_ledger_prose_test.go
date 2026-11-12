package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	"novel-backend-go/internal/service"
)

func TestProseLedgerRollingHistoryDoesNotBecomeCharacterBiography(t *testing.T) {
	ledger := NarrativeLedger{
		SchemaVersion: 2, Complete: true, SourceChapter: 500,
		Protagonist: ProtagonistLedger{Name: "林川"},
		Characters: map[string]CharacterLedger{
			"林川": {LifeState: "ALIVE", Location: "渡口", LastAppearedChapter: 500},
			"苏棠": {Aliases: []string{"青衣客"}, LifeState: "ALIVE", KnownTruth: "仍不知道幕后主使", Attitude: "愿意合作，但泄密之事尚未和解", LastAppearedChapter: 2},
		},
		Facts: []StoryFact{
			{Entity: "林川", Kind: "伤势:左肩", Value: "左肩未愈，不能举重", Certainty: "explicit", SourceChapter: 2},
			{Entity: "苏棠", Kind: "约定:归还铜镜", Value: "答应事毕归还，尚未履行", Certainty: "explicit", MemoryType: "CONSTRAINT", SourceChapter: 3},
		},
		SeedBank: []SeedLedger{{ID: "far", Clue: "北境古碑上的图案", Status: "ACTIVATED", LastChangedChapter: 20, RelatedEntities: []string{"林川"}}},
	}
	for chapter := 1; chapter <= 500; chapter++ {
		ledger.Facts = append(ledger.Facts, StoryFact{Entity: "林川", Kind: fmt.Sprintf("经过:%d", chapter), Value: fmt.Sprintf("林川在旧驿站%d喝过茶。", chapter), MemoryType: "EVENT", Certainty: "explicit", SourceChapter: chapter})
	}
	before, _ := json.Marshal(ledger)
	brief := compileProseLedger(ledger, 501, "林川在渡口与青衣客会面。")
	text := brief.text()
	for _, want := range []string{"左肩未愈，不能举重", "仍不知道幕后主使", "泄密之事尚未和解", "答应事毕归还，尚未履行", "苏棠（别名：青衣客）"} {
		if !strings.Contains(text, want) {
			t.Fatalf("lost continuity constraint %q", want)
		}
	}
	if !strings.Contains(text, "北境古碑上的图案") {
		t.Fatal("related unresolved thread was lost")
	}
	for _, unwanted := range []string{"旧驿站1喝过茶"} {
		if strings.Contains(text, unwanted) {
			t.Fatalf("name alone recalled %q", unwanted)
		}
	}
	after, _ := json.Marshal(ledger)
	if string(before) != string(after) {
		t.Fatal("selection mutated complete memory")
	}
	old := recallStoryItems([]service.StoryMemoryArchive{{ChapterNumber: 500, StateJSON: string(before)}}, "林川在渡口与青衣客会面。")
	if len(old) < 500 || brief.Stats.SelectedRecords > 10 || brief.Stats.Characters > 2000 {
		t.Fatalf("history still grows with prompt: old=%d brief=%+v", len(old), brief.Stats)
	}
}

func TestProseLedgerSoftBudgetPreservesWholeRequiredConstraints(t *testing.T) {
	value := strings.Repeat("已知普通线索。", 1500) + "但仍不知道幕后主使是谁。"
	ledger := NarrativeLedger{Protagonist: ProtagonistLedger{Name: "林川"}, Facts: []StoryFact{
		{Entity: "林川", Kind: "知情度:幕后主使", Value: value, Condition: "仅听过声音，尚未确认身份", MemoryType: "CONSTRAINT", Certainty: "explicit"},
	}}
	brief := compileProseLedger(ledger, 100, "林川独自赴约。")
	if !strings.Contains(brief.text(), value) || !strings.Contains(brief.text(), ledger.Facts[0].Condition) || !brief.Stats.OverTarget {
		t.Fatalf("long negative constraint was truncated or silently over budget: %+v", brief.Stats)
	}
	if brief.Stats.Characters != utf8.RuneCountInString(brief.Header)+utf8.RuneCountInString(renderProseMemoryItem(brief.Items[0])) {
		t.Fatal("memory statistics do not measure the sent message content")
	}
}

func TestProseLedgerRevisitsResolvedThreadsAndExactDetails(t *testing.T) {
	ledger := NarrativeLedger{SourceChapter: 100, Protagonist: ProtagonistLedger{Name: "林川"},
		Facts: []StoryFact{
			{Entity: "铜镜", Kind: "刻字", Value: "向死门走，勿回头。", Evidence: "镜背小字：“向死门走，勿回头。”", MemoryType: "ANCHOR", Certainty: "explicit", SourceChapter: 3},
			{Entity: "铜镜", Kind: "来历", Value: "皇室遗物", Perspective: "赵掌柜", Certainty: "claim", SourceChapter: 4},
		},
		SeedBank: []SeedLedger{{ID: "mirror", Clue: "铜镜背面的谜题", Status: "RESOLVED", PlantedChapter: 3, LastChangedChapter: 60, RelatedEntities: []string{"铜镜"}}},
		Crises:   []CrisisLedger{{ID: "pursuit", Description: "因铜镜招来的追兵", Status: "RESOLVED", LastChangedChapter: 70, RelatedEntities: []string{"铜镜"}}},
	}
	plain := compileProseLedger(ledger, 101, "林川重新检查铜镜。").text()
	if strings.Contains(plain, ledger.Facts[0].Evidence) {
		t.Fatal("ordinary prose still repeats evidence for every fact")
	}
	policy := service.DefaultLedgerPolicy()
	precise := compileStructuredProseLedger(ledger, 101, "林川核对铜镜刻字。", policy, policy.Budget("editing"), nil, true).text()
	for _, want := range []string{ledger.Facts[0].Value, ledger.Facts[0].Evidence, "RESOLVED", "赵掌柜", "仅其说法或推测"} {
		if !strings.Contains(precise, want) {
			t.Fatalf("revisit lost %q", want)
		}
	}
}

func TestProseLedgerDeduplicatesIDsWithoutRemovingIndependentSecrets(t *testing.T) {
	ledger := NarrativeLedger{Characters: map[string]CharacterLedger{"苏棠": {LifeState: "DEAD", KnownTruth: "知道铜镜"}}}
	ledger.Facts = []StoryFact{
		{Entity: "苏棠", Kind: "生死", Value: "DEAD", Certainty: "explicit"},
		{Entity: "苏棠", Kind: "知情度:神磨", Value: "不知道神磨", Certainty: "explicit"},
		{Entity: "苏棠", Kind: "知情度:神磨", Value: "声称知道全部", Certainty: "claim", Perspective: "苏棠"},
	}
	policy := service.DefaultLedgerPolicy()
	records := ledgerReadRecords(ledger, policy)
	records = append(records, records...)
	brief := compileStructuredProseLedger(ledger, 80, "回忆苏棠在渡口的往事。", policy, policy.Budget("writing"), records, false)
	text := brief.text()
	if strings.Count(text, "苏棠（生死）") != 1 || brief.Stats.SelectedRecords != 4 || !strings.Contains(text, "不知道神磨") || !strings.Contains(text, "声称知道全部") || !strings.Contains(text, "仅可提及/回忆") {
		t.Fatalf("bad card/fact dedup: %s", text)
	}
}

func TestProseLedgerKeepsInventoryDependenciesAndShortPlaceNames(t *testing.T) {
	ledger := NarrativeLedger{Protagonist: ProtagonistLedger{Name: "林川"},
		Facts: []StoryFact{
			{Entity: "铜镜", Kind: "持有者", Value: "林川", MemoryType: "STATE", Persistence: "PERSISTENT", Relation: &LedgerRelation{Type: "POSSESSION", Subject: "林川", Object: "铜镜"}, Certainty: "explicit", SourceChapter: 1},
			{Entity: "铜镜", Kind: "使用限制", Value: "不能在月圆之夜开启", Certainty: "explicit", SourceChapter: 1},
			{Entity: "林川", Kind: "持有物:旧钥匙", Value: "仍持有旧钥匙", Certainty: "explicit", SourceChapter: 1},
		},
		VolumeAnchors: []string{"城门已经封死，不可通行。"},
	}
	text := compileProseLedger(ledger, 100, "林川到城门探路。").text()
	for _, want := range []string{"铜镜（持有者）：林川", "不能在月圆之夜开启", "仍持有旧钥匙", ledger.VolumeAnchors[0]} {
		if !strings.Contains(text, want) {
			t.Fatalf("lost inventory/place constraint: %s", want)
		}
	}
}

func TestProseLedgerDoesNotDiscardUnresolvedThreadsBasedOnAge(t *testing.T) {
	ledger := NarrativeLedger{SourceChapter: 500, Protagonist: ProtagonistLedger{Name: "林川"}}
	for i := 0; i < 500; i++ {
		ledger.Crises = append(ledger.Crises, CrisisLedger{ID: fmt.Sprint(i), Description: fmt.Sprintf("旧驿站%d的争斗", i), Urgency: "HIGH", Status: "OPEN", LastChangedChapter: 1, RelatedEntities: []string{"林川"}})
	}
	brief := compileProseLedger(ledger, 501, "林川在渡口会客。")
	if brief.Stats.RequiredRecords != 500 || brief.Stats.SelectedRecords != 500 || !brief.Stats.OverTarget {
		t.Fatalf("valid OPEN records were silently discarded to satisfy budget: %+v", brief.Stats)
	}
}

func TestLedgerExtractionIncludesRelatedTerminalThreadsBeyondProseCaps(t *testing.T) {
	ledger := NarrativeLedger{Characters: map[string]CharacterLedger{"苏棠": {Aliases: []string{"青衣客"}}},
		Facts: []StoryFact{{Entity: "铜镜", Kind: "持有者", Value: "苏棠", Condition: "暂存，所有权仍属林川", Certainty: "explicit"}},
	}
	for i := 0; i < 20; i++ {
		ledger.SeedBank = append(ledger.SeedBank, SeedLedger{ID: fmt.Sprint("seed", i), Clue: fmt.Sprint("旧线索", i), Status: "RESOLVED", RelatedEntities: []string{"苏棠"}})
		ledger.Crises = append(ledger.Crises, CrisisLedger{ID: fmt.Sprint("crisis", i), Description: fmt.Sprint("旧危险", i), Status: "RESOLVED", RelatedEntities: []string{"苏棠"}})
	}
	before := cloneNarrativeLedger(ledger)
	context := ledgerExtractionContext(ledger, 100, "青衣客回到渡口。")
	if len(context.SeedBank) != 20 || len(context.Crises) != 20 || len(context.Facts) != 1 || context.Facts[0].Condition != ledger.Facts[0].Condition {
		t.Fatalf("extractor can no longer recognize old objects: %+v", context)
	}
	if !reflect.DeepEqual(ledger, before) {
		// JSON cloning normalizes nil maps/slices, so compare serialized content.
		a, _ := json.Marshal(ledger)
		b, _ := json.Marshal(before)
		if string(a) != string(b) {
			t.Fatal("extraction projection mutated archive")
		}
	}
}

func TestLedgerSlotCanonicalizationAndConditionsDoNotEraseDistinctFacts(t *testing.T) {
	ledger := NarrativeLedger{Facts: []StoryFact{
		{Entity: "玉佩", Kind: "当前持有者", Slot: "custody/current", Value: "林川", Certainty: "explicit", Condition: "只是代管，不能出售", MemoryType: "STATE", SourceChapter: 1},
		{Entity: "玉佩", Kind: "所有者", Value: "赵掌柜", Certainty: "explicit"},
		{Entity: "林川", Kind: "伤势:左肩", Value: "未愈", Certainty: "explicit"},
		{Entity: "林川", Kind: "伤势:右腿", Value: "已恢复", Certainty: "explicit"},
	}}
	change := ledgerTestChange("fact", "林川把玉佩交给苏棠代管。")
	change.PreviousValue = ledgerTestString("林川")
	change.Fact = &StoryFact{Entity: "玉佩", Kind: "现持有者", Slot: "custody/current", Value: "苏棠"}
	updated := ledgerTestApply(t, ledger, 50, change.Evidence, change)
	if len(updated.Facts) != 4 {
		t.Fatalf("same slot grew, or independent facts collapsed: %+v", updated.Facts)
	}
	for _, fact := range updated.Facts {
		if factSlot(fact) == "custody/current" && (fact.Value != "苏棠" || fact.Condition != "只是代管，不能出售" || fact.MemoryType != "STATE") {
			t.Fatalf("replacement lost conditions: %+v", fact)
		}
	}
	change.PreviousValue = ledgerTestString("赵掌柜")
	if _, err := applyLedgerDelta(ledger, LedgerDelta{SchemaVersion: 2, ChapterSummary: "交接", Changes: []LedgerChange{change}}, 50, change.Evidence); err == nil {
		t.Fatal("stale/wrong property previousValue was allowed to overwrite current state")
	}
}

func TestLedgerRepeatedObservationKeepsOriginalFactSource(t *testing.T) {
	ledger := NarrativeLedger{Facts: []StoryFact{{Entity: "玉佩", Kind: "持有者", Value: "苏棠", Scene: "PRESENT", Certainty: "explicit", SourceChapter: 2, SourceHash: "old", Evidence: "苏棠接过玉佩。"}}}
	change := ledgerTestChange("fact", "玉佩仍在苏棠手上。")
	change.Fact = &StoryFact{Entity: "玉佩", Kind: "持有者", Value: "苏棠"}
	updated := ledgerTestApply(t, ledger, 50, change.Evidence, change)
	if updated.Facts[0].SourceChapter != 2 || updated.Facts[0].Evidence != ledger.Facts[0].Evidence {
		t.Fatal("unchanged observation refreshed an ancient fact into hot memory")
	}
}

func TestLegacyLedgerFactsRetainTypedConstraintsAndOriginalSource(t *testing.T) {
	first := NarrativeLedger{Facts: []StoryFact{{Entity: "玉佩", Kind: "当前持有者", Value: "林川", Certainty: "explicit", MemoryType: "STATE", Condition: "仅代管，不能出售"}}}
	second := NarrativeLedger{Facts: []StoryFact{{Entity: "玉佩", Kind: "当前持有者", Value: "林川", Certainty: "explicit"}}}
	a, _ := json.Marshal(first)
	b, _ := json.Marshal(second)
	ledger, err := storyArchiveFromRows([]service.StoryMemoryArchive{{ChapterNumber: 1, SourceHash: "one", StateJSON: string(a)}, {ChapterNumber: 2, SourceHash: "two", StateJSON: string(b)}})
	if err != nil || len(ledger.Facts) != 1 || ledger.Facts[0].SourceChapter != 1 || ledger.Facts[0].Condition != first.Facts[0].Condition || ledger.Facts[0].MemoryType != "STATE" {
		t.Fatalf("legacy/custom full-state output lost current constraints or source: %+v %v", ledger, err)
	}
	state, _ := json.Marshal(ledger)
	items := recallStoryItems([]service.StoryMemoryArchive{{ChapterNumber: 2, StateJSON: string(state)}}, "玉佩")
	if len(items) != 1 || !strings.Contains(items[0].Content, "仅代管，不能出售") {
		t.Fatal("planning recall lost the new condition field")
	}
}

func TestLedgerFactMetadataAndStaleReplacementCorrection(t *testing.T) {
	previous := NarrativeLedger{Facts: []StoryFact{{Entity: "玉佩", Kind: "持有者", Value: "林川", Certainty: "explicit"}}}
	change := ledgerTestChange("fact", "林川把玉佩交给苏棠代管，仍不能出售。")
	change.PreviousValue = ledgerTestString("赵掌柜")
	change.Fact = &StoryFact{Entity: "玉佩", Kind: "持有者", Value: "苏棠", MemoryType: "STATE", RelatedEntities: []string{"林川", "苏棠"}, Condition: "代管，不能出售"}
	calls := 0
	updated, err := extractValidatedNarrativeLedger(context.Background(), previous, 10, "交接", change.Evidence, "custom legacy/admin template", func(_ int, prompt string) (string, error) {
		calls++
		for _, rule := range []string{"长期记忆准入", "previousValue", "关系余波", "condition"} {
			if !strings.Contains(prompt, rule) {
				t.Fatalf("custom template lost runtime rule %q", rule)
			}
		}
		if calls == 2 {
			if !strings.Contains(prompt, "previousValue 与有效旧状态不符") {
				t.Fatal("correction did not receive the state mismatch")
			}
			change.PreviousValue = ledgerTestString("林川")
		}
		raw, _ := json.Marshal(LedgerDelta{SchemaVersion: 2, ChapterSummary: "玉佩交由苏棠代管", Changes: []LedgerChange{change}})
		return string(raw), nil
	})
	if err != nil || calls != 2 || len(updated.Facts) != 1 || updated.Facts[0].MemoryType != "STATE" || updated.Facts[0].Condition != change.Fact.Condition || len(updated.Facts[0].RelatedEntities) != 2 {
		t.Fatalf("metadata/compare-before-write failed: calls=%d ledger=%+v err=%v", calls, updated, err)
	}
	if previous.Facts[0].Value != "林川" {
		t.Fatal("failed candidate modified previous checkpoint")
	}
}

func TestLedgerNewThreadIDCannotDuplicateAnIdenticalClosedThread(t *testing.T) {
	ledger := NarrativeLedger{SeedBank: []SeedLedger{{ID: "old", Clue: "铜镜谜题", Status: "RESOLVED", PlantedChapter: 2}},
		Crises: []CrisisLedger{{ID: "old-crisis", Description: "渡口追杀", Status: "RESOLVED", IntroducedChapter: 1}},
	}
	seed := ledgerTestChange("seed", "铜镜谜题已经解开。")
	seed.Seed = &LedgerSeedChange{ID: "new", Clue: ledgerTestString("铜镜谜题"), Status: ledgerTestString("RESOLVED")}
	crisis := ledgerTestChange("crisis", "渡口追杀已经结束。")
	crisis.Crisis = &LedgerCrisisChange{ID: "new-crisis", Description: ledgerTestString("渡口追杀"), Status: ledgerTestString("RESOLVED")}
	updated := ledgerTestApply(t, ledger, 90, seed.Evidence+crisis.Evidence, seed, crisis)
	if len(updated.SeedBank) != 1 || updated.SeedBank[0].ID != "old" || updated.SeedBank[0].PlantedChapter != 2 || len(updated.Crises) != 1 || updated.Crises[0].ID != "old-crisis" {
		t.Fatalf("same closed thread acquired another ID: %+v", updated)
	}
	seed.Seed.Status = ledgerTestString("PENDING")
	if _, err := applyLedgerDelta(ledger, LedgerDelta{SchemaVersion: 2, ChapterSummary: "提及", Changes: []LedgerChange{seed}}, 90, seed.Evidence); err == nil {
		t.Fatal("new ID bypassed reopen guard")
	}
}

func TestStoryContextStatsMeasureFinalContentsBySection(t *testing.T) {
	messages := []service.AIMessage{
		{Role: "system", Content: "【全书大纲】\n旧计划"},
		{Role: "system", Content: "【前情核心账本】\n约束"},
		{Role: "system", Content: "【历史资料：玉佩】\n归属🐉"},
		{Role: "system", Content: "上一章剧情回顾【第1章完整内容】\n正文"},
		{Role: "system", Content: "【当前章节细纲（优先遵守）】\n剧情"},
	}
	stats := measureStoryContext(messages)
	total := 0
	for _, msg := range messages {
		total += utf8.RuneCountInString(msg.Content)
	}
	sum := 0
	for _, section := range stats.Sections {
		sum += section.Characters
	}
	if total != stats.Characters || sum != total || stats.Messages != len(messages) || len(stats.Sections) != 4 {
		t.Fatalf("bad final-message stats: %+v", stats)
	}
}
