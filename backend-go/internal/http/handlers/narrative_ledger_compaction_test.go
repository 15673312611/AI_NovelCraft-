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
		{"demote-constraint", func(v *ledgerCompactionView) {
			for i := range v.Annotations {
				if v.Annotations[i].ID == "f_neural" {
					v.Annotations[i].MemoryType = "EVENT"
				}
			}
		}},
		{"close-pending", func(v *ledgerCompactionView) {
			for i := range v.Annotations {
				if v.Annotations[i].ID == "s_blackbox" {
					v.Annotations[i].Persistence = "RESOLVED"
				}
			}
		}},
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
