package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"unicode/utf16"

	"github.com/gin-gonic/gin"
	"novel-backend-go/internal/service"
)

type StoryContextResource struct {
	Name          string `json:"name"`
	Content       string `json:"content"`
	Reason        string `json:"reason"`
	SourceChapter int    `json:"sourceChapter,omitempty"`
}

type StoryContext struct {
	ChapterNumber int                       `json:"chapterNumber"`
	Task          string                    `json:"task"`
	Hash          string                    `json:"hash"`
	Memory        service.StoryMemoryStatus `json:"memory"`
	Resources     []StoryContextResource    `json:"resources"`
	Messages      []service.AIMessage       `json:"-"`
}

func contextResourceName(content string) string {
	first := strings.SplitN(strings.TrimSpace(content), "\n", 2)[0]
	return truncateRunes(first, 60)
}

func (h *CompatHandler) buildStoryContext(novelID int64, number int, task string, payload map[string]any) (*StoryContext, error) {
	if number <= 0 {
		return nil, fmt.Errorf("请指定当前章节")
	}
	status, err := h.services.StoryMemoryStatus(novelID, number)
	if err != nil {
		return nil, err
	}
	result := &StoryContext{ChapterNumber: number, Task: task, Memory: status, Resources: []StoryContextResource{}}
	base := h.rawStoryWritingMessages(novelID, number, payload)
	if len(base) == 0 {
		return nil, fmt.Errorf("无法读取小说资料")
	}
	query := h.agenticCurrentChapterOutline(novelID, number) + "\n" + firstPayloadText(payload, "content", "chapterContent", "selection") + "\n" + firstPayloadText(payload, "userAdjustment", "requirements", "instructions")
	archives, err := h.services.ValidStoryArchives(novelID, number)
	if err != nil {
		return nil, err
	}
	recalled := recallStoryItems(archives, query)
	// Prefer explicit relevant facts over general seeds when the budget is full.
	sort.SliceStable(recalled, func(i, j int) bool {
		if storyTextRelated(query, recalled[i].Content) != storyTextRelated(query, recalled[j].Content) {
			return storyTextRelated(query, recalled[i].Content)
		}
		if (recalled[i].Evidence != "") != (recalled[j].Evidence != "") {
			return recalled[i].Evidence != ""
		}
		return recalled[i].Name < recalled[j].Name
	})
	budget := 6000
	for _, item := range recalled {
		text := fmt.Sprintf("【历史资料：%s】\n来源：第%d章\n%s", item.Name, item.SourceChapter, item.Content)
		if item.Evidence != "" {
			text += "\n原文证据：“" + item.Evidence + "”"
		}
		length := len([]rune(text))
		if length > budget {
			continue
		}
		budget -= length
		base = append(base, service.AIMessage{Role: "system", Content: text})
		result.Resources = append(result.Resources, StoryContextResource{"历史资料：" + item.Name, text, item.Reason, item.SourceChapter})
	}
	if task != "writing" && task != "continuation" {
		// Reuse exactly the same factual blocks, excluding generation instructions.
		filtered := []service.AIMessage{}
		if len(base) > 0 {
			filtered = append(filtered, service.AIMessage{Role: "system", Content: "【本书文风参考】仅采用下面的语言与表达偏好；其中生成整章的任务描述不适用于本次编辑，输出格式以最后的编辑任务为准。\n" + base[0].Content})
		}
		for _, msg := range base {
			if strings.Contains(msg.Content, "【全书大纲】") || strings.Contains(msg.Content, "【本卷人设卡】") || strings.Contains(msg.Content, "【前情核心账本】") || strings.Contains(msg.Content, "【历史资料：") || strings.Contains(msg.Content, "上一章剧情回顾") || strings.Contains(msg.Content, "【当前章节细纲") || strings.Contains(msg.Content, "【作者提供的关联素材】") || strings.Contains(msg.Content, "【关联") || strings.Contains(msg.Content, "【参考") {
				filtered = append(filtered, msg)
			}
		}
		if outline := h.agenticCurrentChapterOutline(novelID, number); outline != "" {
			filtered = append(filtered, service.AIMessage{Role: "system", Content: "【本章计划（尚未发生）】\n" + outline})
		}
		base = filtered
	}
	base = append(base, service.AIMessage{Role: "system", Content: "【事实使用规则】\n大纲、章纲和卷人设中的未来计划不是已发生事实。人物说法、推测和已证实事实必须区分。正文与设定冲突时指出冲突，不能擅自改写历史。对回忆、梦境、谎言和已解释的复活避免误报。"})
	for _, msg := range base {
		if strings.Contains(msg.Content, "【历史资料：") {
			continue
		}
		result.Resources = append(result.Resources, StoryContextResource{contextResourceName(msg.Content), msg.Content, "本次任务实际带入的资料或要求", 0})
	}
	revision, err := service.StoryMemoryRevision(h.services.DB, novelID, number)
	if err != nil {
		return nil, err
	}
	if revision != status.Revision {
		return nil, fmt.Errorf("故事资料在准备期间发生变化，请重试")
	}
	result.Messages = base
	bytes, _ := json.Marshal(base)
	result.Hash = service.ContentHash(string(bytes))
	return result, nil
}

func (h *CompatHandler) storyRecallBlock(id int64, before int, query string) string {
	rows, err := h.services.ValidStoryArchives(id, before)
	if err != nil {
		return ""
	}
	items := recallStoryItems(rows, query)
	sort.SliceStable(items, func(i, j int) bool {
		if storyTextRelated(query, items[i].Content) != storyTextRelated(query, items[j].Content) {
			return storyTextRelated(query, items[i].Content)
		}
		return items[i].Name < items[j].Name
	})
	var b strings.Builder
	budget := 6000
	for _, item := range items {
		text := fmt.Sprintf("第%d章来源：%s\n%s\n", item.SourceChapter, item.Content, item.Evidence)
		if len([]rune(text)) > budget {
			continue
		}
		budget -= len([]rune(text))
		b.WriteString(text)
	}
	return b.String()
}

func (h *CompatHandler) buildAgenticChapterWritingMessages(novelID int64, number int, payload map[string]any) []service.AIMessage {
	prepared, err := h.buildStoryContext(novelID, number, "writing", payload)
	if err != nil {
		return nil
	}
	return prepared.Messages
}

func (h *CompatHandler) StoryContextPreview(c *gin.Context) {
	id := paramInt64(c, "novelId")
	if !requireNovelOwner(c, h.services, id) {
		return
	}
	var payload map[string]any
	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "参数错误"})
		return
	}
	number := pickCompatInt(payload["chapterNumber"], 0)
	prepared, err := h.buildStoryContext(id, number, firstNonBlankString(asString(payload["task"]), "writing"), payload)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, prepared)
}

// Shared by the existing review, correction, rewrite and remove-trace APIs.
func (h *CompatHandler) taskStoryPrompt(c *gin.Context, payload map[string]any, prompt string) (string, error) {
	id := pickCompatInt64(payload["novelId"], paramInt64(c, "novelId"))
	if id <= 0 {
		return prompt, nil
	} // Standalone documents retain their own flow.
	if !requireNovelOwner(c, h.services, id) {
		return "", fmt.Errorf("无权限读取小说资料")
	}
	number := pickCompatInt(payload["chapterNumber"], 0)
	if boolValue(payload["documentMode"], false) {
		return prompt, nil
	}
	if number <= 0 {
		return "", fmt.Errorf("请指定章节，避免读取错误时间的故事记忆")
	}
	prepared, err := h.buildStoryContext(id, number, "editing", payload)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, msg := range prepared.Messages {
		b.WriteString(msg.Content)
		b.WriteString("\n\n")
	}
	if names := h.storyCharacterNames(id, number); len(names) > 0 {
		b.WriteString("【人物姓名、别名白名单（不得误改）】\n" + strings.Join(names, "、") + "\n\n")
	}
	if selection := firstPayloadText(payload, "selection", "selectedText"); selection != "" {
		full := firstPayloadText(payload, "chapterContent", "fullContent")
		start := strings.Index(full, selection)
		if rawStart, ok := payload["selectionStart"]; ok {
			units := utf16.Encode([]rune(full))
			left, right := pickCompatInt(rawStart, -1), pickCompatInt(payload["selectionEnd"], -1)
			if left < 0 || right < left || right > len(units) || string(utf16.Decode(units[left:right])) != selection {
				return "", fmt.Errorf("选区与原文版本不一致，请重新选择")
			}
			start = len(string(utf16.Decode(units[:left])))
		}
		if start >= 0 {
			b.WriteString("【选区左侧承接】\n" + truncateRunesFromTail(full[:start], 900) + "\n【选区右侧承接】\n" + truncateRunes(full[start+len(selection):], 900) + "\n")
		}
		b.WriteString("仅输出选区的改写结果；保持说话人、称谓、知情度、物品归属和左右承接，不添加关键设定或新事件。\n")
	}
	b.WriteString(prompt)
	return b.String(), nil
}

func (h *CompatHandler) storyCharacterNames(id int64, number int) []string {
	ledger := h.lastStoryArchive(id, number)
	names := []string{}
	for name := range ledger.Characters {
		names = append(names, name)
	}
	for _, fact := range ledger.Facts {
		names = append(names, fact.Aliases...)
	}
	if ledger.Protagonist.Name != "" {
		names = append(names, ledger.Protagonist.Name)
	}
	// Also include planned characters before their first prose appearance.
	if h.services.Schema.TableExists("volume_character_profiles") {
		volume := h.agenticCurrentVolumeRow(id, number)
		var rows []struct{ CharacterName string }
		_ = h.services.DB.Table("volume_character_profiles").Select("character_name").Where("volume_id = ?", volume["id"]).Scan(&rows).Error
		for _, row := range rows {
			names = append(names, row.CharacterName)
		}
	}
	sort.Strings(names)
	return names
}
