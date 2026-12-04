package service

import (
	"fmt"
	"strings"
	"testing"

	"golang.org/x/text/encoding/simplifiedchinese"
)

func TestParseImportFileChineseEncodings(t *testing.T) {
	content := "第一章 开始\n林川来到渡口。"
	encoded, err := simplifiedchinese.GB18030.NewEncoder().Bytes([]byte(content))
	if err != nil {
		t.Fatal(err)
	}
	for _, data := range [][]byte{[]byte(content), append([]byte{0xef, 0xbb, 0xbf}, []byte(content)...), encoded} {
		got, err := parseImportFile("txt", data)
		if err != nil || got != content {
			t.Fatalf("decoded %q, error %v", got, err)
		}
	}
}

func TestImportedMemoryPlannerCoversWholeProseWithFewBatches(t *testing.T) {
	var chapters []ImportedMemoryChapter
	for i := 1; i <= 50; i++ {
		chapters = append(chapters, ImportedMemoryChapter{ID: int64(i), ChapterNumber: i, Title: fmt.Sprintf("第%d章", i), Content: strings.Repeat("正文", 900)})
	}
	remaining, covered, calls := chapters, 0, 0
	for len(remaining) > 0 {
		batch := PlanImportedMemoryBatch(remaining, 100000)
		if len(batch) == 0 {
			t.Fatal("planner made no progress")
		}
		for _, chapter := range batch {
			if chapter.ChapterNumber != covered+1 || chapter.Content != chapters[covered].Content {
				t.Fatal("prose omitted, reordered or truncated")
			}
			covered++
		}
		calls++
		remaining = remaining[len(batch):]
	}
	if calls != 1 || covered != 50 {
		t.Fatalf("50 chapters fit one read, got %d batches covering %d", calls, covered)
	}
	oversized := ImportedMemoryChapter{ChapterNumber: 1, Content: strings.Repeat("长", 120000)}
	batch := PlanImportedMemoryBatch(append([]ImportedMemoryChapter{oversized}, chapters...), 100000)
	if len(batch) != 1 || batch[0].Content != oversized.Content {
		t.Fatal("oversized chapter silently truncated")
	}
	for len(chapters) > 0 {
		batch := PlanImportedMemoryBatch(chapters, 20000)
		if len(batch) == 0 || len(batch) > 11 {
			t.Fatalf("budget ignored: %d", len(batch))
		}
		chapters = chapters[len(batch):]
	}
}
