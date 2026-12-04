package service

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"novel-backend-go/internal/store"
)

func writingSearchTestServices(t *testing.T) *Services {
	t.Helper()
	s := memoryTestServices(t)
	for _, query := range []string{
		`CREATE TABLE novel_document (id BIGINT PRIMARY KEY, novel_id BIGINT, folder_id BIGINT, title VARCHAR(200), content LONGTEXT, sort_order INT DEFAULT 0, created_at DATETIME, updated_at DATETIME)`,
		`CREATE TABLE writing_version_history (id BIGINT AUTO_INCREMENT PRIMARY KEY, novel_id BIGINT, chapter_id BIGINT NULL, document_id BIGINT NULL, source_type ENUM('MANUAL_SAVE','AUTO_SAVE','AI_REPLACE'), content LONGTEXT NOT NULL, word_count INT, diff_ratio DOUBLE, created_at DATETIME)`,
		`INSERT IGNORE INTO novels(id) VALUES (1),(2)`,
		`INSERT INTO novel_document VALUES (1,1,10,'林川档案','林川拿到信。林川读信。',0,NOW(),NOW()), (2,2,20,'林川档案','林川在别的小说。',0,NOW(),NOW())`,
	} {
		if err := s.DB.Exec(query).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, table := range []string{"novel_document", "writing_version_history"} {
		s.Schema.MarkTableExists(table)
	}
	if err := s.DB.Table("chapters").Create(map[string]any{"id": 1, "novel_id": 1, "chapter_number": 1, "title": "林川来信", "content": "林川看着信。林川沉默。", "word_count": 13}).Error; err != nil {
		t.Fatal(err)
	}
	return s
}

func TestWritingSearchMissingWordCountAndAtomicReplace(t *testing.T) {
	s := writingSearchTestServices(t)
	legacy, err := s.Document.SearchByNovel(1, "林川")
	if err != nil || len(legacy) != 1 || legacy[0].WordCount == 0 {
		t.Fatalf("legacy document search without word_count: %+v %v", legacy, err)
	}
	preview, err := s.Document.SearchWriting(1, "林川")
	if err != nil || preview.TotalMatches != 6 || preview.TotalItems != 2 || preview.ChapterCount != 1 || preview.DocumentCount != 1 || preview.Items[0].DocumentType != "chapter" || preview.Items[1].DocumentType != "custom" {
		t.Fatalf("preview=%+v err=%v", preview, err)
	}
	if preview.Items[0].ID != preview.Items[1].ID {
		t.Fatal("fixture must cover overlapping chapter/document IDs")
	}
	if err := s.DB.Exec(`INSERT INTO chapter_memory_jobs(novel_id,chapter_number,source_hash,state,updated_at) VALUES (1,1,'hash','ready',NOW())`).Error; err != nil {
		t.Fatal(err)
	}
	receipt, err := s.Document.ReplaceWriting(1, "林川", "苏棠", preview.Revision)
	if err != nil || receipt.TotalMatches != 6 || len(receipt.Items) != 0 {
		t.Fatalf("receipt=%+v err=%v", receipt, err)
	}
	var chapter struct {
		Title, Content string
		WordCount      int
	}
	if err := s.DB.Table("chapters").Where("id=1").Take(&chapter).Error; err != nil {
		t.Fatal(err)
	}
	if strings.Contains(chapter.Title+chapter.Content, "林川") || chapter.WordCount != countTextUnits(chapter.Content) {
		t.Fatalf("chapter=%+v", chapter)
	}
	var state string
	s.DB.Table("chapter_memory_jobs").Where("novel_id=1 AND chapter_number=1").Pluck("state", &state)
	if state != "stale" {
		t.Fatalf("memory=%s", state)
	}
	var other string
	s.DB.Table("novel_document").Where("id=2").Pluck("content", &other)
	if other != "林川在别的小说。" {
		t.Fatal("changed another novel")
	}
	var snapshots []struct{ Content string }
	s.DB.Table("writing_version_history").Order("id").Find(&snapshots)
	if len(snapshots) != 4 || snapshots[0].Content != "林川看着信。林川沉默。" || snapshots[1].Content != "苏棠看着信。苏棠沉默。" {
		t.Fatalf("snapshots=%+v", snapshots)
	}
	if _, err := s.Document.ReplaceWriting(1, "林川", "苏棠", preview.Revision); !errors.Is(err, ErrWritingSearchChanged) {
		t.Fatalf("duplicate/stale request=%v", err)
	}
}

func TestWritingReplaceStalePreviewAndRollback(t *testing.T) {
	s := writingSearchTestServices(t)
	preview, _ := s.Document.SearchWriting(1, "林川")
	if err := s.DB.Table("novel_document").Where("id=1").Update("content", "林川的新正文").Error; err != nil {
		t.Fatal(err)
	}
	if _, err := s.Document.ReplaceWriting(1, "林川", "苏棠", preview.Revision); !errors.Is(err, ErrWritingSearchChanged) {
		t.Fatalf("stale request=%v", err)
	}
	preview, _ = s.Document.SearchWriting(1, "林川")
	// The chapter and its history are written first; a later document failure
	// must roll them back as one transaction.
	if err := s.DB.Exec(`CREATE TRIGGER reject_replace BEFORE UPDATE ON novel_document FOR EACH ROW SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'synthetic failure'`).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := s.Document.ReplaceWriting(1, "林川", "苏棠", preview.Revision); err == nil {
		t.Fatal("expected database failure")
	}
	var title string
	s.DB.Table("chapters").Where("id=1").Pluck("title", &title)
	var count int64
	s.DB.Table("writing_version_history").Count(&count)
	if title != "林川来信" || count != 0 {
		t.Fatalf("partial write: title=%s histories=%d", title, count)
	}
}

func TestWritingSearchLiteralMatchingAndAllResults(t *testing.T) {
	s := writingSearchTestServices(t)
	for i := 3; i < writingSearchLimit+8; i++ {
		if err := s.DB.Table("novel_document").Create(map[string]any{"id": i, "novel_id": 1, "title": fmt.Sprintf("资料%d", i), "content": "100% A_B a.b $& aAa"}).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, keyword := range []string{"%", "_", "a.b", "$&", "aA"} {
		preview, err := s.Document.SearchWriting(1, keyword)
		if err != nil || preview.TotalItems != writingSearchLimit+5 || preview.TotalMatches != writingSearchLimit+5 || len(preview.Items) != writingSearchLimit {
			t.Fatalf("keyword=%q preview=%+v err=%v", keyword, preview, err)
		}
	}
	preview, _ := s.Document.SearchWriting(1, "%")
	if _, err := s.Document.ReplaceWriting(1, "%", "$&", preview.Revision); err != nil {
		t.Fatal(err)
	}
	var count int64
	s.DB.Table("novel_document").Where("novel_id=1 AND content = ?", "100$& A_B a.b $& aAa").Count(&count)
	if count != writingSearchLimit+5 {
		t.Fatalf("only replaced visible results: %d", count)
	}
	preview, _ = s.Document.SearchWriting(1, "a.b")
	if _, err := s.Document.ReplaceWriting(1, "a.b", "", preview.Revision); err != nil {
		t.Fatal(err)
	}
	remaining, _ := s.Document.SearchWriting(1, "a.b")
	if remaining.TotalMatches != 0 {
		t.Fatal("empty replacement failed")
	}
}

func TestWritingSearchSnippetFindsLateMatch(t *testing.T) {
	text := strings.Repeat("序", 600) + "林川走来。"
	if snippet := writingSearchSnippet(text, "林川"); !strings.Contains(snippet, "林川") || len([]rune(snippet)) > 132 {
		t.Fatalf("snippet=%s", snippet)
	}
}

func TestWritingReplaceRequiresBodyHistory(t *testing.T) {
	s := writingSearchTestServices(t)
	if err := s.DB.Exec("DROP TABLE writing_version_history").Error; err != nil {
		t.Fatal(err)
	}
	schema := store.NewSchemaInspector(s.DB)
	documents := NewDocumentService(s.DB, schema, NewHistoryService(s.DB, schema))
	preview, err := documents.SearchWriting(1, "林川")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := documents.ReplaceWriting(1, "林川", "苏棠", preview.Revision); err == nil || !strings.Contains(err.Error(), "历史版本存储不可用") {
		t.Fatalf("missing history must prevent replacement: %v", err)
	}
	unchanged, err := documents.SearchWriting(1, "林川")
	if err != nil || unchanged.Revision != preview.Revision {
		t.Fatalf("changed content without a backup: %+v %v", unchanged, err)
	}
}
