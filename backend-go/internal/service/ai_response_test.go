package service

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestChatContentTextParts(t *testing.T) {
	content, err := parseChatContent([]byte(`{"choices":[{"message":{"content":[{"type":"text","text":"第一段"},{"type":"text","text":"第二段"}]}}]}`))
	if err != nil || content != "第一段第二段" {
		t.Fatalf("content = %q, err = %v", content, err)
	}
}

func TestStreamProviderContent(t *testing.T) {
	for _, payload := range []string{
		`{"choices":[{"delta":{"content":"正文"}}]}`,
		`{"choices":[{"delta":{"content":[{"type":"text","text":"正文"}]}}]}`,
		`{"candidates":[{"content":{"parts":[{"text":"正文"}]}}]}`,
	} {
		if got := parseStreamChunk(payload); got != "正文" {
			t.Errorf("parseStreamChunk(%s) = %q", payload, got)
		}
	}
	if got := parseStreamChunk(`{"choices":[],"usage":{"total_tokens":12}}`); got != "" {
		t.Errorf("usage frame returned content: %q", got)
	}
}

func TestDoStreamRejectsMultilineErrorEventAndUppercaseTruncation(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{
			name: "multiline_sse_error_json",
			body: "data: {\ndata:   \"error\": {\"message\": \"upstream overloaded\"}\ndata: }\n\n",
			want: "AI服务错误",
		},
		{
			name: "sse_error_event",
			body: "event: error\ndata: gateway overloaded\n\n",
			want: "AI服务错误",
		},
		{
			name: "raw_json_error_with_sse_header",
			body: "{\"error\":{\"message\":\"rate limited\"}}\n",
			want: "AI服务错误",
		},
		{
			name: "uppercase_max_tokens_finish_reason",
			body: "data: {\"choices\":[{\"delta\":{\"content\":\"{\\\"candidates\\\":[\"},\"finish_reason\":\"MAX_TOKENS\"}]}\n\ndata: [DONE]\n\n",
			want: "长度上限",
		},
		{
			name: "gemini_candidate_max_tokens",
			body: "data: {\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"半截\"}]},\"finishReason\":\"MAX_TOKENS\"}]}\n\n",
			want: "长度上限",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/event-stream")
				_, _ = fmt.Fprint(w, tc.body)
			}))
			defer server.Close()
			svc := &AIService{streamClient: server.Client()}
			_, err := svc.doStream(context.Background(), server.URL, "test-key", map[string]any{"model": "m", "stream": true}, nil)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got err = %v, want substring %q", err, tc.want)
			}
		})
	}
}
