SET NAMES utf8mb4;

CREATE TABLE IF NOT EXISTS `notifications` (
  `id` BIGINT NOT NULL AUTO_INCREMENT COMMENT '通知ID',
  `title` VARCHAR(120) NOT NULL COMMENT '通知标题',
  `summary` VARCHAR(255) DEFAULT NULL COMMENT '列表摘要，不查正文时展示',
  `content` LONGTEXT NOT NULL COMMENT '通知正文，详情页按需查询',
  `content_format` VARCHAR(16) NOT NULL DEFAULT 'HTML' COMMENT '正文格式：HTML/MARKDOWN/TEXT',
  `category` VARCHAR(32) NOT NULL DEFAULT 'SYSTEM' COMMENT '通知分类：SYSTEM/ACTIVITY/CREDIT/SECURITY/OTHER',
  `priority` TINYINT NOT NULL DEFAULT 0 COMMENT '优先级，数值越大越靠前',
  `receiver_type` VARCHAR(16) NOT NULL DEFAULT 'ALL' COMMENT '接收范围：ALL/USER',
  `status` VARCHAR(16) NOT NULL DEFAULT 'DRAFT' COMMENT '状态：DRAFT/PUBLISHED/REVOKED',
  `action_text` VARCHAR(32) DEFAULT NULL COMMENT '操作按钮文案',
  `action_url` VARCHAR(255) DEFAULT NULL COMMENT '跳转地址',
  `publish_time` DATETIME DEFAULT NULL COMMENT '计划生效时间',
  `expire_time` DATETIME DEFAULT NULL COMMENT '过期时间，NULL 表示不过期',
  `created_by` BIGINT NOT NULL COMMENT '创建管理员ID',
  `published_by` BIGINT DEFAULT NULL COMMENT '发布管理员ID',
  `published_at` DATETIME DEFAULT NULL COMMENT '实际发布时间',
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  PRIMARY KEY (`id`),
  KEY `idx_notifications_status_publish` (`status`, `publish_time`),
  KEY `idx_notifications_receiver_status` (`receiver_type`, `status`, `publish_time`),
  KEY `idx_notifications_expire_time` (`expire_time`),
  KEY `idx_notifications_created_by` (`created_by`),
  KEY `idx_notifications_published_by` (`published_by`),
  CONSTRAINT `fk_notifications_created_by`
    FOREIGN KEY (`created_by`) REFERENCES `users` (`id`)
    ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_notifications_published_by`
    FOREIGN KEY (`published_by`) REFERENCES `users` (`id`)
    ON DELETE SET NULL ON UPDATE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='通知主表';

CREATE TABLE IF NOT EXISTS `notification_target_users` (
  `id` BIGINT NOT NULL AUTO_INCREMENT COMMENT '主键ID',
  `notification_id` BIGINT NOT NULL COMMENT '通知ID',
  `user_id` BIGINT NOT NULL COMMENT '目标用户ID',
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_notification_target_user` (`notification_id`, `user_id`),
  KEY `idx_target_users_user_id` (`user_id`, `notification_id`),
  CONSTRAINT `fk_notification_target_users_notification`
    FOREIGN KEY (`notification_id`) REFERENCES `notifications` (`id`)
    ON DELETE CASCADE ON UPDATE RESTRICT,
  CONSTRAINT `fk_notification_target_users_user`
    FOREIGN KEY (`user_id`) REFERENCES `users` (`id`)
    ON DELETE CASCADE ON UPDATE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='指定用户接收表';

CREATE TABLE IF NOT EXISTS `notification_user_status` (
  `id` BIGINT NOT NULL AUTO_INCREMENT COMMENT '主键ID',
  `notification_id` BIGINT NOT NULL COMMENT '通知ID',
  `user_id` BIGINT NOT NULL COMMENT '用户ID',
  `read_at` DATETIME DEFAULT NULL COMMENT '已读时间，NULL 表示未读',
  `read_source` VARCHAR(16) DEFAULT NULL COMMENT '已读来源：DETAIL/BATCH',
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_notification_user` (`notification_id`, `user_id`),
  KEY `idx_notification_user_status_user_read` (`user_id`, `read_at`, `notification_id`),
  KEY `idx_notification_user_status_notification` (`notification_id`, `user_id`),
  CONSTRAINT `fk_notification_user_status_notification`
    FOREIGN KEY (`notification_id`) REFERENCES `notifications` (`id`)
    ON DELETE CASCADE ON UPDATE RESTRICT,
  CONSTRAINT `fk_notification_user_status_user`
    FOREIGN KEY (`user_id`) REFERENCES `users` (`id`)
    ON DELETE CASCADE ON UPDATE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='用户通知状态表';
