package service

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestTraceClaudeBatchProtocol(t *testing.T) {
	source := []TraceParagraph{{13, "听烛关门。"}, {14, "咚——"}}
	good := []map[string]any{
		{"i": 13, "src": source[0].Text, "kind": []int{6}, "keep": []string{"听烛"}, "out": "听烛把门关上了。"},
		{"i": 14, "src": source[1].Text, "kind": []string{"7"}, "keep": []string{}, "out": "咚——"},
	}
	raw := traceTestJSON(good[1]) + "\n" + traceTestJSON(good[0])
	rows, err := ParseTraceClaudeBatch(raw, source)
	if err != nil || len(rows) != 2 || rows[0].ID != 13 || rows[1].Text != source[1].Text {
		t.Fatal(rows, err)
	}
	cases := []string{"", "null", "[]", traceTestJSON(good), traceTestJSON(good[0]), traceTestJSON(good[0]) + "\n" + traceTestJSON(good[0])}
	for key, value := range map[string]any{"i": 12, "src": "别的原文", "kind": []int{8}, "keep": []string{"新专名"}, "out": "两行\n文本"} {
		bad := map[string]any{}
		for k, v := range good[0] {
			bad[k] = v
		}
		bad[key] = value
		cases = append(cases, traceTestJSON(bad)+"\n"+traceTestJSON(good[1]))
	}
	for _, raw := range cases {
		if _, err := ParseTraceClaudeBatch(raw, source); err == nil {
			t.Errorf("invalid batch accepted: %s", raw)
		}
	}
}

func TestTraceClaudeSparseReview(t *testing.T) {
	draft := []TraceParagraph{{1, "他攥紧了拳头，拳头攥紧了。"}, {2, "咚——"}}
	raw := traceTestJSON(map[string]any{"i": 1, "type": []string{"B"}, "cut": []string{"，拳头攥紧了"}, "out": "他攥紧了拳头。"})
	patches, err := TraceClaudeReviewPatches(raw, draft)
	if err != nil {
		t.Fatal(err)
	}
	final, changes, err := ApplyTraceReview(patches, draft)
	if err != nil || len(changes) != 1 || final[0].Text != "他攥紧了拳头。" || final[1] != draft[1] || draft[0].Text != changes[0].Before {
		t.Fatal(final, changes, err)
	}
	none := traceTestJSON(map[string]bool{"none": true})
	patches, err = TraceClaudeReviewPatches(none, draft)
	if err != nil {
		t.Fatal(err)
	}
	final, changes, err = ApplyTraceReview(patches, draft)
	if err != nil || len(changes) != 0 || !reflect.DeepEqual(final, draft) {
		t.Fatal(final, changes, err)
	}
	for _, bad := range []string{"", "null", "{}", "{\"patches\":[]}", none + "\n" + raw, raw + "\n" + raw,
		"{\"none\":true,\"i\":1}",
		"{\"i\":1,\"type\":[\"Z\"],\"cut\":[],\"out\":\"字\"}",
		"{\"i\":3,\"type\":[\"B\"],\"cut\":[],\"out\":\"字\"}",
		"{\"i\":1,\"type\":[\"B\"],\"cut\":[],\"out\":\"\"}",
	} {
		if _, err := TraceClaudeReviewPatches(bad, draft); err == nil {
			t.Errorf("invalid review accepted: %s", bad)
		}
	}
	if _, err := TraceClaudeReviewPatches(`{"error":{"message":"overloaded"}}`, draft); err == nil || !strings.Contains(err.Error(), "错误对象") {
		t.Fatalf("expected explicit error-object diagnostic, got %v", err)
	}
	// Unescaped inner double quote in out should be repaired and applied cleanly.
	quoted := `{"i":1,"out":"他低声说"别动"，攥紧了拳头。"}`
	patches, err = TraceClaudeReviewPatches(quoted, draft)
	if err != nil {
		t.Fatalf("expected unescaped inner quote in review line to be repaired: %v", err)
	}
	final, _, err = ApplyTraceReview(patches, draft)
	if err != nil || final[0].Text != `他低声说"别动"，攥紧了拳头。` {
		t.Fatalf("unexpected repaired review text: %+v %v", final, err)
	}
}

func TestStrongTraceRemovalTwelveLineBatches(t *testing.T) {
	var source []TraceParagraph
	for i := 1; i <= 25; i++ {
		source = append(source, TraceParagraph{i, fmt.Sprintf("原文%d", i)})
	}
	var calls, active, maximum atomic.Int32
	firstStarted := make(chan struct{})
	releaseFirst := make(chan struct{})
	released := false
	var emitted []TraceParagraph
	rewrite := func(ctx context.Context, batch []TraceParagraph) ([]TraceParagraph, error) {
		calls.Add(1)
		now := active.Add(1)
		defer active.Add(-1)
		for old := maximum.Load(); now > old; old = maximum.Load() {
			if maximum.CompareAndSwap(old, now) {
				break
			}
		}
		first := batch[0].ID
		if (first == 1 || first == 13) && len(batch) != 12 {
			return nil, fmt.Errorf("wrong batch length")
		}
		if first == 25 && len(batch) != 1 {
			return nil, fmt.Errorf("wrong last batch")
		}
		if first == 1 {
			close(firstStarted)
			select {
			case <-releaseFirst:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		if first == 13 {
			select {
			case <-firstStarted:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		for i := range batch {
			batch[i].Text = "改写" + batch[i].Text
		}
		return batch, nil
	}
	review := func(_ context.Context, original, draft []TraceParagraph) (string, error) {
		if !reflect.DeepEqual(source, original) || len(draft) != 25 || len(emitted) != 25 {
			return "", fmt.Errorf("review before complete")
		}
		return "{\"patches\":[]}", nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	final, err := RunStrongTraceRemovalBatches(ctx, source, 2, 12, rewrite, review, func(event TraceEvent) error {
		if event.Type == "progress" && event.Phase == "rewrite" && event.Done > 0 && !released {
			released = true
			close(releaseFirst)
		}
		if event.Type == "paragraphs" {
			emitted = append(emitted, event.Paragraphs...)
		}
		return nil
	})
	if err != nil || calls.Load() != 3 || maximum.Load() != 2 || active.Load() != 0 || len(final) != 25 {
		t.Fatal(final, err, calls.Load(), maximum.Load())
	}
	for i, row := range emitted {
		if row.ID != i+1 || row.Text != "改写"+source[i].Text {
			t.Fatal("order or original changed", row)
		}
	}
}

func TestTraceClaudePromptSelection(t *testing.T) {
	for key, old := range map[string]string{"editing.trace_removal.strong.v1": previousTraceRemovalRewritePrompt, "editing.trace_removal.review.v1": previousTraceRemovalReviewPrompt} {
		current := CurrentTraceRemovalPrompt(key, old)
		if current == old || !strings.Contains(current, "接口适配") {
			t.Fatal("old shipped template persisted", key)
		}
		custom := old + "\n管理员定制"
		if CurrentTraceRemovalPrompt(key, custom) != custom {
			t.Fatal("custom template overwritten")
		}
	}
	if !strings.Contains(DefaultTraceRemovalStrongPrompt(), "把小说转述成普通白话") || !strings.Contains(DefaultTraceRemovalReviewPrompt(), "小说对照审校编辑") {
		t.Fatal("source prompt rules missing")
	}
	var output map[string]any
	if err := json.Unmarshal([]byte("{\"none\":true}"), &output); err != nil {
		t.Fatal(err)
	}
}
