INSERT INTO prompt_templates
  (name, content, type, user_id, category, description, prompt_key, variables, is_active, is_default, sort_order, usage_count, created_time, updated_time)
VALUES
(
  '【卷内细纲】黄金三章开篇提醒',
  '黄金三章开篇设计提醒\n\n必须优先把开篇设计成能立刻建立阅读期待的黄金三章。全书大纲和卷蓝图是方向、边界和长期承诺，不是前三章必须逐条照搬的事件清单。不要把卷级事件从第一章开始机械展开，更不能为了追赶卷蓝图而跳过世界、人物处境、主角动机和核心悬念的自然建立。\n\n请在不改变作品核心设定、主线方向和已有事实的前提下，自主构思一个更巧妙、更有画面感的开局。世界观、规则、人物关系和主角能力应通过当下冲突、行动、代价、异常或互动逐步显露，不要用说明书式交代、人物名单堆砌或大段背景介绍代替剧情。\n\n第一章：必须尽快把读者带入一个具体且有张力的场面。清楚呈现主角眼下的困境、欲望、异常优势或马上要付出的代价中的至少一项，并抛出一个值得追读的问题。章末必须留下会迫使主角行动的钩子。\n\n第二章：承接第一章后果，让主角主动做出选择。通过一次具体冲突、试探、交易、误判、危机或反常发现，自然补足读者此刻最需要知道的少量设定。矛盾必须升级，不能只是解释第一章。\n\n第三章：给出一次小兑现、小反转或关键发现，让读者确认这本书的核心玩法值得继续看；同时把更大的目标、敌意、代价或未知推到台前，留下强于第一章的后续期待。只建立长期承诺，不要提前解决本卷核心矛盾或消耗后续高潮。\n\n若本次是对前三章中部分章节的重新生成，必须严格承接未重生成的前置章节事实，不得为了套用黄金三章结构而改写已确定的起点、人物关系或已发生事件。\n\n仍须严格遵守主提示词规定的 JSON 输出格式、章节数量和字段要求。只输出细纲结果，不要解释黄金三章设计过程。',
  'official', NULL, 'volume',
  '当本批细纲覆盖卷内前三章时，要求先设计有钩子、有递进、有期待感的开篇，而非机械拆解卷蓝图事件。',
  'volume.chapter_outline.opening_three.v1',
  '', 1, 1, 145, 0, NOW(), NOW()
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
