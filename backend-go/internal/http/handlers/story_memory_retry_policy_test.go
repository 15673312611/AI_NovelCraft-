package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"novel-backend-go/internal/service"
)

// Exercise the actual model calls, not just the selector: neither a remembered
// retry model nor the generic AI fallback may bypass the base-model-first rule.
func TestStoryMemoryManualRetryPolicyAcrossChapterAndImport(t *testing.T) {
	for _, imported := range []bool{false, true} {
		name := "chapter"
		if imported {
			name = "import"
		}
		t.Run(name, func(t *testing.T) {
			s, chapters := importedMemoryTestServices(t, 1)
			mockImportedMemoryAI(t, s, func(string) (string, int) {
				t.Error("unexpected call to the original mock")
				return "{}", 500
			})
			var models []string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var request struct {
					Model string `json:"model"`
				}
				if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
					t.Error(err)
					w.WriteHeader(400)
					return
				}
				models = append(models, request.Model)
				w.Header().Set("Content-Type", "application/json")
				if request.Model != "writer-test" {
					w.WriteHeader(500)
					_, _ = w.Write([]byte(`{"error":{"message":"base unavailable"}}`))
					return
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": extractionTestJSON(chapters[0].Content, "苏棠")}}}})
			}))
			t.Cleanup(server.Close)
			if err := s.DB.Exec("UPDATE ai_model SET api_base_url = ?", server.URL).Error; err != nil {
				t.Fatal(err)
			}
			if err := s.DB.Exec(`INSERT INTO ai_model VALUES (2,'writer-test','写作模型','openai',?,'',16384,1,NULL,1,0,1)`, server.URL).Error; err != nil {
				t.Fatal(err)
			}
			if err := s.DB.Exec(`INSERT INTO system_ai_config VALUES ('ai_fallback_model','global-bypass')`).Error; err != nil {
				t.Fatal(err)
			}
			if err := s.DB.Create(&service.ChapterMemoryJob{NovelID: 1, ChapterNumber: 1, SourceHash: service.ContentHash(chapters[0].Content), State: "failed", RetryModel: "writer-test"}).Error; err != nil {
				t.Fatal(err)
			}
			h := &CompatHandler{services: s}
			run := func(manual bool) error {
				if imported {
					return h.rollImportedMemory(context.Background(), 1, 1, chapters, "2", manual)
				}
				return h.rollNarrativeLedgerForChapter(context.Background(), 1, 1, 1, chapters[0].Title, chapters[0].Content, "2", manual)
			}
			if err := run(false); err == nil {
				t.Fatal("automatic ledger unexpectedly switched to the writer model")
			}
			for _, model := range models {
				if model != "local-test" {
					t.Fatalf("automatic call used %q", model)
				}
			}
			if len(models) == 0 {
				t.Fatal("base model was never attempted")
			}
			models = nil
			if err := run(true); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(models, []string{"local-test", "writer-test"}) {
				t.Fatalf("manual retry model order: %v", models)
			}
			status, err := s.StoryMemoryStatus(1, 0)
			if err != nil || status.PendingCount != 0 {
				t.Fatalf("manual repair was not committed: %+v %v", status, err)
			}
		})
	}
}

func TestStoryMemoryAdminRouteAcrossChapterAndImport(t *testing.T) {
	for _, imported := range []bool{false, true} {
		name := "chapter"
		if imported {
			name = "import"
		}
		t.Run(name, func(t *testing.T) {
			s, chapters := importedMemoryTestServices(t, 1)
			mockImportedMemoryAI(t, s, func(string) (string, int) {
				t.Error("unexpected call to original mock")
				return "{}", 500
			})
			var models []string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var request struct{ Model string }
				if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
					t.Error(err)
					w.WriteHeader(400)
					return
				}
				models = append(models, request.Model)
				if request.Model == "ledger-private-primary" {
					http.Error(w, "synthetic provider failure", 503)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": extractionTestJSON(chapters[0].Content, "苏棠")}}}})
			}))
			t.Cleanup(server.Close)
			if err := s.DB.Exec(`UPDATE ai_model SET api_base_url = ?, available = 0`, server.URL).Error; err != nil {
				t.Fatal(err)
			}
			if err := s.DB.Exec(`INSERT INTO system_ai_config VALUES ('ai_api_base_url',?),('ai_route.narrative_ledger_roll.primary_model','ledger-private-primary'),('ai_route.narrative_ledger_roll.fallback_model','ledger-private-backup'),('ai_fallback_model','writing-fallback')`, server.URL).Error; err != nil {
				t.Fatal(err)
			}
			h := &CompatHandler{services: s}
			var err error
			if imported {
				err = h.rollImportedMemory(context.Background(), 1, 1, chapters, "writing-page-model", false)
			} else {
				err = h.rollNarrativeLedgerForChapter(context.Background(), 1, 1, 1, chapters[0].Title, chapters[0].Content, "writing-page-model", false)
			}
			if err != nil {
				t.Fatal(err)
			}
			if strings.Join(models, ",") != "ledger-private-primary,ledger-private-backup" {
				t.Fatalf("unexpected ledger models: %v", models)
			}
			status, err := s.StoryMemoryStatus(1, 0)
			if err != nil || status.PendingCount != 0 {
				t.Fatalf("configured route did not commit ledger: %+v %v", status, err)
			}
		})
	}
}
