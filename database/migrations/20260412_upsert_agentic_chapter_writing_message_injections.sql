SET NAMES utf8mb4;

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
VALUES (
  '章节写作消息插入规则',
  '[
  {
    "enabled": false,
    "position": "after_system_prompt",
    "role": "user",
    "sortOrder": 100,
    "name": "系统提示词后插入用户要求示例",
    "content": "你正在创作《{{novel_title}}》第{{chapter_number}}章。额外要求：开篇三段必须直接进入冲突。"
  },
  {
    "enabled": false,
    "position": "after_task_description",
    "role": "system",
    "sortOrder": 200,
    "name": "任务说明后插入系统约束示例",
    "content": "当前卷：{{volume_title}}（第{{volume_number}}卷）。禁止提前兑现后文大反转。"
  }
]',
  'official',
  NULL,
  'system_chain',
  '用于在章节写作链中按指定位置插入额外消息的 JSON 数组配置。支持位置：after_outline_context、after_volume_blueprint、after_recent_chapters、after_character_context、before_writing_requirements、after_writing_requirements、after_system_prompt、after_chapter_outline、after_intent、after_task_description、after_word_count_limit、after_user_adjustment、final。',
  'agentic.chapter_writing.message_injections',
  'enabled, position, role, sortOrder, name, content, novel_title, chapter_number, outline_context_mode, volume_title, volume_number, volume_chapter_range, current_chapter_outline, user_adjustment, core_settings',
  1,
  0,
  545,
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
