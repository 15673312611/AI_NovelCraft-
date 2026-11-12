package handlers

import (
	"encoding/json"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"novel-backend-go/internal/service"
)

// Optional read-only comparison against a diagnostic export. No database or
// provider call. Never equate the raw archive JSON with a real prose request.
func TestProseLedgerDiagnosticSample(t *testing.T) {
	path := os.Getenv("LEDGER_CONTEXT_SAMPLE")
	if path == "" {
		t.Skip("set LEDGER_CONTEXT_SAMPLE to a diagnostic SQL export")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	raw := strings.ReplaceAll(string(data), "\r\n", "\n")
	start := strings.Index(raw, "{\"schemaVersion\":2")
	if start < 0 {
		t.Fatal("sample has no v2 archive")
	}
	var ledger NarrativeLedger
	if err := json.NewDecoder(strings.NewReader(raw[start:])).Decode(&ledger); err != nil {
		t.Fatal(err)
	}
	numberMatch := regexp.MustCompile("当前创作章节：第([0-9]+)章").FindStringSubmatch(raw)
	if len(numberMatch) != 2 {
		t.Fatal("sample chapter number missing")
	}
	chapter, _ := strconv.Atoi(numberMatch[1])
	outlineStart := strings.Index(raw, "【当前章节细纲】")
	outlineEnd := strings.Index(raw, "【本卷人设卡")
	if outlineStart < 0 || outlineEnd < outlineStart {
		t.Fatal("sample outline missing")
	}
	query := strings.TrimSpace(raw[outlineStart:outlineEnd])
	ledger = normalizeLedger(ledger)
	if err := canonicalizeLedgerFacts(&ledger); err != nil {
		t.Fatal(err)
	}
	oldCore := renderLedgerForProse(projectNarrativeLedger(ledger, chapter, query), chapter, query, "")
	archiveJSON, _ := json.Marshal(ledger)
	oldItems := recallStoryItems([]service.StoryMemoryArchive{{ChapterNumber: ledger.SourceChapter, StateJSON: string(archiveJSON)}}, query)
	sortRecalledStoryItems(oldItems, query)
	oldMessages := []service.AIMessage{{Role: "system", Content: oldCore}}
	for _, item := range oldItems {
		oldMessages = append(oldMessages, service.AIMessage{Role: "system", Content: renderProseMemoryItem(item)})
	}
	oldStats := measureStoryContext(oldMessages)
	brief := compileProseLedger(ledger, chapter, query)
	t.Logf("chapter=%d archiveFacts=%d oldCoreCharacters=%d oldRecallItems=%d oldMemoryCharacters=%d newMemoryCharacters=%d newSelection=%+v", chapter, len(ledger.Facts), utf8.RuneCountInString(oldCore), len(oldItems), oldStats.Characters, brief.Stats.Characters, brief.Stats)
	if report := os.Getenv("LEDGER_SAMPLE_REPORT"); report != "" {
		if err := os.WriteFile(report, []byte(brief.text()), 0600); err != nil {
			t.Fatal(err)
		}
	}
}
