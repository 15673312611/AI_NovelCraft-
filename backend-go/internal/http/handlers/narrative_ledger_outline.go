package handlers

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"gorm.io/gorm"

	"novel-backend-go/internal/service"
	"novel-backend-go/internal/store"
)

type recentChapterSummary struct {
	ChapterNumber int
	Summary       string
}

// recentStoryChapterSummaries loads the last N validated chapter summaries
// strictly before `before` (and within ValidThrough), in ascending chapter order.
func recentStoryChapterSummaries(db *gorm.DB, schema *store.SchemaInspector, novelID int64, before, limit int) []recentChapterSummary {
	if db == nil || schema == nil || !schema.TableExists("story_memory_archives") || novelID <= 0 || before <= 1 || limit <= 0 {
		return nil
	}
	validThrough := before - 1
	join, valid := "", ""
	if schema.TableExists("chapter_memory_jobs") {
		reader := &service.Services{DB: db, Schema: schema}
		status, err := reader.StoryMemoryStatus(novelID, before)
		if err != nil || status.ValidThrough <= 0 {
			return nil
		}
		if status.ValidThrough < validThrough {
			validThrough = status.ValidThrough
		}
		join = " JOIN chapter_memory_jobs j ON j.novel_id = a.novel_id AND j.chapter_number = a.chapter_number AND j.source_hash = a.source_hash"
		valid = " AND j.state = 'ready'"
	}
	var rows []struct {
		ChapterNumber int
		StateJSON     string
	}
	err := db.Raw(`
		SELECT a.chapter_number, a.state_json
		FROM story_memory_archives a`+join+`
		WHERE a.novel_id = ? AND a.chapter_number <= ?`+valid+`
		ORDER BY a.chapter_number DESC
		LIMIT ?
	`, novelID, validThrough, limit).Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return nil
	}
	summaries := make([]recentChapterSummary, 0, len(rows))
	for i := len(rows) - 1; i >= 0; i-- {
		var header struct {
			ChapterSummary string `json:"chapterSummary"`
		}
		if json.Unmarshal([]byte(rows[i].StateJSON), &header) != nil {
			continue
		}
		if text := strings.TrimSpace(header.ChapterSummary); text != "" {
			summaries = append(summaries, recentChapterSummary{
				ChapterNumber: rows[i].ChapterNumber,
				Summary:       truncateRunes(text, 280),
			})
		}
	}
	return summaries
}

func formatRecentChapterSummariesBlock(summaries []recentChapterSummary) string {
	if len(summaries) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(fmt.Sprintf("【近期剧情脉络（近%d章滚动摘要，细节以真实正文为准）】", len(summaries)))
	for _, item := range summaries {
		b.WriteString(fmt.Sprintf("\n• 第%d章：%s", item.ChapterNumber, item.Summary))
	}
	return b.String()
}

// renderStructuredLedgerForOutline builds a comprehensive, budget-aware memory
// snapshot for outline/volume planning directly from the canonical archive and
// compacted view—preserving active Facts, EndScenes, all open crises/seeds,
// rolling recent summaries, and compacted history groups.
func renderStructuredLedgerForOutline(archive NarrativeLedger, records []LedgerReadRecord, summaries []recentChapterSummary, actualChapter int, budget service.LedgerBudget) string {
	ledger := normalizeLedger(archive)
	normalizeLedgerEntities(&ledger)
	if actualChapter <= 0 {
		actualChapter = ledger.SourceChapter
	}
	maxChars := budget.MaxCharacters
	if maxChars <= 0 {
		maxChars = 20000
	}

	var b strings.Builder
	used := 0
	writeRequired := func(line string) {
		b.WriteString(line)
		b.WriteByte('\n')
		used += utf8.RuneCountInString(line) + 1
	}
	writeOptional := func(line string) bool {
		cost := utf8.RuneCountInString(line) + 1
		if used+cost > maxChars {
			return false
		}
		b.WriteString(line)
		b.WriteByte('\n')
		used += cost
		return true
	}

	if ledger.MigrationSource == "legacy_graph" {
		writeRequired("历史状态含旧图谱迁移记录；迁移来源不是正文原句，不得补造个人知情度或真实出场。")
	}
	writeRequired(fmt.Sprintf("截至第%d章的有效故事记忆。规划是未来，以下状态来自已写正文。最后出场位置不能自动当作当前在场，配角只能使用自己的已确认知识。", actualChapter))

	if ledger.Protagonist.Name != "" {
		writeRequired(fmt.Sprintf("• 主角：%s；公开身份：%s", ledger.Protagonist.Name, ledger.Protagonist.PublicIdentity))
	}
	if len(ledger.Protagonist.RevealedSkills) > 0 {
		writeRequired("  - 已展现能力（不等于人人知晓）：" + strings.Join(ledger.Protagonist.RevealedSkills, "、"))
	}
	if len(ledger.Protagonist.HiddenCards) > 0 {
		writeRequired("  - 隐藏底牌（不得让配角无端知晓）：" + strings.Join(ledger.Protagonist.HiddenCards, "、"))
	}

	// 1. Rolling recent summaries (continuity thread)
	if len(summaries) > 0 {
		writeRequired("• 近期剧情连贯脉络（滚动摘要，细节以正文为准）：")
		for _, item := range summaries {
			writeRequired(fmt.Sprintf("  - 第%d章：%s", item.ChapterNumber, item.Summary))
		}
	} else if ledger.SourceChapter > 0 && ledger.SourceChapter <= actualChapter && strings.TrimSpace(ledger.ChapterSummary) != "" {
		writeRequired(fmt.Sprintf("• 最近已写章节摘要（第%d章；细节以该章真实正文为准）：%s", ledger.SourceChapter, ledger.ChapterSummary))
	}

	// 2. Latest EndScenes (exact handoff positions & open actions)
	for _, scene := range ledger.EndScenes {
		if scene.SourceChapter != actualChapter && scene.SourceChapter != ledger.SourceChapter {
			continue
		}
		line := fmt.Sprintf("• 最新分线结尾现场[%s]：%s；在场：%s", scene.ID, scene.Location, strings.Join(scene.PresentEntities, "、"))
		if len(scene.OpenActionIDs) > 0 {
			line += "；未完成动作：" + strings.Join(scene.OpenActionIDs, "、")
		}
		writeRequired(line)
	}

	// 3. Active & core characters (plus DEAD tombstones to prevent accidental resurrection)
	for _, name := range sortedLedgerCharacters(ledger, "") {
		char := ledger.Characters[name]
		important := char.RoleType == "CORE" || char.LifeState == "DEAD" || char.LastAppearedChapter >= actualChapter-15 || (char.LastAppearedChapter == 0 && strings.HasPrefix(char.Evidence, "旧图谱迁移："))
		line := "• 人物约束：" + characterLedgerText(name, char)
		if important {
			writeOptional(line)
		}
	}

	// 4. All OPEN crises (sorted by urgency)
	openCrises := make([]CrisisLedger, 0, len(ledger.Crises))
	for _, crisis := range ledger.Crises {
		if firstNonBlankString(crisis.Status, "OPEN") == "OPEN" {
			openCrises = append(openCrises, crisis)
		}
	}
	sort.SliceStable(openCrises, func(i, j int) bool {
		if crisisPriority(openCrises[i]) != crisisPriority(openCrises[j]) {
			return crisisPriority(openCrises[i]) > crisisPriority(openCrises[j])
		}
		return openCrises[i].LastChangedChapter > openCrises[j].LastChangedChapter
	})
	for _, crisis := range openCrises {
		writeOptional(fmt.Sprintf("• 未决危机 [%s]：%s", firstNonBlankString(crisis.Urgency, "MEDIUM"), crisis.Description))
	}

	// 5. Active Facts from compacted view (items, injuries, secret knowledge, promises, conditions)
	if records == nil {
		records = ledgerReadRecords(ledger, service.DefaultLedgerPolicy())
	}
	activeFacts := make([]LedgerReadRecord, 0, len(records))
	historyGroups := make([]LedgerReadRecord, 0)
	for _, record := range records {
		if record.Slot == "history" || len(record.SourceIDs) > 0 {
			historyGroups = append(historyGroups, record)
			continue
		}
		if record.Slot == "character" || record.Slot == "crisis" || record.Slot == "seed" || record.Slot == "anchor" || record.Slot == "milestone" {
			continue
		}
		if record.Persistence == "RESOLVED" {
			continue
		}
		if record.MemoryType == "EVENT" && record.SourceChapter < actualChapter-2 {
			continue
		}
		activeFacts = append(activeFacts, record)
	}
	factRank := func(r LedgerReadRecord) int {
		switch r.MemoryType {
		case "CONSTRAINT":
			return 4
		case "ANCHOR":
			return 3
		case "STATE":
			return 2
		default:
			return 1
		}
	}
	sort.SliceStable(activeFacts, func(i, j int) bool {
		if factRank(activeFacts[i]) != factRank(activeFacts[j]) {
			return factRank(activeFacts[i]) > factRank(activeFacts[j])
		}
		if activeFacts[i].SourceChapter != activeFacts[j].SourceChapter {
			return activeFacts[i].SourceChapter > activeFacts[j].SourceChapter
		}
		return activeFacts[i].ID < activeFacts[j].ID
	})
	for _, fact := range activeFacts {
		line := fmt.Sprintf("• 生效事实（第%d章）：%s", fact.SourceChapter, fact.Value)
		if !writeOptional(line) {
			break
		}
	}

	// 6. All unresolved seeds (ACTIVATED first, then PENDING)
	activeSeeds := make([]SeedLedger, 0, len(ledger.SeedBank))
	for _, seed := range ledger.SeedBank {
		if enumLedgerValue(seed.Status, "PENDING", "ACTIVATED") {
			activeSeeds = append(activeSeeds, seed)
		}
	}
	sort.SliceStable(activeSeeds, func(i, j int) bool {
		if (activeSeeds[i].Status == "ACTIVATED") != (activeSeeds[j].Status == "ACTIVATED") {
			return activeSeeds[i].Status == "ACTIVATED"
		}
		return activeSeeds[i].LastChangedChapter > activeSeeds[j].LastChangedChapter
	})
	for _, seed := range activeSeeds {
		if !writeOptional(fmt.Sprintf("• 未回收线索（推进须服从本批剧情，勿强行回收）：%s；埋于第%d章；%s", seed.Clue, seed.PlantedChapter, seed.Status)) {
			break
		}
	}

	// 7. VolumeAnchors, RecentMilestones, and Compacted History Groups
	for i := len(ledger.VolumeAnchors) - 1; i >= 0; i-- {
		if !writeOptional("• 重要既成事实：" + ledger.VolumeAnchors[i]) {
			break
		}
	}
	for _, milestone := range ledger.RecentMilestones {
		if !writeOptional("• 近期已发生：" + milestone) {
			break
		}
	}
	sort.SliceStable(historyGroups, func(i, j int) bool {
		return historyGroups[i].SourceChapter > historyGroups[j].SourceChapter
	})
	for _, group := range historyGroups {
		if !writeOptional(fmt.Sprintf("• 阶段历史摘要（截至第%d章）：%s", group.SourceChapter, group.Value)) {
			break
		}
	}
	return strings.TrimSpace(b.String())
}
