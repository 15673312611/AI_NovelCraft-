package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"novel-backend-go/internal/http/middleware"
	"novel-backend-go/internal/service"
)

var errInspirationConflict = errors.New("灵感或原文已发生变化，请刷新后重试")

func inspirationReplyError(c *gin.Context, err error) {
	status := http.StatusBadRequest
	if errors.Is(err, errInspirationConflict) {
		status = http.StatusConflict
	}
	c.JSON(status, gin.H{"message": err.Error()})
}

func (h *CompatHandler) GetInspirationPool(c *gin.Context) {
	id := paramInt64(c, "novelId")
	if !requireNovelOwner(c, h.services, id) {
		return
	}
	state, err := h.services.InspirationState(id)
	if err != nil {
		inspirationReplyError(c, err)
		return
	}
	c.JSON(http.StatusOK, state)
}

func (h *CompatHandler) UpdateInspiration(c *gin.Context) {
	id := paramInt64(c, "novelId")
	if !requireNovelOwner(c, h.services, id) {
		return
	}
	var input struct {
		Version        int64     `json:"version"`
		Expectation    *string   `json:"expectation"`
		Possibilities  *[]string `json:"possibilities"`
		Starred        *bool     `json:"starred"`
		Locked         *bool     `json:"locked"`
		Deleted        *bool     `json:"deleted"`
		Cold           *bool     `json:"cold"`
		Status         *string   `json:"status"`
		ConfirmSource  bool      `json:"confirmSource"`
		SourceRevision string    `json:"sourceRevision"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		inspirationReplyError(c, err)
		return
	}
	err := h.services.MutateInspiration(id, func(tx *gorm.DB, state *service.InspirationState) error {
		e := state.Entry(paramInt64(c, "entryId"))
		if e == nil {
			return fmt.Errorf("灵感不存在")
		}
		if e.Version != input.Version {
			return errInspirationConflict
		}
		if input.Expectation != nil {
			text := strings.TrimSpace(*input.Expectation)
			if len([]rune(text)) == 0 || len([]rune(text)) > 250 {
				return fmt.Errorf("读者期待须为1到250字")
			}
			e.Expectation, e.AuthorEdited = text, true
		}
		if input.Possibilities != nil {
			if len(*input.Possibilities) < 1 || len(*input.Possibilities) > 6 {
				return fmt.Errorf("发展方向须为1到6条")
			}
			for _, text := range *input.Possibilities {
				if strings.TrimSpace(text) == "" || len([]rune(text)) > 250 {
					return fmt.Errorf("每个发展方向须为1到250字")
				}
			}
			e.Possibilities, e.AuthorEdited = *input.Possibilities, true
		}
		if input.Starred != nil {
			e.Starred = *input.Starred
			if e.Starred {
				e.Cold = false
			}
		}
		if input.Locked != nil {
			e.Locked = *input.Locked
			if e.Locked {
				e.Cold = false
			}
		}
		if input.Deleted != nil {
			e.Deleted = *input.Deleted
		}
		if input.Cold != nil {
			e.Cold = *input.Cold
			if !e.Cold {
				e.AuthorEdited = true
			}
		}
		if input.Status != nil {
			if e.Stage != "POOL" || (*input.Status != "UNUSED" && *input.Status != "USED" && *input.Status != "ABANDONED") {
				return fmt.Errorf("只能调整正式灵感的未用、已用、放弃状态")
			}
			e.Status, e.AuthorEdited, e.Resolution = *input.Status, true, nil
			plans := state.Plans[:0]
			for _, p := range state.Plans {
				if p.ID != e.ID {
					plans = append(plans, p)
				}
			}
			state.Plans = plans
		}
		if input.ConfirmSource {
			if input.SourceRevision == "" || input.SourceRevision != e.ObservedFingerprint {
				return errInspirationConflict
			}
			e.ConfirmedFingerprint, e.AuthorConfirmed, e.ReviewRequired = e.ObservedFingerprint, true, false
		}
		e.Version++
		return nil
	})
	if err != nil {
		inspirationReplyError(c, err)
		return
	}
	h.GetInspirationPool(c)
}

func (h *CompatHandler) ReadInspirationChapter(c *gin.Context) {
	id := paramInt64(c, "novelId")
	if !requireNovelOwner(c, h.services, id) {
		return
	}
	input := map[string]any{}
	if err := c.ShouldBindJSON(&input); err != nil {
		inspirationReplyError(c, err)
		return
	}
	number := pickCompatInt(input["chapterNumber"], 0)
	if number < 1 {
		inspirationReplyError(c, fmt.Errorf("请选择已保存的章节"))
		return
	}
	if err := h.readChapterInspirations(c.Request.Context(), middleware.CurrentUserID(c), id, number); err != nil {
		inspirationReplyError(c, err)
		return
	}
	h.GetInspirationPool(c)
}

func (h *CompatHandler) ConsolidateInspirationPool(c *gin.Context) {
	id := paramInt64(c, "novelId")
	if !requireNovelOwner(c, h.services, id) {
		return
	}
	input := map[string]any{}
	if err := c.ShouldBindJSON(&input); err != nil {
		inspirationReplyError(c, err)
		return
	}
	var last int
	if err := h.services.DB.Table("chapters").Where("novel_id = ? AND TRIM(COALESCE(content, '')) <> ''", id).Select("COALESCE(MAX(chapter_number), 0)").Scan(&last).Error; err != nil {
		inspirationReplyError(c, err)
		return
	}
	if err := h.consolidateInspirations(c.Request.Context(), middleware.CurrentUserID(c), id, last+1); err != nil {
		inspirationReplyError(c, err)
		return
	}
	h.GetInspirationPool(c)
}

// The only variable content in the reader call is this chapter's prose.
func inspirationReadMessages(prompt, prose string) []service.AIMessage {
	prompt += inspirationJSONRules
	return []service.AIMessage{{Role: "system", Content: prompt + "\n只输出 JSON 对象 {\"candidates\":[]}。每条包含 evidence、expectation、possibilities（1到3个字符串）、entities（字符串数组）。最多3条，允许0条。evidence 必须直接复制 user 消息正文内不超过300字的连续原文，保留原有词语、标点、主语与否定；不得改写概括、拼接句子、添加省略号或引用提示词示例。读者判断与后续脑洞写入 expectation / possibilities，不能混进 evidence。先选定真实引句，再从引句推演；有创作价值且有依据才输出，不要求凑数。"}, {Role: "user", Content: prose}}
}

func decodeInspirationJSON(raw string, result any) error {
	raw = strings.TrimSpace(strings.TrimPrefix(raw, "\uFEFF"))
	if strings.HasPrefix(raw, "```") {
		if end := strings.Index(raw, "\n"); end >= 0 {
			raw = strings.TrimSpace(raw[end+1:])
			raw = strings.TrimSpace(strings.TrimSuffix(raw, "```"))
		}
	}
	if repaired, ok := service.RepairJSONSyntax(raw); ok {
		raw = repaired
	}
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(result); err != nil {
		return fmt.Errorf("灵感输出格式不正确：%s", service.FormatJSONSyntaxError(raw, err))
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return fmt.Errorf("灵感输出包含额外内容")
	}
	return nil
}

func inspirationProse(tx *gorm.DB, novelID int64, number int) (string, error) {
	var row struct{ Content string }
	if err := tx.Table("chapters").Select("content").Where("novel_id = ? AND chapter_number = ?", novelID, number).Take(&row).Error; err != nil {
		return "", err
	}
	if strings.TrimSpace(row.Content) == "" {
		return "", fmt.Errorf("本章尚无已保存正文")
	}
	return row.Content, nil
}

// All readers use the saved extraction setting through writingPostProcessingModel.
func (h *CompatHandler) readChapterInspirations(ctx context.Context, userID, novelID int64, number int) (failure error) {
	var prose, hash string
	attempt := 0
	err := h.services.MutateInspiration(novelID, func(tx *gorm.DB, state *service.InspirationState) error {
		var err error
		prose, err = inspirationProse(tx, novelID, number)
		if err != nil {
			return err
		}
		hash = service.ContentHash(prose)
		job := state.Jobs[number]
		if job.State == "ready" && (job.SourceHash == hash || job.BodyHash == service.InspirationBodyHash(prose)) {
			return service.ErrInspirationUnchanged
		}
		if job.State == "running" && time.Since(job.UpdatedAt) < 15*time.Minute {
			return fmt.Errorf("本章灵感正在生成，请稍后刷新")
		}
		attempt = job.Attempt + 1
		state.Jobs[number] = service.InspirationJob{SourceHash: hash, BodyHash: service.InspirationBodyHash(prose), State: "running", Attempt: attempt, UpdatedAt: time.Now()}
		return nil
	})
	if err != nil || attempt == 0 {
		return err
	}
	baseModel, modelErr := h.writingPostProcessingModel(novelID, "inspiration_read")
	fallbackModel := h.services.AI.TaskFallbackModelID("inspiration_read")
	trace := h.services.BeginErrorTrace(service.ApplicationErrorLog{Module: "inspiration", Operation: "inspiration_read", UserID: userID, NovelID: novelID, ChapterNumber: number, Model: baseModel, SourceHash: hash}, ctx)
	defer func() { trace.Finish(failure) }()
	defer func() {
		if failure != nil {
			_ = h.services.MutateInspiration(novelID, func(tx *gorm.DB, s *service.InspirationState) error {
				job := s.Jobs[number]
				if job.Attempt == attempt && job.SourceHash == hash {
					job.State, job.LastError, job.UpdatedAt = "failed", truncateRunes(failure.Error(), 500), time.Now()
					s.Jobs[number] = job
					return nil
				}
				return service.ErrInspirationUnchanged
			})
		}
	}()
	if modelErr != nil {
		return modelErr
	}
	if baseModel == "" {
		return fmt.Errorf("没有可用的灵感提取模型，请检查后台灵感提取或基础模型配置")
	}
	prompt, err := taskTemplateContent(h.services, 0, "inspiration_read", "inspiration.reader.v1")
	if err != nil {
		return err
	}
	if strings.TrimSpace(prompt) == "" {
		return fmt.Errorf("请在后台配置单章灵感提示词")
	}
	candidates, err := extractValidatedInspirations(ctx, prompt, prose, func(attempt int, messages []service.AIMessage) (string, error) {
		modelID := baseModel
		if attempt > 0 && strings.TrimSpace(fallbackModel) != "" {
			modelID = fallbackModel
		}
		return h.callInspirationReader(ctx, userID, messages, modelID)
	}, trace.Record)
	if err != nil {
		return err
	}
	return h.services.MutateInspiration(novelID, func(tx *gorm.DB, state *service.InspirationState) error {
		current, err := inspirationProse(tx, novelID, number)
		if err != nil {
			return err
		}
		job := state.Jobs[number]
		if service.ContentHash(current) != hash || job.Attempt != attempt || job.SourceHash != hash || job.State != "running" {
			return errInspirationConflict
		}
		service.AddInspirationCandidates(state, number, hash, candidates, service.InspirationBodyHash(prose))
		job.State, job.LastError, job.UpdatedAt = "ready", "", time.Now()
		job.Completed = true
		state.Jobs[number] = job
		return nil
	})
}

type inspirationRecentChapter struct {
	ChapterNumber int      `json:"chapterNumber"`
	Content       string   `json:"-"`
	Summary       string   `json:"summary,omitempty" gorm:"-"`
	Evidence      []string `json:"evidence" gorm:"-"`
}

// Only valid ledger evidence from the last five real chapters is sent to the
// consolidator. Full prose stays local for verbatim validation and hash checks.
func (h *CompatHandler) inspirationRecent(novelID int64, before int) ([]inspirationRecentChapter, error) {
	var rows []inspirationRecentChapter
	err := h.services.DB.Table("chapters").Select("chapter_number, content").Where("novel_id = ? AND chapter_number < ? AND TRIM(COALESCE(content, '')) <> ''", novelID, before).Order("chapter_number DESC").Limit(5).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	status, err := h.services.StoryMemoryStatus(novelID, before)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		row := &rows[i]
		if row.ChapterNumber > status.ValidThrough {
			continue
		}
		var archive service.StoryMemoryArchive
		err := h.services.DB.Table("story_memory_archives a").Select("a.*").
			Joins("JOIN chapter_memory_jobs j ON j.novel_id = a.novel_id AND j.chapter_number = a.chapter_number AND j.source_hash = a.source_hash").
			Where("a.novel_id = ? AND a.chapter_number = ? AND a.source_hash = ? AND j.state = 'ready'", novelID, row.ChapterNumber, service.ContentHash(row.Content)).Take(&archive).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		var data map[string]any
		if json.Unmarshal([]byte(archive.StateJSON), &data) != nil {
			continue
		}
		row.Summary = truncateRunes(asString(data["chapterSummary"]), 900)
		var collect func(any)
		collect = func(value any) {
			switch value := value.(type) {
			case map[string]any:
				if quote, ok := value["evidence"].(string); ok && quote != "" && strings.Contains(row.Content, quote) && len(row.Evidence) < 20 {
					row.Evidence = append(row.Evidence, truncateRunes(quote, 300))
				}
				keys := make([]string, 0, len(value))
				for key := range value {
					keys = append(keys, key)
				}
				sort.Strings(keys)
				for _, key := range keys {
					collect(value[key])
				}
			case []any:
				for _, child := range value {
					collect(child)
				}
			}
		}
		collect(data)
	}
	return rows, nil
}

func inspirationFingerprint(pending, related []service.InspirationEntry, recent []inspirationRecentChapter, before int) string {
	// Include source hashes; JSON-hidden prose must also invalidate cached work.
	hashes := []string{}
	for _, row := range recent {
		hashes = append(hashes, service.ContentHash(row.Content))
	}
	raw, _ := json.Marshal([]any{before, pending, related, recent, hashes})
	return service.ContentHash(string(raw))
}

// A bounded consolidation may leave a historical backlog. Only cache completed
// work, otherwise the remaining candidates would be skipped on every retry.
func cacheInspirationConsolidation(state *service.InspirationState, recent []inspirationRecentChapter, before int) {
	state.LastConsolidationHash = ""
	pending := service.PendingInspirations(*state, before, 45)
	if len(pending) > 0 {
		return
	}
	query := ""
	for _, row := range recent {
		query += row.Content
	}
	related := service.SelectInspirations(*state, before, 30, query, true)
	state.LastConsolidationHash = inspirationFingerprint(pending, related, recent, before)
}

func (h *CompatHandler) consolidateInspirations(ctx context.Context, userID, novelID int64, before int) (failure error) {
	if before <= 1 {
		return nil
	}
	memoryRevision, err := service.StoryMemoryRevision(h.services.DB, novelID, before)
	if err != nil {
		return err
	}
	recent, err := h.inspirationRecent(novelID, before)
	if err != nil {
		return err
	}
	query := ""
	for _, row := range recent {
		query += row.Content
	}
	var pending, related []service.InspirationEntry
	var validationState service.InspirationState
	var token string
	var revision int64
	err = h.services.MutateInspiration(novelID, func(tx *gorm.DB, state *service.InspirationState) error {
		if state.Consolidating != "" && time.Since(state.ConsolidatingAt) < 15*time.Minute {
			return fmt.Errorf("灵感正在整合，请稍后重试")
		}
		pending = service.PendingInspirations(*state, before, 45)
		for _, e := range pending {
			query += e.Expectation + strings.Join(e.Entities, " ")
		}
		related = service.SelectInspirations(*state, before, 30, query, true)
		validationState = *state
		fingerprint := inspirationFingerprint(pending, related, recent, before)
		if state.LastConsolidationHash == fingerprint || (len(pending) == 0 && len(related) == 0) {
			return service.ErrInspirationUnchanged
		}
		token = fmt.Sprintf("%s:%d", fingerprint, time.Now().UnixNano())
		state.Consolidating, state.ConsolidatingAt = token, time.Now()
		revision = state.Revision + 1
		return nil
	})
	if err != nil || token == "" {
		return err
	}
	baseModel, modelErr := h.writingPostProcessingModel(novelID, "inspiration_consolidate")
	fallbackModel := h.services.AI.TaskFallbackModelID("inspiration_consolidate")
	trace := h.services.BeginErrorTrace(service.ApplicationErrorLog{Module: "inspiration", Operation: "inspiration_consolidate", UserID: userID, NovelID: novelID, ChapterNumber: before - 1, Model: baseModel, SourceHash: memoryRevision}, ctx)
	var rejectedOutput string
	attempts := 0
	lastFailureRecorded := false
	defer func() {
		if failure != nil && !lastFailureRecorded {
			attempt := attempts
			if attempt == 0 {
				attempt = 1
			}
			trace.Record(attempt, "CONSOLIDATION_FAILED", rejectedOutput, failure)
		}
		trace.Finish(failure)
	}()
	defer func() {
		if failure != nil {
			_ = h.services.MutateInspiration(novelID, func(tx *gorm.DB, s *service.InspirationState) error {
				if s.Consolidating == token {
					s.Consolidating = ""
					s.LastConsolidationError = truncateRunes(failure.Error(), 500)
					return nil
				}
				return service.ErrInspirationUnchanged
			})
		}
	}()
	if modelErr != nil {
		return modelErr
	}
	if baseModel == "" {
		return fmt.Errorf("没有可用的灵感整合模型，请检查后台灵感整合或基础模型配置")
	}
	prompt, err := taskTemplateContent(h.services, 0, "inspiration_consolidate", "inspiration.consolidate.v1")
	if err != nil {
		return err
	}
	if strings.TrimSpace(prompt) == "" {
		return fmt.Errorf("请在后台配置灵感整合提示词")
	}
	input, _ := json.Marshal(map[string]any{"candidates": inspirationPromptEntries(pending), "related": inspirationPromptEntries(related), "recentChapters": recent})
	var delta service.InspirationDelta
	evidence := map[int]service.InspirationResolution{}
	for _, row := range recent {
		evidence[row.ChapterNumber] = service.InspirationResolution{ChapterNumber: row.ChapterNumber, SourceHash: service.ContentHash(row.Content), BodyHash: service.InspirationBodyHash(row.Content), Evidence: row.Content}
	}
	validate := func(raw string) error {
		rejectedOutput = raw
		delta = service.InspirationDelta{}
		if err := decodeInspirationConsolidation(raw, &delta); err != nil {
			return err
		}
		if delta.Actions == nil || delta.Resolutions == nil {
			return fmt.Errorf("整合必须返回 actions 和 resolutions 数组，无变化请用空数组")
		}
		// Dry run on a copy checks IDs, actions, protections and evidence
		// before billing. ApplyInspirationDelta deep copies its input.
		preview := validationState
		return service.ApplyInspirationDelta(&preview, delta, pending, related, evidence)
	}
	temperature := 0.1
	err = consolidateValidatedInspirations(ctx, inspirationConsolidationMessages(prompt, string(input)), validate, func(messages []service.AIMessage, check func(string) error) (string, error) {
		attempts++
		lastFailureRecorded = false
		modelID := baseModel
		if attempts > 1 && strings.TrimSpace(fallbackModel) != "" {
			modelID = fallbackModel
		}
		result, err := h.services.AI.StreamMessagesWithValidation(ctx, userID, messages, modelID, nil, generationMaxTokens(nil), &temperature, "inspiration_consolidate", nil, check)
		if result.ModelID != "" {
			trace.SetModel(result.ModelID)
		} else {
			trace.SetModel(modelID)
		}
		return result.Content, err
	}, func(attempt int, code, raw string, err error) {
		lastFailureRecorded = true
		trace.Record(attempt, code, raw, err)
	})
	if err != nil {
		return err
	}
	return h.services.MutateInspiration(novelID, func(tx *gorm.DB, state *service.InspirationState) error {
		if state.Revision != revision || state.Consolidating != token {
			return errInspirationConflict
		}
		currentMemoryRevision, err := service.StoryMemoryRevision(tx, novelID, before)
		if err != nil {
			return err
		}
		if currentMemoryRevision != memoryRevision {
			return errInspirationConflict
		}
		for _, row := range recent {
			current, err := inspirationProse(tx, novelID, row.ChapterNumber)
			if err != nil || service.ContentHash(current) != service.ContentHash(row.Content) {
				return errInspirationConflict
			}
		}
		if err := service.ApplyInspirationDelta(state, delta, pending, related, evidence); err != nil {
			return err
		}
		service.CoolInspirationEntries(state, before-1)
		state.Consolidating, state.LastConsolidationError, state.LastConsolidatedThrough = "", "", before-1
		cacheInspirationConsolidation(state, recent, before)
		return nil
	})
}
