package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestWritingSearchOwnerAndReplacementValidation(t *testing.T) {
	s := ledgerTestServices(t)
	if err := s.DB.Exec(`ALTER TABLE novels ADD COLUMN created_by BIGINT DEFAULT 1`).Error; err != nil {
		t.Fatal(err)
	}
	s.Schema.MarkColumnExists("novels", "created_by")
	h := NewDocumentHandler(s)
	call := func(user int64, body string, replace bool) *httptest.ResponseRecorder {
		r := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(r)
		c.Set("userID", user)
		c.Params = gin.Params{{Key: "novelId", Value: "1"}}
		c.Request = httptest.NewRequest("POST", "/novels/1/writing/search?keyword=林川", strings.NewReader(body))
		c.Request.Header.Set("Content-Type", "application/json")
		if replace {
			h.ReplaceWriting(c)
		} else {
			h.SearchWriting(c)
		}
		return r
	}
	for _, replace := range []bool{false, true} {
		if r := call(2, `{"keyword":"林川","replacement":"苏棠","revision":"fake"}`, replace); r.Code != http.StatusForbidden {
			t.Fatalf("nonowner status=%d %s", r.Code, r.Body.String())
		}
	}
	for _, body := range []string{`{}`, `{"keyword":"林川","revision":"fake"}`, `{"keyword":"林川","replacement":null,"revision":"fake"}`, `{"keyword":"林川","replacement":"林川","revision":"fake"}`} {
		if r := call(1, body, true); r.Code != http.StatusBadRequest {
			t.Fatalf("invalid body %s status=%d %s", body, r.Code, r.Body.String())
		}
	}
	if r := call(1, `{"keyword":"林川","replacement":"苏棠","revision":"fake"}`, true); r.Code != http.StatusConflict {
		t.Fatalf("stale preview status=%d %s", r.Code, r.Body.String())
	}
	if r := call(1, "", false); r.Code != http.StatusOK {
		t.Fatalf("search status=%d %s", r.Code, r.Body.String())
	}
}
