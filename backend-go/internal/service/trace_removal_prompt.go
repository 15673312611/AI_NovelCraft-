package service

import (
	_ "embed"
	"strings"
	"time"
)

//go:embed prompts/trace_removal_rewrite_plain_v5.txt
var traceRemovalStrongPromptV1 string

//go:embed prompts/trace_removal_claude_rewrite_plain_v4.txt
var previousTraceRemovalPlainPrompt string

//go:embed prompts/trace_removal_claude_rewrite_v3.txt
var previousTraceRemovalClaudeJSONPrompt string

func DefaultTraceRemovalStrongPrompt() string { return traceRemovalStrongPromptV1 }

//go:embed prompts/trace_removal_review_targeted_v5.txt
var traceRemovalReviewPromptV1 string

//go:embed prompts/trace_removal_review_rhythm_v4.txt
var previousTraceRemovalRhythmPrompt string

//go:embed prompts/trace_removal_claude_review_v3.txt
var previousTraceRemovalClaudeReviewPrompt string

//go:embed prompts/trace_removal_strong_v2.txt
var previousTraceRemovalRewritePrompt string

//go:embed prompts/trace_removal_review_v1.txt
var previousTraceRemovalReviewPrompt string

//go:embed prompts/trace_removal_strong_v1.txt
var initialTraceRemovalStrongPrompt string

func DefaultTraceRemovalReviewPrompt() string { return traceRemovalReviewPromptV1 }

// Preserve administrator edits, IDs and default selections.
func (s *Services) upgradeInitialTraceRemovalPrompt(seed managedPromptSeed) error {
	if seed.Key != "editing.trace_removal.strong.v1" && seed.Key != "editing.trace_removal.review.v1" {
		return nil
	}
	var rows []struct {
		ID      int64
		Content string
	}
	if err := s.DB.Table("prompt_templates").Select("id, content").Where("prompt_key = ? AND type = 'official' AND user_id IS NULL", seed.Key).Find(&rows).Error; err != nil {
		return err
	}
	for _, row := range rows {
		if !isPreviousTraceRemovalPrompt(seed.Key, row.Content) {
			continue
		}
		if err := s.DB.Table("prompt_templates").Where("id = ? AND BINARY content = BINARY ?", row.ID, row.Content).Updates(map[string]any{"content": seed.Content, "description": seed.Description, "updated_time": time.Now()}).Error; err != nil {
			return err
		}
	}
	return nil
}

func isInitialTraceRemovalPrompt(content string) bool {
	return normalizeTracePrompt(content) == normalizeTracePrompt(initialTraceRemovalStrongPrompt)
}

func normalizeTracePrompt(content string) string {
	return strings.TrimSpace(strings.ReplaceAll(strings.TrimPrefix(content, "\uFEFF"), "\r\n", "\n"))
}

func isPreviousTraceRemovalPrompt(key, content string) bool {
	switch key {
	case "editing.trace_removal.strong.v1":
		return isInitialTraceRemovalPrompt(content) || normalizeTracePrompt(content) == normalizeTracePrompt(previousTraceRemovalRewritePrompt) || normalizeTracePrompt(content) == normalizeTracePrompt(previousTraceRemovalClaudeJSONPrompt) || normalizeTracePrompt(content) == normalizeTracePrompt(previousTraceRemovalPlainPrompt)
	case "editing.trace_removal.review.v1":
		return normalizeTracePrompt(content) == normalizeTracePrompt(previousTraceRemovalReviewPrompt) || normalizeTracePrompt(content) == normalizeTracePrompt(previousTraceRemovalClaudeReviewPrompt) || normalizeTracePrompt(content) == normalizeTracePrompt(previousTraceRemovalRhythmPrompt)
	}
	return false
}

// Resolve old shipped templates even before seed synchronization has run.
// Actual administrator customizations remain editable and are not overwritten.
func CurrentTraceRemovalPrompt(key, content string) string {
	if strings.TrimSpace(content) == "" || isPreviousTraceRemovalPrompt(key, content) {
		if key == "editing.trace_removal.review.v1" {
			return DefaultTraceRemovalReviewPrompt()
		}
		if key == "editing.trace_removal.strong.v1" {
			return DefaultTraceRemovalStrongPrompt()
		}
	}
	return content
}
