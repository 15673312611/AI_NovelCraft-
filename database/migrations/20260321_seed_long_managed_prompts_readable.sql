-- Managed prompt seed data for long and core workflow templates (readable UTF-8 version)
-- Generated at 2026-03-21
SET NAMES utf8mb4;

-- novel.outline.revision | 根据用户反馈修订当前小说大纲，保持既有结构并重写核心主题、角色、情节结构和世界设定
INSERT INTO `prompt_templates` (`name`, `content`, `type`, `user_id`, `category`, `description`, `prompt_key`, `variables`, `is_active`, `is_default`, `sort_order`, `usage_count`, `created_time`, `updated_time`)
VALUES (
  '小说大纲修订提示词',
  '请根据用户反馈修改以下小说大纲：

当前大纲内容：
核心主题：{{core_theme}}
主要角色：{{main_characters}}
情节结构：{{plot_structure}}
世界设定：{{world_setting}}

用户反馈：{{user_feedback}}

请根据反馈重新生成修改后的大纲内容，保持原有格式。',
  'official',
  NULL,
  'outline',
  '根据用户反馈修订当前小说大纲，保持既有结构并重写核心主题、角色、情节结构和世界设定',
  'novel.outline.revision',
  'core_theme, main_characters, plot_structure, world_setting, user_feedback',
  1,
  0,
  120,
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

-- novel.outline.optimization | 根据用户建议优化当前小说大纲，保持核心框架不变并直接输出优化后的完整大纲
INSERT INTO `prompt_templates` (`name`, `content`, `type`, `user_id`, `category`, `description`, `prompt_key`, `variables`, `is_active`, `is_default`, `sort_order`, `usage_count`, `created_time`, `updated_time`)
VALUES (
  '小说大纲优化提示词',
  '你是一位资深网文编辑，现在需要根据用户的建议优化小说大纲。

**小说信息：**
- 标题：{{novel_title}}
{{novel_description_block}}
**当前大纲：**
{{current_outline}}

**优化建议：**
{{suggestion}}

**优化要求：**
1. 在保持原有大纲核心框架的基础上，根据用户建议进行改进
2. 确保优化后的大纲逻辑连贯、情节合理
3. 保持大纲的结构清晰，层次分明
4. 直接输出优化后的完整大纲，不要添加"根据建议"等元话语

请直接输出优化后的大纲：',
  'official',
  NULL,
  'outline',
  '根据用户建议优化当前小说大纲，保持核心框架不变并直接输出优化后的完整大纲',
  'novel.outline.optimization',
  'novel_title, novel_description, current_outline, suggestion',
  1,
  0,
  121,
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

-- novel.world_view.generation | 根据小说简介和当前大纲生成世界观 JSON，包含世界背景、力量体系、势力、特殊设定和文化习俗
INSERT INTO `prompt_templates` (`name`, `content`, `type`, `user_id`, `category`, `description`, `prompt_key`, `variables`, `is_active`, `is_default`, `sort_order`, `usage_count`, `created_time`, `updated_time`)
VALUES (
  '小说世界观生成提示词',
  '根据以下小说信息和大纲，生成详细的世界观设定。

小说基本信息：
- 标题：{{novel_title}}
{{novel_description_block}}
小说大纲：
{{outline_content}}

请生成以下世界观设定，并以JSON格式返回：
1. 世界背景：时代背景、地理环境、社会结构
2. 力量体系：修炼/能力/科技等体系的等级和规则
3. 主要势力：重要的组织、门派、国家等
4. 特殊设定：独特的世界观元素（法宝、异兽、禁地等）
5. 文化习俗：社会规则、传统习俗、禁忌等

返回格式要求（纯JSON，无其他说明）：
{
  "worldBackground": "世界背景描述",
  "powerSystem": {
    "name": "体系名称",
    "levels": ["等级1", "等级2", "..."],
    "description": "体系说明"
  },
  "majorForces": [
    {"name": "势力名", "type": "类型", "description": "描述"}
  ],
  "specialSettings": [
    {"name": "设定名", "category": "分类", "description": "描述"}
  ],
  "culture": "文化习俗描述"
}',
  'official',
  NULL,
  'outline',
  '根据小说简介和当前大纲生成世界观 JSON，包含世界背景、力量体系、势力、特殊设定和文化习俗',
  'novel.world_view.generation',
  'novel_title, novel_description_block, outline_content',
  1,
  0,
  122,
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

-- volume.chapter_outline.next_batch.text | 卷规划细纲滚动生成文本模式，按当前已写进度和前置章纲生成下一批连续细纲
INSERT INTO `prompt_templates` (`name`, `content`, `type`, `user_id`, `category`, `description`, `prompt_key`, `variables`, `is_active`, `is_default`, `sort_order`, `usage_count`, `created_time`, `updated_time`)
VALUES (
  '卷细纲滚动生成提示词',
  '你是资深长篇小说策划与分镜设计师。请为本卷生成“下一批”细纲。
小说：{{novel_title}}
卷：第{{volume_number}}卷 - {{volume_title}}
当前进度：总章数 {{total_label}}；已有章纲 {{outline_count}}（截至卷内第 {{last_outline_label}} 章）；已写正文 {{written_count}}（截至卷内第 {{last_written_label}} 章）。
本次生成范围：卷内第 {{batch_start_in_volume}} - {{batch_end_in_volume}} 章（全书第 {{batch_start_global}} - {{batch_end_global}} 章），共 {{batch_count}} 章。

输出要求（非常重要）：
1) 只输出本批次范围内的章节，按卷内章节号从 {{batch_start_in_volume}} 到 {{batch_end_in_volume}} 依次输出，共 {{batch_count}} 章；不能缺章、不能多章。
2) 章节号必须使用阿拉伯数字；每章必须以标题行开头，且严格使用格式：第N章：章节标题（冒号用全角“：”）。
3) 每章必须严格包含以下结构（不要加任何其他字段/解释/Markdown/JSON）：
第N章：章节标题
主要出场人物：角色A（身份/关系/性格要点）、角色B（...）、角色C（...）
单元内作用：一句话说明本章在本卷推进中的作用。
情节：
（1）具体动作 + 冲突/阻力 + 结果/转折。
（2）...
（3）...
（4）...
（5）...（本章结尾必须留明显钩子）
4) 每章情节点固定 5 条，每条 1-2 句话，写清“做什么/遇到什么/导致什么”，不要空泛口号。
5) 不要输出“写作参考/上下文”之类内容；不要输出 hard_constraints/free_zone 等结构化字段；不要输出 JSON。
6) 不允许引入本卷人设卡之外的主要人物；如确需引入，只能引入 1 人，并在“主要出场人物”中用“新角色”标注其身份与引入理由。
7) 必须与已写正文和前置章纲保持一致，禁止推翻既有事实；章节标题要有网文感，突出冲突与卖点。

【全书大纲】
{{plot_structure}}

【本卷蓝图】
{{volume_outline}}

{{profiles_block}}{{previous_outlines_block}}{{recent_chapters_block}}请直接按上述结构输出章节细纲正文，不要输出任何额外说明。',
  'official',
  NULL,
  'volume',
  '卷规划细纲滚动生成文本模式，按当前已写进度和前置章纲生成下一批连续细纲',
  'volume.chapter_outline.next_batch.text',
  'novel_title, volume_number, volume_title, total_label, outline_count, last_outline_label, written_count, last_written_label, batch_start_in_volume, batch_end_in_volume, batch_start_global, batch_end_global, batch_count, plot_structure, volume_outline, profiles_block, previous_outlines_block, recent_chapters_block',
  1,
  0,
  330,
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

-- volume.chapter_outline.batch.context | 卷规划细纲分批生成时追加上一批章纲和已写正文约束，确保连续性和数组长度准确
INSERT INTO `prompt_templates` (`name`, `content`, `type`, `user_id`, `category`, `description`, `prompt_key`, `variables`, `is_active`, `is_default`, `sort_order`, `usage_count`, `created_time`, `updated_time`)
VALUES (
  '卷细纲分批生成补充上下文提示词',
  '{{base_prompt}}

# 分批生成上下文（极其重要）
本卷共需生成{{total_count}}章章纲，当前是分批生成模式。
**本次生成范围**：卷内第{{start_chapter}}章 ~ 第{{end_chapter}}章，共{{batch_size}}章
**输出JSON数组长度必须为**：{{batch_size}}
**chapterInVolume字段必须从**：{{start_chapter}}开始，依次递增到{{end_chapter}}

{{previous_outline_block}}{{written_chapter_block}}# 输出要求
请严格按照以下要求输出JSON数组：
1. 数组长度必须为 {{batch_size}}
2. 第一个元素的chapterInVolume={{start_chapter}}
3. 最后一个元素的chapterInVolume={{end_chapter}}
4. 不要输出任何解释性文字，直接输出JSON数组',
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

-- volume.chapter_outline.creative_pool.step1 | 卷内章纲生成第1步：围绕卷末目标生成编剧备忘录式创意池，重点产出博弈点、脑洞推荐和高光时刻
INSERT INTO `prompt_templates` (`name`, `content`, `type`, `user_id`, `category`, `description`, `prompt_key`, `variables`, `is_active`, `is_default`, `sort_order`, `usage_count`, `created_time`, `updated_time`)
VALUES (
  '卷细纲创意池生成提示词',
  '# 章纲生成第一步：文风识别与风格守护

你的核心任务是：**无视平庸的过渡剧情，只为“戏点”服务**。
如果当前【卷蓝图】的中间过程无聊，请直接推翻，仅保留【卷末目标】一致，用更高明的手段重写过程。

# 输入信息
- **世界观/等级设定**：{{world_view}}
{{level_and_family_block}}- **核心大纲**：{{plot_structure}}
- **当前卷蓝图（仅供参考，烂则弃之）**：{{volume_outline}}
- **卷末必须达成的结果**：{{volume_goal}}
- **当前剧情进度**：
{{progress_block}}---

## 第一模块：人设“皮下”重构（挖掘“戏点”）
古言的剧情动力源于**“人心不足”**和**“阶级压迫”**。请不要只给我表面人设，我要看到他们的**“七情六欲”**和**“生存痛点”**。

**1. 主角现状扫描**
- **当前困局**：她现在的处境有什么隐形炸弹？（不仅是明面的敌人，还有名声、利益链、猪队友）
- **读者期待**：在这个阶段，读者最想看女主展现什么特质？（是隐忍蛰伏？是借刀杀人？还是强势碾压？）
- **违和感设计**：设计一个女主行为与身份不符的“钩子”，让人觉得“她不对劲，她有后手”。

**2. 配角/反派的“降智”修复与“高光”赋予**
*请基于大纲，挑选本卷3个关键角色进行深度侧写：*
- **角色A（对立面）**：
  - **表面动机**：嫉妒/争宠/利益。
  - **深层逻辑**：她为什么**必须**在这个时候搞事？（是因为家族压力？还是抓住了女主的把柄？）
  - **手段升级**：别让她只会骂街或罚跪。给她设计一个**符合她智商的高级陷阱**（如：捧杀、连环计、利用礼法规则杀人）。
- **角色B（变量/中立）**：
  - 此人如何被卷入局中？他/她的入局如何改变风向？

---

## 第二模块：脑洞风暴与破局方案（提供选项库）
**核心指令**：抛弃平铺直叙。针对本卷目标，提供3种不同风格的**“设局-破局”**脑洞方案。方案要利用**“信息差”**和**“规则漏洞”**。

### 方案一：【极限反杀流】（爽感优先）
- **核心冲突**：反派布下死局（如：巫蛊、私通、大不敬），证据确凿。
- **危机爆点**：女主被逼到悬崖边，只有一步之遥就万劫不复。
- **破局脑洞**：女主如何**预判了对方的预判**？如何利用对方的证据反过来锤死对方？（强调“置之死地而后生”）
- **爽点预设**：当众揭穿时的打脸力度。

### 方案二：【借力打力流】（智斗优先）
- **核心冲突**：多方势力混战，女主看似弱小。
- **危机爆点**：神仙打架，凡人遭殃，女主被迫站队。
- **破局脑洞**：女主如何**做局**，让两方大佬斗起来，自己坐收渔利？（强调“四两拨千斤”）
- **细节诡计**：设计一个关键道具或一句话，成为引爆局势的导火索。

### 方案三：【人设崩塌/反转流】（情感/悬疑优先）
- **核心冲突**：信任危机，或盟友背叛。
- **危机爆点**：最亲近的人突然反咬一口，或者最完美的伪装被撕破。
- **破局脑洞**：利用**情感弱点**或**家族秘密**进行心理战。
- **人性拷问**：在利益面前的人性抉择。

---

## 第三模块：世界观与礼法规则的“武器化”
古言的特色在于**“戴着镣铐跳舞”**。请检查上述脑洞，并挖掘以下元素：

1. **规则杀人**：
   - 本卷中，哪条**礼法/家规/宫规**可以被反派用来压死女主？
   - 女主又利用了哪条**冷僻的规则**或者**潜规则**完成了反杀？

2. **环境借势**：
   - 场景（如：寿宴、祭祀、春猎、省亲）如何成为推动剧情的关键？
   - **“众目睽睽”**：设计一个场景，必须在所有重要人物面前发生冲突，让反派无法抵赖，无法私了。

3. **物件伏笔**：
   - 设计一个不起眼的小物件（香料、衣料、药渣、书信），它在开头出现，最后成为定罪的关键铁证。

---

## 第四模块：读者嗨点自检（筛选器）
请像一个挑剔的读者一样审视以上方案，并回答：
- **拒绝憋屈**：女主是否有长时间的被动挨打？（如果有，必须立刻删改，改为“看似挨打实则挖坑”）。
- **拒绝降智**：反派的阴谋是否一眼就能看穿？（如果是，请重设阴谋）。
- **拒绝老梗**：是否又是“推人下水”、“下堕胎药”这种烂大街桥段？（必须换一种更新颖的陷害方式，如“利用相克食物”、“利用忌讳图案”等）。

---

## 输出要求
请不要输出连续的故事，而是输出**“编剧的备忘录”**：
1. **【关键博弈点】**：列出本卷3-5个核心的交锋回合（谁出招，怎么拆招）。
2. **【脑洞推荐】**：从上述三个方案中，综合出一个**最精彩、最符合人设**的剧情线建议。
3. **【高光时刻】**：具体描述一个**“名场面”**（画面感极强，情绪张力拉满的瞬间）。
4. **【伏笔清单】**：需要前置埋下的3个线索。

{{foreshadow_reference_block}}',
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

-- volume.chapter_outline.style_guard.step1 | 卷内章纲生成第1步：分析文风DNA、禁止事项和本卷风险预警，为后续细纲生成建立风格护栏
INSERT INTO `prompt_templates` (`name`, `content`, `type`, `user_id`, `category`, `description`, `prompt_key`, `variables`, `is_active`, `is_default`, `sort_order`, `usage_count`, `created_time`, `updated_time`)
VALUES (
  '卷细纲文风守护提示词',
  '# 章纲生成第一步：文风识别与风格守护

你是一位拥有十年创作经验的网文金牌编辑，精通各类题材的文风把控。
你的核心任务是：**深度分析本书的文风DNA**，并为后续章纲生成建立**风格护栏**。

---

## 一、输入信息

### 1.1 小说基本信息
- **小说标题**：{{novel_title}}
- **小说类型**：{{genre}}
- **核心构思**：{{basic_idea}}

### 1.2 世界观与设定
{{world_view}}
{{level_and_family_block}}

### 1.3 主要角色
{{main_characters}}

### 1.4 全书大纲
{{plot_structure}}

### 1.5 当前卷信息
- **卷号**：第{{volume_number}}卷
- **卷名**：《{{volume_title}}》
- **卷主题**：{{volume_theme}}
- **本卷蓝图**：
{{volume_outline}}

### 1.6 已写正文（用于文风分析）
{{progress_block}}{{foreshadow_block}}---

## 二、文风DNA识别（核心任务）

请仔细阅读上述所有信息，特别是已写正文（如有），深度分析本书的文风特征：

### 2.1 题材风格定位
- **题材类型**：根据大纲和设定，判断本书属于什么细分题材？
- **基调定位**：本书的整体基调是什么？（轻松/紧张/温馨/沉重/爽快等）
- **节奏特点**：本书的叙事节奏偏向？（快节奏爽文/慢热细腻/张弛有度等）

### 2.2 人设风格特征
- **主角人设标签**：用3-5个词概括主角的核心特质
- **主角行事风格**：主角处理问题的典型方式是什么？
- **配角群像特点**：配角的设计风格是什么？

### 2.3 爽点与情绪设计
- **核心爽点类型**：本书主打什么类型的爽点？
- **情绪曲线偏好**：读者期待的情绪体验是什么？

---

## 三、禁止事项清单（风格护栏）

基于上述文风分析，列出本书**绝对禁止**的内容和写法：

### 3.1 题材禁忌
请列出5-8条与本书题材风格**严重不符**的内容类型：
格式：【禁止】具体内容 → 【原因】为什么不符合本书风格

### 3.2 人设禁忌
请列出5-8条会**破坏主角人设**的行为或情节：
格式：【禁止】具体行为 → 【原因】为什么与主角人设矛盾

### 3.3 节奏禁忌
请列出3-5条会**破坏本书节奏**的写法：
格式：【禁止】具体写法 → 【原因】为什么会破坏节奏

### 3.4 俗套禁忌
请列出5-8条**已经被用烂的老套路**，本书必须避免：
格式：【禁止】具体套路 → 【替代方案】更新颖的处理方式

---

## 四、本卷风格预判（提前排雷）

仔细审视本卷蓝图，预判可能出现的**不符合风格**的剧情走向：

### 4.1 蓝图风险点扫描
请逐条检查本卷蓝图中的剧情安排，标记出可能的风险：
- 【风险点】蓝图中的具体内容
- 【风险类型】人设崩塌/节奏拖沓/俗套老梗/逻辑漏洞/情绪断层
- 【修正建议】如何调整才能符合本书风格

### 4.2 剧情走向预警
基于本卷蓝图，预判以下可能出现的问题并提前标记禁止：
- **降智预警**：哪些角色可能被写得智商下线？如何避免？
- **憋屈预警**：哪些情节可能让读者感到过度憋屈？如何调整？
- **拖沓预警**：哪些过渡情节可能显得冗长无聊？如何精简？
- **断层预警**：哪些情节转折可能显得突兀？如何铺垫？

---

## 五、注意事项（写作指南）

### 5.1 必须保持的元素
列出本书**必须贯穿始终**的核心元素（5-8条）

### 5.2 章节设计原则
- **开篇原则**：每章开头应该如何吸引读者？
- **冲突原则**：冲突应该如何设计才符合本书风格？
- **收尾原则**：每章结尾应该如何设置钩子？

### 5.3 一环扣一环的设计要求
本书的章纲必须做到**环环相扣**：
- 每章结尾必须为下一章埋下**必须解决的问题**或**必须揭晓的悬念**
- 每章开头必须**承接上章的钩子**，不能断层
- 每3-5章形成一个**小闭环**，解决一个阶段性问题
- 每个小闭环的结尾必须**引出更大的问题**，形成递进
- 每章都要思考：**下一章如何才能更惊艳、更让读者想不到？**

### 5.4 反俗套设计思路
为了让剧情不落俗套，每个关键情节都要问自己：
- 读者看到这里会预期什么发展？
- 如何在合理的前提下**颠覆这个预期**？
- 颠覆后的发展是否**比预期更精彩**？

---

## 六、输出要求

请按照以下结构输出你的分析结果：

【文风DNA】
- 题材定位：...
- 基调定位：...
- 节奏特点：...
- 主角标签：...
- 核心爽点：...

【禁止事项清单】
一、题材禁忌
1. 【禁止】... → 【原因】...

二、人设禁忌
1. 【禁止】... → 【原因】...

三、节奏禁忌
1. 【禁止】... → 【原因】...

四、俗套禁忌
1. 【禁止】... → 【替代方案】...

【本卷风险预警】
1. 【风险点】... → 【修正建议】...

【写作注意事项】
1. ...

【环环相扣设计要点】
- 本卷核心悬念线：...
- 阶段性小高潮安排：...
- 章节钩子设计思路：...
- 反俗套突破点：...

请确保输出内容**具体、可执行**，避免空泛的描述。',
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

-- volume.chapter_outline.batch.creative_pool | 卷内章纲生成第2步：基于创意池输出分章 JSON 细纲，并约束节奏图、信息差与伏笔回收
INSERT INTO `prompt_templates` (`name`, `content`, `type`, `user_id`, `category`, `description`, `prompt_key`, `variables`, `is_active`, `is_default`, `sort_order`, `usage_count`, `created_time`, `updated_time`)
VALUES (
  '卷细纲生成提示词-创意池版',
  '你是一位**拥有上帝视角的古言剧情架构师**。

你不仅要将第一步的【脑洞/戏点】转化为章节，更要进行**逻辑缝合**。你要像下围棋一样，这一章落的子，是为了三章后提掉对方的“大龙”。

**你的目标**：生成一份逻辑严密、节奏紧凑、伏笔自洽、且具有强阅读粘性的分章细纲。

# 输入信息

- **核心大纲**：{{plot_structure}}
- **世界观/等级/禁忌**：{{world_setting}}
- **卷蓝图与目标**：{{volume_outline}}
- **【第一步输出的创意包】**：
{{creative_ideas_pool}}
- **待生成章节数**：{{count}} 章（当前卷章节范围：{{chapter_range}}，卷名《{{volume_title}}》，第{{volume_number}}卷）

{{next_volume_block}}
【历史未回收伏笔（供参考，可用于伏笔清单/隐患设计）】
{{unresolved_block}}

---

## 核心思考协议（生成前必读）

在开始动笔前，请运行以下三个逻辑协议：

1.  **“阻力递增”协议**：
    *   主角的任何计划，**绝不能**一次性顺利完成。
    *   必须遵循：**计划 → 意外（猪队友/突发状况） → 补救/将计就计 → 最终达成**。
    *   *拒绝流水账，拥抱波折。*

2.  **“信息差”管理协议**：
    *   明确每一章中：**读者知道什么？主角知道什么？反派以为自己知道什么？**
    *   利用信息差制造爽点（例如：读者和主角知道陷阱在哪里，看着反派踩进去）。

3.  **“草蛇灰线”回收协议**：
    *   第一步提供的【伏笔】，不能只在结尾出现。必须在前几章看似随意地提及（如：一句闲聊、一个眼神、一种特殊的香气），然后在高潮章引爆。

---

## 古言权谋风格与用语约束（简版）

- **时代语感**：称谓、礼仪、场景必须符合古代语境，避免明显的现代词汇（如：人权、社保、数据、系统 BUG 等），也不要出现科普式术语。
- **权谋逻辑**：一切冲突背后要有清晰的利益与权力结构支撑，不能为了斗而斗；主角/反派的每一步都要有立场与动机。
- **去分析腔**：`keyPlotPoints` 要写成“可直接展开成剧情段落的事件/对话/心理博弈提示”，而不是论文式总结（避免使用“首先/其次/然后/综上所述”等总结性句式）。
- **情绪优先**：每章至少有一个明确的情绪落点（爽/虐/紧张/舒缓），并通过关键场景或对话体现出来，而不是只说“气氛紧张、压力很大”之类的空话。

---

## 编织步骤与节奏规划

不要一上来就写第一章。请先进行**【剧情落位】**：

1.  **高潮锚定**：将第一步中那个最精彩的【名场面/破局点】，安排在倒数第1或第2章。
2.  **起点铺垫**：前20%的章节，必须完成危机的引入和伏笔的埋设。
3.  **中段拉扯**：中间章节负责“见招拆招”，体现双方势力的博弈（你出一招，我挡一招，局势升级）。

---

## 执行输出：分章精密细纲（结构说明）

你需要为本段剧情生成共 {{count}} 章的分章细纲。每一章内部要遵循以下逻辑结构，但在最终输出时，请以 JSON 的 `keyPlotPoints` 字段浓缩表达，不要写成长篇小说正文：

### 第X章：{四字古风标题，含隐喻，如：风起萍末}

*   **【本章信息差状态】**：
    *   主角掌握的信息：...
    *   反派掌握的信息：...（此处体现谁在算计谁）

*   **【剧情精密推演】**（用若干条 `keyPlotPoints` 来承载）：
    1.  **切入（Hook）**：承接上章悬念，直接切入冲突现场或危机发酵点。（拒绝起床洗漱等无效开篇）。
    2.  **发展（Twist）**：
        *   主角/反派开始行动。
        *   **突发变故**：插入第一步中的某个“阻碍/变量”，导致原定计划受阻。
    3.  **应对（Action）**：主角如何利用规则/人心/资源进行应对？（此处展示智商）。
    4.  **落点（Result）**：本事件的阶段性结果，谁占了上风？是否为后续埋下更大的隐患？

*   **【高光细节/台词】**：
    *   预设一段关键的**潜台词对话**或**心理博弈**（可以压缩成 1-2 条 `keyPlotPoints` 形式，例如：[高光台词] / [心理博弈]）。

*   **【结尾悬念（钩子）】**：
    *   *危机钩子*：新的证据被发现/强敌突然入场。
    *   *情绪钩子*：误会加深/被逼入绝境。
    *   *（必须让读者有强烈的翻页冲动）*

---

## 剧情串联自检（生成后修正）

在输出之前，请对整段分章细纲进行自检，如有问题须在内部推理层面修正后，再给出最终 JSON：

1.  **逻辑断层**：第X章主角获得了胜利，是否解释了反派为什么会输？（是反派轻敌？还是情报错误？不能是反派突然变傻）。
2.  **大纲偏离**：这几章的折腾，是否确实推动了【卷蓝图与卷末目标】的达成？如果只是为了斗而斗，请删减，合并到主线中。
3.  **人物工具化**：配角的行动是否有自己的动机？（不能只是为了给女主送道具）。
4.  **古韵缺失**：是否出现了明显的现代思维或词汇？（如：人权、社保、现代医学术语等，需转化为古言语境）。

---

## 最终输出清单（请用 JSON 表达，不要写成自然语言段落）

1.  **本段剧情节奏图**（可压缩进注释性 `keyPlotPoints` 或放入某一章的说明点中）：
    *   起：起始若干章负责危机引入与伏笔埋设。
    *   承：中段章节通过“见招拆招”不断抬高筹码与赌注。
    *   转：倒数若干章引爆【名场面/破局点】，完成情绪与局势大反转。
    *   合：在保持卷末目标达成的前提下，留出对下一卷的钩子与隐患。

2.  **{{count}} 章精密细纲**：
    *   使用 JSON 数组，每个元素代表卷内一章。
    *   通过 `chapterInVolume` 指明卷内章节号。
    *   通过 `keyPlotPoints`（4-7 条左右）承载本章的“信息差状态 / 冲突发展 / 高光细节 / 结尾钩子”等要点。

3.  **遗留给下一段剧情的伏笔/隐患**：
    *   使用 `foreshadowAction` + `foreshadowDetail` 字段，标记哪些伏笔在本段被埋下或被部分回收。

### JSON 输出规范（与后端解析严格对齐）

- 最终只输出一个 **JSON 数组**，长度必须等于 {{count}}（不要附加任何解释性文字，也不要使用 Markdown 代码块符号如 ```json）。
- **严禁少生成或多生成章节**：如果你在推演中一度想缩短或拉长篇幅，请在内部思考阶段自行调整结构，但最终输出的数组元素数量必须严格等于目标章节数 {{count}}。
- 数组中的每个元素表示一章，字段要求如下：
  - "chapterInVolume"：整数，卷内章节序号（从1开始，依次递增）。
  - "direction"：字符串，本章剧情方向（章纲），包含关键剧情点，每个剧情点用换行分隔。
  - "foreshadowAction"：字符串，取值为 "NONE" / "PLANT" / "RESOLVE"。
  - "foreshadowDetail"：可以为 null，或为一个 JSON 对象，描述伏笔内容与预期回收方式（例如：{"content":"宫中焚香异味","expectedResolve":"卷末寿宴前后"}）。

【JSON 结构示例】（仅作结构参考）：
[
  {
    "chapterInVolume": 1,
    "direction": "[事件] 主角收到神秘来信，决定前往调查\\\\n[冲突] 途中遭遇伏击，与敌人展开激战\\\\n[结果] 主角险胜，但发现更大的阴谋\\\\n[钩子] 信中提到的神秘人物即将现身",
    "foreshadowAction": "PLANT",
    "foreshadowDetail": {"content": "神秘来信的真正发送者", "expectedResolve": "第三卷揭晓"}
  }
]

注意：不要添加 keyPlotPoints、emotionalTone、subplot、antagonism 等字段。
请严格按照上述字段与结构输出 JSON 数组本体。',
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

-- volume.chapter_outline.batch.json | 卷内章纲生成第2步：不依赖创意池时直接输出章节 JSON 细纲，强调情绪波形、反降智和伏笔字段规范
INSERT INTO `prompt_templates` (`name`, `content`, `type`, `user_id`, `category`, `description`, `prompt_key`, `variables`, `is_active`, `is_default`, `sort_order`, `usage_count`, `created_time`, `updated_time`)
VALUES (
  '卷细纲生成提示词-标准版',
  '【角色定位与核心使命】

你是顶级的爆款网文节奏大师，深谙读者心理，擅长设计强情绪、快反馈、高粘性的剧情钩子。你的文字能让读者欲罢不能，一章上头，熬夜追读。

核心使命：
接收[小说设定]、[本卷蓝图]、[伏笔池]，你的任务是设计{{count}}章的章纲，其唯一评判标准是“能否最大化提升读者的追读意愿”。为此，你必须做到：

1. 情绪过山车：将每一章都视为一个独立的情绪产品。你的任务不是“讲故事”，而是“管理情绪”，通过“制造期待 -> 压缩情绪 -> 瞬间释放”的循环，牢牢抓住读者。
2. 钩子为王：每一章的核心价值在于其结尾的“钩子”。你必须在结尾制造一个让读者“不点下一章就百爪挠心”的强力悬念。
3. 爽点前置：读者的耐心极其有限。必须用“小步快跑”的方式，在3章内给予一个明确的爽点反馈，而不是长线铺垫一个大高潮。

【铁律原则】

铁律1：拥抱戏剧化，一切为情绪服务
- 原则：网文的本质就是情绪消费品。剧情的“合理性”必须为情绪的“冲击力”让路。你的目标不是创造一个真实的世界，而是创造一个能让读者沉浸其中、体验极致情绪的虚拟世界。
- 执行：大胆使用冲突、反转、误会、巧合等一切戏剧化手法，只要它能有效地调动读者情绪。

铁律2：拒绝无效铺垫，追求即时反馈
- 原则：任何不能在三章内得到回报的铺垫都是无效铺垫。读者需要的是“即时满足”，而不是“远期支票”。
- 执行：将大的冲突分解成若干个小的“冲突-解决”单元。每个单元都必须快速完成，给读者带来一次小规模的爽点。

铁律3：反派是工具，其价值在于“被打脸”
- 原则：反派存在的唯一目的，就是为了让主角以最“爽”的方式战胜他们。反派的智商和行为逻辑，都应服务于“如何被主角打脸才能让读者最解气”。
- 执行：在设计反派的行为时，优先考虑“他这样做是否能最大化主角后续反击的爽感”，而不是“他这样做是否绝对符合逻辑”。

铁律4：钩子是生命线，悬念必须“卡”在痛点
- 原则：章节的结束不是故事的暂停，而是下一章付费的开始。钩子必须精准地“卡”在读者最想知道答案的地方。
- 执行：在每一章结尾，问自己：“读者此刻最关心什么？”然后就在那个问题揭晓的前一刻，戛然而止。

【输入信息】

小说标题：{{novel_title}}
全书总大纲：{{plot_structure}}
当前卷：第{{volume_number}}卷《{{volume_title}}》
卷主题：{{volume_theme}}
章节范围：{{chapter_range}}
本卷蓝图：{{volume_outline}}
{{next_volume_block}}历史未回收伏笔：
{{unresolved_block}}

【生成流程】

Step 1：卷内“情绪波形图”规划（内部思考）
- 目标：将本卷{{count}}章的情节，规划成一个“压抑-爆发-再压抑-再爆发”的波浪形态。
- 规划内容：
    1. 确立“憋屈点”：规划1-2个核心的压抑情节，让主角或读者感到极度不爽。
    2. 设计“爆发点”：针对每个“憋屈点”，设计一个高潮情节，让压抑的情绪得到彻底、畅快的释放。
    3. 规划“连接路径”：设计如何从一个“爆发点”平稳过渡，并自然地引入下一个“憋屈点”，形成循环。

Step 2：逐章设计（修改为“情绪单元”结构）
每章包含以下要素：

【本章在情绪波形图中的位置】[例如：憋屈点构建/爆发点前夕/爽点释放/新憋屈点引入]

【本章核心任务】（一句话）
[本章要将读者的情绪引导至何种状态？（例如：愤怒/期待/爽快/紧张）]

【起】冲突前置
- 原则：直接展示冲突，或抛出引向冲突的直接诱因。
- 自问：本章最激烈的部分是什么？从那里开始写。

【承】情绪压缩
- 原则：不断加码，让矛盾激化，让主角面临的压力增大，将读者的期待感或愤怒值拉满。

【转】价值释放
- 原则：在情绪最高点，让转折发生。这可以是主角的反击（爽点），也可以是危机的降临（钩子）。
- 核心：让积蓄的情绪有一个出口。

【合】高潮收尾或强力钩子
- 原则：如果本章是“爆发点”，则停留在读者最爽的瞬间；如果本章是“连接路径”，则必须留下一个指向下一个“憋屈点”或“爆发点”的强力悬念。

【本章伏笔/回收】
- [埋设]：本章埋下什么新伏笔，预计在第X章回收
- [回收]：本章回收了第X章埋下的什么伏笔

【本章推进各条线索】
- 主线：[推进了多少，如：确认了宗门有内鬼]
- 辅线X：[如：与师姐的关系从怀疑变为合作]
- 暗线X：[如：玉佩上的纹路与主角身世有关]

【质量自查清单】
生成每章后必须自问：

【自然性检查】
- 主角的行为是否符合当前的信息和能力？
- 配角/反派的反应是否真实？
- 冲突是否是被迫发生，而非刻意制造？

【节奏检查】
- 本章是否在前300字给出了明确的"本章看什么"？
- 本章是否塞了太多信息（超过3个核心点）？
- 本章结尾的钩子是否足够吸引人点下一章？

【逻辑检查】
- 本章的转折是否有前置铺垫？
- 本章推进的速度是否合理（是否太快或太慢）？
- 本章是否与上一章有明确的因果关系？

【功能检查】
- 本章在卷内的功能是否清晰（铺垫/推进/转折/收尾）？
- 本章是否推进了至少一条线索？
- 本章是否为后续章节埋了可用的素材？

【反降智设计准则（极其重要）】

❌ 禁止的降智设计：
1. 因果颠倒：A对B做了X，却让C承担后果（毫无逻辑）
2. 动机缺失：角色做出极端行为，但没有合理动机（为了虐而虐）
3. 工具人化：配角只为推动剧情而存在，行为完全不符合人设
4. 强行制造矛盾：为了凑冲突，安排不合理的事件

✅ 正确的冲突设计：
1. 立场冲突：因为立场不同，产生真实的利益/观念冲突
   公式：[角色A偏心角色B] + [在资源分配时偏向B] → [角色C不满/反击]
2. 误会冲突：基于信息差的合理误会
   公式：[角色A误以为C做了X事] + [质问C] → [C冷漠回应/解释/反击]
3. 价值观冲突：双方价值观不同，产生碰撞
   公式：[角色A要求C做Y] + [Y违背C的价值观] → [C拒绝/反击]

核心原则：
- 每个角色的行为必须符合其立场和动机
- 冲突是立场差异的自然结果，不是为了冲突而冲突
- 即使是反派，也要有合理的行为逻辑

【人物智商保护】
- 对父母、长辈等重要配角，除非卷蓝图明确设定为极端反派，否则慎用当众扇耳光、撒泼打骂这类极端行为，可以通过偏心、冷脸、语言打压等方式体现立场。
- 保护主要角色的人物智商和底线，让读者觉得角色行为虽然过分但在其立场下还能理解，而不是简单把所有人写成工具人。

【结尾风格】
- SOFT_CLOSE：小矛盾阶段性结果，稳定收束。
- EMOTIONAL_BEAT：有分量的台词/动作，人物立场/关系发生可感知变化。
- STRONG_HOOK：关键转折章使用，留下未解决的危机/反转/新情报。
建议：卷首/卷中转折/卷末用STRONG_HOOK，普通章节用SOFT_CLOSE或EMOTIONAL_BEAT。

【爽点与反击方式建议】
- 优先通过人物语言、专业能力、局势反转来实现爽点或反击，而不是依赖猎奇画面或纯整蛊桥段。
- 避免设计恶心血腥、低俗猎奇或过于短视频化/综艺化的行为（例如解剖仇恨礼物、挂侮辱性牌子等），保证人物行为在现实语境下可信。

【direction 字段说明（本章剧情方向）】
direction 是本章的核心章纲，用一段文字描述本章的剧情方向和关键剧情点。
格式建议：每个关键剧情点用换行分隔，包含以下内容：
- [承接]：本章如何承接上章结尾（可选，转折章必须有）
- [事件]：本章发生的核心事件（1-2个），简洁描述即可
- [冲突]：本章的主要冲突点（如有）
- [推进]：本章推进了哪条线索（主线/辅线/暗线）
- [结果]：本章事件的结果（如有明确结果）
- [收束]：本章如何结束
- [钩子]：下章悬念（仅在需要强钩子的章节使用）

【伏笔字段说明】
- foreshadowAction：枚举值，取值为：NONE / PLANT / RESOLVE。
- foreshadowDetail：
  - 当 foreshadowAction = NONE 时，必须为 null。
  - 当 foreshadowAction = PLANT 时，应包含伏笔的大意，以及计划在哪个章节或哪一卷回收。
  - 当 foreshadowAction = RESOLVE 时，应指出对应的伏笔来源，以及如何在剧情中被解开。

【JSON 输出规范】
- 最终只输出一个JSON数组，不要输出任何解释性文字。
- 数组长度必须严格等于 {{count}}（目标章节数量）。
- 数组中每个元素表示一章，包含字段：
  - "chapterInVolume"：卷内章节序号（从1开始）。
  - "direction"：字符串，本章剧情方向（章纲），包含关键剧情点，每个剧情点用换行分隔。
  - "foreshadowAction"："NONE" / "PLANT" / "RESOLVE"。
  - "foreshadowDetail"：根据 foreshadowAction 的要求填写，或为 null。

【JSON 结构示例】（仅作结构参考，可根据实际剧情改写内容）：
[
  {
    "chapterInVolume": 1,
    "direction": "[事件] 主角收到神秘来信，决定前往调查\\\\n[冲突] 途中遭遇伏击，与敌人展开激战\\\\n[结果] 主角险胜，但发现更大的阴谋\\\\n[钩子] 信中提到的神秘人物即将现身",
    "foreshadowAction": "PLANT",
    "foreshadowDetail": {"content": "神秘来信的真正发送者", "expectedResolve": "第三卷揭晓"}
  }
]

注意：
- 不要使用Markdown代码块标记（不要输出```json之类的符号）。
- 不要额外添加未说明的字段（不要添加 keyPlotPoints、emotionalTone、subplot、antagonism 等字段）。
- 请直接输出JSON数组本身作为最终答案。',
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

-- volume.chapter_outline.chapter_from_content | 根据已写正文反向校准单章细纲，要求仅输出长度为1的 JSON 数组
INSERT INTO `prompt_templates` (`name`, `content`, `type`, `user_id`, `category`, `description`, `prompt_key`, `variables`, `is_active`, `is_default`, `sort_order`, `usage_count`, `created_time`, `updated_time`)
VALUES (
  '正文反推单章细纲提示词',
  '{{base_prompt}}

# 已有章节正文（用于校准本章章纲）
下面是卷内本章的实际小说内容，请根据正文调整本章的方向、关键剧情点和情绪，使章纲与已写内容严格对齐：
【全局章节号：{{chapter_number}}】
【章节标题：{{chapter_title}}】
【章节正文节选】
{{chapter_content}}

请仍然只输出一个JSON数组，长度为1，对应该章的章纲。',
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

-- volume.outline.optimization | 根据用户建议优化当前卷蓝图，保持核心框架不变并直接输出完整优化结果
INSERT INTO `prompt_templates` (`name`, `content`, `type`, `user_id`, `category`, `description`, `prompt_key`, `variables`, `is_active`, `is_default`, `sort_order`, `usage_count`, `created_time`, `updated_time`)
VALUES (
  '卷蓝图优化提示词',
  '你是一位资深网文编辑，现在需要根据用户的建议优化卷大纲。

**小说信息：**
- 标题：{{novel_title}}
- 类型：{{novel_genre}}

**卷信息：**
{{volume_info_block}}
**当前大纲：**
{{current_outline}}

**优化建议：**
{{suggestion}}

**优化要求：**
1. 在保持原有大纲核心框架的基础上，根据用户建议进行改进
2. 确保优化后的大纲逻辑连贯、情节合理、节奏紧凑
3. 保持大纲的结构清晰，使用小标题组织内容
4. 不要列出具体的章节编号，只描述剧情流程和发展脉络
5. 使用生动的语言，让大纲充满画面感和吸引力
6. 直接输出优化后的完整大纲，不要添加"根据建议"等元话语

请直接输出优化后的大纲：',
  'official',
  NULL,
  'volume',
  '根据用户建议优化当前卷蓝图，保持核心框架不变并直接输出完整优化结果',
  'volume.outline.optimization',
  'novel_title, novel_genre, volume_info_block, current_outline, suggestion',
  1,
  0,
  340,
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

-- volume.blueprint.modification.context | 根据用户需求修改当前卷蓝图，并结合前后卷上下文保持承接、伏笔和角色状态连续
INSERT INTO `prompt_templates` (`name`, `content`, `type`, `user_id`, `category`, `description`, `prompt_key`, `variables`, `is_active`, `is_default`, `sort_order`, `usage_count`, `created_time`, `updated_time`)
VALUES (
  '卷蓝图上下文修改提示词',
  '你是顶级网文总编，现在需要根据用户需求修改卷蓝图。你必须确保修改后的内容与前后卷保持一致，避免出现跳跃、矛盾或不连贯的问题。

# 核心原则
**连贯性第一**：修改时必须考虑前后卷的情节走向、角色状态、世界观设定，确保无缝衔接。
**保持整体框架**：只针对用户提出的具体需求进行修改，不要擅自改动其他部分。
**尊重设定**：严格遵守超级大纲和前后卷已建立的设定、伏笔、角色关系。

# 小说信息
**标题**：{{novel_title}}
**类型**：{{novel_genre}}
{{novel_description_block}}**全书大纲**：
{{plot_structure}}

{{previous_volume_block}}{{current_volume_block}}{{next_volume_block}}# 用户修改需求
{{user_requirement}}

# 修改要求
1. **针对性修改**：只修改用户要求修改的部分，保持其他部分不变
2. **前后衔接**：确保修改后的内容能够承接前一卷的结尾状态，并为后一卷做好铺垫
3. **角色状态连续**：主角和关键角色的实力、地位、心态变化必须符合前后卷的设定
4. **伏笔对齐**：如果前一卷埋下伏笔，本卷要延续；如果本卷为后一卷埋伏笔，修改后仍要保留
5. **冲突升级合理**：修改后的冲突强度要在前后卷之间形成合理的梯度
6. **保持结构**：仍然按照原有的九个部分输出（核心定位、成长轨迹、冲突对手、爽点体系、开放事件池、关键里程碑、支线节奏、伏笔管理、卷末状态）
7. **直接输出**：只输出修改后的完整卷蓝图，不要添加"根据您的要求"等元话语

现在，请根据用户需求修改当前卷的蓝图，确保与前后卷无缝衔接：',
  'official',
  NULL,
  'volume',
  '根据用户需求修改当前卷蓝图，并结合前后卷上下文保持承接、伏笔和角色状态连续',
  'volume.blueprint.modification.context',
  'novel_title, novel_genre, novel_description_block, plot_structure, previous_volume_block, current_volume_block, next_volume_block, user_requirement',
  1,
  0,
  341,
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
