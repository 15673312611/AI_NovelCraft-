-- Runtime index optimization for SQL clients that do not handle procedures/delimiters well.
-- No stored procedures, no DELIMITER, no ANALYZE TABLE.
-- Each block skips automatically when the table is missing or the index already exists.

-- novels.idx_novels_created_updated_id
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'novels'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'novels' AND index_name = 'idx_novels_created_updated_id'
            LIMIT 1
        ),
        'ALTER TABLE `novels` ADD INDEX `idx_novels_created_updated_id` (`created_by`, `updated_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

-- novels.idx_novels_author_updated_id
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'novels'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'novels' AND index_name = 'idx_novels_author_updated_id'
            LIMIT 1
        ),
        'ALTER TABLE `novels` ADD INDEX `idx_novels_author_updated_id` (`author_id`, `updated_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

-- chapters.idx_chapters_novel_chapter_order_id
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'chapters'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'chapters' AND index_name = 'idx_chapters_novel_chapter_order_id'
            LIMIT 1
        ),
        'ALTER TABLE `chapters` ADD INDEX `idx_chapters_novel_chapter_order_id` (`novel_id`, `chapter_number`, `order_num`, `id`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

-- chapters.idx_chapters_novel_updated_id
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'chapters'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'chapters' AND index_name = 'idx_chapters_novel_updated_id'
            LIMIT 1
        ),
        'ALTER TABLE `chapters` ADD INDEX `idx_chapters_novel_updated_id` (`novel_id`, `updated_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

-- novel_outlines.idx_outlines_novel_status_updated_id
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'novel_outlines'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'novel_outlines' AND index_name = 'idx_outlines_novel_status_updated_id'
            LIMIT 1
        ),
        'ALTER TABLE `novel_outlines` ADD INDEX `idx_outlines_novel_status_updated_id` (`novel_id`, `status`, `updated_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

-- novel_volumes.idx_volumes_novel_volume_id
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'novel_volumes'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'novel_volumes' AND index_name = 'idx_volumes_novel_volume_id'
            LIMIT 1
        ),
        'ALTER TABLE `novel_volumes` ADD INDEX `idx_volumes_novel_volume_id` (`novel_id`, `volume_number`, `id`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

-- novel_volumes.idx_volumes_novel_chapter_range
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'novel_volumes'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'novel_volumes' AND index_name = 'idx_volumes_novel_chapter_range'
            LIMIT 1
        ),
        'ALTER TABLE `novel_volumes` ADD INDEX `idx_volumes_novel_chapter_range` (`novel_id`, `chapter_start`, `chapter_end`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

-- volume_character_profiles.idx_vcp_novel_character
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'volume_character_profiles'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'volume_character_profiles' AND index_name = 'idx_vcp_novel_character'
            LIMIT 1
        ),
        'ALTER TABLE `volume_character_profiles` ADD INDEX `idx_vcp_novel_character` (`novel_id`, `character_name`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

-- novel_folder.idx_folder_novel_parent_sort_id
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'novel_folder'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'novel_folder' AND index_name = 'idx_folder_novel_parent_sort_id'
            LIMIT 1
        ),
        'ALTER TABLE `novel_folder` ADD INDEX `idx_folder_novel_parent_sort_id` (`novel_id`, `parent_id`, `sort_order`, `id`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

-- novel_document.idx_document_folder_sort_id
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'novel_document'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'novel_document' AND index_name = 'idx_document_folder_sort_id'
            LIMIT 1
        ),
        'ALTER TABLE `novel_document` ADD INDEX `idx_document_folder_sort_id` (`folder_id`, `sort_order`, `id`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

-- novel_document.idx_document_novel_updated_id
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'novel_document'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'novel_document' AND index_name = 'idx_document_novel_updated_id'
            LIMIT 1
        ),
        'ALTER TABLE `novel_document` ADD INDEX `idx_document_novel_updated_id` (`novel_id`, `updated_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

-- novel_folder.idx_document_novel_title_updated_id
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'novel_document'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'novel_document' AND index_name = 'idx_document_novel_title_updated_id'
            LIMIT 1
        ),
        'ALTER TABLE `novel_document` ADD INDEX `idx_document_novel_title_updated_id` (`novel_id`, `title`, `updated_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

-- novel_folders.idx_folders_novel_parent_sort_id
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'novel_folders'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'novel_folders' AND index_name = 'idx_folders_novel_parent_sort_id'
            LIMIT 1
        ),
        'ALTER TABLE `novel_folders` ADD INDEX `idx_folders_novel_parent_sort_id` (`novel_id`, `parent_id`, `sort_order`, `id`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

-- novel_documents.idx_documents_folder_sort_id
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'novel_documents'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'novel_documents' AND index_name = 'idx_documents_folder_sort_id'
            LIMIT 1
        ),
        'ALTER TABLE `novel_documents` ADD INDEX `idx_documents_folder_sort_id` (`folder_id`, `sort_order`, `id`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

-- novel_documents.idx_documents_novel_updated_id
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'novel_documents'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'novel_documents' AND index_name = 'idx_documents_novel_updated_id'
            LIMIT 1
        ),
        'ALTER TABLE `novel_documents` ADD INDEX `idx_documents_novel_updated_id` (`novel_id`, `updated_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

-- novel_documents.idx_documents_novel_title_updated_id
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'novel_documents'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'novel_documents' AND index_name = 'idx_documents_novel_title_updated_id'
            LIMIT 1
        ),
        'ALTER TABLE `novel_documents` ADD INDEX `idx_documents_novel_title_updated_id` (`novel_id`, `title`, `updated_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

-- reference_file.idx_reference_novel_created_id
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'reference_file'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'reference_file' AND index_name = 'idx_reference_novel_created_id'
            LIMIT 1
        ),
        'ALTER TABLE `reference_file` ADD INDEX `idx_reference_novel_created_id` (`novel_id`, `created_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

-- writing_version_history.idx_wvh_chapter_created_id
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'writing_version_history'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'writing_version_history' AND index_name = 'idx_wvh_chapter_created_id'
            LIMIT 1
        ),
        'ALTER TABLE `writing_version_history` ADD INDEX `idx_wvh_chapter_created_id` (`chapter_id`, `created_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

-- writing_version_history.idx_wvh_document_created_id
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'writing_version_history'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'writing_version_history' AND index_name = 'idx_wvh_document_created_id'
            LIMIT 1
        ),
        'ALTER TABLE `writing_version_history` ADD INDEX `idx_wvh_document_created_id` (`document_id`, `created_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

-- ai_generator.idx_ai_generator_status_category_sort
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'ai_generator'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'ai_generator' AND index_name = 'idx_ai_generator_status_category_sort'
            LIMIT 1
        ),
        'ALTER TABLE `ai_generator` ADD INDEX `idx_ai_generator_status_category_sort` (`status`, `category`, `sort_order`, `id`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

-- ai_model.idx_ai_model_available_default_sort
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'ai_model'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'ai_model' AND index_name = 'idx_ai_model_available_default_sort'
            LIMIT 1
        ),
        'ALTER TABLE `ai_model` ADD INDEX `idx_ai_model_available_default_sort` (`available`, `is_default`, `sort_order`, `id`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

-- ai_conversation.idx_ai_conversation_novel_created_id
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'ai_conversation'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'ai_conversation' AND index_name = 'idx_ai_conversation_novel_created_id'
            LIMIT 1
        ),
        'ALTER TABLE `ai_conversation` ADD INDEX `idx_ai_conversation_novel_created_id` (`novel_id`, `created_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

-- ai_conversations.idx_ai_conversations_novel_created_id
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'ai_conversations'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'ai_conversations' AND index_name = 'idx_ai_conversations_novel_created_id'
            LIMIT 1
        ),
        'ALTER TABLE `ai_conversations` ADD INDEX `idx_ai_conversations_novel_created_id` (`novel_id`, `created_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

-- ai_tasks.idx_ai_tasks_status_created_id
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'ai_tasks'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'ai_tasks' AND index_name = 'idx_ai_tasks_status_created_id'
            LIMIT 1
        ),
        'ALTER TABLE `ai_tasks` ADD INDEX `idx_ai_tasks_status_created_id` (`status`, `created_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

-- ai_tasks.idx_ai_tasks_type_created_id
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'ai_tasks'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'ai_tasks' AND index_name = 'idx_ai_tasks_type_created_id'
            LIMIT 1
        ),
        'ALTER TABLE `ai_tasks` ADD INDEX `idx_ai_tasks_type_created_id` (`type`, `created_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

-- ai_tasks.idx_ai_tasks_novel_created_id
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'ai_tasks'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'ai_tasks' AND index_name = 'idx_ai_tasks_novel_created_id'
            LIMIT 1
        ),
        'ALTER TABLE `ai_tasks` ADD INDEX `idx_ai_tasks_novel_created_id` (`novel_id`, `created_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

-- ai_tasks.idx_ai_tasks_user_created_id
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'ai_tasks'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'ai_tasks' AND index_name = 'idx_ai_tasks_user_created_id'
            LIMIT 1
        ),
        'ALTER TABLE `ai_tasks` ADD INDEX `idx_ai_tasks_user_created_id` (`user_id`, `created_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

-- ai_tasks.idx_ai_tasks_created_by_created_id
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'ai_tasks'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'ai_tasks' AND index_name = 'idx_ai_tasks_created_by_created_id'
            LIMIT 1
        ),
        'ALTER TABLE `ai_tasks` ADD INDEX `idx_ai_tasks_created_by_created_id` (`created_by`, `created_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

-- credit_transactions.idx_credit_tx_user_type_created
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'credit_transactions'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'credit_transactions' AND index_name = 'idx_credit_tx_user_type_created'
            LIMIT 1
        ),
        'ALTER TABLE `credit_transactions` ADD INDEX `idx_credit_tx_user_type_created` (`user_id`, `type`, `created_at`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

-- credit_recharge_orders.idx_recharge_status_expired_id
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'credit_recharge_orders'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'credit_recharge_orders' AND index_name = 'idx_recharge_status_expired_id'
            LIMIT 1
        ),
        'ALTER TABLE `credit_recharge_orders` ADD INDEX `idx_recharge_status_expired_id` (`status`, `expired_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

-- credit_recharge_orders.idx_recharge_user_created_id
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'credit_recharge_orders'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'credit_recharge_orders' AND index_name = 'idx_recharge_user_created_id'
            LIMIT 1
        ),
        'ALTER TABLE `credit_recharge_orders` ADD INDEX `idx_recharge_user_created_id` (`user_id`, `created_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

-- credit_redeem_code_usages.idx_redeem_usage_code_user
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'credit_redeem_code_usages'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'credit_redeem_code_usages' AND index_name = 'idx_redeem_usage_code_user'
            LIMIT 1
        ),
        'ALTER TABLE `credit_redeem_code_usages` ADD INDEX `idx_redeem_usage_code_user` (`redeem_code_id`, `user_id`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

-- credit_redeem_code_usages.idx_redeem_usage_user_created
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'credit_redeem_code_usages'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'credit_redeem_code_usages' AND index_name = 'idx_redeem_usage_user_created'
            LIMIT 1
        ),
        'ALTER TABLE `credit_redeem_code_usages` ADD INDEX `idx_redeem_usage_user_created` (`user_id`, `created_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

-- notifications.idx_notifications_visible_window
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'notifications'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'notifications' AND index_name = 'idx_notifications_visible_window'
            LIMIT 1
        ),
        'ALTER TABLE `notifications` ADD INDEX `idx_notifications_visible_window` (`status`, `receiver_type`, `publish_time`, `expire_time`, `id`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

-- notifications.idx_notifications_status_published_id
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'notifications'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'notifications' AND index_name = 'idx_notifications_status_published_id'
            LIMIT 1
        ),
        'ALTER TABLE `notifications` ADD INDEX `idx_notifications_status_published_id` (`status`, `published_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

-- prompt_templates.idx_prompt_templates_filter_order
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'prompt_templates'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'prompt_templates' AND index_name = 'idx_prompt_templates_filter_order'
            LIMIT 1
        ),
        'ALTER TABLE `prompt_templates` ADD INDEX `idx_prompt_templates_filter_order` (`type`, `user_id`, `category`, `is_active`, `is_default`, `sort_order`, `id`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

-- prompt_templates.idx_prompt_templates_category_order
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'prompt_templates'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'prompt_templates' AND index_name = 'idx_prompt_templates_category_order'
            LIMIT 1
        ),
        'ALTER TABLE `prompt_templates` ADD INDEX `idx_prompt_templates_category_order` (`category`, `is_active`, `is_default`, `sort_order`, `id`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

-- graph_event.idx_graph_event_novel_importance_chapter
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'graph_event'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'graph_event' AND index_name = 'idx_graph_event_novel_importance_chapter'
            LIMIT 1
        ),
        'ALTER TABLE `graph_event` ADD INDEX `idx_graph_event_novel_importance_chapter` (`novel_id`, `importance`, `chapter_number`, `id`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

-- graph_foreshadowing.idx_graph_foreshadowing_active_window
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'graph_foreshadowing'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'graph_foreshadowing' AND index_name = 'idx_graph_foreshadowing_active_window'
            LIMIT 1
        ),
        'ALTER TABLE `graph_foreshadowing` ADD INDEX `idx_graph_foreshadowing_active_window` (`novel_id`, `status`, `introduced_chapter`, `planned_reveal_chapter`, `id`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

-- graph_open_quest.idx_graph_open_quest_active_due
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'graph_open_quest'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'graph_open_quest' AND index_name = 'idx_graph_open_quest_active_due'
            LIMIT 1
        ),
        'ALTER TABLE `graph_open_quest` ADD INDEX `idx_graph_open_quest_active_due` (`novel_id`, `status`, `due_by_chapter`, `last_updated_chapter`, `id`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

-- graph_plotline.idx_graph_plotline_priority_touch
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'graph_plotline'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'graph_plotline' AND index_name = 'idx_graph_plotline_priority_touch'
            LIMIT 1
        ),
        'ALTER TABLE `graph_plotline` ADD INDEX `idx_graph_plotline_priority_touch` (`novel_id`, `priority`, `last_touched_chapter`, `id`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

-- graph_relationship_state.idx_graph_rel_char_a_strength
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'graph_relationship_state'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'graph_relationship_state' AND index_name = 'idx_graph_rel_char_a_strength'
            LIMIT 1
        ),
        'ALTER TABLE `graph_relationship_state` ADD INDEX `idx_graph_rel_char_a_strength` (`novel_id`, `character_a`, `strength`, `id`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

-- graph_relationship_state.idx_graph_rel_char_b_strength
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'graph_relationship_state'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'graph_relationship_state' AND index_name = 'idx_graph_rel_char_b_strength'
            LIMIT 1
        ),
        'ALTER TABLE `graph_relationship_state` ADD INDEX `idx_graph_rel_char_b_strength` (`novel_id`, `character_b`, `strength`, `id`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

-- graph_world_rule.idx_graph_world_rule_applicable
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'graph_world_rule'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'graph_world_rule' AND index_name = 'idx_graph_world_rule_applicable'
            LIMIT 1
        ),
        'ALTER TABLE `graph_world_rule` ADD INDEX `idx_graph_world_rule_applicable` (`novel_id`, `applicable_chapter`, `importance`, `id`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

-- volume_chapter_outlines.idx_vco_volume_global_chapter_id
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'volume_chapter_outlines'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'volume_chapter_outlines' AND index_name = 'idx_vco_volume_global_chapter_id'
            LIMIT 1
        ),
        'ALTER TABLE `volume_chapter_outlines` ADD INDEX `idx_vco_volume_global_chapter_id` (`volume_id`, `global_chapter_number`, `chapter_in_volume`, `id`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

-- volume_chapter_outlines.idx_vco_novel_global_id
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'volume_chapter_outlines'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'volume_chapter_outlines' AND index_name = 'idx_vco_novel_global_id'
            LIMIT 1
        ),
        'ALTER TABLE `volume_chapter_outlines` ADD INDEX `idx_vco_novel_global_id` (`novel_id`, `global_chapter_number`, `id`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

-- workflow_logs.idx_workflow_logs_novel_created_id
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'workflow_logs'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'workflow_logs' AND index_name = 'idx_workflow_logs_novel_created_id'
            LIMIT 1
        ),
        'ALTER TABLE `workflow_logs` ADD INDEX `idx_workflow_logs_novel_created_id` (`novel_id`, `created_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

-- video_script_logs.idx_video_logs_script_created_id
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'video_script_logs'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'video_script_logs' AND index_name = 'idx_video_logs_script_created_id'
            LIMIT 1
        ),
        'ALTER TABLE `video_script_logs` ADD INDEX `idx_video_logs_script_created_id` (`script_id`, `created_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

-- video_script_logs.idx_video_logs_script_episode_created
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'video_script_logs'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'video_script_logs' AND index_name = 'idx_video_logs_script_episode_created'
            LIMIT 1
        ),
        'ALTER TABLE `video_script_logs` ADD INDEX `idx_video_logs_script_episode_created` (`script_id`, `episode_number`, `created_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

-- verification_codes.idx_verification_email_type_code_used_exp
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'verification_codes'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'verification_codes' AND index_name = 'idx_verification_email_type_code_used_exp'
            LIMIT 1
        ),
        'ALTER TABLE `verification_codes` ADD INDEX `idx_verification_email_type_code_used_exp` (`email`, `type`, `code`, `used`, `expires_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

-- verification_codes.idx_verification_email_created_id
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'verification_codes'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'verification_codes' AND index_name = 'idx_verification_email_created_id'
            LIMIT 1
        ),
        'ALTER TABLE `verification_codes` ADD INDEX `idx_verification_email_created_id` (`email`, `created_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

-- user_auth_activity_logs.idx_auth_logs_user_created_id
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'user_auth_activity_logs'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'user_auth_activity_logs' AND index_name = 'idx_auth_logs_user_created_id'
            LIMIT 1
        ),
        'ALTER TABLE `user_auth_activity_logs` ADD INDEX `idx_auth_logs_user_created_id` (`user_id`, `created_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

-- ai_model_call_logs.idx_ai_call_logs_created_id
SET @runtime_index_sql = (
    SELECT IF(
        EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = DATABASE() AND table_name = 'ai_model_call_logs'
            LIMIT 1
        ) AND NOT EXISTS (
            SELECT 1 FROM information_schema.statistics
            WHERE table_schema = DATABASE() AND table_name = 'ai_model_call_logs' AND index_name = 'idx_ai_call_logs_created_id'
            LIMIT 1
        ),
        'ALTER TABLE `ai_model_call_logs` ADD INDEX `idx_ai_call_logs_created_id` (`created_at`, `id`), ALGORITHM=INPLACE, LOCK=NONE',
        'DO 0'
    )
);
PREPARE runtime_index_stmt FROM @runtime_index_sql;
EXECUTE runtime_index_stmt;
DEALLOCATE PREPARE runtime_index_stmt;

