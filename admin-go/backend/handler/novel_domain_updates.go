package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"novel-admin/model"
)

func (h *NovelHandler) UpdateCharacterProfile(c *gin.Context) {
	novelID := c.Param("id")
	profileID := c.Param("profileId")
	if !h.schema.TableExists("novel_character_profiles") {
		c.JSON(http.StatusServiceUnavailable, gin.H{"message": "角色档案表不存在"})
		return
	}

	var body map[string]interface{}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "参数错误"})
		return
	}

	updates := map[string]interface{}{
		"updated_time": gorm.Expr("NOW()"),
	}
	assignString(updates, body, "name", "name")
	assignString(updates, body, "status", "status")
	assignString(updates, body, "personalityTraits", "personality_traits")
	assignString(updates, body, "keyEvents", "key_events")
	assignString(updates, body, "relationships", "relationships")
	assignString(updates, body, "actionsHistory", "actions_history")
	assignInt(updates, body, "firstAppearance", "first_appearance")
	assignInt(updates, body, "lastAppearance", "last_appearance")
	assignInt(updates, body, "appearanceCount", "appearance_count")
	assignInt(updates, body, "statusChangeChapter", "status_change_chapter")
	assignInt(updates, body, "importanceScore", "importance_score")

	if err := h.db.Table("novel_character_profiles").Where("id = ? AND novel_id = ?", profileID, novelID).Updates(updates).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "更新失败", "error": err.Error()})
		return
	}

	var profile model.CharacterProfileDetail
	h.db.Raw("SELECT * FROM novel_character_profiles WHERE id = ? AND novel_id = ?", profileID, novelID).Scan(&profile)
	c.JSON(http.StatusOK, profile)
}

func (h *NovelHandler) UpdateForeshadowing(c *gin.Context) {
	novelID := c.Param("id")
	itemID := c.Param("foreshadowingId")
	table := h.foreshadowingTable()
	if table == "" {
		c.JSON(http.StatusServiceUnavailable, gin.H{"message": "伏笔表不存在"})
		return
	}

	var body map[string]interface{}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "参数错误"})
		return
	}

	updates := map[string]interface{}{}
	assignString(updates, body, "content", "content")
	assignString(updates, body, "status", "status")
	if table == "graph_foreshadowing" {
		assignInt(updates, body, "plantedChapter", "introduced_chapter")
		assignInt(updates, body, "resolvedChapter", "resolved_chapter")
		if priority, ok := toInt(body["priority"]); ok {
			updates["importance"] = graphImportanceFromPriority(priority)
		}
		updates["updated_at"] = gorm.Expr("NOW()")
	} else {
		assignString(updates, body, "type", "type")
		assignString(updates, body, "contextInfo", "context_info")
		assignInt(updates, body, "plantedChapter", "planted_chapter")
		assignInt(updates, body, "resolvedChapter", "resolved_chapter")
		assignInt(updates, body, "priority", "priority")
	}
	if status, ok := body["status"].(string); ok && status == "RESOLVED" {
		if table == "graph_foreshadowing" {
			updates["resolved_chapter"] = gorm.Expr("COALESCE(resolved_chapter, introduced_chapter)")
		} else {
			updates["resolved_time"] = gorm.Expr("COALESCE(resolved_time, NOW())")
		}
	}

	if len(updates) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"message": "没有可更新的字段"})
		return
	}
	result := h.db.Table(table).Where("id = ? AND novel_id = ?", itemID, novelID).Updates(updates)
	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "更新失败", "error": result.Error.Error()})
		return
	}
	item, found := h.loadForeshadowingByID(novelID, itemID)
	if !found {
		c.JSON(http.StatusNotFound, gin.H{"message": "伏笔不存在"})
		return
	}
	c.JSON(http.StatusOK, item)
}

func graphImportanceFromPriority(priority int) string {
	switch {
	case priority >= 9:
		return "critical"
	case priority >= 7:
		return "high"
	case priority >= 4:
		return "medium"
	default:
		return "low"
	}
}

func (h *NovelHandler) UpdateChronicle(c *gin.Context) {
	novelID := c.Param("id")
	itemID := c.Param("chronicleId")
	if !h.schema.TableExists("novel_chronicle") {
		c.JSON(http.StatusServiceUnavailable, gin.H{"message": "时间线表不存在"})
		return
	}

	var body map[string]interface{}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "参数错误"})
		return
	}

	updates := map[string]interface{}{}
	assignString(updates, body, "events", "events")
	assignString(updates, body, "timelineInfo", "timeline_info")
	assignString(updates, body, "eventType", "event_type")
	assignInt(updates, body, "chapterNumber", "chapter_number")
	assignInt(updates, body, "importanceLevel", "importance_level")

	if err := h.db.Table("novel_chronicle").Where("id = ? AND novel_id = ?", itemID, novelID).Updates(updates).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "更新失败", "error": err.Error()})
		return
	}

	var item model.ChronicleDetail
	h.db.Raw("SELECT * FROM novel_chronicle WHERE id = ? AND novel_id = ?", itemID, novelID).Scan(&item)
	c.JSON(http.StatusOK, item)
}

func (h *NovelHandler) UpdateWorldDictionary(c *gin.Context) {
	novelID := c.Param("id")
	itemID := c.Param("entryId")
	if !h.schema.TableExists("novel_world_dictionary") {
		c.JSON(http.StatusServiceUnavailable, gin.H{"message": "世界词典表不存在"})
		return
	}

	var body map[string]interface{}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "参数错误"})
		return
	}

	updates := map[string]interface{}{
		"updated_time": gorm.Expr("NOW()"),
	}
	assignString(updates, body, "term", "term")
	assignString(updates, body, "type", "type")
	assignString(updates, body, "description", "description")
	assignString(updates, body, "contextInfo", "context_info")
	assignInt(updates, body, "firstMention", "first_mention")
	assignInt(updates, body, "usageCount", "usage_count")
	assignBool(updates, body, "isImportant", "is_important")

	if err := h.db.Table("novel_world_dictionary").Where("id = ? AND novel_id = ?", itemID, novelID).Updates(updates).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "更新失败", "error": err.Error()})
		return
	}

	var item model.WorldDictionaryDetail
	h.db.Raw("SELECT * FROM novel_world_dictionary WHERE id = ? AND novel_id = ?", itemID, novelID).Scan(&item)
	c.JSON(http.StatusOK, item)
}
