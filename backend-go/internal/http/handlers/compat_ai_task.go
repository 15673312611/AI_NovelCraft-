package handlers

import (
	"net/http"
	"novel-backend-go/internal/http/middleware"
	"novel-backend-go/internal/http/response"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func (h *CompatHandler) AITaskList(c *gin.Context) {
	page := queryInt(c, "page", 0)
	size := queryInt(c, "size", 10)
	rows := make([]map[string]any, 0)
	where, args := aiTaskFilters(c)
	if h.services.Schema.TableExists("ai_tasks") {
		_ = h.services.DB.Raw(`
			SELECT id, type, status, name AS title, '' AS description,
			       COALESCE(input, '') AS prompt, COALESCE(output, '') AS result,
			       COALESCE(novel_id, 0) AS novelId, 0 AS chapterId,
			       'gpt-4' AS model, 1000 AS maxTokens,
			       0.7 AS temperature, COALESCE(actual_cost, cost_estimate, 0) AS cost,
			       0 AS tokenCount, COALESCE(retry_count, 0) AS retryCount,
			       COALESCE(max_retries, 3) AS maxRetries, 300 AS timeout,
			       COALESCE(progress_percentage, 0) AS progressPercentage,
			       COALESCE(progress_percentage, 0) AS progress,
			       estimated_completion AS estimatedCompletion, parameters,
			       created_at AS createdAt, updated_at AS updatedAt, started_at AS startedAt, completed_at AS completedAt,
			       COALESCE(error, '') AS errorMessage, user_id AS userId,
			       COALESCE(created_by, user_id, 0) AS createdBy,
			       NULL AS executionTime, NULL AS novelTitle, NULL AS createdByUsername
			FROM ai_tasks
			`+where+`
			ORDER BY created_at DESC, id DESC
			LIMIT ? OFFSET ?
		`, append(args, size, page*size)...).Scan(&rows).Error
	}
	var total int64
	if h.services.Schema.TableExists("ai_tasks") {
		_ = h.services.DB.Raw(`SELECT COUNT(*) FROM ai_tasks `+where, args...).Scan(&total).Error
	}
	totalPages := calcPages(total, size)
	c.JSON(http.StatusOK, gin.H{
		"content":       rows,
		"totalElements": total,
		"totalPages":    totalPages,
		"currentPage":   page,
		"size":          size,
		"first":         page == 0,
		"last":          totalPages == 0 || int64(page) >= totalPages-1,
		"empty":         len(rows) == 0,
	})
}

func aiTaskFilters(c *gin.Context) (string, []any) {
	clauses := make([]string, 0, 3)
	args := make([]any, 0, 3)
	if status := strings.TrimSpace(c.Query("status")); status != "" {
		clauses = append(clauses, "status = ?")
		args = append(args, strings.ToUpper(status))
	}
	if taskType := strings.TrimSpace(c.Query("type")); taskType != "" {
		clauses = append(clauses, "type = ?")
		args = append(args, strings.ToUpper(taskType))
	}
	if novelID := queryInt64(c, "novelId", 0); novelID > 0 {
		clauses = append(clauses, "novel_id = ?")
		args = append(args, novelID)
	}
	if len(clauses) == 0 {
		return "", args
	}
	return "WHERE " + strings.Join(clauses, " AND "), args
}

func (h *CompatHandler) AITaskGet(c *gin.Context) {
	row, ok := h.getAITaskForCurrentUser(c)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, row)
}

func (h *CompatHandler) getAITaskForCurrentUser(c *gin.Context) (map[string]any, bool) {
	row := map[string]any{}
	if !h.services.Schema.TableExists("ai_tasks") {
		response.Error(c, http.StatusNotFound, "任务不存在")
		return nil, false
	}
	_ = h.services.DB.Raw(`
		SELECT id, type, status, name AS title, '' AS description,
		       COALESCE(input, '') AS prompt, COALESCE(output, '') AS result,
		       COALESCE(novel_id, 0) AS novelId, 0 AS chapterId,
		       'gpt-4' AS model, 1000 AS maxTokens, 0.7 AS temperature,
		       COALESCE(actual_cost, cost_estimate, 0) AS cost, 0 AS tokenCount,
		       COALESCE(retry_count, 0) AS retryCount, COALESCE(max_retries, 3) AS maxRetries,
		       300 AS timeout, COALESCE(progress_percentage, 0) AS progressPercentage,
		       COALESCE(progress_percentage, 0) AS progress, estimated_completion AS estimatedCompletion,
		       parameters, created_at AS createdAt, updated_at AS updatedAt, started_at AS startedAt,
		       completed_at AS completedAt, COALESCE(error, '') AS errorMessage,
		       COALESCE(created_by, user_id, 0) AS createdBy,
		       user_id AS userId,
		       NULL AS executionTime, NULL AS novelTitle, NULL AS createdByUsername
		FROM ai_tasks
		WHERE id = ?
	`, paramInt64(c, "id")).Scan(&row).Error
	if len(row) == 0 {
		response.Error(c, http.StatusNotFound, "任务不存在")
		return nil, false
	}
	taskUserID := pickCompatInt64(row["userId"], 0)
	if taskUserID > 0 && taskUserID != middleware.CurrentUserID(c) {
		response.Error(c, http.StatusForbidden, "无权查看此任务")
		return nil, false
	}
	return row, true
}

func (h *CompatHandler) AITaskCreate(c *gin.Context) {
	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	record := map[string]any{
		"type":       payload["type"],
		"name":       valueOr(asString(payload["title"]), "AI Task"),
		"status":     "PENDING",
		"input":      payload["prompt"],
		"novel_id":   payload["novelId"],
		"created_by": middleware.CurrentUserID(c),
		"user_id":    middleware.CurrentUserID(c),
		"created_at": time.Now(),
		"updated_at": time.Now(),
	}
	if parameters := jsonString(payload, "{}"); parameters != "{}" {
		record["parameters"] = parameters
	}
	if h.services.Schema.TableExists("ai_tasks") {
		id, err := createWithLastInsertID(h.services, "ai_tasks", record)
		if err != nil {
			response.Error(c, http.StatusBadRequest, err.Error())
			return
		}
		c.Params = append(c.Params, gin.Param{Key: "id", Value: strconv.FormatInt(id, 10)})
		h.AITaskGet(c)
		return
	}
	c.JSON(http.StatusOK, record)
}

func (h *CompatHandler) AITaskDelete(c *gin.Context) {
	if !h.canMutateAITask(c, true) {
		return
	}
	_ = h.services.DB.Table("ai_tasks").Where("id = ?", paramInt64(c, "id")).Delete(nil).Error
	c.Status(http.StatusOK)
}

func (h *CompatHandler) AITaskStop(c *gin.Context) {
	if !h.canMutateAITask(c, false) {
		return
	}
	_ = h.services.DB.Table("ai_tasks").Where("id = ?", paramInt64(c, "id")).Updates(map[string]any{"status": "CANCELLED", "updated_at": time.Now()}).Error
	h.AITaskGet(c)
}

func (h *CompatHandler) AITaskRetry(c *gin.Context) {
	if !h.canMutateAITask(c, false) {
		return
	}
	_ = h.services.DB.Table("ai_tasks").Where("id = ?", paramInt64(c, "id")).Updates(map[string]any{
		"status":       "PENDING",
		"error":        nil,
		"started_at":   nil,
		"completed_at": nil,
		"retry_count":  gorm.Expr("COALESCE(retry_count, 0) + 1"),
		"updated_at":   time.Now(),
	}).Error
	h.AITaskGet(c)
}

func (h *CompatHandler) canMutateAITask(c *gin.Context, requireOwner bool) bool {
	if !h.services.Schema.TableExists("ai_tasks") {
		response.Error(c, http.StatusNotFound, "任务不存在")
		return false
	}
	row := map[string]any{}
	_ = h.services.DB.Raw(`SELECT id, user_id FROM ai_tasks WHERE id = ? LIMIT 1`, paramInt64(c, "id")).Scan(&row).Error
	if len(row) == 0 {
		response.Error(c, http.StatusNotFound, "任务不存在")
		return false
	}
	taskUserID := pickCompatInt64(row["user_id"], 0)
	if requireOwner && taskUserID <= 0 {
		response.Error(c, http.StatusForbidden, "无权删除此任务")
		return false
	}
	if taskUserID > 0 && taskUserID != middleware.CurrentUserID(c) {
		if requireOwner {
			response.Error(c, http.StatusForbidden, "无权删除此任务")
		} else {
			response.Error(c, http.StatusForbidden, "无权操作此任务")
		}
		return false
	}
	return true
}

func (h *CompatHandler) AITaskStats(c *gin.Context) {
	var total int64
	var completed int64
	var failed int64
	var running int64
	var pending int64
	if h.services.Schema.TableExists("ai_tasks") {
		_ = h.services.DB.Table("ai_tasks").Count(&total).Error
		_ = h.services.DB.Table("ai_tasks").Where("status = ?", "COMPLETED").Count(&completed).Error
		_ = h.services.DB.Table("ai_tasks").Where("status = ?", "FAILED").Count(&failed).Error
		_ = h.services.DB.Table("ai_tasks").Where("status = ?", "RUNNING").Count(&running).Error
		_ = h.services.DB.Table("ai_tasks").Where("status = ?", "PENDING").Count(&pending).Error
	}
	successRate := 0.0
	if total > 0 {
		successRate = float64(completed) / float64(total) * 100
		successRate = float64(int(successRate*100+0.5)) / 100
	}
	c.JSON(http.StatusOK, gin.H{"totalTasks": total, "completedTasks": completed, "failedTasks": failed, "runningTasks": running, "pendingTasks": pending, "totalCost": 0.0, "averageCost": 0.0, "successRate": successRate, "averageExecutionTime": 120})
}

func (h *CompatHandler) AITaskModels(c *gin.Context) {
	h.CreditModels(c)
}

func (h *CompatHandler) AITaskEstimate(c *gin.Context) {
	var payload struct {
		Prompt    string `json:"prompt"`
		Model     string `json:"model"`
		MaxTokens int    `json:"maxTokens"`
	}
	_ = c.ShouldBindJSON(&payload)
	if payload.Model == "" {
		payload.Model = "gpt-4"
	}
	if payload.MaxTokens <= 0 {
		payload.MaxTokens = 1000
	}
	estimatedTokens := len([]rune(payload.Prompt)) / 3
	if estimatedTokens < 200 {
		estimatedTokens = 200
	}
	if estimatedTokens > payload.MaxTokens {
		estimatedTokens = payload.MaxTokens
	}
	unitCost := 0.0015
	if payload.Model == "gpt-4" {
		unitCost = 0.03
	} else if payload.Model == "gpt-4o" {
		unitCost = 0.005
	}
	estimatedCost := (float64(estimatedTokens) / 1000.0) * unitCost
	c.JSON(http.StatusOK, gin.H{"estimatedTokens": estimatedTokens, "estimatedCost": estimatedCost, "model": payload.Model, "maxTokens": payload.MaxTokens})
}

func (h *CompatHandler) AITaskProgress(c *gin.Context) {
	row := map[string]any{}
	if h.services.Schema.TableExists("ai_tasks") {
		_ = h.services.DB.Raw(`
			SELECT COALESCE(progress_percentage, 0) AS progress,
			       status,
			       started_at AS startedAt,
			       estimated_completion AS estimatedCompletion,
			       COALESCE(error, '') AS error
			FROM ai_tasks
			WHERE id = ?
			LIMIT 1
		`, paramInt64(c, "id")).Scan(&row).Error
	}
	if len(row) == 0 {
		c.JSON(http.StatusOK, gin.H{})
		return
	}
	c.JSON(http.StatusOK, row)
}

func (h *CompatHandler) AIGenerators(c *gin.Context) {
	rows := make([]map[string]any, 0)
	if h.services.Schema.TableExists("ai_generator") {
		_ = h.services.DB.Raw(`
			SELECT id, name, description, icon, prompt, category, sort_order AS sortOrder, status, created_at AS createdAt, updated_at AS updatedAt
			FROM ai_generator
			WHERE status = 1
			ORDER BY sort_order ASC, id ASC
		`).Scan(&rows).Error
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": rows, "message": "Fetched generators successfully"})
}

func (h *CompatHandler) AIGeneratorGet(c *gin.Context) {
	id := paramInt64(c, "id")
	row := map[string]any{}
	if h.services.Schema.TableExists("ai_generator") {
		_ = h.services.DB.Raw(`
			SELECT id, name, description, icon, prompt, category, sort_order AS sortOrder, status, created_at AS createdAt, updated_at AS updatedAt
			FROM ai_generator
			WHERE id = ?
		`, id).Scan(&row).Error
	}
	if len(row) == 0 {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "Error: 生成器不存在"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": row, "message": "Fetched generator successfully"})
}
