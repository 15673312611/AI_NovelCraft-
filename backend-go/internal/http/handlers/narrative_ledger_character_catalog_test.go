package handlers

import (
	"encoding/json"
	"testing"
)

func TestLedgerCharacterCanUsePreviouslyRegisteredEntity(t *testing.T) {
	previous := normalizeLedger(NarrativeLedger{
		Protagonist: ProtagonistLedger{Name: "Rhea"},
		Entities: map[string]LedgerEntity{
			"Ilex": {ID: "catalog-ilex", Name: "Ilex", Aliases: []string{"Signal-Keeper"}},
		},
		Facts: []StoryFact{{Entity: "Ilex", Kind: "relay/assignment", Value: "watching the relay", Certainty: "explicit", SourceChapter: 2}},
	})
	for _, input := range []struct {
		name  string
		patch LedgerCharacterChange
	}{
		{"catalog ID and name", LedgerCharacterChange{ID: "catalog-ilex", Name: "Ilex"}},
		{"catalog ID and registered alias", LedgerCharacterChange{ID: "catalog-ilex", Name: "Signal-Keeper"}},
		{"catalog ID alone", LedgerCharacterChange{ID: "catalog-ilex"}},
		{"registered alias alone", LedgerCharacterChange{Name: "Signal-Keeper"}},
	} {
		t.Run(input.name, func(t *testing.T) {
			body := "Signal-Keeper arrived at the relay pier."
			change := ledgerTestChange("character", body)
			change.Character = &input.patch
			change.Character.Location = ledgerTestString("relay pier")
			updated, err := applyLedgerDelta(previous, LedgerDelta{SchemaVersion: 2, ChapterSummary: "The keeper arrives.", Changes: []LedgerChange{change}}, 9, body)
			if err != nil {
				t.Fatal(err)
			}
			character, ok := updated.Characters["Ilex"]
			if !ok || len(updated.Characters) != 1 || character.ID != "catalog-ilex" || character.LastAppearedChapter != 9 || character.Location != "relay pier" || !containsLedgerString(character.Aliases, "Signal-Keeper") {
				t.Fatalf("registered identity was rejected, replaced or duplicated: %+v", updated.Characters)
			}
			if updated.Entities["Ilex"].ID != "catalog-ilex" || !containsLedgerString(updated.Entities["Ilex"].Aliases, "Signal-Keeper") || updated.Facts[0].SourceChapter != 2 {
				t.Fatal("promotion changed the registered identity or prior fact provenance")
			}
		})
	}
	if len(previous.Characters) != 0 || previous.Entities["Ilex"].ID != "catalog-ilex" {
		t.Fatal("character promotion mutated the previous checkpoint")
	}
}

func TestLedgerCharacterCatalogStillRejectsConflictingIdentities(t *testing.T) {
	previous := normalizeLedger(NarrativeLedger{
		Protagonist: ProtagonistLedger{Name: "Rhea"},
		Characters:  map[string]CharacterLedger{"Rhea": {ID: "actor-rhea", LifeState: "DEAD"}},
		Entities: map[string]LedgerEntity{
			"Ilex":  {ID: "catalog-ilex", Name: "Ilex", Aliases: []string{"Signal-Keeper"}},
			"Tarek": {ID: "catalog-tarek", Name: "Tarek"},
		},
	})
	original, _ := json.Marshal(previous)
	for _, input := range []struct {
		name  string
		patch LedgerCharacterChange
	}{
		{"unknown ID", LedgerCharacterChange{ID: "invented", Name: "Ilex"}},
		{"ID and other entity name", LedgerCharacterChange{ID: "catalog-ilex", Name: "Tarek"}},
		{"ID and other character alias", LedgerCharacterChange{ID: "catalog-ilex", Name: "Ilex", Aliases: []string{"Rhea"}}},
		{"existing character ID and other entity", LedgerCharacterChange{ID: "actor-rhea", Name: "Ilex"}},
		{"absent identity", LedgerCharacterChange{ID: "missing"}},
	} {
		t.Run(input.name, func(t *testing.T) {
			body := "Rhea, Ilex and Tarek stand at the relay pier."
			change := ledgerTestChange("character", body)
			change.Character = &input.patch
			if _, err := applyLedgerDelta(previous, LedgerDelta{SchemaVersion: 2, ChapterSummary: "Conflicting identities.", Changes: []LedgerChange{change}}, 9, body); err == nil {
				t.Fatal("conflicting or invented identity was accepted")
			}
		})
	}
	change := ledgerTestChange("character", "Rhea stands at the relay pier.")
	change.Character = &LedgerCharacterChange{ID: "actor-rhea", LifeState: ledgerTestString("ALIVE")}
	if _, err := applyLedgerDelta(previous, LedgerDelta{SchemaVersion: 2, ChapterSummary: "No revival evidence.", Changes: []LedgerChange{change}}, 9, change.Evidence); err == nil {
		t.Fatal("catalog lookup bypassed the confirmed-death guard")
	}
	after, _ := json.Marshal(previous)
	if string(original) != string(after) {
		t.Fatal("rejected identity change mutated the previous checkpoint")
	}
}
