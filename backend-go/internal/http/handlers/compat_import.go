package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"novel-backend-go/internal/http/middleware"
	"novel-backend-go/internal/http/response"
	"novel-backend-go/internal/model"
	"novel-backend-go/internal/service"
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
	if buildMemory || buildGraph {
		c.JSON(http.StatusBadRequest, gin.H{"error": "导入正文已保存，请在写作工作台的故事记忆同步弹窗中整理账本后继续写作"})
		return
	}
	result, err := h.services.Import.PostProcessImportedChapters(novelID, payload.ChapterIDs, false, false, payload.PreferredModel)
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

	result, err := h.finalizeImportedNovelEnhanced(c.Request.Context(), middleware.CurrentUserID(c), novelID, chapterIDs, payload, nil)
	if err == nil {
		c.JSON(http.StatusOK, result)
		return
	}
	if payload["draft"] == true {
		c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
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

func (h *CompatHandler) FinalizeImportedNovelStream(c *gin.Context) {
	novelID := paramInt64(c, "novelId")
	if !h.ensureNovelOwner(c, novelID, middleware.CurrentUserID(c)) {
		return
	}
	payload := map[string]any{}
	_ = c.ShouldBindJSON(&payload)
	payload["draft"] = true
	chapterIDs := int64SliceFromAny(payload["chapterIds"])
	setSSEHeaders(c)
	setSSEHeaders(c)
	writeSSERaw(c, "phase", "正在读取导入正文并准备续写提示...")
	c.Writer.Flush()
	result, err := h.finalizeImportedNovelEnhanced(c.Request.Context(), middleware.CurrentUserID(c), novelID, chapterIDs, payload, func(chunk string) error {
		writeSSERaw(c, "chunk", chunk)
		c.Writer.Flush()
		return c.Request.Context().Err()
	})
	if err != nil {
		writeSSERaw(c, "error", err.Error())
		c.Writer.Flush()
		return
	}
	encoded, _ := json.Marshal(result)
	writeSSERaw(c, "done", string(encoded))
	c.Writer.Flush()
}

// PrepareImportedNovel persists only the non-AI import structure so the user
// can enter the studio and choose a model before any analysis runs.
func (h *CompatHandler) PrepareImportedNovel(c *gin.Context) {
	novelID := paramInt64(c, "novelId")
	if !h.ensureNovelOwner(c, novelID, middleware.CurrentUserID(c)) {
		return
	}
	chapters, err := h.importedNovelChapters(novelID, nil)
	if err == nil && len(chapters) == 0 {
		err = errors.New("没有可用于初始化的导入章节")
	}
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
		return
	}
	plan, err := h.services.Import.InitializeImportedVolumes(novelID, 0)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"novelId": novelID, "importedChapterCount": len(chapters), "plannedVolumeCount": plan.PlannedVolumeCount, "activeVolumeId": plan.ActiveVolumeID, "nextChapterNumber": plan.NextChapterNumber})
}

func (h *CompatHandler) ImportedNovelStatus(c *gin.Context) {
	novelID := paramInt64(c, "novelId")
	if !h.ensureNovelOwner(c, novelID, middleware.CurrentUserID(c)) {
		return
	}
	through, err := h.services.ImportedMemoryThrough(novelID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
		return
	}
	outlineReady := false
	if h.services.Schema.TableExists("novel_outlines") && h.services.Schema.ColumnExists("novel_outlines", "title") {
		var count int64
		query := h.services.DB.Table("novel_outlines").Where("novel_id = ? AND title LIKE ?", novelID, "%导入拆书大纲%")
		if h.services.Schema.ColumnExists("novel_outlines", "status") {
			query = query.Where("status = ?", "CONFIRMED")
		}
		if err := query.Limit(1).Count(&count).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
			return
		}
		outlineReady = count > 0
	}
	c.JSON(http.StatusOK, gin.H{"imported": through > 0, "throughChapter": through, "outlineReady": outlineReady, "setupNeeded": through > 0 && !outlineReady})
}

func (h *CompatHandler) finalizeImportedNovelEnhanced(ctx context.Context, userID, novelID int64, chapterIDs []int64, payload map[string]any, onContent func(string) error) (map[string]any, error) {
	novel := map[string]any{}
	_ = h.services.DB.Raw(`
		SELECT id, COALESCE(title, '') AS title, COALESCE(description, '') AS description,
		       COALESCE(outline, '') AS outline, COALESCE(target_total_chapters, 0) AS target_total_chapters,
		       COALESCE(total_word_target, 0) AS total_word_target, COALESCE(planned_volume_count, 0) AS planned_volume_count,
		       COALESCE(words_per_chapter, 0) AS words_per_chapter
		FROM novels WHERE id = ? LIMIT 1
	`, novelID).Scan(&novel).Error
	if len(novel) == 0 {
		return nil, fmt.Errorf("小说不存在: %d", novelID)
	}
	chapters, err := h.importedNovelChapters(novelID, chapterIDs)
	if err != nil {
		return nil, err
	}
	through, err := h.services.ImportedMemoryThrough(novelID)
	if err != nil {
		return nil, err
	}
	if through > 0 {
		filtered := chapters[:0]
		for _, chapter := range chapters {
			if chapter.ChapterNumber <= through {
				filtered = append(filtered, chapter)
			}
		}
		chapters = filtered
	}
	if len(chapters) == 0 {
		return nil, errors.New("没有可用于拆书的导入章节")
	}
	novel["world_setting"] = foundationContext(h.services.DB, novelID)
	if idea := strings.TrimSpace(asString(payload["basicIdea"])); idea != "" {
		novel["continuation_idea"] = idea
	}
	novel["continuation_requirement"] = strings.TrimSpace(asString(payload["regenerationRequirement"]))
	chapterSamples := buildImportedChapterSamples(chapters, 200000)
	outlineText, err := h.inferImportedNovelOutline(ctx, userID, novel, chapters, chapterSamples, payload, onContent)
	if err != nil {
		return nil, err
	}
	outlineID, _, err := h.saveImportedNovelOutline(userID, novel, chapters, outlineText, chapterSamples, payload["draft"] == true)
	if err != nil {
		return nil, err
	}
	plan, err := h.services.Import.InitializeImportedVolumes(novelID, outlineID)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"novelId":              novelID,
		"outlineId":            outlineID,
		"importedChapterCount": len(chapters),
		"importedWordCount":    sumImportedChapterWords(chapters),
		"targetTotalChapters":  plan.TargetTotalChapters,
		"plannedVolumeCount":   plan.PlannedVolumeCount,
		"volumeCount":          len(plan.Volumes),
		"activeVolumeId":       plan.ActiveVolumeID,
		"activeVolumeNumber":   plan.ActiveVolumeNumber,
		"nextChapterNumber":    plan.NextChapterNumber,
		"samplingStrategy":     "front-middle-back",
		"usedFallbackVolumes":  false,
		"enhanced":             true,
		"warnings":             []string{},
		"message":              "导入续写大纲已生成；账本可在写作页按批次继续整理。",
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

func (h *CompatHandler) inferImportedNovelOutline(ctx context.Context, userID int64, novel map[string]any, chapters []importedChapterRow, chapterSamples string, payload map[string]any, onContent func(string) error) (string, error) {
	template := managedPromptContent(h.services, "import.novel_outline.infer.v1")
	if templateID := pickCompatInt64(payload["templateId"], 0); templateID > 0 {
		selected := h.outlineTemplateContent(templateID)
		if selected == "" {
			return "", fmt.Errorf("所选大纲模板不可用，请重新选择")
		}
		novel["selected_outline_template"] = selected
	}
	prompt := buildImportedNovelOutlinePrompt(template, novel, chapters, chapterSamples)
	var result service.AICallResult
	var err error
	if onContent != nil {
		result, err = h.services.AI.StreamWithConfig(ctx, userID, prompt, requestedModelDeep(payload), aiRequestConfig(payload), generationMaxTokens(payload), optionalFloat(payload["temperature"]), "import_novel_outline_infer", onContent)
	} else {
		result, err = h.services.AI.CallWithConfig(ctx, userID, prompt, requestedModelDeep(payload), aiRequestConfig(payload), generationMaxTokens(payload), optionalFloat(payload["temperature"]), "import_novel_outline_infer")
	}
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

func buildImportedNovelOutlinePrompt(template string, novel map[string]any, chapters []importedChapterRow, chapterSamples string) string {
	existingOutline := strings.TrimSpace(asString(novel["outline"]))
	worldSetting := strings.TrimSpace(asString(novel["world_setting"]))
	variables := map[string]any{
		"novel_title":              asString(novel["title"]),
		"title":                    asString(novel["title"]),
		"novel_description":        asString(novel["description"]),
		"description":              asString(novel["description"]),
		"chapter_count":            len(chapters),
		"imported_word_count":      sumImportedChapterWords(chapters),
		"chapter_samples":          chapterSamples,
		"target_total_chapters":    novelChapterTarget(novel, nil),
		"planned_volume_count":     firstNonNil(novel, "planned_volume_count", "plannedVolumeCount"),
		"words_per_chapter":        firstNonNil(novel, "words_per_chapter", "wordsPerChapter"),
		"total_word_target":        firstNonNil(novel, "total_word_target", "totalWordTarget"),
		"existing_outline":         existingOutline,
		"world_setting":            worldSetting,
		"basic_idea":               asString(novel["continuation_idea"]),
		"basicIdea":                asString(novel["continuation_idea"]),
		"idea":                     asString(novel["continuation_idea"]),
		"user_idea":                asString(novel["continuation_idea"]),
		"target_chapters":          novelChapterTarget(novel, nil),
		"targetChapterCount":       novelChapterTarget(novel, nil),
		"target_words":             firstNonNil(novel, "total_word_target"),
		"targetWordCount":          firstNonNil(novel, "total_word_target"),
		"outline_word_limit":       2000,
		"outlineWordLimit":         2000,
		"user_requirement":         asString(novel["continuation_requirement"]),
		"regeneration_requirement": asString(novel["continuation_requirement"]),
		"current_outline":          existingOutline,
		"previous_outline":         existingOutline,
	}
	if strings.TrimSpace(template) == "" {
		template = `你是资深长篇小说拆书编辑。请根据导入章节抽样，为《{{novel_title}}》推断完整全书大纲。

小说简介：{{novel_description}}
已有大纲/规划：{{existing_outline}}
已有世界观与规则：{{world_setting}}
导入章节数：{{chapter_count}}
导入字数：{{imported_word_count}}

章节抽样：
{{chapter_samples}}

请输出可用于后续续写的中文大纲，必须包含作品定位、主线目标、核心冲突、主要角色关系、已发生剧情、未解决悬念和后续方向。`
	}
	prompt := renderPromptTemplate(template, variables)
	if !strings.Contains(template, "{{chapter_samples}}") && !strings.Contains(template, "{{ chapter_samples }}") {
		prompt += "\n\n【导入正文】\n" + chapterSamples
	}
	if selected := strings.TrimSpace(asString(novel["selected_outline_template"])); selected != "" {
		selectedVariables := copyMap(variables)
		selectedVariables["chapter_samples"] = "见上方导入正文"
		prompt += "\n\n【用户选择的大纲模板】请按以下模板组织大纲，涉及新书开篇的要求以续写约束为准：\n" + renderPromptTemplate(selected, selectedVariables, asString(novel["title"]), novelChapterTarget(novel, nil), pickCompatInt(novel["total_word_target"], 0), asString(novel["continuation_idea"]), 2000)
	}
	if existingOutline != "" && !strings.Contains(template, "{{existing_outline}}") {
		prompt += "\n\n【已有小说大纲】\n" + existingOutline
	}
	if worldSetting != "" && !strings.Contains(template, "{{world_setting}}") {
		prompt += "\n\n【已有世界观与规则】\n" + worldSetting
	}
	if plan := novelPlanPromptContext(novel); plan != "" {
		prompt += "\n\n" + plan
	}
	if idea := strings.TrimSpace(asString(novel["continuation_idea"])); idea != "" {
		prompt += "\n\n【用户填写的续写构思】\n" + idea
	}
	if requirement := strings.TrimSpace(asString(novel["continuation_requirement"])); requirement != "" {
		prompt += "\n\n【用户的生成要求】\n" + requirement
	}
	lastWritten := 0
	for _, chapter := range chapters {
		if chapter.ChapterNumber > lastWritten {
			lastWritten = chapter.ChapterNumber
		}
	}
	prompt += fmt.Sprintf("\n\n已导入%d章，已写正文截至第%d章。先忠实整理已发生剧情，再按用户当前创作计划安排尚未写出的阶段；不得把导入章数当成全书目标，也不得自行套用默认体量。", len(chapters), lastWritten)
	prompt += "\n导入结尾的原文是续写起点。必须单列‘导入结束时的衔接现场’，逐场景说明末章真实发生的动作、人物所在位置、时间推进和未完成事件；末章如切换到另一条线，分别保留各条线的最后现场，不能把较早阶段当成导入结尾。已发生剧情与未来推演分开，正文尚未证实的身份、能力和反转只能列为猜测或后续计划。"
	prompt += "\n\n【续写规划约束】这是一部已有正文后的续写规划。正文超出输入预算时，上文为开头、中间两段和结尾的抽取片段，并非完整正文；未出现在样本中的事件不能推断为没有发生。请先结合小说原有大纲、世界观和简介，整理已确认设定，再以导入正文结束处作为下一章起点规划后续。遵守用户填写的全书目标章数和卷数，按实际已导入章数计算下一章及当前卷；不得重写已发生剧情，不得将导入章节当作未来剧情。未来卷内可以随着剧情发展扩展角色、地点和支线，不要锁死未来人物总数或把所有卷写成唯一不可调整的剧情清单。"
	target, volumeCount := novelChapterTarget(novel, nil), pickCompatInt(novel["planned_volume_count"], 0)
	continuation := fmt.Sprintf("已导入%d章；目标%d章、%d卷；下一章从第%d章开始。", lastWritten, target, volumeCount, lastWritten+1)
	if ranges, err := service.PlanNovelVolumes(target, volumeCount); err == nil {
		for _, span := range ranges {
			if lastWritten+1 >= span.Start && lastWritten+1 <= span.End {
				continuation += fmt.Sprintf("下一章属于第%d卷（第%d-%d章）。", span.Number, span.Start, span.End)
				break
			}
		}
	}
	prompt += "\n" + continuation + "规划需要尊重既有大纲与世界观，并允许未来扩展角色和支线，不锁死人物总数。"
	return prompt
}

func (h *CompatHandler) saveImportedNovelOutline(userID int64, novel map[string]any, chapters []importedChapterRow, outlineText, chapterSamples string, draft bool) (int64, map[string]any, error) {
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
	if draft {
		record["status"] = "DRAFT"
	}
	if h.services.Schema.ColumnExists("novel_outlines", "react_decision_log") {
		record["react_decision_log"] = truncateRunes(chapterSamples, 4000)
	}
	var outlineID int64
	if h.services.Schema.ColumnExists("novel_outlines", "title") {
		_ = h.services.DB.Table("novel_outlines").Select("id").Where("novel_id = ? AND title LIKE ?", novelID, "%导入拆书大纲%").Order("id ASC").Limit(1).Scan(&outlineID).Error
	}
	if outlineID > 0 {
		delete(record, "created_at")
		delete(record, "created_by")
		if err := h.services.DB.Table("novel_outlines").Where("id = ?", outlineID).Updates(record).Error; err != nil {
			return 0, nil, err
		}
	} else {
		var err error
		outlineID, err = createWithLastInsertID(h.services, "novel_outlines", record)
		if err != nil {
			return 0, nil, err
		}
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
	if len(chapters) == 0 {
		return ""
	}
	var full strings.Builder
	for _, chapter := range chapters {
		fmt.Fprintf(&full, "【第%d章】%s\n摘要：%s\n正文：\n%s\n\n",
			chapter.ChapterNumber, truncateRunes(chapter.Title, 80),
			truncateRunes(firstNonBlankString(chapter.Summary, "无"), 160), strings.TrimSpace(chapter.Content))
	}
	all := []rune(full.String())
	if len(all) <= maxChars {
		return string(all)
	}
	labels := []string{"\n【开头抽样】\n", "\n【中间抽样一】\n", "\n【中间抽样二】\n", "\n【结尾抽样】\n"}
	overhead := 0
	for _, label := range labels {
		overhead += len([]rune(label))
	}
	if maxChars <= overhead+4 {
		return string(all[len(all)-maxChars:])
	}
	segmentSize := (maxChars - overhead) / 4
	band := len(all) / 4
	starts := []int{0, band + rand.Intn(max(1, band-segmentSize+1)), 2*band + rand.Intn(max(1, band-segmentSize+1)), len(all) - segmentSize}
	var sampled strings.Builder
	for i, start := range starts {
		sampled.WriteString(labels[i])
		sampled.WriteString(string(all[start : start+segmentSize]))
	}
	return sampled.String()
}

func sampleImportedChapter(part string, limit int) string {
	runes := []rune(part)
	if len(runes) <= limit {
		return part
	}
	marker := []rune("\n……【中段省略，以下为本章结尾原文】……\n")
	if limit <= len(marker)+2 {
		return string(runes[:max(0, limit)])
	}
	available := limit - len(marker) - 2
	head := max(0, available/3)
	tail := max(0, available-head)
	return string(runes[:head]) + string(marker) + string(runes[len(runes)-tail:]) + "\n\n"
}

func selectImportedSampleChapters(chapters []importedChapterRow) []importedChapterRow {
	if len(chapters) <= 12 {
		return chapters
	}
	frontEnd := max(1, len(chapters)/5)
	middleOneStart, middleOneEnd := len(chapters)/3, len(chapters)/2
	middleTwoStart, middleTwoEnd := len(chapters)/2, len(chapters)*4/5
	indices := []int{
		rand.Intn(frontEnd),
		middleOneStart + rand.Intn(max(1, middleOneEnd-middleOneStart)),
		middleTwoStart + rand.Intn(max(1, middleTwoEnd-middleTwoStart)),
		len(chapters) - 1,
	}
	result := make([]importedChapterRow, 0, 4)
	for _, index := range indices {
		result = append(result, chapters[index])
	}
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
