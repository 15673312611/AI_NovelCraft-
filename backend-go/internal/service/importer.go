package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"

	"novel-backend-go/internal/store"
)

const MaxChapterVisibleChars = 10000

var (
	// 中文章节模式（增强：支持空格分隔、引子、间章等）
	cnChapterPattern       = regexp.MustCompile(`(?i)^(?:#{1,6}\s*)?[【\[（(〔「『]?(?:第\s*[0-9零〇一二三四五六七八九十百千万两壹贰叁肆伍陆柒捌玖拾佰仟]+\s*[章节卷回集部篇幕场折]|[0-9零〇一二三四五六七八九十百千万两壹贰叁肆伍陆柒捌玖拾佰仟]+\s*[、.．]|正文\s*第\s*[0-9零〇一二三四五六七八九十百千万两壹贰叁肆伍陆柒捌玖拾佰仟]+\s*[章节]|序章|楔子|尾声|终章|后记|番外|引子|间章|过渡章)\s*[】\]）)〕」』]?(?:[：:·.、\-—\s|].*)?$`)
	looseCNChapterPattern  = regexp.MustCompile(`(?i)^(?:#{1,6}\s*)?[【\[（(〔「『]?\s*(?:正文\s*)?第\s*[0-9零〇一二三四五六七八九十百千万两壹贰叁肆伍陆柒捌玖拾佰仟]+\s*[章节卷回集部篇幕场折]\s*[】\]）)〕」』]?.{0,100}$`)
	specialChapterPattern  = regexp.MustCompile(`(?i)^(?:#{1,6}\s*)?[【\[（(〔「『]?\s*(?:序章|楔子|引子|间章|过渡章|终章|尾声|后记|番外)(?:\s*[0-9零〇一二三四五六七八九十百千万两壹贰叁肆伍陆柒捌玖拾佰仟]+)?\s*[】\]）)〕」』]?.{0,80}$`)
	embeddedChapterPattern = regexp.MustCompile(`第\s*[0-9零〇一二三四五六七八九十百千万两壹贰叁肆伍陆柒捌玖拾佰仟]+\s*[章节卷回集部篇幕场折]`)
	titleMetaPattern       = regexp.MustCompile(`(?i)^(?:书名|作品名|小说名|标题|title|book\s*name|novel\s*title)\s*[:：]\s*(.+)$`)
	bracketTitlePattern    = regexp.MustCompile(`^《([^》]{1,60})》`)
	numberedHeadingPattern = regexp.MustCompile(`^(?:#{1,6}\s*)?(?:[0-9]{1,4}|[一二三四五六七八九十百千万壹贰叁肆伍陆柒捌玖拾佰仟]{1,8})\s*[、.．]\s*\S.{0,100}$`)

	// 英文章节模式（增强：支持罗马数字）
	enChapterPattern = regexp.MustCompile(`(?i)^(?:#{1,6}\s*)?(?:chapter|chap\.?|ch\.?|episode|ep\.?|part|section|prologue|epilogue)\s+[0-9ivxlcdmIVXLCDM]+(?:[：:·.、\-—\s|].*)?$`)

	// 纯数字章节模式（保守：必须带章节关键字）
	numericChapterPattern = regexp.MustCompile(`(?i)^(?:#{1,6}\s*)?[【\[（(]?[0-9]{1,4}[】\]）)]?[章节](?:[：:·\-—\s|].*)?$`)

	// 裸章节模式（中文）
	bareCNChapterPattern = regexp.MustCompile(`(?i)^[【\[（(〔「『]?(?:第\s*[0-9零〇一二三四五六七八九十百千万两壹贰叁肆伍陆柒捌玖拾佰仟]+\s*[章节卷回集部篇幕场折]|序章|楔子|尾声|终章|后记|番外|引子|间章|过渡章)\s*[】\]）)〕」』]?$`)

	// 裸章节模式（英文，增强：支持罗马数字）
	bareENChapterPattern = regexp.MustCompile(`(?i)^(?:chapter|chap\.?|ch\.?|episode|ep\.?|part|section|prologue|epilogue)\s+[0-9ivxlcdmIVXLCDM]+$`)

	digitPattern = regexp.MustCompile(`\d+`)
)

type ImportService struct {
	db      *gorm.DB
	schema  *store.SchemaInspector
	chapter *ChapterService
}

type ImportFile struct {
	Name string
	Data []byte
}

type ParsedChapter struct {
	Title                 string `json:"title"`
	SourceTitle           string `json:"sourceTitle"`
	Summary               string `json:"summary"`
	Content               string `json:"content"`
	WordCount             int    `json:"wordCount"`
	TooLong               bool   `json:"tooLong"`
	WasSplit              bool   `json:"wasSplit"`
	DetectedChapterNumber *int   `json:"detectedChapterNumber"`
}

func NewImportService(db *gorm.DB, schema *store.SchemaInspector, chapter *ChapterService) *ImportService {
	return &ImportService{db: db, schema: schema, chapter: chapter}
}

func (s *ImportService) Preview(file ImportFile) (map[string]any, error) {
	fileType := detectImportFileType(file.Name)
	rawText, err := parseImportFile(fileType, file.Data)
	if err != nil {
		return nil, err
	}
	warnings := make([]string, 0)
	chapters, err := parseImportedChapters(file.Name, fileType, rawText, &warnings)
	if err != nil {
		return nil, err
	}
	totalWordCount := 0
	oversizedCount := 0
	for i := range chapters {
		totalWordCount += chapters[i].WordCount
		if chapters[i].TooLong {
			oversizedCount++
		}
	}
	return map[string]any{
		"fileName":                  file.Name,
		"fileType":                  fileType,
		"detectedNovelTitle":        detectImportedNovelTitle(file.Name, fileType, rawText),
		"detectedChapterCount":      len(chapters),
		"totalWordCount":            totalWordCount,
		"oversizedCount":            oversizedCount,
		"maxChapterLength":          MaxChapterVisibleChars,
		"requiresSplitConfirmation": oversizedCount > 0,
		"warnings":                  warnings,
		"chapters":                  chapters,
		"creditNotice":              "如需导入后执行摘要/记忆/图谱抽取，会调用 AI 并消耗字数点，实际消耗以模型输入输出为准。",
	}, nil
}

func (s *ImportService) ImportChapters(novelID int64, payloads []map[string]any, autoSplitLongChapters bool) (map[string]any, error) {
	if len(payloads) == 0 {
		return nil, errors.New("没有可导入的章节内容")
	}
	parsed := make([]ParsedChapter, 0, len(payloads))
	for _, payload := range payloads {
		chapter := chapterFromPayload(payload)
		if strings.TrimSpace(chapter.Content) != "" {
			parsed = append(parsed, chapter)
		}
	}
	if len(parsed) == 0 {
		return nil, errors.New("没有检测到有效章节正文")
	}
	hasOversized := false
	for _, chapter := range parsed {
		if chapter.WordCount > MaxChapterVisibleChars {
			hasOversized = true
			break
		}
	}
	if hasOversized && !autoSplitLongChapters {
		return nil, errors.New("存在超过10000字的章节，请确认后再自动拆分导入")
	}
	toImport := parsed
	if autoSplitLongChapters {
		toImport = splitOversizedChapters(parsed)
	}
	nextNumber, err := s.nextChapterNumber(novelID)
	if err != nil {
		return nil, err
	}
	imported := make([]map[string]any, 0, len(toImport))
	importedIDs := make([]int64, 0, len(toImport))
	currentNumber := nextNumber
	err = s.db.Transaction(func(tx *gorm.DB) error {
		for _, parsedChapter := range toImport {
			title := buildImportedTitle(parsedChapter.Title, currentNumber)
			id, createErr := s.chapter.createChapter(tx, map[string]any{
				"novelId":       novelID,
				"title":         title,
				"content":       parsedChapter.Content,
				"summary":       parsedChapter.Summary,
				"status":        "DRAFT",
				"isPublic":      false,
				"chapterNumber": currentNumber,
				"orderNum":      currentNumber,
			})
			if createErr != nil {
				return createErr
			}
			importedIDs = append(importedIDs, id)
			imported = append(imported, map[string]any{
				"id":            id,
				"chapterNumber": currentNumber,
				"title":         title,
				"wordCount":     parsedChapter.WordCount,
				"wasSplit":      parsedChapter.WasSplit,
				"sourceTitle":   parsedChapter.SourceTitle,
			})
			currentNumber++
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	splitChapterCount := len(toImport) - len(parsed)
	message := "导入完成。"
	if splitChapterCount > 0 {
		message = "导入完成，超长章节已自动拆分。"
	}
	var startChapterNumber any
	var endChapterNumber any
	if len(imported) > 0 {
		startChapterNumber = imported[0]["chapterNumber"]
		endChapterNumber = imported[len(imported)-1]["chapterNumber"]
	}
	return map[string]any{
		"importedCount":      len(imported),
		"splitChapterCount":  splitChapterCount,
		"startChapterNumber": startChapterNumber,
		"endChapterNumber":   endChapterNumber,
		"importedChapterIds": importedIDs,
		"importedChapters":   imported,
		"message":            message,
	}, nil
}

func (s *ImportService) PostProcessImportedChapters(novelID int64, chapterIDs []int64, buildMemory, buildGraph bool, preferredModel string) (map[string]any, error) {
	if len(chapterIDs) == 0 {
		return nil, errors.New("没有可处理的导入章节")
	}
	if !buildMemory && !buildGraph {
		return map[string]any{
			"processedCount":       0,
			"memoryProcessedCount": 0,
			"graphProcessedCount":  0,
			"warnings":             []string{"未选择任何后处理项"},
			"message":              "已跳过 AI 后处理",
		}, nil
	}
	rows := make([]struct {
		ID            int64
		ChapterNumber int
		WordCount     int
	}, 0, len(chapterIDs))
	if err := s.db.Table("chapters").
		Select("id, chapter_number, word_count").
		Where("novel_id = ? AND id IN ?", novelID, chapterIDs).
		Order("chapter_number ASC, id ASC").
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, errors.New("没有找到匹配的导入章节")
	}
	return map[string]any{
		"processedCount":       len(rows),
		"memoryProcessedCount": 0,
		"graphProcessedCount":  0,
		"warnings":             []string{"该服务方法仅校验导入章节；HTTP接口会执行AI摘要/记忆/图谱抽取。"},
		"estimatedCredits":     map[string]any{},
		"preferredModel":       preferredModel,
		"message":              "导入章节已确认。",
	}, nil
}

func (s *ImportService) FinalizeImportedNovel(novelID int64, chapterIDs []int64, preferredModel string) (map[string]any, error) {
	type chapterRow struct {
		ID            int64
		Title         string
		Summary       string
		ChapterNumber int
		WordCount     int
	}
	selectCols := "id, title, summary, chapter_number"
	if s.schema.ColumnExists("chapters", "word_count") {
		selectCols += ", COALESCE(word_count, 0) AS word_count"
	} else {
		selectCols += ", 0 AS word_count"
	}
	chapters := make([]chapterRow, 0)
	query := s.db.Table("chapters").
		Select(selectCols).
		Where("novel_id = ?", novelID).
		Order("chapter_number ASC, id ASC")
	if len(chapterIDs) > 0 {
		query = query.Where("id IN ?", chapterIDs)
	}
	if err := query.Scan(&chapters).Error; err != nil {
		return nil, err
	}
	if len(chapters) == 0 {
		return map[string]any{
			"novelId":              novelID,
			"outlineId":            nil,
			"importedChapterCount": 0,
			"importedWordCount":    0,
			"targetTotalChapters":  0,
			"plannedVolumeCount":   0,
			"volumeCount":          0,
			"activeVolumeId":       nil,
			"activeVolumeNumber":   nil,
			"samplingStrategy":     "even",
			"usedFallbackVolumes":  false,
			"preferredModel":       preferredModel,
			"message":              "没有可用于初始化结构的导入章节",
		}, nil
	}
	outlineLines := make([]string, 0, len(chapters))
	importedWordCount := 0
	for _, ch := range chapters {
		importedWordCount += ch.WordCount
		line := strings.TrimSpace(ch.Title)
		if strings.TrimSpace(ch.Summary) != "" {
			line += "：" + strings.TrimSpace(ch.Summary)
		}
		if line != "" {
			outlineLines = append(outlineLines, line)
		}
	}
	outline := strings.Join(outlineLines, "\n")
	updates := map[string]any{"updated_at": time.Now()}
	if strings.TrimSpace(outline) != "" && s.schema.ColumnExists("novels", "outline") {
		updates["outline"] = outline
	}
	if s.schema.ColumnExists("novels", "chapter_count") {
		updates["chapter_count"] = len(chapters)
	}
	_ = s.db.Table("novels").Where("id = ?", novelID).Updates(updates).Error

	chapterCount := len(chapters)
	volumeCount := (chapterCount + 19) / 20 // ceil(n/20)
	if volumeCount < 1 {
		volumeCount = 1
	}

	var createdBy int64
	if s.schema.ColumnExists("novels", "created_by") {
		_ = s.db.Raw("SELECT COALESCE(created_by, 0) FROM novels WHERE id = ? LIMIT 1", novelID).Scan(&createdBy).Error
	}
	var outlineID int64
	if s.schema.TableExists("novel_outlines") {
		_ = s.db.Raw("SELECT id FROM novel_outlines WHERE novel_id = ? ORDER BY id DESC LIMIT 1", novelID).Scan(&outlineID).Error
	}

	var activeVolumeID int64
	if s.schema.TableExists("novel_volumes") {
		txErr := s.db.Transaction(func(tx *gorm.DB) error {
			if s.schema.TableExists("volume_chapter_outlines") {
				_ = tx.Exec("DELETE vco FROM volume_chapter_outlines vco JOIN novel_volumes nv ON nv.id = vco.volume_id WHERE nv.novel_id = ?", novelID).Error
			}
			if s.schema.TableExists("foreshadow_lifecycle_log") {
				_ = tx.Exec("DELETE fll FROM foreshadow_lifecycle_log fll JOIN novel_volumes nv ON nv.id = fll.volume_id WHERE nv.novel_id = ?", novelID).Error
			}
			if err := tx.Table("novel_volumes").Where("novel_id = ?", novelID).Delete(nil).Error; err != nil {
				return err
			}
			chStart := 1
			for i := 0; i < volumeCount; i++ {
				per := chapterCount / volumeCount
				if i < chapterCount%volumeCount {
					per++
				}
				if per <= 0 {
					per = 1
				}
				chEnd := chStart + per - 1
				record := map[string]any{
					"novel_id":             novelID,
					"title":                fmt.Sprintf("第%d卷", i+1),
					"volume_number":        i + 1,
					"chapter_start":        chStart,
					"chapter_end":          chEnd,
					"estimated_word_count": per * 1200,
					"actual_word_count":    0,
					"status":               "PLANNED",
					"is_ai_generated":      false,
					"created_at":           time.Now(),
					"updated_at":           time.Now(),
				}
				if outlineID > 0 && s.schema.ColumnExists("novel_volumes", "outline_id") {
					record["outline_id"] = outlineID
				}
				if createdBy > 0 && s.schema.ColumnExists("novel_volumes", "created_by") {
					record["created_by"] = createdBy
				}
				if err := tx.Table("novel_volumes").Create(record).Error; err != nil {
					return err
				}
				if i == 0 {
					_ = tx.Raw("SELECT LAST_INSERT_ID()").Scan(&activeVolumeID).Error
				}
				chStart = chEnd + 1
			}
			stageUpdates := map[string]any{"updated_at": time.Now()}
			if s.schema.ColumnExists("novels", "creation_stage") {
				stageUpdates["creation_stage"] = "VOLUMES_GENERATED"
			}
			return tx.Table("novels").Where("id = ?", novelID).Updates(stageUpdates).Error
		})
		if txErr != nil {
			return nil, txErr
		}
	}

	var outlineIDVal, activeVolumeIDVal, activeVolumeNumVal any
	if outlineID > 0 {
		outlineIDVal = outlineID
	}
	if activeVolumeID > 0 {
		activeVolumeIDVal = activeVolumeID
		activeVolumeNumVal = 1
	}
	return map[string]any{
		"novelId":              novelID,
		"outlineId":            outlineIDVal,
		"importedChapterCount": chapterCount,
		"importedWordCount":    importedWordCount,
		"targetTotalChapters":  chapterCount,
		"plannedVolumeCount":   volumeCount,
		"volumeCount":          volumeCount,
		"activeVolumeId":       activeVolumeIDVal,
		"activeVolumeNumber":   activeVolumeNumVal,
		"samplingStrategy":     "even",
		"usedFallbackVolumes":  true,
		"outline":              outline,
		"preferredModel":       preferredModel,
		"message":              "导入小说结构初始化完成。",
	}, nil
}

func (s *ImportService) nextChapterNumber(novelID int64) (int, error) {
	var maxNumber int
	if err := s.db.Raw(`SELECT COALESCE(MAX(chapter_number), 0) FROM chapters WHERE novel_id = ?`, novelID).Scan(&maxNumber).Error; err != nil {
		return 0, err
	}
	return maxNumber + 1, nil
}

func parseImportFile(fileType string, data []byte) (string, error) {
	switch strings.ToLower(fileType) {
	case "docx":
		return parseDocxText(data)
	case "txt", "md", "json":
		return string(data), nil
	default:
		return string(data), nil
	}
}

func parseImportedChapters(originalFilename, fileType, rawText string, warnings *[]string) ([]ParsedChapter, error) {
	normalized := normalizeImportText(rawText)
	if normalized == "" {
		return nil, errors.New("文件内容为空，无法导入")
	}
	if strings.EqualFold(fileType, "json") {
		if chapters := tryParseStructuredJSON(normalized); len(chapters) > 0 {
			*warnings = append(*warnings, "已按结构化 JSON 章节数据识别内容。")
			return markChapterLengths(chapters), nil
		}
	}
	lines := splitImportLines(normalized)
	headingIndexes := findImportHeadingIndexes(lines)
	if len(headingIndexes) > 0 {
		return markChapterLengths(buildChaptersFromHeadings(lines, headingIndexes)), nil
	}
	if chapters := parseEmbeddedImportedChapters(normalized); len(chapters) > 0 {
		*warnings = append(*warnings, "章节标题不在独立行，已按正文中的章节标记自动拆分。")
		return markChapterLengths(chapters), nil
	}
	*warnings = append(*warnings, "未识别到明确的章节标题，已按单章正文导入。")
	title := stripImportExtension(originalFilename)
	return markChapterLengths([]ParsedChapter{{
		Title:       title,
		SourceTitle: title,
		Content:     normalized,
	}}), nil
}

func tryParseStructuredJSON(text string) []ParsedChapter {
	var root any
	if err := json.Unmarshal([]byte(text), &root); err != nil {
		return nil
	}
	nodes, ok := root.([]any)
	if !ok {
		if object, ok := root.(map[string]any); ok {
			if chapters, ok := object["chapters"].([]any); ok {
				nodes = chapters
			} else if data, ok := object["data"].(map[string]any); ok {
				nodes, _ = data["chapters"].([]any)
			}
		}
	}
	if len(nodes) == 0 {
		return nil
	}
	chapters := make([]ParsedChapter, 0, len(nodes))
	for _, rawNode := range nodes {
		node, ok := rawNode.(map[string]any)
		if !ok {
			continue
		}
		title := firstImportNonBlank(anyString(node["title"]), anyString(node["name"]), anyString(node["chapterTitle"]), anyString(node["chapter_name"]), "导入章节")
		content := firstImportNonBlank(anyString(node["content"]), anyString(node["text"]), anyString(node["body"]))
		if strings.TrimSpace(content) == "" {
			continue
		}
		chapterNumber := intPointerFromAny(node["chapterNumber"], node["number"], node["order"])
		chapters = append(chapters, ParsedChapter{
			Title:                 title,
			SourceTitle:           title,
			Content:               normalizeImportText(content),
			Summary:               firstImportNonBlank(anyString(node["summary"]), anyString(node["abstract"])),
			DetectedChapterNumber: chapterNumber,
		})
	}
	return chapters
}

func detectImportedNovelTitle(originalFilename, fileType, rawText string) string {
	if strings.EqualFold(fileType, "json") {
		var root any
		if json.Unmarshal([]byte(rawText), &root) == nil {
			if object, ok := root.(map[string]any); ok {
				if title := sanitizeImportedNovelTitle(firstImportNonBlank(
					anyString(object["novelTitle"]),
					anyString(object["bookTitle"]),
					anyString(object["bookName"]),
					anyString(object["title"]),
					anyString(object["name"]),
				)); title != "" {
					return title
				}
			}
		}
	}

	for _, line := range splitImportLines(normalizeImportText(rawText)) {
		trimmed := strings.TrimSpace(strings.Trim(line, "\ufeff"))
		if trimmed == "" {
			continue
		}
		if isImportHeading(trimmed) {
			break
		}
		if match := titleMetaPattern.FindStringSubmatch(trimmed); len(match) == 2 {
			if title := sanitizeImportedNovelTitle(match[1]); title != "" {
				return title
			}
		}
		if match := bracketTitlePattern.FindStringSubmatch(trimmed); len(match) == 2 {
			if title := sanitizeImportedNovelTitle(match[1]); title != "" {
				return title
			}
		}
		if utf8.RuneCountInString(trimmed) > 80 {
			break
		}
	}

	return sanitizeImportedNovelTitle(stripImportExtension(originalFilename))
}

func buildChaptersFromHeadings(lines []string, headingIndexes []int) []ParsedChapter {
	chapters := make([]ParsedChapter, 0, len(headingIndexes))
	for i, start := range headingIndexes {
		end := len(lines)
		if i+1 < len(headingIndexes) {
			end = headingIndexes[i+1]
		}
		rawTitle := cleanImportHeading(lines[start])
		title := rawTitle
		contentStart := start + 1
		if isBareImportHeading(rawTitle) {
			if subtitleIndex := findImportSubtitleIndex(lines, contentStart, end); subtitleIndex >= 0 {
				title = rawTitle + " " + strings.TrimSpace(lines[subtitleIndex])
				contentStart = subtitleIndex + 1
			}
		}
		content := normalizeImportText(strings.Join(cleanImportContentLines(lines[contentStart:end]), "\n"))
		if content == "" {
			continue
		}
		if title == "" {
			title = fmt.Sprintf("导入章节%d", len(chapters)+1)
		}
		sourceTitle := rawTitle
		if sourceTitle == "" {
			sourceTitle = title
		}
		chapters = append(chapters, ParsedChapter{
			Title:                 title,
			SourceTitle:           sourceTitle,
			Content:               content,
			DetectedChapterNumber: extractImportChapterNumber(rawTitle),
		})
	}
	return chapters
}

func findImportHeadingIndexes(lines []string) []int {
	indexes := make([]int, 0)
	for i, line := range lines {
		if isImportHeading(line) {
			indexes = append(indexes, i)
		}
	}

	// 如果检测到的章节数少于2个，记录警告但返回结果
	// 不自动重试（保守策略：让用户知道可能需要手动调整）
	if len(indexes) < 2 {
		// 返回nil表示无法识别章节结构
		return nil
	}

	return indexes
}

func isImportHeading(line string) bool {
	if isDecorativeSeparatorLine(line) {
		return false
	}
	trimmed := cleanImportHeading(line)

	// 空行检查
	if trimmed == "" {
		return false
	}

	if isImportMetadataLine(trimmed) {
		return false
	}

	// 章节标题通常很短，放宽到160以兼容长标题，但避免正文整段误判。
	if utf8.RuneCountInString(trimmed) > 160 {
		return false
	}

	// 检查是否匹配章节模式
	if cnChapterPattern.MatchString(trimmed) ||
		looseCNChapterPattern.MatchString(trimmed) ||
		specialChapterPattern.MatchString(trimmed) ||
		enChapterPattern.MatchString(trimmed) {
		return true
	}

	// 检查纯数字章节（必须带章节关键字）
	if numericChapterPattern.MatchString(trimmed) {
		return true
	}

	if numberedHeadingPattern.MatchString(trimmed) {
		return true
	}

	// 普通正文句子即使包含“第N章”也不作为独立标题。
	if strings.HasSuffix(trimmed, "。") || strings.HasSuffix(trimmed, "！") || strings.HasSuffix(trimmed, "？") {
		return false
	}

	return false
}

func cleanImportHeading(line string) string {
	cleaned := strings.TrimSpace(line)
	cleaned = regexp.MustCompile(`^#{1,6}\s*`).ReplaceAllString(cleaned, "")
	cleaned = strings.Trim(cleaned, "-=*#_—－─ \t")
	return strings.Join(strings.Fields(cleaned), " ")
}

func cleanImportContentLines(lines []string) []string {
	cleaned := make([]string, 0, len(lines))
	for _, line := range lines {
		if isDecorativeSeparatorLine(line) {
			continue
		}
		cleaned = append(cleaned, line)
	}
	return cleaned
}

func isDecorativeSeparatorLine(line string) bool {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return false
	}
	runes := []rune(trimmed)
	if len(runes) < 3 {
		return false
	}
	for _, r := range runes {
		if r == ' ' || r == '\t' || strings.ContainsRune("-=*#_—－─~·•", r) {
			continue
		}
		return false
	}
	return true
}

func isBareImportHeading(title string) bool {
	return bareCNChapterPattern.MatchString(title) || bareENChapterPattern.MatchString(title)
}

func findImportSubtitleIndex(lines []string, start, end int) int {
	for i := start; i < end; i++ {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			continue
		}
		if isImportHeading(line) {
			return -1
		}
		if utf8.RuneCountInString(line) <= 30 && !strings.HasSuffix(line, "。") && !strings.HasSuffix(line, "！") && !strings.HasSuffix(line, "？") {
			return i
		}
		return -1
	}
	return -1
}

func parseEmbeddedImportedChapters(text string) []ParsedChapter {
	matches := embeddedChapterPattern.FindAllStringIndex(text, -1)
	if len(matches) < 2 {
		return nil
	}

	markers := make([][2]int, 0, len(matches))
	for _, match := range matches {
		if !isEmbeddedChapterBoundary(text, match[0]) {
			continue
		}
		markers = append(markers, [2]int{match[0], match[1]})
	}
	if len(markers) < 2 {
		return nil
	}

	chapters := make([]ParsedChapter, 0, len(markers))
	for i, marker := range markers {
		nextStart := len(text)
		if i+1 < len(markers) {
			nextStart = markers[i+1][0]
		}
		title := cleanImportHeading(text[marker[0]:marker[1]])
		content := normalizeImportText(text[marker[1]:nextStart])
		if title == "" || content == "" {
			continue
		}
		chapters = append(chapters, ParsedChapter{
			Title:                 title,
			SourceTitle:           title,
			Content:               content,
			DetectedChapterNumber: extractImportChapterNumber(title),
		})
	}
	return chapters
}

func isEmbeddedChapterBoundary(text string, start int) bool {
	if start <= 0 {
		return true
	}
	prefix := []rune(text[:start])
	if len(prefix) == 0 {
		return true
	}
	prev := prefix[len(prefix)-1]
	return strings.ContainsRune("\n\r\t 　。！？!?；;：:*#=-—…", prev)
}

func isImportMetadataLine(line string) bool {
	lower := strings.ToLower(strings.TrimSpace(line))
	if lower == "" {
		return false
	}
	prefixes := []string{"作者", "书名", "作品名", "小说名", "简介", "类型", "分类", "标签", "状态", "字数", "更新时间", "目录", "contents", "author"}
	for _, prefix := range prefixes {
		if strings.HasPrefix(lower, strings.ToLower(prefix)+":") || strings.HasPrefix(lower, strings.ToLower(prefix)+"：") {
			return true
		}
	}
	return lower == "目录" || lower == "正文" || lower == "content" || lower == "contents"
}

func splitOversizedChapters(chapters []ParsedChapter) []ParsedChapter {
	result := make([]ParsedChapter, 0, len(chapters))
	for _, chapter := range chapters {
		if chapter.WordCount <= MaxChapterVisibleChars {
			result = append(result, chapter)
			continue
		}
		parts := splitByVisibleChars(chapter.Content, MaxChapterVisibleChars)
		for i, part := range parts {
			title := chapter.Title
			if len(parts) > 1 {
				title = fmt.Sprintf("%s（%d/%d）", chapter.Title, i+1, len(parts))
			}
			result = append(result, ParsedChapter{
				Title:                 title,
				SourceTitle:           chapter.SourceTitle,
				Content:               part,
				Summary:               chapter.Summary,
				WasSplit:              true,
				DetectedChapterNumber: chapter.DetectedChapterNumber,
			})
		}
	}
	return markChapterLengths(result)
}

func splitByVisibleChars(content string, limit int) []string {
	runes := []rune(content)
	if len(runes) <= limit {
		return []string{content}
	}
	parts := make([]string, 0, len(runes)/limit+1)
	for len(runes) > 0 {
		end := limit
		if len(runes) < end {
			end = len(runes)
		}
		if end < len(runes) {
			for i := end - 1; i > maxInt(0, end-800); i-- {
				if strings.ContainsRune("。！？\n", runes[i]) {
					end = i + 1
					break
				}
			}
		}
		part := strings.TrimSpace(string(runes[:end]))
		if part != "" {
			parts = append(parts, part)
		}
		runes = runes[end:]
	}
	return parts
}

func markChapterLengths(chapters []ParsedChapter) []ParsedChapter {
	for i := range chapters {
		chapters[i].Content = normalizeImportText(chapters[i].Content)
		chapters[i].WordCount = countTextUnits(chapters[i].Content)
		chapters[i].TooLong = chapters[i].WordCount > MaxChapterVisibleChars
	}
	return chapters
}

func chapterFromPayload(payload map[string]any) ParsedChapter {
	title := firstImportNonBlank(anyString(payload["title"]), anyString(payload["sourceTitle"]), "导入章节")
	sourceTitle := firstImportNonBlank(anyString(payload["sourceTitle"]), title, "导入章节")
	chapter := ParsedChapter{
		Title:                 title,
		SourceTitle:           sourceTitle,
		Summary:               anyString(payload["summary"]),
		Content:               normalizeImportText(anyString(payload["content"])),
		WasSplit:              boolFromAny(payload["wasSplit"]),
		DetectedChapterNumber: intPointerFromAny(payload["detectedChapterNumber"]),
	}
	chapter.WordCount = countTextUnits(chapter.Content)
	chapter.TooLong = chapter.WordCount > MaxChapterVisibleChars
	return chapter
}

func detectImportFileType(filename string) string {
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(filename)), ".")
	if ext == "" {
		return "txt"
	}
	return ext
}

func stripImportExtension(filename string) string {
	base := strings.TrimSpace(filepath.Base(filename))
	if base == "." || base == "" {
		return "导入章节"
	}
	ext := filepath.Ext(base)
	if ext != "" {
		base = strings.TrimSuffix(base, ext)
	}
	if strings.TrimSpace(base) == "" {
		return "导入章节"
	}
	return strings.TrimSpace(base)
}

func sanitizeImportedNovelTitle(title string) string {
	title = strings.TrimSpace(strings.Trim(title, "《》「」『』【】[]()（）"))
	if title == "" {
		return ""
	}
	cutPatterns := []string{"作者：", "作者:", "著：", "著:", "by ", "BY "}
	for _, pattern := range cutPatterns {
		if idx := strings.Index(title, pattern); idx >= 0 {
			title = strings.TrimSpace(title[:idx])
		}
	}
	removePatterns := []string{"精校版", "校对版", "完本", "全本", "全集", "下载", "txt", "TXT", "正文"}
	for _, pattern := range removePatterns {
		title = strings.ReplaceAll(title, pattern, "")
	}
	title = strings.TrimSpace(strings.Trim(title, "-_ .。"))
	if utf8.RuneCountInString(title) > 60 {
		return ""
	}
	return title
}

func normalizeImportText(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	lines := strings.Split(text, "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " \t")
	}
	normalized := strings.TrimSpace(strings.Join(lines, "\n"))
	for strings.Contains(normalized, "\n\n\n") {
		normalized = strings.ReplaceAll(normalized, "\n\n\n", "\n\n")
	}
	return normalized
}

func splitImportLines(text string) []string {
	return strings.Split(text, "\n")
}

func extractImportChapterNumber(title string) *int {
	match := digitPattern.FindString(title)
	if match == "" {
		return nil
	}
	var value int
	if _, err := fmt.Sscanf(match, "%d", &value); err != nil {
		return nil
	}
	return &value
}

func buildImportedTitle(originalTitle string, chapterNumber int) string {
	trimmed := strings.TrimSpace(originalTitle)
	if trimmed == "" {
		return fmt.Sprintf("第%d章", chapterNumber)
	}
	return trimmed
}

func firstImportNonBlank(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func anyString(value any) string {
	if value == nil {
		return ""
	}
	if str, ok := value.(string); ok {
		return str
	}
	return fmt.Sprint(value)
}

func intPointerFromAny(values ...any) *int {
	for _, value := range values {
		if num, ok := toInt(value); ok {
			return &num
		}
	}
	return nil
}

func boolFromAny(value any) bool {
	if b, ok := value.(bool); ok {
		return b
	}
	return strings.EqualFold(anyString(value), "true") || anyString(value) == "1"
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func sortChapterIDs(ids []int64) []int64 {
	copied := append([]int64(nil), ids...)
	sort.Slice(copied, func(i, j int) bool { return copied[i] < copied[j] })
	return copied
}
