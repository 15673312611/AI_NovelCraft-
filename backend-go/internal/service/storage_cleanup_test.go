package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"
)

func TestSuccessfulModelCallDoesNotTouchDatabase(t *testing.T) {
	// With no DB or inspector this would panic if success attempted any write.
	(&AIService{}).recordModelCallAttempt("chapter", "test-model", true, time.Second, nil, "PRIMARY")
}

func TestStorageCleanupPreservesUserContentAndRateLimitInputs(t *testing.T) {
	s := memoryTestServices(t)
	db := s.DB
	if err := s.EnsureApplicationErrorLogSchema(); err != nil {
		t.Fatal(err)
	}
	for _, ddl := range []string{
		"ALTER TABLE chapters ADD generation_context LONGTEXT NULL, ADD react_decision_log LONGTEXT NULL, MODIFY updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP",
		"CREATE TABLE ai_model_call_logs (id BIGINT PRIMARY KEY AUTO_INCREMENT, success BOOLEAN, created_at DATETIME)",
		"CREATE TABLE security_request_logs (id BIGINT PRIMARY KEY AUTO_INCREMENT, path VARCHAR(200), status_code INT, created_at DATETIME)",
		"CREATE TABLE user_auth_activity_logs (id BIGINT PRIMARY KEY AUTO_INCREMENT, event_type VARCHAR(20))",
		"CREATE TABLE email_verification_logs (id BIGINT PRIMARY KEY AUTO_INCREMENT, success BOOLEAN, created_at DATETIME)",
		"CREATE TABLE verification_codes (id BIGINT PRIMARY KEY AUTO_INCREMENT, expires_at DATETIME, created_at DATETIME)",
		"CREATE TABLE workflow_logs (id BIGINT PRIMARY KEY AUTO_INCREMENT, type VARCHAR(40), created_at DATETIME)",
		"CREATE TABLE video_script_logs LIKE workflow_logs",
		"CREATE TABLE admin_operation_logs (id BIGINT PRIMARY KEY AUTO_INCREMENT, status_code INT, created_at DATETIME)",
		"CREATE TABLE agent_run_events (id BIGINT PRIMARY KEY AUTO_INCREMENT, event_type VARCHAR(30), status VARCHAR(30), created_at DATETIME)",
	} {
		if err := db.Exec(ddl).Error; err != nil {
			t.Fatal(err)
		}
	}
	now := time.Date(2026, 10, 29, 12, 0, 0, 0, time.Local)
	old := now.AddDate(0, 0, -40)
	yesterday := now.Add(-25 * time.Hour)
	recent := now.Add(-30 * time.Minute)
	insert := func(table string, row map[string]any) {
		t.Helper()
		if err := db.Table(table).Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, status := range []string{"FAILED", "RECOVERED", "RETRYING", "WARNING"} {
		for _, at := range []time.Time{old, recent} {
			entry := ApplicationErrorLog{TraceID: status + at.String(), Module: "test", Operation: "test", Status: status, Message: "error", Details: "diagnostic", CreatedAt: at}
			if err := db.Create(&entry).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, at := range []time.Time{old, recent} {
		for _, success := range []bool{false, true} {
			insert("ai_model_call_logs", map[string]any{"success": success, "created_at": at})
			insert("email_verification_logs", map[string]any{"success": success, "created_at": at})
		}
		for _, status := range []int{200, 500} {
			insert("admin_operation_logs", map[string]any{"status_code": status, "created_at": at})
		}
	}
	for _, row := range []map[string]any{
		{"path": "/api/auth/register", "status_code": 200, "created_at": recent},
		{"path": "/api/auth/register", "status_code": 200, "created_at": yesterday},
		{"path": "/api/credits/balance", "status_code": 200, "created_at": recent},
		{"path": "/api/auth/register", "status_code": 400, "created_at": recent},
		{"path": "/api/auth/login", "status_code": 500, "created_at": old},
	} {
		insert("security_request_logs", row)
	}
	insert("user_auth_activity_logs", map[string]any{"event_type": "REGISTER"})
	insert("user_auth_activity_logs", map[string]any{"event_type": "LOGIN"})
	for _, expiry := range []time.Time{old, now.Add(-12 * time.Hour), now.Add(time.Hour)} {
		insert("verification_codes", map[string]any{"expires_at": expiry, "created_at": old})
	}
	for _, table := range []string{"workflow_logs", "video_script_logs"} {
		for _, kind := range []string{"SUCCESS", "REVIEW", "ERROR", "FAILED"} {
			for _, at := range []time.Time{old, recent} {
				insert(table, map[string]any{"type": kind, "created_at": at})
			}
		}
	}
	for _, kind := range []string{"message", "timeline", "tool", "error"} {
		status := "completed"
		if kind == "error" {
			status = "failed"
		}
		for _, at := range []time.Time{old, recent} {
			insert("agent_run_events", map[string]any{"event_type": kind, "status": status, "created_at": at})
		}
	}
	for i, at := range []time.Time{old, recent} {
		insert("chapters", map[string]any{"id": i + 1, "novel_id": 1, "chapter_number": i + 1, "title": "章节", "content": "完整正文", "summary": "摘要", "notes": "用户备注", "generation_context": "debug", "react_decision_log": "trace", "updated_at": at})
	}
	// Even old completed task results, versions and financial data are protected.
	for _, table := range []string{"ai_tasks", "writing_version_history", "novel_document", "novel_foundations", "novel_character_archives", "agent_run_artifacts", "credit_transactions", "credit_recharge_orders"} {
		if err := db.Exec("CREATE TABLE `" + table + "` (id BIGINT PRIMARY KEY, content LONGTEXT, created_at DATETIME)").Error; err != nil {
			t.Fatal(err)
		}
		insert(table, map[string]any{"id": 1, "content": "用户或财务数据", "created_at": old})
	}
	insert("chapter_narrative_states", map[string]any{"novel_id": 1, "chapter_number": 1, "state_json": "有效账本"})
	if err := db.Create(&ChapterMemoryJob{NovelID: 1, ChapterNumber: 1, SourceContent: "基准正文", State: "ready"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&StoryMemoryArchive{NovelID: 1, ChapterNumber: 1, SourceHash: ContentHash("正文"), StateJSON: "完整记忆", CreatedAt: old}).Error; err != nil {
		t.Fatal(err)
	}
	counts, err := s.CleanupStorage(context.Background(), now, 30)
	if err != nil {
		t.Fatal(err)
	}
	if counts["chapters"] != 2 {
		t.Fatalf("expected two cleared diagnostic fields: %v", counts)
	}
	for table, want := range map[string]int64{"application_error_logs": 3, "ai_model_call_logs": 1, "email_verification_logs": 2, "security_request_logs": 2, "user_auth_activity_logs": 1, "verification_codes": 2, "workflow_logs": 2, "video_script_logs": 2, "admin_operation_logs": 1, "agent_run_events": 5, "novels": 1, "chapters": 2, "ai_tasks": 1, "writing_version_history": 1, "novel_document": 1, "novel_foundations": 1, "novel_character_archives": 1, "agent_run_artifacts": 1, "credit_transactions": 1, "credit_recharge_orders": 1, "chapter_narrative_states": 1, "chapter_memory_jobs": 1, "story_memory_archives": 1} {
		var got int64
		if err := db.Table(table).Count(&got).Error; err != nil || got != want {
			t.Fatalf("%s: want %d got %d: %v", table, want, got, err)
		}
	}
	var chapters []struct {
		Content, Summary, Notes             string
		GenerationContext, ReactDecisionLog *string
		UpdatedAt                           time.Time
	}
	if err := db.Table("chapters").Order("id").Find(&chapters).Error; err != nil {
		t.Fatal(err)
	}
	if chapters[0].Content != "完整正文" || chapters[0].Summary != "摘要" || chapters[0].Notes != "用户备注" || !chapters[0].UpdatedAt.Equal(old) || chapters[0].GenerationContext != nil || chapters[0].ReactDecisionLog != nil || chapters[1].GenerationContext == nil || !chapters[1].UpdatedAt.Equal(recent) {
		t.Fatalf("content or timestamps changed: %+v", chapters)
	}
	var job ChapterMemoryJob
	var archive StoryMemoryArchive
	db.First(&job)
	db.First(&archive)
	if job.SourceContent != "基准正文" || archive.StateJSON != "完整记忆" {
		t.Fatal("memory content changed")
	}
	// Re-running a sweep must be harmless.
	counts, err = s.CleanupStorage(context.Background(), now, 30)
	if err != nil {
		t.Fatal(err)
	}
	for table, n := range counts {
		if n != 0 {
			t.Fatalf("repeat changed %s: %d", table, n)
		}
	}
}

func TestStorageCleanupOnlyRemovesChapterAutoSaveHistory(t *testing.T) {
	s := memoryTestServices(t)
	now := time.Date(2026, 10, 29, 12, 0, 0, 0, time.Local)
	if err := s.DB.Exec(`CREATE TABLE writing_version_history (
		id BIGINT PRIMARY KEY AUTO_INCREMENT,
		chapter_id BIGINT NULL,
		document_id BIGINT NULL,
		source_type VARCHAR(20) NOT NULL,
		content LONGTEXT NOT NULL,
		created_at DATETIME NOT NULL
	)`).Error; err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 52; i++ {
		if err := s.DB.Exec("INSERT INTO writing_version_history(chapter_id,source_type,content,created_at) VALUES (1,'AUTO_SAVE',?,?)", "auto", now.Add(-time.Duration(i)*time.Minute)).Error; err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 52; i++ {
		if err := s.DB.Exec("INSERT INTO writing_version_history(chapter_id,source_type,content,created_at) VALUES (3,'AUTO_SAVE',?,?)", "same-time", now).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := s.DB.Exec("INSERT INTO writing_version_history(chapter_id,source_type,content,created_at) VALUES (1,'MANUAL_SAVE','manual',?)", now.Add(-4*24*time.Hour)).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.DB.Exec("INSERT INTO writing_version_history(chapter_id,source_type,content,created_at) VALUES (1,'AI_REPLACE','ai',?)", now.Add(-4*24*time.Hour)).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.DB.Exec("INSERT INTO writing_version_history(chapter_id,source_type,content,created_at) VALUES (2,'AUTO_SAVE','old',?)", now.Add(-4*24*time.Hour)).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.DB.Exec("INSERT INTO writing_version_history(chapter_id,source_type,content,created_at) VALUES (999,'MANUAL_SAVE','orphan',?)", now.Add(-4*24*time.Hour)).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.DB.Exec("INSERT INTO chapters(id,novel_id,chapter_number,title,content,updated_at) VALUES (1,1,1,'当前章节','正文',?)", now).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.DB.Exec("INSERT INTO chapters(id,novel_id,chapter_number,title,content,updated_at) VALUES (3,1,3,'同时间章节','正文',?)", now).Error; err != nil {
		t.Fatal(err)
	}
	counts, err := s.CleanupStorage(context.Background(), now, 30)
	if err != nil {
		t.Fatal(err)
	}
	if counts["writing_version_history"] != 6 {
		t.Fatalf("expected 1 orphan + 1 old + 4 over-limit autosaves removed, got %v", counts)
	}
	var total, autos, manual, ai, tiedAuto int64
	s.DB.Table("writing_version_history").Count(&total)
	s.DB.Table("writing_version_history").Where("source_type = 'AUTO_SAVE'").Count(&autos)
	s.DB.Table("writing_version_history").Where("source_type = 'MANUAL_SAVE'").Count(&manual)
	s.DB.Table("writing_version_history").Where("source_type = 'AI_REPLACE'").Count(&ai)
	s.DB.Table("writing_version_history").Where("chapter_id = 3 AND source_type = 'AUTO_SAVE'").Count(&tiedAuto)
	if total != 102 || autos != 100 || manual != 1 || ai != 1 || tiedAuto != 50 {
		t.Fatalf("unexpected history left: total=%d auto=%d manual=%d ai=%d tied_auto=%d", total, autos, manual, ai, tiedAuto)
	}
	var tiedMinID, tiedMaxID int64
	if err := s.DB.Table("writing_version_history").Select("MIN(id)").Where("chapter_id = 3 AND source_type = 'AUTO_SAVE'").Scan(&tiedMinID).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.DB.Table("writing_version_history").Select("MAX(id)").Where("chapter_id = 3 AND source_type = 'AUTO_SAVE'").Scan(&tiedMaxID).Error; err != nil || tiedMaxID-tiedMinID != 49 {
		t.Fatalf("same-time autosaves were not ordered by id: min=%d max=%d err=%v", tiedMinID, tiedMaxID, err)
	}
	var content string
	if err := s.DB.Table("chapters").Select("content").Where("id = 1").Scan(&content).Error; err != nil || content != "正文" {
		t.Fatalf("current chapter changed: %q, %v", content, err)
	}
}

func TestStorageCleanupBatchesAndReplicaLock(t *testing.T) {
	s := memoryTestServices(t)
	db := s.DB
	if err := db.Exec("CREATE TABLE ai_model_call_logs (id BIGINT PRIMARY KEY AUTO_INCREMENT, success BOOLEAN, created_at DATETIME)").Error; err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 7; i++ {
		if err := db.Exec("INSERT INTO ai_model_call_logs(success,created_at) VALUES (1,NOW())").Error; err != nil {
			t.Fatal(err)
		}
	}
	rule := storageCleanupRule{table: "ai_model_call_logs", where: "success=1"}
	if n, err := cleanupStorageRule(db, rule, 2); err != nil || n != 7 {
		t.Fatalf("batch cleanup %d: %v", n, err)
	}
	if err := db.Exec("INSERT INTO ai_model_call_logs(success,created_at) VALUES (1,NOW())").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Connection(func(conn *gorm.DB) error {
		var schema string
		if err := conn.Raw("SELECT DATABASE()").Scan(&schema).Error; err != nil {
			return err
		}
		lockName := storageCleanupLockName(schema)
		var acquired int
		if err := conn.Raw("SELECT GET_LOCK(?,0)", lockName).Scan(&acquired).Error; err != nil {
			return err
		}
		if acquired != 1 {
			t.Fatal("lock not acquired")
		}
		defer conn.Exec("DO RELEASE_LOCK(?)", lockName)
		counts, err := s.CleanupStorage(context.Background(), time.Now(), 30)
		if err != nil {
			return err
		}
		if len(counts) != 0 {
			t.Fatalf("second replica ran: %v", counts)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if counts, err := s.CleanupStorage(context.Background(), time.Now(), 30); err != nil || counts["ai_model_call_logs"] != 1 {
		t.Fatalf("did not resume: %v %v", counts, err)
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.CleanupStorage(cancelled, time.Now(), 30); err == nil {
		t.Fatal("cancellation ignored")
	}
}

func TestCleanupAllowlistExcludesBusinessData(t *testing.T) {
	for _, rule := range storageCleanupRules(time.Now(), 30) {
		if strings.Contains(rule.table, "chapter") && len(rule.clear) == 0 {
			t.Fatalf("business table deletion: %s", rule.table)
		}
	}
}
