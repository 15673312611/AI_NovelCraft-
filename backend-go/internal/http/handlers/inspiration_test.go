package handlers

import (
	"fmt"
	"strings"
	"testing"

	"novel-backend-go/internal/service"
)

func TestInspirationReaderHasOnlySingleChapterProse(t *testing.T) {
	prose := "他看了一眼门锁，转身离开。"
	messages := inspirationReadMessages("读者视角提示词", prose)
	if len(messages) != 2 || messages[0].Role != "system" || messages[1].Role != "user" || messages[1].Content != prose {
		t.Fatal("blind reader received non-prose context")
	}
}

func TestInspirationConsolidationCacheDoesNotStrandBacklog(t *testing.T) {
	state := service.InspirationState{NextID: 1}
	for i := 0; i < 46; i++ {
		service.AddInspirationCandidates(&state, 1, "hash", []service.InspirationCandidate{{Evidence: "他收起信", Expectation: fmt.Sprintf("第%d封信是什么？", i), Possibilities: []string{"信来自故人"}}})
	}
	for batch, wantRemaining := range []int{1, 0} {
		pending := service.PendingInspirations(state, 2, 45)
		delta := service.InspirationDelta{Actions: []service.InspirationAction{}, Resolutions: []service.InspirationResolveAction{}}
		for _, e := range pending {
			delta.Actions = append(delta.Actions, service.InspirationAction{CandidateID: e.ID, Action: "keep"})
		}
		if err := service.ApplyInspirationDelta(&state, delta, pending, nil, nil); err != nil {
			t.Fatal(err)
		}
		cacheInspirationConsolidation(&state, nil, 2)
		remaining := service.PendingInspirations(state, 2, 45)
		if len(remaining) != wantRemaining {
			t.Fatalf("batch %d: remaining %d, want %d", batch, len(remaining), wantRemaining)
		}
		if wantRemaining > 0 && state.LastConsolidationHash != "" {
			t.Fatal("remaining candidates were incorrectly cached as completed")
		}
		if wantRemaining == 0 {
			fingerprint := inspirationFingerprint(remaining, service.SelectInspirations(state, 2, 30, "", true), nil, 2)
			if state.LastConsolidationHash != fingerprint {
				t.Fatal("completed consolidation cannot be reused on outline retry")
			}
		}
	}
}

func TestInspirationOutlineParserPreservesStructuredUses(t *testing.T) {
	raw := `[{"chapterInVolume":3,"title":"门锁","mainCharacters":["陈岩"],"unitPurpose":"借信逼出真话","plotPoints":["陈岩走到院门。","他发现门锁换了。","他追问看门人。","看门人说出旧主人。","陈岩决定回城。"],"inspirationUses":[{"id":7,"action":"ADVANCE","detail":"由新锁追问旧主人"}]}]`
	items, err := parseNextBatchJsonOutlines(raw, 3, 3)
	if err != nil {
		t.Fatal(err)
	}
	uses, err := parseOutlineInspirationUses(items[0])
	if err != nil || len(uses) != 1 || uses[0].ID != 7 {
		t.Fatalf("parser lost inspiration references: %+v %v", uses, err)
	}
	if err := appendOutlineInspirationDetails(items); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(asString(items[0]["direction"]), "由新锁追问旧主人") {
		t.Fatal("writer would not receive the planned concrete action")
	}
	textItems, err := parseNextBatchJsonOutlines(`[{"chapterInVolume":3,"direction":"旧格式章纲","inspirationUses":[{"id":8,"action":"START","detail":"调查门锁"}]}]`, 3, 3)
	if err != nil {
		t.Fatal(err)
	}
	textUses, _ := parseOutlineInspirationUses(textItems[0])
	if len(textUses) != 1 || textUses[0].ID != 8 {
		t.Fatal("legacy outline normalization dropped uses")
	}
}

func TestInspirationPromptHistoryIsBoundedWithoutMutatingStorage(t *testing.T) {
	entry := service.InspirationEntry{ID: 1, Sources: []service.InspirationSource{}}
	for i := 1; i <= 100; i++ {
		entry.Sources = append(entry.Sources, service.InspirationSource{ChapterNumber: i, SourceHash: "private hash"})
	}
	bounded := inspirationPromptEntries([]service.InspirationEntry{entry})
	if len(bounded[0].Sources) != 3 || bounded[0].Sources[0].ChapterNumber != 1 || bounded[0].Sources[2].ChapterNumber != 100 {
		t.Fatal("history did not keep initial and recent appearances")
	}
	if len(entry.Sources) != 100 || entry.Sources[0].SourceHash != "private hash" {
		t.Fatal("prompt trimming changed stored source history")
	}
}

func TestInspirationJSONRejectsWholePoolRewriteAndTrailingOutput(t *testing.T) {
	for _, raw := range []string{`{"actions":[],"resolutions":[],"entries":[]}`, `{"actions":[],"resolutions":[]} {"actions":[]}`} {
		var delta service.InspirationDelta
		if err := decodeInspirationJSON(raw, &delta); err == nil {
			t.Fatal("accepted unexpected mutation format")
		}
	}
	var delta service.InspirationDelta
	if err := decodeInspirationJSON("```json\n{\"actions\":[],\"resolutions\":[]}\n```", &delta); err != nil {
		t.Fatal(err)
	}
}
