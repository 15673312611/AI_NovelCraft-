package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"novel-backend-go/internal/service"
)

// Exercise the HTTP entry points and capture provider requests: a page's
// writing model/config and the global fallback must not change extraction.
// Only the saved novel preference can override the admin primary.
func TestInspirationPostProcessingModelRoutes(t *testing.T) {
	for _, operation := range []string{"read", "consolidate"} {
		for _, mode := range []string{"success", "invalid_output", "always_invalid", "semantic_invalid", "malformed_json", "provider_failure", "missing_base", "private_primary", "private_fallback", "private_invalid_output", "author_model", "author_unavailable", "wrapped_output", "outline_invalid"} {
			if operation == "read" && (mode == "wrapped_output" || mode == "outline_invalid") {
				continue
			}
			t.Run(operation+"/"+mode, func(t *testing.T) {
				s := inspirationTestServices(t)
				mockImportedMemoryAI(t, s, func(string) (string, int) {
					t.Error("unexpected request to original mock")
					return "{}", 500
				})
				for _, statement := range []string{
					`ALTER TABLE novels ADD COLUMN created_by BIGINT DEFAULT 1`,
					`ALTER TABLE user_credits ADD COLUMN frozen_amount DOUBLE DEFAULT 0`,
					`ALTER TABLE user_credits ADD COLUMN daily_free_balance DOUBLE DEFAULT 0, ADD COLUMN daily_free_last_reset DATE`,
					`UPDATE user_credits SET daily_free_balance = 100000, daily_free_last_reset = CURDATE()`,
					`CREATE TABLE credit_transactions (id BIGINT AUTO_INCREMENT PRIMARY KEY, user_id BIGINT, type VARCHAR(32), amount DOUBLE, balance_before DOUBLE, balance_after DOUBLE, model_id VARCHAR(100), input_tokens INT, output_tokens INT, description TEXT, credit_source VARCHAR(32), created_at DATETIME)`,
					`CREATE TABLE prompt_templates (id BIGINT AUTO_INCREMENT PRIMARY KEY, content TEXT, type VARCHAR(20), category VARCHAR(100), is_active BOOL, is_default BOOL, sort_order INT)`,
					`INSERT INTO prompt_templates (content,type,category,is_active,is_default,sort_order) VALUES ('提取灵感','official','inspiration_read',1,1,0),('整合灵感','official','inspiration_consolidate',1,1,0)`,
					`INSERT INTO system_ai_config VALUES ('ai_fallback_model','writer-test')`,
				} {
					if err := s.DB.Exec(statement).Error; err != nil {
						t.Fatal(err)
					}
				}
				s.Schema.MarkColumnExists("novels", "created_by")
				s.Schema.MarkColumnExists("user_credits", "frozen_amount")
				s.Schema.MarkColumnExists("user_credits", "daily_free_balance")
				s.Schema.MarkColumnExists("user_credits", "daily_free_last_reset")
				s.Schema.MarkTableExists("credit_transactions")
				s.Schema.MarkTableExists("prompt_templates")
				authorOverride := strings.HasPrefix(mode, "author_")
				privatePrimary := strings.HasPrefix(mode, "private_") || authorOverride
				if privatePrimary {
					if err := s.DB.Exec(`INSERT INTO system_ai_config VALUES (?, 'private-primary')`, "ai_route.inspiration_"+operation+".primary_model").Error; err != nil {
						t.Fatal(err)
					}
				}
				if mode == "private_fallback" {
					if err := s.DB.Exec(`INSERT INTO system_ai_config VALUES (?, 'private-backup')`, "ai_route.inspiration_"+operation+".fallback_model").Error; err != nil {
						t.Fatal(err)
					}
				}
				if operation == "consolidate" {
					if err := s.MutateInspiration(1, func(_ *gorm.DB, state *service.InspirationState) error {
						service.AddInspirationCandidates(state, 1, service.ContentHash("他收起了信。"), []service.InspirationCandidate{{Evidence: "他收起了信。", Expectation: "他为何藏信？", Possibilities: []string{"信来自故人"}}})
						return nil
					}); err != nil {
						t.Fatal(err)
					}
				}
				var mu sync.Mutex
				var models []string
				var successfulInput, successfulOutput string
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					var request struct {
						Messages  []service.AIMessage `json:"messages"`
						Model     string              `json:"model"`
						Stream    bool                `json:"stream"`
						MaxTokens int                 `json:"max_tokens"`
					}
					if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
						t.Error(err)
						w.WriteHeader(400)
						return
					}
					mu.Lock()
					models = append(models, request.Model)
					attempt := len(models)
					mu.Unlock()
					if mode == "provider_failure" || (mode == "private_fallback" && request.Model == "private-primary") {
						w.WriteHeader(503)
						_, _ = w.Write([]byte(`{"error":{"message":"base unavailable"}}`))
						return
					}
					raw := `{"candidates":[{"evidence":"他收起了信。","expectation":"他为何藏信？","possibilities":["信来自故人"],"entities":[]}]}`
					if operation == "consolidate" {
						raw = `{"actions":[{"candidateId":1,"action":"keep","reason":"有正文依据"}],"resolutions":[]}`
					}
					if (mode == "invalid_output" || mode == "private_invalid_output") && attempt == 1 {
						raw = `{"unexpected":"invalid schema"}`
					}
					if mode == "always_invalid" {
						raw = `{"unexpected":"invalid schema"}`
					}
					if mode == "wrapped_output" {
						raw = "```json\n" + raw + "\n```\n整合完成。"
					}
					if mode == "outline_invalid" {
						raw += `{"id":3,"status":"USED"}`
					}
					if mode == "malformed_json" && attempt == 1 {
						raw = `{title:"invalid JSON"}`
					}
					if mode == "semantic_invalid" && attempt == 1 {
						raw = `{"candidates":[{"evidence":"他收起了信。","expectation":"","possibilities":[]}]}`
						if operation == "consolidate" {
							raw = `{"actions":[{"candidateId":999,"action":"keep"}],"resolutions":[]}`
						}
					}
					if mode == "success" || mode == "wrapped_output" || mode == "private_primary" || mode == "private_fallback" || authorOverride || attempt == 2 {
						for _, msg := range request.Messages {
							successfulInput += msg.Content
						}
						successfulOutput = raw
					}
					if !request.Stream {
						t.Error("expected streaming post-processing request")
					}
					if operation == "consolidate" && request.MaxTokens != defaultAIGenerationMaxTokens {
						t.Errorf("consolidation provider output limit = %d, want %d", request.MaxTokens, defaultAIGenerationMaxTokens)
					}
					w.Header().Set("Content-Type", "text/event-stream")
					chunk, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"content": raw}}}})
					_, _ = fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", chunk)
				}))
				t.Cleanup(server.Close)
				if err := s.DB.Exec(`UPDATE ai_model SET api_base_url = ?, is_default = 0`, server.URL).Error; err != nil {
					t.Fatal(err)
				}
				if err := s.DB.Exec(`INSERT INTO ai_model VALUES (2,'writer-test','写作模型','openai',?,'',16384,1,NULL,1,1,0)`, server.URL).Error; err != nil {
					t.Fatal(err)
				}
				h := &CompatHandler{services: s}
				if authorOverride {
					if err := s.EnsureWritingExtractionSettingsSchema(); err != nil {
						t.Fatal(err)
					}
					if err := s.DB.Exec(`INSERT INTO ai_model VALUES (3,'author-extraction','作者提取模型','openai',?,'',16384,1,NULL,1,2,0)`, server.URL).Error; err != nil {
						t.Fatal(err)
					}
					settingsResponse := httptest.NewRecorder()
					settingsContext, _ := gin.CreateTestContext(settingsResponse)
					settingsContext.Set("userID", int64(1))
					settingsContext.Params = gin.Params{{Key: "novelId", Value: "1"}}
					settingsContext.Request = httptest.NewRequest("PUT", "/writing-extraction-settings", strings.NewReader(`{"modelId":3}`))
					settingsContext.Request.Header.Set("Content-Type", "application/json")
					h.SaveWritingExtractionSettings(settingsContext)
					if settingsResponse.Code != http.StatusOK {
						t.Fatalf("save settings: %d %s", settingsResponse.Code, settingsResponse.Body.String())
					}
					if mode == "author_unavailable" {
						if err := s.DB.Exec(`UPDATE ai_model SET available = 0 WHERE id = 3`).Error; err != nil {
							t.Fatal(err)
						}
					}
				}
				if mode == "missing_base" || privatePrimary {
					if err := s.DB.Exec(`UPDATE ai_model SET available = 0 WHERE id = 1`).Error; err != nil {
						t.Fatal(err)
					}
				}
				recorder := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(recorder)
				c.Set("userID", int64(1))
				c.Params = gin.Params{{Key: "novelId", Value: "1"}}
				c.Request = httptest.NewRequest("POST", "/inspirations/"+operation, strings.NewReader(`{"chapterNumber":1,"model":"2","aiConfig":{"model":"writer-test"}}`))
				c.Request.Header.Set("Content-Type", "application/json")
				if operation == "read" {
					h.ReadInspirationChapter(c)
				} else if mode == "outline_invalid" {
					prose := "他收起了信。"
					attempt, err := s.ClaimStoryMemoryIfNeeded(1, 1, prose)
					if err != nil {
						t.Fatal(err)
					}
					archive := `{"protagonist":{"name":"林川"},"chapterSummary":"他藏起信件。"}`
					if err := s.CommitStoryMemory(1, 1, prose, archive, archive, "他藏起信件。", 0, attempt); err != nil {
						t.Fatal(err)
					}
					snapshot, err := (&VolumeHandler{services: s}).prepareOutlineInspirations(c, 1, 2, nil)
					if err != nil || snapshot == nil || len(snapshot.Entries) != 0 {
						t.Fatalf("outline preparation should read the current pool without consolidating: %+v %v", snapshot, err)
					}
				} else {
					h.ConsolidateInspirationPool(c)
				}
				wantStatus := http.StatusOK
				if mode == "provider_failure" || mode == "missing_base" || mode == "always_invalid" {
					wantStatus = http.StatusBadRequest
				}
				if recorder.Code != wantStatus {
					t.Fatalf("status = %d, want %d: %s", recorder.Code, wantStatus, recorder.Body.String())
				}
				wantModels := []string{"local-test"}
				if privatePrimary {
					wantModels = []string{"private-primary"}
				}
				if mode == "author_model" {
					wantModels = []string{"author-extraction"}
				}
				if mode == "missing_base" || mode == "outline_invalid" {
					wantModels = nil
				} else if mode == "invalid_output" || mode == "private_invalid_output" || mode == "always_invalid" || mode == "semantic_invalid" || mode == "malformed_json" {
					wantModels = append(wantModels, wantModels[0])
				} else if mode == "private_fallback" {
					wantModels = append(wantModels, "private-backup")
				}
				mu.Lock()
				gotModels := append([]string(nil), models...)
				mu.Unlock()
				if !reflect.DeepEqual(gotModels, wantModels) {
					t.Fatalf("provider model sequence = %v, want %v", gotModels, wantModels)
				}
				var credit struct {
					Balance, DailyFreeBalance, FrozenAmount, TotalConsumed float64
				}
				if err := s.DB.Table("user_credits").Where("user_id = 1").Take(&credit).Error; err != nil {
					t.Fatal(err)
				}
				var transactions int64
				if err := s.DB.Table("credit_transactions").Count(&transactions).Error; err != nil {
					t.Fatal(err)
				}
				wantCost := 0.0
				wantTransactions := int64(0)
				if wantStatus == http.StatusOK && mode != "outline_invalid" {
					units := func(text string) int { return len([]rune(strings.Join(strings.Fields(text), ""))) }
					wantCost = s.AI.CalculateCost(service.AIModelConfig{CostMultiplier: 1}, units(successfulInput), units(successfulOutput))
					wantTransactions = 1
				}
				if credit.FrozenAmount != 0 || credit.TotalConsumed != wantCost || credit.Balance != 10000000 || credit.DailyFreeBalance != 100000-wantCost || transactions != wantTransactions {
					t.Fatalf("invalid attempt billed or reservation leaked: %+v, transactions=%d; want cost=%v transactions=%d", credit, transactions, wantCost, wantTransactions)
				}
				state, err := s.InspirationState(1)
				if err != nil {
					t.Fatal(err)
				}
				if operation == "read" {
					wantJob := "ready"
					if wantStatus != http.StatusOK {
						wantJob = "failed"
					}
					if state.Jobs[1].State != wantJob {
						t.Fatalf("reader job = %+v, want %s", state.Jobs[1], wantJob)
					}
				} else if state.Consolidating != "" {
					t.Fatal("consolidation lock was not released")
				}
				if mode == "outline_invalid" && (len(service.PendingInspirations(state, 2, 45)) != 1 || state.LastConsolidationHash != "" || state.LastConsolidationError != "") {
					t.Fatal("preparing outlines changed or attempted to consolidate pending inspirations")
				}
				var prose string
				if err := s.DB.Table("chapters").Where("id = 1").Select("content").Scan(&prose).Error; err != nil || prose != "他收起了信。" {
					t.Fatalf("post-processing changed prose: %q %v", prose, err)
				}
			})
		}
	}
}
