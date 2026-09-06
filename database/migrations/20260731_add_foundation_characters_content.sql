ALTER TABLE `novel_foundations`
  ADD COLUMN IF NOT EXISTS `characters_content` LONGTEXT NULL AFTER `satisfaction_status`;

UPDATE `prompt_templates`
SET
  `name` = '第一卷角色档案',
  `content` = '你是长篇小说角色统筹。只生成第一卷会高频出场并影响剧情的核心角色，建议 4-8 人，不要生成后续卷人物。\n\n角色必须服务第一卷推进，禁止路人、重复角色和空泛词。\n\n只输出中文 Markdown，不要 JSON、代码块或解释。必须以 # 第一卷角色档案 开始。每位角色用 ## 角色名 作为标题，并包含：\n### 剧情功能\n### 外在人设\n### 内在欲望\n### 能力与边界\n### 行为模式\n### 关系网络\n### 弱点与触发点\n### 秘密或底牌\n### 第一卷成长方向。',
  `description` = '用于生成第一卷角色档案。',
  `updated_time` = NOW()
WHERE `prompt_key` = 'foundation.characters.v1' AND `type` = 'official';
