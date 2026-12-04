package handlers

import (
	"context"
	"encoding/json"
	"novel-backend-go/internal/service"
	"strings"
	"testing"
)

func TestLedgerRejectedOutputIsLoggedAndSuccessfulMemoryRepairResolvesHistory(t *testing.T) {
	s := ledgerTestServices(t)
	if err := s.EnsureApplicationErrorLogSchema(); err != nil {
		t.Fatal(err)
	}
	const prose = "秦烈将玉佩交给苏棠。"
	if err := s.DB.Table("chapters").Create(map[string]any{"id": 1, "novel_id": 1, "chapter_number": 1, "title": "渡口", "content": prose}).Error; err != nil {
		t.Fatal(err)
	}
	attempt, err := s.ClaimStoryMemoryIfNeeded(1, 1, prose)
	if err != nil {
		t.Fatal(err)
	}
	entry := service.ApplicationErrorLog{Module: "ledger", Operation: "narrative_ledger_roll", NovelID: 1, ChapterNumber: 1, Model: "test-model", SourceHash: service.ContentHash(prose)}
	trace := s.BeginErrorTrace(entry)
	invalid := strings.Replace(extractionTestJSON(prose, "苏棠"), `"scene":"PRESENT"`, `"scene":"INVALID"`, 1)
	_, failure := extractValidatedNarrativeLedger(context.Background(), NarrativeLedger{}, 1, "渡口", prose, "prompt", func(_ int, _ string) (string, error) { return invalid, nil }, trace.Record)
	if failure == nil {
		t.Fatal("invalid extraction accepted")
	}
	trace.Finish(failure)
	if err := s.FailStoryMemory(1, 1, service.ContentHash(prose), attempt, "test-model", failure); err != nil {
		t.Fatal(err)
	}
	status, err := s.StoryMemoryStatus(1, 0)
	if err != nil || status.ValidThrough != 0 || status.PendingCount != 1 || status.Chapters[0].State != "failed" {
		t.Fatalf("failed ledger lost memory gate: %+v %v", status, err)
	}
	var rows []service.ApplicationErrorLog
	if err := s.DB.Order("id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].Details != invalid || rows[1].Attempt != 2 || rows[1].Status != "FAILED" {
		t.Fatalf("lost rejected output: %+v", rows)
	}
	attempt, err = s.ClaimStoryMemoryIfNeeded(1, 1, prose)
	if err != nil {
		t.Fatal(err)
	}
	repaired := s.BeginErrorTrace(entry)
	archive, err := extractValidatedNarrativeLedger(context.Background(), NarrativeLedger{}, 1, "渡口", prose, "prompt", func(_ int, _ string) (string, error) { return extractionTestJSON(prose, "苏棠"), nil }, repaired.Record)
	if err != nil {
		t.Fatal(err)
	}
	full, _ := json.Marshal(archive)
	snapshot, _ := json.Marshal(projectNarrativeLedger(archive, 2, ""))
	if err := s.CommitStoryMemory(1, 1, prose, string(snapshot), string(full), archive.ChapterSummary, 0, attempt); err != nil {
		t.Fatal(err)
	}
	repaired.Finish(nil)
	status, err = s.StoryMemoryStatus(1, 0)
	if err != nil || status.ValidThrough != 1 || status.PendingCount != 0 {
		t.Fatalf("repair did not restore memory: %+v %v", status, err)
	}
	s.DB.Order("id").Find(&rows)
	if len(rows) != 2 || rows[0].Status != "RECOVERED" || rows[1].Status != "RECOVERED" || rows[1].ResolvedAt == nil {
		t.Fatalf("recovery lost history: %+v", rows)
	}
	var stored string
	s.DB.Table("chapters").Where("id=1").Pluck("content", &stored)
	if stored != prose {
		t.Fatal("logging changed saved prose")
	}
}
