package handlers

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"novel-backend-go/internal/service"
)

// Names, aliases and slots are book data. Only relation/state enums have
// program meaning. A relation records direction without parsing natural text.
type LedgerEntity struct {
	ID      string   `json:"id,omitempty"`
	Name    string   `json:"name"`
	Aliases []string `json:"aliases,omitempty"`
}

type LedgerRelation struct {
	Type    string `json:"type"`
	Subject string `json:"subject"`
	Object  string `json:"object"`
}

type LedgerEndScene struct {
	ID              string   `json:"id"`
	Location        string   `json:"location"`
	PresentEntities []string `json:"presentEntities"`
	OpenActionIDs   []string `json:"openActionIds,omitempty"`
	SourceChapter   int      `json:"sourceChapter,omitempty"`
}

func factSlot(fact StoryFact) string {
	if fact.Slot != "" {
		return strings.TrimSpace(fact.Slot)
	}
	return strings.TrimSpace(fact.Kind)
}

func ledgerEntityName(ledger NarrativeLedger, value string) string {
	for name, char := range ledger.Characters {
		if value == name || value == char.ID || containsLedgerString(char.Aliases, value) {
			return name
		}
	}
	for _, entity := range ledger.Entities {
		if value == entity.ID || value == entity.Name || containsLedgerString(entity.Aliases, value) {
			return entity.Name
		}
	}
	return strings.TrimSpace(value)
}

func normalizeLedgerEntities(ledger *NarrativeLedger) {
	if ledger.Entities == nil {
		ledger.Entities = map[string]LedgerEntity{}
	}
	put := func(name string, aliases []string, id string) {
		name = ledgerEntityName(*ledger, name)
		if name == "" {
			return
		}
		prior := ledger.Entities[name]
		if id == "" {
			id = prior.ID
		}
		if id == "" {
			id = stableLedgerID("entity", name)
		}
		ledger.Entities[name] = LedgerEntity{ID: id, Name: name, Aliases: ledgerStrings(prior.Aliases, aliases)}
	}
	put(ledger.Protagonist.Name, nil, "")
	for name, char := range ledger.Characters {
		put(name, char.Aliases, char.ID)
	}
	for _, fact := range ledger.Facts {
		aliases := []string(nil)
		if enumLedgerValue(fact.Certainty, "explicit", "author_override") {
			aliases = fact.Aliases
		}
		put(fact.Entity, aliases, "")
		for _, name := range fact.RelatedEntities {
			put(ledgerEntityName(*ledger, name), nil, "")
		}
		if fact.Relation != nil {
			put(ledgerEntityName(*ledger, fact.Relation.Subject), nil, "")
			put(ledgerEntityName(*ledger, fact.Relation.Object), nil, "")
		}
		if fact.Perspective != "" && !strings.Contains(fact.Perspective, ":") {
			put(fact.Perspective, nil, "")
		}
	}
	for _, crisis := range ledger.Crises {
		for _, name := range crisis.RelatedEntities {
			put(ledgerEntityName(*ledger, name), nil, "")
		}
	}
	for _, seed := range ledger.SeedBank {
		for _, name := range seed.RelatedEntities {
			put(ledgerEntityName(*ledger, name), nil, "")
		}
	}
}

func ledgerIndexValue(fact StoryFact, value string) string {
	if fact.Condition != "" {
		value += "；" + fact.Condition
	}
	if fact.Certainty == "claim" || fact.Certainty == "inferred" {
		value += "；" + fact.Certainty + ":" + fact.Perspective
	}
	if fact.Scene == "DREAM" || fact.Scene == "FLASHBACK" {
		value += "；" + fact.Scene
	}
	return value
}

func applyLedgerEntities(ledger *NarrativeLedger, entities []LedgerEntity) error {
	normalizeLedgerEntities(ledger)
	for _, entity := range entities {
		if strings.TrimSpace(entity.Name) == "" {
			return fmt.Errorf("entity name missing")
		}
		name := ledgerEntityName(*ledger, entity.Name)
		if entity.ID != "" {
			found := false
			for _, prior := range ledger.Entities {
				if prior.ID == entity.ID {
					name = prior.Name
					found = true
					break
				}
			}
			if !found {
				return fmt.Errorf("unknown entity ID; new entities omit id")
			}
		}
		prior := ledger.Entities[name]
		for other, existing := range ledger.Entities {
			if other == name {
				continue
			}
			for _, alias := range ledgerStrings([]string{entity.Name}, entity.Aliases) {
				if alias == existing.Name || containsLedgerString(existing.Aliases, alias) {
					return fmt.Errorf("ambiguous entity alias %s", alias)
				}
			}
		}
		prior.Name = name
		if prior.ID == "" {
			prior.ID = stableLedgerID("entity", name)
		}
		prior.Aliases = ledgerStrings(prior.Aliases, entity.Aliases)
		if entity.Name != name {
			prior.Aliases = ledgerStrings(prior.Aliases, []string{entity.Name})
		}
		ledger.Entities[name] = prior
	}
	return nil
}

func validateLedgerFactAnnotations(fact StoryFact) error {
	if fact.Persistence != "" && !enumLedgerValue(fact.Persistence, "PERSISTENT", "EPISODIC", "RESOLVED", "UNKNOWN") {
		return fmt.Errorf("invalid fact.persistence")
	}
	if fact.Relation != nil {
		if !enumLedgerValue(fact.Relation.Type, "POSSESSION", "KNOWLEDGE", "RELATIONSHIP") || fact.Relation.Subject == "" || fact.Relation.Object == "" {
			return fmt.Errorf("invalid fact.relation")
		}
	}
	return nil
}

func validateLedgerEndScenes(ledger NarrativeLedger, scenes []LedgerEndScene, chapter int) ([]LedgerEndScene, error) {
	seen := map[string]bool{}
	for i := range scenes {
		if scenes[i].ID == "" || seen[scenes[i].ID] {
			return nil, fmt.Errorf("endScenes require distinct IDs")
		}
		seen[scenes[i].ID] = true
		scenes[i].SourceChapter = chapter
		for j, entity := range scenes[i].PresentEntities {
			name := ledgerEntityName(ledger, entity)
			if _, ok := ledger.Entities[name]; !ok {
				return nil, fmt.Errorf("unknown endScene entity %s", entity)
			}
			scenes[i].PresentEntities[j] = name
		}
	}
	return scenes, nil
}

func ledgerFactRevision(fact StoryFact) string {
	raw, _ := json.Marshal([]any{fact.ID, factSlot(fact), fact.Value, fact.Condition, fact.Certainty, fact.Perspective, fact.SourceChapter, fact.SourceHash})
	return service.ContentHash(string(raw))
}

type LedgerKeyEntry struct {
	ID           string `json:"id"`
	Slot         string `json:"slot"`
	CurrentValue string `json:"currentValue"`
}
type LedgerKeyIndex struct {
	Entities []LedgerEntity   `json:"entities"`
	Entries  []LedgerKeyEntry `json:"entries"`
}

// Include all keys, not complete archive records or evidence. New extracts
// persist a faithful one-sentence indexValue. Unannotated legacy values are
// preserved in full until AI consolidation supplies an index; no tail clipping.
func buildLedgerKeyIndex(archive NarrativeLedger) LedgerKeyIndex {
	ledger := normalizeLedger(archive)
	_ = canonicalizeLedgerFacts(&ledger)
	normalizeLedgerEntities(&ledger)
	index := LedgerKeyIndex{Entities: []LedgerEntity{}, Entries: []LedgerKeyEntry{}}
	for _, entity := range ledger.Entities {
		index.Entities = append(index.Entities, entity)
	}
	sort.Slice(index.Entities, func(i, j int) bool { return index.Entities[i].ID < index.Entities[j].ID })
	for _, fact := range ledger.Facts {
		value := fact.IndexValue
		if value == "" {
			value = fact.Value
		}
		value = ledgerIndexValue(fact, value)
		if fact.Removed {
			value = "[REMOVED]"
		}
		index.Entries = append(index.Entries, LedgerKeyEntry{ID: fact.ID, Slot: fact.Entity + "/" + factSlot(fact), CurrentValue: value})
	}
	for _, name := range sortedLedgerCharacters(ledger, "") {
		char := ledger.Characters[name]
		for _, field := range []struct{ name, value string }{{"lifeState", char.LifeState}, {"status", char.Status}, {"location", char.Location}, {"attitude", char.Attitude}, {"knownTruth", char.KnownTruth}} {
			if field.value != "" {
				index.Entries = append(index.Entries, LedgerKeyEntry{ID: char.ID + "/" + field.name, Slot: name + "/" + field.name, CurrentValue: field.value})
			}
		}
	}
	for _, crisis := range ledger.Crises {
		index.Entries = append(index.Entries, LedgerKeyEntry{ID: crisis.ID, Slot: "crisis/" + crisis.Status, CurrentValue: crisis.Description})
	}
	for _, seed := range ledger.SeedBank {
		index.Entries = append(index.Entries, LedgerKeyEntry{ID: seed.ID, Slot: "seed/" + seed.Status, CurrentValue: seed.Clue})
	}
	for _, anchor := range ledger.VolumeAnchors {
		index.Entries = append(index.Entries, LedgerKeyEntry{ID: stableLedgerID("anchor", anchor), Slot: "anchor", CurrentValue: anchor})
	}
	for _, event := range ledger.RecentMilestones {
		index.Entries = append(index.Entries, LedgerKeyEntry{ID: stableLedgerID("milestone", event), Slot: "milestone", CurrentValue: event})
	}
	index.Entries = append(index.Entries, LedgerKeyEntry{ID: "protagonist", Slot: "protagonist", CurrentValue: ledger.Protagonist.Name + "；" + ledger.Protagonist.PublicIdentity})
	for _, skill := range ledger.Protagonist.RevealedSkills {
		index.Entries = append(index.Entries, LedgerKeyEntry{ID: stableLedgerID("skill", skill), Slot: "protagonist/revealedSkills", CurrentValue: skill})
	}
	for _, card := range ledger.Protagonist.HiddenCards {
		index.Entries = append(index.Entries, LedgerKeyEntry{ID: stableLedgerID("card", card), Slot: "protagonist/hiddenCards", CurrentValue: card})
	}
	sort.Slice(index.Entries, func(i, j int) bool { return index.Entries[i].ID < index.Entries[j].ID })
	return index
}
