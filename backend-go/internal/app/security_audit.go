package app

import "gorm.io/gorm"

func ensureSecurityAuditTables(db *gorm.DB) {
	if db == nil {
		return
	}
	_ = db.Exec(`UPDATE users SET wechat_openid = NULL WHERE wechat_openid = ''`).Error
	_ = db.Exec(`UPDATE users SET wechat_unionid = NULL WHERE wechat_unionid = ''`).Error
	_ = db.Exec(`
		CREATE TABLE IF NOT EXISTS security_request_logs (
			id BIGINT PRIMARY KEY AUTO_INCREMENT,
			user_id BIGINT NULL,
			username VARCHAR(128) NULL,
			method VARCHAR(16) NOT NULL,
			path VARCHAR(512) NOT NULL,
			query_string TEXT NULL,
			ip VARCHAR(64) NOT NULL,
			status_code INT NOT NULL DEFAULT 0,
			user_agent TEXT NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			KEY idx_security_request_logs_created_at (created_at),
			KEY idx_security_request_logs_path_created (path(191), created_at),
			KEY idx_security_request_logs_user_created (user_id, created_at),
			KEY idx_security_request_logs_ip_created (ip, created_at)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
	`).Error
	_ = db.Exec(`
		CREATE TABLE IF NOT EXISTS email_verification_logs (
			id BIGINT PRIMARY KEY AUTO_INCREMENT,
			email VARCHAR(191) NOT NULL,
			code_type VARCHAR(32) NOT NULL DEFAULT 'REGISTER',
			ip VARCHAR(64) NOT NULL,
			user_agent VARCHAR(512) NULL,
			success TINYINT(1) NOT NULL DEFAULT 0,
			error_message VARCHAR(255) NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			KEY idx_email_verification_logs_created_at (created_at),
			KEY idx_email_verification_logs_email_created (email, created_at),
			KEY idx_email_verification_logs_ip_created (ip, created_at),
			KEY idx_email_verification_logs_type_created (code_type, created_at),
			KEY idx_email_verification_logs_success_created (success, created_at)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
	`).Error
	_ = db.Exec(`
		CREATE TABLE IF NOT EXISTS user_auth_activity_logs (
			id BIGINT PRIMARY KEY AUTO_INCREMENT,
			user_id BIGINT NOT NULL,
			event_type VARCHAR(32) NOT NULL,
			browser_id VARCHAR(128) NULL,
			fingerprint_hash VARCHAR(128) NULL,
			ip_address VARCHAR(64) NULL,
			user_agent VARCHAR(512) NULL,
			platform VARCHAR(128) NULL,
			language VARCHAR(64) NULL,
			timezone VARCHAR(64) NULL,
			screen_resolution VARCHAR(64) NULL,
			device_memory VARCHAR(32) NULL,
			hardware_concurrency VARCHAR(32) NULL,
			touch_points VARCHAR(32) NULL,
			fingerprint_payload TEXT NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
			KEY idx_user_auth_activity_logs_user_id (user_id),
			KEY idx_user_auth_activity_logs_event_type (event_type),
			KEY idx_user_auth_activity_logs_browser_id (browser_id),
			KEY idx_user_auth_activity_logs_fingerprint_hash (fingerprint_hash),
			KEY idx_user_auth_activity_logs_ip_address (ip_address),
			KEY idx_user_auth_activity_logs_created_at (created_at)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
	`).Error
}
