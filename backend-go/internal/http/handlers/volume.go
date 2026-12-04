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
	"gorm.io/gorm/clause"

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

func (h *VolumeHandler) DeleteChapterOutline(c *gin.Context) {
	outlineID, err := strconv.ParseInt(c.Param("outlineId"), 10, 64)
	if err != nil || outlineID <= 0 {
		response.Error(c, http.StatusBadRequest, "章纲ID无效")
		return
	}
	if !requireChapterOutlineOwner(c, h.services, outlineID) {
		return
	}
	if err := h.services.Volume.DeleteChapterOutline(outlineID); err != nil {
		if errors.Is(err, service.ErrDeleteWrittenChapterOutline) {
			response.Error(c, http.StatusConflict, err.Error())
			return
		}
		response.Error(c, http.StatusInternalServerError, "删除章纲失败: "+err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "outlineId": outlineID})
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
	count := pickCompatInt(payload["count"], 5)
	if regenerate && requestedStart > 0 && requestedEnd >= requestedStart {
		count = requestedEnd - requestedStart + 1
	}
	if count <= 0 {
		count = 5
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
	if asString(volume["status"]) == "COMPLETED" && startInVolume > totalInVolume {
		return map[string]any{"volumeId": volumeID, "novelId": volume["novel_id"], "message": "本卷已结束，请切换到下一卷继续生成。", "count": 0}, nil
	}
	var nextVolumeStart int
	if err := h.services.DB.Raw(`SELECT COALESCE(MIN(chapter_start), 0) FROM novel_volumes WHERE novel_id = ? AND id <> ? AND chapter_start > ?`, volume["novel_id"], volumeID, volumeStart).Scan(&nextVolumeStart).Error; err != nil {
		return nil, err
	}
	volume["has_later_volume"] = nextVolumeStart > 0
	existingOutlines := h.volumeChapterOutlineRows(volumeID)
	var existingChapters []int
	if !regenerate {
		for _, item := range existingOutlines {
			existingChapters = append(existingChapters, pickCompatInt(item["chapter_in_volume"], 0))
		}
	}
	endInVolume := chapterOutlineBatchEnd(startInVolume, count, totalInVolume, nextVolumeStart, volumeStart, existingChapters...)
	if asString(volume["status"]) == "COMPLETED" && endInVolume > totalInVolume {
		endInVolume = totalInVolume
	}
	if endInVolume < startInVolume {
		return map[string]any{"volumeId": volumeID, "novelId": volume["novel_id"], "message": "后续章节属于已有的下一卷，请切换到该卷继续生成。", "count": 0}, nil
	}
	startGlobal := volumeStart + startInVolume - 1
	endGlobal := volumeStart + endInVolume - 1
	if endGlobal > pickCompatInt(volume["chapter_end"], 0) {
		// Preview the extended endpoint for pacing; save it only with valid outlines.
		volume["chapter_end"] = endGlobal
	}
	inspirations, err := h.prepareOutlineInspirations(c, pickCompatInt64(volume["novel_id"], 0), startGlobal, payload)
	if err != nil {
		return nil, err
	}
	volume["_inspiration_snapshot"] = inspirations
	(&CompatHandler{services: h.services}).tryConsolidateLedgerBeforeOutline(c.Request.Context(), middleware.CurrentUserID(c), pickCompatInt64(volume["novel_id"], 0), startGlobal)
	if payload == nil {
		payload = map[string]any{}
	}
	payload["_userId"] = middleware.CurrentUserID(c)
	messages, err := h.buildVolumeOutlineMessages(novel, volume, outline, payload, existingOutlines, startInVolume, endInVolume, startGlobal, endGlobal)
	if err != nil {
		return nil, err
	}
	taskName := "volume_chapter_outlines_generation"
	if regenerate {
		taskName = "volume_chapter_outlines_regeneration"
	}
	var outlines []map[string]any
	var saved []map[string]any
	_, err = h.services.AI.StreamMessagesWithValidation(
		c.Request.Context(),
		middleware.CurrentUserID(c),
		messages,
		requestedModelDeep(payload),
		aiRequestConfig(payload),
		generationMaxTokens(payload),
		optionalFloat(payload["temperature"]),
		taskName,
		nil,
		func(raw string) error {
			var err error
			outlines, err = parseNextBatchJsonOutlines(raw, startInVolume, endInVolume)
			if err != nil {
				return err
			}
			if err := appendOutlineInspirationDetails(outlines); err != nil {
				return err
			}
			return validateOutlineInspirationPlans(outlines, inspirations, volumeStart, startGlobal, endGlobal)
		},
		func(tx *gorm.DB) error {
			if err := c.Request.Context().Err(); err != nil {
				return err
			}
			services := *h.services
			services.DB = tx
			writer := &VolumeHandler{services: &services}
			var err error
			saved, err = writer.persistGeneratedOutlineBatch(volume, outlines, startGlobal, endGlobal, inspirations)
			return err
		},
	)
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
		"chapterEnd":         volume["chapter_end"],
	}, nil
}

func (h *VolumeHandler) buildVolumeOutlineMessages(novel, volume, outline, payload map[string]any, existingOutlines []map[string]any, startInVolume, endInVolume, startGlobal, endGlobal int) ([]service.AIMessage, error) {
	status, err := h.services.StoryMemoryStatus(pickCompatInt64(volume["novel_id"], 0), startGlobal)
	if err != nil {
		return nil, err
	}
	if err := requireReadyStoryMemory(status); err != nil {
		return nil, err
	}
	userID := pickCompatInt64(firstNonNil(payload, "_userId"), pickCompatInt64(novel["user_id"], 0))
	systemPrompt, err := taskTemplateContentForUser(h.services, pickCompatInt64(payload["outlinePromptTemplateId"], 0), userID, "chapter_outline", "volume.chapter_outline.next_batch.json.v2")
	if err == nil && strings.TrimSpace(systemPrompt) == "" {
		err = fmt.Errorf("缺少细纲提示词，请在后台添加默认模板")
	}
	systemPrompt = strings.TrimSpace(renderPromptTemplate(systemPrompt, map[string]any{}))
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
	messages := []service.AIMessage{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: parameters},
	}
	if snapshot, ok := volume["_inspiration_snapshot"].(*inspirationOutlineSnapshot); ok {
		guidance, err := taskTemplateContent(h.services, 0, "inspiration_outline", "inspiration.outline.v1")
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(guidance) == "" {
			return nil, fmt.Errorf("请在后台配置灵感章纲采用提示词")
		}
		messages = outlineInspirationMessages(messages, snapshot, guidance)
	}
	// Transport structure must not replace the selected template's chapter
	// structure. Keep this after supplemental prompts as the final contract.
	messages[0].Content += chapterOutlineOutputContract
	return messages, nil
}

const chapterOutlineOutputContract = `

【JSON 外壳】
只返回本次指定章节范围的 JSON 数组，每章一项。每项使用 chapterInVolume（实际卷内章号，整数）和 content（本章完整细纲，可为字符串、对象或数组）。灵感采用记录使用同一项的 inspirationUses 数组，没有则为 []。
content 的字段、内容、结构和格式完全遵守所选提示词；程序不另行规定。数组外不输出说明或代码围栏，字符串中的换行按 JSON 规则转义。
`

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
	if _, usingInspirations := volume["_inspiration_snapshot"]; usingInspirations {
		var world string
		if h.services.Schema.TableExists("novel_foundations") {
			_ = h.services.DB.Table("novel_foundations").Select("world_content").Where("novel_id = ?", volume["novel_id"]).Scan(&world).Error
		}
		if strings.TrimSpace(world) == "" {
			world = fullOutline
		} // legacy novels store rules in the outline
		appendVolumeParameterSection(&builder, "【世界设定与硬约束（未来计划仅供方向参考）】", world)
	} else {
		appendVolumeParameterSection(&builder, "【全书大纲】", fullOutline)
	}
	appendVolumeParameterSection(&builder, "【当前卷蓝图】", asString(volume["content_outline"]))
	appendVolumeParameterSection(&builder, "【本卷人设卡】", profiles)
	continuity := h.volumeContinuitySnapshot(pickCompatInt64(volume["novel_id"], 0), startGlobal)
	appendVolumeParameterSection(&builder, "【剧情连续性快照】", continuity)
	if h.services.Schema.TableExists("story_memory_archives") {
		compat := &CompatHandler{services: h.services}
		appendVolumeParameterSection(&builder, "【相关历史事实与线索（不是未来计划）】", compat.storyRecallBlockExcluding(pickCompatInt64(volume["novel_id"], 0), startGlobal, asString(volume["content_outline"])+profiles+requirement, continuity))
	}
	appendVolumeParameterSection(&builder, "【前置章纲摘要】", previousOutlines)
	appendVolumeParameterSection(&builder, "【上一章真实正文】", previousChapter)
	if strings.TrimSpace(previousChapter) != "" {
		appendVolumeParameterSection(&builder, "【衔接事实优先级】", "真实正文是已发生事实的基线，具体章号以【全局章节号】为准，可能早于本批次的紧邻前章。其人物位置、时间推进、已获能力和未完成动作优先于大纲、卷蓝图、人设卡中的概括。正文之后已生成的有效前置章纲属于连续规划，须承接其推进后的落点，不得每批都退回旧正文的结尾重新设计同一段剧情。不得把已经离开的地点、已经结束的任务或未来身份当作当前现场。末章有多条场景线时，分别保留各条线的最后现场，不能把场外议事写成主角亲历；允许切回主线，但须延续该线最新状态。")
	}
	// Imported books can have their last written chapters in an earlier
	// planned volume. Preserve that handoff explicitly for the first generated
	// outline batch; ordinary novels have no imported-memory boundary and are
	// unchanged.
	if imported := (&CompatHandler{services: h.services}).importedContinuationContext(pickCompatInt64(volume["novel_id"], 0), startGlobal); strings.TrimSpace(imported) != "" {
		appendVolumeParameterSection(&builder, "【导入结尾既成事实（优先级最高）】", imported+"\n\n章纲第一章必须从导入边界后的下一章开始，不能重演导入结尾前已经解决的剧情；若当前卷蓝图与导入正文或账本冲突，以导入正文和账本为准。")
	}
	appendVolumeParameterSection(&builder, "【本次用户额外要求】", requirement)
	endingHint, finalBatch := chapterOutlineEndingHint(novel, outline, volume, startGlobal, endGlobal)
	batchPrinciples := managedPromptContent(h.services, "volume.chapter_outline.batch_principles.v1")
	if strings.TrimSpace(batchPrinciples) != "" {
		batchPrinciples = renderPromptTemplate(batchPrinciples, map[string]any{
			"batch_start_global": startGlobal,
		})
	} else {
		batchPrinciples = strings.Join([]string{
			fmt.Sprintf("1. 首章承接：本次批次的第一章（全书第 %d 章）承接紧邻前章的有效章纲或正文落点；正文较早时，沿后续已规划章纲继续推进，不能退回旧正文结尾重演。", startGlobal),
			"2. 草蛇灰线（SeedBank）：在推进主线冲突的同时，中途章节可漫不经心地随手埋下1个微小异常、未解细节或神秘物品作为线索种子（切忌生硬宣称）；亦可借机呼应推进此前埋下的伏笔种子。",
			"3. 批次接力棒（Baton）：批次最后一章细纲必须保留强烈的情绪悬念或倒计时危机，并在细纲结尾指明引向下一批次的关键抓手，实现批次间无缝接力。",
		}, "\n")
	}
	if !finalBatch {
		appendVolumeParameterSection(&builder, "【批次章纲规划原则（草蛇灰线与接力棒机制）】", batchPrinciples)
	}
	appendVolumeParameterSection(&builder, "【收尾进度】", endingHint)
	appendVolumeParameterSection(&builder, "【连续规划边界（优先于模板中的笼统承接要求）】", fmt.Sprintf("本次只规划全书第%d-%d章。已写正文和有效账本决定事实；前置章纲中尚未写出的内容仅是规划，不能冒充已发生事实，但本批须沿这些有效规划推进后的落点继续，不得重做前一批情节。若最近正文早于第%d章，不代表本批要从该正文结尾重新开局；中间缺失的规划也不能靠重演旧事件填充。分卷或提前结束不会重置剧情，旧卷蓝图未写出的高潮、结局不视为已经完成，已经解决的冲突、已获得的物品和已完成的成长不能再次安排相同过程；未完成事件须产生新的推进或后果。", startGlobal, endGlobal, startGlobal-1))
	return builder.String()
}

func (h *VolumeHandler) persistGeneratedOutlineBatch(volume map[string]any, outlines []map[string]any, startGlobal, endGlobal int, inspirationSnapshots ...*inspirationOutlineSnapshot) ([]map[string]any, error) {
	var saved []map[string]any
	err := h.services.DB.Transaction(func(tx *gorm.DB) error {
		if len(inspirationSnapshots) > 0 {
			if err := service.LockStoryNovel(tx, pickCompatInt64(volume["novel_id"], 0)); err != nil {
				return err
			}
		}
		current := map[string]any{}
		if err := tx.Table("novel_volumes").Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", volume["id"]).Take(&current).Error; err != nil {
			return err
		}
		if pickCompatInt(current["chapter_start"], 1) != pickCompatInt(volume["chapter_start"], 1) {
			return fmt.Errorf("卷章节范围已变更，请刷新后重新生成")
		}
		if asString(current["status"]) == "COMPLETED" && endGlobal > pickCompatInt(current["chapter_end"], 0) {
			return fmt.Errorf("本卷已结束，请切换到下一卷继续生成")
		}
		var nextStart int
		if err := tx.Raw(`SELECT COALESCE(MIN(chapter_start), 0) FROM novel_volumes WHERE novel_id = ? AND id <> ? AND chapter_start > ?`, volume["novel_id"], volume["id"], volume["chapter_start"]).Scan(&nextStart).Error; err != nil {
			return err
		}
		if nextStart > 0 && endGlobal >= nextStart {
			return fmt.Errorf("后续卷章节范围已变更，请刷新后重新生成")
		}
		services := *h.services
		services.DB = tx
		writer := &VolumeHandler{services: &services}
		var err error
		saved, err = writer.persistBatchOutlines(volume, outlines, startGlobal, endGlobal)
		if err != nil {
			return err
		}
		if len(saved) == 0 {
			return fmt.Errorf("AI returned no valid outlines")
		}
		actualEnd := pickCompatInt(current["chapter_end"], 0)
		for _, row := range saved {
			if chapter := pickCompatInt(row["global_chapter_number"], 0); chapter > actualEnd {
				actualEnd = chapter
			}
		}
		if actualEnd > pickCompatInt(current["chapter_end"], 0) {
			if err := tx.Table("novel_volumes").Where("id = ?", volume["id"]).Updates(map[string]any{"chapter_end": actualEnd, "updated_at": time.Now()}).Error; err != nil {
				return err
			}
		}
		volume["chapter_end"] = actualEnd
		if len(inspirationSnapshots) > 0 {
			return persistOutlineInspirations(tx, pickCompatInt64(volume["novel_id"], 0), inspirationSnapshots[0], outlines, saved, startGlobal, endGlobal)
		}
		return nil
	})
	return saved, err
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
			line += " | 状态说明：" + info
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
			line += " | " + description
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
			line += " | " + description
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
		line := "- " + content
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
		_ = h.services.DB.Raw(`SELECT id FROM volume_chapter_outlines WHERE volume_id = ? AND (global_chapter_number = ? OR (COALESCE(global_chapter_number, 0) <= 0 AND chapter_in_volume = ?)) ORDER BY id DESC LIMIT 1`, volumeID, globalChapter, chapterInVolume).Scan(&existingID).Error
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
		SELECT o.*, v.chapter_start AS volume_start
		FROM volume_chapter_outlines o
		JOIN novel_volumes v ON v.id = o.volume_id AND v.novel_id = o.novel_id
		WHERE o.volume_id = ? AND COALESCE(o.status, '') <> 'ABANDONED'
		ORDER BY COALESCE(o.global_chapter_number, 0) ASC, o.chapter_in_volume ASC, o.id ASC
	`, volumeID).Scan(&rows).Error
	active := rows[:0]
	for _, row := range rows {
		civ := service.ResolveChapterInVolume(pickCompatInt(row["global_chapter_number"], 0), pickCompatInt(row["chapter_in_volume"], 0), pickCompatInt(row["volume_start"], 1))
		if civ > 0 {
			row["chapter_in_volume"] = civ
			active = append(active, row)
		}
	}
	return active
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
		if strings.EqualFold(strings.TrimSpace(asString(row["status"])), "ABANDONED") {
			continue
		}
		if owner := pickCompatInt64(row["novel_id"], 0); owner > 0 && owner != novelID {
			continue
		}
		if global := pickCompatInt(row["global_chapter_number"], 0); global > 0 {
			civ = global - (batchStartGlobal - batchStartInVolume + 1) + 1
		}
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
			statusFilter := ""
			if h.services.Schema.ColumnExists("volume_chapter_outlines", "status") {
				statusFilter = " AND COALESCE(vco.status, '') <> 'ABANDONED'"
			}
			_ = h.services.DB.Raw(`
				SELECT vco.*
				FROM volume_chapter_outlines vco
				JOIN novel_volumes nv ON nv.id = vco.volume_id
				WHERE nv.novel_id = ? AND vco.novel_id = nv.novel_id
				  AND vco.global_chapter_number < ?
				  AND vco.global_chapter_number BETWEEN nv.chapter_start AND nv.chapter_end`+statusFilter+`
				ORDER BY vco.global_chapter_number DESC, vco.id DESC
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
					existingGlobals[gn] = true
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
	// Selected outlines are included in full, without a per-outline length cap.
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
	return preview
}

func (h *VolumeHandler) previousChapterContext(novelID int64, batchStartGlobal int) string {
	if novelID <= 0 || batchStartGlobal <= 1 || !h.services.Schema.TableExists("chapters") {
		return ""
	}
	row := map[string]any{}
	_ = h.services.DB.Raw(`
		SELECT id, novel_id, title, chapter_number, content
		FROM chapters
		WHERE novel_id = ? AND chapter_number < ? AND CHAR_LENGTH(TRIM(COALESCE(content, ''))) > 0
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
	var items []map[string]any
	var generated map[string]any
	_, err = h.services.AI.CallMessagesWithValidation(ctx, userID, messages, requestedModel(payload), aiRequestConfig(payload), generationMaxTokens(payload), optionalFloat(payload["temperature"]), "volume_character_profiles", func(raw string) error {
		var err error
		items, err = parseVolumeCharacterProfileItems(raw)
		if err == nil && len(items) == 0 && !boolFromPayload(payload, "appendOnly", "append_only", "newOnly", "new_only") {
			return fmt.Errorf("AI 返回了空角色列表，请检查角色提示词或重试生成")
		}
		return err
	}, func(tx *gorm.DB) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		services := *h.services
		services.DB = tx
		writer := &VolumeHandler{services: &services}
		var err error
		generated, err = writer.persistGeneratedVolumeProfiles(volumeID, volume, items, payload)
		return err
	})
	if err != nil {
		return nil, err
	}
	return generated, nil
}

func (h *VolumeHandler) persistGeneratedVolumeProfiles(volumeID int64, volume map[string]any, items []map[string]any, payload map[string]any) (map[string]any, error) {
	if len(items) == 0 {
		if boolFromPayload(payload, "appendOnly", "append_only", "newOnly", "new_only") {
			return map[string]any{"volumeId": volumeID, "count": 0, "profiles": []map[string]any{}}, nil
		}
		return nil, fmt.Errorf("AI 返回了空角色列表，请检查角色提示词或重试生成")
	}
	saved := make([]map[string]any, 0, len(items))
	for _, item := range items {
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
		if err := h.services.DB.Raw(`SELECT id FROM volume_character_profiles WHERE volume_id = ? AND character_name = ? LIMIT 1`, volumeID, name).Scan(&existingID).Error; err != nil {
			return nil, err
		}
		if existingID > 0 {
			if boolFromPayload(payload, "appendOnly", "append_only", "newOnly", "new_only") {
				continue
			}
			if err := h.services.DB.Table("volume_character_profiles").Where("id = ?", existingID).Updates(record).Error; err != nil {
				return nil, err
			}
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
			if err := h.services.DB.Table("volume_character_profiles").Where("volume_id = ? AND id NOT IN ?", volumeID, savedIDs).Delete(nil).Error; err != nil {
				return nil, err
			}
		}
	}
	return map[string]any{"volumeId": volumeID, "count": len(saved), "profiles": saved}, nil
}

func parseVolumeCharacterProfileItems(content string) ([]map[string]any, error) {
	if strings.TrimSpace(content) == "" {
		return nil, fmt.Errorf("AI 未返回角色正文，请检查模型响应及输出 token 上限后重试")
	}
	items, err := decodeCharacterProfileItems(content, 0)
	if err != nil {
		return nil, fmt.Errorf("AI 角色档案格式无法识别或返回不完整，请检查后台角色提示词的 JSON 输出格式（characters 数组，包含 name、summary、description）")
	}
	profiles := make([]map[string]any, 0, len(items))
	for _, item := range items {
		if profile := normalizeCharacterProfile(item); profile != nil {
			profiles = append(profiles, profile)
		} else {
			return nil, fmt.Errorf("AI 角色档案缺少姓名或档案内容，请检查后台角色提示词的 name 和 description 字段")
		}
	}
	return profiles, nil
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
	outlined := map[int]bool{}
	if !regenerate {
		for _, row := range h.volumeChapterOutlineRows(volumeID) {
			civ := pickCompatInt(row["chapter_in_volume"], 0)
			if asString(volume["status"]) == "COMPLETED" && civ > h.totalChaptersInVolume(volume) {
				continue
			}
			outlined[civ] = true
		}
	}
	lastWritten := 0
	rows := make([]map[string]any, 0)
	where := "novel_id = ? AND chapter_number >= ? AND TRIM(COALESCE(content, '')) <> ''"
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
	return firstMissingOutlineChapter(lastWritten, outlined)
}

func firstMissingOutlineChapter(lastWritten int, outlined map[int]bool) int {
	chapter := lastWritten + 1
	for outlined[chapter] {
		chapter++
	}
	return chapter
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
	template += volumeProfilesOutputContract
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

const volumeProfilesOutputContract = `

【角色档案 JSON 传输格式】
将按以上提示词生成的完整人设放入 JSON 对象 {"characters":[{"name":"角色姓名","summary":"角色摘要","description":"完整人设内容"}]}。
每个角色的 name、summary、description 均为字符串。description 保留提示词要求的全部栏目和内容，换行、双引号、反斜杠按 JSON 规则转义。对象外不输出解释或代码围栏。仅在本次任务明确允许无新增角色时可以返回 {"characters":[]}。
`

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
	// Do not rewrite punctuation inside valid JSON chapter content.
	if !json.Valid([]byte(jsonText)) {
		jsonText = cleanJSONQuotes(jsonText)
	}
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
	contentFields := 0
	for key := range item {
		if key != "chapterInVolume" && key != "chapter_in_volume" && key != "inspirationUses" {
			contentFields++
		}
	}
	if content != "" && contentFields == 1 {
		return map[string]any{
			"chapterInVolume":  chapterInVolume,
			"inspirationUses":  item["inspirationUses"],
			"direction":        strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(content, "\r\n", "\n"), "\r", "\n")),
			"keyPlotPoints":    nil,
			"foreshadowAction": "NONE",
			"foreshadowDetail": nil,
		}, nil
	}
	// Preserve template-defined fields without enforcing a chapter schema.
	payload := make(map[string]any, len(item))
	for key, value := range item {
		if key != "chapterInVolume" && key != "chapter_in_volume" && key != "inspirationUses" {
			payload[key] = value
		}
	}
	if !hasOutlineContent(payload) {
		return nil, fmt.Errorf("Outline chapter %d has no content", chapterInVolume)
	}
	serialized, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"chapterInVolume":  chapterInVolume,
		"inspirationUses":  item["inspirationUses"],
		"direction":        string(serialized),
		"foreshadowAction": "NONE",
		"foreshadowDetail": nil,
	}, nil
}

func hasOutlineContent(value any) bool {
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed) != ""
	case bool, float64, json.Number:
		return true
	case map[string]any:
		for _, child := range typed {
			if hasOutlineContent(child) {
				return true
			}
		}
	case []any:
		for _, child := range typed {
			if hasOutlineContent(child) {
				return true
			}
		}
	}
	return false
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
