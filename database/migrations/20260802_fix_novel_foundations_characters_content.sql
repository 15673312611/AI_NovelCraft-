-- Repairs databases that ran only 20260715_create_novel_foundation_assets.sql.
-- That original table does not contain characters_content, which the active
-- outline -> highlights -> characters workflow reads after streaming.
SET @sql = IF(
  EXISTS(
    SELECT 1
    FROM information_schema.COLUMNS
    WHERE TABLE_SCHEMA = DATABASE()
      AND TABLE_NAME = 'novel_foundations'
      AND COLUMN_NAME = 'characters_content'
  ),
  'SELECT 1',
  'ALTER TABLE novel_foundations ADD COLUMN characters_content LONGTEXT NULL AFTER satisfaction_status'
);
PREPARE stmt FROM @sql;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;
