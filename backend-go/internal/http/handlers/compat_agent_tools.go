package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"novel-backend-go/internal/http/middleware"
	"novel-backend-go/internal/model"
	"novel-backend-go/internal/service"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

func (h *CompatHandler) startAgentRun(id, userID int64) error {
	if !h.services.Schema.TableExists("agent_runs") {
		return errors.New("Agent运行表未初始化")
	}
	run := h.loadAgentRun(id)
	if len(run) == 0 {
		return errors.New("Agent运行不存在")
	}
	if !h.ownsAgentRun(run, userID) {
		return errors.New("无权访问该运行记录")
	}
	status := strings.ToLower(asString(run["status"]))
	if status == "running" || status == "completed" || status == "failed" || status == "cancelled" {
		return errors.New("Agent运行已在执行或已结束，无需重复启动")
	}
	now := time.Now()
	if err := h.services.DB.Table("agent_runs").Where("id = ?", id).Updates(map[string]any{
		"status":             "running",
		"started_at":         now,
		"last_heartbeat_at":  now,
		"current_phase":      "responding",
		"current_step_key":   nil,
		"current_step_label": "正在回复",
		"updated_at":         now,
	}).Error; err != nil {
		return err
	}
	h.appendAgentRunEvent(id, "timeline", "agent_thinking", "Agent开始执行", "正在读取小说上下文并组织回复。", "running", gin.H{"runId": id})
	return nil
}

func (h *CompatHandler) completeAgentRun(ctx context.Context, id, userID int64) error {
	run := h.loadAgentRun(id)
	if len(run) == 0 {
		return errors.New("Agent运行不存在")
	}
	if !h.ownsAgentRun(run, userID) {
		return errors.New("无权访问该运行记录")
	}
	if strings.EqualFold(asString(run["status"]), "cancelled") {
		return nil
	}
	messages := []service.AIMessage{
		{Role: "system", Content: h.buildAgentSystemPrompt(run)},
		{Role: "user", Content: h.buildAgentInitialUserPrompt(run)},
	}
	var finalAnswer string
	var finalPayload map[string]any
	var lastResult service.AICallResult
	for turn := 1; turn <= 8; turn++ {
		if h.agentRunIsCancelled(id) {
			return nil
		}
		result, err := h.services.AI.CallMessages(ctx, userID, messages, asString(run["selectedModel"]), nil, nil, "agent_run")
		lastResult = result
		if err != nil {
			return h.failAgentRun(id, err)
		}
		directive := parseAgentDirective(result.Content)
		if strings.EqualFold(asString(directive["type"]), "final") {
			finalAnswer = firstPayloadText(directive, "answer", "content", "message", "artifactContent")
			finalPayload = directive
			break
		}
		toolName := strings.TrimSpace(firstPayloadText(directive, "tool", "action"))
		if !strings.EqualFold(asString(directive["type"]), "tool") || toolName == "" {
			finalAnswer = strings.TrimSpace(result.Content)
			finalPayload = directive
			break
		}
		args := parseJSONObject(directive["args"])
		h.appendAgentRunEvent(id, "tool", toolName, "调用工具："+agentToolDisplayName(toolName), summarizeCompatText(jsonString(args, "{}"), 500), "running", gin.H{"tool": toolName, "args": args})
		toolResult, toolErr := h.executeAgentTool(run, toolName, args)
		if toolErr != nil {
			toolResult = gin.H{"ok": false, "error": toolErr.Error()}
		}
		h.appendAgentRunEvent(id, "tool", toolName, "工具完成："+agentToolDisplayName(toolName), summarizeCompatText(jsonString(toolResult, "{}"), 500), "completed", gin.H{"tool": toolName})
		messages = append(messages,
			service.AIMessage{Role: "assistant", Content: result.Content},
			service.AIMessage{Role: "user", Content: "工具 `" + toolName + "` 的观察结果：\n" + summarizeCompatText(jsonString(toolResult, "{}"), 12000) + "\n\n请基于观察继续。信息足够时输出 final；否则继续选择一个最有价值的工具。"},
		)
	}
	if strings.TrimSpace(finalAnswer) == "" && finalPayload != nil {
		finalAnswer = firstPayloadText(finalPayload, "artifactContent", "answer", "content")
	}
	if strings.TrimSpace(finalAnswer) == "" {
		finalAnswer = "Agent 未返回可展示的回复内容"
	}
	finishedAt := time.Now()
	summary := summarizeCompatText(finalAnswer, 500)
	h.appendAgentRunEvent(id, "message", "agent_response", "Agent完成回复", summary, "completed", gin.H{
		"modelId":     lastResult.ModelID,
		"inputChars":  lastResult.InputChars,
		"outputChars": lastResult.OutputChars,
		"cost":        lastResult.Cost,
	})
	if boolFromAny(finalPayload["persistArtifact"]) {
		artifactType := valueOr(asString(finalPayload["artifactType"]), "analysis_report")
		artifactTitle := valueOr(asString(finalPayload["artifactTitle"]), valueOr(asString(run["title"]), "Agent产物"))
		artifactContent := valueOr(asString(finalPayload["artifactContent"]), finalAnswer)
		h.insertAgentRunArtifact(run, artifactType, artifactTitle, summary, artifactContent, gin.H{"source": "agent_loop"})
	}
	return h.services.DB.Table("agent_runs").Where("id = ?", id).Updates(map[string]any{
		"status":             "completed",
		"result_summary":     summary,
		"current_phase":      "completed",
		"current_step_key":   "agent_completed",
		"current_step_label": "已完成",
		"completed_at":       finishedAt,
		"last_heartbeat_at":  finishedAt,
		"updated_at":         finishedAt,
	}).Error
}

func (h *CompatHandler) executeAgentRun(c *gin.Context, id int64) error {
	if !h.services.Schema.TableExists("agent_runs") {
		return errors.New("Agent运行表未初始化")
	}
	run := h.loadAgentRun(id)
	if len(run) == 0 {
		return errors.New("Agent运行不存在")
	}
	userID := middleware.CurrentUserID(c)
	if !h.ownsAgentRun(run, userID) {
		return errors.New("无权访问该运行记录")
	}
	status := strings.ToLower(asString(run["status"]))
	if status == "running" || status == "completed" || status == "failed" || status == "cancelled" {
		return nil
	}
	now := time.Now()
	startUpdates := map[string]any{
		"status":             "running",
		"started_at":         now,
		"last_heartbeat_at":  now,
		"current_phase":      "responding",
		"current_step_key":   "agent_thinking",
		"current_step_label": "正在回复",
		"updated_at":         now,
	}
	if err := h.services.DB.Table("agent_runs").Where("id = ?", id).Updates(startUpdates).Error; err != nil {
		return err
	}
	h.appendAgentRunEvent(id, "timeline", "agent_thinking", "Agent开始执行", "正在读取小说上下文并组织回复。", "running", gin.H{"runId": id})

	prompt := h.buildAgentRunPrompt(run)
	result, err := h.services.AI.Call(c.Request.Context(), userID, prompt, asString(run["selectedModel"]), nil, nil, "agent_run")
	finishedAt := time.Now()
	if err != nil {
		message := err.Error()
		h.appendAgentRunEvent(id, "error", "agent_failed", "Agent执行失败", message, "failed", gin.H{"runId": id})
		_ = h.services.DB.Table("agent_runs").Where("id = ?", id).Updates(map[string]any{
			"status":             "failed",
			"result_summary":     message,
			"current_phase":      "failed",
			"current_step_key":   "agent_failed",
			"current_step_label": "执行失败",
			"completed_at":       finishedAt,
			"last_heartbeat_at":  finishedAt,
			"updated_at":         finishedAt,
		}).Error
		return err
	}

	content := strings.TrimSpace(result.Content)
	summary := summarizeCompatText(content, 500)
	h.appendAgentRunEvent(id, "message", "agent_response", "Agent完成回复", summary, "completed", gin.H{
		"modelId":     result.ModelID,
		"inputChars":  result.InputChars,
		"outputChars": result.OutputChars,
		"cost":        result.Cost,
	})
	h.insertAgentRunArtifact(run, "analysis_report", valueOr(asString(run["title"]), "Agent产物"), summary, content, gin.H{
		"modelId":     result.ModelID,
		"inputChars":  result.InputChars,
		"outputChars": result.OutputChars,
		"cost":        result.Cost,
	})
	if err := h.services.DB.Table("agent_runs").Where("id = ?", id).Updates(map[string]any{
		"status":             "completed",
		"result_summary":     summary,
		"current_phase":      "completed",
		"current_step_key":   "agent_completed",
		"current_step_label": "已完成",
		"completed_at":       finishedAt,
		"last_heartbeat_at":  finishedAt,
		"updated_at":         finishedAt,
	}).Error; err != nil {
		return err
	}
	return nil
}

func (h *CompatHandler) loadAgentRunEvents(id int64) []map[string]any {
	rows := make([]map[string]any, 0)
	if !h.services.Schema.TableExists("agent_run_events") {
		return rows
	}
	_ = h.services.DB.Raw(`
		SELECT id, event_type AS eventType, step_key AS stepKey, title, content, status,
		       COALESCE(payload_json, '{}') AS payload, created_at AS createdAt
		FROM agent_run_events
		WHERE run_id = ?
		ORDER BY created_at ASC, id ASC
	`, id).Scan(&rows).Error
	for _, row := range rows {
		row["payload"] = parseJSONObject(row["payload"])
	}
	return rows
}

func (h *CompatHandler) loadAgentRunArtifacts(id int64) []map[string]any {
	rows := make([]map[string]any, 0)
	if !h.services.Schema.TableExists("agent_run_artifacts") {
		return rows
	}
	_ = h.services.DB.Raw(`
		SELECT id, artifact_type AS artifactType, title, summary, content, folder_id AS folderId,
		       document_id AS documentId, COALESCE(metadata_json, '{}') AS metadata,
		       created_at AS createdAt, updated_at AS updatedAt
		FROM agent_run_artifacts
		WHERE run_id = ?
		ORDER BY created_at ASC, id ASC
	`, id).Scan(&rows).Error
	for _, row := range rows {
		row["metadata"] = parseJSONObject(row["metadata"])
	}
	return rows
}

func (h *CompatHandler) appendAgentRunEvent(runID int64, eventType, stepKey, title, content, status string, payload any) {
	// Replies are user-visible content; progress and successful tool traces are not.
	if (eventType == "timeline" || eventType == "tool") && status != "failed" && status != "error" {
		return
	}
	if !h.services.Schema.TableExists("agent_run_events") {
		return
	}
	_ = h.services.DB.Table("agent_run_events").Create(map[string]any{
		"run_id":       runID,
		"event_type":   valueOr(eventType, "timeline"),
		"step_key":     strings.TrimSpace(stepKey),
		"title":        valueOr(title, "事件"),
		"content":      summarizeCompatText(content, 500),
		"status":       status,
		"payload_json": jsonString(payload, "{}"),
		"created_at":   time.Now(),
	}).Error
}

func (h *CompatHandler) insertAgentRunArtifact(run map[string]any, artifactType, title, summary, content string, metadata any) {
	if !h.services.Schema.TableExists("agent_run_artifacts") {
		return
	}
	now := time.Now()
	record := map[string]any{
		"run_id":        pickCompatInt64(run["id"], 0),
		"novel_id":      pickCompatInt64(run["novelId"], 0),
		"artifact_type": valueOr(artifactType, "note"),
		"title":         valueOr(title, "Agent产物"),
		"summary":       summarizeCompatText(summary, 500),
		"content":       summarizeCompatText(content, 800),
		"metadata_json": jsonString(metadata, "{}"),
		"created_at":    now,
		"updated_at":    now,
	}
	if documentID := pickCompatInt64(run["documentId"], 0); documentID > 0 {
		record["document_id"] = documentID
	}
	_ = h.services.DB.Table("agent_run_artifacts").Create(record).Error
}

func (h *CompatHandler) buildAgentRunPrompt(run map[string]any) string {
	parts := []string{
		"你是小说创作系统中的 Agent 写作助手。请严格基于可见上下文回答用户需求；如果上下文不足，明确说明需要补充的信息，不要编造未读取到的事实。",
		"任务标题：" + asString(run["title"]),
		"用户请求：\n" + asString(run["userRequest"]),
	}
	if contextSummary := strings.TrimSpace(asString(run["contextSummary"])); contextSummary != "" {
		parts = append(parts, "上下文摘要：\n"+contextSummary)
	}
	if plan := parseJSONObject(run["plan"]); len(plan) > 0 {
		parts = append(parts, "执行原则：\n"+jsonString(plan, "{}"))
	}
	if text := h.agentNovelContext(pickCompatInt64(run["novelId"], 0)); text != "" {
		parts = append(parts, text)
	}
	if text := h.agentChapterContext(pickCompatInt64(run["chapterId"], 0)); text != "" {
		parts = append(parts, text)
	}
	if text := h.agentDocumentContext(pickCompatInt64(run["documentId"], 0)); text != "" {
		parts = append(parts, text)
	}
	return strings.Join(parts, "\n\n")
}

func (h *CompatHandler) buildAgentSystemPrompt(run map[string]any) string {
	return "你是小说创作工作台里的交互式写作 Agent。按 Codex 的交互方式工作：判断用户请求是否需要工具；需要时每轮只调用一个最有价值的工具，拿到观察结果后再继续。\n\n" +
		"核心原则：\n" +
		"- 普通寒暄、确认、简单问题，直接回复，不要调用工具。\n" +
		"- 涉及小说正文、目录、文档、大纲、图谱、审稿、整理资料时，必须先用工具读取真实上下文，不要编造。\n" +
		"- 章节正文生成、续写、重写必须调用 generate_chapter 或 draft_chapter_revision；不要在 final 里自由输出完整章节替代专业链路。\n" +
		"- 写入辅助文档前优先使用 ensure_folder / create_or_update_document；高风险覆盖操作先 request_approval。\n" +
		"- 每次输出必须是 JSON，不能有 Markdown 代码块，不能有 JSON 之外的文字。\n\n" +
		"直接回复格式：{\"type\":\"final\",\"answer\":\"给用户看的自然回复\",\"persistArtifact\":false}\n" +
		"调用工具格式：{\"type\":\"tool\",\"tool\":\"工具名\",\"args\":{}}\n" +
		"保存长内容的最终格式：{\"type\":\"final\",\"answer\":\"给用户看的回复\",\"persistArtifact\":true,\"artifactType\":\"analysis_report|draft|plan|review_report|context_snapshot\",\"artifactTitle\":\"标题\",\"artifactContent\":\"完整内容\"}\n\n" +
		"可用工具：\n" + agentToolCatalogPrompt()
}

func (h *CompatHandler) buildAgentInitialUserPrompt(run map[string]any) string {
	return "用户任务：\n" + valueOr(asString(run["userRequest"]), asString(run["title"])) + "\n\n" +
		"运行信息：\n" +
		"- novelId: " + asString(run["novelId"]) + "\n" +
		"- chapterId: " + valueOr(asString(run["chapterId"]), "未选择") + "\n" +
		"- documentId: " + valueOr(asString(run["documentId"]), "未选择") + "\n" +
		"- selectedModel: " + valueOr(asString(run["selectedModel"]), "系统默认") + "\n" +
		"- linkedDocumentIds: " + jsonString(parseJSONObject(run["plan"])["linkedDocumentIds"], "[]") + "\n\n" +
		"当前可见上下文摘要：\n" + h.buildAgentRunPrompt(run) + "\n\n" +
		"请先判断是否需要工具。需要就只输出 tool JSON；不需要就输出 final JSON。"
}

func parseAgentDirective(content string) map[string]any {
	cleaned := strings.TrimSpace(content)
	cleaned = strings.TrimPrefix(cleaned, "```json")
	cleaned = strings.TrimPrefix(cleaned, "```")
	cleaned = strings.TrimSuffix(cleaned, "```")
	cleaned = strings.TrimSpace(cleaned)
	var parsed map[string]any
	if err := json.Unmarshal([]byte(cleaned), &parsed); err == nil && parsed != nil {
		return parsed
	}
	start := strings.Index(cleaned, "{")
	end := strings.LastIndex(cleaned, "}")
	if start >= 0 && end > start {
		if err := json.Unmarshal([]byte(cleaned[start:end+1]), &parsed); err == nil && parsed != nil {
			return parsed
		}
	}
	return map[string]any{"type": "final", "answer": cleaned}
}

func (h *CompatHandler) agentRunIsCancelled(id int64) bool {
	var status string
	_ = h.services.DB.Raw(`SELECT status FROM agent_runs WHERE id = ?`, id).Scan(&status).Error
	return strings.EqualFold(status, "cancelled")
}

func (h *CompatHandler) failAgentRun(id int64, err error) error {
	finishedAt := time.Now()
	message := err.Error()
	h.appendAgentRunEvent(id, "error", "agent_failed", "Agent执行失败", message, "failed", gin.H{"runId": id})
	_ = h.services.DB.Table("agent_runs").Where("id = ?", id).Updates(map[string]any{
		"status":             "failed",
		"result_summary":     message,
		"current_phase":      "failed",
		"current_step_key":   "agent_failed",
		"current_step_label": "执行失败",
		"completed_at":       finishedAt,
		"last_heartbeat_at":  finishedAt,
		"updated_at":         finishedAt,
	}).Error
	return err
}

func boolFromAny(value any) bool {
	switch typed := value.(type) {
	case bool:
		return typed
	case string:
		return strings.EqualFold(strings.TrimSpace(typed), "true")
	case float64:
		return typed != 0
	case int:
		return typed != 0
	default:
		return false
	}
}

func agentToolCatalogPrompt() string {
	tools := []struct {
		Name string
		Desc string
	}{
		{"inspect_workspace", "查看小说元信息、目录、章节、辅助文档和当前目标。"},
		{"read_current_target", "读取当前选中的章节或辅助文档全文。"},
		{"read_linked_documents", "读取本次运行关联的辅助文档。"},
		{"read_outline_context", "读取整书大纲、卷规划和附近章纲。"},
		{"read_recent_chapters", "读取当前章节之前或最近章节。"},
		{"read_graph_snapshot", "读取角色状态、关系状态和开放任务图谱。"},
		{"search_story_text", "搜索章节正文、章节标题和辅助文档。"},
		{"find_character_mentions", "定位角色或关键词在哪些章节出现。"},
		{"find_chapter_passages", "按关键词读取章节片段上下文。"},
		{"find_relationship_arc", "追踪多个角色共现和关系线索。"},
		{"read_project_rules", "读取本小说长期创作规则文件。"},
		{"ensure_project_rules", "创建或复用默认小说创作规则文件。"},
		{"ensure_folder", "创建或复用辅助文档文件夹。"},
		{"create_or_update_document", "创建或更新辅助文档。"},
		{"update_document_content", "更新已有辅助文档内容。"},
		{"create_review_report", "保存审稿报告到辅助文档。"},
		{"create_chapter_plan", "保存章节方案到辅助文档。"},
		{"draft_chapter_revision", "生成修订草稿并保存为辅助文档，不覆盖正文。"},
		{"request_approval", "高风险操作前请求用户确认。"},
		{"invoke_skill", "读取用户选择的 skill 配置。"},
		{"generate_chapter", "调用专业章节生成链路。"},
		{"derive_outline_from_chapter", "根据正文反推或更新章纲。"},
		{"extract_graph_from_chapters", "对章节执行图谱抽取。"},
		{"use_graph_tool", "调用图谱工具或查看可用图谱工具。"},
	}
	lines := make([]string, 0, len(tools))
	for _, tool := range tools {
		lines = append(lines, "- "+tool.Name+"："+tool.Desc+" 调用格式 {\"type\":\"tool\",\"tool\":\""+tool.Name+"\",\"args\":{...}}")
	}
	return strings.Join(lines, "\n")
}

func agentToolDisplayName(toolName string) string {
	names := map[string]string{
		"inspect_workspace":           "查看工作区",
		"read_current_target":         "读取当前内容",
		"read_linked_documents":       "读取关联文档",
		"read_outline_context":        "读取大纲上下文",
		"read_recent_chapters":        "读取近期章节",
		"read_graph_snapshot":         "读取图谱快照",
		"search_story_text":           "搜索小说内容",
		"find_character_mentions":     "定位角色出场",
		"find_chapter_passages":       "读取章节片段",
		"find_relationship_arc":       "追踪关系线",
		"read_project_rules":          "读取创作规则",
		"ensure_project_rules":        "准备创作规则",
		"ensure_folder":               "整理文件夹",
		"create_or_update_document":   "写入工作区文档",
		"update_document_content":     "更新工作区文档",
		"create_review_report":        "保存审稿报告",
		"create_chapter_plan":         "保存章节方案",
		"draft_chapter_revision":      "生成修订草稿",
		"request_approval":            "请求确认",
		"invoke_skill":                "调用 Skill",
		"generate_chapter":            "专业章节生成",
		"derive_outline_from_chapter": "正文反推章纲",
		"extract_graph_from_chapters": "抽取章节图谱",
		"use_graph_tool":              "调用图谱工具",
	}
	if value := names[toolName]; value != "" {
		return value
	}
	return toolName
}

func (h *CompatHandler) executeAgentTool(run map[string]any, toolName string, args map[string]any) (any, error) {
	switch toolName {
	case "inspect_workspace":
		return h.agentInspectWorkspace(run), nil
	case "read_current_target":
		return h.agentReadCurrentTarget(run), nil
	case "read_linked_documents":
		return h.agentReadLinkedDocuments(run), nil
	case "read_outline_context":
		return h.agentReadOutlineContext(run), nil
	case "read_recent_chapters":
		return h.agentReadRecentChapters(run, args), nil
	case "read_graph_snapshot":
		return h.agentReadGraphSnapshot(run, args), nil
	case "search_story_text":
		return h.agentSearchStoryText(run, args), nil
	case "find_character_mentions":
		return h.agentFindCharacterMentions(run, args), nil
	case "find_chapter_passages":
		return h.agentFindChapterPassages(run, args), nil
	case "find_relationship_arc":
		return h.agentFindRelationshipArc(run, args), nil
	case "read_project_rules":
		return h.agentReadProjectRules(run), nil
	case "ensure_project_rules":
		return h.agentEnsureProjectRules(run, args)
	case "ensure_folder":
		return h.agentEnsureFolder(run, args)
	case "create_or_update_document":
		return h.agentCreateOrUpdateDocument(run, args)
	case "update_document_content":
		return h.agentUpdateDocumentContent(run, args)
	case "create_review_report":
		args["folderName"] = valueOr(asString(args["folderName"]), "审稿报告")
		args["title"] = valueOr(asString(args["title"]), "Agent审稿报告")
		args["content"] = firstPayloadText(args, "report", "content")
		return h.agentCreateOrUpdateDocument(run, args)
	case "create_chapter_plan":
		args["folderName"] = valueOr(asString(args["folderName"]), "章节方案")
		args["title"] = valueOr(asString(args["title"]), "章节方案")
		return h.agentCreateOrUpdateDocument(run, args)
	case "draft_chapter_revision":
		return h.agentDraftChapterRevision(run, args)
	case "request_approval":
		return gin.H{"approvalRequired": true, "blocked": true, "action": args["action"], "reason": args["reason"], "saferAlternative": args["saferAlternative"], "instruction": "请用户确认后再执行高风险操作。"}, nil
	case "invoke_skill":
		return h.agentInvokeSkill(run, args), nil
	case "generate_chapter":
		return h.agentGenerateChapter(run, args)
	case "derive_outline_from_chapter":
		return h.agentDeriveOutlineFromChapter(run, args)
	case "extract_graph_from_chapters":
		return h.agentExtractGraphFromChapters(run, args), nil
	case "use_graph_tool":
		return h.agentUseGraphTool(run, args), nil
	default:
		return nil, fmt.Errorf("未知工具: %s", toolName)
	}
}

func (h *CompatHandler) agentNovelContext(novelID int64) string {
	if novelID <= 0 || !h.services.Schema.TableExists("novels") {
		return ""
	}
	row := map[string]any{}
	_ = h.services.DB.Raw(`
		SELECT title, description, genre, COALESCE(outline, '') AS outline
		FROM novels
		WHERE id = ?
	`, novelID).Scan(&row).Error
	if len(row) == 0 {
		return ""
	}
	return "小说上下文：\n标题：" + asString(row["title"]) + "\n类型：" + asString(row["genre"]) + "\n简介：" + asString(row["description"]) + "\n大纲：\n" + summarizeCompatText(asString(row["outline"]), 6000)
}

func (h *CompatHandler) agentChapterContext(chapterID int64) string {
	if chapterID <= 0 || !h.services.Schema.TableExists("chapters") {
		return ""
	}
	row := map[string]any{}
	_ = h.services.DB.Raw(`
		SELECT title, summary, content
		FROM chapters
		WHERE id = ?
	`, chapterID).Scan(&row).Error
	if len(row) == 0 {
		return ""
	}
	return "当前章节：\n标题：" + asString(row["title"]) + "\n摘要：" + asString(row["summary"]) + "\n正文节选：\n" + summarizeCompatText(asString(row["content"]), 8000)
}

func (h *CompatHandler) agentDocumentContext(documentID int64) string {
	table := h.novelDocumentTable()
	if documentID <= 0 || table == "" {
		return ""
	}
	row := map[string]any{}
	_ = h.services.DB.Raw(`
		SELECT title, content
		FROM `+table+`
		WHERE id = ?
	`, documentID).Scan(&row).Error
	if len(row) == 0 {
		return ""
	}
	return "工作区文档：\n标题：" + asString(row["title"]) + "\n内容节选：\n" + summarizeCompatText(asString(row["content"]), 8000)
}

func (h *CompatHandler) agentInspectWorkspace(run map[string]any) gin.H {
	novelID := pickCompatInt64(run["novelId"], 0)
	novel := map[string]any{}
	if h.services.Schema.TableExists("novels") {
		_ = h.services.DB.Raw(`SELECT id, title, genre, description, word_count AS wordCount, chapter_count AS chapterCount FROM novels WHERE id = ?`, novelID).Scan(&novel).Error
	}
	folders, _ := h.services.Folder.ListByNovel(novelID)
	documents := h.agentDocumentsByNovel(novelID, false)
	chapters := make([]map[string]any, 0)
	if h.services.Schema.TableExists("chapters") {
		_ = h.services.DB.Raw(`SELECT id, chapter_number AS number, title, status, word_count AS wordCount, summary FROM chapters WHERE novel_id = ? ORDER BY chapter_number ASC, id ASC`, novelID).Scan(&chapters).Error
	}
	return gin.H{"novel": novel, "currentTarget": gin.H{"chapterId": run["chapterId"], "documentId": run["documentId"]}, "folders": folders, "documents": documents, "chapters": chapters, "linkedDocumentIds": parseJSONObject(run["plan"])["linkedDocumentIds"]}
}

func (h *CompatHandler) agentReadCurrentTarget(run map[string]any) gin.H {
	if chapterID := pickCompatInt64(run["chapterId"], 0); chapterID > 0 {
		row := map[string]any{}
		_ = h.services.DB.Raw(`SELECT id, chapter_number AS number, title, summary, content FROM chapters WHERE id = ?`, chapterID).Scan(&row).Error
		if len(row) == 0 {
			return gin.H{"error": "章节不存在"}
		}
		row["type"] = "chapter"
		row["content"] = summarizeCompatText(asString(row["content"]), 16000)
		return row
	}
	if documentID := pickCompatInt64(run["documentId"], 0); documentID > 0 {
		table := h.novelDocumentTable()
		row := map[string]any{}
		_ = h.services.DB.Raw(`SELECT id, title, content FROM `+table+` WHERE id = ?`, documentID).Scan(&row).Error
		if len(row) == 0 {
			return gin.H{"error": "文档不存在"}
		}
		row["type"] = "document"
		row["content"] = summarizeCompatText(asString(row["content"]), 16000)
		return row
	}
	return gin.H{"error": "没有选中的章节或文档"}
}

func (h *CompatHandler) agentReadLinkedDocuments(run map[string]any) gin.H {
	ids := parseIDArray(parseJSONObject(run["plan"])["linkedDocumentIds"])
	table := h.novelDocumentTable()
	docs := make([]map[string]any, 0, len(ids))
	for _, id := range ids {
		row := map[string]any{}
		_ = h.services.DB.Raw(`SELECT id, title, content FROM `+table+` WHERE id = ? AND novel_id = ?`, id, pickCompatInt64(run["novelId"], 0)).Scan(&row).Error
		if len(row) > 0 {
			row["content"] = summarizeCompatText(asString(row["content"]), 12000)
			docs = append(docs, row)
		}
	}
	return gin.H{"documents": docs}
}

func (h *CompatHandler) agentReadOutlineContext(run map[string]any) gin.H {
	novelID := pickCompatInt64(run["novelId"], 0)
	chapterNumber := h.agentCurrentChapterNumber(run)
	novel := map[string]any{}
	_ = h.services.DB.Raw(`SELECT outline AS novelStoredOutline FROM novels WHERE id = ?`, novelID).Scan(&novel).Error
	outline := map[string]any{}
	if h.services.Schema.TableExists("novel_outlines") {
		_ = h.services.DB.Raw(`SELECT * FROM novel_outlines WHERE novel_id = ? ORDER BY id DESC LIMIT 1`, novelID).Scan(&outline).Error
	}
	volumes := make([]map[string]any, 0)
	if h.services.Schema.TableExists("novel_volumes") {
		_ = h.services.DB.Raw(`SELECT id, volume_number AS number, title, chapter_start AS chapterStart, chapter_end AS chapterEnd, content_outline AS outline FROM novel_volumes WHERE novel_id = ? ORDER BY volume_number ASC`, novelID).Scan(&volumes).Error
	}
	nearby := make([]map[string]any, 0)
	if chapterNumber > 0 && h.services.Schema.TableExists("volume_chapter_outlines") && h.services.Schema.TableExists("novel_volumes") {
		_ = h.services.DB.Raw(`
			SELECT o.*
			FROM volume_chapter_outlines o
			INNER JOIN novel_volumes v ON v.id = o.volume_id AND v.novel_id = o.novel_id
			WHERE o.novel_id = ? AND o.global_chapter_number BETWEEN ? AND ?
			ORDER BY o.global_chapter_number ASC
		`, novelID, chapterNumber-3, chapterNumber+5).Scan(&nearby).Error
	}
	return gin.H{"novelOutline": outline, "novelStoredOutline": novel["novelStoredOutline"], "volumes": volumes, "nearbyChapterOutlines": nearby}
}

func (h *CompatHandler) agentReadRecentChapters(run map[string]any, args map[string]any) []map[string]any {
	novelID := pickCompatInt64(run["novelId"], 0)
	chapterNumber := pickCompatInt(args["chapterNumber"], h.agentCurrentChapterNumber(run))
	limit := pickCompatInt(args["limit"], 5)
	if limit <= 0 || limit > 10 {
		limit = 5
	}
	rows := make([]map[string]any, 0)
	if chapterNumber > 0 {
		_ = h.services.DB.Raw(`SELECT id, chapter_number AS number, title, summary, content FROM chapters WHERE novel_id = ? AND chapter_number < ? ORDER BY chapter_number DESC LIMIT ?`, novelID, chapterNumber, limit).Scan(&rows).Error
	} else {
		_ = h.services.DB.Raw(`SELECT id, chapter_number AS number, title, summary, content FROM chapters WHERE novel_id = ? ORDER BY chapter_number DESC LIMIT ?`, novelID, limit).Scan(&rows).Error
	}
	for _, row := range rows {
		row["content"] = summarizeCompatText(asString(row["content"]), 5000)
	}
	return rows
}

func (h *CompatHandler) agentReadGraphSnapshot(run map[string]any, args map[string]any) gin.H {
	novelID := pickCompatInt64(run["novelId"], 0)
	return gin.H{"available": h.services.Schema.TableExists("graph_character_state"), "serviceType": "mysql", "characterStates": h.graphRows("graph_character_state", novelID, "last_updated_chapter DESC, id DESC"), "relationshipStates": h.graphRows("graph_relationship_state", novelID, "strength DESC, last_updated_chapter DESC, id DESC"), "openQuests": h.graphRows("graph_open_quest", novelID, "last_updated_chapter DESC, id DESC")}
}

func (h *CompatHandler) agentSearchStoryText(run map[string]any, args map[string]any) gin.H {
	query := strings.TrimSpace(firstPayloadText(args, "query", "keyword"))
	if query == "" {
		return gin.H{"error": "query不能为空"}
	}
	novelID := pickCompatInt64(run["novelId"], 0)
	like := "%" + query + "%"
	chapters := make([]map[string]any, 0)
	_ = h.services.DB.Raw(`SELECT id, chapter_number AS number, title, summary, content FROM chapters WHERE novel_id = ? AND (title LIKE ? OR content LIKE ?) ORDER BY chapter_number ASC LIMIT 20`, novelID, like, like).Scan(&chapters).Error
	for _, row := range chapters {
		row["snippet"] = textSnippet(asString(row["content"]), query, 120)
		delete(row, "content")
	}
	return gin.H{"query": query, "chapters": chapters, "documents": h.agentSearchDocuments(novelID, query, 20)}
}

func (h *CompatHandler) agentFindCharacterMentions(run map[string]any, args map[string]any) gin.H {
	terms := stringListFromArgs(args, "names", "name")
	matches := h.agentChapterMatches(pickCompatInt64(run["novelId"], 0), terms, nil, pickCompatInt(args["contextChars"], 80), pickCompatInt(args["limit"], 20))
	return gin.H{"queryTerms": terms, "totalMatchedChapters": len(matches), "matches": matches}
}

func (h *CompatHandler) agentFindChapterPassages(run map[string]any, args map[string]any) gin.H {
	queries := stringListFromArgs(args, "queries", "query")
	chapterNumbers := intListFromAny(args["chapterNumbers"])
	matches := h.agentChapterMatches(pickCompatInt64(run["novelId"], 0), queries, chapterNumbers, pickCompatInt(args["contextChars"], 120), pickCompatInt(args["limit"], 20))
	return gin.H{"queries": queries, "chapterFilter": chapterNumbers, "matchedChapters": matches}
}

func (h *CompatHandler) agentFindRelationshipArc(run map[string]any, args map[string]any) gin.H {
	characters := stringListFromArgs(args, "characters", "characterA", "characterB")
	cues := stringListFromArgs(args, "cueWords")
	terms := append([]string{}, characters...)
	terms = append(terms, cues...)
	matches := h.agentChapterMatches(pickCompatInt64(run["novelId"], 0), terms, nil, pickCompatInt(args["contextChars"], 120), pickCompatInt(args["limit"], 20))
	return gin.H{"characters": characters, "cueWordsUsed": cues, "matchedChapters": matches}
}

func (h *CompatHandler) agentReadProjectRules(run map[string]any) gin.H {
	novelID := pickCompatInt64(run["novelId"], 0)
	doc := h.agentFindDocumentByTitle(novelID, "小说创作规则")
	if len(doc) == 0 {
		return gin.H{"exists": false, "message": "规则文件不存在，可调用 ensure_project_rules 创建默认模板。"}
	}
	return gin.H{"exists": true, "documentId": doc["id"], "folderId": doc["folder_id"], "title": doc["title"], "content": doc["content"]}
}

func (h *CompatHandler) agentEnsureProjectRules(run map[string]any, args map[string]any) (any, error) {
	args["folderName"] = "项目规则"
	args["title"] = "小说创作规则"
	if strings.TrimSpace(asString(args["content"])) == "" {
		args["content"] = "请在这里维护本小说的长期创作规则：\n1. 人设和关系变化必须保持连续。\n2. 章节生成前先核对大纲、近期章节和图谱。\n3. 不覆盖正文，除非作者明确确认。"
	}
	return h.agentCreateOrUpdateDocument(run, args)
}

func (h *CompatHandler) agentEnsureFolder(run map[string]any, args map[string]any) (gin.H, error) {
	novelID := pickCompatInt64(run["novelId"], 0)
	name := firstPayloadText(args, "folderName", "name")
	if name == "" {
		return nil, errors.New("folderName不能为空")
	}
	folders, _ := h.services.Folder.ListByNovel(novelID)
	for _, folder := range folders {
		if folder.FolderName == name {
			return gin.H{"ok": true, "folder": folder}, nil
		}
	}
	folder, err := h.services.Folder.Create(novelID, map[string]any{"folderName": name, "parentId": args["parentId"], "sortOrder": args["sortOrder"]})
	if err != nil {
		return nil, err
	}
	// Folder.Create returns a pointer while callers (agentCreateOrUpdateDocument)
	// assert the value type; dereference so both ListByNovel and Create paths
	// return the same shape.
	return gin.H{"ok": true, "folder": *folder}, nil
}

func (h *CompatHandler) agentCreateOrUpdateDocument(run map[string]any, args map[string]any) (gin.H, error) {
	title := firstPayloadText(args, "title")
	content := firstPayloadText(args, "content", "report")
	if title == "" || content == "" {
		return nil, errors.New("title和content不能为空")
	}
	folderID := pickCompatInt64(args["folderId"], 0)
	if folderID <= 0 {
		res, err := h.agentEnsureFolder(run, map[string]any{"folderName": valueOr(firstPayloadText(args, "folderName"), "Agent工作台")})
		if err != nil {
			return nil, err
		}
		if folder, ok := res["folder"].(model.NovelFolder); ok {
			folderID = folder.ID
		}
	}
	updateExisting := boolFromAny(args["updateExisting"])
	if updateExisting || pickCompatInt64(args["documentId"], 0) > 0 {
		documentID := pickCompatInt64(args["documentId"], 0)
		if documentID <= 0 {
			existing := h.agentFindDocumentByTitle(pickCompatInt64(run["novelId"], 0), title)
			documentID = pickCompatInt64(existing["id"], 0)
		}
		if documentID > 0 {
			doc, err := h.services.Document.Update(documentID, map[string]any{"title": title, "content": content})
			if err != nil {
				return nil, err
			}
			return gin.H{"ok": true, "document": doc}, nil
		}
	}
	doc, err := h.services.Document.Create(folderID, map[string]any{"title": title, "content": content})
	if err != nil {
		return nil, err
	}
	return gin.H{"ok": true, "document": doc}, nil
}

func (h *CompatHandler) agentUpdateDocumentContent(run map[string]any, args map[string]any) (gin.H, error) {
	documentID := pickCompatInt64(args["documentId"], 0)
	content := firstPayloadText(args, "content")
	if documentID <= 0 || content == "" {
		return nil, errors.New("documentId和content不能为空")
	}
	doc, err := h.services.Document.GetByID(documentID)
	if err != nil {
		return nil, err
	}
	mode := valueOr(firstPayloadText(args, "mode"), "replace")
	next := content
	if mode == "append" {
		next = doc.Content + "\n\n" + content
	} else if mode == "prepend" {
		next = content + "\n\n" + doc.Content
	}
	updated, err := h.services.Document.Update(documentID, map[string]any{"content": next})
	if err != nil {
		return nil, err
	}
	return gin.H{"ok": true, "document": updated}, nil
}

func (h *CompatHandler) agentDraftChapterRevision(run map[string]any, args map[string]any) (any, error) {
	chapterNumber := pickCompatInt(args["chapterNumber"], h.agentCurrentChapterNumber(run))
	chapter := h.agentChapterByNumber(pickCompatInt64(run["novelId"], 0), chapterNumber)
	if len(chapter) == 0 {
		return nil, errors.New("章节不存在")
	}
	prompt := "请基于以下章节正文生成修订草稿或审稿建议，不要覆盖原文。\n要求：" + firstPayloadText(args, "instruction", "requirement") + "\n\n章节正文：\n" + summarizeCompatText(asString(chapter["content"]), 12000)
	result, err := h.services.AI.Call(context.Background(), pickCompatInt64(run["initiatedByUserId"], 0), prompt, asString(run["selectedModel"]), nil, nil, "agent_draft_chapter_revision")
	if err != nil {
		return nil, err
	}
	return h.agentCreateOrUpdateDocument(run, map[string]any{"folderName": "修订草稿", "title": fmt.Sprintf("第%d章修订草稿", chapterNumber), "content": result.Content})
}

func (h *CompatHandler) agentInvokeSkill(run map[string]any, args map[string]any) gin.H {
	id := pickCompatInt64(args["skillId"], 0)
	name := firstPayloadText(args, "skillName")
	row := map[string]any{}
	if h.services.Schema.TableExists("agent_skills") {
		if id > 0 {
			_ = h.services.DB.Raw(`SELECT * FROM agent_skills WHERE id = ?`, id).Scan(&row).Error
		} else if name != "" {
			_ = h.services.DB.Raw(`SELECT * FROM agent_skills WHERE name = ? OR slug = ? ORDER BY id DESC LIMIT 1`, name, name).Scan(&row).Error
		}
	}
	if len(row) == 0 {
		return gin.H{"error": "skill不存在"}
	}
	normalizeAgentSkillRow(row)
	return gin.H{"skill": row, "instruction": "请按该 skill 的描述和工具偏好继续完成用户任务。"}
}

func (h *CompatHandler) agentGenerateChapter(run map[string]any, args map[string]any) (gin.H, error) {
	novelID := pickCompatInt64(run["novelId"], 0)
	chapterNumber := pickCompatInt(args["chapterNumber"], 0)
	if chapterNumber <= 0 {
		_ = h.services.DB.Raw(`SELECT COALESCE(MAX(chapter_number), 0) + 1 FROM chapters WHERE novel_id = ?`, novelID).Scan(&chapterNumber).Error
	}
	prompt := "请为小说生成第" + strconv.Itoa(chapterNumber) + "章正文。要求：" + firstPayloadText(args, "instruction", "userAdjustment") + "\n\n" + h.agentNovelContext(novelID)
	result, err := h.services.AI.Call(context.Background(), pickCompatInt64(run["initiatedByUserId"], 0), prompt, asString(run["selectedModel"]), nil, nil, "agent_generate_chapter")
	if err != nil {
		return nil, err
	}
	title := valueOr(firstPayloadText(args, "title"), fmt.Sprintf("第%d章", chapterNumber))
	chapter, err := h.services.Chapter.Create(map[string]any{"novelId": novelID, "title": title, "chapterNumber": chapterNumber, "content": result.Content, "status": "DRAFT"})
	if err != nil {
		return nil, err
	}
	return gin.H{"ok": true, "chapters": []any{chapter}, "message": "章节已生成"}, nil
}

func (h *CompatHandler) agentDeriveOutlineFromChapter(run map[string]any, args map[string]any) (gin.H, error) {
	chapterNumber := pickCompatInt(args["chapterNumber"], h.agentCurrentChapterNumber(run))
	novelID := pickCompatInt64(run["novelId"], 0)
	chapter := h.agentChapterByNumber(novelID, chapterNumber)
	if len(chapter) == 0 {
		return nil, errors.New("章节不存在")
	}
	if strings.TrimSpace(asString(chapter["content"])) == "" {
		return gin.H{"ok": false, "error": "章节不存在或正文为空"}, nil
	}
	volume := h.agentVolumeByChapterNumber(novelID, chapterNumber)
	if len(volume) == 0 {
		return gin.H{"ok": false, "error": "未找到章节所属卷，跳过章纲生成"}, nil
	}
	outline := h.agentConfirmedNovelOutline(novelID)
	if len(outline) == 0 || strings.TrimSpace(firstPayloadText(outline, "plot_structure", "plotStructure")) == "" {
		return gin.H{"ok": false, "error": "缺少已确认的全书大纲，跳过章纲生成"}, nil
	}
	prompt := h.buildChapterOutlineFromContentPrompt(chapter, volume, outline)
	result, err := h.services.AI.Call(context.Background(), pickCompatInt64(run["initiatedByUserId"], 0), prompt, asString(run["selectedModel"]), nil, nil, "agent_derive_outline")
	if err != nil {
		return nil, err
	}
	outlinePayload, err := parseAgentOutlineArray(result.Content)
	if err != nil {
		return nil, err
	}
	saved, err := h.upsertAgentChapterOutline(novelID, chapterNumber, volume, outlinePayload)
	if err != nil {
		return nil, err
	}
	return gin.H{"ok": true, "outline": saved, "message": "已根据正文更新本章细纲"}, nil
}

func (h *CompatHandler) agentExtractGraphFromChapters(run map[string]any, args map[string]any) gin.H {
	chapters := intListFromAny(args["chapterNumbers"])
	if len(chapters) == 0 {
		if current := h.agentCurrentChapterNumber(run); current > 0 {
			chapters = []int{current}
		}
	}
	if len(chapters) == 0 {
		return gin.H{"ok": false, "error": "无法判断要抽取的章节号", "processed": []any{}, "failed": []any{}}
	}
	processed := make([]gin.H, 0)
	failed := make([]gin.H, 0)
	novelID := pickCompatInt64(run["novelId"], 0)
	userID := pickCompatInt64(run["initiatedByUserId"], 0)
	for _, chapterNumber := range chapters {
		chapter := h.agentChapterByNumber(novelID, chapterNumber)
		if len(chapter) == 0 || strings.TrimSpace(asString(chapter["content"])) == "" {
			failed = append(failed, gin.H{"chapterNumber": chapterNumber, "error": "章节不存在或正文为空"})
			continue
		}
		result, err := h.extractAndSaveGraphForChapter(context.Background(), userID, novelID, chapterNumber, chapter, asString(run["selectedModel"]))
		if err != nil {
			failed = append(failed, gin.H{"chapterNumber": chapterNumber, "error": err.Error()})
			continue
		}
		processed = append(processed, gin.H{
			"chapterId":     chapter["id"],
			"chapterNumber": chapterNumber,
			"title":         chapter["title"],
			"contentLength": len([]rune(asString(chapter["content"]))),
			"graph":         result,
		})
	}
	return gin.H{
		"ok":        len(failed) == 0,
		"processed": processed,
		"failed":    failed,
		"message":   "已完成章节图谱抽取。若 failed 非空，请按错误提示处理。",
	}
}

func (h *CompatHandler) agentUseGraphTool(run map[string]any, args map[string]any) gin.H {
	return gin.H{"availableTools": []string{"read_graph_snapshot", "extract_graph_from_chapters"}, "message": "Go 后端图谱工具当前通过内置 MySQL 图谱表提供。"}
}

func (h *CompatHandler) extractAndSaveGraphForChapter(ctx context.Context, userID, novelID int64, chapterNumber int, chapter map[string]any, selectedModel string) (gin.H, error) {
	if novelID <= 0 || chapterNumber <= 0 {
		return nil, errors.New("novelId和chapterNumber不能为空")
	}
	if !h.services.Schema.TableExists("graph_character_state") {
		return nil, errors.New("图谱表未初始化")
	}
	content := asString(chapter["content"])
	if len([]rune(content)) < 100 {
		return nil, errors.New("章节内容过短，跳过抽取")
	}

	extractionModel := h.baseModelIDForExtraction(selectedModel)
	corePrompt := h.buildCoreStateExtractionPrompt(novelID, chapterNumber, asString(chapter["title"]), content)
	coreResult, err := h.services.AI.Call(ctx, userID, corePrompt, extractionModel, nil, nil, "core_state_extraction")
	if err != nil {
		return nil, err
	}
	corePayload := unwrapAIJSONObject(parseAIJSONObject(coreResult.Content), "data", "result", "payload", "content")
	coreStats := h.saveCoreStateExtraction(novelID, chapterNumber, corePayload)

	entityPrompt := h.buildEntityExtractionPrompt(chapterNumber, asString(chapter["title"]), content)
	entityResult, err := h.services.AI.Call(ctx, userID, entityPrompt, extractionModel, nil, nil, "entity_extraction")
	entityStats := gin.H{}
	if err == nil {
		entityStats = h.saveEntityExtraction(novelID, chapterNumber, unwrapAIJSONObject(parseAIJSONObject(entityResult.Content), "data", "result", "payload", "content", "extracted"))
	}

	return gin.H{
		"coreState": coreStats,
		"entities":  entityStats,
	}, nil
}

func (h *CompatHandler) buildCoreStateExtractionPrompt(novelID int64, chapterNumber int, title, content string) string {
	return strings.Join([]string{
		"你是信息抽取器。严格返回JSON，不含任何解释或markdown标记。",
		"【已有角色状态】\n" + h.renderGraphCharacterStateLines(novelID),
		"【未决任务】\n" + h.renderGraphOpenQuestLines(novelID, chapterNumber),
		`从本章抽取核心状态信息，输出严格JSON：
{
  "protagonist": {
    "name": "主角名",
    "location": "当前所在地",
    "realm": "当前境界/实力",
    "inventory": ["关键物品1"],
    "alive": true,
    "characterInfo": "系统数值或重要状态"
  },
  "keyCharacters": [
    {"name": "关键配角名", "location": "所在地", "relation": "与主角的身份+情感关系", "characterInfo": "系统数值或重要状态"}
  ],
  "questProgress": {
    "任务简称": "触发线索/推进/受阻/完成"
  }
}`,
		"要求：keyCharacters 最多3个，只记录会持续影响剧情的具名角色；任务简称不要带 Q- 前缀；只返回JSON。",
		fmt.Sprintf("章节标题：%s\n章节号：第%d章\n章节内容：\n%s", title, chapterNumber, summarizeCompatText(content, 6000)),
	}, "\n\n")
}

func (h *CompatHandler) buildEntityExtractionPrompt(chapterNumber int, title, content string) string {
	return fmt.Sprintf(`你是一位专业的小说分析助手。请从以下章节中抽取关键实体和信息，只返回JSON。

【章节信息】
章节号：第%d章
章节标题：%s

【章节内容】
%s

【返回JSON结构】
{
  "events": [
    {
      "id": "event_%d_1",
      "summary": "事件摘要",
      "description": "事件详细描述",
      "location": "地点",
      "participants": ["角色A"],
      "emotionalTone": "positive/negative/neutral/tense",
      "tags": ["标签"],
      "importance": 0.8
    }
  ],
  "foreshadows": [],
  "plotlines": [],
  "worldRules": [],
  "causalRelations": [{"from":"event_%d_1","to":"event_%d_2","type":"CAUSES","description":"因果说明"}],
  "characterRelations": [{"from":"角色A","to":"角色B","description":"关系状态","strength":0.8,"publicStatus":"PUBLIC","type":"合作"}],
  "stateChanges": {"characters": [], "factions": [], "locations": []},
  "narrativeBeat": {},
  "conflictArcs": [],
  "characterArcs": [],
  "perspectiveUsage": {}
}

规则：events最多2-3个长期影响事件；worldRules只抽新设定；characterRelations只记录对剧情有影响的关系；无内容返回空数组或空对象；不要markdown。`,
		chapterNumber, title, summarizeCompatText(content, 5000), chapterNumber, chapterNumber, chapterNumber)
}

func (h *CompatHandler) saveCoreStateExtraction(novelID int64, chapterNumber int, payload map[string]any) gin.H {
	stats := gin.H{"characters": 0, "relationships": 0, "quests": 0}
	protagonist := parseJSONObject(payload["protagonist"])
	protagonistName := firstPayloadText(protagonist, "name", "characterName", "character_name", "姓名", "角色名")
	if protagonistName != "" {
		_ = h.upsertGraphCharacterState(novelID, protagonistName, gin.H{
			"location":              firstNonNil(protagonist, "location", "currentLocation", "当前位置", "所在地"),
			"realm":                 firstNonNil(protagonist, "realm", "powerLevel", "cultivation", "当前境界", "实力等级"),
			"alive":                 firstNonNil(protagonist, "alive"),
			"inventory":             firstNonNil(protagonist, "inventory", "keyItems", "关键物品"),
			"characterInfo":         firstNonNil(protagonist, "characterInfo", "character_info", "stateDesc", "statusInfo", "人物信息", "状态信息"),
			"lastUpdatedChapter":    chapterNumber,
			"snapshotChapterNumber": chapterNumber,
		})
		stats["characters"] = pickCompatInt(stats["characters"], 0) + 1
	}
	for _, item := range parseJSONArray(payload["keyCharacters"]) {
		character := parseJSONObject(item)
		name := firstPayloadText(character, "name", "characterName", "character_name", "姓名", "角色名")
		if name == "" {
			continue
		}
		_ = h.upsertGraphCharacterState(novelID, name, gin.H{
			"location":              firstNonNil(character, "location", "currentLocation", "当前位置", "所在地"),
			"realm":                 firstNonNil(character, "realm", "powerLevel", "cultivation", "当前境界", "实力等级"),
			"alive":                 firstNonNil(character, "alive"),
			"affiliation":           firstNonNil(character, "affiliation", "faction", "所属势力"),
			"characterInfo":         firstNonNil(character, "characterInfo", "character_info", "stateDesc", "statusInfo", "人物信息", "状态信息"),
			"lastUpdatedChapter":    chapterNumber,
			"snapshotChapterNumber": chapterNumber,
		})
		stats["characters"] = pickCompatInt(stats["characters"], 0) + 1
		relation := firstPayloadText(character, "relation", "relationship", "relationshipToProtagonist", "与主角关系", "关系")
		if protagonistName != "" && relation != "" {
			_ = h.upsertGraphRelationshipState(novelID, protagonistName, name, gin.H{
				"description":        relation,
				"strength":           relationshipStrength(relation),
				"lastUpdatedChapter": chapterNumber,
			})
			stats["relationships"] = pickCompatInt(stats["relationships"], 0) + 1
		}
	}
	for key, value := range parseJSONObject(payload["questProgress"]) {
		progress := strings.TrimSpace(asString(value))
		if strings.TrimSpace(key) == "" || progress == "" {
			continue
		}
		_ = h.upsertGraphQuest(novelID, key, progress, chapterNumber)
		stats["quests"] = pickCompatInt(stats["quests"], 0) + 1
	}
	return stats
}

func (h *CompatHandler) renderGraphCharacterStateLines(novelID int64) string {
	rows := h.graphRows("graph_character_state", novelID, "last_updated_chapter DESC, id DESC")
	if len(rows) == 0 {
		return "（无）"
	}
	lines := make([]string, 0, len(rows))
	for i, row := range rows {
		if i >= 120 {
			break
		}
		name := firstPayloadText(row, "character_name", "characterName", "name")
		if name == "" {
			continue
		}
		line := "- 角色：" + name
		if loc := firstPayloadText(row, "location"); loc != "" {
			line += " | 最近位置：" + loc
		}
		if realm := firstPayloadText(row, "realm"); realm != "" {
			line += " | 实力/境界：" + realm
		}
		if info := firstPayloadText(row, "character_info", "characterInfo"); info != "" {
			line += " | 人物信息：" + summarizeCompatText(info, 120)
		}
		if chapter := pickCompatInt(firstNonNil(row, "last_updated_chapter", "lastUpdatedChapter"), 0); chapter > 0 {
			line += fmt.Sprintf(" | 最近出现章节：第%d章", chapter)
		}
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		return "（无）"
	}
	return strings.Join(lines, "\n")
}

func (h *CompatHandler) renderGraphOpenQuestLines(novelID int64, chapterNumber int) string {
	rows := h.graphRows("graph_open_quest", novelID, "last_updated_chapter DESC, id DESC")
	if len(rows) == 0 {
		return "（无）"
	}
	lines := make([]string, 0, len(rows))
	for _, row := range rows {
		status := firstPayloadText(row, "status")
		due := pickCompatInt(firstNonNil(row, "due_by_chapter", "dueByChapter"), 0)
		if status == "RESOLVED" {
			continue
		}
		if due > 0 && chapterNumber > 0 && due < chapterNumber-20 {
			continue
		}
		id := firstPayloadText(row, "quest_id", "questId", "id")
		if id == "" {
			continue
		}
		line := "- 任务简称/ID：" + id
		if desc := firstPayloadText(row, "description"); desc != "" {
			line += " | 简述：" + summarizeCompatText(desc, 160)
		}
		if status != "" {
			line += " | 当前状态：" + status
		}
		if introduced := pickCompatInt(firstNonNil(row, "introduced_chapter", "introducedChapter"), 0); introduced > 0 {
			line += fmt.Sprintf(" | 引入章节：第%d章", introduced)
		}
		if due > 0 {
			line += fmt.Sprintf(" | 计划完成章节：第%d章", due)
		}
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		return "（无）"
	}
	return strings.Join(lines, "\n")
}

func (h *CompatHandler) saveEntityExtraction(novelID int64, chapterNumber int, payload map[string]any) gin.H {
	payload = unwrapAIJSONObject(payload, "data", "result", "payload", "content", "extracted")
	stats := gin.H{"events": 0, "foreshadows": 0, "plotlines": 0, "worldRules": 0, "relationships": 0, "stateCharacters": 0, "beats": 0, "conflictArcs": 0, "characterArcs": 0}
	for _, item := range parseJSONArray(firstNonNil(payload, "events", "事件")) {
		event := parseJSONObject(item)
		if h.saveGraphEvent(novelID, chapterNumber, event) {
			stats["events"] = pickCompatInt(stats["events"], 0) + 1
		}
	}
	for _, item := range parseJSONArray(firstNonNil(payload, "foreshadows", "伏笔")) {
		if h.saveGraphForeshadow(novelID, chapterNumber, parseJSONObject(item)) {
			stats["foreshadows"] = pickCompatInt(stats["foreshadows"], 0) + 1
		}
	}
	for _, item := range parseJSONArray(firstNonNil(payload, "plotlines", "plotLines", "剧情线", "主线")) {
		if h.saveGraphPlotline(novelID, chapterNumber, parseJSONObject(item)) {
			stats["plotlines"] = pickCompatInt(stats["plotlines"], 0) + 1
		}
	}
	for _, item := range parseJSONArray(firstNonNil(payload, "worldRules", "rules", "世界规则", "设定规则")) {
		if h.saveGraphWorldRule(novelID, chapterNumber, parseJSONObject(item)) {
			stats["worldRules"] = pickCompatInt(stats["worldRules"], 0) + 1
		}
	}
	for _, item := range parseJSONArray(firstNonNil(payload, "causalRelations", "eventRelations", "因果关系")) {
		if h.saveGraphCausalRelation(novelID, parseJSONObject(item)) {
			stats["causalRelations"] = pickCompatInt(stats["causalRelations"], 0) + 1
		}
	}
	for _, item := range parseJSONArray(firstNonNil(payload, "characterRelations", "relationships", "relationChanges", "relationshipChanges", "角色关系")) {
		relation := parseJSONObject(item)
		if h.upsertGraphRelationshipState(novelID, firstPayloadText(relation, "from", "source", "characterA", "a", "角色A", "fromCharacter"), firstPayloadText(relation, "to", "target", "characterB", "b", "角色B", "toCharacter"), gin.H{
			"type":               firstPayloadText(relation, "type", "relationType", "关系类型"),
			"description":        firstPayloadText(relation, "description", "status", "analysis", "relation", "relationship", "关系描述", "状态"),
			"strength":           firstNonNil(relation, "strength"),
			"publicStatus":       firstPayloadText(relation, "publicStatus", "public_status", "visibility", "公开状态"),
			"lastUpdatedChapter": chapterNumber,
		}) == nil {
			stats["relationships"] = pickCompatInt(stats["relationships"], 0) + 1
		}
	}
	stateChanges := parseJSONObject(payload["stateChanges"])
	stateCharacters := parseJSONArray(firstNonNil(stateChanges, "characters", "characterStateChanges", "角色状态"))
	if len(stateCharacters) == 0 {
		stateCharacters = parseJSONArray(firstNonNil(payload, "characterStateChanges", "stateCharacters", "characters"))
	}
	for _, item := range stateCharacters {
		character := parseJSONObject(item)
		name := firstPayloadText(character, "name", "characterName", "character_name", "姓名", "角色名")
		if name == "" {
			continue
		}
		_ = h.upsertGraphCharacterState(novelID, name, gin.H{
			"location":              firstNonNil(character, "location", "currentLocation", "当前位置", "所在地"),
			"realm":                 firstNonNil(character, "realm", "powerLevel", "cultivation", "当前境界", "实力等级"),
			"alive":                 firstNonNil(character, "alive"),
			"affiliation":           firstNonNil(character, "affiliation", "faction", "所属势力"),
			"characterInfo":         firstNonBlankString(firstPayloadText(character, "stateDesc", "characterInfo", "character_info", "statusInfo", "状态变化", "人物信息"), firstPayloadText(character, "description", "status")),
			"lastUpdatedChapter":    chapterNumber,
			"snapshotChapterNumber": chapterNumber,
		})
		stats["stateCharacters"] = pickCompatInt(stats["stateCharacters"], 0) + 1
	}
	if h.saveGraphNarrativeBeat(novelID, chapterNumber, parseJSONObject(payload["narrativeBeat"])) {
		stats["beats"] = 1
	}
	for _, item := range parseJSONArray(payload["conflictArcs"]) {
		if h.saveGraphConflictArc(novelID, chapterNumber, parseJSONObject(item)) {
			stats["conflictArcs"] = pickCompatInt(stats["conflictArcs"], 0) + 1
		}
	}
	for _, item := range parseJSONArray(payload["characterArcs"]) {
		if h.saveGraphCharacterArc(novelID, chapterNumber, parseJSONObject(item)) {
			stats["characterArcs"] = pickCompatInt(stats["characterArcs"], 0) + 1
		}
	}
	h.saveGraphPerspectiveUsage(novelID, chapterNumber, parseJSONObject(payload["perspectiveUsage"]))
	return stats
}

func (h *CompatHandler) agentDocumentsByNovel(novelID int64, summaryOnly bool) []map[string]any {
	table := h.novelDocumentTable()
	if novelID <= 0 || table == "" {
		return []map[string]any{}
	}
	contentColumn := "COALESCE(d.content, '') AS content"
	if summaryOnly {
		contentColumn = "'' AS content"
	}
	rows := make([]map[string]any, 0)
	folderTable := h.novelFolderTable()
	if folderTable != "" {
		_ = h.services.DB.Raw(`
			SELECT d.id, d.novel_id AS novelId, d.folder_id AS folderId, d.title, `+contentColumn+`,
			       COALESCE(d.word_count, 0) AS wordCount, COALESCE(d.sort_order, 0) AS sortOrder,
			       f.folder_name AS folderName, d.created_at AS createdAt, d.updated_at AS updatedAt
			FROM `+table+` d
			LEFT JOIN `+folderTable+` f ON f.id = d.folder_id
			WHERE d.novel_id = ?
			ORDER BY COALESCE(d.sort_order, 0) ASC, d.updated_at DESC, d.id DESC
		`, novelID).Scan(&rows).Error
	} else {
		_ = h.services.DB.Raw(`
			SELECT id, novel_id AS novelId, folder_id AS folderId, title, `+strings.ReplaceAll(contentColumn, "d.", "")+`,
			       COALESCE(word_count, 0) AS wordCount, COALESCE(sort_order, 0) AS sortOrder,
			       created_at AS createdAt, updated_at AS updatedAt
			FROM `+table+`
			WHERE novel_id = ?
			ORDER BY COALESCE(sort_order, 0) ASC, updated_at DESC, id DESC
		`, novelID).Scan(&rows).Error
	}
	return rows
}

func (h *CompatHandler) agentSearchDocuments(novelID int64, query string, limit int) []map[string]any {
	table := h.novelDocumentTable()
	if novelID <= 0 || table == "" || strings.TrimSpace(query) == "" {
		return []map[string]any{}
	}
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	like := "%" + query + "%"
	rows := make([]map[string]any, 0)
	_ = h.services.DB.Raw(`
		SELECT id, novel_id AS novelId, folder_id AS folderId, title, SUBSTRING(COALESCE(content, ''), 1, 1000) AS content,
		       COALESCE(word_count, 0) AS wordCount, updated_at AS updatedAt
		FROM `+table+`
		WHERE novel_id = ? AND (title LIKE ? OR content LIKE ?)
		ORDER BY updated_at DESC, id DESC
		LIMIT ?
	`, novelID, like, like, limit).Scan(&rows).Error
	for _, row := range rows {
		row["snippet"] = textSnippet(asString(row["content"]), query, 120)
		delete(row, "content")
	}
	return rows
}

func (h *CompatHandler) agentCurrentChapterNumber(run map[string]any) int {
	if number := pickCompatInt(firstNonNil(run, "chapterNumber", "currentChapterNumber"), 0); number > 0 {
		return number
	}
	chapterID := pickCompatInt64(run["chapterId"], 0)
	if chapterID <= 0 || !h.services.Schema.TableExists("chapters") {
		return 0
	}
	var number int
	_ = h.services.DB.Raw(`SELECT COALESCE(chapter_number, 0) FROM chapters WHERE id = ?`, chapterID).Scan(&number).Error
	return number
}

func (h *CompatHandler) agentChapterByNumber(novelID int64, chapterNumber int) map[string]any {
	row := map[string]any{}
	if novelID <= 0 || chapterNumber <= 0 || !h.services.Schema.TableExists("chapters") {
		return row
	}
	_ = h.services.DB.Raw(`
		SELECT id, novel_id AS novelId, chapter_number AS number, title, summary, content, status,
		       COALESCE(word_count, 0) AS wordCount, created_at AS createdAt, updated_at AS updatedAt
		FROM chapters
		WHERE novel_id = ? AND chapter_number = ?
		LIMIT 1
	`, novelID, chapterNumber).Scan(&row).Error
	return row
}

func (h *CompatHandler) agentVolumeByChapterNumber(novelID int64, chapterNumber int) map[string]any {
	row := map[string]any{}
	if novelID <= 0 || chapterNumber <= 0 || !h.services.Schema.TableExists("novel_volumes") {
		return row
	}
	_ = h.services.DB.Raw(`
		SELECT *
		FROM novel_volumes
		WHERE novel_id = ? AND chapter_start <= ? AND chapter_end >= ?
		ORDER BY volume_number ASC, id ASC
		LIMIT 1
	`, novelID, chapterNumber, chapterNumber).Scan(&row).Error
	if len(row) > 0 {
		return row
	}
	_ = h.services.DB.Raw(`
		SELECT *
		FROM novel_volumes
		WHERE novel_id = ?
		ORDER BY ABS(COALESCE(chapter_start, 0) - ?) ASC, volume_number ASC, id ASC
		LIMIT 1
	`, novelID, chapterNumber).Scan(&row).Error
	return row
}

func (h *CompatHandler) agentConfirmedNovelOutline(novelID int64) map[string]any {
	row := map[string]any{}
	if novelID <= 0 || !h.services.Schema.TableExists("novel_outlines") {
		return row
	}
	if h.services.Schema.ColumnExists("novel_outlines", "status") {
		_ = h.services.DB.Raw(`
			SELECT *
			FROM novel_outlines
			WHERE novel_id = ? AND status = 'CONFIRMED'
			ORDER BY id DESC
			LIMIT 1
		`, novelID).Scan(&row).Error
		if len(row) > 0 {
			return row
		}
	}
	_ = h.services.DB.Raw(`
		SELECT *
		FROM novel_outlines
		WHERE novel_id = ?
		ORDER BY id DESC
		LIMIT 1
	`, novelID).Scan(&row).Error
	return row
}

func (h *CompatHandler) buildChapterOutlineFromContentPrompt(chapter, volume, outline map[string]any) string {
	chapterContent := summarizeCompatText(asString(chapter["content"]), 4000)
	return strings.Join([]string{
		"你是小说卷细纲校准助手。请根据已写正文反推并校准该章细纲。",
		"必须只输出一个 JSON 数组，长度为 1，不要输出 Markdown 或解释文字。",
		"数组元素字段：chapterInVolume, direction, foreshadowAction, foreshadowDetail。",
		"foreshadowAction 只能是 NONE、PLANT、REFERENCE、DEEPEN、RESOLVE 之一；foreshadowDetail 输出对象或 null。",
		"全书大纲：\n" + summarizeCompatText(jsonString(outline, "{}"), 5000),
		"所属卷：\n" + jsonString(gin.H{
			"id":             volume["id"],
			"title":          firstPayloadText(volume, "title"),
			"volumeNumber":   firstNonNil(volume, "volume_number", "volumeNumber"),
			"chapterStart":   firstNonNil(volume, "chapter_start", "chapterStart"),
			"chapterEnd":     firstNonNil(volume, "chapter_end", "chapterEnd"),
			"contentOutline": firstPayloadText(volume, "content_outline", "contentOutline"),
		}, "{}"),
		"已有章节正文（用于校准本章章纲）：",
		"【全局章节号：" + asString(firstNonNil(chapter, "number", "chapter_number", "chapterNumber")) + "】",
		"【章节标题：" + firstPayloadText(chapter, "title") + "】",
		"【章节正文节选】\n" + chapterContent,
	}, "\n\n")
}

func parseAgentOutlineArray(raw string) (map[string]any, error) {
	cleaned := strings.TrimSpace(raw)
	cleaned = strings.TrimPrefix(cleaned, "```json")
	cleaned = strings.TrimPrefix(cleaned, "```")
	cleaned = strings.TrimSuffix(cleaned, "```")
	cleaned = strings.TrimSpace(cleaned)
	start := strings.Index(cleaned, "[")
	end := strings.LastIndex(cleaned, "]")
	if start >= 0 && end > start {
		cleaned = cleaned[start : end+1]
	}
	var items []map[string]any
	if err := json.Unmarshal([]byte(cleaned), &items); err != nil {
		return nil, fmt.Errorf("解析章纲失败，请检查AI返回格式: %w", err)
	}
	if len(items) == 0 {
		return nil, errors.New("AI返回空章纲")
	}
	return items[0], nil
}

func (h *CompatHandler) upsertAgentChapterOutline(novelID int64, chapterNumber int, volume, payload map[string]any) (map[string]any, error) {
	if !h.services.Schema.TableExists("volume_chapter_outlines") {
		return nil, errors.New("volume_chapter_outlines表不存在")
	}
	volumeID := pickCompatInt64(volume["id"], 0)
	if volumeID <= 0 || !h.services.Schema.TableExists("novel_volumes") {
		return nil, errors.New("章节所属卷无效")
	}
	var volumeNovelID int64
	if err := h.services.DB.Raw(`SELECT novel_id FROM novel_volumes WHERE id = ? LIMIT 1`, volumeID).Scan(&volumeNovelID).Error; err != nil {
		return nil, err
	}
	if volumeNovelID != novelID {
		return nil, errors.New("章节所属卷不属于当前小说")
	}
	volumeNumber := pickCompatInt(firstNonNil(volume, "volume_number", "volumeNumber"), 0)
	chapterStart := pickCompatInt(firstNonNil(volume, "chapter_start", "chapterStart"), 0)
	chapterInVolume := chapterNumber
	if chapterStart > 0 {
		chapterInVolume = chapterNumber - chapterStart + 1
	}
	if chapterInVolume <= 0 {
		chapterInVolume = pickCompatInt(firstNonNil(payload, "chapterInVolume", "chapter_in_volume"), chapterNumber)
	}
	record := map[string]any{
		"novel_id":              novelID,
		"volume_id":             volumeID,
		"volume_number":         volumeNumber,
		"chapter_in_volume":     chapterInVolume,
		"global_chapter_number": chapterNumber,
		"direction":             firstPayloadText(payload, "direction"),
		"key_plot_points":       nil,
		"emotional_tone":        nil,
		"foreshadow_action":     valueOr(firstPayloadText(payload, "foreshadowAction", "foreshadow_action"), "NONE"),
		"foreshadow_detail":     jsonString(firstNonNil(payload, "foreshadowDetail", "foreshadow_detail"), "null"),
		"subplot":               nil,
		"antagonism":            nil,
		"status":                "WRITTEN",
		"updated_at":            time.Now(),
	}
	var existingID int64
	_ = h.services.DB.Raw(`
		SELECT o.id
		FROM volume_chapter_outlines o
		INNER JOIN novel_volumes v ON v.id = o.volume_id AND v.novel_id = o.novel_id
		WHERE o.novel_id = ? AND o.global_chapter_number = ?
		LIMIT 1
	`, novelID, chapterNumber).Scan(&existingID).Error
	if existingID > 0 {
		if err := h.services.DB.Table("volume_chapter_outlines").Where("id = ?", existingID).Updates(record).Error; err != nil {
			return nil, err
		}
	} else {
		record["created_at"] = time.Now()
		createdID, err := createWithLastInsertID(h.services, "volume_chapter_outlines", record)
		if err != nil {
			return nil, err
		}
		existingID = createdID
	}
	row := map[string]any{}
	_ = h.services.DB.Raw(`SELECT * FROM volume_chapter_outlines WHERE id = ?`, existingID).Scan(&row).Error
	return row, nil
}

func (h *CompatHandler) agentFindDocumentByTitle(novelID int64, title string) map[string]any {
	table := h.novelDocumentTable()
	row := map[string]any{}
	title = strings.TrimSpace(title)
	if novelID <= 0 || table == "" || title == "" {
		return row
	}
	_ = h.services.DB.Raw(`
		SELECT id, novel_id, folder_id, title, COALESCE(content, '') AS content,
		       COALESCE(word_count, 0) AS word_count, created_at, updated_at
		FROM `+table+`
		WHERE novel_id = ? AND title = ?
		ORDER BY updated_at DESC, id DESC
		LIMIT 1
	`, novelID, title).Scan(&row).Error
	if len(row) > 0 {
		return row
	}
	_ = h.services.DB.Raw(`
		SELECT id, novel_id, folder_id, title, COALESCE(content, '') AS content,
		       COALESCE(word_count, 0) AS word_count, created_at, updated_at
		FROM `+table+`
		WHERE novel_id = ? AND title LIKE ?
		ORDER BY updated_at DESC, id DESC
		LIMIT 1
	`, novelID, "%"+title+"%").Scan(&row).Error
	return row
}

func (h *CompatHandler) agentChapterMatches(novelID int64, terms []string, chapterNumbers []int, contextChars, limit int) []map[string]any {
	if novelID <= 0 || !h.services.Schema.TableExists("chapters") || len(terms) == 0 {
		return []map[string]any{}
	}
	if contextChars <= 0 {
		contextChars = 100
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	query := h.services.DB.Table("chapters").
		Select("id, novel_id AS novelId, chapter_number AS number, title, summary, COALESCE(content, '') AS content").
		Where("novel_id = ?", novelID)
	if len(chapterNumbers) > 0 {
		query = query.Where("chapter_number IN ?", chapterNumbers)
	}
	rows := make([]map[string]any, 0)
	_ = query.Order("chapter_number ASC, id ASC").Scan(&rows).Error
	matches := make([]map[string]any, 0)
	for _, row := range rows {
		title := asString(row["title"])
		summary := asString(row["summary"])
		content := asString(row["content"])
		hitTerms := make([]string, 0)
		snippets := make([]string, 0)
		for _, term := range terms {
			term = strings.TrimSpace(term)
			if term == "" {
				continue
			}
			if containsFold(title, term) || containsFold(summary, term) || containsFold(content, term) {
				hitTerms = append(hitTerms, term)
				snippet := textSnippet(content, term, contextChars)
				if snippet == "" {
					snippet = textSnippet(summary, term, contextChars)
				}
				if snippet != "" {
					snippets = append(snippets, snippet)
				}
			}
		}
		if len(hitTerms) == 0 {
			continue
		}
		matches = append(matches, map[string]any{
			"id":        row["id"],
			"number":    row["number"],
			"title":     title,
			"summary":   summary,
			"hitTerms":  hitTerms,
			"snippets":  snippets,
			"wordCount": len([]rune(content)),
		})
		if len(matches) >= limit {
			break
		}
	}
	return matches
}
