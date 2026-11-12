package handlers

import (
	"fmt"
	"sort"
	"strings"
)

func ledgerTextMatches(query, text string, entities []string) bool {
	if strings.TrimSpace(query) == "" {
		return false
	}
	for _, entity := range entities {
		if entity != "" && strings.Contains(query, entity) {
			return true
		}
	}
	return (text != "" && strings.Contains(query, text)) || storyTextRelated(query, text)
}

func expandLedgerQuery(ledger NarrativeLedger, query string) string {
	expanded := query
	for _, name := range sortedLedgerCharacters(ledger, query) {
		if characterMatches(query, name, ledger.Characters[name]) {
			expanded += "\n" + name
		}
	}
	return expanded
}

// A projection selects whole records without changing life, knowledge or
// location. The complete archive is always retained, including resolved seeds.
func projectNarrativeLedger(archive NarrativeLedger, chapter int, query string) NarrativeLedger {
	query = expandLedgerQuery(archive, query)
	ledger := cloneNarrativeLedger(archive)
	ledger.Complete, ledger.Changes, ledger.Facts = false, nil, nil
	ledger.Characters = map[string]CharacterLedger{}
	for _, name := range sortedLedgerCharacters(archive, query) {
		char := archive.Characters[name]
		relevant := characterMatches(query, name, char)
		imported := char.LastAppearedChapter == 0 && strings.HasPrefix(char.Evidence, "旧图谱迁移：")
		if !relevant && !imported && char.RoleType != "CORE" && char.LastAppearedChapter < chapter-8 {
			continue
		}
		ledger.Characters[name] = char
	}
	crises := append([]CrisisLedger{}, archive.Crises...)
	sort.SliceStable(crises, func(i, j int) bool {
		a, b := crises[i], crises[j]
		if crisisPriority(a) != crisisPriority(b) {
			return crisisPriority(a) > crisisPriority(b)
		}
		am, bm := ledgerTextMatches(query, a.Description, a.RelatedEntities), ledgerTextMatches(query, b.Description, b.RelatedEntities)
		if am != bm {
			return am
		}
		if a.LastChangedChapter != b.LastChangedChapter {
			return a.LastChangedChapter > b.LastChangedChapter
		}
		return a.ID < b.ID
	})
	ledger.Crises = []CrisisLedger{}
	for _, crisis := range crises {
		if crisis.Status == "RESOLVED" {
			continue
		}
		ledger.Crises = append(ledger.Crises, crisis)
		if len(ledger.Crises) == 3 {
			break
		}
	}
	seeds := append([]SeedLedger{}, archive.SeedBank...)
	sort.SliceStable(seeds, func(i, j int) bool {
		a, b := seeds[i], seeds[j]
		am, bm := ledgerTextMatches(query, a.Clue, append([]string{a.ID}, a.RelatedEntities...)), ledgerTextMatches(query, b.Clue, append([]string{b.ID}, b.RelatedEntities...))
		if am != bm {
			return am
		}
		if (a.Status == "ACTIVATED") != (b.Status == "ACTIVATED") {
			return a.Status == "ACTIVATED"
		}
		if a.LastChangedChapter != b.LastChangedChapter {
			return a.LastChangedChapter > b.LastChangedChapter
		}
		return a.ID < b.ID
	})
	ledger.SeedBank = []SeedLedger{}
	for _, seed := range seeds {
		matched := ledgerTextMatches(query, seed.Clue, append([]string{seed.ID}, seed.RelatedEntities...))
		if !matched && enumLedgerValue(seed.Status, "RESOLVED", "ABANDONED") {
			continue
		}
		ledger.SeedBank = append(ledger.SeedBank, seed)
		if len(ledger.SeedBank) == 6 {
			break
		}
	}
	// Relevant anchors first, then the most recent. The oldest six no longer
	// occupy every future prompt once a book has progressed beyond its first arc.
	ledger.VolumeAnchors = []string{}
	for _, anchor := range archive.VolumeAnchors {
		if ledgerTextMatches(query, anchor, nil) {
			ledger.VolumeAnchors = ledgerStrings(ledger.VolumeAnchors, []string{anchor})
		}
	}
	for i := len(archive.VolumeAnchors) - 1; i >= 0 && len(ledger.VolumeAnchors) < 6; i-- {
		ledger.VolumeAnchors = ledgerStrings(ledger.VolumeAnchors, []string{archive.VolumeAnchors[i]})
	}
	if len(ledger.VolumeAnchors) > 6 {
		ledger.VolumeAnchors = ledger.VolumeAnchors[:6]
	}
	if len(ledger.RecentMilestones) > 4 {
		ledger.RecentMilestones = ledger.RecentMilestones[len(ledger.RecentMilestones)-4:]
	}
	ledger.Milestones = ledgerStrings(ledger.VolumeAnchors, ledger.RecentMilestones)
	return ledger
}

// Extraction receives the exact prior values of the entities mentioned in the
// complete saved chapter, with a reminder of current pressures/clues.
// This input is partial; absence from it never licenses creating a new ID.
func ledgerExtractionContext(archive NarrativeLedger, chapter int, content string) NarrativeLedger {
	ledger := projectNarrativeLedger(archive, chapter, content)
	// Related knowledge/item facts are passed in full, even when the character
	// hasn't appeared in ages. Length must not silently drop a constraint.
	ledger.Facts = []StoryFact{}
	query := expandLedgerQuery(archive, content)
	facts := append([]StoryFact{}, archive.Facts...)
	sort.SliceStable(facts, func(i, j int) bool {
		if (facts[i].Certainty == "explicit" || facts[i].Certainty == "author_override") != (facts[j].Certainty == "explicit" || facts[j].Certainty == "author_override") {
			return facts[i].Certainty == "explicit" || facts[i].Certainty == "author_override"
		}
		return facts[i].SourceChapter > facts[j].SourceChapter
	})
	for _, fact := range facts {
		if fact.Removed || (!ledgerTextMatches(query, fact.Entity, fact.Aliases) && !ledgerTextMatches(query, fact.Value, fact.RelatedEntities)) {
			continue
		}
		ledger.Facts = append(ledger.Facts, fact)
	}
	// Extraction has a different purpose from prose: provide every related old
	// thread, including terminal states, so the extractor reuses its ID instead
	// of creating another near-synonym. Do not send every world record.
	ledger.Crises = nil
	for _, crisis := range archive.Crises {
		if ledgerTextMatches(query, crisis.Description, append([]string{crisis.ID}, crisis.RelatedEntities...)) {
			ledger.Crises = append(ledger.Crises, crisis)
		}
	}
	ledger.SeedBank = nil
	for _, seed := range archive.SeedBank {
		if ledgerTextMatches(query, seed.Clue, append([]string{seed.ID}, seed.RelatedEntities...)) {
			ledger.SeedBank = append(ledger.SeedBank, seed)
		}
	}
	return ledger
}

func characterLedgerText(name string, char CharacterLedger) string {
	parts := []string{name}
	if len(char.Aliases) > 0 {
		parts[0] += "（别名：" + strings.Join(char.Aliases, "、") + "）"
	}
	if char.LifeState != "" && char.LifeState != "UNKNOWN" {
		parts = append(parts, "生死【"+char.LifeState+"】")
	}
	if char.Status != "" {
		parts = append(parts, "在场状态【"+char.Status+"】")
	}
	if char.Location != "" {
		parts = append(parts, "最后确认位置【"+char.Location+"】")
	}
	if char.Attitude != "" {
		parts = append(parts, "态度【"+char.Attitude+"】")
	}
	if char.KnownTruth != "" {
		parts = append(parts, "知情度【"+char.KnownTruth+"】")
	}
	if char.LastAppearedChapter > 0 {
		parts = append(parts, fmt.Sprintf("最后真实出场：第%d章", char.LastAppearedChapter))
	}
	if char.LifeState == "DEAD" {
		parts = append(parts, "仅可提及/回忆；再次真实出场须有已写出的复活或假死揭晓")
	}
	return strings.Join(parts, "；")
}

func renderLedgerForProse(ledger NarrativeLedger, chapter int, outline, previousContent string) string {
	var b strings.Builder
	b.WriteString("【前情核心账本】\n")
	if ledger.MigrationSource == "legacy_graph" {
		b.WriteString("部分历史状态由旧图谱迁移；迁移来源不是正文原句，未记录的出场、能力公开和个人知情度不得自行补全。\n")
	}
	b.WriteString("以下是已写正文的当前状态。旧章位置不是本章自动在场；公开展现过能力不等于所有人物都知晓，以各人的知情度为准。\n")
	if ledger.SourceChapter > 0 && ledger.SourceChapter < chapter && strings.TrimSpace(ledger.ChapterSummary) != "" {
		b.WriteString(fmt.Sprintf("• 最近已写章节摘要（第%d章；细节以该章真实正文为准）：%s\n", ledger.SourceChapter, ledger.ChapterSummary))
	}
	b.WriteString(fmt.Sprintf("• 主角：%s；公开身份：%s\n", ledger.Protagonist.Name, ledger.Protagonist.PublicIdentity))
	if len(ledger.Protagonist.RevealedSkills) > 0 {
		b.WriteString("  - 已展现能力：" + strings.Join(ledger.Protagonist.RevealedSkills, "、") + "\n")
	}
	if len(ledger.Protagonist.HiddenCards) > 0 {
		b.WriteString("  - 隐藏底牌：" + strings.Join(ledger.Protagonist.HiddenCards, "、") + "（这是作者记忆；配角只能使用其已确认的知识，不得无端知晓）\n")
	}
	if previous := strings.TrimSpace(previousContent); previous != "" {
		b.WriteString("• 上一章落脚现场：\n" + previous + "\n")
	}
	// Pass each selected constraint in full; length is not a selection rule.
	appendLine := func(line string) {
		b.WriteString(line + "\n")
	}
	matched := 0
	for _, name := range sortedLedgerCharacters(ledger, outline) {
		char := ledger.Characters[name]
		if characterMatches(outline, name, char) {
			appendLine("• 人物约束：" + characterLedgerText(name, char))
			matched++
		}
	}
	if matched == 0 {
		count := 0
		for _, name := range sortedLedgerCharacters(ledger, "") {
			char := ledger.Characters[name]
			if char.LastAppearedChapter >= chapter-2 && char.Status != "DORMANT" && char.Status != "EXITED" && char.LifeState != "DEAD" {
				appendLine("• 近期人物约束：" + characterLedgerText(name, char))
				count++
				if count == 2 {
					break
				}
			}
		}
	}
	for _, crisis := range ledger.Crises {
		appendLine(fmt.Sprintf("• 未决危机 [%s]：%s", crisis.Urgency, crisis.Description))
	}
	for _, milestone := range ledger.RecentMilestones {
		appendLine("• 近期已发生：" + milestone)
	}
	for _, anchor := range ledger.VolumeAnchors {
		appendLine("• 重要既成事实：" + anchor)
	}
	return strings.TrimSpace(b.String())
}

func renderLedgerForOutline(ledger NarrativeLedger, actualChapter int) string {
	var b strings.Builder
	if ledger.MigrationSource == "legacy_graph" {
		b.WriteString("历史状态含旧图谱迁移记录；迁移来源不是正文原句，不得补造个人知情度或真实出场。\n")
	}
	b.WriteString(fmt.Sprintf("截至第%d章的有效故事记忆。规划是未来，以下状态来自已写正文。最后出场位置不能自动当作当前在场，配角只能使用自己的已确认知识。\n", actualChapter))
	if ledger.SourceChapter > 0 && ledger.SourceChapter <= actualChapter && strings.TrimSpace(ledger.ChapterSummary) != "" {
		b.WriteString(fmt.Sprintf("• 最近已写章节摘要（第%d章；细节以该章真实正文为准）：%s\n", ledger.SourceChapter, ledger.ChapterSummary))
	}
	b.WriteString(fmt.Sprintf("• 主角：%s；公开身份：%s\n", ledger.Protagonist.Name, ledger.Protagonist.PublicIdentity))
	if len(ledger.Protagonist.RevealedSkills) > 0 {
		b.WriteString("  - 已展现能力（不等于人人知晓）：" + strings.Join(ledger.Protagonist.RevealedSkills, "、") + "\n")
	}
	if len(ledger.Protagonist.HiddenCards) > 0 {
		b.WriteString("  - 隐藏底牌（不得让配角无端知晓）：" + strings.Join(ledger.Protagonist.HiddenCards, "、") + "\n")
	}
	appendLine := func(line string) {
		b.WriteString(line + "\n")
	}
	for _, name := range sortedLedgerCharacters(ledger, "") {
		appendLine("• 人物约束：" + characterLedgerText(name, ledger.Characters[name]))
	}
	for _, crisis := range ledger.Crises {
		appendLine(fmt.Sprintf("• 未决危机 [%s]：%s", crisis.Urgency, crisis.Description))
	}
	for _, milestone := range ledger.RecentMilestones {
		appendLine("• 近期已发生：" + milestone)
	}
	for _, anchor := range ledger.VolumeAnchors {
		appendLine("• 重要既成事实：" + anchor)
	}
	for _, seed := range ledger.SeedBank {
		if enumLedgerValue(seed.Status, "PENDING", "ACTIVATED") {
			appendLine(fmt.Sprintf("• 未回收线索（推进须服从本批剧情，勿强行回收）：%s；埋于第%d章；%s", seed.Clue, seed.PlantedChapter, seed.Status))
		}
	}
	return strings.TrimSpace(b.String())
}
