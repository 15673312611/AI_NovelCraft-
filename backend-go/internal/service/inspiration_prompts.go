package service

import (
	_ "embed"
	"strings"
	"time"
)

//go:embed prompts/inspiration_reader_v1.txt
var inspirationReaderPrompt string

//go:embed prompts/inspiration_consolidate_v1.txt
var inspirationConsolidatePrompt string

//go:embed prompts/inspiration_outline_v1.txt
var inspirationOutlinePrompt string

// The immutable initial texts identify untouched built-ins. Never sync over
// an administrator's edited content or change their selected default.
//
//go:embed prompts/legacy/inspiration_reader_initial.md
var initialInspirationReaderPrompt string

//go:embed prompts/legacy/inspiration_consolidate_initial.md
var initialInspirationConsolidatePrompt string

//go:embed prompts/legacy/inspiration_consolidate_previous.md
var previousInspirationConsolidatePrompt string

//go:embed prompts/legacy/inspiration_outline_initial.md
var initialInspirationOutlinePrompt string

func normalizeInspirationSeedContent(content string) string {
	return strings.ReplaceAll(strings.TrimPrefix(content, "\uFEFF"), "\r\n", "\n")
}

func (s *Services) upgradeInitialInspirationPrompt(seed managedPromptSeed) error {
	var initial string
	switch seed.Key {
	case "inspiration.reader.v1":
		initial = initialInspirationReaderPrompt
	case "inspiration.consolidate.v1":
		initial = initialInspirationConsolidatePrompt
	case "inspiration.outline.v1":
		initial = initialInspirationOutlinePrompt
	default:
		return nil
	}
	var rows []struct {
		ID      int64
		Content string
	}
	query := s.DB.Table("prompt_templates").Where("prompt_key = ? AND type = 'official' AND user_id IS NULL", seed.Key)
	if err := query.Select("id, content").Find(&rows).Error; err != nil {
		return err
	}
	for _, row := range rows {
		content := normalizeInspirationSeedContent(row.Content)
		previousConsolidation := seed.Key == "inspiration.consolidate.v1" && content == normalizeInspirationSeedContent(previousInspirationConsolidatePrompt)
		if content != normalizeInspirationSeedContent(initial) && !previousConsolidation {
			continue
		}
		// Binary comparison is intentional: MySQL's text collation must not
		// ignore a concurrent edit's case or whitespace differences.
		if err := s.DB.Table("prompt_templates").
			Where("id = ? AND prompt_key = ? AND type = 'official' AND user_id IS NULL AND BINARY content = BINARY ?", row.ID, seed.Key, row.Content).
			Updates(map[string]any{"content": seed.Content, "updated_time": time.Now()}).Error; err != nil {
			return err
		}
	}
	return nil
}

func managedPromptSeeds() []managedPromptSeed {
	return append(baseManagedPromptSeeds(),
		managedPromptSeed{Key: "inspiration.reader.v1", Name: "【灵感池】单章读者脑洞", Category: "inspiration_read", SortOrder: 150, Description: "单章隔离审稿：原文证据分层、十类因果变形、期待与回报、反例修正和淘汰检查，精选0至3条可写灵感。", Content: inspirationReaderPrompt},
		managedPromptSeed{Key: "inspiration.consolidate.v1", Name: "【灵感池】批次前去重整合", Category: "inspiration_consolidate", SortOrder: 151, Description: "章纲批次前独立调用，合并重复候选、保留差异、根据真实证据确认兑现；仅返回增量动作。", Content: inspirationConsolidatePrompt},
		managedPromptSeed{Key: "inspiration.outline.v1", Name: "【灵感池】章纲采用规则", Category: "inspiration_outline", SortOrder: 152, Description: "追加到章纲规划提示词，定义灵感与事实、世界观和宏观计划的优先关系；不额外调用模型。", Content: inspirationOutlinePrompt},
	)
}
