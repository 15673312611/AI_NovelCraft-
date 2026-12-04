package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"novel-backend-go/internal/service"
)

func importedMemoryTestServices(t *testing.T, count int) (*service.Services, []service.ImportedMemoryChapter) {
	t.Helper()
	s := ledgerTestServices(t)
	var chapters []service.ImportedMemoryChapter
	for i := 1; i <= count; i++ {
		chapter := service.ImportedMemoryChapter{ID: int64(i), ChapterNumber: i, Title: fmt.Sprintf("渡口%d", i), Content: fmt.Sprintf("林川把玉佩交给苏棠。林川走到第%d处渡口等船，苏棠拿着玉佩。", i)}
		if err := s.DB.Table("chapters").Create(map[string]any{"id": chapter.ID, "novel_id": 1, "chapter_number": i, "title": chapter.Title, "content": chapter.Content}).Error; err != nil {
			t.Fatal(err)
		}
		chapters = append(chapters, chapter)
	}
	if err := service.RegisterImportedMemory(s.DB, 1, count); err != nil {
		t.Fatal(err)
	}
	return s, chapters
}

func TestImportedRangeKeepsOrdinaryPrefixPending(t *testing.T) {
	s := ledgerTestServices(t)
	for i := 1; i <= 3; i++ {
		if err := s.DB.Table("chapters").Create(map[string]any{"novel_id": 1, "chapter_number": i, "title": "章节", "content": "正文"}).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := service.RegisterImportedMemoryRange(s.DB, 1, 2, 3); err != nil {
		t.Fatal(err)
	}
	status, err := s.StoryMemoryStatus(1, 0)
	if err != nil || status.PendingFrom != 1 || status.ImportPreparation != nil {
		t.Fatalf("ordinary prefix must be handled first: %+v, %v", status, err)
	}
}

func TestImportedContinuationContextUsesImportBoundaryAcrossVolumeRange(t *testing.T) {
	s, chapters := importedMemoryTestServices(t, 5)
	h := &CompatHandler{services: s}
	context := h.importedContinuationContext(1, 6)
	for _, expected := range []string{
		"【导入正文结尾最近章节（既成事实，第5章已导入，下一章从第6章开始）】",
		"第1章《渡口1》",
		"第5章《渡口5》",
		chapters[4].Content,
		"【导入续写硬约束】",
		"只能从第6章继续",
	} {
		if !strings.Contains(context, expected) {
			t.Fatalf("import boundary context missing %q: %s", expected, context)
		}
	}
	if got := h.importedContinuationContext(1, 5); got != "" {
		t.Fatalf("context should be empty when target is still inside imported boundary: %s", got)
	}
}

// The real AI service/billing/parser run against a local fake HTTP provider.
// Never uses real model credentials or calls an external model.
func mockImportedMemoryAI(t *testing.T, s *service.Services, respond func(string) (string, int)) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []service.AIMessage `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Messages) == 0 {
			t.Error("invalid AI request")
			w.WriteHeader(400)
			return
		}
		result, status := respond(req.Messages[0].Content)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		if status != 200 {
			_, _ = w.Write([]byte(result))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": result}}}})
	}))
	t.Cleanup(server.Close)
	for _, sql := range []string{
		`CREATE TABLE ai_model (id BIGINT PRIMARY KEY, model_id VARCHAR(100), display_name VARCHAR(100), provider VARCHAR(40), api_base_url TEXT, api_key_ref TEXT, max_tokens INT, cost_multiplier DOUBLE, temperature DOUBLE NULL, available BOOL, is_default BOOL, sort_order INT)`,
		`CREATE TABLE system_ai_config (config_key VARCHAR(100) PRIMARY KEY, config_value TEXT)`,
		`CREATE TABLE user_credits (user_id BIGINT PRIMARY KEY, balance DOUBLE, total_consumed DOUBLE DEFAULT 0, total_gifted DOUBLE DEFAULT 0, created_at DATETIME, updated_at DATETIME)`,
		`INSERT INTO user_credits (user_id,balance) VALUES (1,10000000)`,
		`INSERT INTO system_ai_config VALUES ('ai_api_key','local-test-key')`,
	} {
		if err := s.DB.Exec(sql).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := s.DB.Exec(`INSERT INTO ai_model VALUES (1,'local-test','基础模型','openai',?,'',16384,1,NULL,1,1,0)`, server.URL).Error; err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"ai_model", "system_ai_config", "user_credits"} {
		s.Schema.MarkTableExists(table)
	}
}

var importedTestChapterLabel = regexp.MustCompile(`【第(\d+)章：`)

func importedPromptChapters(t *testing.T, prompt string) []service.ImportedMemoryChapter {
	t.Helper()
	var chapters []service.ImportedMemoryChapter
	for _, match := range importedTestChapterLabel.FindAllStringSubmatch(prompt, -1) {
		n, _ := strconv.Atoi(match[1])
		chapters = append(chapters, service.ImportedMemoryChapter{ChapterNumber: n})
	}
	if len(chapters) == 0 {
		t.Error("AI request has no full chapter labels")
	}
	return chapters
}

func TestImportedMemoryFiftyChaptersOneAIReadAndOrdinaryContinuation(t *testing.T) {
	s, chapters := importedMemoryTestServices(t, 50)
	// Approximately 90,000 Chinese characters, not 50 tiny placeholder lines.
	for i := range chapters {
		chapters[i].Content += strings.Repeat("林川和苏棠继续在渡口等船。", 120)
		if err := s.DB.Table("chapters").Where("id = ?", chapters[i].ID).Update("content", chapters[i].Content).Error; err != nil {
			t.Fatal(err)
		}
	}
	h := &CompatHandler{services: s}
	calls := 0
	mockImportedMemoryAI(t, s, func(prompt string) (string, int) {
		calls++
		for _, chapter := range chapters {
			if !strings.Contains(prompt, chapter.Content) {
				t.Errorf("missing chapter %d", chapter.ChapterNumber)
			}
		}
		return importedTestResult(chapters), 200
	})
	if err := h.prepareImportedMemory(context.Background(), 1, 1, "local-test"); err != nil {
		t.Fatal(err)
	}
	status, err := s.StoryMemoryStatus(1, 51)
	if err != nil || status.PendingCount != 0 || status.ValidThrough != 50 || status.ImportPreparation != nil || calls != 1 {
		t.Fatalf("not ready after one read: %+v, calls %d, %v", status, calls, err)
	}
	for _, table := range []string{"chapter_narrative_states", "story_memory_archives"} {
		var count int64
		if err := s.DB.Table(table).Count(&count).Error; err != nil || count != 1 {
			t.Fatalf("%s: count %d, %v", table, count, err)
		}
	}
	if err := h.prepareImportedMemory(context.Background(), 1, 1, "local-test"); err != nil || calls != 1 {
		t.Fatalf("retry charged completed import: %d, %v", calls, err)
	}
	early, err := s.StoryMemoryStatus(1, 20)
	if err != nil || early.PendingFrom != 1 || early.PendingCount != 19 {
		t.Fatalf("future snapshot leaked into earlier rewrite: %+v %v", early, err)
	}
	archive, err := s.LatestValidStoryArchive(1, 20)
	if err != nil || archive != nil {
		t.Fatalf("future archive leaked: %+v %v", archive, err)
	}
	// Normal writing resumes with the standard per-chapter commit.
	const content = "林川把玉佩拿回来。"
	if err := s.DB.Table("chapters").Create(map[string]any{"id": 51, "novel_id": 1, "chapter_number": 51, "title": "接续", "content": content}).Error; err != nil {
		t.Fatal(err)
	}
	through, _ := s.ImportedMemoryThrough(1)
	if through != 50 {
		t.Fatalf("generated chapter absorbed by import: %d", through)
	}
	previous, err := h.readStoryArchive(1, 51)
	if err != nil || previous.SourceChapter != 50 {
		t.Fatalf("missing imported continuation: %+v, %v", previous, err)
	}
	state, err := reduceNarrativeLedgerResult(previous, extractionTestJSON(content, "林川"), 51, "接续", content)
	if err != nil {
		t.Fatal(err)
	}
	attempt, err := s.ClaimStoryMemoryIfNeeded(1, 51, content)
	if err != nil {
		t.Fatal(err)
	}
	projection, _ := json.Marshal(projectNarrativeLedger(state, 52, ""))
	full, _ := json.Marshal(state)
	if err := s.CommitStoryMemory(1, 51, content, string(projection), string(full), "拿回玉佩", 0, attempt); err != nil {
		t.Fatal(err)
	}
	status, err = s.StoryMemoryStatus(1, 52)
	if err != nil || status.ValidThrough != 51 || status.PendingCount != 0 {
		t.Fatalf("ordinary continuation broken: %+v, %v", status, err)
	}
	if err := s.DB.Table("chapters").Where("id = 25").Update("content", "林川当场烧掉信件，随后带人去攻打城门。").Error; err != nil {
		t.Fatal(err)
	}
	status, err = s.StoryMemoryStatus(1, 52)
	if err != nil || status.PendingFrom != 1 || status.PendingCount != 51 {
		t.Fatalf("import edit failed to invalidate downstream: %+v, %v", status, err)
	}
}

func TestImportedMemoryLegacyBoundaryExcludesLaterWriting(t *testing.T) {
	s, _ := importedMemoryTestServices(t, 3)
	if err := s.DB.Exec(`DELETE FROM novel_imported_memories WHERE novel_id=1`).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.DB.Exec(`CREATE TABLE novel_outlines (id BIGINT PRIMARY KEY, novel_id BIGINT, title TEXT, created_at DATETIME)`).Error; err != nil {
		t.Fatal(err)
	}
	s.Schema.MarkTableExists("novel_outlines")
	for _, sql := range []string{
		`INSERT INTO novel_outlines VALUES (1,1,'导入拆书大纲','2026-10-01'),(2,1,'导入拆书大纲','2026-10-03')`,
		`UPDATE chapters SET created_at='2026-09-30' WHERE chapter_number <= 2`,
		`UPDATE chapters SET created_at='2026-10-02' WHERE chapter_number=3`,
	} {
		if err := s.DB.Exec(sql).Error; err != nil {
			t.Fatal(err)
		}
	}
	through, err := s.ImportedMemoryThrough(1)
	if err != nil || through != 2 {
		t.Fatalf("legacy boundary absorbed later writing: %d, %v", through, err)
	}
}

func TestImportedMemoryContextFallbackAndFailedSuffixResume(t *testing.T) {
	s, _ := importedMemoryTestServices(t, 50)
	h := &CompatHandler{services: s}
	calls, successful := 0, 0
	failSuffix := true
	mockImportedMemoryAI(t, s, func(prompt string) (string, int) {
		calls++
		chapters := importedPromptChapters(t, prompt)
		if len(chapters) > 25 {
			return `{"error":{"message":"maximum context length exceeded"}}`, 400
		}
		if chapters[0].ChapterNumber == 26 && failSuffix {
			return `{"error":{"message":"provider unavailable"}}`, 503
		}
		successful++
		return importedTestResult(chapters), 200
	})
	if err := h.prepareImportedMemory(context.Background(), 1, 1, "local-test"); err == nil {
		t.Fatal("provider failure unexpectedly succeeded")
	}
	status, err := s.StoryMemoryStatus(1, 0)
	if err != nil || status.ValidThrough != 25 || status.PendingFrom != 26 || successful != 1 || calls != 3 {
		t.Fatalf("failed suffix discarded prefix: %+v, calls %d, successful %d, %v", status, calls, successful, err)
	}
	failSuffix = false
	if err := h.prepareImportedMemory(context.Background(), 1, 1, "local-test"); err != nil {
		t.Fatal(err)
	}
	status, err = s.StoryMemoryStatus(1, 0)
	if err != nil || status.ValidThrough != 50 || status.PendingCount != 0 || successful != 2 || calls != 4 {
		t.Fatalf("resume reread prefix: %+v, calls %d, %v", status, calls, err)
	}
}

func TestImportedMemoryCommitRejectsConcurrentProseChange(t *testing.T) {
	s, chapters := importedMemoryTestServices(t, 3)
	ticket, err := s.ClaimImportedMemory(1, chapters)
	if err != nil || ticket == nil {
		t.Fatalf("claim: %+v %v", ticket, err)
	}
	if err := s.DB.Table("chapters").Where("id = 2").Update("content", "林川改走南门。").Error; err != nil {
		t.Fatal(err)
	}
	if err := s.CommitImportedMemory(ticket, `{}`, `{}`, nil); err == nil {
		t.Fatal("stale AI result overwrote newer prose state")
	}
	var count int64
	_ = s.DB.Table("story_memory_archives").Count(&count).Error
	if count != 0 {
		t.Fatal("stale archive persisted")
	}
}
