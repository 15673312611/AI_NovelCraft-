package handler

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"novel-admin/model"
)

// SystemConfigHandler handles announcement, wechat config, email config, system config, and admin logs.
type SystemConfigHandler struct {
	db     *gorm.DB
	schema *schemaInspector
}

func NewSystemConfigHandler(db *gorm.DB) *SystemConfigHandler {
	return &SystemConfigHandler{db: db, schema: newSchemaInspector(db)}
}

func (h *SystemConfigHandler) getConfig(key string) string {
	if !h.schema.TableExists("system_ai_config") {
		return ""
	}
	var val string
	h.db.Raw("SELECT config_value FROM system_ai_config WHERE config_key = ?", key).Scan(&val)
	return val
}

func (h *SystemConfigHandler) getConfigDefault(key, def string) string {
	v := h.getConfig(key)
	if v == "" {
		return def
	}
	return v
}

func (h *SystemConfigHandler) setConfig(key, value string) {
	if !h.schema.TableExists("system_ai_config") {
		return
	}
	h.db.Exec(
		`INSERT INTO system_ai_config (config_key, config_value, created_at, updated_at)
		 VALUES (?,?,NOW(),NOW())
		 ON DUPLICATE KEY UPDATE config_value = VALUES(config_value), updated_at = NOW()`,
		key, value,
	)
}

// Announcement
func (h *SystemConfigHandler) GetAnnouncement(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"enabled":   h.getConfigDefault("announcement_enabled", "false") == "true",
		"title":     h.getConfigDefault("announcement_title", "系统公告"),
		"content":   h.getConfigDefault("announcement_content", ""),
		"updatedAt": h.getConfigDefault("announcement_updated_at", ""),
	})
}

func (h *SystemConfigHandler) UpdateAnnouncement(c *gin.Context) {
	var body map[string]interface{}
	_ = c.ShouldBindJSON(&body)

	if v, ok := body["enabled"]; ok {
		if enabled, ok := v.(bool); ok && enabled {
			h.setConfig("announcement_enabled", "true")
		} else {
			h.setConfig("announcement_enabled", "false")
		}
	}
	if v, ok := body["title"].(string); ok {
		h.setConfig("announcement_title", v)
	}
	if v, ok := body["content"].(string); ok {
		h.setConfig("announcement_content", v)
		h.setConfig("announcement_updated_at", time.Now().Format("2006-01-02 15:04:05"))
	}

	c.JSON(http.StatusOK, gin.H{"success": true, "message": "公告已更新"})
}

func (h *SystemConfigHandler) ToggleAnnouncement(c *gin.Context) {
	newVal := h.getConfigDefault("announcement_enabled", "false") != "true"
	if newVal {
		h.setConfig("announcement_enabled", "true")
	} else {
		h.setConfig("announcement_enabled", "false")
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"enabled": newVal,
		"message": map[bool]string{true: "公告已开启", false: "公告已关闭"}[newVal],
	})
}

// WeChat config
func (h *SystemConfigHandler) GetWechatConfig(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"openEnabled":   h.getConfigDefault("wechat_open_enabled", "false") == "true",
		"openAppId":     h.getConfig("wechat_open_app_id"),
		"openAppSecret": maskSecret(h.getConfig("wechat_open_app_secret")),
		"mpEnabled":     h.getConfigDefault("wechat_mp_enabled", "false") == "true",
		"mpAppId":       h.getConfig("wechat_mp_app_id"),
		"mpAppSecret":   maskSecret(h.getConfig("wechat_mp_app_secret")),
		"redirectUri":   h.getConfig("wechat_redirect_uri"),
	})
}

func (h *SystemConfigHandler) UpdateWechatConfig(c *gin.Context) {
	var body map[string]interface{}
	_ = c.ShouldBindJSON(&body)

	if v, ok := body["openEnabled"]; ok {
		h.setConfig("wechat_open_enabled", stringifyConfigValue(v))
	}
	if v, ok := body["openAppId"].(string); ok {
		h.setConfig("wechat_open_app_id", v)
	}
	if v, ok := body["openAppSecret"].(string); ok && v != "" && !containsMask(v) {
		h.setConfig("wechat_open_app_secret", v)
	}
	if v, ok := body["mpEnabled"]; ok {
		h.setConfig("wechat_mp_enabled", stringifyConfigValue(v))
	}
	if v, ok := body["mpAppId"].(string); ok {
		h.setConfig("wechat_mp_app_id", v)
	}
	if v, ok := body["mpAppSecret"].(string); ok && v != "" && !containsMask(v) {
		h.setConfig("wechat_mp_app_secret", v)
	}
	if v, ok := body["redirectUri"].(string); ok {
		h.setConfig("wechat_redirect_uri", v)
	}

	c.JSON(http.StatusOK, gin.H{"success": true, "message": "微信配置已保存"})
}

func (h *SystemConfigHandler) TestWechatConfig(c *gin.Context) {
	var body map[string]interface{}
	_ = c.ShouldBindJSON(&body)

	configType, _ := body["type"].(string)
	if configType == "" {
		configType = "mp"
	}

	appIDKey := "wechat_mp_app_id"
	secretKey := "wechat_mp_app_secret"
	if configType == "open" {
		appIDKey = "wechat_open_app_id"
		secretKey = "wechat_open_app_secret"
	}

	appID := h.getConfig(appIDKey)
	appSecret := h.getConfig(secretKey)
	redirectURI := h.getConfig("wechat_redirect_uri")

	parts := make([]string, 0, 3)
	valid := true
	if appID == "" {
		valid = false
		parts = append(parts, "AppID 未配置")
	}
	if appSecret == "" {
		valid = false
		parts = append(parts, "AppSecret 未配置")
	}
	if redirectURI == "" {
		valid = false
		parts = append(parts, "回调地址未配置")
	}

	message := "配置校验通过"
	if !valid {
		message = strings.Join(parts, "，")
	}
	c.JSON(http.StatusOK, gin.H{"valid": valid, "type": configType, "message": message})
}

// Email config
func (h *SystemConfigHandler) GetEmailConfig(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"enabled":             h.getConfigDefault("email_login_enabled", "false") == "true",
		"emailLoginEnabled":   h.getConfigDefault("email_login_enabled", "false") == "true",
		"registrationEnabled": h.getConfigDefault("registration_enabled", "true") == "true",
		"smtpHost":            h.getConfig("email_smtp_host"),
		"smtpPort":            h.getConfigDefault("email_smtp_port", "465"),
		"smtpSsl":             h.getConfigDefault("email_smtp_ssl", "true") == "true",
		"smtpUsername":        h.getConfig("email_smtp_username"),
		"smtpPassword":        maskSecret(h.getConfig("email_smtp_password")),
		"fromName":            h.getConfigDefault("email_from_name", "AI Novel"),
		"codeExpireMinutes":   h.getConfigDefault("email_code_expire_minutes", "5"),
	})
}

func (h *SystemConfigHandler) UpdateEmailConfig(c *gin.Context) {
	var body map[string]interface{}
	_ = c.ShouldBindJSON(&body)

	stringFields := map[string]string{
		"smtpHost":          "email_smtp_host",
		"smtpUsername":      "email_smtp_username",
		"fromName":          "email_from_name",
		"codeExpireMinutes": "email_code_expire_minutes",
	}
	for field, key := range stringFields {
		if v, ok := body[field]; ok {
			h.setConfig(key, stringifyConfigValue(v))
		}
	}

	if v, ok := body["enabled"]; ok {
		h.setConfig("email_login_enabled", stringifyConfigValue(v))
	}
	if v, ok := body["emailLoginEnabled"]; ok {
		h.setConfig("email_login_enabled", stringifyConfigValue(v))
	}
	if v, ok := body["registrationEnabled"]; ok {
		h.setConfig("registration_enabled", stringifyConfigValue(v))
	}
	if v, ok := body["smtpSsl"]; ok {
		h.setConfig("email_smtp_ssl", stringifyConfigValue(v))
	}
	if v, ok := body["smtpPort"]; ok {
		h.setConfig("email_smtp_port", stringifyConfigValue(v))
	}
	if v, ok := body["smtpPassword"].(string); ok && v != "" && !containsMask(v) {
		h.setConfig("email_smtp_password", v)
	}

	c.JSON(http.StatusOK, gin.H{"message": "邮箱配置已保存"})
}

func (h *SystemConfigHandler) TestEmailConfig(c *gin.Context) {
	var body map[string]string
	_ = c.ShouldBindJSON(&body)

	testEmail := strings.TrimSpace(body["testEmail"])
	if testEmail == "" {
		c.JSON(http.StatusBadRequest, gin.H{"valid": false, "message": "请先填写测试邮箱"})
		return
	}

	host := h.getConfig("email_smtp_host")
	username := h.getConfig("email_smtp_username")
	password := h.getConfig("email_smtp_password")

	if host == "" {
		c.JSON(http.StatusOK, gin.H{"valid": false, "message": "SMTP 服务器未配置"})
		return
	}
	if username == "" {
		c.JSON(http.StatusOK, gin.H{"valid": false, "message": "SMTP 用户名未配置"})
		return
	}
	if password == "" {
		c.JSON(http.StatusOK, gin.H{"valid": false, "message": "SMTP 授权码未配置"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"valid": true, "message": "配置校验通过"})
}

// System config
func (h *SystemConfigHandler) GetSystemConfig(c *gin.Context) {
	fieldMap := map[string]string{
		"qimaoEnabled":   "qimao_enabled",
		"qimaoInterval":  "qimao_interval_seconds",
		"qimaoMaxRetry":  "qimao_max_retry",
		"maxUploadSize":  "system_max_upload_size_mb",
		"sessionTimeout": "system_session_timeout_minutes",
	}
	defaults := map[string]interface{}{
		"qimaoEnabled":   false,
		"qimaoInterval":  60,
		"qimaoMaxRetry":  3,
		"maxUploadSize":  10,
		"sessionTimeout": 30,
	}

	result := gin.H{}
	for field, key := range fieldMap {
		result[field] = h.readSystemConfigValue(key, defaults[field], false)
	}

	c.JSON(http.StatusOK, result)
}

func (h *SystemConfigHandler) SaveSystemConfig(c *gin.Context) {
	var body map[string]interface{}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "参数错误"})
		return
	}

	fieldMap := map[string]string{
		"qimaoEnabled":   "qimao_enabled",
		"qimaoInterval":  "qimao_interval_seconds",
		"qimaoMaxRetry":  "qimao_max_retry",
		"maxUploadSize":  "system_max_upload_size_mb",
		"sessionTimeout": "system_session_timeout_minutes",
	}

	for field, key := range fieldMap {
		value, exists := body[field]
		if !exists {
			continue
		}
		h.setConfig(key, stringifyConfigValue(value))
	}

	c.JSON(http.StatusOK, gin.H{"message": "系统配置已保存"})
}

// Logs
func (h *SystemConfigHandler) GetLogs(c *gin.Context) {
	page := queryIntDefault(c, "page", 1)
	size := queryIntDefault(c, "size", 20)
	if page <= 0 {
		page = 1
	}
	if size <= 0 {
		size = 20
	}

	username := strings.TrimSpace(c.Query("username"))
	ip := strings.TrimSpace(c.Query("ip"))
	module := strings.TrimSpace(c.Query("module"))
	action := strings.TrimSpace(c.Query("action"))
	startDate := strings.TrimSpace(c.Query("startDate"))
	endDate := strings.TrimSpace(c.Query("endDate"))
	offset := (page - 1) * size

	type logRow struct {
		ID         int64  `json:"id"`
		Username   string `json:"username"`
		Action     string `json:"action"`
		Module     string `json:"module"`
		IP         string `json:"ip"`
		StatusCode int    `json:"statusCode"`
		CreatedAt  string `json:"createdAt"`
	}

	where := []string{"1 = 1"}
	args := make([]interface{}, 0, 6)
	if username != "" {
		where = append(where, "username LIKE ?")
		args = append(args, "%"+username+"%")
	}
	if ip != "" {
		where = append(where, "ip LIKE ?")
		args = append(args, "%"+ip+"%")
	}
	if module != "" {
		where = append(where, "module = ?")
		args = append(args, module)
	}
	if action != "" {
		where = append(where, "action LIKE ?")
		args = append(args, "%"+action+"%")
	}
	if startDate != "" {
		where = append(where, "DATE(created_at) >= ?")
		args = append(args, startDate)
	}
	if endDate != "" {
		where = append(where, "DATE(created_at) <= ?")
		args = append(args, endDate)
	}
	whereSQL := strings.Join(where, " AND ")

	rows := make([]logRow, 0, size)
	var total int64
	listArgs := append([]interface{}{}, args...)
	listArgs = append(listArgs, size, offset)
	statusCodeSelect := "0 AS status_code"
	if h.schema.ColumnExists("admin_operation_logs", "status_code") {
		statusCodeSelect = "status_code"
	}

	h.db.Raw(`
		SELECT
			id,
			username,
			action,
			module,
			ip,
			`+statusCodeSelect+`,
			DATE_FORMAT(created_at, '%Y-%m-%d %H:%i:%s') AS created_at
		FROM admin_operation_logs
		WHERE `+whereSQL+`
		ORDER BY created_at DESC, id DESC
		LIMIT ? OFFSET ?
	`, listArgs...).Scan(&rows)
	h.db.Raw(`SELECT COUNT(*) FROM admin_operation_logs WHERE `+whereSQL, args...).Scan(&total)

	c.JSON(http.StatusOK, model.NewPageResult(rows, total, page, size))
}

func (h *SystemConfigHandler) GetLogStats(c *gin.Context) {
	var todayCount int64
	var activeUsers int64
	var errorCount int64
	var activeIPs int64
	h.db.Raw("SELECT COUNT(*) FROM admin_operation_logs WHERE DATE(created_at) = CURDATE()").Scan(&todayCount)
	h.db.Raw("SELECT COUNT(DISTINCT username) FROM admin_operation_logs WHERE DATE(created_at) = CURDATE()").Scan(&activeUsers)
	h.db.Raw("SELECT COUNT(DISTINCT ip) FROM admin_operation_logs WHERE DATE(created_at) = CURDATE()").Scan(&activeIPs)
	if h.schema.ColumnExists("admin_operation_logs", "status_code") {
		h.db.Raw("SELECT COUNT(*) FROM admin_operation_logs WHERE DATE(created_at) = CURDATE() AND status_code >= 400").Scan(&errorCount)
	}
	c.JSON(http.StatusOK, gin.H{"todayCount": todayCount, "activeUsers": activeUsers, "activeIps": activeIPs, "errorCount": errorCount})
}

func (h *SystemConfigHandler) GetEmailVerificationLogs(c *gin.Context) {
	page := queryIntDefault(c, "page", 1)
	size := queryIntDefault(c, "size", 20)
	if page <= 0 {
		page = 1
	}
	if size <= 0 {
		size = 20
	}
	if size > 200 {
		size = 200
	}

	if !h.schema.TableExists("email_verification_logs") {
		c.JSON(http.StatusOK, model.NewPageResult([]interface{}{}, 0, page, size))
		return
	}

	email := strings.TrimSpace(c.Query("email"))
	ip := strings.TrimSpace(c.Query("ip"))
	codeType := strings.TrimSpace(c.Query("type"))
	success := strings.TrimSpace(c.Query("success"))
	startDate := strings.TrimSpace(c.Query("startDate"))
	endDate := strings.TrimSpace(c.Query("endDate"))
	offset := (page - 1) * size

	type row struct {
		ID           int64  `json:"id"`
		Email        string `json:"email"`
		CodeType     string `json:"codeType"`
		IP           string `json:"ip"`
		UserAgent    string `json:"userAgent"`
		Success      bool   `json:"success"`
		ErrorMessage string `json:"errorMessage"`
		UserID       *int64 `json:"userId"`
		Username     string `json:"username"`
		CreatedAt    string `json:"createdAt"`
	}

	where := []string{"1 = 1"}
	args := make([]interface{}, 0, 8)
	if email != "" {
		where = append(where, "l.email LIKE ?")
		args = append(args, "%"+email+"%")
	}
	if ip != "" {
		where = append(where, "l.ip LIKE ?")
		args = append(args, "%"+ip+"%")
	}
	if codeType != "" {
		where = append(where, "l.code_type = ?")
		args = append(args, codeType)
	}
	if success != "" {
		switch strings.ToLower(success) {
		case "true", "1", "success":
			where = append(where, "l.success = 1")
		case "false", "0", "failed":
			where = append(where, "l.success = 0")
		}
	}
	if startDate != "" {
		where = append(where, "DATE(l.created_at) >= ?")
		args = append(args, startDate)
	}
	if endDate != "" {
		where = append(where, "DATE(l.created_at) <= ?")
		args = append(args, endDate)
	}
	whereSQL := strings.Join(where, " AND ")

	rows := make([]row, 0, size)
	var total int64
	listArgs := append([]interface{}{}, args...)
	listArgs = append(listArgs, size, offset)

	h.db.Raw(`
		SELECT
			l.id,
			l.email,
			l.code_type,
			l.ip,
			COALESCE(l.user_agent, '') AS user_agent,
			l.success,
			COALESCE(l.error_message, '') AS error_message,
			u.id AS user_id,
			COALESCE(u.username, '') AS username,
			DATE_FORMAT(l.created_at, '%Y-%m-%d %H:%i:%s') AS created_at
		FROM email_verification_logs l
		LEFT JOIN users u ON u.email = l.email
		WHERE `+whereSQL+`
		ORDER BY l.created_at DESC, l.id DESC
		LIMIT ? OFFSET ?
	`, listArgs...).Scan(&rows)
	h.db.Raw(`SELECT COUNT(*) FROM email_verification_logs l WHERE `+whereSQL, args...).Scan(&total)

	c.JSON(http.StatusOK, model.NewPageResult(rows, total, page, size))
}

func (h *SystemConfigHandler) readSystemConfigValue(key string, defaultValue interface{}, mask bool) interface{} {
	raw := h.getConfig(key)
	if raw == "" {
		return defaultValue
	}

	switch defaultValue.(type) {
	case bool:
		return strings.EqualFold(raw, "true") || raw == "1"
	case int:
		if n, err := strconv.Atoi(raw); err == nil {
			return n
		}
	case float64:
		if f, err := strconv.ParseFloat(raw, 64); err == nil {
			return f
		}
	case string:
		if mask {
			return maskSecret(raw)
		}
		return raw
	}

	if mask {
		return maskSecret(raw)
	}
	return raw
}

func stringifyConfigValue(value interface{}) string {
	switch v := value.(type) {
	case bool:
		if v {
			return "true"
		}
		return "false"
	case string:
		return v
	default:
		return fmt.Sprintf("%v", v)
	}
}

func maskSecret(s string) string {
	if s == "" {
		return ""
	}
	if len(s) <= 8 {
		return "****"
	}
	return s[:4] + "****" + s[len(s)-4:]
}

func (h *SystemConfigHandler) SystemHealth(c *gin.Context) {
	type tableStat struct {
		TableName string  `json:"tableName"`
		Rows      int64   `json:"rows"`
		DataMB    float64 `json:"dataMb"`
		IndexMB   float64 `json:"indexMb"`
	}

	var tableStats []tableStat
	h.db.Raw(`
		SELECT
			table_name AS table_name,
			table_rows AS ` + "`rows`" + `,
			ROUND(data_length / 1024 / 1024, 2) AS data_mb,
			ROUND(index_length / 1024 / 1024, 2) AS index_mb
		FROM information_schema.tables
		WHERE table_schema = DATABASE()
		ORDER BY data_length DESC
		LIMIT 20
	`).Scan(&tableStats)

	var totalUsers, totalNovels, totalTasks, totalCredits float64
	if h.schema.TableExists("users") {
		h.db.Raw("SELECT COUNT(*) FROM users").Scan(&totalUsers)
	}
	if h.schema.TableExists("novels") {
		h.db.Raw("SELECT COUNT(*) FROM novels").Scan(&totalNovels)
	}
	if h.schema.TableExists("ai_tasks") {
		h.db.Raw("SELECT COUNT(*) FROM ai_tasks").Scan(&totalTasks)
	}
	if h.schema.TableExists("user_credits") {
		h.db.Raw("SELECT COALESCE(SUM(balance), 0) FROM user_credits").Scan(&totalCredits)
	}

	c.JSON(http.StatusOK, gin.H{
		"serverTime":   time.Now().Format("2006-01-02 15:04:05"),
		"status":       "HEALTHY",
		"totalUsers":   totalUsers,
		"totalNovels":  totalNovels,
		"totalTasks":   totalTasks,
		"totalCredits": totalCredits,
		"tables":       tableStats,
	})
}
