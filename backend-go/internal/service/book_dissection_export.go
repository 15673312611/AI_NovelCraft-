package service

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"sort"
	"strings"
	"time"

	"novel-backend-go/internal/model"
)

// ExportDissectionInput 拆书导出配置
type ExportDissectionInput struct {
	Format              string `json:"format"`       // docx | md
	ChapterScope        string `json:"chapterScope"` // all_marked | single | range
	ChapterNo           int    `json:"chapterNo"`
	StartNo             int    `json:"startNo"`
	EndNo               int    `json:"endNo"`
	IncludeOverview     bool   `json:"includeOverview"`
	IncludeStructure    bool   `json:"includeStructure"`
	IncludeUserMarks    bool   `json:"includeUserMarks"`
	IncludeAIMarginalia bool   `json:"includeAIMarginalia"`
	IncludeAICards      bool   `json:"includeAICards"`
	IncludeReports      bool   `json:"includeReports"`
	ProseMode           string `json:"proseMode"` // excerpt | full | none
}

type exportBlock struct {
	Kind string // h1 | h2 | h3 | body | quote | user_box | ai_box | meta | bullet
	Head string
	Text string
}

// ExportBookDissection 按用户勾选的模块与范围，导出为 Word (.docx) 或 Markdown (.md)
func (s *BookDissectionService) ExportBookDissection(userID, bookID int64, in ExportDissectionInput) (string, string, []byte, error) {
	book, err := s.requireBookOwner(userID, bookID)
	if err != nil {
		return "", "", nil, err
	}

	format := strings.ToLower(strings.TrimSpace(in.Format))
	if format != "md" {
		format = "docx"
	}
	proseMode := strings.ToLower(strings.TrimSpace(in.ProseMode))
	if proseMode != "full" && proseMode != "none" {
		proseMode = "excerpt"
	}

	blocks := make([]exportBlock, 0, 64)
	blocks = append(blocks,
		exportBlock{Kind: "h1", Text: fmt.Sprintf("《%s》拆书笔记", book.Title)},
		exportBlock{Kind: "meta", Text: fmt.Sprintf("导出时间：%s · 全书 %d 章 · %d 字", time.Now().Format("2006-01-02 15:04"), book.ChapterCount, book.WordCount)},
	)

	// 1. 全书概览（DNA + 黄金三章 + 值得学/避坑）
	if in.IncludeOverview {
		if ov, err := s.GetOverview(userID, bookID); err == nil {
			blocks = append(blocks, exportBlock{Kind: "h2", Text: "一、全书概览与作品 DNA"})
			if ov.DNA != nil {
				if ov.DNA.OneLineHook != "" {
					blocks = append(blocks, exportBlock{Kind: "quote", Text: "核心卖点：" + ov.DNA.OneLineHook})
				}
				if len(ov.DNA.CoreFormula) > 0 {
					blocks = append(blocks, exportBlock{Kind: "body", Text: "核心循环公式：" + strings.Join(ov.DNA.CoreFormula, " → ")})
				}
				if ov.DNA.Protagonist.Name != "" {
					blocks = append(blocks, exportBlock{Kind: "body", Text: fmt.Sprintf("主角人设：%s（%s）· 欲望：%s · 准则：%s", ov.DNA.Protagonist.Name, ov.DNA.Protagonist.Archetype, ov.DNA.Protagonist.Desire, ov.DNA.Protagonist.BehaviorLaw)})
				}
				if ov.DNA.GoldenFinger.Name != "" {
					blocks = append(blocks, exportBlock{Kind: "body", Text: fmt.Sprintf("金手指设计：%s · 机制：%s · 代价/限制：%s", ov.DNA.GoldenFinger.Name, ov.DNA.GoldenFinger.Mechanism, ov.DNA.GoldenFinger.Limitation)})
				}
			}
			if ov.GoldenThree != nil && len(ov.GoldenThree.Chapters) > 0 {
				blocks = append(blocks, exportBlock{Kind: "h3", Text: "黄金三章精析"})
				if ov.GoldenThree.Summary != "" {
					blocks = append(blocks, exportBlock{Kind: "body", Text: ov.GoldenThree.Summary})
				}
				for _, ch := range ov.GoldenThree.Chapters {
					blocks = append(blocks, exportBlock{Kind: "bullet", Text: fmt.Sprintf("第%d章 %s：任务=%s；卖点=%s；压力=%s；钩子=%s", ch.ChapterNo, ch.Title, ch.CoreTask, ch.SellingPoint, ch.PressureDesign, ch.HookDesign)})
				}
			}
			if len(ov.Learn) > 0 {
				blocks = append(blocks, exportBlock{Kind: "h3", Text: "值得学的设计"})
				for i, l := range ov.Learn {
					blocks = append(blocks, exportBlock{Kind: "bullet", Text: fmt.Sprintf("%d. %s：%s", i+1, l.Title, l.Detail)})
				}
			}
			if len(ov.Avoid) > 0 {
				blocks = append(blocks, exportBlock{Kind: "h3", Text: "避坑与如果流改法"})
				for i, a := range ov.Avoid {
					line := fmt.Sprintf("%d. %s：%s", i+1, a.Title, a.Detail)
					if a.IfFlowTip != "" {
						line += "（改法：" + a.IfFlowTip + "）"
					}
					blocks = append(blocks, exportBlock{Kind: "bullet", Text: line})
				}
			}
		}
	}

	// 2. 剧情弧、爽点链路与伏笔
	if in.IncludeStructure {
		if st, err := s.GetStructure(userID, bookID); err == nil {
			blocks = append(blocks, exportBlock{Kind: "h2", Text: "二、全书结构、爽点链路与伏笔"})
			if len(st.Arcs) > 0 {
				blocks = append(blocks, exportBlock{Kind: "h3", Text: "剧情弧切分"})
				for _, a := range st.Arcs {
					blocks = append(blocks, exportBlock{Kind: "bullet", Text: fmt.Sprintf("【%s】（第%d-%d章，%s）目标：%s｜阻碍：%s｜高潮：第%d章｜公式：%s", a.Name, a.StartNo, a.EndNo, a.Stage, a.Goal, a.Obstacle, a.ClimaxNo, a.Formula)})
				}
			}
			if len(st.PayoffChains) > 0 {
				blocks = append(blocks, exportBlock{Kind: "h3", Text: "爽点节奏链路"})
				for _, c := range st.PayoffChains {
					blocks = append(blocks, exportBlock{Kind: "bullet", Text: fmt.Sprintf("【%s】（%s，第%d-%d章）压抑 %d 章 → 第%d章爆发（%s · %s）｜代价/新麻烦：%s", c.Name, c.PayoffType, c.StartNo, c.EndNo, c.SuppressionChapters, c.ReleaseNo, c.ReleaseType, c.WitnessScale, c.WinCost)})
				}
			}
		}
		if threads, err := s.GetThreads(userID, bookID); err == nil && len(threads) > 0 {
			blocks = append(blocks, exportBlock{Kind: "h3", Text: "伏笔追踪清单"})
			for _, t := range threads {
				statusText := "进行中"
				if t.Status == "PAID_OFF" {
					statusText = fmt.Sprintf("第%d章回收", *t.PayoffNo)
				} else if t.Status == "ABANDONED" {
					statusText = "疑似弃坑"
				}
				blocks = append(blocks, exportBlock{Kind: "bullet", Text: fmt.Sprintf("【%s】（%s，跨度%d章）：第%d章埋设（%s）→ %s。手法：%s", t.ThreadKey, statusText, t.Span, t.PlantNo, t.PlantDesc, t.PayoffDesc, t.TechniqueNote)})
			}
		}
	}

	// 3. 逐章拆解（我的手动标记 + AI 段落批注 + AI 结构卡/6 组精析 + 原文）
	if in.IncludeUserMarks || in.IncludeAIMarginalia || in.IncludeAICards {
		chapters := s.loadChaptersForExport(bookID, in)
		if len(chapters) > 0 {
			blocks = append(blocks, exportBlock{Kind: "h2", Text: "三、逐章精读与拆解笔记"})
			for _, ch := range chapters {
				var card *model.BDChapterCardPayload
				var cardRow model.BDChapterCard
				if s.db.Where("chapter_id = ?", ch.ID).First(&cardRow).Error == nil && cardRow.CardJSON != "" {
					var p model.BDChapterCardPayload
					if json.Unmarshal([]byte(cardRow.CardJSON), &p) == nil {
						card = &p
					}
				}
				var annotRow model.BDChapterAnnotation
				var analysis []model.BDAnalysisGroup
				var allMarg []model.BDMarginaliaItem
				var userNotes []model.BDUserNote
				if s.db.Where("chapter_id = ?", ch.ID).First(&annotRow).Error == nil {
					_ = json.Unmarshal([]byte(annotRow.AnalysisJSON), &analysis)
					_ = json.Unmarshal([]byte(annotRow.MarginaliaJSON), &allMarg)
					_ = json.Unmarshal([]byte(annotRow.UserNotesJSON), &userNotes)
				}

				userMarg := make([]model.BDMarginaliaItem, 0)
				aiMarg := make([]model.BDMarginaliaItem, 0)
				for _, m := range allMarg {
					if m.Source == "user" {
						userMarg = append(userMarg, m)
					} else {
						aiMarg = append(aiMarg, m)
					}
				}

				hasContent := (in.IncludeUserMarks && (len(userMarg) > 0 || len(userNotes) > 0)) ||
					(in.IncludeAIMarginalia && len(aiMarg) > 0) ||
					(in.IncludeAICards && (card != nil || len(analysis) > 0))
				if in.ChapterScope == "all_marked" && !hasContent {
					continue
				}

				blocks = append(blocks, exportBlock{Kind: "h3", Text: fmt.Sprintf("第 %d 章 · %s", ch.ChapterNo, ch.Title)})

				var paras []string
				if ch.Paragraphs != nil && *ch.Paragraphs != "" {
					_ = json.Unmarshal([]byte(*ch.Paragraphs), &paras)
				}

				if in.IncludeAICards && card != nil {
					blocks = append(blocks, exportBlock{
						Kind: "meta",
						Text: fmt.Sprintf("章节功能：%s · 紧张度 %d/10 · 情绪 %+d · 摘要：%s", card.Function.Primary, card.Tension, card.Mood, card.Summary),
					})
					if card.AuthorIntent != "" {
						blocks = append(blocks, exportBlock{Kind: "ai_box", Head: "AI · 作者意图", Text: card.AuthorIntent})
					}
				}

				if in.IncludeUserMarks && len(userMarg) > 0 {
					sort.Slice(userMarg, func(i, j int) bool { return userMarg[i].ParaIndex < userMarg[j].ParaIndex })
					for _, m := range userMarg {
						if proseMode != "none" {
							excerpt := m.SelectedText
							if excerpt == "" && m.ParaIndex >= 1 && m.ParaIndex <= len(paras) {
								excerpt = paras[m.ParaIndex-1]
							}
							if excerpt != "" {
								blocks = append(blocks, exportBlock{Kind: "quote", Text: fmt.Sprintf("[第%d段原文] %s", m.ParaIndex, excerpt)})
							}
						}
						head := fmt.Sprintf("我的标记 · [%s] %s", m.Kind, m.Title)
						blocks = append(blocks, exportBlock{Kind: "user_box", Head: head, Text: m.Note})
					}
				}

				if in.IncludeUserMarks && len(userNotes) > 0 {
					for _, n := range userNotes {
						if proseMode != "none" && n.SelectedText != "" {
							blocks = append(blocks, exportBlock{Kind: "quote", Text: n.SelectedText})
						}
						head := "我的读书笔记"
						if n.Question != "" {
							head = "划词问书 · " + n.Question
						}
						blocks = append(blocks, exportBlock{Kind: "user_box", Head: head, Text: n.Content})
					}
				}

				if in.IncludeAIMarginalia && len(aiMarg) > 0 {
					sort.Slice(aiMarg, func(i, j int) bool { return aiMarg[i].ParaIndex < aiMarg[j].ParaIndex })
					for _, m := range aiMarg {
						if proseMode != "none" && m.ParaIndex >= 1 && m.ParaIndex <= len(paras) {
							blocks = append(blocks, exportBlock{Kind: "quote", Text: fmt.Sprintf("[第%d段原文] %s", m.ParaIndex, paras[m.ParaIndex-1])})
						}
						head := fmt.Sprintf("AI 批注 · [%s] %s", m.Kind, m.Title)
						blocks = append(blocks, exportBlock{Kind: "ai_box", Head: head, Text: m.Note})
					}
				}

				if in.IncludeAICards && len(analysis) > 0 {
					for _, g := range analysis {
						blocks = append(blocks, exportBlock{Kind: "body", Text: fmt.Sprintf("【%s】%s", g.Title, strings.Join(g.Points, "；"))})
					}
				}

				if proseMode == "full" && len(paras) > 0 {
					blocks = append(blocks, exportBlock{Kind: "meta", Text: "—— 本章完整正文 ——"})
					for idx, p := range paras {
						blocks = append(blocks, exportBlock{Kind: "body", Text: fmt.Sprintf("[%d] %s", idx+1, p)})
					}
				}
			}
		}
	}

	// 4. 已生成的专题深度报告
	if in.IncludeReports {
		if reps, err := s.ListReports(userID, bookID); err == nil {
			doneReps := make([]ReportDTO, 0)
			for _, r := range reps {
				if r.Status == "DONE" && strings.TrimSpace(r.ContentMD) != "" {
					doneReps = append(doneReps, r)
				}
			}
			if len(doneReps) > 0 {
				blocks = append(blocks, exportBlock{Kind: "h2", Text: "四、专题深度报告"})
				for _, r := range doneReps {
					blocks = append(blocks, exportBlock{Kind: "h3", Text: r.Title})
					for _, pt := range r.SummaryPoints {
						blocks = append(blocks, exportBlock{Kind: "bullet", Text: pt})
					}
					for _, line := range strings.Split(r.ContentMD, "\n") {
						trimmed := strings.TrimSpace(line)
						if trimmed == "" {
							continue
						}
						blocks = append(blocks, exportBlock{Kind: "body", Text: trimmed})
					}
				}
			}
		}
	}

	safeTitle := strings.NewReplacer("/", "_", "\\", "_", ":", "_", "*", "_", "?", "_", "\"", "_", "<", "_", ">", "_", "|", "_").Replace(book.Title)
	if format == "md" {
		data := renderBlocksToMarkdown(blocks)
		return safeTitle + "-拆书笔记.md", "text/markdown; charset=utf-8", data, nil
	}
	data, err := renderBlocksToDocx(blocks)
	if err != nil {
		return "", "", nil, err
	}
	return safeTitle + "-拆书笔记.docx", "application/vnd.openxmlformats-officedocument.wordprocessingml.document", data, nil
}

func (s *BookDissectionService) loadChaptersForExport(bookID int64, in ExportDissectionInput) []model.BDChapter {
	tx := s.db.Where("book_id = ?", bookID).Order("chapter_no ASC")
	switch in.ChapterScope {
	case "single":
		if in.ChapterNo > 0 {
			tx = tx.Where("chapter_no = ?", in.ChapterNo)
		}
	case "range":
		if in.StartNo > 0 {
			tx = tx.Where("chapter_no >= ?", in.StartNo)
		}
		if in.EndNo > 0 {
			tx = tx.Where("chapter_no <= ?", in.EndNo)
		}
	}
	var list []model.BDChapter
	_ = tx.Find(&list).Error
	return list
}

func renderBlocksToMarkdown(blocks []exportBlock) []byte {
	var sb strings.Builder
	for _, b := range blocks {
		switch b.Kind {
		case "h1":
			sb.WriteString("# " + b.Text + "\n\n")
		case "h2":
			sb.WriteString("\n## " + b.Text + "\n\n")
		case "h3":
			sb.WriteString("\n### " + b.Text + "\n\n")
		case "meta":
			sb.WriteString("*" + b.Text + "*\n\n")
		case "quote":
			sb.WriteString("> " + b.Text + "\n\n")
		case "bullet":
			sb.WriteString("- " + b.Text + "\n")
		case "user_box":
			sb.WriteString(fmt.Sprintf("**[%s]**\n%s\n\n", b.Head, b.Text))
		case "ai_box":
			sb.WriteString(fmt.Sprintf("**[%s]**\n%s\n\n", b.Head, b.Text))
		default:
			sb.WriteString(b.Text + "\n\n")
		}
	}
	return []byte(sb.String())
}

// ================================================================
// 纯标准库 OOXML (.docx) 生成器（原生兼容 Word / WPS / Pages）
// ================================================================

func xmlEscape(s string) string {
	var buf bytes.Buffer
	_ = xml.EscapeText(&buf, []byte(s))
	return buf.String()
}

func renderBlocksToDocx(blocks []exportBlock) ([]byte, error) {
	var body bytes.Buffer

	writePara := func(text string, sizeHalfPt int, bold bool, colorHex, fillHex, borderHex string, spaceBefore, spaceAfter int) {
		body.WriteString(`<w:p><w:pPr>`)
		body.WriteString(fmt.Sprintf(`<w:spacing w:before="%d" w:after="%d" w:line="320" w:lineRule="auto"/>`, spaceBefore, spaceAfter))
		if fillHex != "" {
			body.WriteString(fmt.Sprintf(`<w:shd w:val="clear" w:color="auto" w:fill="%s"/>`, fillHex))
		}
		if borderHex != "" {
			body.WriteString(fmt.Sprintf(`<w:pBdr><w:left w:val="single" w:sz="18" w:space="8" w:color="%s"/></w:pBdr><w:ind w:left="180" w:right="120"/>`, borderHex))
		}
		body.WriteString(`</w:pPr><w:r><w:rPr><w:rFonts w:ascii="Microsoft YaHei" w:hAnsi="Microsoft YaHei" w:eastAsia="Microsoft YaHei"/>`)
		if bold {
			body.WriteString(`<w:b/>`)
		}
		if colorHex != "" {
			body.WriteString(fmt.Sprintf(`<w:color w:val="%s"/>`, colorHex))
		}
		body.WriteString(fmt.Sprintf(`<w:sz w:val="%d"/><w:szCs w:val="%d"/></w:rPr><w:t xml:space="preserve">%s</w:t></w:r></w:p>`, sizeHalfPt, sizeHalfPt, xmlEscape(text)))
	}

	for _, b := range blocks {
		switch b.Kind {
		case "h1":
			writePara(b.Text, 36, true, "0F172A", "", "", 120, 120)
		case "h2":
			writePara(b.Text, 28, true, "4F46E5", "", "", 260, 100)
		case "h3":
			writePara(b.Text, 24, true, "1E293B", "", "", 180, 80)
		case "meta":
			writePara(b.Text, 19, false, "64748B", "", "", 40, 100)
		case "quote":
			writePara(b.Text, 20, false, "475569", "F8FAFC", "CBD5E1", 60, 60)
		case "bullet":
			writePara("• "+b.Text, 21, false, "1E293B", "", "", 40, 60)
		case "user_box":
			writePara(b.Head, 20, true, "047857", "ECFDF5", "10B981", 80, 20)
			writePara(b.Text, 21, false, "064E3B", "ECFDF5", "10B981", 0, 100)
		case "ai_box":
			writePara(b.Head, 20, true, "4338CA", "EEF2FF", "6366F1", 80, 20)
			writePara(b.Text, 21, false, "1E293B", "EEF2FF", "6366F1", 0, 100)
		default:
			writePara(b.Text, 21, false, "1E293B", "", "", 40, 80)
		}
	}

	documentXML := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
<w:body>` + body.String() + `<w:sectPr><w:pgSz w:w="11906" w:h="16838"/><w:pgMar w:top="1440" w:right="1440" w:bottom="1440" w:left="1440"/></w:sectPr></w:body></w:document>`

	contentTypesXML := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
  <Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
  <Default Extension="xml" ContentType="application/xml"/>
  <Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>
</Types>`

	relsXML := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>
</Relationships>`

	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	files := map[string]string{
		"[Content_Types].xml": contentTypesXML,
		"_rels/.rels":         relsXML,
		"word/document.xml":   documentXML,
	}
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			return nil, err
		}
		if _, err := w.Write([]byte(content)); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return zipBuf.Bytes(), nil
}
