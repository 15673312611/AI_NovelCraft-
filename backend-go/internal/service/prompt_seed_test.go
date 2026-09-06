package service

import (
	"strings"
	"testing"
)

func TestManagedPromptSeedsIncludeStoryHighlights(t *testing.T) {
	var matches []managedPromptSeed
	for _, seed := range managedPromptSeeds() {
		if seed.Key == "foundation.story_highlights.v1" {
			matches = append(matches, seed)
		}
	}
	if len(matches) != 1 {
		t.Fatalf("expected one story-highlights prompt seed, got %d", len(matches))
	}
	content := matches[0].Content
	for _, required := range []string{
		"第一卷脑洞搅局器",
		"主要爽点/看点预测",
	} {
		if !strings.Contains(content, required) {
			t.Fatalf("story-highlights prompt is missing %q", required)
		}
	}
	if strings.Contains(content, "{{") {
		t.Fatal("story-highlights prompt must not contain template placeholders")
	}
}
