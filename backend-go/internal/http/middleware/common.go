package middleware

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func CORS() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Access-Control-Allow-Methods", "GET,POST,PUT,DELETE,OPTIONS,PATCH")
		c.Header("Access-Control-Allow-Headers", "Authorization,Content-Type,X-Requested-With,X-Browser-Id,X-Fingerprint-Hash,X-Client-Platform,X-Client-Language,X-Client-Timezone,X-Client-Screen,X-Client-Device-Memory,X-Client-Hardware-Concurrency,X-Client-Touch-Points")
		c.Header("Access-Control-Expose-Headers", "X-Auth-Token,x-auth-token")
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

func Recovery() gin.HandlerFunc {
	return gin.CustomRecovery(func(c *gin.Context, recovered any) {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
			"message": "服务器内部错误",
		})
	})
}
