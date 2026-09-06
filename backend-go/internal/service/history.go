package service

import (
	"strings"
	"time"
	"unicode"

	"gorm.io/gorm"

	"novel-backend-go/internal/model"
	"novel-backend-go/internal/store"
)

type HistoryService struct {
	db     *gorm.DB
	schema *store.SchemaInspector
}

const (
	historyRecentKeep             = 10
	historyMajorKeep              = 20
	historyMajorChangePercent     = 15.0
	historyManualMinChangePercent = 1.0
	historyAutoMinChangePercent   = 3.0
	historyMinChangedUnits        = 20
)

func NewHistoryService(db *gorm.DB, schema *store.SchemaInspector) *HistoryService {
	return &HistoryService{db: db, schema: schema}
}

func (s *HistoryService) ListByChapter(chapterID int64, limit int) ([]model.WritingVersionHistory, error) {
	if !s.schema.TableExists("writing_version_history") {
		return []model.WritingVersionHistory{}, nil
	}
	if limit <= 0 {
		limit = 50
	}
	result := make([]model.WritingVersionHistory, 0, limit)
	err := s.db.Raw(`
		SELECT id, novel_id, chapter_id, document_id, source_type, content, COALESCE(word_count, 0) AS word_count, diff_ratio, created_at
		FROM writing_version_history
		WHERE chapter_id = ?
		ORDER BY created_at DESC, id DESC
		LIMIT ?
	`, chapterID, limit).Scan(&result).Error
	return result, err
}

func (s *HistoryService) ListByDocument(documentID int64, limit int) ([]model.WritingVersionHistory, error) {
	if !s.schema.TableExists("writing_version_history") {
		return []model.WritingVersionHistory{}, nil
	}
	if limit <= 0 {
		limit = 50
	}
	result := make([]model.WritingVersionHistory, 0, limit)
	err := s.db.Raw(`
		SELECT id, novel_id, chapter_id, document_id, source_type, content, COALESCE(word_count, 0) AS word_count, diff_ratio, created_at
		FROM writing_version_history
		WHERE document_id = ?
		ORDER BY created_at DESC, id DESC
		LIMIT ?
	`, documentID, limit).Scan(&result).Error
	return result, err
}

func (s *HistoryService) RecordChapterVersion(chapter model.ChapterDetail, previousContent, newContent, sourceType string) {
	if !s.schema.TableExists("writing_version_history") || strings.TrimSpace(newContent) == "" {
		return
	}
	diffRatio, changedUnits, shouldRecord := shouldRecordVersion(previousContent, newContent, sourceType)
	if !shouldRecord {
		return
	}
	chapterID := chapter.ID
	novelID := chapter.NovelID
	wordCount := countTextUnits(newContent)
	payload := map[string]any{
		"novel_id":    novelID,
		"chapter_id":  chapterID,
		"source_type": sourceType,
		"content":     newContent,
		"word_count":  wordCount,
		"diff_ratio":  diffRatio,
		"created_at":  time.Now(),
	}
	if err := s.db.Table("writing_version_history").Create(payload).Error; err == nil && changedUnits > 0 {
		s.pruneOwnerHistory("chapter_id", chapterID)
	}
}

func (s *HistoryService) RecordDocumentVersion(document model.NovelDocument, previousContent, newContent, sourceType string) {
	if !s.schema.TableExists("writing_version_history") || strings.TrimSpace(newContent) == "" {
		return
	}
	diffRatio, changedUnits, shouldRecord := shouldRecordVersion(previousContent, newContent, sourceType)
	if !shouldRecord {
		return
	}
	documentID := document.ID
	novelID := document.NovelID
	wordCount := countTextUnits(newContent)
	payload := map[string]any{
		"novel_id":    novelID,
		"document_id": documentID,
		"source_type": sourceType,
		"content":     newContent,
		"word_count":  wordCount,
		"diff_ratio":  diffRatio,
		"created_at":  time.Now(),
	}
	if err := s.db.Table("writing_version_history").Create(payload).Error; err == nil && changedUnits > 0 {
		s.pruneOwnerHistory("document_id", documentID)
	}
}

func shouldRecordVersion(oldContent, newContent, sourceType string) (float64, int, bool) {
	diffRatio, changedUnits := computeContentDiffRatio(oldContent, newContent)
	if changedUnits == 0 {
		return diffRatio, changedUnits, false
	}
	if strings.TrimSpace(oldContent) == "" {
		return diffRatio, changedUnits, true
	}
	if sourceType == "AI_REPLACE" {
		return diffRatio, changedUnits, true
	}

	minChangePercent := historyManualMinChangePercent
	if sourceType == "AUTO_SAVE" {
		minChangePercent = historyAutoMinChangePercent
	}
	if changedUnits < historyMinChangedUnits && diffRatio < historyMajorChangePercent {
		return diffRatio, changedUnits, false
	}
	return diffRatio, changedUnits, diffRatio >= minChangePercent
}

func computeContentDiffRatio(oldContent, newContent string) (float64, int) {
	oldRunes := []rune(normalizeHistoryContent(oldContent))
	newRunes := []rune(normalizeHistoryContent(newContent))
	if string(oldRunes) == string(newRunes) {
		return 0, 0
	}
	maxLen := len(oldRunes)
	if len(newRunes) > maxLen {
		maxLen = len(newRunes)
	}
	if maxLen == 0 {
		return 0, 0
	}

	minLen := len(oldRunes)
	if len(newRunes) < minLen {
		minLen = len(newRunes)
	}
	matches := 0
	for i := 0; i < minLen; i++ {
		if oldRunes[i] == newRunes[i] {
			matches++
		}
	}
	changedUnits := maxLen - matches
	return float64(changedUnits) / float64(maxLen) * 100, changedUnits
}

func normalizeHistoryContent(content string) string {
	var builder strings.Builder
	builder.Grow(len(content))
	lastSpace := false
	for _, r := range strings.TrimSpace(content) {
		if unicode.IsSpace(r) {
			if !lastSpace {
				builder.WriteByte(' ')
				lastSpace = true
			}
			continue
		}
		builder.WriteRune(r)
		lastSpace = false
	}
	return builder.String()
}

type versionHistoryPruneRow struct {
	ID        int64
	DiffRatio float64
}

func (s *HistoryService) pruneOwnerHistory(ownerColumn string, ownerID int64) {
	if ownerID <= 0 {
		return
	}
	if ownerColumn != "chapter_id" && ownerColumn != "document_id" {
		return
	}

	rows := make([]versionHistoryPruneRow, 0, historyRecentKeep+historyMajorKeep+8)
	if err := s.db.Raw(`
		SELECT id, COALESCE(diff_ratio, 0) AS diff_ratio
		FROM writing_version_history
		WHERE `+ownerColumn+` = ?
		ORDER BY created_at DESC, id DESC
	`, ownerID).Scan(&rows).Error; err != nil || len(rows) <= historyRecentKeep {
		return
	}

	// Keep the latest rollback points and a bounded set of older large edits.
	// This prevents autosave noise from pushing meaningful rewrites out of history.
	deleteIDs := make([]int64, 0, len(rows)-historyRecentKeep)
	majorKept := 0
	for i, row := range rows {
		if i < historyRecentKeep {
			continue
		}
		if row.DiffRatio >= historyMajorChangePercent && majorKept < historyMajorKeep {
			majorKept++
			continue
		}
		deleteIDs = append(deleteIDs, row.ID)
	}
	s.deleteHistoryIDs(deleteIDs)
}

func (s *HistoryService) deleteHistoryIDs(ids []int64) {
	const chunkSize = 500
	for start := 0; start < len(ids); start += chunkSize {
		end := start + chunkSize
		if end > len(ids) {
			end = len(ids)
		}
		_ = s.db.Exec("DELETE FROM writing_version_history WHERE id IN ?", ids[start:end]).Error
	}
}
