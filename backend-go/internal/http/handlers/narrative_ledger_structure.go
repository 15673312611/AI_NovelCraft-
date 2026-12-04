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
			continue
		}
		name := ledgerEntityName(*ledger, entity.Name)
		if entity.ID != "" {
			for _, prior := range ledger.Entities {
				if prior.ID == entity.ID {
					name = prior.Name
					break
				}
			}
		}
		prior := ledger.Entities[name]
		conflict := false
		for other, existing := range ledger.Entities {
			if other == name {
				continue
			}
			for _, alias := range ledgerStrings([]string{entity.Name}, entity.Aliases) {
				if alias == existing.Name || containsLedgerString(existing.Aliases, alias) {
					conflict = true
					break
				}
			}
			if conflict {
				break
			}
		}
		if conflict {
			continue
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
	cleaned := make([]LedgerEndScene, 0, len(scenes))
	for i, scene := range scenes {
		scene.ID = strings.TrimSpace(scene.ID)
		if scene.ID == "" || seen[scene.ID] {
			scene.ID = fmt.Sprintf("scene_%d_%d", chapter, i+1)
		}
		seen[scene.ID] = true
		scene.SourceChapter = chapter
		present := make([]string, 0, len(scene.PresentEntities))
		for _, entity := range scene.PresentEntities {
			if name := ledgerEntityName(ledger, entity); name != "" {
				present = append(present, name)
			}
		}
		scene.PresentEntities = ledgerStrings(present)
		cleaned = append(cleaned, scene)
	}
	return cleaned, nil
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

// buildLedgerExtractionIndex constructs a compact, active-first key index for
// single-chapter extraction. Active states/constraints are always included;
// cold/resolved/old episodic records are included only when mentioned in the
// chapter prose. Every real hash ID is aliased to a short human/LLM-friendly
// reference code (C1, E1, F1, R1, S1, A1, M1) to cut tokens and eliminate ID
// copy errors; shortToReal maps them back before reduction.
func buildLedgerExtractionIndex(archive NarrativeLedger, content string, compaction *ledgerCompactionView) (LedgerKeyIndex, map[string]string) {
	ledger := normalizeLedger(archive)
	_ = canonicalizeLedgerFacts(&ledger)
	normalizeLedgerEntities(&ledger)

	policy := service.DefaultLedgerPolicy()
	rawRecords := ledgerReadRecords(ledger, policy)
	rawRevisions := make(map[string]string, len(rawRecords))
	for _, r := range rawRecords {
		rawRevisions[r.ID] = r.revision()
	}

	supersededHidden := map[string]bool{}
	retiredIDs := map[string]bool{}
	compactedIndexVal := map[string]string{}
	if compaction != nil {
		for _, ann := range compaction.Annotations {
			if compaction.SourceRevisions[ann.ID] != "" && compaction.SourceRevisions[ann.ID] == rawRevisions[ann.ID] && strings.TrimSpace(ann.IndexValue) != "" {
				compactedIndexVal[ann.ID] = ann.IndexValue
			}
		}
		for _, sup := range compaction.Superseded {
			if compaction.SourceRevisions[sup.ID] != "" && compaction.SourceRevisions[sup.ID] == rawRevisions[sup.ID] {
				if sup.ReplacedByID != "" {
					supersededHidden[sup.ID] = true
				} else {
					retiredIDs[sup.ID] = true
				}
			}
		}
	}

	query := expandLedgerQuery(ledger, content)
	shortToReal := map[string]string{}
	realToShort := map[string]string{}
	assign := func(prefix, realID string) string {
		if existing, ok := realToShort[realID]; ok {
			return existing
		}
		n := 1
		for {
			candidate := fmt.Sprintf("%s%d", prefix, n)
			if _, used := shortToReal[candidate]; !used {
				shortToReal[candidate] = realID
				realToShort[realID] = candidate
				return candidate
			}
			n++
		}
	}

	index := LedgerKeyIndex{Entities: []LedgerEntity{}, Entries: []LedgerKeyEntry{}}
	includedEntities := map[string]bool{}
	if ledger.Protagonist.Name != "" {
		includedEntities[ledger.Protagonist.Name] = true
		index.Entries = append(index.Entries, LedgerKeyEntry{
			ID:           "protagonist",
			Slot:         "protagonist",
			CurrentValue: ledger.Protagonist.Name + "；" + ledger.Protagonist.PublicIdentity,
		})
	}
	if len(ledger.Protagonist.RevealedSkills) > 0 {
		index.Entries = append(index.Entries, LedgerKeyEntry{
			ID:           "protagonist/revealedSkills",
			Slot:         "protagonist/revealedSkills",
			CurrentValue: strings.Join(ledger.Protagonist.RevealedSkills, "、"),
		})
	}
	if len(ledger.Protagonist.HiddenCards) > 0 {
		index.Entries = append(index.Entries, LedgerKeyEntry{
			ID:           "protagonist/hiddenCards",
			Slot:         "protagonist/hiddenCards",
			CurrentValue: strings.Join(ledger.Protagonist.HiddenCards, "、"),
		})
	}

	// 1. Characters: active/core/recent or mentioned in this chapter (including DEAD).
	for _, name := range sortedLedgerCharacters(ledger, query) {
		char := ledger.Characters[name]
		mentioned := characterMatches(query, name, char)
		active := char.LifeState != "DEAD" && char.Status != "EXITED" && (char.RoleType == "CORE" || char.LastAppearedChapter >= ledger.SourceChapter-20 || char.LastAppearedChapter == 0)
		if !active && !mentioned {
			continue
		}
		shortID := assign("C", char.ID)
		includedEntities[name] = true
		parts := []string{}
		if char.LifeState != "" && char.LifeState != "UNKNOWN" {
			parts = append(parts, char.LifeState)
		}
		if char.Status != "" {
			parts = append(parts, char.Status)
		}
		if char.Location != "" {
			parts = append(parts, "位置:"+char.Location)
		}
		if char.Attitude != "" {
			parts = append(parts, "态度:"+truncateRunes(char.Attitude, 80))
		}
		if char.KnownTruth != "" {
			parts = append(parts, "知情:"+truncateRunes(char.KnownTruth, 100))
		}
		if len(parts) > 0 {
			index.Entries = append(index.Entries, LedgerKeyEntry{
				ID:           shortID,
				Slot:         "character/" + name,
				CurrentValue: strings.Join(parts, "；"),
			})
		}
	}

	// 2. Facts: all active non-superseded/non-retired facts, plus cold facts referenced in prose.
	for _, fact := range ledger.Facts {
		if supersededHidden[fact.ID] {
			continue
		}
		mentioned := ledgerTextMatches(query, fact.Entity, fact.Aliases) || ledgerTextMatches(query, fact.Value, fact.RelatedEntities)
		isCold := fact.Removed || retiredIDs[fact.ID] || fact.Persistence == "RESOLVED" || (fact.MemoryType == "EVENT" && fact.SourceChapter < ledger.SourceChapter-3)
		if isCold && !mentioned {
			continue
		}
		shortID := assign("F", fact.ID)
		includedEntities[fact.Entity] = true
		for _, rel := range fact.RelatedEntities {
			includedEntities[ledgerEntityName(ledger, rel)] = true
		}
		value := compactedIndexVal[fact.ID]
		if value == "" {
			value = fact.IndexValue
		}
		if value == "" {
			value = fact.Value
		}
		value = ledgerIndexValue(fact, truncateRunes(value, 140))
		if fact.Removed {
			value = "[REMOVED]"
		} else if retiredIDs[fact.ID] {
			value = "[RESOLVED] " + value
		}
		index.Entries = append(index.Entries, LedgerKeyEntry{
			ID:           shortID,
			Slot:         fact.Entity + "/" + factSlot(fact),
			CurrentValue: value,
		})
	}

	// 3. Crises: all OPEN crises + resolved crises mentioned in prose.
	for _, crisis := range ledger.Crises {
		status := firstNonBlankString(crisis.Status, "OPEN")
		mentioned := ledgerTextMatches(query, crisis.Description, append([]string{crisis.ID}, crisis.RelatedEntities...))
		if status != "OPEN" && !mentioned {
			continue
		}
		shortID := assign("R", crisis.ID)
		for _, rel := range crisis.RelatedEntities {
			includedEntities[ledgerEntityName(ledger, rel)] = true
		}
		index.Entries = append(index.Entries, LedgerKeyEntry{
			ID:           shortID,
			Slot:         "crisis/" + status,
			CurrentValue: truncateRunes(crisis.Description, 140),
		})
	}

	// 4. Seeds: all PENDING/ACTIVATED seeds + closed seeds mentioned in prose.
	for _, seed := range ledger.SeedBank {
		active := enumLedgerValue(seed.Status, "PENDING", "ACTIVATED")
		mentioned := ledgerTextMatches(query, seed.Clue, append([]string{seed.ID}, seed.RelatedEntities...))
		if !active && !mentioned {
			continue
		}
		shortID := assign("S", seed.ID)
		for _, rel := range seed.RelatedEntities {
			includedEntities[ledgerEntityName(ledger, rel)] = true
		}
		index.Entries = append(index.Entries, LedgerKeyEntry{
			ID:           shortID,
			Slot:         "seed/" + seed.Status,
			CurrentValue: truncateRunes(seed.Clue, 140),
		})
	}

	// 5. VolumeAnchors: mentioned in prose or latest 10.
	anchorStart := len(ledger.VolumeAnchors) - 10
	if anchorStart < 0 {
		anchorStart = 0
	}
	for i, anchor := range ledger.VolumeAnchors {
		if i < anchorStart && !ledgerTextMatches(query, anchor, nil) {
			continue
		}
		shortID := assign("A", stableLedgerID("anchor", anchor))
		index.Entries = append(index.Entries, LedgerKeyEntry{
			ID:           shortID,
			Slot:         "anchor",
			CurrentValue: truncateRunes(anchor, 140),
		})
	}

	// 6. RecentMilestones.
	for _, event := range ledger.RecentMilestones {
		shortID := assign("M", stableLedgerID("milestone", event))
		index.Entries = append(index.Entries, LedgerKeyEntry{
			ID:           shortID,
			Slot:         "milestone",
			CurrentValue: truncateRunes(event, 140),
		})
	}

	// 7. Entity catalog: active/referenced entities + any entity mentioned in prose.
	names := make([]string, 0, len(ledger.Entities))
	for name := range ledger.Entities {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		entity := ledger.Entities[name]
		mentioned := ledgerTextMatches(query, entity.Name, entity.Aliases)
		if !includedEntities[name] && !mentioned {
			continue
		}
		prefix := "E"
		if _, isChar := ledger.Characters[name]; isChar {
			prefix = "C"
		}
		shortID := assign(prefix, entity.ID)
		index.Entities = append(index.Entities, LedgerEntity{
			ID:      shortID,
			Name:    entity.Name,
			Aliases: entity.Aliases,
		})
	}

	return index, shortToReal
}

// resolveLedgerShortIDs maps short extraction reference IDs (C1, E1, F1, R1, S1...)
// back to canonical ledger IDs before applying a delta. Unmapped or already
// canonical IDs pass through untouched.
func resolveLedgerShortIDs(delta *LedgerDelta, shortToReal map[string]string) {
	if delta == nil || len(shortToReal) == 0 {
		return
	}
	resolve := func(value string) string {
		trimmed := strings.TrimSpace(value)
		if trimmed == "" {
			return value
		}
		if real, ok := shortToReal[trimmed]; ok {
			return real
		}
		if slash := strings.IndexByte(trimmed, '/'); slash > 0 {
			if real, ok := shortToReal[trimmed[:slash]]; ok {
				return real
			}
		}
		return value
	}
	resolveSlice := func(items []string) {
		for i := range items {
			items[i] = resolve(items[i])
		}
	}
	for i := range delta.Entities {
		delta.Entities[i].ID = resolve(delta.Entities[i].ID)
	}
	if delta.EndScenes != nil {
		scenes := *delta.EndScenes
		for i := range scenes {
			scenes[i].Location = resolve(scenes[i].Location)
			resolveSlice(scenes[i].PresentEntities)
			resolveSlice(scenes[i].OpenActionIDs)
		}
	}
	for i := range delta.Changes {
		c := &delta.Changes[i]
		if c.Character != nil {
			c.Character.ID = resolve(c.Character.ID)
		}
		if c.Fact != nil {
			c.Fact.ID = resolve(c.Fact.ID)
			c.Fact.Entity = resolve(c.Fact.Entity)
			resolveSlice(c.Fact.RelatedEntities)
			if c.Fact.Relation != nil {
				c.Fact.Relation.Subject = resolve(c.Fact.Relation.Subject)
				c.Fact.Relation.Object = resolve(c.Fact.Relation.Object)
			}
		}
		if c.Crisis != nil {
			c.Crisis.ID = resolve(c.Crisis.ID)
			resolveSlice(c.Crisis.RelatedEntities)
		}
		if c.Seed != nil {
			c.Seed.ID = resolve(c.Seed.ID)
			resolveSlice(c.Seed.RelatedEntities)
		}
	}
}
