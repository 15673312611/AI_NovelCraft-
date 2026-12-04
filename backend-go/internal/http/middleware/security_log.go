package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func SecurityRequestLogger(db *gorm.DB, apiPrefix string) gin.HandlerFunc {
	prefix := strings.TrimRight(apiPrefix, "/")
	if prefix == "" {
		prefix = "/api"
	}
	return func(c *gin.Context) {
		c.Next()

		if db == nil || c.Request.Method == http.MethodOptions {
			return
		}
		path := c.Request.URL.Path
		if !shouldSecurityLog(prefix, c.Request.Method, path) {
			return
		}
		// Registration attempts feed the existing hourly rate limit. Other
		// successful requests have no diagnostic value and are not persisted.
		if c.Writer.Status() < http.StatusBadRequest && strings.TrimPrefix(path, prefix) != "/auth/register" {
			return
		}

		_ = db.Exec(`
			INSERT INTO security_request_logs
				(user_id, username, method, path, query_string, ip, status_code, user_agent, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, NOW())
		`,
			CurrentUserID(c),
			currentUsername(c),
			c.Request.Method,
			path,
			"",
			c.ClientIP(),
			c.Writer.Status(),
			c.Request.UserAgent(),
		).Error
	}
}

func shouldSecurityLog(prefix, method, path string) bool {
	if !strings.HasPrefix(path, prefix+"/") {
		return false
	}
	apiPath := strings.TrimPrefix(path, prefix)
	if strings.HasPrefix(apiPath, "/admin/") || strings.HasPrefix(apiPath, "/credits/") {
		return true
	}
	switch apiPath {
	case "/auth/login", "/auth/register", "/auth/wechat/login", "/auth/wechat/callback":
		return true
	}
	if strings.HasPrefix(apiPath, "/auth/email/") {
		return true
	}
	if strings.HasPrefix(apiPath, "/auth/pay/") {
		return true
	}
	return method != http.MethodGet && strings.HasPrefix(apiPath, "/auth/")
}

func currentUsername(c *gin.Context) string {
	value, exists := c.Get("username")
	if !exists {
		return ""
	}
	username, _ := value.(string)
	return username
}
