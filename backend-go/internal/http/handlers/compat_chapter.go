package handlers

import (
	"context"
	"fmt"
	"net/http"
	"novel-backend-go/internal/http/middleware"
	"novel-backend-go/internal/model"
	"strings"

	"github.com/gin-gonic/gin"
)

func (h *CompatHandler) ChapterPublish(c *gin.Context) {
	id := paramInt64(c, "chapterId")
	if _, err := h.services.Chapter.GetByID(id); err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	owns, err := h.services.Chapter.OwnsChapter(id, middleware.CurrentUserID(c))
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	if !owns {
		c.Status(http.StatusForbidden)
		return
	}
	chapter, err := h.services.Chapter.Publish(id)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	if strings.TrimSpace(chapter.Content) != "" && chapter.NovelID > 0 && chapter.ChapterNumber > 0 {
		if summary, _, summaryErr := h.generateChapterMemorySummary(c, *chapter, requestedModelFromRequest(c)); summaryErr == nil && strings.TrimSpace(summary) != "" {
			_, _ = h.services.Chapter.Update(id, map[string]any{"summary": summary})
			h.services.Chapter.SaveChapterSummary(chapter.NovelID, chapter.ChapterNumber, summary)
			chapter.Summary = summary
		}
	}
	c.JSON(http.StatusOK, chapter)
}

func (h *CompatHandler) ChapterSummarize(c *gin.Context) {
	id := paramInt64(c, "chapterId")
	chapter, err := h.services.Chapter.GetByID(id)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "章节不存在", "message": "未找到指定的章节"})
		return
	}
	if !requireChapterOwner(c, h.services, id) {
		return
	}
	if strings.TrimSpace(chapter.Content) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "章节内容为空", "message": "无法概要空章节"})
		return
	}
	modelID := requestedModelFromRequest(c)
	summary, extracted, err := h.generateChapterMemorySummary(c, *chapter, modelID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "概要章节失败", "message": err.Error()})
		return
	}
	if strings.TrimSpace(summary) != "" {
		_, _ = h.services.Chapter.Update(id, map[string]any{"summary": summary})
		h.services.Chapter.SaveChapterSummary(chapter.NovelID, chapter.ChapterNumber, summary)
	}
	if chapter.NovelID > 0 && chapter.ChapterNumber > 0 {
		_, _ = h.extractAndSaveGraphForChapter(c.Request.Context(), middleware.CurrentUserID(c), chapter.NovelID, chapter.ChapterNumber, map[string]any{
			"title":   chapter.Title,
			"content": chapter.Content,
		}, modelID)
	}
	c.JSON(http.StatusOK, gin.H{
		"message":        "章节概要完成",
		"chapterId":      id,
		"characterCount": lenCompatList(extracted["characterUpdates"]),
		"eventCount":     lenCompatList(extracted["eventUpdates"]),
		"summary":        summary,
	})
}

func requestedModelFromRequest(c *gin.Context) string {
	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	if payload == nil {
		return ""
	}
	return requestedModel(payload)
}

func (h *CompatHandler) generateChapterMemorySummary(c *gin.Context, chapter model.ChapterDetail, modelID string) (string, map[string]any, error) {
	return h.generateChapterMemorySummaryCtx(c.Request.Context(), middleware.CurrentUserID(c), chapter, modelID)
}

func (h *CompatHandler) generateChapterMemorySummaryCtx(ctx context.Context, userID int64, chapter model.ChapterDetail, modelID string) (string, map[string]any, error) {
	prompt := buildChapterMemoryExtractionPrompt(chapter)
	result, err := h.services.AI.Call(ctx, userID, prompt, h.baseModelIDForExtraction(modelID), nil, nil, "chapter_memory_extraction")
	if err != nil {
		fallback := fallbackChapterSummary(chapter)
		return fallback, map[string]any{"chapterSummary": fallback}, nil
	}
	extracted := parseAIJSONObject(result.Content)
	summary := firstPayloadText(extracted, "chapterSummary", "summary")
	if strings.TrimSpace(summary) == "" {
		summary = fallbackChapterSummary(chapter)
	}
	return trimCompatSummary(summary, 200), extracted, nil
}

func (h *CompatHandler) baseModelIDForExtraction(fallback string) string {
	fallback = strings.TrimSpace(fallback)
	if h == nil || h.services == nil || h.services.DB == nil || h.services.Schema == nil || !h.services.Schema.TableExists("ai_model") {
		return fallback
	}
	var modelID string
	_ = h.services.DB.Raw(`
		SELECT model_id
		FROM ai_model
		WHERE available = 1
		  AND (display_name = '基础模型' OR model_id = 'doubao-seed-1-8-251228')
		ORDER BY
		  CASE
		    WHEN display_name = '基础模型' THEN 0
		    WHEN model_id = 'doubao-seed-1-8-251228' THEN 1
		    ELSE 2
		  END,
		  sort_order ASC,
		  id ASC
		LIMIT 1
	`).Scan(&modelID).Error
	if strings.TrimSpace(modelID) != "" {
		return strings.TrimSpace(modelID)
	}
	return fallback
}

func buildChapterMemoryExtractionPrompt(chapter model.ChapterDetail) string {
	return fmt.Sprintf(`请分析第%d章正文，严格只输出JSON，不要markdown。
{
  "characterUpdates": [
    {"name": "角色名", "roleTag": "PROTAGONIST/ANTAGONIST/MAJOR/SUPPORT/CAMEO", "status": "当前状态"}
  ],
  "eventUpdates": [
    {"summary": "事件摘要", "importance": 5}
  ],
  "foreshadowingUpdates": [],
  "worldviewUpdates": [],
  "protagonistStatus": {
    "realm": "当前境界",
    "skills": [],
    "equipment": [],
    "location": "当前位置",
    "currentGoal": "当前目标",
    "relationships": {}
  },
  "chapterSummary": "100-200字章节概括文字",
  "worldEntities": []
}

章节标题：%s
章节内容：
%s`, chapter.ChapterNumber, chapter.Title, summarizeCompatText(chapter.Content, 8000))
}

func fallbackChapterSummary(chapter model.ChapterDetail) string {
	content := strings.TrimSpace(chapter.Content)
	if content == "" {
		return fmt.Sprintf("第%d章暂无内容", chapter.ChapterNumber)
	}
	runes := []rune(content)
	if len(runes) > 197 {
		content = string(runes[:197]) + "..."
	}
	return fmt.Sprintf("第%d章：%s", chapter.ChapterNumber, content)
}

func trimCompatSummary(summary string, maxLength int) string {
	summary = strings.TrimSpace(summary)
	runes := []rune(summary)
	if maxLength <= 0 || len(runes) <= maxLength {
		return summary
	}
	cut := -1
	for i, r := range runes {
		if i > maxLength {
			break
		}
		if r == '。' {
			cut = i
		}
	}
	if cut > int(float64(maxLength)*0.7) {
		return string(runes[:cut+1])
	}
	return string(runes[:maxLength-3]) + "..."
}

func lenCompatList(value any) int {
	switch v := value.(type) {
	case []any:
		return len(v)
	case []map[string]any:
		return len(v)
	default:
		return 0
	}
}
