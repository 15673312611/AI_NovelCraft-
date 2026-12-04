package handlers

import (
	"fmt"
	"novel-backend-go/internal/service"
	"sort"
	"strings"
	"unicode/utf8"
)

type ProseLedgerSelectionStats struct {
	AvailableRecords int  `json:"availableRecords"`
	CandidateRecords int  `json:"candidateRecords"`
	SelectedRecords  int  `json:"selectedRecords"`
	RequiredRecords  int  `json:"requiredRecords"`
	DeferredRecords  int  `json:"deferredRecords"`
	Characters       int  `json:"characters"`
	TargetCharacters int  `json:"targetCharacters"`
	OverTarget       bool `json:"overTarget"`
}

type proseLedgerCandidate struct {
	RecalledStoryItem
	Key      string
	Required bool
}

type proseLedgerBrief struct {
	Header string
	Items  []RecalledStoryItem
	Stats  ProseLedgerSelectionStats
}

func renderProseMemoryItem(item RecalledStoryItem) string {
	text := "【历史资料：" + item.Name + "】\n"
	if item.SourceChapter > 0 {
		text += fmt.Sprintf("来源：第%d章\n", item.SourceChapter)
	}
	text += item.Content
	if item.Evidence != "" {
		if strings.HasPrefix(item.Evidence, "旧图谱迁移：") {
			text += "\n迁移来源（非正文原句）：" + item.Evidence
		} else {
			text += "\n来源摘录（模型提取，可能有省略或文字差异）：“" + item.Evidence + "”"
		}
	}
	return text
}

func (brief proseLedgerBrief) text() string {
	parts := []string{brief.Header}
	for _, item := range brief.Items {
		parts = append(parts, renderProseMemoryItem(item))
	}
	return strings.Join(parts, "\n\n")
}

// Both core state and historical recall pass through this selector. The archive
// stays intact; no second name-based recall can undo the selection.
func compileProseLedger(archive NarrativeLedger, chapter int, query string, budgets ...service.LedgerBudget) proseLedgerBrief {
	policy := service.DefaultLedgerPolicy()
	budget := policy.Budget("writing")
	if len(budgets) > 0 {
		budget = budgets[0]
	}
	return compileStructuredProseLedger(archive, chapter, query, policy, budget, nil, false)
}

func compileStructuredProseLedger(archive NarrativeLedger, chapter int, query string, policy service.LedgerPolicy, budget service.LedgerBudget, records []LedgerReadRecord, includeEvidence bool) proseLedgerBrief {
	ledger := normalizeLedger(archive)
	normalizeLedgerEntities(&ledger)
	if records == nil {
		records = ledgerReadRecords(ledger, policy)
	}
	brief := proseLedgerBrief{Header: "【前情核心账本】\n以下记忆用于约束连续性，无需逐条表现或强行回收。各条线的最后位置不代表本章自动在场；人物说法不能作为已证实事实；规划尚未发生。"}
	if ledger.MigrationSource == "legacy_graph" {
		brief.Header += "\n部分状态来自旧图谱迁移，迁移来源不是正文原句，未记录的知情度和真实出场不得补造。"
	}
	if ledger.Protagonist.Name != "" {
		brief.Header += "\n主角：" + ledger.Protagonist.Name + "；公开身份：" + ledger.Protagonist.PublicIdentity
	}
	if len(ledger.Protagonist.RevealedSkills) > 0 {
		brief.Header += "\n已展现能力（不等于人人知晓）：" + strings.Join(ledger.Protagonist.RevealedSkills, "、")
	}
	if len(ledger.Protagonist.HiddenCards) > 0 {
		brief.Header += "\n隐藏底牌（仅作者记忆）：" + strings.Join(ledger.Protagonist.HiddenCards, "、")
	}
	if ledger.SourceChapter > 0 && ledger.SourceChapter < chapter && ledger.ChapterSummary != "" {
		brief.Header += fmt.Sprintf("\n最近已写章节摘要（第%d章，细节以真实正文为准）：%s", ledger.SourceChapter, ledger.ChapterSummary)
	}
	selected := map[string]bool{}
	direct := map[string]bool{}
	for _, entity := range ledger.Entities {
		for _, name := range ledgerStrings([]string{entity.Name, entity.ID}, entity.Aliases) {
			if name != "" && strings.Contains(query, name) {
				selected[entity.Name] = true
				direct[entity.Name] = true
				break
			}
		}
	}
	if ledger.Protagonist.Name != "" {
		selected[ledger.Protagonist.Name] = true
	}
	freshScenes := false
	actionIDs := map[string]bool{}
	for _, scene := range ledger.EndScenes {
		if scene.SourceChapter != ledger.SourceChapter {
			continue
		}
		freshScenes = true
		selected[ledgerEntityName(ledger, scene.Location)] = true
		for _, id := range scene.OpenActionIDs {
			actionIDs[id] = true
		}
		for _, name := range scene.PresentEntities {
			selected[ledgerEntityName(ledger, name)] = true
		}
		brief.Header += fmt.Sprintf("\n分线交接[%s]：%s；在场：%s；未完成动作ID：%s", scene.ID, scene.Location, strings.Join(scene.PresentEntities, "、"), strings.Join(scene.OpenActionIDs, "、"))
	}
	if !freshScenes && ledger.SourceChapter > 0 {
		for name, char := range ledger.Characters {
			if char.LastAppearedChapter == ledger.SourceChapter {
				selected[name] = true
			}
		}
	}
	// Traverse only confirmed POSSESSION edges; knowledge/relationships do not
	// recursively expand the whole cast or a character's lifetime of events.
	for changed := true; changed; {
		changed = false
		for _, record := range records {
			relation := record.Relation
			if relation == nil || relation.Type != "POSSESSION" || !enumLedgerValue(record.Certainty, "explicit", "author_override") || record.Persistence == "RESOLVED" {
				continue
			}
			subject, object := ledgerEntityName(ledger, relation.Subject), ledgerEntityName(ledger, relation.Object)
			if selected[subject] && !selected[object] {
				selected[object] = true
				changed = true
			}
		}
	}
	stats := ProseLedgerSelectionStats{AvailableRecords: len(records), TargetCharacters: budget.MaxCharacters}
	candidates := []proseLedgerCandidate{}
	seen := map[string]bool{}
	for _, record := range records {
		if seen[record.ID] {
			continue
		}
		seen[record.ID] = true
		idMatch := false
		for _, id := range append([]string{record.ID}, record.SourceIDs...) {
			idMatch = idMatch || id != "" && (strings.Contains(query, id) || actionIDs[id])
		}
		relevant := selected[ledgerEntityName(ledger, record.Entity)]
		directly := direct[ledgerEntityName(ledger, record.Entity)] || idMatch
		for _, name := range record.RelatedEntities {
			name = ledgerEntityName(ledger, name)
			relevant = relevant || selected[name]
			directly = directly || direct[name]
		}
		// Untyped legacy records may have no possession/association edges yet.
		// Keep them conservatively until the next AI consolidation annotates them.
		legacyGlobal := record.MemoryType == "LEGACY" || len(record.RelatedEntities) == 0 && record.Entity == "" && record.protected()
		globalConstraint := record.Slot != "character" && record.MemoryType == "CONSTRAINT" && record.Persistence == "PERSISTENT" && !enumLedgerValue(record.Status, "RESOLVED", "ABANDONED")
		globalAnchor := record.MemoryType == "ANCHOR" && record.Persistence == "PERSISTENT"
		if !relevant && !directly && !legacyGlobal && !globalConstraint && !globalAnchor {
			continue
		}
		if record.Persistence == "RESOLVED" && !directly {
			continue
		}
		required := globalConstraint || globalAnchor || (record.protected() && record.Persistence != "RESOLVED") || directly && enumLedgerValue(record.Status, "RESOLVED", "ABANDONED") || legacyGlobal
		if record.MemoryType == "EVENT" {
			eventDirect := idMatch
			for _, name := range record.RelatedEntities {
				name = ledgerEntityName(ledger, name)
				_, isCharacter := ledger.Characters[name]
				if !isCharacter && name != ledger.Protagonist.Name && direct[name] {
					eventDirect = true
				}
			}
			if !eventDirect && record.SourceChapter != ledger.SourceChapter {
				continue
			}
		}
		evidence := ""
		if includeEvidence {
			evidence = record.Evidence
		}
		priority := 60
		if required {
			priority = 100
		}
		if record.Slot == "character" {
			priority = 120
		}
		name := record.Entity
		if name == "" {
			name = record.ID
		}
		candidates = append(candidates, proseLedgerCandidate{RecalledStoryItem: RecalledStoryItem{Name: name, Content: record.Value, SourceChapter: record.SourceChapter, Evidence: evidence, Reason: "按有效状态、实体关联与场景交接选择", Priority: priority}, Key: record.ID, Required: required})
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		a, b := candidates[i], candidates[j]
		if a.Required != b.Required {
			return a.Required
		}
		if a.Priority != b.Priority {
			return a.Priority > b.Priority
		}
		if a.SourceChapter != b.SourceChapter {
			return a.SourceChapter > b.SourceChapter
		}
		return a.Key < b.Key
	})
	stats.CandidateRecords = len(candidates)
	stats.Characters = utf8.RuneCountInString(brief.Header)
	optional := 0
	for _, candidate := range candidates {
		size := utf8.RuneCountInString(renderProseMemoryItem(candidate.RecalledStoryItem))
		if !candidate.Required && ((budget.MaxCharacters > 0 && stats.Characters+size > budget.MaxCharacters) || (budget.MaxOptionalRecords > 0 && optional >= budget.MaxOptionalRecords)) {
			stats.DeferredRecords++
			continue
		}
		brief.Items = append(brief.Items, candidate.RecalledStoryItem)
		stats.Characters += size
		if candidate.Required {
			stats.RequiredRecords++
		} else {
			optional++
		}
	}
	stats.SelectedRecords = len(brief.Items)
	stats.OverTarget = stats.TargetCharacters > 0 && stats.Characters > stats.TargetCharacters
	brief.Stats = stats
	return brief
}
