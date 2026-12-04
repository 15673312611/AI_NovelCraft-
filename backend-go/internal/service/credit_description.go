package service

import (
	"regexp"
	"strings"
)

// Keep billing labels separate from task identifiers: routing and model-call
// logs still need the original identifiers. This also handles stored records
// created before billing descriptions were localized.
var creditTaskDescriptions = map[string]string{
	"chapter_writing":                         "章节正文生成",
	"chapter_continuation_preview":            "章节续写",
	"chapter_summary":                         "章节摘要生成",
	"chapter_memory_extraction":               "章节记忆提取",
	"narrative_ledger_roll":                   "叙事状态账本更新",
	"ledger_consolidate":                      "故事记忆整理",
	"core_state_extraction":                   "核心状态提取",
	"core_settings_extraction":                "核心设定提取",
	"entity_extraction":                       "实体信息提取",
	"outline_generation_stream":               "小说大纲生成",
	"outline_optimization":                    "小说大纲优化",
	"volume_outline_optimization":             "分卷大纲优化",
	"volume_chapter_outlines_generation":      "分卷章节细纲生成",
	"volume_chapter_outlines_regeneration":    "分卷章节细纲重新生成",
	"volume_character_profiles":               "本卷角色档案生成",
	"current_volume_blueprint_preview":        "当前卷蓝图生成",
	"next_volume_blueprint_preview":           "下一卷蓝图预览",
	"generate_next_volume_blueprint":          "下一卷蓝图生成",
	"generate_volumes_from_confirmed_outline": "根据全书大纲生成分卷",
	"next_volume_character_state":             "下一卷角色状态生成",
	"volume_next_guidance":                    "下一卷创作指导",
	"import_novel_outline_infer":              "导入小说大纲推断",
	"import_story_memory":                     "导入续写资料整理",
	"novel_foundation_world":                  "世界观设定生成",
	"novel_foundation_characters":             "角色设定生成",
	"novel_foundation_satisfaction":           "爽点设定生成",
	"novel_foundation_highlights":             "故事看点生成",
	"generate_chapter_titles":                 "章节标题生成",
	"smart_suggestions":                       "智能修改建议",
	"trace_removal_strong":                    "AI强力消痕",
	"continuity_check":                        "剧情连续性检查",
	"inspiration_read":                        "灵感池单章分析",
	"inspiration_consolidate":                 "灵感池去重整合",
	"agent_run":                               "智能助手创作",
	"agent_draft_chapter_revision":            "智能助手章节修订",
	"agent_generate_chapter":                  "智能助手章节生成",
	"agent_derive_outline":                    "智能助手大纲推导",
	"novel_craft_dialogue":                    "小说创作对话",
	"short_story_chapter_review":              "短篇小说章节审稿",
	"short_story_chapter_analyze":             "短篇小说章节分析",
	"short_story_outline_update":              "短篇小说大纲更新",
	"short_story_hooks_update":                "短篇小说章节看点更新",
	"video_script_episode_review":             "视频脚本分集审稿",
	"video_script_episode_analyze":            "视频脚本分集分析",
	"video_script_outline_update":             "视频脚本大纲更新",
	"video_script_hooks_update":               "视频脚本分集看点更新",
	"ai_call_service":                         "AI内容生成",
}

// AIText and AIStream derive their task identifiers from request paths. Match
// route suffixes so API prefixes (including custom prefixes) do not leak into
// billing labels. Numeric resource IDs must not become part of the label.
var creditRouteDescriptions = []struct {
	pattern *regexp.Regexp
	label   string
}{
	{regexp.MustCompile(`(^|_)ai_chat_stream$`), "AI创作对话"},
	{regexp.MustCompile(`(^|_)ai_remove_trace_stream$`), "AI痕迹消除"},
	{regexp.MustCompile(`(^|_)ai_review_manuscript_stream$`), "稿件审稿"},
	{regexp.MustCompile(`(^|_)ai_polish_selection$`), "选中文本润色"},
	{regexp.MustCompile(`(^|_)ai_proofread$`), "文本校对"},
	{regexp.MustCompile(`(^|_)ai_generate_novel_creation_field$`), "小说书名与简介生成"},
	{regexp.MustCompile(`(^|_)outline_generate_stream$`), "小说大纲生成"},
	{regexp.MustCompile(`(^|_)outline_optimize_stream$`), "小说大纲优化"},
	{regexp.MustCompile(`(^|_)volumes_[0-9]+_optimize_outline_stream$`), "分卷大纲优化"},
	{regexp.MustCompile(`(^|_)volumes_[0-9]+_current_blueprint_stream$`), "当前卷蓝图生成"},
	{regexp.MustCompile(`(^|_)agentic_generate_chapters_stream$`), "章节正文生成"},
	{regexp.MustCompile(`(^|_)novels_[0-9]+_rewrite_stream$`), "章节重写"},
	{regexp.MustCompile(`(^|_)novel_craft_[0-9]+_write_chapter_stream$`), "章节正文生成"},
	{regexp.MustCompile(`(^|_)novel_craft_[0-9]+_continue_chapter_stream$`), "章节续写"},
}

// CreditTransactionDescription localizes known internal task identifiers only.
// Existing Chinese descriptions, custom notes and unknown values are preserved.
func CreditTransactionDescription(description string) string {
	key := strings.ToLower(strings.TrimSpace(description))
	key = strings.NewReplacer("-", "_", "/", "_").Replace(key)
	key = strings.Trim(key, "_")
	if label, ok := creditTaskDescriptions[key]; ok {
		return label
	}
	for _, route := range creditRouteDescriptions {
		if route.pattern.MatchString(key) {
			return route.label
		}
	}
	return description
}
