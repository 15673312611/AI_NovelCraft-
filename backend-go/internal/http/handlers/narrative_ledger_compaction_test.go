package handlers

import (
	"encoding/json"
	"strings"
	"testing"

	"novel-backend-go/internal/service"
)

// This is a deterministic fake model response, never a provider call. Fictional
// classifications live in fixtures/tests rather than the business selector.
func compactionTestResponse(records []LedgerReadRecord, groups ...ledgerHistoryGroup) ledgerCompactionView {
	view := ledgerCompactionView{Groups: groups}
	for _, record := range records {
		kind, persistence := record.MemoryType, record.Persistence
		if kind == "LEGACY" {
			kind = "CONSTRAINT"
		}
		if persistence == "UNKNOWN" {
			persistence = "PERSISTENT"
			if kind == "EVENT" {
				persistence = "EPISODIC"
			}
		}
		view.Annotations = append(view.Annotations, ledgerRecordAnnotation{ID: record.ID, MemoryType: kind, Persistence: persistence, RelatedEntities: record.RelatedEntities, Relation: record.Relation, IndexValue: firstNonBlankString(record.IndexValue, record.Value)})
	}
	return view
}

func decodeCompactionTest(t *testing.T, records []LedgerReadRecord, ledger NarrativeLedger, view ledgerCompactionView) ledgerCompactionView {
	t.Helper()
	raw, _ := json.Marshal(view)
	decoded, err := decodeLedgerCompaction(string(raw), records, ledger.Entities)
	if err != nil {
		t.Fatal(err)
	}
	return decoded
}

func TestLedgerAICompactionPreservesConstraintsAndInvalidatesChangedSources(t *testing.T) {
	ledger, _ := orbitalLedgerFixture(t)
	policy := service.DefaultLedgerPolicy() // no book-specific prefix rules needed
	records := ledgerReadRecords(ledger, policy)
	response := compactionTestResponse(records, ledgerHistoryGroup{SourceIDs: []string{"f_event1", "f_event2"}, Summary: "Rhea traversed the relay with a false transponder and paid the ion toll."})
	view := decodeCompactionTest(t, records, ledger, response)
	compacted := applyLedgerCompaction(records, view)
	if len(compacted) != len(records)-1 {
		t.Fatalf("ordinary history not merged: %d -> %d", len(records), len(compacted))
	}
	byID := map[string]LedgerReadRecord{}
	for _, record := range compacted {
		byID[record.ID] = record
	}
	for _, record := range records {
		if record.ID == "f_event1" || record.ID == "f_event2" {
			continue
		}
		next, ok := byID[record.ID]
		if !ok || record.Value != next.Value || record.Condition != next.Condition || record.Certainty != next.Certainty || record.Perspective != next.Perspective || record.SourceChapter != next.SourceChapter || record.SourceHash != next.SourceHash {
			t.Fatalf("protected original changed: %s", record.ID)
		}
	}
	if byID["f_legacy"].MemoryType != "CONSTRAINT" || byID["f_legacy"].Persistence != "PERSISTENT" {
		t.Fatal("AI did not migrate old metadata")
	}
	for i := range records {
		if records[i].ID == "f_event1" {
			records[i].Value = "Author correction: Rhea never crossed this relay."
		}
	}
	updated := applyLedgerCompaction(records, view)
	joined, _ := json.Marshal(updated)
	if !strings.Contains(string(joined), "Author correction") || strings.Contains(string(joined), response.Groups[0].Summary) {
		t.Fatal("stale summary overrode changed original")
	}
	if len(updated) != len(records) {
		t.Fatal("invalid group failed to restore all original sources")
	}
}

func TestLedgerAICompactionRejectsUnsafeOrIncompleteOutput(t *testing.T) {
	ledger, policy := orbitalLedgerFixture(t)
	records := ledgerReadRecords(ledger, policy)
	tests := []struct {
		name string
		edit func(*ledgerCompactionView)
	}{
		{"missing-source", func(v *ledgerCompactionView) { v.Annotations = v.Annotations[1:] }},
		{"duplicate-source", func(v *ledgerCompactionView) { v.Annotations[1] = v.Annotations[0] }},
		{"unknown-source", func(v *ledgerCompactionView) { v.Annotations[0].ID = "invented" }},
		{"summarize-condition", func(v *ledgerCompactionView) {
			v.Groups = []ledgerHistoryGroup{{SourceIDs: []string{"f_neural"}, Summary: "recovered"}}
		}},
		{"summarize-open", func(v *ledgerCompactionView) {
			v.Groups = []ledgerHistoryGroup{{SourceIDs: []string{"c_coolant"}, Summary: "done"}}
		}},
		{"unknown-entity", func(v *ledgerCompactionView) { v.Annotations[0].RelatedEntities = []string{"invented entity"} }},
		{"invented-holder", func(v *ledgerCompactionView) {
			for i := range v.Annotations {
				if v.Annotations[i].ID == "f_holder" {
					v.Annotations[i].Relation = &LedgerRelation{Type: "POSSESSION", Subject: "Rhea", Object: "Helix Module"}
				}
			}
		}},
		{"double-group", func(v *ledgerCompactionView) {
			v.Groups = []ledgerHistoryGroup{{SourceIDs: []string{"f_event1"}, Summary: "one"}, {SourceIDs: []string{"f_event1"}, Summary: "two"}}
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			view := compactionTestResponse(records)
			test.edit(&view)
			raw, _ := json.Marshal(view)
			if _, err := decodeLedgerCompaction(string(raw), records, ledger.Entities); err == nil {
				t.Fatal("unsafe output accepted")
			}
		})
	}
	// Scoped testimony must never be flattened into an unqualified event summary.
	for i := range records {
		if records[i].ID == "f_event1" {
			records[i].Certainty, records[i].Perspective = "claim", "Mira"
		}
	}
	view := compactionTestResponse(records, ledgerHistoryGroup{SourceIDs: []string{"f_event1"}, Summary: "Confirmed relay crossing."})
	raw, _ := json.Marshal(view)
	if _, err := decodeLedgerCompaction(string(raw), records, ledger.Entities); err == nil {
		t.Fatal("claim scope disappeared into factual summary")
	}
}

func TestLedgerCompactionKeepsEstablishedClassificationsWhenAIChangesThem(t *testing.T) {
	ledger, policy := orbitalLedgerFixture(t)
	records := ledgerReadRecords(ledger, policy)
	response := compactionTestResponse(records)
	for i := range response.Annotations {
		switch response.Annotations[i].ID {
		case "f_neural":
			response.Annotations[i].MemoryType = "EVENT"
			response.Annotations[i].Persistence = "EPISODIC"
		case "s_blackbox":
			response.Annotations[i].Persistence = "RESOLVED"
		}
	}
	view := decodeCompactionTest(t, records, ledger, response)
	for _, annotation := range view.Annotations {
		switch annotation.ID {
		case "f_neural":
			if annotation.MemoryType != "CONSTRAINT" || annotation.Persistence != "PERSISTENT" {
				t.Fatalf("established constraint classification changed: %+v", annotation)
			}
		case "s_blackbox":
			if annotation.Persistence != "PERSISTENT" {
				t.Fatalf("open clue persistence changed: %+v", annotation)
			}
		}
	}
	unsafe := response
	unsafe.Groups = []ledgerHistoryGroup{{SourceIDs: []string{"f_neural"}, Summary: "Rhea recovered."}}
	raw, _ := json.Marshal(unsafe)
	if _, err := decodeLedgerCompaction(string(raw), records, ledger.Entities); err == nil {
		t.Fatal("compaction grouped an established persistent constraint after restoring its source classification")
	}
}

func TestLedgerAICompactionReusesPriorViewWithFlatProvenance(t *testing.T) {
	ledger, policy := orbitalLedgerFixture(t)
	records := ledgerReadRecords(ledger, policy)
	previous := decodeCompactionTest(t, records, ledger, compactionTestResponse(records, ledgerHistoryGroup{SourceIDs: []string{"f_event1", "f_event2"}, Summary: "Rhea crossed the relay and paid its toll."}))
	inputs := applyLedgerCompaction(records, previous)
	newRecord := LedgerReadRecord{ID: "new_event", Entity: "Rhea", Slot: "route/new", Value: "Rhea completed a later transfer.", MemoryType: "EVENT", Persistence: "EPISODIC", Certainty: "explicit", RelatedEntities: []string{"Rhea"}, SourceChapter: 10}
	records, inputs = append(records, newRecord), append(inputs, newRecord)
	ids := []string{"new_event"}
	for _, record := range inputs {
		if len(record.SourceIDs) > 0 {
			ids = append(ids, record.ID)
		}
	}
	next := decodeCompactionTest(t, inputs, ledger, compactionTestResponse(inputs, ledgerHistoryGroup{SourceIDs: ids, Summary: "Rhea crossed the relay, paid the toll and completed the later transfer."}))
	rebased, err := rebaseLedgerCompaction(records, inputs, previous, next, ledger.Entities)
	if err != nil {
		t.Fatal(err)
	}
	if len(rebased.Annotations) != len(records) || len(rebased.Groups) != 1 || strings.Join(rebased.Groups[0].SourceIDs, ",") != "f_event1,f_event2,new_event" {
		t.Fatalf("source chain was not flattened: %+v", rebased.Groups)
	}
	final := applyLedgerCompaction(records, rebased)
	if len(final) != len(records)-2 {
		t.Fatal("next batch re-expanded old history")
	}
	// Retaining a previous summary without re-merging it is also valid.
	unchanged := decodeCompactionTest(t, inputs, ledger, compactionTestResponse(inputs))
	kept, err := rebaseLedgerCompaction(records, inputs, previous, unchanged, ledger.Entities)
	if err != nil || len(kept.Groups) != 1 || kept.Groups[0].Summary != previous.Groups[0].Summary {
		t.Fatalf("valid previous summary lost: %v", err)
	}
}

func TestLedgerCompactionIncrementalAnnotationsAndSlotSupersede(t *testing.T) {
	ledger := normalizeLedger(NarrativeLedger{
		SchemaVersion: 2, Complete: true, SourceChapter: 12,
		Protagonist: ProtagonistLedger{Name: "林川"},
		Characters: map[string]CharacterLedger{
			"王二": {ID: "char_wang", LifeState: "ALIVE", Status: "ACTIVE", Location: "外市", LastAppearedChapter: 12},
		},
		Facts: []StoryFact{
			{ID: "f_old_injury", Entity: "王二", Kind: "伤势", Value: "左腿扭伤", Certainty: "explicit", MemoryType: "STATE", Persistence: "PERSISTENT", SourceChapter: 5},
			{ID: "f_temp_coat", Entity: "王二", Kind: "穿着", Value: "披着湿雨衣", Certainty: "explicit", MemoryType: "STATE", Persistence: "PERSISTENT", SourceChapter: 5},
			{ID: "f_cond", Entity: "林川", Kind: "毒素", Value: "寒毒未清", Condition: "遇寒发作", Certainty: "explicit", MemoryType: "CONSTRAINT", Persistence: "PERSISTENT", SourceChapter: 5},
		},
		Crises: []CrisisLedger{{ID: "c_open", Description: "隔离棚失窃", Status: "OPEN", Urgency: "HIGH", IntroducedChapter: 5}},
	})
	policy := service.DefaultLedgerPolicy()
	rawRecords := ledgerReadRecords(ledger, policy)
	previous := decodeCompactionTest(t, rawRecords, ledger, compactionTestResponse(rawRecords))

	// Chapter 12 adds a newer healed-leg fact under a slightly different slot name.
	ledger.Facts = append(ledger.Facts, StoryFact{
		ID: "f_new_healed", Entity: "王二", Kind: "身体状态", Value: "左腿伤势已完全痊愈", Certainty: "explicit", MemoryType: "STATE", Persistence: "PERSISTENT", SourceChapter: 12,
	})
	ledger.Facts = append(ledger.Facts, StoryFact{
		ID: "f_claim_healed", Entity: "王二", Kind: "伤势", Value: "自称痊愈", Certainty: "claim", Perspective: "王二", MemoryType: "STATE", Persistence: "PERSISTENT", SourceChapter: 12,
	})
	nextRaw := ledgerReadRecords(ledger, policy)
	inputs := applyLedgerCompaction(nextRaw, previous)
	pending, unchanged := splitCompactionInputs(nextRaw, inputs, previous)

	// Only the 2 brand-new records should need annotations; the 4 unchanged records stay in unchangedContext.
	if len(pending) != 2 || len(unchanged) < 4 {
		t.Fatalf("incremental split did not skip unchanged records: pending=%d unchanged=%d", len(pending), len(unchanged))
	}

	// Simulate an incremental AI response returning annotations ONLY for pending records,
	// plus superseded entries (including one unsafe attempt against f_cond and one claim-supersedes-explicit attempt).
	deltaResp := ledgerCompactionView{
		Annotations: []ledgerRecordAnnotation{
			{ID: "f_new_healed", MemoryType: "STATE", Persistence: "PERSISTENT", RelatedEntities: []string{"王二"}, IndexValue: "左腿伤势已完全痊愈"},
			{ID: "f_claim_healed", MemoryType: "STATE", Persistence: "PERSISTENT", RelatedEntities: []string{"王二"}, IndexValue: "王二自称痊愈"},
		},
		Superseded: []ledgerSupersededRecord{
			{ID: "f_old_injury", ReplacedByID: "f_new_healed", Reason: "第12章已痊愈，同义旧槽位退场"},
			{ID: "f_temp_coat", Reason: "临时穿着已过时"},
			{ID: "f_cond", Reason: "试图非法淘汰带条件约束"},
			{ID: "c_open", Reason: "试图非法淘汰未决危机"},
			{ID: "f_old_injury", ReplacedByID: "f_claim_healed", Reason: "重复且为claim"},
		},
	}
	rawJSON, _ := json.Marshal(deltaResp)
	decoded, err := decodeLedgerCompactionDelta(string(rawJSON), inputs, pending, previous, ledger.Entities)
	if err != nil {
		t.Fatalf("incremental decode failed: %v", err)
	}
	rebased, err := rebaseLedgerCompaction(nextRaw, inputs, previous, decoded, ledger.Entities)
	if err != nil {
		t.Fatalf("rebase failed: %v", err)
	}
	compacted := applyLedgerCompaction(nextRaw, rebased)
	byID := map[string]LedgerReadRecord{}
	for _, r := range compacted {
		byID[r.ID] = r
	}
	if _, exists := byID["f_old_injury"]; exists {
		t.Fatal("superseded duplicate slot remained active")
	}
	if _, exists := byID["f_new_healed"]; !exists {
		t.Fatal("replacement fact missing")
	}
	if byID["f_temp_coat"].Persistence != "RESOLVED" {
		t.Fatalf("retired fact did not transition to RESOLVED: %+v", byID["f_temp_coat"])
	}
	if byID["f_cond"].Persistence != "PERSISTENT" || byID["c_open"].Persistence != "PERSISTENT" {
		t.Fatal("protected constraint or open crisis was illegally retired")
	}

	// If the author later edits f_old_injury, SourceRevisions must automatically invalidate the supersede.
	for i := range nextRaw {
		if nextRaw[i].ID == "f_old_injury" {
			nextRaw[i].Value = "作者修正：左腿伤势复发"
		}
	}
	restored := applyLedgerCompaction(nextRaw, rebased)
	foundEdited := false
	for _, r := range restored {
		if r.ID == "f_old_injury" && strings.Contains(r.Value, "作者修正") {
			foundEdited = true
		}
	}
	if !foundEdited {
		t.Fatal("author edit did not invalidate superseded cache")
	}
}
