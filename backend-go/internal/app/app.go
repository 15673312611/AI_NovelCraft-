package app

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"novel-backend-go/internal/lifecycle"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"novel-backend-go/internal/config"
	httpapp "novel-backend-go/internal/http"
	"novel-backend-go/internal/http/handlers"
	"novel-backend-go/internal/http/middleware"
	"novel-backend-go/internal/service"
)

func Run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	db, err := gorm.Open(mysql.Open(cfg.Database.DSN), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Error),
	})
	if err != nil {
		return fmt.Errorf("connect database: %w", err)
	}

	sqlDB, err := db.DB()
	if err == nil {
		sqlDB.SetMaxOpenConns(20)
		sqlDB.SetMaxIdleConns(5)
	}

	middleware.SetJWTSecret(cfg.JWT.Secret)
	ensureSecurityAuditTables(db)
	services := service.NewServices(db, cfg)
	if err := services.EnsureApplicationErrorLogSchema(); err != nil {
		return fmt.Errorf("initialize error logs: %w", err)
	}
	services.EnsureFoundationAssetsSchema()
	services.EnsureCharacterProfileStorageSchema()
	services.EnsureNarrativeLedgerSchema()
	if err := services.EnsureOutlineStorageSchema(); err != nil {
		return fmt.Errorf("initialize outline storage: %w", err)
	}
	if err := services.EnsureStoryMemorySchema(); err != nil {
		return fmt.Errorf("initialize story memory: %w", err)
	}
	services.EnsureManagedPromptSeeds()
	if err := services.EnsureInspirationSchema(); err != nil {
		return fmt.Errorf("initialize inspiration pool: %w", err)
	}
	if err := services.EnsureWritingExtractionSettingsSchema(); err != nil {
		return fmt.Errorf("initialize writing extraction settings: %w", err)
	}
	services.EnsureGeneratorSeeds()
	services.Image.EnsureImageModelSchema()
	if err := services.Invite.EnsureInviteSchema(); err != nil {
		return fmt.Errorf("initialize invite rewards: %w", err)
	}
	if err := services.EnsureBookDissectionSchema(); err != nil {
		return fmt.Errorf("initialize book dissection: %w", err)
	}
	_ = db.Exec(`CREATE TABLE IF NOT EXISTS notifications (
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
		KEY idx_notifications_expire_time (expire_time)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`).Error
	_ = db.Exec("ALTER TABLE notifications ADD COLUMN popup_type VARCHAR(20) NOT NULL DEFAULT 'ONCE' AFTER priority").Error
	router := httpapp.NewRouter(cfg, services)
	addr := fmt.Sprintf(":%d", cfg.Server.Port)
	listener, err := lifecycle.Listen(addr, router, cfg.Server.APIPrefix, sqlDB)
	if err != nil {
		return err
	}
	cleanupCtx, stopCleanup := context.WithCancel(context.Background())
	defer stopCleanup()
	services.StartStorageCleanup(cleanupCtx)
	services.BookDissection.StartJobRecovery(cleanupCtx)
	handlers.NewCompatHandler(services).StartCreativeWorkflowRecovery(cleanupCtx)

	log.Printf("backend-go listening on %s%s", addr, cfg.Server.APIPrefix)
	return lifecycle.Serve(&http.Server{Handler: router}, listener)
}
