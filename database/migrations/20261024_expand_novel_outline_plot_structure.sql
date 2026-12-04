-- Full-book outlines can exceed the 64 KB limit of TEXT.
ALTER TABLE novel_outlines
  MODIFY COLUMN plot_structure LONGTEXT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NULL;
