package handler

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"novel-admin/model"
)

type NovelHandler struct {
	db     *gorm.DB
	schema *schemaInspector
}

func NewNovelHandler(db *gorm.DB) *NovelHandler {
	return &NovelHandler{
		db:     db,
		schema: newSchemaInspector(db),
	}
}

func (h *NovelHandler) List(c *gin.Context) {
	page := queryIntDefault(c, "page", 1)
	size := queryIntDefault(c, "size", 10)
	if page <= 0 {
		page = 1
	}
	if size <= 0 {
		size = 10
	}

	keyword := strings.TrimSpace(c.Query("keyword"))
	status := strings.TrimSpace(c.Query("status"))
	creationStage := strings.TrimSpace(c.Query("creationStage"))
	sortBy := strings.TrimSpace(c.Query("sortBy"))
	sortOrder := strings.ToUpper(strings.TrimSpace(c.DefaultQuery("sortOrder", "DESC")))
	if sortOrder != "ASC" {
		sortOrder = "DESC"
	}
	offset := (page - 1) * size

	joins := []string{
		"LEFT JOIN users u ON u.id = COALESCE(n.created_by, n.author_id)",
	}
	selectCols := []string{
		"n.id",
		"n.title",
		"COALESCE(n.subtitle, '') AS subtitle",
		"COALESCE(NULLIF(u.nickname, ''), u.username, '') AS author_name",
		"COALESCE(n.genre, '') AS genre",
		"COALESCE(n.status, '') AS status",
		"COALESCE(n.creation_stage, '') AS creation_stage",
		"COALESCE(n.is_public, 0) AS is_public",
		"COALESCE(n.target_total_chapters, 0) AS target_total_chapters",
		"COALESCE(n.planned_volume_count, 0) AS planned_volume_count",
		"COALESCE(n.total_word_target, 0) AS total_word_target",
		"COALESCE(n.description, '') AS description",
		"n.created_at",
		"n.updated_at",
	}

	if h.schema.TableExists("chapters") {
		joins = append(joins, `
			LEFT JOIN (
				SELECT
					novel_id,
					COUNT(*) AS total_chapters,
					COALESCE(SUM(word_count), 0) AS total_words,
					MAX(updated_at) AS last_writing_at
				FROM chapters
				GROUP BY novel_id
			) chapter_stats ON chapter_stats.novel_id = n.id`,
		)
		selectCols = append(selectCols,
			"COALESCE(chapter_stats.total_words, COALESCE(n.word_count, 0)) AS word_count",
			"COALESCE(chapter_stats.total_chapters, COALESCE(n.chapter_count, 0)) AS chapter_count",
			"chapter_stats.last_writing_at AS last_writing_at",
			"n.updated_at AS latest_activity_at",
		)
	} else {
		selectCols = append(selectCols,
			"COALESCE(n.word_count, 0) AS word_count",
			"COALESCE(n.chapter_count, 0) AS chapter_count",
			"NULL AS last_writing_at",
			"n.updated_at AS latest_activity_at",
		)
	}

	if h.schema.TableExists("novel_outlines") {
		selectCols = append(selectCols, `
			COALESCE((
				SELECT o.status
				FROM novel_outlines o
				WHERE o.novel_id = n.id
				ORDER BY o.id DESC
				LIMIT 1
			), '') AS outline_status`,
		)
	} else {
		selectCols = append(selectCols, "'' AS outline_status")
	}
	if h.schema.TableExists("novel_volumes") {
		joins = append(joins, `
			LEFT JOIN (
				SELECT novel_id, COUNT(*) AS volume_count
				FROM novel_volumes
				GROUP BY novel_id
			) volume_stats ON volume_stats.novel_id = n.id`,
		)
		selectCols = append(selectCols, "COALESCE(volume_stats.volume_count, 0) AS volume_count")
	} else {
		selectCols = append(selectCols, "0 AS volume_count")
	}
	if h.schema.TableExists("characters") {
		joins = append(joins, `
			LEFT JOIN (
				SELECT novel_id, COUNT(*) AS character_count
				FROM characters
				GROUP BY novel_id
			) character_stats ON character_stats.novel_id = n.id`,
		)
		selectCols = append(selectCols, "COALESCE(character_stats.character_count, 0) AS character_count")
	} else {
		selectCols = append(selectCols, "0 AS character_count")
	}
	if h.schema.TableExists("novel_character_profiles") {
		joins = append(joins, `
			LEFT JOIN (
				SELECT novel_id, COUNT(*) AS character_profile_count
				FROM novel_character_profiles
				GROUP BY novel_id
			) profile_stats ON profile_stats.novel_id = n.id`,
		)
		selectCols = append(selectCols, "COALESCE(profile_stats.character_profile_count, 0) AS character_profile_count")
	} else {
		selectCols = append(selectCols, "0 AS character_profile_count")
	}
	if h.schema.TableExists("volume_chapter_outlines") && h.schema.TableExists("novel_volumes") {
		joins = append(joins, `
			LEFT JOIN (
				SELECT o.novel_id, COUNT(*) AS chapter_outline_count
				FROM volume_chapter_outlines o
				INNER JOIN novel_volumes v
					ON v.id = o.volume_id AND v.novel_id = o.novel_id
				GROUP BY o.novel_id
			) chapter_outline_stats ON chapter_outline_stats.novel_id = n.id`,
		)
		selectCols = append(selectCols, "COALESCE(chapter_outline_stats.chapter_outline_count, 0) AS chapter_outline_count")
	} else {
		selectCols = append(selectCols, "0 AS chapter_outline_count")
	}
	if foreshadowingTable := h.foreshadowingTable(); foreshadowingTable != "" {
		joins = append(joins, `
			LEFT JOIN (
				SELECT novel_id, COUNT(*) AS foreshadowing_count
				FROM `+foreshadowingTable+`
				GROUP BY novel_id
			) foreshadowing_stats ON foreshadowing_stats.novel_id = n.id`,
		)
		selectCols = append(selectCols, "COALESCE(foreshadowing_stats.foreshadowing_count, 0) AS foreshadowing_count")
	} else {
		selectCols = append(selectCols, "0 AS foreshadowing_count")
	}
	if h.schema.TableExists("novel_chronicle") {
		joins = append(joins, `
			LEFT JOIN (
				SELECT novel_id, COUNT(*) AS chronicle_count
				FROM novel_chronicle
				GROUP BY novel_id
			) chronicle_stats ON chronicle_stats.novel_id = n.id`,
		)
		selectCols = append(selectCols, "COALESCE(chronicle_stats.chronicle_count, 0) AS chronicle_count")
	} else {
		selectCols = append(selectCols, "0 AS chronicle_count")
	}
	if h.schema.TableExists("novel_world_dictionary") {
		joins = append(joins, `
			LEFT JOIN (
				SELECT novel_id, COUNT(*) AS world_term_count
				FROM novel_world_dictionary
				GROUP BY novel_id
			) world_term_stats ON world_term_stats.novel_id = n.id`,
		)
		selectCols = append(selectCols, "COALESCE(world_term_stats.world_term_count, 0) AS world_term_count")
	} else {
		selectCols = append(selectCols, "0 AS world_term_count")
	}

	where := []string{"1 = 1"}
	args := make([]interface{}, 0, 8)
	if keyword != "" {
		like := "%" + keyword + "%"
		where = append(where, "(n.title LIKE ? OR n.subtitle LIKE ? OR u.username LIKE ? OR u.nickname LIKE ?)")
		args = append(args, like, like, like, like)
	}
	if status != "" {
		where = append(where, "n.status = ?")
		args = append(args, status)
	}
	if creationStage != "" {
		where = append(where, "n.creation_stage = ?")
		args = append(args, creationStage)
	}
	whereSQL := strings.Join(where, " AND ")
	joinSQL := strings.Join(joins, "\n")

	orderBy := "latest_activity_at DESC, n.id DESC"
	switch sortBy {
	case "", "latestWriting":
		orderBy = "last_writing_at IS NULL ASC, last_writing_at " + sortOrder + ", n.id DESC"
	case "updatedAt":
		orderBy = "n.updated_at " + sortOrder + ", n.id DESC"
	case "createdAt":
		orderBy = "n.created_at " + sortOrder + ", n.id DESC"
	case "wordCount":
		orderBy = "word_count " + sortOrder + ", latest_activity_at DESC, n.id DESC"
	case "chapterCount":
		orderBy = "chapter_count " + sortOrder + ", latest_activity_at DESC, n.id DESC"
	}

	rows := make([]model.NovelListItem, 0, size)
	listArgs := append([]interface{}{}, args...)
	listArgs = append(listArgs, size, offset)
	h.db.Raw(`
		SELECT `+strings.Join(selectCols, ",")+`
		FROM novels n
		`+joinSQL+`
		WHERE `+whereSQL+`
		ORDER BY `+orderBy+`
		LIMIT ? OFFSET ?
	`, listArgs...).Scan(&rows)

	var total int64
	h.db.Raw(`
		SELECT COUNT(*)
		FROM novels n
		LEFT JOIN users u ON u.id = COALESCE(n.created_by, n.author_id)
		WHERE `+whereSQL, args...).Scan(&total)

	c.JSON(http.StatusOK, model.NewPageResult(rows, total, page, size))
}

func (h *NovelHandler) Get(c *gin.Context) {
	id := c.Param("id")
	novel, found := h.loadNovelOverview(id)
	if !found {
		c.JSON(http.StatusNotFound, gin.H{"message": "\u5c0f\u8bf4\u4e0d\u5b58\u5728"})
		return
	}
	c.JSON(http.StatusOK, novel)
}

func (h *NovelHandler) Update(c *gin.Context) {
	id := c.Param("id")
	if !h.schema.TableExists("novels") {
		c.JSON(http.StatusServiceUnavailable, gin.H{"message": "\u5c0f\u8bf4\u8868\u4e0d\u5b58\u5728"})
		return
	}

	var body map[string]interface{}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "\u53c2\u6570\u9519\u8bef"})
		return
	}

	updates := map[string]interface{}{
		"updated_at": gorm.Expr("NOW()"),
	}
	assignString(updates, body, "title", "title")
	assignString(updates, body, "subtitle", "subtitle")
	assignString(updates, body, "description", "description")
	assignString(updates, body, "coverImageUrl", "cover_image_url")
	assignString(updates, body, "genre", "genre")
	assignString(updates, body, "tags", "tags")
	assignString(updates, body, "targetAudience", "target_audience")
	assignString(updates, body, "status", "status")
	assignString(updates, body, "creationStage", "creation_stage")
	assignString(updates, body, "outline", "outline")
	assignInt(updates, body, "wordCount", "word_count")
	assignInt(updates, body, "chapterCount", "chapter_count")
	assignInt(updates, body, "targetTotalChapters", "target_total_chapters")
	assignInt(updates, body, "wordsPerChapter", "words_per_chapter")
	assignInt(updates, body, "plannedVolumeCount", "planned_volume_count")
	assignInt(updates, body, "totalWordTarget", "total_word_target")
	assignFloat(updates, body, "rating", "rating")
	assignInt(updates, body, "ratingCount", "rating_count")
	assignBool(updates, body, "isPublic", "is_public")

	if len(updates) == 1 {
		c.JSON(http.StatusBadRequest, gin.H{"message": "\u6ca1\u6709\u53ef\u66f4\u65b0\u7684\u5b57\u6bb5"})
		return
	}

	if err := h.db.Table("novels").Where("id = ?", id).Updates(updates).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "更新失败"})
		return
	}
	novel, found := h.loadNovelOverview(id)
	if !found {
		c.JSON(http.StatusNotFound, gin.H{"message": "小说不存在"})
		return
	}
	c.JSON(http.StatusOK, novel)
}

func (h *NovelHandler) Delete(c *gin.Context) {
	id := c.Param("id")
	if !h.schema.TableExists("novels") {
		c.JSON(http.StatusServiceUnavailable, gin.H{"message": "\u5c0f\u8bf4\u8868\u4e0d\u5b58\u5728"})
		return
	}
	if err := h.deleteNovelData(id); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "删除失败", "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "\u5220\u9664\u6210\u529f"})
}

// allowedNovelStatuses is the whitelist of novel.status values used by the
// admin UI (filter options and batch/quick status actions).
var allowedNovelStatuses = map[string]struct{}{
	"DRAFT":     {},
	"WRITING":   {},
	"COMPLETED": {},
	"PUBLISHED": {},
	"REVIEWING": {},
	"ARCHIVED":  {},
}

func (h *NovelHandler) QuickUpdateStatus(c *gin.Context) {
	id := c.Param("id")
	var req struct {
		Status string `json:"status" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "参数错误"})
		return
	}
	status := strings.ToUpper(strings.TrimSpace(req.Status))
	if _, ok := allowedNovelStatuses[status]; !ok {
		c.JSON(http.StatusBadRequest, gin.H{"message": "不支持的状态值"})
		return
	}
	if err := h.db.Table("novels").Where("id = ?", id).Updates(map[string]interface{}{
		"status":     status,
		"updated_at": gorm.Expr("NOW()"),
	}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "更新失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "状态更新成功", "status": status})
}

func (h *NovelHandler) BatchStatus(c *gin.Context) {
	var req struct {
		NovelIDs []int64 `json:"novelIds" binding:"required"`
		Status   string  `json:"status" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || len(req.NovelIDs) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"message": "请选择至少一部作品"})
		return
	}
	status := strings.ToUpper(strings.TrimSpace(req.Status))
	if _, ok := allowedNovelStatuses[status]; !ok {
		c.JSON(http.StatusBadRequest, gin.H{"message": "不支持的状态值"})
		return
	}
	if err := h.db.Table("novels").Where("id IN (?)", req.NovelIDs).Updates(map[string]interface{}{
		"status":     status,
		"updated_at": gorm.Expr("NOW()"),
	}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "批量更新状态失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "批量更新状态成功", "count": len(req.NovelIDs)})
}

func (h *NovelHandler) BatchDelete(c *gin.Context) {
	var req struct {
		NovelIDs []int64 `json:"novelIds" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || len(req.NovelIDs) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"message": "请选择至少一部作品"})
		return
	}
	for _, id := range req.NovelIDs {
		_ = h.deleteNovelData(strconv.FormatInt(id, 10))
	}
	c.JSON(http.StatusOK, gin.H{"message": "批量删除成功", "count": len(req.NovelIDs)})
}

func (h *NovelHandler) Stats(c *gin.Context) {
	id := c.Param("id")
	c.JSON(http.StatusOK, h.loadNovelStatistics(id))
}

func (h *NovelHandler) GraphData(c *gin.Context) {
	id := c.Param("id")

	type charState struct {
		ID          int64  `json:"id"`
		CharacterID int64  `json:"characterId"`
		Name        string `json:"name"`
		Location    string `json:"location"`
		Alive       bool   `json:"alive"`
		Affiliation string `json:"affiliation"`
	}
	type relState struct {
		ID               int64  `json:"id"`
		CharacterAID     int64  `json:"characterAId"`
		CharacterBID     int64  `json:"characterBId"`
		NameA            string `json:"nameA"`
		NameB            string `json:"nameB"`
		RelationshipType string `json:"relationshipType"`
	}

	charStates := make([]charState, 0)
	relStates := make([]relState, 0)

	if h.schema.TableExists("graph_character_state") && h.schema.TableExists("characters") {
		h.db.Raw(`
			SELECT
				gcs.id,
				gcs.character_id,
				c.name,
				COALESCE(gcs.location, '') AS location,
				COALESCE(gcs.alive, 1) AS alive,
				COALESCE(gcs.affiliation, '') AS affiliation
			FROM graph_character_state gcs
			JOIN characters c ON c.id = gcs.character_id
			WHERE gcs.novel_id = ?
		`, id).Scan(&charStates)
	}
	if h.schema.TableExists("graph_relationship_state") && h.schema.TableExists("characters") {
		h.db.Raw(`
			SELECT
				grs.id,
				grs.character_a_id,
				grs.character_b_id,
				ca.name AS name_a,
				cb.name AS name_b,
				COALESCE(grs.relationship_type, '') AS relationship_type
			FROM graph_relationship_state grs
			JOIN characters ca ON ca.id = grs.character_a_id
			JOIN characters cb ON cb.id = grs.character_b_id
			WHERE grs.novel_id = ?
		`, id).Scan(&relStates)
	}

	c.JSON(http.StatusOK, gin.H{
		"characterStates":         charStates,
		"relationshipStates":      relStates,
		"totalCharacterStates":    len(charStates),
		"totalRelationshipStates": len(relStates),
	})
}
