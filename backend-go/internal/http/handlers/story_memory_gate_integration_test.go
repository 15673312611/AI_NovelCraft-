package handlers

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"novel-backend-go/internal/service"
)

func TestStoryMemoryGateBlocksEveryUnreadyStateAndReopensAfterRepair(t *testing.T) {
	s := ledgerTestServices(t)
	if err := s.DB.Exec("ALTER TABLE novels ADD COLUMN created_by BIGINT DEFAULT 1").Error; err != nil {
		t.Fatal(err)
	}
	s.Schema.MarkColumnExists("novels", "created_by")
	h := &CompatHandler{services: s}
	volumeHandler := &VolumeHandler{services: s}
	for number, content := range []string{"玉佩由秦烈持有。", "秦烈将玉佩交给苏棠。", ""} {
		if err := s.DB.Table("chapters").Create(map[string]any{"id": number + 1, "novel_id": 1, "chapter_number": number + 1, "title": "玉佩", "content": content}).Error; err != nil {
			t.Fatal(err)
		}
	}
	commit := func(number int, content, holder string) {
		t.Helper()
		previous, err := h.readStoryArchive(1, number)
		if err != nil {
			t.Fatal(err)
		}
		archive, err := reduceNarrativeLedgerResult(previous, extractionTestJSON(content, holder), number, "玉佩", content)
		if err != nil {
			t.Fatal(err)
		}
		attempt, err := s.ClaimStoryMemoryIfNeeded(1, number, content)
		if err != nil || attempt == 0 {
			t.Fatalf("claim failed: %d, %v", attempt, err)
		}
		archiveJSON, _ := json.Marshal(archive)
		snapshotJSON, _ := json.Marshal(projectNarrativeLedger(archive, number+1, ""))
		if err := s.CommitStoryMemory(1, number, content, string(snapshotJSON), string(archiveJSON), archive.ChapterSummary, 0, attempt); err != nil {
			t.Fatal(err)
		}
	}
	commit(1, "玉佩由秦烈持有。", "秦烈")
	commit(2, "秦烈将玉佩交给苏棠。", "苏棠")
	volume := map[string]any{"novel_id": 1}
	for _, state := range []string{"pending", "failed", "running", "stale"} {
		if err := s.DB.Model(&service.ChapterMemoryJob{}).Where("novel_id = 1 AND chapter_number = 2").Updates(map[string]any{"state": state, "last_error": "同步尚未完成", "updated_at": time.Now()}).Error; err != nil {
			t.Fatal(err)
		}
		for _, task := range []string{"writing", "continuation", "editing", "review"} {
			prepared, err := h.buildStoryContext(1, 3, task, nil)
			if err == nil || prepared != nil || !strings.Contains(err.Error(), "第2章") || !strings.Contains(err.Error(), "暂停") {
				t.Fatalf("%s/%s bypassed pending memory: %+v, %v", state, task, prepared, err)
			}
		}
		if messages, err := volumeHandler.buildVolumeOutlineMessages(nil, volume, nil, nil, nil, 3, 7, 3, 7); err == nil || len(messages) > 0 || !strings.Contains(err.Error(), "第2章") {
			t.Fatalf("%s outline context used an older checkpoint: %+v, %v", state, messages, err)
		}
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest("POST", "/outlines", nil)
		if snapshot, err := volumeHandler.prepareOutlineInspirations(c, 1, 3, nil); err == nil || snapshot != nil || !strings.Contains(err.Error(), "章纲生成已暂停") {
			t.Fatalf("%s outline preparation bypassed a failed repair: %+v, %v", state, snapshot, err)
		}
	}
	if err := s.DB.Model(&service.ChapterMemoryJob{}).Where("novel_id = 1 AND chapter_number = 2").Updates(map[string]any{"state": "running", "updated_at": time.Now()}).Error; err != nil {
		t.Fatal(err)
	}
	for _, entry := range []string{"single", "batch", "continuation"} {
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest("POST", "/generation", nil)
		c.Set("userID", int64(1))
		if entry == "continuation" {
			c.Params = gin.Params{{Key: "novelId", Value: "1"}}
			// The failed current chapter itself must also block continuation.
			h.continueChapterStream(c, map[string]any{"chapterNumber": 2, "continuationMode": true})
		} else {
			count := 1
			if entry == "batch" {
				count = 2
			}
			h.agenticGenerateChaptersStream(c, map[string]any{"novelId": 1, "startChapter": 3, "count": count})
		}
		body := recorder.Body.String()
		if !strings.Contains(body, "event: error") || !strings.Contains(body, "故事记忆正在同步") || strings.Contains(body, "event: message") || strings.Contains(body, "event: complete") {
			t.Fatalf("%s generation bypassed its memory gate: %s", entry, body)
		}
	}
	// No provider is configured in this isolated fixture: repeated automatic
	// repair failures must never be mistaken for a successfully synchronized job.
	if err := s.DB.Model(&service.ChapterMemoryJob{}).Where("novel_id = 1 AND chapter_number = 2").Update("state", "failed").Error; err != nil {
		t.Fatal(err)
	}
	for attempt := 0; attempt < 2; attempt++ {
		if err := h.syncStoryMemoryBefore(context.Background(), 1, 1, 3, "", nil); err == nil {
			t.Fatal("failed repair incorrectly unlocked writing")
		}
		status, err := s.StoryMemoryStatus(1, 3)
		if err != nil || status.PendingFrom != 2 || requireReadyStoryMemory(status) == nil {
			t.Fatalf("failed repair lost its gate: %+v, %v", status, err)
		}
	}
	commit(2, "秦烈将玉佩交给苏棠。", "苏棠")
	if err := h.syncStoryMemoryBefore(context.Background(), 1, 1, 3, "", nil); err != nil {
		t.Fatalf("repaired memory did not reopen writing: %v", err)
	}
	prepared, err := h.buildStoryContext(1, 3, "writing", map[string]any{"chapterContent": "秦烈带着玉佩去见苏棠。"})
	if err != nil || prepared == nil || prepared.Memory.PendingFrom != 0 || len(prepared.Messages) == 0 {
		t.Fatalf("could not prepare writing after repair: %+v, %v", prepared, err)
	}
	raw, _ := json.Marshal(prepared.Messages)
	if !strings.Contains(string(raw), "玉佩（持有者）：苏棠") {
		t.Fatalf("writing did not receive the repaired fact: %s", raw)
	}
}

func TestGenerationIgnoresTargetAndLaterChapterMemory(t *testing.T) {
	s := ledgerTestServices(t)
	if err := s.DB.Exec("ALTER TABLE novels ADD COLUMN created_by BIGINT DEFAULT 1").Error; err != nil {
		t.Fatal(err)
	}
	s.Schema.MarkColumnExists("novels", "created_by")
	const prose = "秦烈拿到了玉佩。"
	for number := 1; number <= 3; number++ {
		if err := s.DB.Table("chapters").Create(map[string]any{"id": number, "novel_id": 1, "chapter_number": number, "content": prose}).Error; err != nil {
			t.Fatal(err)
		}
		if err := s.DB.Create(&service.ChapterMemoryJob{NovelID: 1, ChapterNumber: number, State: "running", SourceHash: service.ContentHash(prose), UpdatedAt: time.Now()}).Error; err != nil {
			t.Fatal(err)
		}
	}
	h := &CompatHandler{services: s}
	for number := 1; number <= 2; number++ {
		for _, state := range []string{"pending", "failed", "stale", "running", "empty"} {
			content := prose
			if state == "empty" {
				content = ""
			}
			if err := s.DB.Table("chapters").Where("chapter_number = ?", number).Update("content", content).Error; err != nil {
				t.Fatal(err)
			}
			if err := s.DB.Model(&service.ChapterMemoryJob{}).Where("novel_id = 1 AND chapter_number = ?", number).Update("state", state).Error; err != nil {
				t.Fatal(err)
			}
			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			c.Request = httptest.NewRequest("POST", "/generation", nil)
			c.Set("userID", int64(1))
			h.agenticGenerateChaptersStream(c, map[string]any{"novelId": 1, "startChapter": number, "count": 1})
			body := recorder.Body.String()
			// No provider is configured: reaching prose generation proves that
			// neither the target draft nor future chapters require extraction.
			if strings.Contains(body, "event: memory_required") || !strings.Contains(body, "AI创作中") {
				t.Fatalf("chapter %d/%s was gated by its own or later memory: %s", number, state, body)
			}
			var after string
			if err := s.DB.Table("chapters").Select("content").Where("chapter_number = ?", number).Scan(&after).Error; err != nil || after != content {
				t.Fatalf("unsuccessful generation changed prose: %q %v", after, err)
			}
		}
		// Rewriting chapter 2 still requires a valid checkpoint for chapter 1.
		if err := s.DB.Table("chapters").Where("chapter_number = ?", number).Update("content", prose).Error; err != nil {
			t.Fatal(err)
		}
		if err := s.DB.Model(&service.ChapterMemoryJob{}).Where("novel_id = 1 AND chapter_number >= ?", number).Update("state", "failed").Error; err != nil {
			t.Fatal(err)
		}
		attempt, err := s.ClaimStoryMemoryIfNeeded(1, number, prose)
		if err != nil || attempt == 0 {
			t.Fatalf("claim failed: %d %v", attempt, err)
		}
		const ledger = `{"schemaVersion":2,"complete":true,"protagonist":{"name":"秦烈"},"characters":{}}`
		if err := s.CommitStoryMemory(1, number, prose, ledger, ledger, "拿到玉佩", 0, attempt); err != nil {
			t.Fatal(err)
		}
	}
}

func TestLargeHistoryRequiresExplicitBoundedLedgerRepair(t *testing.T) {
	s := ledgerTestServices(t)
	for number := 1; number <= 300; number++ {
		if err := s.DB.Table("chapters").Create(map[string]any{"id": number, "novel_id": 1, "chapter_number": number, "content": "隔离测试：历史章节正文。"}).Error; err != nil {
			t.Fatal(err)
		}
	}
	h := &CompatHandler{services: s}
	err := h.syncStoryMemoryBatch(context.Background(), 1, 1, 0, "", nil, false, false)
	if err == nil || !strings.Contains(err.Error(), "300") || !strings.Contains(err.Error(), "尚未调用记忆模型") {
		t.Fatalf("large history could start automatic extraction: %v", err)
	}
	var jobs int64
	if err := s.DB.Model(&service.ChapterMemoryJob{}).Count(&jobs).Error; err != nil || jobs != 0 {
		t.Fatalf("started a model extraction for old prose: %d %v", jobs, err)
	}
	// There is no configured AI provider in this isolated database. Manual
	// repair must reach the first ledger job, rather than demand an old graph.
	err = h.syncStoryMemoryBatch(context.Background(), 1, 1, 0, "", nil, true, false)
	if err == nil || strings.Contains(err.Error(), "尚未调用记忆模型") || strings.Contains(err.Error(), "核查旧图谱") {
		t.Fatalf("manual repair did not reach the ledger extractor: %v", err)
	}
	if err := s.DB.Model(&service.ChapterMemoryJob{}).Count(&jobs).Error; err != nil || jobs != 1 {
		t.Fatalf("manual repair did not retain one retryable job: %d %v", jobs, err)
	}
}

func TestSyncImportsLargeGraphBeforePlanningAnyPaidWork(t *testing.T) {
	s := ledgerTestServices(t)
	if err := s.DB.Exec("CREATE TABLE graph_character_state (id BIGINT PRIMARY KEY, novel_id BIGINT, character_name VARCHAR(100), location TEXT, alive TINYINT, last_updated_chapter INT)").Error; err != nil {
		t.Fatal(err)
	}
	s.Schema.MarkTableExists("graph_character_state")
	if err := s.DB.Exec("INSERT INTO graph_character_state VALUES (1,1,'林川','渡口',1,300)").Error; err != nil {
		t.Fatal(err)
	}
	for number := 1; number <= 300; number++ {
		if err := s.DB.Table("chapters").Create(map[string]any{"id": number, "novel_id": 1, "chapter_number": number, "content": "隔离测试：历史章节正文。"}).Error; err != nil {
			t.Fatal(err)
		}
	}
	h := &CompatHandler{services: s}
	// No AI provider exists in this fixture. Success proves import happens
	// before any model work or the old three/five-chapter limits are applied.
	if err := h.syncStoryMemoryBefore(context.Background(), 1, 1, 301, "", nil); err != nil {
		t.Fatal(err)
	}
	status, err := s.StoryMemoryStatus(1, 301)
	if err != nil || status.ValidThrough != 300 || status.PendingCount != 0 {
		t.Fatalf("long graph did not reopen continuation: %+v %v", status, err)
	}
	var attempts int64
	if err := s.DB.Model(&service.ChapterMemoryJob{}).Select("COALESCE(SUM(attempt_count),0)").Scan(&attempts).Error; err != nil || attempts != 0 {
		t.Fatalf("migration consumed extraction attempts: %d %v", attempts, err)
	}
	// Reject a whole-history refresh before invalidation, so clicking an old
	// snapshot's rebuild button cannot destroy a usable migrated checkpoint.
	if err := s.DB.Exec("ALTER TABLE novels ADD COLUMN created_by BIGINT DEFAULT 1").Error; err != nil {
		t.Fatal(err)
	}
	s.Schema.MarkColumnExists("novels", "created_by")
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest("POST", "/memory/rebuild", strings.NewReader(`{"refreshChapter":1}`))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("userID", int64(1))
	c.Params = gin.Params{{Key: "novelId", Value: "1"}}
	h.RebuildStoryMemory(c)
	if recorder.Code != 409 || !strings.Contains(recorder.Body.String(), "已保留当前账本") {
		t.Fatalf("large refresh was not rejected: %d %s", recorder.Code, recorder.Body.String())
	}
	status, err = s.StoryMemoryStatus(1, 301)
	if err != nil || status.PendingCount != 0 || status.ValidThrough != 300 {
		t.Fatalf("rejected refresh invalidated a usable graph checkpoint: %+v %v", status, err)
	}
}

func TestFreeGraphMigrationEndpointRepairsStaleHistoryWithoutModel(t *testing.T) {
	s := ledgerTestServices(t)
	if err := s.DB.Exec("ALTER TABLE novels ADD COLUMN created_by BIGINT DEFAULT 1").Error; err != nil {
		t.Fatal(err)
	}
	s.Schema.MarkColumnExists("novels", "created_by")
	if err := s.DB.Exec("CREATE TABLE graph_character_state (id BIGINT PRIMARY KEY, novel_id BIGINT, character_name VARCHAR(100), location TEXT, alive TINYINT, last_updated_chapter INT)").Error; err != nil {
		t.Fatal(err)
	}
	s.Schema.MarkTableExists("graph_character_state")
	if err := s.DB.Exec("INSERT INTO graph_character_state VALUES (1,1,'林川','渡口',1,34)").Error; err != nil {
		t.Fatal(err)
	}
	const prose = "林川的隔离测试正文。"
	const ledger = `{"schemaVersion":2,"complete":true,"protagonist":{"name":"林川"},"characters":{}}`
	for number := 1; number <= 34; number++ {
		if err := s.DB.Table("chapters").Create(map[string]any{"id": number, "novel_id": 1, "chapter_number": number, "content": prose}).Error; err != nil {
			t.Fatal(err)
		}
		if number <= 9 {
			attempt, err := s.ClaimStoryMemoryIfNeeded(1, number, prose)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.CommitStoryMemory(1, number, prose, ledger, ledger, "旧摘要", 0, attempt); err != nil {
				t.Fatal(err)
			}
		} else if err := s.DB.Create(&service.ChapterMemoryJob{NovelID: 1, ChapterNumber: number, State: "stale", SourceHash: service.ContentHash("之前的正文"), ReviewRequired: true, LastError: "正文版本已经变化"}).Error; err != nil {
			t.Fatal(err)
		}
	}
	before, err := s.StoryMemoryStatus(1, 0)
	if err != nil || before.ValidThrough != 9 || before.PendingCount != 25 {
		t.Fatalf("did not reproduce reported ledger gap: %+v %v", before, err)
	}
	h := &CompatHandler{services: s}
	request := func(user int64) *httptest.ResponseRecorder {
		t.Helper()
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest("POST", "/memory/migrate", strings.NewReader(`{"beforeChapter":0}`))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Set("userID", user)
		c.Params = gin.Params{{Key: "novelId", Value: "1"}}
		h.MigrateLegacyGraphMemory(c)
		return recorder
	}
	if recorder := request(2); recorder.Code != 403 {
		t.Fatalf("non-owner could migrate another novel: %d %s", recorder.Code, recorder.Body.String())
	}
	// No provider is configured. Both initial import and repeated page entry
	// must succeed without reaching any AI extraction path.
	for round := 0; round < 2; round++ {
		recorder := request(1)
		var status service.StoryMemoryStatus
		if recorder.Code != 200 || json.Unmarshal(recorder.Body.Bytes(), &status) != nil || status.ValidThrough != 34 || status.PendingCount != 0 || requireReadyStoryMemory(status) != nil {
			t.Fatalf("free page-entry migration failed: %d %s", recorder.Code, recorder.Body.String())
		}
	}
	prepared, err := h.buildStoryContext(1, 35, "writing", nil)
	if err != nil || prepared == nil || prepared.Memory.PendingCount != 0 || len(prepared.Messages) == 0 {
		t.Fatalf("next chapter still blocked after graph recovery: %+v %v", prepared, err)
	}
	var attempts, archives int64
	if err := s.DB.Model(&service.ChapterMemoryJob{}).Select("COALESCE(SUM(attempt_count),0)").Scan(&attempts).Error; err != nil || attempts != 9 {
		t.Fatalf("free migration re-extracted history: %d %v", attempts, err)
	}
	if err := s.DB.Model(&service.StoryMemoryArchive{}).Count(&archives).Error; err != nil || archives != 10 {
		t.Fatalf("lost early ledgers or duplicated checkpoint: %d %v", archives, err)
	}
	// The free endpoint never extracts a new suffix outside the graph.
	if err := s.DB.Table("chapters").Create(map[string]any{"id": 35, "novel_id": 1, "chapter_number": 35, "content": prose}).Error; err != nil {
		t.Fatal(err)
	}
	recorder := request(1)
	var suffix service.StoryMemoryStatus
	if recorder.Code != 200 || json.Unmarshal(recorder.Body.Bytes(), &suffix) != nil || suffix.PendingFrom != 35 || suffix.PendingCount != 1 {
		t.Fatalf("free migration certified uncovered prose: %d %s", recorder.Code, recorder.Body.String())
	}
	var suffixJobs int64
	if err := s.DB.Model(&service.ChapterMemoryJob{}).Where("chapter_number = 35").Count(&suffixJobs).Error; err != nil || suffixJobs != 0 {
		t.Fatalf("page entry started paid suffix extraction: %d %v", suffixJobs, err)
	}
}
