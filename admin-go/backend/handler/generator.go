package handler

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type GeneratorHandler struct{ db *gorm.DB }

func NewGeneratorHandler(db *gorm.DB) *GeneratorHandler { return &GeneratorHandler{db: db} }

type generatorPayload struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Icon        string `json:"icon"`
	Prompt      string `json:"prompt"`
	Category    string `json:"category"`
	SortOrder   int    `json:"sortOrder"`
	Status      *int   `json:"status"`
}

func (h *GeneratorHandler) List(c *gin.Context) {
	rows := make([]map[string]any, 0)
	err := h.db.Raw(`SELECT id, name, COALESCE(description,'') description, COALESCE(icon,'') icon,
		COALESCE(prompt,'') prompt, COALESCE(category,'') category, COALESCE(sort_order,0) sortOrder,
		COALESCE(status,1) status, created_at createdAt, updated_at updatedAt
		FROM ai_generator ORDER BY sort_order ASC, id ASC`).Scan(&rows).Error
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "读取生成器失败: " + err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"records": rows, "data": rows, "total": len(rows)})
}

func (h *GeneratorHandler) Get(c *gin.Context) {
	row := map[string]any{}
	err := h.db.Raw(`SELECT id, name, COALESCE(description,'') description, COALESCE(icon,'') icon,
		COALESCE(prompt,'') prompt, COALESCE(category,'') category, COALESCE(sort_order,0) sortOrder,
		COALESCE(status,1) status, created_at createdAt, updated_at updatedAt FROM ai_generator WHERE id = ?`, c.Param("id")).Scan(&row).Error
	if err != nil || len(row) == 0 {
		c.JSON(http.StatusNotFound, gin.H{"message": "生成器不存在"})
		return
	}
	c.JSON(http.StatusOK, row)
}

func (h *GeneratorHandler) Create(c *gin.Context) {
	var p generatorPayload
	if err := c.ShouldBindJSON(&p); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "请求参数错误"})
		return
	}
	if strings.TrimSpace(p.Name) == "" || strings.TrimSpace(p.Prompt) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"message": "名称和提示词不能为空"})
		return
	}
	status := 1
	if p.Status != nil {
		status = *p.Status
	}
	err := h.db.Exec(`INSERT INTO ai_generator (name,description,icon,prompt,category,sort_order,status,created_at,updated_at) VALUES (?,?,?,?,?,?,?,?,?)`, strings.TrimSpace(p.Name), strings.TrimSpace(p.Description), strings.TrimSpace(p.Icon), strings.TrimSpace(p.Prompt), strings.TrimSpace(p.Category), p.SortOrder, status, time.Now(), time.Now()).Error
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "创建生成器失败: " + err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "创建成功"})
}

func (h *GeneratorHandler) Update(c *gin.Context) {
	var p generatorPayload
	if err := c.ShouldBindJSON(&p); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "请求参数错误"})
		return
	}
	if strings.TrimSpace(p.Name) == "" || strings.TrimSpace(p.Prompt) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"message": "名称和提示词不能为空"})
		return
	}
	status := 1
	if p.Status != nil {
		status = *p.Status
	}
	result := h.db.Exec(`UPDATE ai_generator SET name=?,description=?,icon=?,prompt=?,category=?,sort_order=?,status=?,updated_at=? WHERE id=?`, strings.TrimSpace(p.Name), strings.TrimSpace(p.Description), strings.TrimSpace(p.Icon), strings.TrimSpace(p.Prompt), strings.TrimSpace(p.Category), p.SortOrder, status, time.Now(), c.Param("id"))
	if result.Error != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "更新生成器失败: " + result.Error.Error()})
		return
	}
	if result.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"message": "生成器不存在"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "更新成功"})
}

func (h *GeneratorHandler) Delete(c *gin.Context) {
	result := h.db.Exec(`DELETE FROM ai_generator WHERE id = ?`, c.Param("id"))
	if result.Error != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "删除生成器失败: " + result.Error.Error()})
		return
	}
	if result.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"message": "生成器不存在"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "删除成功"})
}
