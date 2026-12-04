package service

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"

	"novel-backend-go/internal/model"
	"novel-backend-go/internal/store"
)

type NovelService struct {
	db     *gorm.DB
	schema *store.SchemaInspector
}

func NewNovelService(db *gorm.DB, schema *store.SchemaInspector) *NovelService {
	return &NovelService{db: db, schema: schema}
}

func (s *NovelService) ListByAuthor(userID int64, page, size int) (model.PageResult, error) {
	if size <= 0 {
		size = 10
	}
	if page < 0 {
		page = 0
	}
	offset := page * size
	authorIDSelect, createdBySelect, ownerExpr := s.novelAuthorSQL("n")
	ownerWhere, ownerArgs := s.novelOwnerWhere("n.", userID)
	countOwnerWhere, countOwnerArgs := s.novelOwnerWhere("", userID)
	outlineSelect := s.novelOutlineSelect("n")

	rows := make([]model.NovelOverview, 0, size)
	err := s.db.Raw(fmt.Sprintf(`
		SELECT
			n.id,
			n.title,
			COALESCE(n.subtitle, '') AS subtitle,
			%s,
			%s,
			COALESCE(NULLIF(u.nickname, ''), u.username, '') AS author_name,
			COALESCE(n.description, '') AS description,
			COALESCE(n.cover_image_url, '') AS cover_image_url,
			COALESCE(n.genre, '') AS genre,
			COALESCE(n.tags, '') AS tags,
			COALESCE(n.target_audience, '') AS target_audience,
			COALESCE(n.status, 'DRAFT') AS status,
			COALESCE(n.creation_stage, '') AS creation_stage,
			COALESCE(n.is_public, 0) AS is_public,
			COALESCE(n.word_count, 0) AS word_count,
			COALESCE(n.chapter_count, 0) AS chapter_count,
			COALESCE(n.target_total_chapters, 0) AS target_total_chapters,
			COALESCE(n.words_per_chapter, 0) AS words_per_chapter,
			COALESCE(n.planned_volume_count, 0) AS planned_volume_count,
			COALESCE(n.total_word_target, 0) AS total_word_target,
			COALESCE(n.rating, 0) AS rating,
			COALESCE(n.rating_count, 0) AS rating_count,
			%s AS outline,
			n.started_at,
			n.completed_at,
			n.estimated_completion,
			n.created_at,
			n.updated_at
		FROM novels n
		LEFT JOIN users u ON u.id = %s
		WHERE %s
		ORDER BY n.updated_at DESC, n.id DESC
		LIMIT ? OFFSET ?
	`, authorIDSelect, createdBySelect, outlineSelect, ownerExpr, ownerWhere), append(ownerArgs, size, offset)...).Scan(&rows).Error
	if err != nil {
		return model.PageResult{}, err
	}
	if err := s.applyChapterStats(rows); err != nil {
		return model.PageResult{}, err
	}

	var total int64
	if err := s.db.Raw(fmt.Sprintf(`
		SELECT COUNT(*)
		FROM novels
		WHERE %s
	`, countOwnerWhere), countOwnerArgs...).Scan(&total).Error; err != nil {
		return model.PageResult{}, err
	}

	return model.NewPageResult(rows, total, page, size), nil
}

func (s *NovelService) GetByID(id int64) (*model.NovelOverview, error) {
	var row model.NovelOverview
	authorIDSelect, createdBySelect, ownerExpr := s.novelAuthorSQL("n")
	outlineSelect := s.novelOutlineSelect("n")
	err := s.db.Raw(fmt.Sprintf(`
		SELECT
			n.id,
			n.title,
			COALESCE(n.subtitle, '') AS subtitle,
			%s,
			%s,
			COALESCE(NULLIF(u.nickname, ''), u.username, '') AS author_name,
			COALESCE(n.description, '') AS description,
			COALESCE(n.cover_image_url, '') AS cover_image_url,
			COALESCE(n.genre, '') AS genre,
			COALESCE(n.tags, '') AS tags,
			COALESCE(n.target_audience, '') AS target_audience,
			COALESCE(n.status, 'DRAFT') AS status,
			COALESCE(n.creation_stage, '') AS creation_stage,
			COALESCE(n.is_public, 0) AS is_public,
			COALESCE(n.word_count, 0) AS word_count,
			COALESCE(n.chapter_count, 0) AS chapter_count,
			COALESCE(n.target_total_chapters, 0) AS target_total_chapters,
			COALESCE(n.words_per_chapter, 0) AS words_per_chapter,
			COALESCE(n.planned_volume_count, 0) AS planned_volume_count,
			COALESCE(n.total_word_target, 0) AS total_word_target,
			COALESCE(n.rating, 0) AS rating,
			COALESCE(n.rating_count, 0) AS rating_count,
			%s AS outline,
			n.started_at,
			n.completed_at,
			n.estimated_completion,
			n.created_at,
			n.updated_at
		FROM novels n
		LEFT JOIN users u ON u.id = %s
		WHERE n.id = ?
	`, authorIDSelect, createdBySelect, outlineSelect, ownerExpr), id).Scan(&row).Error
	if err != nil {
		return nil, err
	}
	if row.ID == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	if err := s.applyChapterStatsToNovel(&row); err != nil {
		return nil, err
	}
	return &row, nil
}

// novelOutlineSelect returns the canonical outline first and keeps the legacy
// novels.outline column as a read fallback for old deployments/data.
func (s *NovelService) novelOutlineSelect(alias string) string {
	legacy := "COALESCE(" + alias + ".outline, '')"
	if s.schema == nil || !s.schema.TableExists("novel_outlines") {
		return legacy
	}
	return "COALESCE((SELECT NULLIF(no.plot_structure, '') FROM novel_outlines no WHERE no.novel_id = " + alias + ".id ORDER BY CASE WHEN no.status = 'CONFIRMED' THEN 0 ELSE 1 END, no.updated_at DESC, no.id DESC LIMIT 1), " + legacy + ")"
}

func (s *NovelService) CreateSimple(userID int64, payload map[string]any) (*model.NovelOverview, error) {
	title, _ := payload["title"].(string)
	title = strings.TrimSpace(title)
	if title == "" {
		return nil, errors.New("小说标题不能为空")
	}
	desc := strings.TrimSpace(asString(payload["description"]))
	if utf8.RuneCountInString(desc) > 20000 {
		return nil, errors.New("核心构思字数不能超过20000字")
	}

	if s.schema != nil && s.schema.TableExists("users") && userID > 0 {
		var count int64
		_ = s.db.Raw(`SELECT COUNT(*) FROM users WHERE id = ?`, userID).Scan(&count).Error
		if count == 0 {
			return nil, fmt.Errorf("用户不存在，无法创建小说。用户ID: %d", userID)
		}
	}

	record := map[string]any{
		"title":                title,
		"description":          desc,
		"status":               valueOrDefault(strings.TrimSpace(asString(payload["status"])), "DRAFT"),
		"creation_stage":       valueOrDefault(strings.TrimSpace(asString(payload["creationStage"])), "OUTLINE_PENDING"),
		"outline_context_mode": valueOrDefault(strings.TrimSpace(asString(payload["outlineContextMode"])), "FULL"),
		"word_count":           0,
		"chapter_count":        0,
		"started_at":           time.Now(),
		"created_by":           userID,
		"author_id":            userID,
		"created_at":           time.Now(),
		"updated_at":           time.Now(),
	}
	assignOptionalInt(record, payload, "targetTotalChapters", "target_total_chapters")
	assignOptionalInt(record, payload, "wordsPerChapter", "words_per_chapter")
	assignOptionalInt(record, payload, "plannedVolumeCount", "planned_volume_count")
	assignOptionalInt(record, payload, "totalWordTarget", "total_word_target")
	s.filterNovelColumns(record)

	var id int64
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Table("novels").Create(record).Error; err != nil {
			return err
		}
		switch raw := record["id"].(type) {
		case int64:
			id = raw
		case int:
			id = int64(raw)
		}
		if id == 0 {
			return tx.Raw("SELECT LAST_INSERT_ID()").Scan(&id).Error
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetByID(id)
}

func (s *NovelService) Update(id, userID int64, payload map[string]any) (*model.NovelOverview, error) {
	if rawDesc, ok := payload["description"]; ok {
		desc := strings.TrimSpace(asString(rawDesc))
		if utf8.RuneCountInString(desc) > 20000 {
			return nil, errors.New("核心构思字数不能超过20000字")
		}
	}

	novel, err := s.GetByID(id)
	if err != nil {
		return nil, err
	}
	if novel.AuthorID != userID && novel.CreatedBy != userID {
		return nil, errors.New("无权操作该小说")
	}

	updates := map[string]any{"updated_at": time.Now()}
	assignOptionalString(updates, payload, "title", "title")
	assignOptionalString(updates, payload, "subtitle", "subtitle")
	assignOptionalString(updates, payload, "description", "description")
	assignOptionalString(updates, payload, "genre", "genre")
	assignOptionalString(updates, payload, "status", "status")
	assignOptionalString(updates, payload, "outline", "outline")
	assignOptionalString(updates, payload, "creationStage", "creation_stage")
	assignOptionalString(updates, payload, "outlineContextMode", "outline_context_mode")
	assignOptionalInt(updates, payload, "targetTotalChapters", "target_total_chapters")
	assignOptionalInt(updates, payload, "wordsPerChapter", "words_per_chapter")
	assignOptionalInt(updates, payload, "plannedVolumeCount", "planned_volume_count")
	assignOptionalInt(updates, payload, "totalWordTarget", "total_word_target")
	s.filterNovelColumns(updates)

	if err := s.db.Table("novels").Where("id = ?", id).Updates(updates).Error; err != nil {
		return nil, err
	}
	return s.GetByID(id)
}

func (s *NovelService) novelAuthorSQL(alias string) (string, string, string) {
	prefix := alias + "."
	hasCreatedBy := s.schema.ColumnExists("novels", "created_by")
	hasAuthorID := s.schema.ColumnExists("novels", "author_id")
	authorExpr := "0"
	createdExpr := "0"
	switch {
	case hasCreatedBy && hasAuthorID:
		authorExpr = "COALESCE(" + prefix + "author_id, " + prefix + "created_by)"
		createdExpr = "COALESCE(" + prefix + "created_by, " + prefix + "author_id)"
	case hasAuthorID:
		authorExpr = prefix + "author_id"
		createdExpr = prefix + "author_id"
	case hasCreatedBy:
		authorExpr = prefix + "created_by"
		createdExpr = prefix + "created_by"
	}
	return "COALESCE(" + authorExpr + ", 0) AS author_id", "COALESCE(" + createdExpr + ", 0) AS created_by", s.novelOwnerExpr(prefix)
}

func (s *NovelService) novelOwnerExpr(prefix string) string {
	hasCreatedBy := s.schema.ColumnExists("novels", "created_by")
	hasAuthorID := s.schema.ColumnExists("novels", "author_id")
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

func (s *NovelService) novelOwnerWhere(prefix string, userID int64) (string, []any) {
	hasCreatedBy := s.schema.ColumnExists("novels", "created_by")
	hasAuthorID := s.schema.ColumnExists("novels", "author_id")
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

func (s *NovelService) applyChapterStats(rows []model.NovelOverview) error {
	if len(rows) == 0 || !s.schema.TableExists("chapters") {
		return nil
	}
	ids := make([]int64, 0, len(rows))
	byID := make(map[int64]int, len(rows))
	for i := range rows {
		if rows[i].ID <= 0 {
			continue
		}
		ids = append(ids, rows[i].ID)
		byID[rows[i].ID] = i
	}
	if len(ids) == 0 {
		return nil
	}
	var stats []struct {
		NovelID       int64
		TotalChapters int
		TotalWords    int
	}
	if err := s.db.Raw(`
		SELECT novel_id, COUNT(*) AS total_chapters, COALESCE(SUM(word_count), 0) AS total_words
		FROM chapters
		WHERE novel_id IN ?
		GROUP BY novel_id
	`, ids).Scan(&stats).Error; err != nil {
		return err
	}
	for _, stat := range stats {
		if index, ok := byID[stat.NovelID]; ok {
			rows[index].ChapterCount = stat.TotalChapters
			rows[index].WordCount = stat.TotalWords
		}
	}
	return nil
}

func (s *NovelService) applyChapterStatsToNovel(row *model.NovelOverview) error {
	if row == nil || row.ID <= 0 || !s.schema.TableExists("chapters") {
		return nil
	}
	var stat struct {
		TotalChapters int
		TotalWords    int
	}
	if err := s.db.Raw(`
		SELECT COUNT(*) AS total_chapters, COALESCE(SUM(word_count), 0) AS total_words
		FROM chapters
		WHERE novel_id = ?
	`, row.ID).Scan(&stat).Error; err != nil {
		return err
	}
	row.ChapterCount = stat.TotalChapters
	row.WordCount = stat.TotalWords
	return nil
}

func (s *NovelService) filterNovelColumns(record map[string]any) {
	for key := range record {
		if !s.schema.ColumnExists("novels", key) {
			delete(record, key)
		}
	}
}

func (s *NovelService) Delete(id, userID int64) error {
	novel, err := s.GetByID(id)
	if err != nil {
		return err
	}
	if novel.AuthorID != userID && novel.CreatedBy != userID {
		return errors.New("无权操作该小说")
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := s.deleteRelatedNovelData(tx, id); err != nil {
			return err
		}
		result := tx.Table("novels").Where("id = ?", id).Delete(nil)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return nil
	})
}

func (s *NovelService) GetOutlineText(id int64) (map[string]any, error) {
	novel, err := s.GetByID(id)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"novelId": id,
		"outline": novel.Outline,
	}, nil
}

func asString(value any) string {
	if value == nil {
		return ""
	}
	if str, ok := value.(string); ok {
		return str
	}
	return ""
}

func valueOrDefault(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

func assignOptionalString(dst map[string]any, src map[string]any, bodyKey, column string) {
	value, ok := src[bodyKey]
	if !ok {
		return
	}
	if str, ok := value.(string); ok {
		dst[column] = str
	}
}

func assignOptionalInt(dst map[string]any, src map[string]any, bodyKey, column string) {
	value, ok := src[bodyKey]
	if !ok {
		return
	}
	if num, ok := toInt(value); ok {
		dst[column] = num
	}
}
