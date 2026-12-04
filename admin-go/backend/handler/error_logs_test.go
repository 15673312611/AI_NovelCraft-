package handler

import (
	"github.com/gin-gonic/gin"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"net/http/httptest"
	"testing"
)

func TestErrorLogsRejectInvalidFiltersAndIDs(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(mysql.New(mysql.Config{DSN: "unused:unused@tcp(127.0.0.1:1)/unused", SkipInitializeWithVersion: true}), &gorm.Config{DryRun: true, DisableAutomaticPing: true})
	if err != nil {
		t.Fatal(err)
	}
	handler := NewErrorLogHandler(db)
	for _, path := range []string{"/logs?novelId=-1", "/logs?chapterNumber=abc", "/logs?userId=1.5", "/logs?startDate=2026-99-01", "/logs?endDate=wrong"} {
		recorder := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(recorder)
		ctx.Request = httptest.NewRequest("GET", path, nil)
		_, ok := handler.query(ctx)
		if ok || recorder.Code != 400 {
			t.Fatalf("invalid filters %s returned %d", path, recorder.Code)
		}
	}
	for _, id := range []string{"0", "-1", "abc", "9223372036854775808"} {
		recorder := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(recorder)
		ctx.Params = gin.Params{{Key: "id", Value: id}}
		handler.Get(ctx)
		if recorder.Code != 400 {
			t.Fatalf("invalid ID %s returned %d", id, recorder.Code)
		}
	}
}
