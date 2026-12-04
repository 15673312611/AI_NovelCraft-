package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestSanitizeErrorLogPreservesDiagnosticAndRedactsSecrets(t *testing.T) {
	raw := "第6章 unknown field perspective; Bearer bearer-value; api_key=plain-key password='quoted value' " + `{"token":"json-secret","authorization":"Bearer auth-value"}` + " https://example.com/api?key=query-secret&name=a sk-abcdefghijklmnopqrstuvwxyz"
	result := SanitizeErrorLog(raw, 8000)
	for _, secret := range []string{"bearer-value", "plain-key", "quoted value", "json-secret", "auth-value", "query-secret", "sk-abcdefghijklmnopqrstuvwxyz"} {
		if strings.Contains(result, secret) {
			t.Fatalf("secret %q not redacted: %s", secret, result)
		}
	}
	for _, expected := range []string{"第6章 unknown field perspective", "https://example.com/api?[REDACTED]"} {
		if !strings.Contains(result, expected) {
			t.Fatalf("lost diagnostic %q: %s", expected, result)
		}
	}
	for _, limit := range []int{-1, 0, 1, 5, 100, 191} {
		value := SanitizeErrorLog(strings.Repeat("正文🙂", 300), limit)
		if !utf8.ValidString(value) || (limit >= 0 && utf8.RuneCountInString(value) > limit) {
			t.Fatalf("invalid truncation for %d", limit)
		}
	}
	if got := SanitizeErrorLog(`json: unknown field "perspective"`, 8000); got != `json: unknown field "perspective"` {
		t.Fatal(got)
	}
}

func TestErrorTraceFailureRecoveryAndVersionIsolation(t *testing.T) {
	s := memoryTestServices(t)
	if err := s.EnsureApplicationErrorLogSchema(); err != nil {
		t.Fatal(err)
	}
	entry := ApplicationErrorLog{Module: "ledger", Operation: "narrative_ledger_roll", NovelID: 1, ChapterNumber: 6, UserID: 5, SourceHash: ContentHash("正文"), Model: "first-model"}
	ctx, request := WithErrorLogRequest(context.Background())
	trace := s.BeginErrorTrace(entry, ctx)
	trace.Record(1, "LEDGER_VALIDATION_FAILED", `{"perspective":"秦烈","api_key":"secret-value"}`, errors.New("unknown field perspective"))
	trace.SetModel("retry-model")
	trace.Record(2, "LEDGER_VALIDATION_FAILED", "rejected correction", errors.New("invalid certainty"))
	trace.Finish(errors.New("账本提取自动纠正后仍未通过校验: invalid certainty"))
	if !request.Detailed.Load() {
		t.Fatal("detailed failure did not suppress fallback")
	}
	var rows []ApplicationErrorLog
	s.DB.Order("id").Find(&rows)
	if len(rows) != 2 || !strings.HasPrefix(rows[0].TraceID, request.ID+"-") || rows[0].Status != "FAILED" || rows[1].Status != "FAILED" || rows[1].Model != "retry-model" || strings.Contains(rows[0].Details, "secret-value") {
		t.Fatalf("bad failed records: %+v", rows)
	}
	different := entry
	different.SourceHash = ContentHash("新正文")
	other := s.BeginErrorTrace(different)
	other.Record(1, "LEDGER_VALIDATION_FAILED", "", errors.New("other version"))
	other.Finish(errors.New("other version"))
	otherChapter := entry
	otherChapter.ChapterNumber = 7
	next := s.BeginErrorTrace(otherChapter)
	next.Record(1, "LEDGER_VALIDATION_FAILED", "", errors.New("next chapter"))
	next.Finish(errors.New("next chapter"))
	s.BeginErrorTrace(entry).Finish(nil)
	s.DB.Order("id").Find(&rows)
	if len(rows) != 4 {
		t.Fatalf("success created fake failure: %d", len(rows))
	}
	if rows[0].Status != "RECOVERED" || rows[1].Status != "RECOVERED" || rows[0].ResolvedAt == nil || rows[2].Status != "FAILED" || rows[3].Status != "FAILED" {
		t.Fatalf("recovery crossed prose version or chapter: %+v", rows)
	}
	corrected := s.BeginErrorTrace(different)
	corrected.Record(1, "LEDGER_VALIDATION_FAILED", "", errors.New("auto corrected"))
	corrected.Finish(nil)
	var count int64
	s.DB.Model(&ApplicationErrorLog{}).Where("source_hash = ? AND status = ?", different.SourceHash, "RECOVERED").Count(&count)
	if count != 2 {
		t.Fatalf("automatic correction not resolved: %d", count)
	}
	ctx2, request2 := WithErrorLogRequest(context.Background())
	auto := s.BeginErrorTrace(entry, ctx2)
	auto.Record(1, "LEDGER_VALIDATION_FAILED", "bad", errors.New("fixed"))
	auto.Finish(nil)
	if request2.Detailed.Load() {
		t.Fatal("recovered failure would hide a later unrelated stream error")
	}
	sameRequest := s.BeginErrorTrace(entry, ctx2)
	if auto.entry.TraceID == sameRequest.entry.TraceID {
		t.Fatal("different workflows share one trace")
	}
}

func TestErrorTraceRecordsCommitFailureAfterRejectedExtraction(t *testing.T) {
	s := memoryTestServices(t)
	if err := s.EnsureApplicationErrorLogSchema(); err != nil {
		t.Fatal(err)
	}
	trace := s.BeginErrorTrace(ApplicationErrorLog{Module: "ledger", Operation: "test", NovelID: 1})
	trace.Record(1, "LEDGER_VALIDATION_FAILED", "bad json", errors.New("unknown field"))
	trace.Finish(errors.New("database commit failed"))
	var rows []ApplicationErrorLog
	s.DB.Order("id").Find(&rows)
	if len(rows) != 2 || rows[1].Message != "database commit failed" || rows[1].Status != "FAILED" {
		t.Fatalf("lost final commit failure: %+v", rows)
	}
}
