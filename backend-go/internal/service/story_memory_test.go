package service

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	drivermysql "github.com/go-sql-driver/mysql"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"novel-backend-go/internal/config"
	"novel-backend-go/internal/model"
)

// Uses a new disposable local database, never the configured application's DB.
func memoryTestServices(t *testing.T) *Services {
	t.Helper()
	if os.Getenv("STORY_MEMORY_INTEGRATION") != "1" {
		t.Skip("set STORY_MEMORY_INTEGRATION=1 for isolated local MySQL tests")
	}
	cwd, _ := os.Getwd()
	if err := os.Chdir(filepath.Join(cwd, "..", "..")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(cwd) })
	t.Setenv("JWT_SECRET", "isolated-story-memory-test-secret")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal("cannot read local configuration")
	}
	parsed, err := drivermysql.ParseDSN(cfg.Database.DSN)
	if err != nil {
		t.Fatal("invalid local database configuration")
	}
	if !strings.HasPrefix(parsed.Addr, "localhost:") && !strings.HasPrefix(parsed.Addr, "127.0.0.1:") {
		t.Skip("integration tests require local MySQL")
	}
	parsed.DBName = ""
	admin, err := gorm.Open(mysql.Open(parsed.FormatDSN()), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal("cannot connect to local MySQL")
	}
	name := fmt.Sprintf("codex_story_test_%d", time.Now().UnixNano())
	if err := admin.Exec("CREATE DATABASE `" + name + "` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci").Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = admin.Exec("DROP DATABASE `" + name + "`").Error; db, _ := admin.DB(); _ = db.Close() })
	parsed.DBName = name
	db, err := gorm.Open(mysql.Open(parsed.FormatDSN()), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal("cannot open isolated database")
	}
	t.Cleanup(func() { sqlDB, _ := db.DB(); _ = sqlDB.Close() })
	if err := db.Exec("CREATE TABLE novels (id BIGINT PRIMARY KEY)").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Table("chapters").AutoMigrate(&model.ChapterDetail{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("CREATE TABLE chapter_summaries (id BIGINT AUTO_INCREMENT PRIMARY KEY, novel_id BIGINT, chapter_number INT, summary TEXT, created_at DATETIME, updated_at DATETIME)").Error; err != nil {
		t.Fatal(err)
	}
	s := NewServices(db, cfg)
	s.EnsureNarrativeLedgerSchema()
	if err := s.EnsureStoryMemorySchema(); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO novels VALUES (1)").Error; err != nil {
		t.Fatal(err)
	}
	return s
}

func TestStoryMemoryEditRebuildAndRevisionConflict(t *testing.T) {
	s := memoryTestServices(t)
	first := strings.Repeat("旧事", 800) + "苏棠知道秘密。"
	second := "苏棠保守秘密。"
	for i, content := range []string{first, second} {
		if err := s.DB.Table("chapters").Create(map[string]any{"id": i + 1, "novel_id": 1, "chapter_number": i + 1, "title": "测试章", "content": content}).Error; err != nil {
			t.Fatal(err)
		}
	}
	commit := func(number int, content string) {
		t.Helper()
		attempt, err := s.ClaimStoryMemory(1, number, content)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.CommitStoryMemory(1, number, content, `{"protagonist":{"name":"林川"}}`, `{"protagonist":{"name":"林川"},"characters":{"苏棠":{"knownTruth":"知道秘密"}}}`, "记忆", 1, attempt); err != nil {
			t.Fatal(err)
		}
	}
	commit(1, first)
	commit(2, second)
	status, err := s.StoryMemoryStatus(1, 0)
	if err != nil || status.ValidThrough != 2 || status.PendingFrom != 0 {
		t.Fatalf("unexpected ready status: %+v, %v", status, err)
	}
	targetStatus, _ := s.StoryMemoryStatus(1, 2)
	validRevision := targetStatus.Revision
	// An AI replacement carrying its memory revision still invalidates both
	// memories; manual saves now preserve an already valid ledger.
	edited := first[:len(first)-len("苏棠知道秘密。")] + strings.Repeat("后半章事件已经完全改写。", 30)
	rewriteRevision, err := StoryMemoryRevision(s.DB, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Chapter.Update(1, map[string]any{"content": edited, "expectedMemoryRevision": rewriteRevision}); err != nil {
		t.Fatal(err)
	}
	status, err = s.StoryMemoryStatus(1, 0)
	if err != nil || status.ValidThrough != 0 || status.PendingFrom != 1 {
		t.Fatalf("edit did not invalidate prefix: %+v %v", status, err)
	}
	if !status.Chapters[1].ReviewRequired {
		t.Fatal("affected later prose was not marked for review")
	}
	if _, err := s.Chapter.Update(2, map[string]any{"content": "过期生成结果", "expectedMemoryRevision": validRevision}); err == nil {
		t.Fatal("generated prose overwrote newer preceding memories")
	}
	if _, err := s.Chapter.Update(1, map[string]any{"content": "过期生成结果", "expectedContentHash": ContentHash(first)}); err == nil {
		t.Fatal("generated prose overwrote a manual edit")
	}
	rows, err := s.ValidStoryArchives(1, 3)
	if err != nil || len(rows) != 0 {
		t.Fatal("stale history leaked into recall")
	}
	var archiveCount int64
	s.DB.Model(&StoryMemoryArchive{}).Count(&archiveCount)
	if archiveCount != 2 {
		t.Fatal("edit destroyed historical evidence")
	}
	commit(1, edited)
	status, _ = s.StoryMemoryStatus(1, 0)
	if status.ValidThrough != 1 || status.PendingFrom != 2 {
		t.Fatalf("rebuild did not advance in order: %+v", status)
	}
	oldAttempt, err := s.ClaimStoryMemory(1, 2, second)
	if err != nil {
		t.Fatal(err)
	}
	// Another AI replacement during extraction invalidates the pending result
	// and every descendant.
	if _, err := s.Chapter.Update(1, map[string]any{"content": first, "expectedMemoryRevision": rewriteRevision}); err != nil {
		t.Fatal(err)
	}
	if err := s.CommitStoryMemory(1, 2, second, "{}", "{}", "old", 1, oldAttempt); err == nil {
		t.Fatal("accepted result with changed predecessor")
	}
	commit(1, first)
	commit(2, second)
	// A manual correction forces later chapters to be rebuilt.
	if err := s.SaveStoryMemoryOverride(1, 1, `{"protagonist":{"name":"林川"}}`, `{"protagonist":{"name":"林川"}}`, 1); err != nil {
		t.Fatal(err)
	}
	status, _ = s.StoryMemoryStatus(1, 0)
	if status.ValidThrough != 1 || status.PendingFrom != 2 {
		t.Fatalf("manual correction did not propagate: %+v", status)
	}
}

func TestStoryMemoryFailureRollbackAndRetry(t *testing.T) {
	s := memoryTestServices(t)
	content := "林川得到玉佩。"
	if err := s.DB.Table("chapters").Create(map[string]any{"id": 1, "novel_id": 1, "chapter_number": 1, "title": "测试章", "content": content}).Error; err != nil {
		t.Fatal(err)
	}
	attempt, err := s.ClaimStoryMemory(1, 1, content)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ClaimStoryMemory(1, 1, content); err == nil {
		t.Fatal("duplicate running extraction was allowed")
	}
	if err := s.FailStoryMemory(1, 1, ContentHash(content), attempt, "writer-model", fmt.Errorf("模型返回非法JSON")); err != nil {
		t.Fatal(err)
	}
	if got := s.StoryMemoryRetryModel(1, 1, content); got != "writer-model" {
		t.Fatalf("retry model = %q, want writer-model", got)
	}
	status, _ := s.StoryMemoryStatus(1, 0)
	if status.Chapters[0].State != "failed" {
		t.Fatal("failure was shown as ready")
	}
	attempt, err = s.ClaimStoryMemory(1, 1, content)
	if err != nil {
		t.Fatal(err)
	}
	// Simulate storage failure after snapshot insert; the entire commit rolls back.
	s.Schema.MarkTableExists("chapter_summaries")
	if err := s.DB.Exec("RENAME TABLE chapter_summaries TO unavailable_summaries").Error; err != nil {
		t.Fatal(err)
	}
	if err := s.CommitStoryMemory(1, 1, content, "{}", "{}", "summary", 1, attempt); err == nil {
		t.Fatal("storage failure was ignored")
	}
	var count int64
	s.DB.Table("chapter_narrative_states").Count(&count)
	if count != 0 {
		t.Fatal("partial memory was committed")
	}
	s.DB.Model(&StoryMemoryArchive{}).Count(&count)
	if count != 0 {
		t.Fatal("partial archive was committed")
	}
	_ = s.FailStoryMemory(1, 1, ContentHash(content), attempt, "writer-model", fmt.Errorf("存储失败"))
	if err := s.DB.Exec("RENAME TABLE unavailable_summaries TO chapter_summaries").Error; err != nil {
		t.Fatal(err)
	}
	attempt, err = s.ClaimStoryMemory(1, 1, content)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.CommitStoryMemory(1, 1, content, `{"protagonist":{"name":"林川"}}`, `{"protagonist":{"name":"林川"}}`, "summary", 1, attempt); err != nil {
		t.Fatal(err)
	}
	var saved string
	s.DB.Table("chapters").Select("content").Where("id = 1").Scan(&saved)
	if saved != content {
		t.Fatal("retry modified prose")
	}
	rows, err := s.ValidStoryArchives(1, 1)
	if err != nil || len(rows) != 0 {
		t.Fatal("future chapter was recalled")
	}
	rows, err = s.ValidStoryArchives(1, 2)
	if err != nil || len(rows) != 1 {
		t.Fatal("ready archive not recalled")
	}
	// A timed-out worker must never overwrite a newer attempt for the same prose.
	oldAttempt, err := s.ClaimStoryMemory(1, 1, content)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DB.Model(&ChapterMemoryJob{}).Where("novel_id = 1").Update("updated_at", time.Now().Add(-20*time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	status, _ = s.StoryMemoryStatus(1, 0)
	if status.Chapters[0].State != "failed" {
		t.Fatal("interrupted worker not exposed as retryable failure")
	}
	newAttempt, err := s.ClaimStoryMemory(1, 1, content)
	if err != nil {
		t.Fatal(err)
	}
	if newAttempt <= oldAttempt {
		t.Fatal("attempt revision did not advance")
	}
	if err := s.CommitStoryMemory(1, 1, content, "{}", "{}", "obsolete", 1, oldAttempt); err == nil {
		t.Fatal("obsolete worker overwrote a newer attempt")
	}
	if err := s.CommitStoryMemory(1, 1, content, "{}", "{}", "latest", 1, newAttempt); err != nil {
		t.Fatal(err)
	}
}
