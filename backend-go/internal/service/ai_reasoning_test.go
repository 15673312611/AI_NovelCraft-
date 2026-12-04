package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestChatCompletionReasoningOptions(t *testing.T) {
	for _, tt := range []struct {
		name, model, effort string
		maxTokens, budget   int
	}{
		{name: "Gemini fixed budget", model: "google/gemini-2.5-pro", budget: 1000, maxTokens: 25000},
		{name: "Gemini fixed budget alias", model: "router/preview-GEMINI-2.5-flash-lite-2027", budget: 1000, maxTokens: 25000},
		{name: "Gemini base model", model: "gemini-3.7-flash", budget: 1000, maxTokens: 25000},
		{name: "future Gemini", model: "gemini-7-pro-preview", budget: 1000, maxTokens: 25000},
		{name: "Gemini in qualified model ID", model: "router/Gemini/image-preview", budget: 1000, maxTokens: 25000},
		{name: "Claude minimum", model: "claude-sonnet-4-6", budget: 1024, maxTokens: 25000},
		{name: "Claude small reply", model: "claude-sonnet-4-6", effort: "low", maxTokens: 800},
		{name: "future Claude", model: "anthropic/claude-sonnet-6-0", effort: "low", maxTokens: 25000},
		{name: "future GPT", model: "gpt-7", effort: "low", maxTokens: 25000},
		{name: "unknown model", model: "other-model", effort: "low", maxTokens: 25000},
	} {
		t.Run(tt.name, func(t *testing.T) {
			limit := 40000
			if tt.maxTokens == 800 {
				limit = 800
			}
			body := chatCompletionBody(AIModelConfig{ModelID: tt.model}, nil, &limit, nil, true)
			budget, _ := body["reasoning"].(map[string]int)
			effort, _ := body["reasoning_effort"].(string)
			if budget["max_tokens"] != tt.budget || effort != tt.effort || body["max_tokens"] != tt.maxTokens || body["stream"] != true {
				t.Fatalf("unexpected request body: %#v", body)
			}
		})
	}
}

func TestChatCompletionReasoningRejectionRetry(t *testing.T) {
	for _, tt := range []struct {
		name, model, field, rejection string
		status, expectedCalls         int
	}{
		{name: "budget rejection", field: "reasoning", rejection: `{"error":{"param":"reasoning.max_tokens","message":"unsupported parameter"}}`, status: 400, expectedCalls: 2},
		{name: "Gemini budget rejection", model: "gemini-3.7-flash", field: "reasoning", rejection: `{"error":{"param":"reasoning.max_tokens","message":"unsupported parameter"}}`, status: 400, expectedCalls: 1},
		{name: "translated budget rejection", field: "reasoning", rejection: `{"error":{"message":"budget_tokens must be at least 2048"}}`, status: 400, expectedCalls: 2},
		{name: "effort rejection", field: "reasoning_effort", rejection: `{"error":{"message":"Unknown parameter: 'reasoning_effort'"}}`, status: 422, expectedCalls: 2},
		{name: "structured validation error", field: "reasoning_effort", rejection: `{"detail":[{"loc":["body","reasoning_effort"],"msg":"Extra inputs are not permitted"}]}`, status: 422, expectedCalls: 2},
		{name: "other parameter rejection", field: "reasoning_effort", rejection: `{"error":{"param":"temperature","message":"Temperature is not supported when reasoning_effort is low"}}`, status: 400, expectedCalls: 1},
		{name: "effort mentioned by unrelated error", field: "reasoning_effort", rejection: `{"error":{"message":"Temperature is not supported when reasoning_effort is low"}}`, status: 400, expectedCalls: 1},
		{name: "nested message field", field: "reasoning", rejection: `{"error":{"param":"messages.0.reasoning","message":"Unsupported parameter"}}`, status: 400, expectedCalls: 1},
		{name: "reasoning content rejection", field: "reasoning", rejection: `{"error":{"message":"Invalid reasoning content in messages"}}`, status: 400, expectedCalls: 1},
		{name: "unrelated bad request", field: "reasoning", rejection: `{"error":{"message":"Invalid request: input JSON is empty"}}`, status: 400, expectedCalls: 1},
		{name: "rate limit", field: "reasoning_effort", rejection: `{"error":{"param":"reasoning_effort","message":"Too many requests"}}`, status: 429, expectedCalls: 1},
		{name: "gateway failure", field: "reasoning_effort", rejection: `{"error":{"message":"Unsupported parameter reasoning_effort"}}`, status: 503, expectedCalls: 1},
	} {
		for _, stream := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/stream=%t", tt.name, stream), func(t *testing.T) {
				requests := make(chan map[string]any, 4)
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					var body map[string]any
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
						t.Error(err)
						w.WriteHeader(http.StatusBadRequest)
						return
					}
					first := len(requests) == 0
					requests <- body
					if first {
						w.WriteHeader(tt.status)
						_, _ = fmt.Fprint(w, tt.rejection)
						return
					}
					if stream {
						w.Header().Set("Content-Type", "text/event-stream")
						_, _ = fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"story\"}}]}\n\ndata: [DONE]\n\n")
						return
					}
					_, _ = fmt.Fprint(w, `{"choices":[{"message":{"content":"story"}}]}`)
				}))
				t.Cleanup(server.Close)
				s := &AIService{client: server.Client()}
				model := tt.model
				if model == "" {
					model = "test"
				}
				body := map[string]any{"model": model, "max_tokens": 25000, tt.field: "test value"}
				if isGeminiModel(model) {
					body = chatCompletionBody(AIModelConfig{ModelID: model}, nil, nil, nil, stream)
				}
				if stream {
					body["stream"] = true
				}
				var content string
				var err error
				if stream {
					var emitted strings.Builder
					content, err = s.doStream(context.Background(), server.URL, "local-test", body, func(chunk string) error {
						emitted.WriteString(chunk)
						return nil
					})
					if emitted.String() != content {
						t.Fatalf("emitted %q, returned %q", emitted.String(), content)
					}
				} else {
					var raw []byte
					raw, _, err = s.doJSON(context.Background(), server.URL, "local-test", body)
					if err == nil {
						content, err = parseChatContent(raw)
					}
				}
				if tt.expectedCalls == 2 && (err != nil || content != "story") {
					t.Fatalf("expected story after retry, got %q with error %v", content, err)
				}
				if tt.expectedCalls == 1 && (err == nil || !strings.Contains(err.Error(), tt.rejection)) {
					t.Fatalf("expected original rejection, got %v", err)
				}
				if len(requests) != tt.expectedCalls {
					t.Fatalf("got %d requests, want %d", len(requests), tt.expectedCalls)
				}
				if first := <-requests; first[tt.field] == nil || body[tt.field] == nil {
					t.Fatalf("missing original reasoning field: %#v", first)
				}
				if tt.expectedCalls == 2 {
					second := <-requests
					if second[tt.field] != nil || second["model"] != model || second["max_tokens"] != float64(25000) || second["stream"] != body["stream"] {
						t.Fatalf("unexpected retry request: %#v", second)
					}
				}
			})
		}
	}
}
