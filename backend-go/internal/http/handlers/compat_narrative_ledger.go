package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"novel-backend-go/internal/service"
	"novel-backend-go/internal/store"
)

type NarrativeLedger struct {
	Entities         map[string]LedgerEntity    `json:"entities,omitempty"`
	EndScenes        []LedgerEndScene           `json:"endScenes,omitempty"`
	MigrationSource  string                     `json:"migrationSource,omitempty"`
	SchemaVersion    int                        `json:"schemaVersion,omitempty"`
	Complete         bool                       `json:"complete,omitempty"` // Only archives are complete checkpoints.
	SourceChapter    int                        `json:"sourceChapter,omitempty"`
	SourceHash       string                     `json:"sourceHash,omitempty"`
	ChapterSummary   string                     `json:"chapterSummary,omitempty"`
	Changes          []LedgerChange             `json:"changes,omitempty"`
	Facts            []StoryFact                `json:"facts,omitempty"`
	Protagonist      ProtagonistLedger          `json:"protagonist"`
	Characters       map[string]CharacterLedger `json:"characters"`
	Crises           []CrisisLedger             `json:"crises"`
	VolumeAnchors    []string                   `json:"volumeAnchors,omitempty"`    // 本卷不可逆核心定局大事实（整卷不淘汰）
	RecentMilestones []string                   `json:"recentMilestones,omitempty"` // 近期章节落地事实（滚动保留3-5条）
	Milestones       []string                   `json:"milestones,omitempty"`       // 兼容旧字段
	SeedBank         []SeedLedger               `json:"seedBank,omitempty"`
}

type ProtagonistLedger struct {
	Name           string   `json:"name"`
	PublicIdentity string   `json:"publicIdentity"`
	RevealedSkills []string `json:"revealedSkills"`
	HiddenCards    []string `json:"hiddenCards"`
}

type CharacterLedger struct {
	ID                  string   `json:"id,omitempty"`
	Aliases             []string `json:"aliases,omitempty"`
	LifeState           string   `json:"lifeState,omitempty"` // ALIVE / DEAD / MISSING / UNKNOWN; independent of stage status.
	LastChangedChapter  int      `json:"lastChangedChapter,omitempty"`
	Evidence            string   `json:"evidence,omitempty"`
	RoleType            string   `json:"roleType,omitempty"` // "CORE" (核心骨架/免死), "ACTIVE" (主线涉案), "PASSING" (临时过客)
	Status              string   `json:"status,omitempty"`   // "ACTIVE" (在场活跃), "DORMANT" (场外休眠/闭关/远征), "EXITED" (战死/退隐)
	Location            string   `json:"location,omitempty"` // 场外具体去向（如“镇守北境战场”、“在后山闭关”）
	Attitude            string   `json:"attitude"`
	KnownTruth          string   `json:"knownTruth"`
	LastAppearedChapter int      `json:"lastAppearedChapter"`
}

type CrisisLedger struct {
	ID                 string   `json:"id"`
	Description        string   `json:"description"`
	IntroducedChapter  int      `json:"introducedChapter"`
	Urgency            string   `json:"urgency"`
	Status             string   `json:"status,omitempty"` // OPEN / RESOLVED
	LastChangedChapter int      `json:"lastChangedChapter,omitempty"`
	Evidence           string   `json:"evidence,omitempty"`
	RelatedEntities    []string `json:"relatedEntities,omitempty"`
}

type SeedLedger struct {
	ID                 string   `json:"id"`
	Clue               string   `json:"clue"`
	PlantedChapter     int      `json:"plantedChapter"`
	Status             string   `json:"status"` // "PENDING", "ACTIVATED", "RESOLVED"
	LastChangedChapter int      `json:"lastChangedChapter,omitempty"`
	Evidence           string   `json:"evidence,omitempty"`
	RelatedEntities    []string `json:"relatedEntities,omitempty"`
}

func truncateRunesFromTail(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[len(runes)-limit:])
}

func extractJSONPayload(raw string) string {
	raw = strings.TrimSpace(strings.TrimPrefix(raw, "\uFEFF"))
	if raw == "" {
		return "{}"
	}
	if strings.HasPrefix(raw, "```") {
		lines := strings.Split(raw, "\n")
		if len(lines) >= 2 {
			if strings.HasPrefix(lines[0], "```") {
				lines = lines[1:]
			}
			if len(lines) > 0 && strings.HasPrefix(lines[len(lines)-1], "```") {
				lines = lines[:len(lines)-1]
			}
			raw = strings.TrimSpace(strings.Join(lines, "\n"))
		}
	}
	start := strings.Index(raw, "{")
	end := strings.LastIndex(raw, "}")
	if start >= 0 && end > start {
		raw = raw[start : end+1]
	}
	if repaired, ok := service.RepairJSONSyntax(raw); ok {
		return repaired
	}
	return raw
}

func loadNarrativeLedgerRow(db *gorm.DB, schema *store.SchemaInspector, novelID int64, chapterNumber int) (*NarrativeLedger, int) {
	if db == nil || schema == nil || !schema.TableExists("chapter_narrative_states") || novelID <= 0 {
		return nil, 0
	}
	// All readers, including batch outline generation, must use a valid prefix.
	// Legacy databases without memory jobs retain their original read behavior.
	join, valid := "", ""
	if schema.TableExists("chapter_memory_jobs") {
		reader := &service.Services{DB: db, Schema: schema}
		status, err := reader.StoryMemoryStatus(novelID, chapterNumber)
		if err != nil {
			return nil, 0
		}
		chapterNumber = status.ValidThrough + 1
		join = " JOIN chapter_memory_jobs j ON j.novel_id = s.novel_id AND j.chapter_number = s.chapter_number"
		valid = " AND j.state = 'ready'"
	}
	var row struct {
		ChapterNumber int
		StateJSON     string
	}
	err := db.Raw(`
		SELECT s.chapter_number, s.state_json
		FROM chapter_narrative_states s`+join+`
		WHERE s.novel_id = ? AND s.chapter_number < ?`+valid+`
		ORDER BY s.chapter_number DESC
		LIMIT 1
	`, novelID, chapterNumber).Scan(&row).Error
	if err != nil || row.ChapterNumber <= 0 {
		return nil, 0
	}
	actualChapter := row.ChapterNumber
	rawJSON := row.StateJSON
	if strings.TrimSpace(rawJSON) == "" {
		return nil, actualChapter
	}
	var ledger NarrativeLedger
	if err := json.Unmarshal([]byte(rawJSON), &ledger); err != nil {
		log.Printf("failed to parse narrative ledger JSON for novel %d chapter %d: %v", novelID, actualChapter, err)
		return nil, actualChapter
	}
	if ledger.Characters == nil {
		ledger.Characters = make(map[string]CharacterLedger)
	}
	return &ledger, actualChapter
}

func createInitialNarrativeLedger(db *gorm.DB, schema *store.SchemaInspector, novelID int64) *NarrativeLedger {
	ledger := &NarrativeLedger{
		Protagonist: ProtagonistLedger{
			Name:           "主角",
			PublicIdentity: "未公开/普通身份",
			RevealedSkills: []string{},
			HiddenCards:    []string{},
		},
		Characters: make(map[string]CharacterLedger),
		Crises:     make([]CrisisLedger, 0),
		Milestones: make([]string, 0),
		SeedBank:   make([]SeedLedger, 0),
	}
	if db == nil || schema == nil || novelID <= 0 {
		return ledger
	}

	// Try to locate protagonist from characters or profile tables
	charRows := make([]map[string]any, 0)
	if schema.TableExists("characters") {
		_ = db.Raw(`
			SELECT name, role, identity
			FROM characters
			WHERE novel_id = ?
			ORDER BY CASE WHEN role IN ('PROTAGONIST', '主角', '男主', '女主') THEN 0 ELSE 1 END, id ASC
			LIMIT 10
		`, novelID).Scan(&charRows).Error
	}
	if len(charRows) == 0 && schema.TableExists("novel_character_archives") {
		_ = db.Raw(`
			SELECT character_name AS name, '' AS role, COALESCE(summary, description) AS identity
			FROM novel_character_archives
			WHERE novel_id = ? AND is_active = 1
			ORDER BY id ASC
			LIMIT 10
		`, novelID).Scan(&charRows).Error
	}

	for _, row := range charRows {
		name := strings.TrimSpace(firstPayloadText(row, "name", "character_name"))
		role := strings.ToUpper(strings.TrimSpace(firstPayloadText(row, "role", "role_type")))
		identity := strings.TrimSpace(firstPayloadText(row, "identity", "summary", "description"))
		if name == "" {
			continue
		}
		if role == "PROTAGONIST" || role == "主角" || role == "男主" || role == "女主" || ledger.Protagonist.Name == "主角" {
			ledger.Protagonist.Name = name
			if identity != "" {
				ledger.Protagonist.PublicIdentity = identity
			}
		} else {
			ledger.Characters[name] = CharacterLedger{
				Attitude:            "初次登场/正常往来",
				KnownTruth:          "仅了解表面身份，不知晓主角真实底牌",
				LastAppearedChapter: 0,
			}
		}
	}
	return ledger
}

func (h *CompatHandler) getNarrativeLedger(novelID int64, chapterNumber int) *NarrativeLedger {
	if h == nil || h.services == nil {
		return createInitialNarrativeLedger(nil, nil, novelID)
	}
	if ledger, _ := loadNarrativeLedgerRow(h.services.DB, h.services.Schema, novelID, chapterNumber); ledger != nil {
		return ledger
	}
	return createInitialNarrativeLedger(h.services.DB, h.services.Schema, novelID)
}

func (h *CompatHandler) renderNarrativeLedgerForProse(novelID int64, chapterNumber int, currentOutline string, previousChapterContent string) string {
	ledger := h.getNarrativeLedger(novelID, chapterNumber)
	if ledger == nil {
		return ""
	}
	if h != nil && h.services != nil && h.services.Schema.TableExists("story_memory_archives") {
		archive := h.lastStoryArchive(novelID, chapterNumber)
		if archive.Protagonist.Name != "" {
			ledger = &archive
		}
	}
	brief := compileProseLedger(*ledger, chapterNumber, currentOutline)
	text := brief.text()
	if previous := strings.TrimSpace(previousChapterContent); previous != "" {
		text += "\n\n• 上一章落脚现场：\n" + previous
	}
	return text
}

func (h *CompatHandler) rollNarrativeLedgerForChapter(ctx context.Context, userID, novelID int64, chapterNumber int, title, content, selectedModel string, manualRetry bool) error {
	if novelID <= 0 || chapterNumber <= 0 {
		return fmt.Errorf("invalid novelID %d or chapterNumber %d", novelID, chapterNumber)
	}

	attempt, claimErr := h.services.ClaimStoryMemoryIfNeeded(novelID, chapterNumber, content)
	if err := claimErr; err != nil {
		return err
	}
	if attempt == 0 {
		return nil
	}
	trace := h.services.BeginErrorTrace(service.ApplicationErrorLog{Module: "ledger", Operation: "narrative_ledger_roll", UserID: userID, NovelID: novelID, ChapterNumber: chapterNumber, Model: selectedModel, SourceHash: service.ContentHash(content)}, ctx)
	committed := false
	failure := fmt.Errorf("记忆同步未完成")
	defer func() {
		if committed {
			trace.Finish(nil)
		} else {
			trace.Finish(failure)
		}
		if !committed {
			// 下一次同步重新读取小说的提取设置，失败记录里无需保存备用模型。
			if err := h.services.FailStoryMemory(novelID, chapterNumber, service.ContentHash(content), attempt, "", failure); err != nil {
				log.Printf("record memory failure: %v", err)
			}
		}
	}()
	previous, err := h.readStoryArchive(novelID, chapterNumber)
	if err != nil {
		failure = err
		return failure
	}
	// Only previously verified prose may initialize factual extraction. Planning
	// profiles can already contain future identities, relationships and endings.
	previous = normalizeLedger(previous)
	var prevJSONBytes []byte
	var shortIDMap map[string]string
	// Existing custom v1 templates retain their input shape. Built-in and v2
	// templates receive the compact active-first key index with short ref IDs.
	if customLegacyLedgerRollPrompt(managedPromptContent(h.services, "narrative.ledger.roll.v1"), managedPromptContent(h.services, "narrative.ledger.roll.v2")) {
		prevJSONBytes, _ = json.Marshal(ledgerExtractionContext(previous, chapterNumber, content))
	} else {
		var latestCompaction *ledgerCompactionView
		if policy, policyErr := h.services.LedgerPolicy(novelID); policyErr == nil {
			if row, readErr := h.services.LatestLedgerCompaction(novelID, chapterNumber, ledgerPolicyHash(policy)); readErr == nil && row != nil {
				var view ledgerCompactionView
				if json.Unmarshal([]byte(row.ViewJSON), &view) == nil {
					latestCompaction = &view
				}
			}
		}
		index, idMap := buildLedgerExtractionIndex(previous, content, latestCompaction)
		shortIDMap = idMap
		prevJSONBytes, _ = json.Marshal(index)
	}
	prompt := h.buildNarrativeLedgerRollPrompt(string(prevJSONBytes), chapterNumber, title, content)
	selectedModel = strings.TrimSpace(selectedModel)
	// 页面选中的写作模型仍只用于明确的手动重试。
	baseModel, err := h.writingPostProcessingModel(novelID, "narrative_ledger_roll")
	if err != nil {
		failure = err
		return failure
	}
	fallbackModel := h.services.AI.TaskFallbackModelID("narrative_ledger_roll")
	_, err = extractValidatedNarrativeLedgerWithIDMap(ctx, previous, chapterNumber, title, content, prompt, shortIDMap, func(retry int, prompt string) (string, error) {
		modelID := chooseStoryMemoryExtractionModelWithFallback(retry, baseModel, selectedModel, manualRetry, fallbackModel)
		if modelID == "" {
			return "", fmt.Errorf("没有可用的账本提取模型，请检查后台账本提取或基础模型配置")
		}
		trace.SetModel(modelID)
		var archive NarrativeLedger
		temperature := 0.2
		result, err := h.services.AI.CallWithValidation(ctx, userID, prompt, modelID, nil, generationMaxTokens(nil), &temperature, "narrative_ledger_roll", func(raw string) error {
			var err error
			archive, err = reduceNarrativeLedgerResultWithIDMap(previous, raw, chapterNumber, title, content, shortIDMap)
			return err
		}, func(tx *gorm.DB) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			// Saving and charging either both commit or both roll back. In
			// particular, an edited chapter or replaced job costs nothing.
			archiveJSON, err := json.Marshal(archive)
			if err != nil {
				return err
			}
			stateJSON, err := json.Marshal(projectNarrativeLedger(archive, chapterNumber+1, ""))
			if err != nil {
				return err
			}
			writer := *h.services
			writer.DB = tx
			volumeRow := (&CompatHandler{services: &writer}).agenticCurrentVolumeRow(novelID, chapterNumber)
			volumeID := pickCompatInt64(firstNonNil(volumeRow, "id", "volume_id", "volumeId"), 0)
			return writer.CommitStoryMemory(novelID, chapterNumber, content, string(stateJSON), string(archiveJSON), archive.ChapterSummary, volumeID, attempt)
		})
		return result.Content, err
	}, trace.Record)
	if err != nil {
		failure = err
		return failure
	}
	committed = true
	return nil
}

// manualRetry 只能来自用户明确点击同步/重试，不能由历史失败状态推断。
// 自动生成、自动补账即使失败，也不能悄悄使用页面选中的写作模型。
func chooseStoryMemoryExtractionModel(attempt int, baseModel, selectedModel string, manualRetry bool) string {
	return chooseStoryMemoryExtractionModelWithFallback(attempt, baseModel, selectedModel, manualRetry, "")
}

func chooseStoryMemoryExtractionModelWithFallback(attempt int, baseModel, selectedModel string, manualRetry bool, fallbackModel string) string {
	if manualRetry && attempt > 0 && strings.TrimSpace(selectedModel) != "" {
		return strings.TrimSpace(selectedModel)
	}
	if attempt > 0 && strings.TrimSpace(fallbackModel) != "" {
		return strings.TrimSpace(fallbackModel)
	}
	return strings.TrimSpace(baseModel)
}

func (h *CompatHandler) buildNarrativeLedgerRollPrompt(prevJSON string, chapterNumber int, title, content string) string {
	v2 := managedPromptContent(h.services, "narrative.ledger.roll.v2")
	v1 := managedPromptContent(h.services, "narrative.ledger.roll.v1")
	return renderNarrativeLedgerRollPrompt(v1, v2, prevJSON, chapterNumber, title, content)
}

func renderNarrativeLedgerRollPrompt(v1, v2, prevJSON string, chapterNumber int, title, content string) string {
	template := selectLedgerRollTemplate(v1, v2)
	if customLegacyLedgerRollPrompt(v1, v2) {
		var input map[string]json.RawMessage
		if json.Unmarshal([]byte(prevJSON), &input) == nil {
			// A full-state legacy prompt tends to copy the input schema. Do not
			// give it v2 metadata that would mislabel its output as a delta.
			for _, key := range []string{"schemaVersion", "complete", "sourceChapter", "sourceHash", "changes"} {
				delete(input, key)
			}
			data, _ := json.Marshal(input)
			prevJSON = string(data)
		}
	}
	return renderPromptTemplate(template, map[string]any{
		"previous_ledger_json": prevJSON,
		"chapter_number":       chapterNumber,
		"chapter_title":        title,
		"chapter_content":      content,
	})
}

func customLegacyLedgerRollPrompt(v1, v2 string) bool {
	normalize := func(value string) string { return strings.TrimSpace(strings.ReplaceAll(value, "\r\n", "\n")) }
	return (v2 == "" || normalize(v2) == normalize(service.DefaultNarrativeLedgerRollPromptV2())) && v1 != "" && normalize(v1) != normalize(service.DefaultNarrativeLedgerRollPromptV1())
}

func selectLedgerRollTemplate(v1, v2 string) string {
	template := service.DefaultNarrativeLedgerRollPromptV2()
	// Preserve explicit edits to either managed template. Merely having the
	// old built-in v1 seed in the database must not pin new installs to v1.
	if v2 != "" {
		template = v2
	}
	if customLegacyLedgerRollPrompt(v1, v2) {
		template = v1 + "\n\n兼容审计规则：仍输出旧版账本结构，不要复制输入中的 schemaVersion、complete、sourceChapter、sourceHash、changes 等程序元数据。输入只含筛选出的历史状态；未提供的对象不代表不存在。只更新正文有依据的人物；回忆、梦境和提及不能记为本章真实出场。已解决危机保留原 id 并输出 status:RESOLVED，不能仅从数组删除。未再提及的底牌不代表公开。另输出 facts 数组，每项 entity、aliases、kind、value、evidence（本章原句）、certainty（explicit/claim/inferred）、perspective（说话人/推测者），没有新事实返回 []。"
	}
	return template
}

// renderNarrativeLedgerForOutline renders a full, budget-bounded continuity
// snapshot (active Facts, EndScenes, rolling summaries, crises/seeds, anchors,
// and compacted history) for 5~10 chapter outline and volume planning.
func renderNarrativeLedgerForOutline(db *gorm.DB, schema *store.SchemaInspector, novelID int64, batchStartGlobal int) string {
	if db != nil && schema != nil && novelID > 0 && schema.TableExists("story_memory_archives") {
		reader := &service.Services{DB: db, Schema: schema}
		if rows, err := reader.StoryRecallArchives(novelID, batchStartGlobal); err == nil && len(rows) > 0 {
			if archive, err := storyArchiveFromRows(rows); err == nil {
				policy, policyErr := reader.LedgerPolicy(novelID)
				if policyErr != nil {
					policy = service.DefaultLedgerPolicy()
				}
				h := &CompatHandler{services: reader}
				records, _ := h.ledgerRecordsForTask(novelID, batchStartGlobal, archive, policy)
				summaries := recentStoryChapterSummaries(db, schema, novelID, batchStartGlobal, 5)
				actualChapter := archive.SourceChapter
				if actualChapter <= 0 {
					actualChapter = rows[len(rows)-1].ChapterNumber
				}
				return renderStructuredLedgerForOutline(archive, records, summaries, actualChapter, policy.Budget("outline"))
			}
		}
	}
	ledger, actualChapter := loadNarrativeLedgerRow(db, schema, novelID, batchStartGlobal)
	if ledger == nil {
		return ""
	}
	return renderLedgerForOutline(projectNarrativeLedger(*ledger, batchStartGlobal, ""), actualChapter)
}

// GetNarrativeLedger returns narrative ledger snapshot list and details for a chapter
func (h *CompatHandler) GetNarrativeLedger(c *gin.Context) {
	novelID := paramInt64(c, "novelId")
	if !requireNovelOwner(c, h.services, novelID) {
		return
	}
	if !h.services.Schema.TableExists("chapter_narrative_states") {
		c.JSON(http.StatusOK, gin.H{
			"status":         "success",
			"chapters":       []any{},
			"currentChapter": 0,
			"ledger":         nil,
		})
		return
	}

	type chapterItem struct {
		ChapterNumber int       `json:"chapterNumber"`
		Title         string    `json:"title"`
		UpdatedAt     time.Time `json:"updatedAt"`
		MemoryState   string    `json:"memoryState"`
		LastError     string    `json:"lastError,omitempty"`
	}
	var memoryStatus service.StoryMemoryStatus
	if h.services.Schema.TableExists("chapter_memory_jobs") {
		var err error
		memoryStatus, err = h.services.StoryMemoryStatus(novelID, 0)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": err.Error()})
			return
		}
	}
	memoryByChapter := make(map[int]service.MemoryChapterStatus, len(memoryStatus.Chapters))
	for _, row := range memoryStatus.Chapters {
		memoryByChapter[row.ChapterNumber] = row
	}
	var chapterRows []struct {
		ChapterNumber int       `json:"chapter_number"`
		UpdatedAt     time.Time `json:"updated_at"`
	}
	if h.services.Schema.TableExists("chapters") {
		_ = h.services.DB.Raw(`
			SELECT c.chapter_number, COALESCE(s.updated_at, c.updated_at) AS updated_at
			FROM chapters c
			LEFT JOIN chapter_narrative_states s ON s.novel_id = c.novel_id AND s.chapter_number = c.chapter_number
			WHERE c.novel_id = ? AND TRIM(COALESCE(c.content, '')) <> ''
			ORDER BY c.chapter_number ASC
		`, novelID).Scan(&chapterRows).Error
	} else {
		_ = h.services.DB.Raw(`
			SELECT chapter_number, updated_at
			FROM chapter_narrative_states
			WHERE novel_id = ?
			ORDER BY chapter_number ASC
		`, novelID).Scan(&chapterRows).Error
	}

	titleMap := map[int]string{}
	if h.services.Schema.TableExists("chapters") {
		var titles []struct {
			ChapterNumber int    `json:"chapter_number"`
			Title         string `json:"title"`
		}
		_ = h.services.DB.Raw(`
			SELECT chapter_number, title
			FROM chapters
			WHERE novel_id = ?
		`, novelID).Scan(&titles).Error
		for _, t := range titles {
			titleMap[t.ChapterNumber] = t.Title
		}
	}

	chapters := make([]chapterItem, 0, len(chapterRows))
	for _, row := range chapterRows {
		t := titleMap[row.ChapterNumber]
		if t == "" {
			t = fmt.Sprintf("第%d章", row.ChapterNumber)
		}
		memoryState := "ready"
		lastError := ""
		if h.services.Schema.TableExists("chapter_memory_jobs") {
			memoryState = "stale"
			if state, ok := memoryByChapter[row.ChapterNumber]; ok {
				memoryState, lastError = state.State, state.LastError
				if memoryState == "ready" && state.LegacyThrough > row.ChapterNumber {
					memoryState = "legacy"
				}
			}
		}
		chapters = append(chapters, chapterItem{
			ChapterNumber: row.ChapterNumber,
			Title:         t,
			UpdatedAt:     row.UpdatedAt,
			MemoryState:   memoryState,
			LastError:     lastError,
		})
	}

	targetChapter := 0
	if reqCh := c.Query("chapterNumber"); strings.TrimSpace(reqCh) != "" {
		targetChapter, _ = strconv.Atoi(reqCh)
	}
	if targetChapter <= 0 && len(chapterRows) > 0 {
		targetChapter = chapterRows[len(chapterRows)-1].ChapterNumber
	}

	var stateJSON string
	memoryState := "missing"
	memoryError := ""
	legacyThrough := 0
	if targetChapter > 0 && h.services.Schema.TableExists("chapter_memory_jobs") {
		memoryState = "stale"
		if state, ok := memoryByChapter[targetChapter]; ok {
			memoryState, memoryError = state.State, state.LastError
			legacyThrough = state.LegacyThrough
			if memoryState == "ready" && state.LegacyThrough > targetChapter {
				memoryState = "legacy"
				memoryError = fmt.Sprintf("旧图谱已经迁移，接续账本在第%d章末；从第%d章继续写无需重新同步旧正文。第%d章没有独立历史快照，可查看迁移末章账本。", state.LegacyThrough, state.LegacyThrough+1, targetChapter)
			}
		}
	}
	if targetChapter > 0 && (memoryState == "ready" || !h.services.Schema.TableExists("chapter_memory_jobs")) {
		_ = h.services.DB.Raw(`
			SELECT state_json
			FROM chapter_narrative_states
			WHERE novel_id = ? AND chapter_number = ?
			LIMIT 1
		`, novelID, targetChapter).Scan(&stateJSON).Error
	}

	var ledger *NarrativeLedger
	if strings.TrimSpace(stateJSON) != "" {
		var l NarrativeLedger
		if err := json.Unmarshal([]byte(stateJSON), &l); err == nil {
			ledger = &l
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"status":         "success",
		"chapters":       chapters,
		"currentChapter": targetChapter,
		"ledger":         ledger,
		"memoryState":    memoryState,
		"memoryError":    memoryError,
		"validThrough":   memoryStatus.ValidThrough,
		"legacyThrough":  legacyThrough,
		"graphMigration": memoryStatus.GraphMigration,
	})
}

// SaveNarrativeLedger saves manual adjustments to a chapter narrative ledger
func (h *CompatHandler) SaveNarrativeLedger(c *gin.Context) {
	novelID := paramInt64(c, "novelId")
	if !requireNovelOwner(c, h.services, novelID) {
		return
	}
	var payload struct {
		ChapterNumber int              `json:"chapterNumber"`
		Ledger        *NarrativeLedger `json:"ledger"`
	}
	if err := c.ShouldBindJSON(&payload); err != nil || payload.ChapterNumber <= 0 || payload.Ledger == nil {
		c.JSON(http.StatusOK, gin.H{"status": "error", "message": "参数错误：缺少合法 chapterNumber 或 ledger 数据"})
		return
	}

	if !h.services.Schema.TableExists("chapter_narrative_states") {
		c.JSON(http.StatusOK, gin.H{"status": "error", "message": "chapter_narrative_states 表不存在"})
		return
	}
	if h.services.Schema.TableExists("chapter_memory_jobs") {
		status, err := h.services.StoryMemoryStatus(novelID, payload.ChapterNumber+1)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": err.Error()})
			return
		}
		if status.ValidThrough < payload.ChapterNumber {
			c.JSON(http.StatusConflict, gin.H{"status": "error", "message": "当前章节账本尚未同步完成，请先重试故事记忆同步"})
			return
		}
	}

	previous, err := h.readStoryArchive(novelID, payload.ChapterNumber+1)
	if err != nil {
		c.JSON(http.StatusConflict, gin.H{"status": "error", "message": err.Error()})
		return
	}
	var saved struct{ StateJSON string }
	_ = h.services.DB.Table("chapter_narrative_states").Select("state_json").Where("novel_id = ? AND chapter_number = ?", novelID, payload.ChapterNumber).Take(&saved).Error
	var visible NarrativeLedger
	_ = json.Unmarshal([]byte(saved.StateJSON), &visible)
	var chapter struct{ Content string }
	if err := h.services.DB.Table("chapters").Select("content").Where("novel_id = ? AND chapter_number = ?", novelID, payload.ChapterNumber).Take(&chapter).Error; err != nil {
		c.JSON(http.StatusConflict, gin.H{"status": "error", "message": "无法读取本章正文"})
		return
	}
	archive := mergeAuthorLedgerOverride(previous, visible, *payload.Ledger, payload.ChapterNumber, chapter.Content)
	snapshot := projectNarrativeLedger(archive, payload.ChapterNumber+1, "")
	stateJSONBytes, err := json.Marshal(snapshot)
	if err != nil {
		c.JSON(http.StatusConflict, gin.H{"status": "error", "message": err.Error()})
		return
	}
	archiveBytes, err := json.Marshal(archive)
	if err != nil {
		c.JSON(http.StatusConflict, gin.H{"status": "error", "message": err.Error()})
		return
	}
	stateJSON := string(stateJSONBytes)
	volumeRow := h.agenticCurrentVolumeRow(novelID, payload.ChapterNumber)
	volumeID := pickCompatInt64(firstNonNil(volumeRow, "id", "volume_id", "volumeId"), 0)
	if err := h.services.SaveStoryMemoryOverride(novelID, payload.ChapterNumber, stateJSON, string(archiveBytes), volumeID); err != nil {
		c.JSON(http.StatusConflict, gin.H{"status": "error", "message": "保存账本失败：" + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "叙事状态账本保存成功",
		"data": gin.H{
			"chapterNumber": payload.ChapterNumber,
			"ledger":        snapshot,
		},
	})
}
