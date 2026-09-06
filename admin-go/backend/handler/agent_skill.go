package handler

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"novel-admin/model"
)

type AgentSkillHandler struct {
	db     *gorm.DB
	schema *schemaInspector
}

func NewAgentSkillHandler(db *gorm.DB) *AgentSkillHandler {
	return &AgentSkillHandler{db: db, schema: newSchemaInspector(db)}
}

func (h *AgentSkillHandler) List(c *gin.Context) {
	page := queryIntDefault(c, "page", 1)
	size := queryIntDefault(c, "size", 20)
	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = 20
	}
	if size > 1000 {
		size = 1000
	}

	if !h.schema.TableExists("agent_skills") {
		c.JSON(http.StatusOK, model.NewPageResult([]model.AgentSkill{}, 0, page, size))
		return
	}

	offset := (page - 1) * size
	query := h.db.Table("agent_skills")

	if keyword := strings.TrimSpace(c.Query("keyword")); keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where("name LIKE ? OR slug LIKE ? OR description LIKE ?", like, like, like)
	}
	if scope := strings.TrimSpace(c.Query("scope")); scope != "" && scope != "all" {
		query = query.Where("scope = ?", scope)
	}
	if category := strings.TrimSpace(c.Query("category")); category != "" && category != "all" {
		query = query.Where("category = ?", category)
	}
	if status := strings.TrimSpace(c.Query("status")); status != "" && status != "all" {
		query = query.Where("is_enabled = ?", status == "enabled")
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "统计 skill 失败"})
		return
	}

	var rows []model.AgentSkill
	if err := query.Order("is_system DESC, updated_at DESC").Limit(size).Offset(offset).Find(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "加载 skill 失败"})
		return
	}

	c.JSON(http.StatusOK, model.NewPageResult(rows, total, page, size))
}

func (h *AgentSkillHandler) Get(c *gin.Context) {
	if !h.schema.TableExists("agent_skills") {
		c.JSON(http.StatusNotFound, gin.H{"message": "skill 表不存在"})
		return
	}

	var row model.AgentSkill
	if err := h.db.Table("agent_skills").Where("id = ?", c.Param("id")).First(&row).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "skill 不存在"})
		return
	}

	c.JSON(http.StatusOK, row)
}

func (h *AgentSkillHandler) Create(c *gin.Context) {
	if !h.schema.TableExists("agent_skills") {
		c.JSON(http.StatusServiceUnavailable, gin.H{"message": "skill 表不存在"})
		return
	}

	var dto model.AgentSkill
	if err := c.ShouldBindJSON(&dto); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "请求参数格式错误"})
		return
	}
	if strings.TrimSpace(dto.Name) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"message": "skill 名称不能为空"})
		return
	}
	if strings.TrimSpace(dto.Slug) == "" {
		dto.Slug = strings.ToLower(strings.ReplaceAll(strings.TrimSpace(dto.Name), " ", "-"))
	}
	if strings.TrimSpace(dto.Scope) == "" {
		dto.Scope = "admin"
	}
	if err := h.db.Table("agent_skills").Create(&dto).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "创建 skill 失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "创建成功"})
}

func (h *AgentSkillHandler) Update(c *gin.Context) {
	if !h.schema.TableExists("agent_skills") {
		c.JSON(http.StatusServiceUnavailable, gin.H{"message": "skill 表不存在"})
		return
	}

	var dto model.AgentSkill
	if err := c.ShouldBindJSON(&dto); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "请求参数格式错误"})
		return
	}
	if strings.TrimSpace(dto.Name) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"message": "skill 名称不能为空"})
		return
	}

	updates := map[string]interface{}{
		"name":             dto.Name,
		"slug":             dto.Slug,
		"description":      dto.Description,
		"category":         dto.Category,
		"scope":            dto.Scope,
		"prompt_template_id": dto.PromptTemplateID,
		"config_json":      dto.ConfigJSON,
		"trigger_keywords": dto.TriggerKeywords,
		"tool_preferences": dto.ToolPreferences,
		"is_enabled":       dto.IsEnabled,
		"is_manual_only":   dto.IsManualOnly,
		"is_system":        dto.IsSystem,
	}

	if err := h.db.Table("agent_skills").Where("id = ?", c.Param("id")).Updates(updates).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "更新 skill 失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "更新成功"})
}

func (h *AgentSkillHandler) Delete(c *gin.Context) {
	if !h.schema.TableExists("agent_skills") {
		c.JSON(http.StatusServiceUnavailable, gin.H{"message": "skill 表不存在"})
		return
	}

	if err := h.db.Table("agent_skills").Where("id = ?", c.Param("id")).Delete(nil).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "删除 skill 失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "删除成功"})
}
