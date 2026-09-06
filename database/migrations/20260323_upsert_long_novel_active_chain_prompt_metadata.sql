-- Repair long-form novel active-chain prompt metadata after 20260323 reseed
-- Purpose:
-- 1. Keep only the active long-form workflow prompt keys aligned with current code paths.
-- 2. Fix category drift, especially novel.outline.advanced => outline.
-- 3. Do not overwrite existing content; only repair metadata.
-- Notes:
-- - If a row is missing, this script inserts an official placeholder row with empty content.
-- - Empty-content rows are safe for the current system:
--   a) prompt-key based system prompts will self-heal from code defaults at runtime;
--   b) outline template selection by templateId will fall back to the default outline prompt if content is empty.

SET NAMES utf8mb4;

SET @db_name = DATABASE();

SET @sql = IF(
  EXISTS (
    SELECT 1 FROM information_schema.COLUMNS
    WHERE TABLE_SCHEMA = @db_name AND TABLE_NAME = 'prompt_templates' AND COLUMN_NAME = 'prompt_key'
  ),
  'SELECT 1',
  'ALTER TABLE prompt_templates ADD COLUMN prompt_key VARCHAR(128) NULL AFTER description'
);
PREPARE stmt FROM @sql;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

SET @sql = IF(
  EXISTS (
    SELECT 1 FROM information_schema.COLUMNS
    WHERE TABLE_SCHEMA = @db_name AND TABLE_NAME = 'prompt_templates' AND COLUMN_NAME = 'variables'
  ),
  'SELECT 1',
  'ALTER TABLE prompt_templates ADD COLUMN variables TEXT NULL AFTER prompt_key'
);
PREPARE stmt FROM @sql;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

SET @sql = IF(
  EXISTS (
    SELECT 1 FROM information_schema.STATISTICS
    WHERE TABLE_SCHEMA = @db_name AND TABLE_NAME = 'prompt_templates' AND INDEX_NAME = 'uk_prompt_templates_prompt_key'
  ),
  'SELECT 1',
  'CREATE UNIQUE INDEX uk_prompt_templates_prompt_key ON prompt_templates(prompt_key)'
);
PREPARE stmt FROM @sql;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

INSERT INTO `prompt_templates` (
  `name`,
  `content`,
  `type`,
  `user_id`,
  `category`,
  `description`,
  `prompt_key`,
  `variables`,
  `is_active`,
  `is_default`,
  `sort_order`,
  `usage_count`,
  `created_time`,
  `updated_time`
)
VALUES
(
  '高级全书大纲生成提示词',
  '',
  'official',
  NULL,
  'outline',
  '根据用户构思生成可拆卷的全书大纲与世界观蓝图',
  'novel.outline.advanced',
  'title, target_chapters, target_words, basic_idea, genre_guidance',
  1,
  1,
  110,
  0,
  CURRENT_TIMESTAMP,
  CURRENT_TIMESTAMP
),
(
  '当前分卷规划提示词',
  '',
  'official',
  NULL,
  'system_chain',
  '当前生效的系统分卷规划提示词（沿用 legacy 键名兼容历史逻辑）',
  'volume.plan.legacy',
  NULL,
  1,
  0,
  120,
  0,
  CURRENT_TIMESTAMP,
  CURRENT_TIMESTAMP
),
(
  '核心设定提炼提示词',
  '',
  'official',
  NULL,
  'system_chain',
  '从完整大纲中提炼核心世界观、力量体系、阵营结构和写作锚点，避免剧情化与上帝视角',
  'core.settings.extraction',
  'title_block, source_content',
  1,
  0,
  123,
  0,
  CURRENT_TIMESTAMP,
  CURRENT_TIMESTAMP
),
(
  '本卷人设生成提示词',
  '',
  'official',
  NULL,
  'system_chain',
  '根据全书大纲与本卷蓝图生成本卷人设卡',
  'volume.character.profile',
  'plot_structure, volume_title, chapter_start, chapter_end, volume_outline',
  1,
  0,
  320,
  0,
  CURRENT_TIMESTAMP,
  CURRENT_TIMESTAMP
),
(
  '卷细纲滚动生成提示词',
  '',
  'official',
  NULL,
  'system_chain',
  '卷规划细纲滚动生成文本模式，按当前已写进度和前置章纲生成下一批连续细纲',
  'volume.chapter_outline.next_batch.text',
  'novel_title, volume_number, volume_title, total_label, outline_count, last_outline_label, written_count, last_written_label, batch_start_in_volume, batch_end_in_volume, batch_start_global, batch_end_global, batch_count, plot_structure, volume_outline, profiles_block, previous_outlines_block, recent_chapters_block',
  1,
  0,
  330,
  0,
  CURRENT_TIMESTAMP,
  CURRENT_TIMESTAMP
),
(
  '卷细纲分批生成补充上下文提示词',
  '',
  'official',
  NULL,
  'volume',
  '卷规划细纲分批生成时追加上一批章纲和已写正文约束，确保连续性和数组长度准确',
  'volume.chapter_outline.batch.context',
  'base_prompt, total_count, start_chapter, end_chapter, batch_size, previous_outline_block, written_chapter_block',
  1,
  0,
  331,
  0,
  CURRENT_TIMESTAMP,
  CURRENT_TIMESTAMP
),
(
  '卷细纲创意池生成提示词',
  '',
  'official',
  NULL,
  'volume',
  '卷内章纲生成第1步：围绕卷末目标生成编剧备忘录式创意池，重点产出博弈点、脑洞推荐和高光时刻',
  'volume.chapter_outline.creative_pool.step1',
  'world_view, level_and_family_block, plot_structure, volume_outline, volume_goal, progress_block, foreshadow_reference_block',
  1,
  0,
  332,
  0,
  CURRENT_TIMESTAMP,
  CURRENT_TIMESTAMP
),
(
  '卷细纲文风守护提示词',
  '',
  'official',
  NULL,
  'volume',
  '卷内章纲生成第1步：分析文风DNA、禁止事项和本卷风险预警，为后续细纲生成建立风格护栏',
  'volume.chapter_outline.style_guard.step1',
  'novel_title, genre, basic_idea, world_view, level_and_family_block, main_characters, plot_structure, volume_number, volume_title, volume_theme, volume_outline, progress_block, foreshadow_block',
  1,
  0,
  333,
  0,
  CURRENT_TIMESTAMP,
  CURRENT_TIMESTAMP
),
(
  '卷细纲生成提示词-创意池版',
  '',
  'official',
  NULL,
  'volume',
  '卷内章纲生成第2步：基于创意池输出分章 JSON 细纲，并约束节奏图、信息差与伏笔回收',
  'volume.chapter_outline.batch.creative_pool',
  'plot_structure, world_setting, volume_outline, creative_ideas_pool, count, chapter_range, volume_title, volume_number, next_volume_block, unresolved_block',
  1,
  0,
  334,
  0,
  CURRENT_TIMESTAMP,
  CURRENT_TIMESTAMP
),
(
  '卷细纲生成提示词-标准版',
  '',
  'official',
  NULL,
  'volume',
  '卷内章纲生成第2步：不依赖创意池时直接输出章节 JSON 细纲，强调情绪波形、反降智和伏笔字段规范',
  'volume.chapter_outline.batch.json',
  'count, novel_title, plot_structure, volume_number, volume_title, volume_theme, chapter_range, volume_outline, next_volume_block, unresolved_block',
  1,
  0,
  335,
  0,
  CURRENT_TIMESTAMP,
  CURRENT_TIMESTAMP
),
(
  '正文反推单章细纲提示词',
  '',
  'official',
  NULL,
  'volume',
  '根据已写正文反向校准单章细纲，要求仅输出长度为1的 JSON 数组',
  'volume.chapter_outline.chapter_from_content',
  'base_prompt, chapter_number, chapter_title, chapter_content',
  1,
  0,
  336,
  0,
  CURRENT_TIMESTAMP,
  CURRENT_TIMESTAMP
),
(
  '系统链路剧情推理提示词',
  '',
  'official',
  NULL,
  'system_chain',
  '正文生成前综合核心设定、卷蓝图、近期摘要与图谱状态推理本章剧情方向，严格输出 JSON',
  'agentic.plot_reasoning.default',
  'chapter_number, core_settings_block, volume_blueprint_block, recent_summaries_block, previous_chapter_block, graph_context_block, user_adjustment_block',
  1,
  0,
  355,
  0,
  CURRENT_TIMESTAMP,
  CURRENT_TIMESTAMP
),
(
  '正文生成主系统提示词默认模板',
  '',
  'official',
  NULL,
  'system_chain',
  '正文生成主系统提示词默认模板（未指定模板ID时使用）',
  'agentic.chapter_writing.default',
  NULL,
  1,
  0,
  360,
  0,
  CURRENT_TIMESTAMP,
  CURRENT_TIMESTAMP
),
(
  '章节概要提取提示词',
  '',
  'official',
  NULL,
  'system_chain',
  '根据章节正文生成高信息密度的剧情摘要，并附带 Summary Signals 结构化状态信号',
  'chapter.summary.basic',
  'chapter_title, chapter_content',
  1,
  0,
  220,
  0,
  CURRENT_TIMESTAMP,
  CURRENT_TIMESTAMP
)
ON DUPLICATE KEY UPDATE
  `name` = VALUES(`name`),
  `type` = VALUES(`type`),
  `user_id` = VALUES(`user_id`),
  `category` = VALUES(`category`),
  `description` = VALUES(`description`),
  `variables` = VALUES(`variables`),
  `is_active` = VALUES(`is_active`),
  `is_default` = VALUES(`is_default`),
  `sort_order` = VALUES(`sort_order`),
  `updated_time` = CURRENT_TIMESTAMP;
