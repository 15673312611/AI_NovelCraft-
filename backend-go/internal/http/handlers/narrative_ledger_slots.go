package handlers

import "strings"

// Slot names are opaque book data. No semantic aliases live in code.
func canonicalLedgerKind(kind string) string { return strings.TrimSpace(kind) }

func inheritLedgerFactMetadata(prior StoryFact, fact StoryFact) StoryFact {
	fact.Aliases = ledgerStrings(prior.Aliases, fact.Aliases)
	if fact.ID == "" {
		fact.ID = prior.ID
	}
	if fact.Slot == "" {
		fact.Slot = prior.Slot
	}
	if fact.Persistence == "" {
		fact.Persistence = prior.Persistence
	}
	if fact.Relation == nil {
		fact.Relation = prior.Relation
	}
	if fact.IndexValue == "" && fact.Value == prior.Value {
		fact.IndexValue = prior.IndexValue
	}
	if fact.MemoryType == "" {
		fact.MemoryType = prior.MemoryType
	}
	// Older/custom extractors omit this field. Preserve its constraint; an
	// actual release uses the explicit clearCondition operation.
	if fact.Condition == "" {
		fact.Condition = prior.Condition
	}
	if fact.RelatedEntities == nil {
		fact.RelatedEntities = prior.RelatedEntities
	}
	return fact
}

func ledgerFactText(fact StoryFact) string {
	text := fact.Entity + "（" + fact.Kind + "）：" + fact.Value + "；证据性质：" + fact.Certainty
	switch fact.MemoryType {
	case "STATE":
		text += "；当前状态"
	case "EVENT":
		text += "；历史经过（不自动延续为现状）"
	case "CONSTRAINT":
		text += "；持续约束"
	case "ANCHOR":
		text += "；连续性锚点"
	}
	if fact.Condition != "" {
		text += "；适用条件：" + fact.Condition
	}
	if fact.Certainty == "claim" || fact.Certainty == "inferred" {
		text += "；说话人/观察者：" + fact.Perspective + "（仅其说法或推测，不能当作已证实世界事实）"
	}
	if fact.Scene == "FLASHBACK" || fact.Scene == "DREAM" {
		text += "；信息场景：" + fact.Scene + "（不能覆盖当前状态）"
	}
	return text
}
