package handlers

import (
	"strings"
	"testing"
)

func TestChapterOutlineBatchRangeAllowsContinuationWithoutOverlappingVolumes(t *testing.T) {
	for _, tc := range []struct {
		name                            string
		start, count, total, next, base int
		want                            int
	}{
		{"clip original final batch", 76, 10, 80, 0, 166, 80},
		{"append after original ending", 81, 10, 80, 0, 166, 90},
		{"append another batch", 91, 5, 90, 0, 166, 95},
		{"keep existing next volume", 81, 10, 80, 246, 166, 80},
		{"stop at successor even with stale range", 76, 10, 100, 246, 166, 80},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := chapterOutlineBatchEnd(tc.start, tc.count, tc.total, tc.next, tc.base); got != tc.want {
				t.Fatalf("end = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestNextVolumeCanExceedOriginalPlan(t *testing.T) {
	novel := map[string]any{"target_total_chapters": 245, "planned_volume_count": 3}
	for _, tc := range []struct{ start, want int }{{165, 81}, {246, 82}, {328, 82}} {
		if got := nextVolumeChapterCount(novel, nil, nil, tc.start, 245); got != tc.want {
			t.Fatalf("start %d: count = %d, want %d", tc.start, got, tc.want)
		}
	}
	if got := chapterOutlineBatchEnd(3, 5, 10, 0, 1, 5, 8); got != 4 {
		t.Fatalf("batch after a deleted middle outline ends at %d, want 4", got)
	}
}

func TestFirstMissingOutlineChapter(t *testing.T) {
	if got := firstMissingOutlineChapter(0, map[int]bool{}); got != 1 {
		t.Fatalf("empty-volume batch starts at %d, want 1", got)
	}
	if got := firstMissingOutlineChapter(2, map[int]bool{3: true, 4: true, 6: true}); got != 5 {
		t.Fatalf("batch skips middle outline gap and starts at %d, want 5", got)
	}
}

func TestEndingHintsFollowPlanningAndExtension(t *testing.T) {
	novel := map[string]any{"target_total_chapters": 245, "planned_volume_count": 3}
	for _, tc := range []struct {
		name            string
		volume, end     int
		start, batchEnd int
		hasLater, final bool
		want            string
	}{
		{"ordinary volume", 1, 82, 71, 80, false, false, ""},
		{"remaining chapters", 3, 245, 226, 235, false, false, "本批之后还剩10章"},
		{"final batch", 3, 245, 236, 245, false, true, "必须在本批最后一章完成大结局"},
		{"shorter final volume", 3, 230, 226, 230, false, true, "必须在本批最后一章完成大结局"},
		{"extra batch can close story", 3, 255, 246, 255, false, true, "必须在本批最后一章完成大结局"},
		{"earlier volume after adding successor", 3, 245, 236, 245, true, false, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hint, final := chapterOutlineEndingHint(novel, nil, map[string]any{
				"volume_number": tc.volume, "chapter_end": tc.end, "has_later_volume": tc.hasLater,
			}, tc.start, tc.batchEnd)
			if final != tc.final || (tc.want == "" && hint != "") || !strings.Contains(hint, tc.want) {
				t.Fatalf("hint %q, final %v; want %q, final %v", hint, final, tc.want, tc.final)
			}
		})
	}
	if hint, _ := chapterOutlineEndingHint(novel, nil, map[string]any{"volume_number": 3, "chapter_end": 245}, 226, 235); !strings.Contains(hint, "还剩20章（含本批）") {
		t.Fatalf("remaining count should include the current batch: %s", hint)
	}
}

func TestEndingHintsReachCurrentAndNextBlueprints(t *testing.T) {
	h := &CompatHandler{}
	novel := map[string]any{"title": "测试小说", "target_total_chapters": 245, "planned_volume_count": 3}
	for _, number := range []int{1, 3} {
		payload := map[string]any{"currentVolumeNumber": number, "currentVolumeOnly": true, "currentVolumeChapterStart": 165, "currentVolumeChapterEnd": 245}
		if number == 1 {
			payload["currentVolumeChapterStart"], payload["currentVolumeChapterEnd"] = 1, 82
		}
		preview := h.buildCurrentVolumePreviewMessages(novel, "故事方向", "", "", "", payload)
		legacy := h.buildConfirmedOutlineVolumePrompt(novel, nil, payload, 1, 0)
		for _, prompt := range []string{preview[1].Content, legacy} {
			if got := strings.Contains(prompt, "必须在本卷给出全书大结局"); got != (number == 3) {
				t.Fatalf("volume %d: unexpected ending instruction in %s", number, prompt)
			}
		}
	}
	for _, number := range []int{3, 4} {
		messages := h.buildNextVolumeBlueprintMessages(novel, nil, nil, nil, number, 165, 81)
		if !strings.Contains(messages[1].Content, "必须在本卷给出全书大结局") {
			t.Fatalf("last or extended volume %d missing ending instruction", number)
		}
	}
}

func TestSingleVolumeAndChapterTargetFallbackGetEndingHint(t *testing.T) {
	if hint := volumeEndingHint(map[string]any{"planned_volume_count": 1}, nil, 1, 50); hint == "" {
		t.Fatal("single planned volume must close the story")
	}
	if hint := volumeEndingHint(nil, map[string]any{"target_chapter_count": 50}, 2, 50); hint == "" {
		t.Fatal("outline chapter target should identify the final volume")
	}
	if hint := volumeEndingHint(nil, nil, 1, 50); hint != "" {
		t.Fatal("unknown plan must not force the first volume to end the story")
	}
}
