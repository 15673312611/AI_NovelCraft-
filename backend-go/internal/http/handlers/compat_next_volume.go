package handlers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"novel-backend-go/internal/http/middleware"
	"novel-backend-go/internal/http/response"
	"novel-backend-go/internal/service"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (h *CompatHandler) WritableNovels(c *gin.Context) {
	rows := make([]map[string]any, 0)
	if !h.services.Schema.TableExists("novels") {
		c.JSON(http.StatusOK, rows)
		return
	}
	userID := middleware.CurrentUserID(c)
	ownerWhere, ownerArgs := h.compatNovelOwnerWhere("n.", userID)
	creationStageFilter := "1 = 1"
	if h.services.Schema.ColumnExists("novels", "creation_stage") {
		creationStageFilter = "COALESCE(n.creation_stage, '') <> 'OUTLINE_PENDING'"
	}
	outlineReadyFilter := "COALESCE(n.outline, '') <> ''"
	if h.services.Schema.TableExists("novel_outlines") {
		outlineReadyFilter = `(
			COALESCE(n.outline, '') <> ''
			OR EXISTS (
				SELECT 1 FROM novel_outlines no
				WHERE no.novel_id = n.id AND COALESCE(no.plot_structure, '') <> ''
			)
		)`
	}
	if err := h.services.DB.Raw(`
		SELECT n.id, n.title, COALESCE(n.subtitle, '') AS subtitle,
		       `+h.columnExpr("novels", "author_id", "0", "authorId")+`,
		       `+h.columnExpr("novels", "created_by", "0", "createdBy")+`,
		       COALESCE(n.description, '') AS description,
		       COALESCE(n.genre, '') AS genre,
		       COALESCE(n.status, 'DRAFT') AS status,
		       `+h.columnExpr("novels", "creation_stage", "''", "creationStage")+`,
		       COALESCE(n.word_count, 0) AS wordCount,
		       COALESCE(n.chapter_count, 0) AS chapterCount,
		       n.created_at AS createdAt,
		       n.updated_at AS updatedAt
		FROM novels n
		WHERE `+ownerWhere+`
		  AND `+outlineReadyFilter+`
		  AND `+creationStageFilter+`
		ORDER BY n.updated_at DESC, n.id DESC
	`, ownerArgs...).Scan(&rows).Error; err != nil {
		response.Error(c, http.StatusInternalServerError, err.Error())
		return
	}
	c.JSON(http.StatusOK, rows)
}

type nextVolumeBlueprintContext struct {
	existing          []map[string]any
	last              map[string]any
	nextVolumeNumber  int
	nextChapterStart  int
	chaptersPerVolume int
	totalChapters     int
	sourceRevision    string
}

func (h *CompatHandler) loadNextVolumeBlueprintSource(novelID int64) (map[string]any, map[string]any, error) {
	novel := map[string]any{}
	_ = h.services.DB.Raw(`
		SELECT id, COALESCE(title, '') AS title, COALESCE(description, '') AS description,
		       COALESCE(outline, '') AS outline, COALESCE(target_total_chapters, 0) AS target_total_chapters,
		       COALESCE(total_word_target, 0) AS total_word_target, COALESCE(planned_volume_count, 0) AS planned_volume_count
		FROM novels WHERE id = ? LIMIT 1
	`, novelID).Scan(&novel).Error
	if len(novel) == 0 {
		return nil, nil, fmt.Errorf("小说不存在: %d", novelID)
	}

	fullOutline := fullOutlineContext(h.services.DB, novelID)
	if fullOutline == "" {
		return nil, nil, errors.New("请先生成并确认全书大纲")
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
	if len(outline) == 0 {
		outline = map[string]any{
			"novel_id":       novelID,
			"plot_structure": fullOutline,
		}
	}
	if strings.TrimSpace(asString(outline["plot_structure"])) == "" {
		outline["plot_structure"] = fullOutline
	}
	return novel, outline, nil
}

func (h *CompatHandler) prepareNextVolumeBlueprintContext(novel, outline map[string]any, payload map[string]any) (*nextVolumeBlueprintContext, error) {
	novelID := novelIDFromRow(novel)
	revision, err := h.nextVolumeSourceRevision(h.services.DB, novelID)
	if err != nil {
		return nil, err
	}
	existing := make([]map[string]any, 0)
	if err := h.services.DB.Raw(`
		SELECT id, novel_id, COALESCE(volume_number, 0) AS volume_number,
		       COALESCE(title, '') AS title, COALESCE(theme, '') AS theme,
		       COALESCE(content_outline, '') AS content_outline,
		       COALESCE(chapter_start, 0) AS chapter_start, COALESCE(chapter_end, 0) AS chapter_end
		FROM novel_volumes
		WHERE novel_id = ?
		ORDER BY volume_number ASC, chapter_start ASC, id ASC
	`, novel["id"]).Scan(&existing).Error; err != nil {
		return nil, err
	}
	if len(existing) == 0 {
		return nil, errors.New("当前小说还没有可承接的卷")
	}

	// Preview generation must not update the database just to move the volume
	// boundary. Use the last written chapter as an in-memory boundary instead;
	// the actual COMPLETED update is performed only when the writer confirms the
	// edited blueprint.
	last := copyMap(existing[len(existing)-1])
	if requestedID := pickCompatInt64(firstNonNil(payload, "forceCloseVolumeId", "currentVolumeId", "force_close_volume_id"), 0); requestedID > 0 && requestedID != pickCompatInt64(last["id"], 0) {
		return nil, errors.New("当前卷已变化，请刷新卷列表后重试")
	}
	chapterStart := pickCompatInt(firstNonNil(last, "chapter_start", "chapterStart"), 1)
	chapterEnd := pickCompatInt(firstNonNil(last, "chapter_end", "chapterEnd"), 0)
	if lastWritten := h.lastWrittenChapterInVolume(novelIDFromRow(novel), last); lastWritten >= chapterStart && lastWritten < chapterEnd {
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
	if err := h.validateNextVolumeSource(h.services.DB, novelID, revision); err != nil {
		return nil, err
	}

	return &nextVolumeBlueprintContext{
		existing:          existing,
		last:              last,
		nextVolumeNumber:  nextVolumeNumber,
		nextChapterStart:  nextChapterStart,
		chaptersPerVolume: chaptersPerVolume,
		totalChapters:     totalChapters,
		sourceRevision:    revision,
	}, nil
}

func novelIDFromRow(novel map[string]any) int64 {
	if novel == nil {
		return 0
	}
	return pickCompatInt64(firstNonNil(novel, "id", "novel_id", "novelId"), 0)
}

func (h *CompatHandler) lastWrittenChapterInVolume(novelID int64, volume map[string]any) int {
	if h == nil || h.services == nil || h.services.DB == nil || h.services.Schema == nil || novelID <= 0 || volume == nil {
		return 0
	}
	if !h.services.Schema.TableExists("chapters") || !h.services.Schema.ColumnExists("chapters", "content") {
		return 0
	}
	start := pickCompatInt(firstNonNil(volume, "chapter_start", "chapterStart"), 1)
	end := pickCompatInt(firstNonNil(volume, "chapter_end", "chapterEnd"), 0)
	if start <= 0 || end < start {
		return 0
	}
	var lastWritten int
	_ = h.services.DB.Raw(`
		SELECT COALESCE(MAX(chapter_number), 0)
		FROM chapters
		WHERE novel_id = ?
		  AND chapter_number >= ?
		  AND chapter_number <= ?
		  AND CHAR_LENGTH(TRIM(COALESCE(content, ''))) > 0
	`, novelID, start, end).Scan(&lastWritten).Error
	return lastWritten
}

func (h *CompatHandler) findNextVolumeAfter(novelID, volumeID int64) map[string]any {
	if h == nil || h.services == nil || h.services.DB == nil || novelID <= 0 || volumeID <= 0 {
		return nil
	}
	// Keep the current volume number in a typed value. Scanning a single-column
	// result into map[string]any is driver-dependent and can leave the value at
	// zero. In that case volume 1 is incorrectly returned as the "next" volume
	// and the AI generation request is skipped.
	var current struct {
		VolumeNumber int64 `gorm:"column:volume_number"`
	}
	currentResult := h.services.DB.Raw(`
		SELECT volume_number
		FROM novel_volumes
		WHERE id = ? AND novel_id = ?
		LIMIT 1
	`, volumeID, novelID).Scan(&current)
	if currentResult.Error != nil || currentResult.RowsAffected == 0 {
		return nil
	}

	next := map[string]any{}
	nextResult := h.services.DB.Raw(`
		SELECT id, novel_id, volume_number, title, theme, description,
		       content_outline, chapter_start, chapter_end, status
		FROM novel_volumes
		WHERE novel_id = ? AND volume_number > ? AND id <> ?
		ORDER BY volume_number ASC, chapter_start ASC, id ASC
		LIMIT 1
	`, novelID, current.VolumeNumber, volumeID).Scan(&next)
	if nextResult.Error != nil || nextResult.RowsAffected == 0 || len(next) == 0 {
		return nil
	}
	return next
}

// NextVolumeBlueprintStream generates a next-volume blueprint without saving
// it. The client can show the model output while it is arriving and let the
// writer edit or regenerate it before confirmation.
func (h *CompatHandler) NextVolumeBlueprintStream(c *gin.Context) {
	setSSEHeaders(c)
	novelID := paramInt64(c, "novelId")
	if novelID <= 0 {
		writeSSERaw(c, "error", "小说ID无效")
		c.Writer.Flush()
		return
	}
	if !requireNovelOwner(c, h.services, novelID) {
		return
	}

	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	if payload == nil {
		payload = map[string]any{}
	}

	if boolFromAny(payload["forceCloseCurrentVolume"]) {
		volumeID := pickCompatInt64(firstNonNil(payload, "forceCloseVolumeId", "currentVolumeId", "force_close_volume_id"), 0)
		if existingNext := h.findNextVolumeAfter(novelID, volumeID); len(existingNext) > 0 {
			content := strings.TrimSpace(firstPayloadText(existingNext, "content_outline", "contentOutline"))
			if content != "" {
				writeSSERaw(c, "status", "下一卷已经存在，正在加载已有蓝图...")
				writeSSERaw(c, "chunk", content)
				writeSSERaw(c, "done", "completed")
				c.Writer.Flush()
				return
			}
		}
		// This endpoint is preview-only. Do not mark the current volume
		// COMPLETED before the writer has approved the generated blueprint.
		// prepareNextVolumeBlueprintContext derives the next start chapter from
		// the last written chapter in memory.
	}

	novel, outline, err := h.loadNextVolumeBlueprintSource(novelID)
	if err != nil {
		writeSSERaw(c, "error", err.Error())
		c.Writer.Flush()
		return
	}
	planContext, err := h.prepareNextVolumeBlueprintContext(novel, outline, payload)
	if err != nil {
		writeSSERaw(c, "error", err.Error())
		c.Writer.Flush()
		return
	}

	if err := h.syncStoryMemoryBefore(c.Request.Context(), middleware.CurrentUserID(c), novelID, planContext.nextChapterStart, requestedModelDeep(payload), func(phase string) { writeSSERaw(c, "status", phase); c.Writer.Flush() }); err != nil {
		writeSSERaw(c, "error", "下一卷规划已暂停，前文章本必须先同步成功："+err.Error())
		c.Writer.Flush()
		return
	}
	writeSSERaw(c, "status", fmt.Sprintf("正在生成第%d卷蓝图...", planContext.nextVolumeNumber))
	c.Writer.Flush()
	messages := h.buildNextVolumeBlueprintMessages(
		novel,
		outline,
		planContext.existing,
		payload,
		planContext.nextVolumeNumber,
		planContext.nextChapterStart,
		planContext.chaptersPerVolume,
	)
	if err := h.validateNextVolumeSource(h.services.DB, novelID, planContext.sourceRevision); err != nil {
		writeSSERaw(c, "error", err.Error())
		c.Writer.Flush()
		return
	}
	writeSSERaw(c, "source_revision", planContext.sourceRevision)
	c.Writer.Flush()
	_, err = h.services.AI.StreamMessagesWithValidation(c.Request.Context(), middleware.CurrentUserID(c), messages, requestedModelDeep(payload), aiRequestConfig(payload), generationMaxTokens(payload), optionalFloat(payload["temperature"]), "next_volume_blueprint_preview", func(chunk string) error {
		writeSSERaw(c, "chunk", chunk)
		c.Writer.Flush()
		return nil
	}, func(raw string) error {
		if _, err := parseMarkdownVolumeBlueprint(raw, planContext.nextVolumeNumber); err != nil {
			return err
		}
		return h.validateNextVolumeSource(h.services.DB, novelID, planContext.sourceRevision)
	})
	if err != nil {
		writeSSERaw(c, "error", err.Error())
		c.Writer.Flush()
		return
	}
	writeSSERaw(c, "done", "completed")
	c.Writer.Flush()
}

// ConfirmNextVolumeBlueprint persists the exact Markdown currently shown in
// the preview dialog. It intentionally does not ask the model to generate a
// second copy, so manual edits are preserved byte-for-byte in content_outline.
func (h *CompatHandler) ConfirmNextVolumeBlueprint(c *gin.Context) {
	novelID := paramInt64(c, "novelId")
	if !requireNovelOwner(c, h.services, novelID) {
		return
	}
	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	if payload == nil {
		payload = map[string]any{}
	}
	blueprint := strings.TrimSpace(firstPayloadText(payload, "blueprint", "contentOutline", "content_outline"))
	if blueprint == "" {
		resultError(c, "下一卷蓝图不能为空")
		return
	}

	volumeID := pickCompatInt64(firstNonNil(payload, "forceCloseVolumeId", "currentVolumeId", "force_close_volume_id"), 0)
	if existingNext := h.findNextVolumeAfter(novelID, volumeID); len(existingNext) > 0 {
		resultSuccess(c, gin.H{
			"volume":  existingNext,
			"volumes": []map[string]any{existingNext},
			"message": "下一卷已经存在，已保留现有蓝图",
		})
		return
	}

	novel, outline, err := h.loadNextVolumeBlueprintSource(novelID)
	if err != nil {
		resultError(c, err.Error())
		return
	}
	planContext, err := h.prepareNextVolumeBlueprintContext(novel, outline, payload)
	if err != nil {
		resultError(c, err.Error())
		return
	}
	if expected := firstPayloadText(payload, "sourceRevision"); expected != "" && expected != planContext.sourceRevision {
		resultError(c, errNextVolumeSourceChanged.Error())
		return
	}
	plan, err := parseMarkdownVolumeBlueprint(blueprint, planContext.nextVolumeNumber)
	if err != nil {
		resultError(c, "解析下一卷蓝图失败: "+err.Error())
		return
	}
	// Closing the source is committed together with the new volume below.
	payload["forceCloseVolumeId"] = volumeID
	// Keep the exact text the writer approved, while still using the parsed
	// title/theme fields for the volume metadata columns.
	plan["contentOutline"] = blueprint

	volumes, err := h.saveNextVolumeBlueprint(
		c.Request.Context(),
		middleware.CurrentUserID(c),
		novelID,
		pickCompatInt64(outline["id"], 0),
		novel,
		planContext,
		plan,
		payload,
	)
	if err != nil {
		resultError(c, err.Error())
		return
	}
	resultSuccess(c, gin.H{
		"volume":  volumes[0],
		"volumes": volumes,
		"message": "下一卷蓝图已保存",
	})
}

func (h *CompatHandler) saveNextVolumeBlueprint(ctx context.Context, userID, novelID, outlineID int64, novel map[string]any, planContext *nextVolumeBlueprintContext, plan map[string]any, payload map[string]any) ([]map[string]any, error) {
	totalWords := pickCompatInt(novel["total_word_target"], 0)
	avgWordsPerChapter := 1200
	if planContext.totalChapters > 0 && totalWords > 0 {
		avgWordsPerChapter = totalWords / planContext.totalChapters
		if avgWordsPerChapter < 500 {
			avgWordsPerChapter = 500
		}
	}

	nextChapterEnd := planContext.nextChapterStart + planContext.chaptersPerVolume - 1
	outlineRef := any(nil)
	if outlineID > 0 {
		outlineRef = outlineID
	}
	record := map[string]any{
		"novel_id":              novelID,
		"outline_id":            outlineRef,
		"title":                 valueOr(pickText(plan, "title", "volumeTitle", "卷名"), fmt.Sprintf("第%d卷", planContext.nextVolumeNumber)),
		"theme":                 pickText(plan, "theme", "主题"),
		"description":           pickText(plan, "description", "summary", "简介"),
		"content_outline":       firstNonBlankString(pickText(plan, "contentOutline", "content_outline", "outline", "大纲"), pickText(plan, "description", "summary", "简介")),
		"volume_number":         planContext.nextVolumeNumber,
		"chapter_start":         planContext.nextChapterStart,
		"chapter_end":           nextChapterEnd,
		"estimated_word_count":  planContext.chaptersPerVolume * avgWordsPerChapter,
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

	alreadyExists := false
	if err := h.services.DB.Transaction(func(tx *gorm.DB) error {
		if err := service.LockStoryNovel(tx, novelID); err != nil {
			return err
		}
		var lockedVolumes []struct{ ID int64 }
		if err := tx.Table("novel_volumes").Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").Where("novel_id = ?", novelID).Order("id ASC").Find(&lockedVolumes).Error; err != nil {
			return err
		}
		services := *h.services
		services.DB = tx
		writer := &CompatHandler{services: &services}
		sourceID := pickCompatInt64(firstNonNil(payload, "forceCloseVolumeId", "currentVolumeId", "force_close_volume_id"), 0)
		// A retry or concurrent confirmation reuses the committed successor.
		if existingNext := writer.findNextVolumeAfter(novelID, sourceID); len(existingNext) > 0 {
			record = existingNext
			alreadyExists = true
			return nil
		}
		if err := writer.validateNextVolumeSource(tx, novelID, planContext.sourceRevision); err != nil {
			return err
		}
		if err := writer.forceCloseVolumeBeforeNextGenerationTx(tx, novelID, sourceID); err != nil {
			return err
		}
		if err := tx.Table("novel_volumes").Create(record).Error; err != nil {
			return err
		}
		var id int64
		if err := tx.Raw(`SELECT LAST_INSERT_ID()`).Scan(&id).Error; err != nil {
			return err
		}
		record["id"] = id
		return tx.Table("novels").Where("id = ?", novelID).Updates(map[string]any{"creation_stage": "VOLUMES_GENERATED", "updated_at": time.Now()}).Error
	}); err != nil {
		return nil, fmt.Errorf("保存下一卷蓝图失败: %w", err)
	}
	if alreadyExists {
		return []map[string]any{record}, nil
	}
	h.prepareNextVolumeCharacters(ctx, userID, novelID, planContext.nextVolumeNumber, planContext.last, payload, record)
	return []map[string]any{record}, nil
}

func (h *CompatHandler) prepareNextVolumeCharacters(ctx context.Context, userID, novelID int64, volumeNumber int, previousVolume, payload, record map[string]any) {
	volumeID := pickCompatInt64(record["id"], 0)
	_, stateErr := h.planNextVolumeCharacterStates(ctx, userID, novelID, previousVolume, payload, func(tx *gorm.DB, updates []nextVolumeCharacterStateUpdate) error {
		if err := service.LockStoryNovel(tx, novelID); err != nil {
			return err
		}
		if err := applyNextVolumeCharacterStateUpdates(tx, novelID, updates); err != nil {
			return err
		}
		return nil
	})
	if stateErr != nil {
		record["character_state_warning"] = stateErr.Error()
	}

	if h.services.Schema.TableExists("novel_character_archives") && h.services.Schema.TableExists("volume_character_profiles") {
		if err := h.services.DB.Transaction(func(tx *gorm.DB) error {
			return seedFirstVolumeProfiles(tx, novelID, volumeID, volumeNumber)
		}); err != nil {
			record["character_profile_warning"] = err.Error()
		}
	}
	profilePayload := copyMap(payload)
	profilePayload["appendOnly"] = true
	profilePayload["existingProfiles"] = NewVolumeHandler(h.services).volumeProfilesContext(pickCompatInt64(record["id"], 0))
	profileResult, profileErr := NewVolumeHandler(h.services).generateVolumeCharacterProfilesForVolume(ctx, userID, pickCompatInt64(record["id"], 0), profilePayload)
	if profileErr != nil {
		record["character_profile_warning"] = profileErr.Error()
	} else if profiles, ok := profileResult["profiles"].([]map[string]any); ok && len(profiles) > 0 {
		if err := h.services.DB.Transaction(func(tx *gorm.DB) error {
			return syncNewVolumeProfilesToArchives(tx, novelID, volumeNumber, profiles)
		}); err != nil {
			record["character_profile_warning"] = err.Error()
		}
	}
}
