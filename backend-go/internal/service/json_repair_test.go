package service

import (
	"encoding/json"
	"io"
	"strings"
	"testing"
)

func TestRepairJSONSyntaxFixesUnescapedChineseQuotesAndControlChars(t *testing.T) {
	// Reproduces Go's "invalid character 'å' after object key:value pair"
	// where '好' (UTF-8 0xE5 0xA5 0xBD) immediately follows an unescaped '"'.
	broken := `{"candidates":[{"evidence":"他说"好了，别问了。"","expectation":"她说的"大秘密"是什么？","possibilities":["他回"在等消息",然后转身离开",],"entities":["老兵",]}]}`
	if json.Valid([]byte(broken)) {
		t.Fatal("test input should start as invalid JSON")
	}
	repaired, ok := RepairJSONSyntax(broken)
	if !ok {
		t.Fatalf("expected RepairJSONSyntax to fix unescaped inner quotes: %s", broken)
	}
	var parsed struct {
		Candidates []InspirationCandidate `json:"candidates"`
	}
	if err := json.Unmarshal([]byte(repaired), &parsed); err != nil {
		t.Fatalf("repaired JSON failed unmarshal: %v\nrepaired=%s", err, repaired)
	}
	if len(parsed.Candidates) != 1 || parsed.Candidates[0].Evidence != `他说"好了，别问了。"` || parsed.Candidates[0].Expectation != `她说的"大秘密"是什么？` {
		t.Fatalf("unexpected repaired values: %+v", parsed.Candidates)
	}
	if len(parsed.Candidates[0].Possibilities) != 1 || parsed.Candidates[0].Possibilities[0] != `他回"在等消息",然后转身离开` {
		t.Fatalf("unexpected repaired possibilities: %+v", parsed.Candidates[0].Possibilities)
	}

	rawNewline := "{\"schemaVersion\":2,\"chapterSummary\":\"第一行\n第二行\",\"changes\":[]}"
	repaired, ok = RepairJSONSyntax(rawNewline)
	if !ok {
		t.Fatal("expected literal newline inside string to be repaired")
	}
	var ledger map[string]any
	if err := json.Unmarshal([]byte(repaired), &ledger); err != nil || ledger["chapterSummary"] != "第一行\n第二行" {
		t.Fatalf("literal newline repair failed: %v %+v", err, ledger)
	}
}

func TestRepairJSONSyntaxNeverFabricatesTruncatedOrTrailingJSON(t *testing.T) {
	for _, bad := range []string{
		`{"candidates":[`,
		`{"candidates":[{"evidence":"半截`,
		`{"candidates":[]} {}`,
		`{title:"unquoted key"}`,
	} {
		if repaired, ok := RepairJSONSyntax(bad); ok {
			t.Errorf("should not claim repair for %q, got %q", bad, repaired)
		}
	}
}

func TestFormatJSONSyntaxErrorExplainsUTF8ByteAndTruncation(t *testing.T) {
	broken := `{"evidence":"他说"好了""}`
	var out map[string]any
	err := json.Unmarshal([]byte(broken), &out)
	if err == nil {
		t.Fatal("expected syntax error")
	}
	formatted := FormatJSONSyntaxError(broken, err)
	if !strings.Contains(formatted, "未转义") || !strings.Contains(formatted, "<<<") {
		t.Fatalf("expected readable Chinese quote diagnostic with snippet, got: %s", formatted)
	}

	eofMsg := FormatJSONSyntaxError(`{"candidates":[`, io.ErrUnexpectedEOF)
	if !strings.Contains(eofMsg, "截断") {
		t.Fatalf("expected truncation hint, got: %s", eofMsg)
	}
}
