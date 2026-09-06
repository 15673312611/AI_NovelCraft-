SET FOREIGN_KEY_CHECKS = 0;

CREATE TABLE IF NOT EXISTS `admin_operation_logs` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `username` varchar(191) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL,
  `action` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL,
  `module` varchar(100) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL,
  `ip` varchar(64) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL,
  `status_code` int NOT NULL DEFAULT '200',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`) USING BTREE,
  KEY `idx_admin_operation_logs_created_at` (`created_at`) USING BTREE,
  KEY `idx_admin_operation_logs_username` (`username`) USING BTREE,
  KEY `idx_admin_operation_logs_module` (`module`) USING BTREE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci ROW_FORMAT=DYNAMIC;

CREATE TABLE IF NOT EXISTS `ai_model_call_logs` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `task_type` varchar(128) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `scene_key` varchar(128) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `scene_label` varchar(128) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `requested_model` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL,
  `attempt_type` varchar(32) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'PRIMARY',
  `success` tinyint(1) NOT NULL DEFAULT '0',
  `error_type` varchar(128) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `error_message` varchar(500) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `duration_ms` bigint DEFAULT NULL,
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`) USING BTREE,
  KEY `idx_ai_model_call_logs_model_time` (`requested_model`,`created_at`) USING BTREE,
  KEY `idx_ai_model_call_logs_scene_time` (`scene_key`,`created_at`) USING BTREE,
  KEY `idx_ai_model_call_logs_success_time` (`success`,`created_at`) USING BTREE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci ROW_FORMAT=DYNAMIC;

CREATE TABLE IF NOT EXISTS `characters` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `name` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '角色名称',
  `alias` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT '别名',
  `description` text CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci COMMENT '人物描述',
  `appearance` text CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci COMMENT '外貌',
  `personality` text CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci COMMENT '性格',
  `background` text CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci COMMENT '背景',
  `motivation` text CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci COMMENT '动机',
  `goals` text CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci COMMENT '目标',
  `conflicts` text CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci COMMENT '冲突',
  `relationships` text CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci COMMENT '关系网',
  `character_arc` text CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci COMMENT '角色弧光',
  `is_protagonist` tinyint(1) DEFAULT '0' COMMENT '是否主角',
  `is_antagonist` tinyint(1) DEFAULT '0' COMMENT '是否反派',
  `is_major_character` tinyint(1) DEFAULT '0' COMMENT '是否重要角色',
  `first_appearance_chapter` int DEFAULT NULL COMMENT '首次出现章',
  `last_appearance_chapter` int DEFAULT NULL COMMENT '最近出现章',
  `appearance_count` int DEFAULT '0' COMMENT '出场次数',
  `character_type` varchar(32) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci DEFAULT 'MINOR' COMMENT 'PROTAGONIST/MAJOR/MINOR/TEMPORARY',
  `status` varchar(32) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci DEFAULT 'ACTIVE' COMMENT 'ACTIVE/INACTIVE/DECEASED/MISSING',
  `importance_score` int DEFAULT '0' COMMENT '重要性评分(0-100)',
  `tags` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT '标签',
  `character_image_url` varchar(512) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT '角色头像URL',
  `novel_id` bigint NOT NULL COMMENT '所属小说ID',
  `created_at` timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`) USING BTREE,
  KEY `idx_characters_novel_id` (`novel_id`) USING BTREE,
  KEY `idx_characters_type` (`character_type`) USING BTREE,
  KEY `idx_characters_updated_at` (`updated_at`) USING BTREE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci ROW_FORMAT=DYNAMIC COMMENT='小说角色表';

CREATE TABLE IF NOT EXISTS `credit_redeem_codes` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `code` varchar(64) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '兑换码',
  `name` varchar(120) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '兑换码名称',
  `credits` decimal(12,4) NOT NULL DEFAULT '0.0000' COMMENT '到账字数',
  `description` varchar(500) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT '说明',
  `status` varchar(20) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'ACTIVE' COMMENT 'ACTIVE/DISABLED/USED/EXPIRED',
  `expires_at` datetime DEFAULT NULL COMMENT '过期时间',
  `used_by` bigint DEFAULT NULL COMMENT '兑换用户ID',
  `used_at` datetime DEFAULT NULL COMMENT '兑换时间',
  `used_count` int NOT NULL DEFAULT '0',
  `max_total_uses` int DEFAULT NULL,
  `max_uses_per_user` int NOT NULL DEFAULT '1',
  `created_by` bigint DEFAULT NULL COMMENT '创建管理员ID',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`) USING BTREE,
  UNIQUE KEY `uk_credit_redeem_codes_code` (`code`) USING BTREE,
  KEY `idx_credit_redeem_codes_status` (`status`) USING BTREE,
  KEY `idx_credit_redeem_codes_expires_at` (`expires_at`) USING BTREE,
  KEY `idx_credit_redeem_codes_used_by` (`used_by`) USING BTREE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci ROW_FORMAT=DYNAMIC COMMENT='兑换码表';

CREATE TABLE IF NOT EXISTS `credit_redeem_code_usages` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `redeem_code_id` bigint NOT NULL,
  `user_id` bigint NOT NULL,
  `code` varchar(64) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL,
  `credits` decimal(12,4) NOT NULL DEFAULT '0.0000',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`) USING BTREE,
  KEY `idx_credit_redeem_code_usages_code_id` (`redeem_code_id`) USING BTREE,
  KEY `idx_credit_redeem_code_usages_user_id` (`user_id`) USING BTREE,
  KEY `idx_credit_redeem_code_usages_code` (`code`) USING BTREE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci ROW_FORMAT=DYNAMIC;

CREATE TABLE IF NOT EXISTS `notifications` (
  `id` bigint NOT NULL AUTO_INCREMENT COMMENT '通知ID',
  `title` varchar(120) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '通知标题',
  `summary` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT '列表摘要，不查正文时展示',
  `content` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '通知正文，详情页按需查询',
  `content_format` varchar(16) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'HTML' COMMENT '正文格式：HTML/MARKDOWN/TEXT',
  `category` varchar(32) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'SYSTEM' COMMENT '通知分类：SYSTEM/ACTIVITY/CREDIT/SECURITY/OTHER',
  `priority` tinyint NOT NULL DEFAULT '0' COMMENT '优先级，数值越大越靠前',
  `receiver_type` varchar(16) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'ALL' COMMENT '接收范围：ALL/USER',
  `status` varchar(16) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'DRAFT' COMMENT '状态：DRAFT/PUBLISHED/REVOKED',
  `action_text` varchar(32) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT '操作按钮文案',
  `action_url` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT '跳转地址',
  `publish_time` datetime DEFAULT NULL COMMENT '计划生效时间',
  `expire_time` datetime DEFAULT NULL COMMENT '过期时间，NULL 表示不过期',
  `created_by` bigint NOT NULL COMMENT '创建管理员ID',
  `published_by` bigint DEFAULT NULL COMMENT '发布管理员ID',
  `published_at` datetime DEFAULT NULL COMMENT '实际发布时间',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  PRIMARY KEY (`id`) USING BTREE,
  KEY `idx_notifications_status_publish` (`status`,`publish_time`) USING BTREE,
  KEY `idx_notifications_receiver_status` (`receiver_type`,`status`,`publish_time`) USING BTREE,
  KEY `idx_notifications_expire_time` (`expire_time`) USING BTREE,
  KEY `idx_notifications_created_by` (`created_by`) USING BTREE,
  KEY `idx_notifications_published_by` (`published_by`) USING BTREE,
  CONSTRAINT `fk_notifications_created_by` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_notifications_published_by` FOREIGN KEY (`published_by`) REFERENCES `users` (`id`) ON DELETE SET NULL ON UPDATE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci ROW_FORMAT=DYNAMIC COMMENT='通知主表';

CREATE TABLE IF NOT EXISTS `notification_target_users` (
  `id` bigint NOT NULL AUTO_INCREMENT COMMENT '主键ID',
  `notification_id` bigint NOT NULL COMMENT '通知ID',
  `user_id` bigint NOT NULL COMMENT '目标用户ID',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  PRIMARY KEY (`id`) USING BTREE,
  UNIQUE KEY `uk_notification_target_user` (`notification_id`,`user_id`) USING BTREE,
  KEY `idx_target_users_user_id` (`user_id`,`notification_id`) USING BTREE,
  CONSTRAINT `fk_notification_target_users_notification` FOREIGN KEY (`notification_id`) REFERENCES `notifications` (`id`) ON DELETE CASCADE ON UPDATE RESTRICT,
  CONSTRAINT `fk_notification_target_users_user` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE CASCADE ON UPDATE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci ROW_FORMAT=DYNAMIC COMMENT='指定用户接收表';

CREATE TABLE IF NOT EXISTS `notification_user_status` (
  `id` bigint NOT NULL AUTO_INCREMENT COMMENT '主键ID',
  `notification_id` bigint NOT NULL COMMENT '通知ID',
  `user_id` bigint NOT NULL COMMENT '用户ID',
  `read_at` datetime DEFAULT NULL COMMENT '已读时间，NULL 表示未读',
  `read_source` varchar(16) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT '已读来源：DETAIL/BATCH',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  PRIMARY KEY (`id`) USING BTREE,
  UNIQUE KEY `uk_notification_user` (`notification_id`,`user_id`) USING BTREE,
  KEY `idx_notification_user_status_user_read` (`user_id`,`read_at`,`notification_id`) USING BTREE,
  KEY `idx_notification_user_status_notification` (`notification_id`,`user_id`) USING BTREE,
  CONSTRAINT `fk_notification_user_status_notification` FOREIGN KEY (`notification_id`) REFERENCES `notifications` (`id`) ON DELETE CASCADE ON UPDATE RESTRICT,
  CONSTRAINT `fk_notification_user_status_user` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE CASCADE ON UPDATE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci ROW_FORMAT=DYNAMIC COMMENT='用户通知状态表';

CREATE TABLE IF NOT EXISTS `novel_character_profiles` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `novel_id` bigint NOT NULL,
  `name` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL,
  `first_appearance` int DEFAULT NULL,
  `last_appearance` int DEFAULT NULL,
  `appearance_count` int NOT NULL DEFAULT '1',
  `status` varchar(32) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `status_change_chapter` int DEFAULT NULL,
  `personality_traits` text CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci,
  `key_events` text CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci,
  `relationships` text CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci,
  `actions_history` text CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci,
  `importance_score` int DEFAULT '0',
  `created_time` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_time` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`) USING BTREE,
  UNIQUE KEY `uk_character_profiles_novel_name` (`novel_id`,`name`) USING BTREE,
  KEY `idx_character_profiles_novel_id` (`novel_id`) USING BTREE,
  KEY `idx_character_profiles_status` (`status`) USING BTREE,
  KEY `idx_character_profiles_last_appearance` (`last_appearance`) USING BTREE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci ROW_FORMAT=DYNAMIC;

CREATE TABLE IF NOT EXISTS `novel_chronicle` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `novel_id` bigint NOT NULL,
  `chapter_number` int NOT NULL,
  `events` text CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci,
  `timeline_info` text CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci,
  `event_type` varchar(64) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `importance_level` int DEFAULT NULL,
  `created_time` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`) USING BTREE,
  KEY `idx_novel_chronicle_novel_id` (`novel_id`) USING BTREE,
  KEY `idx_novel_chronicle_chapter_number` (`chapter_number`) USING BTREE,
  KEY `idx_novel_chronicle_event_type` (`event_type`) USING BTREE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci ROW_FORMAT=DYNAMIC;

CREATE TABLE IF NOT EXISTS `novel_world_dictionary` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `novel_id` bigint NOT NULL,
  `term` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL,
  `type` varchar(64) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `first_mention` int DEFAULT NULL,
  `description` text CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci,
  `context_info` text CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci,
  `usage_count` int NOT NULL DEFAULT '1',
  `is_important` tinyint(1) NOT NULL DEFAULT '0',
  `created_time` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_time` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`) USING BTREE,
  UNIQUE KEY `uk_world_dictionary_novel_term` (`novel_id`,`term`) USING BTREE,
  KEY `idx_world_dictionary_novel_id` (`novel_id`) USING BTREE,
  KEY `idx_world_dictionary_type` (`type`) USING BTREE,
  KEY `idx_world_dictionary_first_mention` (`first_mention`) USING BTREE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci ROW_FORMAT=DYNAMIC;

CREATE TABLE IF NOT EXISTS `user_auth_activity_logs` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `user_id` bigint NOT NULL,
  `event_type` varchar(32) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL,
  `browser_id` varchar(128) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `fingerprint_hash` varchar(128) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `ip_address` varchar(64) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `user_agent` varchar(512) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `platform` varchar(128) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `language` varchar(64) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `timezone` varchar(64) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `screen_resolution` varchar(64) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `device_memory` varchar(32) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `hardware_concurrency` varchar(32) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `touch_points` varchar(32) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `fingerprint_payload` text CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci,
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`) USING BTREE,
  KEY `idx_user_auth_activity_logs_user_id` (`user_id`) USING BTREE,
  KEY `idx_user_auth_activity_logs_event_type` (`event_type`) USING BTREE,
  KEY `idx_user_auth_activity_logs_browser_id` (`browser_id`) USING BTREE,
  KEY `idx_user_auth_activity_logs_fingerprint_hash` (`fingerprint_hash`) USING BTREE,
  KEY `idx_user_auth_activity_logs_ip_address` (`ip_address`) USING BTREE,
  KEY `idx_user_auth_activity_logs_created_at` (`created_at`) USING BTREE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci ROW_FORMAT=DYNAMIC;

SET @ddl = IF(
  EXISTS(
    SELECT 1
    FROM information_schema.columns
    WHERE table_schema = DATABASE()
      AND table_name = 'novels'
      AND column_name = 'outline_context_mode'
  ),
  'SELECT 1',
  "ALTER TABLE `novels` ADD COLUMN `outline_context_mode` varchar(16) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'SIMPLIFIED' COMMENT '写作页大纲上下文模式：SIMPLIFIED/FULL' AFTER `outline`"
);
PREPARE stmt FROM @ddl;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

SET @ddl = IF(
  EXISTS(
    SELECT 1
    FROM information_schema.columns
    WHERE table_schema = DATABASE()
      AND table_name = 'volume_character_profiles'
      AND column_name = 'role_function_in_volume'
  ),
  'SELECT 1',
  "ALTER TABLE `volume_character_profiles` ADD COLUMN `role_function_in_volume` text CHARACTER SET utf8mb4 COLLATE utf8mb4_general_ci AFTER `character_name`"
);
PREPARE stmt FROM @ddl;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

SET @ddl = IF(
  EXISTS(
    SELECT 1
    FROM information_schema.columns
    WHERE table_schema = DATABASE()
      AND table_name = 'volume_character_profiles'
      AND column_name = 'hidden_trump_card'
  ),
  'SELECT 1',
  "ALTER TABLE `volume_character_profiles` ADD COLUMN `hidden_trump_card` text CHARACTER SET utf8mb4 COLLATE utf8mb4_general_ci AFTER `core_motivation`"
);
PREPARE stmt FROM @ddl;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

SET @ddl = IF(
  EXISTS(
    SELECT 1
    FROM information_schema.columns
    WHERE table_schema = DATABASE()
      AND table_name = 'volume_character_profiles'
      AND column_name = 'relationship_matrix'
  ),
  'SELECT 1',
  "ALTER TABLE `volume_character_profiles` ADD COLUMN `relationship_matrix` text CHARACTER SET utf8mb4 COLLATE utf8mb4_general_ci AFTER `stance_relationships`"
);
PREPARE stmt FROM @ddl;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

SET @ddl = IF(
  EXISTS(
    SELECT 1
    FROM information_schema.columns
    WHERE table_schema = DATABASE()
      AND table_name = 'volume_character_profiles'
      AND column_name = 'irreconcilable_conflicts'
  ),
  'SELECT 1',
  "ALTER TABLE `volume_character_profiles` ADD COLUMN `irreconcilable_conflicts` text CHARACTER SET utf8mb4 COLLATE utf8mb4_general_ci AFTER `relationship_matrix`"
);
PREPARE stmt FROM @ddl;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

SET FOREIGN_KEY_CHECKS = 1;
