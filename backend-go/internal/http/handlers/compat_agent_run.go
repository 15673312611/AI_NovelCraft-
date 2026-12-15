package handlers

import (
	"context"
	"net/http"
	"novel-backend-go/internal/http/middleware"
	"novel-backend-go/internal/http/response"
	"novel-backend-go/internal/lifecycle"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

func (h *CompatHandler) AgentRunList(c *gin.Context) {
	novelID, _ := strconv.ParseInt(c.Query("novelId"), 10, 64)
	limit := queryInt(c, "limit", 20)
	rows := make([]map[string]any, 0)
	if h.services.Schema.TableExists("agent_runs") {
		userColumn := h.agentRunUserColumn()
		_ = h.services.DB.Raw(`
			SELECT id, novel_id AS novelId, chapter_id AS chapterId, document_id AS documentId, mode, status,
			       title, user_request AS userRequest, COALESCE(selected_skill_ids, '') AS selectedSkillIds,
			       selected_model AS selectedModel, context_summary AS contextSummary, COALESCE(plan_json, '{}') AS plan,
			       result_summary AS resultSummary, current_step_key AS currentStepKey,
			       current_step_label AS currentStepLabel, current_phase AS currentPhase,
			       started_at AS startedAt, completed_at AS completedAt, last_heartbeat_at AS lastHeartbeatAt,
			       created_at AS createdAt, updated_at AS updatedAt
			FROM agent_runs
			WHERE novel_id = ? AND `+userColumn+` = ?
			ORDER BY id DESC
			LIMIT ?
		`, novelID, middleware.CurrentUserID(c), limit).Scan(&rows).Error
	}
	normalizeAgentRunRows(rows)
	resultSuccess(c, rows)
}

func (h *CompatHandler) AgentRunGet(c *gin.Context) {
	run := h.loadAgentRun(paramInt64(c, "id"))
	if len(run) == 0 {
		resultError(c, "Agent运行不存在")
		return
	}
	if !h.ownsAgentRun(run, middleware.CurrentUserID(c)) {
		resultError(c, "无权访问该运行记录")
		return
	}
	resultSuccess(c, run)
}

func (h *CompatHandler) AgentRunCreate(c *gin.Context) {
	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	userID := middleware.CurrentUserID(c)
	novelID := pickCompatInt64(payload["novelId"], 0)
	chapterID := pickCompatInt64(payload["chapterId"], 0)
	documentID := pickCompatInt64(payload["documentId"], 0)
	if novelID <= 0 && (chapterID > 0 || documentID > 0) {
		// Resolve the target novel from the referenced chapter/document so
		// ownership can still be enforced when novelId is omitted.
		if chapterID > 0 {
			novelID = h.rowNovelID("chapters", chapterID)
		}
		if novelID <= 0 && documentID > 0 {
			novelID = h.rowNovelID(h.novelDocumentTable(), documentID)
		}
		if novelID <= 0 {
			response.Error(c, http.StatusForbidden, "无法校验Agent运行目标归属")
			return
		}
	}
	if novelID > 0 {
		if !h.ensureNovelOwner(c, novelID, userID) {
			return
		}
		if chapterID > 0 && h.rowNovelID("chapters", chapterID) != novelID {
			response.Error(c, http.StatusForbidden, "章节不属于该小说")
			return
		}
		if documentID > 0 && h.rowNovelID(h.novelDocumentTable(), documentID) != novelID {
			response.Error(c, http.StatusForbidden, "文档不属于该小说")
			return
		}
	}
	now := time.Now()
	title := valueOr(asString(payload["title"]), buildAgentRunTitle(asString(payload["userRequest"])))
	plan := h.buildAgentRunPlan(title, payload)
	record := map[string]any{
		"novel_id":           novelID,
		"mode":               "agent",
		"status":             "queued",
		"title":              title,
		"user_request":       strings.TrimSpace(asString(payload["userRequest"])),
		"selected_skill_ids": agentRunSkillIDString(payload["selectedSkillIds"]),
		"selected_model":     strings.TrimSpace(asString(payload["selectedModel"])),
		"context_summary":    buildAgentRunContextSummary(payload),
		"plan_json":          jsonString(plan, "{}"),
		"current_phase":      "queued",
		"created_at":         now,
		"updated_at":         now,
	}
	if chapterID := pickCompatInt64(payload["chapterId"], 0); chapterID > 0 {
		record["chapter_id"] = chapterID
	}
	if documentID := pickCompatInt64(payload["documentId"], 0); documentID > 0 {
		record["document_id"] = documentID
	}
	if h.services.Schema.TableExists("agent_runs") {
		record[h.agentRunUserColumn()] = userID
		id, err := createWithLastInsertID(h.services, "agent_runs", record)
		if err != nil {
			resultError(c, err.Error())
			return
		}
		c.Params = append(c.Params, gin.Param{Key: "id", Value: strconv.FormatInt(id, 10)})
		h.AgentRunGet(c)
		return
	}
	resultSuccess(c, record)
}

func (h *CompatHandler) rowNovelID(table string, id int64) int64 {
	if id <= 0 || table == "" || !h.services.Schema.TableExists(table) {
		return 0
	}
	var novelID int64
	_ = h.services.DB.Raw(`SELECT COALESCE(novel_id, 0) FROM `+table+` WHERE id = ? LIMIT 1`, id).Scan(&novelID).Error
	return novelID
}

func (h *CompatHandler) AgentRunStart(c *gin.Context) {
	id := paramInt64(c, "id")
	userID := middleware.CurrentUserID(c)
	if err := h.startAgentRun(id, userID); err != nil {
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	lifecycle.Start(func() {
		_ = h.completeAgentRun(context.Background(), id, userID)
	})
	h.AgentRunGet(c)
}

func (h *CompatHandler) AgentRunCancel(c *gin.Context) {
	id := paramInt64(c, "id")
	run := h.loadAgentRun(id)
	if len(run) == 0 {
		resultError(c, "Agent运行不存在")
		return
	}
	if !h.ownsAgentRun(run, middleware.CurrentUserID(c)) {
		resultError(c, "无权访问该运行记录")
		return
	}
	_ = h.services.DB.Table("agent_runs").Where("id = ?", id).Updates(map[string]any{"status": "cancelled", "completed_at": time.Now(), "updated_at": time.Now(), "current_phase": "Cancelled"}).Error
	h.AgentRunGet(c)
}

func (h *CompatHandler) AgentRunExecution(c *gin.Context) {
	id := paramInt64(c, "id")
	run := h.loadAgentRun(id)
	if len(run) == 0 {
		resultError(c, "Agent运行不存在")
		return
	}
	if !h.ownsAgentRun(run, middleware.CurrentUserID(c)) {
		resultError(c, "无权访问该运行记录")
		return
	}
	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	updates := map[string]any{"updated_at": time.Now()}
	mapColumn(updates, payload, "phase", "current_phase")
	mapColumn(updates, payload, "stepKey", "current_step_key")
	mapColumn(updates, payload, "stepLabel", "current_step_label")
	mapColumn(updates, payload, "status", "status")
	mapColumn(updates, payload, "summary", "result_summary")
	updates["last_heartbeat_at"] = time.Now()
	if status := strings.ToLower(strings.TrimSpace(asString(payload["status"]))); status == "completed" || status == "failed" || status == "cancelled" {
		updates["completed_at"] = time.Now()
	}
	_ = h.services.DB.Table("agent_runs").Where("id = ?", id).Updates(updates).Error
	if events, ok := payload["events"].([]any); ok {
		for _, raw := range events {
			if item, ok := raw.(map[string]any); ok {
				h.appendAgentRunEvent(
					id,
					valueOr(asString(item["eventType"]), "timeline"),
					asString(item["stepKey"]),
					valueOr(asString(item["title"]), "事件"),
					asString(item["content"]),
					asString(item["status"]),
					item["payload"],
				)
			}
		}
	}
	if artifacts, ok := payload["artifacts"].([]any); ok {
		run := h.loadAgentRun(id)
		for _, raw := range artifacts {
			if item, ok := raw.(map[string]any); ok {
				h.insertAgentRunArtifact(
					run,
					valueOr(asString(item["artifactType"]), "note"),
					valueOr(asString(item["title"]), "Agent产物"),
					asString(item["summary"]),
					asString(item["content"]),
					item["metadata"],
				)
			}
		}
	}
	h.AgentRunGet(c)
}

func (h *CompatHandler) AgentRunEvents(c *gin.Context) {
	id := paramInt64(c, "id")
	run := h.loadAgentRun(id)
	if len(run) == 0 {
		response.Error(c, http.StatusNotFound, "Agent运行不存在")
		return
	}
	if !h.ownsAgentRun(run, middleware.CurrentUserID(c)) {
		response.Error(c, http.StatusForbidden, "无权访问该运行记录")
		return
	}
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	writeSSE(c, "run", run)
	c.Writer.Flush()
	latest := run
	unchangedTicks := 0
	ticker := time.NewTicker(650 * time.Millisecond)
	defer ticker.Stop()
	for !agentRunTerminal(asString(latest["status"])) {
		select {
		case <-c.Request.Context().Done():
			return
		case <-ticker.C:
			next := h.loadAgentRun(id)
			if len(next) == 0 {
				writeSSE(c, "error", gin.H{"message": "Agent运行不存在"})
				c.Writer.Flush()
				return
			}
			if agentRunChanged(latest, next) || unchangedTicks >= 6 {
				writeSSE(c, "run", next)
				unchangedTicks = 0
			} else {
				unchangedTicks++
				writeSSE(c, "keepalive", gin.H{"runId": id})
			}
			c.Writer.Flush()
			latest = next
		}
	}
	writeSSE(c, "done", latest)
	c.Writer.Flush()
}

func (h *CompatHandler) loadAgentRun(id int64) map[string]any {
	row := map[string]any{}
	if h.services.Schema.TableExists("agent_runs") {
		userColumn := h.agentRunUserColumn()
		_ = h.services.DB.Raw(`
			SELECT id, novel_id AS novelId, chapter_id AS chapterId, document_id AS documentId, `+userColumn+` AS initiatedByUserId, mode, status,
			       title, user_request AS userRequest, COALESCE(selected_skill_ids, '') AS selectedSkillIds,
			       selected_model AS selectedModel, context_summary AS contextSummary, COALESCE(plan_json, '{}') AS plan,
			       result_summary AS resultSummary, current_step_key AS currentStepKey,
			       current_step_label AS currentStepLabel, current_phase AS currentPhase,
			       started_at AS startedAt, completed_at AS completedAt, last_heartbeat_at AS lastHeartbeatAt,
			       created_at AS createdAt, updated_at AS updatedAt
			FROM agent_runs
			WHERE id = ?
		`, id).Scan(&row).Error
	}
	normalizeAgentRunRow(row)
	if len(row) == 0 {
		return row
	}
	row["events"] = h.loadAgentRunEvents(id)
	row["artifacts"] = h.loadAgentRunArtifacts(id)
	return row
}

func agentRunTerminal(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "completed", "failed", "cancelled":
		return true
	default:
		return false
	}
}

func agentRunChanged(previous, next map[string]any) bool {
	if len(previous) == 0 || len(next) == 0 {
		return true
	}
	keys := []string{"status", "currentPhase", "currentStepKey", "currentStepLabel", "resultSummary"}
	for _, key := range keys {
		if asString(previous[key]) != asString(next[key]) {
			return true
		}
	}
	if len(asSlice(previous["events"])) != len(asSlice(next["events"])) {
		return true
	}
	return len(asSlice(previous["artifacts"])) != len(asSlice(next["artifacts"]))
}

func asSlice(value any) []any {
	switch typed := value.(type) {
	case []any:
		return typed
	case []map[string]any:
		out := make([]any, 0, len(typed))
		for _, item := range typed {
			out = append(out, item)
		}
		return out
	default:
		return nil
	}
}

func normalizeAgentRunRows(rows []map[string]any) {
	for _, row := range rows {
		normalizeAgentRunRow(row)
	}
}

func normalizeAgentRunRow(row map[string]any) {
	if len(row) == 0 {
		return
	}
	row["selectedSkillIds"] = parseIDArray(row["selectedSkillIds"])
	row["plan"] = parseJSONObject(row["plan"])
}
