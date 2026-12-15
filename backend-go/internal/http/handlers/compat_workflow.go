package handlers

import (
	"context"
	"fmt"
	"net/http"
	"novel-backend-go/internal/http/middleware"
	"novel-backend-go/internal/http/response"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func (h *CompatHandler) VolumeNextGuidance(c *gin.Context) {
	if !requireVolumeOwner(c, h.services, paramInt64(c, "volumeId")) {
		return
	}
	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	prompt := "请基于当前卷设定和已写内容，给出下一章写作指导，包含剧情目标、人物行动、冲突推进和注意事项。\n\n" + buildContentContext(payload)
	result, err := h.services.AI.CallWithConfig(c.Request.Context(), middleware.CurrentUserID(c), prompt, requestedModel(payload), aiRequestConfig(payload), generationMaxTokens(payload), nil, "volume_next_guidance")
	if err != nil {
		resultError(c, "生成失败: "+result.ErrorMessage)
		return
	}
	resultSuccess(c, gin.H{"guidance": result.Content, "content": result.Content})
}

func (h *CompatHandler) NovelCraftDialogue(c *gin.Context) {
	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	novelID := paramInt64(c, "novelId")
	if novelID > 0 && h.services.Schema.TableExists("novels") {
		if !requireNovelOwner(c, h.services, novelID) {
			return
		}
	}
	userMessage := firstPayloadText(payload, "userMessage", "message", "content")
	if strings.TrimSpace(userMessage) == "" {
		resultError(c, "对话内容不能为空")
		return
	}
	prompt := "你是小说创作顾问。请根据用户问题和小说上下文进行对话式回答，提供具体创作建议。\n\n" + buildContentContext(payload)
	result, err := h.services.AI.CallWithConfig(c.Request.Context(), middleware.CurrentUserID(c), prompt, requestedModel(payload), aiRequestConfig(payload), optionalInt(payload["maxTokens"]), optionalFloat(payload["temperature"]), "novel_craft_dialogue")
	if err != nil {
		resultError(c, "对话失败: "+result.ErrorMessage)
		return
	}
	resultSuccess(c, gin.H{
		"userMessage":    userMessage,
		"aiResponse":     result.Content,
		"response":       result.Content,
		"aiMessage":      result.Content,
		"message":        result.Content,
		"reply":          result.Content,
		"content":        result.Content,
		"context":        "intelligent_dialogue",
		"actionRequired": parseTitleLines(result.Content),
		"timestamp":      time.Now(),
	})
}

func (h *CompatHandler) AsyncTaskCreate(c *gin.Context) {
	taskID := fmt.Sprintf("go-task-%d", time.Now().UnixNano())
	response.JSON(c, http.StatusOK, gin.H{"taskId": taskID, "status": "pending"})
}

func (h *CompatHandler) AsyncTaskStatus(c *gin.Context) {
	response.JSON(c, http.StatusOK, gin.H{"taskId": c.Param("taskId"), "status": "completed", "progress": 100, "result": gin.H{}})
}

func (h *CompatHandler) ShortStoryCreate(c *gin.Context) {
	h.workflowCreate(c, "short_novels", "title")
}

func (h *CompatHandler) ShortStoryList(c *gin.Context) {
	h.workflowList(c, "short_novels", "user_id")
}

func (h *CompatHandler) ShortStoryGet(c *gin.Context) {
	h.workflowGet(c, "short_novels")
}

func (h *CompatHandler) ShortStoryChapters(c *gin.Context) {
	h.workflowChildList(c, h.shortChapterTable(), "novel_id")
}

func (h *CompatHandler) ShortStoryLogs(c *gin.Context) {
	h.workflowLogs(c, "workflow_logs", "novel_id", "")
}

func (h *CompatHandler) ShortStoryAction(c *gin.Context) {
	if strings.HasSuffix(c.Request.URL.Path, "/config") {
		h.workflowUpdateConfig(c, "short_novels", false)
		return
	}
	id := paramInt64(c, "id")
	if !requireWorkflowOwner(c, h.services, "short_novels", id) {
		return
	}
	if strings.HasSuffix(c.Request.URL.Path, "/start") {
		h.startCreativeWorkflow(c, "short_novels", id)
		return
	}
	if strings.Contains(c.Request.URL.Path, "/retry/") {
		h.retryShortStoryChapter(c)
		return
	}
	h.workflowStatus(c, "short_novels")
}

func (h *CompatHandler) ShortStoryWorkflowState(c *gin.Context) {
	id := paramInt64(c, "id")
	if !requireWorkflowOwner(c, h.services, "short_novels", id) {
		return
	}
	novel := map[string]any{}
	_ = h.services.DB.Raw(`SELECT * FROM short_novels WHERE id = ?`, id).Scan(&novel).Error
	chapters := h.workflowRows(h.shortChapterTable(), "novel_id", id, "chapter_number ASC")
	chapterCount := pickCompatInt(novel["chapter_count"], len(chapters))
	steps := buildShortWorkflowSteps(novel, chapters, chapterCount)
	c.JSON(http.StatusOK, gin.H{
		"novelId":        id,
		"status":         valueOr(asString(novel["status"]), "DRAFT"),
		"activeStep":     novel["active_step"],
		"chapterCount":   chapterCount,
		"currentChapter": pickCompatInt(novel["current_chapter"], 0),
		"steps":          steps,
	})
}

func (h *CompatHandler) ShortStoryUpdateChapter(c *gin.Context) {
	id := paramInt64(c, "id")
	if !requireWorkflowOwner(c, h.services, "short_novels", id) {
		return
	}
	chapterNumber := paramInt64(c, "chapterNumber")
	var payload struct {
		Content string `json:"content"`
	}
	_ = c.ShouldBindJSON(&payload)
	table := h.shortChapterTable()
	_ = h.services.DB.Table(table).Where("novel_id = ? AND chapter_number = ?", id, chapterNumber).Updates(map[string]any{"content": payload.Content, "word_count": len([]rune(payload.Content)), "updated_at": time.Now()}).Error
	rows := make([]map[string]any, 0)
	_ = h.services.DB.Raw(`SELECT * FROM `+table+` WHERE novel_id = ? AND chapter_number = ?`, id, chapterNumber).Scan(&rows).Error
	if len(rows) > 0 {
		addCamelAliases(rows[0])
		c.JSON(http.StatusOK, rows[0])
		return
	}
	c.JSON(http.StatusOK, gin.H{})
}

func (h *CompatHandler) VideoScriptCreate(c *gin.Context) {
	h.workflowCreate(c, "video_scripts", "title")
}

func (h *CompatHandler) VideoScriptList(c *gin.Context) {
	h.workflowList(c, "video_scripts", "user_id")
}

func (h *CompatHandler) VideoScriptGet(c *gin.Context) {
	h.workflowGet(c, "video_scripts")
}

func (h *CompatHandler) VideoScriptEpisodes(c *gin.Context) {
	h.workflowChildList(c, "video_script_episodes", "script_id")
}

func (h *CompatHandler) VideoScriptLogs(c *gin.Context) {
	h.workflowLogs(c, "video_script_logs", "script_id", "episode_number")
}

func (h *CompatHandler) VideoScriptAction(c *gin.Context) {
	if strings.HasSuffix(c.Request.URL.Path, "/config") {
		h.workflowUpdateConfig(c, "video_scripts", true)
		return
	}
	id := paramInt64(c, "id")
	if !requireWorkflowOwner(c, h.services, "video_scripts", id) {
		return
	}
	if strings.HasSuffix(c.Request.URL.Path, "/start") {
		h.startCreativeWorkflow(c, "video_scripts", id)
		return
	}
	if strings.Contains(c.Request.URL.Path, "/retry/") {
		h.retryVideoEpisode(c)
		return
	}
	h.workflowStatus(c, "video_scripts")
}

func (h *CompatHandler) VideoScriptWorkflowState(c *gin.Context) {
	id := paramInt64(c, "id")
	if !requireWorkflowOwner(c, h.services, "video_scripts", id) {
		return
	}
	script := map[string]any{}
	_ = h.services.DB.Raw(`SELECT * FROM video_scripts WHERE id = ?`, id).Scan(&script).Error
	episodes := h.workflowRows("video_script_episodes", "script_id", id, "episode_number ASC")
	episodeCount := pickCompatInt(script["episode_count"], len(episodes))
	c.JSON(http.StatusOK, gin.H{
		"scriptId":       id,
		"status":         valueOr(asString(script["status"]), "DRAFT"),
		"activeStep":     script["active_step"],
		"episodeCount":   episodeCount,
		"currentEpisode": pickCompatInt(script["current_episode"], 0),
		"steps":          buildVideoWorkflowSteps(script, episodes, episodeCount),
	})
}

func (h *CompatHandler) VideoScriptUpdateEpisode(c *gin.Context) {
	id := paramInt64(c, "id")
	if !requireWorkflowOwner(c, h.services, "video_scripts", id) {
		return
	}
	episodeNumber := paramInt64(c, "episodeNumber")
	var payload struct {
		Content string `json:"content"`
	}
	_ = c.ShouldBindJSON(&payload)
	_ = h.services.DB.Table("video_script_episodes").Where("script_id = ? AND episode_number = ?", id, episodeNumber).Updates(map[string]any{"content": payload.Content, "word_count": len([]rune(payload.Content)), "updated_at": time.Now()}).Error
	rows := make([]map[string]any, 0)
	_ = h.services.DB.Raw(`SELECT * FROM video_script_episodes WHERE script_id = ? AND episode_number = ?`, id, episodeNumber).Scan(&rows).Error
	if len(rows) > 0 {
		addCamelAliases(rows[0])
		c.JSON(http.StatusOK, rows[0])
		return
	}
	c.JSON(http.StatusOK, gin.H{})
}

func (h *CompatHandler) workflowCreate(c *gin.Context, table, titleColumn string) {
	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	if payload == nil {
		payload = map[string]any{}
	}
	record := map[string]any{"user_id": middleware.CurrentUserID(c), "status": "DRAFT", "created_at": time.Now(), "updated_at": time.Now()}
	for key, value := range payload {
		record[toSnake(key)] = value
	}
	h.applyWorkflowDefaults(table, record, payload)
	if table == "short_novels" && pickCompatInt(record["chapter_count"], 10) > maxWorkflowItemCount {
		response.Error(c, http.StatusBadRequest, fmt.Sprintf("chapterCount 不能超过 %d", maxWorkflowItemCount))
		return
	}
	if table == "video_scripts" && pickCompatInt(record["episode_count"], 10) > maxWorkflowItemCount {
		response.Error(c, http.StatusBadRequest, fmt.Sprintf("episodeCount 不能超过 %d", maxWorkflowItemCount))
		return
	}
	if _, ok := record[titleColumn]; !ok {
		record[titleColumn] = valueOr(asString(payload["title"]), "未命名")
	}
	if h.services.Schema.TableExists(table) {
		h.filterExistingColumns(table, record)
		id, err := createWithLastInsertID(h.services, table, record)
		if err != nil {
			response.Error(c, http.StatusBadRequest, err.Error())
			return
		}
		c.Params = append(c.Params, gin.Param{Key: "id", Value: strconv.FormatInt(id, 10)})
		h.workflowGet(c, table)
		return
	}
	c.JSON(http.StatusOK, record)
}

func (h *CompatHandler) filterExistingColumns(table string, record map[string]any) {
	for key := range record {
		if !h.services.Schema.ColumnExists(table, key) {
			delete(record, key)
		}
	}
}

func (h *CompatHandler) compatColumnExpr(table, column, fallback, alias string) string {
	if h.services.Schema.ColumnExists(table, column) {
		return "COALESCE(" + column + ", " + fallback + ") AS " + alias
	}
	return fallback + " AS " + alias
}

func (h *CompatHandler) compatNovelOwnerExpr(prefix string) string {
	hasCreatedBy := h.services.Schema.ColumnExists("novels", "created_by")
	hasAuthorID := h.services.Schema.ColumnExists("novels", "author_id")
	switch {
	case hasCreatedBy && hasAuthorID:
		return "COALESCE(" + prefix + "created_by, " + prefix + "author_id)"
	case hasCreatedBy:
		return prefix + "created_by"
	case hasAuthorID:
		return prefix + "author_id"
	default:
		return "0"
	}
}

func (h *CompatHandler) compatNovelOwnerWhere(prefix string, userID int64) (string, []any) {
	hasCreatedBy := h.services.Schema.ColumnExists("novels", "created_by")
	hasAuthorID := h.services.Schema.ColumnExists("novels", "author_id")
	switch {
	case hasCreatedBy && hasAuthorID:
		return "(" + prefix + "created_by = ? OR " + prefix + "author_id = ?)", []any{userID, userID}
	case hasCreatedBy:
		return prefix + "created_by = ?", []any{userID}
	case hasAuthorID:
		return prefix + "author_id = ?", []any{userID}
	default:
		return "0 = 1", nil
	}
}

func (h *CompatHandler) workflowList(c *gin.Context, table, userColumn string) {
	rows := make([]map[string]any, 0)
	if h.services.Schema.TableExists(table) {
		_ = h.services.DB.Raw(`SELECT * FROM `+table+` WHERE `+userColumn+` = ? ORDER BY id DESC`, middleware.CurrentUserID(c)).Scan(&rows).Error
	}
	addCamelAliasesToRows(rows)
	c.JSON(http.StatusOK, rows)
}

func (h *CompatHandler) workflowGet(c *gin.Context, table string) {
	id := paramInt64(c, "id")
	if !requireWorkflowOwner(c, h.services, table, id) {
		return
	}
	rows := make([]map[string]any, 0)
	if h.services.Schema.TableExists(table) {
		_ = h.services.DB.Raw(`SELECT * FROM `+table+` WHERE id = ?`, id).Scan(&rows).Error
	}
	if len(rows) == 0 {
		response.Error(c, http.StatusNotFound, "资源不存在")
		return
	}
	addCamelAliases(rows[0])
	c.JSON(http.StatusOK, rows[0])
}

func (h *CompatHandler) workflowChildList(c *gin.Context, table, foreignKey string) {
	id := paramInt64(c, "id")
	parentTable := "short_novels"
	if foreignKey == "script_id" {
		parentTable = "video_scripts"
	}
	if !requireWorkflowOwner(c, h.services, parentTable, id) {
		return
	}
	rows := make([]map[string]any, 0)
	if h.services.Schema.TableExists(table) {
		_ = h.services.DB.Raw(`SELECT * FROM `+table+` WHERE `+foreignKey+` = ? ORDER BY id ASC`, id).Scan(&rows).Error
	}
	addCamelAliasesToRows(rows)
	c.JSON(http.StatusOK, rows)
}

func (h *CompatHandler) workflowLogs(c *gin.Context, table, foreignKey, episodeColumn string) {
	id := paramInt64(c, "id")
	parentTable := "short_novels"
	if foreignKey == "script_id" {
		parentTable = "video_scripts"
	}
	if !requireWorkflowOwner(c, h.services, parentTable, id) {
		return
	}
	rows := make([]map[string]any, 0)
	if h.services.Schema.TableExists(table) {
		limit := pickCompatInt(c.Query("size"), 50)
		if limit <= 0 {
			limit = 50
		}
		if limit > 200 {
			limit = 200
		}
		if episodeColumn != "" && strings.TrimSpace(c.Query("episodeNumber")) != "" {
			episodeNumber := pickCompatInt(c.Query("episodeNumber"), 0)
			_ = h.services.DB.Raw(`SELECT * FROM `+table+` WHERE `+foreignKey+` = ? AND `+episodeColumn+` = ? ORDER BY created_at DESC, id DESC LIMIT ?`, id, episodeNumber, limit).Scan(&rows).Error
		} else {
			_ = h.services.DB.Raw(`SELECT * FROM `+table+` WHERE `+foreignKey+` = ? ORDER BY created_at DESC, id DESC LIMIT ?`, id, limit).Scan(&rows).Error
		}
	}
	addCamelAliasesToRows(rows)
	c.JSON(http.StatusOK, rows)
}

func (h *CompatHandler) applyWorkflowDefaults(table string, record map[string]any, payload map[string]any) {
	switch table {
	case "short_novels":
		targetWords := pickCompatInt(record["target_words"], 30000)
		chapterCount := pickCompatInt(record["chapter_count"], 10)
		if chapterCount <= 0 {
			chapterCount = 10
		}
		record["target_words"] = targetWords
		record["chapter_count"] = chapterCount
		record["words_per_chapter"] = targetWords / chapterCount
		record["current_chapter"] = pickCompatInt(record["current_chapter"], 0)
		record["current_retry_count"] = pickCompatInt(record["current_retry_count"], 0)
		record["max_retry_per_chapter"] = pickCompatInt(record["max_retry_per_chapter"], 3)
		record["min_pass_score"] = pickCompatInt(record["min_pass_score"], 7)
		record["enable_outline_update"] = boolDefault(record["enable_outline_update"], true)
		record["total_words"] = pickCompatInt(record["total_words"], 0)
		if modelID := firstPayloadText(payload, "modelId", "model_id"); modelID != "" {
			record["workflow_config"] = jsonString(map[string]any{"modelId": modelID}, "{}")
		}
	case "video_scripts":
		targetSeconds := pickCompatInt(record["target_seconds"], 60)
		sceneCount := pickCompatInt(record["scene_count"], 0)
		if sceneCount <= 0 {
			sceneCount = (targetSeconds + 2) / 3
			if sceneCount < 10 {
				sceneCount = 10
			}
		}
		record["target_seconds"] = targetSeconds
		record["mode"] = valueOr(asString(record["mode"]), "HALF_NARRATION")
		record["script_format"] = normalizeScriptFormat(asString(record["script_format"]))
		record["scene_count"] = sceneCount
		record["episode_count"] = pickCompatInt(record["episode_count"], 10)
		record["current_episode"] = pickCompatInt(record["current_episode"], 0)
		record["current_retry_count"] = pickCompatInt(record["current_retry_count"], 0)
		record["max_retry_per_episode"] = pickCompatInt(record["max_retry_per_episode"], 3)
		record["min_pass_score"] = pickCompatInt(record["min_pass_score"], 7)
		record["enable_outline_update"] = boolDefault(record["enable_outline_update"], true)
		if modelID := firstPayloadText(payload, "modelId", "model_id"); modelID != "" {
			record["workflow_config"] = jsonString(map[string]any{"modelId": modelID}, "{}")
		}
	}
}

func (h *CompatHandler) workflowUpdateConfig(c *gin.Context, table string, allowScriptFormat bool) {
	id := paramInt64(c, "id")
	if !requireWorkflowOwner(c, h.services, table, id) {
		return
	}
	row := map[string]any{}
	_ = h.services.DB.Raw(`SELECT * FROM `+table+` WHERE id = ? LIMIT 1`, id).Scan(&row).Error
	if len(row) == 0 {
		response.Error(c, http.StatusNotFound, "资源不存在")
		return
	}
	status := asString(row["status"])
	if status != "DRAFT" && status != "WORKFLOW_PAUSED" {
		response.Error(c, http.StatusBadRequest, "只能在未启动或已暂停状态下修改配置")
		return
	}
	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	updates := map[string]any{"updated_at": time.Now()}
	if modelID := firstPayloadText(payload, "modelId", "model_id"); modelID != "" {
		updates["workflow_config"] = jsonString(map[string]any{"modelId": modelID}, "{}")
	}
	if allowScriptFormat {
		if format := firstPayloadText(payload, "scriptFormat", "script_format"); format != "" {
			updates["script_format"] = normalizeScriptFormat(format)
		}
	}
	if len(updates) > 1 {
		_ = h.services.DB.Table(table).Where("id = ?", id).Updates(updates).Error
	}
	c.Status(http.StatusOK)
}

func normalizeScriptFormat(format string) string {
	value := strings.ToUpper(strings.TrimSpace(format))
	if value != "SCENE" && value != "STORYBOARD" && value != "NARRATION" {
		return "STORYBOARD"
	}
	return value
}

func boolDefault(value any, fallback bool) bool {
	switch typed := value.(type) {
	case bool:
		return typed
	case int:
		return typed != 0
	case int64:
		return typed != 0
	case float64:
		return typed != 0
	case string:
		text := strings.TrimSpace(strings.ToLower(typed))
		if text == "" {
			return fallback
		}
		return text == "true" || text == "1" || text == "yes"
	default:
		return fallback
	}
}

func addCamelAliasesToRows(rows []map[string]any) {
	for _, row := range rows {
		addCamelAliases(row)
	}
}

func normalizeBoolFields(rows []map[string]any, fields ...string) {
	for _, row := range rows {
		for _, field := range fields {
			if value, exists := row[field]; exists {
				row[field] = boolValue(value, false)
			}
		}
	}
}

func addCamelAliases(row map[string]any) {
	if row["status"] == "WORKFLOW_QUEUED" {
		row["status"] = "WORKFLOW_RUNNING"
	}
	for key, value := range row {
		camel := snakeToLowerCamel(key)
		if camel != key {
			if _, exists := row[camel]; !exists {
				row[camel] = value
			}
		}
	}
}

func snakeToLowerCamel(value string) string {
	if !strings.Contains(value, "_") {
		return value
	}
	parts := strings.Split(value, "_")
	if len(parts) == 0 {
		return value
	}
	var builder strings.Builder
	builder.WriteString(parts[0])
	for _, part := range parts[1:] {
		if part == "" {
			continue
		}
		builder.WriteString(strings.ToUpper(part[:1]))
		if len(part) > 1 {
			builder.WriteString(part[1:])
		}
	}
	return builder.String()
}

func (h *CompatHandler) runShortStoryWorkflowCore(ctx context.Context, id, userID int64, novel map[string]any) error {
	modelID := workflowModelID(novel)
	setting, outline, hooks, err := h.prepareCreativeWorkflow(ctx, userID, "short_novels", id, novel, modelID, "story_setting", "短篇小说", "故事设定", "章")
	if err != nil {
		return err
	}
	chapterCount := pickCompatInt(novel["chapter_count"], 10)
	if chapterCount > maxWorkflowItemCount {
		return fmt.Errorf("章节不能超过 %d", maxWorkflowItemCount)
	}
	table := h.shortChapterTable()
	if err := h.ensureShortWorkflowChapters(ctx, id, chapterCount, hooks); err != nil {
		return err
	}
	startChapter := pickCompatInt(novel["current_chapter"], 0) + 1
	if startChapter < 1 {
		startChapter = 1
	}
	for i := startChapter; i <= chapterCount; i++ {
		previousContent := h.workflowPreviousContent(table, "novel_id", id, "chapter_number", i, "analysis_result")
		brief := h.workflowBrief(table, "novel_id", id, "chapter_number", i, hooks)
		task := chapterWritingTask(novel, i, chapterCount)
		task.setting, task.outline, task.previous, task.brief = setting, outline, previousContent, brief
		content, err := h.writeAndReview(ctx, id, userID, novel, i, task, false)
		if err != nil {
			return err
		}

		if err := h.updateRunningWorkflow(ctx, "short_novels", id, map[string]any{"active_step": fmt.Sprintf("CHAPTER_%d_ANALYZE", i), "updated_at": time.Now()}); err != nil {
			return err
		}
		analysis, err := h.callWorkflowJSON(ctx, userID, "short_story_chapter_analyze", modelID, fmt.Sprintf("请分析短篇小说第%d章，输出JSON：{\"chapterSummary\":\"本章摘要\",\"needOutlineUpdate\":false,\"outlineUpdateSuggestion\":\"\",\"needHookUpdate\":false,\"hookUpdateGuidance\":\"\"}。\n\n故事设定：%s\n\n大纲：%s\n\n正文：\n%s", i, setting, outline, content))
		if err != nil {
			return err
		}
		if err := h.updateRunningWorkflow(ctx, "short_novels", id, map[string]any{"active_step": fmt.Sprintf("CHAPTER_%d_DECIDE", i), "updated_at": time.Now()}); err != nil {
			return err
		}
		if boolFromAny(analysis["needOutlineUpdate"]) && boolDefault(novel["enable_outline_update"], true) {
			outline, err = h.callWorkflowText(ctx, userID, "short_story_outline_update", modelID, "请根据本章内容和建议更新短篇小说大纲。\n\n原大纲：\n"+outline+"\n\n建议：\n"+firstPayloadText(analysis, "outlineUpdateSuggestion")+"\n\n本章正文：\n"+content)
			if err != nil {
				return err
			}
			if err := h.updateRunningWorkflow(ctx, "short_novels", id, map[string]any{"outline": outline}); err != nil {
				return err
			}
		}
		if boolFromAny(analysis["needHookUpdate"]) && i < chapterCount {
			if err := h.updateShortFutureHooks(ctx, userID, id, i+1, chapterCount, modelID, firstPayloadText(analysis, "hookUpdateGuidance")); err != nil {
				return err
			}
		}
		if err := h.services.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if err := updateRunningWorkflow(tx, "short_novels", id, map[string]any{"active_step": fmt.Sprintf("CHAPTER_%d_COMMIT", i), "current_chapter": i}); err != nil {
				return err
			}
			return tx.Table(table).Where("novel_id = ? AND chapter_number = ?", id, i).
				Updates(map[string]any{"analysis_result": jsonString(analysis, "{}"), "status": "COMPLETED", "updated_at": time.Now()}).Error
		}); err != nil {
			return err
		}
		h.insertWorkflowLog("workflow_logs", map[string]any{"novel_id": id, "chapter_number": i, "type": "SUCCESS", "content": "第" + strconv.Itoa(i) + "章完成"})
	}
	return h.finishCreativeWorkflow(ctx, "short_novels", id, table, "novel_id")
}

func (h *CompatHandler) retryShortStoryChapter(c *gin.Context) {
	h.retryCreativeWorkflowItem(c, "short_novels", h.shortChapterTable(), "novel_id", "chapter_number", "current_chapter", "chapterNumber", "CHAPTER")
}

func (h *CompatHandler) runVideoScriptWorkflowCore(ctx context.Context, id, userID int64, script map[string]any) error {
	modelID := workflowModelID(script)
	setting, outline, hooks, err := h.prepareCreativeWorkflow(ctx, userID, "video_scripts", id, script, modelID, "script_setting", "视频脚本", "系列设定", "集")
	if err != nil {
		return err
	}
	episodeCount := pickCompatInt(script["episode_count"], 10)
	if episodeCount > maxWorkflowItemCount {
		return fmt.Errorf("集数不能超过 %d", maxWorkflowItemCount)
	}
	if err := h.ensureVideoWorkflowEpisodes(ctx, id, episodeCount, hooks); err != nil {
		return err
	}
	startEpisode := pickCompatInt(script["current_episode"], 0) + 1
	if startEpisode < 1 {
		startEpisode = 1
	}
	for i := startEpisode; i <= episodeCount; i++ {
		previousContent := h.workflowPreviousContent("video_script_episodes", "script_id", id, "episode_number", i, "analysis_result")
		brief := h.workflowBrief("video_script_episodes", "script_id", id, "episode_number", i, hooks)
		task := episodeWritingTask(script, i, episodeCount)
		task.setting, task.outline, task.previous, task.brief = setting, outline, previousContent, brief
		content, err := h.writeAndReview(ctx, id, userID, script, i, task, true)
		if err != nil {
			return err
		}

		if err := h.updateRunningWorkflow(ctx, "video_scripts", id, map[string]any{"active_step": fmt.Sprintf("EPISODE_%d_ANALYZE", i), "updated_at": time.Now()}); err != nil {
			return err
		}
		analysis, err := h.callWorkflowJSON(ctx, userID, "video_script_episode_analyze", modelID, fmt.Sprintf("请分析短视频第%d集，输出JSON：{\"episodeSummary\":\"本集摘要\",\"needOutlineUpdate\":false,\"outlineUpdateSuggestion\":\"\",\"needHookUpdate\":false,\"hookUpdateGuidance\":\"\"}。\n\n系列设定：%s\n\n大纲：%s\n\n脚本：\n%s", i, setting, outline, content))
		if err != nil {
			return err
		}
		if err := h.updateRunningWorkflow(ctx, "video_scripts", id, map[string]any{"active_step": fmt.Sprintf("EPISODE_%d_DECIDE", i), "updated_at": time.Now()}); err != nil {
			return err
		}
		if boolFromAny(analysis["needOutlineUpdate"]) && boolDefault(script["enable_outline_update"], true) {
			outline, err = h.callWorkflowText(ctx, userID, "video_script_outline_update", modelID, "请根据本集内容和建议更新短视频系列大纲。\n\n原大纲：\n"+outline+"\n\n建议：\n"+firstPayloadText(analysis, "outlineUpdateSuggestion")+"\n\n本集脚本：\n"+content)
			if err != nil {
				return err
			}
			if err := h.updateRunningWorkflow(ctx, "video_scripts", id, map[string]any{"outline": outline}); err != nil {
				return err
			}
		}
		if boolFromAny(analysis["needHookUpdate"]) && i < episodeCount {
			if err := h.updateVideoFutureHooks(ctx, userID, id, i+1, episodeCount, modelID, firstPayloadText(analysis, "hookUpdateGuidance")); err != nil {
				return err
			}
		}
		if err := h.services.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if err := updateRunningWorkflow(tx, "video_scripts", id, map[string]any{"active_step": fmt.Sprintf("EPISODE_%d_COMMIT", i), "current_episode": i}); err != nil {
				return err
			}
			return tx.Table("video_script_episodes").Where("script_id = ? AND episode_number = ?", id, i).
				Updates(map[string]any{"analysis_result": jsonString(analysis, "{}"), "status": "COMPLETED", "updated_at": time.Now()}).Error
		}); err != nil {
			return err
		}
		h.insertWorkflowLog("video_script_logs", map[string]any{"script_id": id, "episode_number": i, "type": "SUCCESS", "content": "第" + strconv.Itoa(i) + "集完成"})
	}
	return h.finishCreativeWorkflow(ctx, "video_scripts", id, "video_script_episodes", "script_id")
}

func (h *CompatHandler) retryVideoEpisode(c *gin.Context) {
	h.retryCreativeWorkflowItem(c, "video_scripts", "video_script_episodes", "script_id", "episode_number", "current_episode", "episodeNumber", "EPISODE")
}

func (h *CompatHandler) shortChapterTable() string {
	if h.services.Schema.TableExists("short_novel_chapters") {
		return "short_novel_chapters"
	}
	return "short_chapters"
}

func (h *CompatHandler) workflowRows(table, foreignKey string, id int64, orderBy string) []map[string]any {
	rows := make([]map[string]any, 0)
	if !h.services.Schema.TableExists(table) {
		return rows
	}
	_ = h.services.DB.Raw(`SELECT * FROM `+table+` WHERE `+foreignKey+` = ? ORDER BY `+orderBy, id).Scan(&rows).Error
	return rows
}

func workflowModelID(row map[string]any) string {
	config := parseJSONObject(row["workflow_config"])
	return firstNonBlankString(asString(config["modelId"]), asString(config["model"]), asString(row["model_id"]))
}

func workflowContext(row map[string]any) string {
	keys := []string{"title", "idea", "outline", "story_setting", "script_setting", "mode", "target_words", "chapter_count", "target_seconds", "scene_count", "episode_count"}
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		if value := strings.TrimSpace(asString(row[key])); value != "" {
			parts = append(parts, key+": "+value)
		}
	}
	return strings.Join(parts, "\n")
}

func (h *CompatHandler) insertWorkflowLog(table string, record map[string]any) {
	if kind := strings.ToUpper(asString(record["type"])); kind != "ERROR" && kind != "FAILED" {
		return
	}
	if !h.services.Schema.TableExists(table) {
		return
	}
	record["created_at"] = time.Now()
	_ = h.services.DB.Table(table).Create(record).Error
}

func (h *CompatHandler) ensureShortWorkflowChapters(ctx context.Context, novelID int64, chapterCount int, hooks string) error {
	table := h.shortChapterTable()
	if !h.services.Schema.TableExists(table) {
		return fmt.Errorf("工作流章节表不存在")
	}
	var existing []int
	if err := h.services.DB.WithContext(ctx).Table(table).Where("novel_id = ?", novelID).Pluck("chapter_number", &existing).Error; err != nil {
		return err
	}
	existingNumbers := make(map[int]struct{}, len(existing))
	for _, number := range existing {
		existingNumbers[number] = struct{}{}
	}
	for i := 1; i <= chapterCount; i++ {
		if _, ok := existingNumbers[i]; ok {
			continue
		}
		record := map[string]any{
			"novel_id":       novelID,
			"chapter_number": i,
			"title":          fmt.Sprintf("第%d章", i),
			"brief":          hooks,
			"status":         "PENDING",
			"updated_at":     time.Now(),
		}
		// Some deployed schemas lack the expected unique key, so check and
		// create only missing chapters instead of relying on an upsert clause.
		if err := h.services.DB.WithContext(ctx).Table(table).Create(record).Error; err != nil {
			return err
		}
		existingNumbers[i] = struct{}{}
	}
	return nil
}

func (h *CompatHandler) workflowPreviousContent(table, foreignKey string, ownerID int64, numberColumn string, currentNumber int, analysisColumn string) string {
	rows := make([]map[string]any, 0)
	if !h.services.Schema.TableExists(table) {
		return ""
	}
	_ = h.services.DB.Raw(`SELECT * FROM `+table+` WHERE `+foreignKey+` = ? AND `+numberColumn+` < ? AND status = 'COMPLETED' ORDER BY `+numberColumn+` ASC`, ownerID, currentNumber).Scan(&rows).Error
	if len(rows) == 0 {
		return ""
	}
	var builder strings.Builder
	if len(rows) > 1 {
		builder.WriteString("【前文记忆锚点】\n")
		for _, row := range rows[:len(rows)-1] {
			builder.WriteString(fmt.Sprintf("第%d章 %s：", pickCompatInt(row[numberColumn], 0), firstPayloadText(row, "title")))
			analysis := decodeWorkflowObject(asString(row[analysisColumn]))
			summary := firstPayloadText(analysis, "chapterSummary", "episodeSummary", "summary")
			if summary == "" {
				summary = summarizeCompatText(asString(row["content"]), 300)
			}
			builder.WriteString(summary + "\n\n")
		}
	}
	last := rows[len(rows)-1]
	builder.WriteString("【上一章完整内容】\n")
	builder.WriteString(fmt.Sprintf("第%d章 %s\n%s", pickCompatInt(last[numberColumn], 0), firstPayloadText(last, "title"), asString(last["content"])))
	return builder.String()
}

func (h *CompatHandler) workflowBrief(table, foreignKey string, ownerID int64, numberColumn string, number int, fallback string) string {
	row := map[string]any{}
	if h.services.Schema.TableExists(table) {
		_ = h.services.DB.Raw(`SELECT title, brief FROM `+table+` WHERE `+foreignKey+` = ? AND `+numberColumn+` = ? LIMIT 1`, ownerID, number).Scan(&row).Error
	}
	title := firstPayloadText(row, "title")
	brief := firstPayloadText(row, "brief")
	if title != "" || brief != "" {
		return strings.TrimSpace(title + "：" + brief)
	}
	return fallback
}

func nullableString(value string) any {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return value
}

func (h *CompatHandler) updateShortFutureHooks(ctx context.Context, userID, novelID int64, fromChapter, chapterCount int, modelID, guidance string) error {
	table := h.shortChapterTable()
	prompt := fmt.Sprintf("请根据调整建议更新短篇小说第%d章到第%d章的标题和剧情核心。只输出JSON数组，每项包含 chapterNumber,title,core。\n\n调整建议：%s", fromChapter, chapterCount, guidance)
	_, err := h.callWorkflowText(ctx, userID, "short_story_hooks_update", modelID, prompt, func(tx *gorm.DB, content string) error {
		items := parseAIJSONArray(content)
		for _, item := range items {
			row := parseJSONObject(item)
			number := pickCompatInt(row["chapterNumber"], 0)
			if number < fromChapter || number > chapterCount {
				continue
			}
			updates := map[string]any{"updated_at": time.Now()}
			if title := firstPayloadText(row, "title"); title != "" {
				updates["title"] = title
			}
			if core := firstPayloadText(row, "core", "brief"); core != "" {
				updates["brief"] = core
			}
			if err := tx.Table(table).Where("novel_id = ? AND chapter_number = ? AND status <> 'COMPLETED'", novelID, number).Updates(updates).Error; err != nil {
				return err
			}
		}
		return nil
	})
	return err
}

func (h *CompatHandler) ensureVideoWorkflowEpisodes(ctx context.Context, scriptID int64, episodeCount int, hooks string) error {
	if !h.services.Schema.TableExists("video_script_episodes") {
		return fmt.Errorf("工作流章节表不存在")
	}
	var existing []int
	if err := h.services.DB.WithContext(ctx).Table("video_script_episodes").Where("script_id = ?", scriptID).Pluck("episode_number", &existing).Error; err != nil {
		return err
	}
	existingNumbers := make(map[int]struct{}, len(existing))
	for _, number := range existing {
		existingNumbers[number] = struct{}{}
	}
	for i := 1; i <= episodeCount; i++ {
		if _, ok := existingNumbers[i]; ok {
			continue
		}
		record := map[string]any{
			"script_id":      scriptID,
			"episode_number": i,
			"title":          fmt.Sprintf("第%d集", i),
			"brief":          hooks,
			"status":         "PENDING",
			"updated_at":     time.Now(),
		}
		if err := h.services.DB.WithContext(ctx).Table("video_script_episodes").Create(record).Error; err != nil {
			return err
		}
		existingNumbers[i] = struct{}{}
	}
	return nil
}

func (h *CompatHandler) updateVideoFutureHooks(ctx context.Context, userID, scriptID int64, fromEpisode, episodeCount int, modelID, guidance string) error {
	prompt := fmt.Sprintf("请根据调整建议更新短视频系列第%d集到第%d集的标题、剧情核心和悬念。只输出JSON数组，每项包含 episodeNumber,title,core。\n\n调整建议：%s", fromEpisode, episodeCount, guidance)
	_, err := h.callWorkflowText(ctx, userID, "video_script_hooks_update", modelID, prompt, func(tx *gorm.DB, content string) error {
		items := parseAIJSONArray(content)
		for _, item := range items {
			row := parseJSONObject(item)
			number := pickCompatInt(firstNonNil(row, "episodeNumber", "chapterNumber"), 0)
			if number < fromEpisode || number > episodeCount {
				continue
			}
			updates := map[string]any{"updated_at": time.Now()}
			if title := firstPayloadText(row, "title"); title != "" {
				updates["title"] = title
			}
			if core := firstPayloadText(row, "core", "brief"); core != "" {
				updates["brief"] = core
			}
			if err := tx.Table("video_script_episodes").Where("script_id = ? AND episode_number = ? AND status <> 'COMPLETED'", scriptID, number).Updates(updates).Error; err != nil {
				return err
			}
		}
		return nil
	})
	return err
}

func buildShortWorkflowSteps(novel map[string]any, chapters []map[string]any, chapterCount int) []gin.H {
	active := asString(novel["active_step"])
	steps := []gin.H{
		workflowStep("STORY_SETTING", "故事设定", active, strings.TrimSpace(asString(novel["story_setting"])) != "", false, nil, "生成世界观/人物/风格等基础设定"),
		workflowStep("OUTLINE", "生成短篇大纲", active, strings.TrimSpace(asString(novel["outline"])) != "", false, nil, "生成完整大纲与章节走向"),
		workflowStep("HOOKS", "生成看点标题+剧情核心", active, len(chapters) > 0 || strings.TrimSpace(asString(novel["hooks_json"])) != "", false, nil, "为每章设计标题与一句话剧情核心"),
		workflowStep("PROLOGUE", "生成导语", active, strings.TrimSpace(asString(novel["prologue"])) != "", false, nil, "生成黄金开头/导语片段"),
	}
	for i := 1; i <= chapterCount; i++ {
		chapter := findWorkflowItem(chapters, "chapter_number", i)
		failed := asString(chapter["status"]) == "FAILED"
		contentReady := strings.TrimSpace(asString(chapter["content"])) != ""
		reviewReady := strings.TrimSpace(asString(chapter["review_result"])) != ""
		analysisReady := strings.TrimSpace(asString(chapter["analysis_result"])) != ""
		committed := asString(chapter["status"]) == "COMPLETED"
		steps = append(steps,
			workflowStep(fmt.Sprintf("CHAPTER_%d_GENERATE", i), fmt.Sprintf("生成第%d章", i), active, contentReady, failed, i, "根据看点核心生成正文"),
			workflowStep(fmt.Sprintf("CHAPTER_%d_REVIEW", i), fmt.Sprintf("审核第%d章", i), active, reviewReady, failed, i, "AI审稿打分，未通过则返工重写"),
			workflowStep(fmt.Sprintf("CHAPTER_%d_ANALYZE", i), "看点分析", active, analysisReady, failed, i, "分析看点/风险，推演后续"),
			workflowStep(fmt.Sprintf("CHAPTER_%d_DECIDE", i), "调整决策", active, analysisReady, failed, i, "判断是否调整大纲或后续标题核心"),
			workflowStep(fmt.Sprintf("CHAPTER_%d_COMMIT", i), "封装入库", active, committed, failed, i, "保存章节，准备进入下一章"),
		)
	}
	return steps
}

func buildVideoWorkflowSteps(script map[string]any, episodes []map[string]any, episodeCount int) []gin.H {
	active := asString(script["active_step"])
	steps := []gin.H{
		workflowStep("STORY_SETTING", "系列设定", active, strings.TrimSpace(asString(script["script_setting"])) != "", false, nil, "生成世界观/人物/风格/连续性规则"),
		workflowStep("OUTLINE", "生成系列大纲", active, strings.TrimSpace(asString(script["outline"])) != "", false, nil, "生成多阶段、多集走向的大纲"),
		workflowStep("HOOKS", "生成每集看点", active, len(episodes) > 0 || strings.TrimSpace(asString(script["hooks_json"])) != "", false, nil, "为每集生成标题+一句话核心+悬念"),
		workflowStep("PROLOGUE", "生成导语", active, strings.TrimSpace(asString(script["prologue"])) != "", false, nil, "生成黄金开头/开场钩子"),
	}
	for i := 1; i <= episodeCount; i++ {
		episode := findWorkflowItem(episodes, "episode_number", i)
		failed := asString(episode["status"]) == "FAILED"
		contentReady := strings.TrimSpace(asString(episode["content"])) != ""
		reviewReady := strings.TrimSpace(asString(episode["review_result"])) != ""
		analysisReady := strings.TrimSpace(asString(episode["analysis_result"])) != ""
		committed := asString(episode["status"]) == "COMPLETED"
		steps = append(steps,
			workflowStep(fmt.Sprintf("EPISODE_%d_GENERATE", i), fmt.Sprintf("生成第%d集", i), active, contentReady, failed, i, "根据看点核心生成本集脚本"),
			workflowStep(fmt.Sprintf("EPISODE_%d_REVIEW", i), fmt.Sprintf("审核第%d集", i), active, reviewReady, failed, i, "AI审稿打分，未通过则返工重写"),
			workflowStep(fmt.Sprintf("EPISODE_%d_ANALYZE", i), "连续性分析", active, analysisReady, failed, i, "分析连续性/风险/后续建议"),
			workflowStep(fmt.Sprintf("EPISODE_%d_DECIDE", i), "调整决策", active, analysisReady, failed, i, "判断是否更新大纲或后续看点"),
			workflowStep(fmt.Sprintf("EPISODE_%d_COMMIT", i), "封装入库", active, committed, failed, i, "保存本集产物，准备进入下一集"),
		)
	}
	return steps
}

func workflowStep(key, label, active string, completed, failed bool, chapter any, description string) gin.H {
	status := "PENDING"
	if active == key {
		status = "RUNNING"
	} else if failed {
		status = "FAILED"
	} else if completed {
		status = "COMPLETED"
	}
	return gin.H{"key": key, "label": label, "status": status, "chapterNumber": chapter, "episodeNumber": chapter, "description": description}
}

func findWorkflowItem(items []map[string]any, key string, value int) map[string]any {
	for _, item := range items {
		if pickCompatInt(item[key], 0) == value {
			return item
		}
	}
	return map[string]any{}
}
