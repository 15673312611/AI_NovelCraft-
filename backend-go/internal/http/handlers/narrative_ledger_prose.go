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

// A name establishes participants, not relevance of their entire history.
// Match events against objects/topics after stripping known character names.
type proseLedgerMatcher struct {
	query   string
	topics  string
	names   []string
	objects []string
}

func newProseLedgerMatcher(ledger NarrativeLedger, query string) proseLedgerMatcher {
	m := proseLedgerMatcher{query: expandLedgerQuery(ledger, query)}
	m.names = ledgerStrings([]string{ledger.Protagonist.Name, "主角"})
	for name, char := range ledger.Characters {
		m.names = ledgerStrings(m.names, []string{name}, char.Aliases)
	}
	sort.Slice(m.names, func(i, j int) bool {
		if len(m.names[i]) != len(m.names[j]) {
			return len(m.names[i]) > len(m.names[j])
		}
		return m.names[i] < m.names[j]
	})
	for _, fact := range ledger.Facts {
		for _, entity := range append([]string{fact.Entity}, fact.RelatedEntities...) {
			if !m.isCharacter(entity) && utf8.RuneCountInString(entity) >= 2 && strings.Contains(query, entity) {
				m.objects = ledgerStrings(m.objects, []string{entity})
			}
		}
	}
	m.topics = m.withoutNames(m.query)
	return m
}

func (m proseLedgerMatcher) isCharacter(entity string) bool {
	return containsLedgerString(m.names, entity)
}

func (m proseLedgerMatcher) withoutNames(text string) string {
	for _, name := range m.names {
		text = strings.ReplaceAll(text, name, " ")
	}
	return text
}

func (m proseLedgerMatcher) topicMatch(text string, entities []string) bool {
	for _, entity := range entities {
		if !m.isCharacter(entity) && utf8.RuneCountInString(entity) >= 2 && strings.Contains(m.query, entity) {
			return true
		}
	}
	for _, object := range m.objects {
		if strings.Contains(text, object) {
			return true
		}
	}
	content := m.withoutNames(text)
	return strings.Contains(m.query, strings.TrimSpace(content)) && strings.TrimSpace(content) != ""
}

// Only persisted structure determines retention. Missing legacy annotations
// are conservative: they never expire just because a chapter is old.
func ledgerPersistentFact(fact StoryFact) bool {
	return fact.MemoryType != "EVENT"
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
	budget := service.DefaultLedgerPolicy().Budget("writing")
	if len(budgets) > 0 {
		budget = budgets[0]
	}
	m := newProseLedgerMatcher(archive, query)
	brief := proseLedgerBrief{Header: "【前情核心账本】\n以下是已写正文的记忆约束，仅用于保持连续性；无需逐条表现、复述或安排回收。旧章位置不是本章自动在场，未决事件也不等于此刻正在发生。人物说法与已证实事实须区分；章纲中的未来计划尚未发生。"}
	if archive.MigrationSource == "legacy_graph" {
		brief.Header += "\n部分状态来自旧图谱迁移，迁移来源不是正文原句；不得补造个人知情度或真实出场。"
	}
	if archive.Protagonist.Name != "" {
		brief.Header += "\n主角：" + archive.Protagonist.Name + "；公开身份：" + archive.Protagonist.PublicIdentity
	}
	if len(archive.Protagonist.RevealedSkills) > 0 {
		brief.Header += "\n已展现能力（不等于人人知晓）：" + strings.Join(archive.Protagonist.RevealedSkills, "、")
	}
	if len(archive.Protagonist.HiddenCards) > 0 {
		brief.Header += "\n隐藏底牌（作者记忆，配角只能使用其已确认的知识）：" + strings.Join(archive.Protagonist.HiddenCards, "、")
	}
	if archive.ChapterSummary != "" && archive.SourceChapter > 0 && archive.SourceChapter < chapter {
		brief.Header += fmt.Sprintf("\n最近已写章节摘要（第%d章，区分各条线，现场细节以真实正文为准）：%s", archive.SourceChapter, archive.ChapterSummary)
	}
	stats := ProseLedgerSelectionStats{TargetCharacters: budget.MaxCharacters}
	stats.AvailableRecords = len(archive.Characters) + len(archive.Facts) + len(archive.Crises) + len(archive.SeedBank) + len(archive.VolumeAnchors) + len(archive.RecentMilestones)
	candidates := []proseLedgerCandidate{}
	seenKeys := map[string]bool{}
	add := func(key, name, content, evidence, reason string, source, priority int, required bool) {
		if strings.TrimSpace(content) == "" || seenKeys[key] {
			return
		}
		seenKeys[key] = true
		if source <= 0 {
			source = archive.SourceChapter
		}
		candidates = append(candidates, proseLedgerCandidate{RecalledStoryItem: RecalledStoryItem{Name: name, Content: content, SourceChapter: source, Evidence: evidence, Reason: reason, Priority: priority}, Key: key, Required: required})
	}
	selectedCharacters := map[string]bool{}
	matched := false
	for name, char := range archive.Characters {
		if characterMatches(query, name, char) {
			selectedCharacters[name], matched = true, true
		}
	}
	if !matched {
		count := 0
		for _, name := range sortedLedgerCharacters(archive, "") {
			char := archive.Characters[name]
			if char.LastAppearedChapter >= chapter-2 && !enumLedgerValue(char.Status, "DORMANT", "EXITED") && char.LifeState != "DEAD" {
				selectedCharacters[name] = true
				count++
				if count == 2 {
					break
				}
			}
		}
	}
	selectedCharacters[archive.Protagonist.Name] = true
	mentionsSelected := func(entities []string) bool {
		for _, entity := range entities {
			if selectedCharacters[entity] {
				return true
			}
			for name := range selectedCharacters {
				if char, ok := archive.Characters[name]; ok && containsLedgerString(char.Aliases, entity) {
					return true
				}
			}
		}
		return false
	}
	// One dependency step for equipment currently held by a participant. This
	// recovers its restrictions even when the outline names only its holder.
	heldObjects := map[string]bool{}
	for _, fact := range archive.Facts {
		if !fact.Removed && false && enumLedgerValue(fact.Certainty, "explicit", "author_override") && !enumLedgerValue(fact.Scene, "FLASHBACK", "DREAM") && mentionsSelected([]string{strings.TrimSpace(fact.Value)}) {
			heldObjects[fact.Entity] = true
		}
	}
	for _, name := range sortedLedgerCharacters(archive, query) {
		if !selectedCharacters[name] {
			continue
		}
		char := archive.Characters[name]
		source := char.LastChangedChapter
		if source <= 0 {
			source = char.LastAppearedChapter
		}
		add("character:"+name, name, characterLedgerText(name, char), "", "本场人物的最近有效状态、认知与关系；完整保留", source, 120, true)
	}
	preciseEvidence := false
	for _, fact := range archive.Facts {
		if fact.Removed {
			continue
		}
		entities := append([]string{fact.Entity}, fact.RelatedEntities...)
		participant := mentionsSelected(entities) || heldObjects[fact.Entity]
		topic := m.topicMatch(fact.Kind+"\n"+fact.Value+"\n"+fact.Condition, append(entities, fact.Aliases...))
		persistent := ledgerPersistentFact(fact)
		scoped := enumLedgerValue(fact.Certainty, "claim", "inferred") || enumLedgerValue(fact.Scene, "DREAM", "FLASHBACK")
		// Scoped constraints also matter (e.g. someone only CLAIMS to know a
		// secret). Keep their attribution instead of silently treating them as
		// either confirmed truth or disposable historical events.
		required := participant && persistent
		if fact.MemoryType != "EVENT" && fact.SourceChapter >= chapter-2 && (participant || topic) {
			// Recent legacy records may not yet carry a reliable memory type.
			// Preserve the latest discoveries/claims while old generic events
			// become eligible for topic-based selection later.
			required = true
		}
		if !topic && !required && !(participant && fact.SourceChapter >= chapter-2 && !scoped) {
			continue
		}
		if topic && persistent {
			required = true
		}
		priority := 60
		if persistent {
			priority = 100
		}
		if scoped {
			priority = 65
		}
		evidence := ""
		if preciseEvidence {
			evidence = fact.Evidence
		}
		reason := "场景对象或话题相关；保留完整事实与来源"
		if required {
			reason = "本场相关的当前状态、持续约束或连续性锚点；不按篇幅裁断"
		}
		add("fact:"+storyFactKey(fact), fact.Entity, ledgerFactText(fact), evidence, reason, fact.SourceChapter, priority, required)
	}
	for _, crisis := range archive.Crises {
		topic := m.topicMatch(crisis.Description, append([]string{crisis.ID}, crisis.RelatedEntities...))
		participant := mentionsSelected(crisis.RelatedEntities)
		open := crisis.Status != "RESOLVED"
		recent := crisis.LastChangedChapter >= chapter-2
		required := open && participant && crisis.Urgency == "HIGH" && (recent || false)
		if !topic && !required && !(open && participant && recent) {
			continue
		}
		text := fmt.Sprintf("危机：%s；状态：%s；紧迫度：%s", crisis.Description, firstNonBlankString(crisis.Status, "OPEN"), crisis.Urgency)
		add("crisis:"+crisis.ID, crisis.ID, text, "", "场景相关危机及解决状态；旧危机不自动搬到当前现场", max(crisis.LastChangedChapter, crisis.IntroducedChapter), 90+crisisPriority(crisis), required || topic)
	}
	for _, seed := range archive.SeedBank {
		topic := m.topicMatch(seed.Clue, append([]string{seed.ID}, seed.RelatedEntities...))
		participant := mentionsSelected(seed.RelatedEntities)
		active := enumLedgerValue(seed.Status, "PENDING", "ACTIVATED")
		if !topic && !(active && participant && seed.LastChangedChapter >= chapter-2) {
			continue
		}
		text := fmt.Sprintf("线索：%s；状态：%s；最初埋设：第%d章", seed.Clue, seed.Status, seed.PlantedChapter)
		terminal := enumLedgerValue(seed.Status, "RESOLVED", "ABANDONED")
		precise := (seed.ID != "" && strings.Contains(query, seed.ID)) || (seed.Clue != "" && strings.Contains(query, seed.Clue))
		required := precise || (topic && (terminal || seed.LastChangedChapter >= chapter-2))
		add("seed:"+seed.ID, seed.ID, text, "", "本场相关线索；状态已回收时不得重新作为未解悬念", max(seed.LastChangedChapter, seed.PlantedChapter), 80, required)
	}
	for _, anchor := range archive.VolumeAnchors {
		if !m.topicMatch(anchor, nil) {
			continue
		}
		add("event:"+anchor, "已发生的重要事件", anchor, "", "本场相关的历史定局，防止重复发生", 0, 70, true)
	}
	for _, milestone := range archive.RecentMilestones {
		if !m.topicMatch(milestone, nil) {
			continue
		}
		add("event:"+milestone, "近期已发生", milestone, "", "与当前场景相关的近期结果", 0, 55, false)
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
	seenContent := map[string]bool{}
	for _, candidate := range candidates {
		if seenContent[candidate.Content] {
			continue
		}
		seenContent[candidate.Content] = true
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
