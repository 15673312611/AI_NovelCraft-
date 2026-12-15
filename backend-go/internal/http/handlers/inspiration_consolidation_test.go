package handlers

import (
	"context"
	"errors"
	"strings"
	"testing"

	"novel-backend-go/internal/service"
)

func TestConsolidationCorrectsJSONOnceWithOriginalInput(t *testing.T) {
	for _, recover := range []bool{false, true} {
		calls, reports := 0, 0
		input := `{"candidates":[{"id":17}]}`
		validate := func(raw string) error {
			var delta service.InspirationDelta
			return decodeInspirationConsolidation(raw, &delta)
		}
		err := consolidateValidatedInspirations(context.Background(), inspirationConsolidationMessages("后台编辑的提示词", input), validate, func(messages []service.AIMessage, check func(string) error) (string, error) {
			calls++
			if len(messages) != 2 || messages[1].Content != input || !strings.Contains(messages[0].Content, "后台编辑的提示词") || strings.Contains(messages[0].Content, "keep|merge|discard") {
				t.Fatal("correction changed input, lost template or includes ambiguous enum example")
			}
			if calls == 2 && (!strings.Contains(messages[0].Content, "程序校验反馈") || strings.Contains(messages[0].Content, "rejected speculation")) {
				t.Fatal("missing diagnostic or leaked rejected speculation")
			}
			raw := `{title:"rejected speculation"}`
			if calls == 2 && recover {
				raw = `{"actions":[],"resolutions":[]}`
			}
			if err := check(raw); err != nil {
				return raw, &service.AIOutputValidationError{Err: err}
			}
			return raw, nil
		}, func(attempt int, code, raw string, err error) {
			reports++
			if attempt != reports || code != "CONSOLIDATION_VALIDATION_FAILED" || err == nil || raw == "" {
				t.Fatal("validation attempt was not logged accurately")
			}
		})
		if calls != 2 || (err == nil) != recover || reports != 2-boolInt(recover) {
			t.Fatalf("recover=%t calls=%d reports=%d err=%v", recover, calls, reports, err)
		}
	}
}

func TestInspirationConsolidationAcceptsSingleWrappedObject(t *testing.T) {
	const object = `{"actions":[{"candidateId":17,"action":"keep","reason":"保留括号 { 与 ]"}],"resolutions":[]}`
	for _, raw := range []string{object, object + "\n整合完毕。", "以下是整合结果：\n```json\n" + object + "\n```\n完成。"} {
		var delta service.InspirationDelta
		if err := decodeInspirationConsolidation(raw, &delta); err != nil || len(delta.Actions) != 1 || delta.Actions[0].CandidateID != 17 {
			t.Fatalf("cannot recover single complete object: %+v, %v", delta, err)
		}
	}
	for _, raw := range []string{object + `{"id":3}`, object + `{"actions":`, object + `[]`, object + `true`, `[` + object + `]`, `{"actions":[],"resolutions":[],"entries":[]}`} {
		var delta service.InspirationDelta
		if err := decodeInspirationConsolidation(raw, &delta); err == nil {
			t.Fatalf("accepted ambiguous or unknown data: %s", raw)
		}
	}
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func TestConsolidationDoesNotRetryProviderBillingOrCancelledRequests(t *testing.T) {
	for _, failure := range []error{errors.New("provider failed"), errors.New("billing failed")} {
		calls := 0
		call := func(_ []service.AIMessage, _ func(string) error) (string, error) { calls++; return "", failure }
		ctx, cancel := context.WithCancel(context.Background())
		messages := inspirationConsolidationMessages("规则", "数据")
		if err := consolidateValidatedInspirations(ctx, messages, nil, call, nil); !errors.Is(err, failure) || calls != 1 {
			t.Fatalf("unexpected retry: calls=%d err=%v", calls, err)
		}
		cancel()
		if err := consolidateValidatedInspirations(ctx, messages, nil, call, nil); !errors.Is(err, context.Canceled) || calls != 1 {
			t.Fatalf("called provider after cancellation: calls=%d err=%v", calls, err)
		}
	}
}

func TestOutlineInspirationPlansValidatedBeforeBilling(t *testing.T) {
	snapshot := &inspirationOutlineSnapshot{Entries: []service.InspirationEntry{{ID: 7, Stage: "POOL", Status: "UNUSED"}}}
	for _, tc := range []struct {
		id             int64
		action, detail string
		valid          bool
	}{
		{7, "ADVANCE", "追问信的来源", true},
		{8, "ADVANCE", "追问信的来源", false},
		{7, "INVALID", "追问信的来源", false},
		{7, "ADVANCE", "", false},
	} {
		outlines := []map[string]any{{"chapterInVolume": 2, "inspirationUses": []service.InspirationPlan{{ID: tc.id, Action: tc.action, Detail: tc.detail}}}}
		err := validateOutlineInspirationPlans(outlines, snapshot, 20, 21, 21)
		if (err == nil) != tc.valid || snapshot.Entries[0].Status != "UNUSED" {
			t.Fatalf("plan=%+v err=%v snapshot=%+v", tc, err, snapshot)
		}
	}
}
