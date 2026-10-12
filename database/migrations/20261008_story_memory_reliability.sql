-- The Go backend also creates/updates these tables at startup.
CREATE TABLE IF NOT EXISTS chapter_memory_jobs (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    novel_id BIGINT NOT NULL,
    chapter_number BIGINT NOT NULL,
    source_hash VARCHAR(64),
    accepted_hash VARCHAR(64),
    source_content LONGTEXT,
    state VARCHAR(20),
    last_error TEXT,
    attempt_count BIGINT NOT NULL DEFAULT 0,
    review_required BOOLEAN NOT NULL DEFAULT FALSE,
    updated_at DATETIME(3),
    UNIQUE KEY memory_chapter (novel_id, chapter_number)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS story_memory_archives (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    novel_id BIGINT NOT NULL,
    chapter_number BIGINT NOT NULL,
    source_hash VARCHAR(64) NOT NULL,
    state_json LONGTEXT,
    created_at DATETIME(3),
    UNIQUE KEY memory_revision (novel_id, chapter_number, source_hash)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
