package handlers

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"novel-backend-go/internal/service"
)

func ledgerTestString(s string) *string { return &s }

func ledgerTestChange(kind, evidence string) LedgerChange {
	return LedgerChange{Type: kind, Evidence: evidence, Scene: "PRESENT", Certainty: "explicit"}
}

func ledgerTestApply(t *testing.T, before NarrativeLedger, chapter int, content string, changes ...LedgerChange) NarrativeLedger {
	t.Helper()
	if changes == nil {
		changes = []LedgerChange{}
	}
	delta := LedgerDelta{SchemaVersion: 2, ChapterSummary: fmt.Sprintf("第%d章：%s", chapter, content), Changes: changes}
	// Exercise the exact decode/reduce path used after the model call.
	data, _ := json.Marshal(delta)
	after, err := reduceNarrativeLedgerResult(before, string(data), chapter, "测试章", content)
	if err != nil {
		t.Fatalf("chapter %d: %v", chapter, err)
	}
	return after
}

func TestLedgerDelta500ChapterMemorySimulation(t *testing.T) {
	state := NarrativeLedger{Protagonist: ProtagonistLedger{Name: "林川", HiddenCards: []string{"神磨"}}, Characters: map[string]CharacterLedger{}}
	content := "苏棠还不知神磨的存在。张伯已死于城破。赵掌柜为战死的父亲报仇。玉佩在林川手中。渡口石碑下留着一枚铜钥匙。"
	su := ledgerTestChange("character", "苏棠还不知神磨的存在。")
	su.Character = &LedgerCharacterChange{Name: "苏棠", Aliases: []string{"青衣客"}, KnownTruth: ledgerTestString("不知神磨"), Location: ledgerTestString("渡口")}
	knowledge := ledgerTestChange("fact", "苏棠还不知神磨的存在。")
	knowledge.Fact = &StoryFact{Entity: "苏棠", Kind: "知情度:神磨", Value: "不知神磨存在"}
	dead := ledgerTestChange("character", "张伯已死于城破。")
	dead.Scene = "MENTIONED"
	dead.Character = &LedgerCharacterChange{Name: "张伯", LifeState: ledgerTestString("DEAD")}
	zhao := ledgerTestChange("character", "赵掌柜为战死的父亲报仇。")
	zhao.Character = &LedgerCharacterChange{Name: "赵掌柜", Attitude: ledgerTestString("为战死的父亲报仇")}
	item := ledgerTestChange("fact", "玉佩在林川手中。")
	item.Fact = &StoryFact{Entity: "玉佩", Kind: "持有者", Value: "林川"}
	seed := ledgerTestChange("seed", "渡口石碑下留着一枚铜钥匙。")
	seed.Seed = &LedgerSeedChange{ID: "copper_key", Clue: ledgerTestString("渡口石碑的铜钥匙"), RelatedEntities: []string{"苏棠", "铜钥匙"}}
	state = ledgerTestApply(t, state, 1, content, su, knowledge, dead, zhao, item, seed)
	id := state.Characters["苏棠"].ID
	if state.Characters["赵掌柜"].LifeState != "ALIVE" {
		t.Fatal("death keyword about a father killed the living character")
	}
	for chapter := 2; chapter <= 500; chapter++ {
		content = "林川继续赶路，夜里歇在山下。"
		changes := []LedgerChange{}
		if chapter%7 == 0 {
			name := fmt.Sprintf("过客%d", chapter)
			content = name + "向林川指明山路，随后离开。"
			c := ledgerTestChange("character", content)
			c.Character = &LedgerCharacterChange{Name: name, RoleType: ledgerTestString("PASSING"), Status: ledgerTestString("DORMANT")}
			changes = append(changes, c)
		}
		if chapter == 100 {
			content = "林川把玉佩交给苏棠。"
			c := ledgerTestChange("fact", content)
			c.Fact = &StoryFact{Entity: "玉佩", Kind: "持有者", Value: "苏棠"}
			changes = append(changes, c)
		}
		if chapter == 101 {
			content = "赵掌柜宣称玉佩已经毁掉。"
			c := ledgerTestChange("fact", content)
			c.Certainty = "claim"
			c.Fact = &StoryFact{Entity: "玉佩", Kind: "持有者", Value: "已毁", Perspective: "赵掌柜"}
			changes = append(changes, c)
		}
		if chapter == 150 {
			content = "青衣客得知神磨存在，却不知其完整功能。青衣客用铜钥匙开启石碑暗格，谜底随之揭晓。"
			c := ledgerTestChange("character", "青衣客得知神磨存在，却不知其完整功能。")
			c.Character = &LedgerCharacterChange{Name: "青衣客", KnownTruth: ledgerTestString("知晓神磨存在，不知完整功能")}
			changes = append(changes, c)
			c = ledgerTestChange("fact", "青衣客得知神磨存在，却不知其完整功能。")
			c.Fact = &StoryFact{Entity: "青衣客", Kind: "知情度:神磨", Value: "知晓存在，不知完整功能"}
			changes = append(changes, c)
			c = ledgerTestChange("seed", "青衣客用铜钥匙开启石碑暗格，谜底随之揭晓。")
			c.Seed = &LedgerSeedChange{ID: "copper_key", Status: ledgerTestString("RESOLVED")}
			changes = append(changes, c)
		}
		// Grow unrelated world state as a real long book does. It must stay
		// archived without progressively filling every chapter's prompt.
		itemName := fmt.Sprintf("信物%d", chapter)
		itemEvidence := itemName + "交给林川保管。"
		content += itemEvidence
		c := ledgerTestChange("fact", itemEvidence)
		c.Fact = &StoryFact{Entity: itemName, Kind: "持有者", Value: "林川"}
		changes = append(changes, c)
		if chapter%10 == 0 {
			clue := fmt.Sprintf("山口%d出现一枚陌生印记。", chapter)
			content += clue
			c := ledgerTestChange("seed", clue)
			c.Seed = &LedgerSeedChange{Clue: ledgerTestString(clue), RelatedEntities: []string{fmt.Sprintf("山口%d", chapter)}}
			changes = append(changes, c)
		}
		state = ledgerTestApply(t, state, chapter, content, changes...)
		// Test persisted checkpoints, not merely shared in-memory references.
		data, _ := json.Marshal(state)
		if err := json.Unmarshal(data, &state); err != nil {
			t.Fatal(err)
		}
		snapshot := projectNarrativeLedger(state, chapter+1, "")
		for name, char := range snapshot.Characters {
			if !reflect.DeepEqual(char, state.Characters[name]) {
				t.Fatalf("projection invented state for %s", name)
			}
		}
		if snapshot.Complete || len(snapshot.Changes) > 0 {
			t.Fatal("partial snapshot presented as a complete checkpoint")
		}
	}
	if len(state.Characters) != 74 {
		t.Fatalf("omitted characters disappeared: %d", len(state.Characters))
	}
	if char := state.Characters["苏棠"]; char.ID != id || char.LastAppearedChapter != 150 || char.KnownTruth != "知晓神磨存在，不知完整功能" {
		t.Fatalf("alias/history drift: %+v", char)
	}
	if len(state.Protagonist.HiddenCards) != 1 || state.Protagonist.HiddenCards[0] != "神磨" {
		t.Fatal("omitted hidden card was lost or revealed")
	}
	if state.Characters["张伯"].LifeState != "DEAD" {
		t.Fatal("death tombstone was forgotten")
	}
	bytes, _ := json.Marshal(state)
	rows := []service.StoryMemoryArchive{{ChapterNumber: 500, StateJSON: string(bytes)}}
	items := recallStoryItems(rows, "青衣客携铜钥匙去见张伯，检查玉佩。")
	joined := ""
	for _, item := range items {
		joined += item.Content + "\n"
	}
	for _, value := range []string{"不知完整功能", "DEAD", "持有者）：苏棠", "RESOLVED", "仅其说法或推测"} {
		if !strings.Contains(joined, value) {
			t.Fatalf("lost relevant constraint %q: %s", value, joined)
		}
	}
	for _, item := range items {
		if item.Name == "苏棠" && strings.Contains(item.Content, "知情度【") && item.SourceChapter != 150 {
			t.Fatal("inherited state incorrectly cited chapter 500")
		}
	}
	items = recallStoryItems(rows, "林川继续赶路")
	for _, item := range items {
		if item.Name == "copper_key" {
			t.Fatal("unrelated resolved clue occupied every chapter's context")
		}
	}
	input := ledgerExtractionContext(state, 501, "青衣客携铜钥匙回到渡口。")
	if input.Characters["苏棠"].ID != id {
		t.Fatal("old alias did not restore extraction state")
	}
	if len(input.SeedBank) == 0 || input.SeedBank[0].ID != "copper_key" || input.SeedBank[0].Status != "RESOLVED" {
		t.Fatal("relevant resolved clue omitted from extraction")
	}
	if len(state.Facts) < 500 || len(state.SeedBank) != 51 || len(input.SeedBank) > 6 {
		t.Fatal("growing history was lost or escaped seed selection limits")
	}
	prose := renderLedgerForProse(projectNarrativeLedger(state, 501, "青衣客去见张伯"), 501, "青衣客去见张伯", "林川已在山下歇息。")
	if !strings.Contains(prose, "不知完整功能") || !strings.Contains(prose, "仅可提及/回忆") || strings.Contains(prose, id) {
		t.Fatalf("prose memory lost constraints or leaked internal IDs: %s", prose)
	}
	t.Logf("500 chapters: %d canonical characters, %d facts; relevant prose memory %d characters", len(state.Characters), len(state.Facts), len([]rune(prose)))
}

func TestLedgerDeltaDeadAppearanceAndScopedScenes(t *testing.T) {
	previous := normalizeLedger(NarrativeLedger{Protagonist: ProtagonistLedger{Name: "林川"}, Characters: map[string]CharacterLedger{"张伯": {LifeState: "DEAD", Status: "EXITED", LastAppearedChapter: 5, KnownTruth: "不知神磨"}}})
	c := ledgerTestChange("character", "林川想起张伯的旧日笑容。")
	c.Scene = "MENTIONED"
	c.Character = &LedgerCharacterChange{Name: "张伯"}
	after := ledgerTestApply(t, previous, 80, c.Evidence, c)
	if after.Characters["张伯"].LastAppearedChapter != 5 || after.Characters["张伯"].LifeState != "DEAD" {
		t.Fatal("mention revived a dead character")
	}
	c.Scene = "PRESENT"
	if _, err := applyLedgerDelta(previous, LedgerDelta{SchemaVersion: 2, ChapterSummary: "笑容", Changes: []LedgerChange{c}}, 80, c.Evidence); err == nil {
		t.Fatal("dead character silently appeared alive")
	}
	c.Scene = "FLASHBACK"
	c.Character.Location = ledgerTestString("渡口")
	if _, err := applyLedgerDelta(previous, LedgerDelta{SchemaVersion: 2, ChapterSummary: "回忆", Changes: []LedgerChange{c}}, 80, c.Evidence); err == nil {
		t.Fatal("flashback overwrote today's location")
	}
	c = ledgerTestChange("character", "张伯借还魂丹复活，亲自来到渡口。")
	c.Action = "revive"
	c.Character = &LedgerCharacterChange{Name: "张伯", LifeState: ledgerTestString("ALIVE"), Location: ledgerTestString("渡口")}
	after = ledgerTestApply(t, previous, 80, c.Evidence, c)
	if after.Characters["张伯"].LifeState != "ALIVE" || after.Characters["张伯"].Status != "ACTIVE" || after.Characters["张伯"].LastAppearedChapter != 80 {
		t.Fatal("explicit revival was blocked")
	}
	if previous.Characters["张伯"].LifeState != "DEAD" {
		t.Fatal("reducer mutated previous checkpoint")
	}
}

func TestLedgerDeltaClaimCannotOverwriteConfirmedFact(t *testing.T) {
	previous := NarrativeLedger{Facts: []StoryFact{{Entity: "玉佩", Kind: "持有者", Value: "林川", Certainty: "explicit", SourceChapter: 2}}, Protagonist: ProtagonistLedger{Name: "林川"}}
	c := ledgerTestChange("fact", "苏棠听说玉佩落入敌手。")
	c.Certainty = "claim"
	c.Fact = &StoryFact{Entity: "玉佩", Kind: "持有者", Value: "敌人", Perspective: "苏棠"}
	after := ledgerTestApply(t, previous, 70, c.Evidence, c)
	if len(after.Facts) != 2 || after.Facts[0].Value != "林川" || after.Facts[0].SourceChapter != 2 {
		t.Fatalf("rumor contaminated ownership: %+v", after.Facts)
	}
	bytes, _ := json.Marshal(after)
	items := recallStoryItems([]service.StoryMemoryArchive{{ChapterNumber: 70, StateJSON: string(bytes)}}, "玉佩")
	sortRecalledStoryItems(items, "玉佩")
	if len(items) != 2 || !strings.Contains(items[0].Content, "林川") {
		t.Fatal("rumor outranked confirmed state")
	}
	c.Scene = "DREAM"
	c.Certainty = "explicit"
	c.Fact.Perspective = "苏棠"
	after = ledgerTestApply(t, previous, 71, c.Evidence, c)
	if after.Facts[0].Value != "林川" || after.Facts[1].Scene != "DREAM" {
		t.Fatal("dream became world state")
	}
}

func TestLedgerDeltaFlashbackCannotResolveCurrentSeed(t *testing.T) {
	previous := NarrativeLedger{Protagonist: ProtagonistLedger{Name: "林川"}, SeedBank: []SeedLedger{{ID: "key", Clue: "铜钥匙来历", Status: "PENDING", PlantedChapter: 2}}}
	evidence := "林川想起旧梦中铜钥匙的谜底已经揭开。"
	change := ledgerTestChange("seed", evidence)
	change.Scene = "FLASHBACK"
	change.Seed = &LedgerSeedChange{ID: "key", Status: ledgerTestString("RESOLVED")}
	if _, err := applyLedgerDelta(previous, LedgerDelta{SchemaVersion: 2, ChapterSummary: "林川回忆旧梦。", Changes: []LedgerChange{change}}, 80, evidence); err == nil {
		t.Fatal("flashback resolved a currently unexplained seed")
	}
	change = ledgerTestChange("fact", evidence)
	change.Scene = "FLASHBACK"
	change.Fact = &StoryFact{Entity: "铜钥匙", Kind: "梦中来历", Value: "在旧梦中揭开谜底", Perspective: "林川"}
	after := ledgerTestApply(t, previous, 80, evidence, change)
	if after.SeedBank[0].Status != "PENDING" || len(after.Facts) != 1 || after.Facts[0].Scene != "FLASHBACK" || after.Facts[0].Certainty != "claim" {
		t.Fatal("scoped observation contaminated the current seed state")
	}
}

func TestLedgerDeltaCanonicalizesAliasesInOperationOrder(t *testing.T) {
	before := normalizeLedger(NarrativeLedger{Protagonist: ProtagonistLedger{Name: "林川"}, Characters: map[string]CharacterLedger{"苏棠": {}}, Facts: []StoryFact{{Entity: "苏棠", Kind: "知情度:神磨", Value: "不知存在", Certainty: "explicit", SourceChapter: 1}}})
	content := "青衣客就是苏棠。青衣客得知神磨存在。苏棠随后得知神磨的完整功能。"
	alias := ledgerTestChange("character", "青衣客就是苏棠。")
	alias.Scene = "MENTIONED"
	alias.Character = &LedgerCharacterChange{Name: "苏棠", Aliases: []string{"青衣客"}}
	first := ledgerTestChange("fact", "青衣客得知神磨存在。")
	first.Fact = &StoryFact{Entity: "青衣客", Kind: "知情度:神磨", Value: "已知存在"}
	last := ledgerTestChange("fact", "苏棠随后得知神磨的完整功能。")
	last.Fact = &StoryFact{Entity: "苏棠", Kind: "知情度:神磨", Value: "已知完整功能"}
	for _, changes := range [][]LedgerChange{{first, alias}, {first, last, alias}, {alias, first, last}} {
		after := ledgerTestApply(t, before, 10, content, changes...)
		want := "已知存在"
		if len(changes) == 3 {
			want = "已知完整功能"
		}
		if len(after.Facts) != 1 || after.Facts[0].Entity != "苏棠" || after.Facts[0].Value != want || after.Facts[0].SourceChapter != 10 {
			t.Fatalf("alias produced competing or out-of-order facts: %+v", after.Facts)
		}
		if after.Characters["苏棠"].ID != before.Characters["苏棠"].ID || after.Characters["苏棠"].LastAppearedChapter != 0 {
			t.Fatal("identity revelation invented a current appearance")
		}
	}
}

func TestLedgerDeltaScopedObserverAndMentionDefaults(t *testing.T) {
	before := NarrativeLedger{Protagonist: ProtagonistLedger{Name: "林川"}}
	change := ledgerTestChange("fact", "林川梦见玉佩落入敌手。")
	change.Fact = &StoryFact{Entity: "玉佩", Kind: "持有者", Value: "敌人"}
	for _, scene := range []string{"DREAM", "FLASHBACK"} {
		change.Scene = scene
		if _, err := applyLedgerDelta(before, LedgerDelta{SchemaVersion: 2, ChapterSummary: "回忆或梦境", Changes: []LedgerChange{change}}, 10, change.Evidence); err == nil {
			t.Fatal("scoped information without an observer was accepted")
		}
	}
	change = ledgerTestChange("character", "林川提到苏棠，未说她身在何处。")
	change.Scene = "MENTIONED"
	change.Character = &LedgerCharacterChange{Name: "苏棠"}
	after := ledgerTestApply(t, before, 10, change.Evidence, change)
	char := after.Characters["苏棠"]
	if char.Status != "" || char.LifeState != "UNKNOWN" || char.LastAppearedChapter != 0 || char.Location != "" {
		t.Fatalf("mere mention invented present state: %+v", char)
	}
	change.Evidence = "苏 棠来到\n渡口。"
	change.Scene = "PRESENT"
	delta := LedgerDelta{SchemaVersion: 2, ChapterSummary: "渡口", Changes: []LedgerChange{change}}
	result, err := applyLedgerDelta(before, delta, 11, "苏棠来到\r\n渡口。")
	if err != nil || result.Changes[0].Evidence != "苏棠来到\r\n渡口。" || delta.Changes[0].Evidence != change.Evidence {
		t.Fatal("evidence normalization mutated the caller's operation log")
	}
}

func TestLedgerHiddenCardChestConsumptionKeepsOtherCardsAndRewards(t *testing.T) {
	before := NarrativeLedger{Protagonist: ProtagonistLedger{Name: "秦烈", HiddenCards: []string{"霸体杀神系统", "八品敌酋首杀宝箱"}}}
	change := ledgerTestChange("protagonist", "开启八品敌酋首杀宝箱，获得太古龙象诀和精钢陌刀锻造图纸。")
	change.Protagonist = &LedgerProtagonistChange{HiddenCards: []string{"太古龙象诀", "精钢陌刀锻造图纸"}, RemoveHiddenCards: []string{"八品敌酋首杀宝箱"}}
	after := ledgerTestApply(t, before, 3, change.Evidence, change)
	want := []string{"霸体杀神系统", "太古龙象诀", "精钢陌刀锻造图纸"}
	check := func(ledger NarrativeLedger) {
		t.Helper()
		got, _ := json.Marshal(ledger.Protagonist.HiddenCards)
		expected, _ := json.Marshal(want)
		if string(got) != string(expected) {
			t.Fatalf("consumption lost unrelated cards or rewards: %s, want %s", got, expected)
		}
	}
	check(after)
	check(ledgerTestApply(t, after, 4, "秦烈独自走出破庙。"))
}

func TestLedgerDeltaHiddenCardsRequireExplicitRemoval(t *testing.T) {
	before := NarrativeLedger{Protagonist: ProtagonistLedger{Name: "林川", HiddenCards: []string{"神磨", "一次性符箓"}}}
	after := ledgerTestApply(t, before, 2, "林川沿山路前行。")
	if len(after.Protagonist.HiddenCards) != 2 {
		t.Fatal("omission removed hidden cards")
	}
	c := ledgerTestChange("protagonist", "林川当众显露神磨，用尽最后一张符箓。")
	c.Protagonist = &LedgerProtagonistChange{RevealHiddenCards: []string{"神磨"}, RemoveHiddenCards: []string{"一次性符箓"}}
	after = ledgerTestApply(t, after, 3, c.Evidence, c)
	if len(after.Protagonist.HiddenCards) != 0 || len(after.Protagonist.RevealedSkills) != 1 || after.Protagonist.RevealedSkills[0] != "神磨" {
		t.Fatal("explicit reveal/consumption not reflected")
	}
	c.Protagonist.RevealHiddenCards = []string{"模型杜撰底牌"}
	if _, err := applyLedgerDelta(before, LedgerDelta{SchemaVersion: 2, ChapterSummary: "揭露", Changes: []LedgerChange{c}}, 3, c.Evidence); err == nil {
		t.Fatal("unknown hidden card was revealed")
	}
}

func TestLedgerDeltaValidationIsAtomicAndAcceptsNoChanges(t *testing.T) {
	before := normalizeLedger(NarrativeLedger{Protagonist: ProtagonistLedger{Name: "林川"}, Characters: map[string]CharacterLedger{"苏棠": {KnownTruth: "不知神磨"}}})
	original, _ := json.Marshal(before)
	valid := ledgerTestChange("character", "苏棠来到渡口。")
	valid.Character = &LedgerCharacterChange{Name: "苏棠", Location: ledgerTestString("渡口")}
	invalid := valid
	invalid.Character = &LedgerCharacterChange{Name: "苏棠", LifeState: ledgerTestString("INVALID")}
	// A single invalid item in a multi-item batch is isolated and skipped so it
	// never corrupts state or blocks the chapter.
	partial, err := applyLedgerDelta(before, LedgerDelta{SchemaVersion: 2, ChapterSummary: "渡口", Changes: []LedgerChange{valid, invalid}}, 8, valid.Evidence)
	if err != nil {
		t.Fatalf("expected valid item to commit while skipping invalid item: %v", err)
	}
	if partial.Characters["苏棠"].Location != "渡口" || partial.Characters["苏棠"].LifeState != "ALIVE" {
		t.Fatalf("invalid item corrupted state or valid item was lost: %+v", partial.Characters["苏棠"])
	}
	// An all-invalid batch must still fail atomically without mutating prior state.
	if _, err := applyLedgerDelta(before, LedgerDelta{SchemaVersion: 2, ChapterSummary: "渡口", Changes: []LedgerChange{invalid}}, 8, valid.Evidence); err == nil {
		t.Fatal("all-invalid batch accepted")
	}
	after, _ := json.Marshal(before)
	if string(original) != string(after) {
		t.Fatal("failed batch partially mutated prior state")
	}
	for _, raw := range []string{"", "{}", `{"schemaVersion":2,"chapterSummary":"日常"}`, `{"schemaVersion":2,"chapterSummary":"日常","changes":null}`, `{"schemaVersion":3,"chapterSummary":"日常","changes":[]}`, `{"schemaVersion":2,"chapterSummary":"日常","changes":[],"characters":{}}`} {
		if _, err := reduceNarrativeLedgerResult(before, raw, 8, "日常", "苏棠来到渡口。"); err == nil {
			t.Fatalf("invalid delta accepted: %s", raw)
		}
	}
	ledgerTestApply(t, before, 8, "风吹过院墙。")
	valid.Character = &LedgerCharacterChange{ID: "invented_id", Name: "苏棠"}
	if _, err := applyLedgerDelta(before, LedgerDelta{SchemaVersion: 2, ChapterSummary: "渡口", Changes: []LedgerChange{valid}}, 8, valid.Evidence); err == nil {
		t.Fatal("mismatched ID accepted")
	}
}

func TestLedgerDeltaKeepsWholeBatchWithNonContiguousCrisisExcerpt(t *testing.T) {
	previous := normalizeLedger(NarrativeLedger{
		Protagonist: ProtagonistLedger{Name: "秦烈"},
		Crises:      []CrisisLedger{{ID: "cavalry", Description: "骑兵围攻", Status: "OPEN", Urgency: "HIGH"}},
	})
	content := "三名精骑倒地。秦烈提锤守住巷口。剩下的骑兵掉头逃跑。"
	fact := ledgerTestChange("fact", "秦烈提锤守住巷口！")
	fact.Fact = &StoryFact{Entity: "秦烈", Kind: "位置", Value: "巷口"}
	crisis := ledgerTestChange("crisis", "三名精骑倒地。……剩下的骑兵掉头逃跑。")
	crisis.Crisis = &LedgerCrisisChange{ID: "cavalry", Status: ledgerTestString("RESOLVED")}
	after := ledgerTestApply(t, previous, 3, content, fact, crisis)
	if len(after.Facts) != 1 || len(after.Changes) != 2 || after.Crises[0].Status != "RESOLVED" || after.Crises[0].Evidence != crisis.Evidence || after.Crises[0].LastChangedChapter != 3 || after.Facts[0].Evidence != fact.Evidence || after.SourceHash != service.ContentHash(content) {
		t.Fatalf("excerpt differences rejected or partially applied the batch: %+v", after)
	}
	if previous.Crises[0].Status != "OPEN" || len(previous.Facts) != 0 {
		t.Fatal("excerpt handling mutated the previous checkpoint")
	}
}

func TestLedgerMemorySyncKeepsAuthoritativeProtagonistOnNameNoise(t *testing.T) {
	previous := normalizeLedger(NarrativeLedger{
		Protagonist: ProtagonistLedger{Name: "白静", HiddenCards: []string{"未公开底牌"}},
		Characters:  map[string]CharacterLedger{},
	})
	change := ledgerTestChange("protagonist", "白静走进院门。")
	wrongName := "白雪"
	change.Protagonist = &LedgerProtagonistChange{Name: &wrongName, PublicIdentity: ledgerTestString("药铺掌柜")}
	after, err := applyLedgerDelta(previous, LedgerDelta{SchemaVersion: 2, ChapterSummary: "进入院门", Changes: []LedgerChange{change}}, 2, change.Evidence)
	if err != nil {
		t.Fatalf("name noise should not fail memory sync: %v", err)
	}
	if after.Protagonist.Name != "白静" || after.Protagonist.PublicIdentity != "药铺掌柜" {
		t.Fatalf("authoritative protagonist was not preserved: %+v", after.Protagonist)
	}
}

func TestLegacyLedgerMissingProtagonistKeepsPrevious(t *testing.T) {
	previous := NarrativeLedger{Protagonist: ProtagonistLedger{Name: "白静"}, Characters: map[string]CharacterLedger{}}
	after, err := reduceNarrativeLedgerResult(previous, `{"characters":{},"facts":[]}`, 2, "第二章", "院门外下起了雨。")
	if err != nil {
		t.Fatalf("missing protagonist should mean unchanged: %v", err)
	}
	if after.Protagonist.Name != "白静" {
		t.Fatalf("previous protagonist was lost: %+v", after.Protagonist)
	}
}

func TestLedgerProjectionUrgencyAndCompleteCheckpointRecall(t *testing.T) {
	state := NarrativeLedger{SchemaVersion: 2, Complete: true, Protagonist: ProtagonistLedger{Name: "林川"}, VolumeAnchors: []string{"已被撤销"}}
	for i := 0; i < 20; i++ {
		state.Crises = append(state.Crises, CrisisLedger{ID: fmt.Sprintf("low%d", i), Description: "远处的旧矛盾", Urgency: "LOW", Status: "OPEN"})
	}
	state.Crises = append(state.Crises, CrisisLedger{ID: "urgent", Description: "今夜敌军攻城", Urgency: "HIGH", Status: "OPEN"})
	before, _ := json.Marshal(state)
	projection := projectNarrativeLedger(state, 400, "")
	if len(projection.Crises) != 3 || projection.Crises[0].ID != "urgent" {
		t.Fatal("late urgent crisis lost to array slicing")
	}
	c := ledgerTestChange("anchor", "旧消息被证实是假情报。")
	c.Action = "retract"
	c.Text = "已被撤销"
	state = ledgerTestApply(t, state, 400, c.Evidence, c)
	after, _ := json.Marshal(state)
	items := recallStoryItems([]service.StoryMemoryArchive{{ChapterNumber: 1, StateJSON: string(before)}, {ChapterNumber: 400, StateJSON: string(after)}}, "已被撤销")
	if len(items) != 0 {
		t.Fatalf("old anchor resurfaced after retraction: %+v", items)
	}
	if len(state.Crises) != 21 {
		t.Fatal("projection pruned canonical crisis history")
	}
}

func TestLedgerLegacyCompatibilityPreservesUnmentionedState(t *testing.T) {
	previous := NarrativeLedger{Protagonist: ProtagonistLedger{Name: "林川", HiddenCards: []string{"神磨"}}, Characters: map[string]CharacterLedger{"赵掌柜": {KnownTruth: "不知神磨", LifeState: "ALIVE", Status: "ACTIVE"}}, Crises: []CrisisLedger{{ID: "old", Description: "尚待履行的约定", Status: "OPEN"}}, Facts: []StoryFact{{Entity: "玉佩", Kind: "持有者", Value: "林川", Certainty: "explicit"}}}
	raw := `{"protagonist":{"name":"林川","hiddenCards":[]},"characters":{"赵掌柜":{"attitude":"为战死的父亲报仇","lastAppearedChapter":9}},"crises":[],"facts":[{"entity":"玉佩","kind":"持有者","value":"敌人","certainty":"claim","evidence":"他声称玉佩在敌人手里。"}]}`
	after, err := reduceNarrativeLedgerResult(previous, raw, 9, "旧格式", "赵掌柜为战死的父亲报仇。他声称玉佩在敌人手里。")
	if err != nil {
		t.Fatal(err)
	}
	if after.Characters["赵掌柜"].LifeState != "ALIVE" || after.Characters["赵掌柜"].KnownTruth != "不知神磨" || len(after.Protagonist.HiddenCards) != 1 || len(after.Crises) != 1 || len(after.Facts) != 2 {
		t.Fatalf("legacy state drift: %+v", after)
	}
}

func TestLedgerAuthorOverridePreservesMetadataAndExplicitDeletions(t *testing.T) {
	previous := normalizeLedger(NarrativeLedger{Protagonist: ProtagonistLedger{Name: "林川", HiddenCards: []string{"神磨"}}, Characters: map[string]CharacterLedger{"苏棠": {Aliases: []string{"青衣客"}, KnownTruth: "不知神磨", LifeState: "ALIVE"}, "张伯": {LifeState: "DEAD", Status: "EXITED"}}, Crises: []CrisisLedger{{ID: "visible", Status: "OPEN"}, {ID: "archived", Status: "OPEN"}}, VolumeAnchors: []string{"显示锚点", "未显示锚点"}, Facts: []StoryFact{{Entity: "苏棠", Kind: "知情度:神磨", Value: "不知", Certainty: "explicit"}}})
	visible := cloneNarrativeLedger(previous)
	visible.Crises = visible.Crises[:1]
	visible.VolumeAnchors = visible.VolumeAnchors[:1]
	current := cloneNarrativeLedger(visible)
	current.Crises = []CrisisLedger{}
	current.VolumeAnchors = []string{}
	current.Protagonist.HiddenCards = []string{}
	// Match the old UI, which rebuilds edited character objects from form fields.
	current.Characters["苏棠"] = CharacterLedger{KnownTruth: "已知神磨", Status: "ACTIVE"}
	current.Characters["张伯"] = CharacterLedger{Status: "ACTIVE"}
	archive := mergeAuthorLedgerOverride(previous, visible, current, 10, "作者改稿。")
	if archive.Characters["苏棠"].ID != previous.Characters["苏棠"].ID || len(archive.Characters["苏棠"].Aliases) != 1 {
		t.Fatal("UI edit dropped identity metadata")
	}
	if archive.Characters["张伯"].LifeState != "ALIVE" {
		t.Fatal("author could not override extracted death")
	}
	if len(archive.Protagonist.HiddenCards) != 0 || len(archive.VolumeAnchors) != 1 || archive.VolumeAnchors[0] != "未显示锚点" || len(archive.Crises) != 1 || archive.Crises[0].ID != "archived" {
		t.Fatal("author deletion ignored or erased unshown history")
	}
	if archive.Facts[0].Certainty != "author_override" || archive.Facts[0].Value != "已知神磨" {
		t.Fatal("old fact contradicted author correction")
	}
	projection := projectNarrativeLedger(archive, 11, "苏棠")
	if !reflect.DeepEqual(projection.Characters["苏棠"], archive.Characters["苏棠"]) {
		t.Fatal("manual archive and snapshot diverged")
	}
}

func TestLedgerAuthorEditDoesNotConfirmUnchangedClaims(t *testing.T) {
	claim := StoryFact{Entity: "玉佩", Kind: "持有者", Value: "敌人", Certainty: "claim", Perspective: "苏棠", SourceChapter: 3, Evidence: "苏棠声称玉佩在敌人手里。"}
	before := normalizeLedger(NarrativeLedger{SchemaVersion: 2, Protagonist: ProtagonistLedger{Name: "林川"}, Characters: map[string]CharacterLedger{"苏棠": {KnownTruth: "不知神磨"}}, Facts: []StoryFact{claim}})
	visible := cloneNarrativeLedger(before)
	current := cloneNarrativeLedger(visible)
	char := current.Characters["苏棠"]
	char.Attitude = "愿意合作"
	current.Characters["苏棠"] = char
	after := mergeAuthorLedgerOverride(before, visible, current, 10, "作者改稿。")
	if len(after.Facts) != 1 || !reflect.DeepEqual(after.Facts[0], claim) {
		t.Fatal("editing a character promoted an unchanged rumor to world truth")
	}
	current.Facts[0].Value = "城主"
	after = mergeAuthorLedgerOverride(before, visible, current, 10, "作者改稿。")
	if len(after.Facts) != 1 || after.Facts[0].Certainty != "claim" || after.Facts[0].Perspective != "苏棠" || after.Facts[0].Value != "城主" {
		t.Fatal("editing a claim confirmed the statement's truth")
	}
	before.Facts = []StoryFact{{Entity: "苏棠", Aliases: []string{"凶手"}, Kind: "身份", Value: "涉嫌行凶", Certainty: "claim", Perspective: "赵掌柜"}}
	if normalized := normalizeLedger(before); len(normalized.Characters["苏棠"].Aliases) != 0 {
		t.Fatal("a claim's search alias became confirmed character identity")
	}
}

func TestLedgerAuthorKnowledgeCorrectionRetainsOtherSecrets(t *testing.T) {
	otherSecret := StoryFact{Entity: "苏棠", Kind: "知情度:玉佩来历", Value: "不知道玉佩来自皇室", Certainty: "explicit", SourceChapter: 2, Evidence: "苏棠不知道玉佩的真正来历。"}
	rumor := StoryFact{Entity: "苏棠", Kind: "知情度:神磨", Value: "声称了解全部功能", Certainty: "claim", Perspective: "苏棠", SourceChapter: 3, Evidence: "苏棠说自己已经知道神磨的一切。"}
	previous := normalizeLedger(NarrativeLedger{Protagonist: ProtagonistLedger{Name: "林川"}, Characters: map[string]CharacterLedger{"苏棠": {KnownTruth: "不知神磨，也不知道玉佩来历"}}, Facts: []StoryFact{{Entity: "苏棠", Kind: "知情度:神磨", Value: "不知存在", Certainty: "explicit", SourceChapter: 1}, otherSecret, rumor}})
	visible := cloneNarrativeLedger(previous)
	current := cloneNarrativeLedger(visible)
	char := current.Characters["苏棠"]
	char.KnownTruth = "知道神磨存在，尚不知完整功能"
	current.Characters["苏棠"] = char
	after := mergeAuthorLedgerOverride(previous, visible, current, 10, "作者改稿。")
	var corrected bool
	for _, fact := range after.Facts {
		switch storyFactKey(fact) {
		case storyFactKey(otherSecret):
			if !reflect.DeepEqual(fact, otherSecret) {
				t.Fatal("correcting one secret overwrote another secret's knowledge boundary")
			}
		case storyFactKey(rumor):
			if !reflect.DeepEqual(fact, rumor) {
				t.Fatal("author summary correction confirmed or changed an existing claim")
			}
		default:
			corrected = fact.Certainty == "author_override" && fact.Value == char.KnownTruth && fact.SourceChapter == 10
		}
	}
	if !corrected || len(after.Facts) != 3 {
		t.Fatal("the explicitly corrected secret did not reach the complete archive")
	}
}

func TestLedgerDefaultPromptUsesDeltaAndCompleteProse(t *testing.T) {
	h := &CompatHandler{}
	content := "开场。" + strings.Repeat("正文。", 22000) + "终场重要事实。"
	prompt := h.buildNarrativeLedgerRollPrompt(`{"protagonist":{"name":"林川"}}`, 300, "终场", content)
	for _, required := range []string{"\"schemaVersion\":2", "省略=保留旧值", "终场重要事实。", "第 300 章"} {
		if !strings.Contains(prompt, required) {
			t.Fatalf("prompt missing %s", required)
		}
	}
	if strings.Contains(prompt, "{{chapter_content}}") {
		t.Fatal("prompt placeholders not rendered")
	}
}

func TestLedgerPromptUpgradePreservesCustomTemplates(t *testing.T) {
	v1, v2 := service.DefaultNarrativeLedgerRollPromptV1(), service.DefaultNarrativeLedgerRollPromptV2()
	if selected := selectLedgerRollTemplate(v1, v2); selected != v2 {
		t.Fatal("old installed default prevented upgrade to v2")
	}
	if selected := selectLedgerRollTemplate("作者自定义旧提示词", v2); !strings.HasPrefix(selected, "作者自定义旧提示词") {
		t.Fatal("custom v1 prompt replaced")
	}
	if selected := selectLedgerRollTemplate("作者自定义旧提示词", "作者自定义新版提示词"); selected != "作者自定义新版提示词" {
		t.Fatal("custom v2 prompt ignored")
	}
	if selected := selectLedgerRollTemplate(strings.ReplaceAll(v1, "\n", "\r\n"), ""); selected != v2 {
		t.Fatal("line endings misidentified default v1 as a customization")
	}
	input := `{"schemaVersion":2,"complete":false,"sourceChapter":20,"sourceHash":"saved-prose-hash","protagonist":{"name":"林川","hiddenCards":["神磨"]},"characters":{},"changes":[]}`
	prompt := renderNarrativeLedgerRollPrompt("作者旧规则\n<历史>{{previous_ledger_json}}</历史>", v2, input, 21, "渡口", "林川来到渡口。")
	history := strings.Split(strings.Split(prompt, "<历史>")[1], "</历史>")[0]
	if strings.Contains(history, "schemaVersion") || strings.Contains(history, "sourceHash") || strings.Contains(history, "changes") || !strings.Contains(history, "神磨") {
		t.Fatal("legacy template received incompatible metadata or lost its history")
	}
}
