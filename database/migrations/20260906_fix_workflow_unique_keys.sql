-- Remove duplicate generated items, keeping the newest row, then enforce
-- the keys required by the workflow upsert statements.
DELETE c1 FROM short_novel_chapters c1
JOIN short_novel_chapters c2
  ON c1.novel_id = c2.novel_id
 AND c1.chapter_number = c2.chapter_number
 AND c1.id < c2.id;

DELETE e1 FROM video_script_episodes e1
JOIN video_script_episodes e2
  ON e1.script_id = e2.script_id
 AND e1.episode_number = e2.episode_number
 AND e1.id < e2.id;

SET @short_key_exists := (
  SELECT COUNT(*) FROM information_schema.statistics
  WHERE table_schema = DATABASE()
    AND table_name = 'short_novel_chapters'
    AND index_name = 'uk_novel_chapter'
);
SET @sql := IF(@short_key_exists = 0,
  'ALTER TABLE short_novel_chapters ADD UNIQUE KEY uk_novel_chapter (novel_id, chapter_number)',
  'SELECT 1');
PREPARE stmt FROM @sql;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

SET @video_key_exists := (
  SELECT COUNT(*) FROM information_schema.statistics
  WHERE table_schema = DATABASE()
    AND table_name = 'video_script_episodes'
    AND index_name = 'uk_script_episode'
);
SET @sql := IF(@video_key_exists = 0,
  'ALTER TABLE video_script_episodes ADD UNIQUE KEY uk_script_episode (script_id, episode_number)',
  'SELECT 1');
PREPARE stmt FROM @sql;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;
