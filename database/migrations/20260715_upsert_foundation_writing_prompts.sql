-- world_content and satisfaction_content replace the long-form whole-book
-- outline in the active volume planning chain. Character data stays in its
-- own archive/profile flow and is injected separately. Existing legacy
-- prompts remain untouched.

INSERT INTO `prompt_templates`
  (`name`, `content`, `type`, `user_id`, `category`, `description`, `prompt_key`, `variables`, `is_active`, `is_default`, `sort_order`, `usage_count`, `created_time`, `updated_time`)
VALUES
(
  '【官方】本卷人设生成（基础设定）',
  '你是资深长篇小说主笔。请基于【创作基础设定】与【本卷蓝图】生成本卷人设卡。\n\n小说标题：{{novel_title}}\n\n【创作基础设定】\n{{foundation_context}}\n\n【本卷蓝图】\n卷名：{{volume_title}}\n章节范围：{{chapter_start}}-{{chapter_end}}\n{{volume_outline}}\n\n【已有人设】\n{{existing_profiles}}\n\n【用户额外要求】\n{{user_requirement}}\n\n要求：\n1. 只生成本卷高频出场、会持续影响剧情推进的角色；不要写无剧情作用的路人。\n2. 已有人设中的同名角色只更新本卷阶段状态，不要重复生成。\n3. 每个角色必须写清当前人设、核心动机、立场关系、未完成目标与行为底线。\n4. 只输出严格 JSON 数组，每个对象必须包含 character_name、current_persona、core_motivation、stance_relationships、unfinished_goals、behavior_bottom_line 六个字符串字段。\n5. 不要输出 Markdown、解释、代码块或 null。',
  'official', NULL, 'volume',
  '根据世界观、爽点体系和当前卷蓝图生成当前卷角色快照。',
  'volume.character_profiles.generate.v1',
  'novel_title,foundation_context,volume_title,chapter_start,chapter_end,volume_outline,user_requirement,existing_profiles',
  1, 1, 120, 0, NOW(), NOW()
),
(
  '【官方】本卷新增角色（基础设定）',
  '你是资深长篇小说角色统筹。请基于【创作基础设定】、【本卷蓝图】和已有角色，只补充当前卷确实需要的新角色。\n\n小说标题：{{novel_title}}\n\n【创作基础设定】\n{{foundation_context}}\n\n【本卷蓝图】\n{{volume_outline}}\n\n【当前已有人设，必须避免重复】\n{{existing_profiles}}\n\n【新增要求】\n{{user_requirement}}\n\n要求：\n1. 只能新增本卷剧情无法推进时才需要的新角色；同名、别名相似、功能重复均视为重复。\n2. 若无需新增角色，返回 []。\n3. 只输出严格 JSON 数组；每个对象必须包含 character_name、current_persona、core_motivation、stance_relationships、unfinished_goals、behavior_bottom_line 六个字符串字段。\n4. 不要输出 Markdown、解释、代码块或 null。',
  'official', NULL, 'volume',
  '基于基础设定和当前卷蓝图，只追加本卷缺失角色。',
  'volume.character_profiles.append.v1',
  'novel_title,foundation_context,volume_title,chapter_start,chapter_end,volume_outline,existing_profiles,user_requirement',
  1, 1, 130, 0, NOW(), NOW()
),
(
  '【官方】当前卷下一批章纲（基础设定）',
  '你是长篇网文章纲主笔。只根据【创作基础设定】、【当前卷蓝图】、【本卷角色快照】、已生成章纲和上一章正文，生成当前批次章纲。\n\n小说：{{novel_title}}\n当前卷：第{{volume_number}}卷 {{volume_title}}\n本次范围：卷内第 {{batch_start_in_volume}} - {{batch_end_in_volume}} 章（全书第 {{batch_start_global}} - {{batch_end_global}} 章），共 {{batch_count}} 章。\n\n【创作基础设定】\n{{foundation_context}}\n\n【当前卷蓝图】\n{{volume_outline}}\n\n{{profiles_block}}{{previous_outlines_block}}{{recent_chapters_block}}\n\n规则：\n1. 只推进当前卷蓝图中对应单元，不得提前消耗后续单元的高潮或解决本卷终局矛盾。\n2. 必须延续已有章纲和上一章已发生事实，不要重写、跳过或倒退既有剧情。\n3. 每章有明确冲突、推进、结果或转折，且第五个情节点必须留下可继续写作的钩子。\n4. 除本卷角色快照中的角色外，不得引入长期重要角色；确需新角色时，只能引入一人，并在 mainCharacters 中标注其身份。\n5. 只输出严格 JSON 数组，元素数必须正好为 {{batch_count}}，顺序与章节号一致。每个对象必须包含：\n   {"chapterInVolume": 卷内章节号, "title": "章节标题", "mainCharacters": ["角色名（身份）"], "unitPurpose": "本章在当前单元中的作用", "plotPoints": ["情节点1", "情节点2", "情节点3", "情节点4", "情节点5"]}\n6. plotPoints 必须恰好五条完整中文句子；不要输出其他字段、Markdown、代码块或解释。',
  'official', NULL, 'volume',
  '基于基础设定与当前卷蓝图滚动生成连续章纲。',
  'volume.chapter_outline.next_batch.json.v2',
  'novel_title,volume_number,volume_title,total_label,outline_count,last_outline_label,written_count,last_written_label,batch_start_in_volume,batch_end_in_volume,batch_start_global,batch_end_global,batch_count,plot_structure,volume_outline,profiles_block,previous_outlines_block,recent_chapters_block',
  1, 1, 140, 0, NOW(), NOW()
)
ON DUPLICATE KEY UPDATE
  `name` = VALUES(`name`),
  `content` = VALUES(`content`),
  `description` = VALUES(`description`),
  `variables` = VALUES(`variables`),
  `is_active` = VALUES(`is_active`),
  `is_default` = VALUES(`is_default`),
  `sort_order` = VALUES(`sort_order`),
  `updated_time` = NOW();
