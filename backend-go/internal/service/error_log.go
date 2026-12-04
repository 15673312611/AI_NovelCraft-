package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"gorm.io/gorm"
	"log"
	"regexp"
	"strings"
	"sync/atomic"
	"time"
)

const ApplicationErrorLogDDL = `CREATE TABLE IF NOT EXISTS application_error_logs (
 id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
 trace_id VARCHAR(64) NOT NULL, source VARCHAR(32) NOT NULL DEFAULT 'backend',
 module VARCHAR(48) NOT NULL, operation VARCHAR(100) NOT NULL,
 status VARCHAR(16) NOT NULL DEFAULT 'FAILED',
 user_id BIGINT NOT NULL DEFAULT 0, novel_id BIGINT NOT NULL DEFAULT 0,
 chapter_number INT NOT NULL DEFAULT 0, model VARCHAR(191) NOT NULL DEFAULT '',
 source_hash VARCHAR(64) NOT NULL DEFAULT '', attempt INT NOT NULL DEFAULT 0,
 error_code VARCHAR(64) NOT NULL DEFAULT '', message TEXT NOT NULL,
 details MEDIUMTEXT NOT NULL, created_at DATETIME(3) NOT NULL, resolved_at DATETIME(3) NULL,
 KEY idx_error_created (created_at, id),
 KEY idx_error_status (status, created_at),
 KEY idx_error_novel (novel_id, chapter_number, created_at),
 KEY idx_error_trace (trace_id),
 KEY idx_error_resolution (novel_id, chapter_number, operation, source_hash)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`

type ApplicationErrorLog struct {
	ID            int64      `json:"id"`
	TraceID       string     `json:"traceId"`
	Source        string     `json:"source"`
	Module        string     `json:"module"`
	Operation     string     `json:"operation"`
	Status        string     `json:"status"`
	UserID        int64      `json:"userId"`
	NovelID       int64      `json:"novelId"`
	ChapterNumber int        `json:"chapterNumber"`
	Model         string     `json:"model"`
	SourceHash    string     `json:"sourceHash"`
	Attempt       int        `json:"attempt"`
	ErrorCode     string     `json:"errorCode"`
	Message       string     `json:"message"`
	Details       string     `json:"details"`
	CreatedAt     time.Time  `json:"createdAt"`
	ResolvedAt    *time.Time `json:"resolvedAt"`
}

func (ApplicationErrorLog) TableName() string { return "application_error_logs" }

func (s *Services) EnsureApplicationErrorLogSchema() error {
	if err := s.DB.Exec(ApplicationErrorLogDDL).Error; err != nil {
		return err
	}
	s.Schema.MarkTableExists("application_error_logs")
	return nil
}

func NewErrorTraceID() string {
	var data [16]byte
	if _, err := rand.Read(data[:]); err == nil {
		return hex.EncodeToString(data[:])
	}
	return fmt.Sprintf("error-%d", time.Now().UnixNano())
}

var errorLogBearer = regexp.MustCompile(`(?i)Bearer\s+[^\s"',;<>]+`)
var errorLogSecret = regexp.MustCompile(`(?i)("?(?:api[_-]?key|access[_-]?token|refresh[_-]?token|token|password|secret|authorization)"?\s*[:=]\s*)("[^"]*"|'[^']*'|[^\s,;}]+)`)
var errorLogURLQuery = regexp.MustCompile(`(https?://[^\s?"'<>]+)\?[^\s"'<>]*`)
var errorLogSK = regexp.MustCompile(`\bsk-[A-Za-z0-9_-]{12,}\b`)

// Logs contain diagnostic output only, never request headers or full prompts.
func SanitizeErrorLog(value string, limit int) string {
	value = errorLogBearer.ReplaceAllString(value, "Bearer [REDACTED]")
	value = errorLogSecret.ReplaceAllString(value, "${1}[REDACTED]")
	value = errorLogURLQuery.ReplaceAllString(value, "${1}?[REDACTED]")
	value = errorLogSK.ReplaceAllString(value, "[REDACTED]")
	runes := []rune(strings.ToValidUTF8(value, "�"))
	if limit <= 0 {
		return ""
	}
	if len(runes) > limit {
		suffix := []rune("\n[内容已截断]")
		if limit <= len(suffix) {
			return string(runes[:limit])
		}
		return string(runes[:limit-len(suffix)]) + string(suffix)
	}
	return string(runes)
}

// Best effort and bounded: logging failure must never fail a saved chapter.
func RecordApplicationError(db *gorm.DB, entry ApplicationErrorLog) {
	if db == nil {
		return
	}
	if entry.TraceID == "" {
		entry.TraceID = NewErrorTraceID()
	}
	if entry.Source == "" {
		entry.Source = "backend"
	}
	if entry.Status == "" {
		entry.Status = "FAILED"
	}
	entry.Message = SanitizeErrorLog(entry.Message, 8000)
	entry.Details = SanitizeErrorLog(entry.Details, 64000)
	entry.Operation = SanitizeErrorLog(entry.Operation, 100)
	entry.Model = SanitizeErrorLog(entry.Model, 191)
	entry.TraceID = SanitizeErrorLog(entry.TraceID, 64)
	entry.Source = SanitizeErrorLog(entry.Source, 32)
	entry.Module = SanitizeErrorLog(entry.Module, 48)
	entry.Status = SanitizeErrorLog(entry.Status, 16)
	entry.SourceHash = SanitizeErrorLog(entry.SourceHash, 64)
	entry.ErrorCode = SanitizeErrorLog(entry.ErrorCode, 64)
	entry.CreatedAt = time.Now()
	if err := db.Create(&entry).Error; err != nil {
		log.Printf("persist application error log failed: %v", err)
	}
}

type errorRequestKey struct{}
type ErrorLogRequest struct {
	ID       string
	Detailed atomic.Bool
}

func WithErrorLogRequest(ctx context.Context) (context.Context, *ErrorLogRequest) {
	request := &ErrorLogRequest{ID: NewErrorTraceID()}
	return context.WithValue(ctx, errorRequestKey{}, request), request
}

type ErrorTrace struct {
	services  *Services
	entry     ApplicationErrorLog
	recorded  bool
	request   *ErrorLogRequest
	lastError string
}

func (s *Services) BeginErrorTrace(entry ApplicationErrorLog, contexts ...context.Context) *ErrorTrace {
	entry.TraceID = NewErrorTraceID()
	trace := &ErrorTrace{services: s, entry: entry}
	if len(contexts) > 0 {
		trace.request, _ = contexts[0].Value(errorRequestKey{}).(*ErrorLogRequest)
		if trace.request != nil {
			trace.entry.TraceID = trace.request.ID + "-" + entry.TraceID[:16]
		}
	}
	return trace
}

func (t *ErrorTrace) SetModel(model string) { t.entry.Model = model }

func (t *ErrorTrace) Record(attempt int, code, details string, err error) {
	if err == nil || t.services == nil || !t.services.Schema.TableExists("application_error_logs") {
		return
	}
	entry := t.entry
	entry.Attempt, entry.ErrorCode, entry.Message, entry.Details, entry.Status = attempt, code, err.Error(), details, "RETRYING"
	RecordApplicationError(t.services.DB, entry)
	t.recorded = true
	t.lastError = err.Error()
}
func (t *ErrorTrace) Finish(err error) {
	if t.services == nil || !t.services.Schema.TableExists("application_error_logs") {
		return
	}
	if err != nil {
		if t.request != nil {
			t.request.Detailed.Store(true)
		}
		// Retain the final failure as well as rejected extraction attempts.
		if !t.recorded || !strings.Contains(err.Error(), t.lastError) {
			t.Record(0, "WORKFLOW_FAILED", "", err)
		}
		if updateErr := t.services.DB.Model(&ApplicationErrorLog{}).Where("trace_id = ?", t.entry.TraceID).Update("status", "FAILED").Error; updateErr != nil {
			log.Printf("finalize error log: %v", updateErr)
		}
		return
	}
	query := t.services.DB.Model(&ApplicationErrorLog{})
	if t.entry.NovelID > 0 && t.entry.SourceHash != "" {
		query = query.Where("novel_id = ? AND chapter_number = ? AND operation = ? AND source_hash = ? AND status IN ?", t.entry.NovelID, t.entry.ChapterNumber, t.entry.Operation, t.entry.SourceHash, []string{"RETRYING", "FAILED"})
	} else {
		query = query.Where("trace_id = ?", t.entry.TraceID)
	}
	if updateErr := query.Updates(map[string]any{"status": "RECOVERED", "resolved_at": time.Now()}).Error; updateErr != nil {
		log.Printf("resolve error log: %v", updateErr)
	}
}
