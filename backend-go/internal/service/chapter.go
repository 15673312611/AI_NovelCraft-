package service

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	"novel-backend-go/internal/model"
	"novel-backend-go/internal/store"
)

type ChapterService struct {
	db      *gorm.DB
	schema  *store.SchemaInspector
	history *HistoryService
}

func NewChapterService(db *gorm.DB, schema *store.SchemaInspector, history *HistoryService) *ChapterService {
	return &ChapterService{db: db, schema: schema, history: history}
}

func (s *ChapterService) ListByNovel(novelID int64, summaryOnly bool) ([]model.ChapterDetail, error) {
	rows := make([]model.ChapterDetail, 0)
	contentColumn := "COALESCE(content, '') AS content"
	if summaryOnly {
		contentColumn = "'' AS content"
	}
	err := s.db.Raw(`
		SELECT
			id,
			novel_id,
			title,
			COALESCE(subtitle, '') AS subtitle,
			`+contentColumn+`,
			COALESCE(simple_content, '') AS simple_content,
			COALESCE(order_num, 0) AS order_num,
			COALESCE(status, 'DRAFT') AS status,
			COALESCE(word_count, 0) AS word_count,
			COALESCE(chapter_number, 0) AS chapter_number,
			COALESCE(summary, '') AS summary,
			COALESCE(notes, '') AS notes,
			COALESCE(is_public, 0) AS is_public,
			published_at,
			COALESCE(reading_time_minutes, 0) AS reading_time_minutes,
			COALESCE(previous_chapter_id, 0) AS previous_chapter_id,
			COALESCE(next_chapter_id, 0) AS next_chapter_id,
			created_at,
			updated_at
		FROM chapters
		WHERE novel_id = ?
		ORDER BY chapter_number ASC, order_num ASC, id ASC
	`, novelID).Scan(&rows).Error
	return rows, err
}

func (s *ChapterService) GetByID(id int64) (*model.ChapterDetail, error) {
	var chapter model.ChapterDetail
	err := s.db.Raw(`
		SELECT
			id,
			novel_id,
			title,
			COALESCE(subtitle, '') AS subtitle,
			COALESCE(content, '') AS content,
			COALESCE(simple_content, '') AS simple_content,
			COALESCE(order_num, 0) AS order_num,
			COALESCE(status, 'DRAFT') AS status,
			COALESCE(word_count, 0) AS word_count,
			COALESCE(chapter_number, 0) AS chapter_number,
			COALESCE(summary, '') AS summary,
			COALESCE(notes, '') AS notes,
			COALESCE(is_public, 0) AS is_public,
			published_at,
			COALESCE(reading_time_minutes, 0) AS reading_time_minutes,
			COALESCE(previous_chapter_id, 0) AS previous_chapter_id,
			COALESCE(next_chapter_id, 0) AS next_chapter_id,
			created_at,
			updated_at
		FROM chapters
		WHERE id = ?
	`, id).Scan(&chapter).Error
	if err != nil {
		return nil, err
	}
	if chapter.ID == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	return &chapter, nil
}

func (s *ChapterService) GetSummary(id int64) (map[string]any, error) {
	chapter, err := s.GetByID(id)
	if err != nil {
		return nil, err
	}
	summary := chapter.Summary
	if strings.TrimSpace(summary) == "" {
		summary = s.GetStoredChapterSummary(chapter.NovelID, chapter.ChapterNumber)
	}
	return map[string]any{
		"chapterId":  id,
		"hasSummary": strings.TrimSpace(summary) != "",
		"summary":    valueOrDefault(summary, ""),
	}, nil
}

func (s *ChapterService) Create(payload map[string]any) (*model.ChapterDetail, error) {
	var id int64
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var createErr error
		id, createErr = s.createChapter(tx, payload)
		return createErr
	})
	if err != nil {
		return nil, err
	}
	return s.GetByID(id)
}

// createChapter validates and inserts a chapter on the given executor. The
// executor may be an open transaction (ImportService batches inserts that
// way); CREATE and SELECT LAST_INSERT_ID must share one connection.
func (s *ChapterService) createChapter(db *gorm.DB, payload map[string]any) (int64, error) {
	novelID, ok := toInt64(payload["novelId"])
	if !ok || novelID <= 0 {
		return 0, errors.New("novelId不能为空")
	}
	title, _ := payload["title"].(string)
	title = strings.TrimSpace(title)
	if title == "" {
		return 0, errors.New("章节标题不能为空")
	}
	if !s.NovelExists(novelID) {
		return 0, errors.New("指定的小说不存在")
	}
	chapterNumber := pickInt(payload["chapterNumber"], 0)
	if chapterNumber > 0 && s.ChapterNumberExists(novelID, chapterNumber, 0) {
		return 0, fmt.Errorf("章节编号已存在: %d", chapterNumber)
	}
	content := asString(payload["content"])
	if s.schema.TableExists("chapter_memory_jobs") {
		if err := LockStoryNovel(db, novelID); err != nil {
			return 0, err
		}
		if expected := asString(payload["expectedMemoryRevision"]); expected != "" {
			revision, err := StoryMemoryRevision(db, novelID, chapterNumber)
			if err != nil {
				return 0, err
			}
			if revision != expected {
				return 0, fmt.Errorf("前文记忆在生成期间变化，已保留生成预览，请重新生成")
			}
		}
		if strings.TrimSpace(content) != "" {
			if err := InvalidateStoryMemory(db, novelID, chapterNumber); err != nil {
				return 0, err
			}
		}
	}
	wordCount := countTextUnits(content)
	record := map[string]any{
		"novel_id":             novelID,
		"title":                title,
		"subtitle":             asString(payload["subtitle"]),
		"content":              content,
		"simple_content":       asString(payload["simpleContent"]),
		"summary":              asString(payload["summary"]),
		"status":               valueOrDefault(asString(payload["status"]), "DRAFT"),
		"chapter_number":       chapterNumber,
		"order_num":            pickInt(payload["orderNum"], 0),
		"word_count":           wordCount,
		"reading_time_minutes": estimateReadingMinutes(wordCount),
		"created_at":           time.Now(),
		"updated_at":           time.Now(),
	}
	if value, ok := payload["isPublic"]; ok {
		record["is_public"] = value
	}
	if err := db.Table("chapters").Create(record).Error; err != nil {
		return 0, err
	}
	var id int64
	if err := db.Raw("SELECT LAST_INSERT_ID()").Scan(&id).Error; err != nil {
		return 0, err
	}
	return id, nil
}

func (s *ChapterService) Update(id int64, payload map[string]any) (*model.ChapterDetail, error) {
	existing, err := s.GetByID(id)
	if err != nil {
		return nil, err
	}

	updates := map[string]any{"updated_at": time.Now()}
	assignOptionalString(updates, payload, "title", "title")
	assignOptionalString(updates, payload, "subtitle", "subtitle")
	assignOptionalString(updates, payload, "content", "content")
	assignOptionalString(updates, payload, "simpleContent", "simple_content")
	assignOptionalString(updates, payload, "status", "status")
	assignOptionalString(updates, payload, "summary", "summary")
	assignOptionalString(updates, payload, "notes", "notes")
	assignOptionalInt(updates, payload, "orderNum", "order_num")
	if num, ok := toInt(payload["chapterNumber"]); ok {
		if num > 0 && num != existing.ChapterNumber && s.ChapterNumberExists(existing.NovelID, num, id) {
			return nil, fmt.Errorf("章节编号已存在: %d", num)
		}
		updates["chapter_number"] = num
	}

	contentRewrite := false
	if content, ok := payload["content"].(string); ok {
		wordCount := countTextUnits(content)
		updates["word_count"] = wordCount
		updates["reading_time_minutes"] = estimateReadingMinutes(wordCount)
		contentRewrite = existing.Content != content
	}
	if value, ok := payload["isPublic"]; ok {
		updates["is_public"] = value
	}
	if value, ok := payload["publishedAt"]; ok {
		updates["published_at"] = value
	}

	if err := s.db.Transaction(func(tx *gorm.DB) error {
		if s.schema.TableExists("chapter_memory_jobs") {
			if err := LockStoryNovel(tx, existing.NovelID); err != nil {
				return err
			}
			// Classify against the version actually being replaced, not a read
			// performed before another autosave acquired the novel lock.
			var persisted struct {
				Content       string
				ChapterNumber int
			}
			if err := tx.Table("chapters").Select("content, chapter_number").Where("id = ?", id).Take(&persisted).Error; err != nil {
				return err
			}
			existing.Content, existing.ChapterNumber = persisted.Content, persisted.ChapterNumber
			if expected, ok := payload["expectedContent"].(string); ok && expected != persisted.Content {
				return fmt.Errorf("正文在润色期间已变化，请重新载入后应用结果")
			}
			if content, ok := payload["content"].(string); ok {
				contentRewrite = content != persisted.Content
			}
			if expected := asString(payload["expectedMemoryRevision"]); expected != "" {
				revision, err := StoryMemoryRevision(tx, existing.NovelID, existing.ChapterNumber)
				if err != nil {
					return err
				}
				if revision != expected {
					return fmt.Errorf("前文记忆在生成期间变化，已保留生成预览，请重新生成")
				}
			}
			if expected := asString(payload["expectedContentHash"]); expected != "" {
				var current struct{ Content string }
				if err := tx.Table("chapters").Select("content").Where("id = ?", id).Take(&current).Error; err != nil {
					return err
				}
				if ContentHash(current.Content) != expected {
					return fmt.Errorf("目标正文在生成期间已修改，不能覆盖，请重新生成")
				}
			}
		}
		if err := tx.Table("chapters").Where("id = ?", id).Updates(updates).Error; err != nil {
			return err
		}
		from := existing.ChapterNumber
		if number, ok := toInt(updates["chapter_number"]); ok && number != existing.ChapterNumber {
			contentRewrite = true
			if number < from {
				from = number
			}
		}
		if contentRewrite && s.schema.TableExists("chapter_memory_jobs") {
			if number, moved := toInt(updates["chapter_number"]); (!moved || number == existing.ChapterNumber) && asString(payload["expectedMemoryRevision"]) == "" {
				if content, ok := payload["content"].(string); ok {
					// Manual saves record the new prose version without rebuilding
					// valid ledgers. Generated replacements carry a memory revision
					// and still invalidate memory through the normal path below.
					reused, err := reuseEditorialStoryMemory(tx, existing.NovelID, existing.ChapterNumber, existing.Content, content)
					if err != nil {
						return err
					}
					if reused {
						if s.schema.TableExists("novel_inspiration_pools") {
							return reuseEditorialInspirations(tx, existing.NovelID, existing.ChapterNumber, existing.Content, content)
						}
						return nil
					}
				}
			}
			if err := InvalidateStoryMemory(tx, existing.NovelID, from); err != nil {
				return err
			}
			if err := s.deleteChapterSummary(tx, existing.NovelID, existing.ChapterNumber); err != nil {
				return err
			}
			return tx.Table("chapters").Where("novel_id = ? AND chapter_number = ?", existing.NovelID, existing.ChapterNumber).Update("summary", "").Error
		}
		if contentRewrite {
			return s.cleanupChapterDerivedData(tx, existing.NovelID, from)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	updated, err := s.GetByID(id)
	if err == nil {
		s.history.RecordChapterVersion(*updated, existing.Content, updated.Content, "MANUAL_SAVE")
	}
	return updated, err
}

func (s *ChapterService) Delete(id int64) error {
	existing, err := s.GetByID(id)
	if err != nil {
		return err
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		if s.schema.TableExists("chapter_memory_jobs") {
			if err := LockStoryNovel(tx, existing.NovelID); err != nil {
				return err
			}
			if err := InvalidateStoryMemory(tx, existing.NovelID, existing.ChapterNumber); err != nil {
				return err
			}
		}
		if err := s.cleanupChapterDerivedData(tx, existing.NovelID, existing.ChapterNumber); err != nil {
			return err
		}
		result := tx.Table("chapters").Where("id = ?", id).Delete(nil)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return nil
	})
}

func (s *ChapterService) Publish(id int64) (*model.ChapterDetail, error) {
	if err := s.db.Table("chapters").Where("id = ?", id).Updates(map[string]any{
		"status":       "PUBLISHED",
		"is_public":    true,
		"published_at": time.Now(),
		"updated_at":   time.Now(),
	}).Error; err != nil {
		return nil, err
	}
	return s.GetByID(id)
}

func (s *ChapterService) NovelExists(novelID int64) bool {
	var count int64
	_ = s.db.Raw(`SELECT COUNT(*) FROM novels WHERE id = ?`, novelID).Scan(&count).Error
	return count > 0
}

func (s *ChapterService) ChapterNumberExists(novelID int64, chapterNumber int, excludeID int64) bool {
	var count int64
	query := s.db.Table("chapters").Where("novel_id = ? AND chapter_number = ?", novelID, chapterNumber)
	if excludeID > 0 {
		query = query.Where("id <> ?", excludeID)
	}
	_ = query.Count(&count).Error
	return count > 0
}

func (s *ChapterService) OwnsChapter(chapterID, userID int64) (bool, error) {
	var count int64
	ownerWhere, ownerArgs := s.novelOwnerWhere("n.", userID)
	err := s.db.Raw(`
		SELECT COUNT(*)
		FROM chapters c
		JOIN novels n ON n.id = c.novel_id
		WHERE c.id = ? AND `+ownerWhere, append([]any{chapterID}, ownerArgs...)...).Scan(&count).Error
	return count > 0, err
}

func (s *ChapterService) novelOwnerExpr(prefix string) string {
	hasCreatedBy := s.schema.ColumnExists("novels", "created_by")
	hasAuthorID := s.schema.ColumnExists("novels", "author_id")
	switch {
	case hasCreatedBy && hasAuthorID:
		return "COALESCE(" + prefix + "created_by, " + prefix + "author_id)"
	case hasAuthorID:
		return prefix + "author_id"
	case hasCreatedBy:
		return prefix + "created_by"
	default:
		return "0"
	}
}

func (s *ChapterService) novelOwnerWhere(prefix string, userID int64) (string, []any) {
	hasCreatedBy := s.schema.ColumnExists("novels", "created_by")
	hasAuthorID := s.schema.ColumnExists("novels", "author_id")
	switch {
	case hasCreatedBy && hasAuthorID:
		return "(" + prefix + "created_by = ? OR " + prefix + "author_id = ?)", []any{userID, userID}
	case hasAuthorID:
		return prefix + "author_id = ?", []any{userID}
	case hasCreatedBy:
		return prefix + "created_by = ?", []any{userID}
	default:
		return "0 = 1", nil
	}
}

func (s *ChapterService) GetStoredChapterSummary(novelID int64, chapterNumber int) string {
	if novelID <= 0 || chapterNumber <= 0 || !s.schema.TableExists("chapter_summaries") {
		return ""
	}
	var summary string
	_ = s.db.Raw(`
		SELECT COALESCE(summary, '')
		FROM chapter_summaries
		WHERE novel_id = ? AND chapter_number = ?
		LIMIT 1
	`, novelID, chapterNumber).Scan(&summary).Error
	return summary
}

func (s *ChapterService) SaveChapterSummary(novelID int64, chapterNumber int, summary string) {
	if novelID <= 0 || chapterNumber <= 0 || strings.TrimSpace(summary) == "" || !s.schema.TableExists("chapter_summaries") {
		return
	}
	now := time.Now()
	record := map[string]any{
		"novel_id":       novelID,
		"chapter_number": chapterNumber,
		"summary":        summary,
		"created_at":     now,
		"updated_at":     now,
	}
	var id int64
	_ = s.db.Raw(`SELECT id FROM chapter_summaries WHERE novel_id = ? AND chapter_number = ? LIMIT 1`, novelID, chapterNumber).Scan(&id).Error
	if id > 0 {
		_ = s.db.Table("chapter_summaries").Where("id = ?", id).Updates(map[string]any{"summary": summary, "updated_at": now}).Error
		return
	}
	_ = s.db.Table("chapter_summaries").Create(record).Error
}

func (s *ChapterService) DeleteChapterSummary(novelID int64, chapterNumber int) {
	_ = s.deleteChapterSummary(s.db, novelID, chapterNumber)
}

func (s *ChapterService) deleteChapterSummary(db *gorm.DB, novelID int64, chapterNumber int) error {
	if novelID <= 0 || chapterNumber <= 0 || !s.schema.TableExists("chapter_summaries") {
		return nil
	}
	return db.Exec(`DELETE FROM chapter_summaries WHERE novel_id = ? AND chapter_number = ?`, novelID, chapterNumber).Error
}

func (s *ChapterService) CleanupChapterDerivedData(novelID int64, chapterNumber int) {
	_ = s.cleanupChapterDerivedData(s.db, novelID, chapterNumber)
}

func (s *ChapterService) cleanupChapterDerivedData(db *gorm.DB, novelID int64, chapterNumber int) error {
	if err := s.deleteChapterSummary(db, novelID, chapterNumber); err != nil {
		return err
	}
	if novelID <= 0 || chapterNumber <= 0 {
		return nil
	}
	deleteByChapter := []string{
		"graph_event",
		"graph_foreshadowing",
		"graph_narrative_beat",
		"graph_perspective_usage",
	}
	for _, table := range deleteByChapter {
		if s.schema.TableExists(table) && s.schema.ColumnExists(table, "chapter_number") {
			if err := db.Exec("DELETE FROM "+table+" WHERE novel_id = ? AND chapter_number = ?", novelID, chapterNumber).Error; err != nil {
				return err
			}
		}
	}
	if s.schema.TableExists("chapter_narrative_states") {
		if err := db.Exec("DELETE FROM chapter_narrative_states WHERE novel_id = ? AND chapter_number >= ?", novelID, chapterNumber).Error; err != nil {
			return err
		}
	}
	return nil
}

func isContentRewrite(oldContent, newContent string) bool {
	oldContent = strings.TrimSpace(oldContent)
	newContent = strings.TrimSpace(newContent)
	if oldContent == "" || oldContent == newContent {
		return false
	}
	oldRunes := []rune(oldContent)
	newRunes := []rune(newContent)
	maxLen := len(oldRunes)
	if len(newRunes) > maxLen {
		maxLen = len(newRunes)
	}
	if maxLen == 0 {
		return false
	}
	sampleLen := len(oldRunes)
	if len(newRunes) < sampleLen {
		sampleLen = len(newRunes)
	}
	if sampleLen > 1000 {
		sampleLen = 1000
	}
	matches := 0
	for i := 0; i < sampleLen; i++ {
		if oldRunes[i] == newRunes[i] {
			matches++
		}
	}
	lengthSimilarity := 1.0 - float64(absInt(len(oldRunes)-len(newRunes)))/float64(maxLen)
	contentSimilarity := 0.0
	if sampleLen > 0 {
		contentSimilarity = float64(matches) / float64(sampleLen)
	}
	return (lengthSimilarity+contentSimilarity)/2.0 < 0.5
}

func pickInt(value any, fallback int) int {
	if num, ok := toInt(value); ok {
		return num
	}
	return fallback
}

func absInt(value int) int {
	if value < 0 {
		return -value
	}
	return value
}
