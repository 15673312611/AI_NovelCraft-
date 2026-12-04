package handlers

import (
	"context"
	"fmt"
	"net/http"
	"novel-backend-go/internal/http/middleware"
	"novel-backend-go/internal/http/response"
	"novel-backend-go/internal/service"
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
		userID := middleware.CurrentUserID(c)
		novel := map[string]any{}
		_ = h.services.DB.Raw(`SELECT * FROM short_novels WHERE id = ?`, id).Scan(&novel).Error
		if len(novel) == 0 {
			response.Error(c, http.StatusNotFound, "短篇小说不存在")
			return
		}
		status := asString(novel["status"])
		if status == "WORKFLOW_RUNNING" || status == "GENERATING_OUTLINE" {
			response.Error(c, http.StatusBadRequest, "工作流已在运行中")
			return
		}
		if status == "COMPLETED" {
			response.Error(c, http.StatusBadRequest, "小说已完成，无需再次生成")
			return
		}
		claim := h.services.DB.Table("short_novels").Where("id = ? AND user_id = ? AND status NOT IN ?", id, userID, []string{"WORKFLOW_RUNNING", "GENERATING_OUTLINE", "COMPLETED"}).Updates(map[string]any{"status": "WORKFLOW_RUNNING", "updated_at": time.Now()})
		if claim.Error != nil {
			response.Error(c, http.StatusInternalServerError, "启动工作流失败")
			return
		}
		if claim.RowsAffected != 1 {
			response.Error(c, http.StatusConflict, "工作流状态已发生变化，请刷新后重试")
			return
		}
		go h.runShortStoryWorkflowJob(context.Background(), id, userID)
		c.Status(http.StatusOK)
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
		userID := middleware.CurrentUserID(c)
		script := map[string]any{}
		_ = h.services.DB.Raw(`SELECT * FROM video_scripts WHERE id = ?`, id).Scan(&script).Error
		if len(script) == 0 {
			response.Error(c, http.StatusNotFound, "剧本不存在")
			return
		}
		status := asString(script["status"])
		if status == "WORKFLOW_RUNNING" || status == "GENERATING_OUTLINE" {
			response.Error(c, http.StatusBadRequest, "工作流已在运行中")
			return
		}
		if status == "COMPLETED" {
			response.Error(c, http.StatusBadRequest, "剧本已完成，无需再次生成")
			return
		}
		claim := h.services.DB.Table("video_scripts").Where("id = ? AND user_id = ? AND status NOT IN ?", id, userID, []string{"WORKFLOW_RUNNING", "GENERATING_OUTLINE", "COMPLETED"}).Updates(map[string]any{"status": "WORKFLOW_RUNNING", "updated_at": time.Now()})
		if claim.Error != nil {
			response.Error(c, http.StatusInternalServerError, "启动工作流失败")
			return
		}
		if claim.RowsAffected != 1 {
			response.Error(c, http.StatusConflict, "工作流状态已发生变化，请刷新后重试")
			return
		}
		go h.runVideoScriptWorkflowJob(context.Background(), id, userID)
		c.Status(http.StatusOK)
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

func (h *CompatHandler) workflowStatus(c *gin.Context, table string) {
	id := paramInt64(c, "id")
	status := "WORKFLOW_PAUSED"
	if strings.HasSuffix(c.Request.URL.Path, "/start") {
		status = "WORKFLOW_RUNNING"
	}
	_ = h.services.DB.Table(table).Where("id = ?", id).Updates(map[string]any{"status": status, "updated_at": time.Now()}).Error
	c.Status(http.StatusOK)
}

func (h *CompatHandler) runShortStoryWorkflowJob(ctx context.Context, id, userID int64) {
	novel := map[string]any{}
	_ = h.services.DB.Raw(`SELECT * FROM short_novels WHERE id = ?`, id).Scan(&novel).Error
	if len(novel) == 0 || asString(novel["status"]) == "COMPLETED" {
		return
	}
	if err := h.runShortStoryWorkflowCore(ctx, id, userID, novel); err != nil {
		h.insertWorkflowLog("workflow_logs", map[string]any{"novel_id": id, "type": "ERROR", "content": service.SanitizeErrorLog(err.Error(), 2000)})
		_ = h.services.DB.Table("short_novels").Where("id = ?", id).Updates(map[string]any{"status": "FAILED", "error_message": err.Error(), "updated_at": time.Now()}).Error
	}
}

func (h *CompatHandler) runShortStoryWorkflowCore(ctx context.Context, id, userID int64, novel map[string]any) error {
	_ = h.services.DB.Table("short_novels").Where("id = ?", id).Updates(map[string]any{"status": "WORKFLOW_RUNNING", "active_step": "STORY_SETTING", "updated_at": time.Now()}).Error
	modelID := workflowModelID(novel)
	setting := h.aiWorkflowTextCtx(ctx, userID, "短篇小说故事设定", modelID, "请为短篇小说生成故事设定，包含世界观、人物、风格、核心冲突。\n\n"+workflowContext(novel))
	outline := h.aiWorkflowTextCtx(ctx, userID, "短篇小说大纲", modelID, "请为短篇小说生成完整大纲和章节走向。\n\n故事设定：\n"+setting+"\n\n"+workflowContext(novel))
	hooks := h.aiWorkflowTextCtx(ctx, userID, "短篇小说章节看点", modelID, "请为每一章生成标题和一句话剧情核心。\n\n大纲：\n"+outline)
	prologue := h.aiWorkflowTextCtx(ctx, userID, "短篇小说导语", modelID, "请为短篇小说生成黄金开头导语。\n\n"+outline)
	updates := map[string]any{"story_setting": setting, "outline": outline, "hooks_json": hooks, "prologue": prologue, "active_step": "CHAPTER_1_GENERATE", "updated_at": time.Now()}
	_ = h.services.DB.Table("short_novels").Where("id = ?", id).Updates(updates).Error
	chapterCount := pickCompatInt(novel["chapter_count"], 10)
	if chapterCount > maxWorkflowItemCount {
		_ = h.services.DB.Table("short_novels").Where("id = ?", id).Updates(map[string]any{"status": "FAILED", "error_message": fmt.Sprintf("章节数量不能超过 %d", maxWorkflowItemCount), "updated_at": time.Now()}).Error
		return nil
	}
	table := h.shortChapterTable()
	h.ensureShortWorkflowChapters(id, chapterCount, hooks)
	totalWords := 0
	startChapter := pickCompatInt(novel["current_chapter"], 0) + 1
	if startChapter < 1 {
		startChapter = 1
	}
	for i := startChapter; i <= chapterCount; i++ {
		previousContent := h.workflowPreviousContent(table, "novel_id", id, "chapter_number", i, "analysis_result")
		brief := h.workflowBrief(table, "novel_id", id, "chapter_number", i, hooks)
		maxRetry := pickCompatInt(novel["max_retry_per_chapter"], 3)
		minScore := pickCompatInt(novel["min_pass_score"], 7)
		adjustment := ""
		completed := false
		for retry := 0; retry < maxRetry; retry++ {
			_ = h.services.DB.Table("short_novels").Where("id = ?", id).Updates(map[string]any{"status": "WORKFLOW_RUNNING", "active_step": fmt.Sprintf("CHAPTER_%d_GENERATE", i), "current_retry_count": retry, "updated_at": time.Now()}).Error
			_ = h.services.DB.Table(table).Where("novel_id = ? AND chapter_number = ?", id, i).Updates(map[string]any{"status": valueOr(map[bool]string{true: "REVISING", false: "GENERATING"}[retry > 0], "GENERATING"), "last_adjustment": nullableString(adjustment), "updated_at": time.Now()}).Error
			start := time.Now()
			content := h.aiWorkflowTextCtx(ctx, userID, fmt.Sprintf("短篇第%d章生成", i), modelID, fmt.Sprintf("请生成短篇小说第%d章正文。\n\n故事设定：\n%s\n\n大纲：\n%s\n\n前文：\n%s\n\n章节看点：\n%s\n\n返工要求：\n%s", i, setting, outline, previousContent, brief, adjustment))
			wordCount := len([]rune(content))
			_ = h.services.DB.Table(table).Where("novel_id = ? AND chapter_number = ?", id, i).Updates(map[string]any{"content": content, "word_count": wordCount, "status": "REVIEWING", "generation_time": int64(time.Since(start).Seconds()), "updated_at": time.Now()}).Error
			h.insertWorkflowLog("workflow_logs", map[string]any{"novel_id": id, "chapter_number": i, "type": "ACTION", "content": "第" + strconv.Itoa(i) + "章生成完成，进入审稿", "detail": truncateRunes(content, 500)})

			_ = h.services.DB.Table("short_novels").Where("id = ?", id).Updates(map[string]any{"active_step": fmt.Sprintf("CHAPTER_%d_REVIEW", i), "updated_at": time.Now()}).Error
			review := h.aiWorkflowJSONCtx(ctx, userID, "short_story_chapter_review", modelID, fmt.Sprintf("请审稿短篇小说第%d章，输出JSON：{\"score\":0-10,\"comments\":\"评价\",\"suggestions\":\"修改建议\"}。\n\n章节看点：%s\n\n正文：\n%s", i, brief, content))
			score := pickCompatInt(review["score"], 0)
			_ = h.services.DB.Table(table).Where("novel_id = ? AND chapter_number = ?", id, i).Updates(map[string]any{"review_result": jsonString(review, "{}"), "updated_at": time.Now()}).Error
			h.insertWorkflowLog("workflow_logs", map[string]any{"novel_id": id, "chapter_number": i, "type": "REVIEW", "content": fmt.Sprintf("审稿结果: 得分 %d/10", score)})
			if score < minScore {
				adjustment = "请根据以下审稿建议重写本章：\n评价：" + firstPayloadText(review, "comments") + "\n建议：" + firstPayloadText(review, "suggestions")
				continue
			}

			_ = h.services.DB.Table("short_novels").Where("id = ?", id).Updates(map[string]any{"active_step": fmt.Sprintf("CHAPTER_%d_ANALYZE", i), "updated_at": time.Now()}).Error
			analysis := h.aiWorkflowJSONCtx(ctx, userID, "short_story_chapter_analyze", modelID, fmt.Sprintf("请分析短篇小说第%d章，输出JSON：{\"chapterSummary\":\"本章摘要\",\"needOutlineUpdate\":false,\"outlineUpdateSuggestion\":\"\",\"needHookUpdate\":false,\"hookUpdateGuidance\":\"\"}。\n\n故事设定：%s\n\n大纲：%s\n\n正文：\n%s", i, setting, outline, content))
			_ = h.services.DB.Table(table).Where("novel_id = ? AND chapter_number = ?", id, i).Updates(map[string]any{"analysis_result": jsonString(analysis, "{}"), "status": "COMPLETED", "updated_at": time.Now()}).Error
			_ = h.services.DB.Table("short_novels").Where("id = ?", id).Updates(map[string]any{"active_step": fmt.Sprintf("CHAPTER_%d_DECIDE", i), "updated_at": time.Now()}).Error
			if boolFromAny(analysis["needOutlineUpdate"]) && boolDefault(novel["enable_outline_update"], true) {
				outline = h.aiWorkflowTextCtx(ctx, userID, "short_story_outline_update", modelID, "请根据本章内容和建议更新短篇小说大纲。\n\n原大纲：\n"+outline+"\n\n建议：\n"+firstPayloadText(analysis, "outlineUpdateSuggestion")+"\n\n本章正文：\n"+content)
				_ = h.services.DB.Table("short_novels").Where("id = ?", id).Updates(map[string]any{"outline": outline, "updated_at": time.Now()}).Error
			}
			if boolFromAny(analysis["needHookUpdate"]) && i < chapterCount {
				h.updateShortFutureHooks(ctx, userID, id, i+1, chapterCount, modelID, firstPayloadText(analysis, "hookUpdateGuidance"))
			}
			_ = h.services.DB.Table("short_novels").Where("id = ?", id).Updates(map[string]any{"active_step": fmt.Sprintf("CHAPTER_%d_COMMIT", i), "current_chapter": i, "updated_at": time.Now()}).Error
			totalWords += wordCount
			completed = true
			h.insertWorkflowLog("workflow_logs", map[string]any{"novel_id": id, "chapter_number": i, "type": "SUCCESS", "content": "第" + strconv.Itoa(i) + "章完成"})
			break
		}
		if !completed {
			_ = h.services.DB.Table(table).Where("novel_id = ? AND chapter_number = ?", id, i).Updates(map[string]any{"status": "FAILED", "updated_at": time.Now()}).Error
			_ = h.services.DB.Table("short_novels").Where("id = ?", id).Updates(map[string]any{"active_step": fmt.Sprintf("CHAPTER_%d_FAILED", i), "updated_at": time.Now()}).Error
			return fmt.Errorf("第%d章生成失败，已达最大重试次数", i)
		}
	}
	// totalWords only counts this run's chapters; on resume it must be added to
	// the previously persisted total instead of overwriting it.
	_ = h.services.DB.Table("short_novels").Where("id = ?", id).Updates(map[string]any{
		"status":          "COMPLETED",
		"active_step":     "COMPLETED",
		"current_chapter": chapterCount,
		"total_words":     gorm.Expr("COALESCE(total_words, 0) + ?", totalWords),
		"updated_at":      time.Now(),
	}).Error
	return nil
}

func (h *CompatHandler) runShortStoryWorkflow(c *gin.Context) {
	id := paramInt64(c, "id")
	novel := map[string]any{}
	_ = h.services.DB.Raw(`SELECT * FROM short_novels WHERE id = ?`, id).Scan(&novel).Error
	if len(novel) == 0 {
		response.Error(c, http.StatusNotFound, "短篇小说不存在")
		return
	}
	if asString(novel["status"]) == "COMPLETED" {
		response.Error(c, http.StatusBadRequest, "小说已完成，无需再次生成")
		return
	}
	_ = h.services.DB.Table("short_novels").Where("id = ?", id).Updates(map[string]any{"status": "WORKFLOW_RUNNING", "active_step": "STORY_SETTING", "updated_at": time.Now()}).Error
	modelID := workflowModelID(novel)
	setting := h.aiWorkflowText(c, "短篇小说故事设定", modelID, "请为短篇小说生成故事设定，包含世界观、人物、风格、核心冲突。\n\n"+workflowContext(novel))
	outline := h.aiWorkflowText(c, "短篇小说大纲", modelID, "请为短篇小说生成完整大纲和章节走向。\n\n故事设定：\n"+setting+"\n\n"+workflowContext(novel))
	hooks := h.aiWorkflowText(c, "短篇小说章节看点", modelID, "请为每一章生成标题和一句话剧情核心。\n\n大纲：\n"+outline)
	prologue := h.aiWorkflowText(c, "短篇小说导语", modelID, "请为短篇小说生成黄金开头导语。\n\n"+outline)
	updates := map[string]any{"story_setting": setting, "outline": outline, "hooks_json": hooks, "prologue": prologue, "active_step": "CHAPTER_1_GENERATE", "updated_at": time.Now()}
	_ = h.services.DB.Table("short_novels").Where("id = ?", id).Updates(updates).Error
	chapterCount := pickCompatInt(novel["chapter_count"], 10)
	if chapterCount > maxWorkflowItemCount {
		_ = h.services.DB.Table("short_novels").Where("id = ?", id).Updates(map[string]any{"status": "FAILED", "error_message": fmt.Sprintf("章节数量不能超过 %d", maxWorkflowItemCount), "updated_at": time.Now()}).Error
		return
	}
	table := h.shortChapterTable()
	totalWords := 0
	for i := 1; i <= chapterCount; i++ {
		start := time.Now()
		content := h.aiWorkflowText(c, fmt.Sprintf("短篇第%d章生成", i), modelID, fmt.Sprintf("请生成短篇小说第%d章正文。\n\n故事设定：\n%s\n\n大纲：\n%s\n\n章节看点：\n%s", i, setting, outline, hooks))
		wordCount := len([]rune(content))
		totalWords += wordCount
		record := map[string]any{
			"novel_id":        id,
			"chapter_number":  i,
			"title":           fmt.Sprintf("第%d章", i),
			"brief":           hooks,
			"content":         content,
			"word_count":      wordCount,
			"status":          "COMPLETED",
			"generation_time": time.Since(start).Milliseconds(),
			"updated_at":      time.Now(),
		}
		_ = h.services.DB.Table(table).Clauses(upsertClause([]string{"novel_id", "chapter_number"}, record)).Create(record).Error
		h.insertWorkflowLog("workflow_logs", map[string]any{"novel_id": id, "chapter_number": i, "type": "CHAPTER_GENERATE", "content": "第" + strconv.Itoa(i) + "章生成完成", "detail": truncateRunes(content, 500)})
	}
	_ = h.services.DB.Table("short_novels").Where("id = ?", id).Updates(map[string]any{"status": "COMPLETED", "active_step": "COMPLETED", "current_chapter": chapterCount, "total_words": totalWords, "updated_at": time.Now()}).Error
	c.Status(http.StatusOK)
}

func (h *CompatHandler) retryShortStoryChapter(c *gin.Context) {
	id := paramInt64(c, "id")
	chapterNumber := paramInt64(c, "chapterNumber")
	table := h.shortChapterTable()
	_ = h.services.DB.Table(table).Where("novel_id = ? AND chapter_number = ?", id, chapterNumber).Updates(map[string]any{
		"status": "PENDING", "content": nil, "review_result": nil, "analysis_result": nil, "last_adjustment": nil, "word_count": 0, "generation_time": nil, "updated_at": time.Now(),
	}).Error
	_ = h.services.DB.Table("short_novels").Where("id = ?", id).Updates(map[string]any{"current_chapter": chapterNumber - 1, "current_retry_count": 0, "active_step": fmt.Sprintf("CHAPTER_%d_GENERATE", chapterNumber), "status": "WORKFLOW_PAUSED", "updated_at": time.Now()}).Error
	c.Status(http.StatusOK)
}

func (h *CompatHandler) runVideoScriptWorkflow(c *gin.Context) {
	id := paramInt64(c, "id")
	script := map[string]any{}
	_ = h.services.DB.Raw(`SELECT * FROM video_scripts WHERE id = ?`, id).Scan(&script).Error
	if len(script) == 0 {
		response.Error(c, http.StatusNotFound, "剧本不存在")
		return
	}
	if asString(script["status"]) == "COMPLETED" {
		response.Error(c, http.StatusBadRequest, "剧本已完成，无需再次生成")
		return
	}
	_ = h.services.DB.Table("video_scripts").Where("id = ?", id).Updates(map[string]any{"status": "WORKFLOW_RUNNING", "active_step": "STORY_SETTING", "updated_at": time.Now()}).Error
	modelID := workflowModelID(script)
	setting := h.aiWorkflowText(c, "视频脚本系列设定", modelID, "请为短视频连续剧生成系列设定，包含世界观、人物、风格和连续性规则。\n\n"+workflowContext(script))
	outline := h.aiWorkflowText(c, "视频脚本系列大纲", modelID, "请为短视频连续剧生成系列大纲。\n\n"+setting+"\n\n"+workflowContext(script))
	hooks := h.aiWorkflowText(c, "视频脚本每集看点", modelID, "请为每集生成标题、一句话核心和悬念。\n\n"+outline)
	prologue := h.aiWorkflowText(c, "视频脚本导语", modelID, "请生成短视频系列开场钩子。\n\n"+outline)
	_ = h.services.DB.Table("video_scripts").Where("id = ?", id).Updates(map[string]any{"script_setting": setting, "outline": outline, "hooks_json": hooks, "prologue": prologue, "active_step": "EPISODE_1_GENERATE", "updated_at": time.Now()}).Error
	episodeCount := pickCompatInt(script["episode_count"], 10)
	if episodeCount > maxWorkflowItemCount {
		_ = h.services.DB.Table("video_scripts").Where("id = ?", id).Updates(map[string]any{"status": "FAILED", "error_message": fmt.Sprintf("集数不能超过 %d", maxWorkflowItemCount), "updated_at": time.Now()}).Error
		return
	}
	totalWords := 0
	for i := 1; i <= episodeCount; i++ {
		start := time.Now()
		content := h.aiWorkflowText(c, fmt.Sprintf("视频脚本第%d集生成", i), modelID, fmt.Sprintf("请生成第%d集短视频脚本，包含分镜/旁白/画面/节奏。\n\n系列设定：\n%s\n\n大纲：\n%s\n\n每集看点：\n%s", i, setting, outline, hooks))
		wordCount := len([]rune(content))
		totalWords += wordCount
		record := map[string]any{
			"script_id":       id,
			"episode_number":  i,
			"title":           fmt.Sprintf("第%d集", i),
			"brief":           hooks,
			"storyboard":      content,
			"content":         content,
			"word_count":      wordCount,
			"status":          "COMPLETED",
			"generation_time": time.Since(start).Milliseconds(),
			"updated_at":      time.Now(),
		}
		_ = h.services.DB.Table("video_script_episodes").Clauses(upsertClause([]string{"script_id", "episode_number"}, record)).Create(record).Error
		h.insertWorkflowLog("video_script_logs", map[string]any{"script_id": id, "episode_number": i, "type": "EPISODE_GENERATE", "content": "第" + strconv.Itoa(i) + "集生成完成", "detail": truncateRunes(content, 500)})
	}
	_ = totalWords
	_ = h.services.DB.Table("video_scripts").Where("id = ?", id).Updates(map[string]any{"status": "COMPLETED", "active_step": "COMPLETED", "current_episode": episodeCount, "updated_at": time.Now()}).Error
	c.Status(http.StatusOK)
}

func (h *CompatHandler) runVideoScriptWorkflowJob(ctx context.Context, id, userID int64) {
	script := map[string]any{}
	_ = h.services.DB.Raw(`SELECT * FROM video_scripts WHERE id = ?`, id).Scan(&script).Error
	if len(script) == 0 || asString(script["status"]) == "COMPLETED" {
		return
	}
	if err := h.runVideoScriptWorkflowCore(ctx, id, userID, script); err != nil {
		h.insertWorkflowLog("video_script_logs", map[string]any{"script_id": id, "type": "ERROR", "content": service.SanitizeErrorLog(err.Error(), 2000)})
		_ = h.services.DB.Table("video_scripts").Where("id = ?", id).Updates(map[string]any{"status": "FAILED", "error_message": err.Error(), "updated_at": time.Now()}).Error
	}
}

func (h *CompatHandler) runVideoScriptWorkflowCore(ctx context.Context, id, userID int64, script map[string]any) error {
	_ = h.services.DB.Table("video_scripts").Where("id = ?", id).Updates(map[string]any{"status": "WORKFLOW_RUNNING", "active_step": "STORY_SETTING", "updated_at": time.Now()}).Error
	modelID := workflowModelID(script)
	setting := h.aiWorkflowTextCtx(ctx, userID, "视频脚本系列设定", modelID, "请为短视频连续剧生成系列设定，包含世界观、人物、风格和连续性规则。\n\n"+workflowContext(script))
	outline := h.aiWorkflowTextCtx(ctx, userID, "视频脚本系列大纲", modelID, "请为短视频连续剧生成系列大纲。\n\n"+setting+"\n\n"+workflowContext(script))
	hooks := h.aiWorkflowTextCtx(ctx, userID, "视频脚本每集看点", modelID, "请为每集生成标题、一句话核心和悬念。\n\n"+outline)
	prologue := h.aiWorkflowTextCtx(ctx, userID, "视频脚本导语", modelID, "请生成短视频系列开场钩子。\n\n"+outline)
	_ = h.services.DB.Table("video_scripts").Where("id = ?", id).Updates(map[string]any{"script_setting": setting, "outline": outline, "hooks_json": hooks, "prologue": prologue, "active_step": "EPISODE_1_GENERATE", "updated_at": time.Now()}).Error
	episodeCount := pickCompatInt(script["episode_count"], 10)
	if episodeCount > maxWorkflowItemCount {
		_ = h.services.DB.Table("video_scripts").Where("id = ?", id).Updates(map[string]any{"status": "FAILED", "error_message": fmt.Sprintf("集数不能超过 %d", maxWorkflowItemCount), "updated_at": time.Now()}).Error
		return nil
	}
	h.ensureVideoWorkflowEpisodes(id, episodeCount, hooks)
	startEpisode := pickCompatInt(script["current_episode"], 0) + 1
	if startEpisode < 1 {
		startEpisode = 1
	}
	for i := startEpisode; i <= episodeCount; i++ {
		previousContent := h.workflowPreviousContent("video_script_episodes", "script_id", id, "episode_number", i, "analysis_result")
		brief := h.workflowBrief("video_script_episodes", "script_id", id, "episode_number", i, hooks)
		maxRetry := pickCompatInt(script["max_retry_per_episode"], 3)
		minScore := pickCompatInt(script["min_pass_score"], 7)
		adjustment := ""
		completed := false
		for retry := 0; retry < maxRetry; retry++ {
			_ = h.services.DB.Table("video_scripts").Where("id = ?", id).Updates(map[string]any{"status": "WORKFLOW_RUNNING", "active_step": fmt.Sprintf("EPISODE_%d_GENERATE", i), "current_retry_count": retry, "updated_at": time.Now()}).Error
			_ = h.services.DB.Table("video_script_episodes").Where("script_id = ? AND episode_number = ?", id, i).Updates(map[string]any{"status": valueOr(map[bool]string{true: "REVISING", false: "GENERATING"}[retry > 0], "GENERATING"), "last_adjustment": nullableString(adjustment), "updated_at": time.Now()}).Error
			start := time.Now()
			content := h.aiWorkflowTextCtx(ctx, userID, fmt.Sprintf("视频脚本第%d集生成", i), modelID, fmt.Sprintf("请生成第%d集短视频脚本，包含分镜/旁白/画面/节奏。\n\n系列设定：\n%s\n\n大纲：\n%s\n\n前文：\n%s\n\n本集看点：\n%s\n\n模式：%s\n格式：%s\n目标秒数：%d\n镜头数：%d\n返工要求：\n%s", i, setting, outline, previousContent, brief, asString(script["mode"]), asString(script["script_format"]), pickCompatInt(script["target_seconds"], 60), pickCompatInt(script["scene_count"], 20), adjustment))
			wordCount := len([]rune(content))
			_ = h.services.DB.Table("video_script_episodes").Where("script_id = ? AND episode_number = ?", id, i).Updates(map[string]any{"content": content, "storyboard": content, "word_count": wordCount, "status": "REVIEWING", "generation_time": int64(time.Since(start).Seconds()), "updated_at": time.Now()}).Error
			h.insertWorkflowLog("video_script_logs", map[string]any{"script_id": id, "episode_number": i, "type": "ACTION", "content": "第" + strconv.Itoa(i) + "集生成完成，进入审稿", "detail": truncateRunes(content, 500)})

			_ = h.services.DB.Table("video_scripts").Where("id = ?", id).Updates(map[string]any{"active_step": fmt.Sprintf("EPISODE_%d_REVIEW", i), "updated_at": time.Now()}).Error
			review := h.aiWorkflowJSONCtx(ctx, userID, "video_script_episode_review", modelID, fmt.Sprintf("请审稿短视频第%d集脚本，输出JSON：{\"score\":0-10,\"comments\":\"评价\",\"suggestions\":\"修改建议\"}。\n\n本集看点：%s\n\n脚本：\n%s", i, brief, content))
			score := pickCompatInt(review["score"], 0)
			_ = h.services.DB.Table("video_script_episodes").Where("script_id = ? AND episode_number = ?", id, i).Updates(map[string]any{"review_result": jsonString(review, "{}"), "updated_at": time.Now()}).Error
			h.insertWorkflowLog("video_script_logs", map[string]any{"script_id": id, "episode_number": i, "type": "REVIEW", "content": fmt.Sprintf("审稿结果: 得分 %d/10", score)})
			if score < minScore {
				adjustment = "请根据以下审稿建议重写本集：\n评价：" + firstPayloadText(review, "comments") + "\n建议：" + firstPayloadText(review, "suggestions") + "\n要求：短平快、全程高能、画面具体可拍、每3-5秒一个钩子/反转。"
				continue
			}

			_ = h.services.DB.Table("video_scripts").Where("id = ?", id).Updates(map[string]any{"active_step": fmt.Sprintf("EPISODE_%d_ANALYZE", i), "updated_at": time.Now()}).Error
			analysis := h.aiWorkflowJSONCtx(ctx, userID, "video_script_episode_analyze", modelID, fmt.Sprintf("请分析短视频第%d集，输出JSON：{\"episodeSummary\":\"本集摘要\",\"needOutlineUpdate\":false,\"outlineUpdateSuggestion\":\"\",\"needHookUpdate\":false,\"hookUpdateGuidance\":\"\"}。\n\n系列设定：%s\n\n大纲：%s\n\n脚本：\n%s", i, setting, outline, content))
			_ = h.services.DB.Table("video_script_episodes").Where("script_id = ? AND episode_number = ?", id, i).Updates(map[string]any{"analysis_result": jsonString(analysis, "{}"), "status": "COMPLETED", "updated_at": time.Now()}).Error
			_ = h.services.DB.Table("video_scripts").Where("id = ?", id).Updates(map[string]any{"active_step": fmt.Sprintf("EPISODE_%d_DECIDE", i), "updated_at": time.Now()}).Error
			if boolFromAny(analysis["needOutlineUpdate"]) && boolDefault(script["enable_outline_update"], true) {
				outline = h.aiWorkflowTextCtx(ctx, userID, "video_script_outline_update", modelID, "请根据本集内容和建议更新短视频系列大纲。\n\n原大纲：\n"+outline+"\n\n建议：\n"+firstPayloadText(analysis, "outlineUpdateSuggestion")+"\n\n本集脚本：\n"+content)
				_ = h.services.DB.Table("video_scripts").Where("id = ?", id).Updates(map[string]any{"outline": outline, "updated_at": time.Now()}).Error
			}
			if boolFromAny(analysis["needHookUpdate"]) && i < episodeCount {
				h.updateVideoFutureHooks(ctx, userID, id, i+1, episodeCount, modelID, firstPayloadText(analysis, "hookUpdateGuidance"))
			}
			_ = h.services.DB.Table("video_scripts").Where("id = ?", id).Updates(map[string]any{"active_step": fmt.Sprintf("EPISODE_%d_COMMIT", i), "current_episode": i, "updated_at": time.Now()}).Error
			completed = true
			h.insertWorkflowLog("video_script_logs", map[string]any{"script_id": id, "episode_number": i, "type": "SUCCESS", "content": "第" + strconv.Itoa(i) + "集完成"})
			break
		}
		if !completed {
			_ = h.services.DB.Table("video_script_episodes").Where("script_id = ? AND episode_number = ?", id, i).Updates(map[string]any{"status": "FAILED", "updated_at": time.Now()}).Error
			_ = h.services.DB.Table("video_scripts").Where("id = ?", id).Updates(map[string]any{"active_step": fmt.Sprintf("EPISODE_%d_FAILED", i), "updated_at": time.Now()}).Error
			return fmt.Errorf("第%d集生成失败，已达最大重试次数", i)
		}
	}
	_ = h.services.DB.Table("video_scripts").Where("id = ?", id).Updates(map[string]any{"status": "COMPLETED", "active_step": "COMPLETED", "current_episode": episodeCount, "updated_at": time.Now()}).Error
	return nil
}

func (h *CompatHandler) retryVideoEpisode(c *gin.Context) {
	id := paramInt64(c, "id")
	episodeNumber := paramInt64(c, "episodeNumber")
	_ = h.services.DB.Table("video_script_episodes").Where("script_id = ? AND episode_number = ?", id, episodeNumber).Updates(map[string]any{
		"status": "PENDING", "content": nil, "storyboard": nil, "review_result": nil, "analysis_result": nil, "last_adjustment": nil, "word_count": 0, "generation_time": nil, "updated_at": time.Now(),
	}).Error
	_ = h.services.DB.Table("video_scripts").Where("id = ?", id).Updates(map[string]any{"current_episode": episodeNumber - 1, "current_retry_count": 0, "active_step": fmt.Sprintf("EPISODE_%d_GENERATE", episodeNumber), "status": "WORKFLOW_PAUSED", "updated_at": time.Now()}).Error
	c.Status(http.StatusOK)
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

func (h *CompatHandler) aiWorkflowText(c *gin.Context, taskName, modelID, prompt string) string {
	result, err := h.services.AI.Call(c.Request.Context(), middleware.CurrentUserID(c), prompt, modelID, nil, nil, taskName)
	if err != nil || strings.TrimSpace(result.Content) == "" {
		return "生成失败：" + valueOr(result.ErrorMessage, fmt.Sprint(err))
	}
	return result.Content
}

func (h *CompatHandler) aiWorkflowTextCtx(ctx context.Context, userID int64, taskName, modelID, prompt string) string {
	result, err := h.services.AI.Call(ctx, userID, prompt, modelID, nil, nil, taskName)
	if err != nil || strings.TrimSpace(result.Content) == "" {
		return "生成失败：" + valueOr(result.ErrorMessage, fmt.Sprint(err))
	}
	return result.Content
}

func (h *CompatHandler) aiWorkflowJSONCtx(ctx context.Context, userID int64, taskName, modelID, prompt string) map[string]any {
	result, err := h.services.AI.Call(ctx, userID, prompt, modelID, nil, nil, taskName)
	if err != nil {
		return map[string]any{"score": 0, "comments": valueOr(result.ErrorMessage, fmt.Sprint(err)), "suggestions": "AI调用失败，请重试"}
	}
	parsed := parseAIJSONObject(result.Content)
	if len(parsed) == 0 {
		return map[string]any{"score": 7, "comments": summarizeCompatText(result.Content, 500), "suggestions": "", "chapterSummary": summarizeCompatText(result.Content, 300)}
	}
	return parsed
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

func (h *CompatHandler) ensureShortWorkflowChapters(novelID int64, chapterCount int, hooks string) {
	table := h.shortChapterTable()
	if !h.services.Schema.TableExists(table) {
		return
	}
	for i := 1; i <= chapterCount; i++ {
		record := map[string]any{
			"novel_id":       novelID,
			"chapter_number": i,
			"title":          fmt.Sprintf("第%d章", i),
			"brief":          hooks,
			"status":         "PENDING",
			"updated_at":     time.Now(),
		}
		_ = h.services.DB.Table(table).Clauses(upsertClause([]string{"novel_id", "chapter_number"}, record)).Create(record).Error
	}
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
			analysis := parseJSONObject(row[analysisColumn])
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

func (h *CompatHandler) updateShortFutureHooks(ctx context.Context, userID, novelID int64, fromChapter, chapterCount int, modelID, guidance string) {
	table := h.shortChapterTable()
	prompt := fmt.Sprintf("请根据调整建议更新短篇小说第%d章到第%d章的标题和剧情核心。只输出JSON数组，每项包含 chapterNumber,title,core。\n\n调整建议：%s", fromChapter, chapterCount, guidance)
	items := parseAIJSONArray(h.aiWorkflowTextCtx(ctx, userID, "short_story_hooks_update", modelID, prompt))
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
		_ = h.services.DB.Table(table).Where("novel_id = ? AND chapter_number = ? AND status <> 'COMPLETED'", novelID, number).Updates(updates).Error
	}
}

func (h *CompatHandler) ensureVideoWorkflowEpisodes(scriptID int64, episodeCount int, hooks string) {
	if !h.services.Schema.TableExists("video_script_episodes") {
		return
	}
	for i := 1; i <= episodeCount; i++ {
		record := map[string]any{
			"script_id":      scriptID,
			"episode_number": i,
			"title":          fmt.Sprintf("第%d集", i),
			"brief":          hooks,
			"status":         "PENDING",
			"updated_at":     time.Now(),
		}
		_ = h.services.DB.Table("video_script_episodes").Clauses(upsertClause([]string{"script_id", "episode_number"}, record)).Create(record).Error
	}
}

func (h *CompatHandler) updateVideoFutureHooks(ctx context.Context, userID, scriptID int64, fromEpisode, episodeCount int, modelID, guidance string) {
	prompt := fmt.Sprintf("请根据调整建议更新短视频系列第%d集到第%d集的标题、剧情核心和悬念。只输出JSON数组，每项包含 episodeNumber,title,core。\n\n调整建议：%s", fromEpisode, episodeCount, guidance)
	items := parseAIJSONArray(h.aiWorkflowTextCtx(ctx, userID, "video_script_hooks_update", modelID, prompt))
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
		_ = h.services.DB.Table("video_script_episodes").Where("script_id = ? AND episode_number = ? AND status <> 'COMPLETED'", scriptID, number).Updates(updates).Error
	}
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
