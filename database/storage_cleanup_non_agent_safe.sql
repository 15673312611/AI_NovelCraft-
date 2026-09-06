-- 非 Agent 大字段清理脚本（MySQL）
--
-- 执行建议：
-- 1. 先备份数据库，至少备份下面涉及的表。
-- 2. 先跑“预览”SELECT，看数量和体积是否符合预期。
-- 3. 大表在低峰期分批执行，执行后再按需 OPTIMIZE TABLE 回收表空间。
-- 4. 本脚本不处理 agent_runs / agent_run_events / agent_run_artifacts。

-- =========================================================
-- 0. 预览：这些字段主要是调试日志、上下文快照、历史任务正文
-- =========================================================

SELECT
    COUNT(*) AS rows_with_chapter_generation_context,
    ROUND(SUM(CHAR_LENGTH(generation_context)) / 1024 / 1024, 2) AS mb
FROM chapters
WHERE generation_context IS NOT NULL;

SELECT
    COUNT(*) AS rows_with_chapter_react_log,
    ROUND(SUM(CHAR_LENGTH(react_decision_log)) / 1024 / 1024, 2) AS mb
FROM chapters
WHERE react_decision_log IS NOT NULL;

SELECT
    COUNT(*) AS rows_with_outline_react_log,
    ROUND(SUM(CHAR_LENGTH(react_decision_log)) / 1024 / 1024, 2) AS mb
FROM novel_outlines
WHERE react_decision_log IS NOT NULL;

SELECT
    COUNT(*) AS rows_with_volume_outline_react_log,
    ROUND(SUM(CHAR_LENGTH(react_decision_log)) / 1024 / 1024, 2) AS mb
FROM volume_chapter_outlines
WHERE react_decision_log IS NOT NULL;

SELECT
    COUNT(*) AS rows_with_raw_evaluation,
    ROUND(SUM(CHAR_LENGTH(raw_evaluation)) / 1024 / 1024, 2) AS mb
FROM narrative_states
WHERE raw_evaluation IS NOT NULL;

SELECT
    COUNT(*) AS old_ai_conversation_context_rows
FROM ai_conversation
WHERE context_data IS NOT NULL
  AND created_at < DATE_SUB(NOW(), INTERVAL 7 DAY);

SELECT
    COUNT(*) AS old_finished_ai_task_rows,
    ROUND(SUM(
        COALESCE(CHAR_LENGTH(input), 0)
        + COALESCE(CHAR_LENGTH(output), 0)
        + COALESCE(CHAR_LENGTH(parameters), 0)
        + COALESCE(CHAR_LENGTH(error), 0)
    ) / 1024 / 1024, 2) AS mb
FROM ai_tasks
WHERE status IN ('COMPLETED', 'FAILED', 'CANCELLED')
  AND COALESCE(completed_at, updated_at, created_at) < DATE_SUB(NOW(), INTERVAL 7 DAY);

-- =========================================================
-- 1. 清空历史遗留调试/上下文字段
-- =========================================================

-- chapters.generation_context:
-- 旧生成链路保存的写作上下文快照；当前 Go 版 /api/agentic/generate-chapters-stream 不写这个字段。
-- 章节正文、摘要、状态都不依赖它，可以清空。
UPDATE chapters
SET generation_context = NULL
WHERE generation_context IS NOT NULL;

-- chapters.react_decision_log:
-- 旧 ReAct 决策循环调试日志，主要用于排查工具调用/思考过程；当前业务读取章节不依赖它。
UPDATE chapters
SET react_decision_log = NULL
WHERE react_decision_log IS NOT NULL;

-- novel_outlines.react_decision_log:
-- 大纲生成调试日志，不是大纲正文；保留 title/basic_idea/core_theme 等业务字段即可。
UPDATE novel_outlines
SET react_decision_log = NULL
WHERE react_decision_log IS NOT NULL;

-- volume_chapter_outlines.react_decision_log:
-- 卷级章纲生成调试日志，不是章纲本身；direction/key_plot_points/foreshadow_detail 等字段保留。
UPDATE volume_chapter_outlines
SET react_decision_log = NULL
WHERE react_decision_log IS NOT NULL;

-- narrative_states.raw_evaluation:
-- AI 原始评估响应；结构化结果已经落在 main_plot_progress/active_threads/next_direction 等字段。
UPDATE narrative_states
SET raw_evaluation = NULL
WHERE raw_evaluation IS NOT NULL;

-- ai_conversation.context_data:
-- 对话时的参考文件/关联文档上下文快照。保留 user_message/assistant_message，不影响查看问答正文。
-- 这里保留最近 7 天上下文，便于近期排查。
UPDATE ai_conversation
SET context_data = NULL
WHERE context_data IS NOT NULL
  AND created_at < DATE_SUB(NOW(), INTERVAL 7 DAY);

-- ai_tasks 大字段：
-- input/output/parameters/error 是任务详情和调试信息；任务列表/统计依赖 status/progress/cost/time 等字段。
-- parameters 里可能包含请求参数甚至敏感配置，已结束任务建议清空。
UPDATE ai_tasks
SET input = NULL,
    output = NULL,
    parameters = NULL,
    error = NULL
WHERE status IN ('COMPLETED', 'FAILED', 'CANCELLED')
  AND COALESCE(completed_at, updated_at, created_at) < DATE_SUB(NOW(), INTERVAL 7 DAY);

-- =========================================================
-- 2. 版本历史遗留裁剪（MySQL 8.0+）
-- =========================================================

-- 预览：每个章节/文档保留最近 10 条；超过 10 条且 diff_ratio < 15% 的旧噪音版本会被删除。
-- diff_ratio >= 15% 视为大改动，保留；新代码后续会自动限制每个章节/文档的大改动历史数量。
SELECT COUNT(*) AS writing_version_history_noise_to_delete
FROM writing_version_history wvh
JOIN (
    SELECT id
    FROM (
        SELECT
            id,
            ROW_NUMBER() OVER (
                PARTITION BY
                    CASE
                        WHEN chapter_id IS NOT NULL THEN CONCAT('chapter:', chapter_id)
                        WHEN document_id IS NOT NULL THEN CONCAT('document:', document_id)
                        ELSE CONCAT('orphan:', id)
                    END
                ORDER BY created_at DESC, id DESC
            ) AS rn,
            COALESCE(diff_ratio, 0) AS diff_ratio,
            created_at
        FROM writing_version_history
    ) ranked
    WHERE rn > 10
      AND diff_ratio < 15
      AND created_at < DATE_SUB(NOW(), INTERVAL 1 DAY)
) d ON d.id = wvh.id;

DELETE wvh
FROM writing_version_history wvh
JOIN (
    SELECT id
    FROM (
        SELECT
            id,
            ROW_NUMBER() OVER (
                PARTITION BY
                    CASE
                        WHEN chapter_id IS NOT NULL THEN CONCAT('chapter:', chapter_id)
                        WHEN document_id IS NOT NULL THEN CONCAT('document:', document_id)
                        ELSE CONCAT('orphan:', id)
                    END
                ORDER BY created_at DESC, id DESC
            ) AS rn,
            COALESCE(diff_ratio, 0) AS diff_ratio,
            created_at
        FROM writing_version_history
    ) ranked
    WHERE rn > 10
      AND diff_ratio < 15
      AND created_at < DATE_SUB(NOW(), INTERVAL 1 DAY)
) d ON d.id = wvh.id;

-- =========================================================
-- 3. 可选：回收表空间
-- =========================================================

-- UPDATE/DELETE 后 InnoDB 文件不一定立刻变小。确认业务低峰、且已备份后再执行。
-- OPTIMIZE TABLE
--     chapters,
--     novel_outlines,
--     volume_chapter_outlines,
--     narrative_states,
--     ai_conversation,
--     ai_tasks,
--     writing_version_history;
