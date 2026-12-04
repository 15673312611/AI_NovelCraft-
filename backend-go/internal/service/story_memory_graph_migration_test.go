package service

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

func graphMigrationFixture() legacyGraphData {
	return legacyGraphData{
		"graph_character_state": {
			{"id": 1, "character_name": "林川", "alive": []byte("1"), "location": "渡口", "realm": "筑基", "social_status": "医师", "secrets": `["隐瞒师承"]`, "inventory": `["玉佩"]`, "last_updated_chapter": 3},
			{"id": 2, "character_name": "张伯", "alive": int64(0), "last_updated_chapter": 2},
			{"id": 3, "character_name": "苏棠", "last_updated_chapter": 1},
		},
		"graph_relationship_state": {{"id": 1, "character_a": "林川", "character_b": "苏棠", "type": "盟友", "description": "共同护送玉佩", "last_updated_chapter": 3}},
		"graph_open_quest":         {{"id": 1, "quest_id": "q1", "description": "追兵已退", "status": "RESOLVED", "introduced_chapter": 1, "resolved_chapter": 3}},
		"graph_foreshadowing":      {{"id": 1, "foreshadow_id": "s1", "content": "玉佩来历", "status": "REVEALED", "introduced_chapter": 1, "resolved_chapter": 3, "planned_reveal_chapter": 200}},
		"graph_event":              {{"id": 1, "event_id": "e1", "chapter_number": 3, "summary": "众人抵达渡口"}},
		"graph_world_rule": {
			{"id": 1, "rule_id": "r1", "name": "疗伤代价", "content": "消耗灵力", "introduced_at": 1},
			{"id": 2, "rule_id": "r2", "name": "未来计划", "content": "未来飞升", "introduced_at": 1, "applicable_chapter": 100},
		},
	}
}

func TestGraphConversionPreservesStateWithoutInventingKnowledgeOrAppearance(t *testing.T) {
	data := graphMigrationFixture()
	converted := legacyGraphLedger(data, "林川", 3, "hash")
	encoded, err := json.Marshal(converted.ledger)
	if err != nil || !converted.usable {
		t.Fatalf("conversion failed: %v", err)
	}
	var got struct {
		SchemaVersion int  `json:"schemaVersion"`
		Complete      bool `json:"complete"`
		Protagonist   struct {
			Name, PublicIdentity string
			HiddenCards          []string
		}
		Characters map[string]struct {
			LifeState           string
			LastAppearedChapter int
			KnownTruth          string
		}
		Facts []struct {
			Entity, Kind, Value, Certainty, Perspective, Evidence string
			Aliases                                               []string
		}
		Crises   []struct{ Status string }
		SeedBank []struct{ Status string }
	}
	if err := json.Unmarshal(encoded, &got); err != nil {
		t.Fatal(err)
	}
	if got.SchemaVersion != 2 || !got.Complete || got.Protagonist.Name != "林川" || got.Protagonist.PublicIdentity != "医师" {
		t.Fatalf("invalid checkpoint: %s", encoded)
	}
	if got.Characters["张伯"].LifeState != "DEAD" || got.Characters["苏棠"].LifeState != "UNKNOWN" {
		t.Fatal("life states lost or invented")
	}
	for _, char := range got.Characters {
		if char.LastAppearedChapter != 0 {
			t.Fatal("update chapter became a real appearance")
		}
	}
	if len(got.Protagonist.HiddenCards) != 0 || strings.Contains(got.Characters["苏棠"].KnownTruth, "隐瞒师承") {
		t.Fatal("secret ownership became public knowledge")
	}
	if got.Crises[0].Status != "RESOLVED" || got.SeedBank[0].Status != "RESOLVED" {
		t.Fatal("resolved work was reopened")
	}
	relationships := 0
	for _, fact := range got.Facts {
		if fact.Certainty != "inferred" || fact.Perspective == "" || !strings.HasPrefix(fact.Evidence, "旧图谱迁移：") {
			t.Fatal("migration fabricated verified prose evidence")
		}
		if strings.HasPrefix(fact.Kind, "关系:") {
			relationships++
			if len(fact.Aliases) > 0 {
				t.Fatal("relationship partner became a character alias")
			}
		}
	}
	if relationships != 2 || strings.Contains(string(encoded), "未来飞升") || !strings.Contains(string(encoded), "玉佩") {
		t.Fatalf("lost facts or imported future plan: %s", encoded)
	}
	if graphRecordChapter(data["graph_foreshadowing"][0]) != 3 {
		t.Fatal("planned reveal became migration boundary")
	}
}

func prepareGraphMigration(t *testing.T) *Services {
	t.Helper()
	s := memoryTestServices(t)
	statements := []string{
		"CREATE TABLE graph_character_state (id BIGINT PRIMARY KEY, novel_id BIGINT, character_name VARCHAR(100), alive TINYINT, location TEXT, realm TEXT, last_updated_chapter INT)",
		"CREATE TABLE graph_relationship_state (id BIGINT PRIMARY KEY, novel_id BIGINT, character_a VARCHAR(100), character_b VARCHAR(100), type TEXT, description TEXT, last_updated_chapter INT)",
		"CREATE TABLE graph_open_quest (id BIGINT PRIMARY KEY, novel_id BIGINT, quest_id VARCHAR(100), description TEXT, status VARCHAR(20), introduced_chapter INT, resolved_chapter INT)",
		"CREATE TABLE graph_foreshadowing (id BIGINT PRIMARY KEY, novel_id BIGINT, foreshadow_id VARCHAR(100), content TEXT, status VARCHAR(20), introduced_chapter INT, resolved_chapter INT, planned_reveal_chapter INT)",
		"CREATE TABLE graph_event (id BIGINT PRIMARY KEY, novel_id BIGINT, event_id VARCHAR(100), chapter_number INT, summary TEXT)",
		"CREATE TABLE graph_world_rule (id BIGINT PRIMARY KEY, novel_id BIGINT, rule_id VARCHAR(100), name TEXT, content TEXT, introduced_at INT, applicable_chapter INT)",
	}
	for _, statement := range statements {
		if err := s.DB.Exec(statement).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, table := range legacyGraphTables {
		s.Schema.MarkTableExists(table)
	}
	for n := 1; n <= 4; n++ {
		if err := s.DB.Table("chapters").Create(map[string]any{"id": n, "novel_id": 1, "chapter_number": n, "title": "旧章", "content": strings.Repeat("旧章正文。", n)}).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := s.DB.Table("graph_character_state").Create(map[string]any{"id": 1, "novel_id": 1, "character_name": "林川", "alive": 1, "location": "渡口", "realm": "筑基", "last_updated_chapter": 3}).Error; err != nil {
		t.Fatal(err)
	}
	return s
}

func TestGraphMigrationResumesWithoutPaidExtractionAndNeverReplaysOnRestart(t *testing.T) {
	s := prepareGraphMigration(t)
	if err := s.EnsureStoryMemorySchema(); err != nil {
		t.Fatal(err)
	}
	status, err := s.StoryMemoryStatus(1, 4)
	if err != nil || status.ValidThrough != 3 || status.PendingCount != 0 {
		t.Fatalf("cannot continue at chapter 4: %+v %v", status, err)
	}
	var archives []StoryMemoryArchive
	if err := s.DB.Find(&archives).Error; err != nil || len(archives) != 1 || archives[0].ChapterNumber != 3 {
		t.Fatalf("invented historical checkpoints: %+v %v", archives, err)
	}
	rows, err := s.StoryRecallArchives(1, 4)
	if err != nil || len(rows) != 1 {
		t.Fatalf("checkpoint not recalled: %v", err)
	}
	rows, err = s.StoryRecallArchives(1, 3)
	if err != nil || len(rows) != 0 {
		t.Fatalf("future state leaked into earlier chapter: %+v %v", rows, err)
	}
	var jobs []ChapterMemoryJob
	if err := s.DB.Find(&jobs).Error; err != nil || len(jobs) != 3 {
		t.Fatalf("bad coverage: %+v %v", jobs, err)
	}
	for _, job := range jobs {
		if job.AttemptCount != 0 || job.LegacyThrough != 3 {
			t.Fatal("migration was charged or lost coverage")
		}
	}
	attempt, err := s.ClaimStoryMemoryIfNeeded(1, 4, strings.Repeat("旧章正文。", 4))
	if err != nil || attempt != 1 {
		t.Fatalf("next chapter blocked: %d %v", attempt, err)
	}
	if err := s.EnsureStoryMemorySchema(); err != nil {
		t.Fatal(err)
	}
	var count int64
	s.DB.Model(&StoryMemoryArchive{}).Count(&count)
	if count != 1 {
		t.Fatal("restart duplicated the import")
	}
	// A small punctuation edit can reuse ordinary memory, but an imported prefix
	// has no per-chapter archive and must invalidate its checkpoint.
	if err := InvalidateStoryMemory(s.DB, 1, 2); err != nil {
		t.Fatal(err)
	}
	if err := s.EnsureStoryMemorySchema(); err != nil {
		t.Fatal(err)
	}
	status, err = s.StoryMemoryStatus(1, 4)
	if err != nil || status.PendingFrom != 1 {
		t.Fatalf("prefix edit reused future state or restart resurrected it: %+v %v", status, err)
	}
	rows, err = s.StoryRecallArchives(1, 4)
	if err != nil || len(rows) != 0 {
		t.Fatal("invalid import was still recalled")
	}
}

func TestGraphMigrationIncludesOneAndTwoChapterBooks(t *testing.T) {
	for _, through := range []int{1, 2} {
		t.Run(fmt.Sprintf("through%d", through), func(t *testing.T) {
			s := prepareGraphMigration(t)
			if err := s.DB.Table("chapters").Where("chapter_number > ?", through).Delete(map[string]any{}).Error; err != nil {
				t.Fatal(err)
			}
			if err := s.DB.Table("graph_character_state").Where("id = 1").Update("last_updated_chapter", through).Error; err != nil {
				t.Fatal(err)
			}
			if err := s.EnsureStoryMemorySchema(); err != nil {
				t.Fatal(err)
			}
			status, err := s.StoryMemoryStatus(1, through+1)
			if err != nil || status.PendingCount != 0 || status.ValidThrough != through || status.GraphMigration == nil || status.GraphMigration.Status != "migrated" {
				t.Fatalf("short book was not imported: %+v %v", status, err)
			}
			for _, chapter := range status.Chapters {
				if chapter.LegacyThrough != through {
					t.Fatalf("missing prefix coverage: %+v", chapter)
				}
			}
			var paidAttempts int64
			if err := s.DB.Model(&ChapterMemoryJob{}).Select("COALESCE(SUM(attempt_count),0)").Scan(&paidAttempts).Error; err != nil || paidAttempts != 0 {
				t.Fatalf("migration called extraction: %d %v", paidAttempts, err)
			}
		})
	}
}

func TestLongBookGraphImportPreservesEarlyLedgersWithoutPaidRebuild(t *testing.T) {
	for _, partial := range []bool{false, true} {
		t.Run(fmt.Sprintf("partial=%v", partial), func(t *testing.T) {
			s := prepareGraphMigration(t)
			for number := 5; number <= 301; number++ {
				if err := s.DB.Table("chapters").Create(map[string]any{"id": number, "novel_id": 1, "chapter_number": number, "content": fmt.Sprintf("隔离测试：林川的第%d章故事。", number)}).Error; err != nil {
					t.Fatal(err)
				}
			}
			if err := s.DB.Table("graph_character_state").Where("id = 1").Update("last_updated_chapter", 300).Error; err != nil {
				t.Fatal(err)
			}
			if err := s.DB.Exec("ALTER TABLE graph_character_state ADD updated_at DATETIME").Error; err != nil {
				t.Fatal(err)
			}
			if err := s.DB.Table("graph_character_state").Where("id = 1").Update("updated_at", time.Now().Add(-time.Hour)).Error; err != nil {
				t.Fatal(err)
			}
			if _, err := s.Chapter.Update(136, map[string]any{"title": "第136章标题已保存"}); err != nil {
				t.Fatal(err)
			}
			const earlyLedger = `{"schemaVersion":2,"complete":true,"protagonist":{"name":"林川","publicIdentity":"早期账本"},"characters":{}}`
			if partial {
				for number := 1; number <= 2; number++ {
					content := strings.Repeat("旧章正文。", number)
					attempt, err := s.ClaimStoryMemoryIfNeeded(1, number, content)
					if err != nil {
						t.Fatal(err)
					}
					if err := s.CommitStoryMemory(1, number, content, earlyLedger, earlyLedger, "早期摘要", 0, attempt); err != nil {
						t.Fatal(err)
					}
				}
				if err := s.DB.Create(&LegacyGraphMigration{NovelID: 1, Status: "skipped", Code: "EXISTING_LEDGER", UpdatedAt: time.Now()}).Error; err != nil {
					t.Fatal(err)
				}
			} else if err := s.DB.Create(&LegacyGraphMigration{NovelID: 1, Status: "skipped", Code: "PROSE_NEWER_THAN_GRAPH", ThroughChapter: 300, Message: "第136章的保存时间晚于旧图谱", UpdatedAt: time.Now()}).Error; err != nil {
				t.Fatal(err)
			}
			if err := s.EnsureStoryMemorySchema(); err != nil {
				t.Fatal(err)
			}
			status, err := s.StoryMemoryStatus(1, 301)
			if err != nil || status.ValidThrough != 300 || status.PendingCount != 0 || status.GraphMigration == nil || status.GraphMigration.Status != "migrated" {
				t.Fatalf("300-chapter history was sent to rebuild: %+v %v", status, err)
			}
			all, err := s.StoryMemoryStatus(1, 0)
			if err != nil || all.PendingFrom != 301 || all.PendingCount != 1 {
				t.Fatalf("import certified an uncovered new chapter: %+v %v", all, err)
			}
			for round := 0; round < 2; round++ {
				if err := s.TryMigrateLegacyGraph(1); err != nil {
					t.Fatal(err)
				}
			}
			var count, attempts int64
			if err := s.DB.Model(&StoryMemoryArchive{}).Count(&count).Error; err != nil {
				t.Fatal(err)
			}
			if err := s.DB.Model(&ChapterMemoryJob{}).Select("COALESCE(SUM(attempt_count),0)").Scan(&attempts).Error; err != nil {
				t.Fatal(err)
			}
			wantArchives, wantAttempts := int64(1), int64(0)
			if partial {
				wantArchives, wantAttempts = 3, 2
				var original string
				if err := s.DB.Table("chapter_narrative_states").Select("state_json").Where("novel_id = 1 AND chapter_number = 1").Scan(&original).Error; err != nil || original != earlyLedger {
					t.Fatalf("overwrote an early ledger: %q %v", original, err)
				}
			}
			if count != wantArchives || attempts != wantAttempts {
				t.Fatalf("re-extracted or duplicated history: archives=%d attempts=%d", count, attempts)
			}
			archive, err := s.LatestValidStoryArchive(1, 301)
			if err != nil || archive == nil || archive.ChapterNumber != 300 || !strings.Contains(archive.StateJSON, "legacy_graph") {
				t.Fatalf("continuation did not use graph checkpoint: %+v %v", archive, err)
			}
		})
	}
}

func TestPartialGraphImportPreservesAuthorCorrections(t *testing.T) {
	s := prepareGraphMigration(t)
	const ledger = `{"protagonist":{"name":"作者确认的主角"},"characters":{}}`
	if err := s.SaveStoryMemoryOverride(1, 1, ledger, ledger, 0); err != nil {
		t.Fatal(err)
	}
	if err := s.EnsureStoryMemorySchema(); err != nil {
		t.Fatal(err)
	}
	var result LegacyGraphMigration
	if err := s.DB.First(&result, 1).Error; err != nil || result.Status != "skipped" || result.Code != "EXISTING_MEMORY_STATE" {
		t.Fatalf("author correction was superseded: %+v %v", result, err)
	}
	var count int64
	s.DB.Model(&StoryMemoryArchive{}).Count(&count)
	if count != 1 {
		t.Fatal("created graph checkpoint over an author correction")
	}
}

func TestGraphMigrationEarlierRewriteInvalidatesWholeImportedPrefix(t *testing.T) {
	s := prepareGraphMigration(t)
	if err := s.EnsureStoryMemorySchema(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ClaimStoryMemoryIfNeeded(1, 2, strings.Repeat("旧章正文。", 2)); err == nil {
		t.Fatal("historical extraction skipped the imported prefix")
	}
	attempt, err := s.ClaimStoryMemoryIfNeeded(1, 1, "旧章正文。")
	if err != nil || attempt != 1 {
		t.Fatalf("earlier chapter incorrectly skipped: %d %v", attempt, err)
	}
	status, err := s.StoryMemoryStatus(1, 4)
	if err != nil || status.PendingFrom != 1 || status.PendingCount != 3 {
		t.Fatalf("rewrite did not clear coverage: %+v %v", status, err)
	}
}

func TestGraphCheckpointAuthorCorrectionKeepsCoverage(t *testing.T) {
	s := prepareGraphMigration(t)
	if err := s.EnsureStoryMemorySchema(); err != nil {
		t.Fatal(err)
	}
	var archive StoryMemoryArchive
	if err := s.DB.First(&archive).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.SaveStoryMemoryOverride(1, 3, archive.StateJSON, archive.StateJSON, 0); err != nil {
		t.Fatal(err)
	}
	status, err := s.StoryMemoryStatus(1, 4)
	if err != nil || status.ValidThrough != 3 || status.PendingCount != 0 {
		t.Fatalf("checkpoint correction lost coverage: %+v %v", status, err)
	}
	historical, err := s.StoryMemoryStatus(1, 3)
	if err != nil || historical.PendingFrom != 1 {
		t.Fatal("checkpoint correction exposed later state to history")
	}
}

func TestGraphMigrationSaveTimestampDoesNotBlockStartupOrExplicitRetry(t *testing.T) {
	for _, entry := range []string{"startup", "sync"} {
		for _, save := range []string{"title", "summary", "same_content"} {
			t.Run(entry+"/"+save, func(t *testing.T) {
				s := prepareGraphMigration(t)
				if err := s.DB.Exec("ALTER TABLE graph_character_state ADD updated_at DATETIME").Error; err != nil {
					t.Fatal(err)
				}
				if err := s.DB.Table("graph_character_state").Where("id = 1").Update("updated_at", time.Now().Add(-time.Hour)).Error; err != nil {
					t.Fatal(err)
				}
				payload := map[string]any{"title": "重新保存标题"}
				switch save {
				case "summary":
					payload = map[string]any{"summary": "更新摘要"}
				case "same_content":
					payload = map[string]any{"content": strings.Repeat("旧章正文。", 2)}
				}
				if _, err := s.Chapter.Update(2, payload); err != nil {
					t.Fatal(err)
				}
				if err := s.DB.Create(&LegacyGraphMigration{NovelID: 1, Status: "skipped", Code: "PROSE_NEWER_THAN_GRAPH", ThroughChapter: 3, Message: "旧版本因保存时间跳过", UpdatedAt: time.Now()}).Error; err != nil {
					t.Fatal(err)
				}
				var err error
				if entry == "startup" {
					err = s.EnsureStoryMemorySchema()
				} else {
					err = s.TryMigrateLegacyGraph(1)
				}
				if err != nil {
					t.Fatal(err)
				}
				status, err := s.StoryMemoryStatus(1, 4)
				if err != nil || status.ValidThrough != 3 || status.PendingCount != 0 || status.GraphMigration == nil || status.GraphMigration.Status != "migrated" || !strings.Contains(status.GraphMigration.Message, "含第2章") {
					t.Fatalf("save timestamp still blocks import or lost diagnosis: %+v %v", status, err)
				}
				chapter, err := s.Chapter.GetByID(2)
				if err != nil || chapter.Content != strings.Repeat("旧章正文。", 2) {
					t.Fatalf("migration modified prose: %+v %v", chapter, err)
				}
				var attempts int64
				if err := s.DB.Model(&ChapterMemoryJob{}).Select("COALESCE(SUM(attempt_count),0)").Scan(&attempts).Error; err != nil || attempts != 0 {
					t.Fatalf("timestamp retry invoked extraction: %d %v", attempts, err)
				}
			})
		}
	}
}

func TestGraphMigrationHashMismatchRebuildsFromStart(t *testing.T) {
	s := prepareGraphMigration(t)
	if err := s.EnsureStoryMemorySchema(); err != nil {
		t.Fatal(err)
	}
	// A write may precede durable invalidation; hashes alone must revoke the
	// entire imported prefix so the planner starts at its first chapter.
	if err := s.DB.Table("chapters").Where("id = 2").Update("content", "第二章已经重写。").Error; err != nil {
		t.Fatal(err)
	}
	status, err := s.StoryMemoryStatus(1, 4)
	if err != nil || status.PendingFrom != 1 || status.ValidThrough != 0 {
		t.Fatalf("cannot reconstruct stale prefix: %+v %v", status, err)
	}
	if attempt, err := s.ClaimStoryMemoryIfNeeded(1, 1, "旧章正文。"); err != nil || attempt != 1 {
		t.Fatalf("rebuild blocked: %d %v", attempt, err)
	}
}

func TestGraphMigrationSkipsUnknownOrFutureBoundaries(t *testing.T) {
	for _, mode := range []string{"unknown", "future"} {
		t.Run(mode, func(t *testing.T) {
			s := prepareGraphMigration(t)
			switch mode {
			case "unknown":
				s.DB.Table("graph_character_state").Where("id = 1").Update("last_updated_chapter", 0)
			case "future":
				s.DB.Table("graph_character_state").Where("id = 1").Update("last_updated_chapter", 99)
			}
			if err := s.EnsureStoryMemorySchema(); err != nil {
				t.Fatal(err)
			}
			var count int64
			if err := s.DB.Model(&StoryMemoryArchive{}).Count(&count).Error; err != nil || count != 0 {
				t.Fatalf("unsafe migration: %d %v", count, err)
			}
		})
	}
}

func TestGraphMigrationAdoptsUnchangedProseAfterFailedFirstSync(t *testing.T) {
	for _, state := range []string{"failed", "pending"} {
		t.Run(state, func(t *testing.T) {
			s := prepareGraphMigration(t)
			job := ChapterMemoryJob{NovelID: 1, ChapterNumber: 1, State: state, SourceHash: ContentHash("旧章正文。"), SourceContent: "旧章正文。", AttemptCount: 2, LastError: "提取失败", UpdatedAt: time.Now()}
			if err := s.DB.Create(&job).Error; err != nil {
				t.Fatal(err)
			}
			if err := s.EnsureStoryMemorySchema(); err != nil {
				t.Fatal(err)
			}
			status, err := s.StoryMemoryStatus(1, 4)
			if err != nil || status.ValidThrough != 3 || status.PendingCount != 0 || status.GraphMigration == nil || status.GraphMigration.Status != "migrated" {
				t.Fatalf("failed first sync still blocks free import: %+v %v", status, err)
			}
			if err := s.DB.First(&job, job.ID).Error; err != nil {
				t.Fatal(err)
			}
			if job.State != "ready" || job.LegacyThrough != 3 || job.AttemptCount != 2 || job.LastError != "" {
				t.Fatalf("import lost attempts or retained failure: %+v", job)
			}
			var count int64
			s.DB.Model(&StoryMemoryArchive{}).Count(&count)
			if count != 1 {
				t.Fatalf("invented per-chapter archives: %d", count)
			}
			if err := s.EnsureStoryMemorySchema(); err != nil {
				t.Fatal(err)
			}
			s.DB.Model(&StoryMemoryArchive{}).Count(&count)
			if count != 1 {
				t.Fatal("restart duplicated migration")
			}
		})
	}
}

func TestGraphMigrationReplacesUnusableJobsInsteadOfBlockingFirstImport(t *testing.T) {
	cases := []struct {
		name, state, hash string
		review            bool
	}{
		{"interrupted", "running", ContentHash("旧章正文。"), false},
		{"stale", "stale", ContentHash("旧章正文。"), false},
		{"ready_without_ledger", "ready", ContentHash("旧章正文。"), false},
		{"edited", "failed", ContentHash("不同正文"), false},
		{"unknown_hash", "failed", "", false},
		{"review", "failed", ContentHash("旧章正文。"), true},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			s := prepareGraphMigration(t)
			job := ChapterMemoryJob{NovelID: 1, ChapterNumber: 1, State: test.state, SourceHash: test.hash, ReviewRequired: test.review, LastError: "原错误", AttemptCount: 2, UpdatedAt: time.Now().Add(-time.Hour)}
			if err := s.DB.Create(&job).Error; err != nil {
				t.Fatal(err)
			}
			if err := s.EnsureStoryMemorySchema(); err != nil {
				t.Fatal(err)
			}
			status, err := s.StoryMemoryStatus(1, 4)
			if err != nil || status.PendingCount != 0 || status.GraphMigration == nil || status.GraphMigration.Status != "migrated" {
				t.Fatalf("residual job blocked first graph import: %+v %v", status, err)
			}
			var stored ChapterMemoryJob
			if err := s.DB.First(&stored, job.ID).Error; err != nil {
				t.Fatal(err)
			}
			if stored.State != "ready" || stored.SourceHash != ContentHash("旧章正文。") || stored.LastError != "" || stored.ReviewRequired || stored.LegacyThrough != 3 || stored.AttemptCount != 2 {
				t.Fatalf("did not reset residual job without another extraction: %+v", stored)
			}
			var count int64
			s.DB.Model(&StoryMemoryArchive{}).Count(&count)
			if count != 1 {
				t.Fatal("did not create a single continuation checkpoint")
			}
		})
	}
}

func TestFirstGraphImportWaitsForLiveExtraction(t *testing.T) {
	s := prepareGraphMigration(t)
	job := ChapterMemoryJob{NovelID: 1, ChapterNumber: 1, State: "running", SourceHash: ContentHash("旧章正文。"), AttemptCount: 1, UpdatedAt: time.Now()}
	if err := s.DB.Create(&job).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.TryMigrateLegacyGraph(1); err != nil {
		t.Fatal(err)
	}
	var result LegacyGraphMigration
	if err := s.DB.First(&result, 1).Error; err != nil || result.Status != "skipped" || !strings.Contains(result.Message, "第1章账本正在同步") {
		t.Fatalf("did not explain live extraction: %+v %v", result, err)
	}
	var stored ChapterMemoryJob
	if err := s.DB.First(&stored, job.ID).Error; err != nil || stored.State != "running" || stored.AttemptCount != 1 {
		t.Fatalf("overwrote a live extraction: %+v %v", stored, err)
	}
}

func TestGraphImportRepairsChapter10Through34PreservingFirstNineLedgers(t *testing.T) {
	for _, entry := range []string{"startup", "sync"} {
		t.Run(entry, func(t *testing.T) {
			s := prepareGraphMigration(t)
			for number := 5; number <= 34; number++ {
				if err := s.DB.Table("chapters").Create(map[string]any{"id": number, "novel_id": 1, "chapter_number": number, "title": "隔离历史章节", "content": fmt.Sprintf("林川的第%d章正文。", number)}).Error; err != nil {
					t.Fatal(err)
				}
			}
			if err := s.DB.Table("graph_character_state").Where("id = 1").Update("last_updated_chapter", 34).Error; err != nil {
				t.Fatal(err)
			}
			const earlyLedger = `{"schemaVersion":2,"complete":true,"protagonist":{"name":"林川","publicIdentity":"历史有效账本"},"characters":{}}`
			for number := 1; number <= 9; number++ {
				chapter, err := s.Chapter.GetByID(int64(number))
				if err != nil {
					t.Fatal(err)
				}
				attempt, err := s.ClaimStoryMemoryIfNeeded(1, number, chapter.Content)
				if err != nil {
					t.Fatal(err)
				}
				if err := s.CommitStoryMemory(1, number, chapter.Content, earlyLedger, earlyLedger, "早期记忆", 0, attempt); err != nil {
					t.Fatal(err)
				}
			}
			// A previously accepted stylistic edit must also preserve its ledger.
			if _, err := s.Chapter.Update(2, map[string]any{"content": "旧章第二章的润色正文。", "storyMemoryEditMode": "style"}); err != nil {
				t.Fatal(err)
			}
			var beforeJobs []ChapterMemoryJob
			var beforeArchives []StoryMemoryArchive
			if err := s.DB.Order("chapter_number").Find(&beforeJobs).Error; err != nil {
				t.Fatal(err)
			}
			if err := s.DB.Order("chapter_number").Find(&beforeArchives).Error; err != nil {
				t.Fatal(err)
			}
			for number := 10; number <= 34; number++ {
				job := ChapterMemoryJob{NovelID: 1, ChapterNumber: number, State: "stale", SourceHash: ContentHash("之前同步的旧正文"), SourceContent: "之前同步的旧正文", AttemptCount: 2, ReviewRequired: true, LastError: "正文版本已经变化", RetryModel: "old-model"}
				if err := s.DB.Create(&job).Error; err != nil {
					t.Fatal(err)
				}
			}
			// Even an unusable endpoint snapshot/archive may be left by old sync.
			if err := s.DB.Table("chapter_narrative_states").Create(map[string]any{"novel_id": 1, "chapter_number": 34, "state_json": `{}`}).Error; err != nil {
				t.Fatal(err)
			}
			if err := s.DB.Create(&StoryMemoryArchive{NovelID: 1, ChapterNumber: 34, SourceHash: ContentHash("林川的第34章正文。"), StateJSON: `{}`}).Error; err != nil {
				t.Fatal(err)
			}
			if err := s.DB.Create(&LegacyGraphMigration{NovelID: 1, Status: "skipped", Code: "EXISTING_MEMORY_STATE", Message: "已有进行中、有效或失效的记忆任务，未覆盖当前记忆状态。"}).Error; err != nil {
				t.Fatal(err)
			}
			status, err := s.StoryMemoryStatus(1, 0)
			if err != nil || status.ValidThrough != 9 || status.PendingFrom != 10 || status.PendingCount != 25 {
				t.Fatalf("did not reproduce the reported screen: %+v %v", status, err)
			}
			if entry == "startup" {
				err = s.EnsureStoryMemorySchema()
			} else {
				err = s.TryMigrateLegacyGraph(1)
			}
			if err != nil {
				t.Fatal(err)
			}
			status, err = s.StoryMemoryStatus(1, 35)
			if err != nil || status.ValidThrough != 34 || status.PendingCount != 0 || status.GraphMigration == nil || status.GraphMigration.Status != "migrated" {
				t.Fatalf("graph failed to reopen chapter35: %+v %v", status, err)
			}
			var afterJobs []ChapterMemoryJob
			var afterArchives []StoryMemoryArchive
			if err := s.DB.Where("chapter_number <= 9").Order("chapter_number").Find(&afterJobs).Error; err != nil {
				t.Fatal(err)
			}
			if err := s.DB.Where("chapter_number <= 9").Order("chapter_number").Find(&afterArchives).Error; err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(beforeJobs, afterJobs) || !reflect.DeepEqual(beforeArchives, afterArchives) {
				t.Fatal("migration replaced a valid earlier ledger/job/archive")
			}
			var repaired []ChapterMemoryJob
			if err := s.DB.Where("chapter_number >= 10").Find(&repaired).Error; err != nil {
				t.Fatal(err)
			}
			for _, job := range repaired {
				if job.State != "ready" || job.LegacyThrough != 34 || job.ReviewRequired || job.LastError != "" || job.RetryModel != "" || job.AttemptCount != 2 || job.SourceHash != ContentHash(job.SourceContent) || job.AcceptedHash != job.SourceHash {
					t.Fatalf("did not adopt graph for residual job: %+v", job)
				}
			}
			archive, err := s.LatestValidStoryArchive(1, 35)
			if err != nil || archive == nil || archive.ChapterNumber != 34 || !strings.Contains(archive.StateJSON, "legacy_graph") {
				t.Fatalf("continuation cannot read migrated graph: %+v %v", archive, err)
			}
			if err := s.EnsureStoryMemorySchema(); err != nil {
				t.Fatal(err)
			}
			var count int64
			if err := s.DB.Model(&StoryMemoryArchive{}).Count(&count).Error; err != nil || count != 10 {
				t.Fatalf("restart duplicated migrated archive: %d %v", count, err)
			}
		})
	}
}

func TestGraphMigrationRecognizesEarlierReleaseWithoutResurrectingInvalidatedImport(t *testing.T) {
	s := prepareGraphMigration(t)
	if err := s.EnsureStoryMemorySchema(); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.Where("novel_id=1").Delete(&LegacyGraphMigration{}).Error; err != nil {
		t.Fatal(err)
	}
	if err := InvalidateStoryMemory(s.DB, 1, 2); err != nil {
		t.Fatal(err)
	}
	if err := s.EnsureStoryMemorySchema(); err != nil {
		t.Fatal(err)
	}
	status, err := s.StoryMemoryStatus(1, 4)
	if err != nil || status.PendingFrom != 1 || status.GraphMigration == nil || status.GraphMigration.Status != "migrated" {
		t.Fatalf("lost prior import or invalidation: %+v %v", status, err)
	}
	var archives int64
	s.DB.Model(&StoryMemoryArchive{}).Count(&archives)
	if archives != 1 {
		t.Fatal("duplicated prior import")
	}
}
