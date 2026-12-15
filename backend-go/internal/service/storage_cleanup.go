package service

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"novel-backend-go/internal/lifecycle"
	"time"

	"gorm.io/gorm"
)

const storageCleanupBatchSize = 500

// Chapter history is a rollback aid, not the current chapter content. Keep
// manual/AI snapshots untouched and only sweep automatic snapshots.
const (
	chapterAutoSaveRetention = 3 * 24 * time.Hour
	chapterAutoSaveKeep      = 50
)

// This allowlist deliberately contains no current user content, task results,
// ledger state, story archives, payment records, or registration identity.
type storageCleanupRule struct {
	table   string
	where   string
	args    []any
	clear   []string
	columns []string
}

func storageCleanupRules(now time.Time, errorDays int) []storageCleanupRule {
	if errorDays < 1 || errorDays > 3650 {
		errorDays = 30
	}
	errorBefore := now.AddDate(0, 0, -errorDays)
	dayBefore := now.Add(-24 * time.Hour)
	debugBefore := now.AddDate(0, 0, -7)
	rules := []storageCleanupRule{
		{table: "application_error_logs", where: "created_at < ? OR status = 'WARNING'", args: []any{errorBefore}, columns: []string{"created_at", "status"}},
		{table: "ai_model_call_logs", where: "success = 1 OR created_at < ?", args: []any{errorBefore}, columns: []string{"success", "created_at"}},
		{table: "admin_operation_logs", where: "status_code < 400 OR created_at < ?", args: []any{errorBefore}, columns: []string{"status_code", "created_at"}},
		// Keep all registration attempts for 24h: the hourly rate limit reads them.
		{table: "security_request_logs", where: "(status_code < 400 AND (path NOT LIKE '%/auth/register' OR created_at < ?)) OR created_at < ?", args: []any{dayBefore, errorBefore}, columns: []string{"status_code", "path", "created_at"}},
		// REGISTER rows remain durable inputs to invite anti-abuse checks.
		{table: "user_auth_activity_logs", where: "event_type = 'LOGIN'", columns: []string{"event_type"}},
		{table: "email_verification_logs", where: "(success = 1 AND created_at < ?) OR created_at < ?", args: []any{dayBefore, errorBefore}, columns: []string{"success", "created_at"}},
		// The 24h grace also preserves counts for the email/hour sending limit.
		{table: "verification_codes", where: "expires_at < ? AND created_at < ?", args: []any{dayBefore, dayBefore}, columns: []string{"expires_at", "created_at"}},
	}
	for _, table := range []string{"workflow_logs", "video_script_logs"} {
		rules = append(rules, storageCleanupRule{table: table,
			where: "type IN ('ACTION', 'REVIEW', 'SUCCESS', 'CHAPTER_GENERATE', 'EPISODE_GENERATE', 'INFO', 'START', 'PROGRESS') OR created_at < ?",
			args:  []any{errorBefore}, columns: []string{"type", "created_at"}})
	}
	// Preserve message events and artifacts: they may be the only saved reply.
	rules = append(rules, storageCleanupRule{table: "agent_run_events",
		where: "event_type IN ('timeline', 'tool') AND status NOT IN ('failed', 'error') AND created_at < ?",
		args:  []any{dayBefore}, columns: []string{"event_type", "status", "created_at"}})
	rules = append(rules, storageCleanupRule{table: "agent_run_events",
		where: "event_type <> 'message' AND (event_type = 'error' OR status IN ('failed', 'error')) AND created_at < ?",
		args:  []any{errorBefore}, columns: []string{"event_type", "status", "created_at"}})
	for _, item := range []struct{ table, column string }{
		{"chapters", "generation_context"},
		{"chapters", "react_decision_log"},
		{"novel_outlines", "react_decision_log"},
		{"volume_chapter_outlines", "react_decision_log"},
		{"narrative_states", "raw_evaluation"},
	} {
		rules = append(rules, storageCleanupRule{table: item.table,
			where: "`" + item.column + "` IS NOT NULL AND updated_at < ?", args: []any{debugBefore},
			clear: []string{item.column}, columns: []string{item.column, "updated_at"}})
	}
	return rules
}

func (s *Services) StartStorageCleanup(ctx context.Context) {
	if s.Config == nil || !s.Config.Storage.CleanupEnabled {
		return
	}
	lifecycle.Start(func() {
		// Start after HTTP startup; avoid competing with schema initialization.
		timer := time.NewTimer(time.Minute)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-lifecycle.Draining():
				return
			case <-timer.C:
				runCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
				_, err := s.CleanupStorage(runCtx, time.Now(), s.Config.Storage.ErrorLogDays)
				cancel()
				if err != nil && ctx.Err() == nil {
					RecordApplicationError(s.DB, ApplicationErrorLog{Module: "storage", Operation: "cleanup", ErrorCode: "STORAGE_CLEANUP_FAILED", Message: err.Error()})
				}
				timer.Reset(6 * time.Hour)
			}
		}
	})
}

// Each batch commits separately. The advisory lock stays on a dedicated
// connection so multiple replicas never sweep the same database concurrently.
func (s *Services) CleanupStorage(ctx context.Context, now time.Time, errorDays int) (map[string]int64, error) {
	counts := map[string]int64{}
	err := s.DB.WithContext(ctx).Connection(func(db *gorm.DB) error {
		// Connection returns a reusable statement; isolate each rule's query state.
		db = db.Session(&gorm.Session{NewDB: true})
		var schema string
		if err := db.Raw("SELECT DATABASE()").Scan(&schema).Error; err != nil {
			return err
		}
		lockName := storageCleanupLockName(schema)
		var acquired sql.NullInt64
		if err := db.Raw("SELECT GET_LOCK(?, 0)", lockName).Scan(&acquired).Error; err != nil {
			return err
		}
		if !acquired.Valid {
			return fmt.Errorf("storage cleanup lock unavailable")
		}
		if acquired.Int64 != 1 {
			return nil
		}
		defer func() {
			releaseCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := db.WithContext(releaseCtx).Exec("DO RELEASE_LOCK(?)", lockName).Error; err != nil {
				log.Printf("release storage cleanup lock failed: %v", err)
			}
		}()
		var failures []error
		for _, rule := range storageCleanupRules(now, errorDays) {
			if ctx.Err() != nil {
				return errors.Join(append(failures, ctx.Err())...)
			}
			var present int64
			columns := append([]string{"id"}, rule.columns...)
			if err := db.Raw("SELECT COUNT(*) FROM information_schema.columns WHERE table_schema = ? AND table_name = ? AND column_name IN ?", schema, rule.table, columns).Scan(&present).Error; err != nil {
				return err
			}
			if present != int64(len(columns)) {
				continue // Optional/legacy tables may not exist on this installation.
			}
			count, err := cleanupStorageRule(db, rule, storageCleanupBatchSize)
			counts[rule.table] += count
			if err != nil {
				failures = append(failures, fmt.Errorf("%s: %w", rule.table, err))
			}
		}
		// Chapter history is handled separately because the second condition is
		// per chapter (keep the newest 50 AUTO_SAVE rows). This never deletes
		// chapters.content, and never touches MANUAL_SAVE or AI_REPLACE rows.
		var present int64
		if err := db.Raw("SELECT COUNT(*) FROM information_schema.columns WHERE table_schema = ? AND table_name = ? AND column_name IN ?", schema, "writing_version_history", []string{"id", "chapter_id", "source_type", "created_at"}).Scan(&present).Error; err != nil {
			return err
		}
		if present == 4 {
			count, err := cleanupChapterAutoSaveHistory(db, now)
			counts["writing_version_history"] += count
			if err != nil {
				failures = append(failures, fmt.Errorf("writing_version_history: %w", err))
			}
		}
		return errors.Join(failures...)
	})
	return counts, err
}

func cleanupChapterAutoSaveHistory(db *gorm.DB, now time.Time) (int64, error) {
	var total int64
	oldBefore := now.Add(-chapterAutoSaveRetention)
	// A deleted chapter has no history screen left that can read these rows.
	// Keep a short grace period for concurrent delete/import operations, then
	// remove the orphaned full-text snapshots regardless of source type.
	orphanRule := storageCleanupRule{
		table: "writing_version_history",
		where: "chapter_id IS NOT NULL AND created_at < ? AND NOT EXISTS (SELECT 1 FROM chapters c WHERE c.id = writing_version_history.chapter_id)",
		args:  []any{oldBefore},
		columns: []string{
			"chapter_id", "created_at",
		},
	}
	removed, err := cleanupStorageRule(db, orphanRule, storageCleanupBatchSize)
	total += removed
	if err != nil {
		return total, err
	}
	oldRule := storageCleanupRule{
		table:   "writing_version_history",
		where:   "chapter_id IS NOT NULL AND source_type = 'AUTO_SAVE' AND created_at < ?",
		args:    []any{oldBefore},
		columns: []string{"chapter_id", "source_type", "created_at"},
	}
	removed, err = cleanupStorageRule(db, oldRule, storageCleanupBatchSize)
	total += removed
	if err != nil {
		return total, err
	}

	// Keep this query compatible with MySQL 5.7, which does not support window
	// functions. The chapter/created_at/id index bounds each correlated count.
	for batch := 0; batch < 20; batch++ {
		var ids []int64
		err := db.Raw(`
			SELECT older.id
			FROM writing_version_history older
			WHERE older.chapter_id IS NOT NULL
			  AND older.source_type = 'AUTO_SAVE'
			  AND (
				SELECT COUNT(*)
				FROM writing_version_history newer
				WHERE newer.chapter_id = older.chapter_id
				  AND newer.source_type = 'AUTO_SAVE'
				  AND (newer.created_at > older.created_at OR (newer.created_at = older.created_at AND newer.id > older.id))
			) >= ?
			ORDER BY older.id
			LIMIT ?
		`, chapterAutoSaveKeep, storageCleanupBatchSize).Scan(&ids).Error
		if err != nil {
			return total, err
		}
		if len(ids) == 0 {
			return total, nil
		}
		result := db.Table("writing_version_history").
			Where("id IN ?", ids).
			Where("chapter_id IS NOT NULL AND source_type = 'AUTO_SAVE'").
			Delete(nil)
		if result.Error != nil {
			return total, result.Error
		}
		total += result.RowsAffected
		if len(ids) < storageCleanupBatchSize {
			return total, nil
		}
	}
	return total, nil
}

func storageCleanupLockName(schema string) string {
	return fmt.Sprintf("novel.storage.%x", sha256.Sum256([]byte(schema)))[:60]
}

func cleanupStorageRule(db *gorm.DB, rule storageCleanupRule, batchSize int) (int64, error) {
	var total int64
	// At most 10k rows per rule per pass; the next sweep resumes the backlog.
	for batch := 0; batch < 20; batch++ {
		var ids []int64
		if err := db.Table(rule.table).Where(rule.where, rule.args...).Order("id").Limit(batchSize).Pluck("id", &ids).Error; err != nil {
			return total, err
		}
		if len(ids) == 0 {
			return total, nil
		}
		// Recheck eligibility in case an edit occurs between selection and update.
		query := db.Table(rule.table).Where("id IN ?", ids).Where(rule.where, rule.args...)
		var result *gorm.DB
		if len(rule.clear) == 0 {
			result = query.Delete(nil)
		} else {
			values := map[string]any{"updated_at": gorm.Expr("updated_at")}
			for _, column := range rule.clear {
				values[column] = nil
			}
			result = query.UpdateColumns(values)
		}
		total += result.RowsAffected
		if result.Error != nil {
			return total, result.Error
		}
		if len(ids) < batchSize {
			return total, nil
		}
	}
	return total, nil
}
