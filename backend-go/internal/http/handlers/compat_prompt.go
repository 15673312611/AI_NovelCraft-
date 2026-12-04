package handlers

import (
	"fmt"
	"novel-backend-go/internal/http/middleware"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

var systemPromptCategories = []string{
	"system_identity",
	"system_chain",
	"agentic",
	"summary",
	"import",
	"narrative_ledger",
	"inspiration_read",
	"inspiration_consolidate",
	"inspiration_outline",
	"book_dissection",
	"foundation_world",
	"foundation_characters",
	"foundation_satisfaction",
	"foundation_blueprint",
	"foundation_highlights",
	"创作设定·世界观",
	"创作设定·角色档案",
	"创作设定·爽点体系",
	"创作设定·第一卷蓝图",
	"short_story",
	"script",
	"remove_strong_review",
	"volume",
	"volume_planning",
}

func appendSystemPromptExclusions(where []string, args []any, hasPromptKey, hasCategory bool) ([]string, []any) {
	if hasPromptKey {
		where = append(where, "COALESCE(prompt_key, '') = ''")
	}
	if hasCategory && len(systemPromptCategories) > 0 {
		placeholders := strings.Repeat("?,", len(systemPromptCategories))
		placeholders = strings.TrimSuffix(placeholders, ",")
		where = append(where, "COALESCE(category, '') NOT IN ("+placeholders+")")
		for _, cat := range systemPromptCategories {
			args = append(args, cat)
		}
	}
	return where, args
}

func shouldExcludeSystemPrompts(kind, category, promptKey string, excludeSystem bool) bool {
	if kind != "public" && kind != "favorites" {
		return false
	}
	if excludeSystem {
		return true
	}
	return category == "" && promptKey == ""
}

func (h *CompatHandler) PromptPublic(c *gin.Context) {
	h.promptList(c, "public")
}

func (h *CompatHandler) PromptCustom(c *gin.Context) {
	h.promptList(c, "custom")
}

func (h *CompatHandler) PromptFavorites(c *gin.Context) {
	h.promptList(c, "favorites")
}

func (h *CompatHandler) promptList(c *gin.Context, kind string) {
	rows := make([]map[string]any, 0)
	if !h.services.Schema.TableExists("prompt_templates") {
		resultSuccess(c, rows)
		return
	}
	if kind == "favorites" && !h.promptFavoriteTableUsable() {
		resultSuccess(c, rows)
		return
	}

	category := strings.TrimSpace(c.Query("category"))
	promptKey := strings.TrimSpace(c.Query("promptKey"))
	excludeSystemRaw := strings.TrimSpace(c.Query("excludeSystem"))
	excludeSystem := strings.EqualFold(excludeSystemRaw, "true") || excludeSystemRaw == "1"
	hasPromptKey := h.services.Schema.ColumnExists("prompt_templates", "prompt_key")
	hasCategory := h.services.Schema.ColumnExists("prompt_templates", "category")

	where := []string{"1 = 1"}
	args := make([]any, 0, 8)
	if hasCategory && category != "" {
		if category == "chapter" || category == "writing" {
			where = append(where, "category IN (?, ?)")
			args = append(args, "chapter", "writing")
		} else {
			where = append(where, "category = ?")
			args = append(args, category)
		}
	}
	if hasPromptKey && promptKey != "" {
		where = append(where, "prompt_key = ?")
		args = append(args, promptKey)
	}
	if shouldExcludeSystemPrompts(kind, category, promptKey, excludeSystem) {
		where, args = appendSystemPromptExclusions(where, args, hasPromptKey, hasCategory)
	}
	if h.services.Schema.ColumnExists("prompt_templates", "is_active") {
		where = append(where, "is_active = 1")
	}
	if kind == "custom" && h.services.Schema.ColumnExists("prompt_templates", "type") {
		where = append(where, "type = 'custom'")
	}
	if kind == "custom" && h.services.Schema.ColumnExists("prompt_templates", "user_id") {
		where = append(where, "user_id = ?")
		args = append(args, middleware.CurrentUserID(c))
	}
	if kind == "public" && h.services.Schema.ColumnExists("prompt_templates", "type") {
		where = append(where, "type = 'official'")
	}
	if kind == "favorites" && h.promptFavoriteTableUsable() {
		where = append(where, `id IN (SELECT template_id FROM prompt_template_favorites WHERE user_id = ?)`)
		args = append(args, middleware.CurrentUserID(c))
	}

	favoriteExpr := "0 AS isFavorited"
	if h.promptFavoriteTableUsable() {
		favoriteExpr = `EXISTS (
			SELECT 1 FROM prompt_template_favorites ptf
			WHERE ptf.template_id = prompt_templates.id AND ptf.user_id = ?
		) AS isFavorited`
		args = append([]any{middleware.CurrentUserID(c)}, args...)
	}

	orderParts := make([]string, 0, 4)
	if h.services.Schema.ColumnExists("prompt_templates", "is_default") {
		orderParts = append(orderParts, "is_default DESC")
	}
	if h.services.Schema.ColumnExists("prompt_templates", "sort_order") {
		orderParts = append(orderParts, "sort_order ASC")
	}
	if h.services.Schema.ColumnExists("prompt_templates", "usage_count") {
		orderParts = append(orderParts, "usage_count DESC")
	}
	orderParts = append(orderParts, h.promptTimeColumn("created")+" DESC")
	orderBy := strings.Join(orderParts, ", ")

	query := `
		SELECT id, COALESCE(name, '') AS name,
		       ` + h.columnExpr("prompt_templates", "type", "''", "type") + `,
		       ` + h.columnExpr("prompt_templates", "category", "''", "category") + `,
		       ` + h.columnExpr("prompt_templates", "description", "''", "description") + `,
		       ` + h.columnExpr("prompt_templates", "prompt_key", "''", "promptKey") + `,
		       ` + h.columnExpr("prompt_templates", "is_active", "1", "isActive") + `,
		       ` + h.columnExpr("prompt_templates", "is_default", "0", "isDefault") + `,
		       ` + h.columnExpr("prompt_templates", "sort_order", "0", "sortOrder") + `,
		       ` + h.columnExpr("prompt_templates", "usage_count", "0", "usageCount") + `,
		       ` + favoriteExpr + `,
		       ` + h.promptTimeColumn("created") + ` AS createdTime, ` + h.promptTimeColumn("updated") + ` AS updatedTime
		FROM prompt_templates
		WHERE ` + strings.Join(where, " AND ") + `
		ORDER BY ` + orderBy + `
	`
	if err := h.services.DB.Raw(query, args...).Scan(&rows).Error; err != nil {
		resultError(c, "获取模板列表失败: "+err.Error())
		return
	}
	normalizeBoolFields(rows, "isActive", "isDefault", "isFavorited")
	resultSuccess(c, rows)
}

func (h *CompatHandler) PromptGet(c *gin.Context) {
	id := paramInt64(c, "id")
	if id <= 0 {
		resultError(c, "模板不存在")
		return
	}
	row := map[string]any{}
	favoriteExpr := "0 AS isFavorited"
	args := []any{id}
	if h.services.Schema.TableExists("prompt_template_favorites") {
		favoriteExpr = `EXISTS (
			SELECT 1 FROM prompt_template_favorites ptf
			WHERE ptf.template_id = prompt_templates.id AND ptf.user_id = ?
		) AS isFavorited`
		args = []any{middleware.CurrentUserID(c), id}
	}
	if err := h.services.DB.Raw(`
		SELECT id, name, `+h.columnExpr("prompt_templates", "type", "''", "type")+`,
		       `+h.columnExpr("prompt_templates", "user_id", "NULL", "ownerId")+`,
		       `+h.columnExpr("prompt_templates", "category", "''", "category")+`,
		       COALESCE(description, '') AS description, COALESCE(is_active, 1) AS isActive,
		       COALESCE(is_default, 0) AS isDefault, COALESCE(usage_count, 0) AS usageCount,
		       `+favoriteExpr+`,
		       `+h.promptTimeColumn("created")+` AS createdTime, `+h.promptTimeColumn("updated")+` AS updatedTime
		FROM prompt_templates
		WHERE id = ?
	`, args...).Scan(&row).Error; err != nil || len(row) == 0 {
		resultError(c, "模板不存在")
		return
	}
	// System prompts never leave the backend. Only a template owner can read
	// the body of their own custom template in order to edit it.
	if asString(row["type"]) == "custom" && pickCompatInt64(row["ownerId"], 0) == middleware.CurrentUserID(c) {
		var content string
		_ = h.services.DB.Raw(`SELECT `+h.promptContentExpr()+` FROM prompt_templates WHERE id = ? LIMIT 1`, id).Scan(&content).Error
		row["content"] = content
	}
	delete(row, "ownerId")
	normalizeBoolFields([]map[string]any{row}, "isActive", "isDefault", "isFavorited")
	resultSuccess(c, row)
}

var allowedCustomPromptCategories = map[string]bool{
	"chapter":         true,
	"writing":         true,
	"outline":         true,
	"volume_split":    true,
	"chapter_outline": true,
	"review":          true,
	"remove":          true,
	"remove_strong":   true,
}

// normalizeCustomPromptCategory restricts personal prompts to user-editable stages and defaults empty values to chapter.
func normalizeCustomPromptCategory(raw string) (string, error) {
	category := strings.TrimSpace(raw)
	if category == "" {
		return "chapter", nil
	}
	if !allowedCustomPromptCategories[category] {
		return "", fmt.Errorf("不支持的提示词分类: %s", category)
	}
	return category, nil
}

func (h *CompatHandler) PromptCreate(c *gin.Context) {
	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	if strings.TrimSpace(asString(payload["name"])) == "" {
		resultError(c, "模板名称不能为空")
		return
	}
	if strings.TrimSpace(asString(payload["content"])) == "" {
		resultError(c, "模板内容不能为空")
		return
	}
	category, err := normalizeCustomPromptCategory(asString(payload["category"]))
	if err != nil {
		resultError(c, err.Error())
		return
	}
	record := map[string]any{
		"name":        strings.TrimSpace(asString(payload["name"])),
		"content":     payload["content"],
		"type":        "custom",
		"category":    category,
		"description": payload["description"],
		"user_id":     middleware.CurrentUserID(c),
		"is_active":   true,
	}
	record[h.promptTimeColumnName("created")] = time.Now()
	record[h.promptTimeColumnName("updated")] = time.Now()
	if err := h.services.DB.Table("prompt_templates").Create(record).Error; err != nil {
		resultError(c, "创建模板失败: "+err.Error())
		return
	}
	record["content"] = nil
	resultSuccess(c, record)
}

func (h *CompatHandler) PromptUpdate(c *gin.Context) {
	id := paramInt64(c, "id")
	if !h.currentUserOwnsCustomPrompt(c, id) {
		resultError(c, "只能编辑自己的自定义模板")
		return
	}
	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	if rawName, exists := payload["name"]; exists && strings.TrimSpace(asString(rawName)) == "" {
		resultError(c, "模板名称不能为空")
		return
	}
	if rawContent, exists := payload["content"]; exists && strings.TrimSpace(asString(rawContent)) == "" {
		resultError(c, "模板内容不能为空")
		return
	}
	updates := map[string]any{h.promptTimeColumnName("updated"): time.Now()}
	copyString(updates, payload, "name")
	copyString(updates, payload, "content")
	if rawCategory, exists := payload["category"]; exists {
		category, err := normalizeCustomPromptCategory(asString(rawCategory))
		if err != nil {
			resultError(c, err.Error())
			return
		}
		updates["category"] = category
	}
	copyString(updates, payload, "description")
	if err := h.services.DB.Table("prompt_templates").Where("id = ?", id).Where("type = 'custom'").Where("user_id = ?", middleware.CurrentUserID(c)).Updates(updates).Error; err != nil {
		resultError(c, "更新模板失败: "+err.Error())
		return
	}
	resultSuccess(c, "更新成功")
}

func (h *CompatHandler) PromptDelete(c *gin.Context) {
	id := paramInt64(c, "id")
	if !h.currentUserOwnsCustomPrompt(c, id) {
		resultError(c, "只能删除自己的自定义模板")
		return
	}
	if err := h.services.DB.Table("prompt_templates").Where("id = ?", id).Where("type = 'custom'").Where("user_id = ?", middleware.CurrentUserID(c)).Delete(nil).Error; err != nil {
		resultError(c, "删除模板失败: "+err.Error())
		return
	}
	resultSuccess(c, "删除成功")
}

func (h *CompatHandler) currentUserOwnsCustomPrompt(c *gin.Context, id int64) bool {
	if id <= 0 || h.services == nil || h.services.DB == nil || h.services.Schema == nil ||
		!h.services.Schema.ColumnExists("prompt_templates", "type") || !h.services.Schema.ColumnExists("prompt_templates", "user_id") {
		return false
	}
	row := map[string]any{}
	_ = h.services.DB.Raw(`
		SELECT COALESCE(type, '') AS type, user_id AS ownerId
		FROM prompt_templates WHERE id = ? LIMIT 1
	`, id).Scan(&row).Error
	return asString(row["type"]) == "custom" && pickCompatInt64(row["ownerId"], 0) == middleware.CurrentUserID(c)
}

func (h *CompatHandler) PromptFavorite(c *gin.Context) {
	if h.services.Schema.TableExists("prompt_template_favorites") {
		timeColumn := h.promptFavoriteTimeColumnName()
		_ = h.services.DB.Exec(`
			INSERT IGNORE INTO prompt_template_favorites (template_id, user_id, `+timeColumn+`)
			VALUES (?, ?, NOW())
		`, paramInt64(c, "id"), middleware.CurrentUserID(c)).Error
	}
	resultSuccess(c, "收藏成功")
}

func (h *CompatHandler) PromptUnfavorite(c *gin.Context) {
	if h.services.Schema.TableExists("prompt_template_favorites") {
		_ = h.services.DB.Exec(`DELETE FROM prompt_template_favorites WHERE template_id = ? AND user_id = ?`, paramInt64(c, "id"), middleware.CurrentUserID(c)).Error
	}
	resultSuccess(c, "取消收藏成功")
}
