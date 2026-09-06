SET NAMES utf8mb4;

INSERT INTO `prompt_templates` (
  `name`, `content`, `type`, `user_id`, `category`, `description`, `prompt_key`,
  `variables`, `is_active`, `is_default`, `sort_order`, `usage_count`, `created_time`, `updated_time`
)
VALUES (
  '章节写作整体大纲上下文',
  '【整体大纲（仅供参考，禁止开天眼）】
下面是全书的整体大纲，用于帮助你理解全局剧情节奏和后续大致走向。
写本章内容时：
- 只能使用当前进度之前已经出现或合理铺垫过的信息；
- 不能提前写后面章节才会出现的设定、角色发展、伏笔回收或重大反转；
- 不能凭大纲“开天眼”，一次性剧透或跳跃推进剧情。

{{outline_content}}',
  'official', NULL, 'system_chain', '章节写作链中的全书大纲上下文消息。',
  'agentic.chapter_writing.outline_context',
  'outline_content', 1, 0, 544, 0, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
)
ON DUPLICATE KEY UPDATE
  `name` = VALUES(`name`), `type` = VALUES(`type`), `user_id` = VALUES(`user_id`),
  `category` = VALUES(`category`), `description` = VALUES(`description`),
  `variables` = VALUES(`variables`), `is_active` = VALUES(`is_active`),
  `is_default` = VALUES(`is_default`), `sort_order` = VALUES(`sort_order`),
  `updated_time` = CURRENT_TIMESTAMP;

INSERT INTO `prompt_templates` (
  `name`, `content`, `type`, `user_id`, `category`, `description`, `prompt_key`,
  `variables`, `is_active`, `is_default`, `sort_order`, `usage_count`, `created_time`, `updated_time`
)
VALUES (
  '章节写作核心设定上下文',
  '【核心设定】
{{core_settings}}',
  'official', NULL, 'system_chain', '章节写作链中的核心设定上下文消息。',
  'agentic.chapter_writing.core_settings_context',
  'core_settings', 1, 0, 545, 0, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
)
ON DUPLICATE KEY UPDATE
  `name` = VALUES(`name`), `type` = VALUES(`type`), `user_id` = VALUES(`user_id`),
  `category` = VALUES(`category`), `description` = VALUES(`description`),
  `variables` = VALUES(`variables`), `is_active` = VALUES(`is_active`),
  `is_default` = VALUES(`is_default`), `sort_order` = VALUES(`sort_order`),
  `updated_time` = CURRENT_TIMESTAMP;

INSERT INTO `prompt_templates` (
  `name`, `content`, `type`, `user_id`, `category`, `description`, `prompt_key`,
  `variables`, `is_active`, `is_default`, `sort_order`, `usage_count`, `created_time`, `updated_time`
)
VALUES (
  '章节写作系统提示词包装',
  '【正文创作要求】{{system_prompt}}',
  'official', NULL, 'system_chain', '章节写作链中的系统提示词包装消息。',
  'agentic.chapter_writing.system_prompt_envelope',
  'system_prompt', 1, 0, 548, 0, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
)
ON DUPLICATE KEY UPDATE
  `name` = VALUES(`name`), `type` = VALUES(`type`), `user_id` = VALUES(`user_id`),
  `category` = VALUES(`category`), `description` = VALUES(`description`),
  `variables` = VALUES(`variables`), `is_active` = VALUES(`is_active`),
  `is_default` = VALUES(`is_default`), `sort_order` = VALUES(`sort_order`),
  `updated_time` = CURRENT_TIMESTAMP;

INSERT INTO `prompt_templates` (
  `name`, `content`, `type`, `user_id`, `category`, `description`, `prompt_key`,
  `variables`, `is_active`, `is_default`, `sort_order`, `usage_count`, `created_time`, `updated_time`
)
VALUES (
  '章节写作正文要求',
  '【正文创作要求】
- 直接输出小说正文，不要解释计划、提纲或创作思路。
- 严格承接现有上下文，保证人物状态、设定、时间线和因果关系一致。
- 用场景、动作、对白和必要心理活动推进，不要写成摘要或大纲复述。
{{chapter_outline_rule}}- 结尾保留自然钩子，但不要为了制造钩子硬拗逻辑。',
  'official', NULL, 'system_chain', '写作工作流中的正文创作要求消息，可在后台调整通用写作规则。',
  'agentic.chapter_writing.writing_requirements',
  'chapter_outline_rule', 1, 0, 546, 0, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
)
ON DUPLICATE KEY UPDATE
  `name` = VALUES(`name`), `type` = VALUES(`type`), `user_id` = VALUES(`user_id`),
  `category` = VALUES(`category`), `description` = VALUES(`description`),
  `variables` = VALUES(`variables`), `is_active` = VALUES(`is_active`),
  `is_default` = VALUES(`is_default`), `sort_order` = VALUES(`sort_order`),
  `updated_time` = CURRENT_TIMESTAMP;

INSERT INTO `prompt_templates` (
  `name`, `content`, `type`, `user_id`, `category`, `description`, `prompt_key`,
  `variables`, `is_active`, `is_default`, `sort_order`, `usage_count`, `created_time`, `updated_time`
)
VALUES (
  '章节写作卷蓝图',
  '【本卷故事蓝图】
中心围绕这一部分和后面给的【本章创作方向】。
卷名：{{volume_title}}
章节范围：{{chapter_range}}
{{blueprint_line}}{{progress_line}}',
  'official', NULL, 'system_chain', '章节写作链中的当前卷蓝图消息。',
  'agentic.chapter_writing.volume_blueprint',
  'volume_title, chapter_range, blueprint_line, progress_line', 1, 0, 547, 0, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
)
ON DUPLICATE KEY UPDATE
  `name` = VALUES(`name`), `type` = VALUES(`type`), `user_id` = VALUES(`user_id`),
  `category` = VALUES(`category`), `description` = VALUES(`description`),
  `variables` = VALUES(`variables`), `is_active` = VALUES(`is_active`),
  `is_default` = VALUES(`is_default`), `sort_order` = VALUES(`sort_order`),
  `updated_time` = CURRENT_TIMESTAMP;

INSERT INTO `prompt_templates` (
  `name`, `content`, `type`, `user_id`, `category`, `description`, `prompt_key`,
  `variables`, `is_active`, `is_default`, `sort_order`, `usage_count`, `created_time`, `updated_time`
)
VALUES (
  '章节写作当前章节细纲',
  '{{current_chapter_outline}}

【写作规则】
优先遵守这份当前章节细纲。可以补充场景、动作、对话和节奏，但不要替换掉细纲原定的主事件，也不要改动细纲已明确的顺序、目标、基调和伏笔安排。',
  'official', NULL, 'system_chain', '章节写作链中的当前章节细纲消息。',
  'agentic.chapter_writing.chapter_outline',
  'current_chapter_outline', 1, 0, 549, 0, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
)
ON DUPLICATE KEY UPDATE
  `name` = VALUES(`name`), `type` = VALUES(`type`), `user_id` = VALUES(`user_id`),
  `category` = VALUES(`category`), `description` = VALUES(`description`),
  `variables` = VALUES(`variables`), `is_active` = VALUES(`is_active`),
  `is_default` = VALUES(`is_default`), `sort_order` = VALUES(`sort_order`),
  `updated_time` = CURRENT_TIMESTAMP;

INSERT INTO `prompt_templates` (
  `name`, `content`, `type`, `user_id`, `category`, `description`, `prompt_key`,
  `variables`, `is_active`, `is_default`, `sort_order`, `usage_count`, `created_time`, `updated_time`
)
VALUES (
  '章节写作用户参考素材',
  '【作者提供的关联素材】
{{reference_items}}',
  'official', NULL, 'system_chain', '章节写作链中的用户参考素材消息。',
  'agentic.chapter_writing.user_references',
  'reference_items', 1, 0, 550, 0, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
)
ON DUPLICATE KEY UPDATE
  `name` = VALUES(`name`), `type` = VALUES(`type`), `user_id` = VALUES(`user_id`),
  `category` = VALUES(`category`), `description` = VALUES(`description`),
  `variables` = VALUES(`variables`), `is_active` = VALUES(`is_active`),
  `is_default` = VALUES(`is_default`), `sort_order` = VALUES(`sort_order`),
  `updated_time` = CURRENT_TIMESTAMP;

INSERT INTO `prompt_templates` (
  `name`, `content`, `type`, `user_id`, `category`, `description`, `prompt_key`,
  `variables`, `is_active`, `is_default`, `sort_order`, `usage_count`, `created_time`, `updated_time`
)
VALUES (
  '章节写作简化字数限制',
  '【生成的小说字数范围】
- 范围：{{target_words}} 字（可上下浮动约 200 字，建议不要超过 {{max_words}} 字）',
  'official', NULL, 'system_chain', '意图驱动写作链中的简化字数限制消息。',
  'agentic.chapter_writing.word_count.simple',
  'target_words, max_words', 1, 0, 551, 0, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
)
ON DUPLICATE KEY UPDATE
  `name` = VALUES(`name`), `type` = VALUES(`type`), `user_id` = VALUES(`user_id`),
  `category` = VALUES(`category`), `description` = VALUES(`description`),
  `variables` = VALUES(`variables`), `is_active` = VALUES(`is_active`),
  `is_default` = VALUES(`is_default`), `sort_order` = VALUES(`sort_order`),
  `updated_time` = CURRENT_TIMESTAMP;

INSERT INTO `prompt_templates` (
  `name`, `content`, `type`, `user_id`, `category`, `description`, `prompt_key`,
  `variables`, `is_active`, `is_default`, `sort_order`, `usage_count`, `created_time`, `updated_time`
)
VALUES (
  '章节写作前三章开篇强化',
  '【黄金三章开局专用指令】
- 本指令仅在全书最前面的章节生效，在这些章节中优先级最高。
- 在不推翻作品核心设定和主线目标的前提下，可以暂时牺牲一部分节奏规划、世界观讲解顺序和细枝末节的严谨性，优先保证“好看、上瘾、爽”。
- 读者第一次接触作品多半只看开头几屏，如果这里不立刻抓住人，后面再精彩也没人看到。
- 一开场就让读者“掉进事件里”：用冲突、选择或异常场景切入，不要从天气、环境或大段设定说明写起。
- 尽量让前几段就出现：主角明确的欲望或目标、需要立刻应对的压力或机会，以及做出选择带来的直接后果。
- 必须让读者感到真实代价：关系紧张、局势恶化、资源被消耗、时间被压缩等，而不是虚空的口头威胁。
- 可以在不推翻作品核心设定和主线目标的前提下，适度偏离卷蓝图或细节规划，以换取更强的开局吸引力；后续章节再慢慢校正。
- 避免长篇讲解世界观或背景，把必要信息拆散，夹在动作、对话和冲突推进之中，让读者一边追剧情一边顺手理解设定。
- 章节结尾必须留下钩子：未解决的问题、被打断的行动、危险的悬而未决、出乎意料的提议或信号等，逼使读者想“再看一小段”。
- 语言上多用有画面感的动作和对话，少用空泛的议论和解释，让读者“看到场景在动”，而不是在听作者讲道理。',
  'official', NULL, 'system_chain', '前三章专用的开篇强化指令。',
  'agentic.chapter_writing.opening_booster',
  'chapter_number', 1, 0, 552, 0, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
)
ON DUPLICATE KEY UPDATE
  `name` = VALUES(`name`), `type` = VALUES(`type`), `user_id` = VALUES(`user_id`),
  `category` = VALUES(`category`), `description` = VALUES(`description`),
  `variables` = VALUES(`variables`), `is_active` = VALUES(`is_active`),
  `is_default` = VALUES(`is_default`), `sort_order` = VALUES(`sort_order`),
  `updated_time` = CURRENT_TIMESTAMP;

INSERT INTO `prompt_templates` (
  `name`, `content`, `type`, `user_id`, `category`, `description`, `prompt_key`,
  `variables`, `is_active`, `is_default`, `sort_order`, `usage_count`, `created_time`, `updated_time`
)
VALUES (
  '章节写作任务说明',
  '【本章创作任务】

章节号：第{{chapter_number}}章
{{chapter_title_line}}{{core_event_line}}{{mood_line}}{{user_adjustment_line}}
【硬性约束（违反将导致失败）】
- 紧扣世界规则与既定人设，不得自创设定
- 开篇三段必须呈现行动、冲突或抉择
- 对话与动作交替推进，避免空洞复述

【执行要点】
{{execution_highlights}}{{execution_focus_notes}}
【执行检查表】
- 开篇三段是否明确冲突、目标？
- 是否落实章节意图中的关键节点？
- 章末是否留下未决悬念或情绪钩子？

请直接输出正文内容，不要附加标题或解释。
现在，请开始创作：',
  'official', NULL, 'system_chain', '章节写作链中的任务说明消息。',
  'agentic.chapter_writing.task_description',
  'chapter_number, chapter_title_line, core_event_line, mood_line, user_adjustment_line, execution_highlights, execution_focus_notes', 1, 0, 553, 0, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
)
ON DUPLICATE KEY UPDATE
  `name` = VALUES(`name`), `type` = VALUES(`type`), `user_id` = VALUES(`user_id`),
  `category` = VALUES(`category`), `description` = VALUES(`description`),
  `variables` = VALUES(`variables`), `is_active` = VALUES(`is_active`),
  `is_default` = VALUES(`is_default`), `sort_order` = VALUES(`sort_order`),
  `updated_time` = CURRENT_TIMESTAMP;

INSERT INTO `prompt_templates` (
  `name`, `content`, `type`, `user_id`, `category`, `description`, `prompt_key`,
  `variables`, `is_active`, `is_default`, `sort_order`, `usage_count`, `created_time`, `updated_time`
)
VALUES (
  '章节写作严格字数限制',
  '【字数限制（必须严格遵守）】

目标字数：{{target_words}} 字
绝对上限：{{max_words}} 字（超过此数字必须立刻停止）

【写作规则】
1. 达到 {{target_words}} 字时，必须开始收尾
2. 达到 {{max_words}} 字时，必须立刻停止输出，不得再多写一个字
3. 在收尾阶段，禁止引入新情节、新角色或新线索
4. 写作过程中，每写完一段，都在心中估算当前字数
5. 如果字数超出限制，视为创作失败，需要重新生成

字数限制不是建议，而是硬性约束，违反将导致章节质量下降。',
  'official', NULL, 'system_chain', '旧版结构化写作链中的严格字数限制消息。',
  'agentic.chapter_writing.word_count.strict',
  'target_words, max_words', 1, 0, 554, 0, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
)
ON DUPLICATE KEY UPDATE
  `name` = VALUES(`name`), `type` = VALUES(`type`), `user_id` = VALUES(`user_id`),
  `category` = VALUES(`category`), `description` = VALUES(`description`),
  `variables` = VALUES(`variables`), `is_active` = VALUES(`is_active`),
  `is_default` = VALUES(`is_default`), `sort_order` = VALUES(`sort_order`),
  `updated_time` = CURRENT_TIMESTAMP;

INSERT INTO `prompt_templates` (
  `name`, `content`, `type`, `user_id`, `category`, `description`, `prompt_key`,
  `variables`, `is_active`, `is_default`, `sort_order`, `usage_count`, `created_time`, `updated_time`
)
VALUES (
  '章节写作本章创作方向',
  '【本章创作方向】
{{outline_priority_notice}}{{direction_block}}{{foreshadow_block}}',
  'official', NULL, 'system_chain', '章节写作链中的本章创作方向消息。',
  'agentic.chapter_writing.intent_direction',
  'outline_priority_notice, direction_block, foreshadow_block', 1, 0, 555, 0, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
)
ON DUPLICATE KEY UPDATE
  `name` = VALUES(`name`), `type` = VALUES(`type`), `user_id` = VALUES(`user_id`),
  `category` = VALUES(`category`), `description` = VALUES(`description`),
  `variables` = VALUES(`variables`), `is_active` = VALUES(`is_active`),
  `is_default` = VALUES(`is_default`), `sort_order` = VALUES(`sort_order`),
  `updated_time` = CURRENT_TIMESTAMP;

INSERT INTO `prompt_templates` (
  `name`, `content`, `type`, `user_id`, `category`, `description`, `prompt_key`,
  `variables`, `is_active`, `is_default`, `sort_order`, `usage_count`, `created_time`, `updated_time`
)
VALUES (
  '章节写作简化任务说明',
  '请开始创作第{{chapter_number}}章。
{{chapter_outline_notice}}',
  'official', NULL, 'system_chain', '意图驱动写作链中的简化任务说明消息。',
  'agentic.chapter_writing.task_description.simple',
  'chapter_number, chapter_outline_notice', 1, 0, 556, 0, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
)
ON DUPLICATE KEY UPDATE
  `name` = VALUES(`name`), `type` = VALUES(`type`), `user_id` = VALUES(`user_id`),
  `category` = VALUES(`category`), `description` = VALUES(`description`),
  `variables` = VALUES(`variables`), `is_active` = VALUES(`is_active`),
  `is_default` = VALUES(`is_default`), `sort_order` = VALUES(`sort_order`),
  `updated_time` = CURRENT_TIMESTAMP;

INSERT INTO `prompt_templates` (
  `name`, `content`, `type`, `user_id`, `category`, `description`, `prompt_key`,
  `variables`, `is_active`, `is_default`, `sort_order`, `usage_count`, `created_time`, `updated_time`
)
VALUES (
  '章节写作用户临时要求',
  '【作者本次特别构思 / 临时要求】
{{user_adjustment}}
',
  'official', NULL, 'system_chain', '章节写作链中的用户临时附加要求消息。',
  'agentic.chapter_writing.user_adjustment',
  'user_adjustment', 1, 0, 557, 0, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
)
ON DUPLICATE KEY UPDATE
  `name` = VALUES(`name`), `type` = VALUES(`type`), `user_id` = VALUES(`user_id`),
  `category` = VALUES(`category`), `description` = VALUES(`description`),
  `variables` = VALUES(`variables`), `is_active` = VALUES(`is_active`),
  `is_default` = VALUES(`is_default`), `sort_order` = VALUES(`sort_order`),
  `updated_time` = CURRENT_TIMESTAMP;
