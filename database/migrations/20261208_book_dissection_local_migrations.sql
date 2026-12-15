CREATE TABLE IF NOT EXISTS bd_local_migrations (
user_id BIGINT NOT NULL,
source_key CHAR(64) NOT NULL,
target_id BIGINT NOT NULL,
PRIMARY KEY (user_id, source_key)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
