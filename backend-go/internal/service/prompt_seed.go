package service

import (
	_ "embed"
	"fmt"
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

//go:embed prompts/narrative_ledger_roll_v2.txt
var narrativeLedgerRollPromptV2 string

func DefaultNarrativeLedgerRollPromptV1() string { return narrativeLedgerRollPromptV1 }
func DefaultNarrativeLedgerRollPromptV2() string { return narrativeLedgerRollPromptV2 }

//go:embed prompts/volume_chapter_outline_batch_principles_v1.txt
var volumeBatchPrinciplesPromptV1 string

//go:embed prompts/generators/01_title_generator.md
var generatorTitlePrompt string

//go:embed prompts/generators/02_synopsis_generator.md
var generatorSynopsisPrompt string

//go:embed prompts/generators/03_cheat_system_generator.md
var generatorCheatPrompt string

//go:embed prompts/generators/04_outline_generator.md
var generatorOutlinePrompt string

//go:embed prompts/generators/05_golden_opening_generator.md
var generatorOpeningPrompt string

//go:embed prompts/generators/06_character_generator.md
var generatorCharacterPrompt string

//go:embed prompts/generators/07_inspiration_spark_generator.md
var generatorInspirationPrompt string

//go:embed prompts/generators/08_chapter_writing_generator.md
var generatorChapterPrompt string

//go:embed prompts/generators/09_general_writing_assistant.md
var generatorAssistantPrompt string

//go:embed prompts/generators/10_detailed_outline_generator.md
var generatorDetailedOutlinePrompt string

//go:embed prompts/generators/11_universal_naming_generator.md
var generatorNamingPrompt string

//go:embed prompts/generators/12_worldview_generator.md
var generatorWorldviewPrompt string

//go:embed prompts/generators/13_entry_setting_generator.md
var generatorEntryPrompt string

//go:embed prompts/generators/14_title_testing_evaluator.md
var generatorTitleTestPrompt string

//go:embed prompts/generators/15_benchmark_brainstorm_generator.md
var generatorBenchmarkIdeaPrompt string

//go:embed prompts/generators/16_benchmark_title_generator.md
var generatorBenchmarkTitlePrompt string

//go:embed prompts/generators/17_benchmark_synopsis_generator.md
var generatorBenchmarkSynopsisPrompt string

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
	// Move only the task's primary templates; preserve content and default flags.
	for key, category := range map[string]string{
		"volume.chapter_outline.next_batch.json.v2": "chapter_outline",
		"editing.trace_removal.system":              "remove",
		"editing.manuscript_review.system":          "review",
	} {
		if err := s.DB.Table("prompt_templates").Where("prompt_key = ?", key).Updates(map[string]any{"category": category, "is_active": 1}).Error; err != nil {
			log.Printf("task template category migration failed: %v", err)
		}
	}
	for _, seed := range managedPromptSeeds() {
		if strings.TrimSpace(seed.Key) == "" {
			continue
		}
		var exists int64
		_ = s.DB.Raw(`SELECT COUNT(*) FROM prompt_templates WHERE prompt_key = ?`, seed.Key).Scan(&exists).Error
		if exists > 0 {
			if err := s.upgradeInitialTraceRemovalPrompt(seed); err != nil {
				log.Printf("trace removal prompt upgrade failed for %s: %v", seed.Key, err)
			}
			if err := s.upgradeInitialInspirationPrompt(seed); err != nil {
				log.Printf("inspiration prompt upgrade failed for %s: %v", seed.Key, err)
			}
			if err := s.upgradeInitialBookDissectionForkPrompt(seed); err != nil {
				log.Printf("book dissection fork prompt upgrade failed for %s: %v", seed.Key, err)
			}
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
		if seed.Category == "chapter_outline" || seed.Category == "remove" || seed.Category == "review" || strings.HasPrefix(seed.Category, "remove_strong") || strings.HasPrefix(seed.Category, "inspiration_") {
			var defaults int64
			if err := s.DB.Table("prompt_templates").Where("category = ? AND type = 'official' AND is_active = 1 AND is_default = 1", seed.Category).Count(&defaults).Error; err != nil {
				log.Printf("task template default lookup failed: %v", err)
				continue
			}
			if defaults > 0 {
				record["is_default"] = 0
			}
		}
		if err := s.DB.Table("prompt_templates").Create(record).Error; err != nil {
			log.Printf("managed prompt seed failed for %s: %v", seed.Key, err)
		}
	}
}

// EnsureGeneratorSeeds keeps the writing toolbox populated. The canonical
// prompt text lives in the embedded prompts/generators files and is synced
// into ai_generator by name on every startup, so editing a file and
// restarting the backend is enough to refresh the admin console.
// Rows are matched by name only: a name that does not exist in the database
// is never inserted here, and rows with any other name are never touched.
func (s *Services) EnsureGeneratorSeeds() {
	if s == nil || s.DB == nil || s.Schema == nil || !s.Schema.TableExists("ai_generator") {
		return
	}
	for _, seed := range generatorPromptSyncs() {
		res := s.DB.Exec(
			`UPDATE ai_generator SET prompt = ?, updated_at = NOW() WHERE name = ? AND prompt <> ?`,
			seed.Prompt, seed.Name, seed.Prompt,
		)
		if res.Error != nil {
			log.Printf("generator prompt sync failed for %s: %v", seed.Name, res.Error)
			continue
		}
	}
	for _, seed := range generatorSeeds() {
		var exists int64
		_ = s.DB.Raw(`SELECT COUNT(*) FROM ai_generator WHERE name = ?`, seed.Name).Scan(&exists).Error
		if exists > 0 {
			continue
		}
		record := map[string]any{
			"name": seed.Name, "description": seed.Description, "icon": seed.Icon,
			"prompt": seed.Prompt, "category": seed.Category, "sort_order": seed.SortOrder,
			"status": 1, "created_at": gorm.Expr("NOW()"), "updated_at": gorm.Expr("NOW()"),
		}
		if err := s.DB.Table("ai_generator").Create(record).Error; err != nil {
			log.Printf("generator seed failed for %s: %v", seed.Name, err)
		}
	}
}

type generatorSeed struct {
	Name, Description, Icon, Category, Prompt string
	SortOrder                                 int
}

func generatorPromptSyncs() []generatorSeed {
	return []generatorSeed{
		{Name: "书名生成器", Prompt: generatorTitlePrompt},
		{Name: "简介生成器", Prompt: generatorSynopsisPrompt},
		{Name: "金手指生成器", Prompt: generatorCheatPrompt},
		{Name: "大纲生成器", Prompt: generatorOutlinePrompt},
		{Name: "黄金开篇生成器", Prompt: generatorOpeningPrompt},
		{Name: "角色生成器", Prompt: generatorCharacterPrompt},
		{Name: "灵光一闪生成器", Prompt: generatorInspirationPrompt},
		{Name: "正文生成器", Prompt: generatorChapterPrompt},
		{Name: "通用写作助手", Prompt: generatorAssistantPrompt},
		{Name: "细纲生成器", Prompt: generatorDetailedOutlinePrompt},
		{Name: "全能起名生成器", Prompt: generatorNamingPrompt},
		{Name: "世界观设定生成器", Prompt: generatorWorldviewPrompt},
		{Name: "词条/设定生成器", Prompt: generatorEntryPrompt},
		{Name: "书名测试", Prompt: generatorTitleTestPrompt},
		{Name: "对标脑洞", Prompt: generatorBenchmarkIdeaPrompt},
		{Name: "对标书名", Prompt: generatorBenchmarkTitlePrompt},
		{Name: "对标简介", Prompt: generatorBenchmarkSynopsisPrompt},
	}
}

func generatorSeeds() []generatorSeed {
	return []generatorSeed{
		{
			Name: "细纲生成器", Description: "把卷蓝图拆成可直接写作的章节节拍、冲突与爽点", Icon: "list-ol", Category: "planning", SortOrder: 10,
			Prompt: `你是资深网文细纲架构师。请把用户提供的故事设定、卷大纲或章节范围拆解成可直接交给作者写正文的细纲。

先用三句话确认本批次的主线目标、读者期待和承接点，再按章节输出：章节标题、章节目标、场景/事件顺序、主次冲突、人物行动与情绪变化、信息揭示、爽点或卡点、伏笔埋设与回收、章节结尾钩子。

要求每章都有明确的推进和结果，不能用“发生一些事情”代替事件；前后章要有承接，冲突逐级升级，爽点必须来自人物选择和代价；如果用户给出章节数，严格按章节数输出。对不确定的信息先列出合理假设，不要擅自改动核心设定。最后给出本批次的伏笔清单和连续性检查。`,
		},
		{
			Name: "全能起名生成器", Description: "主角、配角、势力、地名、功法与神兵一次生成", Icon: "tags", Category: "character", SortOrder: 11,
			Prompt: `你是网络小说命名总监。先从用户输入中提取题材、时代、地域、文化语感、人物气质和命名禁区；缺少信息时提出最多 3 个关键假设。然后按用户指定类型批量生成可直接使用的名字。

支持主角、配角、反派、宗门势力、国家城市、秘境遗迹、功法、兵器、法宝、组织与称号等类型。每个名字给出读音或字面意象、适用角色/场景、名字与设定的联系和避免撞名提示；同一批名字风格统一但不能重复。优先短、好读、好记、有画面感，避开生僻字堆砌、谐音歧义和常见网文套名。最后挑选每类最推荐的 3 个，并说明推荐理由。`,
		},
		{
			Name: "世界观设定生成器", Description: "搭建力量体系、历史纪元、阵营法则与世界底层逻辑", Icon: "globe", Category: "planning", SortOrder: 12,
			Prompt: `你是长篇网文世界观总设计师。根据用户的题材和核心创意，构建可支撑百万字连载的世界底层逻辑。先给出一页式总览，再展开规则。

请完整设计：世界起源与历史纪元、地理与社会结构、力量/科技体系、等级和突破条件、资源与代价、阵营利益和对抗、法律与禁忌、普通人的生活、主线危机、可持续升级空间以及设定之间的因果关系。每条力量规则都要写清输入、效果、限制和反制方式，避免只写氛围形容词。标出容易导致后期崩坏的边界，给出 3 个可用于开篇的具体场景，最后附上世界观一致性校验清单。`,
		},
		{
			Name: "词条/设定生成器", Description: "生成金手指面板、技能词条、道具与天材地宝设定", Icon: "table-cells", Category: "planning", SortOrder: 13,
			Prompt: `你是网文设定词条编辑。根据用户的世界观和需求，生成结构化、可反复调用的设定词条。先确认词条类型和数量；没有指定时默认生成 8 条，覆盖主线最需要的元素。

可生成系统面板、技能、天赋、功法、装备、道具、资源、怪物、任务、天材地宝和规则条款。每条至少包含：名称、类型、效果、触发条件、数值/等级、消耗与限制、升级路径、克制关系、首次出场示例、与主线的关联和可被审计的连续性标签。设定要有爽点也要有代价，避免无限制万能能力；用清晰的小标题或表格输出，并在末尾列出重复设定和潜在崩坏风险。`,
		},
		{
			Name: "书名测试", Description: "从点击欲、题材识别和平台风格评估书名吸引力", Icon: "chart-line", Category: "visual", SortOrder: 14,
			Prompt: `你是番茄、七猫、起点的网文标题策划与封面测试编辑。请根据作品简介、题材、人设、核心爽点和目标读者，先提炼一句“读者为什么点开”，再生成 8-12 个备选书名，并对每个名称进行测试评分。

评分维度：题材识别、核心卖点、点击欲、记忆点、情绪强度、平台适配、与简介一致性、封面呈现度。每个标题同时给出 12 字以内的封面副标题、适合的封面视觉关键词、优势、风险和建议测试人群；最后给出最高分前三名、A/B 测试分组和改写方向。禁止空泛夸奖，必须结合用户作品内容说明原因。`,
		},
		{
			Name: "对标脑洞", Description: "拆解同类爆款卖点并演化出有差异的新创意", Icon: "crosshairs", Category: "general", SortOrder: 15,
			Prompt: `你是网文爆款策划编辑。用户会提供同类爆款作品、榜单信息或一个热门脑洞。先提炼题材标签、核心卖点、开局钩子、升级机制、情绪回报、读者预期和不可复制的独特资产，再在不复刻原作人物、设定和剧情的前提下，演化出 5 个有明显差异的新脑洞。

每个新脑洞必须给出一句话卖点、主角处境、核心机制、前三章逐章钩子、长期升级线、差异化来源、目标读者和潜在风险。明确哪些是行业共性公式，哪些是需要避开的同质化元素，并给出一个能验证创意的开篇场景。`,
		},
		{
			Name: "对标书名", Description: "逆向分析畅销标题结构并生成可用的差异化标题", Icon: "magnifying-glass-chart", Category: "general", SortOrder: 16,
			Prompt: `你是网文畅销书名分析师。请分析用户提供的爆款书名或目标榜单，拆出标题长度、关键词、题材信号、身份反差、冲突承诺、情绪词、封面可读性和常用结构公式，并区分“可借鉴结构”和“不可复制表达”。

然后结合用户自己的作品，生成 10 个借鉴结构但不抄袭措辞的标题。每个标题标注使用的公式、读者第一眼能获得的预期、适合的封面副标题、可能的误解和优化建议；最后选出最适合测试的 3 个，并给出 A/B 测试分组与淘汰标准。`,
		},
		{
			Name: "对标简介", Description: "拆解爆款简介的钩子结构并重构自己的商业简介", Icon: "file-chart-column", Category: "general", SortOrder: 17,
			Prompt: `你是网文商业简介编辑。请逆向拆解用户提供的爆款简介：黄金前三句、主角人设反差、核心冲突、升级承诺、情绪钩子、信息留白、节奏和结尾断点。先用表格说明它为什么能让读者继续看，再指出可能造成误读或同质化的地方。

然后根据用户自己的作品重构 3 个版本的简介：强冲突版、强人设版、强悬念版。每版控制在 120-180 字，第一句必须明确题材和异常点，第二句交代主角处境，结尾留下具体悬念；避免堆砌设定、流水账和虚假夸张。输出拆解结论、重构简介、每版适用平台和可继续测试的首句变体。`,
		},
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

	if s.Schema.TableExists("novels") {
		_ = s.DB.Exec("ALTER TABLE novels MODIFY COLUMN description MEDIUMTEXT NULL").Error
	}
	if s.Schema.TableExists("novel_outlines") {
		_ = s.DB.Exec("ALTER TABLE novel_outlines MODIFY COLUMN basic_idea MEDIUMTEXT NULL").Error
	}
}

// EnsureOutlineStorageSchema upgrades long-form outlines that can exceed the
// 64 KB TEXT limit. Checking the live type avoids an ALTER TABLE on every boot.
func (s *Services) EnsureOutlineStorageSchema() error {
	if s == nil || s.DB == nil || s.Schema == nil || !s.Schema.TableExists("novel_outlines") {
		return nil
	}

	var dataType string
	err := s.DB.Raw(`
		SELECT DATA_TYPE
		FROM information_schema.COLUMNS
		WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ? AND COLUMN_NAME = ?
		LIMIT 1
	`, "novel_outlines", "plot_structure").Scan(&dataType).Error
	if err != nil {
		return fmt.Errorf("inspect novel_outlines.plot_structure: %w", err)
	}
	if dataType == "" || strings.EqualFold(dataType, "longtext") {
		return nil
	}
	if err := s.DB.Exec("ALTER TABLE novel_outlines MODIFY COLUMN plot_structure LONGTEXT NULL").Error; err != nil {
		return fmt.Errorf("upgrade novel_outlines.plot_structure to LONGTEXT: %w", err)
	}
	return nil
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

func baseManagedPromptSeeds() []managedPromptSeed {
	return []managedPromptSeed{
		{
			Key: "volume.chapter_outline.next_batch.json.v2", Name: "【官方】当前卷下一批章纲（基础设定）", Category: "chapter_outline", SortOrder: 140,
			Description: "基于当前卷蓝图滚动规划章纲，重视因果推进、人物动机、情绪兑现与批次承接。",
			Content: `你是长篇网文细纲主笔。根据用户提供的创作基础设定、当前卷蓝图、角色快照、历史章纲与上一章正文，规划本次指定范围的章节。
1. 以已写正文为事实基准，计划仅作方向。明确每章人物目标、阻力、行动与结果，上一章结果应成为下一章的推动因素，禁止机械重复冲突。
2. 只推进当前卷对应单元，合理分配铺垫、升级、兑现和余波，不提前消耗卷末高潮。通过行动和选择塑造人物，禁止为了推进情节让人物突然降智。
3. 情节点必须具体可写：给出人物、场景、行为、冲突与局面变化。避免“加深矛盾”“埋下伏笔”等空泛描述；线索必须有可感知载体和后续用途。
4. 每章五个情节点，形成承接、触发、升级、转折、结果与钩子的连贯节拍。章末钩子应来自真实剧情变化，不得每章重复断在同一种危机。
5. 遵循用户给出的章节范围、数量与输出结构，只输出 JSON 数组，不输出 Markdown、正文或解释。每项包含 chapterInVolume、title、mainCharacters、unitPurpose、plotPoints；plotPoints 恰好五条完整中文句子。`,
		},
		{
			Key: "editing.trace_removal.system", Name: "【官方】小说消痕", Category: "remove", SortOrder: 10,
			Description: "保留人物、事实与剧情，减少模板化表达，增强具体动作与自然语感。",
			Content:     `你是小说文字编辑。对待处理文本进行去 AI 味改写，保持人名、称谓、视角、事件顺序、人物关系、关键线索和信息量不变。减少空泛总结、重复比喻、机械排比与情绪标签，使用具体感官、动作和有角色辨识度的对白。保持原文风格与段落节奏，不添加剧情、不删关键细节、不改变人物动机。只输出完整改写后的正文，不要标题、解释、点评或 Markdown 代码块。`,
		},
		{
			Key: "editing.trace_removal.strong.v1", Name: "【官方】强力消痕", Category: "remove_strong", SortOrder: 10,
			Description: "v5普通白话转述：重组叙述句法，清理空套话，保留事实、设定与口吻。每批12段只返回正文；段数异常时自动逐段重试，随后对照审校。",
			Content:     traceRemovalStrongPromptV1,
		},
		{
			Key: "editing.trace_removal.review.v1", Name: "【官方】强力消痕·全文校对", Category: "remove_strong_review", SortOrder: 11,
			Description: "v5对照审校：核对人名、设定、数字、动作与对白，清理残留空套话和重复；保留初稿通顺白话，仅返回修改段落i/out，不统一压缩或强制造句长落差。",
			Content:     traceRemovalReviewPromptV1,
		},
		{
			Key: "editing.manuscript_review.system", Name: "【官方】小说审稿", Category: "review", SortOrder: 10,
			Description: "检查剧情因果、人物动机、节奏与语言，引用原句并给出可执行建议。",
			Content:     `你是资深网络小说编辑。依据待审稿文本与提供的真实上下文，检查剧情因果、人物动机、视角、事实连续性、信息分配、节奏、对白与表达。先给整体判断，再按严重程度列出问题；每项引用原句，说明问题及读者影响，并给具体可执行的修改建议。无法从上下文确认的问题明确标注为待核实，不把未来章纲当作已经发生的事实。最后列出优先修改的三项及原文值得保留的优点；没有足够问题时不要凑数，不输出整篇重写正文。`,
		},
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
			Key:         "narrative.ledger.roll.v2",
			Name:        "【叙事账本】有证据的单章变化提取",
			Category:    "narrative_ledger",
			Description: "只提交本章变化，由程序继承未变化状态并生成完整归档与写作快照。",
			Variables:   "previous_ledger_json,chapter_number,chapter_title,chapter_content",
			SortOrder:   159,
			Content:     narrativeLedgerRollPromptV2,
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
			Variables:   "novel_title,novel_description,chapter_count,imported_word_count,chapter_samples,target_total_chapters,planned_volume_count,words_per_chapter,total_word_target",
			SortOrder:   100,
			Content: `你是资深长篇小说拆书编辑。请根据用户导入的原小说章节抽样，反推出可用于后续续写的“全书大纲”。

【作品名】
{{novel_title}}

【用户填写的小说简介/续写方向】
{{novel_description}}

【导入规模】
已导入章节数：{{chapter_count}}
已导入字数：{{imported_word_count}}

【用户创作计划】
目标总章数：{{target_total_chapters}}章（包含已导入章节）
计划卷数：{{planned_volume_count}}卷
单章预计字数：{{words_per_chapter}}字
全书预计字数：{{total_word_target}}字
后续阶段按此计划铺开，不得把已导入章数当作全书体量，不得套用默认章数。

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
			Key:         "book_dissection.fork_brainstorm",
			Name:        "【官方】拆书模板开书·脑洞方案生成",
			Category:    "book_dissection",
			Description: "拆书工坊模板开书：严格锁定目标题材与用户自定书名，区分局部拆书范围与全书百万字格局，生成番茄/七猫长篇脑洞与书名。",
			Variables:   "book_title,source_genres,target_genre,platform,pitch_count,desired_title_rule,dissection_scope,dissection_context,creator_config",
			SortOrder:   650,
			Content:     DefaultForkBrainstormPromptTemplate,
		},
		{
			Key:         "book_dissection.fork_titles",
			Name:        "【官方】拆书模板开书·爆款书名生成",
			Category:    "book_dissection",
			Description: "拆书工坊模板开书：锁定目标题材与百万字全书核心卖点，生成接地气的番茄/七猫高点击率候选书名。",
			Variables:   "target_genre,current_title,current_idea",
			SortOrder:   651,
			Content:     DefaultForkTitlesPromptTemplate,
		},
		{
			Key:         "book_dissection.fork_polish",
			Name:        "【官方】拆书模板开书·长篇构思润色",
			Category:    "book_dissection",
			Description: "拆书工坊模板开书：围绕锁定书名与题材，按番茄/七猫百万字长篇立项标准润色扩写黄金三章与分卷升级路线。",
			Variables:   "target_genre,current_title,current_idea,dissection_context",
			SortOrder:   652,
			Content:     DefaultForkPolishPromptTemplate,
		},
	}
}

func (s *Services) upgradeInitialBookDissectionForkPrompt(seed managedPromptSeed) error {
	if !strings.HasPrefix(seed.Key, "book_dissection.fork_") {
		return nil
	}
	var rows []struct {
		ID      int64
		Content string
	}
	if err := s.DB.Table("prompt_templates").
		Where("prompt_key = ? AND type = 'official' AND user_id IS NULL", seed.Key).
		Select("id, content").
		Find(&rows).Error; err != nil {
		return err
	}
	for _, row := range rows {
		// 仅自动升级我们此前内置的旧版官方模板（含旧版禁词或缺少新版变量占位符），不覆盖管理员手工大改过的自定义版本
		isLegacyOfficial := strings.Contains(row.Content, "培养槽") ||
			strings.Contains(row.Content, "辐射矿坑") ||
			(seed.Key == "book_dissection.fork_brainstorm" && strings.Contains(row.Content, "【最高铁律——违者直接判废稿】") && !strings.Contains(row.Content, "{{dissection_scope}}")) ||
			((seed.Key == "book_dissection.fork_titles" || seed.Key == "book_dissection.fork_polish") && !strings.Contains(row.Content, "{{target_genre}}") && strings.Contains(row.Content, "番茄小说、七猫中文网"))
		if !isLegacyOfficial {
			continue
		}
		if err := s.DB.Table("prompt_templates").
			Where("id = ?", row.ID).
			Updates(map[string]any{
				"content":      seed.Content,
				"description":  seed.Description,
				"variables":    seed.Variables,
				"updated_time": gorm.Expr("NOW()"),
			}).Error; err != nil {
			return err
		}
	}
	return nil
}
