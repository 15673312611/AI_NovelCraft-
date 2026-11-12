package handlers

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"novel-backend-go/internal/service"
)

type LedgerReadRecord struct {
	ID              string          `json:"id"`
	Entity          string          `json:"entity,omitempty"`
	Slot            string          `json:"slot"`
	Value           string          `json:"value"`
	Condition       string          `json:"condition,omitempty"`
	MemoryType      string          `json:"memoryType"`
	Persistence     string          `json:"persistence"`
	RelatedEntities []string        `json:"relatedEntities,omitempty"`
	Relation        *LedgerRelation `json:"relation,omitempty"`
	Status          string          `json:"status,omitempty"`
	Certainty       string          `json:"certainty,omitempty"`
	Perspective     string          `json:"perspective,omitempty"`
	SourceChapter   int             `json:"sourceChapter"`
	SourceHash      string          `json:"sourceHash,omitempty"`
	IndexValue      string          `json:"indexValue,omitempty"`
	SourceIDs       []string        `json:"sourceIds,omitempty"`
	Evidence        string          `json:"-"`
}

func (record LedgerReadRecord) revision() string {
	raw, _ := json.Marshal(record)
	return service.ContentHash(string(raw))
}

func (record LedgerReadRecord) protected() bool {
	return record.Slot == "character" || record.Condition != "" || record.Persistence == "PERSISTENT" || record.Perspective != "" || enumLedgerValue(record.Certainty, "claim", "inferred") || enumLedgerValue(record.MemoryType, "STATE", "CONSTRAINT", "ANCHOR", "LEGACY")
}

func ledgerReadRecords(archive NarrativeLedger, policy service.LedgerPolicy) []LedgerReadRecord {
	ledger := normalizeLedger(archive)
	_ = canonicalizeLedgerFacts(&ledger)
	normalizeLedgerEntities(&ledger)
	records := []LedgerReadRecord{}
	add := func(record LedgerReadRecord) {
		if record.MemoryType == "" {
			record.MemoryType = "LEGACY"
		}
		if record.Persistence == "" {
			record.Persistence = "UNKNOWN"
		}
		if record.SourceChapter <= 0 {
			record.SourceChapter = ledger.SourceChapter
		}
		for i, entity := range record.RelatedEntities {
			record.RelatedEntities[i] = ledgerEntityName(ledger, entity)
		}
		records = append(records, record)
	}
	for _, name := range sortedLedgerCharacters(ledger, "") {
		char := ledger.Characters[name]
		add(LedgerReadRecord{ID: char.ID, Entity: name, Slot: "character", Value: characterLedgerText(name, char), MemoryType: "STATE", Persistence: "PERSISTENT", RelatedEntities: []string{name}, SourceChapter: max(char.LastChangedChapter, char.LastAppearedChapter), Evidence: char.Evidence})
	}
	for _, fact := range ledger.Facts {
		if fact.Removed {
			continue
		}
		record := LedgerReadRecord{ID: fact.ID, Entity: fact.Entity, Slot: factSlot(fact), Value: ledgerFactText(fact), Condition: fact.Condition, MemoryType: fact.MemoryType, Persistence: fact.Persistence, RelatedEntities: ledgerStrings([]string{fact.Entity}, fact.RelatedEntities), Relation: fact.Relation, Certainty: fact.Certainty, Perspective: fact.Perspective, SourceChapter: fact.SourceChapter, SourceHash: fact.SourceHash, IndexValue: fact.IndexValue, Evidence: fact.Evidence}
		for _, rule := range policy.Slots {
			if rule.Prefix == "" || !strings.HasPrefix(record.Slot, rule.Prefix) {
				continue
			}
			if record.MemoryType == "" {
				record.MemoryType = rule.MemoryType
			}
			if record.Persistence == "" {
				record.Persistence = rule.Persistence
			}
		}
		if record.Relation != nil {
			record.RelatedEntities = ledgerStrings(record.RelatedEntities, []string{record.Relation.Subject, record.Relation.Object})
		}
		add(record)
	}
	for _, crisis := range ledger.Crises {
		status := firstNonBlankString(crisis.Status, "OPEN")
		add(LedgerReadRecord{ID: crisis.ID, Slot: "crisis", Value: fmt.Sprintf("危机：%s；状态：%s；紧迫度：%s", crisis.Description, status, crisis.Urgency), MemoryType: "CONSTRAINT", Persistence: map[bool]string{true: "PERSISTENT", false: "RESOLVED"}[status == "OPEN"], RelatedEntities: crisis.RelatedEntities, Status: status, SourceChapter: max(crisis.LastChangedChapter, crisis.IntroducedChapter), Evidence: crisis.Evidence})
	}
	for _, seed := range ledger.SeedBank {
		active := enumLedgerValue(seed.Status, "PENDING", "ACTIVATED")
		add(LedgerReadRecord{ID: seed.ID, Slot: "seed", Value: fmt.Sprintf("线索：%s；状态：%s；最初埋设：第%d章", seed.Clue, seed.Status, seed.PlantedChapter), MemoryType: "CONSTRAINT", Persistence: map[bool]string{true: "PERSISTENT", false: "RESOLVED"}[active], RelatedEntities: seed.RelatedEntities, Status: seed.Status, SourceChapter: max(seed.LastChangedChapter, seed.PlantedChapter), Evidence: seed.Evidence})
	}
	for _, anchor := range ledger.VolumeAnchors {
		add(LedgerReadRecord{ID: stableLedgerID("anchor", anchor), Slot: "anchor", Value: anchor, MemoryType: "ANCHOR", Persistence: "PERSISTENT"})
	}
	for _, event := range ledger.RecentMilestones {
		add(LedgerReadRecord{ID: stableLedgerID("milestone", event), Slot: "milestone", Value: event, MemoryType: "EVENT", Persistence: "EPISODIC"})
	}
	sort.Slice(records, func(i, j int) bool { return records[i].ID < records[j].ID })
	return records
}
