package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"novel-admin/model"
)

func (h *NovelHandler) GetNovelOutlineText(c *gin.Context) {
	id := c.Param("id")
	novel, found := h.loadNovelOverview(id)
	if !found {
		c.JSON(http.StatusNotFound, gin.H{"message": "novel not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"novelId": novel.ID, "outline": novel.Outline})
}

func (h *NovelHandler) GetOutlineByNovelID(c *gin.Context) {
	novelID := c.Param("novelId")
	outline := h.loadLatestOutline(novelID)
	if outline == nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "outline not found"})
		return
	}
	c.JSON(http.StatusOK, outline)
}

func (h *NovelHandler) UpdateOutlineByNovelID(c *gin.Context) {
	novelID := c.Param("novelId")
	var body map[string]interface{}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "invalid payload"})
		return
	}

	if outlineText, ok := body["outline"].(string); ok && h.schema.TableExists("novels") {
		h.db.Table("novels").Where("id = ?", novelID).Updates(map[string]interface{}{
			"outline":    outlineText,
			"updated_at": gorm.Expr("NOW()"),
		})
	}

	if !h.schema.TableExists("novel_outlines") {
		novel, found := h.loadNovelOverview(novelID)
		if !found {
			c.JSON(http.StatusNotFound, gin.H{"message": "novel not found"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"novelId": novel.ID, "outline": novel.Outline})
		return
	}

	var outlineID int64
	h.db.Raw("SELECT COALESCE(MAX(id), 0) FROM novel_outlines WHERE novel_id = ?", novelID).Scan(&outlineID)
	updates := map[string]interface{}{
		"novel_id":   novelID,
		"updated_at": gorm.Expr("NOW()"),
	}
	if outlineText, ok := body["outline"].(string); ok {
		updates["plot_structure"] = outlineText
	}

	if outlineID > 0 {
		// Defensive: never move another novel's outline into this one.
		var existingNovelID int64
		if err := h.db.Raw("SELECT novel_id FROM novel_outlines WHERE id = ?", outlineID).Scan(&existingNovelID).Error; err != nil || existingNovelID == 0 {
			c.JSON(http.StatusNotFound, gin.H{"message": "outline not found"})
			return
		}
		if pathNovelID, parseErr := strconv.ParseInt(novelID, 10, 64); parseErr != nil || pathNovelID != existingNovelID {
			c.JSON(http.StatusForbidden, gin.H{"message": "outline does not belong to this novel"})
			return
		}
		h.db.Table("novel_outlines").Where("id = ?", outlineID).Updates(updates)
	} else {
		delete(updates, "updated_at")
		updates["created_at"] = gorm.Expr("NOW()")
		h.db.Table("novel_outlines").Create(updates)
	}

	h.GetOutlineByNovelID(c)
}

func (h *NovelHandler) ListChaptersByNovelID(c *gin.Context) {
	c.JSON(http.StatusOK, h.loadChapters(c.Param("novelId")))
}

func (h *NovelHandler) GetChapterByID(c *gin.Context) {
	chapterID := c.Param("id")
	if !h.schema.TableExists("chapters") {
		c.JSON(http.StatusServiceUnavailable, gin.H{"message": "chapter table unavailable"})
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
		WHERE id = ?
	`, chapterID).Scan(&chapter)

	if chapter.ID == 0 {
		c.JSON(http.StatusNotFound, gin.H{"message": "chapter not found"})
		return
	}
	c.JSON(http.StatusOK, chapter)
}

func (h *NovelHandler) UpdateChapterByID(c *gin.Context) {
	chapterID := c.Param("id")
	if !h.schema.TableExists("chapters") {
		c.JSON(http.StatusServiceUnavailable, gin.H{"message": "chapter table unavailable"})
		return
	}

	var chapter struct {
		ID      int64 `json:"id"`
		NovelID int64 `json:"novelId"`
	}
	h.db.Raw("SELECT id, novel_id FROM chapters WHERE id = ?", chapterID).Scan(&chapter)
	if chapter.ID == 0 {
		c.JSON(http.StatusNotFound, gin.H{"message": "chapter not found"})
		return
	}

	var body map[string]interface{}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "invalid payload"})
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
			updates["published_at"] = gorm.Expr("COALESCE(published_at, NOW())")
		case "DRAFT", "ARCHIVED":
			updates["published_at"] = nil
		}
	}

	h.db.Table("chapters").Where("id = ?", chapterID).Updates(updates)
	c.Params = append(c.Params, gin.Param{Key: "id", Value: chapterID})
	h.GetChapterByID(c)
}

func (h *NovelHandler) ListVolumesByNovelID(c *gin.Context) {
	c.JSON(http.StatusOK, h.loadVolumes(c.Param("novelId")))
}

func (h *NovelHandler) GetVolumeDetailByID(c *gin.Context) {
	volumeID := c.Param("volumeId")
	if !h.schema.TableExists("novel_volumes") {
		c.JSON(http.StatusServiceUnavailable, gin.H{"message": "volume table unavailable"})
		return
	}

	var volume model.NovelVolumeDetail
	h.db.Raw(`
		SELECT
			id,
			novel_id,
			COALESCE(outline_id, 0) AS outline_id,
			title,
			COALESCE(theme, '') AS theme,
			COALESCE(description, '') AS description,
			COALESCE(content_outline, '') AS content_outline,
			COALESCE(volume_number, 0) AS volume_number,
			COALESCE(chapter_start, 0) AS chapter_start,
			COALESCE(chapter_end, 0) AS chapter_end,
			COALESCE(estimated_word_count, 0) AS estimated_word_count,
			COALESCE(actual_word_count, 0) AS actual_word_count,
			COALESCE(key_events, '') AS key_events,
			COALESCE(character_development, '') AS character_development,
			COALESCE(plot_threads, '') AS plot_threads,
			COALESCE(status, '') AS status,
			COALESCE(is_ai_generated, 0) AS is_ai_generated,
			COALESCE(last_modified_by_ai, '') AS last_modified_by_ai,
			COALESCE(created_by, 0) AS created_by,
			created_at,
			updated_at
		FROM novel_volumes
		WHERE id = ?
	`, volumeID).Scan(&volume)

	if volume.ID == 0 {
		c.JSON(http.StatusNotFound, gin.H{"message": "volume not found"})
		return
	}
	c.JSON(http.StatusOK, volume)
}

func (h *NovelHandler) UpdateVolumeByID(c *gin.Context) {
	volumeID := c.Param("volumeId")
	if !h.schema.TableExists("novel_volumes") {
		c.JSON(http.StatusServiceUnavailable, gin.H{"message": "volume table unavailable"})
		return
	}

	var volume struct {
		ID      int64 `json:"id"`
		NovelID int64 `json:"novelId"`
	}
	h.db.Raw("SELECT id, novel_id FROM novel_volumes WHERE id = ?", volumeID).Scan(&volume)
	if volume.ID == 0 {
		c.JSON(http.StatusNotFound, gin.H{"message": "volume not found"})
		return
	}

	var body map[string]interface{}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "invalid payload"})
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

	h.db.Table("novel_volumes").Where("id = ?", volumeID).Updates(updates)
	c.Params = append(c.Params, gin.Param{Key: "volumeId", Value: volumeID})
	h.GetVolumeDetailByID(c)
}
