package handlers

import (
	"novel-backend-go/internal/http/middleware"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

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
	where := []string{"1 = 1"}
	args := make([]any, 0, 4)
	if h.services.Schema.ColumnExists("prompt_templates", "category") && category != "" {
		if category == "chapter" || category == "writing" {
			where = append(where, "category IN (?, ?)")
			args = append(args, "chapter", "writing")
		} else {
			where = append(where, "category = ?")
			args = append(args, category)
		}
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
	record := map[string]any{
		"name":        payload["name"],
		"content":     payload["content"],
		"type":        "custom",
		"category":    "chapter",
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
	updates := map[string]any{h.promptTimeColumnName("updated"): time.Now()}
	copyString(updates, payload, "name")
	copyString(updates, payload, "content")
	copyString(updates, payload, "category")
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
