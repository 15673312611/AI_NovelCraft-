package service

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// One durable job per chapter. The source hash ties every result to saved prose.
type ChapterMemoryJob struct {
	ID              int64  `gorm:"primaryKey" json:"-"`
	NovelID         int64  `gorm:"uniqueIndex:memory_chapter" json:"-"`
	ChapterNumber   int    `gorm:"uniqueIndex:memory_chapter" json:"chapterNumber"`
	SourceHash      string `gorm:"size:64" json:"sourceHash"`
	AcceptedHash    string `gorm:"size:64" json:"-"`
	SourceContent   string `gorm:"type:longtext" json:"-"`
	State           string `gorm:"size:20" json:"state"`
	LastError       string `gorm:"type:text" json:"lastError"`
	RetryModel      string `gorm:"size:200" json:"-"`
	AttemptCount    int    `json:"attemptCount"`
	ReviewRequired  bool   `json:"reviewRequired"`
	AuthorCorrected bool   `json:"-"`
	// A prose/graph import has one checkpoint per covered range.
	LegacyThrough int       `json:"legacyThrough,omitempty"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

// Archives survive invalidation and are only recalled when their job is valid.
type StoryMemoryArchive struct {
	ID            int64  `gorm:"primaryKey"`
	NovelID       int64  `gorm:"uniqueIndex:memory_revision"`
	ChapterNumber int    `gorm:"uniqueIndex:memory_revision"`
	SourceHash    string `gorm:"size:64;uniqueIndex:memory_revision"`
	StateJSON     string `gorm:"type:longtext"`
	CreatedAt     time.Time
}

type MemoryChapterStatus struct {
	ChapterNumber  int    `json:"chapterNumber"`
	State          string `json:"state"`
	LastError      string `json:"lastError,omitempty"`
	ReviewRequired bool   `json:"reviewRequired"`
	EditorialReuse bool   `json:"editorialReuse"`
	ContentChars   int    `json:"contentChars"`
	LegacyThrough  int    `json:"legacyThrough,omitempty"`
}

type StoryMemoryStatus struct {
	ImportPreparation *ImportedMemoryStatus `json:"importPreparation,omitempty"`
	GraphMigration    *LegacyGraphMigration `json:"graphMigration,omitempty"`
	Revision          string                `json:"revision"`
	ValidThrough      int                   `json:"validThrough"`
	PendingFrom       int                   `json:"pendingFrom"`
	Chapters          []MemoryChapterStatus `json:"chapters"`
	PendingCount      int                   `json:"pendingCount"`
	PendingChars      int                   `json:"pendingChars"`
}

func ContentHash(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

func (s *Services) EnsureStoryMemorySchema() error {
	if err := s.DB.AutoMigrate(&ChapterMemoryJob{}, &StoryMemoryArchive{}, &LegacyGraphMigration{}, &NovelImportedMemory{}, &LedgerCompaction{}); err != nil {
		return err
	}
	s.Schema.MarkTableExists("chapter_memory_jobs")
	s.Schema.MarkTableExists("story_memory_archives")
	s.Schema.MarkTableExists("legacy_graph_migrations")
	s.Schema.MarkTableExists("novel_imported_memories")
	s.Schema.MarkTableExists("ledger_compactions")
	if err := s.adoptLegacyStoryMemory(); err != nil {
		return err
	}
	return s.migrateLegacyGraphs()
}

// All writers lock the novel first so edits cannot race a memory commit.
func LockStoryNovel(tx *gorm.DB, novelID int64) error {
	var row struct{ ID int64 }
	return tx.Table("novels").Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").Where("id = ?", novelID).Take(&row).Error
}

func InvalidateStoryMemory(tx *gorm.DB, novelID int64, from int) error {
	// An edit inside an imported prefix requires reconstructing that prefix.
	var start int
	if err := tx.Model(&ChapterMemoryJob{}).Select("COALESCE(MIN(chapter_number), 0)").Where("novel_id = ? AND legacy_through >= ?", novelID, from).Scan(&start).Error; err != nil {
		return err
	}
	if start > 0 && start < from {
		from = start
	}
	if err := tx.Model(&ChapterMemoryJob{}).Where("novel_id = ? AND chapter_number > ?", novelID, from).Update("review_required", true).Error; err != nil {
		return err
	}
	return tx.Model(&ChapterMemoryJob{}).Where("novel_id = ? AND chapter_number >= ?", novelID, from).
		Updates(map[string]any{"state": "stale", "legacy_through": 0, "last_error": "正文或前置记忆发生变化，需要顺序同步", "updated_at": time.Now()}).Error
}

type storyRevisionRow struct {
	ChapterNumber  int
	ContentHash    string
	ContentChars   int
	SourceHash     string
	AcceptedHash   string
	State          string
	LastError      string
	ReviewRequired bool
	AttemptCount   int
	LegacyThrough  int
	UpdatedAt      time.Time
	SnapshotReady  bool
	ArchiveReady   bool
}

// A ready job is only a marker. Both readers need an actual JSON checkpoint.
// Keep the check in SQL so status does not load cumulative ledgers into memory.
func usableStoryLedgerSQL(column string) string {
	valid := "IF(JSON_VALID(" + column + "), " + column + ", '{}')"
	name := "JSON_EXTRACT(" + valid + ", '$.protagonist.name')"
	return "COALESCE(JSON_TYPE(" + valid + ") = 'OBJECT' AND JSON_TYPE(" + name + ") = 'STRING' AND CHAR_LENGTH(TRIM(JSON_UNQUOTE(" + name + "))) > 0, 0)"
}

// Read hashes and metadata, never whole chapters or extraction baselines.
// Status and revision share one query rather than reading the prose twice.
func storyRevisionRows(db *gorm.DB, novelID int64, before int) ([]storyRevisionRow, error) {
	var rows []storyRevisionRow
	q := db.Table("chapters c").Select("c.chapter_number, SHA2(c.content, 256) AS content_hash, CHAR_LENGTH(c.content) AS content_chars, COALESCE(j.source_hash, '') AS source_hash, COALESCE(j.accepted_hash, '') AS accepted_hash, COALESCE(j.state, '') AS state, COALESCE(j.last_error, '') AS last_error, COALESCE(j.review_required, 0) AS review_required, COALESCE(j.attempt_count, 0) AS attempt_count, COALESCE(j.legacy_through, 0) AS legacy_through, j.updated_at, "+usableStoryLedgerSQL("s.state_json")+" AS snapshot_ready, "+usableStoryLedgerSQL("a.state_json")+" AS archive_ready").
		Joins("LEFT JOIN chapter_memory_jobs j ON j.novel_id = c.novel_id AND j.chapter_number = c.chapter_number").
		Joins("LEFT JOIN chapter_memory_jobs checkpoint ON checkpoint.novel_id = c.novel_id AND checkpoint.chapter_number = COALESCE(NULLIF(j.legacy_through, 0), c.chapter_number)").
		Joins("LEFT JOIN chapter_narrative_states s ON s.novel_id = checkpoint.novel_id AND s.chapter_number = checkpoint.chapter_number").
		Joins("LEFT JOIN story_memory_archives a ON a.novel_id = checkpoint.novel_id AND a.chapter_number = checkpoint.chapter_number AND a.source_hash = checkpoint.source_hash").
		Where("c.novel_id = ? AND TRIM(COALESCE(c.content, '')) <> ''", novelID)
	if before > 0 {
		q = q.Where("c.chapter_number < ?", before)
	}
	err := q.Order("c.chapter_number ASC").Scan(&rows).Error
	return rows, err
}

func storyRevisionHash(rows []storyRevisionRow) string {
	var b strings.Builder
	for _, row := range rows {
		fmt.Fprintf(&b, "%d:%s:%s:%s:%s:%d:%d:%s:%t:%t\n", row.ChapterNumber, row.ContentHash, row.SourceHash, row.AcceptedHash, row.State, row.AttemptCount, row.LegacyThrough, row.UpdatedAt.Format(time.RFC3339Nano), row.SnapshotReady, row.ArchiveReady)
	}
	return ContentHash(b.String())
}

func (s *Services) StoryMemoryStatus(novelID int64, before int) (StoryMemoryStatus, error) {
	status := StoryMemoryStatus{Chapters: []MemoryChapterStatus{}}
	rows, err := storyRevisionRows(s.DB, novelID, before)
	if err != nil {
		return status, err
	}
	invalidImports := map[int]bool{}
	for _, chapter := range rows {
		accepted := chapter.AcceptedHash
		if accepted == "" {
			accepted = chapter.SourceHash
		}
		if chapter.LegacyThrough > 0 && (chapter.State != "ready" || accepted != chapter.ContentHash) {
			invalidImports[chapter.LegacyThrough] = true
		}
	}
	for _, chapter := range rows {
		state, reason := "pending", "尚未同步当前正文"
		if chapter.State != "" {
			state, reason = chapter.State, chapter.LastError
		}
		if state == "ready" && chapter.LegacyThrough > 0 && (invalidImports[chapter.LegacyThrough] || (before > 0 && before <= chapter.LegacyThrough)) {
			state, reason = "pending", "集中账本仅提供整理末章的接续状态，回写前文需先整理该位置之前的正文"
		}
		if state == "running" && time.Since(chapter.UpdatedAt) > 15*time.Minute {
			state, reason = "failed", "上次同步已中断，可以重试"
		}
		accepted := chapter.AcceptedHash
		if accepted == "" {
			accepted = chapter.SourceHash
		}
		if chapter.State != "" && accepted != chapter.ContentHash && state != "running" {
			state, reason = "stale", "正文版本已经变化"
		}
		if state == "ready" && (!chapter.SnapshotReady || !chapter.ArchiveReady) {
			state, reason = "pending", "账本快照或记忆归档缺失、无法读取，需要重新同步"
		}
		if status.PendingFrom > 0 && state == "ready" {
			state, reason = "stale", "前置章节记忆尚未同步"
		}
		if state != "ready" && status.PendingFrom == 0 {
			status.PendingFrom = chapter.ChapterNumber
		}
		if status.PendingFrom == 0 {
			status.ValidThrough = chapter.ChapterNumber
		}
		if state != "ready" {
			status.PendingCount++
			status.PendingChars += chapter.ContentChars
		}
		status.Chapters = append(status.Chapters, MemoryChapterStatus{ChapterNumber: chapter.ChapterNumber, State: state, LastError: reason, ReviewRequired: chapter.ReviewRequired, EditorialReuse: state == "ready" && chapter.SourceHash != chapter.ContentHash, ContentChars: chapter.ContentChars, LegacyThrough: chapter.LegacyThrough})
	}
	status.Revision = storyRevisionHash(rows)
	through, err := s.ImportedMemoryThrough(novelID)
	if err != nil {
		return status, err
	}
	start, err := s.ImportedMemoryStart(novelID)
	if err != nil {
		return status, err
	}
	if before > 0 && through >= before {
		through = before - 1
	}
	if through >= start && status.PendingFrom >= start && status.PendingFrom <= through {
		preparation := &ImportedMemoryStatus{StartChapter: start, ThroughChapter: through}
		for _, chapter := range status.Chapters {
			if chapter.ChapterNumber >= start && chapter.ChapterNumber <= through && chapter.State != "ready" {
				preparation.PendingCount++
				preparation.PendingChars += chapter.ContentChars
			}
		}
		if preparation.PendingCount > 0 {
			status.ImportPreparation = preparation
		}
	}
	if s.Schema.TableExists("legacy_graph_migrations") {
		var records []LegacyGraphMigration
		if err := s.DB.Where("novel_id = ?", novelID).Limit(1).Find(&records).Error; err != nil {
			return status, err
		}
		if len(records) > 0 {
			status.GraphMigration = &records[0]
		}
	}
	return status, nil
}

func StoryMemoryRevision(db *gorm.DB, novelID int64, before int) (string, error) {
	rows, err := storyRevisionRows(db, novelID, before)
	if err != nil {
		return "", err
	}
	return storyRevisionHash(rows), nil
}

func (s *Services) ClaimStoryMemory(novelID int64, number int, content string) (int, error) {
	return s.claimStoryMemory(novelID, number, content, false)
}

// A stale UI/status response must not charge for a chapter another request
// already completed. Zero means its current memory can simply be reused.
func (s *Services) ClaimStoryMemoryIfNeeded(novelID int64, number int, content string) (int, error) {
	return s.claimStoryMemory(novelID, number, content, true)
}

func (s *Services) claimStoryMemory(novelID int64, number int, content string, onlyIfNeeded bool) (int, error) {
	attempt := 0
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		if err := LockStoryNovel(tx, novelID); err != nil {
			return err
		}
		var current struct{ Content string }
		if err := tx.Table("chapters").Select("content").Where("novel_id = ? AND chapter_number = ?", novelID, number).Take(&current).Error; err != nil {
			return err
		}
		if ContentHash(current.Content) != ContentHash(content) {
			return fmt.Errorf("正文已变化，请重新同步")
		}
		reader := *s
		reader.DB = tx
		prefix, err := reader.StoryMemoryStatus(novelID, number)
		if err != nil {
			return err
		}
		if prefix.PendingFrom > 0 {
			return fmt.Errorf("前置记忆尚未同步，请先更新前文")
		}
		if onlyIfNeeded {
			currentStatus, err := reader.StoryMemoryStatus(novelID, number+1)
			if err != nil {
				return err
			}
			for _, chapter := range currentStatus.Chapters {
				if chapter.ChapterNumber == number && chapter.State == "ready" {
					return nil
				}
			}
		}
		var running int64
		if err := tx.Model(&ChapterMemoryJob{}).Where("novel_id = ? AND state = 'running' AND updated_at > ?", novelID, time.Now().Add(-15*time.Minute)).Count(&running).Error; err != nil {
			return err
		}
		if running > 0 {
			return fmt.Errorf("故事记忆正在同步，请等待完成")
		}
		job := ChapterMemoryJob{NovelID: novelID, ChapterNumber: number, SourceHash: ContentHash(content), State: "running", AttemptCount: 1, UpdatedAt: time.Now()}
		var previous ChapterMemoryJob
		previousErr := tx.Select("source_hash", "retry_model", "legacy_through").Where("novel_id = ? AND chapter_number = ?", novelID, number).Limit(1).Find(&previous).Error
		if previousErr != nil {
			return previousErr
		}
		// Replacing a missing or broken checkpoint can change the basis used by
		// later ledgers, even when its prose hash has not changed.
		if err := InvalidateStoryMemory(tx, novelID, number); err != nil {
			return err
		}
		if previous.SourceHash == job.SourceHash {
			job.RetryModel = previous.RetryModel
		}
		if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "novel_id"}, {Name: "chapter_number"}}, DoUpdates: clause.Assignments(map[string]any{"retry_model": job.RetryModel, "source_hash": job.SourceHash, "accepted_hash": job.SourceHash, "legacy_through": 0, "state": "running", "last_error": "", "attempt_count": gorm.Expr("attempt_count + 1"), "updated_at": job.UpdatedAt})}).Create(&job).Error; err != nil {
			return err
		}
		var stored ChapterMemoryJob
		if err := tx.Where("novel_id = ? AND chapter_number = ?", novelID, number).Take(&stored).Error; err != nil {
			return err
		}
		attempt = stored.AttemptCount
		return nil
	})
	return attempt, err
}

func (s *Services) FailStoryMemory(novelID int64, number int, hash string, attempt int, retryModel string, cause error) error {
	return s.DB.Model(&ChapterMemoryJob{}).Where("novel_id = ? AND chapter_number = ? AND source_hash = ? AND state = 'running' AND attempt_count = ?", novelID, number, hash, attempt).
		Updates(map[string]any{"state": "failed", "last_error": cause.Error(), "retry_model": strings.TrimSpace(retryModel), "updated_at": time.Now()}).Error
}

// RetryModel returns the preferred fallback only for the exact prose revision
// that previously failed. Editing the chapter automatically returns to the
// normal primary-model-first strategy.
func (s *Services) StoryMemoryRetryModel(novelID int64, number int, content string) string {
	var job ChapterMemoryJob
	err := s.DB.Select("retry_model").Where("novel_id = ? AND chapter_number = ? AND source_hash = ? AND state = 'failed'", novelID, number, ContentHash(content)).Limit(1).Take(&job).Error
	if err != nil {
		return ""
	}
	return strings.TrimSpace(job.RetryModel)
}

func (s *Services) CommitStoryMemory(novelID int64, number int, content, stateJSON, archiveJSON, summary string, volumeID int64, attempt int) error {
	return s.DB.Transaction(func(tx *gorm.DB) error {
		if err := LockStoryNovel(tx, novelID); err != nil {
			return err
		}
		var current string
		if err := tx.Table("chapters").Select("content").Where("novel_id = ? AND chapter_number = ?", novelID, number).Scan(&current).Error; err != nil {
			return err
		}
		hash := ContentHash(content)
		if ContentHash(current) != hash {
			return fmt.Errorf("正文在同步期间发生变化，请重新同步")
		}
		var job ChapterMemoryJob
		if err := tx.Where("novel_id = ? AND chapter_number = ?", novelID, number).Take(&job).Error; err != nil {
			return err
		}
		if job.State != "running" || job.SourceHash != hash || job.AttemptCount != attempt {
			return fmt.Errorf("前置记忆或正文版本变化，本次结果已失效")
		}
		reader := *s
		reader.DB = tx
		prefix, err := reader.StoryMemoryStatus(novelID, number)
		if err != nil {
			return err
		}
		if prefix.PendingFrom > 0 {
			return fmt.Errorf("前置记忆尚未同步")
		}
		row := map[string]any{"novel_id": novelID, "chapter_number": number, "volume_id": volumeID, "state_json": stateJSON, "created_at": time.Now(), "updated_at": time.Now()}
		if err := tx.Table("chapter_narrative_states").Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "novel_id"}, {Name: "chapter_number"}}, DoUpdates: clause.AssignmentColumns([]string{"volume_id", "state_json", "updated_at"})}).Create(row).Error; err != nil {
			return err
		}
		archive := StoryMemoryArchive{NovelID: novelID, ChapterNumber: number, SourceHash: hash, StateJSON: archiveJSON, CreatedAt: time.Now()}
		if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "novel_id"}, {Name: "chapter_number"}, {Name: "source_hash"}}, DoUpdates: clause.AssignmentColumns([]string{"state_json"})}).Create(&archive).Error; err != nil {
			return err
		}
		if err := tx.Table("chapters").Where("novel_id = ? AND chapter_number = ?", novelID, number).Update("summary", summary).Error; err != nil {
			return err
		}
		if s.Schema.TableExists("chapter_summaries") {
			var existingID int64
			if err := tx.Table("chapter_summaries").Select("id").Where("novel_id = ? AND chapter_number = ?", novelID, number).Scan(&existingID).Error; err != nil {
				return err
			}
			if existingID > 0 {
				if err := tx.Table("chapter_summaries").Where("id = ?", existingID).Update("summary", summary).Error; err != nil {
					return err
				}
			} else {
				if err := tx.Table("chapter_summaries").Create(map[string]any{"novel_id": novelID, "chapter_number": number, "summary": summary, "created_at": time.Now(), "updated_at": time.Now()}).Error; err != nil {
					return err
				}
			}
		}
		return tx.Model(&job).Updates(map[string]any{"state": "ready", "author_corrected": false, "accepted_hash": hash, "source_content": content, "last_error": "", "retry_model": "", "updated_at": time.Now()}).Error
	})
}

func (s *Services) ValidStoryArchives(novelID int64, before int) ([]StoryMemoryArchive, error) {
	status, err := s.StoryMemoryStatus(novelID, before)
	if err != nil {
		return nil, err
	}
	var rows []StoryMemoryArchive
	err = s.DB.Table("story_memory_archives a").Select("a.*").Joins("JOIN chapter_memory_jobs j ON j.novel_id = a.novel_id AND j.chapter_number = a.chapter_number AND j.source_hash = a.source_hash").
		Where("a.novel_id = ? AND a.chapter_number < ? AND a.chapter_number <= ? AND j.state = 'ready'", novelID, before, status.ValidThrough).Order("a.chapter_number ASC").Scan(&rows).Error
	return rows, err
}

// Avoid loading every cumulative checkpoint just to retrieve the latest state.
// ValidThrough also guards outline/recall readers against a stale earlier chapter.
func (s *Services) LatestValidStoryArchive(novelID int64, before int) (*StoryMemoryArchive, error) {
	status, err := s.StoryMemoryStatus(novelID, before)
	if err != nil {
		return nil, err
	}
	var rows []StoryMemoryArchive
	err = s.DB.Table("story_memory_archives a").Select("a.*").
		Joins("JOIN chapter_memory_jobs j ON j.novel_id = a.novel_id AND j.chapter_number = a.chapter_number AND j.source_hash = a.source_hash").
		Where("a.novel_id = ? AND a.chapter_number < ? AND a.chapter_number <= ? AND j.state = 'ready'", novelID, before, status.ValidThrough).
		Order("a.chapter_number DESC").Limit(1).Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}

// v2 archives contain the complete current state and scoped observations.
// v1 archives retain the historical scan for compatibility with old snapshots.
func (s *Services) StoryRecallArchives(novelID int64, before int) ([]StoryMemoryArchive, error) {
	latest, err := s.LatestValidStoryArchive(novelID, before)
	if err != nil || latest == nil {
		return nil, err
	}
	var header struct {
		SchemaVersion int  `json:"schemaVersion"`
		Complete      bool `json:"complete"`
	}
	if json.Unmarshal([]byte(latest.StateJSON), &header) == nil && header.SchemaVersion == 2 && header.Complete {
		return []StoryMemoryArchive{*latest}, nil
	}
	return s.ValidStoryArchives(novelID, before)
}

func MemorySummary(milestones []string, number int, title string) string {
	if len(milestones) > 0 && strings.TrimSpace(milestones[len(milestones)-1]) != "" {
		return milestones[len(milestones)-1]
	}
	return fmt.Sprintf("第%d章：%s", number, title)
}

// Manual corrections are tied to prose and propagated to later snapshots.
func (s *Services) SaveStoryMemoryOverride(novelID int64, number int, stateJSON, archiveJSON string, volumeID int64) error {
	return s.DB.Transaction(func(tx *gorm.DB) error {
		if err := LockStoryNovel(tx, novelID); err != nil {
			return err
		}
		var chapter struct{ Content string }
		if err := tx.Table("chapters").Select("content").Where("novel_id = ? AND chapter_number = ?", novelID, number).Take(&chapter).Error; err != nil {
			return err
		}
		if strings.TrimSpace(chapter.Content) == "" {
			return fmt.Errorf("无法修正空章节的记忆")
		}
		var source struct {
			SourceHash string `json:"sourceHash"`
		}
		if json.Unmarshal([]byte(archiveJSON), &source) == nil && source.SourceHash != "" && source.SourceHash != ContentHash(chapter.Content) {
			return fmt.Errorf("正文在准备修正期间发生变化，请重新载入账本")
		}
		var unresolved int64
		if err := tx.Table("chapters c").Joins("LEFT JOIN chapter_memory_jobs j ON j.novel_id = c.novel_id AND j.chapter_number = c.chapter_number").Where("c.novel_id = ? AND c.chapter_number < ? AND TRIM(COALESCE(c.content, '')) <> '' AND (j.id IS NULL OR j.state <> 'ready' OR COALESCE(NULLIF(j.accepted_hash, ''), j.source_hash) <> SHA2(c.content, 256))", novelID, number).Count(&unresolved).Error; err != nil {
			return err
		}
		if unresolved > 0 {
			return fmt.Errorf("请先同步前置章节的记忆，再修正本章")
		}
		var imported ChapterMemoryJob
		if err := tx.Select("legacy_through").Where("novel_id = ? AND chapter_number = ?", novelID, number).Limit(1).Find(&imported).Error; err != nil {
			return err
		}
		invalidateFrom := number
		if imported.LegacyThrough == number {
			// Correcting the imported checkpoint preserves its covered prefix;
			// editing the prose itself still reconstructs the entire prefix.
			invalidateFrom = number + 1
		}
		if err := InvalidateStoryMemory(tx, novelID, invalidateFrom); err != nil {
			return err
		}
		row := map[string]any{"novel_id": novelID, "chapter_number": number, "volume_id": volumeID, "state_json": stateJSON, "created_at": time.Now(), "updated_at": time.Now()}
		if err := tx.Table("chapter_narrative_states").Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "novel_id"}, {Name: "chapter_number"}}, DoUpdates: clause.AssignmentColumns([]string{"state_json", "volume_id", "updated_at"})}).Create(row).Error; err != nil {
			return err
		}
		hash := ContentHash(chapter.Content)
		archive := StoryMemoryArchive{NovelID: novelID, ChapterNumber: number, SourceHash: hash, StateJSON: archiveJSON, CreatedAt: time.Now()}
		if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "novel_id"}, {Name: "chapter_number"}, {Name: "source_hash"}}, DoUpdates: clause.AssignmentColumns([]string{"state_json"})}).Create(&archive).Error; err != nil {
			return err
		}
		job := ChapterMemoryJob{NovelID: novelID, ChapterNumber: number, SourceHash: hash, AcceptedHash: hash, SourceContent: chapter.Content, State: "ready", AuthorCorrected: true, UpdatedAt: time.Now()}
		return tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "novel_id"}, {Name: "chapter_number"}}, DoUpdates: clause.AssignmentColumns([]string{"source_hash", "accepted_hash", "source_content", "state", "author_corrected", "last_error", "updated_at"})}).Create(&job).Error
	})
}
