package handlers

import (
	"strings"
	"testing"
)

func TestImportedOutlinePromptIncludesUserPlanForOldAndNewTemplates(t *testing.T) {
	novel := map[string]any{
		"title": "送信", "description": "等待回信", "target_total_chapters": 1000,
		"planned_volume_count": 10, "words_per_chapter": 2200, "total_word_target": 2200000,
	}
	chapters := make([]importedChapterRow, 50)
	for i := range chapters {
		chapters[i] = importedChapterRow{ChapterNumber: i + 1, Content: "林川送出了信。", WordCount: 7}
	}
	for _, template := range []string{
		"",
		"旧模板：按章节抽样整理大纲。已导入{{chapter_count}}章。{{chapter_samples}}",
		"按{{target_total_chapters}}章、{{planned_volume_count}}卷、每章{{words_per_chapter}}字、全书{{total_word_target}}字规划。{{chapter_samples}}",
	} {
		prompt := buildImportedNovelOutlinePrompt(template, novel, chapters, "第50章：信已送达。")
		for _, want := range []string{
			"目标总章数：1000章", "全书规划覆盖第1-1000章", "计划卷数：10卷", "每卷100章",
			"单章预计字数：2200字", "全书预计字数：2200000字", "已导入50章，已写正文截至第50章", "第50章：信已送达。",
		} {
			if !strings.Contains(prompt, want) {
				t.Fatalf("template %q omitted %q from AI prompt: %s", template, want, prompt)
			}
		}
		if strings.Contains(prompt, "{{") || strings.Contains(prompt, "300章") {
			t.Fatalf("unresolved or default plan in AI prompt: %s", prompt)
		}
	}
}

func TestNovelPlanPromptHandlesSingleAndUnevenVolumes(t *testing.T) {
	for _, tc := range []struct {
		volumes int
		want    string
	}{
		{1, "每卷1000章"},
		{3, "前1卷各334章，其余2卷各333章"},
	} {
		context := novelPlanPromptContext(map[string]any{"targetTotalChapters": 1000, "plannedVolumeCount": tc.volumes})
		if !strings.Contains(context, tc.want) {
			t.Fatalf("wrong plan: %s", context)
		}
	}
	if context := novelPlanPromptContext(nil); context != "" {
		t.Fatalf("invented a plan for legacy data: %s", context)
	}
}
