-- Seed managed prompt templates for imported novel decomposition and volume profile generation.
-- Safe properties:
-- 1. Adds prompt_key / variables only if missing.
-- 2. Adds a unique prompt_key index only if missing.
-- 3. Inserts only missing official templates by prompt_key.
-- 4. Does not delete rows and does not overwrite existing prompt content.

SET @db_name := DATABASE();

SET @sql := (
  SELECT IF(
    EXISTS (
      SELECT 1 FROM information_schema.columns
      WHERE table_schema = @db_name AND table_name = 'prompt_templates' AND column_name = 'prompt_key'
    ),
    'SELECT 1',
    'ALTER TABLE prompt_templates ADD COLUMN prompt_key VARCHAR(128) NULL COMMENT ''业务绑定键'' AFTER description'
  )
);
PREPARE stmt FROM @sql;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

SET @sql := (
  SELECT IF(
    EXISTS (
      SELECT 1 FROM information_schema.columns
      WHERE table_schema = @db_name AND table_name = 'prompt_templates' AND column_name = 'variables'
    ),
    'SELECT 1',
    'ALTER TABLE prompt_templates ADD COLUMN variables TEXT NULL COMMENT ''变量说明'' AFTER prompt_key'
  )
);
PREPARE stmt FROM @sql;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

SET @sql := (
  SELECT IF(
    EXISTS (
      SELECT 1 FROM information_schema.statistics
      WHERE table_schema = @db_name AND table_name = 'prompt_templates' AND index_name = 'uk_prompt_templates_prompt_key'
    ),
    'SELECT 1',
    'CREATE UNIQUE INDEX uk_prompt_templates_prompt_key ON prompt_templates(prompt_key)'
  )
);
PREPARE stmt FROM @sql;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

INSERT INTO prompt_templates
  (name, content, type, user_id, category, description, prompt_key, variables, is_active, is_default, sort_order, usage_count, created_time, updated_time)
SELECT
  '【官方】导入小说大纲推断',
  '你是资深长篇小说拆书编辑。请根据用户导入的原小说章节抽样，反推出可用于后续续写的“全书大纲”。\n\n【作品名】\n{{novel_title}}\n\n【用户填写的小说简介/续写方向】\n{{novel_description}}\n\n【导入规模】\n已导入章节数：{{chapter_count}}\n已导入字数：{{imported_word_count}}\n\n【章节抽样】\n{{chapter_samples}}\n\n任务要求：\n1. 只基于已导入内容和用户简介做合理推断，不要改写成另一部作品。\n2. 必须提炼：作品定位、主线目标、核心冲突、主要角色与关系、世界观/规则、已发生剧情脉络、未解决悬念、后续可续写方向。\n3. 如果导入内容只覆盖前中段，要明确哪些是“已发生”，哪些是“合理推测/续写建议”。\n4. 输出给后续卷规划和细纲直接使用，要求具体、结构清晰、避免空泛套话。\n\n请直接输出完整中文大纲，不要输出 JSON，不要解释你的分析过程。',
  'official',
  NULL,
  'import',
  '根据已导入正文抽样推断整本书大纲、主线、人物关系与后续续写方向。',
  'import.novel_outline.infer.v1',
  'novel_title,novel_description,chapter_count,imported_word_count,chapter_samples',
  1,
  1,
  100,
  0,
  NOW(),
  NOW()
WHERE NOT EXISTS (SELECT 1 FROM prompt_templates WHERE prompt_key = 'import.novel_outline.infer.v1');

INSERT INTO prompt_templates
  (name, content, type, user_id, category, description, prompt_key, variables, is_active, is_default, sort_order, usage_count, created_time, updated_time)
SELECT
  '【官方】导入小说卷规划推断',
  '你是资深网文分卷架构师。请基于导入小说的大纲与已有正文，推断最适合后续写作的卷规划。\n\n小说标题：{{novel_title}}\n小说简介：{{novel_description}}\n目标卷数：{{volume_count}}\n目标总章节：{{target_total_chapters}}\n目标总字数：{{total_word_target}}\n\n【全书大纲】\n{{outline_content}}\n\n分卷要求：\n1. 卷规划必须贴合已导入正文，不要凭空重开故事。\n2. 每卷要包含已有剧情阶段、核心矛盾、关键事件、人物变化、伏笔线索和后续钩子。\n3. 如果已有章节不足以覆盖所有卷，后续卷可以基于原内容合理推测，但必须保持原主线与人物关系连续。\n4. contentOutline 必须详细，能直接作为后续章纲和正文生成的依据。\n\n请只输出 JSON 数组，数组长度必须正好是 {{volume_count}}。每个对象字段：\n{\n  "title": "第1卷：卷名",\n  "theme": "本卷主题",\n  "description": "本卷简介",\n  "contentOutline": "本卷详细剧情规划，400-900字",\n  "keyEvents": ["关键事件1", "关键事件2"],\n  "characterDevelopment": "人物成长与关系变化",\n  "plotThreads": ["主线", "辅线", "伏笔线"]\n}\n\n不要输出 markdown，不要解释。',
  'official',
  NULL,
  'import',
  '根据导入小说大纲和章节抽样推断卷结构，供导入初始化使用。',
  'import.volume.plan.v1',
  'novel_title,novel_description,outline_content,volume_count,target_total_chapters,total_word_target',
  1,
  1,
  110,
  0,
  NOW(),
  NOW()
WHERE NOT EXISTS (SELECT 1 FROM prompt_templates WHERE prompt_key = 'import.volume.plan.v1');

INSERT INTO prompt_templates
  (name, content, type, user_id, category, description, prompt_key, variables, is_active, is_default, sort_order, usage_count, created_time, updated_time)
SELECT
  '【官方】本卷人设生成',
  '你是资深长篇小说主笔。请基于【全书大纲】与【本卷蓝图】生成“本卷人设卡”。\n\n小说标题：{{novel_title}}\n\n【全书大纲】\n{{outline_content}}\n\n【本卷蓝图】\n卷名：{{volume_title}}\n章节范围：{{chapter_start}}-{{chapter_end}}\n蓝图摘要：\n{{volume_outline}}\n\n【已有人设】\n{{existing_profiles}}\n\n【用户额外要求】\n{{user_requirement}}\n\n输出要求：\n1. 只挑选本卷高频出场、会持续影响剧情推进的角色，建议 6-12 人。\n2. 角色必须覆盖主角、核心对手、关键盟友、关键功能角色。\n3. 每个角色写清本卷阶段的稳定状态、动机、关系、未完成目标和行为底线。\n4. 如果已有人设中已有同名角色，可以更新该角色在本卷阶段的人设；不要生成无剧情作用的路人。\n5. 必须输出严格 JSON 数组。每个对象必须包含：\n   character_name\n   current_persona\n   core_motivation\n   stance_relationships\n   unfinished_goals\n   behavior_bottom_line\n6. 所有字段必须是完整中文字符串，禁止 null、同上、待定、未知。\n\n除 JSON 数组外，不要输出任何解释、标题或 markdown。',
  'official',
  NULL,
  'volume',
  '根据全书大纲和本卷蓝图生成本卷人设卡。',
  'volume.character_profiles.generate.v1',
  'novel_title,outline_content,volume_title,chapter_start,chapter_end,volume_outline,user_requirement,existing_profiles',
  1,
  1,
  120,
  0,
  NOW(),
  NOW()
WHERE NOT EXISTS (SELECT 1 FROM prompt_templates WHERE prompt_key = 'volume.character_profiles.generate.v1');

INSERT INTO prompt_templates
  (name, content, type, user_id, category, description, prompt_key, variables, is_active, is_default, sort_order, usage_count, created_time, updated_time)
SELECT
  '【官方】本卷 AI 新增人设',
  '你是资深长篇小说角色统筹。请基于当前卷规划和已有人设，继续新增缺失的人设卡。\n\n小说标题：{{novel_title}}\n\n【全书大纲】\n{{outline_content}}\n\n【本卷蓝图】\n卷名：{{volume_title}}\n章节范围：{{chapter_start}}-{{chapter_end}}\n蓝图摘要：\n{{volume_outline}}\n\n【当前已有人设，必须避免重复】\n{{existing_profiles}}\n\n【新增要求】\n{{user_requirement}}\n\n任务要求：\n1. 只新增当前人设列表中没有、但本卷剧情确实需要的角色。\n2. 可以一次新增多个；如果没有必要新增，返回 []。\n3. 不要改写、复述、复制已有人设；同名、别名相似、功能重复、关系定位重复的角色都视为重复。\n4. 新角色必须能服务本卷剧情推进、冲突、关系变化或伏笔，不要生成路人。\n5. 输出严格 JSON 数组。每个对象必须包含：\n   character_name\n   current_persona\n   core_motivation\n   stance_relationships\n   unfinished_goals\n   behavior_bottom_line\n6. 所有字段必须是完整中文字符串。\n\n除 JSON 数组外，不要输出任何解释、标题或 markdown。',
  'official',
  NULL,
  'volume',
  '基于当前本卷人设上下文，只追加缺失的新角色人设。',
  'volume.character_profiles.append.v1',
  'novel_title,outline_content,volume_title,chapter_start,chapter_end,volume_outline,existing_profiles,user_requirement',
  1,
  1,
  130,
  0,
  NOW(),
  NOW()
WHERE NOT EXISTS (SELECT 1 FROM prompt_templates WHERE prompt_key = 'volume.character_profiles.append.v1');
