package service

import (
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// The import boundary is independent of subsequently generated chapters.
type NovelImportedMemory struct {
	NovelID        int64 `gorm:"primaryKey"`
	StartChapter   int
	ThroughChapter int
	UpdatedAt      time.Time
}

type ImportedMemoryStatus struct {
	StartChapter   int `json:"startChapter"`
	ThroughChapter int `json:"throughChapter"`
	PendingCount   int `json:"pendingCount"`
	PendingChars   int `json:"pendingChars"`
}

type ImportedMemoryChapter struct {
	ID            int64
	ChapterNumber int
	Title         string
	Content       string
}

type ImportedMemoryTicket struct {
	NovelID        int64
	Chapters       []ImportedMemoryChapter
	Attempt        int
	PrefixRevision string
}

// Call in the transaction that imports prose, so a cancelled finalization can
// still resume via the writing page without treating normal writing as import.
func RegisterImportedMemory(tx *gorm.DB, novelID int64, through int) error {
	return RegisterImportedMemoryRange(tx, novelID, 1, through)
}

// RegisterImportedMemoryRange records the exact prose interval imported by a
// request. A range is needed when an existing novel receives appended prose:
// chapters written before the import must remain ordinary ledger chapters.
func RegisterImportedMemoryRange(tx *gorm.DB, novelID int64, start, through int) error {
	if start <= 0 {
		start = 1
	}
	if through < start {
		return fmt.Errorf("导入章节范围无效：%d-%d", start, through)
	}
	return tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "novel_id"}}, DoUpdates: clause.Assignments(map[string]any{
		"start_chapter":   gorm.Expr("LEAST(COALESCE(NULLIF(start_chapter, 0), 1), ?)", start),
		"through_chapter": gorm.Expr("GREATEST(through_chapter, ?)", through), "updated_at": time.Now(),
	})}).Create(&NovelImportedMemory{NovelID: novelID, StartChapter: start, ThroughChapter: through, UpdatedAt: time.Now()}).Error
}

func (s *Services) ImportedMemoryStart(novelID int64) (int, error) {
	if s.Schema.TableExists("novel_imported_memories") {
		var row NovelImportedMemory
		result := s.DB.Where("novel_id = ?", novelID).Limit(1).Find(&row)
		if result.Error != nil {
			return 0, result.Error
		}
		if result.RowsAffected > 0 {
			if row.StartChapter <= 0 {
				return 1, nil
			}
			return row.StartChapter, nil
		}
	}
	return 1, nil
}

func (s *Services) ImportedMemoryThrough(novelID int64) (int, error) {
	if s.Schema.TableExists("novel_imported_memories") {
		var rows []NovelImportedMemory
		if err := s.DB.Where("novel_id = ?", novelID).Limit(1).Find(&rows).Error; err != nil {
			return 0, err
		}
		if len(rows) > 0 {
			return rows[0].ThroughChapter, nil
		}
	}
	// Older imports have an explicit imported-outline record. Its creation time
	// excludes later writing; never infer an import merely from a large backlog.
	if !s.Schema.TableExists("novel_outlines") || !s.Schema.ColumnExists("novel_outlines", "title") || !s.Schema.ColumnExists("novel_outlines", "created_at") || !s.Schema.ColumnExists("chapters", "created_at") {
		return 0, nil
	}
	var through int
	err := s.DB.Raw(`SELECT COALESCE(MAX(c.chapter_number),0) FROM chapters c
		WHERE c.novel_id = ? AND TRIM(COALESCE(c.content,'')) <> ''
		AND c.created_at <= (SELECT MIN(o.created_at) FROM novel_outlines o WHERE o.novel_id = ? AND o.title LIKE '%导入拆书大纲%')`, novelID, novelID).Scan(&through).Error
	return through, err
}

func importedBatchRows(db *gorm.DB, novelID int64, start, end int) ([]ImportedMemoryChapter, error) {
	var rows []ImportedMemoryChapter
	err := db.Table("chapters").Select("id, chapter_number, COALESCE(title,'') AS title, content").Where("novel_id = ? AND chapter_number >= ? AND chapter_number <= ? AND TRIM(COALESCE(content,'')) <> ''", novelID, start, end).Order("chapter_number ASC, id ASC").Scan(&rows).Error
	return rows, err
}

func (s *Services) ImportedMemoryBatch(novelID int64, status StoryMemoryStatus, charBudget int) ([]ImportedMemoryChapter, error) {
	if status.ImportPreparation == nil || status.ImportPreparation.PendingCount == 0 || status.PendingFrom <= 0 {
		return nil, nil
	}
	start := status.PendingFrom
	if start < status.ImportPreparation.StartChapter {
		start = status.ImportPreparation.StartChapter
	}
	rows, err := importedBatchRows(s.DB, novelID, start, status.ImportPreparation.ThroughChapter)
	if err != nil {
		return nil, err
	}
	return PlanImportedMemoryBatch(rows, charBudget), nil
}

// Whole chapters, with no sampling or truncation. A single very long chapter
// stays intact and can report a model limit instead of silently losing prose.
func PlanImportedMemoryBatch(rows []ImportedMemoryChapter, charBudget int) []ImportedMemoryChapter {
	if charBudget <= 0 {
		charBudget = 100000
	}
	chars, count := 0, 0
	for _, row := range rows {
		size := len([]rune(row.Content)) + len([]rune(row.Title)) + 40
		if count > 0 && chars+size > charBudget {
			break
		}
		chars += size
		count++
	}
	return rows[:count]
}

func sameImportedProse(expected, actual []ImportedMemoryChapter) bool {
	if len(expected) != len(actual) {
		return false
	}
	for i := range expected {
		if expected[i].ID != actual[i].ID || expected[i].ChapterNumber != actual[i].ChapterNumber || ContentHash(expected[i].Content) != ContentHash(actual[i].Content) {
			return false
		}
	}
	return true
}

func (s *Services) ClaimImportedMemory(novelID int64, chapters []ImportedMemoryChapter) (*ImportedMemoryTicket, error) {
	if len(chapters) == 0 {
		return nil, fmt.Errorf("没有待整理的导入正文")
	}
	ticket := &ImportedMemoryTicket{NovelID: novelID, Chapters: chapters}
	start, end := chapters[0].ChapterNumber, chapters[len(chapters)-1].ChapterNumber
	reused := false
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		if err := LockStoryNovel(tx, novelID); err != nil {
			return err
		}
		current, err := importedBatchRows(tx, novelID, start, end)
		if err != nil {
			return err
		}
		if !sameImportedProse(chapters, current) {
			return fmt.Errorf("导入正文已变化，请重新整理续写资料")
		}
		reader := *s
		reader.DB = tx
		prefix, err := reader.StoryMemoryStatus(novelID, start)
		if err != nil {
			return err
		}
		if prefix.PendingCount > 0 {
			return fmt.Errorf("前置账本已变化，请重新检查")
		}
		ticket.PrefixRevision = prefix.Revision
		status, err := reader.StoryMemoryStatus(novelID, end+1)
		if err != nil {
			return err
		}
		if status.PendingCount == 0 {
			reused = true
			return nil
		}
		if status.PendingFrom > start {
			// Another request completed part of this stale plan. Let the caller
			// reload the remaining suffix instead of discarding paid work.
			reused = true
			return nil
		}
		var running int64
		if err := tx.Model(&ChapterMemoryJob{}).Where("novel_id = ? AND state = 'running' AND updated_at > ?", novelID, time.Now().Add(-15*time.Minute)).Count(&running).Error; err != nil {
			return err
		}
		if running > 0 {
			return fmt.Errorf("续写资料正在整理，请等待完成")
		}
		var last ChapterMemoryJob
		if err := tx.Where("novel_id = ? AND chapter_number = ?", novelID, end).Limit(1).Find(&last).Error; err != nil {
			return err
		}
		ticket.Attempt = last.AttemptCount + 1
		if err := InvalidateStoryMemory(tx, novelID, start); err != nil {
			return err
		}
		for _, chapter := range chapters {
			hash := ContentHash(chapter.Content)
			job := ChapterMemoryJob{NovelID: novelID, ChapterNumber: chapter.ChapterNumber, SourceHash: hash, AcceptedHash: hash, State: "running", AttemptCount: ticket.Attempt, UpdatedAt: time.Now()}
			if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "novel_id"}, {Name: "chapter_number"}}, DoUpdates: clause.Assignments(map[string]any{
				"source_hash": hash, "accepted_hash": hash, "state": "running", "attempt_count": ticket.Attempt, "legacy_through": 0, "last_error": "", "updated_at": job.UpdatedAt,
			})}).Create(&job).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if reused {
		return nil, err
	}
	return ticket, err
}

func (s *Services) FailImportedMemory(ticket *ImportedMemoryTicket, cause error) error {
	for _, chapter := range ticket.Chapters {
		if err := s.FailStoryMemory(ticket.NovelID, chapter.ChapterNumber, ContentHash(chapter.Content), ticket.Attempt, "", cause); err != nil {
			return err
		}
	}
	return nil
}

// Every covered chapter is certified against saved prose, but only the batch
// endpoint has a ledger. Existing prefix checkpoints remain untouched.
func (s *Services) CommitImportedMemory(ticket *ImportedMemoryTicket, stateJSON, archiveJSON string, summaries map[int]string) error {
	if ticket == nil || len(ticket.Chapters) == 0 {
		return fmt.Errorf("没有待提交的导入资料")
	}
	chapters := ticket.Chapters
	start, end := chapters[0].ChapterNumber, chapters[len(chapters)-1].ChapterNumber
	return s.DB.Transaction(func(tx *gorm.DB) error {
		if err := LockStoryNovel(tx, ticket.NovelID); err != nil {
			return err
		}
		current, err := importedBatchRows(tx, ticket.NovelID, start, end)
		if err != nil {
			return err
		}
		if !sameImportedProse(chapters, current) {
			return fmt.Errorf("整理期间正文已变化，本次结果未覆盖现有账本，请重新整理")
		}
		revision, err := StoryMemoryRevision(tx, ticket.NovelID, start)
		if err != nil || revision != ticket.PrefixRevision {
			return fmt.Errorf("前置账本已变化，本次整理结果已失效")
		}
		for _, chapter := range chapters {
			var job ChapterMemoryJob
			if err := tx.Where("novel_id = ? AND chapter_number = ?", ticket.NovelID, chapter.ChapterNumber).Take(&job).Error; err != nil {
				return err
			}
			if job.State != "running" || job.AttemptCount != ticket.Attempt || job.SourceHash != ContentHash(chapter.Content) {
				return fmt.Errorf("正文或账本任务已变化，本次整理结果已失效")
			}
		}
		now := time.Now()
		row := map[string]any{"novel_id": ticket.NovelID, "chapter_number": end, "volume_id": 0, "state_json": stateJSON, "created_at": now, "updated_at": now}
		if err := tx.Table("chapter_narrative_states").Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "novel_id"}, {Name: "chapter_number"}}, DoUpdates: clause.AssignmentColumns([]string{"state_json", "updated_at"})}).Create(row).Error; err != nil {
			return err
		}
		archive := StoryMemoryArchive{NovelID: ticket.NovelID, ChapterNumber: end, SourceHash: ContentHash(chapters[len(chapters)-1].Content), StateJSON: archiveJSON, CreatedAt: now}
		if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "novel_id"}, {Name: "chapter_number"}, {Name: "source_hash"}}, DoUpdates: clause.AssignmentColumns([]string{"state_json"})}).Create(&archive).Error; err != nil {
			return err
		}
		for _, chapter := range chapters {
			if err := tx.Model(&ChapterMemoryJob{}).Where("novel_id = ? AND chapter_number = ?", ticket.NovelID, chapter.ChapterNumber).Updates(map[string]any{
				"state": "ready", "legacy_through": end, "source_content": chapter.Content, "review_required": false, "author_corrected": false, "last_error": "", "retry_model": "", "updated_at": now,
			}).Error; err != nil {
				return err
			}
			if summary := strings.TrimSpace(summaries[chapter.ChapterNumber]); summary != "" {
				if err := tx.Table("chapters").Where("id = ? AND novel_id = ?", chapter.ID, ticket.NovelID).Update("summary", summary).Error; err != nil {
					return err
				}
			}
		}
		return nil
	})
}
