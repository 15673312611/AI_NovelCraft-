package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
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
	SourceChapter int      `json:"sourceChapter,omitempty"`
	SourceHash    string   `json:"sourceHash,omitempty"`
	Entity        string   `json:"entity"`
	Aliases       []string `json:"aliases,omitempty"`
	Kind          string   `json:"kind"`
	Value         string   `json:"value"`
	Evidence      string   `json:"evidence"`
	Certainty     string   `json:"certainty"`
	Removed       bool     `json:"removed,omitempty"`
}

// Keep the unpruned chapter result and recover dormant entities from previous
// valid archives. Current state takes precedence over older observations.
func mergeStoryArchive(previous, current NarrativeLedger, content string) NarrativeLedger {
	merged := current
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
		key := fact.Entity + "\x00" + fact.Kind
		if _, ok := facts[key]; !ok {
			order = append(order, key)
		}
		facts[key] = fact
	}
	for _, fact := range previous.Facts {
		put(fact)
	}
	for _, fact := range current.Facts {
		// Evidence is validated against this exact saved revision.
		if strings.TrimSpace(fact.Entity) == "" || strings.TrimSpace(fact.Kind) == "" || strings.TrimSpace(fact.Evidence) == "" || !strings.Contains(content, fact.Evidence) {
			continue
		}
		if fact.Certainty != "explicit" && fact.Certainty != "claim" && fact.Certainty != "inferred" {
			fact.Certainty = "inferred"
		}
		if prior, ok := facts[fact.Entity+"\x00"+fact.Kind]; ok && len(fact.Aliases) == 0 {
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
	return merged
}

func (h *CompatHandler) lastStoryArchive(novelID int64, before int) NarrativeLedger {
	if h.services == nil || !h.services.Schema.TableExists("story_memory_archives") {
		return NarrativeLedger{}
	}
	rows, err := h.services.ValidStoryArchives(novelID, before)
	if err != nil || len(rows) == 0 {
		return NarrativeLedger{}
	}
	var ledger NarrativeLedger
	_ = json.Unmarshal([]byte(rows[len(rows)-1].StateJSON), &ledger)
	return ledger
}

// StoryFact sources are located by the archive where the value last changed.
type RecalledStoryItem struct {
	Name          string `json:"name"`
	Content       string `json:"content"`
	SourceChapter int    `json:"sourceChapter"`
	Evidence      string `json:"evidence,omitempty"`
	Reason        string `json:"reason"`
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
		for _, fact := range ledger.Facts {
			key := "fact:" + fact.Entity + ":" + fact.Kind
			matched := strings.Contains(query, fact.Entity)
			for _, alias := range fact.Aliases {
				if alias != "" && strings.Contains(query, alias) {
					matched = true
				}
			}
			if !matched {
				continue
			}
			value := fmt.Sprintf("%s（%s）：%s；证据性质：%s", fact.Entity, fact.Kind, fact.Value, fact.Certainty)
			if fact.Removed {
				value = ""
			}
			sourceChapter := fact.SourceChapter
			if sourceChapter <= 0 {
				sourceChapter = row.ChapterNumber
			}
			put(key, RecalledStoryItem{fact.Entity, value, sourceChapter, fact.Evidence, "本章提及该人物、物品或其别名"})
		}
		for name, char := range ledger.Characters {
			if !strings.Contains(query, name) {
				continue
			}
			put("character:"+name, RecalledStoryItem{name, fmt.Sprintf("%s：状态%s；位置%s；态度%s；知情度%s", name, char.Status, char.Location, char.Attitude, char.KnownTruth), row.ChapterNumber, "", "本章提及该人物，恢复其最近有效状态"})
		}
		for _, seed := range ledger.SeedBank {
			// Seeds are bounded when injected, but remain complete in archives.
			put("seed:"+seed.ID, RecalledStoryItem{seed.ID, fmt.Sprintf("线索：%s；状态：%s；最初埋设：第%d章", seed.Clue, seed.Status, seed.PlantedChapter), row.ChapterNumber, "", "保留伏笔状态，避免遗漏或重复回收"})
		}
		for _, anchor := range ledger.VolumeAnchors {
			put("anchor:"+anchor, RecalledStoryItem{"已发生的重要事件", anchor, row.ChapterNumber, "", "从完整历史档案恢复重要事实"})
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
