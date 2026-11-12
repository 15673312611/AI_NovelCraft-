package handlers

import (
	"reflect"
	"strings"

	"novel-backend-go/internal/service"
)

// The existing UI sends a partial snapshot and may omit new metadata when a
// character is edited. Preserve that metadata and unshown archived records,
// while respecting deliberate author additions, deletions and corrections.
func mergeAuthorLedgerOverride(previous, visible, current NarrativeLedger, chapter int, content string) NarrativeLedger {
	archive := normalizeLedger(previous)
	archive.Protagonist = current.Protagonist
	if archive.Protagonist.Name == "" {
		archive.Protagonist.Name = previous.Protagonist.Name
	}
	for _, fact := range current.Facts {
		unchanged := false
		for _, prior := range previous.Facts {
			if reflect.DeepEqual(prior, fact) {
				unchanged = true
				break
			}
		}
		if unchanged {
			continue
		}
		// Editing a statement's wording is not confirmation of its truth.
		if fact.Certainty != "claim" && fact.Certainty != "inferred" {
			fact.Certainty = "author_override"
		}
		fact.Evidence, fact.SourceChapter, fact.SourceHash = "作者修正", chapter, service.ContentHash(content)
		putLedgerFact(&archive, fact)
	}
	for name := range visible.Characters {
		if _, remains := current.Characters[name]; !remains {
			delete(archive.Characters, name)
			facts := []StoryFact{}
			for _, fact := range archive.Facts {
				if fact.Entity != name {
					facts = append(facts, fact)
				}
			}
			archive.Facts = facts
		}
	}
	for name, char := range current.Characters {
		prior, exists := archive.Characters[name]
		if char.ID == "" {
			char.ID = prior.ID
		}
		if char.ID == "" {
			char.ID = stableLedgerID("char", name)
		}
		if char.Aliases == nil {
			char.Aliases = prior.Aliases
		} else {
			char.Aliases = ledgerStrings(char.Aliases)
		}
		if char.LifeState == "" {
			char.LifeState = prior.LifeState
			if char.Status == "ACTIVE" && prior.LifeState == "DEAD" {
				char.LifeState = "ALIVE"
			}
			if char.LifeState == "" {
				char.LifeState = "UNKNOWN"
			}
		}
		char.LastChangedChapter, char.Evidence = prior.LastChangedChapter, prior.Evidence
		if !exists || !reflect.DeepEqual(char, prior) {
			char.LastChangedChapter, char.Evidence = chapter, "作者修正"
		}
		archive.Characters[name] = char
		if char.LifeState != prior.LifeState {
			putLedgerFact(&archive, StoryFact{Entity: name, Aliases: char.Aliases, Kind: "生死", Value: char.LifeState, Certainty: "author_override", Evidence: "作者修正", SourceChapter: chapter, SourceHash: service.ContentHash(content)})
		}
		if !exists || char.KnownTruth != prior.KnownTruth {
			for i, fact := range archive.Facts {
				secret, specific := strings.CutPrefix(fact.Kind, "知情度:")
				// The old UI edits a summary, not every independent secret.
				// Only an explicitly named secret can inherit that correction.
				if specific && (secret == "" || !strings.Contains(char.KnownTruth, secret)) {
					continue
				}
				if fact.Entity == name && (fact.Kind == "知情度" || specific) && enumLedgerValue(fact.Certainty, "explicit", "author_override") {
					archive.Facts[i].Value, archive.Facts[i].Certainty = char.KnownTruth, "author_override"
					archive.Facts[i].Evidence, archive.Facts[i].SourceChapter = "作者修正", chapter
					archive.Facts[i].SourceHash = service.ContentHash(content)
				}
			}
		}
	}
	visibleCrises, submittedCrises := map[string]bool{}, map[string]CrisisLedger{}
	for _, crisis := range visible.Crises {
		visibleCrises[crisis.ID] = true
	}
	for _, crisis := range current.Crises {
		if crisis.ID == "" {
			crisis.ID = stableLedgerID("crisis", crisis.Description)
		}
		submittedCrises[crisis.ID] = crisis
	}
	keptCrises := []CrisisLedger{}
	for _, prior := range archive.Crises {
		if submitted, ok := submittedCrises[prior.ID]; ok {
			if submitted.Status == "" {
				submitted.Status = prior.Status
			}
			if len(submitted.RelatedEntities) == 0 {
				submitted.RelatedEntities = prior.RelatedEntities
			}
			submitted.LastChangedChapter, submitted.Evidence = prior.LastChangedChapter, prior.Evidence
			if !reflect.DeepEqual(submitted, prior) {
				submitted.LastChangedChapter, submitted.Evidence = chapter, "作者修正"
			}
			keptCrises = append(keptCrises, submitted)
			delete(submittedCrises, prior.ID)
		} else if !visibleCrises[prior.ID] {
			keptCrises = append(keptCrises, prior)
		}
	}
	for _, crisis := range current.Crises {
		id := crisis.ID
		if id == "" {
			id = stableLedgerID("crisis", crisis.Description)
		}
		if added, ok := submittedCrises[id]; ok {
			if added.Status == "" {
				added.Status = "OPEN"
			}
			if added.IntroducedChapter == 0 {
				added.IntroducedChapter = chapter
			}
			added.LastChangedChapter, added.Evidence = chapter, "作者修正"
			keptCrises = append(keptCrises, added)
			delete(submittedCrises, id)
		}
	}
	archive.Crises = keptCrises
	visibleSeeds, submittedSeeds := map[string]bool{}, map[string]SeedLedger{}
	for _, seed := range visible.SeedBank {
		visibleSeeds[seed.ID] = true
	}
	for _, seed := range current.SeedBank {
		if seed.ID == "" {
			seed.ID = stableLedgerID("seed", seed.Clue)
		}
		submittedSeeds[seed.ID] = seed
	}
	keptSeeds := []SeedLedger{}
	for _, prior := range archive.SeedBank {
		if submitted, ok := submittedSeeds[prior.ID]; ok {
			if len(submitted.RelatedEntities) == 0 {
				submitted.RelatedEntities = prior.RelatedEntities
			}
			submitted.LastChangedChapter, submitted.Evidence = prior.LastChangedChapter, prior.Evidence
			if !reflect.DeepEqual(submitted, prior) {
				submitted.LastChangedChapter, submitted.Evidence = chapter, "作者修正"
			}
			keptSeeds = append(keptSeeds, submitted)
			delete(submittedSeeds, prior.ID)
		} else if !visibleSeeds[prior.ID] {
			keptSeeds = append(keptSeeds, prior)
		}
	}
	for _, seed := range current.SeedBank {
		id := seed.ID
		if id == "" {
			id = stableLedgerID("seed", seed.Clue)
		}
		if added, ok := submittedSeeds[id]; ok {
			if added.PlantedChapter == 0 {
				added.PlantedChapter = chapter
			}
			added.LastChangedChapter, added.Evidence = chapter, "作者修正"
			keptSeeds = append(keptSeeds, added)
			delete(submittedSeeds, id)
		}
	}
	archive.SeedBank = keptSeeds
	anchors := []string{}
	for _, anchor := range previous.VolumeAnchors {
		if !containsLedgerString(visible.VolumeAnchors, anchor) || containsLedgerString(current.VolumeAnchors, anchor) {
			anchors = append(anchors, anchor)
		}
	}
	archive.VolumeAnchors = ledgerStrings(anchors, current.VolumeAnchors)
	archive.RecentMilestones = ledgerStrings(current.RecentMilestones)
	archive.Milestones = ledgerStrings(archive.VolumeAnchors, archive.RecentMilestones)
	archive.SchemaVersion, archive.Complete, archive.SourceChapter, archive.SourceHash = 2, true, chapter, service.ContentHash(content)
	archive.Changes = nil
	return archive
}
