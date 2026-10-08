package handler

import (
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"novel-admin/model"
)

type CreditHandler struct {
	db     *gorm.DB
	schema *schemaInspector
}

const (
	maxManualCreditAmount       = 100000000.0
	maxPackageCreditAmount      = 100000000.0
	maxRegistrationBonusCredits = 1000000.0
)

var paymentConfigAliasMap = map[string]string{
	"enabled":            "payment_yipay_enabled",
	"gatewayUrl":         "payment_yipay_gateway_url",
	"pid":                "payment_yipay_pid",
	"key":                "payment_yipay_key",
	"notifyUrl":          "payment_yipay_notify_url",
	"returnUrl":          "payment_yipay_return_url",
	"orderExpireMinutes": "payment_order_expire_minutes",
	"supportedTypes":     "payment_yipay_supported_types",
}

func NewCreditHandler(db *gorm.DB) *CreditHandler {
	return &CreditHandler{db: db, schema: newSchemaInspector(db)}
}

func (h *CreditHandler) GetUsers(c *gin.Context) {
	if !h.schema.TableExists("user_credits") {
		page := queryIntDefault(c, "page", 0)
		size := queryIntDefault(c, "size", 20)
		c.JSON(http.StatusOK, model.NewSpringPageResult([]model.UserCredit{}, 0, page, size))
		return
	}
	page := queryIntDefault(c, "page", 0)
	size := queryIntDefault(c, "size", 20)
	keyword := c.Query("keyword")
	offset := page * size

	var rows []model.UserCredit
	var total int64

	selectSQL, joinSQL := h.creditUserDetailSQL()
	keywordCols := []string{"u.username", "u.email", "CAST(u.id AS CHAR)"}
	if h.schema.TableExists("user_auth_activity_logs") {
		keywordCols = append(keywordCols,
			"last_auth.ip_address",
			"register_auth.ip_address",
			"last_auth.browser_id",
			"last_auth.fingerprint_hash",
		)
	}
	kw, kwArgs := keywordClause(keyword, keywordCols...)
	listArgs := append(append([]interface{}{}, kwArgs...), size, offset)
	h.db.Raw(`SELECT `+selectSQL+`
		FROM user_credits uc JOIN users u ON u.id = uc.user_id
		`+joinSQL+`
		WHERE 1=1`+kw+` ORDER BY uc.balance DESC LIMIT ? OFFSET ?`, listArgs...).Scan(&rows)
	h.db.Raw(`SELECT COUNT(*) FROM user_credits uc JOIN users u ON u.id = uc.user_id
		` + joinSQL + `
		WHERE 1=1` + kw, kwArgs...).Scan(&total)

	c.JSON(http.StatusOK, model.NewSpringPageResult(rows, total, page, size))
}

func (h *CreditHandler) GetUser(c *gin.Context) {
	if !h.schema.TableExists("user_credits") {
		c.JSON(http.StatusNotFound, gin.H{"message": "积分账户表不存在"})
		return
	}
	userID := c.Param("userId")
	var row model.UserCredit
	selectSQL, joinSQL := h.creditUserDetailSQL()
	h.db.Raw(`SELECT `+selectSQL+`
		FROM user_credits uc JOIN users u ON u.id = uc.user_id
		`+joinSQL+`
		WHERE uc.user_id=?`, userID).Scan(&row)
	if row.ID == 0 {
		c.JSON(http.StatusNotFound, gin.H{"message": "不存在"})
		return
	}
	c.JSON(http.StatusOK, row)
}

func (h *CreditHandler) Recharge(c *gin.Context) {
	if !h.schema.TableExists("user_credits") || !h.schema.TableExists("credit_transactions") {
		c.JSON(http.StatusServiceUnavailable, gin.H{"success": false, "message": "积分模块尚未初始化"})
		return
	}
	userID := c.Param("userId")
	var body struct {
		Amount      float64 `json:"amount"`
		Description string  `json:"description"`
		OperatorID  *int64  `json:"operatorId"`
	}
	c.ShouldBindJSON(&body)
	if !validCreditAmount(body.Amount, maxManualCreditAmount, false) {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "充值字数金额异常"})
		return
	}

	var credit model.UserCredit
	h.db.Raw("SELECT * FROM user_credits WHERE user_id=?", userID).Scan(&credit)
	// For a brand-new account the pre-recharge balance is 0; otherwise it is the
	// balance read above (before the incremental update below).
	balanceBefore := credit.Balance
	if credit.ID == 0 {
		balanceBefore = 0
	}

	err := h.db.Transaction(func(tx *gorm.DB) error {
		if credit.ID == 0 {
			if err := tx.Exec("INSERT INTO user_credits (user_id, balance, total_recharged) VALUES (?,?,?)", userID, body.Amount, body.Amount).Error; err != nil {
				return err
			}
		} else {
			if err := tx.Exec("UPDATE user_credits SET balance=balance+?, total_recharged=total_recharged+? WHERE user_id=?", body.Amount, body.Amount, userID).Error; err != nil {
				return err
			}
		}
		return recordCreditTransaction(tx, userID, "RECHARGE", body.Amount, balanceBefore, body.Description, body.OperatorID)
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "充值失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "充值成功"})
}

func (h *CreditHandler) Gift(c *gin.Context) {
	if !h.schema.TableExists("user_credits") || !h.schema.TableExists("credit_transactions") {
		c.JSON(http.StatusServiceUnavailable, gin.H{"success": false, "message": "积分模块尚未初始化"})
		return
	}
	userID := c.Param("userId")
	var body struct {
		Amount      float64 `json:"amount"`
		Description string  `json:"description"`
		OperatorID  *int64  `json:"operatorId"`
	}
	c.ShouldBindJSON(&body)
	if !validCreditAmount(body.Amount, maxManualCreditAmount, false) {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "赠送字数金额异常"})
		return
	}

	var credit model.UserCredit
	h.db.Raw("SELECT * FROM user_credits WHERE user_id=?", userID).Scan(&credit)
	// For a brand-new account the pre-gift balance is 0; otherwise it is the
	// balance read above (before the incremental update below).
	balanceBefore := credit.Balance
	if credit.ID == 0 {
		balanceBefore = 0
	}

	err := h.db.Transaction(func(tx *gorm.DB) error {
		if credit.ID == 0 {
			if err := tx.Exec("INSERT INTO user_credits (user_id, balance, total_gifted) VALUES (?,?,?)", userID, body.Amount, body.Amount).Error; err != nil {
				return err
			}
		} else {
			if err := tx.Exec("UPDATE user_credits SET balance=balance+?, total_gifted=COALESCE(total_gifted,0)+? WHERE user_id=?", body.Amount, body.Amount, userID).Error; err != nil {
				return err
			}
		}
		return recordCreditTransaction(tx, userID, "GIFT", body.Amount, balanceBefore, body.Description, body.OperatorID)
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "赠送失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "赠送成功"})
}

func (h *CreditHandler) Adjust(c *gin.Context) {
	if !h.schema.TableExists("user_credits") || !h.schema.TableExists("credit_transactions") {
		c.JSON(http.StatusServiceUnavailable, gin.H{"success": false, "message": "积分模块尚未初始化"})
		return
	}
	userID := c.Param("userId")
	var body struct {
		Amount      float64 `json:"amount"`
		Description string  `json:"description"`
		OperatorID  *int64  `json:"operatorId"`
	}
	c.ShouldBindJSON(&body)
	if !validCreditAmount(body.Amount, maxManualCreditAmount, true) {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "调整字数金额异常"})
		return
	}

	var credit model.UserCredit
	h.db.Raw("SELECT * FROM user_credits WHERE user_id=?", userID).Scan(&credit)
	if credit.ID == 0 {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "用户积分账户不存在"})
		return
	}
	h.db.Exec("UPDATE user_credits SET balance=balance+? WHERE user_id=?", body.Amount, userID)
	h.recordTransaction(userID, "ADMIN_ADJUST", body.Amount, credit.Balance, body.Description, body.OperatorID)
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "调整成功"})
}

func (h *CreditHandler) GetTransactions(c *gin.Context) {
	if !h.schema.TableExists("credit_transactions") {
		page := queryIntDefault(c, "page", 0)
		size := queryIntDefault(c, "size", 20)
		c.JSON(http.StatusOK, model.NewSpringPageResult([]model.CreditTransaction{}, 0, page, size))
		return
	}
	page := queryIntDefault(c, "page", 0)
	size := queryIntDefault(c, "size", 20)
	userID := c.Query("userId")
	txType := c.Query("type")
	offset := page * size

	var rows []model.CreditTransaction
	var total int64
	operatorSelect := "NULL AS operator_name"
	operatorJoin := ""
	if h.schema.ColumnExists("credit_transactions", "operator_id") {
		operatorSelect = "COALESCE(op.username, '') AS operator_name"
		operatorJoin = " LEFT JOIN users op ON op.id = ct.operator_id"
	}

	where := " WHERE 1=1"
	args := make([]interface{}, 0, 2)
	if userID != "" {
		parsedUserID, err := strconv.ParseInt(userID, 10, 64)
		if err != nil || parsedUserID <= 0 {
			c.JSON(http.StatusBadRequest, gin.H{"message": "用户ID参数错误"})
			return
		}
		where += " AND ct.user_id=?"
		args = append(args, parsedUserID)
	}
	if txType != "" {
		where += " AND ct.type=?"
		args = append(args, txType)
	}

	listArgs := append(append([]interface{}{}, args...), size, offset)
	h.db.Raw(`SELECT ct.*, u.username, `+operatorSelect+` FROM credit_transactions ct
		LEFT JOIN users u ON u.id = ct.user_id`+operatorJoin+where+
		` ORDER BY ct.created_at DESC LIMIT ? OFFSET ?`, listArgs...).Scan(&rows)
	h.db.Raw(`SELECT COUNT(*) FROM credit_transactions ct`+where, args...).Scan(&total)

	c.JSON(http.StatusOK, model.NewSpringPageResult(rows, total, page, size))
}

func (h *CreditHandler) Statistics(c *gin.Context) {
	if !h.schema.TableExists("user_credits") || !h.schema.TableExists("credit_transactions") {
		c.JSON(http.StatusOK, gin.H{
			"totalBalance":   0,
			"totalConsumed":  0,
			"totalRecharged": 0,
			"totalUsers":     0,
			"todayConsumed":  0,
			"monthConsumed":  0,
			"todayRecharged": 0,
			"monthRecharged": 0,
		})
		return
	}
	var totalBalance, totalConsumed, totalRecharged float64
	var totalUsers int64
	now := time.Now()
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())

	h.db.Raw("SELECT COALESCE(SUM(balance),0) FROM user_credits").Scan(&totalBalance)
	h.db.Raw("SELECT COALESCE(SUM(total_consumed),0) FROM user_credits").Scan(&totalConsumed)
	h.db.Raw("SELECT COALESCE(SUM(total_recharged),0) FROM user_credits").Scan(&totalRecharged)
	h.db.Raw("SELECT COUNT(*) FROM user_credits").Scan(&totalUsers)

	var todayConsumed, monthConsumed, todayRecharged, monthRecharged float64
	h.db.Raw("SELECT COALESCE(SUM(ABS(amount)),0) FROM credit_transactions WHERE type='CONSUME' AND created_at>=?", todayStart).Scan(&todayConsumed)
	h.db.Raw("SELECT COALESCE(SUM(ABS(amount)),0) FROM credit_transactions WHERE type='CONSUME' AND created_at>=?", monthStart).Scan(&monthConsumed)
	h.db.Raw("SELECT COALESCE(SUM(amount),0) FROM credit_transactions WHERE type='RECHARGE' AND created_at>=?", todayStart).Scan(&todayRecharged)
	h.db.Raw("SELECT COALESCE(SUM(amount),0) FROM credit_transactions WHERE type='RECHARGE' AND created_at>=?", monthStart).Scan(&monthRecharged)

	c.JSON(http.StatusOK, gin.H{
		"totalBalance":   totalBalance,
		"totalConsumed":  totalConsumed,
		"totalRecharged": totalRecharged,
		"totalUsers":     totalUsers,
		"todayConsumed":  todayConsumed,
		"monthConsumed":  monthConsumed,
		"todayRecharged": todayRecharged,
		"monthRecharged": monthRecharged,
	})
}

func (h *CreditHandler) ModelUsage(c *gin.Context) {
	if !h.schema.TableExists("credit_transactions") {
		c.JSON(http.StatusOK, []interface{}{})
		return
	}
	days := queryIntDefault(c, "days", 30)
	type Row struct {
		ModelID           string  `json:"modelId"`
		CallCount         int     `json:"callCount"`
		InputTokens       int64   `json:"inputTokens"`
		OutputTokens      int64   `json:"outputTokens"`
		TotalInputTokens  int64   `json:"totalInputTokens"`
		TotalOutputTokens int64   `json:"totalOutputTokens"`
		TotalCost         float64 `json:"totalCost"`
	}
	var rows []Row
	h.db.Raw(`SELECT model_id, COUNT(*) as call_count,
		COALESCE(SUM(input_tokens),0) as input_tokens,
		COALESCE(SUM(output_tokens),0) as output_tokens,
		COALESCE(SUM(input_tokens),0) as total_input_tokens,
		COALESCE(SUM(output_tokens),0) as total_output_tokens,
		COALESCE(SUM(ABS(amount)),0) as total_cost
		FROM credit_transactions
		WHERE type='CONSUME' AND created_at >= DATE_SUB(NOW(), INTERVAL ? DAY)
		GROUP BY model_id ORDER BY total_cost DESC`, days).Scan(&rows)
	c.JSON(http.StatusOK, rows)
}

// Packages
func (h *CreditHandler) GetPackages(c *gin.Context) {
	if !h.schema.TableExists("credit_packages") {
		c.JSON(http.StatusOK, []model.CreditPackage{})
		return
	}
	var pkgs []model.CreditPackage
	h.db.Order("sort_order ASC").Find(&pkgs)
	c.JSON(http.StatusOK, pkgs)
}

func (h *CreditHandler) CreatePackage(c *gin.Context) {
	if !h.schema.TableExists("credit_packages") {
		c.JSON(http.StatusServiceUnavailable, gin.H{"success": false, "message": "积分套餐表不存在"})
		return
	}
	var pkg model.CreditPackage
	c.ShouldBindJSON(&pkg)
	if !validCreditAmount(pkg.Credits, maxPackageCreditAmount, false) {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "套餐字数金额异常"})
		return
	}
	h.db.Create(&pkg)
	c.JSON(http.StatusOK, pkg)
}

func (h *CreditHandler) UpdatePackage(c *gin.Context) {
	if !h.schema.TableExists("credit_packages") {
		c.JSON(http.StatusServiceUnavailable, gin.H{"success": false, "message": "积分套餐表不存在"})
		return
	}
	id := c.Param("id")
	var pkg model.CreditPackage
	c.ShouldBindJSON(&pkg)
	if !validCreditAmount(pkg.Credits, maxPackageCreditAmount, false) {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "套餐字数金额异常"})
		return
	}
	h.db.Model(&model.CreditPackage{}).Where("id=?", id).Updates(map[string]interface{}{
		"name": pkg.Name, "price": pkg.Price, "credits": pkg.Credits,
		"description": pkg.Description, "is_active": pkg.IsActive, "sort_order": pkg.SortOrder,
	})
	h.db.First(&pkg, id)
	c.JSON(http.StatusOK, pkg)
}

func (h *CreditHandler) DeletePackage(c *gin.Context) {
	if !h.schema.TableExists("credit_packages") {
		c.JSON(http.StatusServiceUnavailable, gin.H{"success": false, "message": "积分套餐表不存在"})
		return
	}
	id := c.Param("id")
	h.db.Delete(&model.CreditPackage{}, id)
	c.JSON(http.StatusOK, gin.H{"success": true})
}

// Config
func (h *CreditHandler) GetRegistrationBonus(c *gin.Context) {
	val := h.getConfig("new_user_gift_credits")
	if val == "" {
		val = "100"
	}
	c.JSON(http.StatusOK, val)
}

func (h *CreditHandler) UpdateRegistrationBonus(c *gin.Context) {
	var body map[string]string
	c.ShouldBindJSON(&body)
	if amount, ok := body["amount"]; ok {
		parsed, err := strconv.ParseFloat(strings.TrimSpace(amount), 64)
		if err != nil || !validCreditAmount(parsed, maxRegistrationBonusCredits, false) {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "注册赠送字数金额异常"})
			return
		}
		h.upsertConfig("new_user_gift_credits", amount)
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}

func (h *CreditHandler) GetPaymentConfig(c *gin.Context) {
	enabledRaw := h.getConfig(paymentConfigAliasMap["enabled"])
	gatewayURL := h.getConfig(paymentConfigAliasMap["gatewayUrl"])
	pid := h.getConfig(paymentConfigAliasMap["pid"])
	key := h.getConfig(paymentConfigAliasMap["key"])
	notifyURL := h.getConfig(paymentConfigAliasMap["notifyUrl"])
	returnURL := h.getConfig(paymentConfigAliasMap["returnUrl"])
	orderExpireRaw := h.getConfig(paymentConfigAliasMap["orderExpireMinutes"])
	supportedTypesRaw := h.getConfig(paymentConfigAliasMap["supportedTypes"])
	supportedTypes := splitConfigList(supportedTypesRaw)
	if len(supportedTypes) == 0 {
		supportedTypes = []string{"alipay", "wxpay"}
	}

	maskedKey := maskAPIKey(key)
	enabled := enabledRaw == "true" || enabledRaw == "1"
	orderExpireMinutes := parseConfigInt(orderExpireRaw, 30)
	if supportedTypesRaw == "" {
		supportedTypesRaw = strings.Join(supportedTypes, ",")
	}

	c.JSON(http.StatusOK, gin.H{
		"enabled":                       enabled,
		"gatewayUrl":                    gatewayURL,
		"pid":                           pid,
		"key":                           maskedKey,
		"notifyUrl":                     notifyURL,
		"returnUrl":                     returnURL,
		"orderExpireMinutes":            orderExpireMinutes,
		"supportedTypes":                supportedTypes,
		"payment_yipay_enabled":         enabled,
		"payment_yipay_gateway_url":     gatewayURL,
		"payment_yipay_pid":             pid,
		"payment_yipay_key":             maskedKey,
		"payment_yipay_notify_url":      notifyURL,
		"payment_yipay_return_url":      returnURL,
		"payment_order_expire_minutes":  orderExpireMinutes,
		"payment_yipay_supported_types": supportedTypesRaw,
	})
}

func (h *CreditHandler) UpdatePaymentConfig(c *gin.Context) {
	var body map[string]interface{}
	c.ShouldBindJSON(&body)
	for key, value := range body {
		targetKey := key
		if aliasKey, ok := paymentConfigAliasMap[key]; ok {
			targetKey = aliasKey
		}
		if _, ok := paymentConfigAliasMap[key]; !ok && !isPaymentConfigStorageKey(targetKey) {
			continue
		}

		strVal := stringifyPaymentConfigValue(value)
		if targetKey == paymentConfigAliasMap["key"] && (strVal == "" || containsMask(strVal)) {
			continue
		}

		h.upsertConfig(targetKey, strVal)
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}

func (h *CreditHandler) VerifyPaymentConfig(c *gin.Context) {
	var body map[string]interface{}
	c.ShouldBindJSON(&body)
	gatewayURL := h.paymentConfigValue(body, false, "gatewayUrl", paymentConfigAliasMap["gatewayUrl"])
	pid := h.paymentConfigValue(body, false, "pid", paymentConfigAliasMap["pid"])
	key := h.paymentConfigValue(body, true, "key", paymentConfigAliasMap["key"])
	if gatewayURL == "" || pid == "" || key == "" {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": "支付配置不完整"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "配置验证通过"})
}

func (h *CreditHandler) recordTransaction(userID interface{}, txType string, amount, balanceBefore float64, desc string, operatorID *int64) {
	_ = recordCreditTransaction(h.db, userID, txType, amount, balanceBefore, desc, operatorID)
}

func recordCreditTransaction(db *gorm.DB, userID interface{}, txType string, amount, balanceBefore float64, desc string, operatorID *int64) error {
	var balanceAfter float64
	if err := db.Raw("SELECT balance FROM user_credits WHERE user_id=?", userID).Scan(&balanceAfter).Error; err != nil {
		return err
	}
	return db.Exec(`INSERT INTO credit_transactions (user_id, type, amount, balance_before, balance_after, description, operator_id, created_at)
		VALUES (?,?,?,?,?,?,?,NOW())`, userID, txType, amount, balanceBefore, balanceAfter, desc, operatorID).Error
}

func (h *CreditHandler) creditUserDetailSQL() (string, string) {
	dailyFreeBalanceExpr := "0 AS daily_free_balance"
	dailyFreeLastResetExpr := "NULL AS daily_free_last_reset"
	if h.schema.ColumnExists("user_credits", "daily_free_balance") {
		dailyFreeBalanceExpr = "COALESCE(uc.daily_free_balance, 0) AS daily_free_balance"
	}
	if h.schema.ColumnExists("user_credits", "daily_free_last_reset") {
		dailyFreeLastResetExpr = "uc.daily_free_last_reset AS daily_free_last_reset"
	}

	authSelect := `'' AS last_login_ip,
		NULL AS last_login_at,
		'' AS register_ip,
		'' AS browser_id,
		'' AS fingerprint_hash`
	authJoin := ""
	if h.schema.TableExists("user_auth_activity_logs") {
		authSelect = `COALESCE(last_auth.ip_address, '') AS last_login_ip,
		last_auth.created_at AS last_login_at,
		COALESCE(register_auth.ip_address, '') AS register_ip,
		COALESCE(last_auth.browser_id, register_auth.browser_id, '') AS browser_id,
		COALESCE(last_auth.fingerprint_hash, register_auth.fingerprint_hash, '') AS fingerprint_hash`
		authJoin = `
		LEFT JOIN (
			SELECT l.*
			FROM user_auth_activity_logs l
			INNER JOIN (
				SELECT user_id, MAX(id) AS id
				FROM user_auth_activity_logs
				GROUP BY user_id
			) latest ON latest.id = l.id
		) last_auth ON last_auth.user_id = u.id
		LEFT JOIN (
			SELECT l.*
			FROM user_auth_activity_logs l
			INNER JOIN (
				SELECT user_id, MIN(id) AS id
				FROM user_auth_activity_logs
				WHERE event_type = 'REGISTER'
				GROUP BY user_id
			) first_register ON first_register.id = l.id
		) register_auth ON register_auth.user_id = u.id`
	}

	return `uc.id,
		uc.user_id,
		COALESCE(uc.balance, 0) AS balance,
		COALESCE(uc.total_recharged, 0) AS total_recharged,
		COALESCE(uc.total_consumed, 0) AS total_consumed,
		COALESCE(uc.total_gifted, 0) AS total_gifted,
		COALESCE(uc.frozen_amount, 0) AS frozen_amount,
		` + dailyFreeBalanceExpr + `,
		` + dailyFreeLastResetExpr + `,
		uc.created_at,
		uc.updated_at,
		u.username,
		u.email,
		u.nickname,
		u.role,
		u.status,
		u.created_at AS user_created_at,
		` + authSelect, authJoin
}

func (h *CreditHandler) getConfig(key string) string {
	if !h.schema.TableExists("system_ai_config") {
		return ""
	}
	var val string
	h.db.Raw("SELECT config_value FROM system_ai_config WHERE config_key=?", key).Scan(&val)
	return val
}

func (h *CreditHandler) upsertConfig(key, value string) {
	if !h.schema.TableExists("system_ai_config") {
		return
	}
	h.db.Exec(`INSERT INTO system_ai_config (config_key, config_value) VALUES (?,?)
		ON DUPLICATE KEY UPDATE config_value=?`, key, value, value)
}

func (h *CreditHandler) paymentConfigValue(body map[string]interface{}, skipMasked bool, keys ...string) string {
	for _, key := range keys {
		if raw, ok := body[key]; ok {
			value := stringifyPaymentConfigValue(raw)
			if value == "" {
				continue
			}
			if skipMasked && containsMask(value) {
				continue
			}
			return value
		}
	}

	for _, key := range keys {
		value := h.getConfig(key)
		if value != "" {
			return value
		}
	}

	return ""
}

func validCreditAmount(amount, max float64, allowNegative bool) bool {
	if math.IsNaN(amount) || math.IsInf(amount, 0) {
		return false
	}
	if amount == 0 || amount > max {
		return false
	}
	if !allowNegative && amount < 0 {
		return false
	}
	if allowNegative && amount < -max {
		return false
	}
	return true
}

func isPaymentConfigStorageKey(key string) bool {
	for _, storageKey := range paymentConfigAliasMap {
		if storageKey == key {
			return true
		}
	}
	return false
}

func stringifyPaymentConfigValue(value interface{}) string {
	switch val := value.(type) {
	case nil:
		return ""
	case bool:
		if val {
			return "true"
		}
		return "false"
	case string:
		return strings.TrimSpace(val)
	case []string:
		return strings.Join(val, ",")
	case []interface{}:
		parts := make([]string, 0, len(val))
		for _, item := range val {
			str := strings.TrimSpace(fmt.Sprint(item))
			if str != "" && str != "<nil>" {
				parts = append(parts, str)
			}
		}
		return strings.Join(parts, ",")
	case float32:
		return strconv.FormatFloat(float64(val), 'f', -1, 32)
	case float64:
		return strconv.FormatFloat(val, 'f', -1, 64)
	default:
		return strings.TrimSpace(fmt.Sprint(val))
	}
}

func splitConfigList(value string) []string {
	if value == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			result = append(result, part)
		}
	}
	return result
}

func parseConfigInt(value string, def int) int {
	if value == "" {
		return def
	}
	n, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil {
		return def
	}
	return n
}
