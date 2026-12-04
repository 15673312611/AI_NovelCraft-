package handlers

import (
	"crypto/md5"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/http"
	"net/url"
	"novel-backend-go/internal/http/middleware"
	"novel-backend-go/internal/model"
	"novel-backend-go/internal/service"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (h *CompatHandler) Announcement(c *gin.Context) {
	enabled := strings.EqualFold(h.systemConfig("announcement_enabled", "false"), "true")
	data := gin.H{"enabled": enabled}
	if enabled {
		data["title"] = h.systemConfig("announcement_title", "系统公告")
		data["content"] = h.systemConfig("announcement_content", "")
		data["updatedAt"] = h.systemConfig("announcement_updated_at", "")
	}
	resultSuccess(c, data)
}

func (h *CompatHandler) AuthStatistics(c *gin.Context) {
	userID := middleware.CurrentUserID(c)
	var row struct {
		TotalWords   int64
		NovelCount   int64
		ChapterCount int64
	}
	ownerWhere, ownerArgs := h.compatNovelOwnerWhere("", userID)
	_ = h.services.DB.Raw(`
		SELECT
			COALESCE(SUM(word_count), 0) AS total_words,
			COUNT(*) AS novel_count,
			COALESCE(SUM(chapter_count), 0) AS chapter_count
		FROM novels
		WHERE `+ownerWhere, ownerArgs...).Scan(&row).Error
	apiSuccess(c, http.StatusOK, "操作成功", gin.H{
		"totalWords":   row.TotalWords,
		"novelCount":   row.NovelCount,
		"chapterCount": row.ChapterCount,
	})
}

func (h *CompatHandler) EmailCaptchaToken(c *gin.Context) {
	result, err := h.services.External.GenerateCaptchaToken(clientIP(c))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success":   true,
		"message":   "操作成功",
		"data":      result,
		"token":     result["token"],
		"code":      "200",
		"timestamp": time.Now().UnixMilli(),
	})
}

func (h *CompatHandler) EmailCaptchaVerify(c *gin.Context) {
	var payload struct {
		Token      string           `json:"token"`
		MouseTrack []map[string]any `json:"mouseTrack"`
		ClickTime  int64            `json:"clickTime"`
	}
	_ = c.ShouldBindJSON(&payload)
	if payload.Token == "" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "缺少验证token"})
		return
	}
	if h.services.External.VerifyCaptcha(payload.Token, clientIP(c), payload.MouseTrack, payload.ClickTime) {
		c.JSON(http.StatusOK, gin.H{"success": true, "token": payload.Token})
		return
	}
	c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "验证失败，请重试"})
}

func (h *CompatHandler) SendEmailCode(c *gin.Context) {
	var payload struct {
		Email        string `json:"email"`
		Type         string `json:"type"`
		CaptchaToken string `json:"captchaToken"`
	}
	_ = c.ShouldBindJSON(&payload)
	if err := h.services.External.SendEmailCode(payload.Email, valueOr(payload.Type, "REGISTER"), payload.CaptchaToken, clientIP(c), c.GetHeader("User-Agent")); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "验证码已发送"})
}

func (h *CompatHandler) WechatConfig(c *gin.Context) {
	resultSuccess(c, h.services.External.WechatConfig())
}

func (h *CompatHandler) WechatAuthURL(c *gin.Context) {
	authType := c.DefaultQuery("type", "open")
	state := strings.ReplaceAll(fmt.Sprintf("%d", time.Now().UnixNano()), "-", "")
	authURL, err := h.services.External.WechatAuthURL(authType, state)
	if err != nil {
		resultError(c, err.Error())
		return
	}
	resultSuccess(c, gin.H{"authUrl": authURL, "state": state, "type": authType})
}

func (h *CompatHandler) WechatLogin(c *gin.Context) {
	var payload struct {
		Type       string `json:"type"`
		Code       string `json:"code"`
		State      string `json:"state"`
		InviteCode string `json:"inviteCode"`
	}
	_ = c.ShouldBindJSON(&payload)
	result, err := h.services.External.WechatLogin(valueOr(payload.Type, "open"), payload.Code, payload.State, payload.InviteCode)
	if err != nil {
		resultError(c, err.Error())
		return
	}
	resultSuccess(c, result)
}

func (h *CompatHandler) WechatCallback(c *gin.Context) {
	result, err := h.services.External.WechatLogin(c.DefaultQuery("type", "open"), c.Query("code"), c.Query("state"), c.Query("invite"))
	if err != nil {
		resultError(c, err.Error())
		return
	}
	resultSuccess(c, result)
}

func (h *CompatHandler) CreditBalance(c *gin.Context) {
	userID := middleware.CurrentUserID(c)
	if h.services.AI != nil {
		h.services.AI.EnsureCreditAccount(userID)
	}
	var row struct {
		Balance            float64
		TotalRecharged     float64
		TotalConsumed      float64
		TotalGifted        float64
		FrozenAmount       float64
		DailyFreeBalance   float64
		DailyFreeLastReset any
	}
	if h.services.Schema.TableExists("user_credits") {
		selects := []string{
			h.compatColumnExpr("user_credits", "balance", "0", "balance"),
			h.compatColumnExpr("user_credits", "total_recharged", "0", "total_recharged"),
			h.compatColumnExpr("user_credits", "total_consumed", "0", "total_consumed"),
			h.compatColumnExpr("user_credits", "total_gifted", "0", "total_gifted"),
			h.compatColumnExpr("user_credits", "frozen_amount", "0", "frozen_amount"),
			h.compatColumnExpr("user_credits", "daily_free_balance", "0", "daily_free_balance"),
			h.compatColumnExpr("user_credits", "daily_free_last_reset", "NULL", "daily_free_last_reset"),
		}
		_ = h.services.DB.Raw(`SELECT `+strings.Join(selects, ", ")+` FROM user_credits WHERE user_id = ?`, userID).Scan(&row).Error
	}
	available := row.Balance - row.FrozenAmount
	totalAvailable := available + row.DailyFreeBalance
	now := time.Now()
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	todayConsumption := h.creditConsumptionSince(userID, todayStart)
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	monthConsumption := h.creditConsumptionSince(userID, monthStart)
	warningThreshold := parseConfigFloat(h.systemConfig("min_balance_warning", "1000"), 1000)
	dailyFreeEnabled := strings.EqualFold(h.systemConfig("daily_free_credits_enabled", "true"), "true")
	dailyFreeAmount := parseConfigFloat(h.systemConfig("daily_free_credits_amount", "50000"), 50000)
	resultSuccess(c, gin.H{
		"balance":               row.Balance,
		"availableBalance":      available,
		"frozenAmount":          row.FrozenAmount,
		"totalRecharged":        row.TotalRecharged,
		"totalConsumed":         row.TotalConsumed,
		"totalGifted":           row.TotalGifted,
		"todayConsumption":      todayConsumption,
		"monthConsumption":      monthConsumption,
		"lowBalance":            row.Balance <= warningThreshold,
		"warningThreshold":      warningThreshold,
		"dailyFreeEnabled":      dailyFreeEnabled,
		"dailyFreeBalance":      row.DailyFreeBalance,
		"dailyFreeAmount":       dailyFreeAmount,
		"dailyFreeLastReset":    row.DailyFreeLastReset,
		"totalAvailableBalance": totalAvailable,
	})
}

func (h *CompatHandler) creditConsumptionSince(userID int64, since time.Time) float64 {
	if userID <= 0 || !h.services.Schema.TableExists("credit_transactions") {
		return 0
	}
	var total float64
	_ = h.services.DB.Raw(`
		SELECT COALESCE(SUM(ABS(amount)), 0)
		FROM credit_transactions
		WHERE user_id = ? AND type = 'CONSUME' AND created_at >= ?
	`, userID, since).Scan(&total).Error
	return total
}

func (h *CompatHandler) CreditTransactions(c *gin.Context) {
	userID := middleware.CurrentUserID(c)
	page := queryInt(c, "page", 0)
	size := queryInt(c, "size", 20)
	if size <= 0 {
		size = 20
	}
	rows := make([]map[string]any, 0)
	if h.services.Schema.TableExists("credit_transactions") {
		_ = h.services.DB.Raw(`
			SELECT id, user_id AS userId, type, amount,
			       balance_before AS balanceBefore, balance_after AS balanceAfter,
			       ai_task_id AS aiTaskId, model_id AS modelId,
			       input_tokens AS inputTokens, output_tokens AS outputTokens,
			       description, created_at AS createdAt
			FROM credit_transactions
			WHERE user_id = ?
			ORDER BY id DESC
			LIMIT ? OFFSET ?
		`, userID, size, page*size).Scan(&rows).Error
	}
	var total int64
	if h.services.Schema.TableExists("credit_transactions") {
		_ = h.services.DB.Raw(`SELECT COUNT(*) FROM credit_transactions WHERE user_id = ?`, userID).Scan(&total).Error
	}
	// Localize historical consumption records without rewriting stored data or
	// changing recharge, redeem-code and administrator notes.
	for _, row := range rows {
		if asString(row["type"]) == "CONSUME" && row["description"] != nil {
			row["description"] = service.CreditTransactionDescription(asString(row["description"]))
		}
	}
	pageResult := model.NewPageResult(rows, total, page, size)
	resultSuccess(c, gin.H{
		"content":       pageResult.Content,
		"totalElements": pageResult.TotalElements,
		"totalPages":    pageResult.TotalPages,
		"currentPage":   pageResult.Number,
		"size":          pageResult.Size,
	})
}

func (h *CompatHandler) CreditModels(c *gin.Context) {
	rows := make([]map[string]any, 0)
	if h.services.Schema.TableExists("ai_model") {
		where := "1 = 1"
		if h.services.Schema.ColumnExists("ai_model", "available") {
			where = "available = 1"
		}
		orderBy := "id ASC"
		if h.services.Schema.ColumnExists("ai_model", "sort_order") {
			orderBy = "sort_order ASC, id ASC"
		}
		query := fmt.Sprintf(`
			SELECT id,
			       %s,
			       %s,
			       %s,
			       %s,
			       %s,
			       %s,
			       %s,
			       %s,
			       %s
			FROM ai_model
			WHERE %s
			ORDER BY %s
		`,
			h.aiModelDisplayNameExpr(),
			h.columnExpr("ai_model", "max_tokens", "8192", "maxTokens"),
			h.columnExpr("ai_model", "input_price_per_1k", "0", "inputPricePer1k"),
			h.columnExpr("ai_model", "output_price_per_1k", "0", "outputPricePer1k"),
			h.columnExpr("ai_model", "cost_multiplier", "1", "costMultiplier"),
			h.columnExpr("ai_model", "temperature", "1", "temperature"),
			h.columnExpr("ai_model", "available", "1", "available"),
			h.columnExpr("ai_model", "is_default", "0", "isDefault"),
			h.columnExpr("ai_model", "description", "''", "description"),
			where,
			orderBy,
		)
		if err := h.services.DB.Raw(query).Scan(&rows).Error; err != nil {
			resultError(c, "获取模型列表失败: "+err.Error())
			return
		}
	}
	normalizeBoolFields(rows, "available", "isDefault")
	resultSuccess(c, rows)
}

func (h *CompatHandler) CreditPackages(c *gin.Context) {
	resultSuccess(c, h.listCreditPackages(true))
}

func (h *CompatHandler) RechargeConfig(c *gin.Context) {
	cfg := h.loadYiPayConfig()
	configured := cfg.GatewayURL != "" && cfg.PID != "" && cfg.Key != ""
	enabled := cfg.Enabled && configured
	result := gin.H{
		"enabled":            enabled,
		"provider":           "YIPAY",
		"supportedPayTypes":  cfg.SupportedTypes,
		"defaultPayType":     cfg.SupportedTypes[0],
		"orderExpireMinutes": cfg.OrderExpireMinutes,
	}
	if !enabled {
		if !cfg.Enabled {
			result["reason"] = "充值功能未启用"
		} else {
			result["reason"] = "支付参数配置不完整，请联系管理员"
		}
	}
	resultSuccess(c, result)
}

func (h *CompatHandler) CreateRechargeOrder(c *gin.Context) {
	var payload struct {
		PackageID    int64  `json:"packageId"`
		PayType      string `json:"payType"`
		RedirectPath string `json:"redirectPath"`
	}
	_ = c.ShouldBindJSON(&payload)
	if payload.PackageID <= 0 {
		resultError(c, "请选择充值套餐")
		return
	}
	result, err := h.createYiPayOrder(c, middleware.CurrentUserID(c), payload.PackageID, payload.PayType, payload.RedirectPath)
	if err != nil {
		resultError(c, err.Error())
		return
	}
	resultSuccess(c, result)
}

func (h *CompatHandler) GetRechargeOrder(c *gin.Context) {
	row := map[string]any{}
	if h.services.Schema.TableExists("credit_recharge_orders") {
		_ = h.services.DB.Raw(`
			SELECT order_no AS orderNo, package_id AS packageId, package_name AS packageName,
			       package_price AS packagePrice, package_credits AS packageCredits,
			       payment_type AS paymentType, status, payment_url AS payUrl,
			       paid_at AS paidAt, expired_at AS expiredAt, created_at AS createdAt
			FROM credit_recharge_orders
			WHERE order_no = ? AND user_id = ?
		`, c.Param("orderNo"), middleware.CurrentUserID(c)).Scan(&row).Error
	}
	if len(row) == 0 {
		resultSuccess(c, row)
		return
	}
	resultSuccess(c, row)
}

func (h *CompatHandler) AdminCreditPackages(c *gin.Context) {
	rows := h.listCreditPackages(false)
	resultSuccess(c, rows)
}

func (h *CompatHandler) AdminCreditPackageCreate(c *gin.Context) {
	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	credits, ok := compatCreditAmount(payload["credits"], maxCompatPackageCredits, false)
	if !ok {
		resultError(c, "套餐字数金额异常")
		return
	}
	record := map[string]any{
		"name":        payload["name"],
		"price":       payload["price"],
		"credits":     credits,
		"description": payload["description"],
		"is_active":   boolValue(payload["isActive"], true),
		"sort_order":  pickCompatInt(payload["sortOrder"], 0),
		"created_at":  time.Now(),
		"updated_at":  time.Now(),
	}
	id, err := createWithLastInsertID(h.services, "credit_packages", record)
	if err != nil {
		resultError(c, err.Error())
		return
	}
	row := h.getCreditPackage(id)
	resultSuccess(c, row)
}

func (h *CompatHandler) AdminCreditPackageUpdate(c *gin.Context) {
	id := paramInt64(c, "id")
	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	updates := map[string]any{"updated_at": time.Now()}
	mapColumn(updates, payload, "name", "name")
	mapColumn(updates, payload, "price", "price")
	if _, exists := payload["credits"]; exists {
		credits, ok := compatCreditAmount(payload["credits"], maxCompatPackageCredits, false)
		if !ok {
			resultError(c, "套餐字数金额异常")
			return
		}
		updates["credits"] = credits
	}
	mapColumn(updates, payload, "description", "description")
	if _, ok := payload["isActive"]; ok {
		updates["is_active"] = boolValue(payload["isActive"], true)
	}
	if _, ok := payload["sortOrder"]; ok {
		updates["sort_order"] = pickCompatInt(payload["sortOrder"], 0)
	}
	if err := h.services.DB.Table("credit_packages").Where("id = ?", id).Updates(updates).Error; err != nil {
		resultError(c, err.Error())
		return
	}
	resultSuccess(c, h.getCreditPackage(id))
}

func (h *CompatHandler) AdminCreditPackageDelete(c *gin.Context) {
	_ = h.services.DB.Table("credit_packages").Where("id = ?", paramInt64(c, "id")).Delete(nil).Error
	resultSuccess(c, nil)
}

func (h *CompatHandler) RegistrationBonusGet(c *gin.Context) {
	resultSuccess(c, h.systemConfig("new_user_gift_credits", "0"))
}

func (h *CompatHandler) RegistrationBonusUpdate(c *gin.Context) {
	var payload map[string]string
	_ = c.ShouldBindJSON(&payload)
	if amount := strings.TrimSpace(payload["amount"]); amount != "" {
		credits, ok := compatCreditAmount(amount, maxCompatRegistrationCredits, false)
		if !ok {
			resultError(c, "注册赠送字数金额异常")
			return
		}
		amount = strconv.FormatFloat(credits, 'f', -1, 64)
		h.upsertSystemConfig("new_user_gift_credits", amount, "新用户注册赠送灵感点")
	}
	resultSuccess(c, nil)
}

func (h *CompatHandler) YiPayNotify(c *gin.Context) {
	params := callbackParams(c)
	if h.handleYiPayNotify(params) {
		c.String(http.StatusOK, "success")
		return
	}
	c.String(http.StatusOK, "fail")
}

func (h *CompatHandler) YiPayReturn(c *gin.Context) {
	params := callbackParams(c)
	success := h.handleYiPayNotify(params)
	redirectBase := strings.TrimSpace(c.DefaultQuery("redirect", "/settings"))
	if redirectBase == "" || !strings.HasPrefix(redirectBase, "/") || strings.HasPrefix(redirectBase, "//") || strings.ContainsAny(redirectBase, "\r\n") {
		redirectBase = "/settings"
	}
	redirectURL := appendQueryParam(redirectBase, "payStatus", map[bool]string{true: "success", false: "fail"}[success])
	if orderNo := strings.TrimSpace(params["out_trade_no"]); orderNo != "" {
		redirectURL = appendQueryParam(redirectURL, "orderNo", orderNo)
	}
	c.Redirect(http.StatusFound, redirectURL)
}

func (h *CompatHandler) RedeemCode(c *gin.Context) {
	userID := middleware.CurrentUserID(c)
	var payload struct {
		Code string `json:"code"`
	}
	_ = c.ShouldBindJSON(&payload)
	code := strings.ToUpper(strings.TrimSpace(payload.Code))
	if code == "" {
		resultError(c, "兑换码不能为空")
		return
	}
	if !h.services.Schema.TableExists("credit_redeem_codes") || !h.services.Schema.TableExists("user_credits") {
		resultError(c, "兑换码功能尚未初始化")
		return
	}

	var redeem struct {
		ID             int64
		Code           string
		Name           string
		Credits        float64
		Status         string
		UsedCount      int
		MaxTotalUses   *int
		MaxUsesPerUser int
		ExpiresAt      *time.Time
	}
	if err := h.services.DB.Raw(`
		SELECT id, code, name, credits, status, used_count, max_total_uses, max_uses_per_user, expires_at
		FROM credit_redeem_codes
		WHERE code = ?
	`, code).Scan(&redeem).Error; err != nil || redeem.ID == 0 {
		resultError(c, "兑换码不存在")
		return
	}
	if redeem.Status != "ACTIVE" {
		switch redeem.Status {
		case "USED":
			resultError(c, "兑换码已兑完")
		case "DISABLED":
			resultError(c, "兑换码已停用")
		case "EXPIRED":
			resultError(c, "兑换码已过期")
		default:
			resultError(c, "兑换码状态异常")
		}
		return
	}
	if _, ok := compatCreditAmount(redeem.Credits, maxCompatPackageCredits, false); !ok {
		resultError(c, "兑换码字数金额异常")
		return
	}
	if redeem.ExpiresAt != nil && !redeem.ExpiresAt.After(time.Now()) {
		_ = h.services.DB.Table("credit_redeem_codes").Where("id = ?", redeem.ID).Update("status", "EXPIRED").Error
		resultError(c, "兑换码已过期")
		return
	}
	maxUsesPerUser := redeem.MaxUsesPerUser
	if maxUsesPerUser <= 0 {
		maxUsesPerUser = 1
	}
	if h.services.Schema.TableExists("credit_redeem_code_usages") {
		var userUses int64
		_ = h.services.DB.Table("credit_redeem_code_usages").Where("redeem_code_id = ? AND user_id = ?", redeem.ID, userID).Count(&userUses).Error
		if int(userUses) >= maxUsesPerUser {
			if maxUsesPerUser <= 1 {
				resultError(c, "你已经兑换过这个兑换码了")
			} else {
				resultError(c, "你已达到该兑换码的个人兑换上限")
			}
			return
		}
	}
	if redeem.MaxTotalUses != nil && *redeem.MaxTotalUses > 0 && redeem.UsedCount >= *redeem.MaxTotalUses {
		_ = h.services.DB.Table("credit_redeem_codes").Where("id = ?", redeem.ID).Update("status", "USED").Error
		resultError(c, "兑换码已兑完")
		return
	}

	var finalBalance float64
	var totalAvailable float64
	err := h.services.DB.Transaction(func(tx *gorm.DB) error {
		var lockedRedeem struct {
			ID             int64
			Code           string
			Name           string
			Credits        float64
			Status         string
			UsedCount      int
			MaxTotalUses   *int
			MaxUsesPerUser int
			ExpiresAt      *time.Time
		}
		if err := tx.Raw(`
			SELECT id, code, name, credits, status, used_count, max_total_uses, max_uses_per_user, expires_at
			FROM credit_redeem_codes
			WHERE id = ?
			FOR UPDATE
		`, redeem.ID).Scan(&lockedRedeem).Error; err != nil {
			return err
		}
		if lockedRedeem.ID == 0 {
			return fmt.Errorf("兑换码不存在")
		}
		if lockedRedeem.Status != "ACTIVE" {
			return fmt.Errorf("兑换码状态异常")
		}
		if _, ok := compatCreditAmount(lockedRedeem.Credits, maxCompatPackageCredits, false); !ok {
			return fmt.Errorf("兑换码字数金额异常")
		}
		if lockedRedeem.ExpiresAt != nil && !lockedRedeem.ExpiresAt.After(time.Now()) {
			_ = tx.Table("credit_redeem_codes").Where("id = ?", lockedRedeem.ID).Update("status", "EXPIRED").Error
			return fmt.Errorf("兑换码已过期")
		}
		if lockedRedeem.MaxUsesPerUser <= 0 {
			lockedRedeem.MaxUsesPerUser = 1
		}
		if h.services.Schema.TableExists("credit_redeem_code_usages") {
			var userUses int64
			_ = tx.Table("credit_redeem_code_usages").Where("redeem_code_id = ? AND user_id = ?", lockedRedeem.ID, userID).Count(&userUses).Error
			if int(userUses) >= lockedRedeem.MaxUsesPerUser {
				if lockedRedeem.MaxUsesPerUser <= 1 {
					return fmt.Errorf("你已经兑换过这个兑换码了")
				}
				return fmt.Errorf("你已达到该兑换码的个人兑换上限")
			}
		}
		if lockedRedeem.MaxTotalUses != nil && *lockedRedeem.MaxTotalUses > 0 && lockedRedeem.UsedCount >= *lockedRedeem.MaxTotalUses {
			_ = tx.Table("credit_redeem_codes").Where("id = ?", lockedRedeem.ID).Update("status", "USED").Error
			return fmt.Errorf("兑换码已兑完")
		}
		redeem = lockedRedeem

		// The final UPSERT below creates a missing credit account atomically. Do
		// not issue a separate DoNothing insert here: this GORM/MySQL combination
		// can render it as an empty ON DUPLICATE KEY UPDATE clause.
		var credit struct {
			Balance          float64
			DailyFreeBalance float64
		}
		dailyExpr := "0"
		if h.services.Schema.ColumnExists("user_credits", "daily_free_balance") {
			dailyExpr = "COALESCE(daily_free_balance, 0)"
		}
		if err := tx.Raw(`SELECT COALESCE(balance, 0) AS balance, `+dailyExpr+` AS daily_free_balance FROM user_credits WHERE user_id = ? FOR UPDATE`, userID).Scan(&credit).Error; err != nil {
			return err
		}
		newBalance := credit.Balance + redeem.Credits
		finalBalance = newBalance
		totalAvailable = newBalance + credit.DailyFreeBalance
		record := map[string]any{"user_id": userID, "balance": newBalance, "total_gifted": redeem.Credits, "created_at": time.Now(), "updated_at": time.Now()}
		h.filterExistingColumns("user_credits", record)
		// Increment instead of writing an absolute balance so a stale read
		// cannot clobber concurrent credits (mirrors the YiPay callback).
		updates := map[string]any{"balance": gorm.Expr("COALESCE(balance, 0) + ?", redeem.Credits), "updated_at": time.Now()}
		if h.services.Schema.ColumnExists("user_credits", "total_gifted") {
			updates["total_gifted"] = gorm.Expr("COALESCE(total_gifted, 0) + ?", redeem.Credits)
		}
		if err := tx.Table("user_credits").Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "user_id"}}, DoUpdates: clause.Assignments(updates)}).Create(record).Error; err != nil {
			return err
		}
		if err := tx.Exec(`UPDATE credit_redeem_codes SET used_count = used_count + 1, used_by = ?, used_at = NOW(), updated_at = NOW() WHERE id = ?`, userID, redeem.ID).Error; err != nil {
			return err
		}
		if h.services.Schema.TableExists("credit_redeem_code_usages") {
			if err := tx.Exec(`
				INSERT INTO credit_redeem_code_usages (redeem_code_id, user_id, code, credits, created_at)
				VALUES (?, ?, ?, ?, NOW())
			`, redeem.ID, userID, redeem.Code, redeem.Credits).Error; err != nil {
				return err
			}
		}
		if h.services.Schema.TableExists("credit_transactions") {
			_ = tx.Exec(`
				INSERT INTO credit_transactions (user_id, type, amount, balance_before, balance_after, description, created_at)
				VALUES (?, 'REDEEM_CODE', ?, ?, ?, ?, NOW())
			`, userID, redeem.Credits, credit.Balance, newBalance, "兑换码充值").Error
		}
		return nil
	})
	if err != nil {
		resultError(c, err.Error())
		return
	}
	resultSuccess(c, gin.H{
		"code":                  redeem.Code,
		"name":                  redeem.Name,
		"credits":               redeem.Credits,
		"balance":               finalBalance,
		"totalAvailableBalance": totalAvailable,
		"usedAt":                time.Now(),
		"usedCount":             redeem.UsedCount + 1,
		"maxTotalUses":          redeem.MaxTotalUses,
		"maxUsesPerUser":        maxUsesPerUser,
		"remainingTotalUses":    remainingRedeemUses(redeem.MaxTotalUses, redeem.UsedCount+1),
	})
}

func (h *CompatHandler) listCreditPackages(activeOnly bool) []map[string]any {
	rows := make([]map[string]any, 0)
	if !h.services.Schema.TableExists("credit_packages") {
		return rows
	}
	where := "1 = 1"
	if activeOnly {
		where = "is_active = 1"
	}
	_ = h.services.DB.Raw(`
		SELECT id, name, price, credits, description, is_active AS isActive, sort_order AS sortOrder,
		       created_at AS createdAt, updated_at AS updatedAt
		FROM credit_packages
		WHERE ` + where + `
		ORDER BY sort_order ASC, price ASC, id ASC
	`).Scan(&rows).Error
	return rows
}

func (h *CompatHandler) getCreditPackage(id int64) map[string]any {
	row := map[string]any{}
	_ = h.services.DB.Raw(`
		SELECT id, name, price, credits, description, is_active AS isActive, sort_order AS sortOrder,
		       created_at AS createdAt, updated_at AS updatedAt
		FROM credit_packages
		WHERE id = ?
	`, id).Scan(&row).Error
	return row
}

// randomOrderSuffix returns 6 hex chars of crypto-random entropy so two orders
// created in the same second cannot collide on order_no (varchar(64), unique).
func randomOrderSuffix() string {
	buf := make([]byte, 3)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%06d", time.Now().UnixNano()%1000000)
	}
	return hex.EncodeToString(buf)
}

func (h *CompatHandler) createYiPayOrder(c *gin.Context, userID, packageID int64, payType, redirectPath string) (map[string]any, error) {
	if packageID <= 0 {
		return nil, fmt.Errorf("请选择充值套餐")
	}
	pkg := h.getCreditPackage(packageID)
	if len(pkg) == 0 || !boolValue(pkg["isActive"], true) {
		return nil, fmt.Errorf("充值套餐不可用")
	}
	price := asString(pkg["price"])
	credits := pickCompatInt64(pkg["credits"], 0)
	if strings.TrimSpace(price) == "" || price == "0" || credits <= 0 {
		return nil, fmt.Errorf("充值套餐配置异常，请联系管理员")
	}
	cfg := h.loadYiPayConfig()
	if !cfg.Enabled {
		return nil, fmt.Errorf("充值功能暂未开放")
	}
	if err := validateYiPayConfig(cfg); err != nil {
		return nil, err
	}
	normalizedPayType := normalizePayType(payType, cfg.SupportedTypes)
	if normalizedPayType == "" {
		return nil, fmt.Errorf("支付方式不支持")
	}
	orderNo := fmt.Sprintf("RC%s%s", time.Now().Format("20060102150405"), randomOrderSuffix())
	baseURL := requestBaseURL(c)
	notifyURL := cfg.NotifyURL
	if notifyURL == "" {
		notifyURL = baseURL + "/auth/pay/yipay/notify"
	}
	returnURL := cfg.ReturnURL
	if returnURL == "" {
		returnURL = baseURL + "/auth/pay/yipay/return?redirect=" + url.QueryEscape(frontendReturnURL(c, baseURL, redirectPath))
	}
	params := map[string]string{
		"pid":          cfg.PID,
		"out_trade_no": orderNo,
		"notify_url":   notifyURL,
		"return_url":   returnURL,
		"name":         "字数包-" + asString(pkg["name"]),
		"money":        price,
		"param":        strconv.FormatInt(userID, 10),
		"sign_type":    "MD5",
	}
	if normalizedPayType != "cashier" {
		params["type"] = normalizedPayType
	}
	params["sign"] = yiPaySign(params, cfg.Key)
	payURL := cfg.GatewayURL + "?" + encodeParams(params)
	expiredAt := time.Now().Add(time.Duration(cfg.OrderExpireMinutes) * time.Minute)
	if err := h.services.DB.Table("credit_recharge_orders").Create(map[string]any{
		"order_no":         orderNo,
		"user_id":          userID,
		"package_id":       packageID,
		"package_name":     pkg["name"],
		"package_price":    price,
		"package_credits":  credits,
		"payment_provider": "YIPAY",
		"payment_type":     normalizedPayType,
		"status":           "PENDING",
		"payment_url":      payURL,
		"client_ip":        c.ClientIP(),
		"expired_at":       expiredAt,
		"created_at":       time.Now(),
		"updated_at":       time.Now(),
	}).Error; err != nil {
		return nil, err
	}
	return map[string]any{
		"orderNo":        orderNo,
		"packageId":      packageID,
		"packageName":    pkg["name"],
		"packagePrice":   price,
		"packageCredits": credits,
		"paymentType":    normalizedPayType,
		"status":         "PENDING",
		"payUrl":         payURL,
		"paidAt":         nil,
		"expiredAt":      expiredAt,
		"createdAt":      time.Now(),
		"payAction":      cfg.GatewayURL,
		"payMethod":      "POST",
		"payParams":      params,
	}, nil
}

func (h *CompatHandler) handleYiPayNotify(params map[string]string) bool {
	orderNo := strings.TrimSpace(params["out_trade_no"])
	sign := strings.TrimSpace(params["sign"])
	tradeStatus := strings.TrimSpace(params["trade_status"])
	if orderNo == "" || sign == "" || tradeStatus == "" {
		return false
	}
	if !strings.EqualFold(tradeStatus, "TRADE_SUCCESS") && !strings.EqualFold(tradeStatus, "TRADE_FINISHED") {
		return false
	}
	cfg := h.loadYiPayConfig()
	if validateYiPayConfig(cfg) != nil || !strings.EqualFold(yiPaySign(params, cfg.Key), sign) {
		return false
	}
	row := map[string]any{}
	_ = h.services.DB.Raw(`SELECT * FROM credit_recharge_orders WHERE order_no = ? LIMIT 1`, orderNo).Scan(&row).Error
	if len(row) == 0 {
		return false
	}
	if asString(row["status"]) == "PAID" {
		return true
	}
	if asString(row["status"]) != "PENDING" && asString(row["status"]) != "CLOSED" {
		return false
	}
	if strings.TrimSpace(params["pid"]) != cfg.PID {
		return false
	}
	if signType := strings.TrimSpace(params["sign_type"]); signType != "" && !strings.EqualFold(signType, "MD5") {
		return false
	}
	tradeNo := strings.TrimSpace(params["trade_no"])
	if tradeNo == "" {
		return false
	}
	orderType := strings.ToLower(asString(row["payment_type"]))
	callbackType := strings.ToLower(strings.TrimSpace(params["type"]))
	if callbackType == "" && orderType != "cashier" {
		return false
	}
	if callbackType != "" && orderType != "" && orderType != "cashier" && orderType != callbackType {
		return false
	}
	if paramUser := strings.TrimSpace(params["param"]); paramUser != "" && paramUser != fmt.Sprint(row["user_id"]) {
		return false
	}
	if normalizeMoney(params["money"]) != normalizeMoney(asString(row["package_price"])) {
		return false
	}
	notifyRaw, _ := json.Marshal(params)
	err := h.services.DB.Transaction(func(tx *gorm.DB) error {
		result := tx.Exec(`
			UPDATE credit_recharge_orders
			SET status = 'PAID', third_party_order_no = ?, notify_raw = ?, paid_at = NOW(), updated_at = NOW()
			WHERE order_no = ? AND status IN ('PENDING','CLOSED')
		`, tradeNo, string(notifyRaw), orderNo)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return nil
		}
		userID := pickCompatInt64(row["user_id"], 0)
		credits := float64(pickCompatInt64(row["package_credits"], 0))
		if credits <= 0 {
			return fmt.Errorf("充值到账失败，套餐字数异常")
		}
		var before float64
		if err := tx.Raw(`SELECT COALESCE(balance, 0) FROM user_credits WHERE user_id = ? FOR UPDATE`, userID).Scan(&before).Error; err != nil { return err }
		after := before + credits
		if err := tx.Exec(`
			INSERT INTO user_credits (user_id, balance, total_recharged, created_at, updated_at)
			VALUES (?, ?, ?, NOW(), NOW())
			ON DUPLICATE KEY UPDATE balance = balance + VALUES(balance), total_recharged = total_recharged + VALUES(total_recharged), updated_at = NOW()
		`, userID, credits, credits).Error; err != nil {
			return err
		}
		if h.services.Schema.TableExists("credit_transactions") {
			description := fmt.Sprintf("在线充值字数包[%s] 订单:%s", asString(row["package_name"]), orderNo)
			if err := tx.Exec(`
				INSERT INTO credit_transactions (user_id, type, amount, balance_before, balance_after, description, credit_source, created_at)
				VALUES (?, 'RECHARGE', ?, ?, ?, ?, 'PACKAGE', NOW())
			`, userID, credits, before, after, description).Error; err != nil { return err }
		}
		// 充值、邀请奖励与流水一起提交；失败返回失败回调，支付平台可安全重试。
		if h.services.Invite != nil {
			if err := h.services.Invite.ApplyRechargeRebate(tx, row); err != nil {
				log.Printf("invite recharge rebate failed, order %s: %v", orderNo, err)
				return err
			}
		}
		return nil
	})
	return err == nil
}

func (h *CompatHandler) loadYiPayConfig() yiPayConfig {
	supported := parseSupportedPayTypes(h.systemConfig("payment_yipay_supported_types", "alipay,wxpay"))
	if len(supported) == 0 {
		supported = []string{"alipay", "wxpay"}
	}
	expire := pickCompatInt(h.systemConfig("payment_order_expire_minutes", "30"), 30)
	if expire < 5 {
		expire = 5
	}
	if expire > 180 {
		expire = 180
	}
	return yiPayConfig{
		Enabled:            strings.EqualFold(h.systemConfig("payment_yipay_enabled", "false"), "true"),
		GatewayURL:         normalizeGatewayURL(h.systemConfig("payment_yipay_gateway_url", "")),
		PID:                strings.TrimSpace(h.systemConfig("payment_yipay_pid", "")),
		Key:                strings.TrimSpace(h.systemConfig("payment_yipay_key", "")),
		NotifyURL:          strings.TrimSpace(h.systemConfig("payment_yipay_notify_url", "")),
		ReturnURL:          strings.TrimSpace(h.systemConfig("payment_yipay_return_url", "")),
		OrderExpireMinutes: expire,
		SupportedTypes:     supported,
	}
}

func (h *CompatHandler) systemConfig(key, fallback string) string {
	if !h.services.Schema.TableExists("system_ai_config") {
		return fallback
	}
	var value string
	_ = h.services.DB.Raw(`SELECT COALESCE(config_value, '') FROM system_ai_config WHERE config_key = ? LIMIT 1`, key).Scan(&value).Error
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

func (h *CompatHandler) upsertSystemConfig(key, value, description string) {
	if !h.services.Schema.TableExists("system_ai_config") {
		return
	}
	_ = h.services.DB.Exec(`
		INSERT INTO system_ai_config (config_key, config_value, description, is_encrypted, created_at, updated_at)
		VALUES (?, ?, ?, 0, NOW(), NOW())
		ON DUPLICATE KEY UPDATE config_value = VALUES(config_value), description = VALUES(description), updated_at = NOW()
	`, key, value, description).Error
}

func validateYiPayConfig(cfg yiPayConfig) error {
	if cfg.GatewayURL == "" || cfg.PID == "" || cfg.Key == "" {
		return fmt.Errorf("支付参数未配置完整，请联系管理员")
	}
	if !strings.HasPrefix(cfg.GatewayURL, "http://") && !strings.HasPrefix(cfg.GatewayURL, "https://") {
		return fmt.Errorf("支付网关地址格式错误")
	}
	if !strings.HasSuffix(strings.ToLower(cfg.GatewayURL), "/submit.php") {
		return fmt.Errorf("支付网关地址必须指向 submit.php")
	}
	if len(cfg.SupportedTypes) == 0 {
		return fmt.Errorf("支付方式未配置，请联系管理员")
	}
	return nil
}

func yiPaySign(params map[string]string, key string) string {
	keys := make([]string, 0, len(params))
	for k, v := range params {
		if strings.TrimSpace(k) == "" || strings.TrimSpace(v) == "" || strings.EqualFold(k, "sign") || strings.EqualFold(k, "sign_type") {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+params[k])
	}
	sum := md5.Sum([]byte(strings.Join(parts, "&") + key))
	return hex.EncodeToString(sum[:])
}

func callbackParams(c *gin.Context) map[string]string {
	allowed := map[string]bool{"pid": true, "trade_no": true, "out_trade_no": true, "type": true, "name": true, "money": true, "trade_status": true, "param": true, "sign": true, "sign_type": true}
	result := map[string]string{}
	_ = c.Request.ParseForm()
	for key, values := range c.Request.Form {
		if allowed[key] && len(values) > 0 {
			result[key] = values[0]
		}
	}
	return result
}

func encodeParams(params map[string]string) string {
	values := url.Values{}
	for key, value := range params {
		if strings.TrimSpace(value) != "" {
			values.Set(key, value)
		}
	}
	return values.Encode()
}

func requestBaseURL(c *gin.Context) string {
	proto := firstHeader(c.GetHeader("X-Forwarded-Proto"))
	if proto == "" {
		proto = "http"
		if c.Request.TLS != nil {
			proto = "https"
		}
	}
	host := firstHeader(c.GetHeader("X-Forwarded-Host"))
	if host == "" {
		host = firstHeader(c.GetHeader("Host"))
	}
	return proto + "://" + host + "/api"
}

func frontendReturnURL(c *gin.Context, baseURL, redirectPath string) string {
	path := strings.TrimSpace(redirectPath)
	if path == "" || !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") || strings.ContainsAny(path, "\r\n") {
		path = "/settings"
	}
	origin := strings.TrimSpace(c.GetHeader("Origin"))
	if strings.HasPrefix(origin, "http://") || strings.HasPrefix(origin, "https://") {
		return origin + path
	}
	return strings.TrimSuffix(baseURL, "/api") + path
}

func appendQueryParam(rawURL, key, value string) string {
	separator := "?"
	if strings.Contains(rawURL, "?") {
		separator = "&"
	}
	return rawURL + separator + url.QueryEscape(key) + "=" + url.QueryEscape(value)
}

func normalizePayType(payType string, allowed []string) string {
	value := strings.ToLower(strings.TrimSpace(payType))
	if value == "" && len(allowed) > 0 {
		return allowed[0]
	}
	for _, item := range allowed {
		if value == item {
			return value
		}
	}
	return ""
}

func parseSupportedPayTypes(value string) []string {
	allowed := map[string]bool{"alipay": true, "wxpay": true, "qqpay": true, "cashier": true}
	result := make([]string, 0)
	for _, part := range strings.Split(value, ",") {
		item := strings.ToLower(strings.TrimSpace(part))
		if allowed[item] && !containsString(result, item) {
			result = append(result, item)
		}
	}
	return result
}

func parseConfigFloat(value string, fallback float64) float64 {
	parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	if err != nil {
		return fallback
	}
	return parsed
}

func compatCreditAmount(value any, max float64, allowNegative bool) (float64, bool) {
	var amount float64
	switch v := value.(type) {
	case float64:
		amount = v
	case float32:
		amount = float64(v)
	case int:
		amount = float64(v)
	case int64:
		amount = float64(v)
	case json.Number:
		parsed, err := v.Float64()
		if err != nil {
			return 0, false
		}
		amount = parsed
	case string:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err != nil {
			return 0, false
		}
		amount = parsed
	default:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(fmt.Sprint(v)), 64)
		if err != nil {
			return 0, false
		}
		amount = parsed
	}

	if amount == 0 || amount > max || math.IsNaN(amount) || math.IsInf(amount, 0) {
		return 0, false
	}
	if !allowNegative && amount < 0 {
		return 0, false
	}
	if allowNegative && amount < -max {
		return 0, false
	}
	return amount, true
}

func normalizeGatewayURL(raw string) string {
	value := strings.TrimSpace(raw)
	if value == "" {
		return ""
	}
	lower := strings.ToLower(value)
	switch {
	case strings.HasSuffix(lower, "/submit.php"):
		return value[:len(value)-len("/submit.php")] + "/submit.php"
	case strings.HasSuffix(lower, "/mapi.php"):
		return value[:len(value)-len("/mapi.php")] + "/submit.php"
	case strings.HasSuffix(lower, "/doc.html"):
		return value[:len(value)-len("/doc.html")] + "/submit.php"
	case strings.HasSuffix(value, "/"):
		return value + "submit.php"
	case !strings.HasSuffix(lower, ".php"):
		return value + "/submit.php"
	default:
		return value
	}
}

func firstHeader(value string) string {
	if strings.TrimSpace(value) == "" {
		return ""
	}
	return strings.TrimSpace(strings.Split(value, ",")[0])
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func normalizeMoney(value string) string {
	parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	if err != nil {
		return strings.TrimSpace(value)
	}
	return fmt.Sprintf("%.2f", parsed)
}

func pickCompatInt(value any, fallback int) int {
	switch v := value.(type) {
	case int:
		return v
	case int32:
		// MySQL INT columns are returned as int32 by the binary protocol.
		return int(v)
	case int64:
		return int(v)
	case float64:
		return int(v)
	case string:
		parsed, err := strconv.Atoi(strings.TrimSpace(v))
		if err == nil {
			return parsed
		}
	}
	return fallback
}

func pickCompatInt64(value any, fallback int64) int64 {
	switch v := value.(type) {
	case int:
		return int64(v)
	case int32:
		return int64(v)
	case int64:
		return v
	case float64:
		return int64(v)
	case []uint8:
		parsed, err := strconv.ParseInt(string(v), 10, 64)
		if err == nil {
			return parsed
		}
	case string:
		parsed, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		if err == nil {
			return parsed
		}
	}
	return fallback
}
