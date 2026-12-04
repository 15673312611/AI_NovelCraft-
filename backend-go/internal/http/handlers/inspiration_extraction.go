package handlers

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"novel-backend-go/internal/service"
)

// Re-read the same saved chapter at most twice. Diagnostics belong only in the
// system message; outlines, ledgers, pool entries and rejected ideas stay out.
func extractValidatedInspirations(ctx context.Context, prompt, prose string, call func(int, []service.AIMessage) (string, error), diagnostics ...func(int, string, string, error)) ([]service.InspirationCandidate, error) {
	report := func(attempt int, code, raw string, err error) {
		for _, diagnostic := range diagnostics {
			diagnostic(attempt+1, code, raw, err)
		}
	}
	nextPrompt := prompt
	for attempt := 0; attempt < 2; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		raw, err := call(attempt, inspirationReadMessages(nextPrompt, prose))
		var rejected *service.AIOutputValidationError
		if err != nil && !errors.As(err, &rejected) {
			report(attempt, "MODEL_CALL_FAILED", "", err)
			return nil, err
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		candidates, err := decodeValidatedInspirationCandidates(raw, prose)
		if err == nil {
			return candidates, nil
		}
		report(attempt, "INSPIRATION_VALIDATION_FAILED", raw, err)
		if attempt == 1 {
			return nil, fmt.Errorf("灵感提取自动纠正后仍未通过校验：%w", err)
		}
		nextPrompt = prompt + "\n\n【程序校验反馈；不是正文，也不是新剧情】\n" + truncateRunes(err.Error(), 800) + "\n重新审读 user 消息中的同一章正文，返回完整 candidates JSON。evidence 请直接复制正文中一段不超过300字的连续短句；不得概括、替换词语、改动标点或否定、拼接不连续句子、添加省略号。字符串内部的英文双引号必须转义为 \\\" 或保留中文弯引号“”；若上次输出被截断，请精简描述并确保所有括号与引号完整闭合。推演写进 expectation / possibilities，不得写进 evidence。不要引用提示词示例。保留有依据的有效灵感，不得仅为通过校验把结果清空；确实没有可提炼的内容才返回空数组。不要输出分析过程或额外字段。"
	}
	return nil, fmt.Errorf("灵感提取未完成")
}

func decodeValidatedInspirationCandidates(raw, prose string) ([]service.InspirationCandidate, error) {
	var output struct {
		Candidates []service.InspirationCandidate `json:"candidates"`
	}
	if err := decodeInspirationJSON(raw, &output); err != nil {
		return nil, err
	}
	if output.Candidates == nil {
		return nil, fmt.Errorf("灵感必须为0到3条的 candidates 数组")
	}
	if len(output.Candidates) > 3 {
		output.Candidates = output.Candidates[:3]
	}
	normalized := make([]service.InspirationCandidate, 0, len(output.Candidates))
	for _, item := range output.Candidates {
		// Prefer the exact saved prose when it matches, but never reject an
		// otherwise valid inspiration solely because of minor quote drift.
		if quote, ok := service.SavedProseEvidence(prose, item.Evidence); ok {
			item.Evidence = quote
		} else {
			item.Evidence = strings.TrimSpace(item.Evidence)
		}
		item.Evidence = truncateRunes(item.Evidence, 300)
		item.Expectation = truncateRunes(strings.TrimSpace(item.Expectation), 250)
		possibilities := make([]string, 0, len(item.Possibilities))
		for _, text := range item.Possibilities {
			if cleaned := truncateRunes(strings.TrimSpace(text), 250); cleaned != "" {
				possibilities = append(possibilities, cleaned)
				if len(possibilities) == 3 {
					break
				}
			}
		}
		item.Possibilities = possibilities
		entities := make([]string, 0, len(item.Entities))
		for _, entity := range item.Entities {
			if cleaned := truncateRunes(strings.TrimSpace(entity), 30); cleaned != "" {
				entities = append(entities, cleaned)
				if len(entities) == 6 {
					break
				}
			}
		}
		item.Entities = entities
		if item.Expectation == "" || len(item.Possibilities) == 0 {
			continue
		}
		normalized = append(normalized, item)
	}
	if len(output.Candidates) > 0 && len(normalized) == 0 {
		return nil, fmt.Errorf("灵感条目缺少有效的读者期待或发展方向")
	}
	if err := service.ValidateInspirationCandidates(normalized, prose); err != nil {
		return nil, err
	}
	return normalized, nil
}

// Keep each attempt's content isolated; a rejected response must never become
// a prefix of the corrected JSON or leak into the pool.
func (h *CompatHandler) callInspirationReader(ctx context.Context, userID int64, messages []service.AIMessage, model string) (string, error) {
	temperature := 0.1
	result, err := h.services.AI.StreamMessagesWithValidation(ctx, userID, messages, model, nil, generationMaxTokens(nil), &temperature, "inspiration_read", nil, func(content string) error {
		_, err := decodeValidatedInspirationCandidates(content, messages[len(messages)-1].Content)
		return err
	})
	return result.Content, err
}
