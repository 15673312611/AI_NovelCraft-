-- 存储巡检脚本（MySQL）
-- 用途：
-- 1) 看当前库里哪些表最大
-- 2) 看高风险大文本表里，哪些小说占用最多
-- 3) 判断是“主数据”变大，还是“日志/调试/历史版本”变大

-- 建议先执行：
-- USE ai_novel;

-- 1. 整库各表大小排行
SELECT
    t.table_name,
    t.engine,
    t.table_rows,
    ROUND((t.data_length + t.index_length) / 1024 / 1024, 2) AS total_mb,
    ROUND(t.data_length / 1024 / 1024, 2) AS data_mb,
    ROUND(t.index_length / 1024 / 1024, 2) AS index_mb,
    ROUND(t.avg_row_length / 1024, 2) AS avg_row_kb,
    t.create_time,
    t.update_time
FROM information_schema.tables t
WHERE t.table_schema = DATABASE()
ORDER BY total_mb DESC, t.table_rows DESC;

-- 2. 重点高风险表快速检查
SELECT table_name, table_rows
FROM information_schema.tables
WHERE table_schema = DATABASE()
  AND table_name IN (
    'chapters',
    'volume_chapter_outlines',
    'writing_version_history',
    'ai_tasks',
    'agent_runs',
    'agent_run_events',
    'agent_run_artifacts',
    'ai_conversation',
    'reference_file',
    'ai_model_call_logs',
    'user_auth_activity_logs',
    'workflow_logs',
    'video_script_logs',
    'graph_character_state_history',
    'graph_relationship_state_history',
    'graph_open_quest_history',
    'foreshadow_lifecycle_log'
  )
ORDER BY table_rows DESC;

-- 3. 每本小说正文/调试日志占用估算
SELECT
    c.novel_id,
    COUNT(*) AS chapter_count,
    ROUND(SUM(CHAR_LENGTH(COALESCE(c.content, ''))) / 1024 / 1024, 2) AS content_mb,
    ROUND(SUM(CHAR_LENGTH(COALESCE(c.summary, ''))) / 1024 / 1024, 2) AS summary_mb,
    ROUND(SUM(CHAR_LENGTH(COALESCE(c.generation_context, ''))) / 1024 / 1024, 2) AS generation_context_mb,
    ROUND(SUM(CHAR_LENGTH(COALESCE(c.react_decision_log, ''))) / 1024 / 1024, 2) AS react_log_mb
FROM chapters c
GROUP BY c.novel_id
ORDER BY (content_mb + summary_mb + generation_context_mb + react_log_mb) DESC
LIMIT 30;

-- 4. 每本小说卷级章纲/章纲调试日志占用估算
SELECT
    vco.novel_id,
    COUNT(*) AS outline_count,
    ROUND(SUM(CHAR_LENGTH(COALESCE(vco.direction, ''))) / 1024 / 1024, 2) AS direction_mb,
    ROUND(SUM(CHAR_LENGTH(COALESCE(vco.subplot, ''))) / 1024 / 1024, 2) AS subplot_mb,
    ROUND(SUM(CHAR_LENGTH(COALESCE(vco.react_decision_log, ''))) / 1024 / 1024, 2) AS react_log_mb,
    ROUND(SUM(CHAR_LENGTH(COALESCE(CAST(vco.key_plot_points AS CHAR), ''))) / 1024 / 1024, 2) AS key_plot_points_mb,
    ROUND(SUM(CHAR_LENGTH(COALESCE(CAST(vco.foreshadow_detail AS CHAR), ''))) / 1024 / 1024, 2) AS foreshadow_detail_mb,
    ROUND(SUM(CHAR_LENGTH(COALESCE(CAST(vco.antagonism AS CHAR), ''))) / 1024 / 1024, 2) AS antagonism_mb
FROM volume_chapter_outlines vco
GROUP BY vco.novel_id
ORDER BY (direction_mb + subplot_mb + react_log_mb + key_plot_points_mb + foreshadow_detail_mb + antagonism_mb) DESC
LIMIT 30;

-- 5. 每本小说版本历史占用估算
SELECT
    wvh.novel_id,
    COUNT(*) AS version_count,
    ROUND(SUM(CHAR_LENGTH(COALESCE(wvh.content, ''))) / 1024 / 1024, 2) AS content_mb,
    MIN(wvh.created_at) AS first_created_at,
    MAX(wvh.created_at) AS last_created_at
FROM writing_version_history wvh
GROUP BY wvh.novel_id
ORDER BY content_mb DESC, version_count DESC
LIMIT 30;

-- 6. 每本小说 AI 任务大文本占用估算
SELECT
    t.novel_id,
    COUNT(*) AS task_count,
    ROUND(SUM(CHAR_LENGTH(COALESCE(t.input, ''))) / 1024 / 1024, 2) AS input_mb,
    ROUND(SUM(CHAR_LENGTH(COALESCE(t.output, ''))) / 1024 / 1024, 2) AS output_mb,
    ROUND(SUM(CHAR_LENGTH(COALESCE(t.parameters, ''))) / 1024 / 1024, 2) AS parameters_mb,
    ROUND(SUM(CHAR_LENGTH(COALESCE(t.error, ''))) / 1024 / 1024, 2) AS error_mb,
    MIN(t.created_at) AS first_created_at,
    MAX(t.created_at) AS last_created_at
FROM ai_tasks t
GROUP BY t.novel_id
ORDER BY (input_mb + output_mb + parameters_mb + error_mb) DESC
LIMIT 30;

-- 7. AI 对话历史占用估算
SELECT
    ac.novel_id,
    COUNT(*) AS conversation_count,
    ROUND(SUM(CHAR_LENGTH(COALESCE(ac.user_message, ''))) / 1024 / 1024, 2) AS user_message_mb,
    ROUND(SUM(CHAR_LENGTH(COALESCE(ac.assistant_message, ''))) / 1024 / 1024, 2) AS assistant_message_mb,
    ROUND(SUM(CHAR_LENGTH(COALESCE(CAST(ac.context_data AS CHAR), ''))) / 1024 / 1024, 2) AS context_data_mb,
    MIN(ac.created_at) AS first_created_at,
    MAX(ac.created_at) AS last_created_at
FROM ai_conversation ac
GROUP BY ac.novel_id
ORDER BY (user_message_mb + assistant_message_mb + context_data_mb) DESC
LIMIT 30;

-- 8. 参考资料文件占用估算
SELECT
    rf.novel_id,
    COUNT(*) AS file_count,
    ROUND(SUM(COALESCE(rf.file_size, 0)) / 1024 / 1024, 2) AS original_file_mb,
    ROUND(SUM(CHAR_LENGTH(COALESCE(rf.file_content, ''))) / 1024 / 1024, 2) AS extracted_text_mb,
    MIN(rf.created_at) AS first_created_at,
    MAX(rf.created_at) AS last_created_at
FROM reference_file rf
GROUP BY rf.novel_id
ORDER BY (original_file_mb + extracted_text_mb) DESC
LIMIT 30;

-- 9. Agent 运行日志占用估算
SELECT
    ar.novel_id,
    COUNT(DISTINCT ar.id) AS run_count,
    ROUND(SUM(CHAR_LENGTH(COALESCE(ar.user_request, ''))) / 1024 / 1024, 2) AS user_request_mb,
    ROUND(SUM(CHAR_LENGTH(COALESCE(ar.context_summary, ''))) / 1024 / 1024, 2) AS context_summary_mb,
    ROUND(SUM(CHAR_LENGTH(COALESCE(ar.plan_json, ''))) / 1024 / 1024, 2) AS plan_json_mb,
    ROUND(SUM(CHAR_LENGTH(COALESCE(ar.result_summary, ''))) / 1024 / 1024, 2) AS result_summary_mb
FROM agent_runs ar
GROUP BY ar.novel_id
ORDER BY (user_request_mb + context_summary_mb + plan_json_mb + result_summary_mb) DESC
LIMIT 30;

SELECT
    ar.novel_id,
    COUNT(*) AS event_count,
    ROUND(SUM(CHAR_LENGTH(COALESCE(arev.content, ''))) / 1024 / 1024, 2) AS content_mb,
    ROUND(SUM(CHAR_LENGTH(COALESCE(arev.payload_json, ''))) / 1024 / 1024, 2) AS payload_mb,
    MIN(arev.created_at) AS first_created_at,
    MAX(arev.created_at) AS last_created_at
FROM agent_run_events arev
JOIN agent_runs ar ON ar.id = arev.run_id
GROUP BY ar.novel_id
ORDER BY (content_mb + payload_mb) DESC
LIMIT 30;

SELECT
    ara.novel_id,
    COUNT(*) AS artifact_count,
    ROUND(SUM(CHAR_LENGTH(COALESCE(ara.content, ''))) / 1024 / 1024, 2) AS content_mb,
    ROUND(SUM(CHAR_LENGTH(COALESCE(ara.metadata_json, ''))) / 1024 / 1024, 2) AS metadata_mb,
    MIN(ara.created_at) AS first_created_at,
    MAX(ara.created_at) AS last_created_at
FROM agent_run_artifacts ara
GROUP BY ara.novel_id
ORDER BY (content_mb + metadata_mb) DESC
LIMIT 30;

-- 10. 图谱历史表是否在涨
SELECT 'graph_character_state_history' AS table_name, COUNT(*) AS row_count FROM graph_character_state_history
UNION ALL
SELECT 'graph_relationship_state_history', COUNT(*) FROM graph_relationship_state_history
UNION ALL
SELECT 'graph_open_quest_history', COUNT(*) FROM graph_open_quest_history
UNION ALL
SELECT 'foreshadow_lifecycle_log', COUNT(*) FROM foreshadow_lifecycle_log;

-- 11. 哪些表最近增长最频繁（按 created_at 粗看）
SELECT 'ai_tasks' AS table_name, DATE(created_at) AS d, COUNT(*) AS cnt
FROM ai_tasks
GROUP BY DATE(created_at)
ORDER BY d DESC
LIMIT 30;

SELECT 'ai_model_call_logs' AS table_name, DATE(created_at) AS d, COUNT(*) AS cnt
FROM ai_model_call_logs
GROUP BY DATE(created_at)
ORDER BY d DESC
LIMIT 30;

SELECT 'user_auth_activity_logs' AS table_name, DATE(created_at) AS d, COUNT(*) AS cnt
FROM user_auth_activity_logs
GROUP BY DATE(created_at)
ORDER BY d DESC
LIMIT 30;

SELECT 'agent_run_events' AS table_name, DATE(created_at) AS d, COUNT(*) AS cnt
FROM agent_run_events
GROUP BY DATE(created_at)
ORDER BY d DESC
LIMIT 30;

-- 12. 推荐重点观察字段：
-- chapters.react_decision_log
-- volume_chapter_outlines.react_decision_log
-- ai_tasks.output / input / parameters
-- agent_run_events.payload_json / content
-- agent_run_artifacts.content
-- reference_file.file_content
-- writing_version_history.content
