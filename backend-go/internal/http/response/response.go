package response

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"novel-backend-go/internal/model"
)

func JSON[T any](c *gin.Context, status int, data T) {
	c.JSON(status, model.APIResponse[T]{
		Code:      status,
		Message:   successMessage(status),
		Data:      data,
		Success:   status >= 200 && status < 300,
		Timestamp: time.Now(),
	})
}

func Message(c *gin.Context, status int, message string) {
	c.JSON(status, gin.H{
		"code":      status,
		"message":   message,
		"success":   status >= 200 && status < 300,
		"timestamp": time.Now(),
	})
}

func Error(c *gin.Context, status int, message string) {
	Message(c, status, message)
}

func successMessage(status int) string {
	if status == http.StatusOK {
		return "操作成功"
	}
	if status == http.StatusCreated {
		return "创建成功"
	}
	return "success"
}
