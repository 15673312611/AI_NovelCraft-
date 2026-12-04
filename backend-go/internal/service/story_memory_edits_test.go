package service

import (
	"strings"
	"testing"

	"gorm.io/gorm"
)

func TestStylisticSavePreservesLedgerAndReaderIdeas(t *testing.T) {
	s := memoryTestServices(t)
	if err := s.EnsureInspirationSchema(); err != nil {
		t.Fatal(err)
	}
	const archive = `{"protagonist":{"name":"林川"},"characters":{},"facts":[]}`
	base := strings.Repeat("庭院里的微风轻轻吹过。", 30) + "林川收起信件。"
	for index, content := range []string{base, "林川来到渡口。"} {
		number := index + 1
		if err := s.DB.Table("chapters").Create(map[string]any{"id": number, "novel_id": 1, "chapter_number": number, "content": content}).Error; err != nil {
			t.Fatal(err)
		}
		attempt, err := s.ClaimStoryMemory(1, number, content)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.CommitStoryMemory(1, number, content, archive, archive, "原摘要", 0, attempt); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.MutateInspiration(1, func(_ *gorm.DB, state *InspirationState) error {
		state.Jobs[1] = InspirationJob{State: "ready", Completed: true, SourceHash: ContentHash(base), BodyHash: InspirationBodyHash(base)}
		state.Entries = []InspirationEntry{
			{ID: 1, Stage: "POOL", Status: "ACTIVE", Sources: []InspirationSource{{ChapterNumber: 1, SourceHash: ContentHash(base), BodyHash: InspirationBodyHash(base), Evidence: "林川收起信件。"}}, Resolution: &InspirationResolution{ChapterNumber: 1, SourceHash: ContentHash(base), BodyHash: InspirationBodyHash(base)}},
			{ID: 2, Stage: "POOL", Status: "ACTIVE", Sources: []InspirationSource{{ChapterNumber: 1, SourceHash: ContentHash("本来就失效的原文"), BodyHash: InspirationBodyHash("本来就失效的原文")}}},
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.MutateInspiration(1, func(_ *gorm.DB, state *InspirationState) error {
		state.Entries[0].ConfirmedFingerprint = state.Entries[0].ObservedFingerprint
		state.Entries[0].AuthorConfirmed = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	styled := strings.Repeat("风从院墙外掠过，树影落在石阶上。", 30) + "信件被林川揣进怀里。"
	if _, err := s.Chapter.Update(1, map[string]any{"content": styled, "expectedContent": base, "storyMemoryEditMode": "style"}); err != nil {
		t.Fatal(err)
	}
	status, err := s.StoryMemoryStatus(1, 3)
	if err != nil || status.ValidThrough != 2 || status.PendingCount != 0 || status.Chapters[1].ReviewRequired {
		t.Fatalf("style edit triggered memory sync: %+v %v", status, err)
	}
	var job ChapterMemoryJob
	if err := s.DB.Where("novel_id = 1 AND chapter_number = 1").Take(&job).Error; err != nil || job.SourceHash != ContentHash(base) || job.AcceptedHash != ContentHash(styled) || job.SourceContent != base || job.AttemptCount != 1 {
		t.Fatalf("style edit lost memory provenance: %+v %v", job, err)
	}
	var snapshot string
	if err := s.DB.Table("chapter_narrative_states").Select("state_json").Where("novel_id = 1 AND chapter_number = 1").Scan(&snapshot).Error; err != nil || snapshot != archive {
		t.Fatalf("style edit rewrote ledger contents: %q %v", snapshot, err)
	}
	ideas, err := s.InspirationState(1)
	if err != nil || ideas.Jobs[1].State != "ready" || ideas.Entries[0].ReviewRequired || !ideas.Entries[0].AuthorConfirmed || !ideas.Entries[1].ReviewRequired {
		t.Fatalf("style edit invalidated valid ideas or accepted an old stale source: %+v %v", ideas, err)
	}
	if ideas.Entries[0].Sources[0].Evidence != "林川收起信件。" || ideas.Entries[0].Sources[0].SourceHash != ContentHash(base) {
		t.Fatal("style edit rewrote original inspiration provenance")
	}
	if _, err := s.Chapter.Update(1, map[string]any{"content": "过时的润色结果", "expectedContent": base, "storyMemoryEditMode": "style"}); err == nil {
		t.Fatal("stale stylistic result overwrote a newer prose version")
	}
	if err := s.DB.Model(&ChapterMemoryJob{}).Where("novel_id = 1 AND chapter_number = 1").Update("state", "failed").Error; err != nil {
		t.Fatal(err)
	}
	if _, err := s.Chapter.Update(1, map[string]any{"content": styled + "新的润色。", "storyMemoryEditMode": "style"}); err != nil {
		t.Fatal(err)
	}
	status, err = s.StoryMemoryStatus(1, 3)
	if err != nil || status.PendingFrom != 1 {
		t.Fatalf("style flag promoted an already invalid ledger: %+v %v", status, err)
	}
}

func TestImportedPrefixKeepsMemoryAfterManualEditsAndStyling(t *testing.T) {
	s := prepareGraphMigration(t)
	if err := s.EnsureStoryMemorySchema(); err != nil {
		t.Fatal(err)
	}
	for _, edit := range []struct {
		number int
		text   string
		style  bool
	}{
		{1, "作者手动替换整章：人物、地点和事件全部改写。", false},
		{2, "作者重新写了第二章，与原稿不同。", false},
		{3, "以另一种文风描述第三章中的相同事情。", true},
	} {
		payload := map[string]any{"content": edit.text}
		if edit.style {
			payload["storyMemoryEditMode"] = "style"
		}
		if _, err := s.Chapter.Update(int64(edit.number), payload); err != nil {
			t.Fatal(err)
		}
	}
	status, err := s.StoryMemoryStatus(1, 4)
	if err != nil || status.ValidThrough != 3 || status.PendingCount != 0 {
		t.Fatalf("styling rebuilt an imported prefix: %+v %v", status, err)
	}
	var attempts, archives int64
	s.DB.Model(&ChapterMemoryJob{}).Select("COALESCE(SUM(attempt_count),0)").Scan(&attempts)
	s.DB.Model(&StoryMemoryArchive{}).Count(&archives)
	if attempts != 0 || archives != 1 {
		t.Fatalf("styling duplicated graph history: attempts=%d archives=%d", attempts, archives)
	}
}

func TestEditorialReusePreservesMemoryAndAccumulatedChanges(t *testing.T) {
	s := memoryTestServices(t)
	base := strings.Repeat("庭院里的微风轻轻吹过。", 50) + "林川知道秘密。"
	second := "林川保守秘密。"
	archive := `{"protagonist":{"name":"林川"},"facts":[{"entity":"林川","kind":"知情度","value":"知道","evidence":"林川知道秘密。"}]}`
	for i, prose := range []string{base, second} {
		number := i + 1
		if err := s.DB.Table("chapters").Create(map[string]any{"id": number, "novel_id": 1, "chapter_number": number, "title": "测试章", "content": prose}).Error; err != nil {
			t.Fatal(err)
		}
		attempt, err := s.ClaimStoryMemory(1, number, prose)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.CommitStoryMemory(1, number, prose, archive, archive, "原摘要", 1, attempt); err != nil {
			t.Fatal(err)
		}
	}
	oldRevision, _ := StoryMemoryRevision(s.DB, 1, 2)
	edited := strings.Replace(base, "微风", "清风", 1)
	if _, err := s.Chapter.Update(1, map[string]any{"content": edited}); err != nil {
		t.Fatal(err)
	}
	status, err := s.StoryMemoryStatus(1, 0)
	if err != nil || status.PendingFrom != 0 || !status.Chapters[0].EditorialReuse || status.Chapters[1].ReviewRequired {
		t.Fatalf("small edit invalidated memory: %+v %v", status, err)
	}
	rows, err := s.ValidStoryArchives(1, 3)
	if err != nil || len(rows) != 2 || rows[0].SourceHash != ContentHash(base) {
		t.Fatalf("reuse lost original evidence: %+v %v", rows, err)
	}
	var job ChapterMemoryJob
	s.DB.Where("novel_id = 1 AND chapter_number = 1").Take(&job)
	if job.AttemptCount != 1 || job.SourceContent != base || job.AcceptedHash != ContentHash(edited) {
		t.Fatal("reuse changed extraction provenance or did not accept saved version")
	}
	if attempt, err := s.ClaimStoryMemoryIfNeeded(1, 1, edited); err != nil || attempt != 0 {
		t.Fatalf("stale rebuild plan would re-extract editorial memory: attempt=%d err=%v", attempt, err)
	}
	updated, _ := s.Chapter.GetByID(1)
	if updated.Summary != "原摘要" {
		t.Fatal("editorial edit deleted summary")
	}
	if _, err := s.Chapter.Update(2, map[string]any{"content": "过期生成稿", "expectedMemoryRevision": oldRevision}); err == nil {
		t.Fatal("minor edit did not protect a concurrent generation")
	}
	// Later synchronization accepts the editorial predecessor without re-extracting it.
	attempt, err := s.ClaimStoryMemory(1, 2, second)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.CommitStoryMemory(1, 2, second, archive, archive, "摘要", 1, attempt); err != nil {
		t.Fatal(err)
	}
	// Repeated small manual saves are not accumulated into a hidden validator.
	for i := 0; i < 10; i++ {
		edited = strings.Replace(edited, "微风", "清风", 1)
		if _, err := s.Chapter.Update(1, map[string]any{"content": edited}); err != nil {
			t.Fatal(err)
		}
	}
	status, _ = s.StoryMemoryStatus(1, 0)
	if status.PendingFrom != 0 {
		t.Fatalf("repeated small edits triggered memory synchronization: %+v", status)
	}
	// Manual saves of any size, including clearing and restoring the body,
	// keep the existing ledger and do not request another paid extraction.
	for _, content := range []string{"整章重写：故事转到另一个地方，所有人物和事件均已改写。", "", " \n\t", "作者重新写好的正文。"} {
		updated, err := s.Chapter.Update(1, map[string]any{"content": content})
		if err != nil || updated.Content != content {
			t.Fatalf("manual save did not retain prose: %+v %v", updated, err)
		}
		status, err = s.StoryMemoryStatus(1, 3)
		if err != nil || status.PendingCount != 0 || status.ValidThrough != 2 || status.Chapters[len(status.Chapters)-1].ReviewRequired {
			t.Fatalf("manual rewrite triggered memory synchronization: %+v %v", status, err)
		}
		if err := s.DB.Where("novel_id = 1 AND chapter_number = 1").Take(&job).Error; err != nil || job.AttemptCount != 1 || job.SourceHash != ContentHash(base) || job.SourceContent != base || job.AcceptedHash != ContentHash(content) {
			t.Fatalf("manual save changed extraction provenance: %+v %v", job, err)
		}
		if updated.Summary != "原摘要" {
			t.Fatal("manual save discarded the existing summary")
		}
	}
	if attempt, err := s.ClaimStoryMemoryIfNeeded(1, 1, "作者重新写好的正文。"); err != nil || attempt != 0 {
		t.Fatalf("manual rewrite requested another extraction: attempt=%d err=%v", attempt, err)
	}
	if attempt, err := s.ClaimStoryMemoryIfNeeded(1, 2, second); err != nil || attempt != 0 {
		t.Fatalf("manual rewrite invalidated later memory: attempt=%d err=%v", attempt, err)
	}
}
