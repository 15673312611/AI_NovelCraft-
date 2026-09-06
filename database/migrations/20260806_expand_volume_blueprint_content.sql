-- Markdown volume blueprints can exceed the 64 KiB limit of MySQL TEXT.
-- Keep the complete AI document instead of truncating or converting it.
ALTER TABLE `novel_volumes`
  MODIFY COLUMN `content_outline` LONGTEXT
  CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NULL;
