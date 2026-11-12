package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"novel-backend-go/internal/service"
)

func extractionTestJSON(evidence, holder string) string {
	change := ledgerTestChange("fact", evidence)
	change.Fact = &StoryFact{Entity: "玉佩", Kind: "持有者", Value: holder}
	raw, _ := json.Marshal(LedgerDelta{SchemaVersion: 2, ChapterSummary: "交接玉佩", Changes: []LedgerChange{change}})
	return string(raw)
}

func TestLedgerExtractionIgnoresCueWithoutModelRetry(t *testing.T) {
	for _, placement := range []string{"top", "change", "fact"} {
		t.Run(placement, func(t *testing.T) {
			content := "林川把玉佩交给苏棠。"
			var payload map[string]any
			if err := json.Unmarshal([]byte(extractionTestJSON(content, "苏棠")), &payload); err != nil {
				t.Fatal(err)
			}
			change := payload["changes"].([]any)[0].(map[string]any)
			target := payload
			if placement == "change" {
				target = change
			} else if placement == "fact" {
				target = change["fact"].(map[string]any)
			}
			target["cue"] = map[string]any{"text": "交接物品的提示"}
			raw, _ := json.Marshal(payload)
			calls := 0
			ledger, err := extractValidatedNarrativeLedger(context.Background(), NarrativeLedger{}, 36, "交接", content, content, func(_ int, _ string) (string, error) {
				calls++
				return string(raw), nil
			})
			if err != nil || calls != 1 || len(ledger.Facts) != 1 || ledger.Facts[0].Value != "苏棠" {
				t.Fatalf("cue should not lose facts or retry: calls=%d ledger=%+v err=%v", calls, ledger, err)
			}
		})
	}
}

func TestLedgerExtractionRepairsInvalidFieldsWithoutLeakingRejectedChanges(t *testing.T) {
	previous := NarrativeLedger{Protagonist: ProtagonistLedger{Name: "林川"}}
	before := cloneNarrativeLedger(previous)
	content := "林川把玉佩交给苏棠。"
	calls := 0
	ledger, err := extractValidatedNarrativeLedger(context.Background(), previous, 1, "渡口", content, content, func(_ int, prompt string) (string, error) {
		calls++
		if calls == 1 {
			return strings.Replace(extractionTestJSON(content, "张伯"), `"scene":"PRESENT"`, `"scene":"INVALID"`, 1), nil
		}
		if !strings.Contains(prompt, "缺少有效 scene/certainty") || !strings.Contains(prompt, content) {
			t.Fatal("correction did not receive the invalid field feedback and original prose")
		}
		return extractionTestJSON(content, "苏棠"), nil
	})
	if err != nil || calls != 2 || len(ledger.Facts) != 1 || ledger.Facts[0].Value != "苏棠" || ledger.SourceHash != service.ContentHash(content) {
		t.Fatalf("bad corrected ledger: %+v, calls %d, err %v", ledger, calls, err)
	}
	if !reflect.DeepEqual(before, cloneNarrativeLedger(previous)) {
		t.Fatal("rejected extraction mutated its prior checkpoint")
	}
}

func TestLedgerExtractionReportsRejectedOutputAndCallFailures(t *testing.T) {
	var attempts []int
	var codes, outputs []string
	diagnostic := func(attempt int, code, raw string, err error) {
		if err == nil {
			t.Fatal("diagnostic without failure")
		}
		attempts = append(attempts, attempt)
		codes = append(codes, code)
		outputs = append(outputs, raw)
	}
	invalid := strings.Replace(extractionTestJSON("交接玉佩", "苏棠"), `"scene":"PRESENT"`, `"scene":"INVALID"`, 1)
	_, err := extractValidatedNarrativeLedger(context.Background(), NarrativeLedger{}, 1, "渡口", "交接玉佩", "prompt", func(attempt int, _ string) (string, error) {
		if attempt == 0 {
			return invalid, nil
		}
		return "", errors.New("provider unavailable")
	}, diagnostic)
	if err == nil || !reflect.DeepEqual(attempts, []int{1, 2}) || !reflect.DeepEqual(codes, []string{"LEDGER_VALIDATION_FAILED", "MODEL_CALL_FAILED"}) || outputs[0] != invalid || outputs[1] != "" {
		t.Fatalf("lost rejection diagnostics: %v %v %v", attempts, codes, err)
	}
}

func TestLedgerExtractionExcerptDifferencesDoNotTriggerCorrection(t *testing.T) {
	content := "林川取出玉佩。苏棠走到他身边。他把玉佩交给苏棠。"
	for _, excerpt := range []string{"他把玉佩交给苏棠！", "林川取出玉佩。……他把玉佩交给苏棠。", "苏棠接过林川的玉佩。", ""} {
		t.Run(excerpt, func(t *testing.T) {
			calls := 0
			ledger, err := extractValidatedNarrativeLedger(context.Background(), NarrativeLedger{}, 3, "渡口", content, content, func(_ int, prompt string) (string, error) {
				calls++
				if !strings.Contains(prompt, "可选的辅助摘录") || !strings.Contains(prompt, "不是更新条件") {
					t.Fatal("runtime contract still requires verbatim excerpts")
				}
				raw := extractionTestJSON(excerpt, "苏棠")
				if excerpt == "" {
					raw = strings.Replace(raw, `"evidence":"",`, "", 1)
				}
				return raw, nil
			})
			if err != nil || calls != 1 || len(ledger.Facts) != 1 || ledger.Facts[0].Value != "苏棠" || ledger.Facts[0].Evidence != excerpt || ledger.Facts[0].SourceChapter != 3 || ledger.Facts[0].SourceHash != service.ContentHash(content) {
				t.Fatalf("excerpt blocked memory or lost provenance: %+v, calls %d, err %v", ledger, calls, err)
			}
		})
	}
}

func TestLedgerExtractionRepeatedFirstChapterUsesCurrentProse(t *testing.T) {
	previous := NarrativeLedger{Protagonist: ProtagonistLedger{Name: "林川"}}
	for _, holder := range []string{"苏棠", "张伯", "林川"} {
		content := "玉佩由" + holder + "持有。"
		calls := 0
		ledger, err := extractValidatedNarrativeLedger(context.Background(), previous, 1, "重写首章", content, content, func(_ int, _ string) (string, error) {
			calls++
			return extractionTestJSON(content, holder), nil
		})
		if err != nil || calls != 1 || len(ledger.Facts) != 1 || ledger.Facts[0].Value != holder || ledger.Facts[0].SourceChapter != 1 || ledger.Facts[0].Evidence != content {
			t.Fatalf("regeneration retained stale facts: %+v, err %v", ledger, err)
		}
	}
}

func TestLedgerExtractionStopsAfterOneCorrectionAndPreservesValidation(t *testing.T) {
	calls := 0
	ledger, err := extractValidatedNarrativeLedger(context.Background(), NarrativeLedger{}, 1, "首章", "苏棠不知道神磨。", "原文", func(_ int, _ string) (string, error) {
		calls++
		return strings.Replace(extractionTestJSON("苏棠不知道神磨！", "苏棠"), `"certainty":"explicit"`, `"certainty":"INVALID"`, 1), nil
	})
	if err == nil || calls != 2 || len(ledger.Facts) != 0 || !strings.Contains(err.Error(), "自动纠正后仍未通过校验") {
		t.Fatalf("invalid fields were accepted or retried indefinitely: %+v, %d, %v", ledger, calls, err)
	}
}

func TestLedgerExtractionCorrectionReceivesRejectedClaimAndKeepsScope(t *testing.T) {
	content := "老汉说秦家妹子被差役抓走了。"
	previous := NarrativeLedger{Protagonist: ProtagonistLedger{Name: "秦烈"}, Characters: map[string]CharacterLedger{"秦家妹子": {ID: stableLedgerID("char", "秦家妹子"), LifeState: "ALIVE", Location: "家中"}}}
	rejected := LedgerDelta{SchemaVersion: 2, ChapterSummary: "秦烈听闻家人遇险。", Changes: []LedgerChange{{Type: "character", Scene: "MENTIONED", Certainty: "claim", Character: &LedgerCharacterChange{Name: "秦家妹子", Location: ledgerTestString("县衙")}}}}
	raw, _ := json.Marshal(rejected)
	calls := 0
	ledger, err := extractValidatedNarrativeLedger(context.Background(), previous, 9, "传话", content, content, func(_ int, prompt string) (string, error) {
		calls++
		if calls == 1 {
			return string(raw), nil
		}
		if !strings.Contains(prompt, string(raw)) || !strings.Contains(prompt, "只能记录为有范围的 fact") || !strings.Contains(prompt, "不能通过直接改为 explicit") {
			t.Fatal("correction cannot locate the rejected operation or preserve uncertainty")
		}
		corrected := LedgerDelta{SchemaVersion: 2, ChapterSummary: rejected.ChapterSummary, Changes: []LedgerChange{{Type: "fact", Scene: "PRESENT", Certainty: "claim", Fact: &StoryFact{Entity: "秦家妹子", Kind: "遭遇", Value: "被差役抓走", Perspective: "老汉"}}}}
		data, _ := json.Marshal(corrected)
		return string(data), nil
	})
	if err != nil || calls != 2 {
		t.Fatalf("correction failed: calls=%d err=%v", calls, err)
	}
	if ledger.Characters["秦家妹子"].Location != "家中" || len(ledger.Facts) != 1 || ledger.Facts[0].Certainty != "claim" || ledger.Facts[0].Perspective != "老汉" {
		t.Fatalf("unconfirmed report changed world state: %+v", ledger)
	}
}

func TestLedgerExtractionDoesNotRetryProviderFailureOrCancelledContext(t *testing.T) {
	providerErr := errors.New("provider unavailable")
	calls := 0
	call := func(_ int, _ string) (string, error) { calls++; return "", providerErr }
	_, err := extractValidatedNarrativeLedger(context.Background(), NarrativeLedger{}, 1, "首章", "正文", "正文", call)
	if !errors.Is(err, providerErr) || calls != 2 {
		t.Fatalf("expected one bounded provider retry: %d, %v", calls, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = extractValidatedNarrativeLedger(ctx, NarrativeLedger{}, 1, "首章", "正文", "正文", call)
	if !errors.Is(err, context.Canceled) || calls != 2 {
		t.Fatalf("cancelled extraction called provider: %d, %v", calls, err)
	}
}
