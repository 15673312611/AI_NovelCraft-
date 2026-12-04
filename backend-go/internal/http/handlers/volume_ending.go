package handlers

import (
	"fmt"
	"novel-backend-go/internal/service"
)

// Chapter and volume targets guide pacing; they do not prohibit continuation.
func novelChapterTarget(novel, outline map[string]any) int {
	target := pickCompatInt(firstNonNil(novel, "target_total_chapters", "targetTotalChapters"), 0)
	if target <= 0 {
		target = pickCompatInt(firstNonNil(outline, "target_chapter_count", "targetChapterCount"), 0)
	}
	return target
}

func volumeEndingChapter(novel, outline map[string]any, volumeNumber, chapterEnd int) int {
	target := novelChapterTarget(novel, outline)
	planned := pickCompatInt(firstNonNil(novel, "planned_volume_count", "plannedVolumeCount"), 0)
	if !(planned > 0 && volumeNumber >= planned) && !(target > 0 && chapterEnd >= target) {
		return 0
	}
	if chapterEnd > 0 {
		return chapterEnd
	}
	return target
}

func volumeEndingHint(novel, outline map[string]any, volumeNumber, chapterEnd int) string {
	if volumeEndingChapter(novel, outline, volumeNumber, chapterEnd) <= 0 {
		return ""
	}
	return "这是按当前计划的最后一卷，必须在本卷给出全书大结局，完成主线和主要人物的收尾，不再为下一卷留下必须续写的悬念。"
}

func chapterOutlineEndingHint(novel, outline, volume map[string]any, startGlobal, endGlobal int) (string, bool) {
	if boolFromAny(volume["has_later_volume"]) {
		return "", false
	}
	ending := volumeEndingChapter(novel, outline, pickCompatInt(volume["volume_number"], 0), pickCompatInt(volume["chapter_end"], 0))
	if ending <= 0 {
		return "", false
	}
	if endGlobal >= ending {
		return "本次是全书最后一批章纲，必须在本批最后一章完成大结局，交代主线结果和主要人物归宿。不要再用新危机或悬念引向下一批；本批以完成结局为准。", true
	}
	return fmt.Sprintf("按当前计划，全书在第%d章大结局；从本批开始还剩%d章（含本批），本批之后还剩%d章。请据此安排剧情节奏，逐步加快主线推进和收束，为大结局留足篇幅，不再铺开来不及收回的新主线。", ending, ending-startGlobal+1, ending-endGlobal), false
}

// Finish the original range first. A subsequent request may extend the latest
// volume, but must never consume chapters belonging to an existing successor.
func chapterOutlineBatchEnd(start, count, total, nextVolumeStart, volumeStart int, existingChapters ...int) int {
	end := start + count - 1
	if total > 0 && start <= total && end > total {
		end = total
	}
	if nextVolumeStart > 0 && end >= nextVolumeStart-volumeStart+1 {
		end = nextVolumeStart - volumeStart
	}
	for _, chapter := range existingChapters {
		if chapter > start && chapter <= end {
			end = chapter - 1
		}
	}
	return end
}

func nextVolumeChapterCount(novel, outline, payload map[string]any, start, target int) int {
	if pickCompatInt(firstNonNil(payload, "currentVolumeChapterCount", "current_volume_chapter_count"), 0) <= 0 {
		planned := pickCompatInt(firstNonNil(novel, "planned_volume_count", "plannedVolumeCount"), 0)
		if ranges, err := service.PlanNovelVolumes(target, planned); err == nil {
			for _, span := range ranges {
				if span.Start == start {
					return span.End - span.Start + 1
				}
			}
		}
	}
	count := currentVolumeChapterCount(novel, outline, payload, target)
	if count <= 0 {
		count = 30
	}
	if target >= start && start+count-1 > target {
		count = target - start + 1
	}
	return count
}
