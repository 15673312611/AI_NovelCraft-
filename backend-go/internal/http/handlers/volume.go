package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"novel-backend-go/internal/http/middleware"
	"novel-backend-go/internal/http/response"
	"novel-backend-go/internal/service"
)

type VolumeHandler struct {
	services *service.Services
}

func NewVolumeHandler(services *service.Services) *VolumeHandler {
	return &VolumeHandler{services: services}
}

func (h *VolumeHandler) ListByNovel(c *gin.Context) {
	novelID, _ := strconv.ParseInt(c.Param("novelId"), 10, 64)
	if !requireNovelOwner(c, h.services, novelID) {
		return
	}
	result, err := h.services.Volume.ListByNovel(novelID)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err.Error())
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *VolumeHandler) GetDetail(c *gin.Context) {
	volumeID, _ := strconv.ParseInt(c.Param("volumeId"), 10, 64)
	if !requireVolumeOwner(c, h.services, volumeID) {
		return
	}
	result, err := h.services.Volume.GetDetail(volumeID)
	if err != nil {
		resultError(c, "获取失败: 卷不存在")
		return
	}
	resultSuccess(c, result)
}

func (h *VolumeHandler) Update(c *gin.Context) {
	volumeID, _ := strconv.ParseInt(c.Param("volumeId"), 10, 64)
	if !requireVolumeOwner(c, h.services, volumeID) {
		return
	}
	var payload map[string]any
	if err := c.ShouldBindJSON(&payload); err != nil {
		resultError(c, "更新失败: 参数错误")
		return
	}
	result, err := h.services.Volume.Update(volumeID, payload)
	if err != nil {
		if err.Error() == "record not found" {
			resultError(c, "卷不存在")
			return
		}
		resultError(c, "更新失败: "+err.Error())
		return
	}
	resultSuccess(c, result)
}

func (h *VolumeHandler) GetChapterOutline(c *gin.Context) {
	novelID, _ := strconv.ParseInt(c.Query("novelId"), 10, 64)
	if !requireNovelOwner(c, h.services, novelID) {
		return
	}
	chapterNumber, _ := strconv.Atoi(c.Query("chapterNumber"))
	result, err := h.services.Volume.GetChapterOutlineByNovelChapter(novelID, chapterNumber)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err.Error())
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *VolumeHandler) ListChapterOutlines(c *gin.Context) {
	volumeID, _ := strconv.ParseInt(c.Param("volumeId"), 10, 64)
	if !requireVolumeOwner(c, h.services, volumeID) {
		return
	}
	rows, err := h.services.Volume.GetChapterOutlines(volumeID, 0, c.DefaultQuery("summary", "false") == "true")
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err.Error())
		return
	}
	c.JSON(http.StatusOK, rows)
}

func (h *VolumeHandler) UpdateChapterOutline(c *gin.Context) {
	outlineID, _ := strconv.ParseInt(c.Param("outlineId"), 10, 64)
	if !requireChapterOutlineOwner(c, h.services, outlineID) {
		return
	}
	var payload map[string]any
	if err := c.ShouldBindJSON(&payload); err != nil {
		response.Error(c, http.StatusBadRequest, "参数错误")
		return
	}
	result, err := h.services.Volume.UpdateChapterOutline(outlineID, payload)
	if err != nil {
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *VolumeHandler) CreateChapterOutline(c *gin.Context) {
	var payload map[string]any
	if err := c.ShouldBindJSON(&payload); err != nil {
		response.Error(c, http.StatusBadRequest, "参数错误")
		return
	}
	if volumeID := pickCompatInt64(payload["volumeId"], 0); volumeID > 0 && !requireVolumeOwner(c, h.services, volumeID) {
		return
	}
	result, err := h.services.Volume.CreateChapterOutline(payload)
	if err != nil {
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *VolumeHandler) GenerateChapterOutlines(c *gin.Context) {
	volumeID, _ := strconv.ParseInt(c.Param("volumeId"), 10, 64)
	if !requireVolumeOwner(c, h.services, volumeID) {
		return
	}
	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	result, err := h.generateChapterOutlinesAI(c, volumeID, payload, false)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err.Error())
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *VolumeHandler) RegenerateChapterOutlines(c *gin.Context) {
	volumeID, _ := strconv.ParseInt(c.Param("volumeId"), 10, 64)
	if !requireVolumeOwner(c, h.services, volumeID) {
		return
	}
	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	result, err := h.generateChapterOutlinesAI(c, volumeID, payload, true)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err.Error())
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *VolumeHandler) ListCharacterProfiles(c *gin.Context) {
	volumeID, _ := strconv.ParseInt(c.Param("volumeId"), 10, 64)
	if !requireVolumeOwner(c, h.services, volumeID) {
		return
	}
	c.Header("Cache-Control", "no-cache, no-store, must-revalidate")
	result, err := h.services.Volume.GetCharacterProfiles(volumeID)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err.Error())
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *VolumeHandler) SyncCharacterProfilesFromArchive(c *gin.Context) {
	volumeID, _ := strconv.ParseInt(c.Param("volumeId"), 10, 64)
	if !requireVolumeOwner(c, h.services, volumeID) {
		return
	}
	volume := h.volumeByID(volumeID)
	if volume == nil {
		response.Error(c, http.StatusNotFound, "分卷不存在")
		return
	}
	novelID := pickCompatInt64(firstNonNil(volume, "novel_id", "novelId"), 0)
	volumeNumber := pickCompatInt(volume["volume_number"], 1)
	if novelID <= 0 {
		response.Error(c, http.StatusBadRequest, "分卷缺少关联小说")
		return
	}
	if err := h.services.DB.Transaction(func(tx *gorm.DB) error {
		return seedFirstVolumeProfiles(tx, novelID, volumeID, volumeNumber)
	}); err != nil {
		response.Error(c, http.StatusInternalServerError, "同步角色档案失败: "+err.Error())
		return
	}
	result, err := h.services.Volume.GetCharacterProfiles(volumeID)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err.Error())
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *VolumeHandler) volumeByID(volumeID int64) map[string]any {
	if volumeID <= 0 {
		return nil
	}
	row := map[string]any{}
	_ = h.services.DB.Raw(`SELECT id, novel_id, volume_number FROM novel_volumes WHERE id = ? LIMIT 1`, volumeID).Scan(&row).Error
	if len(row) == 0 {
		return nil
	}
	return row
}

func (h *VolumeHandler) GenerateCharacterProfiles(c *gin.Context) {
	volumeID, _ := strconv.ParseInt(c.Param("volumeId"), 10, 64)
	if !requireVolumeOwner(c, h.services, volumeID) {
		return
	}
	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	result, err := h.generateVolumeCharacterProfilesAI(c, volumeID, payload)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err.Error())
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *VolumeHandler) CreateCharacterProfile(c *gin.Context) {
	volumeID, _ := strconv.ParseInt(c.Param("volumeId"), 10, 64)
	var payload map[string]any
	if err := c.ShouldBindJSON(&payload); err != nil {
		response.Error(c, http.StatusBadRequest, "参数错误")
		return
	}
	if volumeID := pickCompatInt64(payload["volumeId"], 0); volumeID > 0 && !requireVolumeOwner(c, h.services, volumeID) {
		return
	}
	result, err := h.services.Volume.CreateCharacterProfile(volumeID, payload)
	if err != nil {
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *VolumeHandler) UpdateCharacterProfile(c *gin.Context) {
	profileID, _ := strconv.ParseInt(c.Param("profileId"), 10, 64)
	if !requireProfileOwner(c, h.services, profileID) {
		return
	}
	var payload map[string]any
	if err := c.ShouldBindJSON(&payload); err != nil {
		response.Error(c, http.StatusBadRequest, "参数错误")
		return
	}
	result, err := h.services.Volume.UpdateCharacterProfile(profileID, payload)
	if err != nil {
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *VolumeHandler) DeleteCharacterProfile(c *gin.Context) {
	profileID, _ := strconv.ParseInt(c.Param("profileId"), 10, 64)
	if !requireProfileOwner(c, h.services, profileID) {
		return
	}
	if err := h.services.Volume.DeleteCharacterProfile(profileID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "删除本卷人设失败: " + err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "profileId": profileID})
}

func (h *VolumeHandler) generateChapterOutlinesAI(c *gin.Context, volumeID int64, payload map[string]any, regenerate bool) (map[string]any, error) {
	volume, novel, outline, err := h.volumeGenerationContext(volumeID)
	if err != nil {
		return nil, err
	}
	requestedStart := pickCompatInt(firstNonNil(payload, "startInVolume", "start_in_volume", "fromChapter", "from_chapter"), 0)
	requestedEnd := pickCompatInt(firstNonNil(payload, "endInVolume", "end_in_volume", "toChapter", "to_chapter"), 0)
	count := pickCompatInt(payload["count"], 10)
	if regenerate && requestedStart > 0 && requestedEnd >= requestedStart {
		count = requestedEnd - requestedStart + 1
	}
	if count <= 0 {
		count = 10
	}
	if count > 15 {
		count = 15
	}
	startInVolume := h.nextChapterInVolume(volume, regenerate)
	if regenerate && requestedStart > 0 {
		startInVolume = requestedStart
	}
	if startInVolume <= 0 {
		startInVolume = 1
	}
	volumeStart := pickCompatInt(volume["chapter_start"], 1)
	if volumeStart <= 0 {
		volumeStart = 1
	}
	totalInVolume := h.totalChaptersInVolume(volume)
	if totalInVolume > 0 && startInVolume > totalInVolume {
		return nil, fmt.Errorf("重新生成起始章节超出本卷范围: %d（本卷共 %d 章）", startInVolume, totalInVolume)
	}
	endInVolume := startInVolume + count - 1
	if totalInVolume > 0 && endInVolume > totalInVolume {
		endInVolume = totalInVolume
	}
	if totalInVolume > 0 && startInVolume > totalInVolume {
		return map[string]any{"volumeId": volumeID, "novelId": volume["novel_id"], "message": "All outlines in this volume are generated.", "count": 0}, nil
	}
	startGlobal := volumeStart + startInVolume - 1
	endGlobal := volumeStart + endInVolume - 1
	existingOutlines := h.volumeChapterOutlineRows(volumeID)
	(&CompatHandler{services: h.services}).tryConsolidateLedgerBeforeOutline(c.Request.Context(), middleware.CurrentUserID(c), pickCompatInt64(volume["novel_id"], 0), startGlobal)
	messages, err := h.buildVolumeOutlineMessages(novel, volume, outline, payload, existingOutlines, startInVolume, endInVolume, startGlobal, endGlobal)
	if err != nil {
		return nil, err
	}
	var raw strings.Builder
	taskName := "volume_chapter_outlines_generation"
	if regenerate {
		taskName = "volume_chapter_outlines_regeneration"
	}
	_, err = h.services.AI.StreamMessagesWithConfig(
		c.Request.Context(),
		middleware.CurrentUserID(c),
		messages,
		requestedModelDeep(payload),
		aiRequestConfig(payload),
		optionalInt(payload["maxTokens"]),
		optionalFloat(payload["temperature"]),
		taskName,
		func(chunk string) error {
			raw.WriteString(chunk)
			return nil
		},
	)
	if err != nil {
		return nil, err
	}
	outlines, err := parseNextBatchJsonOutlines(raw.String(), startInVolume, endInVolume)
	if err != nil {
		return nil, err
	}
	saved, err := h.persistBatchOutlines(volume, outlines, startGlobal, endGlobal)
	if err != nil {
		return nil, err
	}
	if len(saved) == 0 {
		return nil, fmt.Errorf("AI returned no valid outlines")
	}
	return map[string]any{
		"volumeId":           volumeID,
		"novelId":            volume["novel_id"],
		"batchStartInVolume": startInVolume,
		"batchEndInVolume":   endInVolume,
		"batchStartGlobal":   startGlobal,
		"batchEndGlobal":     endGlobal,
		"count":              len(saved),
		"outlines":           saved,
	}, nil
}

func (h *VolumeHandler) buildVolumeOutlineMessages(novel, volume, outline, payload map[string]any, existingOutlines []map[string]any, startInVolume, endInVolume, startGlobal, endGlobal int) ([]service.AIMessage, error) {
	systemPrompt, err := taskTemplateContent(h.services, pickCompatInt64(payload["outlinePromptTemplateId"], 0), "chapter_outline", "volume.chapter_outline.next_batch.json.v2")
	if err == nil && strings.TrimSpace(systemPrompt) == "" {
		err = fmt.Errorf("缺少细纲提示词，请在后台添加默认模板")
	}
	systemPrompt = strings.TrimSpace(renderPromptTemplate(systemPrompt, map[string]any{}))
	systemPrompt += "\n\n【输出约束】只输出本次指定范围的 JSON 数组。每项必须包含 chapterInVolume（卷内章号）、title、mainCharacters（角色字符串数组）、unitPurpose、plotPoints（恰好五条完整句子）。历史正文是既成事实，禁止推翻；每章行动与结果必须有因果联系，情节点必须具体可写。不要输出 Markdown 或额外说明。"
	if err != nil {
		return nil, err
	}
	novelID := pickCompatInt64(volume["novel_id"], 0)
	volumeNumber := pickCompatInt(volume["volume_number"], 0)
	if volumeNumber <= 1 && (startInVolume <= 3 || startGlobal <= 3) {
		openingPrompt, err := h.volumeOpeningThreeChaptersPrompt()
		if err != nil {
			return nil, err
		}
		systemPrompt += "\n\n" + openingPrompt
	} else if volumeNumber > 1 && startInVolume <= 3 {
		systemPrompt += fmt.Sprintf("\n\n【新卷开篇提示】当前为第 %d 卷序幕（全书第 %d 章）。本阶段重点是承接上一卷已发生的既成事实和主角已有的实力与地位，引发本卷新的外部危机或目标，严禁重写主角新手开局、严禁重演初始金手指觉醒！", volumeNumber, startGlobal)
	}
	profilesBlock := h.volumeProfilesContext(pickCompatInt64(volume["id"], 0))
	previousOutlines := h.previousOutlinesContext(novelID, existingOutlines, startInVolume, startGlobal)
	previousChapter := h.previousChapterContext(pickCompatInt64(volume["novel_id"], 0), startGlobal)
	requirement := firstPayloadText(payload, "userRequirement", "requirement", "instructions")
	parameters := h.volumeOutlineParametersMessage(novel, volume, outline, profilesBlock, previousOutlines, previousChapter, requirement, startInVolume, endInVolume, startGlobal, endGlobal)
	return []service.AIMessage{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: parameters},
	}, nil
}

func (h *VolumeHandler) volumeChapterOutlineSystemPrompt() (string, error) {
	if template := managedPromptContent(h.services, "volume.chapter_outline.next_batch.json.v2"); template != "" {
		// Runtime data is supplied in the following user message. Do not expose
		// managed-template placeholders to the model.
		return strings.TrimSpace(renderPromptTemplate(template, map[string]any{})), nil
	}
	return "", fmt.Errorf("缺少数据库提示词模板: volume.chapter_outline.next_batch.json.v2")
}

func (h *VolumeHandler) volumeOpeningThreeChaptersPrompt() (string, error) {
	if template := managedPromptContent(h.services, "volume.chapter_outline.opening_three.v1"); template != "" {
		return strings.TrimSpace(renderPromptTemplate(template, map[string]any{})), nil
	}
	return "", fmt.Errorf("缺少数据库提示词模板: volume.chapter_outline.opening_three.v1")
}

func (h *VolumeHandler) volumeOutlineParametersMessage(novel, volume, outline map[string]any, profiles, previousOutlines, previousChapter, requirement string, startInVolume, endInVolume, startGlobal, endGlobal int) string {
	var builder strings.Builder
	builder.WriteString(fmt.Sprintf("【本次生成参数】\n小说：%s\n当前卷：第%s卷 %s\n本次范围：卷内第 %d - %d 章（全书第 %d - %d 章），共 %d 章。", asString(novel["title"]), firstNonBlankString(asString(volume["volume_number"]), "?"), asString(volume["title"]), startInVolume, endInVolume, startGlobal, endGlobal, endInVolume-startInVolume+1))
	fullOutline := h.volumeOutlineContent(pickCompatInt64(volume["novel_id"], 0), outline)
	appendVolumeParameterSection(&builder, "【全书大纲】", fullOutline)
	appendVolumeParameterSection(&builder, "【当前卷蓝图】", asString(volume["content_outline"]))
	appendVolumeParameterSection(&builder, "【本卷人设卡】", profiles)
	appendVolumeParameterSection(&builder, "【剧情连续性快照】", h.volumeContinuitySnapshot(pickCompatInt64(volume["novel_id"], 0), startGlobal))
	if h.services.Schema.TableExists("story_memory_archives") {
		compat := &CompatHandler{services: h.services}
		appendVolumeParameterSection(&builder, "【相关历史事实与线索（不是未来计划）】", compat.storyRecallBlock(pickCompatInt64(volume["novel_id"], 0), startGlobal, asString(volume["content_outline"])+profiles+requirement))
	}
	appendVolumeParameterSection(&builder, "【前置章纲摘要】", previousOutlines)
	appendVolumeParameterSection(&builder, "【上一章真实正文】", previousChapter)
	appendVolumeParameterSection(&builder, "【本次用户额外要求】", requirement)
	batchPrinciples := managedPromptContent(h.services, "volume.chapter_outline.batch_principles.v1")
	if strings.TrimSpace(batchPrinciples) != "" {
		batchPrinciples = renderPromptTemplate(batchPrinciples, map[string]any{
			"batch_start_global": startGlobal,
		})
	} else {
		batchPrinciples = strings.Join([]string{
			fmt.Sprintf("1. 首章承接：本次批次的第一章（全书第 %d 章）必须紧密承接上一章正文的落脚镜头与未决危机，迅速展开本批次核心矛盾。", startGlobal),
			"2. 草蛇灰线（SeedBank）：在推进主线冲突的同时，中途章节可漫不经心地随手埋下1个微小异常、未解细节或神秘物品作为线索种子（切忌生硬宣称）；亦可借机呼应推进此前埋下的伏笔种子。",
			"3. 批次接力棒（Baton）：批次最后一章细纲必须保留强烈的情绪悬念或倒计时危机，并在细纲结尾指明引向下一批次的关键抓手，实现批次间无缝接力。",
		}, "\n")
	}
	appendVolumeParameterSection(&builder, "【批次章纲规划原则（草蛇灰线与接力棒机制）】", batchPrinciples)
	return builder.String()
}

func appendVolumeParameterSection(builder *strings.Builder, title, content string) {
	content = strings.TrimSpace(content)
	if content == "" {
		return
	}
	builder.WriteString("\n\n")
	builder.WriteString(title)
	builder.WriteString("\n")
	builder.WriteString(content)
}

func appendVolumeContextMessage(messages []service.AIMessage, title, content string) []service.AIMessage {
	content = strings.TrimSpace(content)
	if content == "" {
		return messages
	}
	return append(messages, service.AIMessage{Role: "user", Content: title + "\n" + content})
}

func (h *VolumeHandler) volumeOutlineContent(novelID int64, outline map[string]any) string {
	content := firstNonBlankString(asString(outline["plot_structure"]), asString(outline["outline"]))
	if strings.TrimSpace(content) != "" {
		return content
	}
	return fullOutlineContext(h.services.DB, novelID)
}

func (h *VolumeHandler) volumeContinuitySnapshot(novelID int64, batchStartGlobal int) string {
	if novelID <= 0 || batchStartGlobal <= 1 {
		return ""
	}
	if ledgerContent := renderNarrativeLedgerForOutline(h.services.DB, h.services.Schema, novelID, batchStartGlobal); ledgerContent != "" {
		return ledgerContent
	}
	parts := make([]string, 0, 4)
	if h.services.Schema.TableExists("graph_character_state") {
		rows := make([]map[string]any, 0)
		_ = h.services.DB.Raw(`
			SELECT * FROM graph_character_state
			WHERE novel_id = ? AND COALESCE(last_updated_chapter, 0) < ?
			ORDER BY COALESCE(last_updated_chapter, 0) DESC, id ASC
			LIMIT 20
		`, novelID, batchStartGlobal).Scan(&rows).Error
		if content := formatVolumeCharacterStates(rows); content != "" {
			parts = append(parts, "【角色状态】\n"+content)
		}
	}
	if h.services.Schema.TableExists("graph_relationship_state") {
		rows := make([]map[string]any, 0)
		_ = h.services.DB.Raw(`
			SELECT * FROM graph_relationship_state
			WHERE novel_id = ? AND COALESCE(last_updated_chapter, 0) < ?
			ORDER BY COALESCE(last_updated_chapter, 0) DESC, id ASC
			LIMIT 20
		`, novelID, batchStartGlobal).Scan(&rows).Error
		if content := formatVolumeRelationshipStates(rows); content != "" {
			parts = append(parts, "【人物关系】\n"+content)
		}
	}
	if h.services.Schema.TableExists("graph_open_quest") {
		rows := make([]map[string]any, 0)
		_ = h.services.DB.Raw(`
			SELECT * FROM graph_open_quest
			WHERE novel_id = ? AND COALESCE(last_updated_chapter, 0) < ? AND COALESCE(status, 'OPEN') <> 'RESOLVED'
			ORDER BY COALESCE(last_updated_chapter, 0) DESC, id ASC
			LIMIT 20
		`, novelID, batchStartGlobal).Scan(&rows).Error
		if content := formatVolumeOpenQuests(rows); content != "" {
			parts = append(parts, "【未完成任务】\n"+content)
		}
	}
	if h.services.Schema.TableExists("graph_foreshadowing") {
		rows := make([]map[string]any, 0)
		_ = h.services.DB.Raw(`
			SELECT * FROM graph_foreshadowing
			WHERE novel_id = ? AND COALESCE(introduced_chapter, 0) < ? AND COALESCE(status, 'PLANTED') <> 'RESOLVED'
			ORDER BY COALESCE(planned_reveal_chapter, 0) ASC, id ASC
			LIMIT 15
		`, novelID, batchStartGlobal).Scan(&rows).Error
		if content := formatVolumeForeshadows(rows); content != "" {
			parts = append(parts, "【待回收伏笔】\n"+content)
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return "这是正文后自动抽取的辅助记录，可能滞后；与上一章正文冲突时必须以正文为准。\n\n" + strings.Join(parts, "\n\n")
}

func formatVolumeCharacterStates(rows []map[string]any) string {
	lines := make([]string, 0, len(rows))
	for _, row := range rows {
		name := strings.TrimSpace(firstNonBlankString(asString(row["name"]), asString(row["character_name"])))
		if name == "" {
			continue
		}
		line := "- " + name
		if location := strings.TrimSpace(asString(row["location"])); location != "" {
			line += " | 位置：" + location
		}
		if realm := strings.TrimSpace(asString(row["realm"])); realm != "" {
			line += " | 实力：" + realm
		}
		if affiliation := strings.TrimSpace(asString(row["affiliation"])); affiliation != "" {
			line += " | 势力：" + affiliation
		}
		if !boolDefault(row["alive"], true) {
			line += " | 状态：已死亡"
		}
		if info := strings.TrimSpace(asString(row["character_info"])); info != "" {
			line += " | 状态说明：" + truncateRunes(info, 160)
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

func formatVolumeRelationshipStates(rows []map[string]any) string {
	lines := make([]string, 0, len(rows))
	for _, row := range rows {
		a, b := strings.TrimSpace(asString(row["character_a"])), strings.TrimSpace(asString(row["character_b"]))
		if a == "" || b == "" {
			continue
		}
		line := "- " + a + " 与 " + b
		if relationType := strings.TrimSpace(asString(row["type"])); relationType != "" {
			line += " | 类型：" + relationType
		}
		if description := strings.TrimSpace(asString(row["description"])); description != "" {
			line += " | " + truncateRunes(description, 160)
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

func formatVolumeOpenQuests(rows []map[string]any) string {
	lines := make([]string, 0, len(rows))
	for _, row := range rows {
		id := strings.TrimSpace(asString(row["quest_id"]))
		if id == "" {
			continue
		}
		line := "- " + id
		if description := strings.TrimSpace(asString(row["description"])); description != "" {
			line += " | " + truncateRunes(description, 180)
		}
		if due := pickCompatInt(row["due_by_chapter"], 0); due > 0 {
			line += " | 计划完成：第" + strconv.Itoa(due) + "章"
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

func formatVolumeForeshadows(rows []map[string]any) string {
	lines := make([]string, 0, len(rows))
	for _, row := range rows {
		content := strings.TrimSpace(asString(row["content"]))
		if content == "" {
			continue
		}
		line := "- " + truncateRunes(content, 180)
		if due := pickCompatInt(row["planned_reveal_chapter"], 0); due > 0 {
			line += " | 计划回收：第" + strconv.Itoa(due) + "章"
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

func (h *VolumeHandler) persistBatchOutlines(volume map[string]any, outlines []map[string]any, batchStartGlobal, batchEndGlobal int) ([]map[string]any, error) {
	volumeStart := pickCompatInt(volume["chapter_start"], 1)
	if volumeStart <= 0 {
		volumeStart = 1
	}
	volumeID := pickCompatInt64(volume["id"], 0)
	saved := make([]map[string]any, 0, len(outlines))
	seqGlobal := batchStartGlobal
	for _, item := range outlines {
		if item == nil {
			continue
		}
		chapterInVolume := parseOutlineChapterInVolume(item)
		if chapterInVolume <= 0 {
			chapterInVolume = seqGlobal - volumeStart + 1
		}
		globalChapter := volumeStart + chapterInVolume - 1
		if globalChapter < batchStartGlobal || globalChapter > batchEndGlobal {
			seqGlobal++
			continue
		}
		foreshadowAction := firstNonBlankString(pickText(item, "foreshadowAction", "foreshadow_action"))
		if foreshadowAction == "" {
			foreshadowAction = "NONE"
		}
		direction := buildDirectionFromOutlineMap(item)
		record := map[string]any{
			"novel_id":              pickCompatInt64(volume["novel_id"], 0),
			"volume_id":             volumeID,
			"volume_number":         pickCompatInt(volume["volume_number"], 0),
			"chapter_in_volume":     chapterInVolume,
			"global_chapter_number": globalChapter,
			"direction":             direction,
			"key_plot_points":       resolveOutlineKeyPlotPoints(firstNonNil(item, "keyPlotPoints", "key_plot_points"), direction),
			"emotional_tone":        nil,
			"foreshadow_action":     foreshadowAction,
			"foreshadow_detail":     toJSONOrNil(firstNonNil(item, "foreshadowDetail", "foreshadow_detail")),
			"subplot":               nil,
			"antagonism":            nil,
			"status":                "PENDING",
			"updated_at":            time.Now(),
		}
		var existingID int64
		_ = h.services.DB.Raw(`SELECT id FROM volume_chapter_outlines WHERE volume_id = ? AND chapter_in_volume = ? LIMIT 1`, volumeID, chapterInVolume).Scan(&existingID).Error
		if existingID > 0 {
			if err := h.services.DB.Table("volume_chapter_outlines").Where("id = ?", existingID).Updates(record).Error; err != nil {
				return nil, err
			}
			record["id"] = existingID
		} else {
			record["created_at"] = time.Now()
			createdID, err := createWithLastInsertID(h.services, "volume_chapter_outlines", record)
			if err != nil {
				return nil, err
			}
			existingID = createdID
			record["id"] = existingID
		}
		saved = append(saved, record)
		seqGlobal++
	}
	return saved, nil
}

func blockWithTitle(title, content string) string {
	content = strings.TrimSpace(content)
	if content == "" {
		return ""
	}
	return title + "\n" + content + "\n\n"
}

func (h *VolumeHandler) volumeChapterOutlineRows(volumeID int64) []map[string]any {
	rows := make([]map[string]any, 0)
	if volumeID <= 0 || !h.services.Schema.TableExists("volume_chapter_outlines") {
		return rows
	}
	_ = h.services.DB.Raw(`
		SELECT *
		FROM volume_chapter_outlines
		WHERE volume_id = ?
		ORDER BY COALESCE(chapter_in_volume, 0) ASC, id ASC
	`, volumeID).Scan(&rows).Error
	return rows
}

func (h *VolumeHandler) volumeWrittenChapterRows(volume map[string]any) []map[string]any {
	rows := make([]map[string]any, 0)
	if !h.services.Schema.TableExists("chapters") {
		return rows
	}
	novelID := pickCompatInt64(volume["novel_id"], 0)
	if novelID <= 0 {
		return rows
	}
	start := pickCompatInt(volume["chapter_start"], 0)
	end := pickCompatInt(volume["chapter_end"], 0)
	where := []string{"novel_id = ?", "COALESCE(content, '') <> ''"}
	args := []any{novelID}
	if start > 0 {
		where = append(where, "chapter_number >= ?")
		args = append(args, start)
	}
	if end >= start && end > 0 {
		where = append(where, "chapter_number <= ?")
		args = append(args, end)
	}
	_ = h.services.DB.Raw(`
		SELECT id, novel_id, title, chapter_number, content
		FROM chapters
		WHERE `+strings.Join(where, " AND ")+`
		ORDER BY chapter_number ASC, id ASC
	`, args...).Scan(&rows).Error
	return rows
}

func (h *VolumeHandler) volumeProfilesContext(volumeID int64) string {
	if volumeID <= 0 || !h.services.Schema.TableExists("volume_character_profiles") {
		return ""
	}
	rows := make([]map[string]any, 0)
	_ = h.services.DB.Raw(`
		SELECT character_name, summary, COALESCE(description, '') AS description
		FROM volume_character_profiles
		WHERE volume_id = ?
		ORDER BY id ASC
	`, volumeID).Scan(&rows).Error
	var builder strings.Builder
	for _, row := range rows {
		name := strings.TrimSpace(asString(row["character_name"]))
		if name == "" {
			continue
		}
		builder.WriteString("【")
		builder.WriteString(name)
		builder.WriteString("】\n")
		if desc := strings.TrimSpace(asString(row["description"])); desc != "" {
			builder.WriteString(desc)
			builder.WriteString("\n\n")
		} else if summary := strings.TrimSpace(asString(row["summary"])); summary != "" {
			builder.WriteString(summary)
			builder.WriteString("\n\n")
		}
	}
	return strings.TrimSpace(builder.String())
}

func (h *VolumeHandler) volumeProfilesContextWithFallback(volumeID, novelID int64) string {
	res := h.volumeProfilesContext(volumeID)
	if strings.TrimSpace(res) != "" {
		return res
	}
	if novelID <= 0 || h.services.Schema == nil || !h.services.Schema.TableExists("novel_character_archives") {
		return ""
	}
	var archives []map[string]any
	_ = h.services.DB.Raw(`
		SELECT character_name, COALESCE(summary, '') AS summary, COALESCE(description, '') AS description, COALESCE(current_state, '') AS current_state
		FROM novel_character_archives
		WHERE novel_id = ? AND is_active = 1
		ORDER BY id ASC
	`, novelID).Scan(&archives).Error
	if len(archives) == 0 {
		return ""
	}
	var builder strings.Builder
	builder.WriteString("（前卷传承的活跃角色档案，供本卷继承身份并演变状态）：\n")
	for _, row := range archives {
		name := strings.TrimSpace(asString(row["character_name"]))
		if name == "" {
			continue
		}
		builder.WriteString("【")
		builder.WriteString(name)
		builder.WriteString("】")
		if state := strings.TrimSpace(asString(row["current_state"])); state != "" {
			builder.WriteString(" [当前状态: ")
			builder.WriteString(state)
			builder.WriteString("]")
		}
		builder.WriteString("\n")
		if desc := strings.TrimSpace(asString(row["description"])); desc != "" {
			builder.WriteString(desc)
			builder.WriteString("\n\n")
		} else if summary := strings.TrimSpace(asString(row["summary"])); summary != "" {
			builder.WriteString(summary)
			builder.WriteString("\n\n")
		}
	}
	return strings.TrimSpace(builder.String())
}

func appendProfileLine(builder *strings.Builder, label string, value any) {
	text := strings.TrimSpace(asString(value))
	if text == "" {
		return
	}
	builder.WriteString(label)
	builder.WriteString("：")
	builder.WriteString(text)
	builder.WriteString("\n")
}

func (h *VolumeHandler) previousOutlinesContext(novelID int64, outlines []map[string]any, batchStartInVolume, batchStartGlobal int) string {
	eligible := make([]map[string]any, 0, len(outlines))
	for _, row := range outlines {
		civ := pickCompatInt(row["chapter_in_volume"], 0)
		if civ > 0 && civ < batchStartInVolume {
			eligible = append(eligible, row)
		}
	}
	sort.SliceStable(eligible, func(i, j int) bool {
		return pickCompatInt(eligible[i]["chapter_in_volume"], 0) < pickCompatInt(eligible[j]["chapter_in_volume"], 0)
	})

	// When current volume has few or no prior outlines (e.g. first batch of volume 2+),
	// supplement with prior global chapter outlines across volumes for continuous context.
	if len(eligible) < 5 && novelID > 0 && batchStartGlobal > 1 && h.services != nil && h.services.DB != nil && h.services.Schema != nil && h.services.Schema.TableExists("volume_chapter_outlines") {
		needed := 10 - len(eligible)
		extraRows := make([]map[string]any, 0, needed)
		if h.services.Schema.ColumnExists("volume_chapter_outlines", "global_chapter_number") {
			_ = h.services.DB.Raw(`
				SELECT vco.*
				FROM volume_chapter_outlines vco
				JOIN novel_volumes nv ON nv.id = vco.volume_id
				WHERE nv.novel_id = ? AND vco.global_chapter_number < ?
				ORDER BY vco.global_chapter_number DESC
				LIMIT ?
			`, novelID, batchStartGlobal, needed).Scan(&extraRows).Error
		}
		if len(extraRows) > 0 {
			for i, j := 0, len(extraRows)-1; i < j; i, j = i+1, j-1 {
				extraRows[i], extraRows[j] = extraRows[j], extraRows[i]
			}
			existingGlobals := make(map[int]bool, len(eligible))
			for _, row := range eligible {
				existingGlobals[pickCompatInt(row["global_chapter_number"], 0)] = true
			}
			combined := make([]map[string]any, 0, len(extraRows)+len(eligible))
			for _, row := range extraRows {
				gn := pickCompatInt(row["global_chapter_number"], 0)
				if !existingGlobals[gn] {
					combined = append(combined, row)
				}
			}
			combined = append(combined, eligible...)
			eligible = combined
		}
	}

	if len(eligible) == 0 {
		return ""
	}
	// Preserve enough recent planning history for cross-chapter continuity.
	// Each outline is bounded independently in outlinePreview; no other chapter
	// outline prompt context is shortened here.
	if len(eligible) > 15 {
		eligible = eligible[len(eligible)-15:]
	}
	var builder strings.Builder
	for _, row := range eligible {
		preview := strings.TrimSpace(outlinePreview(row))
		if preview == "" {
			continue
		}
		civ := pickCompatInt(row["chapter_in_volume"], 0)
		gn := pickCompatInt(row["global_chapter_number"], 0)
		if gn > 0 {
			builder.WriteString(fmt.Sprintf("第 %d 章（卷内第 %d 章）：", gn, civ))
		} else {
			builder.WriteString("卷内第 ")
			builder.WriteString(strconv.Itoa(civ))
			builder.WriteString(" 章：")
		}
		builder.WriteString(preview)
		builder.WriteString("\n")
	}
	return builder.String()
}

func outlinePreview(row map[string]any) string {
	preview := firstNonBlankString(asString(row["direction"]), asString(row["key_plot_points"]))
	preview = strings.Join(strings.Fields(preview), " ")
	return truncateRunes(preview, 1500)
}

func (h *VolumeHandler) previousChapterContext(novelID int64, batchStartGlobal int) string {
	if novelID <= 0 || batchStartGlobal <= 1 || !h.services.Schema.TableExists("chapters") {
		return ""
	}
	row := map[string]any{}
	_ = h.services.DB.Raw(`
		SELECT id, novel_id, title, chapter_number, content
		FROM chapters
		WHERE novel_id = ? AND chapter_number < ? AND COALESCE(content, '') <> ''
		ORDER BY chapter_number DESC, id DESC
		LIMIT 1
	`, novelID, batchStartGlobal).Scan(&row).Error
	if len(row) == 0 {
		return ""
	}
	var builder strings.Builder
	builder.WriteString("【全局章节号】")
	builder.WriteString(strconv.Itoa(pickCompatInt(row["chapter_number"], 0)))
	builder.WriteString("\n【章节标题】")
	builder.WriteString(asString(row["title"]))
	builder.WriteString("\n【正文】\n")
	builder.WriteString(strings.TrimSpace(asString(row["content"])))
	builder.WriteString("\n")
	return builder.String()
}

func (h *VolumeHandler) generateVolumeCharacterProfilesAI(c *gin.Context, volumeID int64, payload map[string]any) (map[string]any, error) {
	return h.generateVolumeCharacterProfilesForVolume(c.Request.Context(), middleware.CurrentUserID(c), volumeID, payload)
}

func (h *VolumeHandler) generateVolumeCharacterProfilesForVolume(ctx context.Context, userID, volumeID int64, payload map[string]any) (map[string]any, error) {
	volume, novel, outline, err := h.volumeGenerationContext(volumeID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(asString(payload["existingProfiles"])) == "" {
		payload = copyMap(payload)
		novelID := pickCompatInt64(volume["novel_id"], 0)
		payload["existingProfiles"] = h.volumeProfilesContextWithFallback(volumeID, novelID)
	}
	messages := buildVolumeProfilesMessages(h.services, novel, volume, outline, payload)
	result, err := h.services.AI.CallMessagesWithConfig(ctx, userID, messages, requestedModel(payload), aiRequestConfig(payload), optionalInt(payload["maxTokens"]), optionalFloat(payload["temperature"]), "volume_character_profiles")
	if err != nil {
		return nil, err
	}
	items := parseVolumeCharacterProfileItems(result.Content)
	if len(items) == 0 {
		if boolFromPayload(payload, "appendOnly", "append_only", "newOnly", "new_only") {
			return map[string]any{"volumeId": volumeID, "count": 0, "profiles": []map[string]any{}}, nil
		}
		return nil, fmt.Errorf("AI returned empty character profiles")
	}
	saved := make([]map[string]any, 0, len(items))
	for _, raw := range items {
		item, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		name := pickText(item, "name", "character_name", "characterName", "姓名", "角色名", "角色名称")
		if strings.TrimSpace(name) == "" {
			continue
		}
		summary := pickText(item, "summary", "摘要")
		description := pickText(item, "description", "描述")
		if description == "" {
			description = pickText(item, "current_persona", "currentPersona")
		}
		record := map[string]any{
			"novel_id":       pickCompatInt64(volume["novel_id"], 0),
			"volume_id":      volumeID,
			"volume_number":  pickCompatInt(volume["volume_number"], 0),
			"character_name": name,
			"name":           name,
			"summary":        summary,
			"description":    description,
			"updated_at":     time.Now(),
		}
		var existingID int64
		_ = h.services.DB.Raw(`SELECT id FROM volume_character_profiles WHERE volume_id = ? AND character_name = ? LIMIT 1`, volumeID, name).Scan(&existingID).Error
		if existingID > 0 {
			if boolFromPayload(payload, "appendOnly", "append_only", "newOnly", "new_only") {
				continue
			}
			_ = h.services.DB.Table("volume_character_profiles").Where("id = ?", existingID).Updates(record).Error
			record["id"] = existingID
		} else {
			record["created_at"] = time.Now()
			createdID, err := createWithLastInsertID(h.services, "volume_character_profiles", record)
			if err != nil {
				return nil, err
			}
			existingID = createdID
			record["id"] = existingID
		}
		saved = append(saved, record)
	}
	if len(saved) == 0 {
		if boolFromPayload(payload, "appendOnly", "append_only", "newOnly", "new_only") {
			return map[string]any{"volumeId": volumeID, "count": 0, "profiles": []map[string]any{}}, nil
		}
		return nil, fmt.Errorf("本卷人设生成为空，请重试")
	}
	if !boolFromPayload(payload, "appendOnly", "append_only", "newOnly", "new_only") {
		savedIDs := make([]int64, 0, len(saved))
		for _, s := range saved {
			if id := pickCompatInt64(s["id"], 0); id > 0 {
				savedIDs = append(savedIDs, id)
			}
		}
		if len(savedIDs) > 0 {
			_ = h.services.DB.Table("volume_character_profiles").Where("volume_id = ? AND id NOT IN ?", volumeID, savedIDs).Delete(nil).Error
		}
	}
	return map[string]any{"volumeId": volumeID, "count": len(saved), "profiles": saved}, nil
}

func parseVolumeCharacterProfileItems(content string) []any {
	if strings.TrimSpace(content) == "" {
		return []any{}
	}
	if objectContent := extractJSONObjectContent(content); objectContent != "" {
		var envelope map[string]any
		if json.Unmarshal([]byte(cleanJSONQuotes(objectContent)), &envelope) == nil {
			for _, key := range []string{"characters", "profiles", "items", "data", "result"} {
				if items, ok := envelope[key].([]any); ok && len(items) > 0 {
					return items
				}
			}
		}
	}
	if jsonText, err := extractPureJSONArray(content); err == nil {
		jsonText = cleanJSONQuotes(jsonText)
		var items []any
		if json.Unmarshal([]byte(jsonText), &items) == nil && len(items) > 0 {
			return items
		}
	}
	return parseAIJSONArrayFromKeys(content,
		"profiles",
		"characters",
		"items",
		"data",
		"result",
		"list",
		"character_profiles",
		"characterProfiles",
		"volume_character_profiles",
		"volumeCharacterProfiles",
		"本卷人设卡",
		"人设卡",
		"角色人设",
		"角色列表",
		"人物列表",
	)
}

func (h *VolumeHandler) volumeGenerationContext(volumeID int64) (map[string]any, map[string]any, map[string]any, error) {
	volume := map[string]any{}
	_ = h.services.DB.Raw(`SELECT * FROM novel_volumes WHERE id = ?`, volumeID).Scan(&volume).Error
	if len(volume) == 0 {
		return nil, nil, nil, fmt.Errorf("卷不存在: %d", volumeID)
	}
	novel := map[string]any{}
	_ = h.services.DB.Raw(`SELECT * FROM novels WHERE id = ?`, volume["novel_id"]).Scan(&novel).Error
	if len(novel) == 0 {
		return nil, nil, nil, fmt.Errorf("小说不存在: %v", volume["novel_id"])
	}
	outline := map[string]any{}
	_ = h.services.DB.Raw(`
		SELECT *
		FROM novel_outlines
		WHERE novel_id = ? AND status = 'CONFIRMED'
		ORDER BY id DESC
		LIMIT 1
	`, volume["novel_id"]).Scan(&outline).Error
	if len(outline) == 0 && strings.TrimSpace(asString(novel["outline"])) != "" {
		outline = map[string]any{"plot_structure": novel["outline"]}
	}
	if strings.TrimSpace(asString(outline["plot_structure"])) == "" {
		// Existing foundation-only novels remain readable while all new flows use
		// the confirmed full outline above.
		if legacyFoundation := foundationContext(h.services.DB, pickCompatInt64(volume["novel_id"], 0)); strings.TrimSpace(legacyFoundation) != "" {
			outline = map[string]any{"plot_structure": legacyFoundation}
		} else {
			return nil, nil, nil, fmt.Errorf("请先生成并确认全书大纲")
		}
	}
	return volume, novel, outline, nil
}

func (h *VolumeHandler) nextChapterInVolume(volume map[string]any, regenerate bool) int {
	volumeID := pickCompatInt64(volume["id"], 0)
	volumeStart := pickCompatInt(volume["chapter_start"], 1)
	if volumeStart <= 0 {
		volumeStart = 1
	}
	lastOutline := 0
	if !regenerate {
		_ = h.services.DB.Raw(`SELECT COALESCE(MAX(chapter_in_volume), 0) FROM volume_chapter_outlines WHERE volume_id = ?`, volumeID).Scan(&lastOutline).Error
	}
	lastWritten := 0
	rows := make([]map[string]any, 0)
	where := "novel_id = ? AND chapter_number >= ? AND COALESCE(content, '') <> ''"
	args := []any{volume["novel_id"], volumeStart}
	if volumeEnd := pickCompatInt(volume["chapter_end"], 0); volumeEnd >= volumeStart {
		where += " AND chapter_number <= ?"
		args = append(args, volumeEnd)
	}
	_ = h.services.DB.Raw(`
		SELECT chapter_number
		FROM chapters
		WHERE `+where,
		args...).Scan(&rows).Error
	for _, row := range rows {
		civ := pickCompatInt(row["chapter_number"], 0) - volumeStart + 1
		if civ > lastWritten {
			lastWritten = civ
		}
	}
	if lastWritten > lastOutline {
		return lastWritten + 1
	}
	return lastOutline + 1
}

func (h *VolumeHandler) totalChaptersInVolume(volume map[string]any) int {
	start := pickCompatInt(volume["chapter_start"], 0)
	end := pickCompatInt(volume["chapter_end"], 0)
	if start > 0 && end >= start {
		return end - start + 1
	}
	return 0
}

func buildVolumeProfilesMessages(services *service.Services, novel, volume, outline, payload map[string]any) []service.AIMessage {
	requirement := firstPayloadText(payload, "userRequirement", "requirement", "instructions")
	existingProfiles := strings.TrimSpace(asString(payload["existingProfiles"]))
	if existingProfiles == "" {
		existingProfiles = "暂无"
	}
	fullOutlineContent := firstNonBlankString(asString(outline["plot_structure"]), asString(outline["outline"]))
	task := "【本次任务】\n生成本卷完整人设。只保留本卷高频出场、会持续影响剧情推进的角色；已有同名角色可按本卷阶段更新。"
	if boolFromPayload(payload, "appendOnly", "append_only", "newOnly", "new_only") {
		appendCount := pickCompatInt(firstNonNil(payload, "appendCount", "append_count"), 3)
		if appendCount < 1 {
			appendCount = 1
		}
		if appendCount > 8 {
			appendCount = 8
		}
		task = fmt.Sprintf("【本次任务】\n仅新增当前本卷确实需要、但【已有本卷人设】中不存在的角色。不要改写已有角色；请新增 %d 个。若本卷没有足够合理的新角色，可以少于该数量或直接返回 []。", appendCount)
	}
	// Volume-planning character generation and AI append use the same managed
	// foundation character archive contract.
	template := managedPromptContent(services, "foundation.characters.v1")
	if template == "" {
		template = `你是商业长篇小说人物总策划。请根据当前卷蓝图，严格只生成 3~4 个本卷骨架核心角色（主角、核心敌对、核心软肋、关键领路人），边缘配角留给后续细纲涌现。只输出严格 JSON 对象 {"characters": [{"name": "角色名", "summary": "一句话定位与功能", "description": "【定位与身份】...\n【生态职能】...\n【死穴与执念】...\n【读者期待兑现】...\n【弹性退出通道与遗产】...\n【认知反差】..."}]}，不要输出 Markdown、解释或代码块。`
	}
	// The managed template is the instruction message; runtime context is sent
	// separately, so remove template placeholders instead of exposing them.
	template = strings.TrimSpace(renderPromptTemplate(template, map[string]any{}))
	return appendVolumeProfileContextMessages(
		[]service.AIMessage{
			{Role: "system", Content: template},
			{Role: "user", Content: task},
		},
		fullOutlineContent,
		"",
		asString(volume["content_outline"]),
		existingProfiles,
		requirement,
	)
}

func appendVolumeProfileContextMessages(messages []service.AIMessage, outline, highlights, volumeOutline, existingProfiles, requirement string) []service.AIMessage {
	messages = appendVolumeContextMessage(messages, "【全书大纲】", outline)
	messages = appendVolumeContextMessage(messages, "【看点预测】", highlights)
	messages = appendVolumeContextMessage(messages, "【本卷蓝图】", volumeOutline)
	messages = appendVolumeContextMessage(messages, "【已有本卷人设】", existingProfiles)
	return appendVolumeContextMessage(messages, "【用户额外要求】", requirement)
}

func boolFromPayload(payload map[string]any, keys ...string) bool {
	for _, key := range keys {
		if value, ok := payload[key]; ok {
			return boolFromAny(value)
		}
	}
	return false
}

func firstNonNil(row map[string]any, keys ...string) any {
	for _, key := range keys {
		if value, ok := row[key]; ok && value != nil {
			return value
		}
	}
	return nil
}

func pickText(row map[string]any, keys ...string) string {
	for _, key := range keys {
		if text := strings.TrimSpace(jsonOrText(row[key])); text != "" && text != "null" && text != "[]" && text != "{}" {
			return text
		}
	}
	return ""
}

func parseNextBatchJsonOutlines(raw string, batchStartInVolume, batchEndInVolume int) ([]map[string]any, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, errors.New("AI returned empty outline json")
	}
	jsonText, err := extractPureJSONArray(raw)
	if err != nil {
		return nil, err
	}
	jsonText = cleanJSONQuotes(jsonText)
	var parsed []map[string]any
	if err := json.Unmarshal([]byte(jsonText), &parsed); err != nil {
		preview := jsonText
		if len([]rune(preview)) > 800 {
			preview = string([]rune(preview)[:800])
		}
		return nil, fmt.Errorf("AI returned invalid outline json: %w; JSON preview: %s", err, preview)
	}
	if len(parsed) == 0 {
		return nil, errors.New("AI returned empty outline array")
	}
	expectedCount := batchEndInVolume - batchStartInVolume + 1
	normalizedByChapter := make(map[int]map[string]any, expectedCount)
	for i, item := range parsed {
		if item == nil {
			continue
		}
		fallbackChapterInVolume := batchStartInVolume + i
		normalized, err := normalizeNextBatchOutline(item, fallbackChapterInVolume)
		if err != nil {
			return nil, err
		}
		chapterInVolume := parseOutlineChapterInVolume(normalized)
		if chapterInVolume <= 0 {
			return nil, fmt.Errorf("Outline item missing chapterInVolume around batch chapter %d", fallbackChapterInVolume)
		}
		if chapterInVolume < batchStartInVolume || chapterInVolume > batchEndInVolume {
			return nil, fmt.Errorf("Outline item chapterInVolume out of range: %d (expected %d-%d)", chapterInVolume, batchStartInVolume, batchEndInVolume)
		}
		if _, exists := normalizedByChapter[chapterInVolume]; exists {
			return nil, fmt.Errorf("Duplicate outline chapterInVolume: %d", chapterInVolume)
		}
		normalizedByChapter[chapterInVolume] = normalized
	}
	if len(normalizedByChapter) != expectedCount {
		missing := make([]string, 0)
		for civ := batchStartInVolume; civ <= batchEndInVolume; civ++ {
			if _, ok := normalizedByChapter[civ]; !ok {
				missing = append(missing, strconv.Itoa(civ))
			}
		}
		return nil, fmt.Errorf("Outline json missing chapters [%s] (expected %d-%d)", strings.Join(missing, ","), batchStartInVolume, batchEndInVolume)
	}
	outlines := make([]map[string]any, 0, expectedCount)
	for civ := batchStartInVolume; civ <= batchEndInVolume; civ++ {
		outlines = append(outlines, normalizedByChapter[civ])
	}
	return outlines, nil
}

func normalizeNextBatchOutline(item map[string]any, fallbackChapterInVolume int) (map[string]any, error) {
	chapterInVolume := parseOutlineChapterInVolume(item)
	if chapterInVolume <= 0 {
		chapterInVolume = fallbackChapterInVolume
	}
	content := firstNonBlankString(
		pickText(item, "content"),
		pickText(item, "outline"),
		pickText(item, "direction"),
	)
	if content != "" {
		return map[string]any{
			"chapterInVolume":  chapterInVolume,
			"direction":        strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(content, "\r\n", "\n"), "\r", "\n")),
			"keyPlotPoints":    nil,
			"foreshadowAction": "NONE",
			"foreshadowDetail": nil,
		}, nil
	}
	title := normalizeChapterTitle(firstNonBlankString(
		pickText(item, "title"),
		pickText(item, "chapterTitle"),
		pickText(item, "chapter_title"),
	))
	if title == "" {
		return nil, fmt.Errorf("Outline chapter %d missing title", chapterInVolume)
	}
	mainCharacters := readStringList(firstNonNil(item, "mainCharacters", "majorCharacters"))
	if len(mainCharacters) == 0 {
		return nil, fmt.Errorf("Outline chapter %d missing mainCharacters", chapterInVolume)
	}
	unitPurpose := firstNonBlankString(
		pickText(item, "unitPurpose"),
		pickText(item, "chapterPurpose"),
		pickText(item, "purpose"),
	)
	if unitPurpose == "" {
		return nil, fmt.Errorf("Outline chapter %d missing unitPurpose", chapterInVolume)
	}
	plotPoints := readStringList(firstNonNil(item, "plotPoints", "keyPlotPoints", "key_plot_points"))
	cleanedPlotPoints := make([]string, 0, len(plotPoints))
	for _, plotPoint := range plotPoints {
		if cleaned := cleanPlotPointText(plotPoint); cleaned != "" {
			cleanedPlotPoints = append(cleanedPlotPoints, cleaned)
		}
	}
	if len(cleanedPlotPoints) != 5 {
		return nil, fmt.Errorf("Outline chapter %d plotPoints count must be 5, actual: %d", chapterInVolume, len(cleanedPlotPoints))
	}
	return map[string]any{
		"chapterInVolume":  chapterInVolume,
		"title":            title,
		"mainCharacters":   mainCharacters,
		"unitPurpose":      unitPurpose,
		"keyPlotPoints":    cleanedPlotPoints,
		"direction":        buildStructuredOutlineText(chapterInVolume, title, mainCharacters, unitPurpose, cleanedPlotPoints),
		"foreshadowAction": "NONE",
		"foreshadowDetail": nil,
	}, nil
}

func parseOutlineChapterInVolume(item map[string]any) int {
	return pickCompatInt(firstNonNil(item, "chapter_in_volume", "chapterInVolume"), 0)
}

func buildDirectionFromOutlineMap(item map[string]any) string {
	if direction := pickText(item, "direction"); direction != "" {
		return direction
	}
	title := normalizeChapterTitle(firstNonBlankString(pickText(item, "title"), pickText(item, "chapterTitle"), pickText(item, "chapter_title")))
	mainCharacters := readStringList(firstNonNil(item, "mainCharacters", "majorCharacters"))
	unitPurpose := firstNonBlankString(pickText(item, "unitPurpose"), pickText(item, "chapterPurpose"), pickText(item, "purpose"))
	plotPoints := readStringList(firstNonNil(item, "plotPoints", "keyPlotPoints", "key_plot_points"))
	if title != "" || len(mainCharacters) > 0 || unitPurpose != "" || len(plotPoints) > 0 {
		return buildStructuredOutlineText(parseOutlineChapterInVolume(item), title, mainCharacters, unitPurpose, plotPoints)
	}
	hardConstraints := readStringList(item["hard_constraints"])
	if len(hardConstraints) > 0 {
		return strings.Join(hardConstraints, "；")
	}
	return ""
}

func buildStructuredOutlineText(chapterInVolume int, title string, mainCharacters []string, unitPurpose string, plotPoints []string) string {
	lines := make([]string, 0, 4+len(plotPoints))
	if strings.TrimSpace(title) != "" {
		if chapterInVolume > 0 {
			lines = append(lines, fmt.Sprintf("第%d章：%s", chapterInVolume, title))
		} else {
			lines = append(lines, title)
		}
	}
	if len(mainCharacters) > 0 {
		lines = append(lines, "主要出场人物："+strings.Join(mainCharacters, "、"))
	}
	if strings.TrimSpace(unitPurpose) != "" {
		lines = append(lines, "单元内作用："+unitPurpose)
	}
	if len(plotPoints) > 0 {
		lines = append(lines, "情节：")
		for i, plotPoint := range plotPoints {
			lines = append(lines, fmt.Sprintf("（%d）%s", i+1, cleanPlotPointText(plotPoint)))
		}
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func normalizeChapterTitle(title string) string {
	normalized := strings.TrimSpace(title)
	if normalized == "" {
		return ""
	}
	re := regexp.MustCompile(`^第\s*[0-9零〇一二三四五六七八九十百两]+\s*章\s*[：:]?\s*`)
	return strings.TrimSpace(re.ReplaceAllString(normalized, ""))
}

func cleanPlotPointText(text string) string {
	normalized := strings.TrimSpace(text)
	if normalized == "" {
		return ""
	}
	re := regexp.MustCompile(`^[（(]?[0-9一二三四五六七八九十]+[)）.、]\s*`)
	return strings.TrimSpace(re.ReplaceAllString(normalized, ""))
}

func readStringList(raw any) []string {
	result := make([]string, 0)
	appendStringList(&result, raw)
	return result
}

func appendStringList(result *[]string, raw any) {
	switch typed := raw.(type) {
	case nil:
		return
	case []any:
		for _, item := range typed {
			appendStringList(result, item)
		}
	case []string:
		for _, item := range typed {
			addNormalizedString(result, item)
		}
	case map[string]any:
		addNormalizedString(result, firstNonBlankString(
			pickText(typed, "content"),
			pickText(typed, "text"),
			pickText(typed, "direction"),
			pickText(typed, "title"),
			pickText(typed, "name"),
		))
	case string:
		text := strings.TrimSpace(typed)
		if text == "" {
			return
		}
		if strings.HasPrefix(text, "[") || strings.HasPrefix(text, "{") || strings.HasPrefix(text, `"`) {
			var parsed any
			if json.Unmarshal([]byte(sanitizeAIJSONText(text)), &parsed) == nil {
				before := len(*result)
				appendStringList(result, parsed)
				if len(*result) > before {
					return
				}
			}
		}
		normalized := strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
		lines := strings.Split(normalized, "\n")
		if len(lines) > 1 {
			for _, line := range lines {
				addNormalizedString(result, line)
			}
			return
		}
		addNormalizedString(result, normalized)
	default:
		addNormalizedString(result, fmt.Sprint(raw))
	}
}

func addNormalizedString(result *[]string, text string) {
	if normalized := strings.TrimSpace(text); normalized != "" {
		*result = append(*result, normalized)
	}
}

func extractPureJSONArray(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	lower := strings.ToLower(trimmed)
	if fence := strings.Index(lower, "```json"); fence >= 0 {
		end := strings.Index(trimmed[fence+7:], "```")
		if end >= 0 {
			trimmed = strings.TrimSpace(trimmed[fence+7 : fence+7+end])
		} else {
			trimmed = strings.TrimSpace(trimmed[fence+7:])
		}
	}
	trimmed = cleanMarkdownFormatting(trimmed)
	start := strings.Index(trimmed, "[")
	if start >= 0 {
		depth := 0
		inString := false
		prev := rune(0)
		runes := []rune(trimmed)
		for i := start; i < len(runes); i++ {
			c := runes[i]
			if c == '"' && prev != '\\' {
				inString = !inString
			}
			if !inString {
				if c == '[' {
					depth++
				} else if c == ']' {
					depth--
					if depth == 0 {
						return string(runes[start : i+1]), nil
					}
				}
			}
			prev = c
		}
		if depth > 0 {
			return "", fmt.Errorf("JSON数组不完整（未找到匹配的']'），可能是AI返回被截断，原文长度:%d", len([]rune(raw)))
		}
	}
	preview := trimmed
	if len([]rune(preview)) > 800 {
		preview = string([]rune(preview)[:800])
	}
	return preview, nil
}

func cleanMarkdownFormatting(text string) string {
	text = regexp.MustCompile(`\*\*([^*]+)\*\*`).ReplaceAllString(text, "$1")
	text = regexp.MustCompile(`__([^_]+)__`).ReplaceAllString(text, "$1")
	text = regexp.MustCompile(`~~([^~]+)~~`).ReplaceAllString(text, "$1")
	return text
}

func cleanJSONQuotes(jsonText string) string {
	var b strings.Builder
	b.Grow(len(jsonText) + 100)
	inString := false
	prev := rune(0)
	for _, c := range jsonText {
		if c == '"' && prev != '\\' {
			inString = !inString
			b.WriteRune(c)
		} else if c == '“' || c == '”' {
			if inString {
				b.WriteString(`\"`)
			} else {
				b.WriteRune('"')
			}
		} else if c == '＂' {
			if inString {
				b.WriteString(`\"`)
			} else {
				b.WriteRune('"')
			}
		} else if c == '‘' || c == '’' {
			b.WriteRune('\'')
		} else {
			b.WriteRune(c)
		}
		prev = c
	}
	return b.String()
}

func resolveOutlineKeyPlotPoints(raw any, direction string) any {
	if normalized := normalizeJSONText(raw); normalized != nil {
		return normalized
	}
	return normalizeJSONText(direction)
}

func normalizeJSONText(value any) any {
	switch typed := value.(type) {
	case nil:
		return nil
	case string:
		text := strings.TrimSpace(typed)
		if text == "" {
			return nil
		}
		if json.Valid([]byte(text)) && (strings.HasPrefix(text, "{") || strings.HasPrefix(text, "[") || strings.HasPrefix(text, `"`)) {
			return text
		}
		return toJSONOrNil(text)
	default:
		return toJSONOrNil(value)
	}
}

func toJSONOrNil(value any) any {
	if value == nil {
		return nil
	}
	if text, ok := value.(string); ok && strings.TrimSpace(text) == "" {
		return nil
	}
	data, err := json.Marshal(value)
	if err != nil {
		return nil
	}
	return string(data)
}

func jsonOrText(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return typed
	default:
		data, err := json.Marshal(typed)
		if err != nil {
			return asString(value)
		}
		return string(data)
	}
}

func jsonColumnValue(value any) any {
	switch typed := value.(type) {
	case nil:
		return nil
	case string:
		text := strings.TrimSpace(typed)
		if text == "" {
			return nil
		}
		if json.Valid([]byte(text)) && (strings.HasPrefix(text, "{") || strings.HasPrefix(text, "[")) {
			return text
		}
		data, err := json.Marshal(map[string]string{"content": text})
		if err != nil {
			return nil
		}
		return string(data)
	default:
		data, err := json.Marshal(typed)
		if err != nil || !json.Valid(data) {
			return nil
		}
		return string(data)
	}
}
