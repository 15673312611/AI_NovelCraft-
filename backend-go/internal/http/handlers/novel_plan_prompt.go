package handlers

import (
	"fmt"
	"strings"
)

// Keep the saved plan visible even when a managed/custom prompt predates its
// template variables. Old outline text is story context, not a new plan.
func novelPlanPromptContext(novel map[string]any) string {
	total := novelChapterTarget(novel, nil)
	volumes := pickCompatInt(firstNonNil(novel, "planned_volume_count", "plannedVolumeCount"), 0)
	words := pickCompatInt(firstNonNil(novel, "words_per_chapter", "wordsPerChapter"), 0)
	totalWords := pickCompatInt(firstNonNil(novel, "total_word_target", "totalWordTarget"), 0)
	var lines []string
	if total > 0 {
		lines = append(lines, fmt.Sprintf("目标总章数：%d章（包含已导入、已写章节，不是额外续写章数）。全书规划覆盖第1-%d章。", total, total))
	}
	if volumes > 0 {
		lines = append(lines, fmt.Sprintf("计划卷数：%d卷。", volumes))
		if total >= volumes {
			base, remainder := total/volumes, total%volumes
			if remainder == 0 {
				lines = append(lines, fmt.Sprintf("按当前计划，每卷%d章。", base))
			} else {
				lines = append(lines, fmt.Sprintf("按当前计划，前%d卷各%d章，其余%d卷各%d章，章节连续且不重叠。", remainder, base+1, volumes-remainder, base))
			}
		}
	}
	if words > 0 {
		lines = append(lines, fmt.Sprintf("单章预计字数：%d字。", words))
		if total > 0 {
			totalWords = total * words
		}
	}
	if totalWords > 0 {
		lines = append(lines, fmt.Sprintf("全书预计字数：%d字。", totalWords))
	}
	if len(lines) == 0 {
		return ""
	}
	return "【用户当前创作计划】\n" + strings.Join(lines, "\n") + "\n所有阶段与卷级节奏按以上参数安排。旧大纲或模板中的示例章数、卷数若与此冲突，以本计划为准；只调整未写剧情的安排，保留已写正文事实和已有卷边界。"
}
