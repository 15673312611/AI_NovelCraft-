package handlers

import (
	"net/http"
	"novel-backend-go/internal/http/middleware"
	"novel-backend-go/internal/service"
	"strings"

	"github.com/gin-gonic/gin"
)

func (h *CompatHandler) AIText(c *gin.Context) {
	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	path := c.Request.URL.Path
	if strings.Contains(path, "polish-selection") && strings.TrimSpace(firstPayloadText(payload, "selection", "selectedText")) == "" {
		resultError(c, "待润色片段不能为空")
		return
	}
	if strings.Contains(path, "proofread") && strings.TrimSpace(firstPayloadText(payload, "content")) == "" {
		resultError(c, "内容不能为空")
		return
	}
	if strings.Contains(path, "generate-novel-creation-field") {
		field := strings.TrimSpace(asString(payload["field"]))
		if field != "title" && field != "description" {
			resultError(c, "生成字段无效，仅支持 title 或 description")
			return
		}
	}
	prompt := buildAIPrompt(path, payload)
	if generatorPrompt := h.generatorPrompt(payload); generatorPrompt != "" {
		prompt = generatorPrompt + "\n\n【用户任务】\n" + prompt
	}
	if strings.Contains(path, "polish-selection") || strings.Contains(path, "proofread") {
		var contextErr error
		prompt, contextErr = h.taskStoryPrompt(c, payload, prompt)
		if contextErr != nil {
			if !c.Writer.Written() {
				resultError(c, contextErr.Error())
			}
			return
		}
	}
	if strings.TrimSpace(prompt) == "" {
		resultError(c, "内容不能为空")
		return
	}
	maxTokens := optionalInt(payload["maxTokens"])
	temperature := optionalFloat(payload["temperature"])
	var proofreadItems []map[string]any
	var validate func(string) error
	if strings.Contains(path, "proofread") {
		validate = func(raw string) error {
			var err error
			proofreadItems, err = parseAIJSONObjectArray(raw)
			return err
		}
	}
	result, err := h.services.AI.CallWithValidation(c.Request.Context(), middleware.CurrentUserID(c), prompt, requestedModel(payload), aiRequestConfig(payload), maxTokens, temperature, aiTaskName(path), validate)
	if err != nil {
		resultError(c, result.ErrorMessage)
		return
	}
	data := gin.H{"content": result.Content, "value": result.Content, "modelId": result.ModelID, "cost": result.Cost}
	if strings.Contains(path, "polish-selection") {
		data["polishedContent"] = result.Content
	}
	if strings.Contains(path, "proofread") {
		content := firstPayloadText(payload, "content", "chapterContent")
		errors := normalizeProofreadErrors(proofreadItems, content)
		data["errors"] = errors
		data["errorCount"] = len(errors)
	}
	if strings.Contains(path, "generate-novel-creation-field") {
		data["field"] = valueOr(asString(payload["field"]), "description")
	}
	resultSuccess(c, data)
}

func (h *CompatHandler) GenerateChapterTitles(c *gin.Context) {
	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	content := asString(payload["content"])
	if strings.TrimSpace(content) == "" {
		resultError(c, "章节内容不能为空")
		return
	}
	prompt := "请为下面这一章节内容创作 5 个高质量的中文标题。只返回标题列表，每行一个标题。\n\n" + truncateRunes(content, 1500)
	result, err := h.services.AI.CallWithConfig(c.Request.Context(), middleware.CurrentUserID(c), prompt, requestedModel(payload), aiRequestConfig(payload), optionalInt(payload["maxTokens"]), nil, "generate_chapter_titles")
	if err != nil {
		resultError(c, "AI章节取名失败: "+result.ErrorMessage)
		return
	}
	titles := parseTitleLines(result.Content)
	resultSuccess(c, gin.H{"titles": titles, "count": len(titles)})
}

func (h *CompatHandler) SmartSuggestions(c *gin.Context) {
	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	content := firstPayloadText(payload, "content", "chapterContent")
	if strings.TrimSpace(content) == "" {
		resultError(c, "内容不能为空")
		return
	}
	prompt := "你是一名资深网络小说编辑。请诊断下面文本并只返回 JSON 数组，每项包含 type、action、original、suggested、position、length、context、reason、severity。type 只能是 grammar/logic/redundant/improvement/inconsistency/style，action 只能是 replace/delete/insert，severity 只能是 high/medium/low。如果没有建议返回 []。\n\n【待诊断文本】\n" + content
	prompt, contextErr := h.taskStoryPrompt(c, payload, prompt)
	if contextErr != nil {
		if !c.Writer.Written() {
			resultError(c, contextErr.Error())
		}
		return
	}
	var items []map[string]any
	result, err := h.services.AI.CallWithValidation(c.Request.Context(), middleware.CurrentUserID(c), prompt, requestedModel(payload), aiRequestConfig(payload), optionalInt(payload["maxTokens"]), nil, "smart_suggestions", func(raw string) error {
		var err error
		items, err = parseAIJSONObjectArray(raw)
		return err
	})
	if err != nil {
		resultError(c, "AI智能建议失败: "+result.ErrorMessage)
		return
	}
	suggestions := normalizeSmartSuggestions(items, content)
	resultSuccess(c, gin.H{"suggestions": suggestions, "total": len(suggestions), "content": result.Content})
}

func (h *CompatHandler) AIStream(c *gin.Context) {
	setSSEHeaders(c)
	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	path := c.Request.URL.Path
	if strings.Contains(path, "write-chapter-stream") {
		novelID := paramInt64(c, "novelId")
		through, err := h.services.ImportedMemoryThrough(novelID)
		if err != nil || through > 0 {
			message := "导入小说请使用写作工作台同步故事记忆并续写"
			if err != nil {
				message = "无法检查故事记忆状态，请稍后重试"
			}
			writeSSE(c, "error", gin.H{"message": message})
			c.Writer.Flush()
			return
		}
	}
	switch {
	case strings.Contains(path, "outline/generate-stream"):
		h.outlineGenerateStream(c, payload)
		return
	case strings.Contains(path, "outline/optimize-stream"):
		h.outlineOptimizeStream(c, payload)
		return
	case strings.Contains(path, "optimize-outline-stream"):
		h.volumeOptimizeOutlineStream(c, payload)
		return
	case strings.Contains(path, "current-blueprint-stream"):
		h.currentVolumeBlueprintStream(c, payload)
		return
	case strings.Contains(path, "agentic/generate-chapters-stream"):
		h.agenticGenerateChaptersStream(c, payload)
		return
	case strings.Contains(path, "continue-chapter-stream"):
		h.continueChapterStream(c, payload)
		return
	}
	prompt := buildAIPrompt(c.Request.URL.Path, payload)
	category, key := "", ""
	traceMode := "normal"
	if strings.Contains(path, "remove-trace") {
		var modeErr error
		traceMode, modeErr = traceRemovalMode(payload)
		if modeErr != nil || strings.TrimSpace(firstPayloadText(payload, "content", "chapterContent")) == "" {
			reason := "待消痕文本不能为空"
			if modeErr != nil {
				reason = modeErr.Error()
			}
			writeSSE(c, "error", gin.H{"message": reason})
			c.Writer.Flush()
			return
		}
		category, key = "remove", "editing.trace_removal.system"
		if traceMode == "strong" {
			category, key = "remove_strong", "editing.trace_removal.strong.v1"
		}
	}
	if strings.Contains(path, "review-manuscript") {
		category, key = "review", "editing.manuscript_review.system"
	}
	if category != "" {
		template, err := taskTemplateContentForUser(h.services, pickCompatInt64(payload["taskPromptTemplateId"], 0), middleware.CurrentUserID(c), category, key)
		if err != nil {
			writeSSE(c, "error", gin.H{"message": err.Error()})
			c.Writer.Flush()
			return
		}
		if strings.TrimSpace(template) != "" {
			prompt = renderPromptTemplate(template, map[string]any{}) + "\n\n【待处理文本】\n" + firstPayloadText(payload, "content", "chapterContent")
		}
		if strings.Contains(path, "remove-trace") {
			if strings.TrimSpace(template) == "" {
				if traceMode == "strong" {
					template = service.DefaultTraceRemovalStrongPrompt()
				} else {
					template = "请对下面文本进行去 AI 味改写，使表达自然，保留事实和剧情，只输出完整改写正文。"
				}
			}
			if traceMode == "strong" {
				h.strongTraceRemovalStream(c, payload, template)
				return
			}
			prompt, err = buildTraceRemovalPrompt(renderPromptTemplate(template, map[string]any{}), firstPayloadText(payload, "content", "chapterContent"), traceMode)
			if err != nil {
				writeSSE(c, "error", gin.H{"message": err.Error()})
				c.Writer.Flush()
				return
			}
		}
	}

	if generatorPrompt := h.generatorPrompt(payload); generatorPrompt != "" {
		prompt = generatorPrompt + "\n\n【用户任务】\n" + prompt
	}
	if strings.Contains(path, "review-manuscript") || strings.Contains(path, "remove-trace") || strings.Contains(path, "rewrite/stream") {
		var contextErr error
		prompt, contextErr = h.taskStoryPrompt(c, payload, prompt)
		if contextErr != nil {
			if !c.Writer.Written() {
				writeSSE(c, "error", gin.H{"message": contextErr.Error()})
				c.Writer.Flush()
			}
			return
		}
	}
	if strings.TrimSpace(prompt) == "" {
		writeSSE(c, "error", gin.H{"message": "内容不能为空"})
		c.Writer.Flush()
		return
	}
	isChatStream := strings.Contains(c.Request.URL.Path, "chat-stream")
	modelID := requestedModel(payload)
	// 强力消痕使用后台专用模型，避免用户请求中的模型选择绕过后台配置。
	if traceMode == "strong" {
		configured := h.services.AI.SystemConfig("ai_route.trace_removal_strong.primary_model", "")
		modelID = traceRemovalModelOverride(traceMode, configured, modelID)
		if strings.TrimSpace(configured) != "" {
			payload["model"] = modelID
		}
	}
	taskName := aiTaskName(c.Request.URL.Path)
	if traceMode == "strong" {
		taskName = "trace_removal_strong"
	}
	_, err := h.services.AI.StreamWithConfig(c.Request.Context(), middleware.CurrentUserID(c), prompt, modelID, aiRequestConfig(payload), optionalInt(payload["maxTokens"]), optionalFloat(payload["temperature"]), taskName, func(chunk string) error {
		if isChatStream {
			writeSSEData(c, gin.H{"choices": []gin.H{{"delta": gin.H{"content": chunk}}}})
		} else {
			writeSSE(c, "message", gin.H{"content": chunk})
		}
		c.Writer.Flush()
		return nil
	})
	if err != nil {
		writeSSE(c, "error", gin.H{"message": err.Error()})
		c.Writer.Flush()
		return
	}
	_, _ = c.Writer.WriteString("data: [DONE]\n\n")
	c.Writer.Flush()
}

func traceRemovalModelOverride(mode, configured, requested string) string {
	if mode == "strong" {
		if model := strings.TrimSpace(configured); model != "" {
			return model
		}
	}
	return requested
}

// generatorPrompt resolves the prompt stored with the toolbox card. Editing
// it in admin therefore takes effect for every client without a new build.
func (h *CompatHandler) generatorPrompt(payload map[string]any) string {
	if h == nil || h.services == nil || h.services.DB == nil || h.services.Schema == nil || !h.services.Schema.TableExists("ai_generator") {
		return ""
	}
	id := pickCompatInt64(payload["generatorId"], 0)
	if id <= 0 {
		return ""
	}
	var prompt string
	_ = h.services.DB.Raw(`SELECT COALESCE(prompt, '') FROM ai_generator WHERE id = ? AND status = 1 LIMIT 1`, id).Scan(&prompt).Error
	return strings.TrimSpace(prompt)
}

func (h *CompatHandler) AIHistoryList(c *gin.Context) {
	novelID := paramInt64(c, "novelId")
	if !requireNovelOwner(c, h.services, novelID) {
		return
	}
	rows := make([]map[string]any, 0)
	if h.services.Schema.TableExists("ai_conversations") {
		if err := h.services.DB.Raw(`
			SELECT id, novel_id AS novelId, document_id AS documentId, generator_id AS generatorId,
			       assistant_message AS assistantMessage, COALESCE(word_count, 0) AS wordCount, created_at AS createdAt
			FROM ai_conversations
			WHERE novel_id = ?
			ORDER BY created_at DESC, id DESC
		`, novelID).Scan(&rows).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": err.Error()})
			return
		}
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": rows})
}

func (h *CompatHandler) AIHistoryDelete(c *gin.Context) {
	id := paramInt64(c, "id")
	userID := middleware.CurrentUserID(c)
	var ownedCount int64
	ownerWhere, ownerArgs := h.compatNovelOwnerWhere("n.", userID)
	if err := h.services.DB.Raw(`
		SELECT COUNT(*)
		FROM ai_conversations ac
		JOIN novels n ON n.id = ac.novel_id
		WHERE ac.id = ? AND `+ownerWhere, append([]any{id}, ownerArgs...)...).Scan(&ownedCount).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": err.Error()})
		return
	}
	if ownedCount == 0 {
		c.JSON(http.StatusForbidden, gin.H{"success": false, "message": "无权限删除该对话记录"})
		return
	}
	if err := h.services.DB.Exec(`DELETE FROM ai_conversations WHERE id = ?`, id).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "Conversation deleted successfully"})
}

func (h *CompatHandler) AIHistoryClear(c *gin.Context) {
	novelID := paramInt64(c, "novelId")
	if !h.ensureNovelOwner(c, novelID, middleware.CurrentUserID(c)) {
		return
	}
	if err := h.services.DB.Exec(`DELETE FROM ai_conversations WHERE novel_id = ?`, novelID).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "Conversation history cleared"})
}
