package bootstrap

const applicationErrorLogDDL = `CREATE TABLE IF NOT EXISTS application_error_logs (
 id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
 trace_id VARCHAR(64) NOT NULL, source VARCHAR(32) NOT NULL DEFAULT 'backend',
 module VARCHAR(48) NOT NULL, operation VARCHAR(100) NOT NULL,
 status VARCHAR(16) NOT NULL DEFAULT 'FAILED',
 user_id BIGINT NOT NULL DEFAULT 0, novel_id BIGINT NOT NULL DEFAULT 0,
 chapter_number INT NOT NULL DEFAULT 0, model VARCHAR(191) NOT NULL DEFAULT '',
 source_hash VARCHAR(64) NOT NULL DEFAULT '', attempt INT NOT NULL DEFAULT 0,
 error_code VARCHAR(64) NOT NULL DEFAULT '', message TEXT NOT NULL,
 details MEDIUMTEXT NOT NULL, created_at DATETIME(3) NOT NULL, resolved_at DATETIME(3) NULL,
 KEY idx_error_created (created_at, id),
 KEY idx_error_status (status, created_at),
 KEY idx_error_novel (novel_id, chapter_number, created_at),
 KEY idx_error_trace (trace_id),
 KEY idx_error_resolution (novel_id, chapter_number, operation, source_hash)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`
