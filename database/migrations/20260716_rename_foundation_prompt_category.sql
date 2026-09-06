-- Unify the four creation-foundation prompts under a single Chinese category.
UPDATE prompt_templates
SET
  category = CASE prompt_key
    WHEN 'foundation.world.v1' THEN '创作设定·世界观'
    WHEN 'foundation.characters.v1' THEN '创作设定·角色档案'
    WHEN 'foundation.satisfaction.v1' THEN '创作设定·爽点体系'
    WHEN 'volume.current_blueprint.v2' THEN '创作设定·第一卷蓝图'
    ELSE category
  END,
  name = CASE prompt_key
    WHEN 'foundation.world.v1' THEN '【创作设定】世界观'
    WHEN 'foundation.characters.v1' THEN '【创作设定】第一卷角色档案'
    WHEN 'foundation.satisfaction.v1' THEN '【创作设定】爽点体系'
    WHEN 'volume.current_blueprint.v2' THEN '【创作设定】第一卷蓝图'
    ELSE name
  END,
  description = CASE prompt_key
    WHEN 'foundation.world.v1' THEN '第 1 步：生成可长期复用的世界观规则与边界。'
    WHEN 'foundation.characters.v1' THEN '第 2 步：基于世界观生成第一卷核心角色的十维档案。'
    WHEN 'foundation.satisfaction.v1' THEN '第 3 步：基于世界观和角色档案生成爽点与情绪兑现节奏。'
    WHEN 'volume.current_blueprint.v2' THEN '第 4 步：汇总前三项设定，生成可直接用于章纲和正文的第一卷蓝图。'
    ELSE description
  END,
  sort_order = CASE prompt_key
    WHEN 'foundation.world.v1' THEN 610
    WHEN 'foundation.characters.v1' THEN 620
    WHEN 'foundation.satisfaction.v1' THEN 630
    WHEN 'volume.current_blueprint.v2' THEN 640
    ELSE sort_order
  END,
  updated_time = NOW()
WHERE prompt_key IN (
  'foundation.world.v1',
  'foundation.characters.v1',
  'foundation.satisfaction.v1',
  'volume.current_blueprint.v2'
);
