package service

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const writingSearchLimit = 200

var (
	ErrWritingSearchChanged = errors.New("搜索范围内的内容已变化，请重新搜索后替换")
	ErrWritingSearchInput   = errors.New("查找内容须为1到200字，替换内容最多1000字，且不能与查找内容相同")
)

type WritingSearchItem struct {
	ID            int64      `json:"id"`
	NovelID       int64      `json:"novelId"`
	FolderID      int64      `json:"folderId"`
	DocumentType  string     `json:"documentType"`
	ChapterNumber int        `json:"chapterNumber,omitempty"`
	Title         string     `json:"title"`
	Content       string     `json:"content"`
	WordCount     int        `json:"wordCount"`
	Matches       int        `json:"matches"`
	TitleMatches  int        `json:"titleMatches"`
	UpdatedAt     *time.Time `json:"updatedAt"`
}

type WritingSearchResult struct {
	Items         []WritingSearchItem `json:"items"`
	TotalItems    int                 `json:"totalItems"`
	TotalMatches  int                 `json:"totalMatches"`
	ChapterCount  int                 `json:"chapterCount"`
	DocumentCount int                 `json:"documentCount"`
	Revision      string              `json:"revision"`
}

type writingSearchRow struct {
	ID             int64
	NovelID        int64
	FolderID       int64
	ChapterNumber  int
	Title, Content string
	UpdatedAt      *time.Time
	kind, table    string
}

// Exact, case-sensitive literal matching is shared by search and replacement;
// SQL wildcard characters and regex syntax never change its meaning.
func (s *DocumentService) writingSearchRows(db *gorm.DB, novelID int64, keyword string, lock bool) ([]writingSearchRow, error) {
	rows := []writingSearchRow{}
	for _, source := range []struct{ table, kind string }{{"chapters", "chapter"}, {s.tableName(), "custom"}} {
		if source.table == "" || !s.schema.TableExists(source.table) {
			continue
		}
		columns := "id, novel_id, COALESCE(title, '') AS title, COALESCE(content, '') AS content"
		for _, field := range []string{"folder_id", "chapter_number", "updated_at"} {
			if s.schema.ColumnExists(source.table, field) {
				columns += ", " + field
			}
		}
		query := db.Table(source.table).Select(columns).Where("novel_id = ? AND (LOCATE(CAST(? AS BINARY), CAST(COALESCE(title, '') AS BINARY)) > 0 OR LOCATE(CAST(? AS BINARY), CAST(COALESCE(content, '') AS BINARY)) > 0)", novelID, keyword, keyword)
		if source.kind == "chapter" {
			query = query.Order("chapter_number ASC")
		}
		query = query.Order("id ASC")
		if lock {
			query = query.Clauses(clause.Locking{Strength: "UPDATE"})
		}
		var found []writingSearchRow
		if err := query.Find(&found).Error; err != nil {
			return nil, err
		}
		for i := range found {
			found[i].kind, found[i].table = source.kind, source.table
		}
		rows = append(rows, found...)
	}
	return rows, nil
}

func writingSearchSummary(rows []writingSearchRow, keyword string) WritingSearchResult {
	result := WritingSearchResult{Items: []WritingSearchItem{}}
	hash := sha256.New()
	encoder := json.NewEncoder(hash)
	_ = encoder.Encode(keyword)
	for _, row := range rows {
		// Include full titles and bodies, not only match counts or timestamps.
		_ = encoder.Encode([]any{row.kind, row.ID, row.Title, row.Content})
		titleMatches, bodyMatches := strings.Count(row.Title, keyword), strings.Count(row.Content, keyword)
		result.TotalItems++
		result.TotalMatches += titleMatches + bodyMatches
		if row.kind == "chapter" {
			result.ChapterCount++
		} else {
			result.DocumentCount++
		}
		if len(result.Items) < writingSearchLimit {
			result.Items = append(result.Items, WritingSearchItem{ID: row.ID, NovelID: row.NovelID, FolderID: row.FolderID, DocumentType: row.kind, ChapterNumber: row.ChapterNumber, Title: row.Title, Content: writingSearchSnippet(row.Content, keyword), WordCount: countTextUnits(row.Content), Matches: titleMatches + bodyMatches, TitleMatches: titleMatches, UpdatedAt: row.UpdatedAt})
		}
	}
	result.Revision = hex.EncodeToString(hash.Sum(nil))
	return result
}

func writingSearchSnippet(content, keyword string) string {
	index := strings.Index(content, keyword)
	if index < 0 {
		return ""
	}
	start := index
	for n := 0; start > 0 && n < 35; n++ {
		_, size := utf8.DecodeLastRuneInString(content[:start])
		start -= size
	}
	text := []rune(content[start:])
	limit := max(130, utf8.RuneCountInString(keyword)+70)
	snippet := string(text[:min(len(text), limit)])
	if start > 0 {
		snippet = "…" + snippet
	}
	if len(text) > limit {
		snippet += "…"
	}
	return snippet
}

func (s *DocumentService) SearchWriting(novelID int64, keyword string) (WritingSearchResult, error) {
	if strings.TrimSpace(keyword) == "" || utf8.RuneCountInString(keyword) > 200 {
		return WritingSearchResult{}, ErrWritingSearchInput
	}
	rows, err := s.writingSearchRows(s.db, novelID, keyword, false)
	if err != nil {
		return WritingSearchResult{}, err
	}
	return writingSearchSummary(rows, keyword), nil
}

// ReplaceWriting atomically changes every match in this novel, including rows
// beyond the preview limit. A stale preview never overwrites newer edits.
func (s *DocumentService) ReplaceWriting(novelID int64, keyword, replacement, revision string) (WritingSearchResult, error) {
	result := WritingSearchResult{}
	if strings.TrimSpace(keyword) == "" || utf8.RuneCountInString(keyword) > 200 || utf8.RuneCountInString(replacement) > 1000 || keyword == replacement || revision == "" {
		return result, ErrWritingSearchInput
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := LockStoryNovel(tx, novelID); err != nil {
			return err
		}
		rows, err := s.writingSearchRows(tx, novelID, keyword, true)
		if err != nil {
			return err
		}
		result = writingSearchSummary(rows, keyword)
		if revision != result.Revision {
			return ErrWritingSearchChanged
		}
		earliest := 0
		for _, row := range rows {
			title, content := strings.ReplaceAll(row.Title, keyword, replacement), strings.ReplaceAll(row.Content, keyword, replacement)
			if strings.TrimSpace(title) == "" {
				return fmt.Errorf("%w：替换后《%s》的标题为空", ErrWritingSearchInput, row.Title)
			}
			updates := map[string]any{"title": title, "content": content}
			if s.schema.ColumnExists(row.table, "updated_at") {
				updates["updated_at"] = time.Now()
			}
			if s.schema.ColumnExists(row.table, "word_count") {
				updates["word_count"] = countTextUnits(content)
			}
			if row.kind == "chapter" && content != row.Content {
				if earliest == 0 || row.ChapterNumber < earliest {
					earliest = row.ChapterNumber
				}
				if s.schema.ColumnExists("chapters", "reading_time_minutes") {
					updates["reading_time_minutes"] = estimateReadingMinutes(countTextUnits(content))
				}
				if s.schema.ColumnExists("chapters", "summary") {
					updates["summary"] = ""
				}
				if s.schema.ColumnExists("chapters", "simple_content") {
					updates["simple_content"] = content
				}
			}
			if content != row.Content {
				if err := s.recordReplacementHistory(tx, row, row.Content); err != nil {
					return err
				}
			}
			if err := tx.Table(row.table).Where("novel_id = ? AND id = ?", novelID, row.ID).Updates(updates).Error; err != nil {
				return err
			}
			if content != row.Content {
				if err := s.recordReplacementHistory(tx, row, content); err != nil {
					return err
				}
			}
		}
		if earliest > 0 {
			if s.schema.TableExists("chapter_memory_jobs") {
				if err := InvalidateStoryMemory(tx, novelID, earliest); err != nil {
					return err
				}
			}
			chapterService := NewChapterService(tx, s.schema, NewHistoryService(tx, s.schema))
			for _, row := range rows {
				if row.kind == "chapter" && strings.Contains(row.Content, keyword) {
					if err := chapterService.cleanupChapterDerivedData(tx, novelID, row.ChapterNumber); err != nil {
						return err
					}
				}
			}
		}
		// Response is a receipt; do not return stale snippets or a reusable revision.
		result.Items, result.Revision = []WritingSearchItem{}, ""
		return nil
	})
	return result, err
}

// Explicit before/after snapshots bypass autosave's minimum-change threshold:
// even replacing one character needs a body rollback point. Any write error
// rolls the entire replacement back, including its history.
func (s *DocumentService) recordReplacementHistory(tx *gorm.DB, row writingSearchRow, content string) error {
	if !s.schema.TableExists("writing_version_history") {
		return errors.New("历史版本存储不可用，未执行替换，请联系管理员检查数据库")
	}
	payload := map[string]any{"novel_id": row.NovelID, "source_type": "MANUAL_SAVE", "content": content, "word_count": countTextUnits(content), "diff_ratio": 100, "created_at": time.Now()}
	if row.kind == "chapter" {
		payload["chapter_id"] = row.ID
	} else {
		payload["document_id"] = row.ID
	}
	return tx.Table("writing_version_history").Create(payload).Error
}
