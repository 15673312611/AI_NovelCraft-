package handler

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"novel-admin/model"
)

type AITaskHandler struct {
	db     *gorm.DB
	schema *schemaInspector
}

func NewAITaskHandler(db *gorm.DB) *AITaskHandler {
	return &AITaskHandler{
		db:     db,
		schema: newSchemaInspector(db),
	}
}

func (h *AITaskHandler) List(c *gin.Context) {
	page := queryIntDefault(c, "page", 1)
	size := queryIntDefault(c, "size", 10)
	if page <= 0 {
		page = 1
	}
	if size <= 0 {
		size = 10
	}

	status := strings.TrimSpace(c.Query("status"))
	taskType := strings.TrimSpace(c.Query("type"))
	keyword := strings.TrimSpace(c.Query("keyword"))
	novelID := strings.TrimSpace(c.Query("novelId"))
	userID := strings.TrimSpace(c.Query("userId"))
	offset := (page - 1) * size

	where := []string{"1 = 1"}
	args := make([]interface{}, 0, 8)

	if status != "" {
		where = append(where, "t.status = ?")
		args = append(args, status)
	}
	if taskType != "" {
		where = append(where, "t.type = ?")
		args = append(args, taskType)
	}
	if novelID != "" {
		where = append(where, "CAST(t.novel_id AS CHAR) = ?")
		args = append(args, novelID)
	}
	if userID != "" {
		where = append(where, "CAST(t.user_id AS CHAR) = ?")
		args = append(args, userID)
	}
	if keyword != "" {
		like := "%" + keyword + "%"
		where = append(where, "(t.name LIKE ? OR u.username LIKE ? OR u.nickname LIKE ? OR n.title LIKE ?)")
		args = append(args, like, like, like, like)
	}

	whereSQL := strings.Join(where, " AND ")

	rows := make([]model.AITaskListItem, 0, size)
	var total int64

	listArgs := append([]interface{}{}, args...)
	listArgs = append(listArgs, size, offset)
	h.db.Raw(`
		SELECT
			t.id,
			t.name,
			t.type,
			t.status,
			COALESCE(t.progress_percentage, 0) AS progress_percentage,
			COALESCE(t.cost_estimate, 0) AS cost_estimate,
			COALESCE(t.actual_cost, 0) AS actual_cost,
			COALESCE(t.retry_count, 0) AS retry_count,
			COALESCE(t.max_retries, 0) AS max_retries,
			COALESCE(NULLIF(u.nickname, ''), u.username, '') AS username,
			COALESCE(n.title, '') AS novel_title,
			t.created_at,
			t.started_at,
			t.completed_at,
			COALESCE(t.error, '') AS error
		FROM ai_tasks t
		LEFT JOIN users u ON u.id = t.user_id
		LEFT JOIN novels n ON n.id = t.novel_id
		WHERE `+whereSQL+`
		ORDER BY t.created_at DESC, t.id DESC
		LIMIT ? OFFSET ?
	`, listArgs...).Scan(&rows)

	h.db.Raw(`
		SELECT COUNT(*)
		FROM ai_tasks t
		LEFT JOIN users u ON u.id = t.user_id
		LEFT JOIN novels n ON n.id = t.novel_id
		WHERE `+whereSQL, args...).Scan(&total)

	c.JSON(http.StatusOK, model.NewPageResult(rows, total, page, size))
}

func (h *AITaskHandler) Get(c *gin.Context) {
	id := c.Param("id")
	var row model.AITaskDetail
	h.db.Raw(`
		SELECT
			t.id,
			t.name,
			t.type,
			t.status,
			COALESCE(t.progress_percentage, 0) AS progress_percentage,
			COALESCE(t.cost_estimate, 0) AS cost_estimate,
			COALESCE(t.actual_cost, 0) AS actual_cost,
			COALESCE(t.retry_count, 0) AS retry_count,
			COALESCE(t.max_retries, 0) AS max_retries,
			COALESCE(NULLIF(u.nickname, ''), u.username, '') AS username,
			COALESCE(n.title, '') AS novel_title,
			COALESCE(t.user_id, 0) AS user_id,
			COALESCE(t.created_by, 0) AS created_by,
			COALESCE(t.novel_id, 0) AS novel_id,
			COALESCE(t.input, '') AS input,
			COALESCE(t.output, '') AS output,
			COALESCE(t.parameters, '') AS parameters,
			COALESCE(t.error, '') AS error,
			t.created_at,
			t.started_at,
			t.completed_at
		FROM ai_tasks t
		LEFT JOIN users u ON u.id = t.user_id
		LEFT JOIN novels n ON n.id = t.novel_id
		WHERE t.id = ?
	`, id).Scan(&row)

	if row.ID == 0 {
		c.JSON(http.StatusNotFound, gin.H{"message": "任务不存在"})
		return
	}

	c.JSON(http.StatusOK, row)
}

func (h *AITaskHandler) Retry(c *gin.Context) {
	id := c.Param("id")
	if !h.schema.TableExists("ai_tasks") {
		c.JSON(http.StatusServiceUnavailable, gin.H{"success": false, "message": "AI 任务表不存在"})
		return
	}

	if err := h.db.Exec(`
		UPDATE ai_tasks
		SET
			status = 'PENDING',
			error = NULL,
			started_at = NULL,
			completed_at = NULL,
			progress_percentage = 0,
			retry_count = COALESCE(retry_count, 0) + 1,
			updated_at = NOW()
		WHERE id = ?
	`, id).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "重新排队失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"success": true, "message": "任务已重新排队"})
}

func (h *AITaskHandler) Stop(c *gin.Context) {
	id := c.Param("id")
	if !h.schema.TableExists("ai_tasks") {
		c.JSON(http.StatusServiceUnavailable, gin.H{"success": false, "message": "AI task table unavailable"})
		return
	}

	if err := h.db.Exec(`
		UPDATE ai_tasks
		SET
			status = 'CANCELLED',
			completed_at = NOW(),
			updated_at = NOW()
		WHERE id = ? AND status IN ('PENDING', 'RUNNING')
	`, id).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "停止任务失败"})
		return
	}

	h.Get(c)
}

func (h *AITaskHandler) Progress(c *gin.Context) {
	id := c.Param("id")
	type progressRow struct {
		ID                 int64      `json:"id"`
		Status             string     `json:"status"`
		ProgressPercentage int        `json:"progressPercentage"`
		Error              string     `json:"error"`
		StartedAt          *time.Time `json:"startedAt"`
		CompletedAt        *time.Time `json:"completedAt"`
	}

	var row progressRow
	h.db.Raw(`
		SELECT
			id,
			COALESCE(status, '') AS status,
			COALESCE(progress_percentage, 0) AS progress_percentage,
			COALESCE(error, '') AS error,
			started_at,
			completed_at
		FROM ai_tasks
		WHERE id = ?
	`, id).Scan(&row)

	if row.ID == 0 {
		c.JSON(http.StatusNotFound, gin.H{"message": "task not found"})
		return
	}

	c.JSON(http.StatusOK, row)
}

func (h *AITaskHandler) Delete(c *gin.Context) {
	id := c.Param("id")
	if !h.schema.TableExists("ai_tasks") {
		c.JSON(http.StatusServiceUnavailable, gin.H{"success": false, "message": "AI 任务表不存在"})
		return
	}

	if err := h.db.Exec("DELETE FROM ai_tasks WHERE id = ?", id).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "删除失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "删除成功"})
}

func (h *AITaskHandler) Stats(c *gin.Context) {
	result := gin.H{
		"total":        int64(0),
		"pending":      int64(0),
		"running":      int64(0),
		"completed":    int64(0),
		"failed":       int64(0),
		"cancelled":    int64(0),
		"averageCost":  0.0,
		"averageRetry": 0.0,
	}

	if !h.schema.TableExists("ai_tasks") {
		c.JSON(http.StatusOK, result)
		return
	}

	var total, pending, running, completed, failed, cancelled int64
	var averageCost, averageRetry float64
	h.db.Raw("SELECT COUNT(*) FROM ai_tasks").Scan(&total)
	h.db.Raw("SELECT COUNT(*) FROM ai_tasks WHERE status = 'PENDING'").Scan(&pending)
	h.db.Raw("SELECT COUNT(*) FROM ai_tasks WHERE status = 'RUNNING'").Scan(&running)
	h.db.Raw("SELECT COUNT(*) FROM ai_tasks WHERE status = 'COMPLETED'").Scan(&completed)
	h.db.Raw("SELECT COUNT(*) FROM ai_tasks WHERE status = 'FAILED'").Scan(&failed)
	h.db.Raw("SELECT COUNT(*) FROM ai_tasks WHERE status = 'CANCELLED'").Scan(&cancelled)
	h.db.Raw("SELECT COALESCE(AVG(actual_cost), 0) FROM ai_tasks WHERE actual_cost IS NOT NULL").Scan(&averageCost)
	h.db.Raw("SELECT COALESCE(AVG(retry_count), 0) FROM ai_tasks").Scan(&averageRetry)

	result["total"] = total
	result["pending"] = pending
	result["running"] = running
	result["completed"] = completed
	result["failed"] = failed
	result["cancelled"] = cancelled
	result["averageCost"] = averageCost
	result["averageRetry"] = averageRetry

	c.JSON(http.StatusOK, result)
}

func (h *AITaskHandler) BatchRetry(c *gin.Context) {
	var req struct {
		TaskIDs []int64 `json:"taskIds"`
	}
	_ = c.ShouldBindJSON(&req)
	if !h.schema.TableExists("ai_tasks") {
		c.JSON(http.StatusServiceUnavailable, gin.H{"success": false, "message": "AI 任务表不存在"})
		return
	}

	if len(req.TaskIDs) > 0 {
		if err := h.db.Exec(`
			UPDATE ai_tasks
			SET
				status = 'PENDING',
				error = NULL,
				started_at = NULL,
				completed_at = NULL,
				progress_percentage = 0,
				retry_count = COALESCE(retry_count, 0) + 1,
				updated_at = NOW()
			WHERE id IN (?)
		`, req.TaskIDs).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "批量重新排队失败"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"success": true, "message": "已批量重新排队指定任务", "count": len(req.TaskIDs)})
		return
	}

	res := h.db.Exec(`
		UPDATE ai_tasks
		SET
			status = 'PENDING',
			error = NULL,
			started_at = NULL,
			completed_at = NULL,
			progress_percentage = 0,
			retry_count = COALESCE(retry_count, 0) + 1,
			updated_at = NOW()
		WHERE status = 'FAILED'
	`)
	if res.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "批量重试失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "已重试所有失败任务", "count": res.RowsAffected})
}

func (h *AITaskHandler) BatchDelete(c *gin.Context) {
	var req struct {
		TaskIDs []int64 `json:"taskIds" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || len(req.TaskIDs) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"message": "请选择至少一个任务"})
		return
	}
	if !h.schema.TableExists("ai_tasks") {
		c.JSON(http.StatusServiceUnavailable, gin.H{"success": false, "message": "AI 任务表不存在"})
		return
	}

	if err := h.db.Exec("DELETE FROM ai_tasks WHERE id IN (?)", req.TaskIDs).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "批量删除失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "批量删除成功", "count": len(req.TaskIDs)})
}
