package handlers

import (
	"fmt"
	"net/http"
	"novel-backend-go/internal/http/middleware"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

func (h *CompatHandler) AgentSkillList(c *gin.Context) {
	rows := make([]map[string]any, 0)
	if h.services.Schema.TableExists("agent_skills") {
		where := "(COALESCE(is_system, 0) = 1 OR owner_user_id = ?)"
		args := []any{middleware.CurrentUserID(c)}
		if c.DefaultQuery("enabledOnly", "false") == "true" {
			where += " AND is_enabled = 1"
		}
		_ = h.services.DB.Raw(`
			SELECT id, name, slug, COALESCE(description, '') AS description, COALESCE(category, '') AS category,
			       LOWER(COALESCE(scope, 'user')) AS scope, owner_user_id AS ownerUserId, prompt_template_id AS promptTemplateId,
			       COALESCE(is_enabled, 1) AS enabled, COALESCE(is_manual_only, 0) AS manualOnly,
			       COALESCE(is_system, 0) AS system, COALESCE(usage_count, 0) AS usageCount,
			       COALESCE(trigger_keywords, '[]') AS triggerKeywords, COALESCE(tool_preferences, '[]') AS toolPreferences,
			       COALESCE(config_json, '{}') AS config, created_at AS createdAt, updated_at AS updatedAt
			FROM agent_skills
			WHERE `+where+`
			ORDER BY is_system DESC, usage_count DESC, id DESC
		`, args...).Scan(&rows).Error
		normalizeAgentSkillRows(rows)
	}
	resultSuccess(c, rows)
}

func (h *CompatHandler) AgentSkillGet(c *gin.Context) {
	row := map[string]any{}
	if h.services.Schema.TableExists("agent_skills") {
		_ = h.services.DB.Raw(`
			SELECT id, name, slug, COALESCE(description, '') AS description, COALESCE(category, '') AS category,
			       LOWER(COALESCE(scope, 'user')) AS scope, owner_user_id AS ownerUserId, prompt_template_id AS promptTemplateId,
			       COALESCE(is_enabled, 1) AS enabled, COALESCE(is_manual_only, 0) AS manualOnly,
			       COALESCE(is_system, 0) AS system, COALESCE(usage_count, 0) AS usageCount,
			       COALESCE(trigger_keywords, '[]') AS triggerKeywords, COALESCE(tool_preferences, '[]') AS toolPreferences,
		       COALESCE(config_json, '{}') AS config, created_at AS createdAt, updated_at AS updatedAt
			FROM agent_skills
			WHERE id = ? AND (COALESCE(is_system, 0) = 1 OR owner_user_id = ?)
		`, paramInt64(c, "id"), middleware.CurrentUserID(c)).Scan(&row).Error
	}
	if len(row) == 0 {
		resultError(c, "技能不存在")
		return
	}
	normalizeAgentSkillRow(row)
	resultSuccess(c, row)
}

func (h *CompatHandler) AgentSkillCreate(c *gin.Context) {
	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	now := time.Now()
	record := map[string]any{
		"name":               payload["name"],
		"slug":               valueOr(asString(payload["slug"]), strings.ToLower(strings.ReplaceAll(asString(payload["name"]), " ", "-"))),
		"description":        payload["description"],
		"category":           valueOr(asString(payload["category"]), "general"),
		"scope":              "user",
		"owner_user_id":      middleware.CurrentUserID(c),
		"prompt_template_id": payload["promptTemplateId"],
		"is_enabled":         boolValue(payload["enabled"], true),
		"is_manual_only":     boolValue(payload["manualOnly"], false),
		"is_system":          false,
		"usage_count":        0,
		"trigger_keywords":   jsonString(payload["triggerKeywords"], "[]"),
		"tool_preferences":   jsonString(payload["toolPreferences"], "[]"),
		"config_json":        jsonString(payload["config"], "{}"),
		"created_at":         now,
		"updated_at":         now,
	}
	if h.services.Schema.TableExists("agent_skills") {
		id, err := createWithLastInsertID(h.services, "agent_skills", record)
		if err != nil {
			resultError(c, err.Error())
			return
		}
		c.Params = append(c.Params, gin.Param{Key: "id", Value: strconv.FormatInt(id, 10)})
		h.AgentSkillGet(c)
		return
	}
	resultSuccess(c, record)
}

func (h *CompatHandler) AgentSkillUpdate(c *gin.Context) {
	id := paramInt64(c, "id")
	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	updates := map[string]any{"updated_at": time.Now()}
	mapColumn(updates, payload, "name", "name")
	mapColumn(updates, payload, "slug", "slug")
	mapColumn(updates, payload, "description", "description")
	mapColumn(updates, payload, "category", "category")
	mapColumn(updates, payload, "promptTemplateId", "prompt_template_id")
	if _, ok := payload["enabled"]; ok {
		updates["is_enabled"] = boolValue(payload["enabled"], true)
	}
	if _, ok := payload["manualOnly"]; ok {
		updates["is_manual_only"] = boolValue(payload["manualOnly"], false)
	}
	if _, ok := payload["triggerKeywords"]; ok {
		updates["trigger_keywords"] = jsonString(payload["triggerKeywords"], "[]")
	}
	if _, ok := payload["toolPreferences"]; ok {
		updates["tool_preferences"] = jsonString(payload["toolPreferences"], "[]")
	}
	if _, ok := payload["config"]; ok {
		updates["config_json"] = jsonString(payload["config"], "{}")
	}
	result := h.services.DB.Table("agent_skills").Where("id = ? AND owner_user_id = ? AND COALESCE(is_system, 0) = 0", id, middleware.CurrentUserID(c)).Updates(updates)
	if result.Error != nil {
		resultError(c, result.Error.Error())
		return
	}
	if result.RowsAffected == 0 {
		resultError(c, "技能不存在或无权修改")
		return
	}
	h.AgentSkillGet(c)
}

func (h *CompatHandler) AgentSkillDelete(c *gin.Context) {
	result := h.services.DB.Table("agent_skills").Where("id = ? AND owner_user_id = ? AND COALESCE(is_system, 0) = 0", paramInt64(c, "id"), middleware.CurrentUserID(c)).Delete(nil)
	if result.Error != nil {
		resultError(c, result.Error.Error())
		return
	}
	if result.RowsAffected == 0 {
		resultError(c, "技能不存在或无权删除")
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": http.StatusOK, "message": "删除成功", "data": "ok"})
}

func (h *CompatHandler) AgentSkillDraft(c *gin.Context) {
	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	name := valueOr(asString(payload["idea"]), "新技能草稿")
	resultSuccess(c, gin.H{
		"id":              0,
		"name":            name,
		"slug":            fmt.Sprintf("draft-%d", time.Now().Unix()),
		"description":     asString(payload["targetOutcome"]),
		"category":        valueOr(asString(payload["preferredCategory"]), "general"),
		"scope":           "user",
		"enabled":         true,
		"manualOnly":      true,
		"system":          false,
		"usageCount":      0,
		"triggerKeywords": []string{},
		"toolPreferences": []string{},
		"config":          gin.H{},
		"createdAt":       time.Now(),
		"updatedAt":       time.Now(),
	})
}

func normalizeAgentSkillRows(rows []map[string]any) {
	for _, row := range rows {
		normalizeAgentSkillRow(row)
	}
}

func normalizeAgentSkillRow(row map[string]any) {
	row["triggerKeywords"] = parseJSONArray(row["triggerKeywords"])
	row["toolPreferences"] = parseJSONArray(row["toolPreferences"])
	row["config"] = parseJSONObject(row["config"])
}
