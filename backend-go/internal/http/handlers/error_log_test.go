package handlers

import (
	"github.com/gin-gonic/gin"
	"net/http/httptest"
	"testing"
)

func TestSSELoggingKeepsErrorWhenLaterWarningArrives(t *testing.T) {
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	writeSSE(ctx, "warning", gin.H{"message": "first warning"})
	if ctx.GetString("application.sse_event") != "warning" {
		t.Fatal("JSON SSE warning not captured")
	}
	writeSSERaw(ctx, "error", "actual failure")
	writeSSERaw(ctx, "warning", "later warning")
	if ctx.GetString("application.sse_event") != "error" || ctx.GetString("application.sse_error") != "actual failure" {
		t.Fatal("warning hid actual error")
	}
}
