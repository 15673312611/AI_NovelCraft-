package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"novel-backend-go/internal/service"
)

func commitCompactionTestChapter(t *testing.T, s *service.Services, ledger NarrativeLedger, chapter int) {
	t.Helper()
	body := fmt.Sprintf("Rhea and Kaito dock at station %d with the sealed module.", chapter)
	if err := s.DB.Table("chapters").Create(map[string]any{"id": chapter, "novel_id": 1, "chapter_number": chapter, "content": body}).Error; err != nil {
		t.Fatal(err)
	}
	ledger.SourceChapter, ledger.SourceHash = chapter, service.ContentHash(body)
	ledger.SchemaVersion, ledger.Complete = 2, true
	for i := range ledger.EndScenes {
		ledger.EndScenes[i].SourceChapter = chapter
	}
	attempt, err := s.ClaimStoryMemoryIfNeeded(1, chapter, body)
	if err != nil || attempt == 0 {
		t.Fatalf("claim chapter %d: %d %v", chapter, attempt, err)
	}
	state, _ := json.Marshal(ledger)
	projection, _ := json.Marshal(projectNarrativeLedger(ledger, chapter+1, ""))
	if err := s.CommitStoryMemory(1, chapter, body, string(projection), string(state), ledger.ChapterSummary, 0, attempt); err != nil {
		t.Fatal(err)
	}
}

func TestLedgerCompactionBatchTriggerReuseAndInternalDiagnostics(t *testing.T) {
	ledger, _ := orbitalLedgerFixture(t) // load before isolated helper changes cwd
	s := ledgerTestServices(t)
	h := &CompatHandler{services: s}
	calls := 0
	fake := func(_ context.Context, prompt string) (string, error) {
		calls++
		var input struct {
			Records []LedgerReadRecord `json:"records"`
		}
		if err := json.Unmarshal([]byte(prompt[strings.LastIndex(prompt, "\n")+1:]), &input); err != nil {
			t.Fatal(err)
		}
		ids := []string{}
		for _, record := range input.Records {
			if record.MemoryType == "EVENT" && !record.protected() {
				ids = append(ids, record.ID)
			}
			if calls > 1 && (record.ID == "f_event1" || record.ID == "f_event2") {
				t.Fatal("next batch reloaded history already summarized")
			}
		}
		view := compactionTestResponse(input.Records, ledgerHistoryGroup{SourceIDs: ids, Summary: "Rhea's completed transfers and relay crossing are archived."})
		raw, _ := json.Marshal(view)
		return string(raw), nil
	}
	for number := 1; number <= 4; number++ {
		commitCompactionTestChapter(t, s, ledger, number)
	}
	if err := h.consolidateLedgerWithCall(context.Background(), 1, 5, fake); err != nil || calls != 0 {
		t.Fatalf("premature call: %d %v", calls, err)
	}
	for number := 5; number <= 8; number++ {
		commitCompactionTestChapter(t, s, ledger, number)
	}
	if err := h.consolidateLedgerWithCall(context.Background(), 1, 9, fake); err != nil || calls != 1 {
		t.Fatalf("first consolidation: %d %v", calls, err)
	}
	if err := h.consolidateLedgerWithCall(context.Background(), 1, 9, fake); err != nil || calls != 1 {
		t.Fatalf("same revision paid twice: %d %v", calls, err)
	}
	row, err := s.LatestLedgerCompaction(1, 9, ledgerPolicyHash(service.DefaultLedgerPolicy()))
	if err != nil || row == nil || row.ThroughChapter != 8 {
		t.Fatalf("missing ready view: %+v %v", row, err)
	}
	for _, task := range []string{"writing", "continuation", "editing", "review"} {
		prepared, err := h.buildStoryContext(1, 9, task, map[string]any{"chapterContent": "R-7 asks Pilot K to inspect HMX and remember Mira."})
		if err != nil {
			t.Fatalf("%s: %v", task, err)
		}
		text := ""
		for _, msg := range prepared.Messages {
			text += msg.Content
		}
		for _, idx := range []int{0, 2, 3, 5} {
			if !strings.Contains(text, ledger.Facts[idx].Value) {
				t.Errorf("%s lost %s", task, ledger.Facts[idx].ID)
			}
		}
		raw, _ := json.Marshal(prepared)
		if strings.Contains(string(raw), `"ledgerSelection"`) || strings.Contains(string(raw), `"stats"`) || strings.Contains(string(raw), `sourceRevisions`) {
			t.Fatal("internal diagnostic data exposed in customer JSON")
		}
	}
	broad := h.storyRecallBlock(1, 9, "Rhea")
	if !strings.Contains(broad, "completed transfers") || !strings.Contains(broad, ledger.Facts[0].Value) || !strings.Contains(broad, ledger.SeedBank[0].Clue) {
		t.Fatal("outline lost historical summary or current constraints")
	}
	for number := 9; number <= 12; number++ {
		commitCompactionTestChapter(t, s, ledger, number)
	}
	if err := h.consolidateLedgerWithCall(context.Background(), 1, 13, fake); err != nil || calls != 1 {
		t.Fatalf("interval counted old chapters again: %d %v", calls, err)
	}
	ledger.Facts = append(ledger.Facts, StoryFact{ID: "later_transfer", Entity: "Rhea", Kind: "route/new", Value: "Rhea completed another transfer.", MemoryType: "EVENT", Persistence: "EPISODIC", Certainty: "explicit", SourceChapter: 13})
	commitCompactionTestChapter(t, s, ledger, 13)
	if err := h.consolidateLedgerWithCall(context.Background(), 1, 14, fake); err != nil || calls != 2 {
		t.Fatalf("next batch did not consolidate: %d %v", calls, err)
	}
	var views int64
	if err := s.DB.Model(&service.LedgerCompaction{}).Where("novel_id = ? AND state = ?", 1, "ready").Count(&views).Error; err != nil || views != 1 {
		t.Fatalf("cumulative derived views kept growing: %d %v", views, err)
	}
	// Author correction invalidates the derived view while retaining original archives.
	archive, err := h.readStoryArchive(1, 14)
	if err != nil {
		t.Fatal(err)
	}
	archive.Facts[0].Value = "Author corrected the implant limitation."
	raw, _ := json.Marshal(archive)
	snapshot, _ := json.Marshal(projectNarrativeLedger(archive, 14, ""))
	if err := s.SaveStoryMemoryOverride(1, 13, string(snapshot), string(raw), 1); err != nil {
		t.Fatal(err)
	}
	if row, err := s.LatestLedgerCompaction(1, 14, ledgerPolicyHash(service.DefaultLedgerPolicy())); err != nil || row != nil {
		t.Fatalf("author correction reused a stale summary: %+v %v", row, err)
	}
}

func TestLedgerCompactionLeaseRejectsConcurrentAndExpiredWriters(t *testing.T) {
	ledger, _ := orbitalLedgerFixture(t)
	s := ledgerTestServices(t)
	commitCompactionTestChapter(t, s, ledger, 1)
	revision, err := service.StoryMemoryRevision(s.DB, 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	const hash = "test-policy"
	var tickets []*service.LedgerCompaction
	var mutex sync.Mutex
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ticket, err := s.ClaimLedgerCompaction(1, 1, revision, hash, 300)
			if err != nil {
				t.Error(err)
			}
			if ticket != nil {
				mutex.Lock()
				tickets = append(tickets, ticket)
				mutex.Unlock()
			}
		}()
	}
	wg.Wait()
	if len(tickets) != 1 {
		t.Fatalf("concurrent consolidation claims=%d", len(tickets))
	}
	old := *tickets[0]
	if err := s.DB.Model(&service.LedgerCompaction{}).Where("id = ?", old.ID).Update("updated_at", time.Now().Add(-10*time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	newTicket, err := s.ClaimLedgerCompaction(1, 1, revision, hash, 300)
	if err != nil || newTicket == nil || newTicket.Attempt <= old.Attempt {
		t.Fatalf("lease retry: %+v %v", newTicket, err)
	}
	if err := s.FinishLedgerCompaction(old, `{}`, nil); err == nil {
		t.Fatal("expired writer committed over replacement lease")
	}
	if err := s.FinishLedgerCompaction(*newTicket, `{}`, nil); err != nil {
		t.Fatal(err)
	}
	commitCompactionTestChapter(t, s, ledger, 2)
	revision2, _ := service.StoryMemoryRevision(s.DB, 1, 3)
	editingTicket, err := s.ClaimLedgerCompaction(1, 2, revision2, hash, 300)
	if err != nil || editingTicket == nil {
		t.Fatalf("edit-race claim: %v", err)
	}
	if err := s.DB.Table("chapters").Where("id = 2").Update("content", "Chapter two changes during AI consolidation.").Error; err != nil {
		t.Fatal(err)
	}
	if err := s.FinishLedgerCompaction(*editingTicket, `{}`, nil); err == nil {
		t.Fatal("changed source committed after AI response")
	}
	if err := s.DB.Table("chapters").Where("id = 1").Update("content", "Author changes the already summarized chapter.").Error; err != nil {
		t.Fatal(err)
	}
	if row, err := s.LatestLedgerCompaction(1, 2, hash); err != nil || row != nil {
		t.Fatalf("edited prose retained stale view: %+v %v", row, err)
	}
}

func TestLedgerCompactionFailureKeepsValidOriginalMemory(t *testing.T) {
	ledger, _ := orbitalLedgerFixture(t)
	s := ledgerTestServices(t)
	h := &CompatHandler{services: s}
	// An internal override exercises configurable batch sizes without UI settings.
	if err := s.DB.Exec("CREATE TABLE system_ai_config (config_key VARCHAR(120), config_value LONGTEXT)").Error; err != nil {
		t.Fatal(err)
	}
	s.Schema.MarkTableExists("system_ai_config")
	if err := s.DB.Table("system_ai_config").Create(map[string]any{"config_key": "ledger.policy.novel.1", "config_value": `{"compaction":{"minNewChapters":2}}`}).Error; err != nil {
		t.Fatal(err)
	}
	for chapter := 1; chapter <= 2; chapter++ {
		commitCompactionTestChapter(t, s, ledger, chapter)
	}
	err := h.consolidateLedgerWithCall(context.Background(), 1, 3, func(context.Context, string) (string, error) { return "", errors.New("fake provider unavailable") })
	if err == nil {
		t.Fatal("provider failure was not reported internally")
	}
	status, err := s.StoryMemoryStatus(1, 3)
	if err != nil || requireReadyStoryMemory(status) != nil {
		t.Fatalf("optional failure broke authoritative memory: %+v %v", status, err)
	}
	if !strings.Contains(h.storyRecallBlock(1, 3, "Rhea Kaito Helix Module"), ledger.Facts[0].Value) {
		t.Fatal("outline failed to fall back to originals")
	}
	var row service.LedgerCompaction
	if err := s.DB.First(&row).Error; err != nil || row.State != "failed" {
		t.Fatalf("failed view not isolated: %+v %v", row, err)
	}
	policy, err := s.LedgerPolicy(1)
	if err != nil || policy.Compaction.MinNewChapters != 2 || policy.Budget("writing").MaxCharacters != 6000 {
		t.Fatalf("partial internal override changed other policy: %+v %v", policy, err)
	}
}
