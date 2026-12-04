package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"novel-backend-go/internal/http/middleware"
	"novel-backend-go/internal/http/response"
	"novel-backend-go/internal/service"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func (h *CompatHandler) GenerateVolumesFromOutline(c *gin.Context) {
	novelID := paramInt64(c, "novelId")
	if novelID <= 0 {
		novelID = paramInt64(c, "volumeId")
	}
	if !requireNovelOwner(c, h.services, novelID) {
		return
	}
	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	if payload == nil {
		payload = map[string]any{}
	}

	novel := map[string]any{}
	_ = h.services.DB.Raw(`
		SELECT id, COALESCE(title, '') AS title, COALESCE(description, '') AS description,
		       COALESCE(outline, '') AS outline, COALESCE(target_total_chapters, 0) AS target_total_chapters,
		       COALESCE(total_word_target, 0) AS total_word_target, COALESCE(planned_volume_count, 0) AS planned_volume_count
		FROM novels WHERE id = ? LIMIT 1
	`, novelID).Scan(&novel).Error
	if len(novel) == 0 {
		resultError(c, "触发失败: "+fmt.Sprintf("小说不存在: %d", novelID))
		return
	}
	fullOutline := fullOutlineContext(h.services.DB, novelID)
	if fullOutline == "" {
		resultError(c, "触发失败: 请先生成并确认全书大纲")
		return
	}

	outline := map[string]any{}
	_ = h.services.DB.Raw(`
		SELECT id, novel_id, COALESCE(basic_idea, '') AS basic_idea,
		       COALESCE(target_chapter_count, 0) AS target_chapter_count,
		       COALESCE(plot_structure, '') AS plot_structure, COALESCE(status, 'DRAFT') AS status,
		       COALESCE(imported_novel, 0) AS imported_novel
		FROM novel_outlines
		WHERE novel_id = ?
		ORDER BY CASE WHEN status = 'CONFIRMED' THEN 0 ELSE 1 END, id DESC
		LIMIT 1
	`, novelID).Scan(&outline).Error
	if len(outline) == 0 && fullOutline != "" {
		outline = map[string]any{
			"novel_id":       novelID,
			"plot_structure": fullOutline,
		}
	} else if len(outline) == 0 {
		resultError(c, "触发失败: 未找到小说大纲对象，请先创建大纲")
		return
	}
	if strings.TrimSpace(asString(outline["plot_structure"])) == "" {
		outline["plot_structure"] = fullOutline
	}

	appendNext := boolFromAny(payload["appendNextVolume"]) || boolFromAny(payload["nextVolume"])
	if appendNext && boolFromAny(payload["forceCloseCurrentVolume"]) {
		volumeID := pickCompatInt64(firstNonNil(payload, "forceCloseVolumeId", "force_close_volume_id"), 0)
		if err := h.forceCloseVolumeBeforeNextGeneration(novelID, volumeID); err != nil {
			resultError(c, "提前结束当前卷失败: "+err.Error())
			return
		}
	}
	replaceVolumeID := pickCompatInt64(firstNonNil(payload, "replaceVolumeId", "replace_volume_id"), 0)
	currentOnly := !appendNext && (h.useCurrentVolumeBlueprintMode(payload, outline) || replaceVolumeID > 0)
	volumeCount := pickCompatInt(payload["volumeCount"], 0)
	if appendNext {
		volumeCount = 1
		payload["appendNextVolume"] = true
		payload["generationMode"] = "next_volume"
	} else if currentOnly {
		volumeCount = 1
		payload["currentVolumeOnly"] = true
		payload["generationMode"] = "current_volume"
	}
	if volumeCount <= 0 {
		volumeCount = h.estimateConfirmedOutlineVolumeCount(novelID, outline)
	}
	userID := middleware.CurrentUserID(c)
	taskID := h.createConfirmedOutlineVolumeTask(userID, novelID, volumeCount, payload)
	payloadCopy := copyMap(payload)
	outlineCopy := copyMap(outline)
	go h.runConfirmedOutlineVolumeTask(context.Background(), taskID, userID, novelID, pickCompatInt64(outline["id"], 0), volumeCount, payloadCopy, outlineCopy)

	resultSuccess(c, gin.H{
		"async":   true,
		"taskId":  nullableTaskID(taskID),
		"novelId": novelID,
		"message": func() string {
			if appendNext {
				return "已触发基于当前上下文的下一卷蓝图生成"
			}
			if currentOnly {
				return "已触发当前卷蓝图生成"
			}
			return "已触发卷规划生成"
		}(),
	})
}

// forceCloseVolumeBeforeNextGeneration moves the volume boundary to its last
// written chapter so the next generated volume starts without a chapter gap.
func (h *CompatHandler) forceCloseVolumeBeforeNextGeneration(novelID, volumeID int64) error {
	return h.services.DB.Transaction(func(tx *gorm.DB) error {
		return h.forceCloseVolumeBeforeNextGenerationTx(tx, novelID, volumeID)
	})
}

func (h *CompatHandler) forceCloseVolumeBeforeNextGenerationTx(tx *gorm.DB, novelID, volumeID int64) error {
	if novelID <= 0 || volumeID <= 0 {
		return errors.New("当前卷不存在")
	}
	if !h.services.Schema.TableExists("novel_volumes") || !h.services.Schema.TableExists("chapters") {
		return errors.New("卷或章节数据表未初始化")
	}

	volume := map[string]any{}
	if err := tx.Raw(`
		SELECT id, novel_id, COALESCE(volume_number, 0) AS volume_number,
		       COALESCE(chapter_start, 0) AS chapter_start, COALESCE(chapter_end, 0) AS chapter_end
		FROM novel_volumes WHERE id = ? AND novel_id = ? LIMIT 1
	`, volumeID, novelID).Scan(&volume).Error; err != nil {
		return err
	}
	if len(volume) == 0 {
		return errors.New("未找到当前卷")
	}
	volumeNumber := pickCompatInt(firstNonNil(volume, "volume_number", "volumeNumber"), 0)
	var newerCount int64
	if err := tx.Raw(`SELECT COUNT(*) FROM novel_volumes WHERE novel_id = ? AND volume_number > ?`, novelID, volumeNumber).Scan(&newerCount).Error; err != nil {
		return err
	}
	if newerCount > 0 {
		return errors.New("当前卷之后已有后续卷，不能再次提前结束")
	}

	chapterStart := pickCompatInt(firstNonNil(volume, "chapter_start", "chapterStart"), 1)
	chapterEnd := pickCompatInt(firstNonNil(volume, "chapter_end", "chapterEnd"), 0)
	if chapterStart <= 0 || chapterEnd < chapterStart {
		return errors.New("当前卷章节范围无效")
	}
	services := *h.services
	services.DB = tx
	lastWritten := (&CompatHandler{services: &services}).lastWrittenChapterInVolume(novelID, volume)
	if lastWritten < chapterStart {
		return errors.New("当前卷还没有已完成的正文，不能提前结束")
	}

	if err := tx.Table("novel_volumes").Where("id = ? AND novel_id = ?", volumeID, novelID).Updates(map[string]any{
		"chapter_end": lastWritten,
		"status":      "COMPLETED",
		"updated_at":  time.Now(),
	}).Error; err != nil {
		return err
	}
	if h.services.Schema.TableExists("volume_chapter_outlines") && h.services.Schema.ColumnExists("volume_chapter_outlines", "global_chapter_number") {
		if err := tx.Table("volume_chapter_outlines").Where("volume_id = ? AND global_chapter_number > ?", volumeID, lastWritten).Updates(map[string]any{
			"status":     "ABANDONED",
			"updated_at": time.Now(),
		}).Error; err != nil {
			return err
		}
	}
	return nil
}

func (h *CompatHandler) ConfirmOutline(c *gin.Context) {
	id := paramInt64(c, "outlineId")
	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	if payload == nil {
		payload = map[string]any{}
	}

	outline := map[string]any{}
	_ = h.services.DB.Raw(`
		SELECT id, novel_id, COALESCE(basic_idea, '') AS basic_idea,
		       COALESCE(target_word_count, 0) AS target_word_count,
		       COALESCE(target_chapter_count, 0) AS target_chapter_count,
		       COALESCE(plot_structure, '') AS plot_structure, COALESCE(status, 'DRAFT') AS status,
		       created_at, updated_at
		FROM novel_outlines WHERE id = ? LIMIT 1
	`, id).Scan(&outline).Error
	if len(outline) == 0 {
		response.Error(c, http.StatusBadRequest, fmt.Sprintf("大纲不存在: %d", id))
		return
	}
	novelID := pickCompatInt64(outline["novel_id"], 0)
	if !requireNovelOwner(c, h.services, novelID) {
		return
	}

	if err := h.services.DB.Table("novel_outlines").Where("id = ?", id).Updates(map[string]any{"status": "CONFIRMED", "updated_at": time.Now()}).Error; err != nil {
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}

	plotStructure := firstNonBlankString(asString(outline["plot_structure"]), asString(outline["basic_idea"]))
	if novelID > 0 && plotStructure != "" {
		_ = h.services.DB.Table("novels").Where("id = ?", novelID).Updates(map[string]any{"outline": plotStructure, "updated_at": time.Now()}).Error
	}

	updated := map[string]any{}
	_ = h.services.DB.Raw(`
		SELECT id, novel_id, COALESCE(basic_idea, '') AS basic_idea,
		       COALESCE(target_word_count, 0) AS target_word_count,
		       COALESCE(target_chapter_count, 0) AS target_chapter_count,
		       COALESCE(plot_structure, '') AS plot_structure, COALESCE(status, 'DRAFT') AS status,
		       created_at, updated_at
		FROM novel_outlines WHERE id = ? LIMIT 1
	`, id).Scan(&updated).Error
	if len(updated) == 0 {
		updated = outline
		updated["status"] = "CONFIRMED"
	}

	if novelID > 0 && h.services.Schema.TableExists("novel_volumes") && !boolFromAny(payload["skipVolumeGeneration"]) {
		userID := middleware.CurrentUserID(c)
		currentOnly := h.useCurrentVolumeBlueprintMode(payload, updated)
		volumeCount := h.estimateConfirmedOutlineVolumeCount(novelID, updated)
		if currentOnly {
			volumeCount = 1
			payload["currentVolumeOnly"] = true
			payload["generationMode"] = "current_volume"
		}
		taskID := h.createConfirmedOutlineVolumeTask(userID, novelID, volumeCount, payload)
		payloadCopy := copyMap(payload)
		outlineCopy := copyMap(updated)
		go h.runConfirmedOutlineVolumeTask(context.Background(), taskID, userID, novelID, id, volumeCount, payloadCopy, outlineCopy)
	}
	go h.extractCoreSettingsForOutline(context.Background(), middleware.CurrentUserID(c), id, requestedModelDeep(payload))

	c.JSON(http.StatusOK, updated)
}

// ConfirmCurrentVolumeBlueprint updates planning data without rewriting prose.
func (h *CompatHandler) ConfirmCurrentVolumeBlueprint(c *gin.Context) {
	novelID := paramInt64(c, "volumeId")
	if !requireNovelOwner(c, h.services, novelID) {
		return
	}
	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	blueprint := strings.TrimSpace(firstPayloadText(payload, "blueprint", "contentOutline", "content_outline"))
	if novelID <= 0 {
		response.Error(c, http.StatusBadRequest, "小说ID无效")
		return
	}
	if blueprint == "" {
		response.Error(c, http.StatusBadRequest, "当前卷蓝图不能为空")
		return
	}

	novel := map[string]any{}
	_ = h.services.DB.Raw(`
		SELECT id, COALESCE(title, '') AS title, COALESCE(description, '') AS description,
		       COALESCE(target_total_chapters, 0) AS target_total_chapters,
		       COALESCE(total_word_target, 0) AS total_word_target, COALESCE(planned_volume_count, 0) AS planned_volume_count
		FROM novels WHERE id = ? LIMIT 1
	`, novelID).Scan(&novel).Error
	if len(novel) == 0 {
		response.Error(c, http.StatusNotFound, "小说不存在")
		return
	}
	existingVolume, err := h.currentBlueprintVolume(novelID, payload)
	if err != nil {
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}

	if fullOutlineContext(h.services.DB, novelID) == "" {
		response.Error(c, http.StatusBadRequest, "请先生成并确认全书大纲")
		return
	}
	volume, err := h.saveInitialConfirmedVolume(novelID, 0, middleware.CurrentUserID(c), novel, map[string]any{}, blueprint, existingVolume)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err.Error())
		return
	}
	c.JSON(http.StatusOK, volume)
}

func (h *CompatHandler) currentVolumeBlueprintStream(c *gin.Context, payload map[string]any) {
	if payload == nil {
		payload = map[string]any{}
	}
	novelID := paramInt64(c, "volumeId")
	if novelID <= 0 {
		writeSSERaw(c, "error", "小说ID无效")
		c.Writer.Flush()
		return
	}
	if !requireNovelOwner(c, h.services, novelID) {
		return
	}
	novel := map[string]any{}
	_ = h.services.DB.Raw(`
		SELECT id, COALESCE(title, '') AS title, COALESCE(description, '') AS description,
		       COALESCE(target_total_chapters, 0) AS target_total_chapters,
		       COALESCE(total_word_target, 0) AS total_word_target, COALESCE(planned_volume_count, 0) AS planned_volume_count,
		       COALESCE(words_per_chapter, 0) AS words_per_chapter
		FROM novels WHERE id = ? LIMIT 1
	`, novelID).Scan(&novel).Error
	if len(novel) == 0 {
		writeSSERaw(c, "error", "小说不存在")
		c.Writer.Flush()
		return
	}
	targetVolume, err := h.currentBlueprintVolume(novelID, payload)
	if err != nil {
		writeSSERaw(c, "error", err.Error())
		c.Writer.Flush()
		return
	}
	currentVolumeNumber := pickCompatInt(firstNonNil(payload, "currentVolumeNumber", "current_volume_number"), 1)
	if currentVolumeNumber <= 0 {
		currentVolumeNumber = 1
	}
	previousBlueprint := ""
	if targetVolume != nil {
		currentVolumeNumber = pickCompatInt(firstNonNil(targetVolume, "volume_number", "volumeNumber"), currentVolumeNumber)
		chapterStart := pickCompatInt(firstNonNil(targetVolume, "chapter_start", "chapterStart"), 1)
		chapterEnd := pickCompatInt(firstNonNil(targetVolume, "chapter_end", "chapterEnd"), chapterStart)
		chapterCount := chapterEnd - chapterStart + 1
		if chapterCount <= 0 {
			chapterCount = 1
		}
		payload["currentVolumeId"] = pickCompatInt64(firstNonNil(targetVolume, "id"), 0)
		payload["currentVolumeNumber"] = currentVolumeNumber
		payload["currentVolumeChapterStart"] = chapterStart
		payload["currentVolumeChapterEnd"] = chapterEnd
		payload["currentVolumeChapterCount"] = chapterCount
		payload["existingVolumeWritingContext"] = h.nextVolumeContinuationContext(novelID, targetVolume)
		// Imported prose may belong to an earlier planned volume. Add the real
		// import boundary explicitly so the new volume starts at the last
		// imported scene instead of an empty target-volume snapshot.
		if imported := h.importedContinuationContext(novelID, chapterStart); strings.TrimSpace(imported) != "" {
			base := strings.TrimSpace(asString(payload["existingVolumeWritingContext"]))
			if strings.Contains(base, "未检测到已写正文或抽取状态") {
				base = ""
			}
			payload["existingVolumeWritingContext"] = strings.TrimSpace(base + "\n\n" + imported)
		}
		if profiles := NewVolumeHandler(h.services).volumeProfilesContext(pickCompatInt64(firstNonNil(targetVolume, "id"), 0)); strings.TrimSpace(profiles) != "" {
			payload["currentVolumeProfiles"] = profiles
		}
		if isRefineRegeneration(payload) {
			previousBlueprint = strings.TrimSpace(asString(targetVolume["content_outline"]))
			if previousBlueprint == "" {
				writeSSERaw(c, "error", fmt.Sprintf("没有可供调整的第%d卷蓝图", currentVolumeNumber))
				c.Writer.Flush()
				return
			}
		}
	} else if currentVolumeNumber != 1 {
		writeSSERaw(c, "error", fmt.Sprintf("未找到所选第%d卷蓝图", currentVolumeNumber))
		c.Writer.Flush()
		return
	}

	fullOutline := fullOutlineContext(h.services.DB, novelID)
	if fullOutline == "" {
		writeSSERaw(c, "error", "请先生成并确认全书大纲")
		c.Writer.Flush()
		return
	}
	_ = h.services.DB.Table("novels").Where("id = ?", novelID).Updates(map[string]any{"creation_stage": "OUTLINE_READY", "updated_at": time.Now()}).Error

	characterArchives := firstVolumeCharacterArchiveContext(h.services, novelID)
	if targetProfiles := strings.TrimSpace(asString(payload["currentVolumeProfiles"])); targetProfiles != "" {
		characterArchives = targetProfiles
	}
	highlights := storyHighlightsContext(h.services.DB, novelID)
	if isRefineRegeneration(payload) && strings.TrimSpace(firstPayloadText(payload, "userRequirement", "requirement", "instructions")) == "" {
		writeSSERaw(c, "error", "基于当前蓝图调整时必须填写调整要求")
		c.Writer.Flush()
		return
	}
	messages := h.buildCurrentVolumePreviewMessages(novel, fullOutline, highlights, characterArchives, previousBlueprint, payload)
	_, err = h.services.AI.StreamMessagesWithValidation(c.Request.Context(), middleware.CurrentUserID(c), messages, requestedModelDeep(payload), aiRequestConfig(payload), generationMaxTokens(payload), optionalFloat(payload["temperature"]), "current_volume_blueprint_preview", func(chunk string) error {
		writeSSERaw(c, "chunk", chunk)
		c.Writer.Flush()
		return nil
	}, func(raw string) error {
		_, err := parseMarkdownVolumeBlueprint(raw, currentVolumeNumber)
		return err
	})
	if err != nil {
		writeSSERaw(c, "error", err.Error())
		c.Writer.Flush()
		return
	}
	writeSSERaw(c, "done", "completed")
	c.Writer.Flush()
}

func (h *CompatHandler) currentBlueprintVolume(novelID int64, payload map[string]any) (map[string]any, error) {
	requestedID := pickCompatInt64(firstNonNil(payload, "currentVolumeId", "current_volume_id"), 0)
	requestedNumber := pickCompatInt(firstNonNil(payload, "currentVolumeNumber", "current_volume_number"), 1)
	if requestedNumber <= 0 {
		requestedNumber = 1
	}
	volume := map[string]any{}
	query := `
		SELECT id, novel_id, COALESCE(volume_number, 0) AS volume_number,
		       COALESCE(title, '') AS title, COALESCE(theme, '') AS theme,
		       COALESCE(description, '') AS description, COALESCE(content_outline, '') AS content_outline,
		       COALESCE(chapter_start, 0) AS chapter_start, COALESCE(chapter_end, 0) AS chapter_end
		FROM novel_volumes WHERE novel_id = ?`
	var args []any
	if requestedID > 0 {
		query += ` AND id = ? LIMIT 1`
		args = []any{novelID, requestedID}
	} else {
		query += ` AND volume_number = ? ORDER BY id ASC LIMIT 1`
		args = []any{novelID, requestedNumber}
	}
	if err := h.services.DB.Raw(query, args...).Scan(&volume).Error; err != nil {
		return nil, fmt.Errorf("读取所选卷蓝图失败: %w", err)
	}
	if len(volume) == 0 {
		if requestedID <= 0 && requestedNumber == 1 {
			return nil, nil
		}
		return nil, fmt.Errorf("未找到所选第%d卷蓝图", requestedNumber)
	}
	return volume, nil
}

func (h *CompatHandler) buildCurrentVolumePreviewMessages(novel map[string]any, fullOutline, highlights, characterArchives, previousBlueprint string, payload map[string]any) []service.AIMessage {
	totalChapters := pickCompatInt(novel["target_total_chapters"], 100)
	chapterCount := currentVolumeChapterCount(novel, map[string]any{}, payload, totalChapters)
	if chapterCount <= 0 {
		chapterCount = 20
	}
	currentVolumeNumber := pickCompatInt(firstNonNil(payload, "currentVolumeNumber", "current_volume_number"), 1)
	if currentVolumeNumber <= 0 {
		currentVolumeNumber = 1
	}
	chapterStart := pickCompatInt(firstNonNil(payload, "currentVolumeChapterStart", "current_volume_chapter_start"), 1)
	if chapterStart <= 0 {
		chapterStart = 1
	}
	chapterEnd := pickCompatInt(firstNonNil(payload, "currentVolumeChapterEnd", "current_volume_chapter_end"), chapterStart+chapterCount-1)
	if chapterEnd < chapterStart {
		chapterEnd = chapterStart + chapterCount - 1
	}
	volumeLabel := fmt.Sprintf("第%d卷", currentVolumeNumber)
	systemPrompt := ""
	if template := h.outlineTemplateContent(pickCompatInt64(payload["promptTemplateId"], 0)); strings.TrimSpace(template) != "" {
		systemPrompt = template
	} else if template := managedPromptContent(h.services, "volume.current_blueprint.v2"); strings.TrimSpace(template) != "" {
		systemPrompt = template
	}
	if systemPrompt == "" {
		systemPrompt = fmt.Sprintf(`你是资深长篇网文卷纲策划。基于已确认的全书大纲，只规划%s；不要规划后续卷，也不要提前写死后续剧情。

直接输出可阅读的 Markdown 卷蓝图，禁止输出 JSON、代码块或解释文字。必须使用以下结构：
# %s：卷名
## 本卷主题
## 本卷定位
## 起点状态
## 终点状态
## 核心矛盾
## 本卷大致故事
这里必须写 1500-3000 字，按故事先后讲清本卷发生什么、人物如何推进、冲突如何升级和阶段性收束。
## 本卷单元剧情
### 单元1：名称（第1-X章）
阶段目标：
大致剧情：
主要冲突：
关键事件：
结尾钩子：
不要提前揭露：

设计 3-6 个单元，覆盖%s全部章节。单元是卷内剧情段落，供后续章纲参考，不是独立故事。
## 人物阶段变化
## 伏笔计划
## 章纲生成规则

## 当前卷不要写`, volumeLabel, volumeLabel, volumeLabel)
	}
	// Legacy prompt records may still contain template variables. The request
	// deliberately keeps instructions and story data in separate messages.
	systemPrompt = strings.TrimSpace(regexpTemplateVariable.ReplaceAllString(systemPrompt, ""))

	context := fmt.Sprintf(`【本次任务】
生成%s蓝图。

小说标题：《%s》
小说简介：%s
%s章节范围：第%d-%d章

【全书大纲】
%s

【看点预测】
%s

【%s角色档案】
%s

【目标卷约束】
本次只规划%s，不要改写其他卷，不要提前揭露其他卷的完整剧情。

【用户本次要求】
%s
	`, volumeLabel, asString(novel["title"]), asString(novel["description"]), volumeLabel, chapterStart, chapterEnd, fullOutline, firstNonBlankString(highlights, "暂无"), volumeLabel, firstNonBlankString(characterArchives, "暂无"), volumeLabel, firstPayloadText(payload, "userRequirement", "requirement", "instructions"))
	if writingContext := strings.TrimSpace(firstPayloadText(payload, "existingVolumeWritingContext", "existing_volume_writing_context")); writingContext != "" {
		context += "\n\n【" + volumeLabel + "已写正文与既成事实】\n" + writingContext + "\n\n以上内容不可推翻。已有正文部分只整理回顾，不重新设计剧情；只对本卷尚未写出的章节安排后续。若本卷正文已全部导入，只输出忠于原文的回顾蓝图，不新增情节。"
	}
	if imported := (&CompatHandler{services: h.services}).importedContinuationContext(pickCompatInt64(novel["id"], 0), chapterStart); strings.TrimSpace(imported) != "" && !strings.Contains(context, "【导入正文结尾最近章节") {
		context += "\n\n【导入结尾既成事实（优先级最高）】\n" + imported + "\n\n当前卷蓝图必须从导入边界后的下一章开始；导入正文和账本与未来规划冲突时，以导入正文和账本为准。"
	}
	if strings.TrimSpace(previousBlueprint) != "" {
		context += "\n\n【当前" + volumeLabel + "蓝图】\n" + previousBlueprint + "\n\n本次为基于当前蓝图调整：保留未被要求修改的核心内容，只按本次要求输出完整的新" + volumeLabel + "蓝图。"
	}
	if hint := volumeEndingHint(novel, nil, currentVolumeNumber, chapterEnd); hint != "" {
		context += "\n\n" + hint
	}
	if plan := novelPlanPromptContext(novel); plan != "" {
		context += "\n\n" + plan
	}
	return []service.AIMessage{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: context},
	}
}

func (h *CompatHandler) initialVolumeAvailableForRegeneration(novelID int64) (map[string]any, error) {
	volumes := make([]map[string]any, 0, 2)
	if err := h.services.DB.Raw(`
		SELECT id, novel_id, COALESCE(volume_number, 0) AS volume_number,
		       COALESCE(chapter_start, 0) AS chapter_start, COALESCE(chapter_end, 0) AS chapter_end
		FROM novel_volumes WHERE novel_id = ? ORDER BY volume_number ASC, id ASC LIMIT 2
	`, novelID).Scan(&volumes).Error; err != nil {
		return nil, fmt.Errorf("读取当前卷蓝图失败: %w", err)
	}
	if len(volumes) == 0 {
		return nil, nil
	}
	if len(volumes) > 1 || pickCompatInt(firstNonNil(volumes[0], "volume_number", "volumeNumber"), 0) != 1 {
		return nil, errors.New("当前小说已有多个卷蓝图，请在写作页管理后续卷")
	}

	volume := volumes[0]
	if h.initialVolumeHasWrittenContent(novelID, volume) {
		return nil, errors.New("第一卷已有正文内容，不能重生成蓝图以免覆盖已写作内容")
	}
	return volume, nil
}

// novelHasWrittenChapters reports whether the novel has any chapter with
// non-empty content, regardless of volume boundaries.
func (h *CompatHandler) novelHasWrittenChapters(novelID int64) bool {
	if h.services.Schema == nil || !h.services.Schema.TableExists("chapters") || !h.services.Schema.ColumnExists("chapters", "content") {
		return false
	}
	var count int64
	_ = h.services.DB.Raw(`SELECT COUNT(*) FROM chapters WHERE novel_id = ? AND CHAR_LENGTH(TRIM(COALESCE(content, ''))) > 0`, novelID).Scan(&count).Error
	return count > 0
}

func (h *CompatHandler) initialVolumeHasWrittenContent(novelID int64, volume map[string]any) bool {
	if h.services.Schema == nil || !h.services.Schema.TableExists("chapters") || !h.services.Schema.ColumnExists("chapters", "content") {
		return false
	}
	start := pickCompatInt(firstNonNil(volume, "chapter_start", "chapterStart"), 1)
	end := pickCompatInt(firstNonNil(volume, "chapter_end", "chapterEnd"), 0)
	where := []string{"novel_id = ?", "CHAR_LENGTH(TRIM(COALESCE(content, ''))) > 0"}
	args := []any{novelID}
	if h.services.Schema.ColumnExists("chapters", "chapter_number") {
		if start > 0 {
			where = append(where, "chapter_number >= ?")
			args = append(args, start)
		}
		if end >= start && end > 0 {
			where = append(where, "chapter_number <= ?")
			args = append(args, end)
		}
	}
	var count int64
	_ = h.services.DB.Raw(`SELECT COUNT(*) FROM chapters WHERE `+strings.Join(where, " AND "), args...).Scan(&count).Error
	return count > 0
}

func (h *CompatHandler) saveInitialConfirmedVolume(novelID, outlineID, userID int64, novel, outline map[string]any, blueprint string, existingVolume map[string]any) (map[string]any, error) {
	totalChapters := pickCompatInt(novel["target_total_chapters"], pickCompatInt(outline["target_chapter_count"], 100))
	volumeNumber := pickCompatInt(firstNonNil(existingVolume, "volume_number", "volumeNumber"), 1)
	chapterStart := pickCompatInt(firstNonNil(existingVolume, "chapter_start", "chapterStart"), 1)
	chapterEnd := pickCompatInt(firstNonNil(existingVolume, "chapter_end", "chapterEnd"), 0)
	chapterCount := chapterEnd - chapterStart + 1
	if chapterCount <= 0 {
		chapterCount = currentVolumeChapterCount(novel, outline, map[string]any{
			"currentVolumeOnly":   true,
			"currentVolumeNumber": volumeNumber,
		}, totalChapters)
	}
	if chapterCount <= 0 {
		chapterCount = 1
	}
	averageWords := 1200
	if totalWords := pickCompatInt(novel["total_word_target"], 0); totalChapters > 0 && totalWords > 0 {
		averageWords = totalWords / totalChapters
		if averageWords < 500 {
			averageWords = 500
		}
	}
	now := time.Now()
	outlineRef := any(nil)
	if outlineID > 0 {
		outlineRef = outlineID
	}
	record := map[string]any{
		"novel_id": novelID, "outline_id": outlineRef, "title": currentVolumeBlueprintTitleForNumber(blueprint, volumeNumber),
		"theme": currentVolumeBlueprintSection(blueprint, "本卷主题"), "description": currentVolumeBlueprintSection(blueprint, "本卷大致故事"),
		"content_outline": blueprint, "volume_number": volumeNumber, "chapter_start": chapterStart, "chapter_end": chapterStart + chapterCount - 1,
		"estimated_word_count": chapterCount * averageWords, "actual_word_count": 0,
		"key_events": "", "character_development": currentVolumeBlueprintSection(blueprint, "人物阶段变化"), "plot_threads": "",
		"status": "PLANNED", "is_ai_generated": true, "last_modified_by_ai": now.Format("2006-01-02 15:04:05"),
		"created_by": userID, "created_at": now, "updated_at": now,
	}
	if err := h.services.DB.Transaction(func(tx *gorm.DB) error {
		if err := service.LockStoryNovel(tx, novelID); err != nil {
			return err
		}
		id := pickCompatInt64(firstNonNil(existingVolume, "id"), 0)
		if id > 0 {
			// Written volumes may complete their blueprint. This path must not
			// reset their progress, change boundaries, or delete chapter outlines.
			var written int64
			if err := tx.Table("chapters").Where("novel_id = ? AND chapter_number >= ? AND chapter_number <= ? AND TRIM(COALESCE(content, '')) <> ''", novelID, chapterStart, chapterStart+chapterCount-1).Count(&written).Error; err != nil {
				return err
			}
			if written > 0 {
				updates := map[string]any{
					"title": record["title"], "theme": record["theme"], "description": record["description"],
					"content_outline": blueprint, "last_modified_by_ai": record["last_modified_by_ai"], "updated_at": now,
				}
				if err := tx.Table("novel_volumes").Where("id = ? AND novel_id = ?", id, novelID).Updates(updates).Error; err != nil {
					return err
				}
				var saved map[string]any
				if err := tx.Table("novel_volumes").Where("id = ? AND novel_id = ?", id, novelID).Take(&saved).Error; err != nil {
					return err
				}
				record = saved
				return nil
			}
			updates := copyMap(record)
			delete(updates, "created_at")
			delete(updates, "created_by")
			if err := tx.Table("novel_volumes").Where("id = ? AND novel_id = ?", id, novelID).Updates(updates).Error; err != nil {
				return err
			}
			if h.services.Schema.TableExists("volume_chapter_outlines") {
				if err := tx.Exec(`DELETE FROM volume_chapter_outlines WHERE volume_id = ?`, id).Error; err != nil {
					return err
				}
			}
		} else {
			if err := tx.Table("novel_volumes").Create(record).Error; err != nil {
				return err
			}
			_ = tx.Raw("SELECT LAST_INSERT_ID()").Scan(&id).Error
		}
		record["id"] = id
		if err := seedFirstVolumeProfiles(tx, novelID, id, volumeNumber); err != nil {
			return err
		}
		return tx.Table("novels").Where("id = ?", novelID).Updates(map[string]any{"creation_stage": "VOLUMES_GENERATED", "updated_at": now}).Error
	}); err != nil {
		return nil, fmt.Errorf("确认当前卷蓝图失败: %w", err)
	}
	return record, nil
}

func currentVolumeBlueprintTitle(blueprint string) string {
	return currentVolumeBlueprintTitleForNumber(blueprint, 1)
}

func currentVolumeBlueprintTitleForNumber(blueprint string, volumeNumber int) string {
	if volumeNumber <= 0 {
		volumeNumber = 1
	}
	expectedTitle := fmt.Sprintf("第%d卷", volumeNumber)
	for _, line := range strings.Split(blueprint, "\n") {
		line = strings.TrimSpace(strings.TrimLeft(line, "# "))
		if strings.HasPrefix(line, expectedTitle) || (volumeNumber == 1 && strings.HasPrefix(line, "第一卷")) {
			return line
		}
	}
	return expectedTitle
}

func currentVolumeBlueprintSection(blueprint, title string) string {
	marker := "## " + title
	start := strings.Index(blueprint, marker)
	if start < 0 {
		return ""
	}
	content := strings.TrimSpace(blueprint[start+len(marker):])
	if next := strings.Index(content, "\n## "); next >= 0 {
		content = strings.TrimSpace(content[:next])
	}
	return content
}

func (h *CompatHandler) initOutlineRecord(novelID int64, payload map[string]any, userID int64) (map[string]any, error) {
	if !h.services.Schema.TableExists("novels") {
		return nil, errors.New("小说表不存在")
	}
	novel := map[string]any{}
	_ = h.services.DB.Raw(`SELECT id FROM novels WHERE id = ? LIMIT 1`, novelID).Scan(&novel).Error
	if len(novel) == 0 {
		return nil, fmt.Errorf("小说不存在: %d", novelID)
	}
	if !h.services.Schema.TableExists("novel_outlines") {
		return map[string]any{"id": int64(0), "novel_id": novelID}, nil
	}
	now := time.Now()
	basicIdea := firstPayloadText(payload, "basicIdea", "idea", "description", "prompt")
	if utf8.RuneCountInString(strings.TrimSpace(basicIdea)) > 20000 {
		return nil, errors.New("核心构思字数不能超过20000字")
	}
	record := map[string]any{
		"basic_idea":           basicIdea,
		"target_word_count":    pickCompatInt(firstNonNil(payload, "targetWordCount", "target_word_count"), 0),
		"target_chapter_count": pickCompatInt(firstNonNil(payload, "targetChapterCount", "target_chapter_count"), 0),
		"status":               "DRAFT",
		"plot_structure":       "",
		"core_theme":           nil,
		"main_characters":      nil,
		"world_setting":        nil,
		"key_elements":         nil,
		"conflict_types":       nil,
		"updated_at":           now,
	}
	if h.services.Schema.ColumnExists("novel_outlines", "core_settings") {
		record["core_settings"] = nil
	}
	outline := map[string]any{}
	_ = h.services.DB.Raw(`SELECT id FROM novel_outlines WHERE novel_id = ? ORDER BY id DESC LIMIT 1`, novelID).Scan(&outline).Error
	if len(outline) > 0 {
		if err := h.services.DB.Table("novel_outlines").Where("id = ?", outline["id"]).Updates(record).Error; err != nil {
			return nil, err
		}
	} else {
		record["novel_id"] = novelID
		record["title"] = "小说大纲"
		record["is_ai_generated"] = true
		record["created_at"] = now
		if h.services.Schema.ColumnExists("novel_outlines", "created_by") {
			record["created_by"] = userID
		}
		if err := h.services.DB.Table("novel_outlines").Create(record).Error; err != nil {
			return nil, err
		}
	}
	updated := map[string]any{}
	_ = h.services.DB.Raw(`
		SELECT id, novel_id, COALESCE(basic_idea, '') AS basic_idea,
		       COALESCE(target_word_count, 0) AS target_word_count,
		       COALESCE(target_chapter_count, 0) AS target_chapter_count,
		       COALESCE(plot_structure, '') AS plot_structure, COALESCE(status, 'DRAFT') AS status,
		       created_at, updated_at
		FROM novel_outlines WHERE novel_id = ? ORDER BY id DESC LIMIT 1
	`, novelID).Scan(&updated).Error
	if len(updated) == 0 {
		return nil, errors.New("初始化大纲记录失败")
	}
	return updated, nil
}

func (h *CompatHandler) persistOutlineStreamSnapshot(novelID, outlineID int64, content string) {
	if outlineID > 0 && h.services.Schema.TableExists("novel_outlines") {
		_ = h.services.DB.Table("novel_outlines").Where("id = ?", outlineID).Updates(map[string]any{"plot_structure": content, "updated_at": time.Now()}).Error
		return
	}
	// Very old databases may not have the outline row yet. Keep a safe fallback
	// so generation still works during rolling deployments.
	if novelID > 0 && !h.services.Schema.TableExists("novel_outlines") {
		_ = h.services.DB.Table("novels").Where("id = ?", novelID).Updates(map[string]any{"outline": content, "updated_at": time.Now()}).Error
	}
}

// outlineRestoreSnapshot captures the outline content that a streaming
// regeneration is about to clear, so a failed or cancelled stream can restore it.
type outlineRestoreSnapshot struct {
	outlineID     int64
	novelOutline  string
	plotStructure string
	hasOutlineRow bool
}

func (h *CompatHandler) snapshotOutlineForRestore(novelID int64) outlineRestoreSnapshot {
	snapshot := outlineRestoreSnapshot{}
	if novelID <= 0 {
		return snapshot
	}
	if h.services.Schema.TableExists("novel_outlines") {
		row := map[string]any{}
		_ = h.services.DB.Raw(`SELECT id, COALESCE(plot_structure, '') AS plot_structure FROM novel_outlines WHERE novel_id = ? ORDER BY id DESC LIMIT 1`, novelID).Scan(&row).Error
		if len(row) > 0 {
			snapshot.hasOutlineRow = true
			snapshot.outlineID = pickCompatInt64(row["id"], 0)
			snapshot.plotStructure = asString(row["plot_structure"])
		}
	}
	novel := map[string]any{}
	_ = h.services.DB.Raw(`SELECT COALESCE(outline, '') AS outline FROM novels WHERE id = ? LIMIT 1`, novelID).Scan(&novel).Error
	if len(novel) > 0 {
		snapshot.novelOutline = asString(novel["outline"])
	}
	return snapshot
}

func (h *CompatHandler) restoreOutlineSnapshot(novelID int64, snapshot outlineRestoreSnapshot) {
	if novelID <= 0 {
		return
	}
	if snapshot.hasOutlineRow && snapshot.outlineID > 0 && h.services.Schema.TableExists("novel_outlines") {
		_ = h.services.DB.Table("novel_outlines").Where("id = ?", snapshot.outlineID).Updates(map[string]any{"plot_structure": snapshot.plotStructure, "updated_at": time.Now()}).Error
	} else if novelID > 0 {
		_ = h.services.DB.Table("novels").Where("id = ?", novelID).Updates(map[string]any{"outline": snapshot.novelOutline, "updated_at": time.Now()}).Error
	}
}

func (h *CompatHandler) persistOutlineByNovelID(novelID int64, content string) {
	if strings.TrimSpace(content) == "" {
		return
	}
	if h.services.Schema.TableExists("novel_outlines") {
		var outlineID int64
		if err := h.services.DB.Raw("SELECT id FROM novel_outlines WHERE novel_id = ? ORDER BY CASE WHEN status = 'CONFIRMED' THEN 0 ELSE 1 END, updated_at DESC, id DESC LIMIT 1", novelID).Scan(&outlineID).Error; err == nil && outlineID > 0 {
			_ = h.services.DB.Table("novel_outlines").Where("id = ?", outlineID).Updates(map[string]any{"plot_structure": content, "updated_at": time.Now()}).Error
			return
		}
	}
	// Compatibility fallback for a rolling deployment or an incomplete legacy row.
	_ = h.services.DB.Table("novels").Where("id = ?", novelID).Updates(map[string]any{"outline": content, "updated_at": time.Now()}).Error
}

func (h *CompatHandler) buildOutlineGenerationPrompt(novelID int64, payload map[string]any) string {
	novel := map[string]any{}
	_ = h.services.DB.Raw(`
		SELECT id, COALESCE(title, '') AS title, COALESCE(description, '') AS description,
		       COALESCE(target_total_chapters, 0) AS target_total_chapters,
		       COALESCE(total_word_target, 0) AS total_word_target,
		       COALESCE(planned_volume_count, 0) AS planned_volume_count,
		       COALESCE(words_per_chapter, 0) AS words_per_chapter
		FROM novels WHERE id = ? LIMIT 1
	`, novelID).Scan(&novel).Error
	basicIdea := firstPayloadText(payload, "basicIdea", "idea", "prompt", "description")
	regenerationRequirement := firstPayloadText(payload, "regenerationRequirement", "regeneration_requirement", "userRequirement", "requirement")
	previousOutline := firstPayloadText(payload, "_previousOutlineContext")
	if strings.TrimSpace(basicIdea) == "" {
		basicIdea = asString(novel["description"])
	}
	targetChapters := pickCompatInt(firstNonNil(payload, "targetChapterCount", "target_chapter_count"), pickCompatInt(firstNonNil(novel, "target_total_chapters", "targetTotalChapters"), 0))
	targetWords := pickCompatInt(firstNonNil(payload, "targetWordCount", "target_word_count"), pickCompatInt(firstNonNil(novel, "total_word_target", "totalWordTarget"), 0))
	novel["target_total_chapters"] = targetChapters
	novel["total_word_target"] = targetWords
	planContext := novelPlanPromptContext(novel)
	withPlan := func(prompt string) string {
		if planContext != "" {
			prompt += "\n\n" + planContext
		}
		return appendVersionRefinement(prompt, "全书大纲", previousOutline, regenerationRequirement)
	}
	outlineWordLimit := pickCompatInt(payload["outlineWordLimit"], 2000)
	variables := map[string]any{
		"novel_title":              asString(novel["title"]),
		"title":                    asString(novel["title"]),
		"description":              asString(novel["description"]),
		"novel_description":        asString(novel["description"]),
		"basic_idea":               basicIdea,
		"basicIdea":                basicIdea,
		"idea":                     basicIdea,
		"user_idea":                basicIdea,
		"target_chapters":          targetChapters,
		"targetChapterCount":       targetChapters,
		"target_words":             targetWords,
		"targetWordCount":          targetWords,
		"outline_word_limit":       outlineWordLimit,
		"outlineWordLimit":         outlineWordLimit,
		"regeneration_requirement": regenerationRequirement,
		"user_requirement":         regenerationRequirement,
		"current_outline":          previousOutline,
		"previous_outline":         previousOutline,
		"regeneration_mode":        firstPayloadText(payload, "regenerationMode", "regeneration_mode"),
	}
	template := h.outlineTemplateContent(pickCompatInt64(payload["templateId"], 0))
	if strings.TrimSpace(template) != "" {
		return withPlan(renderPromptTemplate(template, variables, asString(novel["title"]), targetChapters, targetWords, basicIdea, outlineWordLimit))
	}
	if managed := managedPromptContent(h.services, "novel.outline.advanced"); managed != "" {
		return withPlan(renderPromptTemplate(managed, variables, asString(novel["title"]), targetChapters, targetWords, basicIdea, outlineWordLimit))
	}
	prompt := fmt.Sprintf(`你是一位资深网文主编兼大纲架构师,擅长从用户构思中提炼核心创意与写作指南,产出可拆分卷的全书大纲与世界观蓝图。【重要说明】本大纲将同时用于两个下游任务:- 拆分卷:需要清晰的剧情阶段划分(三幕式、卷级目标)- 提炼核心设定:需要明确"核心创意、写作基调、叙事风格、主角核心特质、写作禁忌"等稳定信息。因此:请在第1部分详尽给出写作指南;剧情部分只提供阶段走向,不写具体章节细节。

**第一步:风格分析与定位**
1. **深度解读构思**:请仔细阅读下面的用户构思,识别其核心风格(例如:热血爽文、悬疑惊悚、甜宠恋爱、残酷黑暗等)、叙事节奏(快节奏/慢热)、以及潜在的目标读者(男频/女频,青少年/成人)。
2. **抓住核心魅力**:找出构思中最吸引人的"钩子",是独特的金手指设定?是新颖的世界观?还是极致的情感冲突?以此为中心进行放大。

**输入信息**
- 小说标题:%s
- 预计体量:约%d章,%d字
- **用户核心构思**:%s
- **本次补充要求**:%s

**第二步:大纲创作核心原则**
1. **风格至上**:生成的大纲必须与用户构思的风格和基调完全一致。如果构思是轻松幽默的,大纲就不能严肃沉重。反之亦然。
2. **拥抱设定,拒绝说教**:对于"金手指"或不寻常的设定,你的任务是让它变得更酷、更有趣,而不是去质疑其合理性或起源。直接展示其强大和独特,激发读者爽点。
3. **严守题材边界,拒绝画蛇添足**:严格在用户构思的题材内进行扩展。严禁擅自引入与核心题材无关的宏大概念,如"高维文明"、"宇宙实验"、"AI觉醒"等,除非用户构思中明确提出。
4. **读者为王**:时刻思考"读者想看什么?"。围绕核心魅力点,设计升级打怪、情感纠葛、解开谜题等情节,持续提供读者期待的内容。
5. **动态与留白**:大纲是蓝图而非剧本。只设定关键转折点、核心冲突和人物成长弧光,为具体情节保留创作自由度。
6. **逻辑自洽**:确保大纲中的所有设定、人物行为、剧情发展都符合内在逻辑。人物的能力与限制要前后一致,重大事件的因果关系要合理,角色的动机与行为要匹配。

**第三步:输出结构**
请用流畅的中文分段叙述,总字数控制在4000字以内,保持精炼和高信息密度。
1. **核心创意与写作指南**
- 一句话核心创意
- 核心看点(3-5个)
- 写作基调
- 叙事风格
- 写作禁忌
- 创作前提假设
2. **世界观核心设定**
- 力量体系
- 关键势力与地图
- 支撑故事的核心法则或背景
3. **主角人物设定**
- 主角名称
- 初始状态与核心驱动力
- 金手指/核心能力
- 核心特质
- 行事风格
- 成长方向
4. **重要配角设定**
- 列出2-4位关键配角:人设、性格、与主角关系定位
- 初始目标与立场
5. **全书故事线(三幕式)**
- **初期(1-3卷)**:开局与崛起。主角如何获得金手指/卷入事件,快速建立优势,解决第一个大危机,确立短期目标。
- **中期(4-6卷)**:发展与挑战。主角进入更大舞台,遭遇更强敌人,揭露世界观的冰山一角,达成中期目标,但引出更大危机/谜团。
- **后期(7-N卷)**:高潮与结局。面对终极BOSS或解决核心矛盾,达成人生目标或揭开最终真相,故事圆满收尾。

**交付要求**
- 第1部分"核心创意与写作指南"必须详细,这是后续AI写作的核心参考。
- **绝对禁止**:输出任何反思、说教、建议或对用户构思的批评。你的任务是执行和优化,不是评审。
- **严格遵守**:只输出上述结构要求的大纲正文,不要有任何额外的文字,包括"好的,这是您的大纲"这类话语。
- **保持简洁**:不要使用复杂的表格或JSON,就用清晰的小标题和段落文字。`, asString(novel["title"]), targetChapters, targetWords, basicIdea, regenerationRequirement)
	return withPlan(prompt)
}

func isRefineRegeneration(payload map[string]any) bool {
	mode := strings.ToLower(strings.TrimSpace(firstPayloadText(payload, "regenerationMode", "regeneration_mode")))
	return mode == "refine" || mode == "revise" || mode == "based_on_current"
}

func appendVersionRefinement(prompt, label, previousVersion, requirement string) string {
	prompt = strings.TrimSpace(prompt)
	previousVersion = strings.TrimSpace(previousVersion)
	if previousVersion == "" {
		return prompt
	}
	return prompt + fmt.Sprintf(`

【基于当前版本调整模式】
下面是当前%s。它是本次修改的基准，不是普通参考素材。
必须保留用户没有要求修改的核心内容，只修改用户明确提出的部分；同时修复由修改引起的前后矛盾，最终输出完整的新版本，不能只输出修改说明或差异。

【当前%s】
%s

【本次调整要求】
%s`, label, label, previousVersion, strings.TrimSpace(requirement))
}

func (h *CompatHandler) buildOutlineOptimizationPrompt(novelID int64, payload map[string]any) string {
	novel := map[string]any{}
	_ = h.services.DB.Raw(`SELECT * FROM novels WHERE id = ? LIMIT 1`, novelID).Scan(&novel).Error
	return fmt.Sprintf(`你是一位资深网文编辑，现在需要根据用户的建议优化小说大纲。

小说信息：
- 标题：%s
%s
当前大纲：
%s

优化建议：
%s

优化要求：
1. 在保持原有大纲核心框架的基础上，根据用户建议进行改进
2. 确保优化后的大纲逻辑连贯、情节合理
3. 保持大纲的结构清晰，层次分明
4. 直接输出优化后的完整大纲，不要添加解释。`,
		asString(novel["title"]), optionalDescriptionBlock(novel), firstPayloadText(payload, "currentOutline", "outline"), firstPayloadText(payload, "suggestion", "requirement", "instructions"))
}

// buildVolumeOutlineOptimizationMessages deliberately reuses the same managed
// system prompt as current-volume blueprint generation.  Optimization-specific
// instructions and all runtime context live in a separate user message so
// managed templates never need runtime placeholders to be expanded here.
func (h *CompatHandler) buildVolumeOutlineOptimizationMessages(volumeID int64, payload map[string]any) []service.AIMessage {
	volume := map[string]any{}
	if h.services != nil && h.services.DB != nil {
		_ = h.services.DB.Raw(`SELECT * FROM novel_volumes WHERE id = ? LIMIT 1`, volumeID).Scan(&volume).Error
	}
	novel := map[string]any{}
	novelID := pickCompatInt64(volume["novel_id"], 0)
	if novelID > 0 && h.services != nil && h.services.DB != nil {
		_ = h.services.DB.Raw(`SELECT * FROM novels WHERE id = ? LIMIT 1`, novelID).Scan(&novel).Error
	}

	systemPrompt := ""
	if templateID := pickCompatInt64(firstNonBlankString(asString(payload["promptTemplateId"]), asString(payload["prompt_template_id"])), 0); templateID > 0 {
		systemPrompt = h.outlineTemplateContent(templateID)
	}
	if strings.TrimSpace(systemPrompt) == "" {
		systemPrompt = managedPromptContent(h.services, "volume.current_blueprint.v2")
	}
	if strings.TrimSpace(systemPrompt) == "" {
		// Reuse the generation fallback as well when the managed prompt table is
		// unavailable, so optimization never drifts to a different hardcoded
		// instruction set.
		fallback := h.buildCurrentVolumePreviewMessages(novel, "", "", "", "", payload)
		if len(fallback) > 0 {
			systemPrompt = fallback[0].Content
		}
	}
	systemPrompt = strings.TrimSpace(regexpTemplateVariable.ReplaceAllString(systemPrompt, ""))

	info := payloadMap(payload["volumeInfo"])
	volumeNumber := firstNonBlankString(asString(info["volumeNumber"]), asString(volume["volume_number"]))
	chapterStart := firstNonBlankString(asString(info["chapterStart"]), asString(volume["chapter_start"]))
	chapterEnd := firstNonBlankString(asString(info["chapterEnd"]), asString(volume["chapter_end"]))
	description := firstNonBlankString(asString(info["description"]), asString(volume["description"]))
	currentOutline := firstPayloadText(payload, "currentOutline", "outline")
	suggestion := firstPayloadText(payload, "suggestion", "requirement", "instructions")
	fullOutline := ""
	if novelID > 0 && h.services != nil && h.services.DB != nil {
		outline := map[string]any{}
		_ = h.services.DB.Raw(`SELECT * FROM novel_outlines WHERE novel_id = ? ORDER BY id DESC LIMIT 1`, novelID).Scan(&outline).Error
		fullOutline = firstNonBlankString(asString(outline["plot_structure"]), asString(outline["basic_idea"]), asString(novel["outline"]))
	}
	context := fmt.Sprintf(`【本次任务】
这是对已有卷蓝图的优化，不是从零生成。请严格沿用上方卷蓝图生成提示词的输出格式与质量要求，基于用户的优化要求修改当前卷蓝图，并直接输出优化后的完整卷蓝图，不要输出说明、差异或评价。

【小说信息】
标题：%s
类型：%s
简介：%s

【卷信息】
卷序号：第%s卷
章节范围：第%s-%s章
卷简介：%s

【全书大纲】
%s

【当前卷蓝图】
%s

【本次优化要求】
%s`, asString(novel["title"]), asString(novel["genre"]), asString(novel["description"]), volumeNumber, chapterStart, chapterEnd, description, firstNonBlankString(fullOutline, "暂无"), currentOutline, suggestion)
	return []service.AIMessage{{Role: "system", Content: systemPrompt}, {Role: "user", Content: context}}
}

func (h *CompatHandler) outlineTemplateContent(templateID int64) string {
	return templateContentByID(h.services, templateID)
}

func managedPromptContent(services *service.Services, promptKey string) string {
	if services == nil || services.DB == nil || services.Schema == nil {
		return ""
	}
	promptKey = strings.TrimSpace(promptKey)
	if promptKey == "" || !services.Schema.TableExists("prompt_templates") || !services.Schema.ColumnExists("prompt_templates", "prompt_key") {
		return ""
	}
	contentColumn := "content"
	if !services.Schema.ColumnExists("prompt_templates", "content") {
		if services.Schema.ColumnExists("prompt_templates", "template_content") {
			contentColumn = "template_content"
		} else {
			return ""
		}
	}
	where := []string{"prompt_key = ?"}
	args := []any{promptKey}
	if services.Schema.ColumnExists("prompt_templates", "type") {
		where = append(where, "LOWER(COALESCE(type, '')) = 'official'")
	}
	if services.Schema.ColumnExists("prompt_templates", "is_active") {
		where = append(where, "COALESCE(is_active, 1) = 1")
	}
	order := "id ASC"
	if services.Schema.ColumnExists("prompt_templates", "is_default") && services.Schema.ColumnExists("prompt_templates", "sort_order") {
		order = "COALESCE(is_default, 0) DESC, COALESCE(sort_order, 0) ASC, id ASC"
	} else if services.Schema.ColumnExists("prompt_templates", "sort_order") {
		order = "COALESCE(sort_order, 0) ASC, id ASC"
	}
	var content string
	_ = services.DB.Raw(`
		SELECT COALESCE(`+contentColumn+`, '')
		FROM prompt_templates
		WHERE `+strings.Join(where, " AND ")+`
		ORDER BY `+order+`
		LIMIT 1
	`, args...).Scan(&content).Error
	return strings.TrimSpace(content)
}

func (h *CompatHandler) renderAgenticPrompt(promptKey, fallback string, variables map[string]any) string {
	template := managedPromptContent(h.services, promptKey)
	if strings.TrimSpace(template) == "" {
		template = fallback
	}
	return renderPromptTemplate(template, variables)
}

func templateContentByID(services *service.Services, templateID int64) string {
	if services == nil || services.DB == nil || services.Schema == nil || templateID <= 0 || !services.Schema.TableExists("prompt_templates") {
		return ""
	}
	contentColumn := "content"
	if !services.Schema.ColumnExists("prompt_templates", "content") {
		if services.Schema.ColumnExists("prompt_templates", "template_content") {
			contentColumn = "template_content"
		} else {
			return ""
		}
	}
	where := []string{"id = ?"}
	args := []any{templateID}
	if services.Schema.ColumnExists("prompt_templates", "is_active") {
		where = append(where, "COALESCE(is_active, 1) = 1")
	}
	var content string
	_ = services.DB.Raw(`
		SELECT COALESCE(`+contentColumn+`, '')
		FROM prompt_templates
		WHERE `+strings.Join(where, " AND ")+`
		LIMIT 1
	`, args...).Scan(&content).Error
	return strings.TrimSpace(content)
}

func (h *CompatHandler) extractCoreSettingsForOutline(ctx context.Context, userID, outlineID int64, modelID string) {
	if outlineID <= 0 || !h.services.Schema.TableExists("novel_outlines") || !h.services.Schema.ColumnExists("novel_outlines", "core_settings") {
		return
	}
	outline := map[string]any{}
	_ = h.services.DB.Raw(`
		SELECT id, novel_id, COALESCE(basic_idea, '') AS basic_idea,
		       COALESCE(plot_structure, '') AS plot_structure
		FROM novel_outlines WHERE id = ? LIMIT 1
	`, outlineID).Scan(&outline).Error
	source := strings.TrimSpace("【完整大纲】\n" + asString(outline["plot_structure"]) + "\n\n【原始设定】\n" + asString(outline["basic_idea"]))
	if len(outline) == 0 || strings.TrimSpace(source) == "" {
		return
	}
	novel := map[string]any{}
	_ = h.services.DB.Raw(`SELECT title FROM novels WHERE id = ? LIMIT 1`, outline["novel_id"]).Scan(&novel).Error
	prompt := "角色：资深网文编辑与设定统筹\n\n任务目标：从完整大纲中提炼仅包含核心世界观、关键设定与风格锚点的蓝图。只描述“是什么”，不描述“发生了什么”。严禁上帝视角、禁止剧情化表达。缺项不自填。\n\n作品名：" + asString(novel["title"]) + "\n\n完整大纲与原始设定：\n" + source + "\n\n输出结构：1.作品定位 2.世界观规则 3.力量体系 4.阵营与组织 5.关键名词表 6.主角起点设定 7.核心冲突类型 8.写作边界与风格提示 9.一致性锚点 10.有意留白。纯文本输出，不使用Markdown，不写额外解释。"
	result, err := h.services.AI.Call(ctx, userID, prompt, h.baseModelIDForExtraction(modelID), nil, nil, "core_settings_extraction")
	if err != nil || strings.TrimSpace(result.Content) == "" {
		return
	}
	_ = h.services.DB.Table("novel_outlines").Where("id = ?", outlineID).Updates(map[string]any{"core_settings": result.Content, "updated_at": time.Now()}).Error
}

func (h *CompatHandler) estimateConfirmedOutlineVolumeCount(novelID int64, outline map[string]any) int {
	novel := map[string]any{}
	_ = h.services.DB.Raw(`
		SELECT COALESCE(planned_volume_count, 0) AS planned_volume_count,
		       COALESCE(target_total_chapters, 0) AS target_total_chapters
		FROM novels WHERE id = ? LIMIT 1
	`, novelID).Scan(&novel).Error
	if count := pickCompatInt(novel["planned_volume_count"], 0); count > 0 {
		if target := pickCompatInt(novel["target_total_chapters"], 0); target > 0 && count > target {
			return target
		}
		return count
	}
	if chapters := pickCompatInt(outline["target_chapter_count"], 0); chapters > 0 {
		switch {
		case chapters >= 200:
			return 8
		case chapters >= 150:
			return 6
		case chapters >= 100:
			return 5
		case chapters >= 50:
			return 3
		default:
			return 2
		}
	}
	outlineLength := len([]rune(asString(outline["plot_structure"])))
	switch {
	case outlineLength > 10000:
		return 8
	case outlineLength > 5000:
		return 6
	case outlineLength > 2000:
		return 5
	default:
		return 3
	}
}

func (h *CompatHandler) useCurrentVolumeBlueprintMode(payload map[string]any, outline map[string]any) bool {
	mode := strings.ToLower(strings.TrimSpace(firstPayloadText(payload, "generationMode", "mode")))
	if mode == "multi_volume" || mode == "all_volumes" || mode == "legacy" || mode == "next_volume" {
		return false
	}
	if boolFromAny(outline["imported_novel"]) || boolFromAny(payload["importedNovel"]) {
		return false
	}
	if _, ok := payload["currentVolumeOnly"]; ok {
		return boolFromAny(payload["currentVolumeOnly"])
	}
	return true
}

func currentVolumeChapterCount(novel, _ map[string]any, payload map[string]any, totalChapters int) int {
	if count := pickCompatInt(firstNonNil(payload, "currentVolumeChapterCount", "current_volume_chapter_count"), 0); count > 0 {
		if totalChapters > 0 && count > totalChapters {
			return totalChapters
		}
		return count
	}
	if totalChapters <= 0 {
		totalChapters = 100
	}
	if planned := pickCompatInt(firstNonNil(novel, "planned_volume_count", "plannedVolumeCount"), 0); planned > 0 {
		// planned_volume_count is the user's volume-level plan. Keep the
		// chapter span derived from it instead of silently forcing every volume
		// into a 20-60 chapter range, which changes a planned 3-volume/300-
		// chapter novel into five volumes.
		if planned > totalChapters {
			planned = totalChapters
		}
		number := pickCompatInt(firstNonNil(payload, "currentVolumeNumber", "current_volume_number"), 1)
		if number < 1 {
			number = 1
		}
		count := totalChapters / planned
		if number <= totalChapters%planned {
			count++
		}
		if count < 1 {
			return 1
		}
		if count > totalChapters {
			return totalChapters
		}
		return count
	}
	switch {
	case totalChapters >= 200:
		return 40
	case totalChapters >= 100:
		return 30
	case totalChapters >= 50:
		return 25
	default:
		if totalChapters < 1 {
			return 20
		}
		return totalChapters
	}
}

func (h *CompatHandler) createConfirmedOutlineVolumeTask(userID, novelID int64, volumeCount int, payload map[string]any) int64 {
	if !h.services.Schema.TableExists("ai_tasks") {
		return 0
	}
	params := map[string]any{
		"novelId":       novelID,
		"volumeCount":   volumeCount,
		"operationType": "GENERATE_VOLUMES_FROM_CONFIRMED_OUTLINE",
	}
	if boolFromAny(payload["currentVolumeOnly"]) {
		params["currentVolumeOnly"] = true
		params["generationMode"] = "current_volume"
	}
	if boolFromAny(payload["appendNextVolume"]) || boolFromAny(payload["nextVolume"]) {
		params["appendNextVolume"] = true
		params["generationMode"] = "next_volume"
	}
	if value, ok := payload["volumeTemplateId"]; ok {
		params["volumeTemplateId"] = value
	}
	if replaceVolumeID := pickCompatInt64(firstNonNil(payload, "replaceVolumeId", "replace_volume_id"), 0); replaceVolumeID > 0 {
		params["replaceVolumeId"] = replaceVolumeID
		params["operationType"] = "REGENERATE_CURRENT_VOLUME_BLUEPRINT"
	}
	paramsJSON, _ := json.Marshal(params)
	taskName := "基于确认大纲生成卷规划"
	if boolFromAny(payload["appendNextVolume"]) || boolFromAny(payload["nextVolume"]) {
		taskName = "基于当前上下文生成下一卷蓝图"
	} else if pickCompatInt64(firstNonNil(payload, "replaceVolumeId", "replace_volume_id"), 0) > 0 {
		taskName = "原位重生成当前卷蓝图"
	} else if boolFromAny(payload["currentVolumeOnly"]) {
		taskName = "基于确认大纲生成当前卷蓝图"
	}
	record := map[string]any{
		"name":                 taskName,
		"type":                 "STORY_OUTLINE",
		"status":               "PENDING",
		"progress_percentage":  0,
		"estimated_completion": time.Now().Add(15 * time.Minute),
		"max_retries":          3,
		"parameters":           string(paramsJSON),
		"user_id":              userID,
		"created_by":           userID,
		"novel_id":             novelID,
		"created_at":           time.Now(),
		"updated_at":           time.Now(),
	}
	taskID, err := createWithLastInsertID(h.services, "ai_tasks", record)
	if err != nil {
		return 0
	}
	return taskID
}

func (h *CompatHandler) runConfirmedOutlineVolumeTask(ctx context.Context, taskID, userID, novelID, outlineID int64, volumeCount int, payload map[string]any, outline map[string]any) {
	currentOnly := h.useCurrentVolumeBlueprintMode(payload, outline)
	if currentOnly {
		volumeCount = 1
	}
	taskMessage := "准备基于确认大纲生成卷规划"
	doneMessage := "卷规划生成完成"
	if boolFromAny(payload["appendNextVolume"]) || boolFromAny(payload["nextVolume"]) {
		taskMessage = "准备基于当前上下文生成下一卷蓝图"
		doneMessage = "下一卷蓝图生成完成"
	} else if pickCompatInt64(firstNonNil(payload, "replaceVolumeId", "replace_volume_id"), 0) > 0 {
		taskMessage = "准备原位重生成当前卷蓝图"
		doneMessage = "当前卷蓝图原位重生成完成"
	} else if currentOnly {
		taskMessage = "准备基于确认大纲生成当前卷蓝图"
		doneMessage = "当前卷蓝图生成完成"
	}
	h.updateAITaskProgress(taskID, 10, "RUNNING", taskMessage)
	volumes, err := h.generateConfirmedOutlineVolumes(ctx, userID, novelID, outlineID, volumeCount, payload, outline)
	if err != nil {
		h.failAITask(taskID, "生成失败: "+err.Error())
		return
	}
	output, _ := json.Marshal(map[string]any{"volumes": volumes, "volumeCount": len(volumes), "novelId": novelID})
	h.updateAITaskProgress(taskID, 100, "COMPLETED", doneMessage)
	h.completeAITask(taskID, string(output))
}

func (h *CompatHandler) updateAITask(taskID int64, updates map[string]any) {
	if taskID <= 0 || !h.services.Schema.TableExists("ai_tasks") {
		return
	}
	_ = h.services.DB.Table("ai_tasks").Where("id = ?", taskID).Updates(updates).Error
}

func (h *CompatHandler) updateAITaskProgress(taskID int64, progress int, status, message string) {
	updates := map[string]any{
		"status":              strings.ToUpper(status),
		"progress_percentage": progress,
		"output":              trimAITaskText(message, 1500),
		"updated_at":          time.Now(),
	}
	if strings.EqualFold(status, "RUNNING") {
		updates["started_at"] = time.Now()
	}
	h.updateAITask(taskID, updates)
}

func (h *CompatHandler) completeAITask(taskID int64, output string) {
	h.updateAITask(taskID, map[string]any{
		"status":              "COMPLETED",
		"progress_percentage": 100,
		"output":              trimAITaskText(output, 4000),
		"completed_at":        time.Now(),
		"updated_at":          time.Now(),
	})
}

func (h *CompatHandler) failAITask(taskID int64, errorMessage string) {
	h.updateAITask(taskID, map[string]any{
		"status":       "FAILED",
		"error":        trimAITaskText(errorMessage, 1000),
		"completed_at": time.Now(),
		"updated_at":   time.Now(),
	})
}

func trimAITaskText(text string, limit int) string {
	text = strings.TrimSpace(text)
	if limit <= 0 || text == "" {
		return text
	}
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit]) + "..."
}

func (h *CompatHandler) generateConfirmedOutlineVolumes(ctx context.Context, userID, novelID, outlineID int64, volumeCount int, payload map[string]any, outline map[string]any) ([]map[string]any, error) {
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
	fullOutline := fullOutlineContext(h.services.DB, novelID)
	if fullOutline == "" {
		return nil, fmt.Errorf("请先生成并确认全书大纲")
	}
	if strings.TrimSpace(asString(outline["plot_structure"])) == "" {
		outline = copyMap(outline)
		outline["plot_structure"] = fullOutline
	}
	if boolFromAny(payload["appendNextVolume"]) || boolFromAny(payload["nextVolume"]) {
		payload["appendNextVolume"] = true
		payload["generationMode"] = "next_volume"
		return h.generateNextConfirmedOutlineVolume(ctx, userID, novelID, outlineID, novel, outline, payload)
	}
	replaceVolumeID := pickCompatInt64(firstNonNil(payload, "replaceVolumeId", "replace_volume_id"), 0)
	currentOnly := h.useCurrentVolumeBlueprintMode(payload, outline) || replaceVolumeID > 0
	if currentOnly {
		volumeCount = 1
		payload["currentVolumeOnly"] = true
		payload["generationMode"] = "current_volume"
	}
	replacementVolume := map[string]any{}
	if replaceVolumeID > 0 {
		_ = h.services.DB.Raw(`
			SELECT id, novel_id, COALESCE(volume_number, 0) AS volume_number,
			       COALESCE(chapter_start, 0) AS chapter_start, COALESCE(chapter_end, 0) AS chapter_end
			FROM novel_volumes WHERE id = ? AND novel_id = ? LIMIT 1
		`, replaceVolumeID, novelID).Scan(&replacementVolume).Error
		if len(replacementVolume) == 0 {
			return nil, fmt.Errorf("未找到要重生成的当前卷: %d", replaceVolumeID)
		}
		volumeNumber := pickCompatInt(firstNonNil(replacementVolume, "volume_number", "volumeNumber"), 1)
		chapterStart := pickCompatInt(firstNonNil(replacementVolume, "chapter_start", "chapterStart"), 1)
		chapterEnd := pickCompatInt(firstNonNil(replacementVolume, "chapter_end", "chapterEnd"), chapterStart)
		chapterCount := chapterEnd - chapterStart + 1
		if chapterCount <= 0 {
			chapterCount = 1
		}
		payload["currentVolumeNumber"] = volumeNumber
		payload["currentVolumeChapterCount"] = chapterCount
		payload["existingVolumeWritingContext"] = h.nextVolumeContinuationContext(novelID, replacementVolume)
	} else if currentOnly {
		var existingVolumeCount int64
		_ = h.services.DB.Raw(`SELECT COUNT(*) FROM novel_volumes WHERE novel_id = ?`, novelID).Scan(&existingVolumeCount).Error
		if existingVolumeCount > 0 {
			return nil, errors.New("当前小说已有卷蓝图；重生成时必须指定 replaceVolumeId，生成后续卷时请使用 next_volume 模式")
		}
	} else {
		// The multi_volume path below deletes every volume row (and its chapter
		// outlines); refuse to wipe a novel that already has written chapters.
		if h.novelHasWrittenChapters(novelID) {
			return nil, errors.New("当前小说已有已写正文章节，批量重新生成卷规划会删除已写内容；请使用 currentVolumeOnly/replaceVolumeId 或 next_volume 模式")
		}
	}
	if volumeCount <= 0 {
		volumeCount = 5
	}
	totalChapters := pickCompatInt(novel["target_total_chapters"], 0)
	if totalChapters <= 0 {
		totalChapters = pickCompatInt(outline["target_chapter_count"], 100)
	}
	if totalChapters <= 0 {
		totalChapters = 100
	}
	// Never create more planned volumes than there are chapters to distribute.
	// Without this guard integer division produces one chapter per volume and
	// the generated ranges can extend beyond the novel's target chapter count.
	if !currentOnly && totalChapters > 0 && volumeCount > totalChapters {
		volumeCount = totalChapters
	}

	prompt := h.buildConfirmedOutlineVolumePrompt(novel, outline, payload, volumeCount, pickCompatInt64(payload["volumeTemplateId"], 0))
	var plans []map[string]any
	result, err := h.services.AI.CallWithValidation(ctx, userID, prompt, requestedModelDeep(payload), aiRequestConfig(payload), generationMaxTokens(payload), optionalFloat(payload["temperature"]), "generate_volumes_from_confirmed_outline", func(raw string) error {
		if currentOnly {
			currentVolumeNumber := pickCompatInt(firstNonNil(payload, "currentVolumeNumber", "current_volume_number"), 1)
			plan, err := parseMarkdownVolumeBlueprint(raw, currentVolumeNumber)
			if err == nil {
				plans = []map[string]any{plan}
			}
			return err
		}
		var err error
		plans, err = parseConfirmedVolumePlans(raw, volumeCount)
		return err
	})
	generationLabel := "卷规划"
	if replaceVolumeID > 0 {
		generationLabel = "指定卷蓝图"
	} else if currentOnly {
		generationLabel = "当前卷蓝图"
	}
	if err != nil {
		if strings.TrimSpace(result.ErrorMessage) != "" {
			return nil, fmt.Errorf("生成%s失败: %s", generationLabel, result.ErrorMessage)
		}
		return nil, fmt.Errorf("生成%s失败: %w", generationLabel, err)
	}

	totalWords := pickCompatInt(novel["total_word_target"], 0)
	avgWordsPerChapter := 1200
	if totalChapters > 0 && totalWords > 0 {
		avgWordsPerChapter = totalWords / totalChapters
		if avgWordsPerChapter < 500 {
			avgWordsPerChapter = 500
		}
	}

	saved := make([]map[string]any, 0, len(plans))
	err = h.services.DB.Transaction(func(tx *gorm.DB) error {
		if replaceVolumeID > 0 {
			record, replaceErr := h.replaceConfirmedOutlineVolume(tx, userID, novelID, outlineID, replacementVolume, plans[0])
			if replaceErr != nil {
				return replaceErr
			}
			saved = append(saved, record)
			return tx.Table("novels").Where("id = ?", novelID).Updates(map[string]any{"creation_stage": "VOLUMES_GENERATED", "updated_at": time.Now()}).Error
		}
		if h.services.Schema.TableExists("volume_chapter_outlines") {
			if err := tx.Exec(`DELETE vco FROM volume_chapter_outlines vco JOIN novel_volumes nv ON nv.id = vco.volume_id WHERE nv.novel_id = ?`, novelID).Error; err != nil {
				return err
			}
		}
		if h.services.Schema.TableExists("foreshadow_lifecycle_log") {
			if err := tx.Exec(`DELETE fll FROM foreshadow_lifecycle_log fll JOIN novel_volumes nv ON nv.id = fll.volume_id WHERE nv.novel_id = ?`, novelID).Error; err != nil {
				return err
			}
		}
		if err := tx.Table("novel_volumes").Where("novel_id = ?", novelID).Delete(nil).Error; err != nil {
			return err
		}

		currentChapter := 1
		for i, plan := range plans {
			if i >= volumeCount {
				break
			}
			chaptersPerVolume := 0
			if currentOnly {
				chaptersPerVolume = currentVolumeChapterCount(novel, outline, payload, totalChapters)
			} else {
				chaptersPerVolume = totalChapters / volumeCount
				if i < totalChapters%volumeCount {
					chaptersPerVolume++
				}
			}
			if chaptersPerVolume <= 0 {
				chaptersPerVolume = 1
			}
			chapterStart := currentChapter
			chapterEnd := currentChapter + chaptersPerVolume - 1
			currentChapter = chapterEnd + 1
			record := map[string]any{
				"novel_id":             novelID,
				"outline_id":           outlineID,
				"title":                valueOr(pickText(plan, "title", "volumeTitle", "卷名"), fmt.Sprintf("第%d卷", i+1)),
				"theme":                pickText(plan, "theme", "主题"),
				"description":          pickText(plan, "description", "summary", "简介"),
				"content_outline":      firstNonBlankString(pickText(plan, "contentOutline", "content_outline", "outline", "大纲"), pickText(plan, "description", "summary", "简介")),
				"volume_number":        i + 1,
				"chapter_start":        chapterStart,
				"chapter_end":          chapterEnd,
				"estimated_word_count": chaptersPerVolume * avgWordsPerChapter,
				"actual_word_count":    0,
				"key_events":           jsonOrText(firstNonNil(plan, "keyEvents", "key_events", "关键事件")),
				"character_development": jsonOrText(firstNonNil(plan,
					"characterDevelopment", "character_development", "人物成长")),
				"plot_threads":        jsonOrText(firstNonNil(plan, "plotThreads", "plot_threads", "剧情线")),
				"status":              "PLANNED",
				"is_ai_generated":     true,
				"last_modified_by_ai": time.Now().Format("2006-01-02 15:04:05"),
				"created_by":          userID,
				"created_at":          time.Now(),
				"updated_at":          time.Now(),
			}
			if err := tx.Table("novel_volumes").Create(record).Error; err != nil {
				return err
			}
			var id int64
			_ = tx.Raw(`SELECT LAST_INSERT_ID()`).Scan(&id).Error
			record["id"] = id
			saved = append(saved, record)
		}
		if len(saved) == 0 {
			return fmt.Errorf("AI返回的%s没有可保存条目", generationLabel)
		}
		return tx.Table("novels").Where("id = ?", novelID).Updates(map[string]any{"creation_stage": "VOLUMES_GENERATED", "updated_at": time.Now()}).Error
	})
	if err != nil {
		return nil, fmt.Errorf("生成%s失败: %w", generationLabel, err)
	}
	if outlineID > 0 {
		go h.extractCoreSettingsForOutline(context.Background(), userID, outlineID, requestedModelDeep(payload))
	}
	return saved, nil
}

func (h *CompatHandler) replaceConfirmedOutlineVolume(tx *gorm.DB, userID, novelID, outlineID int64, currentVolume, plan map[string]any) (map[string]any, error) {
	volumeID := pickCompatInt64(firstNonNil(currentVolume, "id"), 0)
	if tx == nil || volumeID <= 0 || pickCompatInt64(firstNonNil(currentVolume, "novel_id", "novelId"), 0) != novelID {
		return nil, errors.New("指定卷参数无效")
	}

	chapterStart := pickCompatInt(firstNonNil(currentVolume, "chapter_start", "chapterStart"), 1)
	chapterEnd := pickCompatInt(firstNonNil(currentVolume, "chapter_end", "chapterEnd"), chapterStart)
	lastWrittenInVolume := 0
	lastWrittenGlobal := 0
	if h.services.Schema.TableExists("chapters") {
		_ = tx.Raw(`
			SELECT COALESCE(MAX(chapter_number), 0)
			FROM chapters
			WHERE novel_id = ?
			  AND chapter_number >= ?
			  AND chapter_number <= ?
			  AND CHAR_LENGTH(TRIM(COALESCE(content, ''))) > 0
		`, novelID, chapterStart, chapterEnd).Scan(&lastWrittenGlobal).Error
		if lastWrittenGlobal >= chapterStart {
			lastWrittenInVolume = lastWrittenGlobal - chapterStart + 1
		}
	}

	if h.services.Schema.TableExists("volume_chapter_outlines") {
		query := tx.Table("volume_chapter_outlines").Where("volume_id = ?", volumeID)
		if lastWrittenInVolume > 0 {
			if h.services.Schema.ColumnExists("volume_chapter_outlines", "global_chapter_number") {
				query = query.Where("(global_chapter_number > ? OR (COALESCE(global_chapter_number, 0) <= 0 AND chapter_in_volume > ?))", lastWrittenGlobal, lastWrittenInVolume)
			} else {
				query = query.Where("chapter_in_volume > ?", lastWrittenInVolume)
			}
		}
		if err := query.Delete(nil).Error; err != nil {
			return nil, err
		}
	}
	if h.services.Schema.TableExists("foreshadow_lifecycle_log") {
		query := tx.Table("foreshadow_lifecycle_log").Where("volume_id = ?", volumeID)
		if lastWrittenInVolume > 0 {
			query = query.Where("chapter_in_volume > ?", lastWrittenInVolume)
		}
		if err := query.Delete(nil).Error; err != nil {
			return nil, err
		}
	}

	volumeNumber := pickCompatInt(firstNonNil(currentVolume, "volume_number", "volumeNumber"), 1)
	updates := map[string]any{
		"outline_id":      outlineID,
		"title":           valueOr(pickText(plan, "title", "volumeTitle", "卷名"), fmt.Sprintf("第%d卷", volumeNumber)),
		"theme":           pickText(plan, "theme", "主题"),
		"description":     pickText(plan, "description", "summary", "简介"),
		"content_outline": firstNonBlankString(pickText(plan, "contentOutline", "content_outline", "outline", "大纲"), pickText(plan, "description", "summary", "简介")),
		"key_events":      jsonOrText(firstNonNil(plan, "keyEvents", "key_events", "关键事件")),
		"character_development": jsonOrText(firstNonNil(plan,
			"characterDevelopment", "character_development", "人物成长")),
		"plot_threads":        jsonOrText(firstNonNil(plan, "plotThreads", "plot_threads", "剧情线")),
		"is_ai_generated":     true,
		"last_modified_by_ai": time.Now().Format("2006-01-02 15:04:05"),
		"updated_at":          time.Now(),
	}
	if err := tx.Table("novel_volumes").Where("id = ? AND novel_id = ?", volumeID, novelID).Updates(updates).Error; err != nil {
		return nil, err
	}

	record := copyMap(currentVolume)
	for key, value := range updates {
		record[key] = value
	}
	record["id"] = volumeID
	record["novel_id"] = novelID
	record["volume_number"] = volumeNumber
	record["chapter_start"] = chapterStart
	record["chapter_end"] = chapterEnd
	record["regenerated_by"] = userID
	record["preserved_written_outline_count"] = lastWrittenInVolume
	return record, nil
}

type nextVolumeCharacterStateUpdate struct {
	CharacterName string
	CurrentState  string
	IsActive      bool
}

func (h *CompatHandler) planNextVolumeCharacterStates(ctx context.Context, userID, novelID int64, previousVolume map[string]any, payload map[string]any) ([]nextVolumeCharacterStateUpdate, error) {
	if h.services.Schema == nil || !h.services.Schema.TableExists("novel_character_archives") {
		return nil, nil
	}
	archives := make([]map[string]any, 0)
	_ = h.services.DB.Raw(`
		SELECT character_name, profile_json, COALESCE(current_state, '') AS current_state, is_active
		FROM novel_character_archives
		WHERE novel_id = ? AND is_active = 1
		ORDER BY introduced_volume_number ASC, id ASC
	`, novelID).Scan(&archives).Error
	if len(archives) == 0 {
		return nil, nil
	}
	archiveLines := make([]string, 0, len(archives))
	known := make(map[string]struct{}, len(archives))
	for _, archive := range archives {
		name := strings.TrimSpace(firstPayloadText(archive, "character_name"))
		if name == "" {
			continue
		}
		known[name] = struct{}{}
		archiveLines = append(archiveLines, fmt.Sprintf("- %s\n档案：%s\n旧状态：%s", name,
			firstPayloadText(archive, "profile_json"),
			valueOr(firstPayloadText(archive, "current_state"), "无")))
	}
	if len(archiveLines) == 0 {
		return nil, nil
	}
	continuation := h.nextVolumeContinuationContext(novelID, previousVolume)
	if nextChapter := pickCompatInt(firstNonNil(previousVolume, "chapter_end", "chapterEnd"), 0) + 1; nextChapter > 1 {
		if imported := h.importedContinuationContext(novelID, nextChapter); strings.TrimSpace(imported) != "" {
			base := strings.TrimSpace(continuation)
			if strings.Contains(base, "未检测到已写正文或抽取状态") {
				base = ""
			}
			continuation = strings.TrimSpace(base + "\n\n" + imported)
		}
	}
	prompt := fmt.Sprintf(`你是长篇小说连续性编辑。根据上一卷实际写作结果，为现有角色更新进入下一卷前的当前状态。

【上一卷实际结果】
%s

【现有角色档案】
%s

只输出严格 JSON 数组。每项只能包含：
{"character_name":"已有角色名","current_state":"角色在下一卷开头可直接使用的状态，包含位置、关系、目标、伤势或能力变化等实际发生变化","is_active":true}

规则：
1. 只能更新上方已有角色，不能创建新角色。
2. 以真实已写内容为准；无法确认的内容不要杜撰。
3. 已死亡、离场或本卷后不再活跃的角色，is_active 为 false，并在 current_state 写明原因。
4. 只返回状态确实变化或必须明确去留的角色；没有变化可以省略。`, continuation, strings.Join(archiveLines, "\n\n"))
	var parsed []map[string]any
	_, err := h.services.AI.CallWithValidation(ctx, userID, prompt, requestedModelDeep(payload), aiRequestConfig(payload), generationMaxTokens(payload), optionalFloat(payload["temperature"]), "next_volume_character_state", func(raw string) error {
		jsonText := extractJSONArrayContent(raw)
		if jsonText == "" {
			return fmt.Errorf("角色状态更新必须返回 JSON 数组")
		}
		if err := json.Unmarshal([]byte(sanitizeAIJSONText(jsonText)), &parsed); err != nil {
			return fmt.Errorf("解析角色状态更新失败: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	updates := make([]nextVolumeCharacterStateUpdate, 0, len(parsed))
	for _, item := range parsed {
		name := strings.TrimSpace(firstPayloadText(item, "character_name", "characterName", "name"))
		state := strings.TrimSpace(firstPayloadText(item, "current_state", "currentState", "state"))
		if name == "" || state == "" {
			continue
		}
		if _, ok := known[name]; !ok {
			continue
		}
		updates = append(updates, nextVolumeCharacterStateUpdate{
			CharacterName: name,
			CurrentState:  state,
			IsActive:      boolValue(item["is_active"], true),
		})
	}
	return updates, nil
}

func applyNextVolumeCharacterStateUpdates(tx *gorm.DB, novelID int64, updates []nextVolumeCharacterStateUpdate) error {
	if tx == nil || novelID <= 0 {
		return nil
	}
	for _, update := range updates {
		if err := tx.Table("novel_character_archives").Where("novel_id = ? AND character_name = ?", novelID, update.CharacterName).Updates(map[string]any{
			"current_state": update.CurrentState,
			"is_active":     update.IsActive,
			"updated_at":    time.Now(),
		}).Error; err != nil {
			return err
		}
	}
	return nil
}

func (h *CompatHandler) generateNextConfirmedOutlineVolume(ctx context.Context, userID, novelID, outlineID int64, novel, outline, payload map[string]any) ([]map[string]any, error) {
	if !h.services.Schema.TableExists("novel_volumes") {
		return nil, fmt.Errorf("卷表不存在")
	}
	existing := make([]map[string]any, 0)
	_ = h.services.DB.Raw(`
		SELECT id, novel_id, COALESCE(volume_number, 0) AS volume_number,
		       COALESCE(title, '') AS title, COALESCE(theme, '') AS theme,
		       COALESCE(content_outline, '') AS content_outline,
		       COALESCE(chapter_start, 0) AS chapter_start, COALESCE(chapter_end, 0) AS chapter_end
		FROM novel_volumes
		WHERE novel_id = ?
		ORDER BY volume_number ASC, chapter_start ASC, id ASC
	`, novelID).Scan(&existing).Error
	if len(existing) == 0 {
		return h.generateConfirmedOutlineVolumes(ctx, userID, novelID, outlineID, 1, map[string]any{
			"currentVolumeOnly": true,
			"generationMode":    "current_volume",
			"volumeTemplateId":  payload["volumeTemplateId"],
		}, outline)
	}

	last := copyMap(existing[len(existing)-1])
	lastStart := pickCompatInt(firstNonNil(last, "chapter_start", "chapterStart"), 1)
	lastEnd := pickCompatInt(firstNonNil(last, "chapter_end", "chapterEnd"), 0)
	if lastWritten := h.lastWrittenChapterInVolume(novelID, last); lastWritten >= lastStart && lastWritten < lastEnd {
		last["chapter_end"] = lastWritten
	}
	nextVolumeNumber := pickCompatInt(firstNonNil(last, "volume_number", "volumeNumber"), len(existing)) + 1
	lastChapterEnd := pickCompatInt(firstNonNil(last, "chapter_end", "chapterEnd"), 0)
	nextChapterStart := lastChapterEnd + 1
	if nextChapterStart <= 1 {
		nextChapterStart = pickCompatInt(firstNonNil(last, "chapter_start", "chapterStart"), 0) + currentVolumeChapterCount(novel, outline, payload, 100)
	}

	totalChapters := pickCompatInt(novel["target_total_chapters"], 0)
	if totalChapters <= 0 {
		totalChapters = pickCompatInt(outline["target_chapter_count"], 0)
	}
	chaptersPerVolume := nextVolumeChapterCount(novel, outline, payload, nextChapterStart, totalChapters)

	messages := h.buildNextVolumeBlueprintMessages(novel, outline, existing, payload, nextVolumeNumber, nextChapterStart, chaptersPerVolume)
	var plan map[string]any
	result, err := h.services.AI.CallMessagesWithValidation(ctx, userID, messages, requestedModelDeep(payload), aiRequestConfig(payload), generationMaxTokens(payload), optionalFloat(payload["temperature"]), "generate_next_volume_blueprint", func(raw string) error {
		var err error
		plan, err = parseMarkdownVolumeBlueprint(raw, nextVolumeNumber)
		return err
	})
	if err != nil {
		if strings.TrimSpace(result.ErrorMessage) != "" {
			return nil, fmt.Errorf("生成下一卷蓝图失败: %s", result.ErrorMessage)
		}
		return nil, fmt.Errorf("生成下一卷蓝图失败: %w", err)
	}
	stateUpdates, stateErr := h.planNextVolumeCharacterStates(ctx, userID, novelID, last, payload)

	totalWords := pickCompatInt(novel["total_word_target"], 0)
	avgWordsPerChapter := 1200
	if totalChapters > 0 && totalWords > 0 {
		avgWordsPerChapter = totalWords / totalChapters
		if avgWordsPerChapter < 500 {
			avgWordsPerChapter = 500
		}
	}

	nextChapterEnd := nextChapterStart + chaptersPerVolume - 1
	outlineRef := any(nil)
	if outlineID > 0 {
		outlineRef = outlineID
	}
	record := map[string]any{
		"novel_id":              novelID,
		"outline_id":            outlineRef,
		"title":                 valueOr(pickText(plan, "title", "volumeTitle", "卷名"), fmt.Sprintf("第%d卷", nextVolumeNumber)),
		"theme":                 pickText(plan, "theme", "主题"),
		"description":           pickText(plan, "description", "summary", "简介"),
		"content_outline":       firstNonBlankString(pickText(plan, "contentOutline", "content_outline", "outline", "大纲"), pickText(plan, "description", "summary", "简介")),
		"volume_number":         nextVolumeNumber,
		"chapter_start":         nextChapterStart,
		"chapter_end":           nextChapterEnd,
		"estimated_word_count":  chaptersPerVolume * avgWordsPerChapter,
		"actual_word_count":     0,
		"key_events":            jsonOrText(firstNonNil(plan, "keyEvents", "key_events", "关键事件")),
		"character_development": jsonOrText(firstNonNil(plan, "characterDevelopment", "character_development", "人物成长")),
		"plot_threads":          jsonOrText(firstNonNil(plan, "plotThreads", "plot_threads", "剧情线")),
		"status":                "IN_PROGRESS",
		"is_ai_generated":       true,
		"last_modified_by_ai":   time.Now().Format("2006-01-02 15:04:05"),
		"created_by":            userID,
		"created_at":            time.Now(),
		"updated_at":            time.Now(),
	}
	if err := h.services.DB.Transaction(func(tx *gorm.DB) error {
		// Keep this legacy append path consistent with explicit early closing:
		// the previous volume ends at the handoff and its unstarted plans are
		// excluded from later writing/planning contexts.
		lastVolumeID := pickCompatInt64(firstNonNil(last, "id"), 0)
		if err := tx.Table("novel_volumes").Where("id = ? AND novel_id = ?", lastVolumeID, novelID).Updates(map[string]any{
			"chapter_end": pickCompatInt(last["chapter_end"], lastEnd),
			"status":      "COMPLETED",
			"updated_at":  time.Now(),
		}).Error; err != nil {
			return err
		}
		if h.services.Schema.TableExists("volume_chapter_outlines") && h.services.Schema.ColumnExists("volume_chapter_outlines", "status") {
			query := tx.Table("volume_chapter_outlines").Where("volume_id = ?", lastVolumeID)
			if h.services.Schema.ColumnExists("volume_chapter_outlines", "global_chapter_number") {
				boundary := pickCompatInt(last["chapter_end"], lastEnd)
				query = query.Where("(global_chapter_number > ? OR (COALESCE(global_chapter_number, 0) <= 0 AND chapter_in_volume > ?))", boundary, boundary-lastStart+1)
			} else {
				query = query.Where("chapter_in_volume > ?", pickCompatInt(last["chapter_end"], lastEnd)-lastStart+1)
			}
			if err := query.Updates(map[string]any{"status": "ABANDONED", "updated_at": time.Now()}).Error; err != nil {
				return err
			}
		}
		if err := tx.Table("novel_volumes").Create(record).Error; err != nil {
			return err
		}
		var id int64
		_ = tx.Raw(`SELECT LAST_INSERT_ID()`).Scan(&id).Error
		record["id"] = id
		if err := applyNextVolumeCharacterStateUpdates(tx, novelID, stateUpdates); err != nil {
			return err
		}
		if err := seedFirstVolumeProfiles(tx, novelID, id, nextVolumeNumber); err != nil {
			return err
		}
		return tx.Table("novels").Where("id = ?", novelID).Updates(map[string]any{"creation_stage": "VOLUMES_GENERATED", "updated_at": time.Now()}).Error
	}); err != nil {
		return nil, fmt.Errorf("保存下一卷蓝图失败: %w", err)
	}
	if stateErr != nil {
		record["character_state_warning"] = stateErr.Error()
	}
	// Existing roles have been snapshotted above. This separate append-only pass
	// adds only new roles that the newly generated volume actually needs.
	profilePayload := copyMap(payload)
	profilePayload["appendOnly"] = true
	profilePayload["existingProfiles"] = NewVolumeHandler(h.services).volumeProfilesContext(pickCompatInt64(record["id"], 0))
	profileResult, profileErr := NewVolumeHandler(h.services).generateVolumeCharacterProfilesForVolume(ctx, userID, pickCompatInt64(record["id"], 0), profilePayload)
	if profileErr != nil {
		record["character_profile_warning"] = profileErr.Error()
	} else if profiles, ok := profileResult["profiles"].([]map[string]any); ok && len(profiles) > 0 {
		if err := h.services.DB.Transaction(func(tx *gorm.DB) error {
			return syncNewVolumeProfilesToArchives(tx, novelID, nextVolumeNumber, profiles)
		}); err != nil {
			record["character_profile_warning"] = err.Error()
		}
	}
	return []map[string]any{record}, nil
}

// parseMarkdownVolumeBlueprint is intentionally Markdown-only. Both the
// first/current-volume and next-volume prompts produce a document, not a JSON
// record. The whole document is stored as content_outline; a title is optional
// metadata extracted from a Markdown heading or a "卷名：" line and otherwise
// defaults to 第N卷.
func parseMarkdownVolumeBlueprint(response string, volumeNumber int) (map[string]any, error) {
	content := stripMarkdownCodeFence(stripAIReasoningFromVolumeResponse(response))
	if content == "" {
		return nil, errors.New("AI返回的卷蓝图内容为空")
	}
	if volumeNumber <= 0 {
		volumeNumber = 1
	}
	title := extractOptionalMarkdownVolumeTitle(content)
	if title == "" {
		title = fmt.Sprintf("第%d卷", volumeNumber)
	}
	return map[string]any{
		"title":          title,
		"theme":          extractMarkdownLabelValue(content, "本卷主题", "卷主题", "主题"),
		"description":    extractMarkdownLabelValue(content, "本卷简介", "卷简介", "简介"),
		"contentOutline": content,
	}, nil
}
