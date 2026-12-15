package service

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// DissectionPreviewChapter 导入预览章节项
type DissectionPreviewChapter struct {
	ChapterNo int      `json:"chapterNo"`
	Title     string   `json:"title"`
	Content   string   `json:"content"`
	WordCount int      `json:"wordCount"`
	Anomaly   string   `json:"anomaly,omitempty"` // oversized | too_short | announcement | duplicate
	Note      string   `json:"note,omitempty"`
}

// DissectionImportPreview 导入分章预览结果
type DissectionImportPreview struct {
	DetectedTitle string                     `json:"detectedTitle"`
	TotalWords    int                        `json:"totalWords"`
	ChapterCount  int                        `json:"chapterCount"`
	AnomalyCount  int                        `json:"anomalyCount"`
	AutoSplit     bool                       `json:"autoSplit"`
	Warnings      []string                   `json:"warnings"`
	Chapters      []DissectionPreviewChapter `json:"chapters"`
}

var announcementTitlePattern = regexp.MustCompile(`(?i)(请假|上架感言|完本感言|作者的话|单章|推书|通知|防盗|致歉|说明|感言|求月票|求订阅)`)

// SplitParagraphs 将章节正文切分为清洗后的段落数组
func SplitParagraphs(content string) []string {
	normalized := normalizeImportText(content)
	if normalized == "" {
		return []string{}
	}
	lines := strings.Split(normalized, "\n")
	paras := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimSpace(strings.TrimLeft(line, "\u3000 "))
		if trimmed == "" || isDecorativeSeparatorLine(trimmed) {
			continue
		}
		paras = append(paras, trimmed)
	}
	return paras
}

// SplitChaptersForDissection 复用 importer.go 的成熟分章能力，附带异常检测与纯文本自动切分
func SplitChaptersForDissection(files []ImportFile, rawPastedText, suggestedTitle string) (*DissectionImportPreview, error) {
	warnings := make([]string, 0)
	allChapters := make([]ParsedChapter, 0)
	detectedTitle := strings.TrimSpace(suggestedTitle)
	autoSplit := false

	processOne := func(name string, data []byte) error {
		fileType := detectImportFileType(name)
		rawText, err := parseImportFile(fileType, data)
		if err != nil {
			return err
		}
		if detectedTitle == "" {
			detectedTitle = detectImportedNovelTitle(name, fileType, rawText)
		}
		parsed, err := parseImportedChapters(name, fileType, rawText, &warnings)
		if err != nil {
			return err
		}
		// 纯文本无章节标题且字数较长时，按约 3000 字就近段落自动切分
		if len(parsed) == 1 && utf8.RuneCountInString(parsed[0].Content) > 6500 {
			chunks := splitByVisibleChars(parsed[0].Content, 3200)
			if len(chunks) > 1 {
				autoSplit = true
				warnings = append(warnings, fmt.Sprintf("未识别到章节标题，已按约 3000 字自动切分为 %d 章，可随时调整。", len(chunks)))
				for idx, chunk := range chunks {
					wc := utf8.RuneCountInString(strings.ReplaceAll(chunk, " ", ""))
					allChapters = append(allChapters, ParsedChapter{
						Title:     fmt.Sprintf("第%d章", idx+1),
						Content:   chunk,
						WordCount: wc,
					})
				}
				return nil
			}
		}
		allChapters = append(allChapters, parsed...)
		return nil
	}

	if len(files) > 0 {
		for _, f := range files {
			if err := processOne(f.Name, f.Data); err != nil {
				return nil, fmt.Errorf("解析文件 %s 失败: %w", f.Name, err)
			}
		}
	} else if strings.TrimSpace(rawPastedText) != "" {
		if err := processOne("粘贴文本.txt", []byte(rawPastedText)); err != nil {
			return nil, err
		}
	} else {
		return nil, fmt.Errorf("请上传小说文件或粘贴章节正文")
	}

	if len(allChapters) == 0 {
		return nil, fmt.Errorf("未解析到有效正文内容")
	}
	if detectedTitle == "" {
		detectedTitle = "未命名参考作品"
	}

	previewChapters := make([]DissectionPreviewChapter, 0, len(allChapters))
	seenTitles := make(map[string]bool)
	totalWords := 0
	anomalyCount := 0

	for i, ch := range allChapters {
		no := i + 1
		title := strings.TrimSpace(ch.Title)
		if title == "" {
			title = fmt.Sprintf("第%d章", no)
		}
		wc := ch.WordCount
		if wc <= 0 {
			wc = utf8.RuneCountInString(strings.TrimSpace(ch.Content))
		}
		totalWords += wc

		anomaly := ""
		note := ""
		if announcementTitlePattern.MatchString(title) {
			anomaly = "announcement"
			note = "疑似作者公告/感言"
		} else if wc > 12000 {
			anomaly = "oversized"
			note = fmt.Sprintf("字数偏长（%d 字），可能漏切分", wc)
		} else if wc < 300 {
			anomaly = "too_short"
			note = fmt.Sprintf("字数过短（%d 字），疑似空章或杂项", wc)
		} else if seenTitles[title] && title != fmt.Sprintf("第%d章", no) {
			anomaly = "duplicate"
			note = "章节标题重复"
		}
		seenTitles[title] = true
		if anomaly != "" {
			anomalyCount++
		}

		previewChapters = append(previewChapters, DissectionPreviewChapter{
			ChapterNo: no,
			Title:     title,
			Content:   strings.TrimSpace(ch.Content),
			WordCount: wc,
			Anomaly:   anomaly,
			Note:      note,
		})
	}

	return &DissectionImportPreview{
		DetectedTitle: detectedTitle,
		TotalWords:    totalWords,
		ChapterCount:  len(previewChapters),
		AnomalyCount:  anomalyCount,
		AutoSplit:     autoSplit,
		Warnings:      warnings,
		Chapters:      previewChapters,
	}, nil
}
