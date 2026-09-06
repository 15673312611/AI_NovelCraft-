-- Chapter正文可能超过 MySQL TEXT 的 64 KiB 限制。
-- 保存完整 AI 生成内容，不截断正文。
ALTER TABLE `chapters`
  MODIFY COLUMN `content` LONGTEXT
  CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NULL;

