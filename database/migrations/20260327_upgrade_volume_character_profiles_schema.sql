CREATE TABLE IF NOT EXISTS `volume_character_profiles` (
  `id` BIGINT AUTO_INCREMENT PRIMARY KEY,
  `novel_id` BIGINT NOT NULL,
  `volume_id` BIGINT NOT NULL,
  `volume_number` INT NULL,
  `character_name` VARCHAR(64) NOT NULL,
  `role_function_in_volume` TEXT,
  `current_persona` TEXT,
  `core_motivation` TEXT,
  `hidden_trump_card` TEXT,
  `stance_relationships` TEXT,
  `relationship_matrix` TEXT,
  `irreconcilable_conflicts` TEXT,
  `unfinished_goals` TEXT,
  `behavior_bottom_line` TEXT,
  `volume_role` VARCHAR(128),
  `expected_appearance` VARCHAR(64),
  `raw_profile` LONGTEXT,
  `created_at` DATETIME DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY `uk_volume_character` (`volume_id`, `character_name`),
  KEY `idx_volume` (`volume_id`),
  KEY `idx_novel` (`novel_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

SET @sql = IF (
  EXISTS (
    SELECT 1
    FROM information_schema.COLUMNS
    WHERE TABLE_SCHEMA = DATABASE()
      AND TABLE_NAME = 'volume_character_profiles'
      AND COLUMN_NAME = 'role_function_in_volume'
  ),
  'SELECT 1',
  'ALTER TABLE `volume_character_profiles` ADD COLUMN `role_function_in_volume` TEXT AFTER `character_name`'
);
PREPARE stmt FROM @sql;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

SET @sql = IF (
  EXISTS (
    SELECT 1
    FROM information_schema.COLUMNS
    WHERE TABLE_SCHEMA = DATABASE()
      AND TABLE_NAME = 'volume_character_profiles'
      AND COLUMN_NAME = 'hidden_trump_card'
  ),
  'SELECT 1',
  'ALTER TABLE `volume_character_profiles` ADD COLUMN `hidden_trump_card` TEXT AFTER `core_motivation`'
);
PREPARE stmt FROM @sql;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

SET @sql = IF (
  EXISTS (
    SELECT 1
    FROM information_schema.COLUMNS
    WHERE TABLE_SCHEMA = DATABASE()
      AND TABLE_NAME = 'volume_character_profiles'
      AND COLUMN_NAME = 'relationship_matrix'
  ),
  'SELECT 1',
  'ALTER TABLE `volume_character_profiles` ADD COLUMN `relationship_matrix` TEXT AFTER `stance_relationships`'
);
PREPARE stmt FROM @sql;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

SET @sql = IF (
  EXISTS (
    SELECT 1
    FROM information_schema.COLUMNS
    WHERE TABLE_SCHEMA = DATABASE()
      AND TABLE_NAME = 'volume_character_profiles'
      AND COLUMN_NAME = 'irreconcilable_conflicts'
  ),
  'SELECT 1',
  'ALTER TABLE `volume_character_profiles` ADD COLUMN `irreconcilable_conflicts` TEXT AFTER `relationship_matrix`'
);
PREPARE stmt FROM @sql;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;
