package service

import (
	"math/rand"
	"strings"
	"testing"
)

func TestEditorialStoryEdits(t *testing.T) {
	base := strings.Repeat("庭院里的微风轻轻吹过。", 50) + "林川知道秘密，将玉佩交给苏棠。"
	archive := `{"protagonist":{"name":"林川"},"characters":{"苏棠":{}},"facts":[{"entity":"玉佩","aliases":["信物"],"evidence":"将玉佩交给苏棠"}]}`
	tests := []struct {
		name, content string
		reuse         bool
	}{
		{"标点排版", strings.ReplaceAll(base, "。", "！\n"), true},
		{"单处措辞", strings.Replace(base, "微风", "清风", 1), true},
		{"相隔很远的两处错字", strings.Replace(strings.Replace(base, "庭院", "庭苑", 1), "微风轻轻吹过。林川", "微风轻轻拂过。林川", 1), true},
		{"人物知情度", strings.Replace(base, "知道", "不知道", 1), false},
		{"人物换名", strings.Replace(base, "苏棠", "苏糖", 1), false},
		{"物品归属", strings.Replace(base, "交给苏棠", "交给自己", 1), false},
		{"剧情证据改变", strings.Replace(base, "将玉佩交给", "把信物交给", 1), false},
		{"数字改变", strings.Replace(base, "轻轻", "三次", 1), false},
		{"大段改写", strings.ReplaceAll(base, "微风", "清风"), false},
		{"删除章节", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isEditorialStoryEdit(base, tt.content, archive); got != tt.reuse {
				t.Fatalf("reuse = %v, want %v", got, tt.reuse)
			}
		})
	}
}

func TestStoryEditDistanceAgainstReference(t *testing.T) {
	rng := rand.New(rand.NewSource(17))
	for n := 0; n < 500; n++ {
		a, b := make([]rune, rng.Intn(24)), make([]rune, rng.Intn(24))
		for i := range a {
			a[i] = rune('甲' + rng.Intn(4))
		}
		for i := range b {
			b[i] = rune('甲' + rng.Intn(4))
		}
		row := make([]int, len(b)+1)
		for j := range row {
			row[j] = j
		}
		for i, x := range a {
			prev := row[0]
			row[0] = i + 1
			for j, y := range b {
				cost := 0
				if x != y {
					cost = 1
				}
				old := row[j+1]
				row[j+1] = min(row[j]+1, row[j+1]+1, prev+cost)
				prev = old
			}
		}
		for limit := 1; limit <= 8; limit++ {
			if got := storyEditDistanceWithin(a, b, limit); got != (row[len(b)] <= limit) {
				t.Fatalf("a=%q b=%q distance=%d limit=%d got=%v", string(a), string(b), row[len(b)], limit, got)
			}
		}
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
	// Each save is one letter, but the cumulative rewrite must eventually invalidate.
	for i := 0; i < 10; i++ {
		edited = strings.Replace(edited, "微风", "清风", 1)
		if _, err := s.Chapter.Update(1, map[string]any{"content": edited}); err != nil {
			t.Fatal(err)
		}
	}
	status, _ = s.StoryMemoryStatus(1, 0)
	if status.PendingFrom != 1 || !status.Chapters[1].ReviewRequired {
		t.Fatalf("many small saves hid a rewrite: %+v", status)
	}
	if _, err := s.ClaimStoryMemoryIfNeeded(1, 2, second); err == nil {
		t.Fatal("model work allowed with an invalid predecessor")
	}
}
