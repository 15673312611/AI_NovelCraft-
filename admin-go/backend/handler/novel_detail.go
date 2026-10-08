package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"novel-admin/model"
)

func (h *NovelHandler) Detail(c *gin.Context) {
	id := c.Param("id")
	novel, found := h.loadNovelOverview(id)
	if !found {
		c.JSON(http.StatusNotFound, gin.H{"message": "\u5c0f\u8bf4\u4e0d\u5b58\u5728"})
		return
	}

	var outline *model.NovelOutlineDetail
	if data := h.loadLatestOutline(id); data != nil {
		outline = data
	}

	c.JSON(http.StatusOK, gin.H{
		"novel":             novel,
		"outline":           outline,
		"volumes":           h.loadVolumes(id),
		"chapters":          h.loadChapters(id),
		"chapterOutlines":   h.loadChapterOutlines(id),
		"characters":        h.loadCharacters(id),
		"characterProfiles": h.loadCharacterProfiles(id),
		"foreshadowing":     h.loadForeshadowing(id),
		"chronicles":        h.loadChronicles(id),
		"worldDictionary":   h.loadWorldDictionary(id),
		"statistics":        h.loadNovelStatistics(id),
		"availableModules": gin.H{
			"outline":           h.schema.TableExists("novel_outlines"),
			"volumes":           h.schema.TableExists("novel_volumes"),
			"chapters":          h.schema.TableExists("chapters"),
			"chapterOutlines":   h.schema.TableExists("volume_chapter_outlines") && h.schema.TableExists("novel_volumes"),
			"characters":        h.schema.TableExists("characters"),
			"characterProfiles": h.schema.TableExists("novel_character_profiles"),
			"foreshadowing":     h.foreshadowingTable() != "",
			"chronicles":        h.schema.TableExists("novel_chronicle"),
			"worldDictionary":   h.schema.TableExists("novel_world_dictionary"),
		},
	})
}

func (h *NovelHandler) UpdateOutline(c *gin.Context) {
	novelID := c.Param("id")
	if !h.schema.TableExists("novel_outlines") {
		c.JSON(http.StatusServiceUnavailable, gin.H{"message": "\u5927\u7eb2\u8868\u4e0d\u5b58\u5728"})
		return
	}

	var body map[string]interface{}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "\u53c2\u6570\u9519\u8bef"})
		return
	}

	var outlineID int64
	if rawID, ok := toInt64(body["id"]); ok {
		outlineID = rawID
	} else {
		h.db.Raw("SELECT COALESCE(MAX(id), 0) FROM novel_outlines WHERE novel_id = ?", novelID).Scan(&outlineID)
	}

	updates := map[string]interface{}{
		"novel_id":   novelID,
		"updated_at": gorm.Expr("NOW()"),
	}
	assignString(updates, body, "title", "title")
	assignString(updates, body, "genre", "genre")
	assignString(updates, body, "basicIdea", "basic_idea")
	assignString(updates, body, "coreTheme", "core_theme")
	assignString(updates, body, "mainCharacters", "main_characters")
	assignString(updates, body, "plotStructure", "plot_structure")
	assignString(updates, body, "worldSetting", "world_setting")
	assignString(updates, body, "keyElements", "key_elements")
	assignString(updates, body, "conflictTypes", "conflict_types")
	assignString(updates, body, "status", "status")
	assignString(updates, body, "feedbackHistory", "feedback_history")
	assignString(updates, body, "lastModifiedByAi", "last_modified_by_ai")
	assignInt(updates, body, "targetWordCount", "target_word_count")
	assignInt(updates, body, "targetChapterCount", "target_chapter_count")
	assignInt(updates, body, "revisionCount", "revision_count")
	assignBool(updates, body, "isAiGenerated", "is_ai_generated")
	assignInt64(updates, body, "createdBy", "created_by")

	if outlineID > 0 {
		// Guard against moving another novel's outline here via a forged body id.
		var existingNovelID int64
		if err := h.db.Raw("SELECT novel_id FROM novel_outlines WHERE id = ?", outlineID).Scan(&existingNovelID).Error; err != nil || existingNovelID == 0 {
			c.JSON(http.StatusNotFound, gin.H{"message": "大纲不存在"})
			return
		}
		if pathNovelID, parseErr := strconv.ParseInt(novelID, 10, 64); parseErr != nil || pathNovelID != existingNovelID {
			c.JSON(http.StatusForbidden, gin.H{"message": "大纲不属于该小说"})
			return
		}
		h.db.Table("novel_outlines").Where("id = ?", outlineID).Updates(updates)
	} else {
		delete(updates, "updated_at")
		updates["created_at"] = gorm.Expr("NOW()")
		h.db.Table("novel_outlines").Create(updates)
	}

	c.JSON(http.StatusOK, h.loadLatestOutline(novelID))
}

func (h *NovelHandler) UpdateVolume(c *gin.Context) {
	novelID := c.Param("id")
	volumeID := c.Param("volumeId")
	if !h.schema.TableExists("novel_volumes") {
		c.JSON(http.StatusServiceUnavailable, gin.H{"message": "\u5206\u5377\u8868\u4e0d\u5b58\u5728"})
		return
	}

	var body map[string]interface{}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "\u53c2\u6570\u9519\u8bef"})
		return
	}

	updates := map[string]interface{}{
		"updated_at": gorm.Expr("NOW()"),
	}
	assignString(updates, body, "title", "title")
	assignString(updates, body, "theme", "theme")
	assignString(updates, body, "description", "description")
	assignString(updates, body, "contentOutline", "content_outline")
	assignString(updates, body, "keyEvents", "key_events")
	assignString(updates, body, "characterDevelopment", "character_development")
	assignString(updates, body, "plotThreads", "plot_threads")
	assignString(updates, body, "status", "status")
	assignString(updates, body, "lastModifiedByAi", "last_modified_by_ai")
	assignInt(updates, body, "volumeNumber", "volume_number")
	assignInt(updates, body, "chapterStart", "chapter_start")
	assignInt(updates, body, "chapterEnd", "chapter_end")
	assignInt(updates, body, "estimatedWordCount", "estimated_word_count")
	assignInt(updates, body, "actualWordCount", "actual_word_count")
	assignInt64(updates, body, "outlineId", "outline_id")
	assignInt64(updates, body, "createdBy", "created_by")
	assignBool(updates, body, "isAiGenerated", "is_ai_generated")

	h.db.Table("novel_volumes").Where("id = ? AND novel_id = ?", volumeID, novelID).Updates(updates)

	var volume model.NovelVolumeDetail
	h.db.Raw("SELECT * FROM novel_volumes WHERE id = ? AND novel_id = ?", volumeID, novelID).Scan(&volume)
	c.JSON(http.StatusOK, volume)
}

func (h *NovelHandler) GetChapter(c *gin.Context) {
	novelID := c.Param("id")
	chapterID := c.Param("chapterId")
	if !h.schema.TableExists("chapters") {
		c.JSON(http.StatusServiceUnavailable, gin.H{"message": "\u7ae0\u8282\u8868\u4e0d\u5b58\u5728"})
		return
	}

	var chapter model.ChapterDetail
	h.db.Raw(`
		SELECT
			id,
			novel_id,
			title,
			COALESCE(subtitle, '') AS subtitle,
			COALESCE(content, '') AS content,
			COALESCE(simple_content, '') AS simple_content,
			COALESCE(order_num, 0) AS order_num,
			COALESCE(status, '') AS status,
			COALESCE(word_count, 0) AS word_count,
			COALESCE(chapter_number, 0) AS chapter_number,
			COALESCE(summary, '') AS summary,
			COALESCE(notes, '') AS notes,
			COALESCE(is_public, 0) AS is_public,
			published_at,
			COALESCE(reading_time_minutes, 0) AS reading_time_minutes,
			COALESCE(previous_chapter_id, 0) AS previous_chapter_id,
			COALESCE(next_chapter_id, 0) AS next_chapter_id,
			created_at,
			updated_at
		FROM chapters
		WHERE id = ? AND novel_id = ?
	`, chapterID, novelID).Scan(&chapter)

	if chapter.ID == 0 {
		c.JSON(http.StatusNotFound, gin.H{"message": "\u7ae0\u8282\u4e0d\u5b58\u5728"})
		return
	}

	c.JSON(http.StatusOK, chapter)
}

func (h *NovelHandler) UpdateChapter(c *gin.Context) {
	novelID := c.Param("id")
	chapterID := c.Param("chapterId")
	if !h.schema.TableExists("chapters") {
		c.JSON(http.StatusServiceUnavailable, gin.H{"message": "\u7ae0\u8282\u8868\u4e0d\u5b58\u5728"})
		return
	}

	var body map[string]interface{}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "\u53c2\u6570\u9519\u8bef"})
		return
	}

	updates := map[string]interface{}{
		"updated_at": gorm.Expr("NOW()"),
	}
	assignString(updates, body, "title", "title")
	assignString(updates, body, "subtitle", "subtitle")
	assignString(updates, body, "content", "content")
	assignString(updates, body, "simpleContent", "simple_content")
	assignString(updates, body, "status", "status")
	assignString(updates, body, "summary", "summary")
	assignString(updates, body, "notes", "notes")
	assignInt(updates, body, "orderNum", "order_num")
	assignInt(updates, body, "chapterNumber", "chapter_number")
	assignInt64(updates, body, "previousChapterId", "previous_chapter_id")
	assignInt64(updates, body, "nextChapterId", "next_chapter_id")
	assignBool(updates, body, "isPublic", "is_public")
	assignInt(updates, body, "wordCount", "word_count")
	assignInt(updates, body, "readingTimeMinutes", "reading_time_minutes")

	if content, ok := body["content"].(string); ok {
		if _, exists := updates["word_count"]; !exists {
			updates["word_count"] = countTextUnits(content)
		}
		if _, exists := updates["reading_time_minutes"]; !exists {
			updates["reading_time_minutes"] = estimateReadingMinutes(asInt(updates["word_count"]))
		}
	}
	if status, ok := body["status"].(string); ok {
		switch status {
		case "PUBLISHED":
			if _, exists := updates["published_at"]; !exists {
				updates["published_at"] = gorm.Expr("COALESCE(published_at, NOW())")
			}
			if _, exists := updates["is_public"]; !exists {
				updates["is_public"] = true
			}
		case "DRAFT", "ARCHIVED":
			updates["published_at"] = nil
		}
	}

	h.db.Table("chapters").Where("id = ? AND novel_id = ?", chapterID, novelID).Updates(updates)
	h.GetChapter(c)
}
