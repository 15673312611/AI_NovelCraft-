package app

import (
	"fmt"
	"log"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"novel-backend-go/internal/config"
	httpapp "novel-backend-go/internal/http"
	"novel-backend-go/internal/http/middleware"
	"novel-backend-go/internal/service"
)

func Run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	db, err := gorm.Open(mysql.Open(cfg.Database.DSN), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Warn),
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
	services.EnsureFoundationAssetsSchema()
	services.EnsureCharacterProfileStorageSchema()
	services.EnsureNarrativeLedgerSchema()
	if err := services.EnsureStoryMemorySchema(); err != nil {
		return fmt.Errorf("initialize story memory: %w", err)
	}
	services.EnsureManagedPromptSeeds()
	services.EnsureGeneratorSeeds()
	services.Image.EnsureImageModelSchema()
	services.Invite.EnsureInviteSchema()
	router := httpapp.NewRouter(cfg, services)

	addr := fmt.Sprintf(":%d", cfg.Server.Port)
	log.Printf("backend-go listening on %s%s", addr, cfg.Server.APIPrefix)
	return router.Run(addr)
}
