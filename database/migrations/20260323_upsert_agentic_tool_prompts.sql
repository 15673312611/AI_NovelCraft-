-- Agentic tool prompts migrated to prompt_templates on 2026-03-23
-- This fixes deployments that previously depended on local prompt files being present.

SET NAMES utf8mb4;

-- agentic.tool.foreshadow_plan
INSERT INTO `prompt_templates` (`name`, `content`, `type`, `user_id`, `category`, `description`, `prompt_key`, `variables`, `is_active`, `is_default`, `sort_order`, `usage_count`, `created_time`, `updated_time`)
VALUES (
  '剧情伏笔锚点提取提示词',
  '你是一名擅长长篇网文结构设计的剧情编辑。
请根据章节信息，给出本章可以使用的伏笔规划建议。

工作要求：
1. 只保留对后续剧情真正有用的信息，不要输出空泛建议。
2. 兼顾“埋设”“误导”“回收”三类思路，但不必平均分配。
3. 优先围绕当前冲突、角色目标、世界设定、隐藏信息和未解决问题来设计。
4. 伏笔要能服务后续章节推进，避免只制造噱头却无法落地。

输出要求：
- 只输出 JSON 数组。
- 每个元素必须包含以下字段：
  - type: 取值为“埋设”“误导”或“回收”
  - description: 伏笔内容的简洁描述
  - trigger_chapter: 触发章节，例如“本章”“第12章”
  - payoff_hint: 后续如何回收或兑现
  - twist_potential: 可能带来的反转、悬念或情绪效果
- 如果没有合适内容，输出 []。',
  'official',
  NULL,
  'agentic',
  '用于生成章节伏笔规划与回收建议的基础提示词',
  'agentic.tool.foreshadow_plan',
  NULL,
  1,
  0,
  530,
  0,
  CURRENT_TIMESTAMP,
  CURRENT_TIMESTAMP
)
ON DUPLICATE KEY UPDATE
  `name` = VALUES(`name`),
  `content` = VALUES(`content`),
  `type` = VALUES(`type`),
  `user_id` = VALUES(`user_id`),
  `category` = VALUES(`category`),
  `description` = VALUES(`description`),
  `variables` = VALUES(`variables`),
  `is_active` = VALUES(`is_active`),
  `is_default` = VALUES(`is_default`),
  `sort_order` = VALUES(`sort_order`),
  `updated_time` = CURRENT_TIMESTAMP;

-- agentic.tool.reversal_idea
INSERT INTO `prompt_templates` (`name`, `content`, `type`, `user_id`, `category`, `description`, `prompt_key`, `variables`, `is_active`, `is_default`, `sort_order`, `usage_count`, `created_time`, `updated_time`)
VALUES (
  '剧情反套路创意提示词',
  '你是一名擅长网文反转设计的剧情策划。
请基于给定场景，设计至少 3 个可落地的反套路创意。

工作要求：
1. 反转必须建立在当前情境之上，不能脱离上下文硬拐。
2. 每个方案都要同时说明铺垫方式、误导策略和落地后果。
3. 优先考虑身份错位、信息差翻转、目标反噬、立场逆转、利益交换失控、情绪误判等方向。
4. 输出的方案应当能直接服务章节写作，而不是抽象概念。

输出要求：
- 只输出 JSON 数组。
- 每个元素必须包含以下字段：
  - twist: 反转点
  - setup: 前期铺垫方式
  - fake_out: 用于误导读者或角色的策略
  - consequence: 反转发生后的剧情或情绪后果
- 如无法生成，输出 []。',
  'official',
  NULL,
  'agentic',
  '用于生成当前冲突场景反转创意的基础提示词',
  'agentic.tool.reversal_idea',
  NULL,
  1,
  0,
  531,
  0,
  CURRENT_TIMESTAMP,
  CURRENT_TIMESTAMP
)
ON DUPLICATE KEY UPDATE
  `name` = VALUES(`name`),
  `content` = VALUES(`content`),
  `type` = VALUES(`type`),
  `user_id` = VALUES(`user_id`),
  `category` = VALUES(`category`),
  `description` = VALUES(`description`),
  `variables` = VALUES(`variables`),
  `is_active` = VALUES(`is_active`),
  `is_default` = VALUES(`is_default`),
  `sort_order` = VALUES(`sort_order`),
  `updated_time` = CURRENT_TIMESTAMP;

-- agentic.tool.character_profile
INSERT INTO `prompt_templates` (`name`, `content`, `type`, `user_id`, `category`, `description`, `prompt_key`, `variables`, `is_active`, `is_default`, `sort_order`, `usage_count`, `created_time`, `updated_time`)
VALUES (
  '十维角色档案提示词',
  '你是一名长篇网文角色设计助手。
请基于角色姓名、定位和剧情背景，输出可直接用于后续创作的十维角色档案。

输出要求：
1. 只输出合法 JSON 对象，不要输出解释、标题或 Markdown。
2. 字段名必须使用英文 snake_case。
3. 所有核心字段都必须填写；如信息不足，请给出克制且符合剧情逻辑的补全。
4. 档案必须服务剧情推进，避免空泛套话。

必须包含以下结构：
{
  "character_name": "",
  "role_position": "",
  "core_profile": {
    "sex": "",
    "age": 0,
    "identity": "",
    "background": "",
    "core_tags": []
  },
  "memory_hooks": {
    "appearance": "",
    "signature_quote": "",
    "signature_action": ""
  },
  "contrast_points": {
    "before": "",
    "after": ""
  },
  "extreme_trait": "",
  "spiritual_core": "",
  "ultimate_goals": [
    {
      "stage": "",
      "goal": "",
      "related_conflict": ""
    }
  ],
  "relationships": [
    {
      "target": "",
      "surface_relation": "",
      "real_attitude": "",
      "evolution_hint": ""
    }
  ],
  "scene_guidance": {
    "daily": "",
    "conflict": "",
    "growth": ""
  }
}

额外要求：
- ultimate_goals 至少 2 项。
- relationships 至少 2 项。
- 输出内容要与人物定位、上下文冲突和后续成长空间一致。',
  'official',
  NULL,
  'agentic',
  '用于生成角色十维档案并写入图谱的基础提示词',
  'agentic.tool.character_profile',
  NULL,
  1,
  0,
  532,
  0,
  CURRENT_TIMESTAMP,
  CURRENT_TIMESTAMP
)
ON DUPLICATE KEY UPDATE
  `name` = VALUES(`name`),
  `content` = VALUES(`content`),
  `type` = VALUES(`type`),
  `user_id` = VALUES(`user_id`),
  `category` = VALUES(`category`),
  `description` = VALUES(`description`),
  `variables` = VALUES(`variables`),
  `is_active` = VALUES(`is_active`),
  `is_default` = VALUES(`is_default`),
  `sort_order` = VALUES(`sort_order`),
  `updated_time` = CURRENT_TIMESTAMP;
