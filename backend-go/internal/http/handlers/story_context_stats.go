package handlers

import (
	"math"
	"strings"
	"unicode/utf8"

	"novel-backend-go/internal/service"
)

type StoryContextSectionStats struct {
	Name       string  `json:"name"`
	Characters int     `json:"characters"`
	Percent    float64 `json:"percent"`
}

type StoryContextStats struct {
	Characters int                        `json:"characters"`
	Messages   int                        `json:"messages"`
	Sections   []StoryContextSectionStats `json:"sections"`
}

// Count Unicode code points in the final message contents. This is neither a
// SQL reconstruction nor a token estimate and excludes JSON transport overhead.
func measureStoryContext(messages []service.AIMessage) StoryContextStats {
	stats := StoryContextStats{Messages: len(messages), Sections: []StoryContextSectionStats{}}
	indices := map[string]int{}
	for _, msg := range messages {
		name := "其他提示与要求"
		switch {
		case strings.HasPrefix(msg.Content, "【前情核心账本】"), strings.HasPrefix(msg.Content, "【历史资料："):
			name = "账本记忆"
		case strings.HasPrefix(msg.Content, "【全书大纲】"):
			name = "全书大纲"
		case strings.HasPrefix(msg.Content, "【本卷人设卡】"):
			name = "人物设定"
		case strings.Contains(msg.Content, "上一章剧情回顾"):
			name = "上一章正文"
		case strings.HasPrefix(msg.Content, "【当前章节细纲"), strings.HasPrefix(msg.Content, "【本章计划（尚未发生）】"):
			name = "本章细纲"
		case strings.HasPrefix(msg.Content, "【作者提供的关联素材】"), strings.HasPrefix(msg.Content, "【参考"), strings.HasPrefix(msg.Content, "【关联"):
			name = "参考素材"
		}
		size := utf8.RuneCountInString(msg.Content)
		stats.Characters += size
		index, ok := indices[name]
		if !ok {
			index = len(stats.Sections)
			indices[name] = index
			stats.Sections = append(stats.Sections, StoryContextSectionStats{Name: name})
		}
		stats.Sections[index].Characters += size
	}
	if stats.Characters > 0 {
		for i := range stats.Sections {
			stats.Sections[i].Percent = math.Round(float64(stats.Sections[i].Characters)*10000/float64(stats.Characters)) / 100
		}
	}
	return stats
}
