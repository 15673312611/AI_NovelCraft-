-- Runtime index optimization for Java/Go backend query patterns.
-- Apply during a low-traffic window. Adding indexes can temporarily increase disk IO.
-- This script is idempotent by index name for the current database.

DROP PROCEDURE IF EXISTS add_index_if_missing;
DROP PROCEDURE IF EXISTS analyze_table_if_exists;

DELIMITER $$
CREATE PROCEDURE add_index_if_missing(
    IN p_table_name VARCHAR(64),
    IN p_index_name VARCHAR(64),
    IN p_alter_sql TEXT
)
BEGIN
    IF EXISTS (
        SELECT 1
        FROM information_schema.tables
        WHERE table_schema = DATABASE()
          AND table_name = p_table_name
        LIMIT 1
    ) AND NOT EXISTS (
        SELECT 1
        FROM information_schema.statistics
        WHERE table_schema = DATABASE()
          AND table_name = p_table_name
          AND index_name = p_index_name
        LIMIT 1
    ) THEN
        SET @runtime_index_sql = p_alter_sql;
        PREPARE runtime_index_stmt FROM @runtime_index_sql;
        EXECUTE runtime_index_stmt;
        DEALLOCATE PREPARE runtime_index_stmt;
    END IF;
END$$

CREATE PROCEDURE analyze_table_if_exists(IN p_table_name VARCHAR(64))
BEGIN
    IF EXISTS (
        SELECT 1
        FROM information_schema.tables
        WHERE table_schema = DATABASE()
          AND table_name = p_table_name
        LIMIT 1
    ) THEN
        SET @runtime_analyze_sql = CONCAT('ANALYZE TABLE `', REPLACE(p_table_name, '`', '``'), '`');
        PREPARE runtime_analyze_stmt FROM @runtime_analyze_sql;
        EXECUTE runtime_analyze_stmt;
        DEALLOCATE PREPARE runtime_analyze_stmt;
    END IF;
END$$
DELIMITER ;

-- Novel workspace: user/novel scoped lists and chapter navigation.
CALL add_index_if_missing('novels', 'idx_novels_created_updated_id',
    'ALTER TABLE `novels` ADD INDEX `idx_novels_created_updated_id` (`created_by`, `updated_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE');
CALL add_index_if_missing('novels', 'idx_novels_author_updated_id',
    'ALTER TABLE `novels` ADD INDEX `idx_novels_author_updated_id` (`author_id`, `updated_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE');

CALL add_index_if_missing('chapters', 'idx_chapters_novel_chapter_order_id',
    'ALTER TABLE `chapters` ADD INDEX `idx_chapters_novel_chapter_order_id` (`novel_id`, `chapter_number`, `order_num`, `id`), ALGORITHM=INPLACE, LOCK=NONE');
CALL add_index_if_missing('chapters', 'idx_chapters_novel_updated_id',
    'ALTER TABLE `chapters` ADD INDEX `idx_chapters_novel_updated_id` (`novel_id`, `updated_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE');

CALL add_index_if_missing('novel_outlines', 'idx_outlines_novel_status_updated_id',
    'ALTER TABLE `novel_outlines` ADD INDEX `idx_outlines_novel_status_updated_id` (`novel_id`, `status`, `updated_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE');
CALL add_index_if_missing('novel_volumes', 'idx_volumes_novel_volume_id',
    'ALTER TABLE `novel_volumes` ADD INDEX `idx_volumes_novel_volume_id` (`novel_id`, `volume_number`, `id`), ALGORITHM=INPLACE, LOCK=NONE');
CALL add_index_if_missing('novel_volumes', 'idx_volumes_novel_chapter_range',
    'ALTER TABLE `novel_volumes` ADD INDEX `idx_volumes_novel_chapter_range` (`novel_id`, `chapter_start`, `chapter_end`), ALGORITHM=INPLACE, LOCK=NONE');
CALL add_index_if_missing('volume_character_profiles', 'idx_vcp_novel_character',
    'ALTER TABLE `volume_character_profiles` ADD INDEX `idx_vcp_novel_character` (`novel_id`, `character_name`), ALGORITHM=INPLACE, LOCK=NONE');

CALL add_index_if_missing('novel_folder', 'idx_folder_novel_parent_sort_id',
    'ALTER TABLE `novel_folder` ADD INDEX `idx_folder_novel_parent_sort_id` (`novel_id`, `parent_id`, `sort_order`, `id`), ALGORITHM=INPLACE, LOCK=NONE');
CALL add_index_if_missing('novel_folders', 'idx_folders_novel_parent_sort_id',
    'ALTER TABLE `novel_folders` ADD INDEX `idx_folders_novel_parent_sort_id` (`novel_id`, `parent_id`, `sort_order`, `id`), ALGORITHM=INPLACE, LOCK=NONE');
CALL add_index_if_missing('novel_document', 'idx_document_folder_sort_id',
    'ALTER TABLE `novel_document` ADD INDEX `idx_document_folder_sort_id` (`folder_id`, `sort_order`, `id`), ALGORITHM=INPLACE, LOCK=NONE');
CALL add_index_if_missing('novel_document', 'idx_document_novel_updated_id',
    'ALTER TABLE `novel_document` ADD INDEX `idx_document_novel_updated_id` (`novel_id`, `updated_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE');
CALL add_index_if_missing('novel_document', 'idx_document_novel_title_updated_id',
    'ALTER TABLE `novel_document` ADD INDEX `idx_document_novel_title_updated_id` (`novel_id`, `title`, `updated_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE');
CALL add_index_if_missing('novel_documents', 'idx_documents_folder_sort_id',
    'ALTER TABLE `novel_documents` ADD INDEX `idx_documents_folder_sort_id` (`folder_id`, `sort_order`, `id`), ALGORITHM=INPLACE, LOCK=NONE');
CALL add_index_if_missing('novel_documents', 'idx_documents_novel_updated_id',
    'ALTER TABLE `novel_documents` ADD INDEX `idx_documents_novel_updated_id` (`novel_id`, `updated_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE');
CALL add_index_if_missing('novel_documents', 'idx_documents_novel_title_updated_id',
    'ALTER TABLE `novel_documents` ADD INDEX `idx_documents_novel_title_updated_id` (`novel_id`, `title`, `updated_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE');
CALL add_index_if_missing('reference_file', 'idx_reference_novel_created_id',
    'ALTER TABLE `reference_file` ADD INDEX `idx_reference_novel_created_id` (`novel_id`, `created_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE');
CALL add_index_if_missing('writing_version_history', 'idx_wvh_chapter_created_id',
    'ALTER TABLE `writing_version_history` ADD INDEX `idx_wvh_chapter_created_id` (`chapter_id`, `created_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE');
CALL add_index_if_missing('writing_version_history', 'idx_wvh_document_created_id',
    'ALTER TABLE `writing_version_history` ADD INDEX `idx_wvh_document_created_id` (`document_id`, `created_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE');

-- AI/model/task tables: task center filters, model selection, and chat history.
CALL add_index_if_missing('ai_generator', 'idx_ai_generator_status_category_sort',
    'ALTER TABLE `ai_generator` ADD INDEX `idx_ai_generator_status_category_sort` (`status`, `category`, `sort_order`, `id`), ALGORITHM=INPLACE, LOCK=NONE');
CALL add_index_if_missing('ai_model', 'idx_ai_model_available_default_sort',
    'ALTER TABLE `ai_model` ADD INDEX `idx_ai_model_available_default_sort` (`available`, `is_default`, `sort_order`, `id`), ALGORITHM=INPLACE, LOCK=NONE');
CALL add_index_if_missing('ai_conversation', 'idx_ai_conversation_novel_created_id',
    'ALTER TABLE `ai_conversation` ADD INDEX `idx_ai_conversation_novel_created_id` (`novel_id`, `created_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE');
CALL add_index_if_missing('ai_conversations', 'idx_ai_conversations_novel_created_id',
    'ALTER TABLE `ai_conversations` ADD INDEX `idx_ai_conversations_novel_created_id` (`novel_id`, `created_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE');

CALL add_index_if_missing('ai_tasks', 'idx_ai_tasks_status_created_id',
    'ALTER TABLE `ai_tasks` ADD INDEX `idx_ai_tasks_status_created_id` (`status`, `created_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE');
CALL add_index_if_missing('ai_tasks', 'idx_ai_tasks_type_created_id',
    'ALTER TABLE `ai_tasks` ADD INDEX `idx_ai_tasks_type_created_id` (`type`, `created_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE');
CALL add_index_if_missing('ai_tasks', 'idx_ai_tasks_novel_created_id',
    'ALTER TABLE `ai_tasks` ADD INDEX `idx_ai_tasks_novel_created_id` (`novel_id`, `created_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE');
CALL add_index_if_missing('ai_tasks', 'idx_ai_tasks_user_created_id',
    'ALTER TABLE `ai_tasks` ADD INDEX `idx_ai_tasks_user_created_id` (`user_id`, `created_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE');
CALL add_index_if_missing('ai_tasks', 'idx_ai_tasks_created_by_created_id',
    'ALTER TABLE `ai_tasks` ADD INDEX `idx_ai_tasks_created_by_created_id` (`created_by`, `created_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE');

-- Credits/orders: balance pages, daily/monthly consumption, order polling, redeem usage.
CALL add_index_if_missing('credit_transactions', 'idx_credit_tx_user_type_created',
    'ALTER TABLE `credit_transactions` ADD INDEX `idx_credit_tx_user_type_created` (`user_id`, `type`, `created_at`), ALGORITHM=INPLACE, LOCK=NONE');
CALL add_index_if_missing('credit_recharge_orders', 'idx_recharge_status_expired_id',
    'ALTER TABLE `credit_recharge_orders` ADD INDEX `idx_recharge_status_expired_id` (`status`, `expired_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE');
CALL add_index_if_missing('credit_recharge_orders', 'idx_recharge_user_created_id',
    'ALTER TABLE `credit_recharge_orders` ADD INDEX `idx_recharge_user_created_id` (`user_id`, `created_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE');
CALL add_index_if_missing('credit_redeem_code_usages', 'idx_redeem_usage_code_user',
    'ALTER TABLE `credit_redeem_code_usages` ADD INDEX `idx_redeem_usage_code_user` (`redeem_code_id`, `user_id`), ALGORITHM=INPLACE, LOCK=NONE');
CALL add_index_if_missing('credit_redeem_code_usages', 'idx_redeem_usage_user_created',
    'ALTER TABLE `credit_redeem_code_usages` ADD INDEX `idx_redeem_usage_user_created` (`user_id`, `created_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE');

-- Notification center: visible notification joins and unread/list ordering.
CALL add_index_if_missing('notifications', 'idx_notifications_visible_window',
    'ALTER TABLE `notifications` ADD INDEX `idx_notifications_visible_window` (`status`, `receiver_type`, `publish_time`, `expire_time`, `id`), ALGORITHM=INPLACE, LOCK=NONE');
CALL add_index_if_missing('notifications', 'idx_notifications_status_published_id',
    'ALTER TABLE `notifications` ADD INDEX `idx_notifications_status_published_id` (`status`, `published_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE');

-- Prompt templates: category/type/user filters plus stable ordering.
CALL add_index_if_missing('prompt_templates', 'idx_prompt_templates_filter_order',
    'ALTER TABLE `prompt_templates` ADD INDEX `idx_prompt_templates_filter_order` (`type`, `user_id`, `category`, `is_active`, `is_default`, `sort_order`, `id`), ALGORITHM=INPLACE, LOCK=NONE');
CALL add_index_if_missing('prompt_templates', 'idx_prompt_templates_category_order',
    'ALTER TABLE `prompt_templates` ADD INDEX `idx_prompt_templates_category_order` (`category`, `is_active`, `is_default`, `sort_order`, `id`), ALGORITHM=INPLACE, LOCK=NONE');

-- Long-novel graph memory. These avoid scanning all graph rows for a novel during chapter generation.
CALL add_index_if_missing('graph_event', 'idx_graph_event_novel_importance_chapter',
    'ALTER TABLE `graph_event` ADD INDEX `idx_graph_event_novel_importance_chapter` (`novel_id`, `importance`, `chapter_number`, `id`), ALGORITHM=INPLACE, LOCK=NONE');
CALL add_index_if_missing('graph_foreshadowing', 'idx_graph_foreshadowing_active_window',
    'ALTER TABLE `graph_foreshadowing` ADD INDEX `idx_graph_foreshadowing_active_window` (`novel_id`, `status`, `introduced_chapter`, `planned_reveal_chapter`, `id`), ALGORITHM=INPLACE, LOCK=NONE');
CALL add_index_if_missing('graph_open_quest', 'idx_graph_open_quest_active_due',
    'ALTER TABLE `graph_open_quest` ADD INDEX `idx_graph_open_quest_active_due` (`novel_id`, `status`, `due_by_chapter`, `last_updated_chapter`, `id`), ALGORITHM=INPLACE, LOCK=NONE');
CALL add_index_if_missing('graph_plotline', 'idx_graph_plotline_priority_touch',
    'ALTER TABLE `graph_plotline` ADD INDEX `idx_graph_plotline_priority_touch` (`novel_id`, `priority`, `last_touched_chapter`, `id`), ALGORITHM=INPLACE, LOCK=NONE');
CALL add_index_if_missing('graph_relationship_state', 'idx_graph_rel_char_a_strength',
    'ALTER TABLE `graph_relationship_state` ADD INDEX `idx_graph_rel_char_a_strength` (`novel_id`, `character_a`, `strength`, `id`), ALGORITHM=INPLACE, LOCK=NONE');
CALL add_index_if_missing('graph_relationship_state', 'idx_graph_rel_char_b_strength',
    'ALTER TABLE `graph_relationship_state` ADD INDEX `idx_graph_rel_char_b_strength` (`novel_id`, `character_b`, `strength`, `id`), ALGORITHM=INPLACE, LOCK=NONE');
CALL add_index_if_missing('graph_world_rule', 'idx_graph_world_rule_applicable',
    'ALTER TABLE `graph_world_rule` ADD INDEX `idx_graph_world_rule_applicable` (`novel_id`, `applicable_chapter`, `importance`, `id`), ALGORITHM=INPLACE, LOCK=NONE');
CALL add_index_if_missing('volume_chapter_outlines', 'idx_vco_volume_global_chapter_id',
    'ALTER TABLE `volume_chapter_outlines` ADD INDEX `idx_vco_volume_global_chapter_id` (`volume_id`, `global_chapter_number`, `chapter_in_volume`, `id`), ALGORITHM=INPLACE, LOCK=NONE');
CALL add_index_if_missing('volume_chapter_outlines', 'idx_vco_novel_global_id',
    'ALTER TABLE `volume_chapter_outlines` ADD INDEX `idx_vco_novel_global_id` (`novel_id`, `global_chapter_number`, `id`), ALGORITHM=INPLACE, LOCK=NONE');

-- Short novel/video workflow lists and logs.
CALL add_index_if_missing('workflow_logs', 'idx_workflow_logs_novel_created_id',
    'ALTER TABLE `workflow_logs` ADD INDEX `idx_workflow_logs_novel_created_id` (`novel_id`, `created_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE');
CALL add_index_if_missing('video_script_logs', 'idx_video_logs_script_created_id',
    'ALTER TABLE `video_script_logs` ADD INDEX `idx_video_logs_script_created_id` (`script_id`, `created_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE');
CALL add_index_if_missing('video_script_logs', 'idx_video_logs_script_episode_created',
    'ALTER TABLE `video_script_logs` ADD INDEX `idx_video_logs_script_episode_created` (`script_id`, `episode_number`, `created_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE');

-- Auth/config/log cleanup.
CALL add_index_if_missing('verification_codes', 'idx_verification_email_type_code_used_exp',
    'ALTER TABLE `verification_codes` ADD INDEX `idx_verification_email_type_code_used_exp` (`email`, `type`, `code`, `used`, `expires_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE');
CALL add_index_if_missing('verification_codes', 'idx_verification_email_created_id',
    'ALTER TABLE `verification_codes` ADD INDEX `idx_verification_email_created_id` (`email`, `created_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE');
CALL add_index_if_missing('user_auth_activity_logs', 'idx_auth_logs_user_created_id',
    'ALTER TABLE `user_auth_activity_logs` ADD INDEX `idx_auth_logs_user_created_id` (`user_id`, `created_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE');
CALL add_index_if_missing('ai_model_call_logs', 'idx_ai_call_logs_created_id',
    'ALTER TABLE `ai_model_call_logs` ADD INDEX `idx_ai_call_logs_created_id` (`created_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE');

CALL analyze_table_if_exists('novels');
CALL analyze_table_if_exists('chapters');
CALL analyze_table_if_exists('novel_outlines');
CALL analyze_table_if_exists('novel_volumes');
CALL analyze_table_if_exists('novel_folder');
CALL analyze_table_if_exists('novel_folders');
CALL analyze_table_if_exists('novel_document');
CALL analyze_table_if_exists('novel_documents');
CALL analyze_table_if_exists('volume_chapter_outlines');
CALL analyze_table_if_exists('ai_tasks');
CALL analyze_table_if_exists('credit_transactions');
CALL analyze_table_if_exists('notifications');
CALL analyze_table_if_exists('prompt_templates');
CALL analyze_table_if_exists('graph_event');
CALL analyze_table_if_exists('graph_foreshadowing');
CALL analyze_table_if_exists('graph_open_quest');
CALL analyze_table_if_exists('graph_plotline');
CALL analyze_table_if_exists('graph_relationship_state');
CALL analyze_table_if_exists('short_novels');
CALL analyze_table_if_exists('video_scripts');
CALL analyze_table_if_exists('verification_codes');

DROP PROCEDURE IF EXISTS add_index_if_missing;
DROP PROCEDURE IF EXISTS analyze_table_if_exists;
