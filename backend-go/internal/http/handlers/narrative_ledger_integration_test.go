package handlers

import (
	"context"
	"encoding/json"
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
	"novel-backend-go/internal/service"
)

func TestGeneratedHeadingIsSavedBeforeMemoryAndReloadDoesNotInvalidate(t *testing.T) {
	s := ledgerTestServices(t)
	h := &CompatHandler{services: s}
	const body = "秦烈将玉佩交给苏棠。"
	// Cover both creating a new chapter and replacing an existing draft.
	for _, raw := range []string{"第1章：渡口\n\n" + body, "第一章 渡口\r\n\r\n" + body} {
		saved, err := h.saveAgenticGeneratedChapter(1, 1, raw, "", "")
		if err != nil || saved.Content != body || saved.Title != "渡口" {
			t.Fatalf("generated heading not canonicalized before save: %+v, %v", saved, err)
		}
		previous, err := h.readStoryArchive(1, 1)
		if err != nil {
			t.Fatal(err)
		}
		archive, err := reduceNarrativeLedgerResult(previous, extractionTestJSON(body, "苏棠"), 1, saved.Title, saved.Content)
		if err != nil {
			t.Fatal(err)
		}
		attempt, err := s.ClaimStoryMemoryIfNeeded(1, 1, saved.Content)
		if err != nil {
			t.Fatal(err)
		}
		if attempt > 0 {
			archiveJSON, _ := json.Marshal(archive)
			snapshotJSON, _ := json.Marshal(projectNarrativeLedger(archive, 2, ""))
			if err := s.CommitStoryMemory(1, 1, saved.Content, string(snapshotJSON), string(archiveJSON), archive.ChapterSummary, 0, attempt); err != nil {
				t.Fatal(err)
			}
		}
		// Editor refresh reads the authoritative body without a second rewrite.
		loaded, err := s.Chapter.GetByID(saved.ID)
		if err != nil || loaded.Content != body || loaded.Title != "渡口" {
			t.Fatalf("reload: %+v, %v", loaded, err)
		}
		if _, err := s.Chapter.Update(saved.ID, map[string]any{"content": loaded.Content}); err != nil {
			t.Fatal(err)
		}
		status, err := s.StoryMemoryStatus(1, 2)
		if err != nil || status.ValidThrough != 1 || status.PendingCount != 0 {
			t.Fatalf("refresh invalidated memory: %+v, %v", status, err)
		}
	}
	if _, err := h.saveAgenticGeneratedChapter(1, 2, "第2章：空标题", "", ""); err == nil {
		t.Fatal("heading-only output persisted")
	}
	saved, err := s.Chapter.ListByNovel(1, false)
	if err != nil || len(saved) != 1 {
		t.Fatalf("unexpected chapters: %+v, %v", saved, err)
	}
	if _, err := s.Chapter.Update(saved[0].ID, map[string]any{"content": "秦烈没有交出玉佩，反而将它卖给了敌人。"}); err != nil {
		t.Fatal(err)
	}
	status, err := s.StoryMemoryStatus(1, 2)
	if err != nil || status.PendingCount != 0 || requireReadyStoryMemory(status) != nil {
		t.Fatalf("manual edit blocked writing: %+v, %v", status, err)
	}
	prepared, err := h.buildStoryContext(1, 2, "writing", nil)
	if err != nil || prepared == nil || prepared.Memory.PendingCount != 0 {
		t.Fatalf("manual edit could not continue writing: %+v, %v", prepared, err)
	}
	// AI regeneration remains a new story draft and must refresh its ledger.
	revision, err := service.StoryMemoryRevision(s.DB, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.saveAgenticGeneratedChapter(1, 1, "第1章 渡口\n\n秦烈把玉佩藏在了渡口。", revision, service.ContentHash("秦烈没有交出玉佩，反而将它卖给了敌人。")); err != nil {
		t.Fatal(err)
	}
	status, err = s.StoryMemoryStatus(1, 2)
	if err != nil || status.PendingFrom != 1 || requireReadyStoryMemory(status) == nil {
		t.Fatalf("AI regeneration failed to invalidate: %+v, %v", status, err)
	}
}

func TestLedgerFirstChapterRegenerationReplacesItsOwnArchive(t *testing.T) {
	s := ledgerTestServices(t)
	h := &CompatHandler{services: s}
	if err := s.DB.Table("chapters").Create(map[string]any{"id": 1, "novel_id": 1, "chapter_number": 1, "title": "渡口", "content": "初稿"}).Error; err != nil {
		t.Fatal(err)
	}
	for _, holder := range []string{"苏棠", "张伯", "林川"} {
		content := "玉佩由" + holder + "持有。"
		if err := s.DB.Table("chapters").Where("id = 1").Update("content", content).Error; err != nil {
			t.Fatal(err)
		}
		attempt, err := s.ClaimStoryMemoryIfNeeded(1, 1, content)
		if err != nil || attempt == 0 {
			t.Fatalf("new prose did not claim new memory: %d, %v", attempt, err)
		}
		previous, err := h.readStoryArchive(1, 1)
		if err != nil || len(previous.Facts) != 0 {
			t.Fatalf("prior first-chapter draft leaked into history: %+v, %v", previous, err)
		}
		if ledger, _ := loadNarrativeLedgerRow(s.DB, s.Schema, 1, 1); ledger != nil {
			t.Fatal("snapshot reader reused the chapter being regenerated")
		}
		calls := 0
		archive, err := extractValidatedNarrativeLedger(context.Background(), previous, 1, "渡口", content, content, func(_ int, _ string) (string, error) {
			calls++
			if calls == 1 {
				return strings.Replace(extractionTestJSON(content, "路人"), `"scene":"PRESENT"`, `"scene":"INVALID"`, 1), nil
			}
			return extractionTestJSON(content, holder), nil
		})
		if err != nil {
			t.Fatal(err)
		}
		archiveJSON, _ := json.Marshal(archive)
		snapshotJSON, _ := json.Marshal(projectNarrativeLedger(archive, 2, ""))
		if err := s.CommitStoryMemory(1, 1, content, string(snapshotJSON), string(archiveJSON), archive.ChapterSummary, 0, attempt); err != nil {
			t.Fatal(err)
		}
		stored, err := h.readStoryArchive(1, 2)
		if err != nil || len(stored.Facts) != 1 || stored.Facts[0].Value != holder || stored.SourceHash != service.ContentHash(content) {
			t.Fatalf("new first-chapter archive retained old draft: %+v, %v", stored, err)
		}
	}
}

func TestLedgerExcerptDifferencesCommitWholeMemoryAndRemainRecallable(t *testing.T) {
	s := ledgerTestServices(t)
	h := &CompatHandler{services: s}
	previous := NarrativeLedger{Protagonist: ProtagonistLedger{Name: "秦烈"}}
	for number, content := range []string{"秦烈被骑兵围攻，玉佩仍由秦烈持有。", "三名精骑倒地。秦烈将玉佩交给苏棠。剩余骑兵掉头逃跑。"} {
		chapter := number + 1
		if err := s.DB.Table("chapters").Create(map[string]any{"id": chapter, "novel_id": 1, "chapter_number": chapter, "title": "巷战", "content": content}).Error; err != nil {
			t.Fatal(err)
		}
		item := ledgerTestChange("fact", "")
		item.Fact = &StoryFact{Entity: "玉佩", Kind: "持有者", Value: "秦烈"}
		crisis := ledgerTestChange("crisis", "秦烈被骑兵围攻！")
		crisis.Crisis = &LedgerCrisisChange{ID: "cavalry", Description: ledgerTestString("骑兵围攻"), Status: ledgerTestString("OPEN"), RelatedEntities: []string{"秦烈", "骑兵"}}
		if chapter == 2 {
			item.Evidence = "秦烈将玉佩交给苏棠！"
			item.Fact.Value = "苏棠"
			crisis.Evidence = "三名精骑倒地。……剩余骑兵掉头逃跑。"
			crisis.Crisis.Status = ledgerTestString("RESOLVED")
		}
		raw, _ := json.Marshal(LedgerDelta{SchemaVersion: 2, ChapterSummary: "巷战进展", Changes: []LedgerChange{item, crisis}})
		calls := 0
		archive, err := extractValidatedNarrativeLedger(context.Background(), previous, chapter, "巷战", content, content, func(_ int, _ string) (string, error) {
			calls++
			return string(raw), nil
		})
		if err != nil || calls != 1 {
			t.Fatalf("excerpt difference triggered correction: calls %d, %v", calls, err)
		}
		attempt, err := s.ClaimStoryMemoryIfNeeded(1, chapter, content)
		if err != nil || attempt == 0 {
			t.Fatalf("claim failed: %d, %v", attempt, err)
		}
		archiveJSON, _ := json.Marshal(archive)
		snapshotJSON, _ := json.Marshal(projectNarrativeLedger(archive, chapter+1, ""))
		if err := s.CommitStoryMemory(1, chapter, content, string(snapshotJSON), string(archiveJSON), archive.ChapterSummary, 0, attempt); err != nil {
			t.Fatal(err)
		}
		status, err := s.StoryMemoryStatus(1, 0)
		if err != nil || status.ValidThrough != chapter || status.PendingCount != 0 || status.Chapters[chapter-1].LastError != "" {
			t.Fatalf("committed memory still reports a failure: %+v, %v", status, err)
		}
		stored, err := h.readStoryArchive(1, chapter+1)
		if err != nil || len(stored.Changes) != 2 || len(stored.Facts) != 1 || stored.Facts[0].Value != item.Fact.Value || stored.Facts[0].Evidence != item.Evidence || len(stored.Crises) != 1 || stored.Crises[0].Status != *crisis.Crisis.Status || stored.Crises[0].Evidence != crisis.Evidence || stored.SourceHash != service.ContentHash(content) {
			t.Fatalf("saved memory lost changes or excerpts: %+v, %v", stored, err)
		}
		rows, err := s.StoryRecallArchives(1, chapter+1)
		if err != nil {
			t.Fatal(err)
		}
		items := recallStoryItems(rows, "秦烈拿着玉佩，骑兵是否仍在围攻？")
		if len(items) < 2 {
			t.Fatalf("saved updates were excluded from later recall: %+v", items)
		}
		previous = stored
	}
}

// Same opt-in as the service integration suite; only disposable local DBs.
func ledgerTestServices(t *testing.T) *service.Services {
	t.Helper()
	if os.Getenv("STORY_MEMORY_INTEGRATION") != "1" {
		t.Skip("set STORY_MEMORY_INTEGRATION=1 for isolated local MySQL tests")
	}
	cwd, _ := os.Getwd()
	if err := os.Chdir(filepath.Join(cwd, "..", "..", "..")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(cwd) })
	t.Setenv("JWT_SECRET", "isolated-ledger-test-secret")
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
	name := fmt.Sprintf("codex_ledger_test_%d", time.Now().UnixNano())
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
	s := service.NewServices(db, cfg)
	s.EnsureNarrativeLedgerSchema()
	if err := s.EnsureStoryMemorySchema(); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO novels VALUES (1)").Error; err != nil {
		t.Fatal(err)
	}
	return s
}

func TestLedgerOverrideRetainsUnshownStateAndRejectsChangedProse(t *testing.T) {
	s := ledgerTestServices(t)
	content := "苏棠来到渡口，尚不知神磨。玉佩由林川持有。"
	archive := normalizeLedger(NarrativeLedger{SchemaVersion: 2, Complete: true, Protagonist: ProtagonistLedger{Name: "林川", HiddenCards: []string{"神磨"}}, Characters: map[string]CharacterLedger{"苏棠": {Aliases: []string{"青衣客"}, KnownTruth: "不知神磨", LifeState: "ALIVE", LastAppearedChapter: 1}}, Facts: []StoryFact{{Entity: "玉佩", Kind: "持有者", Value: "林川", Certainty: "explicit", SourceChapter: 1, Evidence: "玉佩由林川持有。"}}})
	for number := 1; number <= 2; number++ {
		if err := s.DB.Table("chapters").Create(map[string]any{"id": number, "novel_id": 1, "chapter_number": number, "title": "渡口", "content": content}).Error; err != nil {
			t.Fatal(err)
		}
		archive.SourceChapter, archive.SourceHash = number, service.ContentHash(content)
		snapshot := projectNarrativeLedger(archive, number+1, "")
		stateJSON, _ := json.Marshal(snapshot)
		archiveJSON, _ := json.Marshal(archive)
		attempt, err := s.ClaimStoryMemory(1, number, content)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.CommitStoryMemory(1, number, content, string(stateJSON), string(archiveJSON), "来到渡口。", 1, attempt); err != nil {
			t.Fatal(err)
		}
	}
	h := &CompatHandler{services: s}
	before, err := h.readStoryArchive(1, 2)
	if err != nil {
		t.Fatal(err)
	}
	visible := projectNarrativeLedger(before, 2, "")
	current := cloneNarrativeLedger(visible)
	current.Characters["苏棠"] = CharacterLedger{KnownTruth: "知晓神磨存在，不知完整功能", Status: "ACTIVE", LastAppearedChapter: 1}
	after := mergeAuthorLedgerOverride(before, visible, current, 1, content)
	stateJSON, _ := json.Marshal(projectNarrativeLedger(after, 2, ""))
	archiveJSON, _ := json.Marshal(after)
	if err := s.SaveStoryMemoryOverride(1, 1, string(stateJSON), string(archiveJSON), 1); err != nil {
		t.Fatal(err)
	}
	status, err := s.StoryMemoryStatus(1, 0)
	if err != nil || status.ValidThrough != 1 || status.PendingFrom != 2 || !status.Chapters[1].ReviewRequired {
		t.Fatalf("author correction did not invalidate descendants: %+v %v", status, err)
	}
	saved, err := h.readStoryArchive(1, 3)
	if err != nil || saved.Characters["苏棠"].ID != before.Characters["苏棠"].ID || len(saved.Characters["苏棠"].Aliases) != 1 || len(saved.Facts) != 1 || saved.Facts[0].Value != "林川" || len(saved.Protagonist.HiddenCards) != 1 {
		t.Fatalf("partial UI edit lost unshown canonical state: %+v %v", saved, err)
	}
	if err := s.DB.Table("chapters").Where("id = 1").Update("content", "苏棠已离开渡口，正文另有修改。").Error; err != nil {
		t.Fatal(err)
	}
	if err := s.SaveStoryMemoryOverride(1, 1, string(stateJSON), string(archiveJSON), 1); err == nil {
		t.Fatal("author correction prepared against old prose was rebound to new prose")
	}
}

func TestLedgerOutlineAndArchiveReadOnlyValidPrefix(t *testing.T) {
	s := ledgerTestServices(t)
	for number := 1; number <= 3; number++ {
		content := fmt.Sprintf("苏棠走到第%d处渡口。", number)
		if err := s.DB.Table("chapters").Create(map[string]any{"id": number, "novel_id": 1, "chapter_number": number, "title": "渡口", "content": content}).Error; err != nil {
			t.Fatal(err)
		}
		attempt, err := s.ClaimStoryMemory(1, number, content)
		if err != nil {
			t.Fatal(err)
		}
		state := fmt.Sprintf(`{"schemaVersion":2,"complete":true,"protagonist":{"name":"林川"},"characters":{},"volumeAnchors":["渡口%d已到达"]}`, number)
		if err := s.CommitStoryMemory(1, number, content, state, state, content, 1, attempt); err != nil {
			t.Fatal(err)
		}
	}
	ledger, chapter := loadNarrativeLedgerRow(s.DB, s.Schema, 1, 3)
	if ledger == nil || chapter != 2 {
		t.Fatalf("snapshot read crossed target chapter: got chapter %d, ledger %+v", chapter, ledger)
	}
	rows, err := s.StoryRecallArchives(1, 3)
	if err != nil || len(rows) != 1 || rows[0].ChapterNumber != 2 {
		t.Fatalf("v2 recall did not use latest checkpoint: %+v %v", rows, err)
	}
	// A text edit can precede durable invalidation; hash mismatch itself must
	// prevent any outline or recall reader from loading that stale prefix.
	if err := s.DB.Table("chapters").Where("id = 2").Update("content", "苏棠未到达第二处渡口。").Error; err != nil {
		t.Fatal(err)
	}
	ledger, chapter = loadNarrativeLedgerRow(s.DB, s.Schema, 1, 4)
	if ledger == nil || chapter != 1 {
		t.Fatalf("stale snapshot leaked through outline reader: %d", chapter)
	}
	outline := renderNarrativeLedgerForOutline(s.DB, s.Schema, 1, 4)
	if !strings.Contains(outline, "渡口1已到达") || strings.Contains(outline, "渡口2已到达") || strings.Contains(outline, "渡口3已到达") {
		t.Fatalf("outline leaked invalid history: %s", outline)
	}
	latest, err := s.LatestValidStoryArchive(1, 4)
	if err != nil || latest == nil || latest.ChapterNumber != 1 {
		t.Fatal("latest archive skipped hash/prefix validation")
	}
	if err := s.DB.Table("chapters").Where("id = 1").Update("content", "苏棠未到达第一处渡口。").Error; err != nil {
		t.Fatal(err)
	}
	if ledger, _ := loadNarrativeLedgerRow(s.DB, s.Schema, 1, 4); ledger != nil {
		t.Fatal("invalid entire prefix still produced outline memory")
	}
	if latest, err := s.LatestValidStoryArchive(1, 4); err != nil || latest != nil {
		t.Fatal("invalid entire prefix still produced recalled memory")
	}
}
