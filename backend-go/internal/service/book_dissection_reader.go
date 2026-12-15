package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"novel-backend-go/internal/model"
)

// ================================================================
// L4 阅读台：单章朱批精拆、单弧精批、划词问书
// ================================================================

type AnnotateChapterResult struct {
	Analysis   []model.BDAnalysisGroup  `json:"analysis"`
	Marginalia []model.BDMarginaliaItem `json:"marginalia"`
	ModelID    string                   `json:"modelId"`
}

func (s *BookDissectionService) AnnotateChapterStream(
	ctx context.Context,
	userID, bookID int64,
	chapterNo int,
	modelID string,
	onProgress func(delta string) error,
) (*AnnotateChapterResult, error) {
	book, err := s.requireBookOwner(userID, bookID)
	if err != nil {
		return nil, err
	}
	var ch model.BDChapter
	if err := s.db.Where("book_id = ? AND chapter_no = ?", bookID, chapterNo).First(&ch).Error; err != nil {
		return nil, errors.New("未找到该章节")
	}
	var paras []string
	if ch.Paragraphs != nil {
		_ = json.Unmarshal([]byte(*ch.Paragraphs), &paras)
	}
	if len(paras) == 0 {
		return nil, errors.New("该章节原文已清理，无法执行段落级精批")
	}

	var numbered strings.Builder
	for idx, p := range paras {
		numbered.WriteString(fmt.Sprintf("[P%d] %s\n", idx+1, p))
	}
	cardSummary := "暂无结构卡摘要"
	var cardRow model.BDChapterCard
	if err := s.db.Where("chapter_id = ?", ch.ID).First(&cardRow).Error; err == nil && cardRow.CardJSON != "" {
		cardSummary = cardRow.CardJSON
	}

	_, resolvedDeep, _, _ := s.resolveModelsForDissection("", modelID)
	prompt := buildL4ChapterAnnotatePrompt(book.Title, ch.ChapterNo, ch.Title, truncateRunes(cardSummary, 1500), truncateRunes(numbered.String(), 16000))

	var parsed struct {
		Analysis   []model.BDAnalysisGroup  `json:"analysis"`
		Marginalia []model.BDMarginaliaItem `json:"marginalia"`
	}
	maxTok := 4096
	temp := 0.3

	res, err := s.ai.StreamMessagesWithValidation(
		ctx,
		userID,
		[]AIMessage{{Role: "user", Content: prompt}},
		resolvedDeep,
		nil,
		&maxTok,
		&temp,
		"book_dissection.chapter_annotate",
		func(chunk string) error {
			if onProgress != nil {
				return onProgress(chunk)
			}
			return nil
		},
		func(full string) error {
			return decodeJSONStrict(full, &parsed)
		},
	)
	if err != nil {
		return nil, err
	}

	// 规范化朱批 ID 与来源，保留已有用户自记朱批
	existingUserMarg := []model.BDMarginaliaItem{}
	var existing model.BDChapterAnnotation
	hasExisting := s.db.Where("chapter_id = ?", ch.ID).First(&existing).Error == nil
	if hasExisting && existing.MarginaliaJSON != "" {
		var old []model.BDMarginaliaItem
		if json.Unmarshal([]byte(existing.MarginaliaJSON), &old) == nil {
			for _, m := range old {
				if m.Source == "user" {
					existingUserMarg = append(existingUserMarg, m)
				}
			}
		}
	}

	nowTag := time.Now().UnixMilli()
	finalMarg := make([]model.BDMarginaliaItem, 0, len(parsed.Marginalia)+len(existingUserMarg))
	for i, m := range parsed.Marginalia {
		m.ID = fmt.Sprintf("ai-%d-%d", nowTag, i)
		m.Source = "ai"
		if m.ParaIndex < 1 {
			m.ParaIndex = 1
		}
		if m.ParaIndex > len(paras) {
			m.ParaIndex = len(paras)
		}
		finalMarg = append(finalMarg, m)
	}
	finalMarg = append(finalMarg, existingUserMarg...)

	aBytes, _ := json.Marshal(parsed.Analysis)
	mBytes, _ := json.Marshal(finalMarg)

	if !hasExisting {
		_ = s.db.Create(&model.BDChapterAnnotation{
			BookID:         bookID,
			ChapterID:      ch.ID,
			ChapterNo:      ch.ChapterNo,
			AnalysisJSON:   string(aBytes),
			MarginaliaJSON: string(mBytes),
			UserNotesJSON:  "[]",
			ModelID:        res.ModelID,
		}).Error
	} else {
		_ = s.db.Model(&existing).Updates(map[string]any{
			"analysis_json":   string(aBytes),
			"marginalia_json": string(mBytes),
			"model_id":        res.ModelID,
		}).Error
	}
	_ = s.db.Model(&model.BDChapter{}).Where("id = ?", ch.ID).Update("annotated", true).Error

	return &AnnotateChapterResult{
		Analysis:   parsed.Analysis,
		Marginalia: finalMarg,
		ModelID:    res.ModelID,
	}, nil
}

// ReviewArcStream 单弧精批流
func (s *BookDissectionService) ReviewArcStream(
	ctx context.Context,
	userID, bookID, arcID int64,
	modelID string,
	onChunk func(delta string) error,
) (string, error) {
	book, err := s.requireBookOwner(userID, bookID)
	if err != nil {
		return "", err
	}
	var arc model.BDArc
	if err := s.db.Where("id = ? AND book_id = ?", arcID, bookID).First(&arc).Error; err != nil {
		return "", errors.New("未找到该剧情弧")
	}

	var cards []model.BDChapterCard
	_ = s.db.Where("book_id = ? AND chapter_no >= ? AND chapter_no <= ?", bookID, arc.StartNo, arc.EndNo).
		Order("chapter_no ASC").Find(&cards).Error
	var sb strings.Builder
	for _, c := range cards {
		var p model.BDChapterCardPayload
		if json.Unmarshal([]byte(c.CardJSON), &p) == nil {
			sb.WriteString(fmt.Sprintf("第%d章[%s|张力%d|情绪%+d]: %s（意图：%s）\n",
				c.ChapterNo, p.Function.Primary, p.Tension, p.Mood, p.Summary, p.AuthorIntent))
		}
	}

	prompt := fmt.Sprintf(`你是资深长篇网文主编。请对《%s》的剧情弧「%s」（第%d-%d章）做深度结构复盘。

【弧概览】目标=%s；阻碍=%s；高潮=第%d章；公式=%s
【弧内逐章摘要】
%s

【输出要求】
用清晰 Markdown 输出：1.本弧的核心引擎与节奏波浪 2.起势/压抑/反转/余波四段实操拆解（必须带 [[第N章]] 锚点） 3.可直接复用到新书的 6 步骨架 4.如果流改进点。`,
		book.Title, arc.Name, arc.StartNo, arc.EndNo, arc.Goal, arc.Obstacle, arc.ClimaxNo, arc.Formula, truncateRunes(sb.String(), 14000))

	_, resolvedDeep, _, _ := s.resolveModelsForDissection("", modelID)
	maxTok := 3072
	temp := 0.35
	res, err := s.ai.StreamMessages(ctx, userID, []AIMessage{{Role: "user", Content: prompt}}, resolvedDeep, &maxTok, &temp, "book_dissection.arc_review", onChunk)
	if err != nil {
		return "", err
	}
	_ = s.db.Model(&arc).Update("deep_review_md", res.Content).Error
	return res.Content, nil
}

// AskPassageStream 阅读台划词问书流
func (s *BookDissectionService) AskPassageStream(
	ctx context.Context,
	userID, bookID int64,
	chapterNo int,
	selectedText string,
	paraStart, paraEnd int,
	question, modelID string,
	onChunk func(delta string) error,
) (string, error) {
	book, err := s.requireBookOwner(userID, bookID)
	if err != nil {
		return "", err
	}
	var ch model.BDChapter
	if err := s.db.Where("book_id = ? AND chapter_no = ?", bookID, chapterNo).First(&ch).Error; err != nil {
		return "", errors.New("未找到该章节")
	}
	var paras []string
	if ch.Paragraphs != nil {
		_ = json.Unmarshal([]byte(*ch.Paragraphs), &paras)
	}
	ctxStart := maxInt(0, paraStart-3)
	ctxEnd := minInt(len(paras), paraEnd+2)
	contextSnippet := ""
	if ctxStart < ctxEnd {
		contextSnippet = strings.Join(paras[ctxStart:ctxEnd], "\n")
	}
	if strings.TrimSpace(question) == "" {
		question = "这段作者为什么这样写？用了什么技巧，我写自己的小说时怎么套用？"
	}

	_, resolvedDeep, _, _ := s.resolveModelsForDissection("", modelID)
	prompt := buildAskPassagePrompt(book.Title, ch.ChapterNo, ch.Title, truncateRunes(selectedText, 1200), truncateRunes(contextSnippet, 2400), question)
	maxTok := 1600
	temp := 0.4
	res, err := s.ai.StreamMessages(ctx, userID, []AIMessage{{Role: "user", Content: prompt}}, resolvedDeep, &maxTok, &temp, "book_dissection.ask_passage", onChunk)
	if err != nil {
		return "", err
	}
	return res.Content, nil
}

// ================================================================
// 10 类专题报告流式生成
// ================================================================

func (s *BookDissectionService) GenerateReportStream(
	ctx context.Context,
	userID, bookID int64,
	kind, modelID string,
	onChunk func(delta string) error,
) (*ReportDTO, float64, error) {
	book, err := s.requireBookOwner(userID, bookID)
	if err != nil {
		return nil, 0, err
	}
	def := FindReportKind(kind)
	if def == nil {
		return nil, 0, errors.New("不支持的专题报告类型")
	}

	var ctxSB strings.Builder
	ctxSB.WriteString(s.buildL2SummaryText(bookID))
	if kind == "opening" || kind == "craft" {
		ctxSB.WriteString("\n【关键章节原文参考】\n")
		ctxSB.WriteString(s.loadFirstChaptersText(bookID, 3, 8000))
	}

	_, resolvedDeep, _, _ := s.resolveModelsForDissection("", modelID)
	prompt := buildReportPrompt(book.Title, *def, truncateRunes(ctxSB.String(), 22000))

	var report model.BDReport
	maxTok := 4096
	temp := 0.35
	var summary []string
	var body string
	result, callErr := s.ai.StreamMessagesWithValidation(ctx, userID, []AIMessage{{Role: "user", Content: prompt}}, resolvedDeep, nil, &maxTok, &temp, "book_dissection.report."+kind, onChunk, func(content string) error {
		summary, body = splitReportSummaryAndBody(content)
		if strings.TrimSpace(body) == "" {
			return errors.New("报告正文为空")
		}
		return nil
	}, func(tx *gorm.DB) error {
		if err := tx.Select("id").Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND user_id = ?", bookID, userID).Take(&model.BDBook{}).Error; err != nil {
			return err
		}
		pts, _ := json.Marshal(summary)
		err := tx.Where("book_id = ? AND kind = ?", bookID, kind).Order("id DESC").Take(&report).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			report = model.BDReport{BookID: bookID, Kind: kind, Title: def.Title, SummaryPointsJSON: string(pts), ContentMD: body, Status: "DONE", ModelID: resolvedDeep}
			return tx.Create(&report).Error
		}
		if err != nil {
			return err
		}
		return tx.Model(&report).Updates(map[string]any{
			"summary_points_json": string(pts), "content_md": body, "status": "DONE",
			"model_id": resolvedDeep, "user_edited": false, "error_msg": "",
		}).Error
	})
	if callErr != nil {
		return nil, 0, callErr
	}
	dto := toReportDTO(report)
	return &dto, result.Cost, nil
}

func splitReportSummaryAndBody(raw string) ([]string, string) {
	const sep = "---REPORT---"
	idx := strings.Index(raw, sep)
	if idx < 0 {
		return []string{}, strings.TrimSpace(raw)
	}
	head := strings.TrimSpace(raw[:idx])
	body := strings.TrimSpace(raw[idx+len(sep):])
	var parsed struct {
		SummaryPoints []string `json:"summaryPoints"`
	}
	if decodeJSONStrict(head, &parsed) == nil && len(parsed.SummaryPoints) > 0 {
		return parsed.SummaryPoints, body
	}
	return []string{}, body
}

// ================================================================
// 模板提取与去原作化脱壳
// ================================================================

type ExtractTemplateInput struct {
	Type       string         `json:"type"` // opening | pacing | payoff_chain | plot_unit | character | golden_finger | scene_craft
	Name       string         `json:"name"`
	StageTags  []string       `json:"stageTags"`
	SourceData map[string]any `json:"sourceData"`
	StartNo    int            `json:"startNo,omitempty"`
	EndNo      int            `json:"endNo,omitempty"`
	ModelID    string         `json:"modelId,omitempty"`
}

func (s *BookDissectionService) ExtractTemplate(ctx context.Context, userID, bookID int64, input ExtractTemplateInput) (*TemplateDTO, error) {
	book, err := s.requireBookOwner(userID, bookID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(input.Type) == "" {
		input.Type = "plot_unit"
	}
	srcData := input.SourceData
	// 若是按心电图区间框选提取节奏模板，自动组装区间章节结构卡
	if len(srcData) == 0 && input.StartNo > 0 && input.EndNo >= input.StartNo {
		var cards []model.BDChapterCard
		_ = s.db.Where("book_id = ? AND chapter_no >= ? AND chapter_no <= ?", bookID, input.StartNo, input.EndNo).
			Order("chapter_no ASC").Find(&cards).Error
		rows := make([]map[string]any, 0, len(cards))
		for _, c := range cards {
			var p model.BDChapterCardPayload
			if json.Unmarshal([]byte(c.CardJSON), &p) == nil {
				rows = append(rows, map[string]any{
					"chapterNo": c.ChapterNo,
					"function":  p.Function.Primary,
					"tension":   p.Tension,
					"mood":      p.Mood,
					"summary":   p.Summary,
				})
			}
		}
		srcData = map[string]any{
			"chapterRange":  fmt.Sprintf("第%d-%d章", input.StartNo, input.EndNo),
			"totalChapters": len(rows),
			"chapters":      rows,
		}
		if strings.TrimSpace(input.Name) == "" {
			input.Name = fmt.Sprintf("第%d-%d章·剧情节奏模板", input.StartNo, input.EndNo)
		}
	}
	if len(srcData) == 0 {
		return nil, errors.New("缺少可提炼的源数据")
	}
	if strings.TrimSpace(input.Name) == "" {
		input.Name = templateTypeLabel(input.Type)
	}
	origB, _ := json.Marshal(srcData)
	_, resolvedDeep, _, _ := s.resolveModelsForDissection("", input.ModelID)
	tpl, _, err := s.createDeorigTemplate(ctx, userID, book, input.Type, input.Name, input.StageTags, string(origB), resolvedDeep)
	return tpl, err
}

func (s *BookDissectionService) createDeorigTemplate(
	ctx context.Context,
	userID int64,
	book *model.BDBook,
	tplType, name string,
	stageTags []string,
	originalJSON, modelID string,
) (*TemplateDTO, float64, error) {
	forbidden := s.collectBookProperNouns(book.ID)
	prompt := buildTemplateDeorigPrompt(book.Title, tplType, name, truncateRunes(originalJSON, 8000), strings.Join(forbidden, "、"))
	var deorigObj map[string]any
	maxTok := 2048
	temp := 0.2
	var row model.BDTemplate
	res, err := s.ai.CallMessagesWithValidation(ctx, userID, []AIMessage{{Role: "user", Content: prompt}}, modelID, nil, &maxTok, &temp, "book_dissection.template_deorig", func(content string) error {
		return decodeJSONStrict(content, &deorigObj)
	}, func(tx *gorm.DB) error {
		deorigB, _ := json.Marshal(deorigObj)
		residuals := s.ScanResidualTerms(book.ID, string(deorigB))
		resB, _ := json.Marshal(residuals)
		stageB, _ := json.Marshal(normalizeStringSlice(stageTags))

		bookID := book.ID
		row = model.BDTemplate{
			UserID:            userID,
			BookID:            &bookID,
			BookTitle:         book.Title,
			Type:              tplType,
			Name:              name,
			GenreTags:         firstNonBlankStr(book.GenreTags, "[]"),
			StageTags:         string(stageB),
			OriginalJSON:      originalJSON,
			DeorigJSON:        string(deorigB),
			ResidualTermsJSON: string(resB),
			Status:            "DRAFT",
		}
		return tx.Create(&row).Error
	})
	if err != nil {
		return nil, 0, err
	}
	dto := toTemplateDTO(row)
	return &dto, res.Cost, nil
}

// ReDeorigTemplate 针对残留专名触发二次 AI 脱壳
func (s *BookDissectionService) ReDeorigTemplate(ctx context.Context, userID, tplID int64, modelID string) (*TemplateDTO, error) {
	var row model.BDTemplate
	if err := s.db.Where("id = ? AND user_id = ?", tplID, userID).First(&row).Error; err != nil {
		return nil, errors.New("未找到该模板")
	}
	forbidden := []string{}
	if row.BookID != nil {
		forbidden = s.collectBookProperNouns(*row.BookID)
	}
	var residuals []string
	_ = json.Unmarshal([]byte(row.ResidualTermsJSON), &residuals)
	allForbidden := normalizeStringSlice(append(forbidden, residuals...))

	_, resolvedDeep, _, _ := s.resolveModelsForDissection("", modelID)
	prompt := buildTemplateDeorigPrompt(row.BookTitle, row.Type, row.Name, row.DeorigJSON, strings.Join(allForbidden, "、"))
	var deorigObj map[string]any
	maxTok := 2048
	temp := 0.2
	_, err := s.ai.CallMessagesWithValidation(ctx, userID, []AIMessage{{Role: "user", Content: prompt}}, resolvedDeep, nil, &maxTok, &temp, "book_dissection.template_deorig", func(content string) error {
		return decodeJSONStrict(content, &deorigObj)
	})
	if err != nil {
		return nil, err
	}
	deorigB, _ := json.Marshal(deorigObj)
	nextRes := []string{}
	if row.BookID != nil {
		nextRes = s.ScanResidualTerms(*row.BookID, string(deorigB))
	}
	resB, _ := json.Marshal(nextRes)
	_ = s.db.Model(&row).Updates(map[string]any{
		"deorig_json":         string(deorigB),
		"residual_terms_json": string(resB),
	}).Error
	_ = s.db.Where("id = ?", tplID).First(&row).Error
	dto := toTemplateDTO(row)
	return &dto, nil
}

func (s *BookDissectionService) collectBookProperNouns(bookID int64) []string {
	out := make([]string, 0)
	var chars []model.BDCharacter
	_ = s.db.Select("name, aliases_json").Where("book_id = ?", bookID).Find(&chars).Error
	for _, c := range chars {
		out = append(out, c.Name)
		var aliases []string
		_ = json.Unmarshal([]byte(c.AliasesJSON), &aliases)
		out = append(out, aliases...)
	}
	var settings []model.BDSetting
	_ = s.db.Select("name").Where("book_id = ?", bookID).Find(&settings).Error
	for _, st := range settings {
		out = append(out, st.Name)
	}
	return normalizeStringSlice(out)
}

// ================================================================
// 改写开书 AI 流（脑洞方案 / 候选书名 / 构思润色）
// ================================================================

type ForkStreamInput struct {
	Action       string         `json:"action"` // pitches | titles | polish
	TemplateIDs  []int64        `json:"templateIds"`
	Config       map[string]any `json:"config"`
	CurrentIdea  string         `json:"currentIdea,omitempty"`
	CurrentTitle string         `json:"currentTitle,omitempty"`
	ModelID      string         `json:"modelId,omitempty"`
}

func (s *BookDissectionService) loadManagedPromptContent(promptKey, fallback string) string {
	if s.db == nil || s.schema == nil || !s.schema.TableExists("prompt_templates") {
		return fallback
	}
	var content string
	err := s.db.Raw(`SELECT content FROM prompt_templates WHERE prompt_key = ? AND is_active = 1 ORDER BY is_default DESC, id DESC LIMIT 1`, promptKey).Scan(&content).Error
	if err == nil && strings.TrimSpace(content) != "" {
		return content
	}
	return fallback
}

func (s *BookDissectionService) ForkStream(
	ctx context.Context,
	userID, bookID int64,
	input ForkStreamInput,
	onChunk func(delta string) error,
) (string, error) {
	book, err := s.requireBookOwner(userID, bookID)
	if err != nil {
		return "", err
	}

	var genres []string
	_ = json.Unmarshal([]byte(book.GenreTags), &genres)

	// 组装贴近原书题材与剧情脉络的对标上下文（DNA + 黄金三章 + 前3剧情弧 + 已选模板）
	var ctxSB strings.Builder
	var insight model.BDInsight
	if err := s.db.Where("book_id = ?", bookID).First(&insight).Error; err == nil && insight.DNAJSON != "" {
		ctxSB.WriteString("【原书作品 DNA（卖点、主角、金手指）】\n" + insight.DNAJSON + "\n\n")
		if len(genres) == 0 {
			var dna model.BDBookDNA
			if json.Unmarshal([]byte(insight.DNAJSON), &dna) == nil && len(dna.GenreTags) > 0 {
				genres = dna.GenreTags
			}
		}
		if insight.GoldenThreeJSON != "" {
			ctxSB.WriteString("【原书黄金三章拆解】\n" + insight.GoldenThreeJSON + "\n\n")
		}
	}
	arcs := s.loadArcDTOs(bookID)
	if len(arcs) > 0 {
		ctxSB.WriteString("【原书核心剧情弧脉络】\n")
		for i, a := range arcs {
			if i >= 3 {
				break
			}
			ctxSB.WriteString(fmt.Sprintf("- %s（第%d-%d章，%s）：目标=%s；阻碍=%s；结果=%s；公式=%s\n",
				a.Name, a.StartNo, a.EndNo, a.Stage, a.Goal, a.Obstacle, a.Outcome, a.Formula))
		}
		ctxSB.WriteString("\n")
	}
	if len(input.TemplateIDs) > 0 {
		ctxSB.WriteString(s.FormatTemplatesForPrompt(userID, input.TemplateIDs))
	}
	if ctxSB.Len() < 150 {
		ctxSB.WriteString("【原书开篇章节抽样】\n" + s.loadFirstChaptersText(bookID, 4, 9000))
	}

	_, resolvedDeep, _, _ := s.resolveModelsForDissection("", input.ModelID)
	sourceGenresStr := strings.Join(genres, " / ")
	targetGenre, _ := resolveForkTargetGenre(input.Config, sourceGenresStr)
	dissectionScope := buildDissectionScopeNotice(book.DissectedChapterCount, book.ChapterCount)

	var prompt string
	taskName := "book_dissection.fork_brainstorm"
	switch input.Action {
	case "titles":
		tpl := s.loadManagedPromptContent("book_dissection.fork_titles", DefaultForkTitlesPromptTemplate)
		prompt = renderPromptVars(tpl, map[string]string{
			"target_genre":  targetGenre,
			"current_title": input.CurrentTitle,
			"current_idea":  truncateRunes(input.CurrentIdea, 4000),
		})
		taskName = "book_dissection.fork_titles"
	case "polish":
		tpl := s.loadManagedPromptContent("book_dissection.fork_polish", DefaultForkPolishPromptTemplate)
		prompt = renderPromptVars(tpl, map[string]string{
			"target_genre":       targetGenre,
			"current_title":      input.CurrentTitle,
			"current_idea":       input.CurrentIdea,
			"dissection_context": truncateRunes(ctxSB.String(), 4500),
		})
		taskName = "book_dissection.fork_polish"
	default:
		tpl := s.loadManagedPromptContent("book_dissection.fork_brainstorm", DefaultForkBrainstormPromptTemplate)
		prompt = buildForkBrainstormPrompt(tpl, book.Title, sourceGenresStr, dissectionScope, truncateRunes(ctxSB.String(), 14000), input.Config)
	}

	maxTok := 4096
	temp := 0.55
	res, err := s.ai.StreamMessages(ctx, userID, []AIMessage{{Role: "user", Content: prompt}}, resolvedDeep, &maxTok, &temp, taskName, onChunk)
	if err != nil {
		return "", err
	}
	return res.Content, nil
}
