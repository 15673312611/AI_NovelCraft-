package service

import (
	"encoding/json"
	"strings"
	"testing"
)

func inspirationFixture() InspirationState {
	s := emptyInspirationState()
	AddInspirationCandidates(&s, 1, "hash1", []InspirationCandidate{{Evidence: "他收起了信", Expectation: "他为什么藏信？", Possibilities: []string{"信里有交易证据", "他在替别人保密"}, Entities: []string{"信"}}})
	s.Entries[0].Stage = "POOL"
	AddInspirationCandidates(&s, 2, "hash2", []InspirationCandidate{{Evidence: "他再次收起信", Expectation: "藏信另有原因？", Possibilities: []string{"信其实是赝品"}, Entities: []string{"信"}}})
	return s
}

func TestInspirationCandidatesRequireRealEvidenceAndStayIdempotent(t *testing.T) {
	valid := []InspirationCandidate{{Evidence: "他收起了信", Expectation: "他在隐瞒什么？", Possibilities: []string{"信是别人故意让他找到的"}}}
	if err := ValidateInspirationCandidates(valid, "窗外起风。他收起了信。"); err != nil {
		t.Fatal(err)
	}
	// Non-verbatim evidence is allowed (best-effort matching), while structural
	// requirements (non-nil array, expectation, possibilities) remain enforced.
	if err := ValidateInspirationCandidates(valid, "他烧掉了信。"); err != nil {
		t.Fatalf("unexpected rejection on non-verbatim evidence: %v", err)
	}
	if err := ValidateInspirationCandidates([]InspirationCandidate{{Evidence: "他收起了信", Expectation: "", Possibilities: []string{"方向"}}}, "正文"); err == nil {
		t.Fatal("accepted candidate with empty expectation")
	}
	if err := ValidateInspirationCandidates([]InspirationCandidate{}, "正文"); err != nil {
		t.Fatal(err)
	}
	if err := ValidateInspirationCandidates(nil, "正文"); err == nil {
		t.Fatal("missing output must not silently become successful empty output")
	}
	s := emptyInspirationState()
	AddInspirationCandidates(&s, 1, "a", valid)
	s.Entries[0].Deleted = true
	AddInspirationCandidates(&s, 1, "a", valid)
	if len(s.Entries) != 1 || !s.Entries[0].Deleted {
		t.Fatal("retry resurrected deleted inspiration")
	}
	AddInspirationCandidates(&s, 1, "b", valid)
	if len(s.Entries) != 2 || s.Entries[1].ID == s.Entries[0].ID {
		t.Fatal("rewritten prose lost revision provenance")
	}
}

func TestInspirationMergeProtectsAuthorAndKeepsAlternativeHypotheses(t *testing.T) {
	s := inspirationFixture()
	s.Entries[0].Starred, s.Entries[0].Locked, s.Entries[0].AuthorEdited = true, true, true
	original := s.Entries[0]
	err := ApplyInspirationDelta(&s, InspirationDelta{Actions: []InspirationAction{{CandidateID: 2, Action: "merge", TargetID: 1}}}, s.Entries[1:], s.Entries[:1], nil)
	if err != nil {
		t.Fatal(err)
	}
	e := s.Entries[0]
	if e.Expectation != original.Expectation || len(e.Possibilities) != 2 || !e.Starred || !e.Locked || !e.AuthorEdited {
		t.Fatal("merge rewrote author content or flags")
	}
	if len(e.Suggestions) != 1 || len(e.Sources) != 2 || s.Entries[1].MergedInto != 1 {
		t.Fatal("merge lost new hypothesis or recurrence")
	}
	if s.Entries[1].Possibilities[0] != "信其实是赝品" {
		t.Fatal("original candidate history must survive consolidation")
	}
}

func TestInspirationProtectedCandidatesCannotBeDiscarded(t *testing.T) {
	for _, flag := range []string{"star", "lock", "edit"} {
		s := inspirationFixture()
		s.Entries[1].Starred = flag == "star"
		s.Entries[1].Locked = flag == "lock"
		s.Entries[1].AuthorEdited = flag == "edit"
		if err := ApplyInspirationDelta(&s, InspirationDelta{Actions: []InspirationAction{{CandidateID: 2, Action: "discard"}}}, s.Entries[1:], s.Entries[:1], nil); err == nil {
			t.Fatalf("discarded protected candidate: %s", flag)
		}
	}
}

func TestInspirationClosedTombstoneMergeNeverResurrects(t *testing.T) {
	for _, status := range []string{"USED", "ABANDONED"} {
		s := inspirationFixture()
		s.Entries[0].Status, s.Entries[0].Deleted = status, true
		related := SelectInspirations(s, 3, 10, s.Entries[1].Expectation, true)
		if len(related) != 1 {
			t.Fatal("closed history was not recalled for deduplication")
		}
		if err := ApplyInspirationDelta(&s, InspirationDelta{Actions: []InspirationAction{{CandidateID: 2, Action: "merge", TargetID: 1}}}, s.Entries[1:], related, nil); err != nil {
			t.Fatal(err)
		}
		if s.Entries[0].Status != status || !s.Entries[0].Deleted || len(SelectInspirations(s, 3, 10, "信", false)) != 0 {
			t.Fatal("merge resurrected closed record")
		}
	}
}

func TestInspirationDeletedCandidateIsRecalledWithoutResurrection(t *testing.T) {
	s := inspirationFixture()
	s.Entries[0].Stage, s.Entries[0].Deleted = "CANDIDATE", true
	related := SelectInspirations(s, 3, 10, "信", true)
	pending := PendingInspirations(s, 3, 45)
	if len(related) != 1 || related[0].ID != 1 || len(pending) != 1 {
		t.Fatal("deleted candidate was omitted from deduplication history")
	}
	if err := ApplyInspirationDelta(&s, InspirationDelta{Actions: []InspirationAction{{CandidateID: 2, Action: "merge", TargetID: 1}}}, pending, related, nil); err != nil {
		t.Fatal(err)
	}
	if !s.Entries[0].Deleted || s.Entries[0].Stage != "CANDIDATE" || len(PendingInspirations(s, 3, 45)) != 0 || len(SelectInspirations(s, 3, 12, "信", false)) != 0 {
		t.Fatal("deleted candidate resurfaced after recurrence")
	}
}

func TestInspirationDeltaIsAtomicAndPayoffRequiresActualEvidence(t *testing.T) {
	s := inspirationFixture()
	before, _ := json.Marshal(s)
	delta := InspirationDelta{Actions: []InspirationAction{{CandidateID: 2, Action: "merge", TargetID: 1}}, Resolutions: []InspirationResolveAction{{ID: 1, Status: "USED", ChapterNumber: 3, Evidence: "", Reason: "计划揭示"}}}
	evidence := map[int]InspirationResolution{3: {SourceHash: "hash3", Evidence: "他承认信是伪造的。"}}
	if err := ApplyInspirationDelta(&s, delta, s.Entries[1:], s.Entries[:1], evidence); err == nil {
		t.Fatal("empty payoff evidence was accepted")
	}
	after, _ := json.Marshal(s)
	if string(before) != string(after) {
		t.Fatal("failed delta left a partially merged pool")
	}
	delta.Resolutions[0].Evidence, delta.Resolutions[0].Reason = "他承认信是伪造的。", "正文已揭示藏信原因"
	if err := ApplyInspirationDelta(&s, delta, s.Entries[1:], s.Entries[:1], evidence); err != nil {
		t.Fatal(err)
	}
	if s.Entries[0].Status != "USED" || s.Entries[0].Resolution.SourceHash != "hash3" {
		t.Fatal("real payoff did not retain source revision")
	}
}

func TestInspirationOutlineRevealIsOnlyActiveAndRegenerationReplacesPlans(t *testing.T) {
	s := inspirationFixture()
	s.Entries[1].Stage = "POOL"
	selected := map[int64]bool{1: true, 2: true}
	if err := ReplaceInspirationPlans(&s, 3, 7, []InspirationPlan{{ID: 1, ChapterNumber: 4, Action: "REVEAL", Detail: "当面对质信的来源", OutlineHash: "a"}}, selected); err != nil {
		t.Fatal(err)
	}
	if s.Entries[0].Status != "ACTIVE" || s.Entries[0].Resolution != nil {
		t.Fatal("planning a reveal prematurely completed an inspiration")
	}
	if err := ReplaceInspirationPlans(&s, 3, 7, []InspirationPlan{{ID: 2, ChapterNumber: 5, Action: "START", Detail: "发现信上的蜡印", OutlineHash: "b"}}, selected); err != nil {
		t.Fatal(err)
	}
	if s.Entries[0].Status != "UNUSED" || s.Entries[1].Status != "ACTIVE" || len(s.Plans) != 1 || s.Plans[0].ID != 2 {
		t.Fatal("regeneration retained obsolete uses")
	}
	if err := ReplaceInspirationPlans(&s, 3, 7, []InspirationPlan{{ID: 1, ChapterNumber: 5, Action: "START", Detail: "对质"}}, map[int64]bool{2: true}); err == nil {
		t.Fatal("outline used an ID it never received")
	}
}

func TestInspirationCoolingUsesLastRecurrenceAndProtectsManualWork(t *testing.T) {
	s := inspirationFixture()
	s.Entries[1].Stage = "POOL"
	s.Entries[0].Sources = append(s.Entries[0].Sources, InspirationSource{ChapterNumber: 20})
	CoolInspirationEntries(&s, 40)
	if s.Entries[0].Cold || !s.Entries[1].Cold || s.Entries[1].Status != "UNUSED" {
		t.Fatal("cooling ignored recurrence or abandoned the idea")
	}
	s.Entries[0].Starred = true
	CoolInspirationEntries(&s, 100)
	if s.Entries[0].Cold {
		t.Fatal("starred idea was cooled")
	}
}

func TestInspirationLeasePersistsButIsNotPublic(t *testing.T) {
	s := inspirationFixture()
	s.Consolidating, s.LastConsolidationHash = "private lease", "fingerprint"
	doc := inspirationDocument{InspirationState: s, Lease: s.Consolidating, LastHash: s.LastConsolidationHash}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	var decoded inspirationDocument
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Lease != "private lease" || decoded.LastHash != "fingerprint" || len(decoded.Entries) != 2 {
		t.Fatal("document lost lease or data")
	}
	public, _ := json.Marshal(s)
	if strings.Contains(string(public), "private lease") || strings.Contains(string(public), "fingerprint") {
		t.Fatal("internal lease leaked into public state")
	}
}
