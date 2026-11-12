package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/gin-gonic/gin"
	"novel-backend-go/internal/http/middleware"
	"novel-backend-go/internal/service"
)

func (h *CompatHandler) StoryMemoryStatus(c *gin.Context) {
	id := paramInt64(c, "novelId")
	if !requireNovelOwner(c, h.services, id) {
		return
	}
	status, err := h.services.StoryMemoryStatus(id, 0)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, status)
}

// Rebuilding is resumable: ready chapters are skipped, failed chapters retried.
// No prose is regenerated or silently changed by this endpoint.
func (h *CompatHandler) RebuildStoryMemory(c *gin.Context) {
	id := paramInt64(c, "novelId")
	if !requireNovelOwner(c, h.services, id) {
		return
	}
	var payload map[string]any
	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "参数错误"})
		return
	}
	if number := pickCompatInt(payload["refreshChapter"], 0); number > 0 {
		// Explicit fallback for a plot change classified as a small wording edit.
		err := h.services.DB.Transaction(func(tx *gorm.DB) error {
			if err := service.LockStoryNovel(tx, id); err != nil {
				return err
			}
			var count int64
			if err := tx.Model(&service.ChapterMemoryJob{}).Where("novel_id = ? AND state = 'running' AND updated_at > ?", id, time.Now().Add(-15*time.Minute)).Count(&count).Error; err != nil {
				return err
			}
			if count > 0 {
				return fmt.Errorf("故事记忆正在同步，请等待完成")
			}
			if err := tx.Table("chapters").Where("novel_id = ? AND chapter_number = ? AND TRIM(COALESCE(content, '')) <> ''", id, number).Count(&count).Error; err != nil {
				return err
			}
			if count == 0 {
				return fmt.Errorf("该章没有已保存正文")
			}
			return service.InvalidateStoryMemory(tx, id, number)
		})
		if err != nil {
			c.JSON(http.StatusConflict, gin.H{"message": err.Error()})
			return
		}
	}
	if err := h.syncStoryMemoryBatch(c.Request.Context(), middleware.CurrentUserID(c), id, 0, requestedModel(payload), nil, true); err != nil {
		c.JSON(http.StatusConflict, gin.H{"message": err.Error()})
		return
	}
	status, err := h.services.StoryMemoryStatus(id, 0)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, status)
}

func decodeStoryLedger(raw string) (NarrativeLedger, error) {
	var ledger NarrativeLedger
	if err := json.Unmarshal([]byte(extractJSONPayload(raw)), &ledger); err != nil {
		return ledger, fmt.Errorf("记忆提取返回了非法 JSON：%w", err)
	}
	if strings.TrimSpace(ledger.Protagonist.Name) == "" {
		return ledger, fmt.Errorf("记忆提取缺少主角信息")
	}
	if ledger.Characters == nil {
		ledger.Characters = map[string]CharacterLedger{}
	}
	return ledger, nil
}

func (h *CompatHandler) syncStoryMemoryBefore(ctx context.Context, userID, novelID int64, before int, model string, progress func(string)) error {
	return h.syncStoryMemoryBatch(ctx, userID, novelID, before, model, progress, false)
}

func requireReadyStoryMemory(status service.StoryMemoryStatus) error {
	if status.PendingFrom > 0 {
		for _, item := range status.Chapters {
			if item.State == "running" {
				return fmt.Errorf("第%d章故事记忆正在同步，已暂停后续生成，请等待完成", item.ChapterNumber)
			}
		}
		return fmt.Errorf("第%d章起故事账本尚未同步成功，已暂停后续生成；请先重试同步账本，成功后才能继续", status.PendingFrom)
	}
	return nil
}

const automaticMemoryChapterLimit = 3
const manualMemoryChapterLimit = 5
const automaticMemoryBodyLimit = 20000
const manualMemoryBodyLimit = 30000

// Plan before any model call. A write action never starts a large hidden
// rebuild; explicit updates advance by a bounded batch and are resumable.
func storyMemoryBatchPlan(status service.StoryMemoryStatus, chapterLimit, bodyLimit int) ([]service.MemoryChapterStatus, error) {
	plan := []service.MemoryChapterStatus{}
	chars := 0
	for _, item := range status.Chapters {
		if item.State == "ready" {
			continue
		}
		if item.State == "running" {
			return nil, fmt.Errorf("故事记忆正在同步，请等待完成")
		}
		if len(plan) >= chapterLimit {
			break
		}
		if chars+item.ContentChars > bodyLimit {
			if len(plan) == 0 {
				return nil, fmt.Errorf("第%d章正文超过本次同步的 %d 字符预算，请拆分长章节后重试", item.ChapterNumber, bodyLimit)
			}
			break
		}
		plan = append(plan, item)
		chars += item.ContentChars
	}
	return plan, nil
}

func (h *CompatHandler) syncStoryMemoryBatch(ctx context.Context, userID, novelID int64, before int, model string, progress func(string), manual bool) error {
	status, err := h.services.StoryMemoryStatus(novelID, before)
	if err != nil {
		return err
	}
	chapterLimit, bodyLimit := automaticMemoryChapterLimit, automaticMemoryBodyLimit
	if manual {
		chapterLimit, bodyLimit = manualMemoryChapterLimit, manualMemoryBodyLimit
	}
	plan, err := storyMemoryBatchPlan(status, chapterLimit, bodyLimit)
	if err != nil {
		return err
	}
	if !manual && len(plan) < status.PendingCount {
		return fmt.Errorf("前文有 %d 章记忆待更新（正文约 %d 字符），请先在「故事记忆」中分批更新，本次尚未调用记忆模型", status.PendingCount, status.PendingChars)
	}
	processedChars := 0
	for _, item := range plan {
		if err := ctx.Err(); err != nil {
			return err
		}
		if progress != nil {
			progress(fmt.Sprintf("正在同步第%d章故事记忆…", item.ChapterNumber))
		}
		var chapter struct {
			Title   string
			Content string
		}
		if err := h.services.DB.Table("chapters").Select("title, content").Where("novel_id = ? AND chapter_number = ?", novelID, item.ChapterNumber).Take(&chapter).Error; err != nil {
			return err
		}
		processedChars += len([]rune(chapter.Content))
		if processedChars > bodyLimit {
			return fmt.Errorf("同步期间正文发生变化，已到本批正文预算，请重新查看范围后继续更新")
		}
		if err := h.rollNarrativeLedgerForChapter(ctx, userID, novelID, item.ChapterNumber, chapter.Title, chapter.Content, model); err != nil {
			return fmt.Errorf("第%d章记忆同步失败：%w", item.ChapterNumber, err)
		}
	}
	status, err = h.services.StoryMemoryStatus(novelID, before)
	if err != nil {
		return err
	}
	if !manual && status.PendingFrom > 0 {
		return fmt.Errorf("第%d章开始的记忆仍待同步，请重试", status.PendingFrom)
	}
	return nil
}

type StoryFact struct {
	ID              string          `json:"id,omitempty"`
	Slot            string          `json:"slot,omitempty"`
	IndexValue      string          `json:"indexValue,omitempty"`
	Persistence     string          `json:"persistence,omitempty"`
	Relation        *LedgerRelation `json:"relation,omitempty"`
	SourceChapter   int             `json:"sourceChapter,omitempty"`
	SourceHash      string          `json:"sourceHash,omitempty"`
	Entity          string          `json:"entity"`
	Aliases         []string        `json:"aliases,omitempty"`
	Kind            string          `json:"kind"`
	Value           string          `json:"value"`
	Evidence        string          `json:"evidence"`
	Certainty       string          `json:"certainty"`
	Removed         bool            `json:"removed,omitempty"`
	Perspective     string          `json:"perspective,omitempty"` // Speaker/observer for claims and inferences.
	Scene           string          `json:"scene,omitempty"`
	MemoryType      string          `json:"memoryType,omitempty"` // STATE / EVENT / CONSTRAINT / ANCHOR; absent in legacy archives.
	RelatedEntities []string        `json:"relatedEntities,omitempty"`
	Condition       string          `json:"condition,omitempty"`
}

// Keep the unpruned chapter result and recover dormant entities from previous
// valid archives. Current state takes precedence over older observations.
func mergeStoryArchive(previous, current NarrativeLedger, content string) NarrativeLedger {
	merged := current
	merged.Entities = map[string]LedgerEntity{}
	for name, entity := range previous.Entities {
		merged.Entities[name] = entity
	}
	for name, entity := range current.Entities {
		prior := merged.Entities[name]
		if prior.ID != "" {
			entity.ID = prior.ID
		}
		entity.Aliases = ledgerStrings(prior.Aliases, entity.Aliases)
		merged.Entities[name] = entity
	}
	if current.EndScenes == nil {
		merged.EndScenes = previous.EndScenes
	}
	if merged.Protagonist.Name == "" {
		merged.Protagonist.Name = previous.Protagonist.Name
	}
	if merged.Protagonist.PublicIdentity == "" {
		merged.Protagonist.PublicIdentity = previous.Protagonist.PublicIdentity
	}
	merged.Protagonist.RevealedSkills = ledgerStrings(previous.Protagonist.RevealedSkills, current.Protagonist.RevealedSkills)
	merged.Protagonist.HiddenCards = ledgerStrings(previous.Protagonist.HiddenCards, current.Protagonist.HiddenCards)
	merged.Characters = map[string]CharacterLedger{}
	for name, char := range previous.Characters {
		merged.Characters[name] = char
	}
	for name, char := range current.Characters {
		merged.Characters[name] = char
	}
	facts := map[string]StoryFact{}
	order := []string{}
	put := func(fact StoryFact) {
		fact.Kind = canonicalLedgerKind(fact.Kind)
		key := storyFactKey(fact)
		if prior, ok := facts[key]; ok {
			fact = inheritLedgerFactMetadata(prior, fact)
			if prior.SourceChapter > 0 && fact.Value == prior.Value && fact.Removed == prior.Removed && fact.Condition == prior.Condition && fact.Scene == prior.Scene {
				fact.SourceChapter, fact.SourceHash, fact.Evidence = prior.SourceChapter, prior.SourceHash, prior.Evidence
			}
		} else {
			order = append(order, key)
		}
		facts[key] = fact
	}
	for _, fact := range previous.Facts {
		put(fact)
	}
	for _, fact := range current.Facts {
		// Legacy extracts follow the same non-blocking excerpt policy as deltas.
		if strings.TrimSpace(fact.Entity) == "" || strings.TrimSpace(fact.Kind) == "" {
			continue
		}
		fact.Evidence = ledgerEvidenceExcerpt(content, fact.Evidence)
		if fact.Certainty != "explicit" && fact.Certainty != "claim" && fact.Certainty != "inferred" {
			fact.Certainty = "inferred"
		}
		if prior, ok := facts[storyFactKey(fact)]; ok && len(fact.Aliases) == 0 {
			fact.Aliases = prior.Aliases
		}
		put(fact)
	}
	merged.Facts = nil
	for _, key := range order {
		merged.Facts = append(merged.Facts, facts[key])
	}
	anchors := append(append([]string{}, previous.VolumeAnchors...), current.VolumeAnchors...)
	merged.VolumeAnchors = nil
	seen := map[string]bool{}
	for _, value := range anchors {
		if !seen[value] {
			merged.VolumeAnchors = append(merged.VolumeAnchors, value)
			seen[value] = true
		}
	}
	seeds := map[string]SeedLedger{}
	seedOrder := []string{}
	for _, seed := range append(append([]SeedLedger{}, previous.SeedBank...), current.SeedBank...) {
		if _, ok := seeds[seed.ID]; !ok {
			seedOrder = append(seedOrder, seed.ID)
		}
		seeds[seed.ID] = seed
	}
	merged.SeedBank = nil
	for _, id := range seedOrder {
		merged.SeedBank = append(merged.SeedBank, seeds[id])
	}
	crises := map[string]CrisisLedger{}
	crisisOrder := []string{}
	for _, crisis := range append(append([]CrisisLedger{}, previous.Crises...), current.Crises...) {
		if _, ok := crises[crisis.ID]; !ok {
			crisisOrder = append(crisisOrder, crisis.ID)
		}
		crises[crisis.ID] = crisis
	}
	merged.Crises = nil
	for _, id := range crisisOrder {
		merged.Crises = append(merged.Crises, crises[id])
	}
	merged.RecentMilestones = ledgerStrings(previous.RecentMilestones, current.RecentMilestones, current.Milestones)
	if len(merged.RecentMilestones) > 4 {
		merged.RecentMilestones = merged.RecentMilestones[len(merged.RecentMilestones)-4:]
	}
	merged.Milestones = ledgerStrings(merged.VolumeAnchors, merged.RecentMilestones)
	return merged
}

func (h *CompatHandler) readStoryArchive(novelID int64, before int) (NarrativeLedger, error) {
	if h.services == nil || !h.services.Schema.TableExists("story_memory_archives") {
		return NarrativeLedger{}, nil
	}
	rows, err := h.services.StoryRecallArchives(novelID, before)
	if err != nil {
		return NarrativeLedger{}, err
	}
	return storyArchiveFromRows(rows)
}

// All readers reduce the same valid prefix before selecting a task view.
func storyArchiveFromRows(rows []service.StoryMemoryArchive) (NarrativeLedger, error) {
	var state NarrativeLedger
	for _, row := range rows {
		var current NarrativeLedger
		if err := json.Unmarshal([]byte(row.StateJSON), &current); err != nil {
			return NarrativeLedger{}, fmt.Errorf("第%d章记忆归档无法读取：%w", row.ChapterNumber, err)
		}
		if current.SourceChapter <= 0 {
			current.SourceChapter = row.ChapterNumber
		}
		for i := range current.Facts {
			if current.Facts[i].SourceChapter <= 0 {
				current.Facts[i].SourceChapter, current.Facts[i].SourceHash = row.ChapterNumber, row.SourceHash
			}
		}
		if current.SchemaVersion == 2 && current.Complete {
			state = current
			continue
		}
		// Adopted v1 snapshots may be pruned rather than complete. Consolidate
		// ready history once before the first v2 checkpoint is produced.
		state = mergeStoryArchive(state, current, "")
		for _, fact := range current.Facts {
			putLedgerFact(&state, fact)
		}
	}
	state = normalizeLedger(state)
	if err := canonicalizeLedgerFacts(&state); err != nil {
		return NarrativeLedger{}, fmt.Errorf("人物事实无法合并：%w", err)
	}
	return state, nil
}

func (h *CompatHandler) lastStoryArchive(novelID int64, before int) NarrativeLedger {
	state, _ := h.readStoryArchive(novelID, before)
	return state
}

// StoryFact sources are located by the archive where the value last changed.
type RecalledStoryItem struct {
	Name          string `json:"name"`
	Content       string `json:"content"`
	SourceChapter int    `json:"sourceChapter"`
	Evidence      string `json:"evidence,omitempty"`
	Reason        string `json:"reason"`
	Priority      int    `json:"-"`
}

func recallStoryItems(rows []service.StoryMemoryArchive, query string) []RecalledStoryItem {
	items := map[string]RecalledStoryItem{}
	order := []string{}
	put := func(key string, item RecalledStoryItem) {
		if prior, ok := items[key]; ok && prior.Content == item.Content {
			item.SourceChapter = prior.SourceChapter
		} else if !ok {
			order = append(order, key)
		}
		items[key] = item
	}
	for _, row := range rows {
		var ledger NarrativeLedger
		if json.Unmarshal([]byte(row.StateJSON), &ledger) != nil {
			continue
		}
		if ledger.SchemaVersion == 2 && ledger.Complete {
			// A retracted anchor/removed record must not resurface from v1 rows.
			items, order = map[string]RecalledStoryItem{}, []string{}
		}
		expandedQuery := query
		for name, char := range ledger.Characters {
			if characterMatches(query, name, char) {
				expandedQuery += "\n" + name
			}
		}
		for _, fact := range ledger.Facts {
			if !ledgerTextMatches(expandedQuery, fact.Entity, fact.Aliases) {
				continue
			}
			value := ledgerFactText(fact)
			priority := 100
			if fact.Certainty == "claim" || fact.Certainty == "inferred" {
				priority = 70
			}
			if fact.Removed {
				value = ""
			}
			source := fact.SourceChapter
			if source <= 0 {
				source = row.ChapterNumber
			}
			put("fact:"+storyFactKey(fact), RecalledStoryItem{Name: fact.Entity, Content: value, SourceChapter: source, Evidence: fact.Evidence, Reason: "本章提及该人物、物品或其别名", Priority: priority})
		}
		for _, name := range sortedLedgerCharacters(ledger, expandedQuery) {
			char := ledger.Characters[name]
			if !characterMatches(expandedQuery, name, char) {
				continue
			}
			source := char.LastChangedChapter
			if source <= 0 {
				source = char.LastAppearedChapter
			}
			if source <= 0 {
				source = row.ChapterNumber
			}
			key := char.ID
			if key == "" {
				key = name
			}
			put("character:"+key, RecalledStoryItem{Name: name, Content: characterLedgerText(name, char), SourceChapter: source, Evidence: char.Evidence, Reason: "本章提及该人物或其别名，恢复其最近有效状态", Priority: 110})
		}
		for _, crisis := range ledger.Crises {
			matched := ledgerTextMatches(expandedQuery, crisis.Description, crisis.RelatedEntities)
			if !matched {
				continue
			}
			source := crisis.LastChangedChapter
			if source <= 0 {
				source = crisis.IntroducedChapter
			}
			if source <= 0 {
				source = row.ChapterNumber
			}
			put("crisis:"+crisis.ID, RecalledStoryItem{Name: crisis.ID, Content: fmt.Sprintf("危机：%s；状态：%s；紧迫度：%s", crisis.Description, firstNonBlankString(crisis.Status, "OPEN"), crisis.Urgency), SourceChapter: source, Evidence: crisis.Evidence, Reason: "恢复本章相关危机及解决状态", Priority: 90})
		}
		for _, seed := range ledger.SeedBank {
			matched := ledgerTextMatches(expandedQuery, seed.Clue, append([]string{seed.ID}, seed.RelatedEntities...))
			if !matched && (seed.Status != "ACTIVATED") {
				continue
			}
			source := seed.LastChangedChapter
			if source <= 0 {
				source = seed.PlantedChapter
			}
			if source <= 0 {
				source = row.ChapterNumber
			}
			put("seed:"+seed.ID, RecalledStoryItem{Name: seed.ID, Content: fmt.Sprintf("线索：%s；状态：%s；最初埋设：第%d章", seed.Clue, seed.Status, seed.PlantedChapter), SourceChapter: source, Evidence: seed.Evidence, Reason: "恢复相关伏笔状态，已回收的线索不能重复作为未解悬念", Priority: 80})
		}
		for _, anchor := range ledger.VolumeAnchors {
			if !ledgerTextMatches(expandedQuery, anchor, nil) {
				continue
			}
			put("anchor:"+anchor, RecalledStoryItem{Name: "已发生的重要事件", Content: anchor, SourceChapter: row.ChapterNumber, Reason: "恢复本章相关的历史定局", Priority: 60})
		}
	}
	result := []RecalledStoryItem{}
	for _, key := range order {
		if item := items[key]; item.Content != "" {
			result = append(result, item)
		}
	}
	return result
}

func sortRecalledStoryItems(items []RecalledStoryItem, query string) {
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Priority != items[j].Priority {
			return items[i].Priority > items[j].Priority
		}
		im, jm := storyTextRelated(query, items[i].Content), storyTextRelated(query, items[j].Content)
		if im != jm {
			return im
		}
		if items[i].SourceChapter != items[j].SourceChapter {
			return items[i].SourceChapter > items[j].SourceChapter
		}
		return items[i].Name < items[j].Name
	})
}

func storyTextRelated(query, content string) bool {
	runes := []rune(content)
	for i := 0; i+4 <= len(runes); i++ {
		part := string(runes[i : i+4])
		if strings.ContainsAny(part, "\n\r ：；，。[]（）0123456789") {
			continue
		}
		if strings.Contains(query, part) {
			return true
		}
	}
	return false
}
