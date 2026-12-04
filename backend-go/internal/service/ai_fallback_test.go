package service

import (
	"context"
	"testing"
)

func TestFallbackRouteKey(t *testing.T) {
	tests := []struct {
		task string
		want string
	}{
		{"chapter_summary", "ai_route.chapter_summary.fallback_model"},
		{"chapter-memory-extraction", "ai_route.chapter_memory_extraction.fallback_model"},
		{"core_settings_extraction", "ai_route.core_state_extraction.fallback_model"},
		{"entity_extraction", "ai_route.entity_extraction.fallback_model"},
		{"trace_removal_strong", "ai_route.trace_removal_strong.fallback_model"},
		{"chapter_writing", "ai_fallback_model"},
		{"narrative_ledger_roll", "ai_route.narrative_ledger_roll.fallback_model"},
		{"import_story_memory", "ai_route.narrative_ledger_roll.fallback_model"},
		{"ledger_consolidate", "ai_route.ledger_consolidate.fallback_model"},
		{"inspiration_read", "ai_route.inspiration_read.fallback_model"},
		{"inspiration_consolidate", "ai_route.inspiration_consolidate.fallback_model"},
	}
	for _, tt := range tests {
		if got := fallbackRouteKey(tt.task); got != tt.want {
			t.Errorf("fallbackRouteKey(%q) = %q, want %q", tt.task, got, tt.want)
		}
	}
}

func TestCanTryFallbackHonorsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	if !canTryFallback(ctx, contextError("primary failed")) {
		t.Fatal("expected fallback for a provider error")
	}
	cancel()
	if canTryFallback(ctx, contextError("primary failed")) {
		t.Fatal("must not retry after request cancellation")
	}
}

type contextError string

func (e contextError) Error() string { return string(e) }
