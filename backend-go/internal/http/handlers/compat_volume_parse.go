package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"novel-backend-go/internal/service"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
)

// parseNextVolumeBlueprintMarkdown is kept as a compatibility wrapper for
// callers/tests that used the old, next-volume-specific name.
func parseNextVolumeBlueprintMarkdown(response string, volumeNumber int) (map[string]any, error) {
	return parseMarkdownVolumeBlueprint(response, volumeNumber)
}

func stripMarkdownCodeFence(content string) string {
	lines := strings.Split(strings.TrimSpace(content), "\n")
	if len(lines) > 0 && strings.HasPrefix(strings.TrimSpace(strings.ToLower(lines[0])), "```") {
		lines = lines[1:]
	}
	if len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "```" {
		lines = lines[:len(lines)-1]
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func extractOptionalMarkdownVolumeTitle(content string) string {
	for _, rawLine := range strings.Split(content, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		cleaned := strings.TrimSpace(strings.TrimLeft(line, "#*- 　\t"))
		for _, label := range []string{"建议卷名", "本卷卷名", "卷标题", "卷名"} {
			if value := markdownLabelValue(cleaned, label); value != "" {
				return value
			}
		}
		if isVolumeHeadingLine(line) {
			for _, separator := range []string{"：", ":"} {
				if index := strings.Index(cleaned, separator); index >= 0 {
					if value := cleanMarkdownTitle(cleaned[index+len(separator):]); value != "" {
						return value
					}
				}
			}
			// A structural heading such as "# 第1卷蓝图" is not a volume
			// name. Do not fall through and accidentally save the whole heading
			// as the name when the model leaves the optional name blank.
			continue
		}
		if strings.Contains(cleaned, "蓝图") || strings.Contains(cleaned, "卷规划") {
			for _, separator := range []string{"：", ":"} {
				if index := strings.Index(cleaned, separator); index >= 0 {
					if value := cleanMarkdownTitle(cleaned[index+len(separator):]); value != "" {
						return value
					}
				}
			}
		}
		if strings.HasPrefix(line, "# ") {
			if value := cleanMarkdownTitle(strings.TrimSpace(strings.TrimPrefix(line, "# "))); value != "" {
				return value
			}
		}
	}
	return ""
}

func extractMarkdownLabelValue(content string, labels ...string) string {
	for _, rawLine := range strings.Split(content, "\n") {
		line := strings.TrimSpace(strings.TrimLeft(rawLine, "#*- 　\t"))
		for _, label := range labels {
			if value := markdownLabelValue(line, label); value != "" {
				return value
			}
		}
	}
	return ""
}

func markdownLabelValue(line, label string) string {
	if !strings.HasPrefix(strings.ToLower(line), strings.ToLower(label)) {
		return ""
	}
	rest := strings.TrimSpace(line[len(label):])
	rest = strings.TrimSpace(strings.TrimLeft(rest, "：:"))
	return cleanMarkdownTitle(rest)
}

func cleanMarkdownTitle(value string) string {
	value = strings.TrimSpace(value)
	if value == "" || value == "[卷名]" || value == "卷名" || strings.Contains(value, "__") {
		return ""
	}
	if strings.Contains(value, "卷概览") || strings.Contains(value, "构思框架") || strings.Contains(value, "下一卷蓝图") {
		return ""
	}
	return value
}

func (h *CompatHandler) buildNextVolumeBlueprintMessages(novel, outline map[string]any, existing []map[string]any, payload map[string]any, nextVolumeNumber, nextChapterStart, chapterCount int) []service.AIMessage {
	// Both next-volume entry points can tighten the handoff without changing
	// the stored plan. Use the requested successor start for every context read,
	// not the old planned endpoint. Never mutate the preview's source rows.
	lastVolume := map[string]any{}
	handoff := ""
	forceCloseID := pickCompatInt64(firstNonNil(payload, "forceCloseVolumeId", "force_close_volume_id", "currentVolumeId", "current_volume_id"), 0)
	earlyEnded := boolFromAny(payload["forceCloseCurrentVolume"]) && len(existing) > 0 &&
		(forceCloseID <= 0 || forceCloseID == pickCompatInt64(firstNonNil(existing[len(existing)-1], "id"), 0))
	if len(existing) > 0 {
		existing = append([]map[string]any(nil), existing...)
		lastVolume = copyMap(existing[len(existing)-1])
		plannedEnd := pickCompatInt(firstNonNil(lastVolume, "chapter_end", "chapterEnd"), 0)
		if nextChapterStart > 1 {
			lastVolume["chapter_end"] = nextChapterStart - 1
			handoff = fmt.Sprintf("上一卷交接截止第%d章，下一卷从第%d章开始。", nextChapterStart-1, nextChapterStart)
			if plannedEnd >= nextChapterStart {
				earlyEnded = true
				handoff += fmt.Sprintf("本次提前结束上一卷（原计划到第%d章）；原蓝图中交接点之后的事件、高潮和结局尚未自动发生。只承接正文实际进展，未兑现计划可重新安排，不能复制旧卷剧情或补演已完成事件。", plannedEnd)
			}
		}
		if earlyEnded && handoff != "" && plannedEnd < nextChapterStart {
			handoff += "本次按提前结束本卷处理；只承接实际写作进展，旧卷未执行的蓝图计划不作为下一卷剧情依据。"
		}
		existing[len(existing)-1] = lastVolume
	}
	fullOutlineContent := firstNonBlankString(asString(outline["plot_structure"]), asString(outline["basic_idea"]), asString(novel["outline"]))
	summaries := make([]string, 0, len(existing))
	for index, volume := range existing {
		blueprint := pickText(volume, "content_outline", "contentOutline", "outline")
		if index < len(existing)-1 {
			// Historical blueprints can still contain an abandoned ending even
			// after their stored chapter boundary was shortened. Carry forward
			// written progress instead of reintroducing those future plans.
			blueprint = "（历史卷仅承接实际写作记录，原蓝图中的未执行计划不作为后续剧情依据。）"
			if h != nil && h.services != nil && h.services.DB != nil && h.services.Schema != nil {
				if progress := formatNextVolumeChapterProgress(h.nextVolumeWrittenChapterRows(pickCompatInt64(novel["id"], 0), volume)); strings.TrimSpace(progress) != "" {
					blueprint += "\n【实际写作进展】\n" + progress
				}
			}
		} else if earlyEnded {
			blueprint = fmt.Sprintf("（本卷实际结束于第%d章。原蓝图中此后的未执行计划不作为下一卷剧情依据；请只按实际写作结果和交接上下文继续。）", nextChapterStart-1)
		}
		summaries = append(summaries, fmt.Sprintf("第%v卷：%s\n章节：%v-%v\n主题：%s\n蓝图：%s",
			firstNonNil(volume, "volume_number", "volumeNumber"),
			pickText(volume, "title", "卷名"),
			firstNonNil(volume, "chapter_start", "chapterStart"),
			firstNonNil(volume, "chapter_end", "chapterEnd"),
			pickText(volume, "theme", "主题"),
			blueprint,
		))
	}
	continuationContext := h.nextVolumeContinuationContext(pickCompatInt64(novel["id"], 0), lastVolume)
	if imported := h.importedContinuationContext(pickCompatInt64(novel["id"], 0), nextChapterStart); strings.TrimSpace(imported) != "" {
		base := strings.TrimSpace(continuationContext)
		if strings.Contains(base, "未检测到已写正文或抽取状态") {
			base = ""
		}
		continuationContext = strings.TrimSpace(base + "\n\n" + imported)
	}
	if handoff != "" {
		continuationContext = handoff + "\n\n" + continuationContext
	}
	userRequirement := firstPayloadText(payload, "userRequirement", "requirement", "nextVolumeIdea", "idea", "instructions")
	systemPrompt := managedPromptContent(h.services, "volume.next_blueprint.v1")
	if strings.TrimSpace(systemPrompt) == "" {
		systemPrompt = nextVolumeBlueprintFallbackSystemPrompt()
	}
	systemPrompt = strings.TrimSpace(regexpTemplateVariable.ReplaceAllString(renderPromptTemplate(systemPrompt, map[string]any{}), ""))
	systemPrompt += fmt.Sprintf(`

【本次调用的硬性输出边界】
1. 你现在只负责生成第%d卷，最终文档必须是“第%d卷蓝图”，不能输出第一卷、当前卷或上一卷蓝图。
2. 已写正文及从正文提取的有效状态才是既成事实。旧卷蓝图和章纲是规划参考，不能把未写计划、原定卷末高潮当成已经发生；章纲与正文冲突时以正文为准。
3. 输出的章节范围必须是第%d-%d章；如果输入资料与此冲突，以这个范围为准。
4. 输出必须直接从第%d卷蓝图 Markdown 标题开始，完整输出下一卷内容，不要输出分析过程、解释、JSON 或代码块。
5. 从上一卷实际交接现场继续推进，已解决冲突、已获得物品和已完成成长不得重新走一遍。提前结束只改变分卷边界，不重置人物、时间或剧情；未完成线索可延续，但须推进到新结果。`,
		nextVolumeNumber, nextVolumeNumber, nextChapterStart, nextChapterStart+chapterCount-1, nextVolumeNumber)
	context := fmt.Sprintf(`【本次任务】
生成下一卷蓝图。请严格承接提供的既成事实。

小说标题：《%s》
小说简介：%s

【全书大纲】
%s

【已有卷蓝图】
%s

注意：上面所有旧卷蓝图都是历史参考，不是本次输出；本次输出只能是第%d卷。

【上一卷实际写作结果（优先级高于原蓝图）】
%s

【下一卷生成参数】
下一卷：第%d卷
建议章节范围：第%d-%d章

【用户补充想法】
%s`,
		asString(novel["title"]), asString(novel["description"]), fullOutlineContent,
		strings.Join(summaries, "\n\n"), nextVolumeNumber, continuationContext, nextVolumeNumber, nextChapterStart, nextChapterStart+chapterCount-1, userRequirement)
	if currentDraft := strings.TrimSpace(firstPayloadText(payload, "currentBlueprint", "current_blueprint")); currentDraft != "" {
		context += "\n\n【当前预览蓝图】\n" + currentDraft + "\n\n本次为基于当前预览蓝图的重新生成：保留未被调整要求影响的内容，并输出完整的新蓝图。"
	}
	if hint := volumeEndingHint(novel, outline, nextVolumeNumber, nextChapterStart+chapterCount-1); hint != "" {
		context += "\n\n" + hint
	}
	return []service.AIMessage{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: context},
	}
}

// buildNextVolumeBlueprintPrompt keeps prompt-focused callers and tests
// compatible while production sends the instruction and runtime context as
// separate chat messages.
func (h *CompatHandler) buildNextVolumeBlueprintPrompt(novel, outline map[string]any, existing []map[string]any, payload map[string]any, nextVolumeNumber, nextChapterStart, chapterCount int) string {
	messages := h.buildNextVolumeBlueprintMessages(novel, outline, existing, payload, nextVolumeNumber, nextChapterStart, chapterCount)
	if len(messages) < 2 {
		return ""
	}
	return messages[0].Content + "\n\n" + messages[1].Content
}

func nextVolumeBlueprintFallbackSystemPrompt() string {
	return `你是资深长篇网文卷纲策划。请只生成下一卷蓝图，并严格承接上一卷的既成事实。已写正文及从正文提取的人物状态、关系、未完成任务和未回收伏笔属于既成事实，优先级高于旧卷蓝图。完整章纲只作规划参考，不能将尚未写出的事件认定为已发生。

不要使用看点预测。输出必须与第一卷蓝图一致：只输出完整 Markdown，不输出 JSON、代码块或解释。必须包含：
# 第N卷蓝图：卷名
## 一、卷概览
## 二、看点兑现总表
## 三、结构与节奏图（含事件构思）
### 起
### 承
### 转
### 合
## 四、高光戏份清单（本卷最值钱的3-5场戏）
## 五、反预期节点
## 六、暗线清单
## 七、情绪波峰
## 八、卷内单元剧情
## 九、人物阶段变化
## 十、爽点链路
## 十一、伏笔计划
## 十二、章纲生成规则
## 十三、当前卷不要写
## 十四、卷末钩子`
}

type nextVolumeContinuationSnapshot struct {
	chapters          []map[string]any
	chapterOutlines   []map[string]any
	characterStates   []map[string]any
	relationships     []map[string]any
	openQuests        []map[string]any
	foreshadowingRows []map[string]any
}

func (h *CompatHandler) nextVolumeContinuationContext(novelID int64, lastVolume map[string]any) string {
	if h == nil || h.services == nil || h.services.DB == nil || h.services.Schema == nil || novelID <= 0 {
		return "（未读取到实际写作上下文，请谨慎承接上一卷蓝图。）"
	}

	if h.services.Schema.TableExists("chapter_memory_jobs") {
		end := pickCompatInt(firstNonNil(lastVolume, "chapter_end", "chapterEnd"), 0)
		ledger := renderNarrativeLedgerForOutline(h.services.DB, h.services.Schema, novelID, end+1)
		snapshot := nextVolumeContinuationSnapshot{chapters: h.nextVolumeWrittenChapterRows(novelID, lastVolume), chapterOutlines: h.nextVolumeWrittenChapterOutlineRows(novelID, lastVolume)}
		recalled := strings.TrimSpace(h.storyRecallBlockExcluding(novelID, end+1, asString(lastVolume["content_outline"])+ledger, ledger))
		out := formatNextVolumeContinuationSnapshot(snapshot) + "\n\n【有效故事记忆】\n" + ledger
		if recalled != "" {
			out += "\n\n【相关长期事实】\n" + recalled
		}
		return out
	}
	snapshot := nextVolumeContinuationSnapshot{
		chapters:        h.nextVolumeWrittenChapterRows(novelID, lastVolume),
		chapterOutlines: h.nextVolumeWrittenChapterOutlineRows(novelID, lastVolume),
		characterStates: h.graphRows("graph_character_state", novelID, "last_updated_chapter DESC, id DESC"),
		relationships:   h.graphRows("graph_relationship_state", novelID, "last_updated_chapter DESC, strength DESC, id DESC"),
		openQuests:      h.graphRows("graph_open_quest", novelID, "last_updated_chapter DESC, id DESC"),
	}
	if h.services.Schema.TableExists("graph_foreshadowing") {
		snapshot.foreshadowingRows = h.graphRows("graph_foreshadowing", novelID, "planned_reveal_chapter ASC, introduced_chapter DESC, id DESC")
	} else if h.services.Schema.TableExists("novel_foreshadowing") {
		snapshot.foreshadowingRows = h.graphRows("novel_foreshadowing", novelID, "priority DESC, planted_chapter DESC, id DESC")
	}
	return formatNextVolumeContinuationSnapshot(snapshot)
}

// importedContinuationContext is the bridge between imported prose and the
// first generated chapter. Imported chapters can end in an earlier planned
// volume (for example, prose through chapter 200 with a new volume starting
// at chapter 201), so querying only the target volume would miss the actual
// handoff scene. Keep this path import-only; ordinary novels continue using
// their existing volume and ledger snapshots.
func (h *CompatHandler) importedContinuationContext(novelID int64, nextChapter int) string {
	if h == nil || h.services == nil || h.services.DB == nil || h.services.Schema == nil || novelID <= 0 || nextChapter <= 1 {
		return ""
	}
	if !h.services.Schema.TableExists("chapters") {
		return ""
	}
	through, err := h.services.ImportedMemoryThrough(novelID)
	if err != nil || through <= 0 || nextChapter <= through {
		return ""
	}

	summaryExpr := "'' AS summary"
	if h.services.Schema.ColumnExists("chapters", "summary") {
		summaryExpr = "COALESCE(summary, '') AS summary"
	}
	rows := make([]map[string]any, 0, 5)
	if err := h.services.DB.Raw(`
		SELECT chapter_number, COALESCE(title, '') AS title, `+summaryExpr+`, COALESCE(content, '') AS content
		FROM chapters
		WHERE novel_id = ? AND chapter_number <= ? AND TRIM(COALESCE(content, '')) <> ''
		ORDER BY chapter_number DESC, id DESC
		LIMIT 5
	`, novelID, through).Scan(&rows).Error; err != nil || len(rows) == 0 {
		return ""
	}
	for left, right := 0, len(rows)-1; left < right; left, right = left+1, right-1 {
		rows[left], rows[right] = rows[right], rows[left]
	}

	var builder strings.Builder
	builder.WriteString(fmt.Sprintf("【导入正文结尾最近章节（既成事实，第%d章已导入，下一章从第%d章开始）】\n", through, through+1))
	for _, row := range rows {
		number := pickCompatInt(firstNonNil(row, "chapter_number", "chapterNumber"), 0)
		if number <= 0 {
			continue
		}
		title := strings.TrimSpace(firstPayloadText(row, "title"))
		summary := strings.TrimSpace(firstPayloadText(row, "summary"))
		content := importedContinuationExcerpt(firstPayloadText(row, "content"), 6500)
		builder.WriteString(fmt.Sprintf("\n第%d章", number))
		if title != "" {
			builder.WriteString("《" + title + "》")
		}
		if summary != "" {
			builder.WriteString("\n摘要：" + truncateRunes(summary, 900))
		}
		if content != "" {
			builder.WriteString("\n正文片段：\n" + content)
		}
		builder.WriteString("\n")
	}
	if ledger := renderNarrativeLedgerForOutline(h.services.DB, h.services.Schema, novelID, through+1); strings.TrimSpace(ledger) != "" {
		builder.WriteString("\n【导入结尾有效账本】\n")
		builder.WriteString(ledger)
	}
	builder.WriteString("\n【导入续写硬约束】\n以上正文和账本是已经发生的事实，优先级高于全书大纲、未来卷蓝图和人物卡。只能从第")
	builder.WriteString(fmt.Sprintf("%d章继续，不得重演导入结尾前已解决的冲突，不得把未来计划当成当前现场。", through+1))
	return strings.TrimSpace(builder.String())
}

func importedContinuationExcerpt(content string, limit int) string {
	content = strings.TrimSpace(content)
	if limit <= 0 || len([]rune(content)) <= limit {
		return content
	}
	runes := []rune(content)
	// Keep the opening setup and the chapter ending, where the continuation
	// handoff most often lives.
	head := limit / 3
	tail := limit - head
	return string(runes[:head]) + "\n……（正文中段省略）……\n" + string(runes[len(runes)-tail:])
}

func (h *CompatHandler) nextVolumeWrittenChapterRows(novelID int64, lastVolume map[string]any) []map[string]any {
	rows := make([]map[string]any, 0)
	if novelID <= 0 || !h.services.Schema.TableExists("chapters") {
		return rows
	}

	start := pickCompatInt(firstNonNil(lastVolume, "chapter_start", "chapterStart"), 0)
	end := pickCompatInt(firstNonNil(lastVolume, "chapter_end", "chapterEnd"), 0)
	summaryExpr := "'' AS summary"
	if h.services.Schema.ColumnExists("chapters", "summary") {
		summaryExpr = "COALESCE(summary, '') AS summary"
	}
	where := []string{"novel_id = ?", "CHAR_LENGTH(TRIM(COALESCE(content, ''))) > 0"}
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
		SELECT id, COALESCE(chapter_number, 0) AS chapter_number,
		       COALESCE(title, '') AS title, `+summaryExpr+`, COALESCE(content, '') AS content
		FROM chapters
		WHERE `+strings.Join(where, " AND ")+`
		ORDER BY chapter_number ASC, id ASC
	`, args...).Scan(&rows).Error

	if len(rows) == 0 || !h.services.Schema.TableExists("chapter_summaries") {
		return rows
	}
	summaryWhere := []string{"novel_id = ?"}
	summaryArgs := []any{novelID}
	if start > 0 {
		summaryWhere = append(summaryWhere, "chapter_number >= ?")
		summaryArgs = append(summaryArgs, start)
	}
	if end >= start && end > 0 {
		summaryWhere = append(summaryWhere, "chapter_number <= ?")
		summaryArgs = append(summaryArgs, end)
	}
	storedSummaries := make([]map[string]any, 0)
	_ = h.services.DB.Raw(`
		SELECT COALESCE(chapter_number, 0) AS chapter_number, COALESCE(summary, '') AS summary
		FROM chapter_summaries
		WHERE `+strings.Join(summaryWhere, " AND ")+`
		ORDER BY chapter_number ASC, id ASC
	`, summaryArgs...).Scan(&storedSummaries).Error
	byChapter := make(map[int]string, len(storedSummaries))
	for _, row := range storedSummaries {
		if number := pickCompatInt(row["chapter_number"], 0); number > 0 {
			byChapter[number] = firstPayloadText(row, "summary")
		}
	}
	for _, row := range rows {
		if firstPayloadText(row, "summary") != "" {
			continue
		}
		if summary := byChapter[pickCompatInt(row["chapter_number"], 0)]; summary != "" {
			row["summary"] = summary
		}
	}
	return rows
}

// Only written chapters are eligible for continuation. The explicit 30-row
// bound is the requested outline window; outline fields themselves are kept
// complete and are never character-truncated.
func (h *CompatHandler) nextVolumeWrittenChapterOutlineRows(novelID int64, lastVolume map[string]any) []map[string]any {
	rows := make([]map[string]any, 0)
	if novelID <= 0 || !h.services.Schema.TableExists("volume_chapter_outlines") || !h.services.Schema.TableExists("chapters") {
		return rows
	}
	volumeID := pickCompatInt64(firstNonNil(lastVolume, "id"), 0)
	if volumeID <= 0 {
		return rows
	}
	start := pickCompatInt(firstNonNil(lastVolume, "chapter_start", "chapterStart"), 1)
	end := pickCompatInt(firstNonNil(lastVolume, "chapter_end", "chapterEnd"), 0)
	if start <= 0 || end < start {
		return rows
	}
	chapterExpr := fmt.Sprintf("(vco.chapter_in_volume + %d - 1)", start)
	if h.services.Schema.ColumnExists("volume_chapter_outlines", "global_chapter_number") {
		chapterExpr = "vco.global_chapter_number"
	}
	statusFilter := ""
	if h.services.Schema.ColumnExists("volume_chapter_outlines", "status") {
		statusFilter = " AND COALESCE(vco.status, '') <> 'ABANDONED'"
	}
	// Match each outline to actual prose within the handoff range. A later
	// written chapter must not make an unwritten gap or an abandoned plan fact.
	_ = h.services.DB.Raw(`
		SELECT vco.* FROM volume_chapter_outlines vco
		WHERE vco.volume_id = ? AND vco.novel_id = ?
		  AND `+chapterExpr+` BETWEEN ? AND ?`+statusFilter+`
		  AND EXISTS (SELECT 1 FROM chapters c
		    WHERE c.novel_id = vco.novel_id AND c.chapter_number = `+chapterExpr+`
		      AND CHAR_LENGTH(TRIM(COALESCE(c.content, ''))) > 0)
		ORDER BY `+chapterExpr+` DESC, vco.id DESC LIMIT 30
	`, volumeID, novelID, start, end).Scan(&rows).Error
	for left, right := 0, len(rows)-1; left < right; left, right = left+1, right-1 {
		rows[left], rows[right] = rows[right], rows[left]
	}
	return rows
}

func formatNextVolumeContinuationSnapshot(snapshot nextVolumeContinuationSnapshot) string {
	sections := make([]string, 0, 7)
	appendSection := func(title, content string) {
		content = strings.TrimSpace(content)
		if content == "" || content == "（无）" {
			return
		}
		sections = append(sections, title+"\n"+content)
	}

	appendSection("【上一卷实际章节进展】", formatNextVolumeChapterProgress(snapshot.chapters))
	if outlines := formatNextVolumeChapterOutlines(snapshot.chapterOutlines); outlines != "" {
		appendSection("【上一卷最新三十章章纲（完整）】", "以下是已写章节对应的规划参考，具体事件是否发生以实际正文为准。\n"+outlines)
	}
	appendSection("【上一卷结尾正文】", formatNextVolumeRecentChapterExcerpts(snapshot.chapters))
	appendSection("【人物当前状态】", formatNextVolumeCharacterStates(snapshot.characterStates))
	appendSection("【人物关系现状】", formatNextVolumeRelationships(snapshot.relationships))
	appendSection("【尚未完成的剧情任务】", formatNextVolumeOpenQuests(snapshot.openQuests))
	appendSection("【尚未回收的伏笔】", formatNextVolumeForeshadowing(snapshot.foreshadowingRows))
	if len(sections) == 0 {
		return "（未检测到已写正文或抽取状态；只能按上一卷蓝图谨慎续接。）"
	}
	return strings.Join(sections, "\n\n")
}

func formatNextVolumeChapterOutlines(rows []map[string]any) string {
	lines := make([]string, 0, len(rows))
	for _, row := range rows {
		raw, err := json.Marshal(row)
		if err != nil || len(raw) == 0 {
			continue
		}
		lines = append(lines, "- "+string(raw))
	}
	return strings.Join(lines, "\n")
}

func formatNextVolumeChapterProgress(rows []map[string]any) string {
	lines := make([]string, 0, len(rows))
	for _, row := range rows {
		number := pickCompatInt(firstNonNil(row, "chapter_number", "chapterNumber"), 0)
		summary := firstPayloadText(row, "summary")
		if summary == "" {
			summary = strings.TrimSpace(firstPayloadText(row, "content"))
		} else {
			summary = strings.TrimSpace(summary)
		}
		if number <= 0 || summary == "" {
			continue
		}
		title := firstPayloadText(row, "title")
		if title != "" {
			lines = append(lines, fmt.Sprintf("- 第%d章《%s》：%s", number, title, summary))
		} else {
			lines = append(lines, fmt.Sprintf("- 第%d章：%s", number, summary))
		}
	}
	return strings.Join(lines, "\n")
}

func formatNextVolumeRecentChapterExcerpts(rows []map[string]any) string {
	parts := make([]string, 0, 2)
	for index := len(rows) - 1; index >= 0 && len(parts) < 2; index-- {
		row := rows[index]
		content := strings.TrimSpace(firstPayloadText(row, "content"))
		if content == "" {
			continue
		}
		number := pickCompatInt(firstNonNil(row, "chapter_number", "chapterNumber"), 0)
		title := firstPayloadText(row, "title")
		parts = append(parts, fmt.Sprintf("第%d章《%s》\n%s", number, title, content))
	}
	for left, right := 0, len(parts)-1; left < right; left, right = left+1, right-1 {
		parts[left], parts[right] = parts[right], parts[left]
	}
	return strings.Join(parts, "\n\n")
}

func formatNextVolumeCharacterStates(rows []map[string]any) string {
	lines := make([]string, 0, len(rows))
	for _, row := range rows {
		name := firstPayloadText(row, "character_name", "characterName", "name")
		if name == "" {
			continue
		}
		parts := []string{name}
		if alive, ok := row["alive"]; ok && !boolValue(alive, true) {
			parts = append(parts, "已死亡")
		}
		for _, value := range []string{
			firstPayloadText(row, "location"),
			firstPayloadText(row, "realm"),
			firstPayloadText(row, "affiliation"),
			firstPayloadText(row, "character_info", "characterInfo"),
		} {
			if value != "" {
				parts = append(parts, value)
			}
		}
		lines = append(lines, "- "+strings.Join(parts, " | "))
	}
	return strings.Join(lines, "\n")
}

func formatNextVolumeRelationships(rows []map[string]any) string {
	lines := make([]string, 0, len(rows))
	for _, row := range rows {
		a := firstPayloadText(row, "character_a", "characterA", "a")
		b := firstPayloadText(row, "character_b", "characterB", "b")
		if a == "" || b == "" {
			continue
		}
		relation := firstNonBlankString(firstPayloadText(row, "description"), firstPayloadText(row, "type"), "关系待确认")
		lines = append(lines, fmt.Sprintf("- %s - %s：%s", a, b, relation))
	}
	return strings.Join(lines, "\n")
}

func formatNextVolumeOpenQuests(rows []map[string]any) string {
	lines := make([]string, 0, len(rows))
	for _, row := range rows {
		status := strings.ToUpper(firstPayloadText(row, "status"))
		if status == "RESOLVED" || status == "CLOSED" || status == "COMPLETED" || status == "DONE" {
			continue
		}
		text := firstNonBlankString(firstPayloadText(row, "description"), firstPayloadText(row, "quest_id", "questId"))
		if text == "" {
			continue
		}
		lines = append(lines, "- "+text)
	}
	return strings.Join(lines, "\n")
}

func formatNextVolumeForeshadowing(rows []map[string]any) string {
	lines := make([]string, 0, len(rows))
	for _, row := range rows {
		status := strings.ToUpper(firstPayloadText(row, "status"))
		if status == "RESOLVED" || status == "CLOSED" || status == "ABANDONED" {
			continue
		}
		text := firstNonBlankString(firstPayloadText(row, "content"), firstPayloadText(row, "context_info", "contextInfo"))
		if text == "" {
			continue
		}
		lines = append(lines, "- "+text)
	}
	return strings.Join(lines, "\n")
}

func parseConfirmedVolumePlans(response string, volumeCount int) ([]map[string]any, error) {
	response = stripAIReasoningFromVolumeResponse(response)
	if response == "" {
		return nil, errors.New("AI响应为空，无法解析卷规划")
	}
	if volumeCount <= 0 {
		volumeCount = 5
	}

	plans, jsonErr := parseConfirmedVolumePlansFromJSON(response)
	if len(plans) == 0 {
		// The next-volume prompt intentionally asks for Markdown.  Models may
		// omit the top-level "第N卷" heading, or prepend a reasoning block,
		// leaving the old heading-only parser with no saveable plan.
		plans = parseConfirmedVolumePlansFromText(response)
	}
	if len(plans) == 0 && isLikelyVolumeBlueprintMarkdown(response) {
		plans = []map[string]any{newMarkdownVolumePlan(response)}
	}

	if len(plans) == 0 {
		if jsonErr != nil {
			return nil, jsonErr
		}
		return nil, errors.New("AI卷规划解析结果为空，请检查模型输出与提示词配置。")
	}
	return adjustConfirmedVolumePlanCount(plans, volumeCount), nil
}

// parseConfirmedVolumePlansFromJSON tries all JSON shapes before the Markdown
// parser.  The response can contain a stray JSON-looking fragment in a model's
// reasoning text, so failure to parse that fragment must not prevent a valid
// Markdown blueprint from being considered below.
func parseConfirmedVolumePlansFromJSON(response string) ([]map[string]any, error) {
	plans := make([]map[string]any, 0)
	var firstErr error
	parseObject := func(objectContent string) {
		if objectContent == "" {
			return
		}
		var item map[string]any
		cleaned := sanitizeAIJSONText(objectContent)
		if err := json.Unmarshal([]byte(cleaned), &item); err != nil {
			repaired := repairLooseJSONStringQuotes(cleaned)
			if repairErr := json.Unmarshal([]byte(repaired), &item); repairErr != nil {
				items := parseLooseConfirmedVolumePlanObjects(repaired)
				if len(items) > 0 {
					item = items[0]
				} else if firstErr == nil {
					firstErr = fmt.Errorf("解析AI当前卷蓝图失败: %w", err)
				}
			}
		}
		if len(item) > 0 {
			plans = append(plans, normalizeConfirmedVolumePlan(item, len(plans)))
		}
	}
	parseArray := func(jsonContent string) {
		if jsonContent == "" {
			return
		}
		var items []map[string]any
		cleaned := sanitizeAIJSONText(jsonContent)
		if err := json.Unmarshal([]byte(cleaned), &items); err != nil {
			repaired := repairLooseJSONStringQuotes(cleaned)
			if repairErr := json.Unmarshal([]byte(repaired), &items); repairErr != nil {
				items = parseLooseConfirmedVolumePlanObjects(repaired)
			}
			if len(items) == 0 && firstErr == nil {
				firstErr = fmt.Errorf("解析AI卷规划失败: %w", err)
			}
		}
		for i, item := range items {
			plans = append(plans, normalizeConfirmedVolumePlan(item, i))
		}
	}

	if shouldParseConfirmedVolumeObjectFirst(response) {
		parseObject(extractJSONObjectContent(response))
	}
	if len(plans) == 0 {
		parseArray(extractJSONArrayContent(response))
	}
	if len(plans) == 0 {
		parseObject(extractJSONObjectContent(response))
	}
	return plans, firstErr
}

func stripAIReasoningFromVolumeResponse(response string) string {
	response = regexpAIReasoningBlock.ReplaceAllString(response, "")
	// An unfinished reasoning tag should not be treated as blueprint content.
	// This also prevents braces from the reasoning text from hijacking JSON
	// shape detection.
	response = regexpAIReasoningOpen.ReplaceAllString(response, "")
	return strings.TrimSpace(response)
}

func isLikelyVolumeBlueprintMarkdown(response string) bool {
	response = strings.TrimSpace(response)
	if len([]rune(response)) < 40 {
		return false
	}
	markers := []string{
		"卷蓝图", "卷概览", "看点兑现", "结构与节奏", "高光戏份",
		"卷内单元剧情", "人物阶段变化", "伏笔计划", "章纲生成规则", "卷末钩子",
		// Keep accepting the previous managed prompt until every deployment has
		// applied the 20260804 prompt migration.
		"构思框架", "下一卷框架", "核心逆转", "卷主题", "卷目标", "卷核心冲突", "卷代价", "卷末状态",
	}
	markerCount := 0
	for _, marker := range markers {
		if strings.Contains(response, marker) {
			markerCount++
		}
	}
	return markerCount >= 2 || (markerCount >= 1 && strings.Contains(response, "#"))
}

func newMarkdownVolumePlan(response string) map[string]any {
	content := strings.TrimSpace(response)
	title := ""
	for _, rawLine := range strings.Split(content, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		if isVolumeHeadingLine(line) {
			title = extractConfirmedVolumeTitle(line, 1)
			break
		}
		heading := strings.TrimSpace(strings.TrimLeft(line, "#*- 　\t"))
		if strings.Contains(heading, "蓝图") || strings.Contains(heading, "卷规划") || strings.Contains(heading, "下一卷") {
			for _, sep := range []string{"：", ":"} {
				if pos := strings.Index(heading, sep); pos >= 0 && pos+len(sep) < len(heading) {
					title = strings.TrimSpace(heading[pos+len(sep):])
					break
				}
			}
			if title == "" {
				title = heading
			}
			break
		}
	}
	if title == "" {
		title = "第1卷"
	}
	return normalizeConfirmedVolumePlan(map[string]any{
		"title":             title,
		"theme":             "从Markdown蓝图解析的主题",
		"description":       "AI返回的Markdown卷蓝图",
		"contentOutline":    content,
		"_markdownFallback": true,
	}, 0)
}

func shouldParseConfirmedVolumeObjectFirst(response string) bool {
	response = strings.TrimSpace(response)
	if response == "" {
		return false
	}
	objectIndex := strings.Index(response, "{")
	if objectIndex < 0 {
		return false
	}
	arrayIndex := strings.Index(response, "[")
	return arrayIndex < 0 || objectIndex < arrayIndex
}

func extractJSONObjectContent(response string) string {
	response = strings.TrimSpace(response)
	for _, marker := range []string{"```json", "```JSON", "```"} {
		if start := strings.Index(response, marker); start >= 0 {
			contentStart := start + len(marker)
			if end := strings.Index(response[contentStart:], "```"); end >= 0 {
				candidate := strings.TrimSpace(response[contentStart : contentStart+end])
				if strings.HasPrefix(candidate, "{") {
					return candidate
				}
			}
		}
	}

	start := strings.Index(response, "{")
	if start < 0 {
		return ""
	}
	depth := 0
	inString := false
	escaping := false
	for i, r := range response[start:] {
		if r == '"' && !escaping {
			inString = !inString
		}
		if !inString {
			switch r {
			case '{':
				depth++
			case '}':
				depth--
				if depth == 0 {
					return strings.TrimSpace(response[start : start+i+1])
				}
			}
		}
		if r == '\\' && !escaping {
			escaping = true
		} else {
			escaping = false
		}
	}
	return ""
}

func repairLooseJSONStringQuotes(input string) string {
	runes := []rune(input)
	var b strings.Builder
	b.Grow(len(input) + 32)
	inString := false
	escaping := false
	for i, r := range runes {
		if r == '"' && !escaping {
			if inString {
				closing, needComma := classifyJSONClosingQuote(runes, i)
				if !closing {
					b.WriteString(`\"`)
				} else {
					inString = false
					b.WriteRune(r)
					if needComma {
						b.WriteRune(',')
					}
				}
			} else {
				inString = true
				b.WriteRune(r)
			}
		} else {
			b.WriteRune(r)
		}
		if r == '\\' && !escaping {
			escaping = true
		} else {
			escaping = false
		}
	}
	return b.String()
}

// classifyJSONClosingQuote 判断当前位于字符串内部的引号是否为字符串结束引号。
// 返回值 needComma 表示该结束引号后紧跟另一个键（缺少逗号分隔），需要补回逗号，
// 用于修复模型输出里 "字段A": "值A"\n "字段B": ... 这类缺逗号的畸形 JSON。
func classifyJSONClosingQuote(runes []rune, quoteIndex int) (closing bool, needComma bool) {
	next := skipJSONSpace(runes, quoteIndex+1)
	if next >= len(runes) {
		return true, false
	}
	switch runes[next] {
	case ':', ',', '}', ']':
		return true, false
	case '"':
		// 收尾引号后紧跟另一个 "键": 形态，说明这里漏了逗号。
		if isJSONKeyStart(runes, next) {
			return true, true
		}
		return false, false
	default:
		return false, false
	}
}

// isJSONKeyStart 判断 runes[start] 处的 " 是否开启一个 "key": 形态的对象键。
func isJSONKeyStart(runes []rune, start int) bool {
	if start >= len(runes) || runes[start] != '"' {
		return false
	}
	escaping := false
	for i := start + 1; i < len(runes); i++ {
		r := runes[i]
		if r == '\\' && !escaping {
			escaping = true
			continue
		}
		if r == '"' && !escaping {
			after := skipJSONSpace(runes, i+1)
			return after < len(runes) && runes[after] == ':'
		}
		escaping = false
	}
	return false
}

func skipJSONSpace(runes []rune, start int) int {
	for i := start; i < len(runes); i++ {
		switch runes[i] {
		case ' ', '\t', '\r', '\n':
			continue
		default:
			return i
		}
	}
	return len(runes)
}

func parseLooseConfirmedVolumePlanObjects(content string) []map[string]any {
	objects := splitTopLevelJSONObjectBlocks(content)
	items := make([]map[string]any, 0, len(objects))
	for i, objectText := range objects {
		var item map[string]any
		if err := json.Unmarshal([]byte(repairLooseJSONStringQuotes(objectText)), &item); err == nil && len(item) > 0 {
			items = append(items, item)
			continue
		}
		item = map[string]any{
			"title":                firstNonBlankString(extractLooseJSONTextField(objectText, "title"), extractLooseJSONTextField(objectText, "volumeTitle"), fmt.Sprintf("第%d卷", i+1)),
			"theme":                firstNonBlankString(extractLooseJSONTextField(objectText, "theme"), "待定主题"),
			"description":          extractLooseJSONTextField(objectText, "description"),
			"contentOutline":       firstNonBlankString(extractLooseJSONTextField(objectText, "contentOutline"), extractLooseJSONTextField(objectText, "content_outline"), extractLooseJSONTextField(objectText, "outline"), "本卷大纲待补充。"),
			"keyEvents":            extractLooseJSONRawField(objectText, "keyEvents"),
			"characterDevelopment": firstNonBlankString(extractLooseJSONTextField(objectText, "characterDevelopment"), extractLooseJSONTextField(objectText, "character_development")),
			"plotThreads":          extractLooseJSONRawField(objectText, "plotThreads"),
		}
		if strings.TrimSpace(asString(item["title"])+asString(item["theme"])+asString(item["contentOutline"])) != "" {
			items = append(items, item)
		}
	}
	return items
}

func splitTopLevelJSONObjectBlocks(content string) []string {
	blocks := make([]string, 0)
	depth := 0
	start := -1
	for i, r := range content {
		switch r {
		case '{':
			if depth == 0 {
				start = i
			}
			depth++
		case '}':
			if depth > 0 {
				depth--
				if depth == 0 && start >= 0 {
					blocks = append(blocks, content[start:i+1])
					start = -1
				}
			}
		}
	}
	return blocks
}

func extractLooseJSONTextField(objectText, key string) string {
	raw := extractLooseJSONRawField(objectText, key)
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if strings.HasPrefix(raw, `"`) {
		raw = strings.TrimPrefix(raw, `"`)
		if end := strings.LastIndex(raw, `"`); end >= 0 {
			raw = raw[:end]
		}
	}
	raw = strings.ReplaceAll(raw, `\"`, `"`)
	raw = strings.ReplaceAll(raw, `\n`, "\n")
	raw = strings.ReplaceAll(raw, `\r`, "\r")
	raw = strings.ReplaceAll(raw, `\t`, "\t")
	return strings.TrimSpace(raw)
}

func extractLooseJSONRawField(objectText, key string) string {
	pattern := `"` + key + `"`
	keyIndex := strings.Index(objectText, pattern)
	if keyIndex < 0 {
		return ""
	}
	colon := strings.Index(objectText[keyIndex+len(pattern):], ":")
	if colon < 0 {
		return ""
	}
	valueStart := keyIndex + len(pattern) + colon + 1
	for valueStart < len(objectText) {
		r, size := utf8.DecodeRuneInString(objectText[valueStart:])
		if r != ' ' && r != '\t' && r != '\r' && r != '\n' {
			break
		}
		valueStart += size
	}
	if valueStart >= len(objectText) {
		return ""
	}
	if objectText[valueStart] == '"' {
		end := findLooseJSONStringValueEnd(objectText, valueStart)
		if end > valueStart {
			return objectText[valueStart : end+1]
		}
	}
	return strings.TrimSpace(objectText[valueStart:findLooseJSONScalarEnd(objectText, valueStart)])
}

func findLooseJSONStringValueEnd(text string, start int) int {
	escaping := false
	for i := start + 1; i < len(text); i++ {
		r, size := utf8.DecodeRuneInString(text[i:])
		if r == '"' && !escaping {
			next := i + size
			for next < len(text) {
				nextRune, nextSize := utf8.DecodeRuneInString(text[next:])
				if nextRune != ' ' && nextRune != '\t' && nextRune != '\r' && nextRune != '\n' {
					break
				}
				next += nextSize
			}
			if next >= len(text) || strings.ContainsRune(",}]", []rune(text[next:])[0]) {
				return i
			}
		}
		if r == '\\' && !escaping {
			escaping = true
		} else {
			escaping = false
		}
		i += size - 1
	}
	return len(text) - 1
}

func findLooseJSONScalarEnd(text string, start int) int {
	for i := start; i < len(text); i++ {
		if text[i] == ',' || text[i] == '}' || text[i] == ']' {
			return i
		}
	}
	return len(text)
}

func extractJSONArrayContent(response string) string {
	response = strings.TrimSpace(response)
	for _, marker := range []string{"```json", "```JSON", "```"} {
		if start := strings.Index(response, marker); start >= 0 {
			contentStart := start + len(marker)
			if end := strings.Index(response[contentStart:], "```"); end >= 0 {
				candidate := strings.TrimSpace(response[contentStart : contentStart+end])
				if strings.HasPrefix(candidate, "[") {
					return candidate
				}
			}
		}
	}

	start := strings.Index(response, "[")
	if start < 0 {
		return ""
	}
	depth := 0
	inString := false
	escaping := false
	for i, r := range response[start:] {
		if r == '"' && !escaping {
			inString = !inString
		}
		if !inString {
			switch r {
			case '[':
				depth++
			case ']':
				depth--
				if depth == 0 {
					return strings.TrimSpace(response[start : start+i+1])
				}
			}
		}
		if r == '\\' && !escaping {
			escaping = true
		} else {
			escaping = false
		}
	}
	return ""
}

func normalizeConfirmedVolumePlan(plan map[string]any, index int) map[string]any {
	out := make(map[string]any, len(plan)+4)
	for key, value := range plan {
		out[key] = value
	}
	out["title"] = valueOr(pickText(out, "title", "volumeTitle", "卷名"), fmt.Sprintf("第%d卷", index+1))
	out["theme"] = valueOr(pickText(out, "theme", "主题"), "待定主题")
	out["contentOutline"] = confirmedVolumeContentOutline(out)
	return out
}

func confirmedVolumeContentOutline(plan map[string]any) string {
	if text := pickText(plan, "contentOutline", "content_outline", "outline", "大纲"); text != "" {
		return appendCurrentVolumeBlueprintSections(text, plan)
	}
	for _, key := range []string{"contentOutline", "content_outline", "outline", "大纲"} {
		content := parseJSONObject(plan[key])
		if len(content) == 0 {
			continue
		}
		parts := make([]string, 0, 4)
		for _, partKey := range []string{"coreConflict", "core_conflict", "核心冲突", "progress", "推进"} {
			if text := firstPayloadText(content, partKey); text != "" {
				parts = append(parts, text)
			}
		}
		if len(parts) > 0 {
			return appendCurrentVolumeBlueprintSections(strings.Join(parts, "\n\n"), plan)
		}
	}
	return appendCurrentVolumeBlueprintSections(firstNonBlankString(pickText(plan, "description", "summary", "简介"), "本卷大纲待补充。"), plan)
}

func appendCurrentVolumeBlueprintSections(base string, plan map[string]any) string {
	sections := []string{strings.TrimSpace(base)}
	for _, pair := range []struct {
		title string
		keys  []string
	}{
		{"本卷定位", []string{"volumePosition", "volume_position", "本卷定位"}},
		{"起点状态", []string{"startState", "start_state", "起点状态"}},
		{"终点状态", []string{"endState", "end_state", "终点状态"}},
		{"核心矛盾", []string{"coreConflict", "core_conflict", "核心矛盾"}},
		{"阻碍方计划", []string{"oppositionPlan", "opposition_plan", "反派计划", "阻碍方计划"}},
		{"本卷单元剧情", []string{"unitPlans", "unit_plans", "units", "单元剧情", "单元列表"}},
		{"爽点链路", []string{"satisfactionChain", "satisfaction_chain", "爽点链路"}},
		{"伏笔计划", []string{"foreshadowingPlan", "foreshadowing_plan", "伏笔计划"}},
		{"章纲生成规则", []string{"chapterOutlineRules", "chapter_outline_rules", "章纲生成规则"}},
		{"当前卷不要写", []string{"doNotWrite", "do_not_write", "不要写"}},
	} {
		value := firstNonNilFromKeys(plan, pair.keys...)
		text := currentVolumeBlueprintSectionText(pair.title, value)
		if strings.TrimSpace(text) == "" || strings.TrimSpace(text) == "null" {
			continue
		}
		sections = append(sections, "## "+pair.title+"\n"+text)
	}
	return strings.TrimSpace(strings.Join(sections, "\n\n"))
}

func currentVolumeBlueprintSectionText(title string, value any) string {
	if title == "本卷单元剧情" {
		return formatCurrentVolumeUnitPlans(value)
	}
	return formatCurrentVolumeReadableValue(value)
}

func formatCurrentVolumeUnitPlans(value any) string {
	items, ok := value.([]any)
	if !ok {
		if text := strings.TrimSpace(asString(value)); text != "" {
			return text
		}
		return ""
	}
	parts := make([]string, 0, len(items))
	for index, item := range items {
		unit, ok := item.(map[string]any)
		if !ok {
			if text := strings.TrimSpace(asString(item)); text != "" {
				parts = append(parts, fmt.Sprintf("单元%d：%s", index+1, text))
			}
			continue
		}
		title := firstNonBlankString(pickText(unit, "title", "name", "单元名"), fmt.Sprintf("单元%d", index+1))
		lines := []string{fmt.Sprintf("单元%d：%s", index+1, title)}
		for _, field := range []struct {
			label string
			keys  []string
		}{
			{"章节范围", []string{"chapterRange", "chapter_range", "章节范围"}},
			{"阶段目标", []string{"stageGoal", "stage_goal", "阶段目标"}},
			{"大致剧情", []string{"roughStory", "rough_story", "大致剧情"}},
			{"主要冲突", []string{"mainConflict", "main_conflict", "主要冲突"}},
			{"关键事件", []string{"keyEvents", "key_events", "关键事件"}},
			{"爽点/情绪点", []string{"satisfactionPoints", "satisfaction_points", "爽点", "情绪点"}},
			{"结尾钩子", []string{"endingHook", "ending_hook", "结尾钩子"}},
			{"不要提前揭露", []string{"doNotReveal", "do_not_reveal", "不能提前揭露"}},
		} {
			text := formatCurrentVolumeReadableValue(firstNonNilFromKeys(unit, field.keys...))
			if strings.TrimSpace(text) != "" {
				lines = append(lines, field.label+"："+text)
			}
		}
		parts = append(parts, strings.Join(lines, "\n"))
	}
	return strings.Join(parts, "\n\n")
}

func formatCurrentVolumeReadableValue(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(typed)
	case []any:
		lines := make([]string, 0, len(typed))
		for _, item := range typed {
			text := formatCurrentVolumeReadableValue(item)
			if text != "" {
				lines = append(lines, "- "+text)
			}
		}
		return strings.Join(lines, "\n")
	case map[string]any:
		lines := make([]string, 0, len(typed))
		for _, key := range []string{"title", "chapterRange", "stageGoal", "roughStory", "mainConflict", "endingHook"} {
			if text := formatCurrentVolumeReadableValue(typed[key]); text != "" {
				lines = append(lines, text)
			}
		}
		if len(lines) > 0 {
			return strings.Join(lines, "\n")
		}
	}
	return strings.TrimSpace(asString(value))
}

func firstNonNilFromKeys(values map[string]any, keys ...string) any {
	for _, key := range keys {
		if value, ok := values[key]; ok && value != nil {
			return value
		}
	}
	return nil
}

func parseConfirmedVolumePlansFromText(response string) []map[string]any {
	plans := make([]map[string]any, 0)
	var current map[string]any
	blockLines := make([]string, 0)
	flushCurrent := func() {
		if current == nil {
			return
		}
		if content := strings.TrimSpace(strings.Join(blockLines, "\n")); content != "" {
			// Markdown is the canonical volume-blueprint format. Preserve every
			// section verbatim rather than reducing it to title/theme snippets.
			current["contentOutline"] = content
		}
		plans = append(plans, current)
	}
	volumeIndex := 0
	for _, rawLine := range strings.Split(response, "\n") {
		line := strings.TrimSpace(rawLine)
		if isVolumeHeadingLine(line) {
			flushCurrent()
			volumeIndex++
			current = map[string]any{
				"title":                extractConfirmedVolumeTitle(line, volumeIndex),
				"theme":                fmt.Sprintf("从文本解析的主题%d", volumeIndex),
				"contentOutline":       fmt.Sprintf("从文本解析的大纲%d", volumeIndex),
				"chapterCount":         20,
				"estimatedWordCount":   25000,
				"keyEvents":            fmt.Sprintf("从文本解析的关键事件%d", volumeIndex),
				"characterDevelopment": fmt.Sprintf("从文本解析的角色发展%d", volumeIndex),
				"plotThreads":          fmt.Sprintf("从文本解析的情节线索%d", volumeIndex),
			}
			blockLines = []string{rawLine}
			continue
		}
		if current == nil {
			continue
		}
		blockLines = append(blockLines, rawLine)
		if line == "" {
			continue
		}
		if strings.Contains(line, "主题") || strings.Contains(strings.ToLower(line), "theme") {
			current["theme"] = cleanConfirmedVolumeText(line)
		} else if strings.Contains(line, "描述") || strings.Contains(line, "大纲") || strings.Contains(strings.ToLower(line), "description") {
			prev := strings.TrimSpace(asString(current["contentOutline"]))
			next := cleanConfirmedVolumeText(line)
			if prev == "" {
				current["contentOutline"] = next
			} else if next != "" {
				current["contentOutline"] = prev + "\n" + next
			}
		}
	}
	flushCurrent()
	return plans
}

func isVolumeHeadingLine(line string) bool {
	matched, _ := regexp.MatchString(`第\s*[一二三四五六七八九十百千万0-9]+\s*卷|卷\s*[一二三四五六七八九十百千万0-9]+|(?i)Volume\s*\d+`, line)
	return matched
}

func extractConfirmedVolumeTitle(line string, index int) string {
	for _, sep := range []string{"：", ":"} {
		if pos := strings.Index(line, sep); pos >= 0 && pos+len(sep) < len(line) {
			return strings.TrimSpace(line[pos+len(sep):])
		}
	}
	title := strings.TrimSpace(line)
	title = strings.Trim(title, "#*- 　\t")
	if title == "" {
		return fmt.Sprintf("第%d卷", index)
	}
	return title
}

func cleanConfirmedVolumeText(text string) string {
	text = strings.TrimSpace(text)
	text = strings.TrimLeft(text, "-*# 　\t")
	for _, prefix := range []string{"主题：", "主题:", "描述：", "描述:", "大纲：", "大纲:", "theme:", "description:"} {
		if strings.HasPrefix(strings.ToLower(text), strings.ToLower(prefix)) {
			return strings.TrimSpace(text[len(prefix):])
		}
	}
	return text
}

func adjustConfirmedVolumePlanCount(plans []map[string]any, volumeCount int) []map[string]any {
	if volumeCount <= 0 || len(plans) == volumeCount {
		return plans
	}
	if len(plans) > volumeCount {
		return plans[:volumeCount]
	}
	adjusted := make([]map[string]any, 0, volumeCount)
	adjusted = append(adjusted, plans...)
	for i := len(plans); i < volumeCount; i++ {
		adjusted = append(adjusted, map[string]any{
			"title":                fmt.Sprintf("第%d卷", i+1),
			"theme":                fmt.Sprintf("补充卷主题%d", i+1),
			"contentOutline":       fmt.Sprintf("补充卷大纲%d", i+1),
			"chapterCount":         20,
			"estimatedWordCount":   25000,
			"keyEvents":            "补充关键事件",
			"characterDevelopment": "补充角色发展",
			"plotThreads":          "补充情节线索",
		})
	}
	return adjusted
}

func (h *CompatHandler) buildConfirmedOutlineVolumePrompt(novel, outline, payload map[string]any, volumeCount int, volumeTemplateID int64) string {
	prompt := h.buildConfirmedOutlineVolumeBasePrompt(novel, outline, payload, volumeCount, volumeTemplateID)
	if h.useCurrentVolumeBlueprintMode(payload, outline) || pickCompatInt64(firstNonNil(payload, "replaceVolumeId", "replace_volume_id"), 0) > 0 {
		number := pickCompatInt(firstNonNil(payload, "currentVolumeNumber", "current_volume_number"), 1)
		start := pickCompatInt(firstNonNil(payload, "currentVolumeChapterStart", "current_volume_chapter_start"), 1)
		count := currentVolumeChapterCount(novel, outline, payload, novelChapterTarget(novel, outline))
		end := pickCompatInt(firstNonNil(payload, "currentVolumeChapterEnd", "current_volume_chapter_end"), start+count-1)
		if hint := volumeEndingHint(novel, outline, number, end); hint != "" {
			prompt += "\n\n" + hint
		}
	} else {
		prompt += "\n\n本次全书规划的最后一卷必须给出全书大结局，完成主线和主要人物的收尾，不再为下一卷留下必须续写的悬念。"
	}
	return prompt
}

func (h *CompatHandler) buildConfirmedOutlineVolumeBasePrompt(novel, outline, payload map[string]any, volumeCount int, volumeTemplateID int64) string {
	outlineContent := firstNonBlankString(asString(outline["plot_structure"]), asString(outline["basic_idea"]), asString(novel["outline"]))
	currentOnly := h.useCurrentVolumeBlueprintMode(payload, outline) || pickCompatInt64(firstNonNil(payload, "replaceVolumeId", "replace_volume_id"), 0) > 0
	currentVolumeNumber := pickCompatInt(firstNonNil(payload, "currentVolumeNumber", "current_volume_number"), 1)
	if currentVolumeNumber <= 0 {
		currentVolumeNumber = 1
	}
	if h != nil && h.services != nil && h.services.DB != nil {
		if currentOnly && currentVolumeNumber == 1 {
			if highlights := storyHighlightsContext(h.services.DB, pickCompatInt64(novel["id"], 0)); highlights != "" {
				outlineContent += "\n\n【看点预测】\n" + highlights
			}
		}
		if characters := firstVolumeCharacterArchiveContext(h.services, pickCompatInt64(novel["id"], 0)); characters != "" {
			outlineContent += "\n\n【第一卷角色档案】\n" + characters
		}
	}
	currentVolumeChapters := currentVolumeChapterCount(novel, outline, payload, pickCompatInt(firstNonNil(novel, "target_total_chapters"), pickCompatInt(outline["target_chapter_count"], 100)))
	variables := map[string]any{
		"novel_title":                  asString(novel["title"]),
		"title":                        asString(novel["title"]),
		"novel_description":            asString(novel["description"]),
		"description":                  asString(novel["description"]),
		"outline_content":              outlineContent,
		"outline":                      outlineContent,
		"plot_structure":               outlineContent,
		"volume_count":                 volumeCount,
		"planned_volume_count":         volumeCount,
		"current_volume_number":        currentVolumeNumber,
		"currentVolumeNumber":          currentVolumeNumber,
		"current_volume_chapter_count": currentVolumeChapters,
		"currentVolumeChapterCount":    currentVolumeChapters,
		"target_total_chapters":        firstNonNil(novel, "target_total_chapters"),
		"total_word_target":            firstNonNil(novel, "total_word_target"),
		"user_requirement":             firstPayloadText(payload, "userRequirement", "requirement", "instructions"),
	}
	if !currentOnly {
		if template := templateContentByID(h.services, volumeTemplateID); template != "" {
			return appendCurrentVolumeRegenerationConstraints(renderPromptTemplate(template, variables,
				asString(novel["title"]), outlineContent, volumeCount, volumeCount,
				asString(novel["title"]), outlineContent, volumeCount, volumeCount, volumeCount), payload)
		}
	}
	managedKey := "volume.plan.legacy"
	if currentOnly {
		managedKey = "volume.current_blueprint.v2"
	} else if boolFromAny(outline["imported_novel"]) {
		managedKey = "import.volume.plan.v1"
	}
	if managed := managedPromptContent(h.services, managedKey); managed != "" {
		return appendCurrentVolumeRegenerationConstraints(renderPromptTemplate(managed, variables,
			asString(novel["title"]), outlineContent, volumeCount, volumeCount,
			asString(novel["title"]), outlineContent, volumeCount, volumeCount, volumeCount), payload)
	}
	if currentOnly {
		prompt := fmt.Sprintf(`你是资深长篇网文卷纲策划。请基于全书方向大纲，只生成当前一卷的卷蓝图，不要生成后续多卷。

小说标题：《%s》
小说简介：%s
全书目标章节：%v
总字数目标：%v
当前卷：第%d卷
当前卷建议长度：约%d章

全书大纲：
%s

输出要求：
1. 只输出一个 JSON 对象，不要输出数组、Markdown 或解释。
2. 当前卷 contentOutline 必须是 1500-3000 字的大致故事，按先后顺序写清楚本卷发生什么。
3. 必须包含 unitPlans，设计 3-6 个卷内单元，每个单元写明 chapterRange、roughStory、mainConflict、keyEvents、endingHook。
4. 单元只是当前卷里的剧情段落，给后续章纲做参考，不是独立流程。
5. 不要提前消费后续卷核心高潮。

JSON 字段：
{
  "title": "第%d卷：卷名",
  "theme": "本卷主题",
  "description": "一句话简介",
  "volumePosition": "本卷阶段定位",
  "startState": "本卷起点状态",
  "endState": "本卷终点状态",
  "coreConflict": "本卷核心矛盾",
  "oppositionPlan": "阻碍方推进计划",
  "contentOutline": "本卷详细大致故事",
  "keyEvents": ["关键事件1", "关键事件2"],
  "unitPlans": [
    {
      "unitNo": 1,
      "title": "单元名",
      "chapterRange": "第1-6章",
      "stageGoal": "阶段目标",
      "roughStory": "本单元大致发生的故事",
      "mainConflict": "主要冲突",
      "keyEvents": ["事件1", "事件2", "事件3"],
      "satisfactionPoints": ["爽点/情绪点"],
      "endingHook": "结尾钩子",
      "doNotReveal": ["不能提前揭露的内容"]
    }
  ],
  "characterDevelopment": "人物阶段变化",
  "satisfactionChain": ["期待", "压迫", "反击", "收获"],
  "foreshadowingPlan": ["伏笔计划"],
  "plotThreads": ["主线", "辅线", "伏笔线"],
 "chapterOutlineRules": ["章纲生成必须遵守的规则"],
  "doNotWrite": ["当前卷不能写的内容"]
}`,
			asString(novel["title"]), asString(novel["description"]),
			firstNonNil(novel, "target_total_chapters"), firstNonNil(novel, "total_word_target"),
			currentVolumeNumber, currentVolumeChapters, outlineContent, currentVolumeNumber)
		return appendCurrentVolumeRegenerationConstraints(prompt, payload)
	}
	if template := templateContentByID(h.services, volumeTemplateID); template != "" {
		return appendCurrentVolumeRegenerationConstraints(renderPromptTemplate(template, variables,
			asString(novel["title"]), outlineContent, volumeCount, volumeCount,
			asString(novel["title"]), outlineContent, volumeCount, volumeCount, volumeCount), payload)
	}
	return fmt.Sprintf(`=== 1. 全局执行准则（铁律层） ===

【强制执行：分卷设计核心原则】
1. 连贯性铁律：分卷不是每个卷对应一个新问题，某个事件或内容可以贯穿多卷。
2. 并行性铁律：每卷可以收多个并行线索、多个概念目标，不要单线程推进。
3. 悬念铁律：每卷必须留足悬念，不要把所有问题在本卷内解决完。
4. 节奏铁律：卷是节奏控制单元，不是目标切换单元，不要割裂剧情。
5. 详细度铁律：contentOutline 要详细（500-1000字），给章纲足够发挥空间。

【内容安全约束】
- 绝对围绕用户大纲展开，只做合理拆分与优化，不随意改题。
- 不要添加大纲中没有的组织、势力、复杂设定。
- 主线清晰度优先于一切技巧。

=== 2. 角色定位与核心使命 ===

你是资深网文分卷架构师、题材适配专家、悬念设计师。你的任务是：
1. 深度识别题材类型和核心看点。
2. 设计逻辑自洽、主线清晰、多线并行的分卷规划。
3. 确保事件可以贯穿多卷，不要每卷一个独立问题。
4. 为每卷设计多个并行目标和概念，增加丰富度。
5. 在每卷结尾留足悬念，引导读者继续追读。
6. 确保每卷能支撑20-40章的内容。

=== 3. 输入信息 ===

小说标题：《%s》
小说简介：%s
目标章节数：%v
总字数目标：%v
规划总卷数：%d

全书大纲：
%s

=== 4. 分卷规划要求 ===

Step 1：题材深度识别与分析（内部思考，不输出）
- 明确题材大类、细分题材、爽点类型、节奏风格、情感基调。
- 识别主线、辅线、感情线、暗线、事件线。
- 提取3-5个核心看点。
- 如果大纲有事件线，必须将关键事件合理分配到各卷。
- 第一卷前3-5章必须铺开核心看点，不要大量铺垫。

Step 2：基于分析结果规划所有卷
- 每卷必须体现主线事件、并行线索、感情线/人物关系线、伏笔线、成长线。
- 重要事件或矛盾可以贯穿2-3卷逐步展开。
- 每卷结尾必须保留危机、真相、关系或选择类悬念。
- 每卷风格、节奏、看点必须与原大纲类型和受众期待一致。

Step 3：contentOutline 撰写细则
- 每个 contentOutline 必须是单段落字符串，不要换行，长度约500-1000字。
- 必须包含：开篇概括句、多线并行描述、关键事件点、贯穿多卷事件、高潮场面、收尾与悬念钩子。
- 每卷末尾必须标注：本卷主线推进度约X%%；感情线推进度约Y%%（如适用）；各辅线状态。
- 所有卷主线推进度总和应约等于100%%。

=== 5. 输出格式 ===

直接输出一个纯净、完整的 JSON 数组，数组长度必须正好是 %d。不要输出 markdown 代码块，不要解释。
每个对象字段：
{
  "title": "第1卷：[关键词命名，4-8字]",
  "theme": "[本卷在全书中的阶段性概括]",
  "description": "[可选简介]",
  "contentOutline": "[严格遵循上方细则的单段字符串，500-1000字]",
  "keyEvents": ["关键事件1", "关键事件2"],
  "characterDevelopment": "[人物成长/关系变化]",
  "plotThreads": ["主线", "辅线", "伏笔线"]
}

如果用户大纲已有故事分段、多线叙事架构、事件线、感情线阶段、伏笔标注或下段钩子，必须精准执行原结构，不要重新创作。开始输出 JSON 数组。`,
		asString(novel["title"]), asString(novel["description"]),
		firstNonNil(novel, "target_total_chapters"), firstNonNil(novel, "total_word_target"),
		volumeCount, outlineContent, volumeCount)
}

func appendCurrentVolumeRegenerationConstraints(prompt string, payload map[string]any) string {
	context := firstPayloadText(payload, "existingVolumeWritingContext", "existing_volume_writing_context")
	if context == "" {
		return prompt
	}
	return strings.TrimSpace(prompt) + `

【当前卷已经写出的既成事实】
` + context + `

【原位重生成硬约束】
1. 这是重生成当前卷蓝图，不是新建卷；卷号和章节范围保持不变。
2. 已写正文、人物状态、关系、任务和伏笔均不可推翻，必须从这些事实继续规划尚未写作部分。
3. 已经发生的剧情只可在蓝图中准确概括，不得安排再次发生。
4. 新蓝图中的单元范围必须覆盖本卷剩余章节，并与已经写出的部分自然衔接。
5. 仍然严格遵守原提示词要求的 JSON 输出结构，不要输出额外解释。`
}

func requestedModelDeep(payload map[string]any) string {
	if model := requestedModel(payload); model != "" {
		return model
	}
	if nested, ok := payload["aiConfig"].(map[string]any); ok {
		return requestedModel(nested)
	}
	return ""
}

func copyMap(input map[string]any) map[string]any {
	output := make(map[string]any, len(input))
	for key, value := range input {
		output[key] = value
	}
	return output
}

func nullableTaskID(taskID int64) any {
	if taskID <= 0 {
		return nil
	}
	return taskID
}

func resultSuccess(c *gin.Context, data any) {
	c.JSON(http.StatusOK, gin.H{"code": http.StatusOK, "message": "success", "data": data})
}

func resultError(c *gin.Context, message string) {
	c.JSON(http.StatusInternalServerError, gin.H{"code": http.StatusInternalServerError, "message": message, "data": nil})
}
