package handlers

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"novel-backend-go/internal/http/middleware"
	"novel-backend-go/internal/http/response"
	"novel-backend-go/internal/model"
	"novel-backend-go/internal/service"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

func (h *CompatHandler) ImportPreview(c *gin.Context) {
	file, header, err := c.Request.FormFile("file")
	if err != nil {
		response.Error(c, http.StatusBadRequest, "文件不能为空")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "读取文件失败", "message": err.Error()})
		return
	}
	result, err := h.services.Import.Preview(service.ImportFile{Name: header.Filename, Data: data})
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *CompatHandler) ImportChapters(c *gin.Context) {
	novelID := paramInt64(c, "novelId")
	if !h.ensureNovelOwner(c, novelID, middleware.CurrentUserID(c)) {
		return
	}
	var payload struct {
		Chapters              []map[string]any `json:"chapters"`
		AutoSplitLongChapters bool             `json:"autoSplitLongChapters"`
	}
	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求体格式错误", "message": err.Error()})
		return
	}
	result, err := h.services.Import.ImportChapters(novelID, payload.Chapters, payload.AutoSplitLongChapters)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *CompatHandler) ImportPostProcess(c *gin.Context) {
	novelID := paramInt64(c, "novelId")
	if !h.ensureNovelOwner(c, novelID, middleware.CurrentUserID(c)) {
		return
	}
	var payload struct {
		ChapterIDs     []int64 `json:"chapterIds"`
		BuildMemory    *bool   `json:"buildMemory"`
		BuildGraph     *bool   `json:"buildGraph"`
		PreferredModel string  `json:"preferredModel"`
	}
	_ = c.ShouldBindJSON(&payload)
	buildMemory := true
	buildGraph := true
	if payload.BuildMemory != nil {
		buildMemory = *payload.BuildMemory
	}
	if payload.BuildGraph != nil {
		buildGraph = *payload.BuildGraph
	}
	result, err := h.postProcessImportedChapters(c, novelID, payload.ChapterIDs, buildMemory, buildGraph, payload.PreferredModel)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *CompatHandler) postProcessImportedChapters(c *gin.Context, novelID int64, chapterIDs []int64, buildMemory, buildGraph bool, preferredModel string) (map[string]any, error) {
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

	chapters := make([]model.ChapterDetail, 0, len(chapterIDs))
	if err := h.services.DB.Raw(`
		SELECT id, novel_id, title, COALESCE(content, '') AS content, COALESCE(summary, '') AS summary,
		       COALESCE(chapter_number, 0) AS chapter_number, COALESCE(word_count, 0) AS word_count,
		       COALESCE(status, 'DRAFT') AS status
		FROM chapters
		WHERE novel_id = ? AND id IN ?
		ORDER BY chapter_number ASC, id ASC
	`, novelID, chapterIDs).Scan(&chapters).Error; err != nil {
		return nil, err
	}
	if len(chapters) == 0 {
		return nil, errors.New("没有找到匹配的导入章节")
	}

	warnings := make([]string, 0)
	memoryProcessedCount := 0
	graphProcessedCount := 0
	userID := middleware.CurrentUserID(c)

	if buildMemory {
		for _, chapter := range chapters {
			summary, _, err := h.generateChapterMemorySummary(c, chapter, preferredModel)
			if err != nil {
				warnings = append(warnings, fmt.Sprintf("第%d章摘要/记忆抽取失败：%s", chapter.ChapterNumber, err.Error()))
				continue
			}
			if strings.TrimSpace(summary) != "" {
				if _, updateErr := h.services.Chapter.Update(chapter.ID, map[string]any{"summary": summary}); updateErr != nil {
					warnings = append(warnings, fmt.Sprintf("第%d章摘要保存失败：%s", chapter.ChapterNumber, updateErr.Error()))
					continue
				}
				h.services.Chapter.SaveChapterSummary(novelID, chapter.ChapterNumber, summary)
			}
			memoryProcessedCount++
		}
	}

	if buildGraph {
		for _, chapter := range chapters {
			_, err := h.extractAndSaveGraphForChapter(c.Request.Context(), userID, novelID, chapter.ChapterNumber, map[string]any{
				"title":   chapter.Title,
				"content": chapter.Content,
			}, preferredModel)
			if err != nil {
				warnings = append(warnings, fmt.Sprintf("第%d章图谱关系抽取未完成：%s", chapter.ChapterNumber, err.Error()))
				continue
			}
			graphProcessedCount++
		}
	}

	return map[string]any{
		"processedCount":       len(chapters),
		"memoryProcessedCount": memoryProcessedCount,
		"graphProcessedCount":  graphProcessedCount,
		"warnings":             warnings,
		"estimatedCredits":     h.estimatePostProcessCredits(chapters, preferredModel, buildMemory, buildGraph),
		"message":              "导入后 AI 抽取已完成，实际字数点消耗以模型输入输出为准。",
	}, nil
}

func (h *CompatHandler) estimatePostProcessCredits(chapters []model.ChapterDetail, preferredModel string, buildMemory, buildGraph bool) map[string]any {
	out := map[string]any{}
	if !buildMemory && !buildGraph {
		return out
	}
	modelConfig, err := h.services.AI.ResolveModel(h.baseModelIDForExtraction(preferredModel))
	if err != nil {
		return out
	}
	summaryInputChars := 0
	graphInputChars := 0
	for _, chapter := range chapters {
		contentLen := len([]rune(chapter.Content))
		if contentLen > 8000 {
			contentLen = 8000
		}
		summaryInputChars += contentLen
		if contentLen > 5000 {
			graphInputChars += 5000
		} else {
			graphInputChars += contentLen
		}
	}
	if buildMemory {
		out["memoryEstimate"] = h.services.AI.CalculateCost(modelConfig, summaryInputChars, len(chapters)*1800)
	}
	if buildGraph {
		output := len(chapters) * 800
		if output < 1200 {
			output = 1200
		}
		out["graphEstimate"] = h.services.AI.CalculateCost(modelConfig, graphInputChars, output)
	}
	return out
}

func (h *CompatHandler) FinalizeImportedNovel(c *gin.Context) {
	novelID := paramInt64(c, "novelId")
	if !h.ensureNovelOwner(c, novelID, middleware.CurrentUserID(c)) {
		return
	}
	payload := map[string]any{}
	_ = c.ShouldBindJSON(&payload)
	chapterIDs := int64SliceFromAny(payload["chapterIds"])
	preferredModel := asString(payload["preferredModel"])

	result, err := h.finalizeImportedNovelEnhanced(c.Request.Context(), middleware.CurrentUserID(c), novelID, chapterIDs, payload)
	if err == nil {
		c.JSON(http.StatusOK, result)
		return
	}

	fallbackResult, fallbackErr := h.services.Import.FinalizeImportedNovel(novelID, chapterIDs, preferredModel)
	if fallbackErr != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "导入小说结构初始化失败", "message": fallbackErr.Error(), "enhancedError": err.Error()})
		return
	}
	fallbackResult["enhanced"] = false
	fallbackResult["warnings"] = []string{"AI拆书初始化失败，已回退到基础卷规划: " + err.Error()}
	c.JSON(http.StatusOK, fallbackResult)
}

func (h *CompatHandler) finalizeImportedNovelEnhanced(ctx context.Context, userID, novelID int64, chapterIDs []int64, payload map[string]any) (map[string]any, error) {
	novel := map[string]any{}
	_ = h.services.DB.Raw(`
		SELECT id, COALESCE(title, '') AS title, COALESCE(description, '') AS description,
		       COALESCE(outline, '') AS outline, COALESCE(target_total_chapters, 0) AS target_total_chapters,
		       COALESCE(total_word_target, 0) AS total_word_target, COALESCE(planned_volume_count, 0) AS planned_volume_count
		FROM novels WHERE id = ? LIMIT 1
	`, novelID).Scan(&novel).Error
	if len(novel) == 0 {
		return nil, fmt.Errorf("小说不存在: %d", novelID)
	}
	chapters, err := h.importedNovelChapters(novelID, chapterIDs)
	if err != nil {
		return nil, err
	}
	if len(chapters) == 0 {
		return nil, errors.New("没有可用于拆书的导入章节")
	}
	chapterSamples := buildImportedChapterSamples(chapters, 32000)
	outlineText, err := h.inferImportedNovelOutline(ctx, userID, novel, chapters, chapterSamples, payload)
	if err != nil {
		return nil, err
	}
	outlineID, outline, err := h.saveImportedNovelOutline(userID, novel, chapters, outlineText, chapterSamples)
	if err != nil {
		return nil, err
	}
	volumeCount := pickCompatInt(payload["volumeCount"], 0)
	if volumeCount <= 0 {
		volumeCount = pickCompatInt(novel["planned_volume_count"], 0)
	}
	if volumeCount <= 0 {
		volumeCount = estimateImportedVolumeCount(len(chapters))
	}
	volumePayload := copyMap(payload)
	volumePayload["importedNovel"] = true
	volumes, err := h.generateConfirmedOutlineVolumes(ctx, userID, novelID, outlineID, volumeCount, volumePayload, outline)
	if err != nil {
		return nil, err
	}
	profileSummary := h.generateImportedVolumeProfiles(ctx, userID, volumes, payload)
	activeVolumeID := any(nil)
	activeVolumeNumber := any(nil)
	if len(volumes) > 0 {
		activeVolumeID = firstNonNil(volumes[0], "id")
		activeVolumeNumber = firstNonNil(volumes[0], "volume_number", "volumeNumber")
	}
	return map[string]any{
		"novelId":                   novelID,
		"outlineId":                 outlineID,
		"importedChapterCount":      len(chapters),
		"importedWordCount":         sumImportedChapterWords(chapters),
		"targetTotalChapters":       firstNonNil(novel, "target_total_chapters"),
		"plannedVolumeCount":        volumeCount,
		"volumeCount":               len(volumes),
		"activeVolumeId":            activeVolumeID,
		"activeVolumeNumber":        activeVolumeNumber,
		"samplingStrategy":          "front-middle-back",
		"usedFallbackVolumes":       false,
		"enhanced":                  true,
		"profileGeneratedCount":     profileSummary.GeneratedCount,
		"profileGeneratedVolumes":   profileSummary.SuccessVolumes,
		"profileGenerationWarnings": profileSummary.Warnings,
		"message":                   "导入小说拆书、大纲、卷规划与本卷人设初始化完成。",
	}, nil
}

type importedChapterRow struct {
	ID            int64
	ChapterNumber int
	Title         string
	Summary       string
	Content       string
	WordCount     int
}

type importedProfileGenerationSummary struct {
	GeneratedCount int
	SuccessVolumes int
	Warnings       []string
}

func (h *CompatHandler) importedNovelChapters(novelID int64, chapterIDs []int64) ([]importedChapterRow, error) {
	rows := make([]importedChapterRow, 0)
	query := h.services.DB.Table("chapters").
		Select("id, chapter_number, COALESCE(title, '') AS title, COALESCE(summary, '') AS summary, COALESCE(content, '') AS content, COALESCE(word_count, 0) AS word_count").
		Where("novel_id = ?", novelID).
		Order("chapter_number ASC, id ASC")
	if len(chapterIDs) > 0 {
		query = query.Where("id IN ?", chapterIDs)
	}
	if err := query.Scan(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func (h *CompatHandler) inferImportedNovelOutline(ctx context.Context, userID int64, novel map[string]any, chapters []importedChapterRow, chapterSamples string, payload map[string]any) (string, error) {
	variables := map[string]any{
		"novel_title":         asString(novel["title"]),
		"title":               asString(novel["title"]),
		"novel_description":   asString(novel["description"]),
		"description":         asString(novel["description"]),
		"chapter_count":       len(chapters),
		"imported_word_count": sumImportedChapterWords(chapters),
		"chapter_samples":     chapterSamples,
	}
	template := managedPromptContent(h.services, "import.novel_outline.infer.v1")
	if strings.TrimSpace(template) == "" {
		template = `你是资深长篇小说拆书编辑。请根据导入章节抽样，为《{{novel_title}}》推断完整全书大纲。

小说简介：{{novel_description}}
导入章节数：{{chapter_count}}
导入字数：{{imported_word_count}}

章节抽样：
{{chapter_samples}}

请输出可用于后续续写的中文大纲，必须包含作品定位、主线目标、核心冲突、主要角色关系、已发生剧情、未解决悬念和后续方向。`
	}
	prompt := renderPromptTemplate(template, variables)
	result, err := h.services.AI.CallWithConfig(ctx, userID, prompt, requestedModelDeep(payload), aiRequestConfig(payload), optionalInt(payload["maxTokens"]), optionalFloat(payload["temperature"]), "import_novel_outline_infer")
	if err != nil {
		if strings.TrimSpace(result.ErrorMessage) != "" {
			return "", fmt.Errorf("导入大纲推断失败: %s", result.ErrorMessage)
		}
		return "", fmt.Errorf("导入大纲推断失败: %w", err)
	}
	if strings.TrimSpace(result.Content) == "" {
		return "", errors.New("导入大纲推断失败: AI返回为空")
	}
	return strings.TrimSpace(result.Content), nil
}

func (h *CompatHandler) saveImportedNovelOutline(userID int64, novel map[string]any, chapters []importedChapterRow, outlineText, chapterSamples string) (int64, map[string]any, error) {
	novelID := pickCompatInt64(novel["id"], 0)
	if novelID <= 0 {
		return 0, nil, errors.New("小说ID无效")
	}
	updates := map[string]any{"updated_at": time.Now()}
	if h.services.Schema.ColumnExists("novels", "outline") {
		updates["outline"] = outlineText
	}
	if h.services.Schema.ColumnExists("novels", "creation_stage") {
		updates["creation_stage"] = "OUTLINE_CONFIRMED"
	}
	if err := h.services.DB.Table("novels").Where("id = ?", novelID).Updates(updates).Error; err != nil {
		return 0, nil, err
	}
	if !h.services.Schema.TableExists("novel_outlines") {
		return 0, nil, errors.New("novel_outlines 表不存在，无法保存导入大纲")
	}
	targetChapters := pickCompatInt(novel["target_total_chapters"], 0)
	if targetChapters <= 0 {
		targetChapters = len(chapters)
	}
	targetWords := pickCompatInt(novel["total_word_target"], 0)
	record := map[string]any{
		"novel_id":             novelID,
		"title":                firstNonBlankString(asString(novel["title"])+" 导入拆书大纲", "导入拆书大纲"),
		"genre":                asString(novel["genre"]),
		"basic_idea":           asString(novel["description"]),
		"plot_structure":       outlineText,
		"target_chapter_count": targetChapters,
		"target_word_count":    targetWords,
		"status":               "CONFIRMED",
		"is_ai_generated":      true,
		"last_modified_by_ai":  time.Now().Format("2006-01-02 15:04:05"),
		"created_by":           userID,
		"created_at":           time.Now(),
		"updated_at":           time.Now(),
	}
	if h.services.Schema.ColumnExists("novel_outlines", "react_decision_log") {
		record["react_decision_log"] = truncateRunes(chapterSamples, 4000)
	}
	outlineID, err := createWithLastInsertID(h.services, "novel_outlines", record)
	if err != nil {
		return 0, nil, err
	}
	outline := map[string]any{
		"id":                   outlineID,
		"novel_id":             novelID,
		"plot_structure":       outlineText,
		"basic_idea":           record["basic_idea"],
		"target_chapter_count": targetChapters,
		"imported_novel":       true,
	}
	return outlineID, outline, nil
}

func (h *CompatHandler) generateImportedVolumeProfiles(ctx context.Context, userID int64, volumes []map[string]any, payload map[string]any) importedProfileGenerationSummary {
	summary := importedProfileGenerationSummary{Warnings: []string{}}
	if len(volumes) == 0 {
		return summary
	}
	handler := NewVolumeHandler(h.services)
	sem := make(chan struct{}, 3)
	var wg sync.WaitGroup
	var mu sync.Mutex
	for _, volume := range volumes {
		volumeID := pickCompatInt64(firstNonNil(volume, "id"), 0)
		if volumeID <= 0 {
			continue
		}
		wg.Add(1)
		go func(v map[string]any, id int64) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			profilePayload := copyMap(payload)
			profilePayload["userRequirement"] = firstNonBlankString(
				asString(payload["profileRequirement"]),
				asString(payload["userRequirement"]),
				"这是导入小说初始化，请尽量从原文已有内容提取本卷真实人设，不要凭空新增无依据角色。",
			)
			result, err := handler.generateVolumeCharacterProfilesForVolume(ctx, userID, id, profilePayload)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				summary.Warnings = append(summary.Warnings, fmt.Sprintf("%s 人设提取失败: %s", asString(v["title"]), err.Error()))
				return
			}
			summary.SuccessVolumes++
			summary.GeneratedCount += pickCompatInt(result["count"], 0)
		}(volume, volumeID)
	}
	wg.Wait()
	return summary
}

func buildImportedChapterSamples(chapters []importedChapterRow, maxChars int) string {
	if maxChars <= 0 {
		maxChars = 32000
	}
	selected := selectImportedSampleChapters(chapters)
	var builder strings.Builder
	for _, chapter := range selected {
		part := fmt.Sprintf("【第%d章】%s\n摘要：%s\n正文节选：\n%s\n\n",
			chapter.ChapterNumber,
			chapter.Title,
			firstNonBlankString(chapter.Summary, "无"),
			truncateRunes(strings.TrimSpace(chapter.Content), 1600),
		)
		if builder.Len()+len([]byte(part)) > maxChars && builder.Len() > 0 {
			break
		}
		builder.WriteString(part)
	}
	return builder.String()
}

func selectImportedSampleChapters(chapters []importedChapterRow) []importedChapterRow {
	if len(chapters) <= 24 {
		return chapters
	}
	seen := map[int]bool{}
	result := make([]importedChapterRow, 0, 24)
	addRange := func(start, end int) {
		if start < 0 {
			start = 0
		}
		if end > len(chapters) {
			end = len(chapters)
		}
		for i := start; i < end; i++ {
			if !seen[i] {
				seen[i] = true
				result = append(result, chapters[i])
			}
		}
	}
	addRange(0, 8)
	mid := len(chapters) / 2
	addRange(mid-4, mid+4)
	addRange(len(chapters)-8, len(chapters))
	sort.Slice(result, func(i, j int) bool {
		return result[i].ChapterNumber < result[j].ChapterNumber
	})
	return result
}

func sumImportedChapterWords(chapters []importedChapterRow) int {
	total := 0
	for _, chapter := range chapters {
		if chapter.WordCount > 0 {
			total += chapter.WordCount
		} else {
			total += countImportedTextUnits(chapter.Content)
		}
	}
	return total
}

func countImportedTextUnits(content string) int {
	count := 0
	for _, r := range content {
		if r == '\n' || r == '\r' || r == '\t' || r == ' ' || r == '　' {
			continue
		}
		count++
	}
	return count
}

func estimateImportedVolumeCount(chapterCount int) int {
	switch {
	case chapterCount >= 240:
		return 8
	case chapterCount >= 180:
		return 6
	case chapterCount >= 120:
		return 5
	case chapterCount >= 60:
		return 4
	case chapterCount >= 25:
		return 3
	default:
		return 2
	}
}

func int64SliceFromAny(value any) []int64 {
	switch typed := value.(type) {
	case []int64:
		return typed
	case []int:
		result := make([]int64, 0, len(typed))
		for _, item := range typed {
			result = append(result, int64(item))
		}
		return result
	case []float64:
		result := make([]int64, 0, len(typed))
		for _, item := range typed {
			result = append(result, int64(item))
		}
		return result
	case []any:
		result := make([]int64, 0, len(typed))
		for _, item := range typed {
			if id := pickCompatInt64(item, 0); id > 0 {
				result = append(result, id)
			}
		}
		return result
	default:
		return nil
	}
}
