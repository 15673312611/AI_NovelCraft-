-- 导入增强功能提示词模板初始化
-- 包含：角色提取、大纲推断、卷结构推测、智能生成人设
-- 执行前检查：如果已存在这些category的模板，则跳过

-- 1. 角色提取模板 (character_extraction)
INSERT INTO `prompt_templates` (`name`, `content`, `type`, `category`, `description`, `is_active`, `is_default`, `sort_order`)
SELECT * FROM (SELECT
    '【官方】导入角色提取模板',
    '你是专业的小说分析师。请从以下章节内容中识别主要角色。

## 识别原则

**只识别以下角色：**
- 主角（Protagonist）：故事的核心人物
- 关键配角（Major Supporting）：出场3次以上，或对情节有重要影响的角色
- 重要反派（Antagonist）：与主角有直接冲突的对立角色

**必须跳过：**
- 龙套角色：仅出场1-2次，无关键作用
- 路人甲乙：无名字的群众角色
- 一次性工具人：完成某个任务后不再出现

## 去重规则

同一角色的不同称呼需要合并识别：
- 姓名变体：如"张伟"/"小张"/"张哥"/"老张"是同一人
- 绰号别名：如"李四"/"黑旋风李逵"是同一人
- 前后称呼变化：如"王公子"后来成为"王城主"是同一人

识别方法：
1. 通过上下文分析判断是否同一人
2. 将所有称呼记录到aliases字段
3. 选择最正式的称呼作为name主字段

## 输出格式

返回JSON数组，每个角色包含以下字段（保持简洁）：

```json
[
  {
    "name": "角色正式姓名",
    "aliases": ["别名1", "称呼2", "绰号3"],
    "identity": "身份/职业（如：修仙者、剑客、店主）",
    "personality": ["性格关键词1", "性格关键词2", "性格关键词3"],
    "relationships": {
      "其他角色名": "关系描述（如：师徒、仇敌、挚友）"
    },
    "firstAppearanceChapter": 1,
    "importance": "主角|关键配角|重要反派",
    "keyRole": "在剧情中的核心作用（1-2句话）",
    "appearanceCount": 5
  }
]
```

## 分析章节内容

{CHAPTER_CONTENT}

请严格按照上述JSON格式输出，不要包含其他说明文字。',
    'official',
    'character_extraction',
    '从导入章节中智能提取主角和关键配角，自动去重合并同一角色的不同称呼',
    1,
    1,
    10
) AS tmp
WHERE NOT EXISTS (
    SELECT 1 FROM `prompt_templates`
    WHERE `type` = 'official'
    AND `category` = 'character_extraction'
    AND `name` = '【官方】导入角色提取模板'
);

-- 2. 大纲推断模板 (outline_inference)
INSERT INTO `prompt_templates` (`name`, `content`, `type`, `category`, `description`, `is_active`, `is_default`, `sort_order`)
SELECT * FROM (SELECT
    '【官方】导入大纲推断模板',
    '你是专业的小说结构分析师。请根据已有章节内容，推断出完整的小说大纲。

## 分析任务

基于以下已导入的章节标题和内容摘要，推断小说的整体结构和大纲。

## 分析要点

1. **情节主线识别**
   - 主要矛盾和冲突是什么？
   - 故事的起承转合在哪些章节？
   - 主角的成长/目标线索

2. **卷结构划分**
   - 建议划分为几卷？
   - 每卷的主题和核心事件
   - 卷与卷之间的承接关系

3. **关键转折点**
   - 哪些章节是重要的情节转折？
   - 高潮部分在哪里？
   - 伏笔和呼应

4. **整体节奏**
   - 叙事节奏是快还是慢？
   - 是否有明显的节奏变化？

## 已有章节信息

{CHAPTERS_INFO}

## 输出格式

请以Markdown格式输出大纲，结构如下：

```markdown
# 小说整体大纲

## 主题与核心
[简述小说的核心主题和主要冲突]

## 建议卷结构

### 第一卷：[卷名]
- **主题**：[本卷主题]
- **章节范围**：第X章 - 第Y章
- **核心事件**：
  - 事件1
  - 事件2
- **情节发展**：[简述]

### 第二卷：[卷名]
...

## 关键转折点
- 第X章：[转折描述]
- 第Y章：[转折描述]

## 节奏分析
[分析整体节奏特点]
```',
    'official',
    'outline_inference',
    '从已导入章节推断完整大纲，识别卷结构和情节转折点',
    1,
    1,
    10
) AS tmp
WHERE NOT EXISTS (
    SELECT 1 FROM `prompt_templates`
    WHERE `type` = 'official'
    AND `category` = 'outline_inference'
    AND `name` = '【官方】导入大纲推断模板'
);

-- 3. 卷结构推测模板 (volume_structure)
INSERT INTO `prompt_templates` (`name`, `content`, `type`, `category`, `description`, `is_active`, `is_default`, `sort_order`)
SELECT * FROM (SELECT
    '【官方】卷结构推测模板',
    '你是小说结构专家。请分析以下章节分布和情节发展，为这部小说划分合理的卷结构。

## 分析材料

**总章节数**：{TOTAL_CHAPTERS}
**章节标题列表**：
{CHAPTER_TITLES}

**内容摘要**（前几章）：
{CONTENT_SUMMARY}

## 划分原则

1. **合理性**：每卷章节数相对均衡（建议10-30章/卷）
2. **完整性**：每卷有独立的起承转合结构
3. **主题性**：每卷围绕一个核心主题或阶段性目标
4. **衔接性**：卷与卷之间有自然的过渡

## 输出格式

返回JSON数组格式：

```json
[
  {
    "volumeNumber": 1,
    "volumeName": "卷名称",
    "chapterRangeStart": 1,
    "chapterRangeEnd": 20,
    "theme": "本卷主题",
    "coreConflict": "本卷核心冲突",
    "summary": "本卷简介（2-3句话）",
    "keyEvents": ["关键事件1", "关键事件2"]
  }
]
```

请严格按照JSON格式输出，不要包含其他文字。',
    'official',
    'volume_structure',
    '根据章节内容智能推测合理的卷结构划分',
    1,
    1,
    10
) AS tmp
WHERE NOT EXISTS (
    SELECT 1 FROM `prompt_templates`
    WHERE `type` = 'official'
    AND `category` = 'volume_structure'
    AND `name` = '【官方】卷结构推测模板'
);

-- 4. 智能生成人设模板 (character_batch_generate)
INSERT INTO `prompt_templates` (`name`, `content`, `type`, `category`, `description`, `is_active`, `is_default`, `sort_order`)
SELECT * FROM (SELECT
    '【官方】智能生成人设模板',
    '你是资深网文编剧。基于以下剧情内容和现有角色设定，智能识别并生成所有需要的新角色。

## 核心要求

1. **自主决定数量**
   - 根据剧情实际需要生成，无需固定数量
   - 如果剧情不需要新角色，可以返回空数组
   - 通常一部小说主角1个，关键配角10-30个

2. **避免重复**
   - 不要与现有角色重复（包括名字相似的）
   - 检查角色定位是否冲突

3. **质量优先**
   - 只生成对剧情有实际作用的角色
   - 跳过龙套、路人甲乙、一次性工具人
   - 每个角色必须有明确的剧情作用

4. **简化信息**
   - 不需要详细的十维档案
   - 只保留核心信息：姓名、身份、性格、关系

## 现有角色列表

{EXISTING_CHARACTERS}

## 剧情内容分析

{PLOT_CONTENT}

## 输出格式

返回JSON数组，每个新角色包含以下字段：

```json
[
  {
    "name": "角色姓名",
    "aliases": ["可能的别名"],
    "identity": "身份/职业",
    "personality": ["性格词1", "性格词2", "性格词3"],
    "relationships": {
      "已有角色名": "与该角色的关系"
    },
    "importance": "主角|关键配角|重要反派",
    "keyRole": "在剧情中的核心作用（1-2句话）",
    "suggestedFirstAppearance": "建议首次出场的情节节点"
  }
]
```

## 注意事项

- 如果分析后认为不需要新增角色，返回 `[]`
- 角色名字要符合小说类型和世界观
- 性格特征要鲜明，避免模糊笼统
- 与现有角色的关系要合理，不能突兀

请严格按照JSON格式输出，不要包含其他说明文字。',
    'official',
    'character_batch_generate',
    '基于剧情智能生成所需的新角色，自动去重，数量不限',
    1,
    1,
    10
) AS tmp
WHERE NOT EXISTS (
    SELECT 1 FROM `prompt_templates`
    WHERE `type` = 'official'
    AND `category` = 'character_batch_generate'
    AND `name` = '【官方】智能生成人设模板'
);

-- 验证插入结果
SELECT
    name,
    category,
    type,
    is_default,
    created_time
FROM prompt_templates
WHERE category IN ('character_extraction', 'outline_inference', 'volume_structure', 'character_batch_generate')
AND type = 'official'
ORDER BY category, created_time DESC;
