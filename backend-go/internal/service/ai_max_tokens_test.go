package service

import "testing"

func TestAIMaxTokensDefaultAndCeiling(t *testing.T) {
	for _, tt := range []struct {
		requested, want int
	}{
		{requested: -1, want: 25000},
		{requested: 0, want: 25000},
		{requested: 1024, want: 1024},
		{requested: 8192, want: 8192},
		{requested: 25000, want: 25000},
		{requested: 40000, want: 25000},
	} {
		body := map[string]any{}
		applyAIMaxTokens(body, &tt.requested)
		if body["max_tokens"] != tt.want {
			t.Fatalf("requested %d: got %v, want %d", tt.requested, body["max_tokens"], tt.want)
		}
	}
	body := map[string]any{}
	applyAIMaxTokens(body, nil)
	if body["max_tokens"] != 25000 {
		t.Fatalf("omitted its default output limit: %v", body)
	}
}
