-- Active foundation character archives now use the compact name/summary/description contract.
-- Legacy profile_json/current_state columns remain for old data and integrations.
SET @sql = IF (
  EXISTS (SELECT 1 FROM information_schema.COLUMNS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'novel_character_archives' AND COLUMN_NAME = 'name'),
  'SELECT 1',
  'ALTER TABLE novel_character_archives ADD COLUMN name VARCHAR(255) NULL AFTER novel_id'
);
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

SET @sql = IF (
  EXISTS (SELECT 1 FROM information_schema.COLUMNS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'novel_character_archives' AND COLUMN_NAME = 'summary'),
  'SELECT 1',
  'ALTER TABLE novel_character_archives ADD COLUMN summary TEXT NULL AFTER name'
);
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

SET @sql = IF (
  EXISTS (SELECT 1 FROM information_schema.COLUMNS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'novel_character_archives' AND COLUMN_NAME = 'description'),
  'SELECT 1',
  'ALTER TABLE novel_character_archives ADD COLUMN description LONGTEXT NULL AFTER summary'
);
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

UPDATE novel_character_archives
SET name = COALESCE(NULLIF(name, ''), character_name),
    summary = COALESCE(NULLIF(summary, ''), current_state),
    description = COALESCE(NULLIF(description, ''), profile_json)
WHERE name IS NULL OR name = '' OR summary IS NULL OR summary = '' OR description IS NULL OR description = '';
