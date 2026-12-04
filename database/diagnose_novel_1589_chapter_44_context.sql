-- One read-only SELECT returning the complete assembled context in one column.
-- The selected volume and outline follow the chapter-writing lookup logic.
SELECT ctx.assembled_context AS context
FROM (
SELECT CONCAT_WS('\n\n',
  CONCAT('【小说基础信息】',
         '\n小说标题：《', COALESCE(n.title, ''), '》',
         '\n当前创作章节：第44章',
         IF(COALESCE(n.genre, '') <> '', CONCAT('\n类型：', n.genre), ''),
         IF(COALESCE(n.tags, '') <> '', CONCAT('\n标签：', n.tags), ''),
         IF(COALESCE(n.description, '') <> '', CONCAT('\n简介/基调：', n.description), ''),
         IF(COALESCE(n.target_audience, '') <> '', CONCAT('\n目标读者：', n.target_audience), '')),

  CONCAT('【全书大纲】\n', COALESCE(
    NULLIF((SELECT no.plot_structure
            FROM novel_outlines no
            WHERE no.novel_id = n.id
            ORDER BY CASE WHEN no.status = 'CONFIRMED' THEN 0 ELSE 1 END, no.id DESC
            LIMIT 1), ''),
    n.outline, '')),

  CONCAT('【本卷故事信息】',
         '\n卷名：', COALESCE(cv.title, '未命名卷'),
         '\n章节范围：', COALESCE(CONCAT('第', cv.chapter_start, '-', cv.chapter_end, '章'), '未设置'),
         '\n当前位置：第44章'),

  CONCAT('【当前章节细纲】',
         '\n记录ID：', COALESCE(co.id, '未命中'),
         '\n状态：', COALESCE(co.status, ''),
         '\n所属卷：', COALESCE(CONCAT('第', cv.volume_number, '卷《', cv.title, '》'), ''),
         '\n核心细纲：', COALESCE(NULLIF(co.key_plot_points, ''), co.direction, ''),
         '\n情感基调：', COALESCE(co.emotional_tone, ''),
         '\n支线/人物刻画：', COALESCE(co.subplot, '')),

  CONCAT('【本卷人设卡（仅输出名字出现在当前命中细纲中的角色）】',
    COALESCE((SELECT CONCAT('\n### ', p.character_name, '\n',
                    COALESCE(NULLIF(p.description, ''),
                      CONCAT_WS('\n', p.current_persona, p.core_motivation,
                                p.stance_relationships, p.unfinished_goals,
                                p.behavior_bottom_line)))
      FROM volume_character_profiles p
      WHERE p.volume_id = cv.id
        AND LOCATE(p.character_name, COALESCE(NULLIF(co.key_plot_points, ''), co.direction, '')) > 0
      ORDER BY p.id LIMIT 0, 1), ''),
    COALESCE((SELECT CONCAT('\n### ', p.character_name, '\n',
                    COALESCE(NULLIF(p.description, ''),
                      CONCAT_WS('\n', p.current_persona, p.core_motivation,
                                p.stance_relationships, p.unfinished_goals,
                                p.behavior_bottom_line)))
      FROM volume_character_profiles p
      WHERE p.volume_id = cv.id
        AND LOCATE(p.character_name, COALESCE(NULLIF(co.key_plot_points, ''), co.direction, '')) > 0
      ORDER BY p.id LIMIT 1, 1), ''),
    COALESCE((SELECT CONCAT('\n### ', p.character_name, '\n',
                    COALESCE(NULLIF(p.description, ''),
                      CONCAT_WS('\n', p.current_persona, p.core_motivation,
                                p.stance_relationships, p.unfinished_goals,
                                p.behavior_bottom_line)))
      FROM volume_character_profiles p
      WHERE p.volume_id = cv.id
        AND LOCATE(p.character_name, COALESCE(NULLIF(co.key_plot_points, ''), co.direction, '')) > 0
      ORDER BY p.id LIMIT 2, 1), ''),
    COALESCE((SELECT CONCAT('\n### ', p.character_name, '\n',
                    COALESCE(NULLIF(p.description, ''),
                      CONCAT_WS('\n', p.current_persona, p.core_motivation,
                                p.stance_relationships, p.unfinished_goals,
                                p.behavior_bottom_line)))
      FROM volume_character_profiles p
      WHERE p.volume_id = cv.id
        AND LOCATE(p.character_name, COALESCE(NULLIF(co.key_plot_points, ''), co.direction, '')) > 0
      ORDER BY p.id LIMIT 3, 1), ''),
    COALESCE((SELECT CONCAT('\n### ', p.character_name, '\n',
                    COALESCE(NULLIF(p.description, ''),
                      CONCAT_WS('\n', p.current_persona, p.core_motivation,
                                p.stance_relationships, p.unfinished_goals,
                                p.behavior_bottom_line)))
      FROM volume_character_profiles p
      WHERE p.volume_id = cv.id
        AND LOCATE(p.character_name, COALESCE(NULLIF(co.key_plot_points, ''), co.direction, '')) > 0
      ORDER BY p.id LIMIT 4, 1), '')),

  CONCAT('【前情核心账本原始记录（章43；正文提示词会从中提取状态）】\n', COALESCE(
    (SELECT a.state_json
     FROM story_memory_archives a
     JOIN chapter_memory_jobs j ON j.novel_id = a.novel_id
       AND j.chapter_number = a.chapter_number AND j.source_hash = a.source_hash
     WHERE a.novel_id = n.id AND a.chapter_number < 44 AND j.state = 'ready'
     ORDER BY a.chapter_number DESC LIMIT 1),
    (SELECT s.state_json FROM chapter_narrative_states s
     WHERE s.novel_id = n.id AND s.chapter_number < 44
     ORDER BY s.chapter_number DESC LIMIT 1), '无')),

  CONCAT('上一章剧情回顾【完整内容】\n', COALESCE(
    (SELECT CONCAT('第', c.chapter_number, '章',
                   IF(COALESCE(c.title, '') <> '', CONCAT('\n标题：', c.title), ''),
                   '\n\n', c.content)
     FROM chapters c
     WHERE c.novel_id = n.id AND c.chapter_number < 44
       AND COALESCE(c.content, '') <> ''
     ORDER BY c.chapter_number DESC, c.id DESC LIMIT 1), '无')),

  '【正文创作要求】\n直接输出小说正文，不要解释计划、提纲或创作思路。严格承接现有上下文，保证人物状态、设定、时间线和因果关系一致。若查询到当前章节细纲，优先遵守其中明确的事件顺序、目标、基调和伏笔安排。'
) AS assembled_context
FROM novels n
LEFT JOIN novel_volumes cv
  ON cv.id = (SELECT v.id
              FROM novel_volumes v
              WHERE v.novel_id = n.id
                AND COALESCE(v.chapter_start, 0) <= 44
                AND (COALESCE(v.chapter_end, 0) = 0 OR v.chapter_end >= 44)
              ORDER BY v.volume_number, v.id
              LIMIT 1)
LEFT JOIN volume_chapter_outlines co
  ON co.id = (SELECT o.id
              FROM volume_chapter_outlines o
              WHERE o.novel_id = n.id
                AND o.volume_id = cv.id
                AND o.global_chapter_number = 44
                AND COALESCE(o.status, '') <> 'ABANDONED'
              ORDER BY o.id DESC
              LIMIT 1)
WHERE n.id = 1589
LIMIT 1
) ctx
