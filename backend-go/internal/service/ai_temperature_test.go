package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestAITemperatureModelCompatibility(t *testing.T) {
	requested, configured := 0.2, 0.7
	for _, name := range []string{"claude-haiku-5-5", "anthropic/claude-haiku-5-5", " Router/Anthropic/CLAUDE-HAIKU-5-5 "} {
		model := AIModelConfig{ModelID: name, Temperature: &configured}
		for _, stream := range []bool{true, false} {
			for _, override := range []*float64{nil, &requested} {
				body := chatCompletionBody(model, nil, nil, override, stream)
				if _, sent := body["temperature"]; sent {
					t.Errorf("unexpected temperature for %s (stream=%t): %v", name, stream, body["temperature"])
				}
			}
		}
	}
	for _, name := range []string{"claude-sonnet-5-5", "anthropic/claude-haiku-5-50", "other-model"} {
		body := map[string]any{"model": name}
		model := AIModelConfig{ModelID: name, Temperature: &configured}
		applyAITemperature(body, model, &requested)
		if body["temperature"] != requested {
			t.Fatalf("explicit temperature lost for %s", name)
		}
		applyAITemperature(body, model, nil)
		if body["temperature"] != configured {
			t.Fatalf("configured temperature lost for %s", name)
		}
	}
	body := map[string]any{"model": "other-model"}
	applyAITemperature(body, AIModelConfig{ModelID: "other-model"}, nil)
	if _, exists := body["temperature"]; exists {
		t.Fatal("temperature invented without configuration")
	}
}

func TestChatCompletionTemperatureRetry(t *testing.T) {
	const temperatureError = `{"error":{"message":"claude-sonnet-5-5 does not support non-default temperature"}}`
	const upstreamError = `{"error":{"message":"claude-haiku-5-5 does not support non-default temperature（当前配置不支持此操作或参数，请根据英文提示调整请求。）"}}`
	const reasoningError = `{"error":{"param":"reasoning_effort","message":"Unsupported parameter"}}`
	const streamType = "text/event-stream"
	const streamChunk = "data: {\"choices\":[{\"delta\":{\"content\":\"story\"}}]}\n\n"
	type reply struct {
		status      int
		body        string
		contentType string
	}
	for _, tt := range []struct {
		name       string
		rejections []reply
		removed    []string
		stream     bool
		wantError  bool
		wantText   string
	}{
		{name: "supports temperature", wantText: "story"},
		{name: "Claude validation", rejections: []reply{{400, temperatureError, ""}}, removed: []string{"temperature"}, wantText: "story"},
		{name: "upstream Haiku rejection behind alias", rejections: []reply{{400, upstreamError, ""}}, removed: []string{"temperature"}, wantText: "story"},
		{name: "gateway wraps temperature rejection", stream: true, rejections: []reply{{502, upstreamError, ""}}, removed: []string{"temperature"}, wantText: "story"},
		{name: "unrelated gateway failure", rejections: []reply{{502, `{"error":{"message":"upstream timeout"}}`, ""}}, wantError: true},
		{name: "structured 422", stream: true, rejections: []reply{{422, `{"detail":[{"loc":["body","temperature"],"msg":"Extra inputs are not permitted"}]}`, ""}}, removed: []string{"temperature"}, wantText: "story"},
		{name: "JSON error with HTTP 200", rejections: []reply{{200, `{"error":"Unsupported parameter: \"temperature\""}`, "application/json"}}, removed: []string{"temperature"}, wantText: "story"},
		{name: "SSE error before output", stream: true, rejections: []reply{{200, "event: error\ndata: " + temperatureError + "\n\n", streamType}}, removed: []string{"temperature"}, wantText: "story"},
		{name: "SSE error after output", stream: true, rejections: []reply{{200, streamChunk + "data: " + temperatureError + "\n\n", streamType}}, wantError: true, wantText: "story"},
		{name: "both rejected temperature first", rejections: []reply{{400, temperatureError, ""}, {400, reasoningError, ""}}, removed: []string{"temperature", "reasoning_effort"}, wantText: "story"},
		{name: "both rejected reasoning first", stream: true, rejections: []reply{{400, reasoningError, ""}, {200, temperatureError, "application/json"}}, removed: []string{"reasoning_effort", "temperature"}, wantText: "story"},
		{name: "only one temperature retry", rejections: []reply{{400, temperatureError, ""}, {400, temperatureError, ""}}, removed: []string{"temperature"}, wantError: true},
		{name: "other rejected parameter", rejections: []reply{{400, `{"error":{"param":"messages","message":"Messages contain 'unsupported temperature'"}}`, ""}}, wantError: true},
		{name: "rate limit", rejections: []reply{{429, `{"error":{"message":"Too many requests"}}`, ""}}, wantError: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			requests := make(chan map[string]any, 4)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body map[string]any
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				attempt := len(requests)
				requests <- body
				if attempt < len(tt.rejections) {
					reply := tt.rejections[attempt]
					w.Header().Set("Content-Type", reply.contentType)
					w.WriteHeader(reply.status)
					_, _ = fmt.Fprint(w, reply.body)
					return
				}
				if tt.stream {
					w.Header().Set("Content-Type", streamType)
					_, _ = fmt.Fprint(w, streamChunk+"data: [DONE]\n\n")
					return
				}
				_, _ = fmt.Fprint(w, `{"choices":[{"message":{"content":"story"}}]}`)
			}))
			t.Cleanup(server.Close)
			s := &AIService{client: server.Client()}
			temperature := 0.0
			body := chatCompletionBody(AIModelConfig{ModelID: "claude-sonnet-5-5", Temperature: &temperature}, []AIMessage{{Role: "user", Content: "write"}}, nil, nil, tt.stream)
			var text string
			var err error
			if tt.stream {
				var emitted strings.Builder
				text, err = s.doStream(context.Background(), server.URL, "key", body, func(chunk string) error {
					emitted.WriteString(chunk)
					return nil
				})
				if emitted.String() != tt.wantText {
					t.Fatalf("emitted text = %q, want %q", emitted.String(), tt.wantText)
				}
			} else {
				var raw []byte
				raw, _, err = s.doJSON(context.Background(), server.URL, "key", body)
				if err == nil {
					text, err = parseChatContent(raw)
				}
			}
			if (err != nil) != tt.wantError || text != tt.wantText {
				t.Fatalf("text = %q, error = %v", text, err)
			}
			if len(requests) != 1+len(tt.removed) {
				t.Fatalf("sent %d requests, want %d", len(requests), 1+len(tt.removed))
			}
			want := <-requests
			if value, sent := want["temperature"]; !sent || value != temperature || body["temperature"] != temperature || body["reasoning_effort"] != "low" {
				t.Fatalf("original temperature or reasoning changed: request=%#v, body=%#v", want, body)
			}
			for _, field := range tt.removed {
				delete(want, field)
				if got := <-requests; !reflect.DeepEqual(got, want) {
					t.Fatalf("retry after removing %q: got %#v, want %#v", field, got, want)
				}
			}
		})
	}
}
