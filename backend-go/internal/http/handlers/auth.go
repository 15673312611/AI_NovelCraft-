package handlers

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"novel-backend-go/internal/http/middleware"
	"novel-backend-go/internal/service"
)

type AuthHandler struct {
	services *service.Services
}

func NewAuthHandler(services *service.Services) *AuthHandler {
	return &AuthHandler{services: services}
}

func (h *AuthHandler) Login(c *gin.Context) {
	var input service.LoginInput
	if err := c.ShouldBindJSON(&input); err != nil {
		apiError(c, http.StatusBadRequest, "参数错误")
		return
	}
	result, err := h.services.Auth.Login(input)
	if err != nil {
		apiError(c, http.StatusBadRequest, err.Error())
		return
	}
	h.recordAuthActivity(c, "LOGIN", result.User.ID)
	apiSuccess(c, http.StatusOK, "操作成功", result)
}

func (h *AuthHandler) Register(c *gin.Context) {
	var input service.RegisterInput
	if err := c.ShouldBindJSON(&input); err != nil {
		apiError(c, http.StatusBadRequest, "参数错误")
		return
	}
	result, err := h.services.Auth.Register(input, service.RegistrationContext{
		IP:              clientIP(c),
		BrowserID:       c.GetHeader("X-Browser-Id"),
		FingerprintHash: c.GetHeader("X-Fingerprint-Hash"),
	})
	if err != nil {
		apiError(c, http.StatusBadRequest, err.Error())
		return
	}
	h.recordAuthActivity(c, "REGISTER", result.User.ID)
	apiSuccess(c, http.StatusOK, "操作成功", result)
}

func (h *AuthHandler) Profile(c *gin.Context) {
	userID := middleware.CurrentUserID(c)
	profile, err := h.services.Auth.GetProfile(userID)
	if err != nil {
		apiError(c, http.StatusBadRequest, err.Error())
		return
	}
	apiSuccess(c, http.StatusOK, "操作成功", profile)
}

func (h *AuthHandler) ChangePassword(c *gin.Context) {
	var input service.ChangePasswordInput
	if err := c.ShouldBindJSON(&input); err != nil {
		apiError(c, http.StatusBadRequest, "参数错误")
		return
	}
	userID := middleware.CurrentUserID(c)
	if err := h.services.Auth.ChangePassword(userID, input); err != nil {
		apiError(c, http.StatusBadRequest, err.Error())
		return
	}
	apiSuccess(c, http.StatusOK, "密码修改成功", nil)
}

func (h *AuthHandler) Logout(c *gin.Context) {
	apiSuccess(c, http.StatusOK, "登出成功", nil)
}

func apiSuccess(c *gin.Context, status int, message string, data any) {
	c.JSON(status, gin.H{
		"success":   true,
		"message":   message,
		"data":      data,
		"code":      "200",
		"timestamp": time.Now().UnixMilli(),
	})
}

func apiError(c *gin.Context, status int, message string) {
	c.JSON(status, gin.H{
		"success":   false,
		"message":   message,
		"data":      nil,
		"code":      "400",
		"timestamp": time.Now().UnixMilli(),
	})
}

func (h *AuthHandler) recordAuthActivity(c *gin.Context, eventType string, userID int64) {
	// Registration identity is required by registration limits and invite checks.
	// Successful logins no longer append an unbounded device history.
	if eventType != "REGISTER" || userID == 0 || !h.services.Schema.TableExists("user_auth_activity_logs") {
		return
	}
	record := map[string]any{
		"user_id":              userID,
		"event_type":           eventType,
		"browser_id":           normalizeAuthHeader(c.GetHeader("X-Browser-Id"), 128),
		"fingerprint_hash":     normalizeAuthHeader(c.GetHeader("X-Fingerprint-Hash"), 128),
		"ip_address":           normalizeAuthHeader(clientIP(c), 64),
		"user_agent":           normalizeAuthHeader(c.GetHeader("User-Agent"), 512),
		"platform":             normalizeAuthHeader(c.GetHeader("X-Client-Platform"), 128),
		"language":             normalizeAuthHeader(c.GetHeader("X-Client-Language"), 64),
		"timezone":             normalizeAuthHeader(c.GetHeader("X-Client-Timezone"), 64),
		"screen_resolution":    normalizeAuthHeader(c.GetHeader("X-Client-Screen"), 64),
		"device_memory":        normalizeAuthHeader(c.GetHeader("X-Client-Device-Memory"), 32),
		"hardware_concurrency": normalizeAuthHeader(c.GetHeader("X-Client-Hardware-Concurrency"), 32),
		"touch_points":         normalizeAuthHeader(c.GetHeader("X-Client-Touch-Points"), 32),
		"created_at":           time.Now(),
		"updated_at":           time.Now(),
	}
	payload := map[string]any{
		"browserId":           record["browser_id"],
		"fingerprintHash":     record["fingerprint_hash"],
		"ipAddress":           record["ip_address"],
		"userAgent":           record["user_agent"],
		"platform":            record["platform"],
		"language":            record["language"],
		"timezone":            record["timezone"],
		"screenResolution":    record["screen_resolution"],
		"deviceMemory":        record["device_memory"],
		"hardwareConcurrency": record["hardware_concurrency"],
		"touchPoints":         record["touch_points"],
	}
	data, err := json.Marshal(payload)
	if err == nil {
		record["fingerprint_payload"] = string(data)
	}
	_ = h.services.DB.Table("user_auth_activity_logs").Create(record).Error
}

func normalizeAuthHeader(value string, maxLength int) any {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	runes := []rune(value)
	if len(runes) > maxLength {
		value = string(runes[:maxLength])
	}
	return value
}
