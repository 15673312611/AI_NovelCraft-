package handler

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"novel-admin/model"
)

type DashboardHandler struct {
	db     *gorm.DB
	schema *schemaInspector
}

func NewDashboardHandler(db *gorm.DB) *DashboardHandler {
	return &DashboardHandler{
		db:     db,
		schema: newSchemaInspector(db),
	}
}

func (h *DashboardHandler) Stats(c *gin.Context) {
	stats := model.DashboardStats{}

	if h.schema.TableExists("users") {
		h.db.Raw("SELECT COUNT(*) FROM users").Scan(&stats.TotalUsers)
		h.db.Raw("SELECT COUNT(*) FROM users WHERE status = 'ACTIVE'").Scan(&stats.ActiveUsers)
		h.db.Raw("SELECT COUNT(*) FROM users WHERE DATE(created_at) = CURDATE()").Scan(&stats.TodayNewUsers)
	}

	if h.schema.TableExists("novels") {
		h.db.Raw("SELECT COUNT(*) FROM novels").Scan(&stats.TotalNovels)
		h.db.Raw("SELECT COUNT(*) FROM novels WHERE status = 'DRAFT'").Scan(&stats.DraftNovels)
		h.db.Raw("SELECT COALESCE(SUM(word_count), 0) FROM novels").Scan(&stats.TotalWords)
		h.db.Raw("SELECT COUNT(*) FROM novels WHERE DATE(created_at) = CURDATE()").Scan(&stats.TodayNewNovels)
	}

	if h.schema.TableExists("chapters") {
		h.db.Raw("SELECT COUNT(*) FROM chapters").Scan(&stats.TotalChapters)
		if stats.TotalWords == 0 {
			h.db.Raw("SELECT COALESCE(SUM(word_count), 0) FROM chapters").Scan(&stats.TotalWords)
		}
	}

	if h.schema.TableExists("novel_volumes") {
		h.db.Raw("SELECT COUNT(*) FROM novel_volumes").Scan(&stats.TotalVolumes)
	}

	if h.schema.TableExists("ai_tasks") {
		h.db.Raw("SELECT COUNT(*) FROM ai_tasks").Scan(&stats.TotalAITasks)
		h.db.Raw("SELECT COUNT(*) FROM ai_tasks WHERE status = 'RUNNING'").Scan(&stats.RunningAITasks)
		h.db.Raw("SELECT COUNT(*) FROM ai_tasks WHERE status = 'FAILED'").Scan(&stats.FailedAITasks)
		h.db.Raw("SELECT COUNT(*) FROM ai_tasks WHERE status = 'COMPLETED'").Scan(&stats.CompletedAITasks)
		h.db.Raw("SELECT COALESCE(SUM(actual_cost), 0) FROM ai_tasks").Scan(&stats.TotalCost)
	}

	c.JSON(http.StatusOK, stats)
}

func (h *DashboardHandler) UserTrend(c *gin.Context) {
	days := queryIntDefault(c, "days", 30)
	if days <= 0 {
		days = 30
	}

	rows := make([]model.TrendPoint, 0, days)
	if h.schema.TableExists("users") {
		h.db.Raw(`
			SELECT DATE_FORMAT(created_at, '%Y-%m-%d') AS date, COUNT(*) AS count
			FROM users
			WHERE created_at >= DATE_SUB(CURDATE(), INTERVAL ? DAY)
			GROUP BY DATE(created_at)
			ORDER BY DATE(created_at)
		`, days-1).Scan(&rows)
	}

	countsByDate := make(map[string]int64, len(rows))
	for _, row := range rows {
		countsByDate[row.Date] = row.Count
	}

	result := make([]model.TrendPoint, 0, days)
	now := time.Now()
	for i := days - 1; i >= 0; i-- {
		day := now.AddDate(0, 0, -i).Format("2006-01-02")
		result = append(result, model.TrendPoint{
			Date:  day,
			Count: countsByDate[day],
		})
	}

	c.JSON(http.StatusOK, result)
}

func (h *DashboardHandler) AITaskStats(c *gin.Context) {
	rows := make([]model.AITaskTypeStat, 0)
	if h.schema.TableExists("ai_tasks") {
		h.db.Raw(`
			SELECT type, COUNT(*) AS count
			FROM ai_tasks
			GROUP BY type
			ORDER BY count DESC, type ASC
		`).Scan(&rows)
	}
	c.JSON(http.StatusOK, rows)
}

func (h *DashboardHandler) RecentTasks(c *gin.Context) {
	limit := queryIntDefault(c, "limit", 10)
	if limit <= 0 {
		limit = 10
	}

	rows := make([]model.RecentTask, 0, limit)
	if h.schema.TableExists("ai_tasks") {
		h.db.Raw(`
			SELECT
				t.id,
				t.name,
				t.type,
				t.status,
				COALESCE(t.progress_percentage, 0) AS progress_percentage,
				COALESCE(t.actual_cost, 0) AS actual_cost,
				COALESCE(t.retry_count, 0) AS retry_count,
				COALESCE(NULLIF(u.nickname, ''), u.username, '') AS username,
				COALESCE(n.title, '') AS novel_title,
				t.created_at,
				t.completed_at
			FROM ai_tasks t
			LEFT JOIN users u ON u.id = t.user_id
			LEFT JOIN novels n ON n.id = t.novel_id
			ORDER BY t.created_at DESC
			LIMIT ?
		`, limit).Scan(&rows)
	}

	c.JSON(http.StatusOK, rows)
}
