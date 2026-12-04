package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"

	"novel-backend-go/internal/service"
)

type importedLedgerResult struct {
	SchemaVersion  int            `json:"schemaVersion"`
	ChapterSummary string         `json:"chapterSummary"`
	Changes        []LedgerChange `json:"changes"`
}

func buildImportedMemoryPrompt(previous NarrativeLedger, chapters []service.ImportedMemoryChapter) string {
	var text strings.Builder
	for _, chapter := range chapters {
		fmt.Fprintf(&text, "\n【第%d章：%s】\n%s\n", chapter.ChapterNumber, chapter.Title, chapter.Content)
	}
	start, end := chapters[0].ChapterNumber, chapters[len(chapters)-1].ChapterNumber
	input := ledgerExtractionContext(previous, start, text.String())
	// A batch can resolve any prior pressure. The small writing projection must
	// not hide unresolved crises from the model that updates the full archive.
	input.Crises = append([]CrisisLedger{}, previous.Crises...)
	encoded, _ := json.Marshal(input)
	// Reuse the established ledger semantics, but request one cumulative delta
	// for the entire import batch rather than per-chapter deltas.
	rules := renderNarrativeLedgerRollPrompt("", service.DefaultNarrativeLedgerRollPromptV2(), string(encoded), end, fmt.Sprintf("导入正文第%d-%d章", start, end), text.String())
	return rules + ledgerJSONOutputRules + fmt.Sprintf(`

【本次是导入正文集中整理，不是逐章记账】
请一次通读全部第%d-%d章，为紧接第%d章之后的续写建立一份累计故事账本。正文按章号分隔，必须综合整批剧情；不得要求逐章输出，不要为每章生成摘要或 changes。
只输出一份全批次账本增量，格式为：
{"schemaVersion":2,"chapterSummary":"本批整体剧情及结尾衔接现场","changes":[]}
chapterSummary 用一段话概括本批重要变化，并具体说明末章结尾场景、人物位置、正在发生的事和未完成动作。
changes 是本批次按剧情发生顺序排列的关键变化。只记录当前仍影响续写的主要人物状态/关系/认知、主角状态、重要事实、危机、约定和伏笔。新人物只要在本批任一章节真实出现即可记录；更新人物状态时可综合本批之前章节已确认的身份，不要求人物姓名必须在状态变化所在的末章再次出现。每项 evidence 必须是本批任一章的原文依据。
重点核对最后3章和最后场景，确保账本准确表达导入结尾时各条剧情线的最新现场。
综合批内剧情顺序更新旧账：本批已明确解除的危机标为 RESOLVED，已公开的底牌、已转交的物品更新到最终状态；不要遗漏会影响结尾状态的变化。跨章节的同一角色、危机和线索沿用已有身份，不要重复新建。
只以本批正文和之前已整理账本为依据。禁止把全书大纲、卷人设中的未来身份、隐藏真相、预定结局当成已发生事实；传言、猜测、回忆和梦境不得改变当前世界状态。上一份账本中本批未变化的内容由程序保留。只输出完整JSON，不输出逐章结果、正文、Markdown或解释。`, start, end, end)
}

// A single model delta summarizes the complete imported batch. This avoids
// chapter-local validation rejecting a character introduced earlier in it.
func reduceImportedMemory(previous NarrativeLedger, raw string, chapters []service.ImportedMemoryChapter) (NarrativeLedger, map[int]string, error) {
	if len(chapters) == 0 {
		return NarrativeLedger{}, nil, fmt.Errorf("导入账本批次没有正文")
	}
	delta, err := decodeLedgerDelta(raw)
	if err != nil {
		return NarrativeLedger{}, nil, fmt.Errorf("导入资料返回的JSON不完整：%w", err)
	}
	var batchText strings.Builder
	for _, chapter := range chapters {
		fmt.Fprintf(&batchText, "\n【第%d章：%s】\n%s\n", chapter.ChapterNumber, chapter.Title, chapter.Content)
	}
	end := chapters[len(chapters)-1].ChapterNumber
	content := batchText.String()
	state, err := applyImportedLedgerDelta(previous, delta, end, content)
	if err != nil {
		return NarrativeLedger{}, nil, fmt.Errorf("导入第%d-%d章账本合并失败：%w", chapters[0].ChapterNumber, end, err)
	}
	if strings.TrimSpace(state.Protagonist.Name) == "" {
		return NarrativeLedger{}, nil, fmt.Errorf("导入资料尚未识别正文中的主角姓名")
	}
	state.Complete = true
	state.MigrationSource = "imported_prose"
	return state, map[int]string{end: delta.ChapterSummary}, nil
}

// Imported prose is summarized as one batch. Individual noisy changes are
// isolated by applyLedgerDelta so one bad item cannot abort a multi-chapter import.
func applyImportedLedgerDelta(previous NarrativeLedger, delta LedgerDelta, chapter int, content string) (NarrativeLedger, error) {
	state, err := applyLedgerDelta(previous, delta, chapter, content)
	if err != nil {
		return NarrativeLedger{}, err
	}
	if strings.TrimSpace(state.Protagonist.Name) == "" {
		return NarrativeLedger{}, fmt.Errorf("导入资料尚未识别正文中的主角姓名")
	}
	state.Complete = true
	return state, nil
}

func importedContextLimitError(err error) bool {
	if err == nil {
		return false
	}
	text := strings.ToLower(err.Error())
	for _, phrase := range []string{"context_length", "context length", "context window", "maximum context", "too many tokens", "input too long", "prompt is too long", "prompt too long", "input tokens exceed", "request too large", "上下文过长", "超出上下文", "超过上下文", "输入过长"} {
		if strings.Contains(text, phrase) {
			return true
		}
	}
	if strings.Contains(text, "input token count") && strings.Contains(text, "exceed") {
		return true
	}
	return false
}

// Unknown provider capacities use a bounded text budget, configurable for the
// installation. A provider's explicit context rejection reduces the batch;
// it never causes sampling/truncation or a hidden per-chapter rebuild.
func (h *CompatHandler) syncImportedMemoryOnce(ctx context.Context, userID, novelID int64, status service.StoryMemoryStatus, selectedModel string, manualRetry bool) error {
	budget := pickCompatInt(h.services.AI.SystemConfig("import_memory_input_chars", "200000"), 200000)
	budget = max(20000, min(200000, budget))
	chapters, err := h.services.ImportedMemoryBatch(novelID, status, budget)
	if err != nil || len(chapters) == 0 {
		return err
	}
	for {
		err = h.rollImportedMemory(ctx, userID, novelID, chapters, selectedModel, manualRetry)
		if !importedContextLimitError(err) || len(chapters) <= 1 {
			return err
		}
		chapters = chapters[:max(1, len(chapters)/2)]
	}
}

func (h *CompatHandler) rollImportedMemory(ctx context.Context, userID, novelID int64, chapters []service.ImportedMemoryChapter, selectedModel string, manualRetry bool) (failure error) {
	ticket, err := h.services.ClaimImportedMemory(novelID, chapters)
	if err != nil || ticket == nil {
		return err
	}
	end := chapters[len(chapters)-1].ChapterNumber
	trace := h.services.BeginErrorTrace(service.ApplicationErrorLog{Module: "ledger", Operation: "import_story_memory", UserID: userID, NovelID: novelID, ChapterNumber: end, Model: selectedModel}, ctx)
	defer func() {
		trace.Finish(failure)
		if failure != nil {
			_ = h.services.FailImportedMemory(ticket, failure)
		}
	}()
	previous, err := h.readStoryArchive(novelID, chapters[0].ChapterNumber)
	if err != nil {
		return err
	}
	if previous.Protagonist.Name == "" {
		// Planning profiles may contain unwritten future state. Bootstrap facts
		// exclusively from saved prose instead of the character generator.
		previous = NarrativeLedger{SchemaVersion: 2, Characters: map[string]CharacterLedger{}}
	}
	selectedModel = strings.TrimSpace(selectedModel)
	// 导入整理与普通账本提取共用小说的提取设置及后台路由。
	baseModel, err := h.writingPostProcessingModel(novelID, "import_story_memory")
	if err != nil {
		return err
	}
	fallbackModel := h.services.AI.TaskFallbackModelID("import_story_memory")
	outputTokens := defaultAIGenerationMaxTokens
	prompt := buildImportedMemoryPrompt(previous, chapters)
	basePrompt := prompt
	for attempt := 0; attempt < 2; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		modelID := chooseStoryMemoryExtractionModelWithFallback(attempt, baseModel, selectedModel, manualRetry, fallbackModel)
		trace.SetModel(modelID)
		var result service.AICallResult
		var state NarrativeLedger
		var summaries map[int]string
		var err error
		if modelID == "" {
			err = fmt.Errorf("没有可用的账本提取模型，请检查后台账本提取或基础模型配置")
		} else {
			temperature := 0.2
			result, err = h.services.AI.CallWithValidation(ctx, userID, prompt, modelID, nil, &outputTokens, &temperature, "import_story_memory", func(raw string) error {
				var err error
				state, summaries, err = reduceImportedMemory(previous, raw, chapters)
				return err
			}, func(tx *gorm.DB) error {
				if err := ctx.Err(); err != nil {
					return err
				}
				stateJSON, err := json.Marshal(projectNarrativeLedger(state, end+1, ""))
				if err != nil {
					return err
				}
				archiveJSON, err := json.Marshal(state)
				if err != nil {
					return err
				}
				writer := *h.services
				writer.DB = tx
				return writer.CommitImportedMemory(ticket, string(stateJSON), string(archiveJSON), summaries)
			})
		}
		var rejected *service.AIOutputValidationError
		if err != nil && !errors.As(err, &rejected) {
			trace.Record(attempt+1, "MODEL_CALL_FAILED", "", err)
			var settlement *service.AISettlementError
			if errors.As(err, &settlement) || ctx.Err() != nil {
				return err
			}
			// 长篇导入调用失败不自动重复付费；用户手动重试时才允许切换页面模型。
			if attempt == 0 && manualRetry && selectedModel != "" && selectedModel != baseModel && !importedContextLimitError(err) {
				continue
			}
			return err
		}
		if rejected != nil {
			trace.Record(attempt+1, "LEDGER_VALIDATION_FAILED", result.Content, err)
			if attempt == 1 {
				return err
			}
			prompt = basePrompt + "\n\n【上次结果未通过校验】\n" + truncateRunes(err.Error(), 1000) + "\n请对照完整正文重新提取，保持每条变化在实际发生章内，返回完整JSON。不要通过把人物说法改为旁白事实来消除错误。"
			continue
		}
		return nil
	}
	return fmt.Errorf("导入续写资料整理未完成")
}

// Finalization already invokes AI. Finish import preparation there, so entering
// the studio normally reuses the checkpoint rather than asking for 50 repairs.
func (h *CompatHandler) prepareImportedMemory(ctx context.Context, userID, novelID int64, model string) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		status, err := h.services.StoryMemoryStatus(novelID, 0)
		if err != nil || status.ImportPreparation == nil || status.ImportPreparation.PendingCount == 0 {
			return err
		}
		if err := h.syncImportedMemoryOnce(ctx, userID, novelID, status, model, false); err != nil {
			return err
		}
		next, err := h.services.StoryMemoryStatus(novelID, 0)
		if err != nil {
			return err
		}
		if next.PendingCount >= status.PendingCount && next.PendingFrom <= status.PendingFrom {
			return fmt.Errorf("续写资料尚未就绪，请重新检查后重试")
		}
	}
}
