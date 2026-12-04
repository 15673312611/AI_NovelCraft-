package http

import (
	"github.com/gin-gonic/gin"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestErrorResponseWriterCapturesJSONWithoutChangingResponse(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, status := range []int{200, 400, 500} {
		recorder := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(recorder)
		writer := &errorResponseWriter{ResponseWriter: ctx.Writer}
		ctx.Writer = writer
		ctx.JSON(status, gin.H{"message": "第6章账本同步失败", "data": "unchanged"})
		if recorder.Code != status || writer.body.String() != recorder.Body.String() || responseErrorMessage(writer.body.Bytes()) != "第6章账本同步失败" {
			t.Fatalf("response changed: %d %s", recorder.Code, recorder.Body.String())
		}
	}
}

func TestErrorResponseWriterDoesNotBufferSSEAndBoundsJSON(t *testing.T) {
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	writer := &errorResponseWriter{ResponseWriter: ctx.Writer}
	writer.Header().Set("Content-Type", "text/event-stream")
	stream := strings.Repeat("正文", 10000)
	_, _ = writer.WriteString(stream)
	writer.Flush()
	if writer.body.Len() != 0 || recorder.Body.String() != stream {
		t.Fatal("stream buffered or changed")
	}
	writer.Header().Set("Content-Type", "application/json")
	_, _ = writer.WriteString(strings.Repeat("x", 10000))
	if writer.body.Len() != 8192 {
		t.Fatalf("unbounded capture: %d", writer.body.Len())
	}
}
