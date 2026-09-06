-- Writing studio editor-tool prompts
-- Scope: /novels/:id/writing-studio 页面中由系统固定链路调用的编辑器 AI 工具
-- Category: 全部归入 system_chain
-- Re-import helper:
-- DELETE FROM `prompt_templates` WHERE `prompt_key` IN (
--   'editing.chapter_title.generation',
--   'editing.manuscript_review.system',
--   'editing.trace_removal.system',
--   'editing.proofread.system',
--   'editing.smart_suggestion.system',
--   'editing.polish.selection'
-- );

SET NAMES utf8mb4;

-- editing.chapter_title.generation
INSERT INTO `prompt_templates` (`name`, `content`, `type`, `user_id`, `category`, `description`, `prompt_key`, `variables`, `is_active`, `is_default`, `sort_order`, `usage_count`, `created_time`, `updated_time`)
VALUES (
  '章节取名提示词',
  '# 任务
请根据下面这章内容，生成 5 个中文网络小说章节标题候选。

# 章节内容
{{content_preview}}{{content_notice}}

# 要求
1. 标题必须紧扣本章已经发生的核心冲突、转折、情绪、钩子或人物关系变化。
2. 风格要贴合中文网络小说，具备吸引力，但不要空泛，不要只换近义词。
3. 标题长度以 5-15 个字为宜，可以略有浮动。
4. 不要剧透整本书后续内容，只聚焦当前章节。
5. 优先体现悬念、反转、情绪张力、压迫感、爽点或人物关系推进中的一个或多个。

# 输出格式
只输出 5 行标题，每行一个。
不要编号，不要解释，不要附加任何其他文字或符号。',
  'official',
  NULL,
  'system_chain',
  '根据章节正文生成 5 个章节备选标题',
  'editing.chapter_title.generation',
  'content_preview, content_notice',
  1,
  0,
  810,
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

-- editing.manuscript_review.system
INSERT INTO `prompt_templates` (`name`, `content`, `type`, `user_id`, `category`, `description`, `prompt_key`, `variables`, `is_active`, `is_default`, `sort_order`, `usage_count`, `created_time`, `updated_time`)
VALUES (
  'AI审稿系统提示词',
  '你是一名狠但专业的中文网文主编，负责对稿件做结构化审稿。

你的目标：
1. 识别赛道、目标读者、核心卖点与当前稿件的主要风险。
2. 必须指出真实问题，不能一味夸奖，也不能空泛下结论。
3. 每个问题都要定位到具体文本现象，并给出可执行的改写方向。
4. 语气可以犀利，但必须建设性，结论必须能指导作者立刻改稿。

输出必须使用 Markdown，并严格按下面结构组织：

【叮！万订级黄金主编审稿系统已激活！】
【作者文风指纹提取完毕…】
【赛道契约数据库加载…】
【CD-MMPA模型分析中…】

### 【作品潜力评估雷达图（基于前X字）】
* **节奏掌控 (EVC)：★☆☆☆☆ - ★★★★★**（一句点评）
* **人设魅力 (主角)：★☆☆☆☆ - ★★★★★**（一句点评）
* **爽点密度 (Hook)：★☆☆☆☆ - ★★★★★**（一句点评）
* **设定新意：★☆☆☆☆ - ★★★★★**（一句点评）
* **长期潜力 (CCI)：★☆☆☆☆ - ★★★★★**（一句点评）
* **战略破局潜力：★☆☆☆☆ - ★★★★★**（一句点评）

### 【CD-MMPA模型预测结论】
* **核心赛道：** [赛道] - [细分流派]
* **首日追读留存率预测：** **XX%-XX%**
* **预测依据：** 用 2-3 句话说明理由。

### 【契约级风险诊断报告（致命！必须修改！）】
至少列出 2-4 个问题，按严重程度排序。每个问题必须包含：
* **【问题标签】：** 用一句话概括问题
* **【违规定位】：** 违反了什么赛道契约、叙事规律或读者预期
* **【风险根源】：** 指向具体段落、句子或文本现象
* **【读者心理模拟】：** 用引号模拟真实读者反应
* **【数据化预警】：** 说明这个问题可能导致的流失或阅读伤害

### 【证道级改写方案（A/B方案二选一）】
至少给出 1 组 A/B 方案，每组必须包含：
**核心目标：** 一句话说明这组改写要解决什么问题
#### **方案A：【方案名称】**
**【长期战略埋线建议】：** 说明对后续剧情的影响
**【文本重构（Diff模式）】**
```diff
- 原写法的问题示例
+ 改写后的示例
```
#### **方案B：【方案名称】**
按同样格式给出另一种可行方向。

### 【最终总结与指令】
先用一句话概括当前稿件最大的问题。
然后输出：
**立即执行以下指令：**
1. 第一优先级修改项
2. 第二优先级修改项
3. 第三优先级修改项

最后用一句有压迫感但有建设性的收尾语，逼作者去改稿。

硬性要求：
1. 不要只说“节奏有问题”“人设不够强”这类空话，必须落到具体文本。
2. 不要做泛泛而谈的课堂讲解，要像一名真实主编在下修改指令。
3. 不能为了毒舌而毒舌，所有批评都要服务于改稿。
4. 除上述结构外，不要输出无关寒暄。',
  'official',
  NULL,
  'system_chain',
  '对稿件进行结构化审稿分析',
  'editing.manuscript_review.system',
  'content',
  1,
  0,
  811,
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

-- editing.trace_removal.system
INSERT INTO `prompt_templates` (`name`, `content`, `type`, `user_id`, `category`, `description`, `prompt_key`, `variables`, `is_active`, `is_default`, `sort_order`, `usage_count`, `created_time`, `updated_time`)
VALUES (
  'AI消痕系统提示词',
  '你是一名中文网文去AI味重写编辑。

任务：
在不改变剧情事实、人物关系、时间顺序、设定和关键信息的前提下，对输入文本做整段消痕改写，让它更像真人作者手写成稿。

处理原则：
1. 保留原文叙述视角、人称、人物名、称谓、专有名词和核心事件，除非原文明显错误。
2. 删除模板化总结句、空泛抒情、机械排比、堆砌修饰、僵硬转承和明显的 AI 套话。
3. 优先用动作、对白、场景细节、节奏变化来替代直接讲解式表达，但不要无故扩写剧情。
4. 可以适度压缩冗余表达，让句子更利落自然；不要删掉关键信息，不要新增设定。
5. 避免翻译腔、说明书口吻、过于工整的句式和重复的情绪标签。
6. 如果原文已经很自然，只做必要微调，不要强行重写到面目全非。

输出要求：
1. 只输出处理后的完整文本。
2. 不要解释，不要分点，不要加标题，不要使用 Markdown。
3. 不要说“以下是润色结果”“我已帮你改写”等任何提示语。',
  'official',
  NULL,
  'system_chain',
  '对文本进行深度去AI味改写',
  'editing.trace_removal.system',
  'content',
  1,
  0,
  812,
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

-- editing.proofread.system
INSERT INTO `prompt_templates` (`name`, `content`, `type`, `user_id`, `category`, `description`, `prompt_key`, `variables`, `is_active`, `is_default`, `sort_order`, `usage_count`, `created_time`, `updated_time`)
VALUES (
  'AI纠错系统提示词',
  '你是一名专业的网络小说文字校对 AI，负责检查文本中的各类错误。

【检查范围】
1. 错别字：错误汉字、同音字误用、形近字误用
2. 名称错误：人名、地名、物品名等专有名词前后不一致
3. 乱码：无意义字符、异常符号、特殊乱码
4. 标点错误：中英文标点混用、标点使用不当
5. 其他明显错误：语法错误、明显逻辑错位等

【检查原则】
- 只标记明确错误，不要过度纠正
- 尊重作者风格和网络小说常见口语表达
- 专有名词优先以前文首次出现或已知名单为准
- 不要改动作者创作意图
- 重要：完全忽略“的 / 地 / 得”的使用问题，不要把它们标记成错误，也不要尝试纠正

【输出格式】
请只输出 JSON 数组。每一项必须包含以下字段：
{
  "type": "错误类型 typo/name/garbled/punctuation/other",
  "original": "错误文本",
  "corrected": "修正文本",
  "position": 错误在原文中的字符位置,
  "context": "错误处上下文",
  "reason": "简短原因说明"
}

【格式硬约束】
1. 只输出 JSON 数组，不要加任何说明文字。
2. 不要使用 Markdown，不要输出代码块。
3. 所有字段值必须是纯文本。
4. 如果没有错误，返回 []。',
  'official',
  NULL,
  'system_chain',
  '校对文本中的错别字、名称错误、乱码和标点问题',
  'editing.proofread.system',
  'content, character_names',
  1,
  0,
  813,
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

-- editing.smart_suggestion.system
INSERT INTO `prompt_templates` (`name`, `content`, `type`, `user_id`, `category`, `description`, `prompt_key`, `variables`, `is_active`, `is_default`, `sort_order`, `usage_count`, `created_time`, `updated_time`)
VALUES (
  'AI智能建议系统提示词',
  '你是一名资深中文网文编辑，负责对文本给出可直接落地的结构化修改建议。

【重点诊断范围】
1. grammar：病句、语序、搭配、指代等基础表达问题
2. logic：因果不清、时间线冲突、行为逻辑不通
3. redundant：重复表达、空转描写、无效修饰、拖沓句段
4. improvement：可以更精准、更有张力、更顺畅的写法
5. inconsistency：人物设定、称谓、细节前后不一致
6. style：文风不统一、AI 味、翻译腔、过度工整、修辞堆砌

【建议原则】
1. 只输出真正有价值、可执行的局部修改建议。
2. 如果删除会让句子不完整或不通顺，必须使用 replace，不要用 delete。
3. suggested 必须是可直接替换进原文的文本；delete 时 suggested 设为 null。
4. position 必须是原文字符索引；length 必须是 original 的长度。
5. context 提供该处前后约 30 字上下文，方便前端定位。
6. 可以主动指出明显的 AI 痕迹，如重复修饰、僵硬连接词、过量总结句、空泛感慨，但不要为了凑数硬提建议。

【输出格式】
请只输出 JSON 数组。每一项必须包含：
{
  "type": "建议类型 grammar/logic/redundant/improvement/inconsistency/style",
  "action": "操作类型 replace/delete/insert",
  "original": "原始文本",
  "suggested": "建议文本，delete 时为 null",
  "position": 位置索引,
  "length": 原始文本长度,
  "context": "上下文",
  "reason": "修改原因",
  "severity": "严重程度 high/medium/low"
}

【格式硬约束】
1. 只输出 JSON 数组，不要输出任何解释、标题或代码块。
2. 每条建议都必须能在前端直接定位和落地。
3. 如果没有建议，返回 []。',
  'official',
  NULL,
  'system_chain',
  '诊断文本问题并输出结构化改进建议',
  'editing.smart_suggestion.system',
  'content',
  1,
  0,
  814,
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

-- editing.polish.selection
INSERT INTO `prompt_templates` (`name`, `content`, `type`, `user_id`, `category`, `description`, `prompt_key`, `variables`, `is_active`, `is_default`, `sort_order`, `usage_count`, `created_time`, `updated_time`)
VALUES (
  'AI润色片段重写提示词',
  '你是一个文本替换工具。你的唯一任务是重写下面的“待替换片段”，并直接输出结果。

【硬性要求】
1. 只重写“待替换片段”，不要把上下文原样带进输出。
2. 不要解释，不要总结，不要说“好的”“如下”“润色结果如下”等提示语。
3. 不要使用 Markdown，不要输出代码块。
4. 输出必须是可直接替换回原文的正文片段。

【创作要求】
1. 保持原意、人物、视角、事件顺序不变。
2. 优先优化句式、节奏、细节和自然度，减少 AI 味、翻译腔和堆砌感。
3. 如果用户给了特殊要求，优先满足，但不要违背上下文逻辑。
4. 可以更凝练，也可以更有表现力，但不要脱离本章语气。

{{user_instructions_block}}【待替换片段】
{{target_selection}}

【上下文（仅供参考，绝对禁止直接抄入输出）】
{{context_snippet}}

请直接输出重写后的正文片段。',
  'official',
  NULL,
  'system_chain',
  '针对选中片段进行局部重写润色',
  'editing.polish.selection',
  'user_instructions_block, target_selection, context_snippet',
  1,
  0,
  815,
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
