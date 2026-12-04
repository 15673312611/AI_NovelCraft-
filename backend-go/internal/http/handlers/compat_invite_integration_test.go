package handlers

import (
	"testing"
)

func TestInvitePaymentCallbackRollsBackAndRetriesAtomically(t *testing.T) {
	s := ledgerTestServices(t)
	for _, ddl := range []string{
		`CREATE TABLE users (id BIGINT PRIMARY KEY, login_type VARCHAR(20), status VARCHAR(20) DEFAULT 'ACTIVE', email VARCHAR(100), email_verified BOOLEAN DEFAULT TRUE)`,
		`CREATE TABLE system_ai_config (config_key VARCHAR(191) PRIMARY KEY, config_value TEXT)`,
		`CREATE TABLE user_credits (user_id BIGINT PRIMARY KEY, balance DECIMAL(18,4) DEFAULT 0, total_gifted DECIMAL(18,4) DEFAULT 0, total_recharged DECIMAL(18,4) DEFAULT 0, total_consumed DECIMAL(18,4) DEFAULT 0, frozen_amount DECIMAL(18,4) DEFAULT 0, created_at DATETIME, updated_at DATETIME)`,
		`CREATE TABLE credit_transactions (id BIGINT AUTO_INCREMENT PRIMARY KEY, user_id BIGINT, type VARCHAR(32), amount DECIMAL(18,4), balance_before DECIMAL(18,4), balance_after DECIMAL(18,4), description VARCHAR(255), credit_source VARCHAR(32), created_at DATETIME)`,
		`CREATE TABLE credit_recharge_orders (order_no VARCHAR(64) PRIMARY KEY, user_id BIGINT, package_credits BIGINT, package_price DECIMAL(12,2), package_name VARCHAR(64), payment_type VARCHAR(20), status VARCHAR(20) DEFAULT 'PENDING', third_party_order_no VARCHAR(64), notify_raw TEXT, paid_at DATETIME, updated_at DATETIME)`,
		`INSERT INTO users (id) VALUES (1), (2)`,
		`INSERT INTO user_credits (user_id) VALUES (1), (2)`,
		`INSERT INTO system_ai_config VALUES ('payment_yipay_gateway_url', 'https://payments.example.com/submit.php'), ('payment_yipay_pid', 'test-pid'), ('payment_yipay_key', 'isolated-test-key')`,
	} {
		if err := s.DB.Exec(ddl).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, table := range []string{"users", "user_credits", "credit_transactions", "system_ai_config", "credit_recharge_orders"} {
		s.Schema.MarkTableExists(table)
	}
	if err := s.Invite.EnsureInviteSchema(); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.Exec(`INSERT INTO invite_relations (inviter_id, invitee_id) VALUES (1, 2)`).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.DB.Exec(`INSERT INTO credit_recharge_orders (order_no, user_id, package_credits, package_price, package_name, payment_type) VALUES ('test-order-1', 2, 1000000, 10, 'test-package', 'alipay'), ('test-order-2', 2, 1000000, 10, 'test-package', 'alipay')`).Error; err != nil {
		t.Fatal(err)
	}
	h := &CompatHandler{services: s}
	callback := func(order string) bool {
		params := map[string]string{"pid": "test-pid", "out_trade_no": order, "trade_no": "trade-" + order, "trade_status": "TRADE_SUCCESS", "type": "alipay", "money": "10.00", "sign_type": "MD5"}
		params["sign"] = yiPaySign(params, "isolated-test-key")
		return h.handleYiPayNotify(params)
	}
	assertBalances := func(wantInviter, wantInvitee float64) {
		t.Helper()
		var inviter, invitee float64
		s.DB.Raw(`SELECT balance FROM user_credits WHERE user_id = 1`).Scan(&inviter)
		s.DB.Raw(`SELECT balance FROM user_credits WHERE user_id = 2`).Scan(&invitee)
		if inviter != wantInviter || invitee != wantInvitee {
			t.Fatalf("balances = %v/%v, want %v/%v", inviter, invitee, wantInviter, wantInvitee)
		}
	}
	// Fail after both credits and the invitation transaction have been written.
	if err := s.DB.Exec(`CREATE TRIGGER reject_invite_reward BEFORE INSERT ON invite_rewards FOR EACH ROW SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'injected reward failure'`).Error; err != nil {
		t.Fatal(err)
	}
	if callback("test-order-1") {
		t.Fatal("failed reward acknowledged successful payment")
	}
	assertBalances(0, 0)
	var status string
	s.DB.Raw(`SELECT status FROM credit_recharge_orders WHERE order_no = 'test-order-1'`).Scan(&status)
	if status != "PENDING" {
		t.Fatal("failed payment was marked paid")
	}
	var count int64
	s.DB.Raw(`SELECT COUNT(*) FROM credit_transactions`).Scan(&count)
	if count != 0 {
		t.Fatal("failed payment left transaction records")
	}
	if err := s.DB.Exec(`DROP TRIGGER reject_invite_reward`).Error; err != nil {
		t.Fatal(err)
	}
	if !callback("test-order-1") || !callback("test-order-1") {
		t.Fatal("payment retry or duplicate callback failed")
	}
	assertBalances(100000, 1000000)
	if !callback("test-order-2") {
		t.Fatal("second paid order failed")
	}
	assertBalances(200000, 2000000)
	s.DB.Raw(`SELECT COUNT(*) FROM invite_rewards WHERE reward_asset = 'CREDITS' AND cash_amount = 0 AND basis_credits = 1000000 AND reward_percent = 10`).Scan(&count)
	if count != 2 {
		t.Fatal("reward snapshots missing or duplicated")
	}
}
