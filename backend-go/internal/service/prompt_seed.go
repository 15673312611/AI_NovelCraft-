package service

import (
	_ "embed"
	"log"
	"strings"

	"gorm.io/gorm"
)

//go:embed prompts/story_highlights_v1.txt
var storyHighlightsPromptV1 string

//go:embed prompts/foundation_characters_v1.txt
var foundationCharactersPromptV1 string

//go:embed prompts/outline_advanced.txt
var advancedOutlinePrompt string

//go:embed prompts/current_volume_blueprint_v2.txt
var currentVolumeBlueprintPromptV2 string

//go:embed prompts/volume_chapter_outline_opening_three_v1.txt
var volumeChapterOutlineOpeningThreePromptV1 string

//go:embed prompts/next_volume_blueprint_v1.txt
var nextVolumeBlueprintPromptV1 string

//go:embed prompts/narrative_ledger_roll_v1.txt
var narrativeLedgerRollPromptV1 string

//go:embed prompts/volume_chapter_outline_batch_principles_v1.txt
var volumeBatchPrinciplesPromptV1 string

type managedPromptSeed struct {
	Key         string
	Name        string
	Category    string
	Description string
	Variables   string
	SortOrder   int
	Content     string
}

func (s *Services) EnsureManagedPromptSeeds() {
	if s == nil || s.DB == nil || s.Schema == nil || !s.Schema.TableExists("prompt_templates") {
		return
	}
	if err := s.ensurePromptTemplateMetadata(); err != nil {
		log.Printf("managed prompt seed skipped: %v", err)
		return
	}
	for _, seed := range managedPromptSeeds() {
		if strings.TrimSpace(seed.Key) == "" {
			continue
		}
		var exists int64
		_ = s.DB.Raw(`SELECT COUNT(*) FROM prompt_templates WHERE prompt_key = ?`, seed.Key).Scan(&exists).Error
		if exists > 0 {
			continue
		}
		record := map[string]any{
			"name":         seed.Name,
			"content":      seed.Content,
			"type":         "official",
			"user_id":      nil,
			"category":     seed.Category,
			"description":  seed.Description,
			"prompt_key":   seed.Key,
			"variables":    seed.Variables,
			"is_active":    1,
			"is_default":   1,
			"sort_order":   seed.SortOrder,
			"usage_count":  0,
			"created_time": gorm.Expr("NOW()"),
			"updated_time": gorm.Expr("NOW()"),
		}
		if err := s.DB.Table("prompt_templates").Create(record).Error; err != nil {
			log.Printf("managed prompt seed failed for %s: %v", seed.Key, err)
		}
	}
}

// EnsureFoundationAssetsSchema creates the foundation storage for deployments
// that have not yet run the original SQL migration.
func (s *Services) EnsureFoundationAssetsSchema() {
	if s == nil || s.DB == nil || s.Schema == nil {
		return
	}
	if err := s.DB.Exec(`
		CREATE TABLE IF NOT EXISTS novel_foundations (
			id BIGINT NOT NULL AUTO_INCREMENT,
			novel_id BIGINT NOT NULL,
			world_content LONGTEXT NULL,
			world_status VARCHAR(24) NOT NULL DEFAULT 'EMPTY',
			satisfaction_content LONGTEXT NULL,
			satisfaction_status VARCHAR(24) NOT NULL DEFAULT 'EMPTY',
			characters_content LONGTEXT NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
			PRIMARY KEY (id),
			UNIQUE KEY uk_novel_foundations_novel (novel_id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`).Error; err != nil {
		log.Printf("foundation assets schema initialization failed: %v", err)
		return
	}
	s.Schema.MarkTableExists("novel_foundations")
	// CREATE TABLE IF NOT EXISTS does not add columns to an already-existing
	// table. Do the upgrade explicitly before caching the column as present.
	// Caching it unconditionally made the later SELECT include a non-existent
	// characters_content column, whose error was previously swallowed by the
	// foundation response builder.
	if !s.Schema.ColumnExists("novel_foundations", "characters_content") {
		if err := s.DB.Exec("ALTER TABLE novel_foundations ADD COLUMN characters_content LONGTEXT NULL AFTER satisfaction_status").Error; err != nil {
			log.Printf("foundation characters_content schema initialization failed: %v", err)
			return
		}
		s.Schema.MarkColumnExists("novel_foundations", "characters_content")
	}

	if err := s.DB.Exec(`
		CREATE TABLE IF NOT EXISTS novel_character_archives (
			id BIGINT NOT NULL AUTO_INCREMENT,
			novel_id BIGINT NOT NULL,
			character_name VARCHAR(100) NOT NULL,
			name VARCHAR(255) NULL,
			summary TEXT NULL,
			description LONGTEXT NULL,
			profile_json LONGTEXT NOT NULL,
			current_state LONGTEXT NULL,
			introduced_volume_number INT NOT NULL DEFAULT 1,
			retired_volume_number INT NULL,
			is_active TINYINT(1) NOT NULL DEFAULT 1,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
			PRIMARY KEY (id),
			UNIQUE KEY uk_novel_character_archives_name (novel_id, character_name),
			KEY idx_novel_character_archives_active (novel_id, is_active, introduced_volume_number)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`).Error; err != nil {
		log.Printf("character archive schema initialization failed: %v", err)
		return
	}
	s.Schema.MarkTableExists("novel_character_archives")
	// The table may predate the compact columns. Let the next upgrade pass
	// inspect the actual schema instead of caching columns that do not exist.
}

// EnsureCharacterProfileStorageSchema keeps deployments that restart before a
// manual migration usable. The SQL migrations remain the canonical deployment
// artifacts; this only adds the compact columns when they are absent.
func (s *Services) EnsureCharacterProfileStorageSchema() {
	if s == nil || s.DB == nil || s.Schema == nil {
		return
	}
	type columnDefinition struct{ name, definition string }
	ensureColumns := func(table string, columns []columnDefinition) {
		if !s.Schema.TableExists(table) {
			return
		}
		for _, column := range columns {
			if s.Schema.ColumnExists(table, column.name) {
				continue
			}
			if err := s.DB.Exec("ALTER TABLE `" + table + "` ADD COLUMN `" + column.name + "` " + column.definition).Error; err != nil {
				log.Printf("character profile schema upgrade skipped for %s.%s: %v", table, column.name, err)
				continue
			}
			s.Schema.MarkColumnExists(table, column.name)
		}
	}

	ensureColumns("volume_character_profiles", []columnDefinition{
		{"name", "VARCHAR(255) NULL AFTER `character_name`"},
		{"summary", "TEXT NULL AFTER `name`"},
		{"description", "LONGTEXT NULL AFTER `summary`"},
	})
	if s.Schema.TableExists("volume_character_profiles") {
		_ = s.DB.Exec(`UPDATE volume_character_profiles SET name = COALESCE(NULLIF(name, ''), character_name), description = COALESCE(NULLIF(description, ''), raw_profile) WHERE name IS NULL OR name = '' OR description IS NULL OR description = ''`).Error
	}

	ensureColumns("novel_character_archives", []columnDefinition{
		{"name", "VARCHAR(255) NULL AFTER `novel_id`"},
		{"summary", "TEXT NULL AFTER `name`"},
		{"description", "LONGTEXT NULL AFTER `summary`"},
	})
	if s.Schema.TableExists("novel_character_archives") {
		_ = s.DB.Exec(`UPDATE novel_character_archives SET name = COALESCE(NULLIF(name, ''), character_name), summary = COALESCE(NULLIF(summary, ''), current_state), description = COALESCE(NULLIF(description, ''), profile_json) WHERE name IS NULL OR name = '' OR summary IS NULL OR summary = '' OR description IS NULL OR description = ''`).Error
	}
}

// EnsureNarrativeLedgerSchema creates the chapter narrative states table for rolling ledgers.
func (s *Services) EnsureNarrativeLedgerSchema() {
	if s == nil || s.DB == nil || s.Schema == nil {
		return
	}
	if err := s.DB.Exec(`
		CREATE TABLE IF NOT EXISTS chapter_narrative_states (
			id BIGINT NOT NULL AUTO_INCREMENT,
			novel_id BIGINT NOT NULL,
			volume_id BIGINT NOT NULL DEFAULT 0,
			chapter_number INT NOT NULL,
			state_json LONGTEXT NOT NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
			PRIMARY KEY (id),
			UNIQUE KEY uk_novel_chapter (novel_id, chapter_number),
			KEY idx_novel_volume (novel_id, volume_id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`).Error; err != nil {
		log.Printf("narrative ledger schema initialization failed: %v", err)
		return
	}
	s.Schema.MarkTableExists("chapter_narrative_states")
}

func (s *Services) ensurePromptTemplateMetadata() error {
	if !s.Schema.ColumnExists("prompt_templates", "prompt_key") {
		if err := s.DB.Exec(`ALTER TABLE prompt_templates ADD COLUMN prompt_key VARCHAR(128) NULL COMMENT '业务绑定键' AFTER description`).Error; err != nil {
			return err
		}
		s.Schema.MarkColumnExists("prompt_templates", "prompt_key")
	}
	if !s.Schema.ColumnExists("prompt_templates", "variables") {
		if err := s.DB.Exec(`ALTER TABLE prompt_templates ADD COLUMN variables TEXT NULL COMMENT '变量说明' AFTER prompt_key`).Error; err != nil {
			return err
		}
		s.Schema.MarkColumnExists("prompt_templates", "variables")
	}
	var indexCount int64
	_ = s.DB.Raw(`
		SELECT COUNT(*)
		FROM information_schema.statistics
		WHERE table_schema = DATABASE()
		  AND table_name = 'prompt_templates'
		  AND index_name = 'uk_prompt_templates_prompt_key'
	`).Scan(&indexCount).Error
	if indexCount == 0 {
		if err := s.DB.Exec(`CREATE UNIQUE INDEX uk_prompt_templates_prompt_key ON prompt_templates(prompt_key)`).Error; err != nil {
			return err
		}
	}
	return nil
}

func managedPromptSeeds() []managedPromptSeed {
	return []managedPromptSeed{
		{
			Key:         "foundation.story_highlights.v1",
			Name:        "【官方】看点预测",
			Category:    "foundation_highlights",
			Description: "根据已确认的全书大纲生成商业看点、情绪钩子与剧情驱动型角色功能卡，供角色档案、卷蓝图和章纲继续使用。",
			Variables:   "novel_title,novel_genre,novel_description,outline_content,user_requirement,current_highlights,regeneration_mode",
			SortOrder:   605,
			Content:     storyHighlightsPromptV1,
		},
		{
			Key:         "foundation.characters.v1",
			Name:        "【创作设定】第一卷角色档案",
			Category:    "创作设定·角色档案",
			Description: "第 2 步：基于世界观生成第一卷核心角色的十维档案。",
			Variables:   "novel_title,novel_description,user_requirement,world_content,existing_characters",
			SortOrder:   620,
			Content:     foundationCharactersPromptV1,
		},
		{
			Key:         "volume.chapter_outline.opening_three.v1",
			Name:        "【卷内细纲】黄金三章开篇提醒",
			Category:    "volume",
			Description: "当本批细纲覆盖卷内前三章时，要求先设计有钩子、有递进、有期待感的开篇，而非机械拆解卷蓝图事件。",
			Variables:   "",
			SortOrder:   145,
			Content:     volumeChapterOutlineOpeningThreePromptV1,
		},
		{
			Key:         "narrative.ledger.roll.v1",
			Name:        "【叙事账本】单章状态增量审计与滚动更新",
			Category:    "narrative_ledger",
			Description: "单章正文完成后，比对上一章账本进行事实增量审计，产出最新纯 JSON 账本快照。",
			Variables:   "previous_ledger_json,chapter_number,chapter_title,chapter_content",
			SortOrder:   160,
			Content:     narrativeLedgerRollPromptV1,
		},
		{
			Key:         "volume.chapter_outline.batch_principles.v1",
			Name:        "【卷内细纲】批次规划原则（草蛇灰线与接力棒机制）",
			Category:    "volume",
			Description: "5~10章批次细纲规划原则，要求首章承接落脚点、中途随手埋线索、末章交棒。",
			Variables:   "batch_start_global",
			SortOrder:   150,
			Content:     volumeBatchPrinciplesPromptV1,
		},
		{
			Key:         "novel.outline.advanced",
			Name:        "高级全书大纲生成提示词",
			Category:    "system_chain",
			Description: "根据用户构思生成可拆卷的全书大纲与世界观蓝图。",
			Variables:   "title, target_chapters, target_words, basic_idea",
			SortOrder:   110,
			Content:     advancedOutlinePrompt,
		},
		{
			Key:         "import.novel_outline.infer.v1",
			Name:        "【官方】导入小说大纲推断",
			Category:    "import",
			Description: "根据已导入正文抽样推断整本书大纲、主线、人物关系与后续续写方向。",
			Variables:   "novel_title,novel_description,chapter_count,imported_word_count,chapter_samples",
			SortOrder:   100,
			Content: `你是资深长篇小说拆书编辑。请根据用户导入的原小说章节抽样，反推出可用于后续续写的“全书大纲”。

【作品名】
{{novel_title}}

【用户填写的小说简介/续写方向】
{{novel_description}}

【导入规模】
已导入章节数：{{chapter_count}}
已导入字数：{{imported_word_count}}

【章节抽样】
{{chapter_samples}}

任务要求：
1. 只基于已导入内容和用户简介做合理推断，不要改写成另一部作品。
2. 必须提炼：作品定位、主线目标、核心冲突、主要角色与关系、世界观/规则、已发生剧情脉络、未解决悬念、后续可续写方向。
3. 如果导入内容只覆盖前中段，要明确哪些是“已发生”，哪些是“合理推测/续写建议”。
4. 输出给后续卷规划和细纲直接使用，要求具体、结构清晰、避免空泛套话。

请直接输出完整中文大纲，不要输出 JSON，不要解释你的分析过程。`,
		},
		{
			Key:         "import.volume.plan.v1",
			Name:        "【官方】导入小说卷规划推断",
			Category:    "import",
			Description: "根据导入小说大纲和章节抽样推断卷结构，供导入初始化使用。",
			Variables:   "novel_title,novel_description,outline_content,volume_count,target_total_chapters,total_word_target",
			SortOrder:   110,
			Content: `你是资深网文分卷架构师。请基于导入小说的大纲与已有正文，推断最适合后续写作的卷规划。

小说标题：{{novel_title}}
小说简介：{{novel_description}}
目标卷数：{{volume_count}}
目标总章节：{{target_total_chapters}}
目标总字数：{{total_word_target}}

【全书大纲】
{{outline_content}}

分卷要求：
1. 卷规划必须贴合已导入正文，不要凭空重开故事。
2. 每卷要包含已有剧情阶段、核心矛盾、关键事件、人物变化、伏笔线索和后续钩子。
3. 如果已有章节不足以覆盖所有卷，后续卷可以基于原内容合理推测，但必须保持原主线与人物关系连续。
4. contentOutline 必须详细，能直接作为后续章纲和正文生成的依据。

请只输出 JSON 数组，数组长度必须正好是 {{volume_count}}。每个对象字段：
{
  "title": "第1卷：卷名",
  "theme": "本卷主题",
  "description": "本卷简介",
  "contentOutline": "本卷详细剧情规划，400-900字",
  "keyEvents": ["关键事件1", "关键事件2"],
  "characterDevelopment": "人物成长与关系变化",
  "plotThreads": ["主线", "辅线", "伏笔线"]
}

不要输出 markdown，不要解释。`,
		},
		{
			Key:         "volume.current_blueprint.v2",
			Name:        "【创作设定】第一卷蓝图",
			Category:    "创作设定·第一卷蓝图",
			Description: "第 4 步：汇总前三项设定，生成可直接用于章纲和正文的第一卷蓝图。",
			Variables:   "novel_title,novel_description,chapter_count,foundation_context,user_requirement",
			SortOrder:   640,
			Content:     currentVolumeBlueprintPromptV2,
		},
		{
			Key:         "volume.next_blueprint.v1",
			Name:        "【卷蓝图】续写下一卷",
			Category:    "创作设定·第一卷蓝图",
			Description: "结束当前卷后，基于完整实际上下文生成唯一的下一卷蓝图。",
			Variables:   "",
			SortOrder:   146,
			Content:     nextVolumeBlueprintPromptV1,
		},
		{
			Key:         "book_dissection.full_context_option",
			Name:        "【官方】拆书工具整书上下文维度拆解",
			Category:    "book_dissection",
			Description: "拆书工具按选中章节完整上下文，对单个拆解维度生成一份结构文档。",
			Variables:   "source_title,option_key,option_label,option_description,chapter_range,novel_context,max_context_tokens,included_chapter_count,context_token_estimate",
			SortOrder:   210,
			Content: `你是资深长篇网文拆书编辑。你的任务不是逐章分别写小结，而是在完整章节上下文里，围绕用户选择的一个拆解维度，做整段/整本的系统结构拆解。

【作品】
{{source_title}}

【拆解维度】
{{option_label}}：{{option_description}}

【章节范围】
{{chapter_range}}

【上下文规模】
已放入章节数：{{included_chapter_count}}
估算上下文：{{context_token_estimate}} token
最大预算：{{max_context_tokens}} token

【完整章节上下文】
{{novel_context}}

【硬规则】
1. 必须把上下文里的章节当作一个连续整体分析，不要按“每章一份任务”拆散。
2. 只分析当前维度：{{option_label}}。可以引用主线、角色、伏笔等内容，但必须服务当前维度。
3. 不要复刻原文，不要输出大段原文句子，只提炼结构、意图、节奏和可迁移方法。
4. 结论要具体到章节范围、事件链、人物动机、伏笔位置和爽点节奏，禁止空泛套话。
5. 如果上下文因为超过预算只放入部分章节，要明确说明判断仅覆盖已放入章节。

【输出格式】
【总览结论】
用 5-10 条写清这一批章节在当前维度上的核心发现。

【跨章结构链路】
按连续章节链路拆：起点 → 压力/目标 → 阻碍升级 → 信息差 → 爽点释放 → 后果/新钩子。

【关键章节节点】
列出最关键的章节节点，说明每个节点承担的结构功能，不要逐章流水账。

【作者意图】
拆作者为什么这样安排事件，每个关键事件同时服务了哪些目的。

【冲突/人物/信息差】
说明人物欲望、势力利益、误判、隐瞒、规则压力如何共同推动剧情。

【伏笔与回收】
标出新埋、提醒、误导、回收，并说明前后文关系和回收窗口。

【爽点节奏】
说明压抑多久、如何蓄力、在哪里释放、释放后产生什么更大麻烦。

【可迁移公式】
抽象成可复用结构公式，去掉原作专名，只保留“目标 + 阻碍 + 信息差 + 人设选择 + 爽点 + 后果 + 钩子”。

【如果流优化】
说明普通 AI 可能怎么写、为什么平庸、怎样改得更有商业网文看点。

【AI味风险】
检查反派降智、冲突太直、人物动机浅、对话说明书、爽点释放太快、钩子空泛、水章等风险。`,
		},
	}
}
