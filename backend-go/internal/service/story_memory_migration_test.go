package service

import (
	"testing"
	"time"
)

func TestLegacySnapshotsAreAdoptedWithoutExtraction(t *testing.T) {
	s := memoryTestServices(t)
	proseTime := time.Now().Add(-time.Hour).Truncate(time.Second)
	valid := `{"protagonist":{"name":"林川"},"characters":{}}`
	for i, snapshot := range []string{valid, valid, "bad JSON"} {
		number := i + 1
		if err := s.DB.Table("chapters").Create(map[string]any{"id": number, "novel_id": 1, "chapter_number": number, "title": "旧章节", "content": "庭院里刮起微风。", "updated_at": proseTime}).Error; err != nil {
			t.Fatal(err)
		}
		ledgerTime := proseTime.Add(time.Minute)
		if number == 2 {
			ledgerTime = proseTime.Add(-time.Minute)
		}
		if err := s.DB.Table("chapter_narrative_states").Create(map[string]any{"novel_id": 1, "chapter_number": number, "state_json": snapshot, "created_at": ledgerTime, "updated_at": ledgerTime}).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := s.EnsureStoryMemorySchema(); err != nil {
		t.Fatal(err)
	}
	status, err := s.StoryMemoryStatus(1, 0)
	if err != nil || status.ValidThrough != 1 || status.PendingFrom != 2 {
		t.Fatalf("legacy adoption failed: %+v %v", status, err)
	}
	var job ChapterMemoryJob
	if err := s.DB.Where("novel_id = 1 AND chapter_number = 1").Take(&job).Error; err != nil {
		t.Fatal(err)
	}
	if job.AttemptCount != 0 || job.SourceContent == "" {
		t.Fatal("legacy snapshot triggered extraction or lost its baseline")
	}
	if err := s.DB.Model(&job).Update("state", "stale").Error; err != nil {
		t.Fatal(err)
	}
	if err := s.EnsureStoryMemorySchema(); err != nil {
		t.Fatal(err)
	}
	status, _ = s.StoryMemoryStatus(1, 0)
	if status.PendingFrom != 1 {
		t.Fatal("restart overwrote a current invalidation")
	}
}
