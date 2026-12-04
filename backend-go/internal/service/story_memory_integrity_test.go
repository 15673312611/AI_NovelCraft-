package service

import (
	"strings"
	"testing"
)

func TestReadyStoryMemoryRequiresCheckpointAndMatchingArchive(t *testing.T) {
	s := memoryTestServices(t)
	const ledger = `{"protagonist":{"name":"林川"},"characters":{}}`
	for number, content := range []string{"林川持有玉佩。", "林川走到渡口。"} {
		if err := s.DB.Table("chapters").Create(map[string]any{"id": number + 1, "novel_id": 1, "chapter_number": number + 1, "content": content}).Error; err != nil {
			t.Fatal(err)
		}
	}
	commit := func(number int, content string) {
		t.Helper()
		attempt, err := s.ClaimStoryMemoryIfNeeded(1, number, content)
		if err != nil || attempt == 0 {
			t.Fatalf("did not claim required repair: %d %v", attempt, err)
		}
		if err := s.CommitStoryMemory(1, number, content, ledger, ledger, content, 0, attempt); err != nil {
			t.Fatal(err)
		}
	}
	commit(1, "林川持有玉佩。")
	commit(2, "林川走到渡口。")
	for _, broken := range []string{"", "{}", "null", "[]", "{bad", `{"protagonist":{"name":""}}`} {
		if err := s.DB.Table("chapter_narrative_states").Where("novel_id = 1 AND chapter_number = 1").Update("state_json", broken).Error; err != nil {
			t.Fatal(err)
		}
		status, err := s.StoryMemoryStatus(1, 3)
		if err != nil || status.PendingFrom != 1 || status.PendingCount != 2 || !strings.Contains(status.Chapters[0].LastError, "快照") {
			t.Fatalf("broken checkpoint was accepted: %q %+v %v", broken, status, err)
		}
	}
	// Repair must not skip a ready marker whose result is absent, and it must
	// invalidate the later checkpoint built on that missing basis.
	commit(1, "林川持有玉佩。")
	status, err := s.StoryMemoryStatus(1, 3)
	if err != nil || status.PendingFrom != 2 {
		t.Fatalf("later ledger was reused after replacing its basis: %+v %v", status, err)
	}
	commit(2, "林川走到渡口。")
	if err := s.DB.Where("novel_id = 1 AND chapter_number = 1").Delete(&StoryMemoryArchive{}).Error; err != nil {
		t.Fatal(err)
	}
	status, err = s.StoryMemoryStatus(1, 3)
	if err != nil || status.PendingFrom != 1 || status.ValidThrough != 0 {
		t.Fatalf("snapshot without archive was accepted: %+v %v", status, err)
	}
	if _, err := s.ClaimStoryMemoryIfNeeded(1, 2, "林川走到渡口。"); err == nil {
		t.Fatal("repair skipped the missing preceding archive")
	}
	commit(1, "林川持有玉佩。")
	commit(2, "林川走到渡口。")
	status, err = s.StoryMemoryStatus(1, 3)
	if err != nil || status.PendingCount != 0 || status.ValidThrough != 2 {
		t.Fatalf("successful repair did not reopen writing: %+v %v", status, err)
	}
}

func TestImportedCheckpointMissingArtifactsInvalidatesCoveredPrefix(t *testing.T) {
	s := prepareGraphMigration(t)
	if err := s.EnsureStoryMemorySchema(); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.Table("chapter_narrative_states").Where("novel_id = 1 AND chapter_number = 3").Delete(map[string]any{}).Error; err != nil {
		t.Fatal(err)
	}
	status, err := s.StoryMemoryStatus(1, 4)
	if err != nil || status.PendingFrom != 1 || status.PendingCount != 3 {
		t.Fatalf("missing migration endpoint still certified the prefix: %+v %v", status, err)
	}
}

func TestBlankNovelNeedsNoHistoricalLedger(t *testing.T) {
	s := memoryTestServices(t)
	if err := s.DB.Table("chapters").Create(map[string]any{"id": 1, "novel_id": 1, "chapter_number": 1, "content": ""}).Error; err != nil {
		t.Fatal(err)
	}
	status, err := s.StoryMemoryStatus(1, 2)
	if err != nil || status.PendingCount != 0 || len(status.Chapters) != 0 {
		t.Fatalf("first chapter was blocked by nonexistent history: %+v %v", status, err)
	}
}
