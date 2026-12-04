package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"novel-backend-go/internal/service"
)

func inspirationExtractionJSON(evidence, expectation string) string {
	raw, _ := json.Marshal(map[string]any{"candidates": []service.InspirationCandidate{{Evidence: evidence, Expectation: expectation, Possibilities: []string{"故人故意留下未烧尽的署名试探他"}, Entities: []string{"信"}}}})
	return string(raw)
}

func TestInspirationExtractionRepairsFirstChapterWithoutLeakingRejectedIdeas(t *testing.T) {
	prose := "他收起了信。"
	calls := 0
	items, err := extractValidatedInspirations(context.Background(), "审稿规则", prose, func(attempt int, messages []service.AIMessage) (string, error) {
		if len(messages) != 2 || messages[0].Role != "system" || messages[1].Role != "user" || messages[1].Content != prose {
			t.Fatal("repair leaked non-prose context into the reader input")
		}
		calls++
		if attempt == 0 {
			return `{"candidates":[{"evidence":"他收起了信。","expectation":"","possibilities":[],"entities":["应被拒绝的猜测"]}]}`, nil
		}
		if !strings.Contains(messages[0].Content, "程序校验反馈") || strings.Contains(messages[0].Content, "应被拒绝的猜测") {
			t.Fatal("repair lacks a precise diagnostic or inherits rejected speculation")
		}
		return inspirationExtractionJSON(prose, "信中藏着什么使他急着收起？"), nil
	})
	if err != nil || calls != 2 || len(items) != 1 || items[0].Evidence != prose || items[0].Expectation != "信中藏着什么使他急着收起？" {
		t.Fatalf("invalid repair result: %+v, calls %d, err %v", items, calls, err)
	}
}

func TestInspirationExtractionValidOutputNeedsOneCall(t *testing.T) {
	prose := "他收起了信。\r\n　门外响起脚步。"
	for _, raw := range []string{inspirationExtractionJSON(prose, "来者为何紧随信件？"), inspirationExtractionJSON("他收起了信。门外响起脚步。", "来者为何紧随信件？"), `{"candidates":[]}`} {
		calls := 0
		items, err := extractValidatedInspirations(context.Background(), "规则", prose, func(_ int, _ []service.AIMessage) (string, error) { calls++; return raw, nil })
		if err != nil || calls != 1 || items == nil {
			t.Fatalf("valid response retried or lost: %+v, %d, %v", items, calls, err)
		}
		if len(items) > 0 && items[0].Evidence != prose {
			t.Fatalf("quote was not restored to saved prose: %q", items[0].Evidence)
		}
	}
}

func TestInspirationExtractionRepairsMalformedJSON(t *testing.T) {
	prose := "他收起了信。"
	calls := 0
	items, err := extractValidatedInspirations(context.Background(), "规则", prose, func(attempt int, messages []service.AIMessage) (string, error) {
		calls++
		if attempt == 0 {
			return `{"candidates":[`, nil
		}
		if messages[1].Content != prose || !strings.Contains(messages[0].Content, "格式不正确") {
			t.Fatal("JSON correction lost the original prose or diagnostic")
		}
		return inspirationExtractionJSON(prose, "他为什么不愿让旁人看信？"), nil
	})
	if err != nil || calls != 2 || len(items) != 1 {
		t.Fatalf("JSON correction failed: %+v, %d, %v", items, calls, err)
	}
}

func TestInspirationExtractionRejectsInvalidBatchesAfterOneCorrection(t *testing.T) {
	valid := inspirationExtractionJSON("他不知道。", "他为何避谈？")
	for name, raw := range map[string]string{
		"missing_array":       `{}`,
		"unknown_field":       `{"candidates":[],"invented":true}`,
		"trailing_json":       valid + `{}`,
		"truncated_json":      `{"candidates":[{"evidence":"他不知道。"`,
		"empty_expectation":   `{"candidates":[{"evidence":"他不知道。","expectation":"","possibilities":["方向"]}]}`,
		"empty_possibilities": `{"candidates":[{"evidence":"他不知道。","expectation":"疑问","possibilities":[]}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			calls := 0
			prose := "他不知道。" + strings.Repeat(" ", 301) + "他收起信。"
			items, err := extractValidatedInspirations(context.Background(), "规则", prose, func(_ int, _ []service.AIMessage) (string, error) { calls++; return raw, nil })
			if err == nil || calls != 2 || items != nil {
				t.Fatalf("accepted invalid/partial batch or unbounded retries: %+v, %d, %v", items, calls, err)
			}
		})
	}
}

func TestInspirationExtractionAcceptsNonVerbatimEvidenceAndClampsLengths(t *testing.T) {
	prose := "子时刚过，外市西角的破柴房里传出一阵轻微的木栓拨动声。"
	raw := `{"candidates":[{"evidence":"子时刚过,外市西角破柴房传出木栓声。","expectation":"` + strings.Repeat("疑", 280) + `","possibilities":["方向一","方向二","方向三","方向四"],"entities":["赵四","王二"]},{"evidence":"省略的段落","expectation":"第二条","possibilities":["展开"]}]}`
	calls := 0
	items, err := extractValidatedInspirations(context.Background(), "规则", prose, func(_ int, _ []service.AIMessage) (string, error) {
		calls++
		return raw, nil
	})
	if err != nil || calls != 1 || len(items) != 2 {
		t.Fatalf("expected non-verbatim evidence to succeed without retry: items=%+v calls=%d err=%v", items, calls, err)
	}
	if len([]rune(items[0].Expectation)) != 250 || len(items[0].Possibilities) != 3 {
		t.Fatalf("expected lengths/counts to be clamped cleanly: %+v", items[0])
	}
}

func TestInspirationExtractionPreservesProviderErrorsAndCancellation(t *testing.T) {
	providerErr := errors.New("provider failed")
	calls := 0
	ctx, cancel := context.WithCancel(context.Background())
	call := func(_ int, _ []service.AIMessage) (string, error) { calls++; return "", providerErr }
	if _, err := extractValidatedInspirations(ctx, "规则", "正文", call); !errors.Is(err, providerErr) || calls != 1 {
		t.Fatalf("provider failure lost or retried: %d, %v", calls, err)
	}
	cancel()
	if _, err := extractValidatedInspirations(ctx, "规则", "正文", call); !errors.Is(err, context.Canceled) || calls != 1 {
		t.Fatalf("cancelled read called provider: %d, %v", calls, err)
	}
	ctx, cancel = context.WithCancel(context.Background())
	if items, err := extractValidatedInspirations(ctx, "规则", "正文", func(_ int, _ []service.AIMessage) (string, error) { cancel(); return `{"candidates":[]}`, nil }); !errors.Is(err, context.Canceled) || items != nil {
		t.Fatalf("accepted cancelled provider result: %+v, %v", items, err)
	}
}

func TestInspirationExtractionRepairsInnerQuotesAndHalfWidthComma(t *testing.T) {
	prose := `她把左手缓缓收进袖子里，指尖按住了左腕那道月牙胎记。他说"好了，别问了。"`
	// Combines both logged failures: unescaped inner ASCII '"' before '好' (0xE5/'å')
	// and ASCII half-width ',' instead of Chinese full-width '，'.
	raw := `{"candidates":[{"evidence":"她把左手缓缓收进袖子里,指尖按住了左腕那道月牙胎记。","expectation":"她说的"大秘密"和胎记有什么关系？","possibilities":["她借"好意"掩盖左腕胎记的来历"],"entities":["月牙胎记"]}]}`
	calls := 0
	items, err := extractValidatedInspirations(context.Background(), "规则", prose, func(_ int, _ []service.AIMessage) (string, error) {
		calls++
		return raw, nil
	})
	if err != nil || calls != 1 || len(items) != 1 {
		t.Fatalf("expected single-call repair: items=%+v calls=%d err=%v", items, calls, err)
	}
	if items[0].Evidence != "她把左手缓缓收进袖子里，指尖按住了左腕那道月牙胎记。" {
		t.Fatalf("evidence was not restored to exact saved prose: %q", items[0].Evidence)
	}
}
