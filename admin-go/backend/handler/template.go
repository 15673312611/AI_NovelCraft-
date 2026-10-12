package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"novel-admin/model"
)

var (
	allowedWritingInjectionPositions = map[string]struct{}{
		"after_outline_context":       {},
		"after_volume_blueprint":      {},
		"after_recent_chapters":       {},
		"after_character_context":     {},
		"before_writing_requirements": {},
		"after_writing_requirements":  {},
		"after_system_prompt":         {},
		"after_chapter_outline":       {},
		"after_intent":                {},
		"after_task_description":      {},
		"after_word_count_limit":      {},
		"after_user_adjustment":       {},
		"final":                       {},
	}
	allowedWritingInjectionRoles = map[string]struct{}{
		"system":    {},
		"user":      {},
		"assistant": {},
	}
)

type TemplateHandler struct {
	db     *gorm.DB
	schema *schemaInspector
}

func NewTemplateHandler(db *gorm.DB) *TemplateHandler {
	return &TemplateHandler{db: db, schema: newSchemaInspector(db)}
}

type templateRow struct {
	ID            int64  `json:"id"`
	Name          string `json:"name"`
	Category      string `json:"category"`
	Type          string `json:"type"`
	UserID        int64  `json:"userId"`
	Content       string `json:"content"`
	Description   string `json:"description"`
	Remark        string `json:"remark"`
	PromptKey     string `json:"promptKey"`
	Variables     string `json:"variables"`
	UsageCount    int    `json:"usageCount"`
	IsActive      bool   `json:"isActive"`
	IsDefault     bool   `json:"isDefault"`
	SortOrder     int    `json:"sortOrder"`
	FavoriteCount int    `json:"favoriteCount"`
	CreatedAt     string `json:"createdAt"`
	UpdatedAt     string `json:"updatedAt"`
}

type writingMessageInjectionRule struct {
	Enabled   *bool  `json:"enabled"`
	Position  string `json:"position"`
	Role      string `json:"role"`
	SortOrder *int   `json:"sortOrder"`
	Name      string `json:"name"`
	Content   string `json:"content"`
}

type writingMessageInjectionEnvelope struct {
	Rules    []writingMessageInjectionRule `json:"rules"`
	Messages []writingMessageInjectionRule `json:"messages"`
}

func validateTemplateContent(promptKey, content string) string {
	if strings.TrimSpace(promptKey) != "agentic.chapter_writing.message_injections" {
		return ""
	}

	rules, err := parseWritingMessageInjectionRules(content)
	if err != nil {
		return "message_injections 配置必须是合法 JSON，支持数组或带 rules/messages 的对象"
	}
	if len(rules) == 0 {
		return "message_injections 至少需要包含一个规则对象"
	}

	for index, rule := range rules {
		position := strings.TrimSpace(rule.Position)
		if position == "" {
			return fmt.Sprintf("第 %d 条插入规则缺少 position", index+1)
		}
		if _, ok := allowedWritingInjectionPositions[position]; !ok {
			return fmt.Sprintf("第 %d 条插入规则的 position 无效: %s", index+1, position)
		}

		role := strings.ToLower(strings.TrimSpace(rule.Role))
		if role != "" {
			if _, ok := allowedWritingInjectionRoles[role]; !ok {
				return fmt.Sprintf("第 %d 条插入规则的 role 无效: %s", index+1, rule.Role)
			}
		}

		if strings.TrimSpace(rule.Content) == "" {
			return fmt.Sprintf("第 %d 条插入规则的 content 不能为空", index+1)
		}
	}

	return ""
}

func parseWritingMessageInjectionRules(content string) ([]writingMessageInjectionRule, error) {
	trimmed := strings.TrimSpace(content)
	if trimmed == "" {
		return nil, fmt.Errorf("empty content")
	}

	var rules []writingMessageInjectionRule
	if strings.HasPrefix(trimmed, "[") {
		if err := json.Unmarshal([]byte(trimmed), &rules); err != nil {
			return nil, err
		}
		return rules, nil
	}

	var envelope writingMessageInjectionEnvelope
	if err := json.Unmarshal([]byte(trimmed), &envelope); err != nil {
		return nil, err
	}
	if len(envelope.Rules) > 0 {
		return envelope.Rules, nil
	}
	if len(envelope.Messages) > 0 {
		return envelope.Messages, nil
	}

	return nil, fmt.Errorf("missing rules/messages array")
}

func (h *TemplateHandler) List(c *gin.Context) {
	page := queryIntDefault(c, "page", 1)
	size := queryIntDefault(c, "size", 10)
	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = 10
	}
	if size > 1000 {
		size = 1000
	}

	if !h.schema.TableExists("prompt_templates") {
		c.JSON(http.StatusOK, model.NewPageResult([]templateRow{}, 0, page, size))
		return
	}

	offset := (page - 1) * size
	where, args := h.buildTemplateWhere(c)

	rows := make([]templateRow, 0, size)
	var total int64

	selectArgs := append(append([]interface{}{}, args...), size, offset)
	if err := h.db.Raw(
		h.templateSelectSQL(where+" GROUP BY pt.id ORDER BY "+h.templateOrderBy()+" LIMIT ? OFFSET ?"),
		selectArgs...,
	).Scan(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "加载提示词模板失败"})
		return
	}

	if err := h.db.Raw(`SELECT COUNT(*) FROM prompt_templates pt`+where, args...).Scan(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "统计提示词模板失败"})
		return
	}

	c.JSON(http.StatusOK, model.NewPageResult(rows, total, page, size))
}

func (h *TemplateHandler) Get(c *gin.Context) {
	if !h.schema.TableExists("prompt_templates") {
		c.JSON(http.StatusNotFound, gin.H{"message": "提示词表不存在"})
		return
	}

	id := c.Param("id")
	var row templateRow
	if err := h.db.Raw(h.templateSelectSQL(" WHERE pt.id = ? GROUP BY pt.id"), id).Scan(&row).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "获取提示词模板失败"})
		return
	}
	if row.ID == 0 {
		c.JSON(http.StatusNotFound, gin.H{"message": "模板不存在"})
		return
	}

	c.JSON(http.StatusOK, row)
}

func (h *TemplateHandler) Stats(c *gin.Context) {
	if !h.schema.TableExists("prompt_templates") {
		c.JSON(http.StatusOK, gin.H{"usageCount": 0, "favoriteCount": 0})
		return
	}

	id := c.Param("id")
	var usageCount int
	var favoriteCount int64

	h.db.Raw("SELECT usage_count FROM prompt_templates WHERE id = ?", id).Scan(&usageCount)
	if h.schema.TableExists("prompt_template_favorites") {
		h.db.Raw("SELECT COUNT(*) FROM prompt_template_favorites WHERE template_id = ?", id).Scan(&favoriteCount)
	}

	c.JSON(http.StatusOK, gin.H{"usageCount": usageCount, "favoriteCount": favoriteCount})
}

func (h *TemplateHandler) Create(c *gin.Context) {
	if !h.schema.TableExists("prompt_templates") {
		c.JSON(http.StatusServiceUnavailable, gin.H{"message": "提示词表不存在"})
		return
	}

	var dto model.Prompt
	if err := c.ShouldBindJSON(&dto); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "请求参数格式错误"})
		return
	}

	name := strings.TrimSpace(dto.Name)
	content := strings.TrimSpace(dto.Content)
	if name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"message": "模板名称不能为空"})
		return
	}
	if content == "" {
		c.JSON(http.StatusBadRequest, gin.H{"message": "模板内容不能为空"})
		return
	}

	templateType := strings.TrimSpace(dto.Type)
	if templateType == "" {
		templateType = "official"
	}
	if templateType != "official" {
		c.JSON(http.StatusBadRequest, gin.H{"message": "后台仅支持创建官方模板"})
		return
	}

	if errMsg := validateTemplateContent(dto.PromptKey, content); errMsg != "" {
		c.JSON(http.StatusBadRequest, gin.H{"message": errMsg})
		return
	}

	values := map[string]interface{}{
		"name":         name,
		"content":      content,
		"type":         templateType,
		"category":     strings.TrimSpace(dto.Category),
		"description":  nullableString(dto.Description),
		"usage_count":  0,
		"created_time": gorm.Expr("NOW()"),
		"updated_time": gorm.Expr("NOW()"),
	}

	if h.schema.ColumnExists("prompt_templates", "is_active") {
		values["is_active"] = dto.IsActive
	}
	if h.schema.ColumnExists("prompt_templates", "user_id") {
		values["user_id"] = nil
	}
	if h.schema.ColumnExists("prompt_templates", "sort_order") {
		values["sort_order"] = dto.SortOrder
	}
	if h.schema.ColumnExists("prompt_templates", "is_default") {
		values["is_default"] = false
	}
	if h.schema.ColumnExists("prompt_templates", "prompt_key") {
		values["prompt_key"] = nullableString(dto.PromptKey)
	}
	if h.schema.ColumnExists("prompt_templates", "variables") {
		values["variables"] = nullableString(dto.Variables)
	}
	if h.schema.ColumnExists("prompt_templates", "remark") {
		values["remark"] = nullableString(dto.Remark)
	}

	if err := h.db.Table("prompt_templates").Create(values).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": h.translateTemplateWriteError(err)})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "创建成功"})
}

func (h *TemplateHandler) Update(c *gin.Context) {
	if !h.schema.TableExists("prompt_templates") {
		c.JSON(http.StatusServiceUnavailable, gin.H{"message": "提示词表不存在"})
		return
	}

	id := c.Param("id")
	var dto model.Prompt
	if err := c.ShouldBindJSON(&dto); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "请求参数格式错误"})
		return
	}

	name := strings.TrimSpace(dto.Name)
	content := strings.TrimSpace(dto.Content)
	if name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"message": "模板名称不能为空"})
		return
	}
	if content == "" {
		c.JSON(http.StatusBadRequest, gin.H{"message": "模板内容不能为空"})
		return
	}

	if errMsg := validateTemplateContent(dto.PromptKey, content); errMsg != "" {
		c.JSON(http.StatusBadRequest, gin.H{"message": errMsg})
		return
	}

	updates := map[string]interface{}{
		"name":         name,
		"category":     strings.TrimSpace(dto.Category),
		"content":      content,
		"description":  nullableString(dto.Description),
		"updated_time": gorm.Expr("NOW()"),
	}

	if dto.UsageCount != nil {
		if *dto.UsageCount < 0 {
			c.JSON(http.StatusBadRequest, gin.H{"message": "调用次数不能小于 0"})
			return
		}
		updates["usage_count"] = *dto.UsageCount
	}

	if h.schema.ColumnExists("prompt_templates", "is_active") {
		updates["is_active"] = dto.IsActive
	}
	if h.schema.ColumnExists("prompt_templates", "sort_order") {
		updates["sort_order"] = dto.SortOrder
	}
	if h.schema.ColumnExists("prompt_templates", "prompt_key") {
		updates["prompt_key"] = nullableString(dto.PromptKey)
	}
	if h.schema.ColumnExists("prompt_templates", "variables") {
		updates["variables"] = nullableString(dto.Variables)
	}
	if h.schema.ColumnExists("prompt_templates", "remark") {
		updates["remark"] = nullableString(dto.Remark)
	}

	tx := h.db.Table("prompt_templates").Where("id = ?", id).Updates(updates)
	if tx.Error != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": h.translateTemplateWriteError(tx.Error)})
		return
	}
	if tx.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"message": "模板不存在"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "更新成功"})
}

func (h *TemplateHandler) Delete(c *gin.Context) {
	if !h.schema.TableExists("prompt_templates") {
		c.JSON(http.StatusServiceUnavailable, gin.H{"message": "提示词表不存在"})
		return
	}

	id := c.Param("id")
	tx := h.db.Table("prompt_templates").Where("id = ?", id).Delete(nil)
	if tx.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "删除模板失败"})
		return
	}
	if tx.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"message": "模板不存在"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "删除成功"})
}

func (h *TemplateHandler) SetDefault(c *gin.Context) {
	if !h.schema.TableExists("prompt_templates") || !h.schema.ColumnExists("prompt_templates", "is_default") {
		c.JSON(http.StatusOK, gin.H{"message": "当前库未启用默认模板字段"})
		return
	}

	id := c.Param("id")
	var tpl model.Prompt
	if err := h.db.First(&tpl, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "模板不存在"})
		return
	}

	if tpl.Type != "official" {
		c.JSON(http.StatusBadRequest, gin.H{"message": "仅官方模板可设置默认"})
		return
	}
	if !tpl.IsActive {
		c.JSON(http.StatusBadRequest, gin.H{"message": "请先启用模板，再设置默认"})
		return
	}

	if err := h.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Table("prompt_templates").Where("category = ? AND type = ?", tpl.Category, "official").Update("is_default", false).Error; err != nil {
			return err
		}
		if err := tx.Table("prompt_templates").Where("id = ?", id).Update("is_default", true).Error; err != nil {
			return err
		}
		return nil
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "设置默认模板失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "设置成功"})
}

func (h *TemplateHandler) UpdateSortOrder(c *gin.Context) {
	if !h.schema.TableExists("prompt_templates") || !h.schema.ColumnExists("prompt_templates", "sort_order") {
		c.JSON(http.StatusOK, gin.H{"message": "当前库未启用排序字段"})
		return
	}

	id := c.Param("id")
	var body map[string]int
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "请求参数格式错误"})
		return
	}

	so, ok := body["sortOrder"]
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"message": "缺少 sortOrder 参数"})
		return
	}

	tx := h.db.Table("prompt_templates").Where("id = ?", id).Update("sort_order", so)
	if tx.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "更新排序失败"})
		return
	}
	if tx.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"message": "模板不存在"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "更新成功"})
}

func (h *TemplateHandler) BatchSortOrder(c *gin.Context) {
	if !h.schema.TableExists("prompt_templates") || !h.schema.ColumnExists("prompt_templates", "sort_order") {
		c.JSON(http.StatusOK, gin.H{"message": "当前库未启用排序字段"})
		return
	}

	var body struct {
		TemplateIDs []int64 `json:"templateIds"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "请求参数格式错误"})
		return
	}

	for i, tid := range body.TemplateIDs {
		if err := h.db.Table("prompt_templates").Where("id = ?", tid).Update("sort_order", i).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": "批量更新排序失败"})
			return
		}
	}

	c.JSON(http.StatusOK, gin.H{"message": "更新成功"})
}

func (h *TemplateHandler) buildTemplateWhere(c *gin.Context) (string, []interface{}) {
	clauses := []string{"1=1"}
	args := make([]interface{}, 0, 16)

	if category := strings.TrimSpace(c.Query("category")); category != "" {
		clauses = append(clauses, "COALESCE(pt.category, '') = ?")
		args = append(args, category)
	}

	if tType := strings.TrimSpace(c.Query("type")); tType != "" {
		clauses = append(clauses, "COALESCE(pt.type, '') = ?")
		args = append(args, tType)
	}

	if keyword := strings.TrimSpace(c.Query("keyword")); keyword != "" {
		pattern := "%" + keyword + "%"
		searchClauses := []string{
			"pt.name LIKE ?",
			"COALESCE(pt.description, '') LIKE ?",
			"COALESCE(pt.category, '') LIKE ?",
			"COALESCE(pt.type, '') LIKE ?",
			"COALESCE(pt.content, '') LIKE ?",
		}
		args = append(args, pattern, pattern, pattern, pattern, pattern)
		if h.schema.ColumnExists("prompt_templates", "remark") {
			searchClauses = append(searchClauses, "COALESCE(pt.remark, '') LIKE ?")
			args = append(args, pattern)
		}
		if h.schema.ColumnExists("prompt_templates", "prompt_key") {
			searchClauses = append(searchClauses, "COALESCE(pt.prompt_key, '') LIKE ?")
			args = append(args, pattern)
		}
		if h.schema.ColumnExists("prompt_templates", "variables") {
			searchClauses = append(searchClauses, "COALESCE(pt.variables, '') LIKE ?")
			args = append(args, pattern)
		}
		clauses = append(clauses, "("+strings.Join(searchClauses, " OR ")+")")
	}

	if active := normalizeBoolQuery(c.Query("active")); active != nil && h.schema.ColumnExists("prompt_templates", "is_active") {
		clauses = append(clauses, "COALESCE(pt.is_active, 1) = ?")
		args = append(args, *active)
	}

	scope := strings.ToLower(strings.TrimSpace(c.Query("scope")))
	switch scope {
	case "required":
		if h.schema.ColumnExists("prompt_templates", "prompt_key") {
			clauses = append(clauses, "COALESCE(pt.prompt_key, '') <> ''")
		} else {
			clauses = append(clauses, "1 = 0")
		}
	case "official":
		if h.schema.ColumnExists("prompt_templates", "prompt_key") {
			clauses = append(clauses, "COALESCE(pt.type, '') = ? AND COALESCE(pt.prompt_key, '') = ''")
			args = append(args, "official")
		} else {
			clauses = append(clauses, "COALESCE(pt.type, '') = ?")
			args = append(args, "official")
		}
	case "custom":
		if h.schema.ColumnExists("prompt_templates", "user_id") {
			clauses = append(clauses, "(COALESCE(pt.type, '') <> ? OR COALESCE(pt.user_id, 0) <> 0)")
			args = append(args, "official")
		} else {
			clauses = append(clauses, "COALESCE(pt.type, '') <> ?")
			args = append(args, "official")
		}
	}

	return " WHERE " + strings.Join(clauses, " AND "), args
}

func (h *TemplateHandler) templateSelectSQL(suffix string) string {
	favoriteJoin := ""
	favoriteCount := "0 as favorite_count"
	if h.schema.TableExists("prompt_template_favorites") {
		favoriteJoin = " LEFT JOIN prompt_template_favorites ptf ON ptf.template_id = pt.id "
		favoriteCount = "COUNT(DISTINCT ptf.user_id) as favorite_count"
	}

	isDefaultSelect := "false as is_default"
	if h.schema.ColumnExists("prompt_templates", "is_default") {
		isDefaultSelect = "COALESCE(pt.is_default, 0) as is_default"
	}

	sortOrderSelect := "0 as sort_order"
	if h.schema.ColumnExists("prompt_templates", "sort_order") {
		sortOrderSelect = "COALESCE(pt.sort_order, 0) as sort_order"
	}

	promptKeySelect := "'' as prompt_key"
	if h.schema.ColumnExists("prompt_templates", "prompt_key") {
		promptKeySelect = "COALESCE(pt.prompt_key, '') as prompt_key"
	}

	variablesSelect := "'' as variables"
	if h.schema.ColumnExists("prompt_templates", "variables") {
		variablesSelect = "COALESCE(pt.variables, '') as variables"
	}

	remarkSelect := "'' as remark"
	if h.schema.ColumnExists("prompt_templates", "remark") {
		remarkSelect = "COALESCE(pt.remark, '') as remark"
	}

	userIDSelect := "0 as user_id"
	if h.schema.ColumnExists("prompt_templates", "user_id") {
		userIDSelect = "COALESCE(pt.user_id, 0) as user_id"
	}

	return `SELECT
		pt.id,
		pt.name,
		COALESCE(pt.category, '') as category,
		COALESCE(pt.type, '') as type,
		` + userIDSelect + `,
		COALESCE(pt.content, '') as content,
		COALESCE(pt.description, '') as description,
		` + remarkSelect + `,
		` + promptKeySelect + `,
		` + variablesSelect + `,
		COALESCE(pt.usage_count, 0) as usage_count,
		COALESCE(pt.is_active, 1) as is_active,
		` + isDefaultSelect + `,
		` + sortOrderSelect + `,
		` + favoriteCount + `,
		DATE_FORMAT(pt.created_time, '%Y-%m-%d %H:%i:%s') as created_at,
		DATE_FORMAT(pt.updated_time, '%Y-%m-%d %H:%i:%s') as updated_at
		FROM prompt_templates pt` + favoriteJoin + suffix
}

func (h *TemplateHandler) templateOrderBy() string {
	sortParts := make([]string, 0, 3)
	if h.schema.ColumnExists("prompt_templates", "prompt_key") {
		sortParts = append(sortParts, "CASE WHEN COALESCE(pt.prompt_key, '') <> '' THEN 0 ELSE 1 END ASC")
	}
	if h.schema.ColumnExists("prompt_templates", "sort_order") {
		sortParts = append(sortParts, "pt.sort_order ASC")
	}
	sortParts = append(sortParts, "pt.id DESC")
	return strings.Join(sortParts, ", ")
}

func nullableString(value string) interface{} {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil
	}
	return trimmed
}

func normalizeBoolQuery(raw string) *int {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "enabled", "active", "on":
		value := 1
		return &value
	case "0", "false", "disabled", "inactive", "off":
		value := 0
		return &value
	default:
		return nil
	}
}

func (h *TemplateHandler) translateTemplateWriteError(err error) string {
	if err == nil {
		return "保存失败"
	}

	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "duplicate"):
		if strings.Contains(msg, "prompt_key") {
			return "prompt_key 已存在，请检查系统绑定键是否重复"
		}
		return "存在重复模板，请检查名称或唯一字段"
	default:
		return fmt.Sprintf("保存失败: %s", err.Error())
	}
}
