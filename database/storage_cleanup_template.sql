-- 存储清理模板（MySQL）
-- 说明：
-- 1) 先跑 storage_audit.sql，看清楚最大表再删
-- 2) 先在测试库验证，再在生产执行
-- 3) 大表建议分批执行，避免长事务

-- 建议先备份：
-- mysqldump -u root -p ai_novel ai_tasks ai_model_call_logs agent_runs agent_run_events agent_run_artifacts > cleanup_backup.sql

-- 0. 删除前先确认影响范围
SELECT COUNT(*) AS ai_model_call_logs_to_delete
FROM ai_model_call_logs
WHERE created_at < DATE_SUB(NOW(), INTERVAL 30 DAY);

SELECT COUNT(*) AS user_auth_activity_logs_to_delete
FROM user_auth_activity_logs
WHERE created_at < DATE_SUB(NOW(), INTERVAL 90 DAY);

SELECT COUNT(*) AS ai_conversation_to_delete
FROM ai_conversation
WHERE created_at < DATE_SUB(NOW(), INTERVAL 60 DAY);

SELECT COUNT(*) AS ai_tasks_to_delete
FROM ai_tasks
WHERE status IN ('COMPLETED', 'FAILED', 'CANCELLED')
  AND created_at < DATE_SUB(NOW(), INTERVAL 30 DAY);

SELECT COUNT(*) AS agent_runs_to_delete
FROM agent_runs
WHERE status IN ('completed', 'failed', 'cancelled')
  AND COALESCE(completed_at, updated_at, created_at) < DATE_SUB(NOW(), INTERVAL 30 DAY);

-- 1. 直接删：模型调用日志
DELETE FROM ai_model_call_logs
WHERE created_at < DATE_SUB(NOW(), INTERVAL 30 DAY);

-- 2. 直接删：登录/注册设备线索日志
DELETE FROM user_auth_activity_logs
WHERE created_at < DATE_SUB(NOW(), INTERVAL 90 DAY);

-- 3. 直接删：短篇/视频工作流日志
DELETE FROM workflow_logs
WHERE created_at < DATE_SUB(NOW(), INTERVAL 30 DAY);

DELETE FROM video_script_logs
WHERE created_at < DATE_SUB(NOW(), INTERVAL 30 DAY);

-- 4. 直接删：AI 对话历史
-- 前端当前最多只取最新 100 条，历史很老的记录保留价值较低
DELETE FROM ai_conversation
WHERE created_at < DATE_SUB(NOW(), INTERVAL 60 DAY);

-- 5. 直接删：Agent 运行事件 / 产物 / 主记录
DELETE arev
FROM agent_run_events arev
JOIN agent_runs ar ON ar.id = arev.run_id
WHERE ar.status IN ('completed', 'failed', 'cancelled')
  AND COALESCE(ar.completed_at, ar.updated_at, ar.created_at) < DATE_SUB(NOW(), INTERVAL 30 DAY);

DELETE ara
FROM agent_run_artifacts ara
JOIN agent_runs ar ON ar.id = ara.run_id
WHERE ar.status IN ('completed', 'failed', 'cancelled')
  AND COALESCE(ar.completed_at, ar.updated_at, ar.created_at) < DATE_SUB(NOW(), INTERVAL 30 DAY);

DELETE FROM agent_runs
WHERE status IN ('completed', 'failed', 'cancelled')
  AND COALESCE(completed_at, updated_at, created_at) < DATE_SUB(NOW(), INTERVAL 30 DAY);

-- 6. 可选删：AI 任务历史
-- 如果你还想保留任务条目，可改成只清空大文本字段，不删行
DELETE FROM ai_tasks
WHERE status IN ('COMPLETED', 'FAILED', 'CANCELLED')
  AND created_at < DATE_SUB(NOW(), INTERVAL 30 DAY);

-- 7. 更稳妥的方案：不删主记录，只清空低价值调试大字段
-- 这几列属于调试/审计字段，通常不影响正常写作功能
UPDATE chapters
SET react_decision_log = NULL
WHERE react_decision_log IS NOT NULL
  AND updated_at < DATE_SUB(NOW(), INTERVAL 7 DAY);

UPDATE novel_outlines
SET react_decision_log = NULL
WHERE react_decision_log IS NOT NULL
  AND updated_at < DATE_SUB(NOW(), INTERVAL 7 DAY);

UPDATE volume_chapter_outlines
SET react_decision_log = NULL
WHERE react_decision_log IS NOT NULL
  AND updated_at < DATE_SUB(NOW(), INTERVAL 7 DAY);

-- 8. 可选：任务保留壳，清空正文
-- 如果你不想删 ai_tasks 行，用这组 UPDATE 代替上面的 DELETE
-- UPDATE ai_tasks
-- SET input = NULL,
--     output = NULL,
--     parameters = NULL,
--     error = NULL
-- WHERE status IN ('COMPLETED', 'FAILED', 'CANCELLED')
--   AND created_at < DATE_SUB(NOW(), INTERVAL 7 DAY);

-- 9. 可选：历史版本表再做一次长期清理
-- 当前代码已经对每个章节/文档保留最近 10 条，这里只处理历史遗留数据
DELETE FROM writing_version_history
WHERE created_at < DATE_SUB(NOW(), INTERVAL 180 DAY);

-- 10. 可选：图谱历史表长期保留会持续增长
-- 如果你不依赖“按章节回看历史”，可以定期删旧 history，只保留当前状态表
-- DELETE FROM graph_character_state_history
-- WHERE created_at < DATE_SUB(NOW(), INTERVAL 180 DAY);
--
-- DELETE FROM graph_relationship_state_history
-- WHERE created_at < DATE_SUB(NOW(), INTERVAL 180 DAY);
--
-- DELETE FROM graph_open_quest_history
-- WHERE created_at < DATE_SUB(NOW(), INTERVAL 180 DAY);
--
-- DELETE FROM foreshadow_lifecycle_log
-- WHERE decided_at < DATE_SUB(NOW(), INTERVAL 180 DAY);

-- 11. 删除后回收表空间
OPTIMIZE TABLE
    ai_model_call_logs,
    user_auth_activity_logs,
    ai_conversation,
    ai_tasks,
    agent_runs,
    agent_run_events,
    agent_run_artifacts,
    workflow_logs,
    video_script_logs,
    writing_version_history,
    chapters,
    novel_outlines,
    volume_chapter_outlines;
