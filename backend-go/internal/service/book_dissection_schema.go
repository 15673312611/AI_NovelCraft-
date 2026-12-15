package service

import "fmt"

// EnsureBookDissectionSchema 幂等创建拆书系统 V2 所需的全部表
func (s *Services) EnsureBookDissectionSchema() error {
	if s == nil || s.DB == nil {
		return nil
	}
	ddls := []struct {
		table string
		sql   string
	}{
		{
			table: "bd_books",
			sql: `CREATE TABLE IF NOT EXISTS bd_books (
				id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
				user_id BIGINT NOT NULL,
				title VARCHAR(200) NOT NULL,
				author VARCHAR(100) NOT NULL DEFAULT '',
				genre_tags TEXT NULL,
				word_count INT NOT NULL DEFAULT 0,
				chapter_count INT NOT NULL DEFAULT 0,
				dissected_chapter_count INT NOT NULL DEFAULT 0,
				status VARCHAR(24) NOT NULL DEFAULT 'IDLE',
				has_raw_text TINYINT(1) NOT NULL DEFAULT 1,
				mini_curve TEXT NULL,
				cover_seed INT NOT NULL DEFAULT 0,
				created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
				updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
				KEY idx_bd_books_user (user_id, updated_at)
			) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		},
		{
			table: "bd_chapters",
			sql: `CREATE TABLE IF NOT EXISTS bd_chapters (
				id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
				book_id BIGINT NOT NULL,
				chapter_no INT NOT NULL,
				title VARCHAR(255) NOT NULL DEFAULT '',
				word_count INT NOT NULL DEFAULT 0,
				paragraphs MEDIUMTEXT NULL,
				card_status VARCHAR(20) NOT NULL DEFAULT 'PENDING',
				annotated TINYINT(1) NOT NULL DEFAULT 0,
				created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
				UNIQUE KEY uk_bd_chap (book_id, chapter_no),
				KEY idx_bd_chap_book (book_id, card_status)
			) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		},
		{
			table: "bd_chapter_cards",
			sql: `CREATE TABLE IF NOT EXISTS bd_chapter_cards (
				id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
				book_id BIGINT NOT NULL,
				chapter_id BIGINT NOT NULL,
				chapter_no INT NOT NULL,
				card_json LONGTEXT NULL,
				user_edited TINYINT(1) NOT NULL DEFAULT 0,
				model_id VARCHAR(120) NOT NULL DEFAULT '',
				error_msg TEXT NULL,
				updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
				UNIQUE KEY uk_bd_card_chap (chapter_id),
				KEY idx_bd_cards_book (book_id, chapter_no)
			) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		},
		{
			table: "bd_chapter_annotations",
			sql: `CREATE TABLE IF NOT EXISTS bd_chapter_annotations (
				id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
				book_id BIGINT NOT NULL,
				chapter_id BIGINT NOT NULL,
				chapter_no INT NOT NULL,
				analysis_json LONGTEXT NULL,
				marginalia_json LONGTEXT NULL,
				user_notes_json LONGTEXT NULL,
				model_id VARCHAR(120) NOT NULL DEFAULT '',
				updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
				UNIQUE KEY uk_bd_annot_chap (chapter_id),
				KEY idx_bd_annot_book (book_id, chapter_no)
			) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		},
		{
			table: "bd_arcs",
			sql: `CREATE TABLE IF NOT EXISTS bd_arcs (
				id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
				book_id BIGINT NOT NULL,
				arc_index INT NOT NULL DEFAULT 0,
				start_no INT NOT NULL,
				end_no INT NOT NULL,
				name VARCHAR(160) NOT NULL,
				stage VARCHAR(64) NOT NULL DEFAULT '',
				goal TEXT NULL,
				obstacle TEXT NULL,
				climax_no INT NOT NULL DEFAULT 0,
				outcome TEXT NULL,
				formula TEXT NULL,
				functions_json TEXT NULL,
				deep_review_md MEDIUMTEXT NULL,
				user_adjusted TINYINT(1) NOT NULL DEFAULT 0,
				updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
				KEY idx_bd_arcs_book (book_id, start_no)
			) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		},
		{
			table: "bd_payoff_chains",
			sql: `CREATE TABLE IF NOT EXISTS bd_payoff_chains (
				id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
				book_id BIGINT NOT NULL,
				arc_id BIGINT NULL,
				name VARCHAR(160) NOT NULL,
				payoff_type VARCHAR(64) NOT NULL DEFAULT '',
				start_no INT NOT NULL DEFAULT 0,
				release_no INT NOT NULL DEFAULT 0,
				end_no INT NOT NULL DEFAULT 0,
				suppression_chapters INT NOT NULL DEFAULT 0,
				release_type VARCHAR(20) NOT NULL DEFAULT '单次',
				witness_scale VARCHAR(32) NOT NULL DEFAULT '小群',
				win_cost TEXT NULL,
				steps_json TEXT NULL,
				updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
				KEY idx_bd_payoff_book (book_id, start_no)
			) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		},
		{
			table: "bd_characters",
			sql: `CREATE TABLE IF NOT EXISTS bd_characters (
				id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
				book_id BIGINT NOT NULL,
				name VARCHAR(100) NOT NULL,
				aliases_json TEXT NULL,
				role VARCHAR(32) NOT NULL DEFAULT '',
				appearances_json TEXT NULL,
				appearance_count INT NOT NULL DEFAULT 0,
				profile_json TEXT NULL,
				relations_json TEXT NULL,
				updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
				KEY idx_bd_char_book (book_id, appearance_count)
			) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		},
		{
			table: "bd_settings",
			sql: `CREATE TABLE IF NOT EXISTS bd_settings (
				id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
				book_id BIGINT NOT NULL,
				category VARCHAR(32) NOT NULL DEFAULT '规则',
				name VARCHAR(120) NOT NULL,
				first_chapter_no INT NOT NULL DEFAULT 1,
				description TEXT NULL,
				constraint_note TEXT NULL,
				updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
				KEY idx_bd_set_book (book_id, category)
			) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		},
		{
			table: "bd_threads",
			sql: `CREATE TABLE IF NOT EXISTS bd_threads (
				id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
				book_id BIGINT NOT NULL,
				thread_key VARCHAR(160) NOT NULL,
				category VARCHAR(32) NOT NULL DEFAULT '剧情',
				plant_no INT NOT NULL DEFAULT 1,
				plant_desc TEXT NULL,
				reminds_json TEXT NULL,
				payoff_no INT NULL,
				payoff_desc TEXT NULL,
				span INT NOT NULL DEFAULT 0,
				status VARCHAR(20) NOT NULL DEFAULT 'OPEN',
				technique_note TEXT NULL,
				updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
				KEY idx_bd_thread_book (book_id, status, span)
			) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		},
		{
			table: "bd_insights",
			sql: `CREATE TABLE IF NOT EXISTS bd_insights (
				book_id BIGINT NOT NULL PRIMARY KEY,
				dna_json LONGTEXT NULL,
				golden_three_json LONGTEXT NULL,
				learn_json TEXT NULL,
				avoid_json TEXT NULL,
				metrics_json TEXT NULL,
				tension_series_json LONGTEXT NULL,
				updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
			) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		},
		{
			table: "bd_reports",
			sql: `CREATE TABLE IF NOT EXISTS bd_reports (
				id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
				book_id BIGINT NOT NULL,
				kind VARCHAR(48) NOT NULL,
				title VARCHAR(200) NOT NULL,
				summary_points_json TEXT NULL,
				content_md LONGTEXT NULL,
				status VARCHAR(20) NOT NULL DEFAULT 'DONE',
				model_id VARCHAR(120) NOT NULL DEFAULT '',
				user_edited TINYINT(1) NOT NULL DEFAULT 0,
				error_msg TEXT NULL,
				created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
				updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
				KEY idx_bd_rep_book (book_id, kind)
			) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		},
		{
			table: "bd_templates",
			sql: `CREATE TABLE IF NOT EXISTS bd_templates (
				id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
				user_id BIGINT NOT NULL,
				book_id BIGINT NULL,
				book_title VARCHAR(200) NOT NULL DEFAULT '',
				type VARCHAR(32) NOT NULL,
				name VARCHAR(200) NOT NULL,
				genre_tags TEXT NULL,
				stage_tags TEXT NULL,
				original_json LONGTEXT NULL,
				deorig_json LONGTEXT NULL,
				residual_terms_json TEXT NULL,
				status VARCHAR(20) NOT NULL DEFAULT 'DRAFT',
				use_count INT NOT NULL DEFAULT 0,
				created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
				updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
				KEY idx_bd_tpl_user (user_id, status, type)
			) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		},
		{
			table: "bd_jobs",
			sql: `CREATE TABLE IF NOT EXISTS bd_jobs (
				id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
				user_id BIGINT NOT NULL,
				book_id BIGINT NOT NULL,
				plan VARCHAR(24) NOT NULL DEFAULT 'standard',
				start_no INT NOT NULL DEFAULT 1,
				end_no INT NOT NULL DEFAULT 100,
				model_l1 VARCHAR(120) NOT NULL DEFAULT '',
				model_deep VARCHAR(120) NOT NULL DEFAULT '',
				include_reports TINYINT(1) NOT NULL DEFAULT 0,
				status VARCHAR(24) NOT NULL DEFAULT 'PENDING',
				total_items INT NOT NULL DEFAULT 0,
				done_items INT NOT NULL DEFAULT 0,
				failed_items INT NOT NULL DEFAULT 0,
				current_stage VARCHAR(24) NOT NULL DEFAULT 'L1',
				credits_estimated DECIMAL(12,4) NOT NULL DEFAULT 0,
				credits_used DECIMAL(12,4) NOT NULL DEFAULT 0,
				started_at DATETIME NULL,
				finished_at DATETIME NULL,
				created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
				updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
				KEY idx_bd_jobs_user (user_id, created_at),
				KEY idx_bd_jobs_book (book_id, created_at)
			) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		},
		{
			table: "bd_job_items",
			sql: `CREATE TABLE IF NOT EXISTS bd_job_items (
				id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
				job_id BIGINT NOT NULL,
				stage VARCHAR(16) NOT NULL,
				target_key VARCHAR(64) NOT NULL,
				status VARCHAR(16) NOT NULL DEFAULT 'PENDING',
				attempts INT NOT NULL DEFAULT 0,
				error_msg TEXT NULL,
				credits_used DECIMAL(12,4) NOT NULL DEFAULT 0,
				updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
				KEY idx_bd_items_job (job_id, stage, status)
			) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		},
		{
			table: "bd_local_migrations",
			sql: `CREATE TABLE IF NOT EXISTS bd_local_migrations (
				user_id BIGINT NOT NULL,
				source_key CHAR(64) NOT NULL,
				target_id BIGINT NOT NULL,
				PRIMARY KEY (user_id, source_key)
			) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		},
		{
			table: "bd_fork_sessions",
			sql: `CREATE TABLE IF NOT EXISTS bd_fork_sessions (
				id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
				user_id BIGINT NOT NULL,
				book_id BIGINT NOT NULL,
				config_json TEXT NULL,
				template_ids_json TEXT NULL,
				pitches_json LONGTEXT NULL,
				selected_pitch_id VARCHAR(64) NOT NULL DEFAULT '',
				draft_title VARCHAR(200) NOT NULL DEFAULT '',
				draft_description MEDIUMTEXT NULL,
				created_novel_id BIGINT NULL,
				created_novel_title VARCHAR(200) NOT NULL DEFAULT '',
				created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
				updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
				KEY idx_bd_fork_user (user_id, updated_at),
				KEY idx_bd_fork_book (book_id, updated_at)
			) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		},
	}

	for _, item := range ddls {
		if err := s.DB.Exec(item.sql).Error; err != nil {
			return fmt.Errorf("create table %s: %w", item.table, err)
		}
		if s.Schema != nil {
			s.Schema.MarkTableExists(item.table)
		}
	}
	return nil
}
