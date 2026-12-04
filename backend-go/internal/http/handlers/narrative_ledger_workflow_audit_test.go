package handlers

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"unicode/utf8"

	"novel-backend-go/internal/service"
)

// Optional read-only audit of artifacts saved by a real HTTP writing workflow.
// This test calls no provider, opens no database and changes no story facts.
func TestLedgerRealWorkflowAudit(t *testing.T) {
	dir := os.Getenv("LEDGER_WORKFLOW_AUDIT_DIR")
	if dir == "" {
		t.Skip("set LEDGER_WORKFLOW_AUDIT_DIR to real workflow artifacts")
	}
	read := func(path string, value any) {
		t.Helper()
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, value); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
	}
	type savedArchive struct {
		ChapterNumber int    `json:"chapter_number"`
		SourceHash    string `json:"source_hash"`
		StateJSON     string `json:"state_json"`
	}
	type savedView struct {
		Through int    `json:"through_chapter"`
		State   string `json:"state"`
		Raw     string `json:"view_json"`
	}
	type coverage struct {
		Chapter     int              `json:"chapter"`
		Record      LedgerReadRecord `json:"record"`
		Old         bool             `json:"old"`
		Uncompacted bool             `json:"uncompacted"`
		Actual      bool             `json:"actual"`
		Reason      string           `json:"reason"`
	}
	type chapterAudit struct {
		Chapter       int                       `json:"chapter"`
		OldChars      int                       `json:"oldMemoryCharacters"`
		ActualChars   int                       `json:"actualMemoryCharacters"`
		RawRecords    int                       `json:"rawRecords"`
		ViewRecords   int                       `json:"viewRecords"`
		ViewThrough   int                       `json:"viewThrough"`
		GroupedSource int                       `json:"groupedSources"`
		Context       StoryContextStats         `json:"context"`
		Selection     ProseLedgerSelectionStats `json:"selection"`
	}
	contexts, err := filepath.Glob(filepath.Join(dir, "context-??.json"))
	if err != nil || len(contexts) == 0 {
		t.Fatalf("no real contexts: %v", err)
	}
	policy := service.DefaultLedgerPolicy()
	var views []savedView
	files, _ := filepath.Glob(filepath.Join(dir, "*-compactions.json"))
	for _, path := range files {
		var rows []savedView
		read(path, &rows)
		for _, row := range rows {
			if row.State == "ready" {
				views = append(views, row)
			}
		}
	}
	sort.SliceStable(views, func(i, j int) bool { return views[i].Through > views[j].Through })
	var matrix []coverage
	var audits []chapterAudit
	for _, path := range contexts {
		var context StoryContext
		read(path, &context)
		number := context.ChapterNumber
		if number <= 1 {
			continue // Chapter one has no preceding durable memory archive.
		}
		var rows []savedArchive
		read(filepath.Join(dir, fmt.Sprintf("archive-%02d.json", number-1)), &rows)
		if len(rows) != 1 {
			t.Fatalf("chapter %d: expected one authoritative saved archive", number)
		}
		archive, err := storyArchiveFromRows([]service.StoryMemoryArchive{{ChapterNumber: rows[0].ChapterNumber, SourceHash: rows[0].SourceHash, StateJSON: rows[0].StateJSON}})
		if err != nil {
			t.Fatal(err)
		}
		query, actual := "", ""
		actualChars := 0
		messages := []service.AIMessage{}
		for _, resource := range context.Resources {
			messages = append(messages, service.AIMessage{Role: "system", Content: resource.Content})
			if strings.HasPrefix(resource.Content, "【当前章节细纲") {
				query = resource.Content
			}
			if strings.HasPrefix(resource.Content, "【前情核心账本】") || strings.HasPrefix(resource.Content, "【历史资料：") {
				actual += resource.Content + "\n"
				actualChars += utf8.RuneCountInString(resource.Content)
			}
		}
		if query == "" {
			t.Fatalf("chapter %d: no real outline resource", number)
		}
		rawRecords := ledgerReadRecords(archive, policy)
		records := rawRecords
		through, grouped := 0, 0
		for _, row := range views {
			if row.Through >= number {
				continue
			}
			var view ledgerCompactionView
			if err := json.Unmarshal([]byte(row.Raw), &view); err != nil {
				t.Fatal(err)
			}
			records = applyLedgerCompaction(rawRecords, view)
			through = row.Through
			for _, group := range view.Groups {
				grouped += len(group.SourceIDs)
			}
			break
		}
		plain := compileStructuredProseLedger(archive, number, query, policy, policy.Budget("writing"), rawRecords, false)
		compiled := compileStructuredProseLedger(archive, number, query, policy, policy.Budget("writing"), records, false)
		if !strings.Contains(actual, compiled.Header) {
			t.Errorf("chapter %d: actual request differs from recomputed memory header", number)
		}
		for _, item := range compiled.Items {
			if !strings.Contains(actual, renderProseMemoryItem(item)) {
				t.Errorf("chapter %d: selected record missing in actual HTTP context: %s", number, item.Name)
			}
		}
		old := renderLedgerForProse(projectNarrativeLedger(archive, number, query), number, query, "")
		oldChars := utf8.RuneCountInString(old)
		for _, item := range recallStoryItems([]service.StoryMemoryArchive{{ChapterNumber: rows[0].ChapterNumber, StateJSON: rows[0].StateJSON}}, query) {
			text := renderProseMemoryItem(item)
			old += "\n" + text
			oldChars += utf8.RuneCountInString(text)
		}
		for _, record := range rawRecords {
			if !record.protected() {
				continue
			}
			row := coverage{Chapter: number, Record: record, Old: strings.Contains(old, record.Value), Uncompacted: strings.Contains(plain.text(), record.Value), Actual: strings.Contains(actual, record.Value)}
			switch {
			case row.Actual:
				row.Reason = "完整保留"
			case row.Uncompacted:
				row.Reason = "整理后实际请求缺失：需检查"
				t.Errorf("chapter %d: compaction dropped selected protected record %s", number, record.ID)
			case record.Persistence == "RESOLVED":
				row.Reason = "已结记录且当前实体/ID未直接命中；完整原档保留"
			default:
				row.Reason = "未命中本章实体、上章现场及持有关系选择范围；需人工核对是否应召回"
			}
			matrix = append(matrix, row)
		}
		audits = append(audits, chapterAudit{Chapter: number, OldChars: oldChars, ActualChars: actualChars, RawRecords: len(rawRecords), ViewRecords: len(records), ViewThrough: through, GroupedSource: grouped, Context: measureStoryContext(messages), Selection: compiled.Stats})
	}
	output, _ := json.MarshalIndent(map[string]any{"chapters": audits, "coverage": matrix}, "", "  ")
	if err := os.WriteFile(filepath.Join(dir, "workflow-constraint-audit.json"), output, 0600); err != nil {
		t.Fatal(err)
	}
	t.Logf("audited %d real chapter contexts, %d protected record comparisons", len(audits), len(matrix))
}
