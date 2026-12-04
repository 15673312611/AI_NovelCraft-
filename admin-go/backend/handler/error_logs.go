package handler

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"net/http"
	"novel-admin/model"
	"strconv"
	"strings"
	"time"
)

type ErrorLogHandler struct{ db *gorm.DB }

func NewErrorLogHandler(db *gorm.DB) *ErrorLogHandler { return &ErrorLogHandler{db: db} }

type errorLogRow struct {
	ID            int64      `json:"id"`
	TraceID       string     `json:"traceId"`
	Source        string     `json:"source"`
	Module        string     `json:"module"`
	Operation     string     `json:"operation"`
	Status        string     `json:"status"`
	UserID        int64      `json:"userId"`
	Username      string     `json:"username"`
	NovelID       int64      `json:"novelId"`
	NovelTitle    string     `json:"novelTitle"`
	ChapterNumber int        `json:"chapterNumber"`
	Model         string     `json:"model"`
	SourceHash    string     `json:"sourceHash"`
	Attempt       int        `json:"attempt"`
	ErrorCode     string     `json:"errorCode"`
	Message       string     `json:"message"`
	Details       string     `json:"details,omitempty"`
	CreatedAt     time.Time  `json:"createdAt"`
	ResolvedAt    *time.Time `json:"resolvedAt"`
}

func (h *ErrorLogHandler) query(c *gin.Context) (*gorm.DB, bool) {
	q := h.db.Table("application_error_logs e")
	for _, field := range []string{"module", "status"} {
		if v := strings.TrimSpace(c.Query(field)); v != "" {
			q = q.Where("e."+field+" = ?", v)
		}
	}
	for param, column := range map[string]string{"novelId": "novel_id", "userId": "user_id", "chapterNumber": "chapter_number"} {
		if v := strings.TrimSpace(c.Query(param)); v != "" {
			n, err := strconv.ParseInt(v, 10, 64)
			if err != nil || n < 1 {
				c.JSON(http.StatusBadRequest, gin.H{"message": "编号筛选必须为正整数"})
				return nil, false
			}
			q = q.Where("e."+column+" = ?", n)
		}
	}
	if keyword := strings.TrimSpace(c.Query("keyword")); keyword != "" {
		keyword = "%" + keyword + "%"
		q = q.Where("(e.message LIKE ? OR e.error_code LIKE ? OR e.operation LIKE ? OR e.trace_id LIKE ?)", keyword, keyword, keyword, keyword)
	}
	for _, param := range []string{"startDate", "endDate"} {
		if v := strings.TrimSpace(c.Query(param)); v != "" {
			date, err := time.ParseInLocation("2006-01-02", v, time.Local)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"message": "日期格式应为 YYYY-MM-DD"})
				return nil, false
			}
			if param == "startDate" {
				q = q.Where("e.created_at >= ?", date)
			} else {
				q = q.Where("e.created_at < ?", date.AddDate(0, 0, 1))
			}
		}
	}
	return q, true
}
func (h *ErrorLogHandler) List(c *gin.Context) {
	q, ok := h.query(c)
	if !ok {
		return
	}
	page, size := queryIntDefault(c, "page", 1), queryIntDefault(c, "size", 20)
	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = 20
	}
	if size > 100 {
		size = 100
	}
	if page > 1000000 {
		c.JSON(http.StatusBadRequest, gin.H{"message": "页码超出范围"})
		return
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		c.JSON(500, gin.H{"message": "读取错误日志失败"})
		return
	}
	rows := []errorLogRow{}
	err := q.Joins("LEFT JOIN users u ON u.id=e.user_id").Joins("LEFT JOIN novels n ON n.id=e.novel_id").Select("e.id,e.trace_id,e.source,e.module,e.operation,e.status,e.user_id,e.novel_id,e.chapter_number,e.model,e.source_hash,e.attempt,e.error_code,e.message,e.created_at,e.resolved_at,COALESCE(u.username,'') AS username,COALESCE(n.title,'') AS novel_title").Order("e.created_at DESC,e.id DESC").Limit(size).Offset((page - 1) * size).Scan(&rows).Error
	if err != nil {
		c.JSON(500, gin.H{"message": "读取错误日志失败"})
		return
	}
	c.JSON(200, model.NewPageResult(rows, total, page, size))
}
func (h *ErrorLogHandler) Get(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id < 1 {
		c.JSON(400, gin.H{"message": "日志编号无效"})
		return
	}
	var row errorLogRow
	result := h.db.Table("application_error_logs e").Joins("LEFT JOIN users u ON u.id=e.user_id").Joins("LEFT JOIN novels n ON n.id=e.novel_id").Select("e.*,COALESCE(u.username,'') AS username,COALESCE(n.title,'') AS novel_title").Where("e.id = ?", id).Limit(1).Scan(&row)
	if result.Error != nil {
		c.JSON(500, gin.H{"message": "读取错误详情失败"})
		return
	}
	if result.RowsAffected == 0 {
		c.JSON(404, gin.H{"message": "错误日志不存在"})
		return
	}
	c.JSON(200, row)
}
func (h *ErrorLogHandler) Stats(c *gin.Context) {
	q, ok := h.query(c)
	if !ok {
		return
	}
	var stats struct {
		Total     int64 `json:"total"`
		Failed    int64 `json:"failed"`
		Recovered int64 `json:"recovered"`
		Retrying  int64 `json:"retrying"`
		Warning   int64 `json:"warning"`
	}
	err := q.Select("COUNT(*) AS total,COALESCE(SUM(status='FAILED'),0) AS failed,COALESCE(SUM(status='RECOVERED'),0) AS recovered,COALESCE(SUM(status='RETRYING'),0) AS retrying,COALESCE(SUM(status='WARNING'),0) AS warning").Scan(&stats).Error
	if err != nil {
		c.JSON(500, gin.H{"message": "读取错误统计失败"})
		return
	}
	c.JSON(200, stats)
}
