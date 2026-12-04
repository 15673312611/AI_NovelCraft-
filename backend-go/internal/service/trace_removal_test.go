package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func traceTestJSON(value any) string { raw, _ := json.Marshal(value); return string(raw) }

func TestTraceRewriteProtocol(t *testing.T) {
	rows := SplitTraceParagraphs("　　听烛推门。\r\n\r\n第二段。\r第三段。")
	if len(rows) != 3 || rows[0].Text != "听烛推门。" || rows[2].ID != 3 {
		t.Fatal(rows)
	}
	for _, raw := range []string{
		"null", "[]", "{}", "{\"id\":2,\"text\":\"wrong\"}",
		"{\"id\":1,\"text\":\"\"}", "{\"id\":1,\"text\":\"两段\\n正文\"}",
		"{\"id\":1,\"text\":\"正文\",\"extra\":true}",
		"{\"id\":1,\"text\":\"正文\"} {}", "说明：{}",
	} {
		if _, err := ParseTraceRewrite(raw, 1); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
	raw := traceTestJSON(TraceParagraph{1, "听烛道：\"谁？\""})
	row, err := ParseTraceRewrite("\xEF\xBB\xBF"+raw, 1)
	if err != nil || row.Text != "听烛道：\"谁？\"" {
		t.Fatalf("%+v %v", row, err)
	}
	fence := strings.Repeat(string(rune(96)), 3)
	if _, err := ParseTraceRewrite(fence+"json\n"+raw+"\n"+fence, 1); err != nil {
		t.Fatal(err)
	}
}

func TestTraceReviewAtomicPatches(t *testing.T) {
	draft := []TraceParagraph{{1, "烛推门。"}, {2, "她没有离开。"}}
	valid := TracePatch{1, "烛推门。", "听烛推门。"}
	cases := []string{"{}", "null", "{\"patches\":null}", "{\"patches\":{}}", "{\"patches\":[]} {}"}
	for _, bad := range []TracePatch{
		{1, "旧版本", "修正"}, {0, "", "修正"}, {3, "", "修正"},
		{2, draft[1].Text, ""}, {2, draft[1].Text, "　"}, {2, draft[1].Text, "新段\n又一段"}, valid,
	} {
		cases = append(cases, traceTestJSON(map[string]any{"patches": []TracePatch{valid, bad}}))
	}
	for _, raw := range cases {
		original := append([]TraceParagraph(nil), draft...)
		result, _, err := ApplyTraceReview(raw, draft)
		if err == nil || result != nil || !reflect.DeepEqual(original, draft) {
			t.Errorf("non-atomic invalid patch %s: %+v %v", raw, result, err)
		}
	}
	final, changes, err := ApplyTraceReview(traceTestJSON(map[string]any{"patches": []TracePatch{valid}}), draft)
	if err != nil || final[0].Text != valid.After || final[1] != draft[1] || len(changes) != 1 || draft[0].Text != valid.Before {
		t.Fatalf("%+v %+v %v", final, changes, err)
	}
	final, changes, err = ApplyTraceReview("{\"patches\":[]}", draft)
	if err != nil || !reflect.DeepEqual(final, draft) || len(changes) != 0 {
		t.Fatal(final, changes, err)
	}
}

func TestStrongTraceRemovalParallelOrderingAndReview(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	source := SplitTraceParagraphs("第一段。\n第二段。\n第三段。\n第四段。")
	var active, maximum, calls atomic.Int32
	unblockFirst := make(chan struct{})
	firstStarted := make(chan struct{})
	var emitted []TraceParagraph
	var snapshot []TraceParagraph
	var reviewed bool
	rewrite := func(ctx context.Context, row TraceParagraph, previous, next string) (string, error) {
		calls.Add(1)
		now := active.Add(1)
		defer active.Add(-1)
		for old := maximum.Load(); now > old; old = maximum.Load() {
			if maximum.CompareAndSwap(old, now) {
				break
			}
		}
		if row.ID > 1 && previous != source[row.ID-2].Text {
			return "", fmt.Errorf("wrong previous context")
		}
		if row.ID < len(source) && next != source[row.ID].Text {
			return "", fmt.Errorf("wrong next context")
		}
		if row.ID == 1 {
			close(firstStarted)
			select {
			case <-unblockFirst:
			case <-ctx.Done():
				return "", ctx.Err()
			}
		}
		if row.ID == 2 {
			select {
			case <-firstStarted:
			case <-ctx.Done():
				return "", ctx.Err()
			}
		}
		return traceTestJSON(TraceParagraph{row.ID, "改写" + row.Text}), nil
	}
	review := func(ctx context.Context, original, draft []TraceParagraph) (string, error) {
		reviewed = true
		if !reflect.DeepEqual(original, source) || len(draft) != 4 || len(emitted) != 4 {
			return "", fmt.Errorf("review ran before ordered draft was complete")
		}
		return traceTestJSON(map[string]any{"patches": []TracePatch{{2, draft[1].Text, "修复第二段。"}}}), nil
	}
	released := false
	final, err := RunStrongTraceRemoval(ctx, source, 2, rewrite, review, func(event TraceEvent) error {
		if event.Type == "progress" && event.Phase == "rewrite" && event.Done > 0 && !released {
			released = true
			close(unblockFirst)
		}
		if event.Type == "paragraphs" {
			emitted = append(emitted, event.Paragraphs...)
		}
		if event.Type == "snapshot" {
			snapshot = event.Paragraphs
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if maximum.Load() != 2 || calls.Load() != 4 || active.Load() != 0 || !reviewed {
		t.Fatalf("max=%d calls=%d active=%d reviewed=%v", maximum.Load(), calls.Load(), active.Load(), reviewed)
	}
	for index, row := range emitted {
		if row.ID != index+1 {
			t.Fatal("out of order", emitted)
		}
	}
	if final[1].Text != "修复第二段。" || !reflect.DeepEqual(final, snapshot) || emitted[1].Text != "改写第二段。" {
		t.Fatal(final, snapshot, emitted)
	}
}

func TestStrongTraceRemovalFailureAndCancellation(t *testing.T) {
	source := SplitTraceParagraphs("第一段\n第二段")
	for _, failure := range []string{"rewrite", "review", "patch", "emit", "cancel"} {
		t.Run(failure, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			var active atomic.Int32
			snapshot := false
			reviewed := false
			rewrite := func(ctx context.Context, row TraceParagraph, _, _ string) (string, error) {
				active.Add(1)
				defer active.Add(-1)
				if failure == "rewrite" {
					return "", errors.New("provider failed")
				}
				if failure == "cancel" {
					cancel()
					<-ctx.Done()
					return "", ctx.Err()
				}
				return traceTestJSON(row), nil
			}
			review := func(ctx context.Context, _, draft []TraceParagraph) (string, error) {
				reviewed = true
				if failure == "review" {
					return "", errors.New("review failed")
				}
				if failure == "patch" {
					return "{\"patches\":[{\"id\":1,\"before\":\"mismatch\",\"after\":\"x\"}]}", nil
				}
				return "{\"patches\":[]}", nil
			}
			final, err := RunStrongTraceRemoval(ctx, source, 2, rewrite, review, func(event TraceEvent) error {
				if event.Type == "snapshot" {
					snapshot = true
				}
				if failure == "emit" {
					return errors.New("disconnected")
				}
				return nil
			})
			if err == nil || final != nil || snapshot || active.Load() != 0 {
				t.Fatalf("final=%v err=%v snapshot=%v active=%v", final, err, snapshot, active.Load())
			}
			if (failure == "rewrite" || failure == "emit" || failure == "cancel") && reviewed {
				t.Fatal("review after rewrite failure")
			}
		})
	}
}

func TestTraceRemovalPromptUpgradePreservesCustomizations(t *testing.T) {
	if !isInitialTraceRemovalPrompt(initialTraceRemovalStrongPrompt) || !isInitialTraceRemovalPrompt(strings.ReplaceAll(initialTraceRemovalStrongPrompt, "\n", "\r\n")) {
		t.Fatal("initial prompt not recognized")
	}
	if isInitialTraceRemovalPrompt(initialTraceRemovalStrongPrompt+"\n管理员添加要求") || isInitialTraceRemovalPrompt(DefaultTraceRemovalStrongPrompt()) {
		t.Fatal("would overwrite customized prompt")
	}
	found := false
	for _, seed := range managedPromptSeeds() {
		if seed.Key == "editing.trace_removal.review.v1" {
			found = seed.Category == "remove_strong_review" && strings.Contains(seed.Content, "小说对照审校编辑")
		}
	}
	if !found {
		t.Fatal("review prompt not registered")
	}
}
