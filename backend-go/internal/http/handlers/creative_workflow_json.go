package handlers

import (
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"

	"novel-backend-go/internal/service"
)

// Match quoted strings as a whole so punctuation in dialogue stays intact.
var workflowJSONToken = regexp.MustCompile(`"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'|“[^”]*”|＂[^＂]*＂|[\p{L}_][\p{L}0-9_]*\s*[:：]|[，：]`)

func normalizeWorkflowJSONToken(token string) string {
	switch token {
	case "，":
		return ","
	case "：":
		return ":"
	}
	switch {
	case strings.HasPrefix(token, `"`):
		return token
	case strings.HasPrefix(token, "'"):
		token = strings.ReplaceAll(token[1:len(token)-1], `\'`, "'")
	case strings.HasPrefix(token, "“"):
		token = strings.TrimSuffix(strings.TrimPrefix(token, "“"), "”")
	case strings.HasPrefix(token, "＂"):
		token = strings.Trim(token, "＂")
	default:
		return `"` + strings.TrimSpace(strings.TrimRight(token, ":：")) + `":`
	}
	return `"` + token + `"`
}

func decodeWorkflowObject(raw string) map[string]any {
	raw = strings.TrimSpace(strings.TrimPrefix(raw, "\uFEFF"))
	if first, _, ok := strings.Cut(raw, "\n"); ok && strings.HasPrefix(first, "```") && !strings.Contains(first, "{") {
		raw = stripMarkdownCodeFence(raw)
	}
	if strings.HasPrefix(raw, `"`) {
		var inner string
		if json.Unmarshal([]byte(raw), &inner) == nil {
			raw = inner
		}
	}
	var value map[string]any
	if json.Unmarshal([]byte(raw), &value) == nil {
		return value
	}
	object := extractJSONObjectContent(raw)
	if object == "" {
		return nil
	}
	if !json.Valid([]byte(object)) {
		object = workflowJSONToken.ReplaceAllStringFunc(object, normalizeWorkflowJSONToken)
		object, _ = service.RepairJSONSyntax(repairLooseJSONStringQuotes(object))
	}
	if json.Unmarshal([]byte(object), &value) != nil {
		return nil
	}
	return value
}

var workflowScore = regexp.MustCompile(`^([0-9]+(?:\.[0-9]+)?)\s*(?:分|[/／]\s*10)?$`)

func parseWorkflowJSON(task, raw string) (map[string]any, error) {
	value := decodeWorkflowObject(raw)
	if len(value) == 0 {
		return nil, errors.New("模型未返回有效的 JSON 对象")
	}
	if task != "short_story_chapter_review" && task != "video_script_episode_review" {
		return unwrapAIJSONObject(value, "analysis", "result", "data"), nil
	}
	if value["score"] == nil && value["评分"] == nil && value["得分"] == nil {
		value = unwrapAIJSONObject(value, "review", "result", "data")
	}
	match := workflowScore.FindStringSubmatch(firstPayloadText(value, "score", "评分", "得分"))
	if match == nil {
		return nil, errors.New("审核结果缺少明确的十分制评分 score")
	}
	score, err := strconv.ParseFloat(match[1], 64)
	if err != nil || score > 10 {
		return nil, errors.New("审核结果的 score 必须在 0 到 10 之间")
	}
	value["score"] = score
	value["comments"] = workflowReviewText(value, "comments", "评价", "评语")
	value["suggestions"] = workflowReviewText(value, "suggestions", "修改建议", "建议")
	return value, nil
}

func workflowReviewText(value map[string]any, keys ...string) string {
	for _, key := range keys {
		switch text := value[key].(type) {
		case string:
			return text
		case []any:
			var lines []string
			for _, item := range text {
				lines = append(lines, asString(item))
			}
			return strings.Join(lines, "\n")
		}
	}
	return ""
}
