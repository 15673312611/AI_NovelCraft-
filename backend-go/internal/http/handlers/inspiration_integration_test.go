package handlers

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"
	"novel-backend-go/internal/service"
)

func inspirationTestServices(t *testing.T) *service.Services {
	t.Helper()
	s := ledgerTestServices(t) // isolated local MySQL; opt in with STORY_MEMORY_INTEGRATION=1
	if err := s.EnsureInspirationSchema(); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.Exec(`CREATE TABLE volume_chapter_outlines (id BIGINT AUTO_INCREMENT PRIMARY KEY, novel_id BIGINT, volume_id BIGINT, volume_number INT, chapter_in_volume INT, global_chapter_number INT, direction TEXT, key_plot_points TEXT, emotional_tone TEXT, foreshadow_action TEXT, foreshadow_detail TEXT, subplot TEXT, antagonism TEXT, status VARCHAR(30), created_at DATETIME(3), updated_at DATETIME(3), UNIQUE KEY novel_chapter (novel_id, global_chapter_number))`).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.DB.Table("chapters").Create(map[string]any{"id": 1, "novel_id": 1, "chapter_number": 1, "title": "信", "content": "他收起了信。"}).Error; err != nil {
		t.Fatal(err)
	}
	return s
}

func TestInspirationOutlineSaveAndRegenerationPersistPlansTogether(t *testing.T) {
	s := inspirationTestServices(t)
	if err := s.DB.Exec(`CREATE TABLE novel_volumes (id BIGINT PRIMARY KEY, novel_id BIGINT, volume_number INT, chapter_start INT, chapter_end INT, updated_at DATETIME(3))`).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.DB.Exec(`INSERT INTO novel_volumes VALUES (1, 1, 1, 1, 6, NOW())`).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.MutateInspiration(1, func(tx *gorm.DB, state *service.InspirationState) error {
		for _, expectation := range []string{"信的主人是谁？", "为什么没人追问信？"} {
			service.AddInspirationCandidates(state, 1, service.ContentHash("他收起了信。"), []service.InspirationCandidate{{Evidence: "他收起了信", Expectation: expectation, Possibilities: []string{"信是假的"}}})
		}
		for i := range state.Entries {
			state.Entries[i].Stage = "POOL"
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	h := &VolumeHandler{services: s}
	volume := map[string]any{"id": 1, "novel_id": 1, "volume_number": 1, "chapter_start": 1, "chapter_end": 6}
	for _, selectedID := range []int64{1, 2, 99} {
		before, _ := s.InspirationState(1)
		memoryRevision, err := service.StoryMemoryRevision(s.DB, 1, 2)
		if err != nil {
			t.Fatal(err)
		}
		snapshot := &inspirationOutlineSnapshot{Revision: before.Revision, MemoryRevision: memoryRevision, Entries: service.SelectInspirations(before, 2, 12, "信", false)}
		outlines := []map[string]any{{"chapterInVolume": 2, "direction": fmt.Sprintf("质问信的来源%d", selectedID), "inspirationUses": []map[string]any{{"id": selectedID, "action": "REVEAL", "detail": "当面对质信的来源"}}}}
		if err := appendOutlineInspirationDetails(outlines); err != nil {
			t.Fatal(err)
		}
		saved, err := h.persistGeneratedOutlineBatch(volume, outlines, 2, 6, snapshot)
		after, readErr := s.InspirationState(1)
		if readErr != nil {
			t.Fatal(readErr)
		}
		if selectedID == 99 {
			if err == nil || after.Revision != before.Revision || after.Plans[0].ID != 2 {
				t.Fatal("invalid plan did not roll back atomically")
			}
			var direction string
			s.DB.Table("volume_chapter_outlines").Where("novel_id = 1 AND global_chapter_number = 2").Pluck("direction", &direction)
			if service.ContentHash(direction) != after.Plans[0].OutlineHash {
				t.Fatal("failed plan changed saved outline")
			}
			continue
		}
		if err != nil || len(saved) != 1 || len(after.Plans) != 1 || after.Plans[0].ID != selectedID || after.Plans[0].OutlineHash != service.ContentHash(asString(saved[0]["direction"])) {
			t.Fatalf("outline and plan did not save together: %+v %v", after.Plans, err)
		}
		if after.Entry(selectedID).Status != "ACTIVE" || after.Entry(selectedID).Resolution != nil {
			t.Fatal("planned reveal was incorrectly treated as a prose payoff")
		}
		if selectedID == 2 && after.Entry(1).Status != "UNUSED" {
			t.Fatal("regeneration retained obsolete active status")
		}
	}
}

func TestInspirationAdminPromptsSeedAndHonorEditedDefaults(t *testing.T) {
	s := inspirationTestServices(t)
	if err := s.DB.Exec(`CREATE TABLE prompt_templates (id BIGINT AUTO_INCREMENT PRIMARY KEY, name TEXT, content LONGTEXT, type VARCHAR(20), user_id BIGINT NULL, category VARCHAR(100), description TEXT, prompt_key VARCHAR(128) NULL, variables TEXT, is_active BOOL, is_default BOOL, sort_order INT, usage_count INT, created_time DATETIME, updated_time DATETIME)`).Error; err != nil {
		t.Fatal(err)
	}
	s.Schema.MarkTableExists("prompt_templates")
	if err := s.DB.Table("prompt_templates").Create(map[string]any{"name": "自定义重读", "content": "后台设定的读者风格", "type": "official", "category": "inspiration_read", "is_active": 1, "is_default": 1, "sort_order": 0}).Error; err != nil {
		t.Fatal(err)
	}
	s.EnsureManagedPromptSeeds()
	for category, key := range map[string]string{"inspiration_read": "inspiration.reader.v1", "inspiration_consolidate": "inspiration.consolidate.v1", "inspiration_outline": "inspiration.outline.v1"} {
		got, err := taskTemplateContent(s, 0, category, key)
		if err != nil || got == "" {
			t.Fatalf("missing seeded prompt %s: %v", category, err)
		}
		if category == "inspiration_read" && got != "后台设定的读者风格" {
			t.Fatal("startup replaced the admin-selected default")
		}
	}
	if err := s.DB.Table("prompt_templates").Where("prompt_key = ?", "inspiration.outline.v1").Update("content", "作者自己的章纲采用规则").Error; err != nil {
		t.Fatal(err)
	}
	s.EnsureManagedPromptSeeds()
	got, err := taskTemplateContent(s, 0, "inspiration_outline", "inspiration.outline.v1")
	if err != nil || got != "作者自己的章纲采用规则" {
		t.Fatal("restart overwrote an edited inspiration prompt")
	}
}

func TestInspirationInitialPromptUpgradePreservesAdminContentAndMetadata(t *testing.T) {
	s := inspirationTestServices(t)
	if err := s.DB.Exec(`CREATE TABLE prompt_templates (id BIGINT AUTO_INCREMENT PRIMARY KEY, name TEXT, content LONGTEXT, type VARCHAR(20), user_id BIGINT NULL, category VARCHAR(100), description TEXT, prompt_key VARCHAR(128) NULL, variables TEXT, is_active BOOL, is_default BOOL, sort_order INT, usage_count INT, created_time DATETIME, updated_time DATETIME)`).Error; err != nil {
		t.Fatal(err)
	}
	s.Schema.MarkTableExists("prompt_templates")
	expectedContents := map[string]string{}
	for _, kind := range []string{"reader", "consolidate", "outline"} {
		initial, err := os.ReadFile(filepath.Join("internal", "service", "prompts", "legacy", "inspiration_"+kind+"_initial.md"))
		if err != nil {
			t.Fatal(err)
		}
		current, err := os.ReadFile(filepath.Join("internal", "service", "prompts", "inspiration_"+kind+"_v1.txt"))
		if err != nil {
			t.Fatal(err)
		}
		oldContent := string(initial)
		if kind == "reader" {
			oldContent = "\uFEFF" + strings.ReplaceAll(strings.ReplaceAll(strings.TrimPrefix(oldContent, "\uFEFF"), "\r\n", "\n"), "\n", "\r\n")
		}
		// Even a small administrator edit must opt out of automatic upgrade.
		expected := string(current)
		if kind == "outline" {
			oldContent += "\n作者补充：不要强制使用灵感。"
			expected = oldContent
		}
		key := "inspiration." + kind + ".v1"
		expectedContents[key] = expected
		if err := s.DB.Table("prompt_templates").Create(map[string]any{"name": "保留名称", "description": "保留说明", "content": oldContent, "prompt_key": key, "type": "official", "category": "inspiration_" + kind, "is_active": 0, "is_default": 0, "sort_order": 33, "usage_count": 12}).Error; err != nil {
			t.Fatal(err)
		}
	}
	s.EnsureManagedPromptSeeds()
	for _, kind := range []string{"reader", "consolidate", "outline"} {
		key := "inspiration." + kind + ".v1"
		var row struct {
			Content, Name, Description string
			IsActive, IsDefault        bool
			SortOrder, UsageCount      int
		}
		if err := s.DB.Table("prompt_templates").Where("prompt_key = ?", key).Take(&row).Error; err != nil {
			t.Fatal(err)
		}
		if row.Content != expectedContents[key] {
			t.Fatalf("%s: untouched built-in did not upgrade or administrator edit was overwritten", kind)
		}
		if row.Name != "保留名称" || row.Description != "保留说明" || row.IsActive || row.IsDefault || row.SortOrder != 33 || row.UsageCount != 12 {
			t.Fatalf("%s: upgrade changed administrator metadata: %+v", kind, row)
		}
		// Startup is idempotent; an edit made after upgrade survives too.
		if err := s.DB.Table("prompt_templates").Where("prompt_key = ?", key).Update("content", "新的人工定制内容").Error; err != nil {
			t.Fatal(err)
		}
		s.EnsureManagedPromptSeeds()
		if err := s.DB.Table("prompt_templates").Where("prompt_key = ?", key).Take(&row).Error; err != nil || row.Content != "新的人工定制内容" {
			t.Fatalf("%s: restart replaced customized prompt: %v", kind, err)
		}
	}
	key := "inspiration.consolidate.v1"
	previous, err := os.ReadFile(filepath.Join("internal", "service", "prompts", "legacy", "inspiration_consolidate_previous.md"))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DB.Table("prompt_templates").Where("prompt_key = ?", key).Update("content", string(previous)).Error; err != nil {
		t.Fatal(err)
	}
	s.EnsureManagedPromptSeeds()
	var row struct{ Content string }
	if err := s.DB.Table("prompt_templates").Where("prompt_key = ?", key).Take(&row).Error; err != nil || row.Content != expectedContents[key] {
		t.Fatalf("previous consolidation prompt did not upgrade: %v", err)
	}
}

func TestInspirationConsolidationSkipsStaleLedgerEvidence(t *testing.T) {
	s := inspirationTestServices(t)
	h := &CompatHandler{services: s}
	prose := "他收起了信。"
	attempt, err := s.ClaimStoryMemoryIfNeeded(1, 1, prose)
	if err != nil {
		t.Fatal(err)
	}
	archive := `{"protagonist":{"name":"林川"},"chapterSummary":"他藏起信件。","facts":[{"evidence":"他收起了信"}]}`
	if err := s.CommitStoryMemory(1, 1, prose, `{"protagonist":{"name":"林川"}}`, archive, "他藏起信件。", 0, attempt); err != nil {
		t.Fatal(err)
	}
	rows, err := h.inspirationRecent(1, 2)
	if err != nil || len(rows) != 1 || rows[0].Summary == "" || len(rows[0].Evidence) != 1 {
		t.Fatalf("valid ledger evidence was not supplied: %+v %v", rows, err)
	}
	if err := s.DB.Model(&service.ChapterMemoryJob{}).Where("novel_id = 1").Update("state", "stale").Error; err != nil {
		t.Fatal(err)
	}
	rows, err = h.inspirationRecent(1, 2)
	if err != nil || rows[0].Summary != "" || len(rows[0].Evidence) != 0 {
		t.Fatal("stale ledger was used to resolve inspiration")
	}
}

func TestInspirationPresentationChangesKeepSourcesJobsAndResolutionValid(t *testing.T) {
	s := inspirationTestServices(t)
	const original = "第1章 信\n\n他收起了信。\n窗外有人等他。\n"
	const body = "他收起了信。窗外有人等他。"
	if err := s.DB.Table("chapters").Where("id = 1").Update("content", original).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.MutateInspiration(1, func(tx *gorm.DB, state *service.InspirationState) error {
		service.AddInspirationCandidates(state, 1, service.ContentHash(original), []service.InspirationCandidate{{Evidence: "他收起了信。", Expectation: "等他的是谁？", Possibilities: []string{"来收信的人"}}}, service.InspirationBodyHash(original))
		state.Entries[0].Stage = "POOL"
		state.Entries[0].Resolution = &service.InspirationResolution{ChapterNumber: 1, SourceHash: service.ContentHash(original), BodyHash: service.InspirationBodyHash(original)}
		state.Jobs[1] = service.InspirationJob{SourceHash: service.ContentHash(original), BodyHash: service.InspirationBodyHash(original), State: "ready", Completed: true}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, content := range []string{original, body, "他收起了信。\r\n  窗外有人等他。"} {
		if _, err := s.Chapter.Update(1, map[string]any{"content": content}); err != nil {
			t.Fatal(err)
		}
		state, err := s.InspirationState(1)
		if err != nil || state.Entries[0].ReviewRequired || state.Jobs[1].State != "ready" || state.Entries[0].Sources[0].SourceHash != service.ContentHash(original) {
			t.Fatalf("presentation/save invalidated provenance: %+v %v", state, err)
		}
	}
	// Keeping the quoted sentence is insufficient when another plot event changes.
	if err := s.DB.Table("chapters").Where("id = 1").Update("content", "他收起了信。窗外没有人等他。").Error; err != nil {
		t.Fatal(err)
	}
	state, err := s.InspirationState(1)
	if err != nil || !state.Entries[0].ReviewRequired || state.Jobs[1].State != "stale" || len(service.SelectInspirations(state, 2, 12, "信", false)) != 0 {
		t.Fatalf("plot rewrite accepted: %+v %v", state, err)
	}
}

func TestInspirationLegacyPresentationReuseRequiresVerifiedHistoricalVersion(t *testing.T) {
	s := inspirationTestServices(t)
	const original = "第1章 信\n\n他收起了信。\n"
	if err := s.DB.Exec("CREATE TABLE writing_version_history (novel_id BIGINT, chapter_id BIGINT, content LONGTEXT)").Error; err != nil {
		t.Fatal(err)
	}
	if err := s.DB.Table("writing_version_history").Create(map[string]any{"novel_id": 1, "chapter_id": 1, "content": original}).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.MutateInspiration(1, func(tx *gorm.DB, state *service.InspirationState) error {
		service.AddInspirationCandidates(state, 1, service.ContentHash(original), []service.InspirationCandidate{{Evidence: "他收起了信。", Expectation: "他为何藏信？", Possibilities: []string{"信里有秘密"}}})
		service.AddInspirationCandidates(state, 1, service.ContentHash("一份找不到的旧稿"), []service.InspirationCandidate{{Evidence: "他收起了信。", Expectation: "另一个旧稿的期待", Possibilities: []string{"未知"}}})
		state.Jobs[1] = service.InspirationJob{SourceHash: service.ContentHash(original), State: "stale"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	state, err := s.InspirationState(1)
	if err != nil || state.Entries[0].ReviewRequired || !state.Entries[1].ReviewRequired || state.Jobs[1].State != "ready" {
		t.Fatalf("legacy migration guessed or failed: %+v %v", state, err)
	}
	if state.Entries[0].Sources[0].BodyHash != service.InspirationBodyHash("他收起了信。") {
		t.Fatal("missing normalized baseline")
	}
}

func TestInspirationSourceRewritesRequireFreshAuthorConfirmation(t *testing.T) {
	s := inspirationTestServices(t)
	if err := s.MutateInspiration(1, func(tx *gorm.DB, state *service.InspirationState) error {
		service.AddInspirationCandidates(state, 1, service.ContentHash("他收起了信。"), []service.InspirationCandidate{{Evidence: "他收起了信", Expectation: "他为何藏信？", Possibilities: []string{"有人在跟踪他"}}})
		state.Entries[0].Starred = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, prose := range []string{"他烧掉了信。", "信已经交给门房。"} {
		if err := s.DB.Table("chapters").Where("id = 1").Update("content", prose).Error; err != nil {
			t.Fatal(err)
		}
		state, err := s.InspirationState(1)
		if err != nil || !state.Entries[0].ReviewRequired || !state.Entries[0].Starred {
			t.Fatalf("rewrite reused old evidence or lost star: %+v %v", state, err)
		}
		if err := s.MutateInspiration(1, func(tx *gorm.DB, state *service.InspirationState) error {
			e := state.Entry(1)
			e.ConfirmedFingerprint = e.ObservedFingerprint
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		state, err = s.InspirationState(1)
		if err != nil || state.Entries[0].ReviewRequired || !state.Entries[0].AuthorConfirmed {
			t.Fatal("confirmation was not tied to current source revision")
		}
	}
}

func TestInspirationFailedDeltaRollsBackAndOutlineEditsReleasePlans(t *testing.T) {
	s := inspirationTestServices(t)
	if err := s.DB.Table("volume_chapter_outlines").Create(map[string]any{"novel_id": 1, "global_chapter_number": 2, "direction": "开锁查信"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.MutateInspiration(1, func(tx *gorm.DB, state *service.InspirationState) error {
		service.AddInspirationCandidates(state, 1, service.ContentHash("他收起了信。"), []service.InspirationCandidate{{Evidence: "他收起了信", Expectation: "他为何藏信？", Possibilities: []string{"信是假的"}}})
		state.Entries[0].Stage = "POOL"
		return service.ReplaceInspirationPlans(state, 2, 6, []service.InspirationPlan{{ID: 1, ChapterNumber: 2, Action: "REVEAL", Detail: "逼问信的来源", OutlineHash: service.ContentHash("开锁查信")}}, map[int64]bool{1: true})
	}); err != nil {
		t.Fatal(err)
	}
	before, _ := s.InspirationState(1)
	if before.Entries[0].Status != "ACTIVE" {
		t.Fatal("outline was not associated with inspiration")
	}
	err := s.MutateInspiration(1, func(tx *gorm.DB, state *service.InspirationState) error {
		state.Entries[0].Expectation = "不该保存"
		return fmt.Errorf("invalid model delta")
	})
	if err == nil {
		t.Fatal("expected mutation failure")
	}
	after, _ := s.InspirationState(1)
	if after.Revision != before.Revision || after.Entries[0].Expectation != before.Entries[0].Expectation {
		t.Fatal("failed delta partially persisted")
	}
	if err := s.DB.Table("volume_chapter_outlines").Where("novel_id=1").Update("direction", "另一个计划").Error; err != nil {
		t.Fatal(err)
	}
	after, err = s.InspirationState(1)
	if err != nil || len(after.Plans) != 0 || after.Entries[0].Status != "UNUSED" {
		t.Fatal("manual outline rewrite retained stale inspiration plan")
	}
}

func TestInspirationReadClaimsAreDurableIdempotentAndRetryable(t *testing.T) {
	s := inspirationTestServices(t)
	h := &CompatHandler{services: s}
	hash := service.ContentHash("他收起了信。")
	setJob := func(stateName string) {
		t.Helper()
		if err := s.MutateInspiration(1, func(tx *gorm.DB, state *service.InspirationState) error {
			state.Jobs[1] = service.InspirationJob{SourceHash: hash, State: stateName, Attempt: 1, UpdatedAt: time.Now()}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	setJob("ready")
	before, _ := s.InspirationState(1)
	if err := h.readChapterInspirations(context.Background(), 1, 1, 1); err != nil {
		t.Fatal(err)
	}
	after, _ := s.InspirationState(1)
	if after.Revision != before.Revision {
		t.Fatal("idempotent ready job invalidated other generation snapshots")
	}
	setJob("running")
	if err := h.readChapterInspirations(context.Background(), 1, 1, 1); err == nil {
		t.Fatal("allowed duplicate concurrent job")
	}
	setJob("failed")
	// This fixture deliberately has no prompt/model setup: failure must survive,
	// while prose and author data remain available for a later retry.
	for attempt := 2; attempt <= 3; attempt++ {
		if err := h.readChapterInspirations(context.Background(), 1, 1, 1); err == nil {
			t.Fatal("missing prompt configuration unexpectedly succeeded")
		}
		state, err := s.InspirationState(1)
		if err != nil || state.Jobs[1].State != "failed" || state.Jobs[1].Attempt != attempt || state.Jobs[1].LastError == "" {
			t.Fatalf("failed claim not retryable: %+v %v", state.Jobs, err)
		}
	}
}

func TestInspirationRevisionConflictRollsBackOutlineAndPoolTogether(t *testing.T) {
	s := inspirationTestServices(t)
	if err := s.MutateInspiration(1, func(tx *gorm.DB, state *service.InspirationState) error { return nil }); err != nil {
		t.Fatal(err)
	}
	state, _ := s.InspirationState(1)
	snapshot := &inspirationOutlineSnapshot{Revision: state.Revision - 1}
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		if err := service.LockStoryNovel(tx, 1); err != nil {
			return err
		}
		if err := tx.Table("volume_chapter_outlines").Create(map[string]any{"novel_id": 1, "global_chapter_number": 2, "direction": "不应落库"}).Error; err != nil {
			return err
		}
		return persistOutlineInspirations(tx, 1, snapshot, nil, nil, 2, 6)
	})
	if !errors.Is(err, errInspirationConflict) {
		t.Fatalf("expected revision conflict, got %v", err)
	}
	var count int64
	s.DB.Table("volume_chapter_outlines").Count(&count)
	if count != 0 {
		t.Fatal("stale outline persisted despite pool conflict")
	}
}
