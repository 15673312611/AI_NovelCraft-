-- world_content and satisfaction_content replace the overloaded long-form
-- novel outline in the active writing flow. Character archives remain
-- independent role data, rather than part of this outline replacement.
-- Run this migration before enabling the foundation workflow in production.

CREATE TABLE IF NOT EXISTS `novel_foundations` (
  `id` BIGINT NOT NULL AUTO_INCREMENT,
  `novel_id` BIGINT NOT NULL,
  `world_content` LONGTEXT NULL,
  `world_status` VARCHAR(24) NOT NULL DEFAULT 'EMPTY',
  `satisfaction_content` LONGTEXT NULL,
  `satisfaction_status` VARCHAR(24) NOT NULL DEFAULT 'EMPTY',
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_novel_foundations_novel` (`novel_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `novel_character_archives` (
  `id` BIGINT NOT NULL AUTO_INCREMENT,
  `novel_id` BIGINT NOT NULL,
  `character_name` VARCHAR(100) NOT NULL,
  `profile_json` LONGTEXT NOT NULL,
  `current_state` LONGTEXT NULL,
  `introduced_volume_number` INT NOT NULL DEFAULT 1,
  `retired_volume_number` INT NULL,
  `is_active` TINYINT(1) NOT NULL DEFAULT 1,
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_novel_character_archives_name` (`novel_id`, `character_name`),
  KEY `idx_novel_character_archives_active` (`novel_id`, `is_active`, `introduced_volume_number`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
