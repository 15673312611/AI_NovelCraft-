package handlers

import (
	"encoding/json"
	"github.com/gin-gonic/gin"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGraphMigrationCheckpointFeedsLedgerReadersAndNextChapter(t *testing.T) {
	s := ledgerTestServices(t)
	if err := s.DB.Exec("CREATE TABLE graph_character_state (id BIGINT PRIMARY KEY, novel_id BIGINT, character_name VARCHAR(100), location TEXT, alive TINYINT, realm TEXT, last_updated_chapter INT)").Error; err != nil {
		t.Fatal(err)
	}
	s.Schema.MarkTableExists("graph_character_state")
	if err := s.DB.Exec("INSERT INTO graph_character_state VALUES (1, 1, '苏棠', '渡口', 0, '筑基', 10)").Error; err != nil {
		t.Fatal(err)
	}
	for number := 1; number <= 11; number++ {
		if err := s.DB.Table("chapters").Create(map[string]any{"id": number, "novel_id": 1, "chapter_number": number, "title": "渡口", "content": "苏棠的故事。"}).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := s.EnsureStoryMemorySchema(); err != nil {
		t.Fatal(err)
	}
	h := &CompatHandler{services: s}
	archive, err := h.readStoryArchive(1, 11)
	if err != nil || archive.Characters["苏棠"].LifeState != "DEAD" || archive.Characters["苏棠"].ID == "" {
		t.Fatalf("cannot read canonical graph checkpoint: %+v %v", archive, err)
	}
	outline := renderNarrativeLedgerForOutline(s.DB, s.Schema, 1, 11)
	if !strings.Contains(outline, "DEAD") || !strings.Contains(outline, "旧图谱") {
		t.Fatalf("outline lost imported state: %s", outline)
	}
	if earlier := renderNarrativeLedgerForOutline(s.DB, s.Schema, 1, 5); earlier != "" {
		t.Fatal("future state leaked into earlier outline")
	}
	prior, err := h.readStoryArchive(1, 5)
	if err != nil || len(prior.Characters) > 0 {
		t.Fatal("future archive leaked into earlier rewrite")
	}
	input := ledgerExtractionContext(archive, 11, "主角独自走进客栈。")
	if _, ok := input.Characters["苏棠"]; !ok {
		t.Fatal("imported person missing from extraction identity map")
	}
	content := "主角独自走进客栈。"
	if err := s.DB.Table("chapters").Where("id = 11").Update("content", content).Error; err != nil {
		t.Fatal(err)
	}
	attempt, err := s.ClaimStoryMemoryIfNeeded(1, 11, content)
	if err != nil || attempt == 0 {
		t.Fatalf("next chapter cannot continue: %d %v", attempt, err)
	}
	next, err := applyLedgerDelta(archive, LedgerDelta{SchemaVersion: 2, ChapterSummary: content, Changes: []LedgerChange{}}, 11, content)
	if err != nil {
		t.Fatal(err)
	}
	stateJSON, _ := json.Marshal(projectNarrativeLedger(next, 12, ""))
	archiveJSON, _ := json.Marshal(next)
	if err := s.CommitStoryMemory(1, 11, content, string(stateJSON), string(archiveJSON), content, 0, attempt); err != nil {
		t.Fatal(err)
	}
	saved, err := h.readStoryArchive(1, 12)
	if err != nil || saved.Characters["苏棠"].LifeState != "DEAD" || len(saved.Facts) != 1 {
		t.Fatalf("next chapter lost imported state: %+v %v", saved, err)
	}
	visible := projectNarrativeLedger(saved, 12, "")
	corrected := mergeAuthorLedgerOverride(saved, visible, visible, 11, content)
	stateJSON, _ = json.Marshal(projectNarrativeLedger(corrected, 12, ""))
	archiveJSON, _ = json.Marshal(corrected)
	if err := s.SaveStoryMemoryOverride(1, 11, string(stateJSON), string(archiveJSON), 0); err != nil {
		t.Fatal(err)
	}
	status, err := s.StoryMemoryStatus(1, 12)
	if err != nil || status.ValidThrough != 11 {
		t.Fatalf("author correction invalidated imported prefix: %+v %v", status, err)
	}
}

func TestGraphMigrationAPISeparatesCoveredHistoryFromUnsyncedSuffix(t *testing.T) {
	s := ledgerTestServices(t)
	if err := s.DB.Exec("ALTER TABLE novels ADD COLUMN created_by BIGINT DEFAULT 1").Error; err != nil {
		t.Fatal(err)
	}
	s.Schema.MarkColumnExists("novels", "created_by")
	if err := s.DB.Exec("CREATE TABLE graph_character_state (id BIGINT PRIMARY KEY, novel_id BIGINT, character_name VARCHAR(100), location TEXT, alive TINYINT, last_updated_chapter INT)").Error; err != nil {
		t.Fatal(err)
	}
	s.Schema.MarkTableExists("graph_character_state")
	if err := s.DB.Exec("INSERT INTO graph_character_state VALUES (1,1,'苏棠','渡口',1,3)").Error; err != nil {
		t.Fatal(err)
	}
	for number := 1; number <= 4; number++ {
		if err := s.DB.Table("chapters").Create(map[string]any{"id": number, "novel_id": 1, "chapter_number": number, "title": "渡口", "content": "苏棠的故事。"}).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := s.EnsureStoryMemorySchema(); err != nil {
		t.Fatal(err)
	}
	h := &CompatHandler{services: s}
	read := func(query string) map[string]any {
		t.Helper()
		recorder := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(recorder)
		ctx.Request = httptest.NewRequest("GET", "/agentic/narrative-ledger/1"+query, nil)
		ctx.Params = gin.Params{{Key: "novelId", Value: "1"}}
		ctx.Set("userID", int64(1))
		h.GetNarrativeLedger(ctx)
		var result map[string]any
		if recorder.Code != 200 || json.Unmarshal(recorder.Body.Bytes(), &result) != nil {
			t.Fatalf("read ledger: %d %s", recorder.Code, recorder.Body.String())
		}
		return result
	}
	history := read("?chapterNumber=1")
	if history["memoryState"] != "legacy" || history["legacyThrough"] != float64(3) || history["ledger"] != nil || !strings.Contains(history["memoryError"].(string), "无需重新同步") {
		t.Fatalf("history looks like a failed migration: %+v", history)
	}
	checkpoint := read("?chapterNumber=3")
	if checkpoint["memoryState"] != "ready" || checkpoint["ledger"] == nil || checkpoint["graphMigration"].(map[string]any)["status"] != "migrated" {
		t.Fatalf("migrated checkpoint unavailable: %+v", checkpoint)
	}
	latest := read("")
	if latest["currentChapter"] != float64(4) || latest["memoryState"] == "ready" || latest["validThrough"] != float64(3) {
		t.Fatalf("new prose was falsely covered by old graph: %+v", latest)
	}
	var jobs int64
	s.DB.Table("chapter_memory_jobs").Count(&jobs)
	if jobs != 3 {
		t.Fatal("reading panel triggered extraction")
	}
}
