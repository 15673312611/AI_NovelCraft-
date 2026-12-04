package service

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	drivermysql "github.com/go-sql-driver/mysql"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"novel-backend-go/internal/config"
	"novel-backend-go/internal/store"
)

// Only creates and removes a uniquely named local test database.
func inviteTestService(t *testing.T) *InviteService {
	t.Helper()
	if os.Getenv("INVITE_INTEGRATION") != "1" {
		t.Skip("set INVITE_INTEGRATION=1 for isolated local MySQL tests")
	}
	cwd, _ := os.Getwd()
	if err := os.Chdir(filepath.Join(cwd, "..", "..")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(cwd) })
	t.Setenv("JWT_SECRET", "isolated-invite-test-secret")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal("cannot load test configuration")
	}
	parsed, err := drivermysql.ParseDSN(cfg.Database.DSN)
	if err != nil {
		t.Fatal("invalid test DSN")
	}
	if !strings.HasPrefix(parsed.Addr, "localhost:") && !strings.HasPrefix(parsed.Addr, "127.0.0.1:") {
		t.Skip("requires local MySQL")
	}
	parsed.DBName = ""
	admin, err := gorm.Open(mysql.Open(parsed.FormatDSN()), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal("cannot connect to local MySQL")
	}
	name := fmt.Sprintf("codex_invite_test_%d", time.Now().UnixNano())
	if err := admin.Exec("CREATE DATABASE `" + name + "` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci").Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = admin.Exec("DROP DATABASE `" + name + "`").Error; conn, _ := admin.DB(); _ = conn.Close() })
	parsed.DBName = name
	db, err := gorm.Open(mysql.Open(parsed.FormatDSN()), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal("cannot open isolated database")
	}
	t.Cleanup(func() { conn, _ := db.DB(); _ = conn.Close() })
	for _, ddl := range []string{
		`CREATE TABLE users (id BIGINT PRIMARY KEY, username VARCHAR(64), nickname VARCHAR(64), email VARCHAR(191), status VARCHAR(20) DEFAULT 'ACTIVE', email_verified BOOLEAN DEFAULT TRUE, login_type VARCHAR(20), created_at DATETIME DEFAULT CURRENT_TIMESTAMP, updated_at DATETIME DEFAULT CURRENT_TIMESTAMP)`,
		`CREATE TABLE system_ai_config (config_key VARCHAR(191) PRIMARY KEY, config_value TEXT)`,
		`CREATE TABLE user_credits (user_id BIGINT PRIMARY KEY, balance DECIMAL(18,4) DEFAULT 0, total_gifted DECIMAL(18,4) DEFAULT 0, total_recharged DECIMAL(18,4) DEFAULT 0, total_consumed DECIMAL(18,4) DEFAULT 0, frozen_amount DECIMAL(18,4) DEFAULT 0, created_at DATETIME, updated_at DATETIME)`,
		`CREATE TABLE credit_transactions (id BIGINT AUTO_INCREMENT PRIMARY KEY, user_id BIGINT, type VARCHAR(32), amount DECIMAL(18,4), balance_before DECIMAL(18,4), balance_after DECIMAL(18,4), description VARCHAR(255), credit_source VARCHAR(32), created_at DATETIME)`,
		`CREATE TABLE user_auth_activity_logs (id BIGINT AUTO_INCREMENT PRIMARY KEY, user_id BIGINT, event_type VARCHAR(20), ip_address VARCHAR(64), browser_id VARCHAR(128), fingerprint_hash VARCHAR(128))`,
	} {
		if err := db.Exec(ddl).Error; err != nil {
			t.Fatal(err)
		}
	}
	s := NewInviteService(db, store.NewSchemaInspector(db))
	if err := s.EnsureInviteSchema(); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 12; i++ {
		if err := db.Exec(`INSERT INTO users (id, username, email) VALUES (?, ?, ?)`, i, fmt.Sprintf("user%d", i), fmt.Sprintf("user%d@example.com", i)).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Exec(`UPDATE users SET invite_code = 'ABCDEFGH' WHERE id = 1`).Error; err != nil {
		t.Fatal(err)
	}
	return s
}

func inviteBind(s *InviteService, id int64) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		return s.BindInvite(tx, id, fmt.Sprintf("user%d@example.com", id), "abcdefgh", InviteIdentity{})
	})
}
func invitePay(s *InviteService, id int64, order string, credits float64) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		return s.ApplyRechargeRebate(tx, map[string]any{"user_id": id, "order_no": order, "package_credits": credits})
	})
}
func inviteBalance(t *testing.T, s *InviteService, expected float64) {
	t.Helper()
	var balance float64
	if err := s.db.Raw(`SELECT balance FROM user_credits WHERE user_id = 1`).Scan(&balance).Error; err != nil {
		t.Fatal(err)
	}
	if balance != expected {
		t.Fatalf("balance = %v, want %v", balance, expected)
	}
}
func inviteConfig(t *testing.T, s *InviteService, key, value string) {
	t.Helper()
	if err := s.db.Exec(`INSERT INTO system_ai_config VALUES (?, ?) ON DUPLICATE KEY UPDATE config_value = VALUES(config_value)`, key, value).Error; err != nil {
		t.Fatal(err)
	}
}

func TestInviteMultipleFriendsAndRepeatedPaidOrders(t *testing.T) {
	s := inviteTestService(t)
	// Reproduce the old indexes on an empty ledger and verify startup repairs them.
	for _, ddl := range []string{`ALTER TABLE invite_rewards ADD UNIQUE KEY uk_invite_rewards_order (order_no, reward_type, inviter_id)`, `ALTER TABLE invite_rewards ADD UNIQUE KEY uk_invite_rewards_register (invitee_id, reward_type)`} {
		if err := s.db.Exec(ddl).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := s.EnsureInviteSchema(); err != nil {
		t.Fatal(err)
	}
	if err := s.EnsureInviteSchema(); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{2, 3} {
		if err := inviteBind(s, id); err != nil {
			t.Fatal(err)
		}
	}
	if err := inviteBind(s, 2); err == nil {
		t.Fatal("duplicate binding accepted")
	}
	inviteBalance(t, s, 200000)
	for _, order := range []string{"paid-1", "paid-2", "paid-1"} {
		if err := invitePay(s, 2, order, 1000000); err != nil {
			t.Fatal(err)
		}
	}
	inviteBalance(t, s, 400000)
	summary, err := s.GetInviteSummary(1)
	if err != nil || summary["registerEarned"] != float64(200000) || summary["rechargeEarned"] != float64(200000) {
		t.Fatalf("invalid summary: %+v %v", summary, err)
	}
	// Missing ledger writes must roll back awarded balance, then allow a retry.
	if err := s.db.Exec(`RENAME TABLE credit_transactions TO saved_transactions`).Error; err != nil {
		t.Fatal(err)
	}
	if err := invitePay(s, 2, "retry-me", 1000000); err == nil {
		t.Fatal("missing transaction ledger was ignored")
	}
	inviteBalance(t, s, 400000)
	if err := s.db.Exec(`RENAME TABLE saved_transactions TO credit_transactions`).Error; err != nil {
		t.Fatal(err)
	}
	if err := invitePay(s, 2, "retry-me", 1000000); err != nil {
		t.Fatal(err)
	}
	inviteBalance(t, s, 500000)
	var inconsistent int64
	s.db.Raw(`SELECT COUNT(*) FROM credit_transactions WHERE balance_after - balance_before != amount`).Scan(&inconsistent)
	if inconsistent != 0 {
		t.Fatal("inconsistent balance ledger")
	}
}

func TestInviteConcurrentCapAndDuplicateCallbacks(t *testing.T) {
	s := inviteTestService(t)
	inviteConfig(t, s, "invite_daily_reward_cap", "250000")
	if err := inviteBind(s, 2); err != nil {
		t.Fatal(err)
	}
	if err := invitePay(s, 2, "first", 1000000); err != nil {
		t.Fatal(err)
	}
	// Registration and recharge share the same daily cap.
	if err := inviteBind(s, 3); err != nil {
		t.Fatal(err)
	}
	inviteBalance(t, s, 250000)
	inviteConfig(t, s, "invite_daily_reward_cap", "350000")
	var group sync.WaitGroup
	failures := make(chan error, 6)
	for i := 0; i < 6; i++ {
		group.Add(1)
		go func(i int) {
			defer group.Done()
			failures <- invitePay(s, 2, fmt.Sprintf("concurrent-%d", i/2), 1000000)
		}(i)
	}
	group.Wait()
	close(failures)
	for err := range failures {
		if err != nil {
			t.Fatal(err)
		}
	}
	inviteBalance(t, s, 350000)
}

func TestInviteConfigAndDisabledRelations(t *testing.T) {
	s := inviteTestService(t)
	inviteConfig(t, s, "invite_register_inviter_credits", "0")
	inviteConfig(t, s, "invite_register_invitee_credits", "1000")
	if err := inviteBind(s, 2); err != nil {
		t.Fatal(err)
	}
	var gift float64
	s.db.Raw(`SELECT balance FROM user_credits WHERE user_id = 2`).Scan(&gift)
	if gift != 1000 {
		t.Fatalf("independent invitee bonus lost: %v", gift)
	}
	inviteConfig(t, s, "invite_recharge_rebate_percent", "12.5")
	inviteConfig(t, s, "invite_rebate_max_per_order", "5000")
	if err := invitePay(s, 2, "configured", 100000); err != nil {
		t.Fatal(err)
	}
	inviteBalance(t, s, 5000)
	if err := s.db.Exec(`UPDATE invite_relations SET status = 'BLOCKED'`).Error; err != nil {
		t.Fatal(err)
	}
	if err := invitePay(s, 2, "blocked", 100000); err != nil {
		t.Fatal(err)
	}
	inviteBalance(t, s, 5000)
	inviteConfig(t, s, "invite_enabled", "false")
	if err := inviteBind(s, 3); err != nil {
		t.Fatal(err)
	}
	var count int64
	s.db.Raw(`SELECT COUNT(*) FROM invite_relations`).Scan(&count)
	if count != 1 {
		t.Fatal("disabled invitations still bind")
	}
	inviteConfig(t, s, "invite_recharge_rebate_percent", "NaN")
	if s.rules().RebatePercent != 10 {
		t.Fatal("non-finite configuration accepted")
	}
}
