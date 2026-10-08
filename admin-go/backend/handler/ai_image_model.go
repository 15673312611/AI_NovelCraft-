package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"novel-admin/model"
)

type AIImageModelHandler struct {
	db     *gorm.DB
	schema *schemaInspector
	client *http.Client
}

func NewAIImageModelHandler(db *gorm.DB) *AIImageModelHandler {
	h := &AIImageModelHandler{
		db:     db,
		schema: newSchemaInspector(db),
		client: &http.Client{Timeout: 60 * time.Second},
	}
	h.ensureTable()
	return h
}

func (h *AIImageModelHandler) ensureTable() {
	if h.db == nil {
		return
	}

	_ = h.db.Exec(`
		CREATE TABLE IF NOT EXISTS ai_image_models (
			id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
			model_id VARCHAR(100) NOT NULL,
			display_name VARCHAR(100) NOT NULL,
			provider VARCHAR(50) NOT NULL DEFAULT 'OpenAI-Compatible',
			api_base_url VARCHAR(255) NULL,
			api_key VARCHAR(255) NULL,
			cost_credits DOUBLE NOT NULL DEFAULT 5000,
			default_size VARCHAR(50) NOT NULL DEFAULT '768x1024',
			supported_sizes TEXT NULL,
			prompt_template TEXT NULL,
			available TINYINT(1) NOT NULL DEFAULT 1,
			is_default TINYINT(1) NOT NULL DEFAULT 0,
			sort_order INT NOT NULL DEFAULT 0,
			description VARCHAR(500) NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
			UNIQUE KEY uk_ai_image_model_model_id (model_id),
			KEY idx_image_model_available (available, sort_order)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
	`).Error

	_ = h.db.Exec(`
		CREATE TABLE IF NOT EXISTS novel_cover_history (
			id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
			user_id BIGINT NOT NULL,
			novel_id BIGINT NULL,
			novel_title VARCHAR(255) NOT NULL DEFAULT '',
			novel_description TEXT NULL,
			prompt TEXT NOT NULL,
			model_id VARCHAR(100) NOT NULL,
			image_urls LONGTEXT NOT NULL,
			aspect_ratio VARCHAR(50) NOT NULL DEFAULT '3:4',
			cost_credits DOUBLE NOT NULL DEFAULT 0,
			status VARCHAR(50) NOT NULL DEFAULT 'SUCCESS',
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			KEY idx_cover_user_created (user_id, created_at)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
	`).Error

	h.schema.tables["ai_image_models"] = true
	h.schema.tables["novel_cover_history"] = true

	var count int64
	_ = h.db.Raw("SELECT COUNT(*) FROM ai_image_models").Scan(&count).Error
	if count == 0 {
		defaultSizes := `["768x1024","1024x1024","720x1280","1280x720"]`
		seeds := []model.AIImageModel{
			{
				ModelID:        "black-forest-labs/FLUX.1-schnell",
				DisplayName:    "FLUX.1 极速版 (推荐)",
				Provider:       "OpenAI-Compatible",
				CostCredits:    3000,
				DefaultSize:    "768x1024",
				SupportedSizes: defaultSizes,
				PromptTemplate: "商业小说精美封面插画，高清杰作：",
				Available:      true,
				IsDefault:      true,
				SortOrder:      1,
				Description:    "新一代 FLUX.1 极速架构，构图大气，质感细腻",
				CreatedAt:      time.Now(),
				UpdatedAt:      time.Now(),
			},
			{
				ModelID:        "dall-e-3",
				DisplayName:    "DALL-E 3 高清版",
				Provider:       "OpenAI-Compatible",
				CostCredits:    8000,
				DefaultSize:    "1024x1024",
				SupportedSizes: `["1024x1024","1024x1792","1792x1024"]`,
				PromptTemplate: "Professional novel book cover illustration, masterpiece: ",
				Available:      true,
				IsDefault:      false,
				SortOrder:      2,
				Description:    "OpenAI 顶级文生图模型，语义理解极强，画面故事感顶尖",
				CreatedAt:      time.Now(),
				UpdatedAt:      time.Now(),
			},
			{
				ModelID:        "stabilityai/stable-diffusion-3-5-large",
				DisplayName:    "SD 3.5 Large",
				Provider:       "OpenAI-Compatible",
				CostCredits:    5000,
				DefaultSize:    "768x1024",
				SupportedSizes: defaultSizes,
				PromptTemplate: "High quality novel cover art: ",
				Available:      true,
				IsDefault:      false,
				SortOrder:      3,
				Description:    "Stability AI 旗舰大模型，支持多样化艺术风格与多主体构图",
				CreatedAt:      time.Now(),
				UpdatedAt:      time.Now(),
			},
		}
		for _, seed := range seeds {
			_ = h.db.Create(&seed).Error
		}
	}
}

// aiImageModelBody is the JSON input for Create/Update. It shadows the embedded
// APIKey (json:"-") and CostCredits so the API key can still be written while
// never being serialized back, and so an explicitly-provided CostCredits can be
// distinguished from an omitted one.
type aiImageModelBody struct {
	model.AIImageModel
	APIKey      string   `json:"apiKey"`
	CostCredits *float64 `json:"costCredits"`
}

func (h *AIImageModelHandler) List(c *gin.Context) {
	h.ensureTable()

	var models []model.AIImageModel
	h.db.Order("sort_order ASC, id ASC").Find(&models)
	for i := range models {
		models[i].APIKeyMasked = maskAPIKey(models[i].APIKey)
	}
	c.JSON(http.StatusOK, models)
}

func (h *AIImageModelHandler) Get(c *gin.Context) {
	h.ensureTable()

	id := c.Param("id")
	var m model.AIImageModel
	if err := h.db.First(&m, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "图片模型不存在"})
		return
	}
	m.APIKeyMasked = maskAPIKey(m.APIKey)
	c.JSON(http.StatusOK, m)
}

func (h *AIImageModelHandler) Create(c *gin.Context) {
	h.ensureTable()

	var body aiImageModelBody
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "请求参数错误"})
		return
	}
	m := body.AIImageModel
	m.APIKey = strings.TrimSpace(body.APIKey)
	if body.CostCredits != nil {
		m.CostCredits = *body.CostCredits
	}

	m.ModelID = strings.TrimSpace(m.ModelID)
	m.DisplayName = strings.TrimSpace(m.DisplayName)
	m.Provider = strings.TrimSpace(m.Provider)
	if m.Provider == "" {
		m.Provider = "OpenAI-Compatible"
	}
	if m.ModelID == "" || m.DisplayName == "" {
		c.JSON(http.StatusBadRequest, gin.H{"message": "模型ID和显示名称不能为空"})
		return
	}
	if m.CostCredits <= 0 {
		m.CostCredits = 5000
	}
	if strings.TrimSpace(m.DefaultSize) == "" {
		m.DefaultSize = "768x1024"
	}
	if strings.TrimSpace(m.SupportedSizes) == "" {
		m.SupportedSizes = `["768x1024","1024x1024","720x1280","1280x720"]`
	}

	if err := h.db.Create(&m).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "添加模型失败: " + err.Error()})
		return
	}

	m.APIKeyMasked = maskAPIKey(m.APIKey)
	c.JSON(http.StatusOK, m)
}

func (h *AIImageModelHandler) Update(c *gin.Context) {
	h.ensureTable()

	id := c.Param("id")
	var body aiImageModelBody
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "请求参数错误"})
		return
	}
	m := body.AIImageModel
	m.APIKey = strings.TrimSpace(body.APIKey)
	if body.CostCredits != nil {
		m.CostCredits = *body.CostCredits
	}

	m.ModelID = strings.TrimSpace(m.ModelID)
	m.DisplayName = strings.TrimSpace(m.DisplayName)
	m.Provider = strings.TrimSpace(m.Provider)
	if m.Provider == "" {
		m.Provider = "OpenAI-Compatible"
	}
	if m.ModelID == "" || m.DisplayName == "" {
		c.JSON(http.StatusBadRequest, gin.H{"message": "模型ID和显示名称不能为空"})
		return
	}
	if body.CostCredits != nil && *body.CostCredits <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"message": "消耗积分必须大于 0"})
		return
	}

	updates := map[string]interface{}{
		"model_id":        m.ModelID,
		"display_name":    m.DisplayName,
		"provider":        m.Provider,
		"api_base_url":    m.APIBaseURL,
		"cost_credits":    m.CostCredits,
		"default_size":    m.DefaultSize,
		"supported_sizes": m.SupportedSizes,
		"prompt_template": m.PromptTemplate,
		"sort_order":      m.SortOrder,
		"description":     m.Description,
		"updated_at":      time.Now(),
	}
	if m.APIKey != "" && !strings.Contains(m.APIKey, "***") {
		updates["api_key"] = m.APIKey
	}

	result := h.db.Model(&model.AIImageModel{}).Where("id = ?", id).Updates(updates)
	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "更新失败: " + result.Error.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "更新成功"})
}

func (h *AIImageModelHandler) Delete(c *gin.Context) {
	h.ensureTable()

	id := c.Param("id")
	if err := h.db.Delete(&model.AIImageModel{}, id).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "删除失败: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "删除成功"})
}

func (h *AIImageModelHandler) SetDefault(c *gin.Context) {
	h.ensureTable()

	id := c.Param("id")
	var target model.AIImageModel
	if err := h.db.First(&target, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "图片模型不存在"})
		return
	}

	err := h.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.AIImageModel{}).Where("1=1").Update("is_default", false).Error; err != nil {
			return err
		}
		return tx.Model(&model.AIImageModel{}).Where("id = ?", id).Update("is_default", true).Error
	})

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "设置默认模型失败: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "已设置为默认图片模型"})
}

func (h *AIImageModelHandler) ToggleAvailable(c *gin.Context) {
	h.ensureTable()

	id := c.Param("id")
	var m model.AIImageModel
	if err := h.db.First(&m, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "模型不存在"})
		return
	}

	m.Available = !m.Available
	h.db.Model(&m).Update("available", m.Available)

	c.JSON(http.StatusOK, gin.H{
		"message":   "状态已更新",
		"available": m.Available,
	})
}

func (h *AIImageModelHandler) TestConnection(c *gin.Context) {
	h.ensureTable()

	id := c.Param("id")
	var m model.AIImageModel
	if err := h.db.First(&m, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "模型不存在"})
		return
	}

	apiKey := strings.TrimSpace(m.APIKey)
	baseURL := strings.TrimSpace(m.APIBaseURL)

	if apiKey == "" {
		var cfgVal string
		_ = h.db.Raw("SELECT config_value FROM system_ai_config WHERE config_key = 'ai_api_key' LIMIT 1").Scan(&cfgVal).Error
		apiKey = strings.TrimSpace(cfgVal)
	}
	if baseURL == "" {
		var cfgVal string
		_ = h.db.Raw("SELECT config_value FROM system_ai_config WHERE config_key = 'ai_api_base_url' LIMIT 1").Scan(&cfgVal).Error
		baseURL = strings.TrimSpace(cfgVal)
	}
	if baseURL == "" {
		baseURL = "https://api.siliconflow.cn/v1"
	}

	if apiKey == "" {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "未配置 API Key，请先填写模型专属 Key 或全局 API Key",
		})
		return
	}

	endpoint := strings.TrimRight(baseURL, "/")
	if !strings.HasSuffix(endpoint, "/images/generations") {
		if !strings.Contains(endpoint, "/v1") && !strings.Contains(endpoint, "/api") {
			endpoint += "/v1"
		}
		endpoint += "/images/generations"
	}

	prompt := "A beautiful novel book cover, cinematic lighting, masterpiece"
	if strings.TrimSpace(m.PromptTemplate) != "" {
		prompt = strings.TrimSpace(m.PromptTemplate) + " " + prompt
	}

	payload := map[string]any{
		"model":           m.ModelID,
		"prompt":          prompt,
		"n":               1,
		"size":            "1024x1024",
		"response_format": "url",
	}

	data, _ := json.Marshal(payload)
	reqCtx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Second)
	defer cancel()

	start := time.Now()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, endpoint, bytes.NewReader(data))
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": "构建请求失败: " + err.Error()})
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)

	resp, err := h.client.Do(req)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success":   false,
			"latencyMs": latency,
			"message":   "连接超时或网络错误: " + err.Error(),
		})
		return
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	snippet := string(body)
	if len(snippet) > 200 {
		snippet = snippet[:200] + "..."
	}

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		c.JSON(http.StatusOK, gin.H{
			"success":         true,
			"statusCode":      resp.StatusCode,
			"latencyMs":       latency,
			"message":         "图片模型接口连通正常！",
			"responseSnippet": snippet,
		})
	} else {
		c.JSON(http.StatusOK, gin.H{
			"success":         false,
			"statusCode":      resp.StatusCode,
			"latencyMs":       latency,
			"message":         fmt.Sprintf("接口响应异常 (HTTP %d)", resp.StatusCode),
			"responseSnippet": snippet,
		})
	}
}
