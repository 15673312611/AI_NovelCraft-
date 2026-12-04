package handlers

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"unicode/utf8"

	"novel-backend-go/internal/service"
)

func orbitalLedgerFixture(t *testing.T) (NarrativeLedger, service.LedgerPolicy) {
	t.Helper()
	raw, err := os.ReadFile("testdata/ledger_orbital_fixture.json")
	if err != nil {
		t.Fatal(err)
	}
	var ledger NarrativeLedger
	if err := json.Unmarshal(raw, &ledger); err != nil {
		t.Fatal(err)
	}
	policy := service.DefaultLedgerPolicy()
	raw, err = os.ReadFile("testdata/ledger_orbital_policy.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &policy); err != nil {
		t.Fatal(err)
	}
	return normalizeLedger(ledger), policy
}

func TestStructuredLedgerCrossGenreConstraintCoverage(t *testing.T) {
	ledger, policy := orbitalLedgerFixture(t)
	query := "Rhea and Kaito inspect the Helix Module at Nacre Station and replay Mira's recorded message."
	raw, _ := json.Marshal(ledger)
	old := renderLedgerForProse(projectNarrativeLedger(ledger, 9, query), 9, query, "")
	for _, item := range recallStoryItems([]service.StoryMemoryArchive{{ChapterNumber: 8, StateJSON: string(raw)}}, query) {
		old += "\n" + renderProseMemoryItem(item)
	}
	brief := compileStructuredProseLedger(ledger, 9, query, policy, policy.Budget("writing"), nil, false)
	current := brief.text()
	checks := []struct{ id, category, text string }{
		{"char_mira", "生死", "生死【DEAD】"},
		{"f_neural", "伤势/能力限制", ledger.Facts[0].Value},
		{"f_neural/condition", "生效条件", ledger.Facts[0].Condition},
		{"f_holder", "持有物", "Helix Module（cargo/custodian）：Kaito"},
		{"f_seal", "持有物限制", ledger.Facts[2].Value},
		{"f_secret", "知情关系", ledger.Facts[3].Value},
		{"f_claim", "人物说法", ledger.Facts[4].Value},
		{"f_claim/scope", "说法归属", "说话人/观察者：Mira"},
		{"f_legacy", "未履行承诺", ledger.Facts[5].Value},
		{"c_coolant", "未结危机", ledger.Crises[0].Description},
		{"s_blackbox", "未结线索", ledger.SeedBank[0].Clue},
		{"s_signal", "已结状态", ledger.SeedBank[1].Clue},
		{"death_anchor", "连续性锚点", ledger.VolumeAnchors[0]},
	}
	var report strings.Builder
	report.WriteString("# 跨题材账本约束验收\n\n科幻虚构书 fixture；人物、地点、能力和槽位均来自测试数据。使用同一份有效账本，分别编译旧核心账本＋历史召回、新结构读取链路。业务代码无题材配置改动；前缀规则来自 fixture JSON。\n\n| 来源 ID | 约束 | 旧链路 | 新链路 | 缺失原因 |\n|---|---|---|---|---|\n")
	for _, check := range checks {
		oldHas, newHas := strings.Contains(old, check.text), strings.Contains(current, check.text)
		fmt.Fprintf(&report, "| %s | %s | %t | %t | %s |\n", check.id, check.category, oldHas, newHas, map[bool]string{true: "无", false: "测试失败"}[newHas])
		if !oldHas || !newHas {
			t.Errorf("constraint %s coverage: old=%t new=%t", check.id, oldHas, newHas)
		}
	}
	fmt.Fprintf(&report, "\n参考字符量：旧链路 %d，新链路 %d。fixture 很短，新链路增加结构与范围说明后可能更长；通过条件是约束完整，缩减比例不参与判定。\n", utf8.RuneCountInString(old), utf8.RuneCountInString(current))
	t.Log(report.String())
	if path := os.Getenv("LEDGER_ACCEPTANCE_REPORT"); path != "" {
		if err := os.WriteFile(path, []byte(report.String()), 0600); err != nil {
			t.Fatal(err)
		}
	}
	// A different query uses only book aliases; the same compiler must work.
	aliases := compileStructuredProseLedger(ledger, 9, "R-7 asks Pilot K to bring HMX.", policy, policy.Budget("writing"), nil, false).text()
	for _, id := range []int{0, 1, 2, 3, 5} {
		if !strings.Contains(aliases, ledger.Facts[id].Value) {
			t.Errorf("alias query lost fact %s", ledger.Facts[id].ID)
		}
	}
	// Merely appearing in a past event does not recall that person's biography.
	if strings.Contains(aliases, ledger.Facts[6].Value) || strings.Contains(aliases, ledger.Facts[7].Value) {
		t.Fatal("old events expanded with character name")
	}
	after, _ := json.Marshal(ledger)
	if string(raw) != string(after) {
		t.Fatal("context compilation mutated archive")
	}
}

func TestLedgerIDScopeSlotsAndItemAliases(t *testing.T) {
	ledger, _ := orbitalLedgerFixture(t)
	change := ledgerTestChange("fact", "Pilot K passes HMX to Rhea.")
	change.Fact = &StoryFact{ID: "f_holder", Entity: "HMX", Slot: "cargo/custodian", Value: "Rhea", Relation: &LedgerRelation{Type: "POSSESSION", Subject: "Rhea", Object: "Helix Module"}}
	change.PreviousValue = ledgerTestString("Kaito")
	updated := ledgerTestApply(t, ledger, 9, change.Evidence, change)
	found := false
	for _, fact := range updated.Facts {
		if fact.ID == "f_holder" {
			found = fact.Entity == "Helix Module" && fact.Value == "Rhea"
		}
	}
	if !found || len(updated.Facts) != len(ledger.Facts) {
		t.Fatal("item alias created a duplicate slot")
	}
	change.Certainty = "claim"
	change.Fact.Perspective = "Kaito"
	if _, err := applyLedgerDelta(ledger, LedgerDelta{SchemaVersion: 2, ChapterSummary: "A claim", Changes: []LedgerChange{change}}, 9, change.Evidence); err == nil {
		t.Fatal("existing world fact ID was reused as a character claim")
	}
	// Similar words have no program meaning: only an explicit stable slot merges.
	separate := NarrativeLedger{Facts: []StoryFact{{Entity: "X", Kind: "当前持有者", Value: "A", Certainty: "explicit"}, {Entity: "X", Kind: "现持有者", Value: "B", Certainty: "explicit"}}}
	if err := canonicalizeLedgerFacts(&separate); err != nil || len(separate.Facts) != 2 {
		t.Fatal("semantic slot mapping reintroduced")
	}
	legacy := NarrativeLedger{Protagonist: ProtagonistLedger{Name: "Rhea"}, Facts: []StoryFact{{Entity: "unknown cargo", Kind: "old-slot", Value: "Rhea", Certainty: "explicit"}}}
	if !strings.Contains(compileProseLedger(legacy, 9, "Rhea moves.").text(), "unknown cargo") {
		t.Fatal("unannotated legacy ownership disappeared before AI migration")
	}
}

func TestLedgerFullKeyIndexContainsAllKeysWithoutCompleteRecords(t *testing.T) {
	ledger, _ := orbitalLedgerFixture(t)
	ledger.Facts[0].Evidence = strings.Repeat("PRIVATE EVIDENCE", 100)
	ledger.Facts[6].Removed = true
	index := buildLedgerKeyIndex(ledger)
	keys := map[string]bool{}
	for _, entry := range index.Entries {
		if entry.ID == "" {
			t.Fatal("empty key")
		}
		keys[entry.ID] = true
	}
	for _, fact := range ledger.Facts {
		if !keys[fact.ID] {
			t.Fatalf("full index omitted %s", fact.ID)
		}
	}
	raw, _ := json.Marshal(index)
	if strings.Contains(string(raw), "PRIVATE EVIDENCE") || strings.Contains(string(raw), "sourceHash") || strings.Contains(string(raw), "relatedEntities") {
		t.Fatal("key index expanded into complete archive records")
	}
	if !strings.Contains(string(raw), "claim:Mira") || !strings.Contains(string(raw), "[REMOVED]") {
		t.Fatal("index lost scope or removal marker")
	}
}

func TestLedgerCustomLegacyTemplatePreservesStructureAndFactMetadata(t *testing.T) {
	ledger, _ := orbitalLedgerFixture(t)
	raw := `{"protagonist":{"name":"Rhea"},"facts":[{"entity":"Helix Module","kind":"cargo/custodian","value":"Kaito","certainty":"explicit"}]}`
	updated, err := reduceNarrativeLedgerResult(ledger, raw, 9, "Dock", "Rhea waits at the dock while Kaito retains custody.")
	if err != nil {
		t.Fatal(err)
	}
	if updated.Entities["Helix Module"].ID != "entity_helix" || !containsLedgerString(updated.Entities["Helix Module"].Aliases, "HMX") || len(updated.EndScenes) != 1 || updated.EndScenes[0].SourceChapter != 8 {
		t.Fatal("old template erased alias registry or falsely advanced the scene")
	}
	found := false
	for _, fact := range updated.Facts {
		if fact.ID == "f_holder" {
			found = fact.Relation != nil && fact.Persistence == "PERSISTENT" && fact.SourceChapter == 6
		}
	}
	if !found {
		t.Fatal("old template erased structured holder metadata or original source")
	}
	claim := NarrativeLedger{Facts: []StoryFact{{Entity: "Unknown Object", Aliases: []string{"HMX"}, Kind: "label", Value: "claimed identity", Certainty: "claim", Perspective: "Mira"}}, Entities: ledger.Entities}
	claim = normalizeLedger(claim)
	if containsLedgerString(claim.Entities["Unknown Object"].Aliases, "HMX") {
		t.Fatal("claimed alias silently became confirmed entity identity")
	}
}

func TestLedgerExtractionIndexPrunesColdRecordsAndMapsShortIDs(t *testing.T) {
	ledger := normalizeLedger(NarrativeLedger{
		SchemaVersion: 2, Complete: true, SourceChapter: 100,
		Protagonist: ProtagonistLedger{Name: "林川", PublicIdentity: "散修", HiddenCards: []string{"神磨"}},
		Characters: map[string]CharacterLedger{
			"苏棠": {ID: "char_sutang_real", RoleType: "CORE", LifeState: "ALIVE", Status: "ACTIVE", Location: "渡口", LastAppearedChapter: 99},
			"张伯": {ID: "char_zhang_real", RoleType: "PASSING", LifeState: "DEAD", Status: "EXITED", LastAppearedChapter: 5},
			"路人": {ID: "char_passer_real", RoleType: "PASSING", LifeState: "ALIVE", Status: "DORMANT", LastAppearedChapter: 10},
		},
		Facts: []StoryFact{
			{ID: "fact_jade_real", Entity: "玉佩", Kind: "持有者", Value: "林川", Certainty: "explicit", MemoryType: "STATE", Persistence: "PERSISTENT", SourceChapter: 10},
			{ID: "fact_old_dup", Entity: "林川", Kind: "旧伤", Value: "微伤", Certainty: "explicit", MemoryType: "STATE", Persistence: "PERSISTENT", SourceChapter: 3},
		},
		Crises: []CrisisLedger{
			{ID: "crisis_open_real", Description: "黑衣人追杀", Status: "OPEN", Urgency: "HIGH", IntroducedChapter: 90},
			{ID: "crisis_closed_real", Description: "很久以前的饥荒", Status: "RESOLVED", Urgency: "LOW", IntroducedChapter: 2},
		},
	})
	for i := 1; i <= 150; i++ {
		ledger.Facts = append(ledger.Facts, StoryFact{
			ID: fmt.Sprintf("fact_evt_%d", i), Entity: "路人", Kind: fmt.Sprintf("经过:%d", i), Value: fmt.Sprintf("路人在驿站%d喝茶", i),
			Certainty: "explicit", MemoryType: "EVENT", Persistence: "EPISODIC", SourceChapter: i % 80,
		})
	}
	rawRecords := ledgerReadRecords(ledger, service.DefaultLedgerPolicy())
	compaction := ledgerCompactionView{
		Superseded:      []ledgerSupersededRecord{{ID: "fact_old_dup", ReplacedByID: "fact_jade_real"}},
		SourceRevisions: map[string]string{},
	}
	for _, r := range rawRecords {
		compaction.SourceRevisions[r.ID] = r.revision()
	}

	prose := "苏棠提到已故的张伯，林川把玉佩交给苏棠，并彻底击退了黑衣人追杀。"
	index, shortToReal := buildLedgerExtractionIndex(ledger, prose, &compaction)

	// 150 unrelated cold events, closed crisis, dormant passerby, and superseded fact should be pruned!
	if len(index.Entries) > 15 {
		t.Fatalf("cold records were not pruned from extraction index: got %d entries", len(index.Entries))
	}

	// Find short IDs for 苏棠, 张伯, fact_jade_real, and crisis_open_real.
	var suShort, zhangShort, jadeShort, crisisShort string
	for shortID, realID := range shortToReal {
		switch realID {
		case "char_sutang_real":
			suShort = shortID
		case "char_zhang_real":
			zhangShort = shortID
		case "fact_jade_real":
			jadeShort = shortID
		case "crisis_open_real":
			crisisShort = shortID
		}
	}
	if suShort == "" || zhangShort == "" || jadeShort == "" || crisisShort == "" {
		t.Fatalf("missing expected short IDs: su=%q zhang=%q jade=%q crisis=%q", suShort, zhangShort, jadeShort, crisisShort)
	}

	// Model responds using short IDs (including a /location suffix slip on character ID).
	raw := fmt.Sprintf(`{"schemaVersion":2,"chapterSummary":"玉佩转交苏棠，追杀危机解除。","changes":[
		{"type":"character","scene":"PRESENT","certainty":"explicit","character":{"id":"%s/location","location":"城南"}},
		{"type":"fact","scene":"PRESENT","certainty":"explicit","fact":{"id":"%s","entity":"玉佩","kind":"持有者","value":"苏棠"}},
		{"type":"crisis","scene":"PRESENT","certainty":"explicit","crisis":{"id":"%s","status":"RESOLVED"}}
	]}`, suShort, jadeShort, crisisShort)
	updated, err := reduceNarrativeLedgerResultWithIDMap(ledger, raw, 101, "反击", prose, shortToReal)
	if err != nil {
		t.Fatalf("short ID round-trip failed: %v", err)
	}
	if updated.Characters["苏棠"].Location != "城南" || updated.Characters["苏棠"].ID != "char_sutang_real" {
		t.Fatalf("character short ID did not update canonical character: %+v", updated.Characters["苏棠"])
	}
	foundJade := false
	for _, f := range updated.Facts {
		if f.ID == "fact_jade_real" && f.Value == "苏棠" {
			foundJade = true
		}
	}
	if !foundJade {
		t.Fatalf("fact short ID did not update canonical fact")
	}
	if updated.Crises[0].Status != "RESOLVED" || updated.Crises[0].ID != "crisis_open_real" {
		t.Fatalf("crisis short ID did not resolve canonical crisis: %+v", updated.Crises[0])
	}
}
