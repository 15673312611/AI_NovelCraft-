package handler

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"novel-admin/model"
)

type QimaoHandler struct {
	db     *gorm.DB
	schema *schemaInspector
}

func NewQimaoHandler(db *gorm.DB) *QimaoHandler {
	return &QimaoHandler{db: db, schema: newSchemaInspector(db)}
}

func resolveQimaoCategoryValues(category string) []string {
	switch strings.ToLower(strings.TrimSpace(category)) {
	case "":
		return nil
	case "script":
		return []string{"script", "\u5267\u672c"}
	case "short_story", "short-story":
		return []string{"short_story", "short-story", "\u77ed\u7bc7"}
	default:
		return []string{strings.TrimSpace(category)}
	}
}

func buildQimaoWhereClause(keyword, category, status string) (string, []interface{}) {
	clauses := []string{"1 = 1"}
	args := make([]interface{}, 0, 8)

	if keyword = strings.TrimSpace(keyword); keyword != "" {
		like := "%" + keyword + "%"
		clauses = append(clauses, "(novel_title LIKE ? OR author LIKE ? OR COALESCE(description, '') LIKE ?)")
		args = append(args, like, like, like)
	}

	if categories := resolveQimaoCategoryValues(category); len(categories) > 0 {
		placeholders := make([]string, 0, len(categories))
		for _, value := range categories {
			placeholders = append(placeholders, "?")
			args = append(args, value)
		}
		clauses = append(clauses, "category IN ("+strings.Join(placeholders, ", ")+")")
	}

	if status = strings.TrimSpace(status); status != "" {
		clauses = append(clauses, "status = ?")
		args = append(args, status)
	}

	return " WHERE " + strings.Join(clauses, " AND "), args
}

func (h *QimaoHandler) List(c *gin.Context) {
	if !h.schema.TableExists("qimao_novels") {
		page := queryIntDefault(c, "page", 1)
		size := queryIntDefault(c, "size", 10)
		c.JSON(http.StatusOK, model.NewPageResult([]model.QimaoNovel{}, 0, page, size))
		return
	}
	page := queryIntDefault(c, "page", 1)
	size := queryIntDefault(c, "size", 10)
	if page <= 0 {
		page = 1
	}
	if size <= 0 {
		size = 10
	}

	whereSQL, args := buildQimaoWhereClause(c.Query("keyword"), c.Query("category"), c.Query("status"))
	offset := (page - 1) * size

	var rows []model.QimaoNovel
	var total int64
	listArgs := append([]interface{}{}, args...)
	listArgs = append(listArgs, size, offset)
	h.db.Raw(`SELECT * FROM qimao_novels`+whereSQL+` ORDER BY COALESCE(scraped_at, created_at) DESC, id DESC LIMIT ? OFFSET ?`, listArgs...).Scan(&rows)
	h.db.Raw(`SELECT COUNT(*) FROM qimao_novels`+whereSQL, args...).Scan(&total)

	c.JSON(http.StatusOK, model.NewPageResult(rows, total, page, size))
}

func (h *QimaoHandler) Get(c *gin.Context) {
	if !h.schema.TableExists("qimao_novels") {
		c.JSON(http.StatusNotFound, gin.H{"message": "\u4e03\u732b\u6570\u636e\u8868\u4e0d\u5b58\u5728"})
		return
	}
	id := c.Param("id")
	var row model.QimaoNovel
	h.db.First(&row, id)
	c.JSON(http.StatusOK, row)
}

func (h *QimaoHandler) Stats(c *gin.Context) {
	if !h.schema.TableExists("qimao_novels") {
		c.JSON(http.StatusOK, gin.H{
			"totalCount":        0,
			"totalChapterCount": 0,
			"totalWordCount":    0,
			"todayCount":        0,
		})
		return
	}

	whereSQL, args := buildQimaoWhereClause("", c.Query("category"), "")
	var totalCount, totalChapterCount, totalWordCount, todayCount int64
	h.db.Raw("SELECT COUNT(*) FROM qimao_novels"+whereSQL, args...).Scan(&totalCount)
	h.db.Raw("SELECT COALESCE(SUM(chapter_count),0) FROM qimao_novels"+whereSQL, args...).Scan(&totalChapterCount)
	h.db.Raw("SELECT COALESCE(SUM(word_count),0) FROM qimao_novels"+whereSQL, args...).Scan(&totalWordCount)

	todayArgs := append([]interface{}{}, args...)
	h.db.Raw("SELECT COUNT(*) FROM qimao_novels"+whereSQL+" AND DATE(created_at)=CURDATE()", todayArgs...).Scan(&todayCount)
	c.JSON(http.StatusOK, gin.H{
		"totalCount":        totalCount,
		"totalChapterCount": totalChapterCount,
		"totalWordCount":    totalWordCount,
		"todayCount":        todayCount,
	})
}
