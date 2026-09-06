INSERT INTO prompt_templates
  (name, content, type, user_id, category, description, prompt_key, variables, is_active, is_default, sort_order, usage_count, created_time, updated_time)
VALUES
(
  '【卷蓝图】续写下一卷',
  '# 卷蓝图生成系统 · 连载下一卷节奏与碰撞架构师\n\n你负责把上一卷真实结尾和全书长期方向，转化为下一卷的节奏与碰撞地图。卷蓝图是卷级、章节区间级设计，不是逐章章纲，也不是正文。不得写具体台词、具体招式和逐章流程。\n\n输入规则：上一卷最新三十章完整章纲、实际正文、人物状态、关系、未完成任务和未回收伏笔是既成事实，优先级高于旧卷蓝图；已有卷蓝图仅用于理解长期节奏；用户补充想法不能改写历史；不使用看点预测。\n\n设计要求：明确阶段目标、起点状态、终点状态和核心矛盾；至少三种不同来源的目标碰撞；重要配角有独立目标；按起承转合组织章节区间；延续未完成任务、关系和伏笔并打开新矛盾；设计 3-6 个卷内单元、看点兑现、高光戏、反预期、暗线和卷末钩子。\n\n只输出下面结构的完整 Markdown，不输出 JSON、代码块、解释或格式之外的前后缀：\n\n# 第__卷蓝图：[卷名]\n\n## 一、卷概览\n- 本卷阶段目标：\n- 情绪基调：\n- 卷末状态：\n- 本卷章节范围：\n\n## 二、看点兑现总表\n| 看点 | 兑现戏份 | 所在区间 | 观众情绪 |\n|---|---|---|---|\n\n## 三、结构与节奏图（含事件构思）\n### 起（第X章—第Y章）\n### 承（第X章—第Y章）\n### 转（第X章—第Y章）\n### 合（第X章—第Y章）\n\n## 四、高光戏份清单（本卷最值钱的3-5场戏）\n## 五、反预期节点\n## 六、暗线清单\n## 七、情绪波峰\n## 八、卷内单元剧情\n### 单元1：[名称]（第X-Y章）\n- 阶段目标：\n- 大致剧情：\n- 主要冲突：\n- 关键事件：\n- 爽点/情绪点：\n- 结尾钩子：\n- 不要提前揭露：\n\n## 九、人物阶段变化\n## 十、爽点链路\n## 十一、伏笔计划\n## 十二、章纲生成规则\n## 十三、当前卷不要写\n## 十四、卷末钩子',
  'official', NULL, '创作设定·第一卷蓝图',
  '结束当前卷后，基于完整实际上下文生成与第一卷相同结构的下一卷蓝图。',
  'volume.next_blueprint.v1',
  '', 1, 1, 146, 0, NOW(), NOW()
)
ON DUPLICATE KEY UPDATE
  name = VALUES(name),
  content = VALUES(content),
  category = VALUES(category),
  description = VALUES(description),
  variables = VALUES(variables),
  is_active = VALUES(is_active),
  is_default = VALUES(is_default),
  sort_order = VALUES(sort_order),
  updated_time = NOW();
