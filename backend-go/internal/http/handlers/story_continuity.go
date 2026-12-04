package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"novel-backend-go/internal/http/middleware"
	"novel-backend-go/internal/service"
)

type ContinuityIssue struct {
	Type          string `json:"type"`
	Original      string `json:"original"`
	Reason        string `json:"reason"`
	Suggestion    string `json:"suggestion"`
	SourceChapter int    `json:"sourceChapter"`
	Evidence      string `json:"evidence"`
	Confidence    string `json:"confidence"`
	Position      int    `json:"position"`
}

func (h *CompatHandler) StoryContinuityCheck(c *gin.Context) {
	id := paramInt64(c, "novelId")
	if !requireNovelOwner(c, h.services, id) {
		return
	}
	var payload map[string]any
	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "参数错误"})
		return
	}
	number := pickCompatInt(payload["chapterNumber"], 0)
	content := asString(payload["content"])
	if number <= 0 || strings.TrimSpace(content) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"message": "请选择有正文的章节"})
		return
	}
	prepared, err := h.buildStoryContext(id, number, "review", payload)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
		return
	}
	if prepared.Memory.PendingFrom > 0 {
		c.JSON(http.StatusConflict, gin.H{"message": fmt.Sprintf("第%d章起记忆待同步，请先更新故事记忆", prepared.Memory.PendingFrom)})
		return
	}
	messages := append([]service.AIMessage{}, prepared.Messages...)
	messages = append(messages, service.AIMessage{Role: "user", Content: "检查以下正文的人物知情度、生死状态、物品归属、章纲落地情况。只返回JSON数组，无问题返回[]。每项：type、original（逐字引用本章问题句）、reason、suggestion（仅替换该原句的正文）、sourceChapter（依据的历史章号，无证据为0）、evidence（逐字引用历史原文，无证据为空）、confidence（confirmed/needs_confirmation）。计划未落地只作建议，不当作事实错误；回忆、梦境、谎言、已解释复活应排除误报。无法提供证据时必须标为needs_confirmation。\n【本章正文】\n" + content})
	var issues []ContinuityIssue
	_, err = h.services.AI.CallMessagesWithValidation(c.Request.Context(), middleware.CurrentUserID(c), messages, requestedModel(payload), aiRequestConfig(payload), optionalInt(payload["maxTokens"]), nil, "continuity_check", func(raw string) error {
		if err := json.Unmarshal([]byte(extractJSONArrayPayload(raw)), &issues); err != nil {
			return fmt.Errorf("检查结果格式无效，请重试：%w", err)
		}
		return nil
	})
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"message": err.Error()})
		return
	}
	valid := []ContinuityIssue{}
	for _, issue := range issues {
		if issue.Original == "" || !strings.Contains(content, issue.Original) {
			continue
		}
		issue.Position = len([]rune(content[:strings.Index(content, issue.Original)]))
		modelConfirmed := issue.Confidence == "confirmed"
		supported := false
		issue.Confidence = "needs_confirmation"
		if issue.SourceChapter > 0 && issue.SourceChapter < number && issue.Evidence != "" {
			var source string
			if h.services.DB.Table("chapters").Select("content").Where("novel_id = ? AND chapter_number = ?", id, issue.SourceChapter).Scan(&source).Error == nil && strings.Contains(source, issue.Evidence) {
				supported = true
				if modelConfirmed {
					issue.Confidence = "confirmed"
				}
			}
		}
		if !supported {
			issue.SourceChapter = 0
			issue.Evidence = ""
		}
		valid = append(valid, issue)
	}
	if len(valid) == 0 {
		if err := h.services.DB.Model(&service.ChapterMemoryJob{}).Where("novel_id = ? AND chapter_number = ? AND source_hash = ? AND state = 'ready'", id, number, service.ContentHash(content)).Update("review_required", false).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": "检查完成，但待检查状态保存失败：" + err.Error()})
			return
		}
	}
	c.JSON(http.StatusOK, gin.H{"issues": valid, "sourceHash": service.ContentHash(content), "contextHash": prepared.Hash})
}

func extractJSONArrayPayload(raw string) string {
	raw = strings.TrimSpace(raw)
	start, end := strings.Index(raw, "["), strings.LastIndex(raw, "]")
	if start >= 0 && end >= start {
		return raw[start : end+1]
	}
	return raw
}
