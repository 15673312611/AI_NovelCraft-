package bootstrap

import (
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"errors"
	"log"
	"os"
	"strings"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

const (
	defaultAdminUsername = "admin"
	defaultAdminEmail    = "admin@novel.com"
	defaultAdminNickname = "系统管理员"
)

func EnsureAdminSupportTables(db *gorm.DB) error {
	if err := db.Exec(applicationErrorLogDDL).Error; err != nil {
		return err
	}
	ddls := []string{
		`CREATE TABLE IF NOT EXISTS roles (
			id BIGINT NOT NULL PRIMARY KEY,
			name VARCHAR(100) NOT NULL,
			description VARCHAR(255) NULL,
			permissions JSON NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS user_roles (
			user_id BIGINT NOT NULL,
			role_id BIGINT NOT NULL,
			PRIMARY KEY (user_id, role_id),
			KEY idx_user_roles_user_id (user_id),
			KEY idx_user_roles_role_id (role_id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS system_ai_config (
			id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
			config_key VARCHAR(191) NOT NULL,
			config_value LONGTEXT NULL,
			description VARCHAR(255) NULL,
			is_encrypted TINYINT(1) NOT NULL DEFAULT 0,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
			UNIQUE KEY uk_system_ai_config_key (config_key)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS ai_model (
			id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
			model_id VARCHAR(191) NOT NULL,
			display_name VARCHAR(191) NOT NULL,
			provider VARCHAR(100) NOT NULL DEFAULT 'OpenAI-Compatible',
			api_base_url VARCHAR(255) NULL,
			api_key_ref VARCHAR(255) NULL,
			max_tokens INT NOT NULL DEFAULT 8192,
			cost_per_1k DECIMAL(12,4) NOT NULL DEFAULT 0,
			input_price_per_1k DECIMAL(12,4) NOT NULL DEFAULT 0,
			output_price_per_1k DECIMAL(12,4) NOT NULL DEFAULT 0,
			cost_multiplier DECIMAL(12,4) NOT NULL DEFAULT 1,
			temperature DECIMAL(5,2) NOT NULL DEFAULT 1,
			available TINYINT(1) NOT NULL DEFAULT 1,
			is_default TINYINT(1) NOT NULL DEFAULT 0,
			sort_order INT NOT NULL DEFAULT 0,
			description VARCHAR(1000) NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
			UNIQUE KEY uk_ai_model_model_id (model_id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS ai_image_models (
			id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
			model_id VARCHAR(100) NOT NULL,
			display_name VARCHAR(100) NOT NULL,
			provider VARCHAR(50) NOT NULL DEFAULT 'OpenAI-Compatible',
			api_base_url VARCHAR(255) NULL,
			api_key VARCHAR(255) NULL,
			cost_credits DOUBLE NOT NULL DEFAULT 5000,
			default_size VARCHAR(50) NOT NULL DEFAULT '768x1024',
			supported_sizes TEXT NULL,
			prompt_template TEXT NULL,
			available TINYINT(1) NOT NULL DEFAULT 1,
			is_default TINYINT(1) NOT NULL DEFAULT 0,
			sort_order INT NOT NULL DEFAULT 0,
			description VARCHAR(500) NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
			UNIQUE KEY uk_ai_image_model_model_id (model_id),
			KEY idx_image_model_available (available, sort_order)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS novel_cover_history (
			id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
			user_id BIGINT NOT NULL,
			novel_id BIGINT NULL,
			novel_title VARCHAR(255) NOT NULL DEFAULT '',
			novel_description TEXT NULL,
			prompt TEXT NOT NULL,
			model_id VARCHAR(100) NOT NULL,
			image_urls LONGTEXT NOT NULL,
			aspect_ratio VARCHAR(50) NOT NULL DEFAULT '3:4',
			cost_credits DOUBLE NOT NULL DEFAULT 0,
			status VARCHAR(50) NOT NULL DEFAULT 'SUCCESS',
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			KEY idx_cover_user_created (user_id, created_at)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS invite_relations (
			id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
			inviter_id BIGINT NOT NULL,
			invitee_id BIGINT NOT NULL,
			invitee_email_hash VARCHAR(64) NOT NULL DEFAULT '',
			invitee_ip VARCHAR(64) DEFAULT '',
			invitee_browser_id VARCHAR(128) DEFAULT '',
			invitee_fingerprint VARCHAR(128) DEFAULT '',
			register_reward_credits DECIMAL(12,4) NOT NULL DEFAULT 0,
			status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE',
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			UNIQUE KEY uk_invite_relations_invitee (invitee_id),
			KEY idx_invite_relations_inviter (inviter_id, created_at)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS invite_rewards (
			id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
			inviter_id BIGINT NOT NULL,
			invitee_id BIGINT NOT NULL,
			reward_type VARCHAR(20) NOT NULL,
			credits DECIMAL(12,4) NOT NULL DEFAULT 0,
			invitee_bonus_credits DECIMAL(12,4) NOT NULL DEFAULT 0,
			order_no VARCHAR(64) NOT NULL DEFAULT '',
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			UNIQUE KEY uk_invite_rewards_event (invitee_id, reward_type, order_no),
			KEY idx_invite_rewards_inviter (inviter_id, created_at)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS credit_packages (
			id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
			name VARCHAR(191) NOT NULL,
			price DECIMAL(12,2) NOT NULL DEFAULT 0,
			credits BIGINT NOT NULL DEFAULT 0,
			description VARCHAR(500) NULL,
			is_active TINYINT(1) NOT NULL DEFAULT 1,
			sort_order INT NOT NULL DEFAULT 0,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS credit_redeem_codes (
			id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
			code VARCHAR(64) NOT NULL,
			name VARCHAR(120) NOT NULL,
			credits DECIMAL(12,4) NOT NULL DEFAULT 0,
			description VARCHAR(500) NULL,
			status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE',
			expires_at DATETIME NULL,
			used_by BIGINT NULL,
			used_at DATETIME NULL,
			used_count INT NOT NULL DEFAULT 0,
			max_total_uses INT NULL DEFAULT NULL,
			max_uses_per_user INT NOT NULL DEFAULT 1,
			created_by BIGINT NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
			UNIQUE KEY uk_credit_redeem_codes_code (code),
			KEY idx_credit_redeem_codes_status (status),
			KEY idx_credit_redeem_codes_expires_at (expires_at),
			KEY idx_credit_redeem_codes_used_by (used_by)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS credit_redeem_code_usages (
			id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
			redeem_code_id BIGINT NOT NULL,
			user_id BIGINT NOT NULL,
			code VARCHAR(64) NOT NULL,
			credits DECIMAL(12,4) NOT NULL DEFAULT 0,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			KEY idx_credit_redeem_code_usages_code_id (redeem_code_id),
			KEY idx_credit_redeem_code_usages_user_id (user_id),
			KEY idx_credit_redeem_code_usages_code (code)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS user_credits (
			id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
			user_id BIGINT NOT NULL,
			balance DECIMAL(18,4) NOT NULL DEFAULT 0,
			total_recharged DECIMAL(18,4) NOT NULL DEFAULT 0,
			total_consumed DECIMAL(18,4) NOT NULL DEFAULT 0,
			total_gifted DECIMAL(18,4) NOT NULL DEFAULT 0,
			frozen_amount DECIMAL(18,4) NOT NULL DEFAULT 0,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
			UNIQUE KEY uk_user_credits_user_id (user_id),
			KEY idx_user_credits_user_id (user_id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS credit_transactions (
			id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
			user_id BIGINT NOT NULL,
			type VARCHAR(50) NOT NULL,
			amount DECIMAL(18,4) NOT NULL DEFAULT 0,
			balance_before DECIMAL(18,4) NOT NULL DEFAULT 0,
			balance_after DECIMAL(18,4) NOT NULL DEFAULT 0,
			ai_task_id BIGINT NULL,
			model_id VARCHAR(191) NULL,
			input_tokens BIGINT NULL,
			output_tokens BIGINT NULL,
			description VARCHAR(500) NULL,
			operator_id BIGINT NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			KEY idx_credit_transactions_user_id (user_id),
			KEY idx_credit_transactions_type (type),
			KEY idx_credit_transactions_created_at (created_at)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS admin_operation_logs (
			id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
			username VARCHAR(191) NOT NULL,
			action VARCHAR(255) NOT NULL,
			module VARCHAR(100) NOT NULL,
			ip VARCHAR(64) NOT NULL,
			status_code INT NOT NULL DEFAULT 200,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			KEY idx_admin_operation_logs_created_at (created_at),
			KEY idx_admin_operation_logs_username (username),
			KEY idx_admin_operation_logs_module (module)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS notifications (
			id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
			title VARCHAR(120) NOT NULL,
			summary VARCHAR(255) NULL,
			content LONGTEXT NOT NULL,
			content_format VARCHAR(16) NOT NULL DEFAULT 'HTML',
			category VARCHAR(32) NOT NULL DEFAULT 'SYSTEM',
			priority TINYINT NOT NULL DEFAULT 0,
			popup_type VARCHAR(20) NOT NULL DEFAULT 'ONCE',
			receiver_type VARCHAR(16) NOT NULL DEFAULT 'ALL',
			status VARCHAR(16) NOT NULL DEFAULT 'DRAFT',
			action_text VARCHAR(32) NULL,
			action_url VARCHAR(255) NULL,
			publish_time DATETIME NULL,
			expire_time DATETIME NULL,
			created_by BIGINT NOT NULL,
			published_by BIGINT NULL,
			published_at DATETIME NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
			KEY idx_notifications_status_publish (status, publish_time),
			KEY idx_notifications_receiver_status (receiver_type, status, publish_time),
			KEY idx_notifications_expire_time (expire_time),
			KEY idx_notifications_created_by (created_by),
			KEY idx_notifications_published_by (published_by)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS notification_target_users (
			id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
			notification_id BIGINT NOT NULL,
			user_id BIGINT NOT NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			UNIQUE KEY uk_notification_target_user (notification_id, user_id),
			KEY idx_target_users_user_id (user_id, notification_id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS notification_user_status (
			id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
			notification_id BIGINT NOT NULL,
			user_id BIGINT NOT NULL,
			read_at DATETIME NULL,
			read_source VARCHAR(16) NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
			UNIQUE KEY uk_notification_user (notification_id, user_id),
			KEY idx_notification_user_status_user_read (user_id, read_at, notification_id),
			KEY idx_notification_user_status_notification (notification_id, user_id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
	}

	for _, ddl := range ddls {
		if err := db.Exec(ddl).Error; err != nil {
			return err
		}
	}

	if err := ensureColumn(db, "credit_redeem_codes", "used_count",
		`ALTER TABLE credit_redeem_codes ADD COLUMN used_count INT NOT NULL DEFAULT 0 AFTER used_at`); err != nil {
		return err
	}
	if err := ensureColumn(db, "credit_redeem_codes", "max_total_uses",
		`ALTER TABLE credit_redeem_codes ADD COLUMN max_total_uses INT NULL DEFAULT NULL AFTER used_count`); err != nil {
		return err
	}
	if err := ensureColumn(db, "credit_redeem_codes", "max_uses_per_user",
		`ALTER TABLE credit_redeem_codes ADD COLUMN max_uses_per_user INT NOT NULL DEFAULT 1 AFTER max_total_uses`); err != nil {
		return err
	}
	if err := ensureColumn(db, "notifications", "popup_type",
		`ALTER TABLE notifications ADD COLUMN popup_type VARCHAR(20) NOT NULL DEFAULT 'ONCE' AFTER priority`); err != nil {
		return err
	}
	if err := db.Exec(`ALTER TABLE credit_redeem_codes MODIFY COLUMN max_total_uses INT NULL DEFAULT NULL AFTER used_count`).Error; err != nil {
		return err
	}

	if err := ensureColumn(db, "users", "invite_code",
		`ALTER TABLE users ADD COLUMN invite_code VARCHAR(16) NULL AFTER login_type`); err != nil {
		return err
	}
	if err := ensureColumn(db, "users", "invited_by",
		`ALTER TABLE users ADD COLUMN invited_by BIGINT NULL AFTER invite_code`); err != nil {
		return err
	}
	if err := ensureColumn(db, "users", "invited_at",
		`ALTER TABLE users ADD COLUMN invited_at DATETIME NULL AFTER invited_by`); err != nil {
		return err
	}
	if err := ensureIndex(db, "users", "uk_users_invite_code",
		`ALTER TABLE users ADD UNIQUE KEY uk_users_invite_code (invite_code)`); err != nil {
		return err
	}
	if err := ensureIndex(db, "users", "idx_users_invited_by",
		`ALTER TABLE users ADD KEY idx_users_invited_by (invited_by)`); err != nil {
		return err
	}

	if err := ensureIndex(db, "invite_rewards", "uk_invite_rewards_event", `ALTER TABLE invite_rewards ADD UNIQUE KEY uk_invite_rewards_event (invitee_id, reward_type, order_no)`); err != nil {
		return err
	}
	for _, index := range []string{"uk_invite_rewards_order", "uk_invite_rewards_register"} {
		if db.Migrator().HasIndex("invite_rewards", index) {
			if err := db.Migrator().DropIndex("invite_rewards", index); err != nil {
				return err
			}
		}
	}
	for column, definition := range map[string]string{
		"reward_asset":   "VARCHAR(16) NOT NULL DEFAULT 'CREDITS'",
		"cash_amount":    "DECIMAL(14,2) NOT NULL DEFAULT 0",
		"basis_credits":  "DECIMAL(12,4) NOT NULL DEFAULT 0",
		"reward_percent": "DECIMAL(7,4) NOT NULL DEFAULT 0",
	} {
		if err := ensureColumn(db, "invite_rewards", column, "ALTER TABLE invite_rewards ADD COLUMN "+column+" "+definition); err != nil {
			return err
		}
	}
	for key, value := range map[string]string{
		"invite_enabled": "true", "invite_reward_mode": "BOTH",
		"invite_register_inviter_credits": "100000", "invite_register_invitee_credits": "0",
		"invite_recharge_rebate_percent": "10", "invite_recharge_invitee_bonus_percent": "0",
		"invite_block_same_ip": "true", "invite_block_same_device": "true",
		"invite_require_invitee_verified": "true", "invite_max_bind_per_ip_per_day": "2",
	} {
		if err := db.Exec(`INSERT IGNORE INTO system_ai_config (config_key, config_value) VALUES (?, ?)`, key, value).Error; err != nil {
			return err
		}
	}
	backfills := []string{
		`INSERT IGNORE INTO roles (id, name, description, permissions, created_at) VALUES
			(1, 'USER', '普通用户', JSON_ARRAY('read', 'write', 'create_novel'), NOW()),
			(2, 'ADMIN', '管理员', JSON_ARRAY('read', 'write', 'create_novel', 'manage_users', 'manage_system', 'view_dashboard'), NOW()),
			(3, 'VIP', 'VIP用户', JSON_ARRAY('read', 'write', 'create_novel', 'unlimited_ai'), NOW())`,
		`INSERT IGNORE INTO user_roles (user_id, role_id)
			SELECT u.id, r.id
			FROM users u
			JOIN roles r ON UPPER(COALESCE(u.role, 'USER')) = r.name`,
		`INSERT INTO user_credits (user_id, created_at, updated_at)
			SELECT u.id, NOW(), NOW()
			FROM users u
			LEFT JOIN user_credits uc ON uc.user_id = u.id
			WHERE uc.user_id IS NULL`,
		`UPDATE credit_redeem_codes SET used_count = 1 WHERE used_count = 0 AND used_by IS NOT NULL`,
		`UPDATE credit_redeem_codes SET max_total_uses = 1 WHERE max_total_uses IS NULL AND status = 'USED'`,
		`UPDATE credit_redeem_codes SET max_uses_per_user = 1 WHERE max_uses_per_user IS NULL OR max_uses_per_user <= 0`,
		`INSERT INTO credit_redeem_code_usages (redeem_code_id, user_id, code, credits, created_at)
			SELECT crc.id, crc.used_by, crc.code, crc.credits, COALESCE(crc.used_at, crc.updated_at, crc.created_at)
			FROM credit_redeem_codes crc
			WHERE crc.used_by IS NOT NULL
				AND NOT EXISTS (
					SELECT 1
					FROM credit_redeem_code_usages u
					WHERE u.redeem_code_id = crc.id
						AND u.user_id = crc.used_by
				)`,
	}

	for _, query := range backfills {
		if err := db.Exec(query).Error; err != nil {
			return err
		}
	}

	if err := ensureDefaultAdmin(db); err != nil {
		return err
	}

	return nil
}

func ensureDefaultAdmin(db *gorm.DB) error {
	var adminCount int64
	if err := db.Raw(`SELECT COUNT(DISTINCT u.id)
		FROM users u
		LEFT JOIN user_roles ur ON ur.user_id = u.id
		LEFT JOIN roles r ON r.id = ur.role_id
		WHERE UPPER(COALESCE(u.role, '')) = 'ADMIN' OR r.name = 'ADMIN'`).Scan(&adminCount).Error; err != nil {
		return err
	}
	if adminCount > 0 {
		return db.Exec(`INSERT IGNORE INTO user_roles (user_id, role_id)
			SELECT u.id, r.id
			FROM users u
			JOIN roles r ON r.name = 'ADMIN'
			WHERE UPPER(COALESCE(u.role, '')) = 'ADMIN'`).Error
	}

	adminPasswordHash, err := initialAdminPasswordHash()
	if err != nil {
		return err
	}

	// Never elevate or reset the password of an existing account that merely
	// happens to own the "admin" username: only create the default admin when
	// the username is free.
	var existingID int64
	var existingRole string
	err = db.Raw(`SELECT id, COALESCE(role, '') FROM users WHERE username = ? LIMIT 1`, defaultAdminUsername).Row().Scan(&existingID, &existingRole)
	if err == nil {
		log.Printf("bootstrap: username %q is already taken by a non-admin account (role=%q); skipping default admin creation, please create an admin account manually", defaultAdminUsername, existingRole)
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	if err := db.Exec(`INSERT INTO users (username, email, password, role, nickname, status, created_at, updated_at)
		VALUES (?, ?, ?, 'ADMIN', ?, 'ACTIVE', NOW(), NOW())`,
		defaultAdminUsername, defaultAdminEmail, adminPasswordHash, defaultAdminNickname).Error; err != nil {
		return err
	}

	return db.Exec(`INSERT IGNORE INTO user_roles (user_id, role_id)
		SELECT u.id, r.id
		FROM users u
		JOIN roles r ON r.name = 'ADMIN'
		WHERE u.username = ?`, defaultAdminUsername).Error
}

func initialAdminPasswordHash() (string, error) {
	if hash := strings.TrimSpace(os.Getenv("ADMIN_INITIAL_PASSWORD_HASH")); hash != "" {
		return hash, nil
	}

	password := strings.TrimSpace(os.Getenv("ADMIN_INITIAL_PASSWORD"))
	if password == "" {
		generated, err := generateInitialAdminPassword()
		if err != nil {
			return "", err
		}
		password = generated
		// Log only a short, non-reversible hint; use the password reset flow
		// to regain access if the generated value is lost.
		log.Printf("Generated initial admin password for username=%s (masked, starts with %q) — change it after first login", defaultAdminUsername, password[:2])
	}

	hashed, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(hashed), nil
}

func generateInitialAdminPassword() (string, error) {
	buffer := make([]byte, 18)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buffer), nil
}

func ensureColumn(db *gorm.DB, tableName, columnName, alterSQL string) error {
	var count int64
	if err := db.Raw(
		`SELECT COUNT(*)
		FROM information_schema.columns
		WHERE table_schema = DATABASE() AND table_name = ? AND column_name = ?`,
		tableName,
		columnName,
	).Scan(&count).Error; err != nil {
		return err
	}

	if count > 0 {
		return nil
	}

	return db.Exec(alterSQL).Error
}

func ensureIndex(db *gorm.DB, tableName, indexName, alterSQL string) error {
	var count int64
	if err := db.Raw(
		`SELECT COUNT(*)
		FROM information_schema.statistics
		WHERE table_schema = DATABASE() AND table_name = ? AND index_name = ?`,
		tableName,
		indexName,
	).Scan(&count).Error; err != nil {
		return err
	}

	if count > 0 {
		return nil
	}

	return db.Exec(alterSQL).Error
}
