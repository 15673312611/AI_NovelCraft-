package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"novel-backend-go/internal/service"
)

func TestLedgerCompactionTimeoutCancelsCallAndRetainsOriginals(t *testing.T) {
	ledger, _ := orbitalLedgerFixture(t)
	s := ledgerTestServices(t)
	h := &CompatHandler{services: s}
	if err := s.DB.Exec("CREATE TABLE system_ai_config (config_key VARCHAR(120), config_value LONGTEXT)").Error; err != nil {
		t.Fatal(err)
	}
	s.Schema.MarkTableExists("system_ai_config")
	if err := s.DB.Table("system_ai_config").Create(map[string]any{"config_key": "ledger.policy.novel.1", "config_value": `{"compaction":{"minNewChapters":1,"timeoutSeconds":1,"leaseSeconds":2}}`}).Error; err != nil {
		t.Fatal(err)
	}
	commitCompactionTestChapter(t, s, ledger, 1)
	start := time.Now()
	err := h.consolidateLedgerWithCall(context.Background(), 1, 2, func(callCtx context.Context, prompt string) (string, error) {
		deadline, ok := callCtx.Deadline()
		if !ok || deadline.After(start.Add(2*time.Second)) {
			t.Fatal("provider request can outlive the claim lease")
		}
		if err := h.consolidateLedgerWithCall(context.Background(), 1, 2, func(context.Context, string) (string, error) {
			t.Fatal("running model call was claimed again")
			return "", nil
		}); err != nil {
			t.Fatal(err)
		}
		<-callCtx.Done()
		// A provider or adapter that returns JSON after cancellation must not
		// accidentally publish the timed-out result.
		var input struct {
			Records []LedgerReadRecord `json:"records"`
		}
		if err := json.Unmarshal([]byte(prompt[strings.LastIndex(prompt, "\n")+1:]), &input); err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(compactionTestResponse(input.Records))
		return string(raw), nil
	})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("timed-out response was accepted: %v", err)
	}
	var row service.LedgerCompaction
	if err := s.DB.First(&row).Error; err != nil || row.State != "failed" || row.ViewJSON != "" {
		t.Fatalf("late result became visible: %+v %v", row, err)
	}
	status, err := s.StoryMemoryStatus(1, 2)
	if err != nil || requireReadyStoryMemory(status) != nil {
		t.Fatalf("optional timeout invalidated original memory: %+v %v", status, err)
	}
	if !strings.Contains(h.storyRecallBlock(1, 2, "Rhea Kaito Helix Module"), ledger.Facts[0].Value) {
		t.Fatal("outline did not fall back to originals after timeout")
	}
}
