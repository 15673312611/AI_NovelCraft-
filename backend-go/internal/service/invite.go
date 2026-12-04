package service

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"novel-backend-go/internal/store"
)

const inviteCodeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

type InviteService struct {
	db     *gorm.DB
	schema *store.SchemaInspector
}

func NewInviteService(db *gorm.DB, schema *store.SchemaInspector) *InviteService {
	return &InviteService{db: db, schema: schema}
}

// EnsureInviteSchema 创建邀请相关表并补齐 users 表的邀请列（幂等）。
func (s *InviteService) EnsureInviteSchema() error {
	if s == nil || s.db == nil {
		return errors.New("邀请服务未初始化")
	}
	ddls := []string{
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
	}
	for _, ddl := range ddls {
		if err := s.db.Exec(ddl).Error; err != nil {
			return fmt.Errorf("ensure invite schema: %w", err)
		}
	}
	for column, definition := range map[string]string{"invite_code": "VARCHAR(16) NULL", "invited_by": "BIGINT NULL", "invited_at": "DATETIME NULL"} {
		if err := ensureInviteColumn(s.db, "users", column, "ALTER TABLE users ADD COLUMN "+column+" "+definition); err != nil {
			return err
		}
	}
	if err := ensureInviteIndex(s.db, "users", "uk_users_invite_code", `ALTER TABLE users ADD UNIQUE KEY uk_users_invite_code (invite_code)`); err != nil {
		return err
	}
	if err := ensureInviteIndex(s.db, "users", "idx_users_invited_by", `ALTER TABLE users ADD KEY idx_users_invited_by (invited_by)`); err != nil {
		return err
	}
	// One registration per invitee; every paid order is a separate reward event.
	if err := ensureInviteIndex(s.db, "invite_rewards", "uk_invite_rewards_event", `ALTER TABLE invite_rewards ADD UNIQUE KEY uk_invite_rewards_event (invitee_id, reward_type, order_no)`); err != nil {
		return err
	}
	for _, index := range []string{"uk_invite_rewards_order", "uk_invite_rewards_register"} {
		if s.db.Migrator().HasIndex("invite_rewards", index) {
			if err := s.db.Migrator().DropIndex("invite_rewards", index); err != nil {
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
		if err := ensureInviteColumn(s.db, "invite_rewards", column, "ALTER TABLE invite_rewards ADD COLUMN "+column+" "+definition); err != nil {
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
		if err := s.db.Exec(`INSERT IGNORE INTO system_ai_config (config_key, config_value) VALUES (?, ?)`, key, value).Error; err != nil {
			return err
		}
	}
	if s.schema != nil {
		for _, column := range []string{"invite_code", "invited_by", "invited_at"} {
			s.schema.MarkColumnExists("users", column)
		}
		s.schema.MarkTableExists("invite_relations")
		s.schema.MarkTableExists("invite_rewards")
	}
	return nil
}

func ensureInviteColumn(db *gorm.DB, tableName, columnName, alterSQL string) error {
	var count int64
	if err := db.Raw(
		`SELECT COUNT(*) FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = ? AND column_name = ?`,
		tableName, columnName,
	).Scan(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	return db.Exec(alterSQL).Error
}

func ensureInviteIndex(db *gorm.DB, tableName, indexName, alterSQL string) error {
	var count int64
	if err := db.Raw(
		`SELECT COUNT(*) FROM information_schema.statistics WHERE table_schema = DATABASE() AND table_name = ? AND index_name = ?`,
		tableName, indexName,
	).Scan(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	return db.Exec(alterSQL).Error
}

// SystemConfig 读取 system_ai_config 配置（邀请模块独立副本，避免依赖其他服务的实例）。
func (s *InviteService) SystemConfig(key, fallback string) string {
	if s == nil || s.db == nil || s.schema == nil || !s.schema.TableExists("system_ai_config") {
		return fallback
	}
	var value string
	_ = s.db.Raw(`SELECT COALESCE(config_value, '') FROM system_ai_config WHERE config_key = ? LIMIT 1`, key).Scan(&value).Error
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

func (s *InviteService) configFloat(key string, fallback float64) float64 {
	value := strings.TrimSpace(s.SystemConfig(key, ""))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseFloat(value, 64)
	if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) || parsed < 0 {
		return fallback
	}
	return parsed
}

func (s *InviteService) configInt(key string, fallback int) int {
	value := strings.TrimSpace(s.SystemConfig(key, ""))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < 0 {
		return fallback
	}
	return parsed
}

func (s *InviteService) configBool(key string, fallback bool) bool {
	value := strings.ToLower(strings.TrimSpace(s.SystemConfig(key, "")))
	if value == "" {
		return fallback
	}
	return value == "true" || value == "1" || value == "on"
}

func (s *InviteService) enabled() bool {
	return s.configBool("invite_enabled", true)
}

func (s *InviteService) rewardMode() string {
	mode := strings.ToUpper(strings.TrimSpace(s.SystemConfig("invite_reward_mode", "BOTH")))
	switch mode {
	case "REGISTER_ONLY", "RECHARGE_ONLY", "BOTH":
		return mode
	}
	return "BOTH"
}

// GetOrCreateInviteCode 返回用户邀请码，没有则生成（幂等）。
func (s *InviteService) GetOrCreateInviteCode(userID int64) (string, error) {
	if userID <= 0 {
		return "", errors.New("用户不存在")
	}
	var code string
	if err := s.db.Raw(`SELECT COALESCE(invite_code, '') FROM users WHERE id = ? LIMIT 1`, userID).Scan(&code).Error; err != nil {
		return "", err
	}
	if strings.TrimSpace(code) != "" {
		return code, nil
	}
	for attempt := 0; attempt < 5; attempt++ {
		candidate, err := generateInviteCode()
		if err != nil {
			return "", err
		}
		result := s.db.Exec(`UPDATE users SET invite_code = ?, updated_at = NOW() WHERE id = ? AND (invite_code IS NULL OR invite_code = '')`, candidate, userID)
		if result.Error != nil {
			return "", result.Error
		}
		if result.RowsAffected > 0 {
			return candidate, nil
		}
		// 更新未生效：可能并发已生成或候选码撞唯一键，重查。
		if err := s.db.Raw(`SELECT COALESCE(invite_code, '') FROM users WHERE id = ? LIMIT 1`, userID).Scan(&code).Error; err != nil {
			return "", err
		}
		if strings.TrimSpace(code) != "" {
			return code, nil
		}
	}
	return "", errors.New("邀请码生成失败，请稍后重试")
}

func generateInviteCode() (string, error) {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	code := make([]byte, len(buf))
	for i, b := range buf {
		code[i] = inviteCodeAlphabet[int(b)%len(inviteCodeAlphabet)]
	}
	return string(code), nil
}

type inviteRules struct {
	Enabled                bool
	Mode                   string
	RegisterInviterCredits float64
	RegisterInviteeCredits float64
	RebatePercent          float64
	InviteeBonusPercent    float64
	RechargeMinAmount      float64
	RebateMaxPerOrder      float64
	MaxRewardedInvitees    int
	DailyRewardCap         float64
	BlockSameIP            bool
	BlockSameDevice        bool
	RequireInviteeVerified bool
	MaxBindPerIPPerDay     int
}

func (s *InviteService) rules() inviteRules {
	return inviteRules{
		Enabled:                s.enabled(),
		Mode:                   s.rewardMode(),
		RegisterInviterCredits: s.configFloat("invite_register_inviter_credits", 100000),
		RegisterInviteeCredits: s.configFloat("invite_register_invitee_credits", 0),
		RebatePercent:          math.Min(s.configFloat("invite_recharge_rebate_percent", 10), 100),
		InviteeBonusPercent:    math.Min(s.configFloat("invite_recharge_invitee_bonus_percent", 0), 100),
		RechargeMinAmount:      s.configFloat("invite_recharge_min_amount", 0),
		RebateMaxPerOrder:      s.configFloat("invite_rebate_max_per_order", 0),
		MaxRewardedInvitees:    s.configInt("invite_max_rewarded_invitees", 0),
		DailyRewardCap:         s.configFloat("invite_daily_reward_cap", 0),
		BlockSameIP:            s.configBool("invite_block_same_ip", true),
		BlockSameDevice:        s.configBool("invite_block_same_device", true),
		RequireInviteeVerified: s.configBool("invite_require_invitee_verified", true),
		MaxBindPerIPPerDay:     s.configInt("invite_max_bind_per_ip_per_day", 2),
	}
}

// InviteRuleSummary 返回给前端展示的规则摘要。
func (s *InviteService) InviteRuleSummary() map[string]any {
	rules := s.rules()
	return map[string]any{
		"enabled":                rules.Enabled,
		"mode":                   rules.Mode,
		"registerInviterCredits": rules.RegisterInviterCredits,
		"registerInviteeCredits": rules.RegisterInviteeCredits,
		"rebatePercent":          rules.RebatePercent,
		"inviteeBonusPercent":    rules.InviteeBonusPercent,
		"rechargeMinAmount":      rules.RechargeMinAmount,
		"rebateMaxPerOrder":      rules.RebateMaxPerOrder,
		"dailyRewardCap":         rules.DailyRewardCap,
		"maxRewardedInvitees":    rules.MaxRewardedInvitees,
		"rewardAsset":            "CREDITS",
		"cashbackEnabled":        false,
	}
}

// InviteIdentity 注册请求侧身份信息，用于同源防刷检测。
type InviteIdentity struct {
	IP          string
	BrowserID   string
	Fingerprint string
}

// BindInvite 在注册事务内绑定邀请关系（一次性），并按配置发放注册奖励。
// inviteEnabled 关闭或邀请码为空时静默跳过；邀请码填写了但无效时返回错误。
func (s *InviteService) BindInvite(tx *gorm.DB, inviteeID int64, inviteeEmail, code string, identity InviteIdentity) error {
	if s == nil || tx == nil || inviteeID <= 0 {
		return nil
	}
	code = strings.ToUpper(strings.TrimSpace(code))
	if code == "" {
		return nil
	}
	rules := (&InviteService{db: tx, schema: s.schema}).rules()
	if !rules.Enabled {
		return nil
	}

	var inviter struct {
		ID            int64
		Email         string
		Status        string
		EmailVerified bool
		CreatedAt     time.Time
	}
	if err := tx.Raw(`SELECT id, email, status, email_verified, created_at FROM users WHERE invite_code = ? LIMIT 1 FOR UPDATE`, code).Scan(&inviter).Error; err != nil {
		return err
	}
	if inviter.ID == 0 {
		return errors.New("邀请码无效")
	}
	if inviter.ID == inviteeID {
		return errors.New("不能使用自己的邀请码")
	}
	if !strings.EqualFold(strings.TrimSpace(inviter.Status), "ACTIVE") {
		return errors.New("邀请码不可用")
	}
	if strings.EqualFold(strings.TrimSpace(inviteeEmail), strings.TrimSpace(inviter.Email)) {
		return errors.New("不能使用自己的邀请码")
	}

	// 邮箱已验证门槛（微信注册 email_verified=false）
	var inviteeVerified bool
	if err := tx.Raw(`SELECT COALESCE(email_verified, 0) FROM users WHERE id = ? LIMIT 1`, inviteeID).Scan(&inviteeVerified).Error; err != nil {
		return err
	}
	if rules.RequireInviteeVerified && !inviteeVerified {
		return errors.New("当前注册方式暂不支持邀请绑定")
	}

	// 同源检测：与邀请人自己的注册身份比对（user_auth_activity_logs）
	if rules.BlockSameIP || rules.BlockSameDevice {
		var inviterLog struct {
			IPAddress       string
			BrowserID       string
			FingerprintHash string
		}
		_ = tx.Raw(`
			SELECT COALESCE(ip_address, '') AS ip_address,
			       COALESCE(browser_id, '') AS browser_id,
			       COALESCE(fingerprint_hash, '') AS fingerprint_hash
			FROM user_auth_activity_logs
			WHERE user_id = ? AND event_type = 'REGISTER'
			ORDER BY id DESC
			LIMIT 1
		`, inviter.ID).Scan(&inviterLog).Error
		if rules.BlockSameIP && inviterLog.IPAddress != "" && identity.IP != "" && inviterLog.IPAddress == identity.IP {
			return errors.New("邀请绑定失败：与邀请人注册网络环境相同")
		}
		if rules.BlockSameDevice && inviterLog.BrowserID != "" && identity.BrowserID != "" && inviterLog.BrowserID == identity.BrowserID {
			return errors.New("邀请绑定失败：与邀请人设备信息相同")
		}
		if rules.BlockSameDevice && inviterLog.FingerprintHash != "" && identity.Fingerprint != "" && inviterLog.FingerprintHash == identity.Fingerprint {
			return errors.New("邀请绑定失败：与邀请人设备信息相同")
		}
	}

	// 同 IP 24h 被邀请绑定次数上限
	if identity.IP != "" && rules.MaxBindPerIPPerDay > 0 {
		var count int64
		if err := tx.Raw(`SELECT COUNT(*) FROM invite_relations WHERE invitee_ip = ? AND created_at > ?`, identity.IP, time.Now().Add(-24*time.Hour)).Scan(&count).Error; err != nil {
			return err
		}
		if count >= int64(rules.MaxBindPerIPPerDay) {
			return errors.New("当前网络邀请注册次数已达上限，请24小时后再试")
		}
	}

	emailHash := inviteeEmailHash(inviteeEmail)
	registerReward := 0.0
	inviteeReward := 0.0
	if modeGrantsRegisterReward(rules.Mode) {
		if rules.MaxRewardedInvitees > 0 {
			var rewardedCount int64
			if err := tx.Raw(`SELECT COUNT(*) FROM invite_rewards WHERE inviter_id = ? AND reward_type = 'REGISTER' FOR UPDATE`, inviter.ID).Scan(&rewardedCount).Error; err != nil {
				return err
			}
			if rewardedCount >= int64(rules.MaxRewardedInvitees) {
				// 超出名额：关系照常建立，但不发注册奖励
				registerReward = 0
				inviteeReward = 0
			} else {
				registerReward = rules.RegisterInviterCredits
				inviteeReward = rules.RegisterInviteeCredits
			}
		} else {
			registerReward = rules.RegisterInviterCredits
			inviteeReward = rules.RegisterInviteeCredits
		}
		// 邀请人单日奖励上限：0 = 不限
		if rules.DailyRewardCap > 0 && registerReward > 0 {
			var todayTotal float64
			dayStart := time.Date(time.Now().Year(), time.Now().Month(), time.Now().Day(), 0, 0, 0, 0, time.Now().Location())
			if err := tx.Raw(`
				SELECT COALESCE(SUM(credits), 0)
				FROM invite_rewards
				WHERE inviter_id = ? AND created_at >= ? FOR UPDATE
			`, inviter.ID, dayStart).Scan(&todayTotal).Error; err != nil {
				return err
			}
			if todayTotal+registerReward > rules.DailyRewardCap {
				allowed := rules.DailyRewardCap - todayTotal
				if allowed <= 0 {
					registerReward = 0
				} else {
					registerReward = roundInviteCredits(allowed)
				}
			}
		}
	}

	if err := tx.Exec(`
		INSERT INTO invite_relations (inviter_id, invitee_id, invitee_email_hash, invitee_ip, invitee_browser_id, invitee_fingerprint, register_reward_credits, status, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, 'ACTIVE', NOW())
	`, inviter.ID, inviteeID, emailHash, identity.IP, identity.BrowserID, identity.Fingerprint, registerReward).Error; err != nil {
		return err
	}
	if err := tx.Exec(`UPDATE users SET invited_by = ?, invited_at = NOW(), updated_at = NOW() WHERE id = ?`, inviter.ID, inviteeID).Error; err != nil {
		return err
	}

	if registerReward > 0 || inviteeReward > 0 {
		if err := grantRegisterReward(tx, inviter.ID, inviteeID, registerReward, inviteeReward); err != nil {
			return err
		}
		if err := tx.Exec(`
			INSERT INTO invite_rewards (inviter_id, invitee_id, reward_type, credits, invitee_bonus_credits, order_no, created_at)
			VALUES (?, ?, 'REGISTER', ?, ?, '', NOW())
		`, inviter.ID, inviteeID, registerReward, inviteeReward).Error; err != nil {
			return err
		}
	}
	return nil
}

func modeGrantsRegisterReward(mode string) bool {
	return mode == "REGISTER_ONLY" || mode == "BOTH"
}

func modeGrantsRechargeRebate(mode string) bool {
	return mode == "RECHARGE_ONLY" || mode == "BOTH"
}

func grantRegisterReward(tx *gorm.DB, inviterID, inviteeID int64, inviterCredits, inviteeCredits float64) error {
	if inviterCredits > 0 {
		after, ok := addInviteCredits(tx, inviterID, inviterCredits)
		if !ok {
			return errors.New("邀请奖励发放失败")
		}
		if err := recordInviteTransaction(tx, inviterID, inviterCredits, after-inviterCredits, after, "邀请注册奖励"); err != nil {
			return err
		}
	}
	if inviteeCredits > 0 {
		after, ok := addInviteCredits(tx, inviteeID, inviteeCredits)
		if !ok {
			return errors.New("邀请奖励发放失败")
		}
		if err := recordInviteTransaction(tx, inviteeID, inviteeCredits, after-inviteeCredits, after, "受邀注册奖励"); err != nil {
			return err
		}
	}
	return nil
}

// addInviteCredits 增量加字数并确保账户存在（原生 SQL upsert，规避 GORM 空更新问题）。
// 返回加字数后的余额（若无法读取返回 false）。
func addInviteCredits(tx *gorm.DB, userID int64, credits float64) (float64, bool) {
	if err := tx.Exec(`
		INSERT INTO user_credits (user_id, balance, total_gifted, total_recharged, total_consumed, frozen_amount, created_at, updated_at)
		VALUES (?, ?, ?, 0, 0, 0, NOW(), NOW())
		ON DUPLICATE KEY UPDATE balance = COALESCE(balance, 0) + VALUES(balance),
			total_gifted = COALESCE(total_gifted, 0) + VALUES(total_gifted),
			updated_at = NOW()
	`, userID, credits, credits).Error; err != nil {
		return 0, false
	}
	var after float64
	if err := tx.Raw(`SELECT COALESCE(balance, 0) FROM user_credits WHERE user_id = ?`, userID).Scan(&after).Error; err != nil {
		return 0, false
	}
	return after, true
}

func recordInviteTransaction(tx *gorm.DB, userID int64, amount, before, after float64, description string) error {
	return tx.Exec(`
		INSERT INTO credit_transactions (user_id, type, amount, balance_before, balance_after, description, credit_source, created_at)
		VALUES (?, 'INVITE_REWARD', ?, ?, ?, ?, 'INVITE', NOW())
	`, userID, amount, before, after, description).Error
}

// ApplyRechargeRebate 在充值回调事务内给邀请人返利（幂等：order_no 唯一键）。
// order 为已校验支付签名的 credit_recharge_orders 行；失败必须回滚整个充值事务。
func (s *InviteService) ApplyRechargeRebate(tx *gorm.DB, order map[string]any) error {
	if s == nil || tx == nil || len(order) == 0 {
		return nil
	}
	rules := (&InviteService{db: tx, schema: s.schema}).rules()
	if !rules.Enabled || !modeGrantsRechargeRebate(rules.Mode) {
		return nil
	}
	if rules.RebatePercent <= 0 && rules.InviteeBonusPercent <= 0 {
		return nil
	}
	inviteeID := pickInviteInt64(order["user_id"], 0)
	if inviteeID <= 0 {
		return nil
	}
	// 关系已被管理员封禁则不返利
	var relation struct {
		ID        int64
		InviterID int64
		Status    string
	}
	if err := tx.Raw(`SELECT id, inviter_id, status FROM invite_relations WHERE invitee_id = ? LIMIT 1 FOR UPDATE`, inviteeID).Scan(&relation).Error; err != nil {
		return err
	}
	if relation.ID == 0 || relation.Status != "ACTIVE" {
		return nil
	}
	// Serialize all rewards for an inviter so concurrent registrations/orders respect caps.
	var inviterStatus string
	if err := tx.Raw(`SELECT status FROM users WHERE id = ? FOR UPDATE`, relation.InviterID).Scan(&inviterStatus).Error; err != nil {
		return err
	}
	if inviterStatus != "ACTIVE" {
		return nil
	}
	packageCredits := pickInviteFloat(order["package_credits"], 0)
	if packageCredits <= 0 {
		return nil
	}
	if rules.RechargeMinAmount > 0 && packageCredits < rules.RechargeMinAmount {
		return nil
	}
	orderNo := pickInviteString(order["order_no"])
	if orderNo == "" {
		return nil
	}

	inviterRebate := roundInviteCredits(packageCredits * rules.RebatePercent / 100)
	if rules.RebateMaxPerOrder > 0 && inviterRebate > rules.RebateMaxPerOrder {
		inviterRebate = roundInviteCredits(rules.RebateMaxPerOrder)
	}
	inviteeBonus := roundInviteCredits(packageCredits * rules.InviteeBonusPercent / 100)
	if inviterRebate <= 0 && inviteeBonus <= 0 {
		return nil
	}

	// 幂等检查（唯一键兜底防并发）
	var rewardID int64
	if err := tx.Raw(`SELECT id FROM invite_rewards WHERE order_no = ? AND reward_type = 'RECHARGE_REBATE' AND invitee_id = ? LIMIT 1 FOR UPDATE`, orderNo, inviteeID).Scan(&rewardID).Error; err != nil {
		return err
	}
	if rewardID > 0 {
		return nil
	}

	// 邀请人单日奖励上限（含注册奖励与返利）：0 = 不限
	if rules.DailyRewardCap > 0 && inviterRebate > 0 {
		dayStart := time.Date(time.Now().Year(), time.Now().Month(), time.Now().Day(), 0, 0, 0, 0, time.Now().Location())
		var todayTotal float64
		if err := tx.Raw(`SELECT COALESCE(SUM(credits), 0) FROM invite_rewards WHERE inviter_id = ? AND created_at >= ? FOR UPDATE`, relation.InviterID, dayStart).Scan(&todayTotal).Error; err != nil {
			return err
		}
		if todayTotal+inviterRebate > rules.DailyRewardCap {
			allowed := rules.DailyRewardCap - todayTotal
			if allowed <= 0 {
				inviterRebate = 0
			} else {
				inviterRebate = roundInviteCredits(allowed)
			}
		}
	}
	if inviterRebate <= 0 && inviteeBonus <= 0 {
		return nil
	}

	if inviterRebate > 0 {
		after, ok := addInviteCredits(tx, relation.InviterID, inviterRebate)
		if !ok {
			return errors.New("邀请返利发放失败")
		}
		if err := recordInviteTransaction(tx, relation.InviterID, inviterRebate, after-inviterRebate, after, fmt.Sprintf("邀请好友充值返字数 订单:%s", orderNo)); err != nil {
			return err
		}
	}
	if inviteeBonus > 0 {
		after, ok := addInviteCredits(tx, inviteeID, inviteeBonus)
		if !ok {
			return errors.New("受邀充值加成发放失败")
		}
		if err := recordInviteTransaction(tx, inviteeID, inviteeBonus, after-inviteeBonus, after, fmt.Sprintf("受邀充值加成 订单:%s", orderNo)); err != nil {
			return err
		}
	}
	return tx.Exec(`
		INSERT INTO invite_rewards (inviter_id, invitee_id, reward_type, credits, invitee_bonus_credits, order_no, basis_credits, reward_percent, created_at)
		VALUES (?, ?, 'RECHARGE_REBATE', ?, ?, ?, ?, ?, NOW())
	`, relation.InviterID, inviteeID, inviterRebate, inviteeBonus, orderNo, packageCredits, rules.RebatePercent).Error
}

// GetInviteSummary 用户端邀请信息。
func (s *InviteService) GetInviteSummary(userID int64) (map[string]any, error) {
	code, err := s.GetOrCreateInviteCode(userID)
	if err != nil {
		return nil, err
	}
	var inviteCount int64
	_ = s.db.Raw(`SELECT COUNT(*) FROM invite_relations WHERE inviter_id = ?`, userID).Scan(&inviteCount).Error
	var totals struct {
		TotalEarned    float64
		RegisterEarned float64
		RechargeEarned float64
		TodayEarned    float64
	}
	now := time.Now()
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	if err := s.db.Raw(`SELECT COALESCE(SUM(credits), 0) AS total_earned,
	 COALESCE(SUM(CASE WHEN reward_type = 'REGISTER' THEN credits ELSE 0 END), 0) AS register_earned,
	 COALESCE(SUM(CASE WHEN reward_type = 'RECHARGE_REBATE' THEN credits ELSE 0 END), 0) AS recharge_earned,
	 COALESCE(SUM(CASE WHEN created_at >= ? THEN credits ELSE 0 END), 0) AS today_earned
	 FROM invite_rewards WHERE inviter_id = ?`, dayStart, userID).Scan(&totals).Error; err != nil {
		return nil, err
	}
	return map[string]any{
		"inviteCode":     code,
		"inviteCount":    inviteCount,
		"totalEarned":    totals.TotalEarned,
		"registerEarned": totals.RegisterEarned,
		"rechargeEarned": totals.RechargeEarned,
		"todayEarned":    totals.TodayEarned,
		"rules":          s.InviteRuleSummary(),
	}, nil
}

// GetInviteRecords 用户端邀请记录（分页）。
func (s *InviteService) GetInviteRecords(userID int64, page, size int) ([]map[string]any, int64) {
	rows := make([]map[string]any, 0)
	var total int64
	_ = s.db.Raw(`SELECT COUNT(*) FROM invite_relations WHERE inviter_id = ?`, userID).Scan(&total).Error
	if total == 0 {
		return rows, 0
	}
	_ = s.db.Raw(`
		SELECT r.invitee_id AS inviteeId,
		       COALESCE(u.nickname, u.username, CONCAT('用户', r.invitee_id)) AS inviteeName,
		       r.register_reward_credits AS registerReward,
		       COALESCE((SELECT SUM(re.credits) FROM invite_rewards re WHERE re.inviter_id = r.inviter_id AND re.invitee_id = r.invitee_id AND re.reward_type = 'RECHARGE_REBATE'), 0) AS rebateTotal,
		       r.status,
		       r.created_at AS createdAt
		FROM invite_relations r
		LEFT JOIN users u ON u.id = r.invitee_id
		WHERE r.inviter_id = ?
		ORDER BY r.id DESC
		LIMIT ? OFFSET ?
	`, userID, size, page*size).Scan(&rows)
	return rows, total
}

func inviteeEmailHash(email string) string {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(email))
	return hex.EncodeToString(sum[:])
}

func roundInviteCredits(value float64) float64 {
	return math.Floor(value*100+0.5) / 100
}

func pickInviteString(value any) string {
	switch v := value.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(v)
	case []uint8:
		return strings.TrimSpace(string(v))
	default:
		return strings.TrimSpace(fmt.Sprint(value))
	}
}

func pickInviteInt64(value any, fallback int64) int64 {
	switch v := value.(type) {
	case int:
		return int64(v)
	case int64:
		return v
	case float64:
		return int64(v)
	case []uint8:
		parsed := int64(0)
		_, err := fmt.Sscanf(string(v), "%d", &parsed)
		if err == nil {
			return parsed
		}
	case string:
		parsed := int64(0)
		_, err := fmt.Sscanf(strings.TrimSpace(v), "%d", &parsed)
		if err == nil {
			return parsed
		}
	}
	return fallback
}

func pickInviteFloat(value any, fallback float64) float64 {
	switch v := value.(type) {
	case float64:
		return v
	case float32:
		return float64(v)
	case int:
		return float64(v)
	case int64:
		return float64(v)
	case []uint8:
		parsed := 0.0
		_, err := fmt.Sscanf(string(v), "%g", &parsed)
		if err == nil {
			return parsed
		}
	case string:
		parsed := 0.0
		_, err := fmt.Sscanf(strings.TrimSpace(v), "%g", &parsed)
		if err == nil {
			return parsed
		}
	}
	return fallback
}
