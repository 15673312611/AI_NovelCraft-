package service

import (
	"strings"
	"testing"
)

func TestNovelDescriptionLimit(t *testing.T) {
	svc := &NovelService{}

	// Test with 20001 characters
	longDesc := strings.Repeat("字", 20001)
	_, err := svc.CreateSimple(1, map[string]any{
		"title":       "测试小说",
		"description": longDesc,
	})
	if err == nil {
		t.Fatal("expected error for description exceeding 20000 characters, got nil")
	}
	if !strings.Contains(err.Error(), "20000") {
		t.Fatalf("expected error message to mention 20000, got %q", err.Error())
	}

	// Test Update with 20001 characters
	_, err = svc.Update(1, 1, map[string]any{
		"description": longDesc,
	})
	if err == nil {
		t.Fatal("expected error for update description exceeding 20000 characters, got nil")
	}
	if !strings.Contains(err.Error(), "20000") {
		t.Fatalf("expected error message to mention 20000, got %q", err.Error())
	}
}
