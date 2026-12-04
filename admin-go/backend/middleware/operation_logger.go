package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func OperationLogger(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()

		if db == nil || c.Request.Method == http.MethodOptions || c.Writer.Status() < http.StatusBadRequest {
			return
		}

		path := c.FullPath()
		if path == "" {
			path = c.Request.URL.Path
		}
		if path == "" || strings.HasPrefix(path, "/logs") {
			return
		}

		usernameValue, ok := c.Get("username")
		if !ok {
			return
		}
		username, _ := usernameValue.(string)
		if strings.TrimSpace(username) == "" {
			return
		}

		module := detectModule(path)
		action := c.Request.Method + " " + path
		ip := clientIP(c)
		statusCode := c.Writer.Status()

		_ = db.Exec(
			`INSERT INTO admin_operation_logs (username, action, module, ip, status_code, created_at)
			 VALUES (?,?,?,?,?,NOW())`,
			username, action, module, ip, statusCode,
		).Error
	}
}

func detectModule(path string) string {
	trimmed := strings.Trim(path, "/")
	if trimmed == "" {
		return "root"
	}
	parts := strings.Split(trimmed, "/")
	if len(parts) == 0 || parts[0] == "" {
		return "root"
	}
	return parts[0]
}

func clientIP(c *gin.Context) string {
	if ip := strings.TrimSpace(c.ClientIP()); ip != "" {
		return ip
	}
	if ip := strings.TrimSpace(c.Request.RemoteAddr); ip != "" {
		return ip
	}
	return "-"
}
