package handlers

import (
	"strings"
	"testing"
)

func TestShouldExcludeSystemPrompts(t *testing.T) {
	cases := []struct {
		name          string
		kind          string
		category      string
		promptKey     string
		excludeSystem bool
		want          bool
	}{
		{name: "public default hides system prompts", kind: "public", want: true},
		{name: "favorites default hides system prompts", kind: "favorites", want: true},
		{name: "custom keeps user templates", kind: "custom", want: false},
		{name: "public with explicit excludeSystem and category hides system prompts", kind: "public", category: "outline", excludeSystem: true, want: true},
		{name: "public task category keeps category default", kind: "public", category: "chapter_outline", want: false},
		{name: "public promptKey lookup keeps keyed prompt", kind: "public", promptKey: "volume.current_blueprint.v2", want: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := shouldExcludeSystemPrompts(tc.kind, tc.category, tc.promptKey, tc.excludeSystem)
			if got != tc.want {
				t.Fatalf("shouldExcludeSystemPrompts(%q, %q, %q, %v) = %v, want %v",
					tc.kind, tc.category, tc.promptKey, tc.excludeSystem, got, tc.want)
			}
		})
	}
}

func TestAppendSystemPromptExclusions(t *testing.T) {
	where, args := appendSystemPromptExclusions([]string{"1 = 1"}, nil, true, true)
	joined := strings.Join(where, " AND ")
	if !strings.Contains(joined, "COALESCE(prompt_key, '') = ''") {
		t.Fatalf("missing prompt_key filter: %s", joined)
	}
	if !strings.Contains(joined, "COALESCE(category, '') NOT IN (") {
		t.Fatalf("missing category exclusion filter: %s", joined)
	}
	if len(args) != len(systemPromptCategories) {
		t.Fatalf("args len = %d, want %d", len(args), len(systemPromptCategories))
	}
}

func TestNormalizeCustomPromptCategory(t *testing.T) {
	cases := []struct {
		raw     string
		want    string
		wantErr bool
	}{
		{raw: "", want: "chapter"},
		{raw: "  ", want: "chapter"},
		{raw: "outline", want: "outline"},
		{raw: "volume_split", want: "volume_split"},
		{raw: "chapter_outline", want: "chapter_outline"},
		{raw: "chapter", want: "chapter"},
		{raw: "review", want: "review"},
		{raw: "remove", want: "remove"},
		{raw: "remove_strong", want: "remove_strong"},
		{raw: "system_chain", wantErr: true},
		{raw: "agentic", wantErr: true},
	}

	for _, tc := range cases {
		got, err := normalizeCustomPromptCategory(tc.raw)
		if tc.wantErr {
			if err == nil {
				t.Fatalf("normalizeCustomPromptCategory(%q) expected error, got %q", tc.raw, got)
			}
			continue
		}
		if err != nil {
			t.Fatalf("normalizeCustomPromptCategory(%q) unexpected error: %v", tc.raw, err)
		}
		if got != tc.want {
			t.Fatalf("normalizeCustomPromptCategory(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}
