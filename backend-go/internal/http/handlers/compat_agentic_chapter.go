package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"novel-backend-go/internal/http/middleware"
	"novel-backend-go/internal/model"
	"novel-backend-go/internal/service"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func (h *CompatHandler) agenticGenerateChaptersStream(c *gin.Context, payload map[string]any) {
	setSSEHeaders(c)
	if payload == nil {
		payload = map[string]any{}
	}
	writeSSERaw(c, "keepalive", "💓")
	c.Writer.Flush()
	novelID := pickCompatInt64(payload["novelId"], 0)
	if novelID <= 0 {
		writeSSERaw(c, "error", "novelId 不能为空")
		c.Writer.Flush()
		return
	}
	if !requireNovelOwner(c, h.services, novelID) {
		return
	}
	if !h.services.Chapter.NovelExists(novelID) {
		writeSSERaw(c, "error", "小说不存在: "+strconv.FormatInt(novelID, 10))
		c.Writer.Flush()
		return
	}
	startChapter := pickCompatInt(payload["startChapter"], 0)
	if startChapter <= 0 {
		startChapter = h.nextAgenticChapterNumber(novelID)
	}
	count := pickCompatInt(payload["count"], 1)
	if count < 1 {
		writeSSERaw(c, "error", "count 必须大于0")
		c.Writer.Flush()
		return
	}
	if count > maxAgenticBatchCount {
		writeSSERaw(c, "error", fmt.Sprintf("count 不能超过 %d", maxAgenticBatchCount))
		c.Writer.Flush()
		return
	}

	generated := 0
	for i := 0; i < count; i++ {
		chapterNumber := startChapter + i
		if count > 1 {
			writeSSERaw(c, "chapter_start", fmt.Sprintf("开始生成第 %d 章 (%d/%d)", chapterNumber, i+1, count))
			c.Writer.Flush()
		}
		writeSSERaw(c, "phase", "📥 收集写作上下文中...")
		c.Writer.Flush()

		chapterPayload := copyMap(payload)
		chapterPayload["startChapter"] = chapterNumber
		chapterPayload["chapterNumber"] = chapterNumber
		// The target draft is being replaced. Only its preceding chapters are
		// prerequisites, matching the range consumed by buildStoryContext.
		if err := h.syncStoryMemoryBefore(c.Request.Context(), middleware.CurrentUserID(c), novelID, chapterNumber, requestedModelDeep(payload), func(phase string) { writeSSERaw(c, "phase", phase); c.Writer.Flush() }); err != nil {
			h.writeStoryMemoryRequired(c, novelID, chapterNumber)
			writeSSERaw(c, "error", err.Error())
			c.Writer.Flush()
			return
		}
		prepared, contextErr := h.buildStoryContext(novelID, chapterNumber, "writing", chapterPayload)
		if contextErr != nil {
			writeSSERaw(c, "error", contextErr.Error())
			c.Writer.Flush()
			return
		}
		writeSSE(c, "context", prepared)
		c.Writer.Flush()
		var targetContent string
		if err := h.services.DB.Table("chapters").Select("content").Where("novel_id = ? AND chapter_number = ?", novelID, chapterNumber).Scan(&targetContent).Error; err != nil {
			writeSSERaw(c, "error", err.Error())
			c.Writer.Flush()
			return
		}
		messages := prepared.Messages
		if len(messages) == 0 {
			writeSSERaw(c, "error", "内容不能为空")
			c.Writer.Flush()
			return
		}
		if !h.hasAgenticChapterOutline(novelID, chapterNumber) {
			writeSSERaw(c, "warning", "当前章节未查询到细纲，按直接写作继续")
			c.Writer.Flush()
		}

		writeSSERaw(c, "phase", "✍️ AI创作中...")
		c.Writer.Flush()
		writeSSERaw(c, "phase", "🤖 AI流式生成中...")
		c.Writer.Flush()
		var content strings.Builder
		var savedChapter *model.ChapterDetail
		_, err := h.services.AI.StreamMessagesWithValidation(c.Request.Context(), middleware.CurrentUserID(c), messages, requestedModel(payload), aiRequestConfig(payload), generationMaxTokens(payload), optionalFloat(payload["temperature"]), "chapter_writing", func(chunk string) error {
			content.WriteString(chunk)
			writeSSE(c, "message", gin.H{"chunk": chunk})
			c.Writer.Flush()
			return nil
		}, func(raw string) error {
			_, body := service.SplitGeneratedChapterHeading(raw)
			if strings.TrimSpace(body) == "" {
				return errors.New("AI只生成了章节标题，没有正文，请重试")
			}
			return nil
		}, func(tx *gorm.DB) error {
			if err := c.Request.Context().Err(); err != nil {
				return err
			}
			writeSSERaw(c, "phase", "💾 保存中...")
			c.Writer.Flush()
			writer := *h
			services := *h.services
			services.DB = tx
			services.Chapter = service.NewChapterService(tx, services.Schema, service.NewHistoryService(tx, services.Schema))
			writer.services = &services
			var err error
			savedChapter, err = writer.saveAgenticGeneratedChapter(novelID, chapterNumber, content.String(), prepared.Memory.Revision, service.ContentHash(targetContent))
			return err
		})
		if err != nil {
			writeSSERaw(c, "error", "生成失败: "+err.Error())
			c.Writer.Flush()
			return
		}

		chapterContent := content.String()
		if strings.TrimSpace(chapterContent) == "" {
			writeSSERaw(c, "error", "AI生成内容为空，请检查AI配置和提示词")
			c.Writer.Flush()
			return
		}

		userID := middleware.CurrentUserID(c)
		writeSSE(c, "chapter_saved", gin.H{"chapterId": savedChapter.ID, "chapterNumber": chapterNumber})
		c.Writer.Flush()
		// All post-processing must use the authoritative persisted body, after
		// removing the generated heading once, before the initial save.
		chapterContent = savedChapter.Content
		selectedModel := requestedModelDeep(payload)
		// These two post-processing calls read the same immutable saved prose and
		// write independent stores, so run them together. The ledger result still
		// gates the next chapter; inspiration remains best-effort.
		writeSSERaw(c, "phase", "📜💡 正在并行更新叙事账本和生成读者灵感...")
		c.Writer.Flush()
		var ledgerErr, inspirationErr error
		var postWG sync.WaitGroup
		postWG.Add(2)
		go func() {
			defer postWG.Done()
			ledgerErr = h.rollNarrativeLedgerForChapter(c.Request.Context(), userID, novelID, chapterNumber, savedChapter.Title, chapterContent, selectedModel, false)
		}()
		go func() {
			defer postWG.Done()
			inspirationErr = h.readChapterInspirations(c.Request.Context(), userID, novelID, chapterNumber)
		}()
		postWG.Wait()
		if ledgerErr != nil {
			writeSSE(c, "memory_pending", gin.H{"chapterId": savedChapter.ID, "chapterNumber": chapterNumber})
			writeSSERaw(c, "warning", "账本滚动更新异常：正文已保存，后续生成已暂停；账本同步成功后才能继续。"+ledgerErr.Error())
			c.Writer.Flush()
			writeSSERaw(c, "complete", "正文已保存，账本同步未完成，后续生成已暂停")
			c.Writer.Flush()
			return
		}
		if inspirationErr != nil {
			writeSSERaw(c, "warning", "正文已保存，灵感生成待重试："+inspirationErr.Error())
			c.Writer.Flush()
		}
		generated++
		writeSSERaw(c, "complete", fmt.Sprintf("✅ 生成完成！共 %d 字", len([]rune(chapterContent))))
		c.Writer.Flush()
	}
	if count > 1 {
		writeSSERaw(c, "batch_complete", fmt.Sprintf("批量生成完成！共生成 %d 章", generated))
		c.Writer.Flush()
	}
}

// continueChapterStream shares the normal chapter-writing context, but keeps
// the result as a client-side draft. The editor replaces the text below the
// cursor only after the author confirms the streamed preview.
func (h *CompatHandler) continueChapterStream(c *gin.Context, payload map[string]any) {
	if payload == nil {
		payload = map[string]any{}
	}

	novelID := paramInt64(c, "novelId")
	if novelID <= 0 {
		novelID = pickCompatInt64(payload["novelId"], 0)
	}
	if novelID <= 0 {
		writeSSERaw(c, "error", "novelId 不能为空")
		c.Writer.Flush()
		return
	}
	if !h.ensureNovelOwner(c, novelID, middleware.CurrentUserID(c)) {
		return
	}

	chapterNumber := pickCompatInt(payload["chapterNumber"], 0)
	if chapterNumber <= 0 {
		writeSSERaw(c, "error", "chapterNumber 不能为空")
		c.Writer.Flush()
		return
	}
	if len(h.agentChapterByNumber(novelID, chapterNumber)) == 0 {
		writeSSERaw(c, "error", "当前章节不存在")
		c.Writer.Flush()
		return
	}
	if !boolValue(payload["continuationMode"], false) {
		writeSSERaw(c, "error", "无效的续写请求")
		c.Writer.Flush()
		return
	}

	// An empty prefix is valid: it means the author placed the cursor before
	// the first character and wants to replace the whole lower section.
	continuationPrefix := asString(payload["continuationPrefix"])
	if len([]rune(continuationPrefix)) > 40000 {
		continuationPrefix = truncateRunes(continuationPrefix, 40000)
		payload["continuationPrefix"] = continuationPrefix
	}

	writeSSERaw(c, "keepalive", "ready")
	c.Writer.Flush()
	writeSSERaw(c, "phase", "📥 正在收集与章节生成一致的写作上下文...")
	c.Writer.Flush()

	// Continuing an existing chapter also requires its saved memory to be ready;
	// the writing context still excludes that chapter to avoid future-state leaks.
	if err := h.syncStoryMemoryBefore(c.Request.Context(), middleware.CurrentUserID(c), novelID, chapterNumber+1, requestedModelDeep(payload), nil); err != nil {
		h.writeStoryMemoryRequired(c, novelID, chapterNumber+1)
		writeSSERaw(c, "error", err.Error())
		c.Writer.Flush()
		return
	}
	messages := h.buildAgenticChapterWritingMessages(novelID, chapterNumber, payload)
	if len(messages) == 0 {
		writeSSERaw(c, "error", "无法构建当前章节的写作上下文")
		c.Writer.Flush()
		return
	}

	writeSSERaw(c, "phase", "✍️ 正在从指定位置续写...")
	c.Writer.Flush()
	var content strings.Builder
	_, err := h.services.AI.StreamMessagesWithConfig(
		c.Request.Context(),
		middleware.CurrentUserID(c),
		messages,
		requestedModel(payload),
		aiRequestConfig(payload),
		optionalInt(payload["maxTokens"]),
		optionalFloat(payload["temperature"]),
		"chapter_continuation_preview",
		func(chunk string) error {
			content.WriteString(chunk)
			writeSSE(c, "message", gin.H{"chunk": chunk})
			c.Writer.Flush()
			return nil
		},
	)
	if err != nil {
		writeSSERaw(c, "error", "续写失败: "+err.Error())
		c.Writer.Flush()
		return
	}

	if strings.TrimSpace(content.String()) == "" {
		writeSSERaw(c, "error", "AI未生成续写内容，请稍后重试")
		c.Writer.Flush()
		return
	}

	writeSSERaw(c, "complete", fmt.Sprintf("续写预览完成，共 %d 字", len([]rune(content.String()))))
	c.Writer.Flush()
}

func (h *CompatHandler) nextAgenticChapterNumber(novelID int64) int {
	next := 1
	if novelID > 0 && h.services.Schema.TableExists("chapters") {
		_ = h.services.DB.Raw(`SELECT COALESCE(MAX(chapter_number), 0) + 1 FROM chapters WHERE novel_id = ?`, novelID).Scan(&next).Error
	}
	if next < 1 {
		return 1
	}
	return next
}

func (h *CompatHandler) saveAgenticGeneratedChapter(novelID int64, chapterNumber int, content, expectedRevision, expectedContentHash string) (*model.ChapterDetail, error) {
	if novelID <= 0 || chapterNumber <= 0 {
		return nil, errors.New("章节参数无效")
	}
	existing := model.ChapterDetail{}
	if h.services.Schema.TableExists("chapters") {
		_ = h.services.DB.Raw(`
			SELECT id, novel_id, title, content, COALESCE(chapter_number, 0) AS chapter_number
			FROM chapters
			WHERE novel_id = ? AND chapter_number = ?
			LIMIT 1
		`, novelID, chapterNumber).Scan(&existing).Error
	}
	title := strings.TrimSpace(existing.Title)
	if generatedTitle, body := service.SplitGeneratedChapterHeading(content); generatedTitle != "" {
		title, content = generatedTitle, body
	}
	if strings.TrimSpace(content) == "" {
		return nil, errors.New("AI只生成了章节标题，没有正文，请重试")
	}
	if title == "" {
		title = fmt.Sprintf("第%d章", chapterNumber)
	}
	if existing.ID > 0 {
		return h.services.Chapter.Update(existing.ID, map[string]any{
			"expectedMemoryRevision": expectedRevision,
			"expectedContentHash":    expectedContentHash,
			"title":                  title,
			"content":                content,
		})
	}
	return h.services.Chapter.Create(map[string]any{
		"expectedMemoryRevision": expectedRevision,
		"novelId":                novelID,
		"chapterNumber":          chapterNumber,
		"title":                  title,
		"content":                content,
		"status":                 "DRAFT",
		"orderNum":               chapterNumber,
	})
}

func (h *CompatHandler) rawStoryWritingMessages(novelID int64, chapterNumber int, payload map[string]any, ledgerMessages ...service.AIMessage) []service.AIMessage {
	novel := h.agenticNovelRow(novelID)
	if len(novel) == 0 {
		return nil
	}
	messages := make([]service.AIMessage, 0, 12)
	addAIMessage := func(role, content string) {
		content = strings.TrimSpace(content)
		if content == "" {
			return
		}
		messages = append(messages, service.AIMessage{Role: role, Content: content})
	}

	currentOutline := h.agenticCurrentChapterOutline(novelID, chapterNumber)
	currentVolume := h.agenticCurrentVolumeRow(novelID, chapterNumber)
	addAIMessage("system", h.agenticSystemPromptEnvelope(h.agenticSystemPrompt(pickCompatInt64(payload["promptTemplateId"], 0))))
	h.appendAgenticInjectedMessages(&messages, "after_system_prompt", novel, currentVolume, currentOutline, payload, chapterNumber)
	if outline := fullOutlineContext(h.services.DB, novelID); outline != "" {
		addAIMessage("system", "【全书大纲】\n"+outline)
	}
	// 注释：已按要求去掉卷信息（正文写作无需卷大纲/卷蓝图干扰）
	// if volume := h.agenticVolumeBlueprint(novelID, chapterNumber); volume != "" {
	// 	addAIMessage("system", volume)
	// }
	h.appendAgenticInjectedMessages(&messages, "after_volume_blueprint", novel, currentVolume, currentOutline, payload, chapterNumber)
	if profiles := h.agenticVolumeCharacterProfiles(novelID, chapterNumber, currentOutline); profiles != "" {
		addAIMessage("system", profiles)
	}
	// The caller compiles core state and recall together from one valid archive.
	messages = append(messages, ledgerMessages...)
	// 上一章全部正文（衔接更稳：注入完整上一章正文，确保情节、场景细节与文风顺畅承接）
	for _, block := range h.agenticRecentChapterMessages(novelID, chapterNumber) {
		addAIMessage("system", block)
	}
	if references := h.agenticReferenceContents(novelID, payload); references != "" {
		addAIMessage("system", references)
	}
	h.appendAgenticInjectedMessages(&messages, "after_recent_chapters", novel, currentVolume, currentOutline, payload, chapterNumber)
	h.appendAgenticInjectedMessages(&messages, "after_character_context", novel, currentVolume, currentOutline, payload, chapterNumber)
	if currentOutline != "" {
		addAIMessage("system", currentOutline)
	}
	h.appendAgenticInjectedMessages(&messages, "after_chapter_outline", novel, currentVolume, currentOutline, payload, chapterNumber)
	h.appendAgenticInjectedMessages(&messages, "after_intent", novel, currentVolume, currentOutline, payload, chapterNumber)
	h.appendAgenticInjectedMessages(&messages, "before_writing_requirements", novel, currentVolume, currentOutline, payload, chapterNumber)
	addAIMessage("user", h.agenticWritingRequirements(novelID, chapterNumber))
	h.appendAgenticInjectedMessages(&messages, "after_writing_requirements", novel, currentVolume, currentOutline, payload, chapterNumber)
	addAIMessage("user", h.agenticTaskDescription(novelID, chapterNumber, currentOutline != ""))
	h.appendAgenticInjectedMessages(&messages, "after_task_description", novel, currentVolume, currentOutline, payload, chapterNumber)
	addAIMessage("user", h.agenticWordLimit(novel))
	h.appendAgenticInjectedMessages(&messages, "after_word_count_limit", novel, currentVolume, currentOutline, payload, chapterNumber)
	if userAdjustment := strings.TrimSpace(asString(payload["userAdjustment"])); userAdjustment != "" && userAdjustment != "开始" {
		addAIMessage("system", h.agenticUserAdjustment(userAdjustment))
	}
	h.appendAgenticInjectedMessages(&messages, "after_user_adjustment", novel, currentVolume, currentOutline, payload, chapterNumber)
	h.appendAgenticInjectedMessages(&messages, "final", novel, currentVolume, currentOutline, payload, chapterNumber)
	if boolValue(payload["continuationMode"], false) {
		addAIMessage("user", h.agenticContinuationInstruction(chapterNumber, asString(payload["continuationPrefix"]), asString(payload["userAdjustment"])))
	}
	return messages
}

func (h *CompatHandler) agenticContinuationInstruction(chapterNumber int, prefix, requirement string) string {
	parts := []string{
		"【局部续写任务】",
		fmt.Sprintf("这是第%d章的局部续写。下面给出的是当前章节截至作者指定位置已经写好的正文。请紧接最后一个字继续创作，只输出新增的后续小说正文。", chapterNumber),
		"不要重复下面已经写过的内容，不要输出章节标题、解释、提纲、分析或 Markdown 包装。",
		"如果正文停在句子中间，请自然完成这句话后再推进；严格保持已有视角、语气、人物状态、时间线和因果关系。",
		"【当前章节已写正文（续写起点之前）】",
		prefix,
	}
	if strings.TrimSpace(requirement) != "" && strings.TrimSpace(requirement) != "开始" {
		parts = append(parts, "【本次续写要求】", strings.TrimSpace(requirement))
	}
	parts = append(parts, "现在从上面的续写起点开始，直接输出后续正文。")
	return strings.Join(parts, "\n\n")
}

func (h *CompatHandler) cleanupAgenticChapterMetadata(novelID int64, chapterNumber int) {
	if novelID <= 0 || chapterNumber <= 0 {
		return
	}
	if h.services.Schema.TableExists("chapter_summaries") {
		_ = h.services.DB.Exec(`DELETE FROM chapter_summaries WHERE novel_id = ? AND chapter_number >= ?`, novelID, chapterNumber).Error
	}
	if h.services.Schema.TableExists("chapter_narrative_states") {
		_ = h.services.DB.Exec(`DELETE FROM chapter_narrative_states WHERE novel_id = ? AND chapter_number >= ?`, novelID, chapterNumber).Error
	}
	if !h.services.Schema.TableExists("graph_character_state") {
		return
	}
	var maxChapter int
	_ = h.services.DB.Raw(`SELECT COALESCE(MAX(last_updated_chapter), 0) FROM graph_character_state WHERE novel_id = ?`, novelID).Scan(&maxChapter).Error
	if maxChapter > chapterNumber {
		return
	}
	deleteByChapter := func(table string, columnCandidates ...string) {
		if !h.services.Schema.TableExists(table) {
			return
		}
		for _, column := range columnCandidates {
			if h.services.Schema.ColumnExists(table, column) {
				_ = h.services.DB.Exec(`DELETE FROM `+table+` WHERE novel_id = ? AND `+column+` = ?`, novelID, chapterNumber).Error
				return
			}
		}
	}
	deleteByChapter("graph_event", "chapter_number", "chapter")
	deleteByChapter("graph_foreshadowing", "introduced_chapter", "planted_chapter", "chapter_number")
	deleteByChapter("graph_character_state", "last_updated_chapter", "chapter_number")
	deleteByChapter("graph_relationship_state", "last_updated_chapter", "chapter_number")
	deleteByChapter("graph_open_quest", "last_updated_chapter", "introduced_chapter", "chapter_number")
}

func (h *CompatHandler) appendAgenticInjectedMessages(messages *[]service.AIMessage, position string, novel, volume map[string]any, currentOutline string, payload map[string]any, chapterNumber int) {
	if messages == nil || strings.TrimSpace(position) == "" {
		return
	}
	rules := h.agenticMessageInjectionRules(position)
	if len(rules) == 0 {
		return
	}
	variables := map[string]any{
		"novel_title":             firstPayloadText(novel, "title"),
		"chapter_number":          chapterNumber,
		"outline_context_mode":    firstNonBlankString(asString(payload["outlineContextMode"]), firstPayloadText(novel, "outline_context_mode", "outlineContextMode")),
		"current_chapter_outline": currentOutline,
		"user_adjustment":         asString(payload["userAdjustment"]),
		"core_settings":           h.agenticInjectionCoreSettings(novel),
		"volume_title":            firstPayloadText(volume, "title", "volume_title", "volumeTitle"),
		"volume_number":           firstNonNil(volume, "volume_number", "volumeNumber"),
		"volume_chapter_range":    agenticVolumeChapterRange(volume),
	}
	for _, rule := range rules {
		content := strings.TrimSpace(renderPromptTemplate(asString(rule["content"]), variables))
		if content == "" {
			continue
		}
		role := strings.TrimSpace(asString(rule["role"]))
		if role == "" {
			role = "system"
		}
		*messages = append(*messages, service.AIMessage{Role: role, Content: content})
	}
}

func (h *CompatHandler) agenticMessageInjectionRules(position string) []map[string]any {
	raw := managedPromptContent(h.services, "agentic.chapter_writing.message_injections")
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var parsed any
	if json.Unmarshal([]byte(raw), &parsed) != nil {
		return nil
	}
	items := make([]any, 0)
	switch typed := parsed.(type) {
	case []any:
		items = typed
	case map[string]any:
		if rules, ok := typed["rules"].([]any); ok {
			items = rules
		} else if messages, ok := typed["messages"].([]any); ok {
			items = messages
		}
	}
	matched := make([]map[string]any, 0)
	for index, item := range items {
		rule, ok := item.(map[string]any)
		if !ok || !boolValue(rule["enabled"], false) {
			continue
		}
		if !strings.EqualFold(strings.TrimSpace(asString(rule["position"])), strings.TrimSpace(position)) {
			continue
		}
		rule["_index"] = index
		matched = append(matched, rule)
	}
	sort.SliceStable(matched, func(i, j int) bool {
		left := pickCompatInt(matched[i]["sortOrder"], pickCompatInt(matched[i]["sort_order"], 0))
		right := pickCompatInt(matched[j]["sortOrder"], pickCompatInt(matched[j]["sort_order"], 0))
		if left == right {
			return pickCompatInt(matched[i]["_index"], 0) < pickCompatInt(matched[j]["_index"], 0)
		}
		return left < right
	})
	return matched
}

func (h *CompatHandler) agenticInjectionCoreSettings(novel map[string]any) string {
	novelID := pickCompatInt64(firstNonNil(novel, "id"), 0)
	if novelID <= 0 || !h.services.Schema.TableExists("novel_outlines") {
		return ""
	}
	row := map[string]any{}
	_ = h.services.DB.Raw(`
		SELECT *
		FROM novel_outlines
		WHERE novel_id = ?
		ORDER BY CASE WHEN status = 'CONFIRMED' THEN 0 ELSE 1 END, updated_at DESC, id DESC
		LIMIT 1
	`, novelID).Scan(&row).Error
	return firstPayloadText(row, "core_settings", "coreSettings")
}

func agenticVolumeChapterRange(volume map[string]any) string {
	start := pickCompatInt(firstNonNil(volume, "chapter_start", "chapterStart"), 0)
	end := pickCompatInt(firstNonNil(volume, "chapter_end", "chapterEnd"), 0)
	switch {
	case start > 0 && end > 0:
		return fmt.Sprintf("第%d-%d章", start, end)
	case start > 0:
		return fmt.Sprintf("第%d章起", start)
	default:
		return ""
	}
}

func (h *CompatHandler) agenticNovelRow(novelID int64) map[string]any {
	row := map[string]any{}
	if novelID <= 0 || !h.services.Schema.TableExists("novels") {
		return row
	}
	_ = h.services.DB.Raw(`SELECT * FROM novels WHERE id = ? LIMIT 1`, novelID).Scan(&row).Error
	return row
}

func (h *CompatHandler) agenticNovelBasicInfo(novel map[string]any, chapterNumber int) string {
	lines := []string{
		"【小说基础信息】",
		"小说标题：《" + firstPayloadText(novel, "title") + "》",
		fmt.Sprintf("当前创作章节：第%d章", chapterNumber),
	}
	if genre := firstPayloadText(novel, "genre"); genre != "" {
		lines = append(lines, "类型："+genre)
	}
	if tags := firstPayloadText(novel, "tags"); tags != "" {
		lines = append(lines, "标签："+tags)
	}
	if desc := firstPayloadText(novel, "description"); desc != "" {
		lines = append(lines, "简介/基调："+desc)
	}
	if audience := firstPayloadText(novel, "target_audience", "targetAudience"); audience != "" {
		lines = append(lines, "目标读者："+audience)
	}
	return strings.Join(lines, "\n")
}

func (h *CompatHandler) agenticOutlineContext(novelID int64, novel map[string]any, payload map[string]any) string {
	mode := strings.ToUpper(strings.TrimSpace(firstNonBlankString(asString(payload["outlineContextMode"]), firstPayloadText(novel, "outline_context_mode", "outlineContextMode"))))
	if mode == "" {
		mode = "SIMPLIFIED"
	}
	content := ""
	row := map[string]any{}
	if h.services.Schema.TableExists("novel_outlines") {
		_ = h.services.DB.Raw(`
			SELECT *
			FROM novel_outlines
			WHERE novel_id = ?
			ORDER BY CASE WHEN status = 'CONFIRMED' THEN 0 ELSE 1 END, updated_at DESC, id DESC
			LIMIT 1
		`, novelID).Scan(&row).Error
		if outline := firstPayloadText(row, "content", "outline", "plot_structure", "plotStructure", "core_settings", "coreSettings"); outline != "" {
			content = outline
		}
	}
	if content == "" {
		content = firstPayloadText(novel, "outline")
	}
	if strings.TrimSpace(content) == "" {
		return ""
	}
	if mode == "SIMPLIFIED" {
		return h.renderAgenticPrompt("agentic.chapter_writing.core_settings_context", "【核心设定】\n{{core_settings}}", map[string]any{
			"core_settings": summarizeCompatText(content, 2600),
		})
	}
	return h.renderAgenticPrompt("agentic.chapter_writing.outline_context", strings.Join([]string{
		"【整体大纲（仅供参考，禁止开天眼）】",
		"下面是全书的整体大纲，用于帮助你理解全局剧情节奏和后续大致走向。",
		"写本章内容时：",
		"- 只能使用当前进度之前已经出现或合理铺垫过的信息；",
		"- 不能提前写后面章节才会出现的设定、角色发展、伏笔回收或重大反转；",
		"- 不能凭大纲“开天眼”，一次性剧透或跳跃推进剧情。",
		"",
		"{{outline_content}}",
	}, "\n"), map[string]any{"outline_content": content})
}

func (h *CompatHandler) agenticVolumeBlueprint(novelID int64, chapterNumber int) string {
	row := h.agenticCurrentVolumeRow(novelID, chapterNumber)
	if len(row) == 0 {
		return ""
	}
	start := pickCompatInt(firstNonNil(row, "chapter_start", "chapterStart"), 0)
	end := pickCompatInt(firstNonNil(row, "chapter_end", "chapterEnd"), 0)
	chapterRange := "未设置"
	if start > 0 || end > 0 {
		if end > 0 {
			chapterRange = fmt.Sprintf("第%d-%d章", start, end)
		} else {
			chapterRange = fmt.Sprintf("第%d章起", start)
		}
	}
	// 注释：不再从卷大纲提取“单元剧情”，避免正则匹配失败时回退截取卷大纲开篇导致剧情循环重复。
	// 仅提交卷名称、章节范围与当前进度即可。
	progressLine := ""
	if start > 0 {
		progressLine = fmt.Sprintf("当前位置：第%d章\n", chapterNumber)
	}
	return strings.TrimSpace(h.renderAgenticPrompt("agentic.chapter_writing.volume_blueprint", strings.Join([]string{
		"【本卷故事信息】",
		"卷名：{{volume_title}}",
		"章节范围：{{chapter_range}}",
		"{{progress_line}}",
	}, "\n"), map[string]any{
		"volume_title":  valueOr(firstPayloadText(row, "title", "volume_title", "volumeTitle"), "未命名卷"),
		"chapter_range": chapterRange,
		"progress_line": progressLine,
	}))
}

var regexpVolumeUnitSection = regexp.MustCompile(`(?m)^##\s*(?:[一二三四五六七八九十\d]+[、.：:\s]*)?(?:本卷|卷内)?单元(?:剧情|规划)`)

var regexpVolumeUnitRange = regexp.MustCompile(`(?m)^###\s*单元\s*(?:\d+|[一二三四五六七八九十]+)[^\n]*?[（(]\s*第?\s*(\d+)\s*[-~至到]\s*(\d+)\s*章?\s*[）)]`)

// currentVolumeBlueprintWritingContext passes only the active unit to prose
// generation, avoiding the unrelated units and long story summary.
// 注释：当前已在 agenticVolumeBlueprint 中停用单元提取（保留本函数以向下兼容单测）。
func currentVolumeBlueprintWritingContext(blueprint string, chapterInVolume, globalChapter int) string {
	blueprint = strings.TrimSpace(blueprint)
	if blueprint == "" {
		return ""
	}
	var units string
	if loc := regexpVolumeUnitSection.FindStringIndex(blueprint); loc != nil {
		units = blueprint[loc[0]:]
		headerEnd := loc[1] - loc[0]
		if headerEnd < len(units) {
			contentAfterHeader := units[headerEnd:]
			if next := strings.Index(contentAfterHeader, "\n## "); next >= 0 {
				units = units[:headerEnd+next]
			}
		}
	} else {
		// Fallback: search the whole blueprint in case units are formatted without a standard section header
		units = blueprint
	}
	matches := regexpVolumeUnitRange.FindAllStringSubmatchIndex(units, -1)
	for index, match := range matches {
		if len(match) < 6 {
			continue
		}
		start, _ := strconv.Atoi(units[match[2]:match[3]])
		end, _ := strconv.Atoi(units[match[4]:match[5]])
		inVolumeRange := chapterInVolume >= start && chapterInVolume <= end
		inGlobalRange := globalChapter >= start && globalChapter <= end
		if !inVolumeRange && !inGlobalRange {
			continue
		}
		sectionEnd := len(units)
		if index+1 < len(matches) {
			sectionEnd = matches[index+1][0]
		}
		return strings.TrimSpace(units[match[0]:sectionEnd])
	}
	return units
}

func (h *CompatHandler) agenticCurrentVolumeRow(novelID int64, chapterNumber int) map[string]any {
	row := map[string]any{}
	if !h.services.Schema.TableExists("novel_volumes") {
		return row
	}
	if h.services.Schema.ColumnExists("novel_volumes", "chapter_start") && h.services.Schema.ColumnExists("novel_volumes", "chapter_end") {
		_ = h.services.DB.Raw(`
			SELECT *
			FROM novel_volumes
			WHERE novel_id = ? AND COALESCE(chapter_start, 0) <= ? AND (COALESCE(chapter_end, 0) = 0 OR chapter_end >= ?)
			ORDER BY volume_number ASC, id ASC
			LIMIT 1
		`, novelID, chapterNumber, chapterNumber).Scan(&row).Error
	}
	if len(row) > 0 {
		return row
	}
	if h.services.Schema.ColumnExists("novel_volumes", "chapter_start") {
		_ = h.services.DB.Raw(`
			SELECT *
			FROM novel_volumes
			WHERE novel_id = ?
			ORDER BY ABS(COALESCE(chapter_start, 1) - ?), volume_number ASC, id ASC
			LIMIT 1
		`, novelID, chapterNumber).Scan(&row).Error
	} else {
		_ = h.services.DB.Raw(`
			SELECT *
			FROM novel_volumes
			WHERE novel_id = ?
			ORDER BY volume_number ASC, id ASC
			LIMIT 1
		`, novelID).Scan(&row).Error
	}
	return row
}

func outlineMatchesCharacterName(outline, name string) bool {
	name = strings.TrimSpace(name)
	if name == "" || outline == "" {
		return false
	}
	pattern := `(?i)` + regexp.QuoteMeta(name)
	matched, err := regexp.MatchString(pattern, outline)
	if err != nil {
		return strings.Contains(outline, name)
	}
	return matched
}

func (h *CompatHandler) agenticVolumeCharacterProfiles(novelID int64, chapterNumber int, currentOutline string) string {
	if !h.services.Schema.TableExists("volume_character_profiles") {
		return ""
	}
	rows := make([]map[string]any, 0)
	volume := h.agenticCurrentVolumeRow(novelID, chapterNumber)
	if volumeID := pickCompatInt64(firstNonNil(volume, "id", "volume_id", "volumeId"), 0); volumeID > 0 && h.services.Schema.ColumnExists("volume_character_profiles", "volume_id") {
		_ = h.services.DB.Raw(`
			SELECT *
			FROM volume_character_profiles
			WHERE volume_id = ?
			ORDER BY id ASC
			LIMIT 200
		`, volumeID).Scan(&rows).Error
	}
	if len(rows) == 0 {
		return ""
	}
	filtered := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		name := strings.TrimSpace(firstPayloadText(row, "character_name", "characterName", "name"))
		if name == "" {
			continue
		}
		if strings.TrimSpace(currentOutline) == "" || outlineMatchesCharacterName(currentOutline, name) {
			filtered = append(filtered, row)
		}
	}
	if len(filtered) == 0 {
		return ""
	}
	lines := []string{
		"【本卷人设卡】",
		"以下是整卷的角色设计，可能同时包含前期身份、未来变化和预定结局，不能整体当作本章已发生状态。",
		"- 当前身份、位置、能力、知情度和关系以已写正文及其事实账本为准；人设卡与前文冲突时服从前文。",
		"- 人设中的未来背叛、升级、死亡、亲密关系与隐藏真相只能作为计划，尚未在正文发生就不得提前兑现或让人物知晓。",
		"- 在上述事实范围内参考角色性格、动机与行为底线。",
		"- 若要制造反差，必须先给出足够铺垫，不能无因失真。",
		"",
	}
	for _, row := range filtered {
		name := firstPayloadText(row, "character_name", "characterName", "name")
		if desc := firstPayloadText(row, "description"); desc != "" {
			lines = append(lines, fmt.Sprintf("### %s\n%s\n", name, desc))
			continue
		}
		lines = append(lines, name)
		appendAgenticProfileLine := func(label string, keys ...string) {
			if value := firstPayloadText(row, keys...); value != "" {
				lines = append(lines, "- "+label+"："+value)
			}
		}
		appendAgenticProfileLine("当前人设", "current_persona", "currentPersona", "profile_content", "profileContent")
		appendAgenticProfileLine("核心动机", "core_motivation", "coreMotivation")
		appendAgenticProfileLine("立场关系", "stance_relationships", "stanceRelationships", "relationship_matrix", "relationshipMatrix")
		appendAgenticProfileLine("未完成目标", "unfinished_goals", "unfinishedGoals")
		appendAgenticProfileLine("行为底线", "behavior_bottom_line", "behaviorBottomLine")
		lines = append(lines, "")
	}
	if len(lines) == 1 {
		return ""
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func (h *CompatHandler) agenticPreviousChapterContent(novelID int64, chapterNumber int) string {
	if !h.services.Schema.TableExists("chapters") || novelID <= 0 || chapterNumber <= 1 {
		return ""
	}
	var content string
	_ = h.services.DB.Raw(`
		SELECT COALESCE(content, '')
		FROM chapters
		WHERE novel_id = ? AND chapter_number < ? AND COALESCE(content, '') <> ''
		ORDER BY chapter_number DESC, id DESC
		LIMIT 1
	`, novelID, chapterNumber).Scan(&content).Error
	return content
}

func (h *CompatHandler) agenticRecentChapterMessages(novelID int64, chapterNumber int) []string {
	if !h.services.Schema.TableExists("chapters") {
		return nil
	}
	summaryExpr := "'' AS summary"
	if h.services.Schema.ColumnExists("chapters", "summary") {
		summaryExpr = "COALESCE(summary, '') AS summary"
	}
	rows := make([]map[string]any, 0)
	_ = h.services.DB.Raw(`
		SELECT id, COALESCE(chapter_number, 0) AS chapter_number, COALESCE(title, '') AS title, `+summaryExpr+`, COALESCE(content, '') AS content
		FROM chapters
		WHERE novel_id = ? AND chapter_number < ? AND COALESCE(content, '') <> ''
		ORDER BY chapter_number DESC, id DESC
		LIMIT 1
	`, novelID, chapterNumber).Scan(&rows).Error
	result := make([]string, 0, len(rows)+1)
	for i := len(rows) - 1; i >= 0; i-- {
		row := rows[i]
		number := pickCompatInt(row["chapter_number"], 0)
		title := firstPayloadText(row, "title")
		content := firstPayloadText(row, "content")
		if content == "" {
			continue
		}
		var b strings.Builder
		b.WriteString(fmt.Sprintf("上一章剧情回顾【第%d章完整内容】\n\n", number))
		if title != "" {
			b.WriteString("标题：" + title)
			b.WriteString("\n\n")
		}
		b.WriteString(content)
		result = append(result, b.String())
	}
	return result
}

func (h *CompatHandler) agenticRecentSummaries(novelID int64, chapterNumber int) string {
	if novelID <= 0 || chapterNumber <= 1 {
		return ""
	}
	rows := make([]map[string]any, 0)
	if h.services.Schema.TableExists("chapter_summaries") {
		_ = h.services.DB.Raw(`
			SELECT COALESCE(chapter_number, 0) AS chapter_number, COALESCE(summary, '') AS summary
			FROM chapter_summaries
			WHERE novel_id = ? AND chapter_number < ? AND COALESCE(summary, '') <> ''
			ORDER BY chapter_number DESC, id DESC
			LIMIT 15
		`, novelID, chapterNumber).Scan(&rows).Error
	}
	if len(rows) == 0 && h.services.Schema.TableExists("chapters") && h.services.Schema.ColumnExists("chapters", "summary") {
		_ = h.services.DB.Raw(`
			SELECT COALESCE(chapter_number, 0) AS chapter_number, COALESCE(summary, '') AS summary
			FROM chapters
			WHERE novel_id = ? AND chapter_number < ? AND COALESCE(summary, '') <> ''
			ORDER BY chapter_number DESC, id DESC
			LIMIT 15
		`, novelID, chapterNumber).Scan(&rows).Error
	}
	if len(rows) == 0 {
		return ""
	}
	lines := []string{"【以往章节剧情回顾】（按时间正序）"}
	for i := len(rows) - 1; i >= 0; i-- {
		row := rows[i]
		if summary := strings.TrimSpace(firstPayloadText(row, "summary")); summary != "" {
			lines = append(lines, fmt.Sprintf("- 第%d章：%s", pickCompatInt(row["chapter_number"], 0), summary))
		}
	}
	if len(lines) == 1 {
		return ""
	}
	return strings.Join(lines, "\n")
}

func (h *CompatHandler) agenticWorldAndCharacters(novelID int64, chapterNumber int) string {
	rows := make([]map[string]any, 0)
	switch {
	case h.services.Schema.TableExists("graph_character_profile"):
		_ = h.services.DB.Raw(`
			SELECT *
			FROM graph_character_profile
			WHERE novel_id = ?
			ORDER BY COALESCE(importance, 0) DESC, id ASC
			LIMIT 200
		`, novelID).Scan(&rows).Error
	case h.services.Schema.TableExists("novel_character_profiles"):
		_ = h.services.DB.Raw(`
			SELECT *
			FROM novel_character_profiles
			WHERE novel_id = ?
			ORDER BY COALESCE(importance_score, 0) DESC, id ASC
			LIMIT 200
		`, novelID).Scan(&rows).Error
	case h.services.Schema.TableExists("characters"):
		_ = h.services.DB.Raw(`
			SELECT *
			FROM characters
			WHERE novel_id = ?
			ORDER BY id ASC
			LIMIT 200
		`, novelID).Scan(&rows).Error
	}
	if len(rows) == 0 {
		_ = chapterNumber
		return ""
	}
	lines := []string{
		"【角色信息】",
		"",
		"提示：下面是当前图谱中已建档的核心人物。",
		"- 当需要使用这些人物时，请优先复用这里给出的【姓名】和【身份】，不要为同一人物另起新名；",
		"- 你可以根据本章剧情需要，从中选择少量关键角色登场，不必全部使用；",
		"- 若需要引入全新、未来会长期出现的角色，可以自行创造新名字，并在后续章节保持一致。",
		"",
		"## 关键角色",
	}
	for _, row := range rows {
		name := firstPayloadText(row, "character_name", "characterName", "name")
		if name == "" {
			continue
		}
		line := "- " + name
		if role := firstPayloadText(row, "role_position", "rolePosition", "role", "identity", "type"); role != "" {
			line += "（" + role + "）"
		}
		if trait := firstPayloadText(row, "extreme_trait", "extremeTrait", "personality_traits", "personalityTraits", "trait"); trait != "" {
			line += " | 核心特质：" + summarizeCompatText(trait, 160)
		}
		lines = append(lines, line)
	}
	if len(lines) <= 8 {
		return ""
	}
	return strings.Join(lines, "\n")
}

func (h *CompatHandler) agenticCharacterMindmap(novelID int64, currentOutline string) string {
	characters := make([]map[string]any, 0)
	if h.services.Schema.TableExists("graph_character_state") {
		_ = h.services.DB.Raw(`
			SELECT *
			FROM graph_character_state
			WHERE novel_id = ?
			ORDER BY COALESCE(last_updated_chapter, 0) DESC, id ASC
			LIMIT 200
		`, novelID).Scan(&characters).Error
	}
	if len(characters) == 0 {
		return ""
	}

	// 按照章纲正则比对，仅提取本章细纲中出现的角色
	matchedNames := make(map[string]bool)
	if strings.TrimSpace(currentOutline) != "" {
		filteredCharacters := make([]map[string]any, 0, len(characters))
		for _, row := range characters {
			name := strings.TrimSpace(firstPayloadText(row, "character_name", "characterName", "name"))
			if name != "" && outlineMatchesCharacterName(currentOutline, name) {
				filteredCharacters = append(filteredCharacters, row)
				matchedNames[name] = true
			}
		}
		characters = filteredCharacters
	}

	if len(characters) == 0 {
		return ""
	}

	relationships := make([]map[string]any, 0)
	if h.services.Schema.TableExists("graph_relationship_state") {
		_ = h.services.DB.Raw(`
			SELECT *
			FROM graph_relationship_state
			WHERE novel_id = ?
			ORDER BY COALESCE(strength, 0) DESC, id ASC
			LIMIT 80
		`, novelID).Scan(&relationships).Error
	}

	// 关系连线也仅保留与本章细纲出场角色直接相关的关系
	if strings.TrimSpace(currentOutline) != "" && len(matchedNames) > 0 {
		filteredRel := make([]map[string]any, 0, len(relationships))
		for _, row := range relationships {
			a := strings.TrimSpace(firstPayloadText(row, "character_a", "characterA", "a"))
			b := strings.TrimSpace(firstPayloadText(row, "character_b", "characterB", "b"))
			if a == "" || b == "" {
				continue
			}
			if matchedNames[a] || matchedNames[b] {
				filteredRel = append(filteredRel, row)
			}
		}
		relationships = filteredRel
	}

	lines := []string{
		"【本章登场角色与关系】",
		"",
		"这里列出本章细纲中出现的角色当前状态及相互关系：",
		"",
	}
	for _, row := range characters {
		name := firstPayloadText(row, "character_name", "characterName", "name")
		if name == "" {
			continue
		}
		line := "- " + name + "\n  · 状态："
		aliveText := strings.ToLower(asString(firstNonNil(row, "alive")))
		if aliveText == "0" || aliveText == "false" {
			line += "已死亡"
		} else if status := firstPayloadText(row, "status", "social_status", "socialStatus"); status != "" {
			line += status
		} else {
			line += "存活"
		}
		if location := firstPayloadText(row, "location"); location != "" {
			line += " | 位置：" + location
		}
		if realm := firstPayloadText(row, "realm"); realm != "" {
			line += " | 阶段：" + realm
		}
		lines = append(lines, line)
		if strings.Join(lines, "\n") != "" && len([]rune(strings.Join(lines, "\n"))) > 10000 {
			lines = append(lines, "...\n（角色列表已截断，后续多为边缘角色，可按需忽略）")
			break
		}
	}
	if len(relationships) > 0 {
		lines = append(lines, "", "【登场角色关系连线】")
		for _, row := range relationships {
			a := firstPayloadText(row, "character_a", "characterA", "a")
			b := firstPayloadText(row, "character_b", "characterB", "b")
			if a == "" || b == "" {
				continue
			}
			relation := firstPayloadText(row, "description", "type")
			if relation != "" {
				relation = summarizeCompatText(relation, 40)
				lines = append(lines, "- "+a+" —"+relation+"→ "+b)
			} else {
				lines = append(lines, "- "+a+" → "+b)
			}
		}
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func (h *CompatHandler) agenticGraphContext(novelID int64, chapterNumber int) string {
	foreshadows := make([]map[string]any, 0)
	if h.services.Schema.TableExists("graph_foreshadowing") {
		_ = h.services.DB.Raw(`
			SELECT *
			FROM graph_foreshadowing
			WHERE novel_id = ? AND (status IS NULL OR UPPER(status) NOT IN ('RESOLVED', 'CLOSED'))
			ORDER BY COALESCE(planned_reveal_chapter, 999999) ASC, id DESC
			LIMIT 5
		`, novelID).Scan(&foreshadows).Error
	} else if h.services.Schema.TableExists("novel_foreshadowing") {
		_ = h.services.DB.Raw(`
			SELECT *
			FROM novel_foreshadowing
			WHERE novel_id = ? AND (status IS NULL OR UPPER(status) NOT IN ('RESOLVED', 'CLOSED'))
			ORDER BY COALESCE(planted_chapter, 0) DESC, id DESC
			LIMIT 5
		`, novelID).Scan(&foreshadows).Error
	}
	if len(foreshadows) == 0 {
		return ""
	}
	lines := []string{
		"【待回收伏笔】",
	}
	for _, row := range foreshadows {
		content := firstPayloadText(row, "content", "context_info", "contextInfo", "description")
		if content == "" {
			continue
		}
		line := "- " + summarizeCompatText(content, 260)
		if planted := pickCompatInt(firstNonNil(row, "introduced_chapter", "introducedChapter", "planted_chapter", "plantedChapter"), 0); planted > 0 {
			line += fmt.Sprintf("（埋于第%d章）", planted)
		}
		lines = append(lines, line)
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func (h *CompatHandler) hasAgenticChapterOutline(novelID int64, chapterNumber int) bool {
	return len(h.agenticChapterOutlineRow(novelID, chapterNumber)) > 0
}

func (h *CompatHandler) agenticCurrentChapterOutline(novelID int64, chapterNumber int) string {
	current := h.agenticChapterOutlineRow(novelID, chapterNumber)
	if len(current) == 0 {
		return ""
	}
	outline := strings.Join([]string{
		"【当前章节细纲（优先遵守）】",
		h.formatAgenticChapterOutline(current),
	}, "\n")
	return h.renderAgenticPrompt("agentic.chapter_writing.chapter_outline", strings.Join([]string{
		"{{current_chapter_outline}}",
		"",
		"【写作规则】",
		"优先遵守这份当前章节细纲。可以补充场景、动作、对话和节奏，但不要替换掉细纲原定的主事件，也不要改动细纲已明确的顺序、目标、基调和伏笔安排。",
	}, "\n"), map[string]any{"current_chapter_outline": outline})
}

func (h *CompatHandler) agenticChapterOutlineRow(novelID int64, chapterNumber int) map[string]any {
	row := map[string]any{}
	if novelID <= 0 || chapterNumber <= 0 || !h.services.Schema.TableExists("volume_chapter_outlines") || !h.services.Schema.TableExists("novel_volumes") {
		return row
	}
	volume := h.agenticCurrentVolumeRow(novelID, chapterNumber)
	volumeID := pickCompatInt64(firstNonNil(volume, "id"), 0)
	column := "global_chapter_number"
	if !h.services.Schema.ColumnExists("volume_chapter_outlines", column) {
		column = "chapter_in_volume"
		if volumeID > 0 {
			chapterNumber -= pickCompatInt(firstNonNil(volume, "chapter_start", "chapterStart"), 1) - 1
			if chapterNumber <= 0 {
				return row
			}
		}
	}
	where := "o.novel_id = ? AND o." + column + " = ?"
	args := []any{novelID, chapterNumber}
	if volumeID > 0 {
		where += " AND o.volume_id = ?"
		args = append(args, volumeID)
	}
	if h.services.Schema.ColumnExists("volume_chapter_outlines", "status") {
		where += " AND COALESCE(o.status, '') <> 'ABANDONED'"
	}
	_ = h.services.DB.Raw(`
		SELECT o.*
		FROM volume_chapter_outlines o
		INNER JOIN novel_volumes v ON v.id = o.volume_id AND v.novel_id = o.novel_id
		WHERE `+where+`
		ORDER BY o.id DESC
		LIMIT 1
	`, args...).Scan(&row).Error
	return row
}

func (h *CompatHandler) formatAgenticChapterOutline(row map[string]any) string {
	lines := make([]string, 0, 8)
	if number := pickCompatInt(firstNonNil(row, "global_chapter_number", "globalChapterNumber", "chapter_in_volume", "chapterInVolume"), 0); number > 0 {
		lines = append(lines, fmt.Sprintf("章节：第%d章", number))
	}
	if direction := agenticOutlineDirection(row); direction != "" {
		lines = append(lines, "核心细纲：\n"+direction)
	}
	if tone := firstPayloadText(row, "emotional_tone", "emotionalTone"); tone != "" {
		lines = append(lines, "情感基调："+tone)
	}
	if subplot := firstPayloadText(row, "subplot"); subplot != "" {
		lines = append(lines, "支线/人物刻画："+subplot)
	}
	if action := firstPayloadText(row, "foreshadow_action", "foreshadowAction"); action != "" && action != "NONE" {
		lines = append(lines, "伏笔操作："+action)
	}
	if detail := agenticStructuredFieldText(firstPayloadText(row, "foreshadow_detail", "foreshadowDetail")); detail != "" && detail != "null" {
		lines = append(lines, "伏笔细节：\n"+detail)
	}
	if antagonism := agenticStructuredFieldText(firstPayloadText(row, "antagonism")); antagonism != "" {
		lines = append(lines, "对手/阻力与赌注：\n"+antagonism)
	}
	return strings.Join(lines, "\n")
}

func agenticOutlineDirection(row map[string]any) string {
	if text := agenticStructuredFieldText(firstPayloadText(row, "key_plot_points", "keyPlotPoints")); text != "" {
		return text
	}
	return firstPayloadText(row, "direction")
}

func agenticStructuredFieldText(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	var parsed any
	if json.Unmarshal([]byte(raw), &parsed) != nil {
		return raw
	}
	switch typed := parsed.(type) {
	case []any:
		lines := make([]string, 0, len(typed))
		for _, item := range typed {
			text := strings.TrimSpace(asString(item))
			if text != "" {
				lines = append(lines, text)
			}
		}
		return strings.Join(lines, "\n")
	case string:
		return strings.TrimSpace(typed)
	case map[string]any:
		data, _ := json.MarshalIndent(typed, "", "  ")
		return string(data)
	default:
		return raw
	}
}

func (h *CompatHandler) agenticReferenceContents(novelID int64, payload map[string]any) string {
	if novelID <= 0 {
		return ""
	}
	items := make([]string, 0)
	appendItem := func(label, content string) {
		content = strings.TrimSpace(content)
		if content == "" || len(items) >= 20 {
			return
		}
		items = append(items, fmt.Sprintf("%d. %s\n%s", len(items)+1, label, summarizeCompatText(content, 3000)))
	}

	// Selected resources are identified by ID only. Every lookup includes the
	// current novel ID, so a request cannot attach another novel's material.
	if h.services.Schema.TableExists("reference_files") {
		for _, rawID := range parseIDArray(payload["referenceFileIds"]) {
			id := pickCompatInt64(rawID, 0)
			if id <= 0 {
				continue
			}
			row := map[string]any{}
			_ = h.services.DB.Raw(`
				SELECT file_name, COALESCE(file_content, '') AS file_content
				FROM reference_files
				WHERE id = ? AND novel_id = ?
				LIMIT 1
			`, id, novelID).Scan(&row).Error
			appendItem("参考文件："+firstPayloadText(row, "file_name", "fileName"), firstPayloadText(row, "file_content", "fileContent"))
		}
	}

	if table := h.novelDocumentTable(); table != "" {
		for _, rawID := range parseIDArray(payload["linkedDocumentIds"]) {
			id := pickCompatInt64(rawID, 0)
			if id <= 0 {
				continue
			}
			row := map[string]any{}
			_ = h.services.DB.Raw(`
				SELECT title, COALESCE(content, '') AS content
				FROM `+table+`
				WHERE id = ? AND novel_id = ?
				LIMIT 1
			`, id, novelID).Scan(&row).Error
			appendItem("关联文档："+firstPayloadText(row, "title"), firstPayloadText(row, "content"))
		}
	}

	// Support in-flight requests from older clients while all UI callers migrate
	// to ID-based context selection.
	if len(items) == 0 {
		refs := payloadMap(payload["referenceContents"])
		keys := make([]string, 0, len(refs))
		for key := range refs {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			appendItem(key, asString(refs[key]))
		}
	}
	if len(items) == 0 {
		return ""
	}
	return strings.TrimSpace(h.renderAgenticPrompt("agentic.chapter_writing.user_references", "【作者提供的关联素材】\n{{reference_items}}", map[string]any{
		"reference_items": strings.Join(items, "\n\n"),
	}))
}

func (h *CompatHandler) agenticWritingRequirements(novelID int64, chapterNumber int) string {
	chapterOutlineRule := ""
	if h.hasAgenticChapterOutline(novelID, chapterNumber) {
		chapterOutlineRule = "- 当前章节细纲优先，已经明确的事件顺序、目标、基调和伏笔安排不要改写。\n"
	}
	return h.renderAgenticPrompt("agentic.chapter_writing.writing_requirements", "【正文创作要求】\n"+
		"- 直接输出小说正文，不要解释计划、提纲或创作思路。\n"+
		"- 严格承接现有上下文，保证人物状态、设定、时间线和因果关系一致。\n"+
		"- 用场景、动作、对白和必要心理活动推进，不要写成摘要或大纲复述。\n"+
		"{{chapter_outline_rule}}"+
		"- 结尾保留自然钩子，但不要为了制造钩子硬拗逻辑。", map[string]any{"chapter_outline_rule": chapterOutlineRule})
}

func (h *CompatHandler) agenticSystemPrompt(templateID int64) string {
	if content := templateContentByID(h.services, templateID); content != "" {
		return content
	}
	if managed := managedPromptContent(h.services, "agentic.chapter_writing.default"); managed != "" {
		return managed
	}
	return "你是一位专业的网文小说家AI助手。请根据章节细纲和上下文创作高质量小说正文。\n\n" +
		"【总原则】\n" +
		"- 严格遵守世界观、人物关系、已有剧情事实和时间线。\n" +
		"- 不写大纲、不解释创作思路，只输出正文。\n" +
		"- 保持人物语气、叙述视角和整体文风与上下文一致。\n" +
		"- 如上下文存在轻微不顺，可以在不改变剧情走向的前提下微调承接。"
}

func (h *CompatHandler) agenticSystemPromptEnvelope(prompt string) string {
	return h.renderAgenticPrompt("agentic.chapter_writing.system_prompt_envelope", "【正文创作要求】{{system_prompt}}", map[string]any{
		"system_prompt": strings.TrimSpace(prompt),
	})
}

func (h *CompatHandler) agenticTaskDescription(novelID int64, chapterNumber int, hasOutline bool) string {
	notice := ""
	if hasOutline {
		notice = "优先按照当前章节细纲展开正文，确保计划中的事件、基调和伏笔节奏真正落到文本里。\n"
	}
	_ = novelID
	return h.renderAgenticPrompt("agentic.chapter_writing.task_description.simple", "请开始创作第{{chapter_number}}章。\n{{chapter_outline_notice}}", map[string]any{
		"chapter_number":         chapterNumber,
		"chapter_outline_notice": notice,
	})
}

func (h *CompatHandler) agenticWordLimit(novel map[string]any) string {
	words := pickCompatInt(firstNonNil(novel, "words_per_chapter", "wordsPerChapter"), 2500)
	if words <= 0 {
		words = 2500
	}
	return h.renderAgenticPrompt("agentic.chapter_writing.word_count.simple", "【生成的小说字数范围】\n- 范围：{{target_words}} 字（可上下浮动约 200 字，建议不要超过 {{max_words}} 字）", map[string]any{
		"target_words": words,
		"max_words":    words + 200,
	})
}

func (h *CompatHandler) agenticUserAdjustment(userAdjustment string) string {
	return strings.TrimSpace(h.renderAgenticPrompt("agentic.chapter_writing.user_adjustment", "【作者本次特别构思 / 临时要求】\n{{user_adjustment}}\n", map[string]any{
		"user_adjustment": strings.TrimSpace(userAdjustment),
	}))
}

func (h *CompatHandler) outlineGenerateStream(c *gin.Context, payload map[string]any) {
	if payload == nil {
		payload = map[string]any{}
	}
	novelID := pickCompatInt64(payload["novelId"], 0)
	if novelID <= 0 {
		writeSSERaw(c, "error", "无效的小说ID格式: "+asString(payload["novelId"]))
		c.Writer.Flush()
		return
	}
	if !requireNovelOwner(c, h.services, novelID) {
		return
	}
	basicIdea := firstPayloadText(payload, "basicIdea", "idea", "prompt", "description")
	if utf8.RuneCountInString(strings.TrimSpace(basicIdea)) > 20000 {
		writeSSERaw(c, "error", "核心构思字数不能超过20000字")
		c.Writer.Flush()
		return
	}
	previousOutline := ""
	if isRefineRegeneration(payload) {
		if strings.TrimSpace(firstPayloadText(payload, "regenerationRequirement", "regeneration_requirement", "userRequirement", "requirement")) == "" {
			writeSSERaw(c, "error", "基于当前大纲调整时必须填写调整要求")
			c.Writer.Flush()
			return
		}
		previousOutline = fullOutlineContext(h.services.DB, novelID)
		if previousOutline == "" {
			writeSSERaw(c, "error", "没有可供调整的当前大纲")
			c.Writer.Flush()
			return
		}
	}
	// This internal value always overwrites any client-provided field. The
	// previous version is loaded by the backend and is never uploaded by UI.
	payload["_previousOutlineContext"] = previousOutline
	// Capture the pre-existing outline so a failed/cancelled stream can
	// restore it; initOutlineRecord clears it before generation starts.
	outlineBackup := h.snapshotOutlineForRestore(novelID)
	outline, err := h.initOutlineRecord(novelID, payload, middleware.CurrentUserID(c))
	if err != nil {
		writeSSERaw(c, "error", err.Error())
		c.Writer.Flush()
		return
	}
	outlineID := pickCompatInt64(outline["id"], 0)
	writeSSERaw(c, "meta", fmt.Sprintf(`{"outlineId":%d}`, outlineID))
	c.Writer.Flush()

	prompt := h.buildOutlineGenerationPrompt(novelID, payload)
	var accumulated strings.Builder
	_, err = h.services.AI.StreamWithConfig(c.Request.Context(), middleware.CurrentUserID(c), prompt, requestedModelDeep(payload), aiRequestConfig(payload), generationMaxTokens(payload), optionalFloat(payload["temperature"]), "outline_generation_stream", func(chunk string) error {
		accumulated.WriteString(chunk)
		writeSSERaw(c, "chunk", chunk)
		c.Writer.Flush()
		if accumulated.Len() >= 600 && accumulated.Len()%600 < len(chunk)+8 {
			h.persistOutlineStreamSnapshot(novelID, outlineID, accumulated.String())
		}
		return nil
	})
	if err != nil {
		// The stream failed or the client disconnected: restore the previous
		// outline instead of leaving a truncated/partial snapshot behind.
		h.restoreOutlineSnapshot(novelID, outlineBackup)
		writeSSERaw(c, "error", err.Error())
		c.Writer.Flush()
		return
	}
	h.persistOutlineStreamSnapshot(novelID, outlineID, accumulated.String())
	_ = h.services.DB.Table("novel_outlines").Where("id = ?", outlineID).Updates(map[string]any{"status": "DRAFT", "updated_at": time.Now()}).Error
	writeSSERaw(c, "done", "completed")
	c.Writer.Flush()
}

func (h *CompatHandler) outlineOptimizeStream(c *gin.Context, payload map[string]any) {
	if payload == nil {
		payload = map[string]any{}
	}
	novelID := pickCompatInt64(payload["novelId"], 0)
	if novelID <= 0 {
		writeSSERaw(c, "error", "小说不存在")
		c.Writer.Flush()
		return
	}
	if !requireNovelOwner(c, h.services, novelID) {
		return
	}
	prompt := h.buildOutlineOptimizationPrompt(novelID, payload)
	var accumulated strings.Builder
	_, err := h.services.AI.StreamWithConfig(c.Request.Context(), middleware.CurrentUserID(c), prompt, requestedModelDeep(payload), aiRequestConfig(payload), generationMaxTokens(payload), optionalFloat(payload["temperature"]), "outline_optimization", func(chunk string) error {
		accumulated.WriteString(chunk)
		writeSSERaw(c, "chunk", chunk)
		c.Writer.Flush()
		return nil
	})
	if err != nil {
		writeSSERaw(c, "error", err.Error())
		c.Writer.Flush()
		return
	}
	content := accumulated.String()
	h.persistOutlineByNovelID(novelID, content)
	writeSSERaw(c, "done", "completed")
	c.Writer.Flush()
}

func (h *CompatHandler) volumeOptimizeOutlineStream(c *gin.Context, payload map[string]any) {
	if payload == nil {
		payload = map[string]any{}
	}
	volumeID := paramInt64(c, "volumeId")
	if !requireVolumeOwner(c, h.services, volumeID) {
		return
	}
	messages := h.buildVolumeOutlineOptimizationMessages(volumeID, payload)
	var accumulated strings.Builder
	_, err := h.services.AI.StreamMessagesWithConfig(c.Request.Context(), middleware.CurrentUserID(c), messages, requestedModelDeep(payload), aiRequestConfig(payload), generationMaxTokens(payload), optionalFloat(payload["temperature"]), "volume_outline_optimization", func(chunk string) error {
		accumulated.WriteString(chunk)
		writeSSEDataRaw(c, chunk)
		c.Writer.Flush()
		return nil
	})
	if err != nil {
		writeSSERaw(c, "error", err.Error())
		c.Writer.Flush()
		return
	}
	content := accumulated.String()
	if volumeID > 0 && strings.TrimSpace(content) != "" && h.services.Schema.TableExists("novel_volumes") {
		_ = h.services.DB.Table("novel_volumes").Where("id = ?", volumeID).Updates(map[string]any{"content_outline": content, "updated_at": time.Now()}).Error
	}
	writeSSERaw(c, "done", "completed")
	c.Writer.Flush()
}
