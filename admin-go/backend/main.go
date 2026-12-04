package main

import (
	"fmt"
	"log"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"novel-admin/bootstrap"
	"novel-admin/config"
	"novel-admin/middleware"
	"novel-admin/router"
)

func main() {
	cfg := config.Load()

	// Init JWT
	middleware.SetJWTSecret(cfg.JWT.Secret)

	// Init DB
	db, err := gorm.Open(mysql.Open(cfg.Database.DSN), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Error),
	})
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}

	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(20)
	sqlDB.SetMaxIdleConns(5)

	if err := bootstrap.EnsureAdminSupportTables(db); err != nil {
		log.Fatalf("Failed to ensure admin support tables: %v", err)
	}

	// Setup router
	r := router.Setup(db, cfg.JWT.Expiration)

	addr := fmt.Sprintf(":%d", cfg.Server.Port)
	log.Printf("Admin server starting on %s", addr)
	if err := r.Run(addr); err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}
