-- Runtime startup also creates this table; no AI calls or prose writes.
CREATE TABLE IF NOT EXISTS legacy_graph_migrations (
  novel_id BIGINT NOT NULL PRIMARY KEY,
  status VARCHAR(20) NOT NULL,
  code VARCHAR(64) NOT NULL,
  through_chapter BIGINT NOT NULL DEFAULT 0,
  message VARCHAR(500) NOT NULL,
  updated_at DATETIME(3) NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
