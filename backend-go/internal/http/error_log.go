package http

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/gin-gonic/gin"
	"novel-backend-go/internal/http/middleware"
	"novel-backend-go/internal/service"
	"strings"
)

const SSEErrorLogKey = "application.sse_error"

type errorResponseWriter struct {
	gin.ResponseWriter
	body bytes.Buffer
}

func (w *errorResponseWriter) Write(data []byte) (int, error) {
	if strings.Contains(w.Header().Get("Content-Type"), "application/json") && w.body.Len() < 8192 {
		remaining := 8192 - w.body.Len()
		if len(data) > remaining {
			dataToSave := data[:remaining]
			_, _ = w.body.Write(dataToSave)
		} else {
			_, _ = w.body.Write(data)
		}
	}
	return w.ResponseWriter.Write(data)
}

func (w *errorResponseWriter) WriteString(data string) (int, error) { return w.Write([]byte(data)) }

func responseErrorMessage(body []byte) string {
	var value map[string]json.RawMessage
	if json.Unmarshal(body, &value) != nil {
		return ""
	}
	for _, key := range []string{"message", "error"} {
		var message string
		if json.Unmarshal(value[key], &message) == nil && message != "" {
			return message
		}
	}
	return ""
}

func ApplicationErrorLogger(s *service.Services) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, request := service.WithErrorLogRequest(c.Request.Context())
		c.Request = c.Request.WithContext(ctx)
		c.Header("X-Error-Trace-Id", request.ID)
		writer := &errorResponseWriter{ResponseWriter: c.Writer}
		c.Writer = writer
		c.Next()
		if request.Detailed.Load() {
			return
		}
		message := c.GetString(SSEErrorLogKey)
		if c.GetString("application.sse_event") == "warning" && c.Writer.Status() < 400 {
			return
		}
		isSSEError := message != ""
		if message == "" && c.Writer.Status() < 400 {
			return
		}
		if message == "" {
			message = responseErrorMessage(writer.body.Bytes())
		}
		path := c.FullPath()
		if path == "" {
			path = "[unmatched route]"
		}
		if message == "" {
			if len(c.Errors) > 0 {
				message = c.Errors.String()
			} else {
				message = fmt.Sprintf("HTTP %d %s %s", c.Writer.Status(), c.Request.Method, path)
			}
		}
		module := "http"
		for _, name := range []string{"agentic", "chapters", "volumes", "inspirations", "memory", "ai"} {
			if strings.Contains(path, "/"+name) {
				module = name
				break
			}
		}
		var novelID int64
		if raw := c.Param("novelId"); raw != "" {
			_, _ = fmt.Sscan(raw, &novelID)
		}
		code := fmt.Sprintf("HTTP_%d", c.Writer.Status())
		status := "FAILED"
		if isSSEError {
			code = "SSE_WORKFLOW_FAILED"
		}
		service.RecordApplicationError(s.DB, service.ApplicationErrorLog{TraceID: request.ID, Module: module, Operation: c.Request.Method + " " + path, UserID: middleware.CurrentUserID(c), NovelID: novelID, ErrorCode: code, Status: status, Message: message})
	}
}
