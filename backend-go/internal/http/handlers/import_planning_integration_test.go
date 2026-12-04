package handlers

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"novel-backend-go/internal/service"
)

func importedPlanningTestServices(t *testing.T, chapterCount int) *service.Services {
	t.Helper()
	s := ledgerTestServices(t)
	for _, sql := range []string{
		`ALTER TABLE novels ADD COLUMN title TEXT, ADD COLUMN description TEXT, ADD COLUMN outline TEXT, ADD COLUMN target_total_chapters INT DEFAULT 10, ADD COLUMN planned_volume_count INT DEFAULT 3, ADD COLUMN words_per_chapter INT DEFAULT 2200, ADD COLUMN total_word_target INT DEFAULT 22000, ADD COLUMN creation_stage VARCHAR(50), ADD COLUMN updated_at DATETIME, ADD COLUMN chapter_count INT, ADD COLUMN created_by BIGINT DEFAULT 1`,
		`CREATE TABLE novel_volumes (id BIGINT AUTO_INCREMENT PRIMARY KEY, novel_id BIGINT, outline_id BIGINT, title TEXT, theme TEXT, description TEXT, content_outline TEXT, volume_number INT, chapter_start INT, chapter_end INT, estimated_word_count INT, actual_word_count INT, status VARCHAR(30), is_ai_generated BOOL, last_modified_by_ai VARCHAR(50), created_by BIGINT, created_at DATETIME, updated_at DATETIME)`,
		`CREATE TABLE volume_chapter_outlines (id BIGINT PRIMARY KEY, novel_id BIGINT, volume_id BIGINT, global_chapter_number INT, direction TEXT)`,
		`UPDATE novels SET title='导入书', outline='林川已经送出信件。后续围绕回信展开。' WHERE id=1`,
	} {
		if err := s.DB.Exec(sql).Error; err != nil {
			t.Fatal(err)
		}
	}
	for chapter := 1; chapter <= chapterCount; chapter++ {
		if err := s.DB.Table("chapters").Create(map[string]any{"id": chapter, "novel_id": 1, "chapter_number": chapter, "title": fmt.Sprintf("第%d章", chapter), "content": "林川送出了信。", "word_count": 7}).Error; err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func TestImportedOutlineCombinesSelectedTemplateAndContinuation(t *testing.T) {
	chapters := []importedChapterRow{{ChapterNumber: 200, Content: "结尾正文"}}
	prompt := buildImportedNovelOutlinePrompt("分析 {{novel_title}}", map[string]any{
		"title": "续写书", "target_total_chapters": 1000, "planned_volume_count": 5,
		"outline": "既有主线", "world_setting": "世界规则", "continuation_idea": "发展回信",
		"selected_outline_template": "自选格式：{{title}} / {{target_chapters}} / {{basic_idea}} / {{chapter_samples}}",
	}, chapters, "原书结尾内容")
	for _, expected := range []string{"自选格式：续写书 / 1000 / 发展回信", "原书结尾内容", "既有主线", "世界规则", "下一章从第201章开始", "第2卷"} {
		if !strings.Contains(prompt, expected) {
			t.Fatalf("missing %q in prompt: %s", expected, prompt)
		}
	}
	if strings.Count(prompt, "原书结尾内容") != 1 {
		t.Fatal("正文样本不应重复计入上下文")
	}
}

func TestImportedNovelPlanningAndBlueprintPreserveWrittenWork(t *testing.T) {
	s := importedPlanningTestServices(t, 5)
	plan, err := s.Import.InitializeImportedVolumes(1, 0)
	if err != nil {
		t.Fatal(err)
	}
	if plan.PlannedVolumeCount != 3 || len(plan.Volumes) != 2 || plan.NextChapterNumber != 6 || plan.ActiveVolumeNumber != 2 {
		t.Fatalf("wrong continuation plan: %+v", plan)
	}
	first, current := plan.Volumes[0], plan.Volumes[1]
	if pickCompatInt(first["chapter_end"], 0) != 4 || first["status"] != "COMPLETED" || pickCompatInt(current["chapter_start"], 0) != 5 || pickCompatInt(current["chapter_end"], 0) != 7 || current["status"] != "IN_PROGRESS" {
		t.Fatalf("wrong imported ranges: %+v", plan.Volumes)
	}
	if err := s.DB.Exec("INSERT INTO volume_chapter_outlines VALUES (91,1,?,5,'已有人工作章纲')", plan.ActiveVolumeID).Error; err != nil {
		t.Fatal(err)
	}
	h := &CompatHandler{services: s}
	volume, err := h.currentBlueprintVolume(1, map[string]any{"currentVolumeId": plan.ActiveVolumeID})
	if err != nil {
		t.Fatalf("imported prose blocked completing a blueprint: %v", err)
	}
	blueprint := "# 第2卷：回信\n## 本卷主题\n等待回信\n## 本卷大致故事\n林川已送出信件，后续等待回信。"
	saved, err := h.saveInitialConfirmedVolume(1, 0, 1, map[string]any{"target_total_chapters": 10, "planned_volume_count": 3}, nil, blueprint, volume)
	if err != nil {
		t.Fatal(err)
	}
	if saved["status"] != "IN_PROGRESS" || pickCompatInt(saved["actual_word_count"], 0) != 7 || pickCompatInt(saved["chapter_end"], 0) != 7 {
		t.Fatalf("blueprint reset progress or boundaries: %+v", saved)
	}
	fallback, err := s.Import.FinalizeImportedNovel(1, nil, "")
	if err != nil || pickCompatInt(fallback["plannedVolumeCount"], 0) != 3 || pickCompatInt64(fallback["activeVolumeId"], 0) != plan.ActiveVolumeID {
		t.Fatalf("retry lost the configured plan: %+v, %v", fallback, err)
	}
	var currentBlueprint, prose, direction string
	_ = s.DB.Table("novel_volumes").Select("content_outline").Where("id = ?", plan.ActiveVolumeID).Scan(&currentBlueprint).Error
	_ = s.DB.Table("chapters").Select("content").Where("id = 5").Scan(&prose).Error
	_ = s.DB.Table("volume_chapter_outlines").Select("direction").Where("id = 91").Scan(&direction).Error
	if currentBlueprint != blueprint || prose != "林川送出了信。" || direction != "已有人工作章纲" {
		t.Fatalf("retry overwrote existing work: %q / %q / %q", currentBlueprint, prose, direction)
	}
	// Preserve the separate protection on destructive whole-book regeneration.
	_, err = h.generateConfirmedOutlineVolumes(context.Background(), 1, 1, 0, 3, map[string]any{"generationMode": "multi_volume"}, map[string]any{"plot_structure": "大纲"})
	if err == nil || !strings.Contains(err.Error(), "已有已写正文章节") {
		t.Fatalf("destructive regeneration was allowed: %v", err)
	}
}

func TestImportedFinalizeRetryPreservesOriginalImportBoundary(t *testing.T) {
	s := importedPlanningTestServices(t, 5)
	if err := service.RegisterImportedMemoryRange(s.DB, 1, 1, 5); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Import.InitializeImportedVolumes(1, 0); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.Table("chapters").Create(map[string]any{"id": 6, "novel_id": 1, "chapter_number": 6, "title": "新续写", "content": "林川收到了回信。"}).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := s.Import.InitializeImportedVolumes(1, 0); err != nil {
		t.Fatal(err)
	}
	through, err := s.ImportedMemoryThrough(1)
	if err != nil || through != 5 {
		t.Fatalf("finalize retry absorbed new writing into import: %d %v", through, err)
	}
}

func TestImportedFinalizeDoesNotGuessBoundary(t *testing.T) {
	s := importedPlanningTestServices(t, 5)
	if _, err := s.Import.InitializeImportedVolumes(1, 0); err != nil {
		t.Fatal(err)
	}
	through, err := s.ImportedMemoryThrough(1)
	if err != nil || through != 0 {
		t.Fatalf("unexpected inferred import boundary: %d %v", through, err)
	}
}

func TestImportedInitializationUpdatesCreationStage(t *testing.T) {
	for _, initialStage := range []string{"", "OUTLINE_PENDING", "OUTLINE_CONFIRMED", "WRITING_COMPLETED"} {
		t.Run(initialStage, func(t *testing.T) {
			s := importedPlanningTestServices(t, 5)
			if err := s.DB.Table("novels").Where("id = 1").Update("creation_stage", initialStage).Error; err != nil {
				t.Fatal(err)
			}
			// Both enhanced and fallback import flows use this initializer.
			if _, err := s.Import.InitializeImportedVolumes(1, 0); err != nil {
				t.Fatal(err)
			}
			want := "WRITING_IN_PROGRESS"
			if initialStage == "WRITING_COMPLETED" {
				want = initialStage
			}
			assertStage := func() {
				t.Helper()
				var stage string
				if err := s.DB.Table("novels").Select("creation_stage").Where("id = 1").Scan(&stage).Error; err != nil {
					t.Fatal(err)
				}
				if stage != want {
					t.Fatalf("creation stage = %q, want %q", stage, want)
				}
			}
			assertStage()
			if _, err := s.Import.FinalizeImportedNovel(1, nil, ""); err != nil {
				t.Fatal(err)
			}
			assertStage()
		})
	}
}

func TestImportedPlanningAtVolumeBoundaryAndCompletedBook(t *testing.T) {
	for _, tc := range []struct {
		name                     string
		imported, active, shells int
		status                   string
	}{
		{"ends_at_volume_boundary", 4, 2, 2, "IN_PROGRESS"},
		{"all_target_chapters_imported", 10, 3, 3, "COMPLETED"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := importedPlanningTestServices(t, tc.imported)
			plan, err := s.Import.InitializeImportedVolumes(1, 0)
			if err != nil {
				t.Fatal(err)
			}
			if plan.ActiveVolumeNumber != tc.active || len(plan.Volumes) != tc.shells || plan.NextChapterNumber != tc.imported+1 {
				t.Fatalf("wrong continuation at boundary: %+v", plan)
			}
			if got := plan.Volumes[tc.active-1]["status"]; got != tc.status {
				t.Fatalf("active status = %v, want %s", got, tc.status)
			}
		})
	}
}

func TestImportedVolumeRangeUsesSameSingleAndUnevenPlanAsNewNovel(t *testing.T) {
	for _, tc := range []struct{ total, volumes, number, start, want int }{{10, 3, 1, 1, 4}, {10, 3, 2, 5, 3}, {10, 3, 3, 8, 3}, {300, 1, 1, 1, 300}} {
		novel := map[string]any{"target_total_chapters": tc.total, "planned_volume_count": tc.volumes}
		if got := currentVolumeChapterCount(novel, nil, map[string]any{"currentVolumeNumber": tc.number}, tc.total); got != tc.want {
			t.Fatalf("current volume %d got %d want %d", tc.number, got, tc.want)
		}
		if got := nextVolumeChapterCount(novel, nil, nil, tc.start, tc.total); got != tc.want {
			t.Fatalf("next range %d got %d want %d", tc.start, got, tc.want)
		}
	}
}

func TestImportedChapterSamplesRetainEndingWithinCharacterBudget(t *testing.T) {
	chapters := make([]importedChapterRow, 90)
	for i := range chapters {
		chapters[i] = importedChapterRow{ChapterNumber: i + 1, Title: "章名", Content: strings.Repeat("正文片段", 600)}
	}
	text := buildImportedChapterSamples(chapters, 32000)
	if len([]rune(text)) > 32000 || !strings.Contains(text, "第90章") || strings.Count(text, "【") < 4 {
		t.Fatalf("sampling lost a region or exceeded its budget: %d chars", len([]rune(text)))
	}
	for _, marker := range []string{"开头抽样", "中间抽样一", "中间抽样二", "结尾抽样"} {
		if !strings.Contains(text, marker) {
			t.Fatalf("sample omitted continuation framing: %s", text[:min(120, len(text))])
		}
	}
}

func TestThousandChapterPlanReachesOutlineAndBlueprintPrompts(t *testing.T) {
	s := importedPlanningTestServices(t, 50)
	if err := s.DB.Exec("UPDATE novels SET target_total_chapters=1000, planned_volume_count=10, words_per_chapter=2200, total_word_target=2200000 WHERE id=1").Error; err != nil {
		t.Fatal(err)
	}
	h := &CompatHandler{services: s}
	plan, err := s.Import.InitializeImportedVolumes(1, 0)
	if err != nil || plan.TargetTotalChapters != 1000 || plan.PlannedVolumeCount != 10 || plan.ActiveVolumeNumber != 1 || plan.NextChapterNumber != 51 || len(plan.Volumes) != 1 {
		t.Fatalf("lost 1000-chapter import plan: %+v, %v", plan, err)
	}
	if end := pickCompatInt(plan.Volumes[0]["chapter_end"], 0); end != 100 {
		t.Fatalf("first volume ends at %d, want 100", end)
	}
	// A template with no planning variables must still receive the saved plan.
	if err := s.DB.Exec(`CREATE TABLE prompt_templates (id BIGINT PRIMARY KEY, content TEXT, category VARCHAR(100), type VARCHAR(20), is_active BOOL, is_default BOOL, sort_order INT, prompt_key VARCHAR(100))`).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.DB.Exec(`INSERT INTO prompt_templates (id, content, is_active) VALUES (71, '只按用户构思写全书大纲。', TRUE)`).Error; err != nil {
		t.Fatal(err)
	}
	for _, templateID := range []int{0, 71} {
		prompt := h.buildOutlineGenerationPrompt(1, map[string]any{"templateId": templateID, "basicIdea": "送信之后等待回信。"})
		if !strings.Contains(prompt, "目标总章数：1000章") || !strings.Contains(prompt, "计划卷数：10卷") || !strings.Contains(prompt, "全书预计字数：2200000字") {
			t.Fatalf("outline AI prompt lost user plan: %s", prompt)
		}
	}
	novel := map[string]any{}
	if err := s.DB.Table("novels").Where("id = 1").Take(&novel).Error; err != nil {
		t.Fatal(err)
	}
	messages := h.buildCurrentVolumePreviewMessages(novel, "旧大纲误写了大约300章。", "", "", "", map[string]any{
		"currentVolumeNumber": 1, "currentVolumeChapterStart": 1, "currentVolumeChapterEnd": 100,
		"existingVolumeWritingContext": "已写到第50章。",
	})
	context := messages[len(messages)-1].Content
	if !strings.Contains(context, "目标总章数：1000章") || !strings.Contains(context, "第1卷章节范围：第1-100章") || !strings.Contains(context, "以本计划为准") || !strings.Contains(context, "已写到第50章") {
		t.Fatalf("blueprint AI prompt lost plan or written facts: %s", context)
	}
}

func TestImportedTwoHundredChaptersContinueInSecondOfFiveVolumes(t *testing.T) {
	s := importedPlanningTestServices(t, 200)
	if err := s.DB.Exec("UPDATE novels SET target_total_chapters=1000, planned_volume_count=5 WHERE id=1").Error; err != nil {
		t.Fatal(err)
	}
	plan, err := s.Import.InitializeImportedVolumes(1, 0)
	if err != nil || len(plan.Volumes) != 2 || plan.NextChapterNumber != 201 || plan.ActiveVolumeNumber != 2 || plan.PlannedVolumeCount != 5 {
		t.Fatalf("wrong continuation boundary: %+v %v", plan, err)
	}
	second := plan.Volumes[1]
	if pickCompatInt(second["chapter_start"], 0) != 201 || pickCompatInt(second["chapter_end"], 0) != 400 || second["status"] != "IN_PROGRESS" {
		t.Fatalf("wrong second volume range: %+v", second)
	}
	chapters := make([]importedChapterRow, 200)
	for i := range chapters {
		chapters[i] = importedChapterRow{ChapterNumber: i + 1, Content: "正文"}
	}
	prompt := buildImportedNovelOutlinePrompt("", map[string]any{
		"target_total_chapters": 1000, "planned_volume_count": 5,
		"outline": "既有主线", "world_setting": "世界规则",
	}, chapters, "开头/中间/结尾抽样")
	for _, expected := range []string{"下一章从第201章开始", "第2卷（第201-400章）", "既有主线", "世界规则"} {
		if !strings.Contains(prompt, expected) {
			t.Fatalf("continuation prompt omitted %q: %s", expected, prompt)
		}
	}
}
