package service

import "testing"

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
