package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClaudeOutputLimitIsSentToProviderOnEveryRequestPath(t *testing.T) {
	s := memoryTestServices(t)
	type providerRequest struct {
		Model     string `json:"model"`
		MaxTokens int    `json:"max_tokens"`
		Stream    bool   `json:"stream"`
	}
	requests := make(chan providerRequest, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request providerRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		requests <- request
		if request.Model == "claude-primary-fail" {
			http.Error(w, "synthetic provider failure", http.StatusServiceUnavailable)
			return
		}
		if request.Stream {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"正文\"}}]}\n\ndata: [DONE]\n\n")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"choices":[{"message":{"content":"正文"}}]}`)
	}))
	t.Cleanup(server.Close)
	for _, query := range []string{
		`CREATE TABLE ai_model (id BIGINT PRIMARY KEY, model_id VARCHAR(100), display_name VARCHAR(100), provider VARCHAR(40), api_base_url TEXT, api_key_ref TEXT, max_tokens INT, cost_multiplier DOUBLE, temperature DOUBLE NULL, available BOOL, is_default BOOL, sort_order INT)`,
		`CREATE TABLE system_ai_config (config_key VARCHAR(100) PRIMARY KEY, config_value TEXT)`,
		`CREATE TABLE user_credits (user_id BIGINT PRIMARY KEY, balance DOUBLE, total_consumed DOUBLE DEFAULT 0, total_gifted DOUBLE DEFAULT 0, frozen_amount DOUBLE DEFAULT 0, created_at DATETIME, updated_at DATETIME)`,
		`INSERT INTO user_credits (user_id,balance) VALUES (1,10000000)`,
		`INSERT INTO system_ai_config VALUES ('ai_api_key','local-test-key'), ('ai_fallback_model','')`,
	} {
		if err := s.DB.Exec(query).Error; err != nil {
			t.Fatal(err)
		}
	}
	// Legacy 8192 settings must not cause the outgoing Claude request to omit
	// its new default; model IDs must also work through an OpenAI-style gateway.
	for i, name := range []string{"claude-test", "claude-primary-fail", "anthropic/claude-fallback"} {
		if err := s.DB.Exec(`INSERT INTO ai_model VALUES (?, ?, ?, 'openai', ?, '', 8192, 1, NULL, 1, 0, 0)`, i+1, name, name, server.URL).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, table := range []string{"ai_model", "system_ai_config", "user_credits"} {
		s.Schema.MarkTableExists(table)
	}
	for _, fallback := range []bool{false, true} {
		for _, stream := range []bool{false, true} {
			t.Run(fmt.Sprintf("fallback=%t/stream=%t", fallback, stream), func(t *testing.T) {
				model, fallbackID, expectedModel, expectedCalls := "1", "", "claude-test", 1
				if fallback {
					model, fallbackID, expectedModel, expectedCalls = "2", "3", "anthropic/claude-fallback", 2
				}
				if err := s.DB.Exec(`UPDATE system_ai_config SET config_value = ? WHERE config_key = 'ai_fallback_model'`, fallbackID).Error; err != nil {
					t.Fatal(err)
				}
				messages := []AIMessage{{Role: "user", Content: "继续写作"}}
				var result AICallResult
				var err error
				var output string
				if stream {
					result, err = s.AI.StreamMessages(context.Background(), 1, messages, model, nil, nil, "chapter_writing", func(chunk string) error { output += chunk; return nil })
				} else {
					result, err = s.AI.CallMessages(context.Background(), 1, messages, model, nil, nil, "chapter_writing")
				}
				if err != nil || !result.Success || result.Content != "正文" || result.ModelID != expectedModel || (stream && output != "正文") {
					t.Fatalf("unexpected model result: %+v, %v, output %q", result, err, output)
				}
				if len(requests) != expectedCalls {
					t.Fatalf("provider calls: got %d, want %d", len(requests), expectedCalls)
				}
				for i := 0; i < expectedCalls; i++ {
					request := <-requests
					if request.MaxTokens != MaxAIOutputTokens || request.Stream != stream {
						t.Fatalf("incorrect outgoing provider request: %+v", request)
					}
				}
			})
		}
	}
}
