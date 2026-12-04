package handler

import (
	"errors"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	mysqlDriver "github.com/go-sql-driver/mysql"
	"gorm.io/gorm"

	"novel-admin/model"
)

type AIModelHandler struct {
	db     *gorm.DB
	schema *schemaInspector
}

type aiRouteConfigDef struct {
	PrimaryKey  string
	FallbackKey string
	LegacyKey   string
}

const (
	maxSystemNewUserGiftCredits = 1000000.0
	maxSystemDailyFreeCredits   = 1000000.0
)

var aiRouteConfigDefs = []aiRouteConfigDef{
	{
		PrimaryKey:  "ai_route.chapter_summary.primary_model",
		FallbackKey: "ai_route.chapter_summary.fallback_model",
		LegacyKey:   "ai_route.chapter_summary.model",
	},
	{
		PrimaryKey:  "ai_route.narrative_ledger_roll.primary_model",
		FallbackKey: "ai_route.narrative_ledger_roll.fallback_model",
		LegacyKey:   "ai_route.narrative_ledger_roll.model",
	},
	{
		PrimaryKey:  "ai_route.ledger_consolidate.primary_model",
		FallbackKey: "ai_route.ledger_consolidate.fallback_model",
		LegacyKey:   "ai_route.ledger_consolidate.model",
	},
	{
		PrimaryKey:  "ai_route.inspiration_read.primary_model",
		FallbackKey: "ai_route.inspiration_read.fallback_model",
		LegacyKey:   "ai_route.inspiration_read.model",
	},
	{
		PrimaryKey:  "ai_route.inspiration_consolidate.primary_model",
		FallbackKey: "ai_route.inspiration_consolidate.fallback_model",
		LegacyKey:   "ai_route.inspiration_consolidate.model",
	},
	{
		PrimaryKey:  "ai_route.trace_removal_strong.primary_model",
		FallbackKey: "ai_route.trace_removal_strong.fallback_model",
		LegacyKey:   "ai_route.trace_removal_strong.model",
	},
}

func NewAIModelHandler(db *gorm.DB) *AIModelHandler {
	return &AIModelHandler{db: db, schema: newSchemaInspector(db)}
}

func (h *AIModelHandler) List(c *gin.Context) {
	if !h.schema.TableExists("ai_model") {
		c.JSON(http.StatusOK, []model.AIModel{})
		return
	}

	var models []model.AIModel
	h.db.Order("sort_order ASC, id ASC").Find(&models)
	c.JSON(http.StatusOK, models)
}

func (h *AIModelHandler) Available(c *gin.Context) {
	if !h.schema.TableExists("ai_model") {
		c.JSON(http.StatusOK, []model.AIModel{})
		return
	}

	var models []model.AIModel
	h.db.Where("available = ?", true).Order("sort_order ASC, id ASC").Find(&models)
	c.JSON(http.StatusOK, models)
}

func (h *AIModelHandler) Get(c *gin.Context) {
	if !h.schema.TableExists("ai_model") {
		c.JSON(http.StatusNotFound, gin.H{"message": "AI 模型表不存在"})
		return
	}

	id := c.Param("id")
	var m model.AIModel
	if err := h.db.First(&m, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "模型不存在"})
		return
	}

	c.JSON(http.StatusOK, m)
}

func (h *AIModelHandler) Create(c *gin.Context) {
	if !h.schema.TableExists("ai_model") {
		c.JSON(http.StatusServiceUnavailable, gin.H{"message": "AI 模型表不存在"})
		return
	}

	var m model.AIModel
	if err := c.ShouldBindJSON(&m); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "请求参数错误"})
		return
	}

	normalizeAIModel(&m)
	if err := validateAIModel(m); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
		return
	}

	if err := h.db.Create(&m).Error; err != nil {
		writeAIModelDBError(c, err)
		return
	}

	c.JSON(http.StatusOK, m)
}

func (h *AIModelHandler) Update(c *gin.Context) {
	if !h.schema.TableExists("ai_model") {
		c.JSON(http.StatusServiceUnavailable, gin.H{"message": "AI 模型表不存在"})
		return
	}

	id := c.Param("id")
	var m model.AIModel
	if err := c.ShouldBindJSON(&m); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "请求参数错误"})
		return
	}

	normalizeAIModel(&m)
	if err := validateAIModel(m); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
		return
	}

	result := h.db.Model(&model.AIModel{}).Where("id = ?", id).Updates(map[string]interface{}{
		"model_id":            m.ModelID,
		"display_name":        m.DisplayName,
		"provider":            m.Provider,
		"api_base_url":        m.APIBaseURL,
		"api_key_ref":         m.APIKeyRef,
		"max_tokens":          m.MaxTokens,
		"cost_per_1k":         m.CostPer1k,
		"input_price_per_1k":  m.InputPricePer1k,
		"output_price_per_1k": m.OutputPricePer1k,
		"cost_multiplier":     m.CostMultiplier,
		"temperature":         m.Temperature,
		"available":           m.Available,
		"sort_order":          m.SortOrder,
		"description":         m.Description,
	})
	if result.Error != nil {
		writeAIModelDBError(c, result.Error)
		return
	}
	if result.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"message": "模型不存在"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"success": true, "message": "更新成功"})
}

func (h *AIModelHandler) Delete(c *gin.Context) {
	if !h.schema.TableExists("ai_model") {
		c.JSON(http.StatusServiceUnavailable, gin.H{"success": false, "message": "AI 模型表不存在"})
		return
	}

	id := c.Param("id")
	if err := h.db.Delete(&model.AIModel{}, id).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "删除失败: " + err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "删除成功"})
}

func (h *AIModelHandler) SetDefault(c *gin.Context) {
	if !h.schema.TableExists("ai_model") {
		c.JSON(http.StatusServiceUnavailable, gin.H{"success": false, "message": "AI 模型表不存在"})
		return
	}

	id := c.Param("id")
	var target model.AIModel
	if err := h.db.First(&target, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "模型不存在"})
		return
	}
	err := h.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.AIModel{}).Where("is_default = ?", true).Update("is_default", false).Error; err != nil {
			return err
		}
		return tx.Model(&model.AIModel{}).Where("id = ?", id).Update("is_default", true).Error
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "设置默认模型失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "设置成功"})
}

func (h *AIModelHandler) ToggleAvailable(c *gin.Context) {
	if !h.schema.TableExists("ai_model") {
		c.JSON(http.StatusServiceUnavailable, gin.H{"success": false, "message": "AI 模型表不存在"})
		return
	}

	id := c.Param("id")
	var m model.AIModel
	if err := h.db.First(&m, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "模型不存在"})
		return
	}

	h.db.Model(&m).Update("available", !m.Available)
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "切换成功"})
}

func (h *AIModelHandler) GetConfigs(c *gin.Context) {
	if !h.schema.TableExists("system_ai_config") {
		c.JSON(http.StatusOK, []model.SystemAIConfig{})
		return
	}

	var configs []model.SystemAIConfig
	h.db.Find(&configs)
	for i := range configs {
		if isSensitiveConfigKey(configs[i].ConfigKey) {
			configs[i].ConfigValue = maskAPIKey(configs[i].ConfigValue)
		}
	}
	c.JSON(http.StatusOK, configs)
}

func (h *AIModelHandler) GetAPIConfigs(c *gin.Context) {
	providers := []string{"deepseek", "qwen", "kimi", "openai"}
	result := make(map[string]map[string]string)
	for _, p := range providers {
		apiKey := h.getConfig(p + "_api_key")
		baseURL := h.getConfig(p + "_base_url")
		configured := "false"
		if apiKey != "" {
			configured = "true"
		}
		result[p] = map[string]string{
			"apiKey":     maskAPIKey(apiKey),
			"baseUrl":    baseURL,
			"configured": configured,
		}
	}
	c.JSON(http.StatusOK, result)
}

// allowedAPIConfigProviders mirrors the provider list exposed by GetAPIConfigs.
var allowedAPIConfigProviders = map[string]struct{}{
	"deepseek": {},
	"qwen":     {},
	"kimi":     {},
	"openai":   {},
}

func (h *AIModelHandler) UpdateAPIConfig(c *gin.Context) {
	provider := c.Param("provider")
	if _, ok := allowedAPIConfigProviders[strings.ToLower(strings.TrimSpace(provider))]; !ok {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "不支持的 provider"})
		return
	}
	var body map[string]string
	c.ShouldBindJSON(&body)

	apiKey := body["apiKey"]
	baseURL := body["baseUrl"]
	if apiKey != "" && !containsMask(apiKey) {
		h.upsertConfig(provider+"_api_key", apiKey)
	}
	if baseURL != "" {
		h.upsertConfig(provider+"_base_url", baseURL)
	}

	c.JSON(http.StatusOK, gin.H{"success": true, "message": "配置更新成功"})
}

func (h *AIModelHandler) GetSystemSettings(c *gin.Context) {
	keys := []string{
		"new_user_gift_credits",
		"min_balance_warning",
		"ai_api_base_url",
		"ai_api_key",
		"ai_fallback_model",
		"daily_free_credits_enabled",
		"daily_free_credits_amount",
		"cover_prompt_enhancement_template",
		"cover_prompt_output_format",
	}
	for _, routeDef := range aiRouteConfigDefs {
		keys = append(keys, routeDef.PrimaryKey, routeDef.FallbackKey)
	}

	defaults := map[string]string{
		"new_user_gift_credits":             "100",
		"min_balance_warning":               "10",
		"ai_api_base_url":                   "",
		"ai_api_key":                        "",
		"ai_fallback_model":                 "",
		"daily_free_credits_enabled":        "true",
		"daily_free_credits_amount":         "50000",
		"cover_prompt_enhancement_template": "",
		"cover_prompt_output_format":        "",
	}
	for _, routeDef := range aiRouteConfigDefs {
		defaults[routeDef.PrimaryKey] = ""
		defaults[routeDef.FallbackKey] = ""
	}

	result := make(map[string]string)
	for _, k := range keys {
		v := h.getConfig(k)
		if v == "" {
			if legacyKey := legacyRouteKey(k); legacyKey != "" {
				v = h.getConfig(legacyKey)
			}
		}
		if v == "" {
			v = defaults[k]
		}
		if k == "ai_api_key" && v != "" {
			v = maskAPIKey(v)
		}
		result[k] = v
	}

	c.JSON(http.StatusOK, result)
}

func (h *AIModelHandler) UpdateSystemSettings(c *gin.Context) {
	var settings map[string]string
	c.ShouldBindJSON(&settings)

	for k, v := range settings {
		if !isAllowedSystemSettingKey(k) {
			continue
		}
		normalized, err := normalizeSystemSettingValue(k, v)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
			return
		}
		v = normalized
		if k == "ai_api_key" && (v == "" || containsMask(v)) {
			continue
		}
		h.upsertConfig(k, v)
		if legacyKey := legacyRouteKey(k); legacyKey != "" {
			h.upsertConfig(legacyKey, v)
		}
	}

	c.JSON(http.StatusOK, gin.H{"success": true, "message": "设置更新成功"})
}

func isAllowedSystemSettingKey(key string) bool {
	switch strings.TrimSpace(key) {
	case "new_user_gift_credits",
		"min_balance_warning",
		"ai_api_base_url",
		"ai_api_key",
		"ai_fallback_model",
		"daily_free_credits_enabled",
		"daily_free_credits_amount",
		"cover_prompt_enhancement_template",
		"cover_prompt_output_format":
		return true
	}
	for _, routeDef := range aiRouteConfigDefs {
		if key == routeDef.PrimaryKey || key == routeDef.FallbackKey || key == routeDef.LegacyKey {
			return true
		}
	}
	return false
}

func normalizeSystemSettingValue(key, value string) (string, error) {
	value = strings.TrimSpace(value)
	switch strings.TrimSpace(key) {
	case "new_user_gift_credits":
		amount, err := parseBoundedSystemAmount(value, maxSystemNewUserGiftCredits)
		if err != nil {
			return "", errors.New("注册赠送字数金额异常")
		}
		return strconv.FormatFloat(amount, 'f', -1, 64), nil
	case "daily_free_credits_amount":
		amount, err := parseBoundedSystemAmount(value, maxSystemDailyFreeCredits)
		if err != nil {
			return "", errors.New("每日免费字数金额异常")
		}
		return strconv.FormatFloat(amount, 'f', -1, 64), nil
	default:
		return value, nil
	}
}

func parseBoundedSystemAmount(value string, max float64) (float64, error) {
	amount, err := strconv.ParseFloat(value, 64)
	if err != nil || math.IsNaN(amount) || math.IsInf(amount, 0) || amount < 0 || amount > max {
		return 0, errors.New("invalid amount")
	}
	return amount, nil
}

func legacyRouteKey(primaryKey string) string {
	for _, routeDef := range aiRouteConfigDefs {
		if routeDef.PrimaryKey == primaryKey {
			return routeDef.LegacyKey
		}
	}
	return ""
}

func (h *AIModelHandler) GetHealthOverview(c *gin.Context) {
	if !h.schema.TableExists("ai_model_call_logs") {
		c.JSON(http.StatusOK, gin.H{
			"errorsOnly":     true,
			"windowHours":    24,
			"bucketMinutes":  60,
			"buckets":        []string{},
			"models":         []gin.H{},
			"recentFailures": []gin.H{},
			"totalRequests":  int64(0),
			"totalFailures":  int64(0),
		})
		return
	}

	hours := queryIntDefault(c, "hours", 24)
	if hours < 1 {
		hours = 1
	}
	if hours > 168 {
		hours = 168
	}

	bucketMinutes := queryIntDefault(c, "bucketMinutes", 60)
	if bucketMinutes < 5 {
		bucketMinutes = 5
	}
	if bucketMinutes > 720 {
		bucketMinutes = 720
	}

	type healthBucketRow struct {
		RequestedModel string `json:"requestedModel"`
		DisplayName    string `json:"displayName"`
		BucketStart    string `json:"bucketStart"`
		Total          int64  `json:"total"`
		SuccessCount   int64  `json:"successCount"`
		FailureCount   int64  `json:"failureCount"`
	}
	type healthSegment struct {
		BucketStart  string  `json:"bucketStart"`
		Total        int64   `json:"total"`
		SuccessCount int64   `json:"successCount"`
		FailureCount int64   `json:"failureCount"`
		SuccessRate  float64 `json:"successRate"`
	}
	type healthSeries struct {
		ModelID      string          `json:"modelId"`
		DisplayName  string          `json:"displayName"`
		Total        int64           `json:"total"`
		SuccessCount int64           `json:"successCount"`
		FailureCount int64           `json:"failureCount"`
		SuccessRate  float64         `json:"successRate"`
		Segments     []healthSegment `json:"segments"`
	}
	type recentFailure struct {
		ModelID      string `json:"modelId"`
		DisplayName  string `json:"displayName"`
		SceneLabel   string `json:"sceneLabel"`
		TaskType     string `json:"taskType"`
		AttemptType  string `json:"attemptType"`
		ErrorType    string `json:"errorType"`
		ErrorMessage string `json:"errorMessage"`
		DurationMs   int64  `json:"durationMs"`
		CreatedAt    string `json:"createdAt"`
	}

	bucketDuration := time.Duration(bucketMinutes) * time.Minute
	endTime := time.Now().Truncate(bucketDuration).Add(bucketDuration)
	startTime := endTime.Add(-time.Duration(hours) * time.Hour)

	buckets := make([]string, 0)
	for t := startTime; t.Before(endTime); t = t.Add(bucketDuration) {
		buckets = append(buckets, t.Format("2006-01-02 15:04:05"))
	}

	displayExpr := "l.requested_model"
	joinClause := ""
	if h.schema.TableExists("ai_model") {
		displayExpr = "COALESCE(m.display_name, l.requested_model)"
		joinClause = "LEFT JOIN ai_model m ON m.model_id = l.requested_model"
	}

	query := `
		SELECT
			l.requested_model AS requested_model,
			` + displayExpr + ` AS display_name,
			DATE_FORMAT(
				FROM_UNIXTIME(FLOOR(UNIX_TIMESTAMP(l.created_at) / (? * 60)) * (? * 60)),
				'%Y-%m-%d %H:%i:%s'
			) AS bucket_start,
			COUNT(*) AS total,
			SUM(CASE WHEN l.success = 1 THEN 1 ELSE 0 END) AS success_count,
			SUM(CASE WHEN l.success = 0 THEN 1 ELSE 0 END) AS failure_count
		FROM ai_model_call_logs l
		` + joinClause + `
		WHERE l.success = 0 AND l.created_at >= ? AND l.created_at < ?
		GROUP BY l.requested_model, ` + displayExpr + `, bucket_start
		ORDER BY l.requested_model ASC, bucket_start ASC
	`

	rows := make([]healthBucketRow, 0)
	h.db.Raw(query, bucketMinutes, bucketMinutes, startTime, endTime).Scan(&rows)

	modelMap := make(map[string]*healthSeries)
	segmentMap := make(map[string]map[string]healthSegment)
	var totalRequests int64
	var totalFailures int64

	for _, row := range rows {
		if _, ok := modelMap[row.RequestedModel]; !ok {
			modelMap[row.RequestedModel] = &healthSeries{
				ModelID:     row.RequestedModel,
				DisplayName: row.DisplayName,
			}
		}

		series := modelMap[row.RequestedModel]
		series.Total += row.Total
		series.SuccessCount += row.SuccessCount
		series.FailureCount += row.FailureCount
		totalRequests += row.Total
		totalFailures += row.FailureCount

		if _, ok := segmentMap[row.RequestedModel]; !ok {
			segmentMap[row.RequestedModel] = make(map[string]healthSegment)
		}

		successRate := 0.0
		if row.Total > 0 {
			successRate = float64(row.SuccessCount) / float64(row.Total)
		}
		segmentMap[row.RequestedModel][row.BucketStart] = healthSegment{
			BucketStart:  row.BucketStart,
			Total:        row.Total,
			SuccessCount: row.SuccessCount,
			FailureCount: row.FailureCount,
			SuccessRate:  successRate,
		}
	}

	models := make([]healthSeries, 0, len(modelMap))
	for _, series := range modelMap {
		if series.Total > 0 {
			series.SuccessRate = float64(series.SuccessCount) / float64(series.Total)
		}

		series.Segments = make([]healthSegment, 0, len(buckets))
		for _, bucket := range buckets {
			if segment, ok := segmentMap[series.ModelID][bucket]; ok {
				series.Segments = append(series.Segments, segment)
			} else {
				series.Segments = append(series.Segments, healthSegment{BucketStart: bucket})
			}
		}

		models = append(models, *series)
	}

	sort.Slice(models, func(i, j int) bool {
		if models[i].FailureCount == models[j].FailureCount {
			return models[i].Total > models[j].Total
		}
		return models[i].FailureCount > models[j].FailureCount
	})

	recentFailures := make([]recentFailure, 0)
	failuresQuery := `
		SELECT
			l.requested_model AS model_id,
			` + displayExpr + ` AS display_name,
			COALESCE(NULLIF(l.scene_label, ''), l.task_type) AS scene_label,
			l.task_type AS task_type,
			l.attempt_type AS attempt_type,
			COALESCE(l.error_type, '') AS error_type,
			COALESCE(l.error_message, '') AS error_message,
			COALESCE(l.duration_ms, 0) AS duration_ms,
			DATE_FORMAT(l.created_at, '%Y-%m-%d %H:%i:%s') AS created_at
		FROM ai_model_call_logs l
		` + joinClause + `
		WHERE l.success = 0 AND l.created_at >= ?
		ORDER BY l.created_at DESC
		LIMIT 20
	`
	h.db.Raw(failuresQuery, startTime).Scan(&recentFailures)

	c.JSON(http.StatusOK, gin.H{
		"errorsOnly":     true,
		"windowHours":    hours,
		"bucketMinutes":  bucketMinutes,
		"buckets":        buckets,
		"models":         models,
		"recentFailures": recentFailures,
		"totalRequests":  totalRequests,
		"totalFailures":  totalFailures,
	})
}

func (h *AIModelHandler) getConfig(key string) string {
	if !h.schema.TableExists("system_ai_config") {
		return ""
	}

	var val string
	h.db.Raw("SELECT config_value FROM system_ai_config WHERE config_key=?", key).Scan(&val)
	return val
}

func (h *AIModelHandler) upsertConfig(key, value string) {
	if !h.schema.TableExists("system_ai_config") {
		return
	}

	h.db.Exec(`INSERT INTO system_ai_config (config_key, config_value) VALUES (?,?)
		ON DUPLICATE KEY UPDATE config_value=?`, key, value, value)
}

func maskAPIKey(key string) string {
	key = strings.TrimSpace(key)
	if key == "" {
		return ""
	}
	if len(key) < 8 {
		return "***"
	}
	return key[:4] + "***" + key[len(key)-4:]
}

func isSensitiveConfigKey(key string) bool {
	normalized := strings.ToLower(strings.TrimSpace(key))
	sensitiveParts := []string{"key", "secret", "token", "password", "passwd", "pwd"}
	for _, part := range sensitiveParts {
		if strings.Contains(normalized, part) {
			return true
		}
	}
	return false
}

func containsMask(s string) bool {
	for i := 0; i < len(s)-2; i++ {
		if s[i] == '*' && s[i+1] == '*' && s[i+2] == '*' {
			return true
		}
	}
	return false
}

func normalizeAIModel(m *model.AIModel) {
	m.ModelID = strings.TrimSpace(m.ModelID)
	m.DisplayName = strings.TrimSpace(m.DisplayName)
	m.Provider = strings.TrimSpace(m.Provider)
	m.APIBaseURL = strings.TrimSpace(m.APIBaseURL)
	m.APIKeyRef = strings.TrimSpace(m.APIKeyRef)
	m.Description = strings.TrimSpace(m.Description)

	if m.Provider == "" {
		m.Provider = "OpenAI-Compatible"
	}
	if m.MaxTokens <= 0 {
		m.MaxTokens = 8192
	}
	if m.CostMultiplier <= 0 {
		m.CostMultiplier = 1
	}
}

func validateAIModel(m model.AIModel) error {
	if m.ModelID == "" {
		return errors.New("请输入模型 ID")
	}
	if m.DisplayName == "" {
		return errors.New("请输入显示名称")
	}
	if m.Temperature < 0 || m.Temperature > 2 {
		return errors.New("模型温度需要在 0 到 2 之间")
	}
	if m.SortOrder < 0 {
		return errors.New("排序不能小于 0")
	}
	return nil
}

func writeAIModelDBError(c *gin.Context, err error) {
	var mysqlErr *mysqlDriver.MySQLError
	if errors.As(err, &mysqlErr) {
		switch mysqlErr.Number {
		case 1062:
			c.JSON(http.StatusConflict, gin.H{"message": "模型 ID 已存在"})
			return
		case 1406:
			c.JSON(http.StatusBadRequest, gin.H{"message": "模型信息过长，请缩短后重试"})
			return
		}
	}

	c.JSON(http.StatusInternalServerError, gin.H{"message": "保存模型失败"})
}

func (h *AIModelHandler) TestConnectivity(c *gin.Context) {
	id := c.Param("id")
	var m model.AIModel
	if err := h.db.First(&m, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "模型不存在"})
		return
	}

	apiBaseURL := strings.TrimSpace(m.APIBaseURL)
	if apiBaseURL == "" {
		providerKey := strings.ToLower(strings.ReplaceAll(m.Provider, "-", "_"))
		apiBaseURL = h.getConfig(providerKey + "_base_url")
	}

	if apiBaseURL == "" {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"latency": 0,
			"message": "未配置 API Base URL",
		})
		return
	}

	start := time.Now()
	client := http.Client{
		Timeout: 5 * time.Second,
	}

	targetURL := apiBaseURL
	if !strings.HasPrefix(targetURL, "http://") && !strings.HasPrefix(targetURL, "https://") {
		targetURL = "https://" + targetURL
	}

	req, err := http.NewRequest(http.MethodGet, targetURL, nil)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"latency": 0,
			"message": "无效的 URL 格式: " + err.Error(),
		})
		return
	}

	resp, err := client.Do(req)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"latency": latency,
			"message": "连接失败: " + err.Error(),
		})
		return
	}
	defer resp.Body.Close()

	c.JSON(http.StatusOK, gin.H{
		"success":    true,
		"statusCode": resp.StatusCode,
		"latency":    latency,
		"message":    fmt.Sprintf("连接成功，响应码: %d，延迟: %d ms", resp.StatusCode, latency),
	})
}
