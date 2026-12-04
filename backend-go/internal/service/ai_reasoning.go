package service

import (
	"encoding/json"
	"regexp"
	"strings"
)

const (
	aiThinkingBudget        = 1000
	claudeMinThinkingBudget = 1024
)

func chatCompletionBody(model AIModelConfig, messages []AIMessage, maxTokens *int, temperature *float64, stream bool) map[string]any {
	body := map[string]any{"model": model.ModelID, "messages": messages}
	if stream {
		body["stream"] = true
	}
	applyAIMaxTokens(body, maxTokens)
	applyAITemperature(body, model, temperature)
	applyAIReasoning(body, model.ModelID)
	return body
}

func applyAIReasoning(body map[string]any, modelID string) {
	if isGeminiModel(modelID) {
		body["reasoning"] = map[string]int{"max_tokens": aiThinkingBudget}
		return
	}
	name := strings.ToLower(strings.TrimSpace(modelID))
	name = name[strings.LastIndex(name, "/")+1:]
	// Claude's manual thinking shares max_tokens with the answer.
	if limit, _ := body["max_tokens"].(int); strings.Contains(name, "claude-sonnet-4-6") && limit > claudeMinThinkingBudget {
		body["reasoning"] = map[string]int{"max_tokens": claudeMinThinkingBudget}
		return
	}
	body["reasoning_effort"] = "low"
}

func isGeminiModel(modelID string) bool {
	return strings.Contains(strings.ToLower(modelID), "gemini")
}

func reasoningField(body map[string]any) string {
	for _, field := range []string{"reasoning", "reasoning_effort"} {
		if _, ok := body[field]; ok {
			return field
		}
	}
	return ""
}

var (
	reasoningEffortPath = regexp.MustCompile(`^(reasoning_effort|reasoning\.effort|output_config\.effort|thinking_?level)$`)
	reasoningBudgetPath = regexp.MustCompile(`^(reasoning(\.max_tokens)?|thinking\.budget_tokens|budget_tokens|thinking_?budget)$`)
	reasoningEffortText = regexp.MustCompile(requestFieldRejectionPattern(`["'\x60]?\b(?:reasoning[_ .]effort|output_config\.effort|thinking[_ ]?level)\b["'\x60]?`))
	reasoningBudgetText = regexp.MustCompile(requestFieldRejectionPattern(`["'\x60]?\b(?:reasoning\.max_tokens|budget_tokens|thinking[_ ]?budget)\b["'\x60]?|["'\x60]reasoning["'\x60]|\breasoning\b(?: (?:parameter|field)\b|\s*[:：]|$)`))
)

func requestFieldRejectionPattern(fieldPattern string) string {
	field := `(?:` + fieldPattern + `)`
	before := `(?:does not support|do not support|unsupported|unknown|unrecognized|unexpected|invalid|extra|不支持|无效|未知)(?: (?:parameter|field|argument|value|of|for|the))*\s*[:：]?\s*`
	after := `\s*(?:(?:parameter|field)\s+)?(?:(?:is|are)\s+)?(?:not supported|unsupported|not allowed|not permitted|must be|must exceed|invalid|不支持|无效|必须)`
	return before + field + `|` + field + after
}

var requestFieldValidationError = regexp.MustCompile(
	`(?i)not support|unsupported|unknown|unrecognized|unexpected|invalid|not allowed|extra inputs|extra fields|must be|at least|required|不支持|无效|未知|必须`,
)

func rejectsReasoningField(response []byte, field string) bool {
	if field == "reasoning" {
		return rejectsAIRequestField(response, reasoningBudgetPath, reasoningBudgetText)
	}
	return rejectsAIRequestField(response, reasoningEffortPath, reasoningEffortText)
}

func rejectsAIRequestField(response []byte, path, text *regexp.Regexp) bool {
	var envelope struct {
		Error   json.RawMessage `json:"error"`
		Param   string          `json:"param"`
		Message string          `json:"message"`
		Detail  json.RawMessage `json:"detail"`
	}
	message := string(response)
	if err := json.Unmarshal(response, &envelope); err == nil {
		var upstreamError struct {
			Param   string `json:"param"`
			Message string `json:"message"`
		}
		if json.Unmarshal(envelope.Error, &upstreamError) != nil {
			_ = json.Unmarshal(envelope.Error, &upstreamError.Message)
		}
		param := strings.ToLower(strings.TrimSpace(upstreamError.Param))
		if param == "" {
			param = strings.ToLower(strings.TrimSpace(envelope.Param))
		}
		if param != "" {
			return path.MatchString(strings.TrimPrefix(param, "body."))
		}
		var details []struct {
			Location []any  `json:"loc"`
			Message  string `json:"msg"`
		}
		if json.Unmarshal(envelope.Detail, &details) == nil {
			for _, detail := range details {
				if !requestFieldValidationError.MatchString(detail.Message) {
					continue
				}
				var location []string
				for _, segment := range detail.Location {
					if key, ok := segment.(string); ok {
						location = append(location, key)
					}
				}
				param := strings.TrimPrefix(strings.ToLower(strings.Join(location, ".")), "body.")
				if path.MatchString(param) {
					return true
				}
			}
		}
		message = upstreamError.Message + " " + envelope.Message
		var detailText string
		if json.Unmarshal(envelope.Detail, &detailText) == nil {
			message += " " + detailText
		}
	}
	return text.MatchString(strings.ToLower(message))
}
