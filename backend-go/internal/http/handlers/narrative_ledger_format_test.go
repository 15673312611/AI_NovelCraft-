package handlers

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func milestoneDeltaJSON(change map[string]any) string {
	raw, _ := json.Marshal(map[string]any{"schemaVersion": 2, "chapterSummary": "苏棠带着信离开渡口。", "changes": []any{change}})
	return string(raw)
}

func TestLedgerFactPerspectiveAliasRetainsObserverAndDoesNotChangeWorldFact(t *testing.T) {
	prose := "苏棠声称玉佩在敌人手里。"
	previous := NarrativeLedger{Facts: []StoryFact{{Entity: "玉佩", Kind: "持有者", Value: "林川", Certainty: "explicit"}}}
	change := map[string]any{"type": "fact", "scene": "PRESENT", "certainty": "claim", "perspective": "苏棠", "fact": map[string]any{"entity": "玉佩", "kind": "持有者", "value": "敌人"}}
	calls := 0
	ledger, err := extractValidatedNarrativeLedger(context.Background(), previous, 6, "传言", prose, prose, func(_ int, prompt string) (string, error) {
		calls++
		if !strings.Contains(prompt, "fact.perspective") {
			t.Fatal("runtime contract omits observer location")
		}
		return milestoneDeltaJSON(change), nil
	})
	if err != nil || calls != 1 || len(ledger.Facts) != 2 {
		t.Fatalf("alias failed: %+v calls=%d err=%v", ledger, calls, err)
	}
	if ledger.Facts[0].Value != "林川" || ledger.Facts[1].Perspective != "苏棠" || ledger.Facts[1].Certainty != "claim" {
		t.Fatalf("rumor overwrote world fact: %+v", ledger.Facts)
	}
	if ledger.Changes[0].Fact.Perspective != "苏棠" {
		t.Fatal("observer missing from canonical operation log")
	}
	serialized, _ := json.Marshal(ledger.Changes[0])
	var canonical map[string]any
	json.Unmarshal(serialized, &canonical)
	if canonical["perspective"] != nil {
		t.Fatal("alias persisted outside fact")
	}
	fact := change["fact"].(map[string]any)
	fact["perspective"] = "苏棠"
	if _, err := decodeLedgerDelta(milestoneDeltaJSON(change)); err != nil {
		t.Fatal(err)
	}
	fact["perspective"] = "林川"
	if _, err := decodeLedgerDelta(milestoneDeltaJSON(change)); err == nil {
		t.Fatal("conflicting observers silently accepted")
	}
	delete(fact, "perspective")
	delete(change, "perspective")
	if _, err := reduceNarrativeLedgerResult(previous, milestoneDeltaJSON(change), 6, "传言", prose); err == nil {
		t.Fatal("claim without observer accepted")
	}
	change = map[string]any{"type": "character", "perspective": "苏棠", "character": map[string]any{"name": "林川"}}
	if _, err := decodeLedgerDelta(milestoneDeltaJSON(change)); err == nil {
		t.Fatal("observer on non-fact accepted")
	}
}

func TestLedgerFirstChapterAcceptsUnambiguousMilestoneAndAnchorAliases(t *testing.T) {
	prose := "苏棠带着信离开渡口。"
	for _, kind := range []string{"milestone", "anchor"} {
		for _, payload := range []any{"第1章：苏棠带信离开", map[string]any{"text": "第1章：苏棠带信离开"}} {
			change := map[string]any{"type": kind, "scene": "PRESENT", "certainty": "explicit", "evidence": prose, kind: payload}
			ledger, err := reduceNarrativeLedgerResult(NarrativeLedger{}, milestoneDeltaJSON(change), 1, "渡口", prose)
			if err != nil || len(ledger.Changes) != 1 || ledger.Changes[0].Text != "第1章：苏棠带信离开" || ledger.Changes[0].Evidence != prose {
				t.Fatalf("unambiguous %s alias failed: %+v, %v", kind, ledger, err)
			}
			if kind == "milestone" && !reflect.DeepEqual(ledger.RecentMilestones, []string{"第1章：苏棠带信离开"}) || kind == "anchor" && !reflect.DeepEqual(ledger.VolumeAnchors, []string{"第1章：苏棠带信离开"}) {
				t.Fatalf("alias did not update canonical state: %+v", ledger)
			}
			serialized, _ := json.Marshal(ledger.Changes[0])
			var fields map[string]any
			_ = json.Unmarshal(serialized, &fields)
			if fields[kind] != nil || fields["text"] == nil {
				t.Fatalf("alias escaped into persisted operations: %s", serialized)
			}
		}
	}
}

func TestLedgerMilestoneAliasesKeepSchemaAndSceneStrict(t *testing.T) {
	prose := "苏棠不知道信的来历。"
	for _, name := range []string{"wrong_type", "both_aliases", "both_payloads", "empty_text_and_alias", "null_text_and_alias", "unknown_nested", "unknown_sibling", "null_alias", "empty_alias", "wrong_shape", "invalid_certainty", "claim", "dream", "flashback", "another_payload"} {
		t.Run(name, func(t *testing.T) {
			change := map[string]any{"type": "milestone", "scene": "PRESENT", "certainty": "explicit", "evidence": prose, "milestone": map[string]any{"text": "第1章：苏棠尚不知信的来历"}}
			switch name {
			case "wrong_type":
				change["type"] = "anchor"
			case "both_aliases":
				change["anchor"] = "另一个结果"
			case "both_payloads":
				change["text"] = "冲突的结果"
			case "empty_text_and_alias":
				change["text"] = ""
			case "null_text_and_alias":
				change["text"] = nil
			case "unknown_nested":
				change["milestone"] = map[string]any{"text": "结果", "invented": true}
			case "unknown_sibling":
				change["invented"] = true
			case "null_alias":
				change["milestone"] = nil
			case "empty_alias":
				change["milestone"] = map[string]any{}
			case "wrong_shape":
				change["milestone"] = []string{"结果"}
			case "invalid_certainty":
				change["certainty"] = "INVALID"
			case "claim":
				change["certainty"] = "claim"
			case "dream":
				change["scene"] = "DREAM"
			case "flashback":
				change["scene"] = "FLASHBACK"
			case "another_payload":
				change["character"] = map[string]any{"name": "苏棠"}
			}
			previous := NarrativeLedger{RecentMilestones: []string{"原来的结果"}}
			before := cloneNarrativeLedger(previous)
			if ledger, err := reduceNarrativeLedgerResult(previous, milestoneDeltaJSON(change), 1, "首章", prose); err == nil || len(ledger.Changes) > 0 {
				t.Fatalf("invalid alias accepted: %+v, %v", ledger, err)
			}
			if !reflect.DeepEqual(before, cloneNarrativeLedger(previous)) {
				t.Fatal("rejected operation changed previous state")
			}
		})
	}
}

func TestLedgerDecoderStillRejectsUnknownTopLevelAndNestedKeys(t *testing.T) {
	for _, raw := range []string{
		`{"schemaVersion":2,"chapterSummary":"首章","changes":[],"milestone":"结果"}`,
		`{"schemaVersion":2,"chapterSummary":"首章","changes":[{"type":"character","character":{"name":"苏棠","invented":true}}]}`,
		`{"schemaVersion":2,"chapterSummary":"首章","changes":[]} {}`,
	} {
		if _, err := decodeLedgerDelta(raw); err == nil {
			t.Fatalf("invalid schema accepted: %s", raw)
		}
	}
}

func TestLedgerExtractionRepairsUnknownMilestoneWithRuntimeContract(t *testing.T) {
	prose := "苏棠带着信离开渡口。"
	calls := 0
	ledger, err := extractValidatedNarrativeLedger(context.Background(), NarrativeLedger{}, 1, "渡口", prose, "后台旧模板\n"+prose, func(attempt int, prompt string) (string, error) {
		calls++
		if !strings.Contains(prompt, "anchor 或 milestone -> text 字符串") || !strings.Contains(prompt, `"type":"milestone"`) || !strings.Contains(prompt, prose) {
			t.Fatal("stored admin prompt did not receive the concrete runtime contract")
		}
		if attempt == 0 {
			return `{"schemaVersion":2,"chapterSummary":"离开渡口","changes":[],"milestone":"错误位置"}`, nil
		}
		if !strings.Contains(prompt, `unknown field "milestone"`) || !strings.Contains(prompt, "同一 change 的 text 字符串") {
			t.Fatal("correction did not explain the precise milestone contract")
		}
		return milestoneDeltaJSON(map[string]any{"type": "milestone", "scene": "PRESENT", "certainty": "explicit", "evidence": prose, "text": "第1章：苏棠带信离开"}), nil
	})
	if err != nil || calls != 2 || len(ledger.RecentMilestones) != 1 {
		t.Fatalf("first-chapter milestone repair failed: %+v, %d, %v", ledger, calls, err)
	}
}
