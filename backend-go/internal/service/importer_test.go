package service

import (
	"strings"
	"testing"
)

func TestDetectImportedNovelTitle(t *testing.T) {
	raw := "《长夜余火》\n作者：爱潜水的乌贼\n第一章旧世界\n正文"

	got := detectImportedNovelTitle("fallback.txt", "txt", raw)
	if got != "长夜余火" {
		t.Fatalf("expected title 长夜余火, got %q", got)
	}
}

func TestParseImportedChaptersLooseChineseHeadings(t *testing.T) {
	raw := "《长夜余火》\n作者：爱潜水的乌贼\n\n第一章旧世界\n这是第一章正文。\n\n第二章 新生活\n这是第二章正文。"
	warnings := make([]string, 0)

	chapters, err := parseImportedChapters("长夜余火.txt", "txt", raw, &warnings)
	if err != nil {
		t.Fatalf("parseImportedChapters returned error: %v", err)
	}
	if len(chapters) != 2 {
		t.Fatalf("expected 2 chapters, got %d: %#v", len(chapters), chapters)
	}
	if chapters[0].Title != "第一章旧世界" {
		t.Fatalf("unexpected first title: %q", chapters[0].Title)
	}
	if chapters[1].Title != "第二章 新生活" {
		t.Fatalf("unexpected second title: %q", chapters[1].Title)
	}
}

func TestParseImportedChaptersEmbeddedMarkers(t *testing.T) {
	raw := "第一章 归来 这是第一章正文。第二章 风起 这是第二章正文。第三章 终局 这是第三章正文。"
	warnings := make([]string, 0)

	chapters, err := parseImportedChapters("归来.txt", "txt", raw, &warnings)
	if err != nil {
		t.Fatalf("parseImportedChapters returned error: %v", err)
	}
	if len(chapters) != 3 {
		t.Fatalf("expected 3 chapters, got %d: %#v", len(chapters), chapters)
	}
	if chapters[0].Title != "第一章" || chapters[1].Title != "第二章" || chapters[2].Title != "第三章" {
		t.Fatalf("unexpected embedded titles: %#v", chapters)
	}
	if chapters[0].WordCount == 0 || chapters[1].WordCount == 0 || chapters[2].WordCount == 0 {
		t.Fatalf("expected chapter content to be preserved: %#v", chapters)
	}
}

func TestParseImportedChaptersNumberedHeadings(t *testing.T) {
	raw := "1、初见\n这是第一章正文。\n\n2、风波\n这是第二章正文。\n\n三、收束\n这是第三章正文。"
	warnings := make([]string, 0)

	chapters, err := parseImportedChapters("编号章节.txt", "txt", raw, &warnings)
	if err != nil {
		t.Fatalf("parseImportedChapters returned error: %v", err)
	}
	if len(chapters) != 3 {
		t.Fatalf("expected 3 chapters, got %d: %#v", len(chapters), chapters)
	}
	if chapters[2].Title != "三、收束" {
		t.Fatalf("unexpected third title: %q", chapters[2].Title)
	}
}

func TestParseImportedChaptersIgnoresDecorativeSeparators(t *testing.T) {
	raw := "------------------------------------------------------------\n第一章 归来\n------------------------------------------------------------\n这是第一章正文。\n\n------------------------------------------------------------\n第二章 风起\n------------------------------------------------------------\n这是第二章正文。"
	warnings := make([]string, 0)

	chapters, err := parseImportedChapters("分隔线章节.txt", "txt", raw, &warnings)
	if err != nil {
		t.Fatalf("parseImportedChapters returned error: %v", err)
	}
	if len(chapters) != 2 {
		t.Fatalf("expected 2 chapters, got %d: %#v", len(chapters), chapters)
	}
	if chapters[0].Title != "第一章 归来" || chapters[1].Title != "第二章 风起" {
		t.Fatalf("unexpected titles: %q / %q", chapters[0].Title, chapters[1].Title)
	}
	for _, chapter := range chapters {
		if strings.Contains(chapter.Title, "---") {
			t.Fatalf("title should not contain separator: %q", chapter.Title)
		}
		if strings.Contains(chapter.Content, "---") {
			t.Fatalf("content should not contain decorative separator: %q", chapter.Content)
		}
	}
}
