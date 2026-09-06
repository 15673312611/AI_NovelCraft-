package handlers

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"novel-backend-go/internal/http/middleware"
	"novel-backend-go/internal/http/response"
	"novel-backend-go/internal/model"
	"novel-backend-go/internal/service"
)

type CompatHandler struct {
	services *service.Services
}

const (
	maxCompatPackageCredits      = 100000000.0
	maxCompatRegistrationCredits = 1000000.0
	maxAgenticBatchCount         = 50
	maxWorkflowItemCount         = 100
)

var (
	regexpTrailingComma          = regexp.MustCompile(`,\s*([}\]])`)
	regexpTemplateVariable       = regexp.MustCompile(`\{\{\s*([a-zA-Z0-9_]+)\s*}}`)
	regexpSimpleFormatSpecifier  = regexp.MustCompile(`%(\d+\$)?[sd]`)
	regexpEscapedFormatSpecifier = regexp.MustCompile(`%%`)
	regexpAIReasoningBlock       = regexp.MustCompile(`(?is)<(?:think|analysis|reasoning)>.*?</(?:think|analysis|reasoning)>`)
	regexpAIReasoningOpen        = regexp.MustCompile(`(?is)<(?:think|analysis|reasoning)>.*`)
)

type yiPayConfig struct {
	Enabled            bool
	GatewayURL         string
	PID                string
	Key                string
	NotifyURL          string
	ReturnURL          string
	OrderExpireMinutes int
	SupportedTypes     []string
}

func NewCompatHandler(services *service.Services) *CompatHandler {
	return &CompatHandler{services: services}
}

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
		Type  string `json:"type"`
		Code  string `json:"code"`
		State string `json:"state"`
	}
	_ = c.ShouldBindJSON(&payload)
	result, err := h.services.External.WechatLogin(valueOr(payload.Type, "open"), payload.Code, payload.State)
	if err != nil {
		resultError(c, err.Error())
		return
	}
	resultSuccess(c, result)
}

func (h *CompatHandler) WechatCallback(c *gin.Context) {
	result, err := h.services.External.WechatLogin(c.DefaultQuery("type", "open"), c.Query("code"), c.Query("state"))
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
	if err := h.services.DB.Table("credit_packages").Create(record).Error; err != nil {
		resultError(c, err.Error())
		return
	}
	var id int64
	_ = h.services.DB.Raw("SELECT LAST_INSERT_ID()").Scan(&id).Error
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
		_ = tx.Raw(`SELECT COALESCE(balance, 0) AS balance, `+dailyExpr+` AS daily_free_balance FROM user_credits WHERE user_id = ? FOR UPDATE`, userID).Scan(&credit).Error
		newBalance := credit.Balance + redeem.Credits
		finalBalance = newBalance
		totalAvailable = newBalance + credit.DailyFreeBalance
		record := map[string]any{"user_id": userID, "balance": newBalance, "total_gifted": redeem.Credits, "created_at": time.Now(), "updated_at": time.Now()}
		h.filterExistingColumns("user_credits", record)
		updates := map[string]any{"balance": newBalance, "updated_at": time.Now()}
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

func (h *CompatHandler) PromptPublic(c *gin.Context) {
	h.promptList(c, "public")
}

func (h *CompatHandler) PromptCustom(c *gin.Context) {
	h.promptList(c, "custom")
}

func (h *CompatHandler) PromptFavorites(c *gin.Context) {
	h.promptList(c, "favorites")
}

func (h *CompatHandler) promptList(c *gin.Context, kind string) {
	rows := make([]map[string]any, 0)
	if !h.services.Schema.TableExists("prompt_templates") {
		resultSuccess(c, rows)
		return
	}
	if kind == "favorites" && !h.promptFavoriteTableUsable() {
		resultSuccess(c, rows)
		return
	}

	category := strings.TrimSpace(c.Query("category"))
	where := []string{"1 = 1"}
	args := make([]any, 0, 4)
	if h.services.Schema.ColumnExists("prompt_templates", "category") && category != "" {
		if category == "chapter" || category == "writing" {
			where = append(where, "category IN (?, ?)")
			args = append(args, "chapter", "writing")
		} else {
			where = append(where, "category = ?")
			args = append(args, category)
		}
	}
	if h.services.Schema.ColumnExists("prompt_templates", "is_active") {
		where = append(where, "is_active = 1")
	}
	if kind == "custom" && h.services.Schema.ColumnExists("prompt_templates", "type") {
		where = append(where, "type = 'custom'")
	}
	if kind == "custom" && h.services.Schema.ColumnExists("prompt_templates", "user_id") {
		where = append(where, "user_id = ?")
		args = append(args, middleware.CurrentUserID(c))
	}
	if kind == "public" && h.services.Schema.ColumnExists("prompt_templates", "type") {
		where = append(where, "type = 'official'")
	}
	if kind == "favorites" && h.promptFavoriteTableUsable() {
		where = append(where, `id IN (SELECT template_id FROM prompt_template_favorites WHERE user_id = ?)`)
		args = append(args, middleware.CurrentUserID(c))
	}

	favoriteExpr := "0 AS isFavorited"
	if h.promptFavoriteTableUsable() {
		favoriteExpr = `EXISTS (
			SELECT 1 FROM prompt_template_favorites ptf
			WHERE ptf.template_id = prompt_templates.id AND ptf.user_id = ?
		) AS isFavorited`
		args = append([]any{middleware.CurrentUserID(c)}, args...)
	}

	orderParts := make([]string, 0, 4)
	if h.services.Schema.ColumnExists("prompt_templates", "is_default") {
		orderParts = append(orderParts, "is_default DESC")
	}
	if h.services.Schema.ColumnExists("prompt_templates", "sort_order") {
		orderParts = append(orderParts, "sort_order ASC")
	}
	if h.services.Schema.ColumnExists("prompt_templates", "usage_count") {
		orderParts = append(orderParts, "usage_count DESC")
	}
	orderParts = append(orderParts, h.promptTimeColumn("created")+" DESC")
	orderBy := strings.Join(orderParts, ", ")

	query := `
		SELECT id, COALESCE(name, '') AS name,
		       ` + h.columnExpr("prompt_templates", "type", "''", "type") + `,
		       ` + h.columnExpr("prompt_templates", "category", "''", "category") + `,
		       ` + h.columnExpr("prompt_templates", "description", "''", "description") + `,
		       ` + h.columnExpr("prompt_templates", "prompt_key", "''", "promptKey") + `,
		       ` + h.columnExpr("prompt_templates", "is_active", "1", "isActive") + `,
		       ` + h.columnExpr("prompt_templates", "is_default", "0", "isDefault") + `,
		       ` + h.columnExpr("prompt_templates", "sort_order", "0", "sortOrder") + `,
		       ` + h.columnExpr("prompt_templates", "usage_count", "0", "usageCount") + `,
		       ` + favoriteExpr + `,
		       ` + h.promptTimeColumn("created") + ` AS createdTime, ` + h.promptTimeColumn("updated") + ` AS updatedTime
		FROM prompt_templates
		WHERE ` + strings.Join(where, " AND ") + `
		ORDER BY ` + orderBy + `
	`
	if err := h.services.DB.Raw(query, args...).Scan(&rows).Error; err != nil {
		resultError(c, "获取模板列表失败: "+err.Error())
		return
	}
	normalizeBoolFields(rows, "isActive", "isDefault", "isFavorited")
	resultSuccess(c, rows)
}

func (h *CompatHandler) PromptGet(c *gin.Context) {
	id := paramInt64(c, "id")
	if id <= 0 {
		resultError(c, "模板不存在")
		return
	}
	row := map[string]any{}
	favoriteExpr := "0 AS isFavorited"
	args := []any{id}
	if h.services.Schema.TableExists("prompt_template_favorites") {
		favoriteExpr = `EXISTS (
			SELECT 1 FROM prompt_template_favorites ptf
			WHERE ptf.template_id = prompt_templates.id AND ptf.user_id = ?
		) AS isFavorited`
		args = []any{middleware.CurrentUserID(c), id}
	}
	if err := h.services.DB.Raw(`
		SELECT id, name, `+h.columnExpr("prompt_templates", "type", "''", "type")+`,
		       `+h.columnExpr("prompt_templates", "user_id", "NULL", "ownerId")+`,
		       `+h.columnExpr("prompt_templates", "category", "''", "category")+`,
		       COALESCE(description, '') AS description, COALESCE(is_active, 1) AS isActive,
		       COALESCE(is_default, 0) AS isDefault, COALESCE(usage_count, 0) AS usageCount,
		       `+favoriteExpr+`,
		       `+h.promptTimeColumn("created")+` AS createdTime, `+h.promptTimeColumn("updated")+` AS updatedTime
		FROM prompt_templates
		WHERE id = ?
	`, args...).Scan(&row).Error; err != nil || len(row) == 0 {
		resultError(c, "模板不存在")
		return
	}
	// System prompts never leave the backend. Only a template owner can read
	// the body of their own custom template in order to edit it.
	if asString(row["type"]) == "custom" && pickCompatInt64(row["ownerId"], 0) == middleware.CurrentUserID(c) {
		var content string
		_ = h.services.DB.Raw(`SELECT `+h.promptContentExpr()+` FROM prompt_templates WHERE id = ? LIMIT 1`, id).Scan(&content).Error
		row["content"] = content
	}
	delete(row, "ownerId")
	normalizeBoolFields([]map[string]any{row}, "isActive", "isDefault", "isFavorited")
	resultSuccess(c, row)
}

func (h *CompatHandler) PromptCreate(c *gin.Context) {
	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	if strings.TrimSpace(asString(payload["name"])) == "" {
		resultError(c, "模板名称不能为空")
		return
	}
	if strings.TrimSpace(asString(payload["content"])) == "" {
		resultError(c, "模板内容不能为空")
		return
	}
	record := map[string]any{
		"name":        payload["name"],
		"content":     payload["content"],
		"type":        "custom",
		"category":    "chapter",
		"description": payload["description"],
		"user_id":     middleware.CurrentUserID(c),
		"is_active":   true,
	}
	record[h.promptTimeColumnName("created")] = time.Now()
	record[h.promptTimeColumnName("updated")] = time.Now()
	if err := h.services.DB.Table("prompt_templates").Create(record).Error; err != nil {
		resultError(c, "创建模板失败: "+err.Error())
		return
	}
	record["content"] = nil
	resultSuccess(c, record)
}

func (h *CompatHandler) PromptUpdate(c *gin.Context) {
	id := paramInt64(c, "id")
	if !h.currentUserOwnsCustomPrompt(c, id) {
		resultError(c, "只能编辑自己的自定义模板")
		return
	}
	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	updates := map[string]any{h.promptTimeColumnName("updated"): time.Now()}
	copyString(updates, payload, "name")
	copyString(updates, payload, "content")
	copyString(updates, payload, "category")
	copyString(updates, payload, "description")
	if err := h.services.DB.Table("prompt_templates").Where("id = ?", id).Where("type = 'custom'").Where("user_id = ?", middleware.CurrentUserID(c)).Updates(updates).Error; err != nil {
		resultError(c, "更新模板失败: "+err.Error())
		return
	}
	resultSuccess(c, "更新成功")
}

func (h *CompatHandler) PromptDelete(c *gin.Context) {
	id := paramInt64(c, "id")
	if !h.currentUserOwnsCustomPrompt(c, id) {
		resultError(c, "只能删除自己的自定义模板")
		return
	}
	if err := h.services.DB.Table("prompt_templates").Where("id = ?", id).Where("type = 'custom'").Where("user_id = ?", middleware.CurrentUserID(c)).Delete(nil).Error; err != nil {
		resultError(c, "删除模板失败: "+err.Error())
		return
	}
	resultSuccess(c, "删除成功")
}

func (h *CompatHandler) currentUserOwnsCustomPrompt(c *gin.Context, id int64) bool {
	if id <= 0 || h.services == nil || h.services.DB == nil || h.services.Schema == nil ||
		!h.services.Schema.ColumnExists("prompt_templates", "type") || !h.services.Schema.ColumnExists("prompt_templates", "user_id") {
		return false
	}
	row := map[string]any{}
	_ = h.services.DB.Raw(`
		SELECT COALESCE(type, '') AS type, user_id AS ownerId
		FROM prompt_templates WHERE id = ? LIMIT 1
	`, id).Scan(&row).Error
	return asString(row["type"]) == "custom" && pickCompatInt64(row["ownerId"], 0) == middleware.CurrentUserID(c)
}

func (h *CompatHandler) PromptFavorite(c *gin.Context) {
	if h.services.Schema.TableExists("prompt_template_favorites") {
		timeColumn := h.promptFavoriteTimeColumnName()
		_ = h.services.DB.Exec(`
			INSERT IGNORE INTO prompt_template_favorites (template_id, user_id, `+timeColumn+`)
			VALUES (?, ?, NOW())
		`, paramInt64(c, "id"), middleware.CurrentUserID(c)).Error
	}
	resultSuccess(c, "收藏成功")
}

func (h *CompatHandler) PromptUnfavorite(c *gin.Context) {
	if h.services.Schema.TableExists("prompt_template_favorites") {
		_ = h.services.DB.Exec(`DELETE FROM prompt_template_favorites WHERE template_id = ? AND user_id = ?`, paramInt64(c, "id"), middleware.CurrentUserID(c)).Error
	}
	resultSuccess(c, "取消收藏成功")
}

func (h *CompatHandler) NotificationUnreadCount(c *gin.Context) {
	userID := middleware.CurrentUserID(c)
	var count int64
	if h.services.Schema.TableExists("notifications") && h.services.Schema.TableExists("notification_user_status") {
		_ = h.services.DB.Raw(`
			SELECT COUNT(*)
			FROM notifications n
			LEFT JOIN notification_target_users ntu ON ntu.notification_id = n.id AND ntu.user_id = ?
			LEFT JOIN notification_user_status s ON s.notification_id = n.id AND s.user_id = ?
			WHERE `+h.visibleNotificationWhere("n", true)+`
			  AND s.read_at IS NULL
		`, userID, userID).Scan(&count).Error
	}
	resultSuccess(c, gin.H{"count": count})
}

func (h *CompatHandler) NotificationList(c *gin.Context) {
	userID := middleware.CurrentUserID(c)
	page := queryInt(c, "page", 0)
	size := queryInt(c, "size", 20)
	box := c.DefaultQuery("box", "all")
	rows := make([]map[string]any, 0)
	if h.services.Schema.TableExists("notifications") {
		where := h.visibleNotificationWhere("n", false)
		if box == "unread" && h.services.Schema.TableExists("notification_user_status") {
			where += " AND (n.publish_time IS NULL OR n.publish_time <= NOW()) AND (n.expire_time IS NULL OR n.expire_time > NOW()) AND s.read_at IS NULL"
		}
		_ = h.services.DB.Raw(`
			SELECT n.id, n.title, COALESCE(n.summary, '') AS summary, n.category, n.priority, n.receiver_type AS receiverType,
			       n.publish_time AS publishTime, n.expire_time AS expireTime, n.published_at AS publishedAt,
			       s.read_at AS readAt, IF(s.read_at IS NULL, 0, 1) AS isRead,
			       IF((n.publish_time IS NULL OR n.publish_time <= NOW()) AND (n.expire_time IS NULL OR n.expire_time > NOW()), 1, 0) AS isActive
			FROM notifications n
			LEFT JOIN notification_target_users ntu ON ntu.notification_id = n.id AND ntu.user_id = ?
			LEFT JOIN notification_user_status s ON s.notification_id = n.id AND s.user_id = ?
			WHERE `+where+`
			ORDER BY IF(s.read_at IS NULL, 0, 1) ASC,
			         COALESCE(n.publish_time, n.published_at, n.created_at) DESC,
			         n.priority DESC,
			         n.id DESC
			LIMIT ? OFFSET ?
		`, userID, userID, size, page*size).Scan(&rows).Error
	}
	var total int64
	if h.services.Schema.TableExists("notifications") {
		where := h.visibleNotificationWhere("n", false)
		if box == "unread" && h.services.Schema.TableExists("notification_user_status") {
			where += " AND (n.publish_time IS NULL OR n.publish_time <= NOW()) AND (n.expire_time IS NULL OR n.expire_time > NOW()) AND s.read_at IS NULL"
		}
		_ = h.services.DB.Raw(`
			SELECT COUNT(*)
			FROM notifications n
			LEFT JOIN notification_target_users ntu ON ntu.notification_id = n.id AND ntu.user_id = ?
			LEFT JOIN notification_user_status s ON s.notification_id = n.id AND s.user_id = ?
			WHERE `+where, userID, userID).Scan(&total).Error
	}
	resultSuccess(c, gin.H{
		"content":       rows,
		"totalElements": total,
		"totalPages":    calcPages(total, size),
		"currentPage":   page,
		"size":          size,
	})
}

func (h *CompatHandler) NotificationGet(c *gin.Context) {
	id := paramInt64(c, "id")
	userID := middleware.CurrentUserID(c)
	row := map[string]any{}
	_ = h.services.DB.Raw(`
		SELECT id, title, COALESCE(summary, '') AS summary, content, content_format AS contentFormat,
		       category, priority, receiver_type AS receiverType, action_text AS actionText, action_url AS actionUrl,
		       publish_time AS publishTime, expire_time AS expireTime, published_at AS publishedAt,
		       s.read_at AS readAt, IF(s.read_at IS NULL, 0, 1) AS isRead
		FROM notifications n
		LEFT JOIN notification_target_users ntu ON ntu.notification_id = n.id AND ntu.user_id = ?
		LEFT JOIN notification_user_status s ON s.notification_id = n.id AND s.user_id = ?
		WHERE n.id = ? AND `+h.visibleNotificationWhere("n", false)+`
		LIMIT 1
	`, userID, userID, id).Scan(&row).Error
	if len(row) == 0 {
		resultError(c, "通知不存在或无权限访问")
		return
	}
	resultSuccess(c, row)
}

func (h *CompatHandler) NotificationRead(c *gin.Context) {
	if !h.ensureVisibleNotification(c, paramInt64(c, "id")) {
		return
	}
	if h.services.Schema.TableExists("notification_user_status") {
		_ = h.services.DB.Exec(`
			INSERT INTO notification_user_status (notification_id, user_id, read_at, read_source, created_at, updated_at)
			VALUES (?, ?, NOW(), 'DETAIL', NOW(), NOW())
			ON DUPLICATE KEY UPDATE read_at = COALESCE(read_at, VALUES(read_at)), read_source = 'DETAIL', updated_at = NOW()
		`, paramInt64(c, "id"), middleware.CurrentUserID(c)).Error
	}
	resultSuccess(c, gin.H{"success": true, "id": paramInt64(c, "id")})
}

func (h *CompatHandler) NotificationReadAll(c *gin.Context) {
	readCount := int64(0)
	if h.services.Schema.TableExists("notification_user_status") && h.services.Schema.TableExists("notifications") {
		userID := middleware.CurrentUserID(c)
		_ = h.services.DB.Raw(`
			SELECT COUNT(*)
			FROM notifications n
			LEFT JOIN notification_target_users ntu ON ntu.notification_id = n.id AND ntu.user_id = ?
			LEFT JOIN notification_user_status s ON s.notification_id = n.id AND s.user_id = ?
			WHERE `+h.visibleNotificationWhere("n", true)+`
			  AND s.read_at IS NULL
		`, userID, userID).Scan(&readCount).Error
		_ = h.services.DB.Exec(`
			INSERT INTO notification_user_status (notification_id, user_id, read_at, read_source, created_at, updated_at)
			SELECT id, ?, NOW(), 'BATCH', NOW(), NOW()
			FROM notifications n
			LEFT JOIN notification_target_users ntu ON ntu.notification_id = n.id AND ntu.user_id = ?
			LEFT JOIN notification_user_status s ON s.notification_id = n.id AND s.user_id = ?
			WHERE `+h.visibleNotificationWhere("n", true)+`
			  AND s.read_at IS NULL
			ON DUPLICATE KEY UPDATE read_at = COALESCE(read_at, VALUES(read_at)), read_source = 'BATCH', updated_at = NOW()
		`, userID, userID, userID).Error
	}
	resultSuccess(c, gin.H{"readCount": readCount})
}

func (h *CompatHandler) visibleNotificationWhere(alias string, activeOnly bool) string {
	prefix := alias + "."
	where := prefix + "status = 'PUBLISHED' AND (" + prefix + "receiver_type = 'ALL' OR (" + prefix + "receiver_type = 'USER' AND ntu.user_id IS NOT NULL))"
	if activeOnly {
		where += " AND (" + prefix + "publish_time IS NULL OR " + prefix + "publish_time <= NOW()) AND (" + prefix + "expire_time IS NULL OR " + prefix + "expire_time > NOW())"
	}
	return where
}

func (h *CompatHandler) ensureVisibleNotification(c *gin.Context, id int64) bool {
	if !h.services.Schema.TableExists("notifications") {
		resultError(c, "通知不存在或无权限访问")
		return false
	}
	userID := middleware.CurrentUserID(c)
	var count int64
	_ = h.services.DB.Raw(`
		SELECT COUNT(*)
		FROM notifications n
		LEFT JOIN notification_target_users ntu ON ntu.notification_id = n.id AND ntu.user_id = ?
		WHERE n.id = ? AND `+h.visibleNotificationWhere("n", false), userID, id).Scan(&count).Error
	if count == 0 {
		resultError(c, "通知不存在或无权限访问")
		return false
	}
	return true
}

func (h *CompatHandler) AITaskList(c *gin.Context) {
	page := queryInt(c, "page", 0)
	size := queryInt(c, "size", 10)
	rows := make([]map[string]any, 0)
	where, args := aiTaskFilters(c)
	if h.services.Schema.TableExists("ai_tasks") {
		_ = h.services.DB.Raw(`
			SELECT id, type, status, name AS title, '' AS description,
			       COALESCE(input, '') AS prompt, COALESCE(output, '') AS result,
			       COALESCE(novel_id, 0) AS novelId, 0 AS chapterId,
			       'gpt-4' AS model, 1000 AS maxTokens,
			       0.7 AS temperature, COALESCE(actual_cost, cost_estimate, 0) AS cost,
			       0 AS tokenCount, COALESCE(retry_count, 0) AS retryCount,
			       COALESCE(max_retries, 3) AS maxRetries, 300 AS timeout,
			       COALESCE(progress_percentage, 0) AS progressPercentage,
			       COALESCE(progress_percentage, 0) AS progress,
			       estimated_completion AS estimatedCompletion, parameters,
			       created_at AS createdAt, updated_at AS updatedAt, started_at AS startedAt, completed_at AS completedAt,
			       COALESCE(error, '') AS errorMessage, user_id AS userId,
			       COALESCE(created_by, user_id, 0) AS createdBy,
			       NULL AS executionTime, NULL AS novelTitle, NULL AS createdByUsername
			FROM ai_tasks
			`+where+`
			ORDER BY created_at DESC, id DESC
			LIMIT ? OFFSET ?
		`, append(args, size, page*size)...).Scan(&rows).Error
	}
	var total int64
	if h.services.Schema.TableExists("ai_tasks") {
		_ = h.services.DB.Raw(`SELECT COUNT(*) FROM ai_tasks `+where, args...).Scan(&total).Error
	}
	totalPages := calcPages(total, size)
	c.JSON(http.StatusOK, gin.H{
		"content":       rows,
		"totalElements": total,
		"totalPages":    totalPages,
		"currentPage":   page,
		"size":          size,
		"first":         page == 0,
		"last":          totalPages == 0 || int64(page) >= totalPages-1,
		"empty":         len(rows) == 0,
	})
}

func aiTaskFilters(c *gin.Context) (string, []any) {
	clauses := make([]string, 0, 3)
	args := make([]any, 0, 3)
	if status := strings.TrimSpace(c.Query("status")); status != "" {
		clauses = append(clauses, "status = ?")
		args = append(args, strings.ToUpper(status))
	}
	if taskType := strings.TrimSpace(c.Query("type")); taskType != "" {
		clauses = append(clauses, "type = ?")
		args = append(args, strings.ToUpper(taskType))
	}
	if novelID := queryInt64(c, "novelId", 0); novelID > 0 {
		clauses = append(clauses, "novel_id = ?")
		args = append(args, novelID)
	}
	if len(clauses) == 0 {
		return "", args
	}
	return "WHERE " + strings.Join(clauses, " AND "), args
}

func (h *CompatHandler) AITaskGet(c *gin.Context) {
	row, ok := h.getAITaskForCurrentUser(c)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, row)
}

func (h *CompatHandler) getAITaskForCurrentUser(c *gin.Context) (map[string]any, bool) {
	row := map[string]any{}
	if !h.services.Schema.TableExists("ai_tasks") {
		response.Error(c, http.StatusNotFound, "任务不存在")
		return nil, false
	}
	_ = h.services.DB.Raw(`
		SELECT id, type, status, name AS title, '' AS description,
		       COALESCE(input, '') AS prompt, COALESCE(output, '') AS result,
		       COALESCE(novel_id, 0) AS novelId, 0 AS chapterId,
		       'gpt-4' AS model, 1000 AS maxTokens, 0.7 AS temperature,
		       COALESCE(actual_cost, cost_estimate, 0) AS cost, 0 AS tokenCount,
		       COALESCE(retry_count, 0) AS retryCount, COALESCE(max_retries, 3) AS maxRetries,
		       300 AS timeout, COALESCE(progress_percentage, 0) AS progressPercentage,
		       COALESCE(progress_percentage, 0) AS progress, estimated_completion AS estimatedCompletion,
		       parameters, created_at AS createdAt, updated_at AS updatedAt, started_at AS startedAt,
		       completed_at AS completedAt, COALESCE(error, '') AS errorMessage,
		       COALESCE(created_by, user_id, 0) AS createdBy,
		       user_id AS userId,
		       NULL AS executionTime, NULL AS novelTitle, NULL AS createdByUsername
		FROM ai_tasks
		WHERE id = ?
	`, paramInt64(c, "id")).Scan(&row).Error
	if len(row) == 0 {
		response.Error(c, http.StatusNotFound, "任务不存在")
		return nil, false
	}
	taskUserID := pickCompatInt64(row["userId"], 0)
	if taskUserID > 0 && taskUserID != middleware.CurrentUserID(c) {
		response.Error(c, http.StatusForbidden, "无权查看此任务")
		return nil, false
	}
	return row, true
}

func (h *CompatHandler) AITaskCreate(c *gin.Context) {
	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	record := map[string]any{
		"type":       payload["type"],
		"name":       valueOr(asString(payload["title"]), "AI Task"),
		"status":     "PENDING",
		"input":      payload["prompt"],
		"novel_id":   payload["novelId"],
		"created_by": middleware.CurrentUserID(c),
		"user_id":    middleware.CurrentUserID(c),
		"created_at": time.Now(),
		"updated_at": time.Now(),
	}
	if parameters := jsonString(payload, "{}"); parameters != "{}" {
		record["parameters"] = parameters
	}
	if h.services.Schema.TableExists("ai_tasks") {
		if err := h.services.DB.Table("ai_tasks").Create(record).Error; err != nil {
			response.Error(c, http.StatusBadRequest, err.Error())
			return
		}
		var id int64
		_ = h.services.DB.Raw("SELECT LAST_INSERT_ID()").Scan(&id).Error
		c.Params = append(c.Params, gin.Param{Key: "id", Value: strconv.FormatInt(id, 10)})
		h.AITaskGet(c)
		return
	}
	c.JSON(http.StatusOK, record)
}

func (h *CompatHandler) AITaskDelete(c *gin.Context) {
	if !h.canMutateAITask(c, true) {
		return
	}
	_ = h.services.DB.Table("ai_tasks").Where("id = ?", paramInt64(c, "id")).Delete(nil).Error
	c.Status(http.StatusOK)
}

func (h *CompatHandler) AITaskStop(c *gin.Context) {
	if !h.canMutateAITask(c, false) {
		return
	}
	_ = h.services.DB.Table("ai_tasks").Where("id = ?", paramInt64(c, "id")).Updates(map[string]any{"status": "CANCELLED", "updated_at": time.Now()}).Error
	h.AITaskGet(c)
}

func (h *CompatHandler) AITaskRetry(c *gin.Context) {
	if !h.canMutateAITask(c, false) {
		return
	}
	_ = h.services.DB.Table("ai_tasks").Where("id = ?", paramInt64(c, "id")).Updates(map[string]any{
		"status":       "PENDING",
		"error":        nil,
		"started_at":   nil,
		"completed_at": nil,
		"retry_count":  gorm.Expr("COALESCE(retry_count, 0) + 1"),
		"updated_at":   time.Now(),
	}).Error
	h.AITaskGet(c)
}

func (h *CompatHandler) canMutateAITask(c *gin.Context, requireOwner bool) bool {
	if !h.services.Schema.TableExists("ai_tasks") {
		response.Error(c, http.StatusNotFound, "任务不存在")
		return false
	}
	row := map[string]any{}
	_ = h.services.DB.Raw(`SELECT id, user_id FROM ai_tasks WHERE id = ? LIMIT 1`, paramInt64(c, "id")).Scan(&row).Error
	if len(row) == 0 {
		response.Error(c, http.StatusNotFound, "任务不存在")
		return false
	}
	taskUserID := pickCompatInt64(row["user_id"], 0)
	if requireOwner && taskUserID <= 0 {
		response.Error(c, http.StatusForbidden, "无权删除此任务")
		return false
	}
	if taskUserID > 0 && taskUserID != middleware.CurrentUserID(c) {
		if requireOwner {
			response.Error(c, http.StatusForbidden, "无权删除此任务")
		} else {
			response.Error(c, http.StatusForbidden, "无权操作此任务")
		}
		return false
	}
	return true
}

func (h *CompatHandler) AITaskStats(c *gin.Context) {
	var total int64
	var completed int64
	var failed int64
	var running int64
	var pending int64
	if h.services.Schema.TableExists("ai_tasks") {
		_ = h.services.DB.Table("ai_tasks").Count(&total).Error
		_ = h.services.DB.Table("ai_tasks").Where("status = ?", "COMPLETED").Count(&completed).Error
		_ = h.services.DB.Table("ai_tasks").Where("status = ?", "FAILED").Count(&failed).Error
		_ = h.services.DB.Table("ai_tasks").Where("status = ?", "RUNNING").Count(&running).Error
		_ = h.services.DB.Table("ai_tasks").Where("status = ?", "PENDING").Count(&pending).Error
	}
	successRate := 0.0
	if total > 0 {
		successRate = float64(completed) / float64(total) * 100
		successRate = float64(int(successRate*100+0.5)) / 100
	}
	c.JSON(http.StatusOK, gin.H{"totalTasks": total, "completedTasks": completed, "failedTasks": failed, "runningTasks": running, "pendingTasks": pending, "totalCost": 0.0, "averageCost": 0.0, "successRate": successRate, "averageExecutionTime": 120})
}

func (h *CompatHandler) AITaskModels(c *gin.Context) {
	h.CreditModels(c)
}

func (h *CompatHandler) AITaskEstimate(c *gin.Context) {
	var payload struct {
		Prompt    string `json:"prompt"`
		Model     string `json:"model"`
		MaxTokens int    `json:"maxTokens"`
	}
	_ = c.ShouldBindJSON(&payload)
	if payload.Model == "" {
		payload.Model = "gpt-4"
	}
	if payload.MaxTokens <= 0 {
		payload.MaxTokens = 1000
	}
	estimatedTokens := len([]rune(payload.Prompt)) / 3
	if estimatedTokens < 200 {
		estimatedTokens = 200
	}
	if estimatedTokens > payload.MaxTokens {
		estimatedTokens = payload.MaxTokens
	}
	unitCost := 0.0015
	if payload.Model == "gpt-4" {
		unitCost = 0.03
	} else if payload.Model == "gpt-4o" {
		unitCost = 0.005
	}
	estimatedCost := (float64(estimatedTokens) / 1000.0) * unitCost
	c.JSON(http.StatusOK, gin.H{"estimatedTokens": estimatedTokens, "estimatedCost": estimatedCost, "model": payload.Model, "maxTokens": payload.MaxTokens})
}

func (h *CompatHandler) AITaskProgress(c *gin.Context) {
	row := map[string]any{}
	if h.services.Schema.TableExists("ai_tasks") {
		_ = h.services.DB.Raw(`
			SELECT COALESCE(progress_percentage, 0) AS progress,
			       status,
			       started_at AS startedAt,
			       estimated_completion AS estimatedCompletion,
			       COALESCE(error, '') AS error
			FROM ai_tasks
			WHERE id = ?
			LIMIT 1
		`, paramInt64(c, "id")).Scan(&row).Error
	}
	if len(row) == 0 {
		c.JSON(http.StatusOK, gin.H{})
		return
	}
	c.JSON(http.StatusOK, row)
}

func (h *CompatHandler) AIGenerators(c *gin.Context) {
	rows := make([]map[string]any, 0)
	if h.services.Schema.TableExists("ai_generator") {
		_ = h.services.DB.Raw(`
			SELECT id, name, description, icon, category, sort_order AS sortOrder, status, created_at AS createdAt, updated_at AS updatedAt
			FROM ai_generator
			WHERE status = 1
			ORDER BY sort_order ASC, id ASC
		`).Scan(&rows).Error
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": rows, "message": "Fetched generators successfully"})
}

func (h *CompatHandler) AIGeneratorGet(c *gin.Context) {
	id := paramInt64(c, "id")
	row := map[string]any{}
	if h.services.Schema.TableExists("ai_generator") {
		_ = h.services.DB.Raw(`
			SELECT id, name, description, icon, category, sort_order AS sortOrder, status, created_at AS createdAt, updated_at AS updatedAt
			FROM ai_generator
			WHERE id = ?
		`, id).Scan(&row).Error
	}
	if len(row) == 0 {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "Error: 生成器不存在"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": row, "message": "Fetched generator successfully"})
}

func (h *CompatHandler) AIText(c *gin.Context) {
	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	path := c.Request.URL.Path
	if strings.Contains(path, "polish-selection") && strings.TrimSpace(firstPayloadText(payload, "selection", "selectedText")) == "" {
		resultError(c, "待润色片段不能为空")
		return
	}
	if strings.Contains(path, "proofread") && strings.TrimSpace(firstPayloadText(payload, "content")) == "" {
		resultError(c, "内容不能为空")
		return
	}
	if strings.Contains(path, "generate-novel-creation-field") {
		field := strings.TrimSpace(asString(payload["field"]))
		if field != "title" && field != "description" {
			resultError(c, "生成字段无效，仅支持 title 或 description")
			return
		}
	}
	prompt := buildAIPrompt(path, payload)
	if strings.TrimSpace(prompt) == "" {
		resultError(c, "内容不能为空")
		return
	}
	maxTokens := optionalInt(payload["maxTokens"])
	temperature := optionalFloat(payload["temperature"])
	result, err := h.services.AI.CallWithConfig(c.Request.Context(), middleware.CurrentUserID(c), prompt, requestedModel(payload), aiRequestConfig(payload), maxTokens, temperature, aiTaskName(path))
	if err != nil {
		resultError(c, result.ErrorMessage)
		return
	}
	data := gin.H{"content": result.Content, "value": result.Content, "modelId": result.ModelID, "cost": result.Cost}
	if strings.Contains(path, "polish-selection") {
		data["polishedContent"] = result.Content
	}
	if strings.Contains(path, "proofread") {
		content := firstPayloadText(payload, "content", "chapterContent")
		errors := normalizeProofreadErrors(parseAIJSONObjectArray(result.Content), content)
		data["errors"] = errors
		data["errorCount"] = len(errors)
	}
	if strings.Contains(path, "generate-novel-creation-field") {
		data["field"] = valueOr(asString(payload["field"]), "description")
	}
	resultSuccess(c, data)
}

func (h *CompatHandler) GenerateChapterTitles(c *gin.Context) {
	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	content := asString(payload["content"])
	if strings.TrimSpace(content) == "" {
		resultError(c, "章节内容不能为空")
		return
	}
	if len([]rune(strings.TrimSpace(content))) < 100 {
		resultError(c, "章节内容太少，无法生成合适的标题")
		return
	}
	prompt := "请为下面这一章节内容创作 5 个高质量的中文标题。只返回标题列表，每行一个标题。\n\n" + truncateRunes(content, 1500)
	result, err := h.services.AI.CallWithConfig(c.Request.Context(), middleware.CurrentUserID(c), prompt, requestedModel(payload), aiRequestConfig(payload), optionalInt(payload["maxTokens"]), nil, "generate_chapter_titles")
	if err != nil {
		resultError(c, "AI章节取名失败: "+result.ErrorMessage)
		return
	}
	titles := parseTitleLines(result.Content)
	resultSuccess(c, gin.H{"titles": titles, "count": len(titles)})
}

func (h *CompatHandler) SmartSuggestions(c *gin.Context) {
	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	content := firstPayloadText(payload, "content", "chapterContent")
	if strings.TrimSpace(content) == "" {
		resultError(c, "内容不能为空")
		return
	}
	prompt := "你是一名资深网络小说编辑。请诊断下面文本并只返回 JSON 数组，每项包含 type、action、original、suggested、position、length、context、reason、severity。type 只能是 grammar/logic/redundant/improvement/inconsistency/style，action 只能是 replace/delete/insert，severity 只能是 high/medium/low。如果没有建议返回 []。\n\n【待诊断文本】\n" + content
	result, err := h.services.AI.CallWithConfig(c.Request.Context(), middleware.CurrentUserID(c), prompt, requestedModel(payload), aiRequestConfig(payload), optionalInt(payload["maxTokens"]), nil, "smart_suggestions")
	if err != nil {
		resultError(c, "AI智能建议失败: "+result.ErrorMessage)
		return
	}
	suggestions := normalizeSmartSuggestions(parseAIJSONObjectArray(result.Content), content)
	resultSuccess(c, gin.H{"suggestions": suggestions, "total": len(suggestions), "content": result.Content})
}

func (h *CompatHandler) AIStream(c *gin.Context) {
	setSSEHeaders(c)
	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	path := c.Request.URL.Path
	switch {
	case strings.Contains(path, "outline/generate-stream"):
		h.outlineGenerateStream(c, payload)
		return
	case strings.Contains(path, "outline/optimize-stream"):
		h.outlineOptimizeStream(c, payload)
		return
	case strings.Contains(path, "optimize-outline-stream"):
		h.volumeOptimizeOutlineStream(c, payload)
		return
	case strings.Contains(path, "current-blueprint-stream"):
		h.currentVolumeBlueprintStream(c, payload)
		return
	case strings.Contains(path, "agentic/generate-chapters-stream"):
		h.agenticGenerateChaptersStream(c, payload)
		return
	case strings.Contains(path, "continue-chapter-stream"):
		h.continueChapterStream(c, payload)
		return
	}
	prompt := buildAIPrompt(c.Request.URL.Path, payload)
	if strings.TrimSpace(prompt) == "" {
		writeSSE(c, "error", gin.H{"message": "内容不能为空"})
		c.Writer.Flush()
		return
	}
	isChatStream := strings.Contains(c.Request.URL.Path, "chat-stream")
	_, err := h.services.AI.StreamWithConfig(c.Request.Context(), middleware.CurrentUserID(c), prompt, requestedModel(payload), aiRequestConfig(payload), optionalInt(payload["maxTokens"]), optionalFloat(payload["temperature"]), aiTaskName(c.Request.URL.Path), func(chunk string) error {
		if isChatStream {
			writeSSEData(c, gin.H{"choices": []gin.H{{"delta": gin.H{"content": chunk}}}})
		} else {
			writeSSE(c, "message", gin.H{"content": chunk})
		}
		c.Writer.Flush()
		return nil
	})
	if err != nil {
		writeSSE(c, "error", gin.H{"message": err.Error()})
		c.Writer.Flush()
		return
	}
	_, _ = c.Writer.WriteString("data: [DONE]\n\n")
	c.Writer.Flush()
}

func (h *CompatHandler) agenticGenerateChaptersStream(c *gin.Context, payload map[string]any) {
	setSSEHeaders(c)
	if payload == nil {
		payload = map[string]any{}
	}
	writeSSERaw(c, "keepalive", "💓")
	c.Writer.Flush()
	novelID := pickCompatInt64(payload["novelId"], 0)
	if novelID <= 0 {
		writeSSERaw(c, "error", "novelId 不能为空")
		c.Writer.Flush()
		return
	}
	if !requireNovelOwner(c, h.services, novelID) {
		return
	}
	if !h.services.Chapter.NovelExists(novelID) {
		writeSSERaw(c, "error", "小说不存在: "+strconv.FormatInt(novelID, 10))
		c.Writer.Flush()
		return
	}
	startChapter := pickCompatInt(payload["startChapter"], 0)
	if startChapter <= 0 {
		startChapter = h.nextAgenticChapterNumber(novelID)
	}
	count := pickCompatInt(payload["count"], 1)
	if count < 1 {
		writeSSERaw(c, "error", "count 必须大于0")
		c.Writer.Flush()
		return
	}
	if count > maxAgenticBatchCount {
		writeSSERaw(c, "error", fmt.Sprintf("count 不能超过 %d", maxAgenticBatchCount))
		c.Writer.Flush()
		return
	}

	generated := 0
	for i := 0; i < count; i++ {
		chapterNumber := startChapter + i
		if count > 1 {
			writeSSERaw(c, "chapter_start", fmt.Sprintf("开始生成第 %d 章 (%d/%d)", chapterNumber, i+1, count))
			c.Writer.Flush()
		}
		writeSSERaw(c, "phase", "📥 收集写作上下文中...")
		c.Writer.Flush()

		chapterPayload := copyMap(payload)
		chapterPayload["startChapter"] = chapterNumber
		chapterPayload["chapterNumber"] = chapterNumber
		messages := h.buildAgenticChapterWritingMessages(novelID, chapterNumber, chapterPayload)
		if len(messages) == 0 {
			writeSSERaw(c, "error", "内容不能为空")
			c.Writer.Flush()
			return
		}
		if !h.hasAgenticChapterOutline(novelID, chapterNumber) {
			writeSSERaw(c, "warning", "当前章节未查询到细纲，按直接写作继续")
			c.Writer.Flush()
		}

		writeSSERaw(c, "phase", "✍️ AI创作中...")
		c.Writer.Flush()
		writeSSERaw(c, "phase", "🤖 AI流式生成中...")
		c.Writer.Flush()
		var content strings.Builder
		_, err := h.services.AI.StreamMessagesWithConfig(c.Request.Context(), middleware.CurrentUserID(c), messages, requestedModel(payload), aiRequestConfig(payload), optionalInt(payload["maxTokens"]), optionalFloat(payload["temperature"]), "chapter_writing", func(chunk string) error {
			content.WriteString(chunk)
			writeSSE(c, "message", gin.H{"chunk": chunk})
			c.Writer.Flush()
			return nil
		})
		if err != nil {
			writeSSERaw(c, "error", "生成失败: "+err.Error())
			c.Writer.Flush()
			return
		}

		chapterContent := content.String()
		if strings.TrimSpace(chapterContent) == "" {
			writeSSERaw(c, "error", "AI生成内容为空，请检查AI配置和提示词")
			c.Writer.Flush()
			return
		}

		writeSSERaw(c, "phase", "💾 保存中...")
		c.Writer.Flush()
		h.cleanupAgenticChapterMetadata(novelID, chapterNumber)
		savedChapter, err := h.saveAgenticGeneratedChapter(novelID, chapterNumber, chapterContent)
		if err != nil {
			writeSSERaw(c, "error", "保存失败: "+err.Error())
			c.Writer.Flush()
			return
		}
		userID := middleware.CurrentUserID(c)
		selectedModel := requestedModelDeep(payload)
		chapter := model.ChapterDetail{
			NovelID:       novelID,
			ChapterNumber: chapterNumber,
			Title:         savedChapter.Title,
			Content:       chapterContent,
		}

		// The next chapter must never start from stale context. Complete the
		// memory summary and graph extraction before emitting "complete" so both
		// single and batch callers can safely treat the SSE completion event as a
		// durable chapter-processing boundary.
		writeSSERaw(c, "phase", "🧠 正在生成章节概要...")
		c.Writer.Flush()
		if summary, _, err := h.generateChapterMemorySummaryCtx(c.Request.Context(), userID, chapter, selectedModel); err == nil && strings.TrimSpace(summary) != "" {
			h.services.Chapter.SaveChapterSummary(novelID, chapterNumber, summary)
			if h.services.Schema.TableExists("chapters") {
				_ = h.services.DB.Table("chapters").Where("novel_id = ? AND chapter_number = ?", novelID, chapterNumber).Updates(map[string]any{
					"summary":    summary,
					"updated_at": time.Now(),
				}).Error
			}
		} else if err != nil {
			writeSSERaw(c, "warning", "章节概要生成失败，已继续处理图谱："+err.Error())
			c.Writer.Flush()
		}

		writeSSERaw(c, "phase", "🕸️ 正在更新图谱...")
		c.Writer.Flush()
		if _, err := h.extractAndSaveGraphForChapter(c.Request.Context(), userID, novelID, chapterNumber, map[string]any{
			"title":   savedChapter.Title,
			"content": chapterContent,
		}, selectedModel); err != nil {
			writeSSERaw(c, "warning", "图谱更新失败，已保留正文和概要："+err.Error())
			c.Writer.Flush()
		}
		generated++
		writeSSERaw(c, "complete", fmt.Sprintf("✅ 生成完成！共 %d 字", len([]rune(chapterContent))))
		c.Writer.Flush()
	}
	if count > 1 {
		writeSSERaw(c, "batch_complete", fmt.Sprintf("批量生成完成！共生成 %d 章", generated))
		c.Writer.Flush()
	}
}

// continueChapterStream shares the normal chapter-writing context, but keeps
// the result as a client-side draft. The editor replaces the text below the
// cursor only after the author confirms the streamed preview.
func (h *CompatHandler) continueChapterStream(c *gin.Context, payload map[string]any) {
	if payload == nil {
		payload = map[string]any{}
	}

	novelID := paramInt64(c, "novelId")
	if novelID <= 0 {
		novelID = pickCompatInt64(payload["novelId"], 0)
	}
	if novelID <= 0 {
		writeSSERaw(c, "error", "novelId 不能为空")
		c.Writer.Flush()
		return
	}
	if !h.ensureNovelOwner(c, novelID, middleware.CurrentUserID(c)) {
		return
	}

	chapterNumber := pickCompatInt(payload["chapterNumber"], 0)
	if chapterNumber <= 0 {
		writeSSERaw(c, "error", "chapterNumber 不能为空")
		c.Writer.Flush()
		return
	}
	if len(h.agentChapterByNumber(novelID, chapterNumber)) == 0 {
		writeSSERaw(c, "error", "当前章节不存在")
		c.Writer.Flush()
		return
	}
	if !boolValue(payload["continuationMode"], false) {
		writeSSERaw(c, "error", "无效的续写请求")
		c.Writer.Flush()
		return
	}

	// An empty prefix is valid: it means the author placed the cursor before
	// the first character and wants to replace the whole lower section.
	continuationPrefix := asString(payload["continuationPrefix"])
	if len([]rune(continuationPrefix)) > 40000 {
		continuationPrefix = truncateRunes(continuationPrefix, 40000)
		payload["continuationPrefix"] = continuationPrefix
	}

	writeSSERaw(c, "keepalive", "ready")
	c.Writer.Flush()
	writeSSERaw(c, "phase", "📥 正在收集与章节生成一致的写作上下文...")
	c.Writer.Flush()

	messages := h.buildAgenticChapterWritingMessages(novelID, chapterNumber, payload)
	if len(messages) == 0 {
		writeSSERaw(c, "error", "无法构建当前章节的写作上下文")
		c.Writer.Flush()
		return
	}

	writeSSERaw(c, "phase", "✍️ 正在从指定位置续写...")
	c.Writer.Flush()
	var content strings.Builder
	_, err := h.services.AI.StreamMessagesWithConfig(
		c.Request.Context(),
		middleware.CurrentUserID(c),
		messages,
		requestedModel(payload),
		aiRequestConfig(payload),
		optionalInt(payload["maxTokens"]),
		optionalFloat(payload["temperature"]),
		"chapter_continuation_preview",
		func(chunk string) error {
			content.WriteString(chunk)
			writeSSE(c, "message", gin.H{"chunk": chunk})
			c.Writer.Flush()
			return nil
		},
	)
	if err != nil {
		writeSSERaw(c, "error", "续写失败: "+err.Error())
		c.Writer.Flush()
		return
	}

	if strings.TrimSpace(content.String()) == "" {
		writeSSERaw(c, "error", "AI未生成续写内容，请稍后重试")
		c.Writer.Flush()
		return
	}

	writeSSERaw(c, "complete", fmt.Sprintf("续写预览完成，共 %d 字", len([]rune(content.String()))))
	c.Writer.Flush()
}

func (h *CompatHandler) nextAgenticChapterNumber(novelID int64) int {
	next := 1
	if novelID > 0 && h.services.Schema.TableExists("chapters") {
		_ = h.services.DB.Raw(`SELECT COALESCE(MAX(chapter_number), 0) + 1 FROM chapters WHERE novel_id = ?`, novelID).Scan(&next).Error
	}
	if next < 1 {
		return 1
	}
	return next
}

func (h *CompatHandler) saveAgenticGeneratedChapter(novelID int64, chapterNumber int, content string) (*model.ChapterDetail, error) {
	if novelID <= 0 || chapterNumber <= 0 {
		return nil, errors.New("章节参数无效")
	}
	existing := model.ChapterDetail{}
	if h.services.Schema.TableExists("chapters") {
		_ = h.services.DB.Raw(`
			SELECT id, novel_id, title, content, COALESCE(chapter_number, 0) AS chapter_number
			FROM chapters
			WHERE novel_id = ? AND chapter_number = ?
			LIMIT 1
		`, novelID, chapterNumber).Scan(&existing).Error
	}
	title := strings.TrimSpace(existing.Title)
	if title == "" {
		title = fmt.Sprintf("第%d章", chapterNumber)
	}
	if existing.ID > 0 {
		return h.services.Chapter.Update(existing.ID, map[string]any{
			"title":   title,
			"content": content,
		})
	}
	return h.services.Chapter.Create(map[string]any{
		"novelId":       novelID,
		"chapterNumber": chapterNumber,
		"title":         title,
		"content":       content,
		"status":        "DRAFT",
		"orderNum":      chapterNumber,
	})
}

func (h *CompatHandler) buildAgenticChapterWritingMessages(novelID int64, chapterNumber int, payload map[string]any) []service.AIMessage {
	novel := h.agenticNovelRow(novelID)
	if len(novel) == 0 {
		return nil
	}
	messages := make([]service.AIMessage, 0, 12)
	addAIMessage := func(role, content string) {
		content = strings.TrimSpace(content)
		if content == "" {
			return
		}
		messages = append(messages, service.AIMessage{Role: role, Content: content})
	}

	currentOutline := h.agenticCurrentChapterOutline(novelID, chapterNumber)
	currentVolume := h.agenticCurrentVolumeRow(novelID, chapterNumber)
	addAIMessage("system", h.agenticSystemPromptEnvelope(h.agenticSystemPrompt(pickCompatInt64(payload["promptTemplateId"], 0))))
	h.appendAgenticInjectedMessages(&messages, "after_system_prompt", novel, currentVolume, currentOutline, payload, chapterNumber)
	if outline := fullOutlineContext(h.services.DB, novelID); outline != "" {
		addAIMessage("system", "【全书大纲】\n"+outline)
	}
	if volume := h.agenticVolumeBlueprint(novelID, chapterNumber); volume != "" {
		addAIMessage("system", volume)
	}
	h.appendAgenticInjectedMessages(&messages, "after_volume_blueprint", novel, currentVolume, currentOutline, payload, chapterNumber)
	if profiles := h.agenticVolumeCharacterProfiles(novelID, chapterNumber, currentOutline); profiles != "" {
		addAIMessage("system", profiles)
	}
	for _, block := range h.agenticRecentChapterMessages(novelID, chapterNumber) {
		addAIMessage("system", block)
	}
	if summaries := h.agenticRecentSummaries(novelID, chapterNumber); summaries != "" {
		addAIMessage("system", summaries)
	}
	if mindmap := h.agenticCharacterMindmap(novelID); mindmap != "" {
		addAIMessage("system", mindmap)
	}
	if graph := h.agenticGraphContext(novelID, chapterNumber); graph != "" {
		addAIMessage("system", graph)
	}
	if references := h.agenticReferenceContents(novelID, payload); references != "" {
		addAIMessage("system", references)
	}
	h.appendAgenticInjectedMessages(&messages, "after_recent_chapters", novel, currentVolume, currentOutline, payload, chapterNumber)
	h.appendAgenticInjectedMessages(&messages, "after_character_context", novel, currentVolume, currentOutline, payload, chapterNumber)
	if currentOutline != "" {
		addAIMessage("system", currentOutline)
	}
	h.appendAgenticInjectedMessages(&messages, "after_chapter_outline", novel, currentVolume, currentOutline, payload, chapterNumber)
	h.appendAgenticInjectedMessages(&messages, "after_intent", novel, currentVolume, currentOutline, payload, chapterNumber)
	h.appendAgenticInjectedMessages(&messages, "before_writing_requirements", novel, currentVolume, currentOutline, payload, chapterNumber)
	addAIMessage("user", h.agenticWritingRequirements(novelID, chapterNumber))
	h.appendAgenticInjectedMessages(&messages, "after_writing_requirements", novel, currentVolume, currentOutline, payload, chapterNumber)
	addAIMessage("user", h.agenticTaskDescription(novelID, chapterNumber, currentOutline != ""))
	h.appendAgenticInjectedMessages(&messages, "after_task_description", novel, currentVolume, currentOutline, payload, chapterNumber)
	addAIMessage("user", h.agenticWordLimit(novel))
	h.appendAgenticInjectedMessages(&messages, "after_word_count_limit", novel, currentVolume, currentOutline, payload, chapterNumber)
	if userAdjustment := strings.TrimSpace(asString(payload["userAdjustment"])); userAdjustment != "" && userAdjustment != "开始" {
		addAIMessage("system", h.agenticUserAdjustment(userAdjustment))
	}
	h.appendAgenticInjectedMessages(&messages, "after_user_adjustment", novel, currentVolume, currentOutline, payload, chapterNumber)
	h.appendAgenticInjectedMessages(&messages, "final", novel, currentVolume, currentOutline, payload, chapterNumber)
	if boolValue(payload["continuationMode"], false) {
		addAIMessage("user", h.agenticContinuationInstruction(chapterNumber, asString(payload["continuationPrefix"]), asString(payload["userAdjustment"])))
	}
	return messages
}

func (h *CompatHandler) agenticContinuationInstruction(chapterNumber int, prefix, requirement string) string {
	parts := []string{
		"【局部续写任务】",
		fmt.Sprintf("这是第%d章的局部续写。下面给出的是当前章节截至作者指定位置已经写好的正文。请紧接最后一个字继续创作，只输出新增的后续小说正文。", chapterNumber),
		"不要重复下面已经写过的内容，不要输出章节标题、解释、提纲、分析或 Markdown 包装。",
		"如果正文停在句子中间，请自然完成这句话后再推进；严格保持已有视角、语气、人物状态、时间线和因果关系。",
		"【当前章节已写正文（续写起点之前）】",
		prefix,
	}
	if strings.TrimSpace(requirement) != "" && strings.TrimSpace(requirement) != "开始" {
		parts = append(parts, "【本次续写要求】", strings.TrimSpace(requirement))
	}
	parts = append(parts, "现在从上面的续写起点开始，直接输出后续正文。")
	return strings.Join(parts, "\n\n")
}

func (h *CompatHandler) cleanupAgenticChapterMetadata(novelID int64, chapterNumber int) {
	if novelID <= 0 || chapterNumber <= 0 {
		return
	}
	if h.services.Schema.TableExists("chapter_summaries") {
		_ = h.services.DB.Exec(`DELETE FROM chapter_summaries WHERE novel_id = ? AND chapter_number = ?`, novelID, chapterNumber).Error
	}
	if !h.services.Schema.TableExists("graph_character_state") {
		return
	}
	var maxChapter int
	_ = h.services.DB.Raw(`SELECT COALESCE(MAX(last_updated_chapter), 0) FROM graph_character_state WHERE novel_id = ?`, novelID).Scan(&maxChapter).Error
	if maxChapter > chapterNumber {
		return
	}
	deleteByChapter := func(table string, columnCandidates ...string) {
		if !h.services.Schema.TableExists(table) {
			return
		}
		for _, column := range columnCandidates {
			if h.services.Schema.ColumnExists(table, column) {
				_ = h.services.DB.Exec(`DELETE FROM `+table+` WHERE novel_id = ? AND `+column+` = ?`, novelID, chapterNumber).Error
				return
			}
		}
	}
	deleteByChapter("graph_event", "chapter_number", "chapter")
	deleteByChapter("graph_foreshadowing", "introduced_chapter", "planted_chapter", "chapter_number")
	deleteByChapter("graph_character_state", "last_updated_chapter", "chapter_number")
	deleteByChapter("graph_relationship_state", "last_updated_chapter", "chapter_number")
	deleteByChapter("graph_open_quest", "last_updated_chapter", "introduced_chapter", "chapter_number")
}

func (h *CompatHandler) appendAgenticInjectedMessages(messages *[]service.AIMessage, position string, novel, volume map[string]any, currentOutline string, payload map[string]any, chapterNumber int) {
	if messages == nil || strings.TrimSpace(position) == "" {
		return
	}
	rules := h.agenticMessageInjectionRules(position)
	if len(rules) == 0 {
		return
	}
	variables := map[string]any{
		"novel_title":             firstPayloadText(novel, "title"),
		"chapter_number":          chapterNumber,
		"outline_context_mode":    firstNonBlankString(asString(payload["outlineContextMode"]), firstPayloadText(novel, "outline_context_mode", "outlineContextMode")),
		"current_chapter_outline": currentOutline,
		"user_adjustment":         asString(payload["userAdjustment"]),
		"core_settings":           h.agenticInjectionCoreSettings(novel),
		"volume_title":            firstPayloadText(volume, "title", "volume_title", "volumeTitle"),
		"volume_number":           firstNonNil(volume, "volume_number", "volumeNumber"),
		"volume_chapter_range":    agenticVolumeChapterRange(volume),
	}
	for _, rule := range rules {
		content := strings.TrimSpace(renderPromptTemplate(asString(rule["content"]), variables))
		if content == "" {
			continue
		}
		role := strings.TrimSpace(asString(rule["role"]))
		if role == "" {
			role = "system"
		}
		*messages = append(*messages, service.AIMessage{Role: role, Content: content})
	}
}

func (h *CompatHandler) agenticMessageInjectionRules(position string) []map[string]any {
	raw := managedPromptContent(h.services, "agentic.chapter_writing.message_injections")
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var parsed any
	if json.Unmarshal([]byte(raw), &parsed) != nil {
		return nil
	}
	items := make([]any, 0)
	switch typed := parsed.(type) {
	case []any:
		items = typed
	case map[string]any:
		if rules, ok := typed["rules"].([]any); ok {
			items = rules
		} else if messages, ok := typed["messages"].([]any); ok {
			items = messages
		}
	}
	matched := make([]map[string]any, 0)
	for index, item := range items {
		rule, ok := item.(map[string]any)
		if !ok || !boolValue(rule["enabled"], false) {
			continue
		}
		if !strings.EqualFold(strings.TrimSpace(asString(rule["position"])), strings.TrimSpace(position)) {
			continue
		}
		rule["_index"] = index
		matched = append(matched, rule)
	}
	sort.SliceStable(matched, func(i, j int) bool {
		left := pickCompatInt(matched[i]["sortOrder"], pickCompatInt(matched[i]["sort_order"], 0))
		right := pickCompatInt(matched[j]["sortOrder"], pickCompatInt(matched[j]["sort_order"], 0))
		if left == right {
			return pickCompatInt(matched[i]["_index"], 0) < pickCompatInt(matched[j]["_index"], 0)
		}
		return left < right
	})
	return matched
}

func (h *CompatHandler) agenticInjectionCoreSettings(novel map[string]any) string {
	novelID := pickCompatInt64(firstNonNil(novel, "id"), 0)
	if novelID <= 0 || !h.services.Schema.TableExists("novel_outlines") {
		return ""
	}
	row := map[string]any{}
	_ = h.services.DB.Raw(`
		SELECT *
		FROM novel_outlines
		WHERE novel_id = ?
		ORDER BY CASE WHEN status = 'CONFIRMED' THEN 0 ELSE 1 END, updated_at DESC, id DESC
		LIMIT 1
	`, novelID).Scan(&row).Error
	return firstPayloadText(row, "core_settings", "coreSettings")
}

func agenticVolumeChapterRange(volume map[string]any) string {
	start := pickCompatInt(firstNonNil(volume, "chapter_start", "chapterStart"), 0)
	end := pickCompatInt(firstNonNil(volume, "chapter_end", "chapterEnd"), 0)
	switch {
	case start > 0 && end > 0:
		return fmt.Sprintf("第%d-%d章", start, end)
	case start > 0:
		return fmt.Sprintf("第%d章起", start)
	default:
		return ""
	}
}

func (h *CompatHandler) agenticNovelRow(novelID int64) map[string]any {
	row := map[string]any{}
	if novelID <= 0 || !h.services.Schema.TableExists("novels") {
		return row
	}
	_ = h.services.DB.Raw(`SELECT * FROM novels WHERE id = ? LIMIT 1`, novelID).Scan(&row).Error
	return row
}

func (h *CompatHandler) agenticNovelBasicInfo(novel map[string]any, chapterNumber int) string {
	lines := []string{
		"【小说基础信息】",
		"小说标题：《" + firstPayloadText(novel, "title") + "》",
		fmt.Sprintf("当前创作章节：第%d章", chapterNumber),
	}
	if genre := firstPayloadText(novel, "genre"); genre != "" {
		lines = append(lines, "类型："+genre)
	}
	if tags := firstPayloadText(novel, "tags"); tags != "" {
		lines = append(lines, "标签："+tags)
	}
	if desc := firstPayloadText(novel, "description"); desc != "" {
		lines = append(lines, "简介/基调："+desc)
	}
	if audience := firstPayloadText(novel, "target_audience", "targetAudience"); audience != "" {
		lines = append(lines, "目标读者："+audience)
	}
	return strings.Join(lines, "\n")
}

func (h *CompatHandler) agenticOutlineContext(novelID int64, novel map[string]any, payload map[string]any) string {
	mode := strings.ToUpper(strings.TrimSpace(firstNonBlankString(asString(payload["outlineContextMode"]), firstPayloadText(novel, "outline_context_mode", "outlineContextMode"))))
	if mode == "" {
		mode = "SIMPLIFIED"
	}
	content := ""
	row := map[string]any{}
	if h.services.Schema.TableExists("novel_outlines") {
		_ = h.services.DB.Raw(`
			SELECT *
			FROM novel_outlines
			WHERE novel_id = ?
			ORDER BY CASE WHEN status = 'CONFIRMED' THEN 0 ELSE 1 END, updated_at DESC, id DESC
			LIMIT 1
		`, novelID).Scan(&row).Error
		if outline := firstPayloadText(row, "content", "outline", "plot_structure", "plotStructure", "core_settings", "coreSettings"); outline != "" {
			content = outline
		}
	}
	if content == "" {
		content = firstPayloadText(novel, "outline")
	}
	if strings.TrimSpace(content) == "" {
		return ""
	}
	if mode == "SIMPLIFIED" {
		return h.renderAgenticPrompt("agentic.chapter_writing.core_settings_context", "【核心设定】\n{{core_settings}}", map[string]any{
			"core_settings": summarizeCompatText(content, 2600),
		})
	}
	return h.renderAgenticPrompt("agentic.chapter_writing.outline_context", strings.Join([]string{
		"【整体大纲（仅供参考，禁止开天眼）】",
		"下面是全书的整体大纲，用于帮助你理解全局剧情节奏和后续大致走向。",
		"写本章内容时：",
		"- 只能使用当前进度之前已经出现或合理铺垫过的信息；",
		"- 不能提前写后面章节才会出现的设定、角色发展、伏笔回收或重大反转；",
		"- 不能凭大纲“开天眼”，一次性剧透或跳跃推进剧情。",
		"",
		"{{outline_content}}",
	}, "\n"), map[string]any{"outline_content": content})
}

func (h *CompatHandler) agenticVolumeBlueprint(novelID int64, chapterNumber int) string {
	row := h.agenticCurrentVolumeRow(novelID, chapterNumber)
	if len(row) == 0 {
		return ""
	}
	start := pickCompatInt(firstNonNil(row, "chapter_start", "chapterStart"), 0)
	end := pickCompatInt(firstNonNil(row, "chapter_end", "chapterEnd"), 0)
	chapterRange := "未设置"
	if start > 0 || end > 0 {
		if end > 0 {
			chapterRange = fmt.Sprintf("第%d-%d章", start, end)
		} else {
			chapterRange = fmt.Sprintf("第%d章起", start)
		}
	}
	blueprintLine := ""
	if outline := firstPayloadText(row, "content_outline", "contentOutline", "blueprint", "description"); outline != "" {
		blueprintLine = "当前单元：\n" + currentVolumeBlueprintWritingContext(outline, chapterNumber-start+1, chapterNumber) + "\n"
	}
	progressLine := ""
	if start > 0 {
		progressLine = fmt.Sprintf("当前位置：第%d章\n", chapterNumber)
	}
	return strings.TrimSpace(h.renderAgenticPrompt("agentic.chapter_writing.volume_blueprint", strings.Join([]string{
		"【本卷故事蓝图】",
		"中心围绕这一部分和后面给的【本章创作方向】。",
		"卷名：{{volume_title}}",
		"章节范围：{{chapter_range}}",
		"{{blueprint_line}}{{progress_line}}",
	}, "\n"), map[string]any{
		"volume_title":   valueOr(firstPayloadText(row, "title", "volume_title", "volumeTitle"), "未命名卷"),
		"chapter_range":  chapterRange,
		"blueprint_line": blueprintLine,
		"progress_line":  progressLine,
	}))
}

var regexpVolumeUnitSection = regexp.MustCompile(`(?m)^##\s*(?:[一二三四五六七八九十\d]+[、.：:\s]*)?(?:本卷|卷内)?单元(?:剧情|规划)`)
var regexpVolumeUnitRange = regexp.MustCompile(`(?m)^###\s*单元\s*(?:\d+|[一二三四五六七八九十]+)[^\n]*?[（(]\s*第?\s*(\d+)\s*[-~至到]\s*(\d+)\s*章?\s*[）)]`)

// currentVolumeBlueprintWritingContext passes only the active unit to prose
// generation, avoiding the unrelated units and long story summary.
func currentVolumeBlueprintWritingContext(blueprint string, chapterInVolume, globalChapter int) string {
	blueprint = strings.TrimSpace(blueprint)
	if blueprint == "" {
		return ""
	}
	var units string
	if loc := regexpVolumeUnitSection.FindStringIndex(blueprint); loc != nil {
		units = blueprint[loc[0]:]
		headerEnd := loc[1] - loc[0]
		if headerEnd < len(units) {
			contentAfterHeader := units[headerEnd:]
			if next := strings.Index(contentAfterHeader, "\n## "); next >= 0 {
				units = units[:headerEnd+next]
			}
		}
	} else {
		// Fallback: search the whole blueprint in case units are formatted without a standard section header
		units = blueprint
	}
	matches := regexpVolumeUnitRange.FindAllStringSubmatchIndex(units, -1)
	for index, match := range matches {
		if len(match) < 6 {
			continue
		}
		start, _ := strconv.Atoi(units[match[2]:match[3]])
		end, _ := strconv.Atoi(units[match[4]:match[5]])
		inVolumeRange := chapterInVolume >= start && chapterInVolume <= end
		inGlobalRange := globalChapter >= start && globalChapter <= end
		if !inVolumeRange && !inGlobalRange {
			continue
		}
		sectionEnd := len(units)
		if index+1 < len(matches) {
			sectionEnd = matches[index+1][0]
		}
		return strings.TrimSpace(units[match[0]:sectionEnd])
	}
	return truncateFoundationContext(units, 4200)
}

func (h *CompatHandler) agenticCurrentVolumeRow(novelID int64, chapterNumber int) map[string]any {
	row := map[string]any{}
	if !h.services.Schema.TableExists("novel_volumes") {
		return row
	}
	if h.services.Schema.ColumnExists("novel_volumes", "chapter_start") && h.services.Schema.ColumnExists("novel_volumes", "chapter_end") {
		_ = h.services.DB.Raw(`
			SELECT *
			FROM novel_volumes
			WHERE novel_id = ? AND COALESCE(chapter_start, 0) <= ? AND (COALESCE(chapter_end, 0) = 0 OR chapter_end >= ?)
			ORDER BY volume_number ASC, id ASC
			LIMIT 1
		`, novelID, chapterNumber, chapterNumber).Scan(&row).Error
	}
	if len(row) > 0 {
		return row
	}
	if h.services.Schema.ColumnExists("novel_volumes", "chapter_start") {
		_ = h.services.DB.Raw(`
			SELECT *
			FROM novel_volumes
			WHERE novel_id = ?
			ORDER BY ABS(COALESCE(chapter_start, 1) - ?), volume_number ASC, id ASC
			LIMIT 1
		`, novelID, chapterNumber).Scan(&row).Error
	} else {
		_ = h.services.DB.Raw(`
			SELECT *
			FROM novel_volumes
			WHERE novel_id = ?
			ORDER BY volume_number ASC, id ASC
			LIMIT 1
		`, novelID).Scan(&row).Error
	}
	return row
}

func (h *CompatHandler) agenticVolumeCharacterProfiles(novelID int64, chapterNumber int, currentOutline string) string {
	if !h.services.Schema.TableExists("volume_character_profiles") {
		return ""
	}
	rows := make([]map[string]any, 0)
	volume := h.agenticCurrentVolumeRow(novelID, chapterNumber)
	if volumeID := pickCompatInt64(firstNonNil(volume, "id", "volume_id", "volumeId"), 0); volumeID > 0 && h.services.Schema.ColumnExists("volume_character_profiles", "volume_id") {
		_ = h.services.DB.Raw(`
			SELECT *
			FROM volume_character_profiles
			WHERE volume_id = ?
			ORDER BY id ASC
			LIMIT 200
		`, volumeID).Scan(&rows).Error
	}
	if len(rows) == 0 {
		return ""
	}
	normalizedOutline := strings.ReplaceAll(strings.TrimSpace(currentOutline), " ", "")
	filtered := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		name := firstPayloadText(row, "character_name", "characterName", "name")
		if name == "" {
			continue
		}
		if normalizedOutline == "" || strings.Contains(normalizedOutline, strings.ReplaceAll(name, " ", "")) {
			filtered = append(filtered, row)
		}
	}
	if len(filtered) == 0 {
		return ""
	}
	lines := []string{
		"【本卷人设卡】",
		"以下内容是当前卷阶段的人设约束，写作本章时优先遵守，确保角色状态、动机和关系一致。",
		"- 优先遵守当前卷的人设状态，不要把角色写回前期旧状态。",
		"- 角色行为必须同时符合其当前人设、核心动机、立场关系、未完成目标与行为底线。",
		"- 若要制造反差，必须先给出足够铺垫，不能无因失真。",
		"",
	}
	for _, row := range filtered {
		name := firstPayloadText(row, "character_name", "characterName", "name")
		lines = append(lines, name)
		appendAgenticProfileLine := func(label string, keys ...string) {
			if value := firstPayloadText(row, keys...); value != "" {
				lines = append(lines, "- "+label+"："+value)
			}
		}
		appendAgenticProfileLine("当前人设", "current_persona", "currentPersona", "profile_content", "profileContent")
		appendAgenticProfileLine("核心动机", "core_motivation", "coreMotivation")
		appendAgenticProfileLine("立场关系", "stance_relationships", "stanceRelationships", "relationship_matrix", "relationshipMatrix")
		appendAgenticProfileLine("未完成目标", "unfinished_goals", "unfinishedGoals")
		appendAgenticProfileLine("行为底线", "behavior_bottom_line", "behaviorBottomLine")
		lines = append(lines, "")
	}
	if len(lines) == 1 {
		return ""
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func (h *CompatHandler) agenticRecentChapterMessages(novelID int64, chapterNumber int) []string {
	if !h.services.Schema.TableExists("chapters") {
		return nil
	}
	summaryExpr := "'' AS summary"
	if h.services.Schema.ColumnExists("chapters", "summary") {
		summaryExpr = "COALESCE(summary, '') AS summary"
	}
	rows := make([]map[string]any, 0)
	_ = h.services.DB.Raw(`
		SELECT id, COALESCE(chapter_number, 0) AS chapter_number, COALESCE(title, '') AS title, `+summaryExpr+`, COALESCE(content, '') AS content
		FROM chapters
		WHERE novel_id = ? AND chapter_number < ? AND COALESCE(content, '') <> ''
		ORDER BY chapter_number DESC, id DESC
		LIMIT 1
	`, novelID, chapterNumber).Scan(&rows).Error
	result := make([]string, 0, len(rows)+1)
	for i := len(rows) - 1; i >= 0; i-- {
		row := rows[i]
		number := pickCompatInt(row["chapter_number"], 0)
		title := firstPayloadText(row, "title")
		content := firstPayloadText(row, "content")
		if content == "" {
			continue
		}
		var b strings.Builder
		b.WriteString(fmt.Sprintf("上一章剧情回顾【第%d章完整内容】\n\n", number))
		if title != "" {
			b.WriteString("标题：" + title)
			b.WriteString("\n\n")
		}
		b.WriteString(content)
		result = append(result, b.String())
	}
	return result
}

func (h *CompatHandler) agenticRecentSummaries(novelID int64, chapterNumber int) string {
	if novelID <= 0 || chapterNumber <= 1 {
		return ""
	}
	rows := make([]map[string]any, 0)
	if h.services.Schema.TableExists("chapter_summaries") {
		_ = h.services.DB.Raw(`
			SELECT COALESCE(chapter_number, 0) AS chapter_number, COALESCE(summary, '') AS summary
			FROM chapter_summaries
			WHERE novel_id = ? AND chapter_number < ? AND COALESCE(summary, '') <> ''
			ORDER BY chapter_number DESC, id DESC
			LIMIT 15
		`, novelID, chapterNumber).Scan(&rows).Error
	}
	if len(rows) == 0 && h.services.Schema.TableExists("chapters") && h.services.Schema.ColumnExists("chapters", "summary") {
		_ = h.services.DB.Raw(`
			SELECT COALESCE(chapter_number, 0) AS chapter_number, COALESCE(summary, '') AS summary
			FROM chapters
			WHERE novel_id = ? AND chapter_number < ? AND COALESCE(summary, '') <> ''
			ORDER BY chapter_number DESC, id DESC
			LIMIT 15
		`, novelID, chapterNumber).Scan(&rows).Error
	}
	if len(rows) == 0 {
		return ""
	}
	lines := []string{"【以往章节剧情回顾】（按时间正序）"}
	for i := len(rows) - 1; i >= 0; i-- {
		row := rows[i]
		if summary := strings.TrimSpace(firstPayloadText(row, "summary")); summary != "" {
			lines = append(lines, fmt.Sprintf("- 第%d章：%s", pickCompatInt(row["chapter_number"], 0), summary))
		}
	}
	if len(lines) == 1 {
		return ""
	}
	return strings.Join(lines, "\n")
}

func (h *CompatHandler) agenticWorldAndCharacters(novelID int64, chapterNumber int) string {
	rows := make([]map[string]any, 0)
	switch {
	case h.services.Schema.TableExists("graph_character_profile"):
		_ = h.services.DB.Raw(`
			SELECT *
			FROM graph_character_profile
			WHERE novel_id = ?
			ORDER BY COALESCE(importance, 0) DESC, id ASC
			LIMIT 200
		`, novelID).Scan(&rows).Error
	case h.services.Schema.TableExists("novel_character_profiles"):
		_ = h.services.DB.Raw(`
			SELECT *
			FROM novel_character_profiles
			WHERE novel_id = ?
			ORDER BY COALESCE(importance_score, 0) DESC, id ASC
			LIMIT 200
		`, novelID).Scan(&rows).Error
	case h.services.Schema.TableExists("characters"):
		_ = h.services.DB.Raw(`
			SELECT *
			FROM characters
			WHERE novel_id = ?
			ORDER BY id ASC
			LIMIT 200
		`, novelID).Scan(&rows).Error
	}
	if len(rows) == 0 {
		_ = chapterNumber
		return ""
	}
	lines := []string{
		"【角色信息】",
		"",
		"提示：下面是当前图谱中已建档的核心人物。",
		"- 当需要使用这些人物时，请优先复用这里给出的【姓名】和【身份】，不要为同一人物另起新名；",
		"- 你可以根据本章剧情需要，从中选择少量关键角色登场，不必全部使用；",
		"- 若需要引入全新、未来会长期出现的角色，可以自行创造新名字，并在后续章节保持一致。",
		"",
		"## 关键角色",
	}
	for _, row := range rows {
		name := firstPayloadText(row, "character_name", "characterName", "name")
		if name == "" {
			continue
		}
		line := "- " + name
		if role := firstPayloadText(row, "role_position", "rolePosition", "role", "identity", "type"); role != "" {
			line += "（" + role + "）"
		}
		if trait := firstPayloadText(row, "extreme_trait", "extremeTrait", "personality_traits", "personalityTraits", "trait"); trait != "" {
			line += " | 核心特质：" + summarizeCompatText(trait, 160)
		}
		lines = append(lines, line)
	}
	if len(lines) <= 8 {
		return ""
	}
	return strings.Join(lines, "\n")
}

func (h *CompatHandler) agenticCharacterMindmap(novelID int64) string {
	characters := make([]map[string]any, 0)
	if h.services.Schema.TableExists("graph_character_state") {
		_ = h.services.DB.Raw(`
			SELECT *
			FROM graph_character_state
			WHERE novel_id = ?
			ORDER BY COALESCE(last_updated_chapter, 0) DESC, id ASC
			LIMIT 200
		`, novelID).Scan(&characters).Error
	}
	if len(characters) == 0 {
		return ""
	}
	relationships := make([]map[string]any, 0)
	if h.services.Schema.TableExists("graph_relationship_state") {
		_ = h.services.DB.Raw(`
			SELECT *
			FROM graph_relationship_state
			WHERE novel_id = ?
			ORDER BY COALESCE(strength, 0) DESC, id ASC
			LIMIT 80
		`, novelID).Scan(&relationships).Error
	}
	lines := []string{
		"【人物关系导图】",
		"",
		"这里列出当前小说中已经登场过的角色名单及其关系网络，用于保持人名一致；本章未必全部出场，但不要给已有角色改名。已死亡角色禁止以活人身份登场。",
		"",
	}
	for _, row := range characters {
		name := firstPayloadText(row, "character_name", "characterName", "name")
		if name == "" {
			continue
		}
		line := "- " + name + "\n  · 状态："
		aliveText := strings.ToLower(asString(firstNonNil(row, "alive")))
		if aliveText == "0" || aliveText == "false" {
			line += "已死亡"
		} else if status := firstPayloadText(row, "status", "social_status", "socialStatus"); status != "" {
			line += status
		} else {
			line += "存活"
		}
		if location := firstPayloadText(row, "location"); location != "" {
			line += " | 位置：" + location
		}
		if realm := firstPayloadText(row, "realm"); realm != "" {
			line += " | 阶段：" + realm
		}
		lines = append(lines, line)
		if strings.Join(lines, "\n") != "" && len([]rune(strings.Join(lines, "\n"))) > 10000 {
			lines = append(lines, "...\n（角色列表已截断，后续多为边缘角色，可按需忽略）")
			break
		}
	}
	if len(relationships) > 0 {
		lines = append(lines, "", "【人物关系连线】")
		for _, row := range relationships {
			a := firstPayloadText(row, "character_a", "characterA", "a")
			b := firstPayloadText(row, "character_b", "characterB", "b")
			if a == "" || b == "" {
				continue
			}
			relation := firstPayloadText(row, "description", "type")
			if relation != "" {
				relation = summarizeCompatText(relation, 40)
				lines = append(lines, "- "+a+" —"+relation+"→ "+b)
			} else {
				lines = append(lines, "- "+a+" → "+b)
			}
		}
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func (h *CompatHandler) agenticGraphContext(novelID int64, chapterNumber int) string {
	foreshadows := make([]map[string]any, 0)
	if h.services.Schema.TableExists("graph_foreshadowing") {
		_ = h.services.DB.Raw(`
			SELECT *
			FROM graph_foreshadowing
			WHERE novel_id = ? AND (status IS NULL OR UPPER(status) NOT IN ('RESOLVED', 'CLOSED'))
			ORDER BY COALESCE(planned_reveal_chapter, 999999) ASC, id DESC
			LIMIT 5
		`, novelID).Scan(&foreshadows).Error
	} else if h.services.Schema.TableExists("novel_foreshadowing") {
		_ = h.services.DB.Raw(`
			SELECT *
			FROM novel_foreshadowing
			WHERE novel_id = ? AND (status IS NULL OR UPPER(status) NOT IN ('RESOLVED', 'CLOSED'))
			ORDER BY COALESCE(planted_chapter, 0) DESC, id DESC
			LIMIT 5
		`, novelID).Scan(&foreshadows).Error
	}
	if len(foreshadows) == 0 {
		return ""
	}
	lines := []string{
		"【待回收伏笔】",
	}
	for _, row := range foreshadows {
		content := firstPayloadText(row, "content", "context_info", "contextInfo", "description")
		if content == "" {
			continue
		}
		line := "- " + summarizeCompatText(content, 260)
		if planted := pickCompatInt(firstNonNil(row, "introduced_chapter", "introducedChapter", "planted_chapter", "plantedChapter"), 0); planted > 0 {
			line += fmt.Sprintf("（埋于第%d章）", planted)
		}
		lines = append(lines, line)
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func (h *CompatHandler) hasAgenticChapterOutline(novelID int64, chapterNumber int) bool {
	return len(h.agenticChapterOutlineRow(novelID, chapterNumber)) > 0
}

func (h *CompatHandler) agenticCurrentChapterOutline(novelID int64, chapterNumber int) string {
	current := h.agenticChapterOutlineRow(novelID, chapterNumber)
	if len(current) == 0 {
		return ""
	}
	outline := strings.Join([]string{
		"【当前章节细纲（优先遵守）】",
		h.formatAgenticChapterOutline(current),
	}, "\n")
	return h.renderAgenticPrompt("agentic.chapter_writing.chapter_outline", strings.Join([]string{
		"{{current_chapter_outline}}",
		"",
		"【写作规则】",
		"优先遵守这份当前章节细纲。可以补充场景、动作、对话和节奏，但不要替换掉细纲原定的主事件，也不要改动细纲已明确的顺序、目标、基调和伏笔安排。",
	}, "\n"), map[string]any{"current_chapter_outline": outline})
}

func (h *CompatHandler) agenticChapterOutlineRow(novelID int64, chapterNumber int) map[string]any {
	row := map[string]any{}
	if novelID <= 0 || chapterNumber <= 0 || !h.services.Schema.TableExists("volume_chapter_outlines") || !h.services.Schema.TableExists("novel_volumes") {
		return row
	}
	column := "global_chapter_number"
	if !h.services.Schema.ColumnExists("volume_chapter_outlines", column) {
		column = "chapter_in_volume"
	}
	_ = h.services.DB.Raw(`
		SELECT o.*
		FROM volume_chapter_outlines o
		INNER JOIN novel_volumes v ON v.id = o.volume_id AND v.novel_id = o.novel_id
		WHERE o.novel_id = ? AND o.`+column+` = ?
		LIMIT 1
	`, novelID, chapterNumber).Scan(&row).Error
	return row
}

func (h *CompatHandler) formatAgenticChapterOutline(row map[string]any) string {
	lines := make([]string, 0, 8)
	if number := pickCompatInt(firstNonNil(row, "global_chapter_number", "globalChapterNumber", "chapter_in_volume", "chapterInVolume"), 0); number > 0 {
		lines = append(lines, fmt.Sprintf("章节：第%d章", number))
	}
	if direction := agenticOutlineDirection(row); direction != "" {
		lines = append(lines, "核心细纲：\n"+direction)
	}
	if tone := firstPayloadText(row, "emotional_tone", "emotionalTone"); tone != "" {
		lines = append(lines, "情感基调："+tone)
	}
	if subplot := firstPayloadText(row, "subplot"); subplot != "" {
		lines = append(lines, "支线/人物刻画："+subplot)
	}
	if action := firstPayloadText(row, "foreshadow_action", "foreshadowAction"); action != "" && action != "NONE" {
		lines = append(lines, "伏笔操作："+action)
	}
	if detail := agenticStructuredFieldText(firstPayloadText(row, "foreshadow_detail", "foreshadowDetail")); detail != "" && detail != "null" {
		lines = append(lines, "伏笔细节：\n"+detail)
	}
	if antagonism := agenticStructuredFieldText(firstPayloadText(row, "antagonism")); antagonism != "" {
		lines = append(lines, "对手/阻力与赌注：\n"+antagonism)
	}
	return strings.Join(lines, "\n")
}

func agenticOutlineDirection(row map[string]any) string {
	if text := agenticStructuredFieldText(firstPayloadText(row, "key_plot_points", "keyPlotPoints")); text != "" {
		return text
	}
	return firstPayloadText(row, "direction")
}

func agenticStructuredFieldText(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	var parsed any
	if json.Unmarshal([]byte(raw), &parsed) != nil {
		return raw
	}
	switch typed := parsed.(type) {
	case []any:
		lines := make([]string, 0, len(typed))
		for _, item := range typed {
			text := strings.TrimSpace(asString(item))
			if text != "" {
				lines = append(lines, text)
			}
		}
		return strings.Join(lines, "\n")
	case string:
		return strings.TrimSpace(typed)
	case map[string]any:
		data, _ := json.MarshalIndent(typed, "", "  ")
		return string(data)
	default:
		return raw
	}
}

func (h *CompatHandler) agenticReferenceContents(novelID int64, payload map[string]any) string {
	if novelID <= 0 {
		return ""
	}
	items := make([]string, 0)
	appendItem := func(label, content string) {
		content = strings.TrimSpace(content)
		if content == "" || len(items) >= 20 {
			return
		}
		items = append(items, fmt.Sprintf("%d. %s\n%s", len(items)+1, label, summarizeCompatText(content, 3000)))
	}

	// Selected resources are identified by ID only. Every lookup includes the
	// current novel ID, so a request cannot attach another novel's material.
	if h.services.Schema.TableExists("reference_files") {
		for _, rawID := range parseIDArray(payload["referenceFileIds"]) {
			id := pickCompatInt64(rawID, 0)
			if id <= 0 {
				continue
			}
			row := map[string]any{}
			_ = h.services.DB.Raw(`
				SELECT file_name, COALESCE(file_content, '') AS file_content
				FROM reference_files
				WHERE id = ? AND novel_id = ?
				LIMIT 1
			`, id, novelID).Scan(&row).Error
			appendItem("参考文件："+firstPayloadText(row, "file_name", "fileName"), firstPayloadText(row, "file_content", "fileContent"))
		}
	}

	if table := h.novelDocumentTable(); table != "" {
		for _, rawID := range parseIDArray(payload["linkedDocumentIds"]) {
			id := pickCompatInt64(rawID, 0)
			if id <= 0 {
				continue
			}
			row := map[string]any{}
			_ = h.services.DB.Raw(`
				SELECT title, COALESCE(content, '') AS content
				FROM `+table+`
				WHERE id = ? AND novel_id = ?
				LIMIT 1
			`, id, novelID).Scan(&row).Error
			appendItem("关联文档："+firstPayloadText(row, "title"), firstPayloadText(row, "content"))
		}
	}

	// Support in-flight requests from older clients while all UI callers migrate
	// to ID-based context selection.
	if len(items) == 0 {
		refs := payloadMap(payload["referenceContents"])
		keys := make([]string, 0, len(refs))
		for key := range refs {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			appendItem(key, asString(refs[key]))
		}
	}
	if len(items) == 0 {
		return ""
	}
	return strings.TrimSpace(h.renderAgenticPrompt("agentic.chapter_writing.user_references", "【作者提供的关联素材】\n{{reference_items}}", map[string]any{
		"reference_items": strings.Join(items, "\n\n"),
	}))
}

func (h *CompatHandler) agenticWritingRequirements(novelID int64, chapterNumber int) string {
	chapterOutlineRule := ""
	if h.hasAgenticChapterOutline(novelID, chapterNumber) {
		chapterOutlineRule = "- 当前章节细纲优先，已经明确的事件顺序、目标、基调和伏笔安排不要改写。\n"
	}
	return h.renderAgenticPrompt("agentic.chapter_writing.writing_requirements", "【正文创作要求】\n"+
		"- 直接输出小说正文，不要解释计划、提纲或创作思路。\n"+
		"- 严格承接现有上下文，保证人物状态、设定、时间线和因果关系一致。\n"+
		"- 用场景、动作、对白和必要心理活动推进，不要写成摘要或大纲复述。\n"+
		"{{chapter_outline_rule}}"+
		"- 结尾保留自然钩子，但不要为了制造钩子硬拗逻辑。", map[string]any{"chapter_outline_rule": chapterOutlineRule})
}

func (h *CompatHandler) agenticSystemPrompt(templateID int64) string {
	if content := templateContentByID(h.services, templateID); content != "" {
		return content
	}
	if managed := managedPromptContent(h.services, "agentic.chapter_writing.default"); managed != "" {
		return managed
	}
	return "你是一位专业的网文小说家AI助手。请根据章节细纲和上下文创作高质量小说正文。\n\n" +
		"【总原则】\n" +
		"- 严格遵守世界观、人物关系、已有剧情事实和时间线。\n" +
		"- 不写大纲、不解释创作思路，只输出正文。\n" +
		"- 保持人物语气、叙述视角和整体文风与上下文一致。\n" +
		"- 如上下文存在轻微不顺，可以在不改变剧情走向的前提下微调承接。"
}

func (h *CompatHandler) agenticSystemPromptEnvelope(prompt string) string {
	return h.renderAgenticPrompt("agentic.chapter_writing.system_prompt_envelope", "【正文创作要求】{{system_prompt}}", map[string]any{
		"system_prompt": strings.TrimSpace(prompt),
	})
}

func (h *CompatHandler) agenticTaskDescription(novelID int64, chapterNumber int, hasOutline bool) string {
	notice := ""
	if hasOutline {
		notice = "优先按照当前章节细纲展开正文，确保计划中的事件、基调和伏笔节奏真正落到文本里。\n"
	}
	_ = novelID
	return h.renderAgenticPrompt("agentic.chapter_writing.task_description.simple", "请开始创作第{{chapter_number}}章。\n{{chapter_outline_notice}}", map[string]any{
		"chapter_number":         chapterNumber,
		"chapter_outline_notice": notice,
	})
}

func (h *CompatHandler) agenticWordLimit(novel map[string]any) string {
	words := pickCompatInt(firstNonNil(novel, "words_per_chapter", "wordsPerChapter"), 2500)
	if words <= 0 {
		words = 2500
	}
	return h.renderAgenticPrompt("agentic.chapter_writing.word_count.simple", "【生成的小说字数范围】\n- 范围：{{target_words}} 字（可上下浮动约 200 字，建议不要超过 {{max_words}} 字）", map[string]any{
		"target_words": words,
		"max_words":    words + 200,
	})
}

func (h *CompatHandler) agenticUserAdjustment(userAdjustment string) string {
	return strings.TrimSpace(h.renderAgenticPrompt("agentic.chapter_writing.user_adjustment", "【作者本次特别构思 / 临时要求】\n{{user_adjustment}}\n", map[string]any{
		"user_adjustment": strings.TrimSpace(userAdjustment),
	}))
}

func (h *CompatHandler) outlineGenerateStream(c *gin.Context, payload map[string]any) {
	if payload == nil {
		payload = map[string]any{}
	}
	novelID := pickCompatInt64(payload["novelId"], 0)
	if novelID <= 0 {
		writeSSERaw(c, "error", "无效的小说ID格式: "+asString(payload["novelId"]))
		c.Writer.Flush()
		return
	}
	if !requireNovelOwner(c, h.services, novelID) {
		return
	}
	previousOutline := ""
	if isRefineRegeneration(payload) {
		if strings.TrimSpace(firstPayloadText(payload, "regenerationRequirement", "regeneration_requirement", "userRequirement", "requirement")) == "" {
			writeSSERaw(c, "error", "基于当前大纲调整时必须填写调整要求")
			c.Writer.Flush()
			return
		}
		previousOutline = fullOutlineContext(h.services.DB, novelID)
		if previousOutline == "" {
			writeSSERaw(c, "error", "没有可供调整的当前大纲")
			c.Writer.Flush()
			return
		}
	}
	// This internal value always overwrites any client-provided field. The
	// previous version is loaded by the backend and is never uploaded by UI.
	payload["_previousOutlineContext"] = previousOutline
	outline, err := h.initOutlineRecord(novelID, payload, middleware.CurrentUserID(c))
	if err != nil {
		writeSSERaw(c, "error", err.Error())
		c.Writer.Flush()
		return
	}
	outlineID := pickCompatInt64(outline["id"], 0)
	writeSSERaw(c, "meta", fmt.Sprintf(`{"outlineId":%d}`, outlineID))
	c.Writer.Flush()

	prompt := h.buildOutlineGenerationPrompt(novelID, payload)
	var accumulated strings.Builder
	_, err = h.services.AI.StreamWithConfig(c.Request.Context(), middleware.CurrentUserID(c), prompt, requestedModelDeep(payload), aiRequestConfig(payload), optionalInt(payload["maxTokens"]), optionalFloat(payload["temperature"]), "outline_generation_stream", func(chunk string) error {
		accumulated.WriteString(chunk)
		writeSSERaw(c, "chunk", chunk)
		c.Writer.Flush()
		if accumulated.Len() >= 600 && accumulated.Len()%600 < len(chunk)+8 {
			h.persistOutlineStreamSnapshot(novelID, outlineID, accumulated.String())
		}
		return nil
	})
	if err != nil {
		writeSSERaw(c, "error", err.Error())
		c.Writer.Flush()
		return
	}
	h.persistOutlineStreamSnapshot(novelID, outlineID, accumulated.String())
	_ = h.services.DB.Table("novel_outlines").Where("id = ?", outlineID).Updates(map[string]any{"status": "DRAFT", "updated_at": time.Now()}).Error
	writeSSERaw(c, "done", "completed")
	c.Writer.Flush()
}

func (h *CompatHandler) outlineOptimizeStream(c *gin.Context, payload map[string]any) {
	if payload == nil {
		payload = map[string]any{}
	}
	novelID := pickCompatInt64(payload["novelId"], 0)
	if novelID <= 0 {
		writeSSERaw(c, "error", "小说不存在")
		c.Writer.Flush()
		return
	}
	if !requireNovelOwner(c, h.services, novelID) {
		return
	}
	prompt := h.buildOutlineOptimizationPrompt(novelID, payload)
	var accumulated strings.Builder
	_, err := h.services.AI.StreamWithConfig(c.Request.Context(), middleware.CurrentUserID(c), prompt, requestedModelDeep(payload), aiRequestConfig(payload), optionalInt(payload["maxTokens"]), optionalFloat(payload["temperature"]), "outline_optimization", func(chunk string) error {
		accumulated.WriteString(chunk)
		writeSSERaw(c, "chunk", chunk)
		c.Writer.Flush()
		return nil
	})
	if err != nil {
		writeSSERaw(c, "error", err.Error())
		c.Writer.Flush()
		return
	}
	content := accumulated.String()
	h.persistOutlineByNovelID(novelID, content)
	writeSSERaw(c, "done", "completed")
	c.Writer.Flush()
}

func (h *CompatHandler) volumeOptimizeOutlineStream(c *gin.Context, payload map[string]any) {
	if payload == nil {
		payload = map[string]any{}
	}
	volumeID := paramInt64(c, "volumeId")
	if !requireVolumeOwner(c, h.services, volumeID) {
		return
	}
	messages := h.buildVolumeOutlineOptimizationMessages(volumeID, payload)
	var accumulated strings.Builder
	_, err := h.services.AI.StreamMessagesWithConfig(c.Request.Context(), middleware.CurrentUserID(c), messages, requestedModelDeep(payload), aiRequestConfig(payload), optionalInt(payload["maxTokens"]), optionalFloat(payload["temperature"]), "volume_outline_optimization", func(chunk string) error {
		accumulated.WriteString(chunk)
		writeSSEDataRaw(c, chunk)
		c.Writer.Flush()
		return nil
	})
	if err != nil {
		writeSSERaw(c, "error", err.Error())
		c.Writer.Flush()
		return
	}
	content := accumulated.String()
	if volumeID > 0 && strings.TrimSpace(content) != "" && h.services.Schema.TableExists("novel_volumes") {
		_ = h.services.DB.Table("novel_volumes").Where("id = ?", volumeID).Updates(map[string]any{"content_outline": content, "updated_at": time.Now()}).Error
	}
	writeSSERaw(c, "done", "completed")
	c.Writer.Flush()
}

func (h *CompatHandler) AIHistoryList(c *gin.Context) {
	novelID := paramInt64(c, "novelId")
	if !requireNovelOwner(c, h.services, novelID) {
		return
	}
	rows := make([]map[string]any, 0)
	if h.services.Schema.TableExists("ai_conversations") {
		if err := h.services.DB.Raw(`
			SELECT id, novel_id AS novelId, document_id AS documentId, generator_id AS generatorId,
			       assistant_message AS assistantMessage, COALESCE(word_count, 0) AS wordCount, created_at AS createdAt
			FROM ai_conversations
			WHERE novel_id = ?
			ORDER BY created_at DESC, id DESC
		`, novelID).Scan(&rows).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": err.Error()})
			return
		}
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": rows})
}

func (h *CompatHandler) AIHistoryDelete(c *gin.Context) {
	id := paramInt64(c, "id")
	userID := middleware.CurrentUserID(c)
	var ownedCount int64
	ownerWhere, ownerArgs := h.compatNovelOwnerWhere("n.", userID)
	if err := h.services.DB.Raw(`
		SELECT COUNT(*)
		FROM ai_conversations ac
		JOIN novels n ON n.id = ac.novel_id
		WHERE ac.id = ? AND `+ownerWhere, append([]any{id}, ownerArgs...)...).Scan(&ownedCount).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": err.Error()})
		return
	}
	if ownedCount == 0 {
		c.JSON(http.StatusForbidden, gin.H{"success": false, "message": "无权限删除该对话记录"})
		return
	}
	if err := h.services.DB.Exec(`DELETE FROM ai_conversations WHERE id = ?`, id).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "Conversation deleted successfully"})
}

func (h *CompatHandler) AIHistoryClear(c *gin.Context) {
	novelID := paramInt64(c, "novelId")
	if !h.ensureNovelOwner(c, novelID, middleware.CurrentUserID(c)) {
		return
	}
	if err := h.services.DB.Exec(`DELETE FROM ai_conversations WHERE novel_id = ?`, novelID).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "Conversation history cleared"})
}

func (h *CompatHandler) AgentSkillList(c *gin.Context) {
	rows := make([]map[string]any, 0)
	if h.services.Schema.TableExists("agent_skills") {
		where := "(COALESCE(is_system, 0) = 1 OR owner_user_id = ?)"
		args := []any{middleware.CurrentUserID(c)}
		if c.DefaultQuery("enabledOnly", "false") == "true" {
			where += " AND is_enabled = 1"
		}
		_ = h.services.DB.Raw(`
			SELECT id, name, slug, COALESCE(description, '') AS description, COALESCE(category, '') AS category,
			       LOWER(COALESCE(scope, 'user')) AS scope, owner_user_id AS ownerUserId, prompt_template_id AS promptTemplateId,
			       COALESCE(is_enabled, 1) AS enabled, COALESCE(is_manual_only, 0) AS manualOnly,
			       COALESCE(is_system, 0) AS system, COALESCE(usage_count, 0) AS usageCount,
			       COALESCE(trigger_keywords, '[]') AS triggerKeywords, COALESCE(tool_preferences, '[]') AS toolPreferences,
			       COALESCE(config_json, '{}') AS config, created_at AS createdAt, updated_at AS updatedAt
			FROM agent_skills
			WHERE `+where+`
			ORDER BY is_system DESC, usage_count DESC, id DESC
		`, args...).Scan(&rows).Error
		normalizeAgentSkillRows(rows)
	}
	resultSuccess(c, rows)
}

func (h *CompatHandler) AgentSkillGet(c *gin.Context) {
	row := map[string]any{}
	if h.services.Schema.TableExists("agent_skills") {
		_ = h.services.DB.Raw(`
			SELECT id, name, slug, COALESCE(description, '') AS description, COALESCE(category, '') AS category,
			       LOWER(COALESCE(scope, 'user')) AS scope, owner_user_id AS ownerUserId, prompt_template_id AS promptTemplateId,
			       COALESCE(is_enabled, 1) AS enabled, COALESCE(is_manual_only, 0) AS manualOnly,
			       COALESCE(is_system, 0) AS system, COALESCE(usage_count, 0) AS usageCount,
			       COALESCE(trigger_keywords, '[]') AS triggerKeywords, COALESCE(tool_preferences, '[]') AS toolPreferences,
		       COALESCE(config_json, '{}') AS config, created_at AS createdAt, updated_at AS updatedAt
			FROM agent_skills
			WHERE id = ? AND (COALESCE(is_system, 0) = 1 OR owner_user_id = ?)
		`, paramInt64(c, "id"), middleware.CurrentUserID(c)).Scan(&row).Error
	}
	if len(row) == 0 {
		resultError(c, "技能不存在")
		return
	}
	normalizeAgentSkillRow(row)
	resultSuccess(c, row)
}

func (h *CompatHandler) AgentSkillCreate(c *gin.Context) {
	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	now := time.Now()
	record := map[string]any{
		"name":               payload["name"],
		"slug":               valueOr(asString(payload["slug"]), strings.ToLower(strings.ReplaceAll(asString(payload["name"]), " ", "-"))),
		"description":        payload["description"],
		"category":           valueOr(asString(payload["category"]), "general"),
		"scope":              "user",
		"owner_user_id":      middleware.CurrentUserID(c),
		"prompt_template_id": payload["promptTemplateId"],
		"is_enabled":         boolValue(payload["enabled"], true),
		"is_manual_only":     boolValue(payload["manualOnly"], false),
		"is_system":          false,
		"usage_count":        0,
		"trigger_keywords":   jsonString(payload["triggerKeywords"], "[]"),
		"tool_preferences":   jsonString(payload["toolPreferences"], "[]"),
		"config_json":        jsonString(payload["config"], "{}"),
		"created_at":         now,
		"updated_at":         now,
	}
	if h.services.Schema.TableExists("agent_skills") {
		if err := h.services.DB.Table("agent_skills").Create(record).Error; err != nil {
			resultError(c, err.Error())
			return
		}
		var id int64
		_ = h.services.DB.Raw("SELECT LAST_INSERT_ID()").Scan(&id).Error
		c.Params = append(c.Params, gin.Param{Key: "id", Value: strconv.FormatInt(id, 10)})
		h.AgentSkillGet(c)
		return
	}
	resultSuccess(c, record)
}

func (h *CompatHandler) AgentSkillUpdate(c *gin.Context) {
	id := paramInt64(c, "id")
	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	updates := map[string]any{"updated_at": time.Now()}
	mapColumn(updates, payload, "name", "name")
	mapColumn(updates, payload, "slug", "slug")
	mapColumn(updates, payload, "description", "description")
	mapColumn(updates, payload, "category", "category")
	mapColumn(updates, payload, "promptTemplateId", "prompt_template_id")
	if _, ok := payload["enabled"]; ok {
		updates["is_enabled"] = boolValue(payload["enabled"], true)
	}
	if _, ok := payload["manualOnly"]; ok {
		updates["is_manual_only"] = boolValue(payload["manualOnly"], false)
	}
	if _, ok := payload["triggerKeywords"]; ok {
		updates["trigger_keywords"] = jsonString(payload["triggerKeywords"], "[]")
	}
	if _, ok := payload["toolPreferences"]; ok {
		updates["tool_preferences"] = jsonString(payload["toolPreferences"], "[]")
	}
	if _, ok := payload["config"]; ok {
		updates["config_json"] = jsonString(payload["config"], "{}")
	}
	result := h.services.DB.Table("agent_skills").Where("id = ? AND owner_user_id = ? AND COALESCE(is_system, 0) = 0", id, middleware.CurrentUserID(c)).Updates(updates)
	if result.Error != nil {
		resultError(c, result.Error.Error())
		return
	}
	if result.RowsAffected == 0 {
		resultError(c, "技能不存在或无权修改")
		return
	}
	h.AgentSkillGet(c)
}

func (h *CompatHandler) AgentSkillDelete(c *gin.Context) {
	result := h.services.DB.Table("agent_skills").Where("id = ? AND owner_user_id = ? AND COALESCE(is_system, 0) = 0", paramInt64(c, "id"), middleware.CurrentUserID(c)).Delete(nil)
	if result.Error != nil {
		resultError(c, result.Error.Error())
		return
	}
	if result.RowsAffected == 0 {
		resultError(c, "技能不存在或无权删除")
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": http.StatusOK, "message": "删除成功", "data": "ok"})
}

func (h *CompatHandler) AgentSkillDraft(c *gin.Context) {
	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	name := valueOr(asString(payload["idea"]), "新技能草稿")
	resultSuccess(c, gin.H{
		"id":              0,
		"name":            name,
		"slug":            fmt.Sprintf("draft-%d", time.Now().Unix()),
		"description":     asString(payload["targetOutcome"]),
		"category":        valueOr(asString(payload["preferredCategory"]), "general"),
		"scope":           "user",
		"enabled":         true,
		"manualOnly":      true,
		"system":          false,
		"usageCount":      0,
		"triggerKeywords": []string{},
		"toolPreferences": []string{},
		"config":          gin.H{},
		"createdAt":       time.Now(),
		"updatedAt":       time.Now(),
	})
}

func (h *CompatHandler) AgentRunList(c *gin.Context) {
	novelID, _ := strconv.ParseInt(c.Query("novelId"), 10, 64)
	limit := queryInt(c, "limit", 20)
	rows := make([]map[string]any, 0)
	if h.services.Schema.TableExists("agent_runs") {
		userColumn := h.agentRunUserColumn()
		_ = h.services.DB.Raw(`
			SELECT id, novel_id AS novelId, chapter_id AS chapterId, document_id AS documentId, mode, status,
			       title, user_request AS userRequest, COALESCE(selected_skill_ids, '') AS selectedSkillIds,
			       selected_model AS selectedModel, context_summary AS contextSummary, COALESCE(plan_json, '{}') AS plan,
			       result_summary AS resultSummary, current_step_key AS currentStepKey,
			       current_step_label AS currentStepLabel, current_phase AS currentPhase,
			       started_at AS startedAt, completed_at AS completedAt, last_heartbeat_at AS lastHeartbeatAt,
			       created_at AS createdAt, updated_at AS updatedAt
			FROM agent_runs
			WHERE novel_id = ? AND `+userColumn+` = ?
			ORDER BY id DESC
			LIMIT ?
		`, novelID, middleware.CurrentUserID(c), limit).Scan(&rows).Error
	}
	normalizeAgentRunRows(rows)
	resultSuccess(c, rows)
}

func (h *CompatHandler) AgentRunGet(c *gin.Context) {
	run := h.loadAgentRun(paramInt64(c, "id"))
	if len(run) == 0 {
		resultError(c, "Agent运行不存在")
		return
	}
	if !h.ownsAgentRun(run, middleware.CurrentUserID(c)) {
		resultError(c, "无权访问该运行记录")
		return
	}
	resultSuccess(c, run)
}

func (h *CompatHandler) AgentRunCreate(c *gin.Context) {
	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	now := time.Now()
	title := valueOr(asString(payload["title"]), buildAgentRunTitle(asString(payload["userRequest"])))
	plan := h.buildAgentRunPlan(title, payload)
	record := map[string]any{
		"novel_id":           pickCompatInt64(payload["novelId"], 0),
		"mode":               "agent",
		"status":             "queued",
		"title":              title,
		"user_request":       strings.TrimSpace(asString(payload["userRequest"])),
		"selected_skill_ids": agentRunSkillIDString(payload["selectedSkillIds"]),
		"selected_model":     strings.TrimSpace(asString(payload["selectedModel"])),
		"context_summary":    buildAgentRunContextSummary(payload),
		"plan_json":          jsonString(plan, "{}"),
		"current_phase":      "queued",
		"created_at":         now,
		"updated_at":         now,
	}
	if chapterID := pickCompatInt64(payload["chapterId"], 0); chapterID > 0 {
		record["chapter_id"] = chapterID
	}
	if documentID := pickCompatInt64(payload["documentId"], 0); documentID > 0 {
		record["document_id"] = documentID
	}
	if h.services.Schema.TableExists("agent_runs") {
		record[h.agentRunUserColumn()] = middleware.CurrentUserID(c)
		if err := h.services.DB.Table("agent_runs").Create(record).Error; err != nil {
			resultError(c, err.Error())
			return
		}
		var id int64
		_ = h.services.DB.Raw("SELECT LAST_INSERT_ID()").Scan(&id).Error
		c.Params = append(c.Params, gin.Param{Key: "id", Value: strconv.FormatInt(id, 10)})
		h.AgentRunGet(c)
		return
	}
	resultSuccess(c, record)
}

func (h *CompatHandler) AgentRunStart(c *gin.Context) {
	id := paramInt64(c, "id")
	userID := middleware.CurrentUserID(c)
	if err := h.startAgentRun(id, userID); err != nil {
		resultError(c, err.Error())
		return
	}
	go func() {
		_ = h.completeAgentRun(context.Background(), id, userID)
	}()
	h.AgentRunGet(c)
}

func (h *CompatHandler) AgentRunCancel(c *gin.Context) {
	id := paramInt64(c, "id")
	run := h.loadAgentRun(id)
	if len(run) == 0 {
		resultError(c, "Agent运行不存在")
		return
	}
	if !h.ownsAgentRun(run, middleware.CurrentUserID(c)) {
		resultError(c, "无权访问该运行记录")
		return
	}
	_ = h.services.DB.Table("agent_runs").Where("id = ?", id).Updates(map[string]any{"status": "cancelled", "completed_at": time.Now(), "updated_at": time.Now(), "current_phase": "Cancelled"}).Error
	h.AgentRunGet(c)
}

func (h *CompatHandler) AgentRunExecution(c *gin.Context) {
	id := paramInt64(c, "id")
	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	updates := map[string]any{"updated_at": time.Now()}
	mapColumn(updates, payload, "phase", "current_phase")
	mapColumn(updates, payload, "stepKey", "current_step_key")
	mapColumn(updates, payload, "stepLabel", "current_step_label")
	mapColumn(updates, payload, "status", "status")
	mapColumn(updates, payload, "summary", "result_summary")
	updates["last_heartbeat_at"] = time.Now()
	if status := strings.ToLower(strings.TrimSpace(asString(payload["status"]))); status == "completed" || status == "failed" || status == "cancelled" {
		updates["completed_at"] = time.Now()
	}
	_ = h.services.DB.Table("agent_runs").Where("id = ?", id).Updates(updates).Error
	if events, ok := payload["events"].([]any); ok {
		for _, raw := range events {
			if item, ok := raw.(map[string]any); ok {
				h.appendAgentRunEvent(
					id,
					valueOr(asString(item["eventType"]), "timeline"),
					asString(item["stepKey"]),
					valueOr(asString(item["title"]), "事件"),
					asString(item["content"]),
					asString(item["status"]),
					item["payload"],
				)
			}
		}
	}
	if artifacts, ok := payload["artifacts"].([]any); ok {
		run := h.loadAgentRun(id)
		for _, raw := range artifacts {
			if item, ok := raw.(map[string]any); ok {
				h.insertAgentRunArtifact(
					run,
					valueOr(asString(item["artifactType"]), "note"),
					valueOr(asString(item["title"]), "Agent产物"),
					asString(item["summary"]),
					asString(item["content"]),
					item["metadata"],
				)
			}
		}
	}
	h.AgentRunGet(c)
}

func (h *CompatHandler) AgentRunEvents(c *gin.Context) {
	id := paramInt64(c, "id")
	run := h.loadAgentRun(id)
	if len(run) == 0 {
		response.Error(c, http.StatusNotFound, "Agent运行不存在")
		return
	}
	if !h.ownsAgentRun(run, middleware.CurrentUserID(c)) {
		response.Error(c, http.StatusForbidden, "无权访问该运行记录")
		return
	}
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	writeSSE(c, "run", run)
	c.Writer.Flush()
	latest := run
	unchangedTicks := 0
	ticker := time.NewTicker(650 * time.Millisecond)
	defer ticker.Stop()
	for !agentRunTerminal(asString(latest["status"])) {
		select {
		case <-c.Request.Context().Done():
			return
		case <-ticker.C:
			next := h.loadAgentRun(id)
			if len(next) == 0 {
				writeSSE(c, "error", gin.H{"message": "Agent运行不存在"})
				c.Writer.Flush()
				return
			}
			if agentRunChanged(latest, next) || unchangedTicks >= 6 {
				writeSSE(c, "run", next)
				unchangedTicks = 0
			} else {
				unchangedTicks++
				writeSSE(c, "keepalive", gin.H{"runId": id})
			}
			c.Writer.Flush()
			latest = next
		}
	}
	writeSSE(c, "done", latest)
	c.Writer.Flush()
}

func (h *CompatHandler) loadAgentRun(id int64) map[string]any {
	row := map[string]any{}
	if h.services.Schema.TableExists("agent_runs") {
		userColumn := h.agentRunUserColumn()
		_ = h.services.DB.Raw(`
			SELECT id, novel_id AS novelId, chapter_id AS chapterId, document_id AS documentId, `+userColumn+` AS initiatedByUserId, mode, status,
			       title, user_request AS userRequest, COALESCE(selected_skill_ids, '') AS selectedSkillIds,
			       selected_model AS selectedModel, context_summary AS contextSummary, COALESCE(plan_json, '{}') AS plan,
			       result_summary AS resultSummary, current_step_key AS currentStepKey,
			       current_step_label AS currentStepLabel, current_phase AS currentPhase,
			       started_at AS startedAt, completed_at AS completedAt, last_heartbeat_at AS lastHeartbeatAt,
			       created_at AS createdAt, updated_at AS updatedAt
			FROM agent_runs
			WHERE id = ?
		`, id).Scan(&row).Error
	}
	normalizeAgentRunRow(row)
	if len(row) == 0 {
		return row
	}
	row["events"] = h.loadAgentRunEvents(id)
	row["artifacts"] = h.loadAgentRunArtifacts(id)
	return row
}

func agentRunTerminal(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "completed", "failed", "cancelled":
		return true
	default:
		return false
	}
}

func agentRunChanged(previous, next map[string]any) bool {
	if len(previous) == 0 || len(next) == 0 {
		return true
	}
	keys := []string{"status", "currentPhase", "currentStepKey", "currentStepLabel", "resultSummary"}
	for _, key := range keys {
		if asString(previous[key]) != asString(next[key]) {
			return true
		}
	}
	if len(asSlice(previous["events"])) != len(asSlice(next["events"])) {
		return true
	}
	return len(asSlice(previous["artifacts"])) != len(asSlice(next["artifacts"]))
}

func asSlice(value any) []any {
	switch typed := value.(type) {
	case []any:
		return typed
	case []map[string]any:
		out := make([]any, 0, len(typed))
		for _, item := range typed {
			out = append(out, item)
		}
		return out
	default:
		return nil
	}
}

func (h *CompatHandler) startAgentRun(id, userID int64) error {
	if !h.services.Schema.TableExists("agent_runs") {
		return errors.New("Agent运行表未初始化")
	}
	run := h.loadAgentRun(id)
	if len(run) == 0 {
		return errors.New("Agent运行不存在")
	}
	if !h.ownsAgentRun(run, userID) {
		return errors.New("无权访问该运行记录")
	}
	status := strings.ToLower(asString(run["status"]))
	if status == "running" || status == "completed" || status == "failed" || status == "cancelled" {
		return nil
	}
	now := time.Now()
	if err := h.services.DB.Table("agent_runs").Where("id = ?", id).Updates(map[string]any{
		"status":             "running",
		"started_at":         now,
		"last_heartbeat_at":  now,
		"current_phase":      "responding",
		"current_step_key":   nil,
		"current_step_label": "正在回复",
		"updated_at":         now,
	}).Error; err != nil {
		return err
	}
	h.appendAgentRunEvent(id, "timeline", "agent_thinking", "Agent开始执行", "正在读取小说上下文并组织回复。", "running", gin.H{"runId": id})
	return nil
}

func (h *CompatHandler) completeAgentRun(ctx context.Context, id, userID int64) error {
	run := h.loadAgentRun(id)
	if len(run) == 0 {
		return errors.New("Agent运行不存在")
	}
	if !h.ownsAgentRun(run, userID) {
		return errors.New("无权访问该运行记录")
	}
	if strings.EqualFold(asString(run["status"]), "cancelled") {
		return nil
	}
	messages := []service.AIMessage{
		{Role: "system", Content: h.buildAgentSystemPrompt(run)},
		{Role: "user", Content: h.buildAgentInitialUserPrompt(run)},
	}
	var finalAnswer string
	var finalPayload map[string]any
	var lastResult service.AICallResult
	for turn := 1; turn <= 8; turn++ {
		if h.agentRunIsCancelled(id) {
			return nil
		}
		result, err := h.services.AI.CallMessages(ctx, userID, messages, asString(run["selectedModel"]), nil, nil, "agent_run")
		lastResult = result
		if err != nil {
			return h.failAgentRun(id, err)
		}
		directive := parseAgentDirective(result.Content)
		if strings.EqualFold(asString(directive["type"]), "final") {
			finalAnswer = firstPayloadText(directive, "answer", "content", "message", "artifactContent")
			finalPayload = directive
			break
		}
		toolName := strings.TrimSpace(firstPayloadText(directive, "tool", "action"))
		if !strings.EqualFold(asString(directive["type"]), "tool") || toolName == "" {
			finalAnswer = strings.TrimSpace(result.Content)
			finalPayload = directive
			break
		}
		args := parseJSONObject(directive["args"])
		h.appendAgentRunEvent(id, "tool", toolName, "调用工具："+agentToolDisplayName(toolName), summarizeCompatText(jsonString(args, "{}"), 500), "running", gin.H{"tool": toolName, "args": args})
		toolResult, toolErr := h.executeAgentTool(run, toolName, args)
		if toolErr != nil {
			toolResult = gin.H{"ok": false, "error": toolErr.Error()}
		}
		h.appendAgentRunEvent(id, "tool", toolName, "工具完成："+agentToolDisplayName(toolName), summarizeCompatText(jsonString(toolResult, "{}"), 500), "completed", gin.H{"tool": toolName})
		messages = append(messages,
			service.AIMessage{Role: "assistant", Content: result.Content},
			service.AIMessage{Role: "user", Content: "工具 `" + toolName + "` 的观察结果：\n" + summarizeCompatText(jsonString(toolResult, "{}"), 12000) + "\n\n请基于观察继续。信息足够时输出 final；否则继续选择一个最有价值的工具。"},
		)
	}
	if strings.TrimSpace(finalAnswer) == "" && finalPayload != nil {
		finalAnswer = firstPayloadText(finalPayload, "artifactContent", "answer", "content")
	}
	if strings.TrimSpace(finalAnswer) == "" {
		finalAnswer = "Agent 未返回可展示的回复内容"
	}
	finishedAt := time.Now()
	summary := summarizeCompatText(finalAnswer, 500)
	h.appendAgentRunEvent(id, "message", "agent_response", "Agent完成回复", summary, "completed", gin.H{
		"modelId":     lastResult.ModelID,
		"inputChars":  lastResult.InputChars,
		"outputChars": lastResult.OutputChars,
		"cost":        lastResult.Cost,
	})
	if boolFromAny(finalPayload["persistArtifact"]) {
		artifactType := valueOr(asString(finalPayload["artifactType"]), "analysis_report")
		artifactTitle := valueOr(asString(finalPayload["artifactTitle"]), valueOr(asString(run["title"]), "Agent产物"))
		artifactContent := valueOr(asString(finalPayload["artifactContent"]), finalAnswer)
		h.insertAgentRunArtifact(run, artifactType, artifactTitle, summary, artifactContent, gin.H{"source": "agent_loop"})
	}
	return h.services.DB.Table("agent_runs").Where("id = ?", id).Updates(map[string]any{
		"status":             "completed",
		"result_summary":     summary,
		"current_phase":      "completed",
		"current_step_key":   "agent_completed",
		"current_step_label": "已完成",
		"completed_at":       finishedAt,
		"last_heartbeat_at":  finishedAt,
		"updated_at":         finishedAt,
	}).Error
}

func (h *CompatHandler) executeAgentRun(c *gin.Context, id int64) error {
	if !h.services.Schema.TableExists("agent_runs") {
		return errors.New("Agent运行表未初始化")
	}
	run := h.loadAgentRun(id)
	if len(run) == 0 {
		return errors.New("Agent运行不存在")
	}
	userID := middleware.CurrentUserID(c)
	if !h.ownsAgentRun(run, userID) {
		return errors.New("无权访问该运行记录")
	}
	status := strings.ToLower(asString(run["status"]))
	if status == "running" || status == "completed" || status == "failed" || status == "cancelled" {
		return nil
	}
	now := time.Now()
	startUpdates := map[string]any{
		"status":             "running",
		"started_at":         now,
		"last_heartbeat_at":  now,
		"current_phase":      "responding",
		"current_step_key":   "agent_thinking",
		"current_step_label": "正在回复",
		"updated_at":         now,
	}
	if err := h.services.DB.Table("agent_runs").Where("id = ?", id).Updates(startUpdates).Error; err != nil {
		return err
	}
	h.appendAgentRunEvent(id, "timeline", "agent_thinking", "Agent开始执行", "正在读取小说上下文并组织回复。", "running", gin.H{"runId": id})

	prompt := h.buildAgentRunPrompt(run)
	result, err := h.services.AI.Call(c.Request.Context(), userID, prompt, asString(run["selectedModel"]), nil, nil, "agent_run")
	finishedAt := time.Now()
	if err != nil {
		message := err.Error()
		h.appendAgentRunEvent(id, "error", "agent_failed", "Agent执行失败", message, "failed", gin.H{"runId": id})
		_ = h.services.DB.Table("agent_runs").Where("id = ?", id).Updates(map[string]any{
			"status":             "failed",
			"result_summary":     message,
			"current_phase":      "failed",
			"current_step_key":   "agent_failed",
			"current_step_label": "执行失败",
			"completed_at":       finishedAt,
			"last_heartbeat_at":  finishedAt,
			"updated_at":         finishedAt,
		}).Error
		return err
	}

	content := strings.TrimSpace(result.Content)
	summary := summarizeCompatText(content, 500)
	h.appendAgentRunEvent(id, "message", "agent_response", "Agent完成回复", summary, "completed", gin.H{
		"modelId":     result.ModelID,
		"inputChars":  result.InputChars,
		"outputChars": result.OutputChars,
		"cost":        result.Cost,
	})
	h.insertAgentRunArtifact(run, "analysis_report", valueOr(asString(run["title"]), "Agent产物"), summary, content, gin.H{
		"modelId":     result.ModelID,
		"inputChars":  result.InputChars,
		"outputChars": result.OutputChars,
		"cost":        result.Cost,
	})
	if err := h.services.DB.Table("agent_runs").Where("id = ?", id).Updates(map[string]any{
		"status":             "completed",
		"result_summary":     summary,
		"current_phase":      "completed",
		"current_step_key":   "agent_completed",
		"current_step_label": "已完成",
		"completed_at":       finishedAt,
		"last_heartbeat_at":  finishedAt,
		"updated_at":         finishedAt,
	}).Error; err != nil {
		return err
	}
	return nil
}

func (h *CompatHandler) loadAgentRunEvents(id int64) []map[string]any {
	rows := make([]map[string]any, 0)
	if !h.services.Schema.TableExists("agent_run_events") {
		return rows
	}
	_ = h.services.DB.Raw(`
		SELECT id, event_type AS eventType, step_key AS stepKey, title, content, status,
		       COALESCE(payload_json, '{}') AS payload, created_at AS createdAt
		FROM agent_run_events
		WHERE run_id = ?
		ORDER BY created_at ASC, id ASC
	`, id).Scan(&rows).Error
	for _, row := range rows {
		row["payload"] = parseJSONObject(row["payload"])
	}
	return rows
}

func (h *CompatHandler) loadAgentRunArtifacts(id int64) []map[string]any {
	rows := make([]map[string]any, 0)
	if !h.services.Schema.TableExists("agent_run_artifacts") {
		return rows
	}
	_ = h.services.DB.Raw(`
		SELECT id, artifact_type AS artifactType, title, summary, content, folder_id AS folderId,
		       document_id AS documentId, COALESCE(metadata_json, '{}') AS metadata,
		       created_at AS createdAt, updated_at AS updatedAt
		FROM agent_run_artifacts
		WHERE run_id = ?
		ORDER BY created_at ASC, id ASC
	`, id).Scan(&rows).Error
	for _, row := range rows {
		row["metadata"] = parseJSONObject(row["metadata"])
	}
	return rows
}

func (h *CompatHandler) appendAgentRunEvent(runID int64, eventType, stepKey, title, content, status string, payload any) {
	if !h.services.Schema.TableExists("agent_run_events") {
		return
	}
	_ = h.services.DB.Table("agent_run_events").Create(map[string]any{
		"run_id":       runID,
		"event_type":   valueOr(eventType, "timeline"),
		"step_key":     strings.TrimSpace(stepKey),
		"title":        valueOr(title, "事件"),
		"content":      summarizeCompatText(content, 500),
		"status":       status,
		"payload_json": jsonString(payload, "{}"),
		"created_at":   time.Now(),
	}).Error
}

func (h *CompatHandler) insertAgentRunArtifact(run map[string]any, artifactType, title, summary, content string, metadata any) {
	if !h.services.Schema.TableExists("agent_run_artifacts") {
		return
	}
	now := time.Now()
	record := map[string]any{
		"run_id":        pickCompatInt64(run["id"], 0),
		"novel_id":      pickCompatInt64(run["novelId"], 0),
		"artifact_type": valueOr(artifactType, "note"),
		"title":         valueOr(title, "Agent产物"),
		"summary":       summarizeCompatText(summary, 500),
		"content":       summarizeCompatText(content, 800),
		"metadata_json": jsonString(metadata, "{}"),
		"created_at":    now,
		"updated_at":    now,
	}
	if documentID := pickCompatInt64(run["documentId"], 0); documentID > 0 {
		record["document_id"] = documentID
	}
	_ = h.services.DB.Table("agent_run_artifacts").Create(record).Error
}

func (h *CompatHandler) buildAgentRunPrompt(run map[string]any) string {
	parts := []string{
		"你是小说创作系统中的 Agent 写作助手。请严格基于可见上下文回答用户需求；如果上下文不足，明确说明需要补充的信息，不要编造未读取到的事实。",
		"任务标题：" + asString(run["title"]),
		"用户请求：\n" + asString(run["userRequest"]),
	}
	if contextSummary := strings.TrimSpace(asString(run["contextSummary"])); contextSummary != "" {
		parts = append(parts, "上下文摘要：\n"+contextSummary)
	}
	if plan := parseJSONObject(run["plan"]); len(plan) > 0 {
		parts = append(parts, "执行原则：\n"+jsonString(plan, "{}"))
	}
	if text := h.agentNovelContext(pickCompatInt64(run["novelId"], 0)); text != "" {
		parts = append(parts, text)
	}
	if text := h.agentChapterContext(pickCompatInt64(run["chapterId"], 0)); text != "" {
		parts = append(parts, text)
	}
	if text := h.agentDocumentContext(pickCompatInt64(run["documentId"], 0)); text != "" {
		parts = append(parts, text)
	}
	return strings.Join(parts, "\n\n")
}

func (h *CompatHandler) buildAgentSystemPrompt(run map[string]any) string {
	return "你是小说创作工作台里的交互式写作 Agent。按 Codex 的交互方式工作：判断用户请求是否需要工具；需要时每轮只调用一个最有价值的工具，拿到观察结果后再继续。\n\n" +
		"核心原则：\n" +
		"- 普通寒暄、确认、简单问题，直接回复，不要调用工具。\n" +
		"- 涉及小说正文、目录、文档、大纲、图谱、审稿、整理资料时，必须先用工具读取真实上下文，不要编造。\n" +
		"- 章节正文生成、续写、重写必须调用 generate_chapter 或 draft_chapter_revision；不要在 final 里自由输出完整章节替代专业链路。\n" +
		"- 写入辅助文档前优先使用 ensure_folder / create_or_update_document；高风险覆盖操作先 request_approval。\n" +
		"- 每次输出必须是 JSON，不能有 Markdown 代码块，不能有 JSON 之外的文字。\n\n" +
		"直接回复格式：{\"type\":\"final\",\"answer\":\"给用户看的自然回复\",\"persistArtifact\":false}\n" +
		"调用工具格式：{\"type\":\"tool\",\"tool\":\"工具名\",\"args\":{}}\n" +
		"保存长内容的最终格式：{\"type\":\"final\",\"answer\":\"给用户看的回复\",\"persistArtifact\":true,\"artifactType\":\"analysis_report|draft|plan|review_report|context_snapshot\",\"artifactTitle\":\"标题\",\"artifactContent\":\"完整内容\"}\n\n" +
		"可用工具：\n" + agentToolCatalogPrompt()
}

func (h *CompatHandler) buildAgentInitialUserPrompt(run map[string]any) string {
	return "用户任务：\n" + valueOr(asString(run["userRequest"]), asString(run["title"])) + "\n\n" +
		"运行信息：\n" +
		"- novelId: " + asString(run["novelId"]) + "\n" +
		"- chapterId: " + valueOr(asString(run["chapterId"]), "未选择") + "\n" +
		"- documentId: " + valueOr(asString(run["documentId"]), "未选择") + "\n" +
		"- selectedModel: " + valueOr(asString(run["selectedModel"]), "系统默认") + "\n" +
		"- linkedDocumentIds: " + jsonString(parseJSONObject(run["plan"])["linkedDocumentIds"], "[]") + "\n\n" +
		"当前可见上下文摘要：\n" + h.buildAgentRunPrompt(run) + "\n\n" +
		"请先判断是否需要工具。需要就只输出 tool JSON；不需要就输出 final JSON。"
}

func parseAgentDirective(content string) map[string]any {
	cleaned := strings.TrimSpace(content)
	cleaned = strings.TrimPrefix(cleaned, "```json")
	cleaned = strings.TrimPrefix(cleaned, "```")
	cleaned = strings.TrimSuffix(cleaned, "```")
	cleaned = strings.TrimSpace(cleaned)
	var parsed map[string]any
	if err := json.Unmarshal([]byte(cleaned), &parsed); err == nil && parsed != nil {
		return parsed
	}
	start := strings.Index(cleaned, "{")
	end := strings.LastIndex(cleaned, "}")
	if start >= 0 && end > start {
		if err := json.Unmarshal([]byte(cleaned[start:end+1]), &parsed); err == nil && parsed != nil {
			return parsed
		}
	}
	return map[string]any{"type": "final", "answer": cleaned}
}

func (h *CompatHandler) agentRunIsCancelled(id int64) bool {
	var status string
	_ = h.services.DB.Raw(`SELECT status FROM agent_runs WHERE id = ?`, id).Scan(&status).Error
	return strings.EqualFold(status, "cancelled")
}

func (h *CompatHandler) failAgentRun(id int64, err error) error {
	finishedAt := time.Now()
	message := err.Error()
	h.appendAgentRunEvent(id, "error", "agent_failed", "Agent执行失败", message, "failed", gin.H{"runId": id})
	_ = h.services.DB.Table("agent_runs").Where("id = ?", id).Updates(map[string]any{
		"status":             "failed",
		"result_summary":     message,
		"current_phase":      "failed",
		"current_step_key":   "agent_failed",
		"current_step_label": "执行失败",
		"completed_at":       finishedAt,
		"last_heartbeat_at":  finishedAt,
		"updated_at":         finishedAt,
	}).Error
	return err
}

func boolFromAny(value any) bool {
	switch typed := value.(type) {
	case bool:
		return typed
	case string:
		return strings.EqualFold(strings.TrimSpace(typed), "true")
	case float64:
		return typed != 0
	case int:
		return typed != 0
	default:
		return false
	}
}

func agentToolCatalogPrompt() string {
	tools := []struct {
		Name string
		Desc string
	}{
		{"inspect_workspace", "查看小说元信息、目录、章节、辅助文档和当前目标。"},
		{"read_current_target", "读取当前选中的章节或辅助文档全文。"},
		{"read_linked_documents", "读取本次运行关联的辅助文档。"},
		{"read_outline_context", "读取整书大纲、卷规划和附近章纲。"},
		{"read_recent_chapters", "读取当前章节之前或最近章节。"},
		{"read_graph_snapshot", "读取角色状态、关系状态和开放任务图谱。"},
		{"search_story_text", "搜索章节正文、章节标题和辅助文档。"},
		{"find_character_mentions", "定位角色或关键词在哪些章节出现。"},
		{"find_chapter_passages", "按关键词读取章节片段上下文。"},
		{"find_relationship_arc", "追踪多个角色共现和关系线索。"},
		{"read_project_rules", "读取本小说长期创作规则文件。"},
		{"ensure_project_rules", "创建或复用默认小说创作规则文件。"},
		{"ensure_folder", "创建或复用辅助文档文件夹。"},
		{"create_or_update_document", "创建或更新辅助文档。"},
		{"update_document_content", "更新已有辅助文档内容。"},
		{"create_review_report", "保存审稿报告到辅助文档。"},
		{"create_chapter_plan", "保存章节方案到辅助文档。"},
		{"draft_chapter_revision", "生成修订草稿并保存为辅助文档，不覆盖正文。"},
		{"request_approval", "高风险操作前请求用户确认。"},
		{"invoke_skill", "读取用户选择的 skill 配置。"},
		{"generate_chapter", "调用专业章节生成链路。"},
		{"derive_outline_from_chapter", "根据正文反推或更新章纲。"},
		{"extract_graph_from_chapters", "对章节执行图谱抽取。"},
		{"use_graph_tool", "调用图谱工具或查看可用图谱工具。"},
	}
	lines := make([]string, 0, len(tools))
	for _, tool := range tools {
		lines = append(lines, "- "+tool.Name+"："+tool.Desc+" 调用格式 {\"type\":\"tool\",\"tool\":\""+tool.Name+"\",\"args\":{...}}")
	}
	return strings.Join(lines, "\n")
}

func agentToolDisplayName(toolName string) string {
	names := map[string]string{
		"inspect_workspace":           "查看工作区",
		"read_current_target":         "读取当前内容",
		"read_linked_documents":       "读取关联文档",
		"read_outline_context":        "读取大纲上下文",
		"read_recent_chapters":        "读取近期章节",
		"read_graph_snapshot":         "读取图谱快照",
		"search_story_text":           "搜索小说内容",
		"find_character_mentions":     "定位角色出场",
		"find_chapter_passages":       "读取章节片段",
		"find_relationship_arc":       "追踪关系线",
		"read_project_rules":          "读取创作规则",
		"ensure_project_rules":        "准备创作规则",
		"ensure_folder":               "整理文件夹",
		"create_or_update_document":   "写入工作区文档",
		"update_document_content":     "更新工作区文档",
		"create_review_report":        "保存审稿报告",
		"create_chapter_plan":         "保存章节方案",
		"draft_chapter_revision":      "生成修订草稿",
		"request_approval":            "请求确认",
		"invoke_skill":                "调用 Skill",
		"generate_chapter":            "专业章节生成",
		"derive_outline_from_chapter": "正文反推章纲",
		"extract_graph_from_chapters": "抽取章节图谱",
		"use_graph_tool":              "调用图谱工具",
	}
	if value := names[toolName]; value != "" {
		return value
	}
	return toolName
}

func (h *CompatHandler) executeAgentTool(run map[string]any, toolName string, args map[string]any) (any, error) {
	switch toolName {
	case "inspect_workspace":
		return h.agentInspectWorkspace(run), nil
	case "read_current_target":
		return h.agentReadCurrentTarget(run), nil
	case "read_linked_documents":
		return h.agentReadLinkedDocuments(run), nil
	case "read_outline_context":
		return h.agentReadOutlineContext(run), nil
	case "read_recent_chapters":
		return h.agentReadRecentChapters(run, args), nil
	case "read_graph_snapshot":
		return h.agentReadGraphSnapshot(run, args), nil
	case "search_story_text":
		return h.agentSearchStoryText(run, args), nil
	case "find_character_mentions":
		return h.agentFindCharacterMentions(run, args), nil
	case "find_chapter_passages":
		return h.agentFindChapterPassages(run, args), nil
	case "find_relationship_arc":
		return h.agentFindRelationshipArc(run, args), nil
	case "read_project_rules":
		return h.agentReadProjectRules(run), nil
	case "ensure_project_rules":
		return h.agentEnsureProjectRules(run, args)
	case "ensure_folder":
		return h.agentEnsureFolder(run, args)
	case "create_or_update_document":
		return h.agentCreateOrUpdateDocument(run, args)
	case "update_document_content":
		return h.agentUpdateDocumentContent(run, args)
	case "create_review_report":
		args["folderName"] = valueOr(asString(args["folderName"]), "审稿报告")
		args["title"] = valueOr(asString(args["title"]), "Agent审稿报告")
		args["content"] = firstPayloadText(args, "report", "content")
		return h.agentCreateOrUpdateDocument(run, args)
	case "create_chapter_plan":
		args["folderName"] = valueOr(asString(args["folderName"]), "章节方案")
		args["title"] = valueOr(asString(args["title"]), "章节方案")
		return h.agentCreateOrUpdateDocument(run, args)
	case "draft_chapter_revision":
		return h.agentDraftChapterRevision(run, args)
	case "request_approval":
		return gin.H{"approvalRequired": true, "blocked": true, "action": args["action"], "reason": args["reason"], "saferAlternative": args["saferAlternative"], "instruction": "请用户确认后再执行高风险操作。"}, nil
	case "invoke_skill":
		return h.agentInvokeSkill(run, args), nil
	case "generate_chapter":
		return h.agentGenerateChapter(run, args)
	case "derive_outline_from_chapter":
		return h.agentDeriveOutlineFromChapter(run, args)
	case "extract_graph_from_chapters":
		return h.agentExtractGraphFromChapters(run, args), nil
	case "use_graph_tool":
		return h.agentUseGraphTool(run, args), nil
	default:
		return nil, fmt.Errorf("未知工具: %s", toolName)
	}
}

func (h *CompatHandler) agentNovelContext(novelID int64) string {
	if novelID <= 0 || !h.services.Schema.TableExists("novels") {
		return ""
	}
	row := map[string]any{}
	_ = h.services.DB.Raw(`
		SELECT title, description, genre, COALESCE(outline, '') AS outline
		FROM novels
		WHERE id = ?
	`, novelID).Scan(&row).Error
	if len(row) == 0 {
		return ""
	}
	return "小说上下文：\n标题：" + asString(row["title"]) + "\n类型：" + asString(row["genre"]) + "\n简介：" + asString(row["description"]) + "\n大纲：\n" + summarizeCompatText(asString(row["outline"]), 6000)
}

func (h *CompatHandler) agentChapterContext(chapterID int64) string {
	if chapterID <= 0 || !h.services.Schema.TableExists("chapters") {
		return ""
	}
	row := map[string]any{}
	_ = h.services.DB.Raw(`
		SELECT title, summary, content
		FROM chapters
		WHERE id = ?
	`, chapterID).Scan(&row).Error
	if len(row) == 0 {
		return ""
	}
	return "当前章节：\n标题：" + asString(row["title"]) + "\n摘要：" + asString(row["summary"]) + "\n正文节选：\n" + summarizeCompatText(asString(row["content"]), 8000)
}

func (h *CompatHandler) agentDocumentContext(documentID int64) string {
	table := h.novelDocumentTable()
	if documentID <= 0 || table == "" {
		return ""
	}
	row := map[string]any{}
	_ = h.services.DB.Raw(`
		SELECT title, content
		FROM `+table+`
		WHERE id = ?
	`, documentID).Scan(&row).Error
	if len(row) == 0 {
		return ""
	}
	return "工作区文档：\n标题：" + asString(row["title"]) + "\n内容节选：\n" + summarizeCompatText(asString(row["content"]), 8000)
}

func (h *CompatHandler) agentInspectWorkspace(run map[string]any) gin.H {
	novelID := pickCompatInt64(run["novelId"], 0)
	novel := map[string]any{}
	if h.services.Schema.TableExists("novels") {
		_ = h.services.DB.Raw(`SELECT id, title, genre, description, word_count AS wordCount, chapter_count AS chapterCount FROM novels WHERE id = ?`, novelID).Scan(&novel).Error
	}
	folders, _ := h.services.Folder.ListByNovel(novelID)
	documents := h.agentDocumentsByNovel(novelID, false)
	chapters := make([]map[string]any, 0)
	if h.services.Schema.TableExists("chapters") {
		_ = h.services.DB.Raw(`SELECT id, chapter_number AS number, title, status, word_count AS wordCount, summary FROM chapters WHERE novel_id = ? ORDER BY chapter_number ASC, id ASC`, novelID).Scan(&chapters).Error
	}
	return gin.H{"novel": novel, "currentTarget": gin.H{"chapterId": run["chapterId"], "documentId": run["documentId"]}, "folders": folders, "documents": documents, "chapters": chapters, "linkedDocumentIds": parseJSONObject(run["plan"])["linkedDocumentIds"]}
}

func (h *CompatHandler) agentReadCurrentTarget(run map[string]any) gin.H {
	if chapterID := pickCompatInt64(run["chapterId"], 0); chapterID > 0 {
		row := map[string]any{}
		_ = h.services.DB.Raw(`SELECT id, chapter_number AS number, title, summary, content FROM chapters WHERE id = ?`, chapterID).Scan(&row).Error
		if len(row) == 0 {
			return gin.H{"error": "章节不存在"}
		}
		row["type"] = "chapter"
		row["content"] = summarizeCompatText(asString(row["content"]), 16000)
		return row
	}
	if documentID := pickCompatInt64(run["documentId"], 0); documentID > 0 {
		table := h.novelDocumentTable()
		row := map[string]any{}
		_ = h.services.DB.Raw(`SELECT id, title, content FROM `+table+` WHERE id = ?`, documentID).Scan(&row).Error
		if len(row) == 0 {
			return gin.H{"error": "文档不存在"}
		}
		row["type"] = "document"
		row["content"] = summarizeCompatText(asString(row["content"]), 16000)
		return row
	}
	return gin.H{"error": "没有选中的章节或文档"}
}

func (h *CompatHandler) agentReadLinkedDocuments(run map[string]any) gin.H {
	ids := parseIDArray(parseJSONObject(run["plan"])["linkedDocumentIds"])
	table := h.novelDocumentTable()
	docs := make([]map[string]any, 0, len(ids))
	for _, id := range ids {
		row := map[string]any{}
		_ = h.services.DB.Raw(`SELECT id, title, content FROM `+table+` WHERE id = ? AND novel_id = ?`, id, pickCompatInt64(run["novelId"], 0)).Scan(&row).Error
		if len(row) > 0 {
			row["content"] = summarizeCompatText(asString(row["content"]), 12000)
			docs = append(docs, row)
		}
	}
	return gin.H{"documents": docs}
}

func (h *CompatHandler) agentReadOutlineContext(run map[string]any) gin.H {
	novelID := pickCompatInt64(run["novelId"], 0)
	chapterNumber := h.agentCurrentChapterNumber(run)
	novel := map[string]any{}
	_ = h.services.DB.Raw(`SELECT outline AS novelStoredOutline FROM novels WHERE id = ?`, novelID).Scan(&novel).Error
	outline := map[string]any{}
	if h.services.Schema.TableExists("novel_outlines") {
		_ = h.services.DB.Raw(`SELECT * FROM novel_outlines WHERE novel_id = ? ORDER BY id DESC LIMIT 1`, novelID).Scan(&outline).Error
	}
	volumes := make([]map[string]any, 0)
	if h.services.Schema.TableExists("novel_volumes") {
		_ = h.services.DB.Raw(`SELECT id, volume_number AS number, title, chapter_start AS chapterStart, chapter_end AS chapterEnd, content_outline AS outline FROM novel_volumes WHERE novel_id = ? ORDER BY volume_number ASC`, novelID).Scan(&volumes).Error
	}
	nearby := make([]map[string]any, 0)
	if chapterNumber > 0 && h.services.Schema.TableExists("volume_chapter_outlines") && h.services.Schema.TableExists("novel_volumes") {
		_ = h.services.DB.Raw(`
			SELECT o.*
			FROM volume_chapter_outlines o
			INNER JOIN novel_volumes v ON v.id = o.volume_id AND v.novel_id = o.novel_id
			WHERE o.novel_id = ? AND o.global_chapter_number BETWEEN ? AND ?
			ORDER BY o.global_chapter_number ASC
		`, novelID, chapterNumber-3, chapterNumber+5).Scan(&nearby).Error
	}
	return gin.H{"novelOutline": outline, "novelStoredOutline": novel["novelStoredOutline"], "volumes": volumes, "nearbyChapterOutlines": nearby}
}

func (h *CompatHandler) agentReadRecentChapters(run map[string]any, args map[string]any) []map[string]any {
	novelID := pickCompatInt64(run["novelId"], 0)
	chapterNumber := pickCompatInt(args["chapterNumber"], h.agentCurrentChapterNumber(run))
	limit := pickCompatInt(args["limit"], 5)
	if limit <= 0 || limit > 10 {
		limit = 5
	}
	rows := make([]map[string]any, 0)
	if chapterNumber > 0 {
		_ = h.services.DB.Raw(`SELECT id, chapter_number AS number, title, summary, content FROM chapters WHERE novel_id = ? AND chapter_number < ? ORDER BY chapter_number DESC LIMIT ?`, novelID, chapterNumber, limit).Scan(&rows).Error
	} else {
		_ = h.services.DB.Raw(`SELECT id, chapter_number AS number, title, summary, content FROM chapters WHERE novel_id = ? ORDER BY chapter_number DESC LIMIT ?`, novelID, limit).Scan(&rows).Error
	}
	for _, row := range rows {
		row["content"] = summarizeCompatText(asString(row["content"]), 5000)
	}
	return rows
}

func (h *CompatHandler) agentReadGraphSnapshot(run map[string]any, args map[string]any) gin.H {
	novelID := pickCompatInt64(run["novelId"], 0)
	return gin.H{"available": h.services.Schema.TableExists("graph_character_state"), "serviceType": "mysql", "characterStates": h.graphRows("graph_character_state", novelID, "last_updated_chapter DESC, id DESC"), "relationshipStates": h.graphRows("graph_relationship_state", novelID, "strength DESC, last_updated_chapter DESC, id DESC"), "openQuests": h.graphRows("graph_open_quest", novelID, "last_updated_chapter DESC, id DESC")}
}

func (h *CompatHandler) agentSearchStoryText(run map[string]any, args map[string]any) gin.H {
	query := strings.TrimSpace(firstPayloadText(args, "query", "keyword"))
	if query == "" {
		return gin.H{"error": "query不能为空"}
	}
	novelID := pickCompatInt64(run["novelId"], 0)
	like := "%" + query + "%"
	chapters := make([]map[string]any, 0)
	_ = h.services.DB.Raw(`SELECT id, chapter_number AS number, title, summary, content FROM chapters WHERE novel_id = ? AND (title LIKE ? OR content LIKE ?) ORDER BY chapter_number ASC LIMIT 20`, novelID, like, like).Scan(&chapters).Error
	for _, row := range chapters {
		row["snippet"] = textSnippet(asString(row["content"]), query, 120)
		delete(row, "content")
	}
	return gin.H{"query": query, "chapters": chapters, "documents": h.agentSearchDocuments(novelID, query, 20)}
}

func (h *CompatHandler) agentFindCharacterMentions(run map[string]any, args map[string]any) gin.H {
	terms := stringListFromArgs(args, "names", "name")
	matches := h.agentChapterMatches(pickCompatInt64(run["novelId"], 0), terms, nil, pickCompatInt(args["contextChars"], 80), pickCompatInt(args["limit"], 20))
	return gin.H{"queryTerms": terms, "totalMatchedChapters": len(matches), "matches": matches}
}

func (h *CompatHandler) agentFindChapterPassages(run map[string]any, args map[string]any) gin.H {
	queries := stringListFromArgs(args, "queries", "query")
	chapterNumbers := intListFromAny(args["chapterNumbers"])
	matches := h.agentChapterMatches(pickCompatInt64(run["novelId"], 0), queries, chapterNumbers, pickCompatInt(args["contextChars"], 120), pickCompatInt(args["limit"], 20))
	return gin.H{"queries": queries, "chapterFilter": chapterNumbers, "matchedChapters": matches}
}

func (h *CompatHandler) agentFindRelationshipArc(run map[string]any, args map[string]any) gin.H {
	characters := stringListFromArgs(args, "characters", "characterA", "characterB")
	cues := stringListFromArgs(args, "cueWords")
	terms := append([]string{}, characters...)
	terms = append(terms, cues...)
	matches := h.agentChapterMatches(pickCompatInt64(run["novelId"], 0), terms, nil, pickCompatInt(args["contextChars"], 120), pickCompatInt(args["limit"], 20))
	return gin.H{"characters": characters, "cueWordsUsed": cues, "matchedChapters": matches}
}

func (h *CompatHandler) agentReadProjectRules(run map[string]any) gin.H {
	novelID := pickCompatInt64(run["novelId"], 0)
	doc := h.agentFindDocumentByTitle(novelID, "小说创作规则")
	if len(doc) == 0 {
		return gin.H{"exists": false, "message": "规则文件不存在，可调用 ensure_project_rules 创建默认模板。"}
	}
	return gin.H{"exists": true, "documentId": doc["id"], "folderId": doc["folder_id"], "title": doc["title"], "content": doc["content"]}
}

func (h *CompatHandler) agentEnsureProjectRules(run map[string]any, args map[string]any) (any, error) {
	args["folderName"] = "项目规则"
	args["title"] = "小说创作规则"
	if strings.TrimSpace(asString(args["content"])) == "" {
		args["content"] = "请在这里维护本小说的长期创作规则：\n1. 人设和关系变化必须保持连续。\n2. 章节生成前先核对大纲、近期章节和图谱。\n3. 不覆盖正文，除非作者明确确认。"
	}
	return h.agentCreateOrUpdateDocument(run, args)
}

func (h *CompatHandler) agentEnsureFolder(run map[string]any, args map[string]any) (gin.H, error) {
	novelID := pickCompatInt64(run["novelId"], 0)
	name := firstPayloadText(args, "folderName", "name")
	if name == "" {
		return nil, errors.New("folderName不能为空")
	}
	folders, _ := h.services.Folder.ListByNovel(novelID)
	for _, folder := range folders {
		if folder.FolderName == name {
			return gin.H{"ok": true, "folder": folder}, nil
		}
	}
	folder, err := h.services.Folder.Create(novelID, map[string]any{"folderName": name, "parentId": args["parentId"], "sortOrder": args["sortOrder"]})
	if err != nil {
		return nil, err
	}
	return gin.H{"ok": true, "folder": folder}, nil
}

func (h *CompatHandler) agentCreateOrUpdateDocument(run map[string]any, args map[string]any) (gin.H, error) {
	title := firstPayloadText(args, "title")
	content := firstPayloadText(args, "content", "report")
	if title == "" || content == "" {
		return nil, errors.New("title和content不能为空")
	}
	folderID := pickCompatInt64(args["folderId"], 0)
	if folderID <= 0 {
		res, err := h.agentEnsureFolder(run, map[string]any{"folderName": valueOr(firstPayloadText(args, "folderName"), "Agent工作台")})
		if err != nil {
			return nil, err
		}
		if folder, ok := res["folder"].(model.NovelFolder); ok {
			folderID = folder.ID
		}
	}
	updateExisting := boolFromAny(args["updateExisting"])
	if updateExisting || pickCompatInt64(args["documentId"], 0) > 0 {
		documentID := pickCompatInt64(args["documentId"], 0)
		if documentID <= 0 {
			existing := h.agentFindDocumentByTitle(pickCompatInt64(run["novelId"], 0), title)
			documentID = pickCompatInt64(existing["id"], 0)
		}
		if documentID > 0 {
			doc, err := h.services.Document.Update(documentID, map[string]any{"title": title, "content": content})
			if err != nil {
				return nil, err
			}
			return gin.H{"ok": true, "document": doc}, nil
		}
	}
	doc, err := h.services.Document.Create(folderID, map[string]any{"title": title, "content": content})
	if err != nil {
		return nil, err
	}
	return gin.H{"ok": true, "document": doc}, nil
}

func (h *CompatHandler) agentUpdateDocumentContent(run map[string]any, args map[string]any) (gin.H, error) {
	documentID := pickCompatInt64(args["documentId"], 0)
	content := firstPayloadText(args, "content")
	if documentID <= 0 || content == "" {
		return nil, errors.New("documentId和content不能为空")
	}
	doc, err := h.services.Document.GetByID(documentID)
	if err != nil {
		return nil, err
	}
	mode := valueOr(firstPayloadText(args, "mode"), "replace")
	next := content
	if mode == "append" {
		next = doc.Content + "\n\n" + content
	} else if mode == "prepend" {
		next = content + "\n\n" + doc.Content
	}
	updated, err := h.services.Document.Update(documentID, map[string]any{"content": next})
	if err != nil {
		return nil, err
	}
	return gin.H{"ok": true, "document": updated}, nil
}

func (h *CompatHandler) agentDraftChapterRevision(run map[string]any, args map[string]any) (any, error) {
	chapterNumber := pickCompatInt(args["chapterNumber"], h.agentCurrentChapterNumber(run))
	chapter := h.agentChapterByNumber(pickCompatInt64(run["novelId"], 0), chapterNumber)
	if len(chapter) == 0 {
		return nil, errors.New("章节不存在")
	}
	prompt := "请基于以下章节正文生成修订草稿或审稿建议，不要覆盖原文。\n要求：" + firstPayloadText(args, "instruction", "requirement") + "\n\n章节正文：\n" + summarizeCompatText(asString(chapter["content"]), 12000)
	result, err := h.services.AI.Call(context.Background(), pickCompatInt64(run["initiatedByUserId"], 0), prompt, asString(run["selectedModel"]), nil, nil, "agent_draft_chapter_revision")
	if err != nil {
		return nil, err
	}
	return h.agentCreateOrUpdateDocument(run, map[string]any{"folderName": "修订草稿", "title": fmt.Sprintf("第%d章修订草稿", chapterNumber), "content": result.Content})
}

func (h *CompatHandler) agentInvokeSkill(run map[string]any, args map[string]any) gin.H {
	id := pickCompatInt64(args["skillId"], 0)
	name := firstPayloadText(args, "skillName")
	row := map[string]any{}
	if h.services.Schema.TableExists("agent_skills") {
		if id > 0 {
			_ = h.services.DB.Raw(`SELECT * FROM agent_skills WHERE id = ?`, id).Scan(&row).Error
		} else if name != "" {
			_ = h.services.DB.Raw(`SELECT * FROM agent_skills WHERE name = ? OR slug = ? ORDER BY id DESC LIMIT 1`, name, name).Scan(&row).Error
		}
	}
	if len(row) == 0 {
		return gin.H{"error": "skill不存在"}
	}
	normalizeAgentSkillRow(row)
	return gin.H{"skill": row, "instruction": "请按该 skill 的描述和工具偏好继续完成用户任务。"}
}

func (h *CompatHandler) agentGenerateChapter(run map[string]any, args map[string]any) (gin.H, error) {
	novelID := pickCompatInt64(run["novelId"], 0)
	chapterNumber := pickCompatInt(args["chapterNumber"], 0)
	if chapterNumber <= 0 {
		_ = h.services.DB.Raw(`SELECT COALESCE(MAX(chapter_number), 0) + 1 FROM chapters WHERE novel_id = ?`, novelID).Scan(&chapterNumber).Error
	}
	prompt := "请为小说生成第" + strconv.Itoa(chapterNumber) + "章正文。要求：" + firstPayloadText(args, "instruction", "userAdjustment") + "\n\n" + h.agentNovelContext(novelID)
	result, err := h.services.AI.Call(context.Background(), pickCompatInt64(run["initiatedByUserId"], 0), prompt, asString(run["selectedModel"]), nil, nil, "agent_generate_chapter")
	if err != nil {
		return nil, err
	}
	title := valueOr(firstPayloadText(args, "title"), fmt.Sprintf("第%d章", chapterNumber))
	chapter, err := h.services.Chapter.Create(map[string]any{"novelId": novelID, "title": title, "chapterNumber": chapterNumber, "content": result.Content, "status": "DRAFT"})
	if err != nil {
		return nil, err
	}
	return gin.H{"ok": true, "chapters": []any{chapter}, "message": "章节已生成"}, nil
}

func (h *CompatHandler) agentDeriveOutlineFromChapter(run map[string]any, args map[string]any) (gin.H, error) {
	chapterNumber := pickCompatInt(args["chapterNumber"], h.agentCurrentChapterNumber(run))
	novelID := pickCompatInt64(run["novelId"], 0)
	chapter := h.agentChapterByNumber(novelID, chapterNumber)
	if len(chapter) == 0 {
		return nil, errors.New("章节不存在")
	}
	if strings.TrimSpace(asString(chapter["content"])) == "" {
		return gin.H{"ok": false, "error": "章节不存在或正文为空"}, nil
	}
	volume := h.agentVolumeByChapterNumber(novelID, chapterNumber)
	if len(volume) == 0 {
		return gin.H{"ok": false, "error": "未找到章节所属卷，跳过章纲生成"}, nil
	}
	outline := h.agentConfirmedNovelOutline(novelID)
	if len(outline) == 0 || strings.TrimSpace(firstPayloadText(outline, "plot_structure", "plotStructure")) == "" {
		return gin.H{"ok": false, "error": "缺少已确认的全书大纲，跳过章纲生成"}, nil
	}
	prompt := h.buildChapterOutlineFromContentPrompt(chapter, volume, outline)
	result, err := h.services.AI.Call(context.Background(), pickCompatInt64(run["initiatedByUserId"], 0), prompt, asString(run["selectedModel"]), nil, nil, "agent_derive_outline")
	if err != nil {
		return nil, err
	}
	outlinePayload, err := parseAgentOutlineArray(result.Content)
	if err != nil {
		return nil, err
	}
	saved, err := h.upsertAgentChapterOutline(novelID, chapterNumber, volume, outlinePayload)
	if err != nil {
		return nil, err
	}
	return gin.H{"ok": true, "outline": saved, "message": "已根据正文更新本章细纲"}, nil
}

func (h *CompatHandler) agentExtractGraphFromChapters(run map[string]any, args map[string]any) gin.H {
	chapters := intListFromAny(args["chapterNumbers"])
	if len(chapters) == 0 {
		if current := h.agentCurrentChapterNumber(run); current > 0 {
			chapters = []int{current}
		}
	}
	if len(chapters) == 0 {
		return gin.H{"ok": false, "error": "无法判断要抽取的章节号", "processed": []any{}, "failed": []any{}}
	}
	processed := make([]gin.H, 0)
	failed := make([]gin.H, 0)
	novelID := pickCompatInt64(run["novelId"], 0)
	userID := pickCompatInt64(run["initiatedByUserId"], 0)
	for _, chapterNumber := range chapters {
		chapter := h.agentChapterByNumber(novelID, chapterNumber)
		if len(chapter) == 0 || strings.TrimSpace(asString(chapter["content"])) == "" {
			failed = append(failed, gin.H{"chapterNumber": chapterNumber, "error": "章节不存在或正文为空"})
			continue
		}
		result, err := h.extractAndSaveGraphForChapter(context.Background(), userID, novelID, chapterNumber, chapter, asString(run["selectedModel"]))
		if err != nil {
			failed = append(failed, gin.H{"chapterNumber": chapterNumber, "error": err.Error()})
			continue
		}
		processed = append(processed, gin.H{
			"chapterId":     chapter["id"],
			"chapterNumber": chapterNumber,
			"title":         chapter["title"],
			"contentLength": len([]rune(asString(chapter["content"]))),
			"graph":         result,
		})
	}
	return gin.H{
		"ok":        len(failed) == 0,
		"processed": processed,
		"failed":    failed,
		"message":   "已完成章节图谱抽取。若 failed 非空，请按错误提示处理。",
	}
}

func (h *CompatHandler) agentUseGraphTool(run map[string]any, args map[string]any) gin.H {
	return gin.H{"availableTools": []string{"read_graph_snapshot", "extract_graph_from_chapters"}, "message": "Go 后端图谱工具当前通过内置 MySQL 图谱表提供。"}
}

func (h *CompatHandler) extractAndSaveGraphForChapter(ctx context.Context, userID, novelID int64, chapterNumber int, chapter map[string]any, selectedModel string) (gin.H, error) {
	if novelID <= 0 || chapterNumber <= 0 {
		return nil, errors.New("novelId和chapterNumber不能为空")
	}
	if !h.services.Schema.TableExists("graph_character_state") {
		return nil, errors.New("图谱表未初始化")
	}
	content := asString(chapter["content"])
	if len([]rune(content)) < 100 {
		return nil, errors.New("章节内容过短，跳过抽取")
	}

	extractionModel := h.baseModelIDForExtraction(selectedModel)
	corePrompt := h.buildCoreStateExtractionPrompt(novelID, chapterNumber, asString(chapter["title"]), content)
	coreResult, err := h.services.AI.Call(ctx, userID, corePrompt, extractionModel, nil, nil, "core_state_extraction")
	if err != nil {
		return nil, err
	}
	corePayload := unwrapAIJSONObject(parseAIJSONObject(coreResult.Content), "data", "result", "payload", "content")
	coreStats := h.saveCoreStateExtraction(novelID, chapterNumber, corePayload)

	entityPrompt := h.buildEntityExtractionPrompt(chapterNumber, asString(chapter["title"]), content)
	entityResult, err := h.services.AI.Call(ctx, userID, entityPrompt, extractionModel, nil, nil, "entity_extraction")
	entityStats := gin.H{}
	if err == nil {
		entityStats = h.saveEntityExtraction(novelID, chapterNumber, unwrapAIJSONObject(parseAIJSONObject(entityResult.Content), "data", "result", "payload", "content", "extracted"))
	}

	return gin.H{
		"coreState": coreStats,
		"entities":  entityStats,
	}, nil
}

func (h *CompatHandler) buildCoreStateExtractionPrompt(novelID int64, chapterNumber int, title, content string) string {
	return strings.Join([]string{
		"你是信息抽取器。严格返回JSON，不含任何解释或markdown标记。",
		"【已有角色状态】\n" + h.renderGraphCharacterStateLines(novelID),
		"【未决任务】\n" + h.renderGraphOpenQuestLines(novelID, chapterNumber),
		`从本章抽取核心状态信息，输出严格JSON：
{
  "protagonist": {
    "name": "主角名",
    "location": "当前所在地",
    "realm": "当前境界/实力",
    "inventory": ["关键物品1"],
    "alive": true,
    "characterInfo": "系统数值或重要状态"
  },
  "keyCharacters": [
    {"name": "关键配角名", "location": "所在地", "relation": "与主角的身份+情感关系", "characterInfo": "系统数值或重要状态"}
  ],
  "questProgress": {
    "任务简称": "触发线索/推进/受阻/完成"
  }
}`,
		"要求：keyCharacters 最多3个，只记录会持续影响剧情的具名角色；任务简称不要带 Q- 前缀；只返回JSON。",
		fmt.Sprintf("章节标题：%s\n章节号：第%d章\n章节内容：\n%s", title, chapterNumber, summarizeCompatText(content, 6000)),
	}, "\n\n")
}

func (h *CompatHandler) buildEntityExtractionPrompt(chapterNumber int, title, content string) string {
	return fmt.Sprintf(`你是一位专业的小说分析助手。请从以下章节中抽取关键实体和信息，只返回JSON。

【章节信息】
章节号：第%d章
章节标题：%s

【章节内容】
%s

【返回JSON结构】
{
  "events": [
    {
      "id": "event_%d_1",
      "summary": "事件摘要",
      "description": "事件详细描述",
      "location": "地点",
      "participants": ["角色A"],
      "emotionalTone": "positive/negative/neutral/tense",
      "tags": ["标签"],
      "importance": 0.8
    }
  ],
  "foreshadows": [],
  "plotlines": [],
  "worldRules": [],
  "causalRelations": [{"from":"event_%d_1","to":"event_%d_2","type":"CAUSES","description":"因果说明"}],
  "characterRelations": [{"from":"角色A","to":"角色B","description":"关系状态","strength":0.8,"publicStatus":"PUBLIC","type":"合作"}],
  "stateChanges": {"characters": [], "factions": [], "locations": []},
  "narrativeBeat": {},
  "conflictArcs": [],
  "characterArcs": [],
  "perspectiveUsage": {}
}

规则：events最多2-3个长期影响事件；worldRules只抽新设定；characterRelations只记录对剧情有影响的关系；无内容返回空数组或空对象；不要markdown。`,
		chapterNumber, title, summarizeCompatText(content, 5000), chapterNumber, chapterNumber, chapterNumber)
}

func (h *CompatHandler) saveCoreStateExtraction(novelID int64, chapterNumber int, payload map[string]any) gin.H {
	stats := gin.H{"characters": 0, "relationships": 0, "quests": 0}
	protagonist := parseJSONObject(payload["protagonist"])
	protagonistName := firstPayloadText(protagonist, "name", "characterName", "character_name", "姓名", "角色名")
	if protagonistName != "" {
		_ = h.upsertGraphCharacterState(novelID, protagonistName, gin.H{
			"location":              firstNonNil(protagonist, "location", "currentLocation", "当前位置", "所在地"),
			"realm":                 firstNonNil(protagonist, "realm", "powerLevel", "cultivation", "当前境界", "实力等级"),
			"alive":                 firstNonNil(protagonist, "alive"),
			"inventory":             firstNonNil(protagonist, "inventory", "keyItems", "关键物品"),
			"characterInfo":         firstNonNil(protagonist, "characterInfo", "character_info", "stateDesc", "statusInfo", "人物信息", "状态信息"),
			"lastUpdatedChapter":    chapterNumber,
			"snapshotChapterNumber": chapterNumber,
		})
		stats["characters"] = pickCompatInt(stats["characters"], 0) + 1
	}
	for _, item := range parseJSONArray(payload["keyCharacters"]) {
		character := parseJSONObject(item)
		name := firstPayloadText(character, "name", "characterName", "character_name", "姓名", "角色名")
		if name == "" {
			continue
		}
		_ = h.upsertGraphCharacterState(novelID, name, gin.H{
			"location":              firstNonNil(character, "location", "currentLocation", "当前位置", "所在地"),
			"realm":                 firstNonNil(character, "realm", "powerLevel", "cultivation", "当前境界", "实力等级"),
			"alive":                 firstNonNil(character, "alive"),
			"affiliation":           firstNonNil(character, "affiliation", "faction", "所属势力"),
			"characterInfo":         firstNonNil(character, "characterInfo", "character_info", "stateDesc", "statusInfo", "人物信息", "状态信息"),
			"lastUpdatedChapter":    chapterNumber,
			"snapshotChapterNumber": chapterNumber,
		})
		stats["characters"] = pickCompatInt(stats["characters"], 0) + 1
		relation := firstPayloadText(character, "relation", "relationship", "relationshipToProtagonist", "与主角关系", "关系")
		if protagonistName != "" && relation != "" {
			_ = h.upsertGraphRelationshipState(novelID, protagonistName, name, gin.H{
				"description":        relation,
				"strength":           relationshipStrength(relation),
				"lastUpdatedChapter": chapterNumber,
			})
			stats["relationships"] = pickCompatInt(stats["relationships"], 0) + 1
		}
	}
	for key, value := range parseJSONObject(payload["questProgress"]) {
		progress := strings.TrimSpace(asString(value))
		if strings.TrimSpace(key) == "" || progress == "" {
			continue
		}
		_ = h.upsertGraphQuest(novelID, key, progress, chapterNumber)
		stats["quests"] = pickCompatInt(stats["quests"], 0) + 1
	}
	return stats
}

func (h *CompatHandler) renderGraphCharacterStateLines(novelID int64) string {
	rows := h.graphRows("graph_character_state", novelID, "last_updated_chapter DESC, id DESC")
	if len(rows) == 0 {
		return "（无）"
	}
	lines := make([]string, 0, len(rows))
	for i, row := range rows {
		if i >= 120 {
			break
		}
		name := firstPayloadText(row, "character_name", "characterName", "name")
		if name == "" {
			continue
		}
		line := "- 角色：" + name
		if loc := firstPayloadText(row, "location"); loc != "" {
			line += " | 最近位置：" + loc
		}
		if realm := firstPayloadText(row, "realm"); realm != "" {
			line += " | 实力/境界：" + realm
		}
		if info := firstPayloadText(row, "character_info", "characterInfo"); info != "" {
			line += " | 人物信息：" + summarizeCompatText(info, 120)
		}
		if chapter := pickCompatInt(firstNonNil(row, "last_updated_chapter", "lastUpdatedChapter"), 0); chapter > 0 {
			line += fmt.Sprintf(" | 最近出现章节：第%d章", chapter)
		}
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		return "（无）"
	}
	return strings.Join(lines, "\n")
}

func (h *CompatHandler) renderGraphOpenQuestLines(novelID int64, chapterNumber int) string {
	rows := h.graphRows("graph_open_quest", novelID, "last_updated_chapter DESC, id DESC")
	if len(rows) == 0 {
		return "（无）"
	}
	lines := make([]string, 0, len(rows))
	for _, row := range rows {
		status := firstPayloadText(row, "status")
		due := pickCompatInt(firstNonNil(row, "due_by_chapter", "dueByChapter"), 0)
		if status == "RESOLVED" {
			continue
		}
		if due > 0 && chapterNumber > 0 && due < chapterNumber-20 {
			continue
		}
		id := firstPayloadText(row, "quest_id", "questId", "id")
		if id == "" {
			continue
		}
		line := "- 任务简称/ID：" + id
		if desc := firstPayloadText(row, "description"); desc != "" {
			line += " | 简述：" + summarizeCompatText(desc, 160)
		}
		if status != "" {
			line += " | 当前状态：" + status
		}
		if introduced := pickCompatInt(firstNonNil(row, "introduced_chapter", "introducedChapter"), 0); introduced > 0 {
			line += fmt.Sprintf(" | 引入章节：第%d章", introduced)
		}
		if due > 0 {
			line += fmt.Sprintf(" | 计划完成章节：第%d章", due)
		}
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		return "（无）"
	}
	return strings.Join(lines, "\n")
}

func (h *CompatHandler) saveEntityExtraction(novelID int64, chapterNumber int, payload map[string]any) gin.H {
	payload = unwrapAIJSONObject(payload, "data", "result", "payload", "content", "extracted")
	stats := gin.H{"events": 0, "foreshadows": 0, "plotlines": 0, "worldRules": 0, "relationships": 0, "stateCharacters": 0, "beats": 0, "conflictArcs": 0, "characterArcs": 0}
	for _, item := range parseJSONArray(firstNonNil(payload, "events", "事件")) {
		event := parseJSONObject(item)
		if h.saveGraphEvent(novelID, chapterNumber, event) {
			stats["events"] = pickCompatInt(stats["events"], 0) + 1
		}
	}
	for _, item := range parseJSONArray(firstNonNil(payload, "foreshadows", "伏笔")) {
		if h.saveGraphForeshadow(novelID, chapterNumber, parseJSONObject(item)) {
			stats["foreshadows"] = pickCompatInt(stats["foreshadows"], 0) + 1
		}
	}
	for _, item := range parseJSONArray(firstNonNil(payload, "plotlines", "plotLines", "剧情线", "主线")) {
		if h.saveGraphPlotline(novelID, chapterNumber, parseJSONObject(item)) {
			stats["plotlines"] = pickCompatInt(stats["plotlines"], 0) + 1
		}
	}
	for _, item := range parseJSONArray(firstNonNil(payload, "worldRules", "rules", "世界规则", "设定规则")) {
		if h.saveGraphWorldRule(novelID, chapterNumber, parseJSONObject(item)) {
			stats["worldRules"] = pickCompatInt(stats["worldRules"], 0) + 1
		}
	}
	for _, item := range parseJSONArray(firstNonNil(payload, "causalRelations", "eventRelations", "因果关系")) {
		if h.saveGraphCausalRelation(novelID, parseJSONObject(item)) {
			stats["causalRelations"] = pickCompatInt(stats["causalRelations"], 0) + 1
		}
	}
	for _, item := range parseJSONArray(firstNonNil(payload, "characterRelations", "relationships", "relationChanges", "relationshipChanges", "角色关系")) {
		relation := parseJSONObject(item)
		if h.upsertGraphRelationshipState(novelID, firstPayloadText(relation, "from", "source", "characterA", "a", "角色A", "fromCharacter"), firstPayloadText(relation, "to", "target", "characterB", "b", "角色B", "toCharacter"), gin.H{
			"type":               firstPayloadText(relation, "type", "relationType", "关系类型"),
			"description":        firstPayloadText(relation, "description", "status", "analysis", "relation", "relationship", "关系描述", "状态"),
			"strength":           firstNonNil(relation, "strength"),
			"publicStatus":       firstPayloadText(relation, "publicStatus", "public_status", "visibility", "公开状态"),
			"lastUpdatedChapter": chapterNumber,
		}) == nil {
			stats["relationships"] = pickCompatInt(stats["relationships"], 0) + 1
		}
	}
	stateChanges := parseJSONObject(payload["stateChanges"])
	stateCharacters := parseJSONArray(firstNonNil(stateChanges, "characters", "characterStateChanges", "角色状态"))
	if len(stateCharacters) == 0 {
		stateCharacters = parseJSONArray(firstNonNil(payload, "characterStateChanges", "stateCharacters", "characters"))
	}
	for _, item := range stateCharacters {
		character := parseJSONObject(item)
		name := firstPayloadText(character, "name", "characterName", "character_name", "姓名", "角色名")
		if name == "" {
			continue
		}
		_ = h.upsertGraphCharacterState(novelID, name, gin.H{
			"location":              firstNonNil(character, "location", "currentLocation", "当前位置", "所在地"),
			"realm":                 firstNonNil(character, "realm", "powerLevel", "cultivation", "当前境界", "实力等级"),
			"alive":                 firstNonNil(character, "alive"),
			"affiliation":           firstNonNil(character, "affiliation", "faction", "所属势力"),
			"characterInfo":         firstNonBlankString(firstPayloadText(character, "stateDesc", "characterInfo", "character_info", "statusInfo", "状态变化", "人物信息"), firstPayloadText(character, "description", "status")),
			"lastUpdatedChapter":    chapterNumber,
			"snapshotChapterNumber": chapterNumber,
		})
		stats["stateCharacters"] = pickCompatInt(stats["stateCharacters"], 0) + 1
	}
	if h.saveGraphNarrativeBeat(novelID, chapterNumber, parseJSONObject(payload["narrativeBeat"])) {
		stats["beats"] = 1
	}
	for _, item := range parseJSONArray(payload["conflictArcs"]) {
		if h.saveGraphConflictArc(novelID, chapterNumber, parseJSONObject(item)) {
			stats["conflictArcs"] = pickCompatInt(stats["conflictArcs"], 0) + 1
		}
	}
	for _, item := range parseJSONArray(payload["characterArcs"]) {
		if h.saveGraphCharacterArc(novelID, chapterNumber, parseJSONObject(item)) {
			stats["characterArcs"] = pickCompatInt(stats["characterArcs"], 0) + 1
		}
	}
	h.saveGraphPerspectiveUsage(novelID, chapterNumber, parseJSONObject(payload["perspectiveUsage"]))
	return stats
}

func (h *CompatHandler) agentDocumentsByNovel(novelID int64, summaryOnly bool) []map[string]any {
	table := h.novelDocumentTable()
	if novelID <= 0 || table == "" {
		return []map[string]any{}
	}
	contentColumn := "COALESCE(d.content, '') AS content"
	if summaryOnly {
		contentColumn = "'' AS content"
	}
	rows := make([]map[string]any, 0)
	folderTable := h.novelFolderTable()
	if folderTable != "" {
		_ = h.services.DB.Raw(`
			SELECT d.id, d.novel_id AS novelId, d.folder_id AS folderId, d.title, `+contentColumn+`,
			       COALESCE(d.word_count, 0) AS wordCount, COALESCE(d.sort_order, 0) AS sortOrder,
			       f.folder_name AS folderName, d.created_at AS createdAt, d.updated_at AS updatedAt
			FROM `+table+` d
			LEFT JOIN `+folderTable+` f ON f.id = d.folder_id
			WHERE d.novel_id = ?
			ORDER BY COALESCE(d.sort_order, 0) ASC, d.updated_at DESC, d.id DESC
		`, novelID).Scan(&rows).Error
	} else {
		_ = h.services.DB.Raw(`
			SELECT id, novel_id AS novelId, folder_id AS folderId, title, `+strings.ReplaceAll(contentColumn, "d.", "")+`,
			       COALESCE(word_count, 0) AS wordCount, COALESCE(sort_order, 0) AS sortOrder,
			       created_at AS createdAt, updated_at AS updatedAt
			FROM `+table+`
			WHERE novel_id = ?
			ORDER BY COALESCE(sort_order, 0) ASC, updated_at DESC, id DESC
		`, novelID).Scan(&rows).Error
	}
	return rows
}

func (h *CompatHandler) agentSearchDocuments(novelID int64, query string, limit int) []map[string]any {
	table := h.novelDocumentTable()
	if novelID <= 0 || table == "" || strings.TrimSpace(query) == "" {
		return []map[string]any{}
	}
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	like := "%" + query + "%"
	rows := make([]map[string]any, 0)
	_ = h.services.DB.Raw(`
		SELECT id, novel_id AS novelId, folder_id AS folderId, title, SUBSTRING(COALESCE(content, ''), 1, 1000) AS content,
		       COALESCE(word_count, 0) AS wordCount, updated_at AS updatedAt
		FROM `+table+`
		WHERE novel_id = ? AND (title LIKE ? OR content LIKE ?)
		ORDER BY updated_at DESC, id DESC
		LIMIT ?
	`, novelID, like, like, limit).Scan(&rows).Error
	for _, row := range rows {
		row["snippet"] = textSnippet(asString(row["content"]), query, 120)
		delete(row, "content")
	}
	return rows
}

func (h *CompatHandler) agentCurrentChapterNumber(run map[string]any) int {
	if number := pickCompatInt(firstNonNil(run, "chapterNumber", "currentChapterNumber"), 0); number > 0 {
		return number
	}
	chapterID := pickCompatInt64(run["chapterId"], 0)
	if chapterID <= 0 || !h.services.Schema.TableExists("chapters") {
		return 0
	}
	var number int
	_ = h.services.DB.Raw(`SELECT COALESCE(chapter_number, 0) FROM chapters WHERE id = ?`, chapterID).Scan(&number).Error
	return number
}

func (h *CompatHandler) agentChapterByNumber(novelID int64, chapterNumber int) map[string]any {
	row := map[string]any{}
	if novelID <= 0 || chapterNumber <= 0 || !h.services.Schema.TableExists("chapters") {
		return row
	}
	_ = h.services.DB.Raw(`
		SELECT id, novel_id AS novelId, chapter_number AS number, title, summary, content, status,
		       COALESCE(word_count, 0) AS wordCount, created_at AS createdAt, updated_at AS updatedAt
		FROM chapters
		WHERE novel_id = ? AND chapter_number = ?
		LIMIT 1
	`, novelID, chapterNumber).Scan(&row).Error
	return row
}

func (h *CompatHandler) agentVolumeByChapterNumber(novelID int64, chapterNumber int) map[string]any {
	row := map[string]any{}
	if novelID <= 0 || chapterNumber <= 0 || !h.services.Schema.TableExists("novel_volumes") {
		return row
	}
	_ = h.services.DB.Raw(`
		SELECT *
		FROM novel_volumes
		WHERE novel_id = ? AND chapter_start <= ? AND chapter_end >= ?
		ORDER BY volume_number ASC, id ASC
		LIMIT 1
	`, novelID, chapterNumber, chapterNumber).Scan(&row).Error
	if len(row) > 0 {
		return row
	}
	_ = h.services.DB.Raw(`
		SELECT *
		FROM novel_volumes
		WHERE novel_id = ?
		ORDER BY ABS(COALESCE(chapter_start, 0) - ?) ASC, volume_number ASC, id ASC
		LIMIT 1
	`, novelID, chapterNumber).Scan(&row).Error
	return row
}

func (h *CompatHandler) agentConfirmedNovelOutline(novelID int64) map[string]any {
	row := map[string]any{}
	if novelID <= 0 || !h.services.Schema.TableExists("novel_outlines") {
		return row
	}
	if h.services.Schema.ColumnExists("novel_outlines", "status") {
		_ = h.services.DB.Raw(`
			SELECT *
			FROM novel_outlines
			WHERE novel_id = ? AND status = 'CONFIRMED'
			ORDER BY id DESC
			LIMIT 1
		`, novelID).Scan(&row).Error
		if len(row) > 0 {
			return row
		}
	}
	_ = h.services.DB.Raw(`
		SELECT *
		FROM novel_outlines
		WHERE novel_id = ?
		ORDER BY id DESC
		LIMIT 1
	`, novelID).Scan(&row).Error
	return row
}

func (h *CompatHandler) buildChapterOutlineFromContentPrompt(chapter, volume, outline map[string]any) string {
	chapterContent := summarizeCompatText(asString(chapter["content"]), 4000)
	return strings.Join([]string{
		"你是小说卷细纲校准助手。请根据已写正文反推并校准该章细纲。",
		"必须只输出一个 JSON 数组，长度为 1，不要输出 Markdown 或解释文字。",
		"数组元素字段：chapterInVolume, direction, foreshadowAction, foreshadowDetail。",
		"foreshadowAction 只能是 NONE、PLANT、REFERENCE、DEEPEN、RESOLVE 之一；foreshadowDetail 输出对象或 null。",
		"全书大纲：\n" + summarizeCompatText(jsonString(outline, "{}"), 5000),
		"所属卷：\n" + jsonString(gin.H{
			"id":             volume["id"],
			"title":          firstPayloadText(volume, "title"),
			"volumeNumber":   firstNonNil(volume, "volume_number", "volumeNumber"),
			"chapterStart":   firstNonNil(volume, "chapter_start", "chapterStart"),
			"chapterEnd":     firstNonNil(volume, "chapter_end", "chapterEnd"),
			"contentOutline": firstPayloadText(volume, "content_outline", "contentOutline"),
		}, "{}"),
		"已有章节正文（用于校准本章章纲）：",
		"【全局章节号：" + asString(firstNonNil(chapter, "number", "chapter_number", "chapterNumber")) + "】",
		"【章节标题：" + firstPayloadText(chapter, "title") + "】",
		"【章节正文节选】\n" + chapterContent,
	}, "\n\n")
}

func parseAgentOutlineArray(raw string) (map[string]any, error) {
	cleaned := strings.TrimSpace(raw)
	cleaned = strings.TrimPrefix(cleaned, "```json")
	cleaned = strings.TrimPrefix(cleaned, "```")
	cleaned = strings.TrimSuffix(cleaned, "```")
	cleaned = strings.TrimSpace(cleaned)
	start := strings.Index(cleaned, "[")
	end := strings.LastIndex(cleaned, "]")
	if start >= 0 && end > start {
		cleaned = cleaned[start : end+1]
	}
	var items []map[string]any
	if err := json.Unmarshal([]byte(cleaned), &items); err != nil {
		return nil, fmt.Errorf("解析章纲失败，请检查AI返回格式: %w", err)
	}
	if len(items) == 0 {
		return nil, errors.New("AI返回空章纲")
	}
	return items[0], nil
}

func (h *CompatHandler) upsertAgentChapterOutline(novelID int64, chapterNumber int, volume, payload map[string]any) (map[string]any, error) {
	if !h.services.Schema.TableExists("volume_chapter_outlines") {
		return nil, errors.New("volume_chapter_outlines表不存在")
	}
	volumeID := pickCompatInt64(volume["id"], 0)
	if volumeID <= 0 || !h.services.Schema.TableExists("novel_volumes") {
		return nil, errors.New("章节所属卷无效")
	}
	var volumeNovelID int64
	if err := h.services.DB.Raw(`SELECT novel_id FROM novel_volumes WHERE id = ? LIMIT 1`, volumeID).Scan(&volumeNovelID).Error; err != nil {
		return nil, err
	}
	if volumeNovelID != novelID {
		return nil, errors.New("章节所属卷不属于当前小说")
	}
	volumeNumber := pickCompatInt(firstNonNil(volume, "volume_number", "volumeNumber"), 0)
	chapterStart := pickCompatInt(firstNonNil(volume, "chapter_start", "chapterStart"), 0)
	chapterInVolume := chapterNumber
	if chapterStart > 0 {
		chapterInVolume = chapterNumber - chapterStart + 1
	}
	if chapterInVolume <= 0 {
		chapterInVolume = pickCompatInt(firstNonNil(payload, "chapterInVolume", "chapter_in_volume"), chapterNumber)
	}
	record := map[string]any{
		"novel_id":              novelID,
		"volume_id":             volumeID,
		"volume_number":         volumeNumber,
		"chapter_in_volume":     chapterInVolume,
		"global_chapter_number": chapterNumber,
		"direction":             firstPayloadText(payload, "direction"),
		"key_plot_points":       nil,
		"emotional_tone":        nil,
		"foreshadow_action":     valueOr(firstPayloadText(payload, "foreshadowAction", "foreshadow_action"), "NONE"),
		"foreshadow_detail":     jsonString(firstNonNil(payload, "foreshadowDetail", "foreshadow_detail"), "null"),
		"subplot":               nil,
		"antagonism":            nil,
		"status":                "WRITTEN",
		"updated_at":            time.Now(),
	}
	var existingID int64
	_ = h.services.DB.Raw(`
		SELECT o.id
		FROM volume_chapter_outlines o
		INNER JOIN novel_volumes v ON v.id = o.volume_id AND v.novel_id = o.novel_id
		WHERE o.novel_id = ? AND o.global_chapter_number = ?
		LIMIT 1
	`, novelID, chapterNumber).Scan(&existingID).Error
	if existingID > 0 {
		if err := h.services.DB.Table("volume_chapter_outlines").Where("id = ?", existingID).Updates(record).Error; err != nil {
			return nil, err
		}
	} else {
		record["created_at"] = time.Now()
		if err := h.services.DB.Table("volume_chapter_outlines").Create(record).Error; err != nil {
			return nil, err
		}
		_ = h.services.DB.Raw("SELECT LAST_INSERT_ID()").Scan(&existingID).Error
	}
	row := map[string]any{}
	_ = h.services.DB.Raw(`SELECT * FROM volume_chapter_outlines WHERE id = ?`, existingID).Scan(&row).Error
	return row, nil
}

func (h *CompatHandler) agentFindDocumentByTitle(novelID int64, title string) map[string]any {
	table := h.novelDocumentTable()
	row := map[string]any{}
	title = strings.TrimSpace(title)
	if novelID <= 0 || table == "" || title == "" {
		return row
	}
	_ = h.services.DB.Raw(`
		SELECT id, novel_id, folder_id, title, COALESCE(content, '') AS content,
		       COALESCE(word_count, 0) AS word_count, created_at, updated_at
		FROM `+table+`
		WHERE novel_id = ? AND title = ?
		ORDER BY updated_at DESC, id DESC
		LIMIT 1
	`, novelID, title).Scan(&row).Error
	if len(row) > 0 {
		return row
	}
	_ = h.services.DB.Raw(`
		SELECT id, novel_id, folder_id, title, COALESCE(content, '') AS content,
		       COALESCE(word_count, 0) AS word_count, created_at, updated_at
		FROM `+table+`
		WHERE novel_id = ? AND title LIKE ?
		ORDER BY updated_at DESC, id DESC
		LIMIT 1
	`, novelID, "%"+title+"%").Scan(&row).Error
	return row
}

func (h *CompatHandler) agentChapterMatches(novelID int64, terms []string, chapterNumbers []int, contextChars, limit int) []map[string]any {
	if novelID <= 0 || !h.services.Schema.TableExists("chapters") || len(terms) == 0 {
		return []map[string]any{}
	}
	if contextChars <= 0 {
		contextChars = 100
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	query := h.services.DB.Table("chapters").
		Select("id, novel_id AS novelId, chapter_number AS number, title, summary, COALESCE(content, '') AS content").
		Where("novel_id = ?", novelID)
	if len(chapterNumbers) > 0 {
		query = query.Where("chapter_number IN ?", chapterNumbers)
	}
	rows := make([]map[string]any, 0)
	_ = query.Order("chapter_number ASC, id ASC").Scan(&rows).Error
	matches := make([]map[string]any, 0)
	for _, row := range rows {
		title := asString(row["title"])
		summary := asString(row["summary"])
		content := asString(row["content"])
		hitTerms := make([]string, 0)
		snippets := make([]string, 0)
		for _, term := range terms {
			term = strings.TrimSpace(term)
			if term == "" {
				continue
			}
			if containsFold(title, term) || containsFold(summary, term) || containsFold(content, term) {
				hitTerms = append(hitTerms, term)
				snippet := textSnippet(content, term, contextChars)
				if snippet == "" {
					snippet = textSnippet(summary, term, contextChars)
				}
				if snippet != "" {
					snippets = append(snippets, snippet)
				}
			}
		}
		if len(hitTerms) == 0 {
			continue
		}
		matches = append(matches, map[string]any{
			"id":        row["id"],
			"number":    row["number"],
			"title":     title,
			"summary":   summary,
			"hitTerms":  hitTerms,
			"snippets":  snippets,
			"wordCount": len([]rune(content)),
		})
		if len(matches) >= limit {
			break
		}
	}
	return matches
}

func (h *CompatHandler) novelFolderTable() string {
	if h.services.Schema.TableExists("novel_folder") {
		return "novel_folder"
	}
	if h.services.Schema.TableExists("novel_folders") {
		return "novel_folders"
	}
	return ""
}

func stringListFromArgs(args map[string]any, keys ...string) []string {
	values := make([]string, 0)
	seen := map[string]bool{}
	for _, key := range keys {
		appendStringsFromAny(args[key], &values, seen)
	}
	return values
}

func appendStringsFromAny(value any, out *[]string, seen map[string]bool) {
	switch typed := value.(type) {
	case nil:
		return
	case []string:
		for _, item := range typed {
			appendUniqueString(strings.TrimSpace(item), out, seen)
		}
	case []any:
		for _, item := range typed {
			appendStringsFromAny(item, out, seen)
		}
	case string:
		text := strings.TrimSpace(typed)
		if text == "" {
			return
		}
		var parsed []any
		if strings.HasPrefix(text, "[") && json.Unmarshal([]byte(text), &parsed) == nil {
			appendStringsFromAny(parsed, out, seen)
			return
		}
		for _, part := range strings.FieldsFunc(text, func(r rune) bool {
			return r == ',' || r == '，' || r == '\n' || r == ';' || r == '；'
		}) {
			appendUniqueString(strings.TrimSpace(part), out, seen)
		}
	default:
		appendUniqueString(strings.TrimSpace(asString(typed)), out, seen)
	}
}

func appendUniqueString(value string, out *[]string, seen map[string]bool) {
	if value == "" || seen[value] {
		return
	}
	seen[value] = true
	*out = append(*out, value)
}

func intListFromAny(value any) []int {
	result := make([]int, 0)
	switch typed := value.(type) {
	case nil:
		return result
	case []int:
		return typed
	case []int64:
		for _, item := range typed {
			result = append(result, int(item))
		}
	case []float64:
		for _, item := range typed {
			result = append(result, int(item))
		}
	case []any:
		for _, item := range typed {
			result = append(result, intListFromAny(item)...)
		}
	case string:
		text := strings.TrimSpace(typed)
		if text == "" {
			return result
		}
		var parsed []any
		if strings.HasPrefix(text, "[") && json.Unmarshal([]byte(text), &parsed) == nil {
			return intListFromAny(parsed)
		}
		for _, part := range strings.FieldsFunc(text, func(r rune) bool {
			return r == ',' || r == '，' || r == '\n' || r == ';' || r == '；'
		}) {
			if n, err := strconv.Atoi(strings.TrimSpace(part)); err == nil {
				result = append(result, n)
			}
		}
	default:
		if n := pickCompatInt(typed, 0); n > 0 {
			result = append(result, n)
		}
	}
	return uniquePositiveInts(result)
}

func uniquePositiveInts(values []int) []int {
	result := make([]int, 0, len(values))
	seen := map[int]bool{}
	for _, value := range values {
		if value <= 0 || seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	sort.Ints(result)
	return result
}

func textSnippet(text, query string, contextChars int) string {
	text = strings.TrimSpace(text)
	query = strings.TrimSpace(query)
	if text == "" {
		return ""
	}
	runes := []rune(text)
	if query == "" {
		if len(runes) <= contextChars*2 {
			return text
		}
		return string(runes[:contextChars*2]) + "..."
	}
	lowerText := strings.ToLower(text)
	lowerQuery := strings.ToLower(query)
	byteIndex := strings.Index(lowerText, lowerQuery)
	if byteIndex < 0 {
		if len(runes) <= contextChars*2 {
			return text
		}
		return string(runes[:contextChars*2]) + "..."
	}
	prefixRunes := []rune(text[:byteIndex])
	queryRunes := []rune(text[byteIndex:minInt(len(text), byteIndex+len(query))])
	start := len(prefixRunes) - contextChars
	if start < 0 {
		start = 0
	}
	end := len(prefixRunes) + len(queryRunes) + contextChars
	if end > len(runes) {
		end = len(runes)
	}
	snippet := string(runes[start:end])
	if start > 0 {
		snippet = "..." + snippet
	}
	if end < len(runes) {
		snippet += "..."
	}
	return snippet
}

func containsFold(text, query string) bool {
	return strings.Contains(strings.ToLower(text), strings.ToLower(query))
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func (h *CompatHandler) agentRunUserColumn() string {
	if h.services.Schema.ColumnExists("agent_runs", "initiated_by_user_id") {
		return "initiated_by_user_id"
	}
	if h.services.Schema.ColumnExists("agent_runs", "created_by") {
		return "created_by"
	}
	return "initiated_by_user_id"
}

func (h *CompatHandler) ownsAgentRun(run map[string]any, userID int64) bool {
	ownerID := pickCompatInt64(run["initiatedByUserId"], 0)
	return ownerID == 0 || ownerID == userID
}

func (h *CompatHandler) buildAgentRunPlan(title string, payload map[string]any) map[string]any {
	selectedSkills := make([]string, 0)
	ids := parseIDArray(payload["selectedSkillIds"])
	if len(ids) > 0 && h.services.Schema.TableExists("agent_skills") {
		idValues := make([]int64, 0, len(ids))
		for _, value := range ids {
			if id := pickCompatInt64(value, 0); id > 0 {
				idValues = append(idValues, id)
			}
		}
		if len(idValues) > 0 {
			rows := make([]map[string]any, 0)
			_ = h.services.DB.Table("agent_skills").Select("name").Where("id IN ?", idValues).Scan(&rows).Error
			for _, row := range rows {
				if name := strings.TrimSpace(asString(row["name"])); name != "" {
					selectedSkills = append(selectedSkills, name)
				}
			}
		}
	}
	plan := map[string]any{
		"goal":           valueOr(title, "小说写作助手对话"),
		"intent":         "model_decides",
		"selectedSkills": selectedSkills,
		"availableTools": []string{
			"inspect_workspace",
			"read_current_target",
			"read_linked_documents",
			"search_workspace",
			"read_graph_snapshot",
			"derive_outline",
			"generate_chapter",
			"review_report",
			"write_workspace_artifact",
		},
		"principles": []string{
			"普通聊天直接回复",
			"只有缺少小说上下文或需要项目数据时才调用工具",
			"工具由模型逐步选择，不预设固定流程",
			"不假装读过未调用工具的数据",
			"角色/情感线/片段问题先定位章节，再读取证据片段，最后按章节顺序综合",
			"写作和审稿任务优先读取小说创作规则",
			"章节正文生成、续写、重写必须走专业章节生成链路，不由Agent聊天模型直接自由创作",
			"覆盖正文、批量修改大纲、删除资料等高风险操作必须先请求确认",
		},
	}
	if linked := parseIDArray(payload["linkedDocumentIds"]); len(linked) > 0 {
		plan["linkedDocumentIds"] = linked
	}
	return plan
}

func buildAgentRunTitle(userRequest string) string {
	request := strings.TrimSpace(userRequest)
	if request == "" {
		return "Agent 写作任务"
	}
	runes := []rune(request)
	if len(runes) > 40 {
		return string(runes[:40])
	}
	return request
}

func buildAgentRunContextSummary(payload map[string]any) string {
	parts := make([]string, 0, 4)
	if pickCompatInt64(payload["chapterId"], 0) > 0 {
		parts = append(parts, "当前目标为章节内容")
	}
	if pickCompatInt64(payload["documentId"], 0) > 0 {
		parts = append(parts, "当前目标为工作区文档")
	}
	if len(parseIDArray(payload["selectedSkillIds"])) > 0 {
		parts = append(parts, "已附带用户选择的 skills")
	}
	if linked := parseIDArray(payload["linkedDocumentIds"]); len(linked) > 0 {
		parts = append(parts, fmt.Sprintf("已关联 %d 个文档", len(linked)))
	}
	return strings.Join(parts, "；")
}

func agentRunSkillIDString(value any) string {
	ids := parseIDArray(value)
	if len(ids) == 0 {
		return ""
	}
	parts := make([]string, 0, len(ids))
	for _, item := range ids {
		id := pickCompatInt64(item, 0)
		if id > 0 {
			parts = append(parts, strconv.FormatInt(id, 10))
		}
	}
	return strings.Join(parts, ",")
}

func (h *CompatHandler) promptTimeColumn(kind string) string {
	return h.promptTimeColumnName(kind)
}

func (h *CompatHandler) columnExpr(table, column, fallback, alias string) string {
	if h.services.Schema.ColumnExists(table, column) {
		return fmt.Sprintf("COALESCE(%s, %s) AS %s", column, fallback, alias)
	}
	return fmt.Sprintf("%s AS %s", fallback, alias)
}

func (h *CompatHandler) aiModelDisplayNameExpr() string {
	if h.services.Schema.ColumnExists("ai_model", "display_name") {
		if h.services.Schema.ColumnExists("ai_model", "model_id") {
			return "COALESCE(display_name, model_id, '') AS displayName"
		}
		return "COALESCE(display_name, '') AS displayName"
	}
	if h.services.Schema.ColumnExists("ai_model", "model_id") {
		return "COALESCE(model_id, '') AS displayName"
	}
	return "'' AS displayName"
}

func (h *CompatHandler) promptContentExpr() string {
	if h.services.Schema.ColumnExists("prompt_templates", "content") {
		return "COALESCE(content, '') AS content"
	}
	if h.services.Schema.ColumnExists("prompt_templates", "template_content") {
		return "COALESCE(template_content, '') AS content"
	}
	return "'' AS content"
}

func (h *CompatHandler) promptFavoriteTableUsable() bool {
	return h.services.Schema.TableExists("prompt_template_favorites") &&
		h.services.Schema.ColumnExists("prompt_template_favorites", "template_id") &&
		h.services.Schema.ColumnExists("prompt_template_favorites", "user_id")
}

func (h *CompatHandler) promptTimeColumnName(kind string) string {
	preferred := kind + "_time"
	if h.services.Schema.ColumnExists("prompt_templates", preferred) {
		return preferred
	}
	fallback := kind + "_at"
	if h.services.Schema.ColumnExists("prompt_templates", fallback) {
		return fallback
	}
	return "NULL"
}

func (h *CompatHandler) promptFavoriteTimeColumnName() string {
	if h.services.Schema.ColumnExists("prompt_template_favorites", "created_time") {
		return "created_time"
	}
	return "created_at"
}

func (h *CompatHandler) novelDocumentTable() string {
	if h.services.Schema.TableExists("novel_document") {
		return "novel_document"
	}
	if h.services.Schema.TableExists("novel_documents") {
		return "novel_documents"
	}
	return ""
}

func (h *CompatHandler) ChapterPublish(c *gin.Context) {
	id := paramInt64(c, "chapterId")
	if _, err := h.services.Chapter.GetByID(id); err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	owns, err := h.services.Chapter.OwnsChapter(id, middleware.CurrentUserID(c))
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	if !owns {
		c.Status(http.StatusForbidden)
		return
	}
	chapter, err := h.services.Chapter.Publish(id)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	if strings.TrimSpace(chapter.Content) != "" && chapter.NovelID > 0 && chapter.ChapterNumber > 0 {
		if summary, _, summaryErr := h.generateChapterMemorySummary(c, *chapter, requestedModelFromRequest(c)); summaryErr == nil && strings.TrimSpace(summary) != "" {
			_, _ = h.services.Chapter.Update(id, map[string]any{"summary": summary})
			h.services.Chapter.SaveChapterSummary(chapter.NovelID, chapter.ChapterNumber, summary)
			chapter.Summary = summary
		}
	}
	c.JSON(http.StatusOK, chapter)
}

func (h *CompatHandler) ChapterSummarize(c *gin.Context) {
	id := paramInt64(c, "chapterId")
	chapter, err := h.services.Chapter.GetByID(id)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "章节不存在", "message": "未找到指定的章节"})
		return
	}
	if !requireChapterOwner(c, h.services, id) {
		return
	}
	if strings.TrimSpace(chapter.Content) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "章节内容为空", "message": "无法概要空章节"})
		return
	}
	modelID := requestedModelFromRequest(c)
	summary, extracted, err := h.generateChapterMemorySummary(c, *chapter, modelID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "概要章节失败", "message": err.Error()})
		return
	}
	if strings.TrimSpace(summary) != "" {
		_, _ = h.services.Chapter.Update(id, map[string]any{"summary": summary})
		h.services.Chapter.SaveChapterSummary(chapter.NovelID, chapter.ChapterNumber, summary)
	}
	if chapter.NovelID > 0 && chapter.ChapterNumber > 0 {
		_, _ = h.extractAndSaveGraphForChapter(c.Request.Context(), middleware.CurrentUserID(c), chapter.NovelID, chapter.ChapterNumber, map[string]any{
			"title":   chapter.Title,
			"content": chapter.Content,
		}, modelID)
	}
	c.JSON(http.StatusOK, gin.H{
		"message":        "章节概要完成",
		"chapterId":      id,
		"characterCount": lenCompatList(extracted["characterUpdates"]),
		"eventCount":     lenCompatList(extracted["eventUpdates"]),
		"summary":        summary,
	})
}

func requestedModelFromRequest(c *gin.Context) string {
	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	if payload == nil {
		return ""
	}
	return requestedModel(payload)
}

func (h *CompatHandler) generateChapterMemorySummary(c *gin.Context, chapter model.ChapterDetail, modelID string) (string, map[string]any, error) {
	return h.generateChapterMemorySummaryCtx(c.Request.Context(), middleware.CurrentUserID(c), chapter, modelID)
}

func (h *CompatHandler) generateChapterMemorySummaryCtx(ctx context.Context, userID int64, chapter model.ChapterDetail, modelID string) (string, map[string]any, error) {
	prompt := buildChapterMemoryExtractionPrompt(chapter)
	result, err := h.services.AI.Call(ctx, userID, prompt, h.baseModelIDForExtraction(modelID), nil, nil, "chapter_memory_extraction")
	if err != nil {
		fallback := fallbackChapterSummary(chapter)
		return fallback, map[string]any{"chapterSummary": fallback}, nil
	}
	extracted := parseAIJSONObject(result.Content)
	summary := firstPayloadText(extracted, "chapterSummary", "summary")
	if strings.TrimSpace(summary) == "" {
		summary = fallbackChapterSummary(chapter)
	}
	return trimCompatSummary(summary, 200), extracted, nil
}

func (h *CompatHandler) baseModelIDForExtraction(fallback string) string {
	fallback = strings.TrimSpace(fallback)
	if h == nil || h.services == nil || h.services.DB == nil || h.services.Schema == nil || !h.services.Schema.TableExists("ai_model") {
		return fallback
	}
	var modelID string
	_ = h.services.DB.Raw(`
		SELECT model_id
		FROM ai_model
		WHERE available = 1
		  AND (display_name = '基础模型' OR model_id = 'doubao-seed-1-8-251228')
		ORDER BY
		  CASE
		    WHEN display_name = '基础模型' THEN 0
		    WHEN model_id = 'doubao-seed-1-8-251228' THEN 1
		    ELSE 2
		  END,
		  sort_order ASC,
		  id ASC
		LIMIT 1
	`).Scan(&modelID).Error
	if strings.TrimSpace(modelID) != "" {
		return strings.TrimSpace(modelID)
	}
	return fallback
}

func buildChapterMemoryExtractionPrompt(chapter model.ChapterDetail) string {
	return fmt.Sprintf(`请分析第%d章正文，严格只输出JSON，不要markdown。
{
  "characterUpdates": [
    {"name": "角色名", "roleTag": "PROTAGONIST/ANTAGONIST/MAJOR/SUPPORT/CAMEO", "status": "当前状态"}
  ],
  "eventUpdates": [
    {"summary": "事件摘要", "importance": 5}
  ],
  "foreshadowingUpdates": [],
  "worldviewUpdates": [],
  "protagonistStatus": {
    "realm": "当前境界",
    "skills": [],
    "equipment": [],
    "location": "当前位置",
    "currentGoal": "当前目标",
    "relationships": {}
  },
  "chapterSummary": "100-200字章节概括文字",
  "worldEntities": []
}

章节标题：%s
章节内容：
%s`, chapter.ChapterNumber, chapter.Title, summarizeCompatText(chapter.Content, 8000))
}

func fallbackChapterSummary(chapter model.ChapterDetail) string {
	content := strings.TrimSpace(chapter.Content)
	if content == "" {
		return fmt.Sprintf("第%d章暂无内容", chapter.ChapterNumber)
	}
	runes := []rune(content)
	if len(runes) > 197 {
		content = string(runes[:197]) + "..."
	}
	return fmt.Sprintf("第%d章：%s", chapter.ChapterNumber, content)
}

func trimCompatSummary(summary string, maxLength int) string {
	summary = strings.TrimSpace(summary)
	runes := []rune(summary)
	if maxLength <= 0 || len(runes) <= maxLength {
		return summary
	}
	cut := -1
	for i, r := range runes {
		if i > maxLength {
			break
		}
		if r == '。' {
			cut = i
		}
	}
	if cut > int(float64(maxLength)*0.7) {
		return string(runes[:cut+1])
	}
	return string(runes[:maxLength-3]) + "..."
}

func lenCompatList(value any) int {
	switch v := value.(type) {
	case []any:
		return len(v)
	case []map[string]any:
		return len(v)
	default:
		return 0
	}
}

func (h *CompatHandler) ImportPreview(c *gin.Context) {
	file, header, err := c.Request.FormFile("file")
	if err != nil {
		response.Error(c, http.StatusBadRequest, "文件不能为空")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "读取文件失败", "message": err.Error()})
		return
	}
	result, err := h.services.Import.Preview(service.ImportFile{Name: header.Filename, Data: data})
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *CompatHandler) ImportChapters(c *gin.Context) {
	novelID := paramInt64(c, "novelId")
	if !h.ensureNovelOwner(c, novelID, middleware.CurrentUserID(c)) {
		return
	}
	var payload struct {
		Chapters              []map[string]any `json:"chapters"`
		AutoSplitLongChapters bool             `json:"autoSplitLongChapters"`
	}
	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求体格式错误", "message": err.Error()})
		return
	}
	result, err := h.services.Import.ImportChapters(novelID, payload.Chapters, payload.AutoSplitLongChapters)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *CompatHandler) ImportPostProcess(c *gin.Context) {
	novelID := paramInt64(c, "novelId")
	if !h.ensureNovelOwner(c, novelID, middleware.CurrentUserID(c)) {
		return
	}
	var payload struct {
		ChapterIDs     []int64 `json:"chapterIds"`
		BuildMemory    *bool   `json:"buildMemory"`
		BuildGraph     *bool   `json:"buildGraph"`
		PreferredModel string  `json:"preferredModel"`
	}
	_ = c.ShouldBindJSON(&payload)
	buildMemory := true
	buildGraph := true
	if payload.BuildMemory != nil {
		buildMemory = *payload.BuildMemory
	}
	if payload.BuildGraph != nil {
		buildGraph = *payload.BuildGraph
	}
	result, err := h.postProcessImportedChapters(c, novelID, payload.ChapterIDs, buildMemory, buildGraph, payload.PreferredModel)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *CompatHandler) postProcessImportedChapters(c *gin.Context, novelID int64, chapterIDs []int64, buildMemory, buildGraph bool, preferredModel string) (map[string]any, error) {
	if len(chapterIDs) == 0 {
		return nil, errors.New("没有可处理的导入章节")
	}
	if !buildMemory && !buildGraph {
		return map[string]any{
			"processedCount":       0,
			"memoryProcessedCount": 0,
			"graphProcessedCount":  0,
			"warnings":             []string{"未选择任何后处理项"},
			"message":              "已跳过 AI 后处理",
		}, nil
	}

	chapters := make([]model.ChapterDetail, 0, len(chapterIDs))
	if err := h.services.DB.Raw(`
		SELECT id, novel_id, title, COALESCE(content, '') AS content, COALESCE(summary, '') AS summary,
		       COALESCE(chapter_number, 0) AS chapter_number, COALESCE(word_count, 0) AS word_count,
		       COALESCE(status, 'DRAFT') AS status
		FROM chapters
		WHERE novel_id = ? AND id IN ?
		ORDER BY chapter_number ASC, id ASC
	`, novelID, chapterIDs).Scan(&chapters).Error; err != nil {
		return nil, err
	}
	if len(chapters) == 0 {
		return nil, errors.New("没有找到匹配的导入章节")
	}

	warnings := make([]string, 0)
	memoryProcessedCount := 0
	graphProcessedCount := 0
	userID := middleware.CurrentUserID(c)

	if buildMemory {
		for _, chapter := range chapters {
			summary, _, err := h.generateChapterMemorySummary(c, chapter, preferredModel)
			if err != nil {
				warnings = append(warnings, fmt.Sprintf("第%d章摘要/记忆抽取失败：%s", chapter.ChapterNumber, err.Error()))
				continue
			}
			if strings.TrimSpace(summary) != "" {
				if _, updateErr := h.services.Chapter.Update(chapter.ID, map[string]any{"summary": summary}); updateErr != nil {
					warnings = append(warnings, fmt.Sprintf("第%d章摘要保存失败：%s", chapter.ChapterNumber, updateErr.Error()))
					continue
				}
				h.services.Chapter.SaveChapterSummary(novelID, chapter.ChapterNumber, summary)
			}
			memoryProcessedCount++
		}
	}

	if buildGraph {
		for _, chapter := range chapters {
			_, err := h.extractAndSaveGraphForChapter(c.Request.Context(), userID, novelID, chapter.ChapterNumber, map[string]any{
				"title":   chapter.Title,
				"content": chapter.Content,
			}, preferredModel)
			if err != nil {
				warnings = append(warnings, fmt.Sprintf("第%d章图谱关系抽取未完成：%s", chapter.ChapterNumber, err.Error()))
				continue
			}
			graphProcessedCount++
		}
	}

	return map[string]any{
		"processedCount":       len(chapters),
		"memoryProcessedCount": memoryProcessedCount,
		"graphProcessedCount":  graphProcessedCount,
		"warnings":             warnings,
		"estimatedCredits":     h.estimatePostProcessCredits(chapters, preferredModel, buildMemory, buildGraph),
		"message":              "导入后 AI 抽取已完成，实际字数点消耗以模型输入输出为准。",
	}, nil
}

func (h *CompatHandler) estimatePostProcessCredits(chapters []model.ChapterDetail, preferredModel string, buildMemory, buildGraph bool) map[string]any {
	out := map[string]any{}
	if !buildMemory && !buildGraph {
		return out
	}
	modelConfig, err := h.services.AI.ResolveModel(h.baseModelIDForExtraction(preferredModel))
	if err != nil {
		return out
	}
	summaryInputChars := 0
	graphInputChars := 0
	for _, chapter := range chapters {
		contentLen := len([]rune(chapter.Content))
		if contentLen > 8000 {
			contentLen = 8000
		}
		summaryInputChars += contentLen
		if contentLen > 5000 {
			graphInputChars += 5000
		} else {
			graphInputChars += contentLen
		}
	}
	if buildMemory {
		out["memoryEstimate"] = h.services.AI.CalculateCost(modelConfig, summaryInputChars, len(chapters)*1800)
	}
	if buildGraph {
		output := len(chapters) * 800
		if output < 1200 {
			output = 1200
		}
		out["graphEstimate"] = h.services.AI.CalculateCost(modelConfig, graphInputChars, output)
	}
	return out
}

func (h *CompatHandler) FinalizeImportedNovel(c *gin.Context) {
	novelID := paramInt64(c, "novelId")
	if !h.ensureNovelOwner(c, novelID, middleware.CurrentUserID(c)) {
		return
	}
	payload := map[string]any{}
	_ = c.ShouldBindJSON(&payload)
	chapterIDs := int64SliceFromAny(payload["chapterIds"])
	preferredModel := asString(payload["preferredModel"])

	result, err := h.finalizeImportedNovelEnhanced(c.Request.Context(), middleware.CurrentUserID(c), novelID, chapterIDs, payload)
	if err == nil {
		c.JSON(http.StatusOK, result)
		return
	}

	fallbackResult, fallbackErr := h.services.Import.FinalizeImportedNovel(novelID, chapterIDs, preferredModel)
	if fallbackErr != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "导入小说结构初始化失败", "message": fallbackErr.Error(), "enhancedError": err.Error()})
		return
	}
	fallbackResult["enhanced"] = false
	fallbackResult["warnings"] = []string{"AI拆书初始化失败，已回退到基础卷规划: " + err.Error()}
	c.JSON(http.StatusOK, fallbackResult)
}

func (h *CompatHandler) finalizeImportedNovelEnhanced(ctx context.Context, userID, novelID int64, chapterIDs []int64, payload map[string]any) (map[string]any, error) {
	novel := map[string]any{}
	_ = h.services.DB.Raw(`
		SELECT id, COALESCE(title, '') AS title, COALESCE(description, '') AS description,
		       COALESCE(outline, '') AS outline, COALESCE(target_total_chapters, 0) AS target_total_chapters,
		       COALESCE(total_word_target, 0) AS total_word_target, COALESCE(planned_volume_count, 0) AS planned_volume_count
		FROM novels WHERE id = ? LIMIT 1
	`, novelID).Scan(&novel).Error
	if len(novel) == 0 {
		return nil, fmt.Errorf("小说不存在: %d", novelID)
	}
	chapters, err := h.importedNovelChapters(novelID, chapterIDs)
	if err != nil {
		return nil, err
	}
	if len(chapters) == 0 {
		return nil, errors.New("没有可用于拆书的导入章节")
	}
	chapterSamples := buildImportedChapterSamples(chapters, 32000)
	outlineText, err := h.inferImportedNovelOutline(ctx, userID, novel, chapters, chapterSamples, payload)
	if err != nil {
		return nil, err
	}
	outlineID, outline, err := h.saveImportedNovelOutline(userID, novel, chapters, outlineText, chapterSamples)
	if err != nil {
		return nil, err
	}
	volumeCount := pickCompatInt(payload["volumeCount"], 0)
	if volumeCount <= 0 {
		volumeCount = pickCompatInt(novel["planned_volume_count"], 0)
	}
	if volumeCount <= 0 {
		volumeCount = estimateImportedVolumeCount(len(chapters))
	}
	volumePayload := copyMap(payload)
	volumePayload["importedNovel"] = true
	volumes, err := h.generateConfirmedOutlineVolumes(ctx, userID, novelID, outlineID, volumeCount, volumePayload, outline)
	if err != nil {
		return nil, err
	}
	profileSummary := h.generateImportedVolumeProfiles(ctx, userID, volumes, payload)
	activeVolumeID := any(nil)
	activeVolumeNumber := any(nil)
	if len(volumes) > 0 {
		activeVolumeID = firstNonNil(volumes[0], "id")
		activeVolumeNumber = firstNonNil(volumes[0], "volume_number", "volumeNumber")
	}
	return map[string]any{
		"novelId":                   novelID,
		"outlineId":                 outlineID,
		"importedChapterCount":      len(chapters),
		"importedWordCount":         sumImportedChapterWords(chapters),
		"targetTotalChapters":       firstNonNil(novel, "target_total_chapters"),
		"plannedVolumeCount":        volumeCount,
		"volumeCount":               len(volumes),
		"activeVolumeId":            activeVolumeID,
		"activeVolumeNumber":        activeVolumeNumber,
		"samplingStrategy":          "front-middle-back",
		"usedFallbackVolumes":       false,
		"enhanced":                  true,
		"profileGeneratedCount":     profileSummary.GeneratedCount,
		"profileGeneratedVolumes":   profileSummary.SuccessVolumes,
		"profileGenerationWarnings": profileSummary.Warnings,
		"message":                   "导入小说拆书、大纲、卷规划与本卷人设初始化完成。",
	}, nil
}

type importedChapterRow struct {
	ID            int64
	ChapterNumber int
	Title         string
	Summary       string
	Content       string
	WordCount     int
}

type importedProfileGenerationSummary struct {
	GeneratedCount int
	SuccessVolumes int
	Warnings       []string
}

func (h *CompatHandler) importedNovelChapters(novelID int64, chapterIDs []int64) ([]importedChapterRow, error) {
	rows := make([]importedChapterRow, 0)
	query := h.services.DB.Table("chapters").
		Select("id, chapter_number, COALESCE(title, '') AS title, COALESCE(summary, '') AS summary, COALESCE(content, '') AS content, COALESCE(word_count, 0) AS word_count").
		Where("novel_id = ?", novelID).
		Order("chapter_number ASC, id ASC")
	if len(chapterIDs) > 0 {
		query = query.Where("id IN ?", chapterIDs)
	}
	if err := query.Scan(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func (h *CompatHandler) inferImportedNovelOutline(ctx context.Context, userID int64, novel map[string]any, chapters []importedChapterRow, chapterSamples string, payload map[string]any) (string, error) {
	variables := map[string]any{
		"novel_title":         asString(novel["title"]),
		"title":               asString(novel["title"]),
		"novel_description":   asString(novel["description"]),
		"description":         asString(novel["description"]),
		"chapter_count":       len(chapters),
		"imported_word_count": sumImportedChapterWords(chapters),
		"chapter_samples":     chapterSamples,
	}
	template := managedPromptContent(h.services, "import.novel_outline.infer.v1")
	if strings.TrimSpace(template) == "" {
		template = `你是资深长篇小说拆书编辑。请根据导入章节抽样，为《{{novel_title}}》推断完整全书大纲。

小说简介：{{novel_description}}
导入章节数：{{chapter_count}}
导入字数：{{imported_word_count}}

章节抽样：
{{chapter_samples}}

请输出可用于后续续写的中文大纲，必须包含作品定位、主线目标、核心冲突、主要角色关系、已发生剧情、未解决悬念和后续方向。`
	}
	prompt := renderPromptTemplate(template, variables)
	result, err := h.services.AI.CallWithConfig(ctx, userID, prompt, requestedModelDeep(payload), aiRequestConfig(payload), optionalInt(payload["maxTokens"]), optionalFloat(payload["temperature"]), "import_novel_outline_infer")
	if err != nil {
		if strings.TrimSpace(result.ErrorMessage) != "" {
			return "", fmt.Errorf("导入大纲推断失败: %s", result.ErrorMessage)
		}
		return "", fmt.Errorf("导入大纲推断失败: %w", err)
	}
	if strings.TrimSpace(result.Content) == "" {
		return "", errors.New("导入大纲推断失败: AI返回为空")
	}
	return strings.TrimSpace(result.Content), nil
}

func (h *CompatHandler) saveImportedNovelOutline(userID int64, novel map[string]any, chapters []importedChapterRow, outlineText, chapterSamples string) (int64, map[string]any, error) {
	novelID := pickCompatInt64(novel["id"], 0)
	if novelID <= 0 {
		return 0, nil, errors.New("小说ID无效")
	}
	updates := map[string]any{"updated_at": time.Now()}
	if h.services.Schema.ColumnExists("novels", "outline") {
		updates["outline"] = outlineText
	}
	if h.services.Schema.ColumnExists("novels", "creation_stage") {
		updates["creation_stage"] = "OUTLINE_CONFIRMED"
	}
	if err := h.services.DB.Table("novels").Where("id = ?", novelID).Updates(updates).Error; err != nil {
		return 0, nil, err
	}
	if !h.services.Schema.TableExists("novel_outlines") {
		return 0, nil, errors.New("novel_outlines 表不存在，无法保存导入大纲")
	}
	targetChapters := pickCompatInt(novel["target_total_chapters"], 0)
	if targetChapters <= 0 {
		targetChapters = len(chapters)
	}
	targetWords := pickCompatInt(novel["total_word_target"], 0)
	record := map[string]any{
		"novel_id":             novelID,
		"title":                firstNonBlankString(asString(novel["title"])+" 导入拆书大纲", "导入拆书大纲"),
		"genre":                asString(novel["genre"]),
		"basic_idea":           asString(novel["description"]),
		"plot_structure":       outlineText,
		"target_chapter_count": targetChapters,
		"target_word_count":    targetWords,
		"status":               "CONFIRMED",
		"is_ai_generated":      true,
		"last_modified_by_ai":  time.Now().Format("2006-01-02 15:04:05"),
		"created_by":           userID,
		"created_at":           time.Now(),
		"updated_at":           time.Now(),
	}
	if h.services.Schema.ColumnExists("novel_outlines", "react_decision_log") {
		record["react_decision_log"] = truncateRunes(chapterSamples, 4000)
	}
	if err := h.services.DB.Table("novel_outlines").Create(record).Error; err != nil {
		return 0, nil, err
	}
	var outlineID int64
	_ = h.services.DB.Raw(`SELECT LAST_INSERT_ID()`).Scan(&outlineID).Error
	outline := map[string]any{
		"id":                   outlineID,
		"novel_id":             novelID,
		"plot_structure":       outlineText,
		"basic_idea":           record["basic_idea"],
		"target_chapter_count": targetChapters,
		"imported_novel":       true,
	}
	return outlineID, outline, nil
}

func (h *CompatHandler) generateImportedVolumeProfiles(ctx context.Context, userID int64, volumes []map[string]any, payload map[string]any) importedProfileGenerationSummary {
	summary := importedProfileGenerationSummary{Warnings: []string{}}
	if len(volumes) == 0 {
		return summary
	}
	handler := NewVolumeHandler(h.services)
	sem := make(chan struct{}, 3)
	var wg sync.WaitGroup
	var mu sync.Mutex
	for _, volume := range volumes {
		volumeID := pickCompatInt64(firstNonNil(volume, "id"), 0)
		if volumeID <= 0 {
			continue
		}
		wg.Add(1)
		go func(v map[string]any, id int64) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			profilePayload := copyMap(payload)
			profilePayload["userRequirement"] = firstNonBlankString(
				asString(payload["profileRequirement"]),
				asString(payload["userRequirement"]),
				"这是导入小说初始化，请尽量从原文已有内容提取本卷真实人设，不要凭空新增无依据角色。",
			)
			result, err := handler.generateVolumeCharacterProfilesForVolume(ctx, userID, id, profilePayload)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				summary.Warnings = append(summary.Warnings, fmt.Sprintf("%s 人设提取失败: %s", asString(v["title"]), err.Error()))
				return
			}
			summary.SuccessVolumes++
			summary.GeneratedCount += pickCompatInt(result["count"], 0)
		}(volume, volumeID)
	}
	wg.Wait()
	return summary
}

func buildImportedChapterSamples(chapters []importedChapterRow, maxChars int) string {
	if maxChars <= 0 {
		maxChars = 32000
	}
	selected := selectImportedSampleChapters(chapters)
	var builder strings.Builder
	for _, chapter := range selected {
		part := fmt.Sprintf("【第%d章】%s\n摘要：%s\n正文节选：\n%s\n\n",
			chapter.ChapterNumber,
			chapter.Title,
			firstNonBlankString(chapter.Summary, "无"),
			truncateRunes(strings.TrimSpace(chapter.Content), 1600),
		)
		if builder.Len()+len([]byte(part)) > maxChars && builder.Len() > 0 {
			break
		}
		builder.WriteString(part)
	}
	return builder.String()
}

func selectImportedSampleChapters(chapters []importedChapterRow) []importedChapterRow {
	if len(chapters) <= 24 {
		return chapters
	}
	seen := map[int]bool{}
	result := make([]importedChapterRow, 0, 24)
	addRange := func(start, end int) {
		if start < 0 {
			start = 0
		}
		if end > len(chapters) {
			end = len(chapters)
		}
		for i := start; i < end; i++ {
			if !seen[i] {
				seen[i] = true
				result = append(result, chapters[i])
			}
		}
	}
	addRange(0, 8)
	mid := len(chapters) / 2
	addRange(mid-4, mid+4)
	addRange(len(chapters)-8, len(chapters))
	sort.Slice(result, func(i, j int) bool {
		return result[i].ChapterNumber < result[j].ChapterNumber
	})
	return result
}

func sumImportedChapterWords(chapters []importedChapterRow) int {
	total := 0
	for _, chapter := range chapters {
		if chapter.WordCount > 0 {
			total += chapter.WordCount
		} else {
			total += countImportedTextUnits(chapter.Content)
		}
	}
	return total
}

func countImportedTextUnits(content string) int {
	count := 0
	for _, r := range content {
		if r == '\n' || r == '\r' || r == '\t' || r == ' ' || r == '　' {
			continue
		}
		count++
	}
	return count
}

func estimateImportedVolumeCount(chapterCount int) int {
	switch {
	case chapterCount >= 240:
		return 8
	case chapterCount >= 180:
		return 6
	case chapterCount >= 120:
		return 5
	case chapterCount >= 60:
		return 4
	case chapterCount >= 25:
		return 3
	default:
		return 2
	}
}

func int64SliceFromAny(value any) []int64 {
	switch typed := value.(type) {
	case []int64:
		return typed
	case []int:
		result := make([]int64, 0, len(typed))
		for _, item := range typed {
			result = append(result, int64(item))
		}
		return result
	case []float64:
		result := make([]int64, 0, len(typed))
		for _, item := range typed {
			result = append(result, int64(item))
		}
		return result
	case []any:
		result := make([]int64, 0, len(typed))
		for _, item := range typed {
			if id := pickCompatInt64(item, 0); id > 0 {
				result = append(result, id)
			}
		}
		return result
	default:
		return nil
	}
}

func (h *CompatHandler) WritableNovels(c *gin.Context) {
	rows := make([]map[string]any, 0)
	if !h.services.Schema.TableExists("novels") {
		c.JSON(http.StatusOK, rows)
		return
	}
	userID := middleware.CurrentUserID(c)
	ownerWhere, ownerArgs := h.compatNovelOwnerWhere("n.", userID)
	creationStageFilter := "1 = 1"
	if h.services.Schema.ColumnExists("novels", "creation_stage") {
		creationStageFilter = "COALESCE(n.creation_stage, '') <> 'OUTLINE_PENDING'"
	}
	if err := h.services.DB.Raw(`
		SELECT n.id, n.title, COALESCE(n.subtitle, '') AS subtitle,
		       `+h.columnExpr("novels", "author_id", "0", "authorId")+`,
		       `+h.columnExpr("novels", "created_by", "0", "createdBy")+`,
		       COALESCE(n.description, '') AS description,
		       COALESCE(n.genre, '') AS genre,
		       COALESCE(n.status, 'DRAFT') AS status,
		       `+h.columnExpr("novels", "creation_stage", "''", "creationStage")+`,
		       COALESCE(n.word_count, 0) AS wordCount,
		       COALESCE(n.chapter_count, 0) AS chapterCount,
		       n.created_at AS createdAt,
		       n.updated_at AS updatedAt
		FROM novels n
		WHERE `+ownerWhere+`
		  AND COALESCE(n.outline, '') <> ''
		  AND `+creationStageFilter+`
		ORDER BY n.updated_at DESC, n.id DESC
	`, ownerArgs...).Scan(&rows).Error; err != nil {
		response.Error(c, http.StatusInternalServerError, err.Error())
		return
	}
	c.JSON(http.StatusOK, rows)
}

type nextVolumeBlueprintContext struct {
	existing          []map[string]any
	last              map[string]any
	nextVolumeNumber  int
	nextChapterStart  int
	chaptersPerVolume int
	totalChapters     int
}

func (h *CompatHandler) loadNextVolumeBlueprintSource(novelID int64) (map[string]any, map[string]any, error) {
	novel := map[string]any{}
	_ = h.services.DB.Raw(`
		SELECT id, COALESCE(title, '') AS title, COALESCE(description, '') AS description,
		       COALESCE(outline, '') AS outline, COALESCE(target_total_chapters, 0) AS target_total_chapters,
		       COALESCE(total_word_target, 0) AS total_word_target, COALESCE(planned_volume_count, 0) AS planned_volume_count
		FROM novels WHERE id = ? LIMIT 1
	`, novelID).Scan(&novel).Error
	if len(novel) == 0 {
		return nil, nil, fmt.Errorf("小说不存在: %d", novelID)
	}

	fullOutline := fullOutlineContext(h.services.DB, novelID)
	if fullOutline == "" {
		return nil, nil, errors.New("请先生成并确认全书大纲")
	}

	outline := map[string]any{}
	_ = h.services.DB.Raw(`
		SELECT id, novel_id, COALESCE(basic_idea, '') AS basic_idea,
		       COALESCE(target_chapter_count, 0) AS target_chapter_count,
		       COALESCE(plot_structure, '') AS plot_structure, COALESCE(status, 'DRAFT') AS status,
		       COALESCE(imported_novel, 0) AS imported_novel
		FROM novel_outlines
		WHERE novel_id = ?
		ORDER BY CASE WHEN status = 'CONFIRMED' THEN 0 ELSE 1 END, id DESC
		LIMIT 1
	`, novelID).Scan(&outline).Error
	if len(outline) == 0 {
		outline = map[string]any{
			"novel_id":       novelID,
			"plot_structure": fullOutline,
		}
	}
	if strings.TrimSpace(asString(outline["plot_structure"])) == "" {
		outline["plot_structure"] = fullOutline
	}
	return novel, outline, nil
}

func (h *CompatHandler) prepareNextVolumeBlueprintContext(novel, outline map[string]any, payload map[string]any) (*nextVolumeBlueprintContext, error) {
	existing := make([]map[string]any, 0)
	_ = h.services.DB.Raw(`
		SELECT id, novel_id, COALESCE(volume_number, 0) AS volume_number,
		       COALESCE(title, '') AS title, COALESCE(theme, '') AS theme,
		       COALESCE(content_outline, '') AS content_outline,
		       COALESCE(chapter_start, 0) AS chapter_start, COALESCE(chapter_end, 0) AS chapter_end
		FROM novel_volumes
		WHERE novel_id = ?
		ORDER BY volume_number ASC, chapter_start ASC, id ASC
	`, novel["id"]).Scan(&existing).Error
	if len(existing) == 0 {
		return nil, errors.New("当前小说还没有可承接的卷")
	}

	// Preview generation must not update the database just to move the volume
	// boundary. Use the last written chapter as an in-memory boundary instead;
	// the actual COMPLETED update is performed only when the writer confirms the
	// edited blueprint.
	last := copyMap(existing[len(existing)-1])
	chapterStart := pickCompatInt(firstNonNil(last, "chapter_start", "chapterStart"), 1)
	chapterEnd := pickCompatInt(firstNonNil(last, "chapter_end", "chapterEnd"), 0)
	if lastWritten := h.lastWrittenChapterInVolume(novelIDFromRow(novel), last); lastWritten >= chapterStart && lastWritten < chapterEnd {
		last["chapter_end"] = lastWritten
	}
	nextVolumeNumber := pickCompatInt(firstNonNil(last, "volume_number", "volumeNumber"), len(existing)) + 1
	lastChapterEnd := pickCompatInt(firstNonNil(last, "chapter_end", "chapterEnd"), 0)
	nextChapterStart := lastChapterEnd + 1
	if nextChapterStart <= 1 {
		nextChapterStart = pickCompatInt(firstNonNil(last, "chapter_start", "chapterStart"), 0) + currentVolumeChapterCount(novel, outline, payload, 100)
	}

	totalChapters := pickCompatInt(novel["target_total_chapters"], 0)
	if totalChapters <= 0 {
		totalChapters = pickCompatInt(outline["target_chapter_count"], 0)
	}
	if totalChapters > 0 && lastChapterEnd >= totalChapters {
		return nil, fmt.Errorf("当前卷已经是最终卷，目标总章节已覆盖到第%d章", lastChapterEnd)
	}

	chaptersPerVolume := currentVolumeChapterCount(novel, outline, payload, totalChapters)
	if chaptersPerVolume <= 0 {
		chaptersPerVolume = 30
	}
	if totalChapters > 0 && nextChapterStart+chaptersPerVolume-1 > totalChapters {
		chaptersPerVolume = totalChapters - nextChapterStart + 1
	}
	if chaptersPerVolume <= 0 {
		return nil, errors.New("当前卷已经结束，暂无可规划的下一卷章节范围")
	}

	return &nextVolumeBlueprintContext{
		existing:          existing,
		last:              last,
		nextVolumeNumber:  nextVolumeNumber,
		nextChapterStart:  nextChapterStart,
		chaptersPerVolume: chaptersPerVolume,
		totalChapters:     totalChapters,
	}, nil
}

func novelIDFromRow(novel map[string]any) int64 {
	if novel == nil {
		return 0
	}
	return pickCompatInt64(firstNonNil(novel, "id", "novel_id", "novelId"), 0)
}

func (h *CompatHandler) lastWrittenChapterInVolume(novelID int64, volume map[string]any) int {
	if h == nil || h.services == nil || h.services.DB == nil || h.services.Schema == nil || novelID <= 0 || volume == nil {
		return 0
	}
	if !h.services.Schema.TableExists("chapters") || !h.services.Schema.ColumnExists("chapters", "content") {
		return 0
	}
	start := pickCompatInt(firstNonNil(volume, "chapter_start", "chapterStart"), 1)
	end := pickCompatInt(firstNonNil(volume, "chapter_end", "chapterEnd"), 0)
	if start <= 0 || end < start {
		return 0
	}
	var lastWritten int
	_ = h.services.DB.Raw(`
		SELECT COALESCE(MAX(chapter_number), 0)
		FROM chapters
		WHERE novel_id = ?
		  AND chapter_number >= ?
		  AND chapter_number <= ?
		  AND CHAR_LENGTH(TRIM(COALESCE(content, ''))) > 0
	`, novelID, start, end).Scan(&lastWritten).Error
	return lastWritten
}

func (h *CompatHandler) findNextVolumeAfter(novelID, volumeID int64) map[string]any {
	if h == nil || h.services == nil || h.services.DB == nil || novelID <= 0 || volumeID <= 0 {
		return nil
	}
	// Keep the current volume number in a typed value. Scanning a single-column
	// result into map[string]any is driver-dependent and can leave the value at
	// zero. In that case volume 1 is incorrectly returned as the "next" volume
	// and the AI generation request is skipped.
	var current struct {
		VolumeNumber int64 `gorm:"column:volume_number"`
	}
	currentResult := h.services.DB.Raw(`
		SELECT volume_number
		FROM novel_volumes
		WHERE id = ? AND novel_id = ?
		LIMIT 1
	`, volumeID, novelID).Scan(&current)
	if currentResult.Error != nil || currentResult.RowsAffected == 0 {
		return nil
	}

	next := map[string]any{}
	nextResult := h.services.DB.Raw(`
		SELECT id, novel_id, volume_number, title, theme, description,
		       content_outline, chapter_start, chapter_end, status
		FROM novel_volumes
		WHERE novel_id = ? AND volume_number > ? AND id <> ?
		ORDER BY volume_number ASC, chapter_start ASC, id ASC
		LIMIT 1
	`, novelID, current.VolumeNumber, volumeID).Scan(&next)
	if nextResult.Error != nil || nextResult.RowsAffected == 0 || len(next) == 0 {
		return nil
	}
	return next
}

// NextVolumeBlueprintStream generates a next-volume blueprint without saving
// it. The client can show the model output while it is arriving and let the
// writer edit or regenerate it before confirmation.
func (h *CompatHandler) NextVolumeBlueprintStream(c *gin.Context) {
	setSSEHeaders(c)
	novelID := paramInt64(c, "novelId")
	if novelID <= 0 {
		writeSSERaw(c, "error", "小说ID无效")
		c.Writer.Flush()
		return
	}
	if !requireNovelOwner(c, h.services, novelID) {
		return
	}

	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	if payload == nil {
		payload = map[string]any{}
	}

	if boolFromAny(payload["forceCloseCurrentVolume"]) {
		volumeID := pickCompatInt64(firstNonNil(payload, "forceCloseVolumeId", "currentVolumeId", "force_close_volume_id"), 0)
		if existingNext := h.findNextVolumeAfter(novelID, volumeID); len(existingNext) > 0 {
			content := strings.TrimSpace(firstPayloadText(existingNext, "content_outline", "contentOutline"))
			if content != "" {
				writeSSERaw(c, "status", "下一卷已经存在，正在加载已有蓝图...")
				writeSSERaw(c, "chunk", content)
				writeSSERaw(c, "done", "completed")
				c.Writer.Flush()
				return
			}
		}
		// This endpoint is preview-only. Do not mark the current volume
		// COMPLETED before the writer has approved the generated blueprint.
		// prepareNextVolumeBlueprintContext derives the next start chapter from
		// the last written chapter in memory.
	}

	novel, outline, err := h.loadNextVolumeBlueprintSource(novelID)
	if err != nil {
		writeSSERaw(c, "error", err.Error())
		c.Writer.Flush()
		return
	}
	planContext, err := h.prepareNextVolumeBlueprintContext(novel, outline, payload)
	if err != nil {
		writeSSERaw(c, "error", err.Error())
		c.Writer.Flush()
		return
	}

	writeSSERaw(c, "status", fmt.Sprintf("正在生成第%d卷蓝图...", planContext.nextVolumeNumber))
	c.Writer.Flush()
	messages := h.buildNextVolumeBlueprintMessages(
		novel,
		outline,
		planContext.existing,
		payload,
		planContext.nextVolumeNumber,
		planContext.nextChapterStart,
		planContext.chaptersPerVolume,
	)
	_, err = h.services.AI.StreamMessagesWithConfig(c.Request.Context(), middleware.CurrentUserID(c), messages, requestedModelDeep(payload), aiRequestConfig(payload), optionalInt(payload["maxTokens"]), optionalFloat(payload["temperature"]), "next_volume_blueprint_preview", func(chunk string) error {
		writeSSERaw(c, "chunk", chunk)
		c.Writer.Flush()
		return nil
	})
	if err != nil {
		writeSSERaw(c, "error", err.Error())
		c.Writer.Flush()
		return
	}
	writeSSERaw(c, "done", "completed")
	c.Writer.Flush()
}

// ConfirmNextVolumeBlueprint persists the exact Markdown currently shown in
// the preview dialog. It intentionally does not ask the model to generate a
// second copy, so manual edits are preserved byte-for-byte in content_outline.
func (h *CompatHandler) ConfirmNextVolumeBlueprint(c *gin.Context) {
	novelID := paramInt64(c, "novelId")
	if !requireNovelOwner(c, h.services, novelID) {
		return
	}
	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	if payload == nil {
		payload = map[string]any{}
	}
	blueprint := strings.TrimSpace(firstPayloadText(payload, "blueprint", "contentOutline", "content_outline"))
	if blueprint == "" {
		resultError(c, "下一卷蓝图不能为空")
		return
	}

	volumeID := pickCompatInt64(firstNonNil(payload, "forceCloseVolumeId", "currentVolumeId", "force_close_volume_id"), 0)
	if existingNext := h.findNextVolumeAfter(novelID, volumeID); len(existingNext) > 0 {
		resultSuccess(c, gin.H{
			"volume":  existingNext,
			"volumes": []map[string]any{existingNext},
			"message": "下一卷已经存在，已保留现有蓝图",
		})
		return
	}

	novel, outline, err := h.loadNextVolumeBlueprintSource(novelID)
	if err != nil {
		resultError(c, err.Error())
		return
	}
	planContext, err := h.prepareNextVolumeBlueprintContext(novel, outline, payload)
	if err != nil {
		resultError(c, err.Error())
		return
	}
	plan, err := parseMarkdownVolumeBlueprint(blueprint, planContext.nextVolumeNumber)
	if err != nil {
		resultError(c, "解析下一卷蓝图失败: "+err.Error())
		return
	}
	// Validate and parse the writer's exact draft before changing the current
	// volume. This keeps a malformed draft or a parse error retryable and makes
	// preview generation side-effect free until this confirmation request.
	if err := h.forceCloseVolumeBeforeNextGeneration(novelID, volumeID); err != nil {
		resultError(c, "提前结束当前卷失败: "+err.Error())
		return
	}
	// Keep the exact text the writer approved, while still using the parsed
	// title/theme fields for the volume metadata columns.
	plan["contentOutline"] = blueprint

	volumes, err := h.saveNextVolumeBlueprint(
		c.Request.Context(),
		middleware.CurrentUserID(c),
		novelID,
		pickCompatInt64(outline["id"], 0),
		novel,
		planContext,
		plan,
		payload,
	)
	if err != nil {
		resultError(c, err.Error())
		return
	}
	resultSuccess(c, gin.H{
		"volume":  volumes[0],
		"volumes": volumes,
		"message": "下一卷蓝图已保存",
	})
}

func (h *CompatHandler) saveNextVolumeBlueprint(ctx context.Context, userID, novelID, outlineID int64, novel map[string]any, planContext *nextVolumeBlueprintContext, plan map[string]any, payload map[string]any) ([]map[string]any, error) {
	stateUpdates, stateErr := h.planNextVolumeCharacterStates(ctx, userID, novelID, planContext.last, payload)
	totalWords := pickCompatInt(novel["total_word_target"], 0)
	avgWordsPerChapter := 1200
	if planContext.totalChapters > 0 && totalWords > 0 {
		avgWordsPerChapter = totalWords / planContext.totalChapters
		if avgWordsPerChapter < 500 {
			avgWordsPerChapter = 500
		}
	}

	nextChapterEnd := planContext.nextChapterStart + planContext.chaptersPerVolume - 1
	outlineRef := any(nil)
	if outlineID > 0 {
		outlineRef = outlineID
	}
	record := map[string]any{
		"novel_id":              novelID,
		"outline_id":            outlineRef,
		"title":                 valueOr(pickText(plan, "title", "volumeTitle", "卷名"), fmt.Sprintf("第%d卷", planContext.nextVolumeNumber)),
		"theme":                 pickText(plan, "theme", "主题"),
		"description":           pickText(plan, "description", "summary", "简介"),
		"content_outline":       firstNonBlankString(pickText(plan, "contentOutline", "content_outline", "outline", "大纲"), pickText(plan, "description", "summary", "简介")),
		"volume_number":         planContext.nextVolumeNumber,
		"chapter_start":         planContext.nextChapterStart,
		"chapter_end":           nextChapterEnd,
		"estimated_word_count":  planContext.chaptersPerVolume * avgWordsPerChapter,
		"actual_word_count":     0,
		"key_events":            jsonOrText(firstNonNil(plan, "keyEvents", "key_events", "关键事件")),
		"character_development": jsonOrText(firstNonNil(plan, "characterDevelopment", "character_development", "人物成长")),
		"plot_threads":          jsonOrText(firstNonNil(plan, "plotThreads", "plot_threads", "剧情线")),
		"status":                "IN_PROGRESS",
		"is_ai_generated":       true,
		"last_modified_by_ai":   time.Now().Format("2006-01-02 15:04:05"),
		"created_by":            userID,
		"created_at":            time.Now(),
		"updated_at":            time.Now(),
	}

	if err := h.services.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Table("novel_volumes").Create(record).Error; err != nil {
			return err
		}
		var id int64
		_ = tx.Raw(`SELECT LAST_INSERT_ID()`).Scan(&id).Error
		record["id"] = id
		if err := applyNextVolumeCharacterStateUpdates(tx, novelID, stateUpdates); err != nil {
			return err
		}
		if err := seedFirstVolumeProfiles(tx, novelID, id, planContext.nextVolumeNumber); err != nil {
			return err
		}
		return tx.Table("novels").Where("id = ?", novelID).Updates(map[string]any{"creation_stage": "VOLUMES_GENERATED", "updated_at": time.Now()}).Error
	}); err != nil {
		return nil, fmt.Errorf("保存下一卷蓝图失败: %w", err)
	}
	if stateErr != nil {
		record["character_state_warning"] = stateErr.Error()
	}

	profilePayload := copyMap(payload)
	profilePayload["appendOnly"] = true
	profilePayload["existingProfiles"] = NewVolumeHandler(h.services).volumeProfilesContext(pickCompatInt64(record["id"], 0))
	profileResult, profileErr := NewVolumeHandler(h.services).generateVolumeCharacterProfilesForVolume(ctx, userID, pickCompatInt64(record["id"], 0), profilePayload)
	if profileErr != nil {
		record["character_profile_warning"] = profileErr.Error()
	} else if profiles, ok := profileResult["profiles"].([]map[string]any); ok && len(profiles) > 0 {
		if err := h.services.DB.Transaction(func(tx *gorm.DB) error {
			return syncNewVolumeProfilesToArchives(tx, novelID, planContext.nextVolumeNumber, profiles)
		}); err != nil {
			record["character_profile_warning"] = err.Error()
		}
	}
	return []map[string]any{record}, nil
}

func (h *CompatHandler) GenerateVolumesFromOutline(c *gin.Context) {
	novelID := paramInt64(c, "novelId")
	if novelID <= 0 {
		novelID = paramInt64(c, "volumeId")
	}
	if !requireNovelOwner(c, h.services, novelID) {
		return
	}
	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	if payload == nil {
		payload = map[string]any{}
	}

	novel := map[string]any{}
	_ = h.services.DB.Raw(`
		SELECT id, COALESCE(title, '') AS title, COALESCE(description, '') AS description,
		       COALESCE(outline, '') AS outline, COALESCE(target_total_chapters, 0) AS target_total_chapters,
		       COALESCE(total_word_target, 0) AS total_word_target, COALESCE(planned_volume_count, 0) AS planned_volume_count
		FROM novels WHERE id = ? LIMIT 1
	`, novelID).Scan(&novel).Error
	if len(novel) == 0 {
		resultError(c, "触发失败: "+fmt.Sprintf("小说不存在: %d", novelID))
		return
	}
	fullOutline := fullOutlineContext(h.services.DB, novelID)
	if fullOutline == "" {
		resultError(c, "触发失败: 请先生成并确认全书大纲")
		return
	}

	outline := map[string]any{}
	_ = h.services.DB.Raw(`
		SELECT id, novel_id, COALESCE(basic_idea, '') AS basic_idea,
		       COALESCE(target_chapter_count, 0) AS target_chapter_count,
		       COALESCE(plot_structure, '') AS plot_structure, COALESCE(status, 'DRAFT') AS status,
		       COALESCE(imported_novel, 0) AS imported_novel
		FROM novel_outlines
		WHERE novel_id = ?
		ORDER BY CASE WHEN status = 'CONFIRMED' THEN 0 ELSE 1 END, id DESC
		LIMIT 1
	`, novelID).Scan(&outline).Error
	if len(outline) == 0 && fullOutline != "" {
		outline = map[string]any{
			"novel_id":       novelID,
			"plot_structure": fullOutline,
		}
	} else if len(outline) == 0 {
		resultError(c, "触发失败: 未找到小说大纲对象，请先创建大纲")
		return
	}
	if strings.TrimSpace(asString(outline["plot_structure"])) == "" {
		outline["plot_structure"] = fullOutline
	}

	appendNext := boolFromAny(payload["appendNextVolume"]) || boolFromAny(payload["nextVolume"])
	if appendNext && boolFromAny(payload["forceCloseCurrentVolume"]) {
		volumeID := pickCompatInt64(firstNonNil(payload, "forceCloseVolumeId", "force_close_volume_id"), 0)
		if err := h.forceCloseVolumeBeforeNextGeneration(novelID, volumeID); err != nil {
			resultError(c, "提前结束当前卷失败: "+err.Error())
			return
		}
	}
	replaceVolumeID := pickCompatInt64(firstNonNil(payload, "replaceVolumeId", "replace_volume_id"), 0)
	currentOnly := !appendNext && (h.useCurrentVolumeBlueprintMode(payload, outline) || replaceVolumeID > 0)
	volumeCount := pickCompatInt(payload["volumeCount"], 0)
	if appendNext {
		volumeCount = 1
		payload["appendNextVolume"] = true
		payload["generationMode"] = "next_volume"
	} else if currentOnly {
		volumeCount = 1
		payload["currentVolumeOnly"] = true
		payload["generationMode"] = "current_volume"
	}
	if volumeCount <= 0 {
		volumeCount = h.estimateConfirmedOutlineVolumeCount(novelID, outline)
	}
	userID := middleware.CurrentUserID(c)
	taskID := h.createConfirmedOutlineVolumeTask(userID, novelID, volumeCount, payload)
	payloadCopy := copyMap(payload)
	outlineCopy := copyMap(outline)
	go h.runConfirmedOutlineVolumeTask(context.Background(), taskID, userID, novelID, pickCompatInt64(outline["id"], 0), volumeCount, payloadCopy, outlineCopy)

	resultSuccess(c, gin.H{
		"async":   true,
		"taskId":  nullableTaskID(taskID),
		"novelId": novelID,
		"message": func() string {
			if appendNext {
				return "已触发基于当前上下文的下一卷蓝图生成"
			}
			if currentOnly {
				return "已触发当前卷蓝图生成"
			}
			return "已触发卷规划生成"
		}(),
	})
}

// forceCloseVolumeBeforeNextGeneration moves the volume boundary to its last
// written chapter so the next generated volume starts without a chapter gap.
func (h *CompatHandler) forceCloseVolumeBeforeNextGeneration(novelID, volumeID int64) error {
	if novelID <= 0 || volumeID <= 0 {
		return errors.New("当前卷不存在")
	}
	if !h.services.Schema.TableExists("novel_volumes") || !h.services.Schema.TableExists("chapters") {
		return errors.New("卷或章节数据表未初始化")
	}

	volume := map[string]any{}
	_ = h.services.DB.Raw(`
		SELECT id, novel_id, COALESCE(volume_number, 0) AS volume_number,
		       COALESCE(chapter_start, 0) AS chapter_start, COALESCE(chapter_end, 0) AS chapter_end
		FROM novel_volumes WHERE id = ? AND novel_id = ? LIMIT 1
	`, volumeID, novelID).Scan(&volume).Error
	if len(volume) == 0 {
		return errors.New("未找到当前卷")
	}
	volumeNumber := pickCompatInt(firstNonNil(volume, "volume_number", "volumeNumber"), 0)
	var newerCount int64
	_ = h.services.DB.Raw(`SELECT COUNT(*) FROM novel_volumes WHERE novel_id = ? AND volume_number > ?`, novelID, volumeNumber).Scan(&newerCount).Error
	if newerCount > 0 {
		return errors.New("当前卷之后已有后续卷，不能再次提前结束")
	}

	chapterStart := pickCompatInt(firstNonNil(volume, "chapter_start", "chapterStart"), 1)
	chapterEnd := pickCompatInt(firstNonNil(volume, "chapter_end", "chapterEnd"), 0)
	if chapterStart <= 0 || chapterEnd < chapterStart {
		return errors.New("当前卷章节范围无效")
	}
	lastWritten := h.lastWrittenChapterInVolume(novelID, volume)
	if lastWritten < chapterStart {
		return errors.New("当前卷还没有已完成的正文，不能提前结束")
	}

	return h.services.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Table("novel_volumes").Where("id = ? AND novel_id = ?", volumeID, novelID).Updates(map[string]any{
			"chapter_end": lastWritten,
			"status":      "COMPLETED",
			"updated_at":  time.Now(),
		}).Error; err != nil {
			return err
		}
		if h.services.Schema.TableExists("volume_chapter_outlines") && h.services.Schema.ColumnExists("volume_chapter_outlines", "global_chapter_number") {
			if err := tx.Table("volume_chapter_outlines").Where("volume_id = ? AND global_chapter_number > ?", volumeID, lastWritten).Updates(map[string]any{
				"status":     "ABANDONED",
				"updated_at": time.Now(),
			}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (h *CompatHandler) ConfirmOutline(c *gin.Context) {
	id := paramInt64(c, "outlineId")
	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	if payload == nil {
		payload = map[string]any{}
	}

	outline := map[string]any{}
	_ = h.services.DB.Raw(`
		SELECT id, novel_id, COALESCE(basic_idea, '') AS basic_idea,
		       COALESCE(target_word_count, 0) AS target_word_count,
		       COALESCE(target_chapter_count, 0) AS target_chapter_count,
		       COALESCE(plot_structure, '') AS plot_structure, COALESCE(status, 'DRAFT') AS status,
		       created_at, updated_at
		FROM novel_outlines WHERE id = ? LIMIT 1
	`, id).Scan(&outline).Error
	if len(outline) == 0 {
		response.Error(c, http.StatusBadRequest, fmt.Sprintf("大纲不存在: %d", id))
		return
	}
	novelID := pickCompatInt64(outline["novel_id"], 0)
	if !requireNovelOwner(c, h.services, novelID) {
		return
	}

	if err := h.services.DB.Table("novel_outlines").Where("id = ?", id).Updates(map[string]any{"status": "CONFIRMED", "updated_at": time.Now()}).Error; err != nil {
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}

	plotStructure := firstNonBlankString(asString(outline["plot_structure"]), asString(outline["basic_idea"]))
	if novelID > 0 && plotStructure != "" {
		_ = h.services.DB.Table("novels").Where("id = ?", novelID).Updates(map[string]any{"outline": plotStructure, "updated_at": time.Now()}).Error
	}

	updated := map[string]any{}
	_ = h.services.DB.Raw(`
		SELECT id, novel_id, COALESCE(basic_idea, '') AS basic_idea,
		       COALESCE(target_word_count, 0) AS target_word_count,
		       COALESCE(target_chapter_count, 0) AS target_chapter_count,
		       COALESCE(plot_structure, '') AS plot_structure, COALESCE(status, 'DRAFT') AS status,
		       created_at, updated_at
		FROM novel_outlines WHERE id = ? LIMIT 1
	`, id).Scan(&updated).Error
	if len(updated) == 0 {
		updated = outline
		updated["status"] = "CONFIRMED"
	}

	if novelID > 0 && h.services.Schema.TableExists("novel_volumes") && !boolFromAny(payload["skipVolumeGeneration"]) {
		userID := middleware.CurrentUserID(c)
		currentOnly := h.useCurrentVolumeBlueprintMode(payload, updated)
		volumeCount := h.estimateConfirmedOutlineVolumeCount(novelID, updated)
		if currentOnly {
			volumeCount = 1
			payload["currentVolumeOnly"] = true
			payload["generationMode"] = "current_volume"
		}
		taskID := h.createConfirmedOutlineVolumeTask(userID, novelID, volumeCount, payload)
		payloadCopy := copyMap(payload)
		outlineCopy := copyMap(updated)
		go h.runConfirmedOutlineVolumeTask(context.Background(), taskID, userID, novelID, id, volumeCount, payloadCopy, outlineCopy)
	}
	go h.extractCoreSettingsForOutline(context.Background(), middleware.CurrentUserID(c), id, requestedModelDeep(payload))

	c.JSON(http.StatusOK, updated)
}

// ConfirmCurrentVolumeBlueprint creates or refreshes the first volume blueprint.
// Refreshes are only allowed before any body text has been written for the volume.
func (h *CompatHandler) ConfirmCurrentVolumeBlueprint(c *gin.Context) {
	novelID := paramInt64(c, "volumeId")
	if !requireNovelOwner(c, h.services, novelID) {
		return
	}
	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	blueprint := strings.TrimSpace(firstPayloadText(payload, "blueprint", "contentOutline", "content_outline"))
	if novelID <= 0 {
		response.Error(c, http.StatusBadRequest, "小说ID无效")
		return
	}
	if blueprint == "" {
		response.Error(c, http.StatusBadRequest, "当前卷蓝图不能为空")
		return
	}

	novel := map[string]any{}
	_ = h.services.DB.Raw(`
		SELECT id, COALESCE(title, '') AS title, COALESCE(description, '') AS description,
		       COALESCE(target_total_chapters, 0) AS target_total_chapters,
		       COALESCE(total_word_target, 0) AS total_word_target, COALESCE(planned_volume_count, 0) AS planned_volume_count
		FROM novels WHERE id = ? LIMIT 1
	`, novelID).Scan(&novel).Error
	if len(novel) == 0 {
		response.Error(c, http.StatusNotFound, "小说不存在")
		return
	}
	existingVolume, err := h.currentBlueprintVolume(novelID, payload)
	if err != nil {
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}

	if fullOutlineContext(h.services.DB, novelID) == "" {
		response.Error(c, http.StatusBadRequest, "请先生成并确认全书大纲")
		return
	}
	volume, err := h.saveInitialConfirmedVolume(novelID, 0, middleware.CurrentUserID(c), novel, map[string]any{}, blueprint, existingVolume)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err.Error())
		return
	}
	c.JSON(http.StatusOK, volume)
}

func (h *CompatHandler) currentVolumeBlueprintStream(c *gin.Context, payload map[string]any) {
	if payload == nil {
		payload = map[string]any{}
	}
	novelID := paramInt64(c, "volumeId")
	if novelID <= 0 {
		writeSSERaw(c, "error", "小说ID无效")
		c.Writer.Flush()
		return
	}
	if !requireNovelOwner(c, h.services, novelID) {
		return
	}
	novel := map[string]any{}
	_ = h.services.DB.Raw(`
		SELECT id, COALESCE(title, '') AS title, COALESCE(description, '') AS description,
		       COALESCE(target_total_chapters, 0) AS target_total_chapters,
		       COALESCE(total_word_target, 0) AS total_word_target, COALESCE(planned_volume_count, 0) AS planned_volume_count
		FROM novels WHERE id = ? LIMIT 1
	`, novelID).Scan(&novel).Error
	if len(novel) == 0 {
		writeSSERaw(c, "error", "小说不存在")
		c.Writer.Flush()
		return
	}
	targetVolume, err := h.currentBlueprintVolume(novelID, payload)
	if err != nil {
		writeSSERaw(c, "error", err.Error())
		c.Writer.Flush()
		return
	}
	currentVolumeNumber := pickCompatInt(firstNonNil(payload, "currentVolumeNumber", "current_volume_number"), 1)
	if currentVolumeNumber <= 0 {
		currentVolumeNumber = 1
	}
	previousBlueprint := ""
	if targetVolume != nil {
		currentVolumeNumber = pickCompatInt(firstNonNil(targetVolume, "volume_number", "volumeNumber"), currentVolumeNumber)
		chapterStart := pickCompatInt(firstNonNil(targetVolume, "chapter_start", "chapterStart"), 1)
		chapterEnd := pickCompatInt(firstNonNil(targetVolume, "chapter_end", "chapterEnd"), chapterStart)
		chapterCount := chapterEnd - chapterStart + 1
		if chapterCount <= 0 {
			chapterCount = 1
		}
		payload["currentVolumeId"] = pickCompatInt64(firstNonNil(targetVolume, "id"), 0)
		payload["currentVolumeNumber"] = currentVolumeNumber
		payload["currentVolumeChapterStart"] = chapterStart
		payload["currentVolumeChapterEnd"] = chapterEnd
		payload["currentVolumeChapterCount"] = chapterCount
		payload["existingVolumeWritingContext"] = h.nextVolumeContinuationContext(novelID, targetVolume)
		if profiles := NewVolumeHandler(h.services).volumeProfilesContext(pickCompatInt64(firstNonNil(targetVolume, "id"), 0)); strings.TrimSpace(profiles) != "" {
			payload["currentVolumeProfiles"] = profiles
		}
		if isRefineRegeneration(payload) {
			previousBlueprint = strings.TrimSpace(asString(targetVolume["content_outline"]))
			if previousBlueprint == "" {
				writeSSERaw(c, "error", fmt.Sprintf("没有可供调整的第%d卷蓝图", currentVolumeNumber))
				c.Writer.Flush()
				return
			}
		}
	} else if currentVolumeNumber != 1 {
		writeSSERaw(c, "error", fmt.Sprintf("未找到所选第%d卷蓝图", currentVolumeNumber))
		c.Writer.Flush()
		return
	}

	fullOutline := fullOutlineContext(h.services.DB, novelID)
	if fullOutline == "" {
		writeSSERaw(c, "error", "请先生成并确认全书大纲")
		c.Writer.Flush()
		return
	}
	_ = h.services.DB.Table("novels").Where("id = ?", novelID).Updates(map[string]any{"creation_stage": "OUTLINE_READY", "updated_at": time.Now()}).Error

	characterArchives := firstVolumeCharacterArchiveContext(h.services, novelID)
	if targetProfiles := strings.TrimSpace(asString(payload["currentVolumeProfiles"])); targetProfiles != "" {
		characterArchives = targetProfiles
	}
	highlights := storyHighlightsContext(h.services.DB, novelID)
	if isRefineRegeneration(payload) && strings.TrimSpace(firstPayloadText(payload, "userRequirement", "requirement", "instructions")) == "" {
		writeSSERaw(c, "error", "基于当前蓝图调整时必须填写调整要求")
		c.Writer.Flush()
		return
	}
	messages := h.buildCurrentVolumePreviewMessages(novel, fullOutline, highlights, characterArchives, previousBlueprint, payload)
	_, err = h.services.AI.StreamMessagesWithConfig(c.Request.Context(), middleware.CurrentUserID(c), messages, requestedModelDeep(payload), aiRequestConfig(payload), optionalInt(payload["maxTokens"]), optionalFloat(payload["temperature"]), "current_volume_blueprint_preview", func(chunk string) error {
		writeSSERaw(c, "chunk", chunk)
		c.Writer.Flush()
		return nil
	})
	if err != nil {
		writeSSERaw(c, "error", err.Error())
		c.Writer.Flush()
		return
	}
	writeSSERaw(c, "done", "completed")
	c.Writer.Flush()
}

func (h *CompatHandler) currentBlueprintVolume(novelID int64, payload map[string]any) (map[string]any, error) {
	requestedID := pickCompatInt64(firstNonNil(payload, "currentVolumeId", "current_volume_id"), 0)
	requestedNumber := pickCompatInt(firstNonNil(payload, "currentVolumeNumber", "current_volume_number"), 1)
	if requestedNumber <= 0 {
		requestedNumber = 1
	}
	volume := map[string]any{}
	query := `
		SELECT id, novel_id, COALESCE(volume_number, 0) AS volume_number,
		       COALESCE(title, '') AS title, COALESCE(theme, '') AS theme,
		       COALESCE(description, '') AS description, COALESCE(content_outline, '') AS content_outline,
		       COALESCE(chapter_start, 0) AS chapter_start, COALESCE(chapter_end, 0) AS chapter_end
		FROM novel_volumes WHERE novel_id = ?`
	var args []any
	if requestedID > 0 {
		query += ` AND id = ? LIMIT 1`
		args = []any{novelID, requestedID}
	} else {
		query += ` AND volume_number = ? ORDER BY id ASC LIMIT 1`
		args = []any{novelID, requestedNumber}
	}
	if err := h.services.DB.Raw(query, args...).Scan(&volume).Error; err != nil {
		return nil, fmt.Errorf("读取所选卷蓝图失败: %w", err)
	}
	if len(volume) == 0 {
		if requestedID <= 0 && requestedNumber == 1 {
			return nil, nil
		}
		return nil, fmt.Errorf("未找到所选第%d卷蓝图", requestedNumber)
	}
	if h.initialVolumeHasWrittenContent(novelID, volume) {
		return nil, fmt.Errorf("第%d卷已有正文内容，不能重生成蓝图以免覆盖已写作内容", pickCompatInt(firstNonNil(volume, "volume_number", "volumeNumber"), requestedNumber))
	}
	return volume, nil
}

func (h *CompatHandler) buildCurrentVolumePreviewMessages(novel map[string]any, fullOutline, highlights, characterArchives, previousBlueprint string, payload map[string]any) []service.AIMessage {
	totalChapters := pickCompatInt(novel["target_total_chapters"], 100)
	chapterCount := currentVolumeChapterCount(novel, map[string]any{}, payload, totalChapters)
	if chapterCount <= 0 {
		chapterCount = 20
	}
	currentVolumeNumber := pickCompatInt(firstNonNil(payload, "currentVolumeNumber", "current_volume_number"), 1)
	if currentVolumeNumber <= 0 {
		currentVolumeNumber = 1
	}
	chapterStart := pickCompatInt(firstNonNil(payload, "currentVolumeChapterStart", "current_volume_chapter_start"), 1)
	if chapterStart <= 0 {
		chapterStart = 1
	}
	chapterEnd := pickCompatInt(firstNonNil(payload, "currentVolumeChapterEnd", "current_volume_chapter_end"), chapterStart+chapterCount-1)
	if chapterEnd < chapterStart {
		chapterEnd = chapterStart + chapterCount - 1
	}
	volumeLabel := fmt.Sprintf("第%d卷", currentVolumeNumber)
	systemPrompt := ""
	if template := h.outlineTemplateContent(pickCompatInt64(payload["promptTemplateId"], 0)); strings.TrimSpace(template) != "" {
		systemPrompt = template
	} else if template := managedPromptContent(h.services, "volume.current_blueprint.v2"); strings.TrimSpace(template) != "" {
		systemPrompt = template
	}
	if systemPrompt == "" {
		systemPrompt = fmt.Sprintf(`你是资深长篇网文卷纲策划。基于已确认的全书大纲，只规划%s；不要规划后续卷，也不要提前写死后续剧情。

直接输出可阅读的 Markdown 卷蓝图，禁止输出 JSON、代码块或解释文字。必须使用以下结构：
# %s：卷名
## 本卷主题
## 本卷定位
## 起点状态
## 终点状态
## 核心矛盾
## 本卷大致故事
这里必须写 1500-3000 字，按故事先后讲清本卷发生什么、人物如何推进、冲突如何升级和阶段性收束。
## 本卷单元剧情
### 单元1：名称（第1-X章）
阶段目标：
大致剧情：
主要冲突：
关键事件：
结尾钩子：
不要提前揭露：

设计 3-6 个单元，覆盖%s全部章节。单元是卷内剧情段落，供后续章纲参考，不是独立故事。
## 人物阶段变化
## 伏笔计划
## 章纲生成规则

## 当前卷不要写`, volumeLabel, volumeLabel, volumeLabel)
	}
	// Legacy prompt records may still contain template variables. The request
	// deliberately keeps instructions and story data in separate messages.
	systemPrompt = strings.TrimSpace(regexpTemplateVariable.ReplaceAllString(systemPrompt, ""))

	context := fmt.Sprintf(`【本次任务】
生成%s蓝图。

小说标题：《%s》
小说简介：%s
%s章节范围：第%d-%d章

【全书大纲】
%s

【看点预测】
%s

【%s角色档案】
%s

【目标卷约束】
本次只规划%s，不要改写其他卷，不要提前揭露其他卷的完整剧情。

【用户本次要求】
%s
	`, volumeLabel, asString(novel["title"]), asString(novel["description"]), volumeLabel, chapterStart, chapterEnd, fullOutline, firstNonBlankString(highlights, "暂无"), volumeLabel, firstNonBlankString(characterArchives, "暂无"), volumeLabel, firstPayloadText(payload, "userRequirement", "requirement", "instructions"))
	if writingContext := strings.TrimSpace(firstPayloadText(payload, "existingVolumeWritingContext", "existing_volume_writing_context")); writingContext != "" {
		context += "\n\n【" + volumeLabel + "已写正文与既成事实】\n" + writingContext + "\n\n以上内容不可推翻。"
	}
	if strings.TrimSpace(previousBlueprint) != "" {
		context += "\n\n【当前" + volumeLabel + "蓝图】\n" + previousBlueprint + "\n\n本次为基于当前蓝图调整：保留未被要求修改的核心内容，只按本次要求输出完整的新" + volumeLabel + "蓝图。"
	}
	return []service.AIMessage{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: context},
	}
}

func (h *CompatHandler) initialVolumeAvailableForRegeneration(novelID int64) (map[string]any, error) {
	volumes := make([]map[string]any, 0, 2)
	if err := h.services.DB.Raw(`
		SELECT id, novel_id, COALESCE(volume_number, 0) AS volume_number,
		       COALESCE(chapter_start, 0) AS chapter_start, COALESCE(chapter_end, 0) AS chapter_end
		FROM novel_volumes WHERE novel_id = ? ORDER BY volume_number ASC, id ASC LIMIT 2
	`, novelID).Scan(&volumes).Error; err != nil {
		return nil, fmt.Errorf("读取当前卷蓝图失败: %w", err)
	}
	if len(volumes) == 0 {
		return nil, nil
	}
	if len(volumes) > 1 || pickCompatInt(firstNonNil(volumes[0], "volume_number", "volumeNumber"), 0) != 1 {
		return nil, errors.New("当前小说已有多个卷蓝图，请在写作页管理后续卷")
	}

	volume := volumes[0]
	if h.initialVolumeHasWrittenContent(novelID, volume) {
		return nil, errors.New("第一卷已有正文内容，不能重生成蓝图以免覆盖已写作内容")
	}
	return volume, nil
}

func (h *CompatHandler) initialVolumeHasWrittenContent(novelID int64, volume map[string]any) bool {
	if h.services.Schema == nil || !h.services.Schema.TableExists("chapters") || !h.services.Schema.ColumnExists("chapters", "content") {
		return false
	}
	start := pickCompatInt(firstNonNil(volume, "chapter_start", "chapterStart"), 1)
	end := pickCompatInt(firstNonNil(volume, "chapter_end", "chapterEnd"), 0)
	where := []string{"novel_id = ?", "CHAR_LENGTH(TRIM(COALESCE(content, ''))) > 0"}
	args := []any{novelID}
	if h.services.Schema.ColumnExists("chapters", "chapter_number") {
		if start > 0 {
			where = append(where, "chapter_number >= ?")
			args = append(args, start)
		}
		if end >= start && end > 0 {
			where = append(where, "chapter_number <= ?")
			args = append(args, end)
		}
	}
	var count int64
	_ = h.services.DB.Raw(`SELECT COUNT(*) FROM chapters WHERE `+strings.Join(where, " AND "), args...).Scan(&count).Error
	return count > 0
}

func (h *CompatHandler) saveInitialConfirmedVolume(novelID, outlineID, userID int64, novel, outline map[string]any, blueprint string, existingVolume map[string]any) (map[string]any, error) {
	totalChapters := pickCompatInt(novel["target_total_chapters"], pickCompatInt(outline["target_chapter_count"], 100))
	volumeNumber := pickCompatInt(firstNonNil(existingVolume, "volume_number", "volumeNumber"), 1)
	chapterStart := pickCompatInt(firstNonNil(existingVolume, "chapter_start", "chapterStart"), 1)
	chapterEnd := pickCompatInt(firstNonNil(existingVolume, "chapter_end", "chapterEnd"), 0)
	chapterCount := chapterEnd - chapterStart + 1
	if chapterCount <= 0 {
		chapterCount = currentVolumeChapterCount(novel, outline, map[string]any{
			"currentVolumeOnly":   true,
			"currentVolumeNumber": volumeNumber,
		}, totalChapters)
	}
	if chapterCount <= 0 {
		chapterCount = 1
	}
	averageWords := 1200
	if totalWords := pickCompatInt(novel["total_word_target"], 0); totalChapters > 0 && totalWords > 0 {
		averageWords = totalWords / totalChapters
		if averageWords < 500 {
			averageWords = 500
		}
	}
	now := time.Now()
	outlineRef := any(nil)
	if outlineID > 0 {
		outlineRef = outlineID
	}
	record := map[string]any{
		"novel_id": novelID, "outline_id": outlineRef, "title": currentVolumeBlueprintTitleForNumber(blueprint, volumeNumber),
		"theme": currentVolumeBlueprintSection(blueprint, "本卷主题"), "description": currentVolumeBlueprintSection(blueprint, "本卷大致故事"),
		"content_outline": blueprint, "volume_number": volumeNumber, "chapter_start": chapterStart, "chapter_end": chapterStart + chapterCount - 1,
		"estimated_word_count": chapterCount * averageWords, "actual_word_count": 0,
		"key_events": "", "character_development": currentVolumeBlueprintSection(blueprint, "人物阶段变化"), "plot_threads": "",
		"status": "PLANNED", "is_ai_generated": true, "last_modified_by_ai": now.Format("2006-01-02 15:04:05"),
		"created_by": userID, "created_at": now, "updated_at": now,
	}
	if err := h.services.DB.Transaction(func(tx *gorm.DB) error {
		id := pickCompatInt64(firstNonNil(existingVolume, "id"), 0)
		if id > 0 {
			updates := copyMap(record)
			delete(updates, "created_at")
			delete(updates, "created_by")
			if err := tx.Table("novel_volumes").Where("id = ? AND novel_id = ?", id, novelID).Updates(updates).Error; err != nil {
				return err
			}
			if h.services.Schema.TableExists("volume_chapter_outlines") {
				if err := tx.Exec(`DELETE FROM volume_chapter_outlines WHERE volume_id = ?`, id).Error; err != nil {
					return err
				}
			}
		} else {
			if err := tx.Table("novel_volumes").Create(record).Error; err != nil {
				return err
			}
			_ = tx.Raw("SELECT LAST_INSERT_ID()").Scan(&id).Error
		}
		record["id"] = id
		if err := seedFirstVolumeProfiles(tx, novelID, id, volumeNumber); err != nil {
			return err
		}
		return tx.Table("novels").Where("id = ?", novelID).Updates(map[string]any{"creation_stage": "VOLUMES_GENERATED", "updated_at": now}).Error
	}); err != nil {
		return nil, fmt.Errorf("确认当前卷蓝图失败: %w", err)
	}
	return record, nil
}

func currentVolumeBlueprintTitle(blueprint string) string {
	return currentVolumeBlueprintTitleForNumber(blueprint, 1)
}

func currentVolumeBlueprintTitleForNumber(blueprint string, volumeNumber int) string {
	if volumeNumber <= 0 {
		volumeNumber = 1
	}
	expectedTitle := fmt.Sprintf("第%d卷", volumeNumber)
	for _, line := range strings.Split(blueprint, "\n") {
		line = strings.TrimSpace(strings.TrimLeft(line, "# "))
		if strings.HasPrefix(line, expectedTitle) || (volumeNumber == 1 && strings.HasPrefix(line, "第一卷")) {
			return line
		}
	}
	return expectedTitle
}

func currentVolumeBlueprintSection(blueprint, title string) string {
	marker := "## " + title
	start := strings.Index(blueprint, marker)
	if start < 0 {
		return ""
	}
	content := strings.TrimSpace(blueprint[start+len(marker):])
	if next := strings.Index(content, "\n## "); next >= 0 {
		content = strings.TrimSpace(content[:next])
	}
	return content
}

func (h *CompatHandler) initOutlineRecord(novelID int64, payload map[string]any, userID int64) (map[string]any, error) {
	if !h.services.Schema.TableExists("novels") {
		return nil, errors.New("小说表不存在")
	}
	novel := map[string]any{}
	_ = h.services.DB.Raw(`SELECT id FROM novels WHERE id = ? LIMIT 1`, novelID).Scan(&novel).Error
	if len(novel) == 0 {
		return nil, fmt.Errorf("小说不存在: %d", novelID)
	}
	if !h.services.Schema.TableExists("novel_outlines") {
		return map[string]any{"id": int64(0), "novel_id": novelID}, nil
	}
	now := time.Now()
	record := map[string]any{
		"basic_idea":           firstPayloadText(payload, "basicIdea", "idea", "description", "prompt"),
		"target_word_count":    pickCompatInt(firstNonNil(payload, "targetWordCount", "target_word_count"), 0),
		"target_chapter_count": pickCompatInt(firstNonNil(payload, "targetChapterCount", "target_chapter_count"), 0),
		"status":               "DRAFT",
		"plot_structure":       "",
		"core_theme":           nil,
		"main_characters":      nil,
		"world_setting":        nil,
		"key_elements":         nil,
		"conflict_types":       nil,
		"updated_at":           now,
	}
	if h.services.Schema.ColumnExists("novel_outlines", "core_settings") {
		record["core_settings"] = nil
	}
	outline := map[string]any{}
	_ = h.services.DB.Raw(`SELECT id FROM novel_outlines WHERE novel_id = ? ORDER BY id DESC LIMIT 1`, novelID).Scan(&outline).Error
	if len(outline) > 0 {
		if err := h.services.DB.Table("novel_outlines").Where("id = ?", outline["id"]).Updates(record).Error; err != nil {
			return nil, err
		}
	} else {
		record["novel_id"] = novelID
		record["title"] = "小说大纲"
		record["is_ai_generated"] = true
		record["created_at"] = now
		if h.services.Schema.ColumnExists("novel_outlines", "created_by") {
			record["created_by"] = userID
		}
		if err := h.services.DB.Table("novel_outlines").Create(record).Error; err != nil {
			return nil, err
		}
	}
	_ = h.services.DB.Table("novels").Where("id = ?", novelID).Updates(map[string]any{"outline": "", "updated_at": now}).Error
	updated := map[string]any{}
	_ = h.services.DB.Raw(`
		SELECT id, novel_id, COALESCE(basic_idea, '') AS basic_idea,
		       COALESCE(target_word_count, 0) AS target_word_count,
		       COALESCE(target_chapter_count, 0) AS target_chapter_count,
		       COALESCE(plot_structure, '') AS plot_structure, COALESCE(status, 'DRAFT') AS status,
		       created_at, updated_at
		FROM novel_outlines WHERE novel_id = ? ORDER BY id DESC LIMIT 1
	`, novelID).Scan(&updated).Error
	if len(updated) == 0 {
		return nil, errors.New("初始化大纲记录失败")
	}
	return updated, nil
}

func (h *CompatHandler) persistOutlineStreamSnapshot(novelID, outlineID int64, content string) {
	if novelID > 0 {
		_ = h.services.DB.Table("novels").Where("id = ?", novelID).Updates(map[string]any{"outline": content, "updated_at": time.Now()}).Error
	}
	if outlineID > 0 && h.services.Schema.TableExists("novel_outlines") {
		_ = h.services.DB.Table("novel_outlines").Where("id = ?", outlineID).Updates(map[string]any{"plot_structure": content, "updated_at": time.Now()}).Error
	}
}

func (h *CompatHandler) persistOutlineByNovelID(novelID int64, content string) {
	if strings.TrimSpace(content) == "" {
		return
	}
	_ = h.services.DB.Table("novels").Where("id = ?", novelID).Updates(map[string]any{"outline": content, "updated_at": time.Now()}).Error
	if h.services.Schema.TableExists("novel_outlines") {
		_ = h.services.DB.Table("novel_outlines").Where("novel_id = ?", novelID).Updates(map[string]any{"plot_structure": content, "updated_at": time.Now()}).Error
	}
}

func (h *CompatHandler) buildOutlineGenerationPrompt(novelID int64, payload map[string]any) string {
	novel := map[string]any{}
	_ = h.services.DB.Raw(`
		SELECT id, COALESCE(title, '') AS title, COALESCE(description, '') AS description,
		       COALESCE(target_total_chapters, 0) AS target_total_chapters,
		       COALESCE(total_word_target, 0) AS total_word_target
		FROM novels WHERE id = ? LIMIT 1
	`, novelID).Scan(&novel).Error
	basicIdea := firstPayloadText(payload, "basicIdea", "idea", "prompt", "description")
	regenerationRequirement := firstPayloadText(payload, "regenerationRequirement", "regeneration_requirement", "userRequirement", "requirement")
	previousOutline := firstPayloadText(payload, "_previousOutlineContext")
	if strings.TrimSpace(basicIdea) == "" {
		basicIdea = asString(novel["description"])
	}
	targetChapters := pickCompatInt(firstNonNil(payload, "targetChapterCount", "target_chapter_count"), pickCompatInt(firstNonNil(novel, "target_total_chapters", "targetTotalChapters"), 0))
	targetWords := pickCompatInt(firstNonNil(payload, "targetWordCount", "target_word_count"), pickCompatInt(firstNonNil(novel, "total_word_target", "totalWordTarget"), 0))
	outlineWordLimit := pickCompatInt(payload["outlineWordLimit"], 2000)
	variables := map[string]any{
		"novel_title":              asString(novel["title"]),
		"title":                    asString(novel["title"]),
		"description":              asString(novel["description"]),
		"novel_description":        asString(novel["description"]),
		"basic_idea":               basicIdea,
		"basicIdea":                basicIdea,
		"idea":                     basicIdea,
		"user_idea":                basicIdea,
		"target_chapters":          targetChapters,
		"targetChapterCount":       targetChapters,
		"target_words":             targetWords,
		"targetWordCount":          targetWords,
		"outline_word_limit":       outlineWordLimit,
		"outlineWordLimit":         outlineWordLimit,
		"regeneration_requirement": regenerationRequirement,
		"user_requirement":         regenerationRequirement,
		"current_outline":          previousOutline,
		"previous_outline":         previousOutline,
		"regeneration_mode":        firstPayloadText(payload, "regenerationMode", "regeneration_mode"),
	}
	template := h.outlineTemplateContent(pickCompatInt64(payload["templateId"], 0))
	if strings.TrimSpace(template) != "" {
		return appendVersionRefinement(renderPromptTemplate(template, variables, asString(novel["title"]), targetChapters, targetWords, basicIdea, outlineWordLimit), "全书大纲", previousOutline, regenerationRequirement)
	}
	if managed := managedPromptContent(h.services, "novel.outline.advanced"); managed != "" {
		return appendVersionRefinement(renderPromptTemplate(managed, variables, asString(novel["title"]), targetChapters, targetWords, basicIdea, outlineWordLimit), "全书大纲", previousOutline, regenerationRequirement)
	}
	prompt := fmt.Sprintf(`你是一位资深网文主编兼大纲架构师,擅长从用户构思中提炼核心创意与写作指南,产出可拆分卷的全书大纲与世界观蓝图。【重要说明】本大纲将同时用于两个下游任务:- 拆分卷:需要清晰的剧情阶段划分(三幕式、卷级目标)- 提炼核心设定:需要明确"核心创意、写作基调、叙事风格、主角核心特质、写作禁忌"等稳定信息。因此:请在第1部分详尽给出写作指南;剧情部分只提供阶段走向,不写具体章节细节。

**第一步:风格分析与定位**
1. **深度解读构思**:请仔细阅读下面的用户构思,识别其核心风格(例如:热血爽文、悬疑惊悚、甜宠恋爱、残酷黑暗等)、叙事节奏(快节奏/慢热)、以及潜在的目标读者(男频/女频,青少年/成人)。
2. **抓住核心魅力**:找出构思中最吸引人的"钩子",是独特的金手指设定?是新颖的世界观?还是极致的情感冲突?以此为中心进行放大。

**输入信息**
- 小说标题:%s
- 预计体量:约%d章,%d字
- **用户核心构思**:%s
- **本次补充要求**:%s

**第二步:大纲创作核心原则**
1. **风格至上**:生成的大纲必须与用户构思的风格和基调完全一致。如果构思是轻松幽默的,大纲就不能严肃沉重。反之亦然。
2. **拥抱设定,拒绝说教**:对于"金手指"或不寻常的设定,你的任务是让它变得更酷、更有趣,而不是去质疑其合理性或起源。直接展示其强大和独特,激发读者爽点。
3. **严守题材边界,拒绝画蛇添足**:严格在用户构思的题材内进行扩展。严禁擅自引入与核心题材无关的宏大概念,如"高维文明"、"宇宙实验"、"AI觉醒"等,除非用户构思中明确提出。
4. **读者为王**:时刻思考"读者想看什么?"。围绕核心魅力点,设计升级打怪、情感纠葛、解开谜题等情节,持续提供读者期待的内容。
5. **动态与留白**:大纲是蓝图而非剧本。只设定关键转折点、核心冲突和人物成长弧光,为具体情节保留创作自由度。
6. **逻辑自洽**:确保大纲中的所有设定、人物行为、剧情发展都符合内在逻辑。人物的能力与限制要前后一致,重大事件的因果关系要合理,角色的动机与行为要匹配。

**第三步:输出结构**
请用流畅的中文分段叙述,总字数控制在4000字以内,保持精炼和高信息密度。
1. **核心创意与写作指南**
- 一句话核心创意
- 核心看点(3-5个)
- 写作基调
- 叙事风格
- 写作禁忌
- 创作前提假设
2. **世界观核心设定**
- 力量体系
- 关键势力与地图
- 支撑故事的核心法则或背景
3. **主角人物设定**
- 主角名称
- 初始状态与核心驱动力
- 金手指/核心能力
- 核心特质
- 行事风格
- 成长方向
4. **重要配角设定**
- 列出2-4位关键配角:人设、性格、与主角关系定位
- 初始目标与立场
5. **全书故事线(三幕式)**
- **初期(1-3卷)**:开局与崛起。主角如何获得金手指/卷入事件,快速建立优势,解决第一个大危机,确立短期目标。
- **中期(4-6卷)**:发展与挑战。主角进入更大舞台,遭遇更强敌人,揭露世界观的冰山一角,达成中期目标,但引出更大危机/谜团。
- **后期(7-N卷)**:高潮与结局。面对终极BOSS或解决核心矛盾,达成人生目标或揭开最终真相,故事圆满收尾。

**交付要求**
- 第1部分"核心创意与写作指南"必须详细,这是后续AI写作的核心参考。
- **绝对禁止**:输出任何反思、说教、建议或对用户构思的批评。你的任务是执行和优化,不是评审。
- **严格遵守**:只输出上述结构要求的大纲正文,不要有任何额外的文字,包括"好的,这是您的大纲"这类话语。
- **保持简洁**:不要使用复杂的表格或JSON,就用清晰的小标题和段落文字。`, asString(novel["title"]), targetChapters, targetWords, basicIdea, regenerationRequirement)
	return appendVersionRefinement(prompt, "全书大纲", previousOutline, regenerationRequirement)
}

func isRefineRegeneration(payload map[string]any) bool {
	mode := strings.ToLower(strings.TrimSpace(firstPayloadText(payload, "regenerationMode", "regeneration_mode")))
	return mode == "refine" || mode == "revise" || mode == "based_on_current"
}

func appendVersionRefinement(prompt, label, previousVersion, requirement string) string {
	prompt = strings.TrimSpace(prompt)
	previousVersion = strings.TrimSpace(previousVersion)
	if previousVersion == "" {
		return prompt
	}
	return prompt + fmt.Sprintf(`

【基于当前版本调整模式】
下面是当前%s。它是本次修改的基准，不是普通参考素材。
必须保留用户没有要求修改的核心内容，只修改用户明确提出的部分；同时修复由修改引起的前后矛盾，最终输出完整的新版本，不能只输出修改说明或差异。

【当前%s】
%s

【本次调整要求】
%s`, label, label, previousVersion, strings.TrimSpace(requirement))
}

func (h *CompatHandler) buildOutlineOptimizationPrompt(novelID int64, payload map[string]any) string {
	novel := map[string]any{}
	_ = h.services.DB.Raw(`SELECT * FROM novels WHERE id = ? LIMIT 1`, novelID).Scan(&novel).Error
	return fmt.Sprintf(`你是一位资深网文编辑，现在需要根据用户的建议优化小说大纲。

小说信息：
- 标题：%s
%s
当前大纲：
%s

优化建议：
%s

优化要求：
1. 在保持原有大纲核心框架的基础上，根据用户建议进行改进
2. 确保优化后的大纲逻辑连贯、情节合理
3. 保持大纲的结构清晰，层次分明
4. 直接输出优化后的完整大纲，不要添加解释。`,
		asString(novel["title"]), optionalDescriptionBlock(novel), firstPayloadText(payload, "currentOutline", "outline"), firstPayloadText(payload, "suggestion", "requirement", "instructions"))
}

// buildVolumeOutlineOptimizationMessages deliberately reuses the same managed
// system prompt as current-volume blueprint generation.  Optimization-specific
// instructions and all runtime context live in a separate user message so
// managed templates never need runtime placeholders to be expanded here.
func (h *CompatHandler) buildVolumeOutlineOptimizationMessages(volumeID int64, payload map[string]any) []service.AIMessage {
	volume := map[string]any{}
	if h.services != nil && h.services.DB != nil {
		_ = h.services.DB.Raw(`SELECT * FROM novel_volumes WHERE id = ? LIMIT 1`, volumeID).Scan(&volume).Error
	}
	novel := map[string]any{}
	novelID := pickCompatInt64(volume["novel_id"], 0)
	if novelID > 0 && h.services != nil && h.services.DB != nil {
		_ = h.services.DB.Raw(`SELECT * FROM novels WHERE id = ? LIMIT 1`, novelID).Scan(&novel).Error
	}

	systemPrompt := ""
	if templateID := pickCompatInt64(firstNonBlankString(asString(payload["promptTemplateId"]), asString(payload["prompt_template_id"])), 0); templateID > 0 {
		systemPrompt = h.outlineTemplateContent(templateID)
	}
	if strings.TrimSpace(systemPrompt) == "" {
		systemPrompt = managedPromptContent(h.services, "volume.current_blueprint.v2")
	}
	if strings.TrimSpace(systemPrompt) == "" {
		// Reuse the generation fallback as well when the managed prompt table is
		// unavailable, so optimization never drifts to a different hardcoded
		// instruction set.
		fallback := h.buildCurrentVolumePreviewMessages(novel, "", "", "", "", payload)
		if len(fallback) > 0 {
			systemPrompt = fallback[0].Content
		}
	}
	systemPrompt = strings.TrimSpace(regexpTemplateVariable.ReplaceAllString(systemPrompt, ""))

	info := payloadMap(payload["volumeInfo"])
	volumeNumber := firstNonBlankString(asString(info["volumeNumber"]), asString(volume["volume_number"]))
	chapterStart := firstNonBlankString(asString(info["chapterStart"]), asString(volume["chapter_start"]))
	chapterEnd := firstNonBlankString(asString(info["chapterEnd"]), asString(volume["chapter_end"]))
	description := firstNonBlankString(asString(info["description"]), asString(volume["description"]))
	currentOutline := firstPayloadText(payload, "currentOutline", "outline")
	suggestion := firstPayloadText(payload, "suggestion", "requirement", "instructions")
	fullOutline := ""
	if novelID > 0 && h.services != nil && h.services.DB != nil {
		outline := map[string]any{}
		_ = h.services.DB.Raw(`SELECT * FROM novel_outlines WHERE novel_id = ? ORDER BY id DESC LIMIT 1`, novelID).Scan(&outline).Error
		fullOutline = firstNonBlankString(asString(outline["plot_structure"]), asString(outline["basic_idea"]), asString(novel["outline"]))
	}
	context := fmt.Sprintf(`【本次任务】
这是对已有卷蓝图的优化，不是从零生成。请严格沿用上方卷蓝图生成提示词的输出格式与质量要求，基于用户的优化要求修改当前卷蓝图，并直接输出优化后的完整卷蓝图，不要输出说明、差异或评价。

【小说信息】
标题：%s
类型：%s
简介：%s

【卷信息】
卷序号：第%s卷
章节范围：第%s-%s章
卷简介：%s

【全书大纲】
%s

【当前卷蓝图】
%s

【本次优化要求】
%s`, asString(novel["title"]), asString(novel["genre"]), asString(novel["description"]), volumeNumber, chapterStart, chapterEnd, description, firstNonBlankString(fullOutline, "暂无"), currentOutline, suggestion)
	return []service.AIMessage{{Role: "system", Content: systemPrompt}, {Role: "user", Content: context}}
}

func (h *CompatHandler) outlineTemplateContent(templateID int64) string {
	return templateContentByID(h.services, templateID)
}

func managedPromptContent(services *service.Services, promptKey string) string {
	if services == nil || services.DB == nil || services.Schema == nil {
		return ""
	}
	promptKey = strings.TrimSpace(promptKey)
	if promptKey == "" || !services.Schema.TableExists("prompt_templates") || !services.Schema.ColumnExists("prompt_templates", "prompt_key") {
		return ""
	}
	contentColumn := "content"
	if !services.Schema.ColumnExists("prompt_templates", "content") {
		if services.Schema.ColumnExists("prompt_templates", "template_content") {
			contentColumn = "template_content"
		} else {
			return ""
		}
	}
	where := []string{"prompt_key = ?"}
	args := []any{promptKey}
	if services.Schema.ColumnExists("prompt_templates", "type") {
		where = append(where, "LOWER(COALESCE(type, '')) = 'official'")
	}
	if services.Schema.ColumnExists("prompt_templates", "is_active") {
		where = append(where, "COALESCE(is_active, 1) = 1")
	}
	order := "id ASC"
	if services.Schema.ColumnExists("prompt_templates", "is_default") && services.Schema.ColumnExists("prompt_templates", "sort_order") {
		order = "COALESCE(is_default, 0) DESC, COALESCE(sort_order, 0) ASC, id ASC"
	} else if services.Schema.ColumnExists("prompt_templates", "sort_order") {
		order = "COALESCE(sort_order, 0) ASC, id ASC"
	}
	var content string
	_ = services.DB.Raw(`
		SELECT COALESCE(`+contentColumn+`, '')
		FROM prompt_templates
		WHERE `+strings.Join(where, " AND ")+`
		ORDER BY `+order+`
		LIMIT 1
	`, args...).Scan(&content).Error
	return strings.TrimSpace(content)
}

func (h *CompatHandler) renderAgenticPrompt(promptKey, fallback string, variables map[string]any) string {
	template := managedPromptContent(h.services, promptKey)
	if strings.TrimSpace(template) == "" {
		template = fallback
	}
	return renderPromptTemplate(template, variables)
}

func templateContentByID(services *service.Services, templateID int64) string {
	if services == nil || services.DB == nil || services.Schema == nil || templateID <= 0 || !services.Schema.TableExists("prompt_templates") {
		return ""
	}
	contentColumn := "content"
	if !services.Schema.ColumnExists("prompt_templates", "content") {
		if services.Schema.ColumnExists("prompt_templates", "template_content") {
			contentColumn = "template_content"
		} else {
			return ""
		}
	}
	where := []string{"id = ?"}
	args := []any{templateID}
	if services.Schema.ColumnExists("prompt_templates", "is_active") {
		where = append(where, "COALESCE(is_active, 1) = 1")
	}
	var content string
	_ = services.DB.Raw(`
		SELECT COALESCE(`+contentColumn+`, '')
		FROM prompt_templates
		WHERE `+strings.Join(where, " AND ")+`
		LIMIT 1
	`, args...).Scan(&content).Error
	return strings.TrimSpace(content)
}

func (h *CompatHandler) extractCoreSettingsForOutline(ctx context.Context, userID, outlineID int64, modelID string) {
	if outlineID <= 0 || !h.services.Schema.TableExists("novel_outlines") || !h.services.Schema.ColumnExists("novel_outlines", "core_settings") {
		return
	}
	outline := map[string]any{}
	_ = h.services.DB.Raw(`
		SELECT id, novel_id, COALESCE(basic_idea, '') AS basic_idea,
		       COALESCE(plot_structure, '') AS plot_structure
		FROM novel_outlines WHERE id = ? LIMIT 1
	`, outlineID).Scan(&outline).Error
	source := strings.TrimSpace("【完整大纲】\n" + asString(outline["plot_structure"]) + "\n\n【原始设定】\n" + asString(outline["basic_idea"]))
	if len(outline) == 0 || strings.TrimSpace(source) == "" {
		return
	}
	novel := map[string]any{}
	_ = h.services.DB.Raw(`SELECT title FROM novels WHERE id = ? LIMIT 1`, outline["novel_id"]).Scan(&novel).Error
	prompt := "角色：资深网文编辑与设定统筹\n\n任务目标：从完整大纲中提炼仅包含核心世界观、关键设定与风格锚点的蓝图。只描述“是什么”，不描述“发生了什么”。严禁上帝视角、禁止剧情化表达。缺项不自填。\n\n作品名：" + asString(novel["title"]) + "\n\n完整大纲与原始设定：\n" + source + "\n\n输出结构：1.作品定位 2.世界观规则 3.力量体系 4.阵营与组织 5.关键名词表 6.主角起点设定 7.核心冲突类型 8.写作边界与风格提示 9.一致性锚点 10.有意留白。纯文本输出，不使用Markdown，不写额外解释。"
	result, err := h.services.AI.Call(ctx, userID, prompt, h.baseModelIDForExtraction(modelID), nil, nil, "core_settings_extraction")
	if err != nil || strings.TrimSpace(result.Content) == "" {
		return
	}
	_ = h.services.DB.Table("novel_outlines").Where("id = ?", outlineID).Updates(map[string]any{"core_settings": result.Content, "updated_at": time.Now()}).Error
}

func (h *CompatHandler) estimateConfirmedOutlineVolumeCount(novelID int64, outline map[string]any) int {
	novel := map[string]any{}
	_ = h.services.DB.Raw(`
		SELECT COALESCE(planned_volume_count, 0) AS planned_volume_count,
		       COALESCE(target_total_chapters, 0) AS target_total_chapters
		FROM novels WHERE id = ? LIMIT 1
	`, novelID).Scan(&novel).Error
	if count := pickCompatInt(novel["planned_volume_count"], 0); count > 0 {
		if target := pickCompatInt(novel["target_total_chapters"], 0); target > 0 && count > target {
			return target
		}
		return count
	}
	if chapters := pickCompatInt(outline["target_chapter_count"], 0); chapters > 0 {
		switch {
		case chapters >= 200:
			return 8
		case chapters >= 150:
			return 6
		case chapters >= 100:
			return 5
		case chapters >= 50:
			return 3
		default:
			return 2
		}
	}
	outlineLength := len([]rune(asString(outline["plot_structure"])))
	switch {
	case outlineLength > 10000:
		return 8
	case outlineLength > 5000:
		return 6
	case outlineLength > 2000:
		return 5
	default:
		return 3
	}
}

func (h *CompatHandler) useCurrentVolumeBlueprintMode(payload map[string]any, outline map[string]any) bool {
	mode := strings.ToLower(strings.TrimSpace(firstPayloadText(payload, "generationMode", "mode")))
	if mode == "multi_volume" || mode == "all_volumes" || mode == "legacy" || mode == "next_volume" {
		return false
	}
	if boolFromAny(outline["imported_novel"]) || boolFromAny(payload["importedNovel"]) {
		return false
	}
	if _, ok := payload["currentVolumeOnly"]; ok {
		return boolFromAny(payload["currentVolumeOnly"])
	}
	return true
}

func currentVolumeChapterCount(novel, _ map[string]any, payload map[string]any, totalChapters int) int {
	if count := pickCompatInt(firstNonNil(payload, "currentVolumeChapterCount", "current_volume_chapter_count"), 0); count > 0 {
		if totalChapters > 0 && count > totalChapters {
			return totalChapters
		}
		return count
	}
	if totalChapters <= 0 {
		totalChapters = 100
	}
	if planned := pickCompatInt(firstNonNil(novel, "planned_volume_count", "plannedVolumeCount"), 0); planned > 1 {
		// planned_volume_count is the user's volume-level plan. Keep the
		// chapter span derived from it instead of silently forcing every volume
		// into a 20-60 chapter range, which changes a planned 3-volume/300-
		// chapter novel into five volumes.
		count := (totalChapters + planned - 1) / planned
		if count < 1 {
			return 1
		}
		if count > totalChapters {
			return totalChapters
		}
		return count
	}
	switch {
	case totalChapters >= 200:
		return 40
	case totalChapters >= 100:
		return 30
	case totalChapters >= 50:
		return 25
	default:
		if totalChapters < 1 {
			return 20
		}
		return totalChapters
	}
}

func (h *CompatHandler) createConfirmedOutlineVolumeTask(userID, novelID int64, volumeCount int, payload map[string]any) int64 {
	if !h.services.Schema.TableExists("ai_tasks") {
		return 0
	}
	params := map[string]any{
		"novelId":       novelID,
		"volumeCount":   volumeCount,
		"operationType": "GENERATE_VOLUMES_FROM_CONFIRMED_OUTLINE",
	}
	if boolFromAny(payload["currentVolumeOnly"]) {
		params["currentVolumeOnly"] = true
		params["generationMode"] = "current_volume"
	}
	if boolFromAny(payload["appendNextVolume"]) || boolFromAny(payload["nextVolume"]) {
		params["appendNextVolume"] = true
		params["generationMode"] = "next_volume"
	}
	if value, ok := payload["volumeTemplateId"]; ok {
		params["volumeTemplateId"] = value
	}
	if replaceVolumeID := pickCompatInt64(firstNonNil(payload, "replaceVolumeId", "replace_volume_id"), 0); replaceVolumeID > 0 {
		params["replaceVolumeId"] = replaceVolumeID
		params["operationType"] = "REGENERATE_CURRENT_VOLUME_BLUEPRINT"
	}
	paramsJSON, _ := json.Marshal(params)
	taskName := "基于确认大纲生成卷规划"
	if boolFromAny(payload["appendNextVolume"]) || boolFromAny(payload["nextVolume"]) {
		taskName = "基于当前上下文生成下一卷蓝图"
	} else if pickCompatInt64(firstNonNil(payload, "replaceVolumeId", "replace_volume_id"), 0) > 0 {
		taskName = "原位重生成当前卷蓝图"
	} else if boolFromAny(payload["currentVolumeOnly"]) {
		taskName = "基于确认大纲生成当前卷蓝图"
	}
	record := map[string]any{
		"name":                 taskName,
		"type":                 "STORY_OUTLINE",
		"status":               "PENDING",
		"progress_percentage":  0,
		"estimated_completion": time.Now().Add(5 * time.Minute),
		"max_retries":          3,
		"parameters":           string(paramsJSON),
		"user_id":              userID,
		"created_by":           userID,
		"novel_id":             novelID,
		"created_at":           time.Now(),
		"updated_at":           time.Now(),
	}
	if err := h.services.DB.Table("ai_tasks").Create(record).Error; err != nil {
		return 0
	}
	var taskID int64
	_ = h.services.DB.Raw(`SELECT LAST_INSERT_ID()`).Scan(&taskID).Error
	return taskID
}

func (h *CompatHandler) runConfirmedOutlineVolumeTask(ctx context.Context, taskID, userID, novelID, outlineID int64, volumeCount int, payload map[string]any, outline map[string]any) {
	currentOnly := h.useCurrentVolumeBlueprintMode(payload, outline)
	if currentOnly {
		volumeCount = 1
	}
	taskMessage := "准备基于确认大纲生成卷规划"
	doneMessage := "卷规划生成完成"
	if boolFromAny(payload["appendNextVolume"]) || boolFromAny(payload["nextVolume"]) {
		taskMessage = "准备基于当前上下文生成下一卷蓝图"
		doneMessage = "下一卷蓝图生成完成"
	} else if pickCompatInt64(firstNonNil(payload, "replaceVolumeId", "replace_volume_id"), 0) > 0 {
		taskMessage = "准备原位重生成当前卷蓝图"
		doneMessage = "当前卷蓝图原位重生成完成"
	} else if currentOnly {
		taskMessage = "准备基于确认大纲生成当前卷蓝图"
		doneMessage = "当前卷蓝图生成完成"
	}
	h.updateAITaskProgress(taskID, 10, "RUNNING", taskMessage)
	volumes, err := h.generateConfirmedOutlineVolumes(ctx, userID, novelID, outlineID, volumeCount, payload, outline)
	if err != nil {
		h.failAITask(taskID, "生成失败: "+err.Error())
		return
	}
	output, _ := json.Marshal(map[string]any{"volumes": volumes, "volumeCount": len(volumes), "novelId": novelID})
	h.updateAITaskProgress(taskID, 100, "COMPLETED", doneMessage)
	h.completeAITask(taskID, string(output))
}

func (h *CompatHandler) updateAITask(taskID int64, updates map[string]any) {
	if taskID <= 0 || !h.services.Schema.TableExists("ai_tasks") {
		return
	}
	_ = h.services.DB.Table("ai_tasks").Where("id = ?", taskID).Updates(updates).Error
}

func (h *CompatHandler) updateAITaskProgress(taskID int64, progress int, status, message string) {
	updates := map[string]any{
		"status":              strings.ToUpper(status),
		"progress_percentage": progress,
		"output":              trimAITaskText(message, 1500),
		"updated_at":          time.Now(),
	}
	if strings.EqualFold(status, "RUNNING") {
		updates["started_at"] = time.Now()
	}
	h.updateAITask(taskID, updates)
}

func (h *CompatHandler) completeAITask(taskID int64, output string) {
	h.updateAITask(taskID, map[string]any{
		"status":              "COMPLETED",
		"progress_percentage": 100,
		"output":              trimAITaskText(output, 4000),
		"completed_at":        time.Now(),
		"updated_at":          time.Now(),
	})
}

func (h *CompatHandler) failAITask(taskID int64, errorMessage string) {
	h.updateAITask(taskID, map[string]any{
		"status":       "FAILED",
		"error":        trimAITaskText(errorMessage, 1000),
		"completed_at": time.Now(),
		"updated_at":   time.Now(),
	})
}

func trimAITaskText(text string, limit int) string {
	text = strings.TrimSpace(text)
	if limit <= 0 || text == "" {
		return text
	}
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit]) + "..."
}

func (h *CompatHandler) generateConfirmedOutlineVolumes(ctx context.Context, userID, novelID, outlineID int64, volumeCount int, payload map[string]any, outline map[string]any) ([]map[string]any, error) {
	novel := map[string]any{}
	_ = h.services.DB.Raw(`
		SELECT id, COALESCE(title, '') AS title, COALESCE(description, '') AS description,
		       COALESCE(outline, '') AS outline, COALESCE(target_total_chapters, 0) AS target_total_chapters,
		       COALESCE(total_word_target, 0) AS total_word_target, COALESCE(planned_volume_count, 0) AS planned_volume_count
		FROM novels WHERE id = ? LIMIT 1
	`, novelID).Scan(&novel).Error
	if len(novel) == 0 {
		return nil, fmt.Errorf("小说不存在: %d", novelID)
	}
	fullOutline := fullOutlineContext(h.services.DB, novelID)
	if fullOutline == "" {
		return nil, fmt.Errorf("请先生成并确认全书大纲")
	}
	if strings.TrimSpace(asString(outline["plot_structure"])) == "" {
		outline = copyMap(outline)
		outline["plot_structure"] = fullOutline
	}
	if boolFromAny(payload["appendNextVolume"]) || boolFromAny(payload["nextVolume"]) {
		payload["appendNextVolume"] = true
		payload["generationMode"] = "next_volume"
		return h.generateNextConfirmedOutlineVolume(ctx, userID, novelID, outlineID, novel, outline, payload)
	}
	replaceVolumeID := pickCompatInt64(firstNonNil(payload, "replaceVolumeId", "replace_volume_id"), 0)
	currentOnly := h.useCurrentVolumeBlueprintMode(payload, outline) || replaceVolumeID > 0
	if currentOnly {
		volumeCount = 1
		payload["currentVolumeOnly"] = true
		payload["generationMode"] = "current_volume"
	}
	replacementVolume := map[string]any{}
	if replaceVolumeID > 0 {
		_ = h.services.DB.Raw(`
			SELECT id, novel_id, COALESCE(volume_number, 0) AS volume_number,
			       COALESCE(chapter_start, 0) AS chapter_start, COALESCE(chapter_end, 0) AS chapter_end
			FROM novel_volumes WHERE id = ? AND novel_id = ? LIMIT 1
		`, replaceVolumeID, novelID).Scan(&replacementVolume).Error
		if len(replacementVolume) == 0 {
			return nil, fmt.Errorf("未找到要重生成的当前卷: %d", replaceVolumeID)
		}
		volumeNumber := pickCompatInt(firstNonNil(replacementVolume, "volume_number", "volumeNumber"), 1)
		chapterStart := pickCompatInt(firstNonNil(replacementVolume, "chapter_start", "chapterStart"), 1)
		chapterEnd := pickCompatInt(firstNonNil(replacementVolume, "chapter_end", "chapterEnd"), chapterStart)
		chapterCount := chapterEnd - chapterStart + 1
		if chapterCount <= 0 {
			chapterCount = 1
		}
		payload["currentVolumeNumber"] = volumeNumber
		payload["currentVolumeChapterCount"] = chapterCount
		payload["existingVolumeWritingContext"] = h.nextVolumeContinuationContext(novelID, replacementVolume)
	} else if currentOnly {
		var existingVolumeCount int64
		_ = h.services.DB.Raw(`SELECT COUNT(*) FROM novel_volumes WHERE novel_id = ?`, novelID).Scan(&existingVolumeCount).Error
		if existingVolumeCount > 0 {
			return nil, errors.New("当前小说已有卷蓝图；重生成时必须指定 replaceVolumeId，生成后续卷时请使用 next_volume 模式")
		}
	}
	if volumeCount <= 0 {
		volumeCount = 5
	}
	totalChapters := pickCompatInt(novel["target_total_chapters"], 0)
	if totalChapters <= 0 {
		totalChapters = pickCompatInt(outline["target_chapter_count"], 100)
	}
	if totalChapters <= 0 {
		totalChapters = 100
	}
	// Never create more planned volumes than there are chapters to distribute.
	// Without this guard integer division produces one chapter per volume and
	// the generated ranges can extend beyond the novel's target chapter count.
	if !currentOnly && totalChapters > 0 && volumeCount > totalChapters {
		volumeCount = totalChapters
	}

	prompt := h.buildConfirmedOutlineVolumePrompt(novel, outline, payload, volumeCount, pickCompatInt64(payload["volumeTemplateId"], 0))
	result, err := h.services.AI.CallWithConfig(ctx, userID, prompt, requestedModelDeep(payload), aiRequestConfig(payload), optionalInt(payload["maxTokens"]), optionalFloat(payload["temperature"]), "generate_volumes_from_confirmed_outline")
	generationLabel := "卷规划"
	if replaceVolumeID > 0 {
		generationLabel = "指定卷蓝图"
	} else if currentOnly {
		generationLabel = "当前卷蓝图"
	}
	if err != nil {
		if strings.TrimSpace(result.ErrorMessage) != "" {
			return nil, fmt.Errorf("生成%s失败: %s", generationLabel, result.ErrorMessage)
		}
		return nil, fmt.Errorf("生成%s失败: %w", generationLabel, err)
	}
	var plans []map[string]any
	if currentOnly {
		// The first/current-volume blueprint prompt is Markdown-only. Keep this
		// path independent from the legacy JSON/multi-volume parser so a valid
		// Markdown document is saved verbatim as content_outline.
		currentVolumeNumber := pickCompatInt(firstNonNil(payload, "currentVolumeNumber", "current_volume_number"), 1)
		plan, parseErr := parseMarkdownVolumeBlueprint(result.Content, currentVolumeNumber)
		if parseErr != nil {
			return nil, fmt.Errorf("生成%s失败: %w", generationLabel, parseErr)
		}
		plans = []map[string]any{plan}
	} else {
		plans, err = parseConfirmedVolumePlans(result.Content, volumeCount)
		if err != nil {
			return nil, fmt.Errorf("生成%s失败: %w", generationLabel, err)
		}
	}

	totalWords := pickCompatInt(novel["total_word_target"], 0)
	avgWordsPerChapter := 1200
	if totalChapters > 0 && totalWords > 0 {
		avgWordsPerChapter = totalWords / totalChapters
		if avgWordsPerChapter < 500 {
			avgWordsPerChapter = 500
		}
	}

	saved := make([]map[string]any, 0, len(plans))
	err = h.services.DB.Transaction(func(tx *gorm.DB) error {
		if replaceVolumeID > 0 {
			record, replaceErr := h.replaceConfirmedOutlineVolume(tx, userID, novelID, outlineID, replacementVolume, plans[0])
			if replaceErr != nil {
				return replaceErr
			}
			saved = append(saved, record)
			return tx.Table("novels").Where("id = ?", novelID).Updates(map[string]any{"creation_stage": "VOLUMES_GENERATED", "updated_at": time.Now()}).Error
		}
		if h.services.Schema.TableExists("volume_chapter_outlines") {
			if err := tx.Exec(`DELETE vco FROM volume_chapter_outlines vco JOIN novel_volumes nv ON nv.id = vco.volume_id WHERE nv.novel_id = ?`, novelID).Error; err != nil {
				return err
			}
		}
		if h.services.Schema.TableExists("foreshadow_lifecycle_log") {
			if err := tx.Exec(`DELETE fll FROM foreshadow_lifecycle_log fll JOIN novel_volumes nv ON nv.id = fll.volume_id WHERE nv.novel_id = ?`, novelID).Error; err != nil {
				return err
			}
		}
		if err := tx.Table("novel_volumes").Where("novel_id = ?", novelID).Delete(nil).Error; err != nil {
			return err
		}

		currentChapter := 1
		for i, plan := range plans {
			if i >= volumeCount {
				break
			}
			chaptersPerVolume := 0
			if currentOnly {
				chaptersPerVolume = currentVolumeChapterCount(novel, outline, payload, totalChapters)
			} else {
				chaptersPerVolume = totalChapters / volumeCount
				if i < totalChapters%volumeCount {
					chaptersPerVolume++
				}
			}
			if chaptersPerVolume <= 0 {
				chaptersPerVolume = 1
			}
			chapterStart := currentChapter
			chapterEnd := currentChapter + chaptersPerVolume - 1
			currentChapter = chapterEnd + 1
			record := map[string]any{
				"novel_id":             novelID,
				"outline_id":           outlineID,
				"title":                valueOr(pickText(plan, "title", "volumeTitle", "卷名"), fmt.Sprintf("第%d卷", i+1)),
				"theme":                pickText(plan, "theme", "主题"),
				"description":          pickText(plan, "description", "summary", "简介"),
				"content_outline":      firstNonBlankString(pickText(plan, "contentOutline", "content_outline", "outline", "大纲"), pickText(plan, "description", "summary", "简介")),
				"volume_number":        i + 1,
				"chapter_start":        chapterStart,
				"chapter_end":          chapterEnd,
				"estimated_word_count": chaptersPerVolume * avgWordsPerChapter,
				"actual_word_count":    0,
				"key_events":           jsonOrText(firstNonNil(plan, "keyEvents", "key_events", "关键事件")),
				"character_development": jsonOrText(firstNonNil(plan,
					"characterDevelopment", "character_development", "人物成长")),
				"plot_threads":        jsonOrText(firstNonNil(plan, "plotThreads", "plot_threads", "剧情线")),
				"status":              "PLANNED",
				"is_ai_generated":     true,
				"last_modified_by_ai": time.Now().Format("2006-01-02 15:04:05"),
				"created_by":          userID,
				"created_at":          time.Now(),
				"updated_at":          time.Now(),
			}
			if err := tx.Table("novel_volumes").Create(record).Error; err != nil {
				return err
			}
			var id int64
			_ = tx.Raw(`SELECT LAST_INSERT_ID()`).Scan(&id).Error
			record["id"] = id
			saved = append(saved, record)
		}
		if len(saved) == 0 {
			return fmt.Errorf("AI返回的%s没有可保存条目", generationLabel)
		}
		return tx.Table("novels").Where("id = ?", novelID).Updates(map[string]any{"creation_stage": "VOLUMES_GENERATED", "updated_at": time.Now()}).Error
	})
	if err != nil {
		return nil, fmt.Errorf("生成%s失败: %w", generationLabel, err)
	}
	if outlineID > 0 {
		go h.extractCoreSettingsForOutline(context.Background(), userID, outlineID, requestedModelDeep(payload))
	}
	return saved, nil
}

func (h *CompatHandler) replaceConfirmedOutlineVolume(tx *gorm.DB, userID, novelID, outlineID int64, currentVolume, plan map[string]any) (map[string]any, error) {
	volumeID := pickCompatInt64(firstNonNil(currentVolume, "id"), 0)
	if tx == nil || volumeID <= 0 || pickCompatInt64(firstNonNil(currentVolume, "novel_id", "novelId"), 0) != novelID {
		return nil, errors.New("指定卷参数无效")
	}

	chapterStart := pickCompatInt(firstNonNil(currentVolume, "chapter_start", "chapterStart"), 1)
	chapterEnd := pickCompatInt(firstNonNil(currentVolume, "chapter_end", "chapterEnd"), chapterStart)
	lastWrittenInVolume := 0
	if h.services.Schema.TableExists("chapters") {
		var lastWrittenGlobal int
		_ = tx.Raw(`
			SELECT COALESCE(MAX(chapter_number), 0)
			FROM chapters
			WHERE novel_id = ?
			  AND chapter_number >= ?
			  AND chapter_number <= ?
			  AND COALESCE(content, '') <> ''
		`, novelID, chapterStart, chapterEnd).Scan(&lastWrittenGlobal).Error
		if lastWrittenGlobal >= chapterStart {
			lastWrittenInVolume = lastWrittenGlobal - chapterStart + 1
		}
	}

	if h.services.Schema.TableExists("volume_chapter_outlines") {
		query := tx.Table("volume_chapter_outlines").Where("volume_id = ?", volumeID)
		if lastWrittenInVolume > 0 {
			query = query.Where("chapter_in_volume > ?", lastWrittenInVolume)
		}
		if err := query.Delete(nil).Error; err != nil {
			return nil, err
		}
	}
	if h.services.Schema.TableExists("foreshadow_lifecycle_log") {
		query := tx.Table("foreshadow_lifecycle_log").Where("volume_id = ?", volumeID)
		if lastWrittenInVolume > 0 {
			query = query.Where("chapter_in_volume > ?", lastWrittenInVolume)
		}
		if err := query.Delete(nil).Error; err != nil {
			return nil, err
		}
	}

	volumeNumber := pickCompatInt(firstNonNil(currentVolume, "volume_number", "volumeNumber"), 1)
	updates := map[string]any{
		"outline_id":      outlineID,
		"title":           valueOr(pickText(plan, "title", "volumeTitle", "卷名"), fmt.Sprintf("第%d卷", volumeNumber)),
		"theme":           pickText(plan, "theme", "主题"),
		"description":     pickText(plan, "description", "summary", "简介"),
		"content_outline": firstNonBlankString(pickText(plan, "contentOutline", "content_outline", "outline", "大纲"), pickText(plan, "description", "summary", "简介")),
		"key_events":      jsonOrText(firstNonNil(plan, "keyEvents", "key_events", "关键事件")),
		"character_development": jsonOrText(firstNonNil(plan,
			"characterDevelopment", "character_development", "人物成长")),
		"plot_threads":        jsonOrText(firstNonNil(plan, "plotThreads", "plot_threads", "剧情线")),
		"is_ai_generated":     true,
		"last_modified_by_ai": time.Now().Format("2006-01-02 15:04:05"),
		"updated_at":          time.Now(),
	}
	if err := tx.Table("novel_volumes").Where("id = ? AND novel_id = ?", volumeID, novelID).Updates(updates).Error; err != nil {
		return nil, err
	}

	record := copyMap(currentVolume)
	for key, value := range updates {
		record[key] = value
	}
	record["id"] = volumeID
	record["novel_id"] = novelID
	record["volume_number"] = volumeNumber
	record["chapter_start"] = chapterStart
	record["chapter_end"] = chapterEnd
	record["regenerated_by"] = userID
	record["preserved_written_outline_count"] = lastWrittenInVolume
	return record, nil
}

type nextVolumeCharacterStateUpdate struct {
	CharacterName string
	CurrentState  string
	IsActive      bool
}

func (h *CompatHandler) planNextVolumeCharacterStates(ctx context.Context, userID, novelID int64, previousVolume map[string]any, payload map[string]any) ([]nextVolumeCharacterStateUpdate, error) {
	if h.services.Schema == nil || !h.services.Schema.TableExists("novel_character_archives") {
		return nil, nil
	}
	archives := make([]map[string]any, 0)
	_ = h.services.DB.Raw(`
		SELECT character_name, profile_json, COALESCE(current_state, '') AS current_state, is_active
		FROM novel_character_archives
		WHERE novel_id = ? AND is_active = 1
		ORDER BY introduced_volume_number ASC, id ASC
	`, novelID).Scan(&archives).Error
	if len(archives) == 0 {
		return nil, nil
	}
	archiveLines := make([]string, 0, len(archives))
	known := make(map[string]struct{}, len(archives))
	for _, archive := range archives {
		name := strings.TrimSpace(firstPayloadText(archive, "character_name"))
		if name == "" {
			continue
		}
		known[name] = struct{}{}
		archiveLines = append(archiveLines, fmt.Sprintf("- %s\n档案：%s\n旧状态：%s", name,
			firstPayloadText(archive, "profile_json"),
			valueOr(firstPayloadText(archive, "current_state"), "无")))
	}
	if len(archiveLines) == 0 {
		return nil, nil
	}
	continuation := h.nextVolumeContinuationContext(novelID, previousVolume)
	prompt := fmt.Sprintf(`你是长篇小说连续性编辑。根据上一卷实际写作结果，为现有角色更新进入下一卷前的当前状态。

【上一卷实际结果】
%s

【现有角色档案】
%s

只输出严格 JSON 数组。每项只能包含：
{"character_name":"已有角色名","current_state":"角色在下一卷开头可直接使用的状态，包含位置、关系、目标、伤势或能力变化等实际发生变化","is_active":true}

规则：
1. 只能更新上方已有角色，不能创建新角色。
2. 以真实已写内容为准；无法确认的内容不要杜撰。
3. 已死亡、离场或本卷后不再活跃的角色，is_active 为 false，并在 current_state 写明原因。
4. 只返回状态确实变化或必须明确去留的角色；没有变化可以省略。`, continuation, strings.Join(archiveLines, "\n\n"))
	result, err := h.services.AI.CallWithConfig(ctx, userID, prompt, requestedModelDeep(payload), aiRequestConfig(payload), optionalInt(payload["maxTokens"]), optionalFloat(payload["temperature"]), "next_volume_character_state")
	if err != nil {
		return nil, err
	}
	jsonText := extractJSONArrayContent(result.Content)
	if jsonText == "" {
		return nil, fmt.Errorf("角色状态更新必须返回 JSON 数组")
	}
	var parsed []map[string]any
	if err := json.Unmarshal([]byte(sanitizeAIJSONText(jsonText)), &parsed); err != nil {
		return nil, fmt.Errorf("解析角色状态更新失败: %w", err)
	}
	updates := make([]nextVolumeCharacterStateUpdate, 0, len(parsed))
	for _, item := range parsed {
		name := strings.TrimSpace(firstPayloadText(item, "character_name", "characterName", "name"))
		state := strings.TrimSpace(firstPayloadText(item, "current_state", "currentState", "state"))
		if name == "" || state == "" {
			continue
		}
		if _, ok := known[name]; !ok {
			continue
		}
		updates = append(updates, nextVolumeCharacterStateUpdate{
			CharacterName: name,
			CurrentState:  state,
			IsActive:      boolValue(item["is_active"], true),
		})
	}
	return updates, nil
}

func applyNextVolumeCharacterStateUpdates(tx *gorm.DB, novelID int64, updates []nextVolumeCharacterStateUpdate) error {
	if tx == nil || novelID <= 0 {
		return nil
	}
	for _, update := range updates {
		if err := tx.Table("novel_character_archives").Where("novel_id = ? AND character_name = ?", novelID, update.CharacterName).Updates(map[string]any{
			"current_state": update.CurrentState,
			"is_active":     update.IsActive,
			"updated_at":    time.Now(),
		}).Error; err != nil {
			return err
		}
	}
	return nil
}

func (h *CompatHandler) generateNextConfirmedOutlineVolume(ctx context.Context, userID, novelID, outlineID int64, novel, outline, payload map[string]any) ([]map[string]any, error) {
	if !h.services.Schema.TableExists("novel_volumes") {
		return nil, fmt.Errorf("卷表不存在")
	}
	existing := make([]map[string]any, 0)
	_ = h.services.DB.Raw(`
		SELECT id, novel_id, COALESCE(volume_number, 0) AS volume_number,
		       COALESCE(title, '') AS title, COALESCE(theme, '') AS theme,
		       COALESCE(content_outline, '') AS content_outline,
		       COALESCE(chapter_start, 0) AS chapter_start, COALESCE(chapter_end, 0) AS chapter_end
		FROM novel_volumes
		WHERE novel_id = ?
		ORDER BY volume_number ASC, chapter_start ASC, id ASC
	`, novelID).Scan(&existing).Error
	if len(existing) == 0 {
		return h.generateConfirmedOutlineVolumes(ctx, userID, novelID, outlineID, 1, map[string]any{
			"currentVolumeOnly": true,
			"generationMode":    "current_volume",
			"volumeTemplateId":  payload["volumeTemplateId"],
		}, outline)
	}

	last := copyMap(existing[len(existing)-1])
	lastStart := pickCompatInt(firstNonNil(last, "chapter_start", "chapterStart"), 1)
	lastEnd := pickCompatInt(firstNonNil(last, "chapter_end", "chapterEnd"), 0)
	if lastWritten := h.lastWrittenChapterInVolume(novelID, last); lastWritten >= lastStart && lastWritten < lastEnd {
		last["chapter_end"] = lastWritten
	}
	nextVolumeNumber := pickCompatInt(firstNonNil(last, "volume_number", "volumeNumber"), len(existing)) + 1
	lastChapterEnd := pickCompatInt(firstNonNil(last, "chapter_end", "chapterEnd"), 0)
	nextChapterStart := lastChapterEnd + 1
	if nextChapterStart <= 1 {
		nextChapterStart = pickCompatInt(firstNonNil(last, "chapter_start", "chapterStart"), 0) + currentVolumeChapterCount(novel, outline, payload, 100)
	}

	totalChapters := pickCompatInt(novel["target_total_chapters"], 0)
	if totalChapters <= 0 {
		totalChapters = pickCompatInt(outline["target_chapter_count"], 0)
	}
	if totalChapters > 0 && lastChapterEnd >= totalChapters {
		return nil, fmt.Errorf("当前卷已经是最终卷，目标总章节已覆盖到第%d章", lastChapterEnd)
	}

	chaptersPerVolume := currentVolumeChapterCount(novel, outline, payload, totalChapters)
	if chaptersPerVolume <= 0 {
		chaptersPerVolume = 30
	}
	if totalChapters > 0 && nextChapterStart+chaptersPerVolume-1 > totalChapters {
		chaptersPerVolume = totalChapters - nextChapterStart + 1
	}
	if chaptersPerVolume <= 0 {
		return nil, fmt.Errorf("当前卷已经结束，暂无可规划的下一卷章节范围")
	}

	messages := h.buildNextVolumeBlueprintMessages(novel, outline, existing, payload, nextVolumeNumber, nextChapterStart, chaptersPerVolume)
	result, err := h.services.AI.CallMessagesWithConfig(ctx, userID, messages, requestedModelDeep(payload), aiRequestConfig(payload), optionalInt(payload["maxTokens"]), optionalFloat(payload["temperature"]), "generate_next_volume_blueprint")
	if err != nil {
		if strings.TrimSpace(result.ErrorMessage) != "" {
			return nil, fmt.Errorf("生成下一卷蓝图失败: %s", result.ErrorMessage)
		}
		return nil, fmt.Errorf("生成下一卷蓝图失败: %w", err)
	}
	plan, err := parseMarkdownVolumeBlueprint(result.Content, nextVolumeNumber)
	if err != nil {
		return nil, fmt.Errorf("生成下一卷蓝图失败: %w", err)
	}
	stateUpdates, stateErr := h.planNextVolumeCharacterStates(ctx, userID, novelID, last, payload)

	totalWords := pickCompatInt(novel["total_word_target"], 0)
	avgWordsPerChapter := 1200
	if totalChapters > 0 && totalWords > 0 {
		avgWordsPerChapter = totalWords / totalChapters
		if avgWordsPerChapter < 500 {
			avgWordsPerChapter = 500
		}
	}

	nextChapterEnd := nextChapterStart + chaptersPerVolume - 1
	outlineRef := any(nil)
	if outlineID > 0 {
		outlineRef = outlineID
	}
	record := map[string]any{
		"novel_id":              novelID,
		"outline_id":            outlineRef,
		"title":                 valueOr(pickText(plan, "title", "volumeTitle", "卷名"), fmt.Sprintf("第%d卷", nextVolumeNumber)),
		"theme":                 pickText(plan, "theme", "主题"),
		"description":           pickText(plan, "description", "summary", "简介"),
		"content_outline":       firstNonBlankString(pickText(plan, "contentOutline", "content_outline", "outline", "大纲"), pickText(plan, "description", "summary", "简介")),
		"volume_number":         nextVolumeNumber,
		"chapter_start":         nextChapterStart,
		"chapter_end":           nextChapterEnd,
		"estimated_word_count":  chaptersPerVolume * avgWordsPerChapter,
		"actual_word_count":     0,
		"key_events":            jsonOrText(firstNonNil(plan, "keyEvents", "key_events", "关键事件")),
		"character_development": jsonOrText(firstNonNil(plan, "characterDevelopment", "character_development", "人物成长")),
		"plot_threads":          jsonOrText(firstNonNil(plan, "plotThreads", "plot_threads", "剧情线")),
		"status":                "IN_PROGRESS",
		"is_ai_generated":       true,
		"last_modified_by_ai":   time.Now().Format("2006-01-02 15:04:05"),
		"created_by":            userID,
		"created_at":            time.Now(),
		"updated_at":            time.Now(),
	}
	if err := h.services.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Table("novel_volumes").Create(record).Error; err != nil {
			return err
		}
		var id int64
		_ = tx.Raw(`SELECT LAST_INSERT_ID()`).Scan(&id).Error
		record["id"] = id
		if err := applyNextVolumeCharacterStateUpdates(tx, novelID, stateUpdates); err != nil {
			return err
		}
		if err := seedFirstVolumeProfiles(tx, novelID, id, nextVolumeNumber); err != nil {
			return err
		}
		return tx.Table("novels").Where("id = ?", novelID).Updates(map[string]any{"creation_stage": "VOLUMES_GENERATED", "updated_at": time.Now()}).Error
	}); err != nil {
		return nil, fmt.Errorf("保存下一卷蓝图失败: %w", err)
	}
	if stateErr != nil {
		record["character_state_warning"] = stateErr.Error()
	}
	// Existing roles have been snapshotted above. This separate append-only pass
	// adds only new roles that the newly generated volume actually needs.
	profilePayload := copyMap(payload)
	profilePayload["appendOnly"] = true
	profilePayload["existingProfiles"] = NewVolumeHandler(h.services).volumeProfilesContext(pickCompatInt64(record["id"], 0))
	profileResult, profileErr := NewVolumeHandler(h.services).generateVolumeCharacterProfilesForVolume(ctx, userID, pickCompatInt64(record["id"], 0), profilePayload)
	if profileErr != nil {
		record["character_profile_warning"] = profileErr.Error()
	} else if profiles, ok := profileResult["profiles"].([]map[string]any); ok && len(profiles) > 0 {
		if err := h.services.DB.Transaction(func(tx *gorm.DB) error {
			return syncNewVolumeProfilesToArchives(tx, novelID, nextVolumeNumber, profiles)
		}); err != nil {
			record["character_profile_warning"] = err.Error()
		}
	}
	return []map[string]any{record}, nil
}

// parseMarkdownVolumeBlueprint is intentionally Markdown-only. Both the
// first/current-volume and next-volume prompts produce a document, not a JSON
// record. The whole document is stored as content_outline; a title is optional
// metadata extracted from a Markdown heading or a "卷名：" line and otherwise
// defaults to 第N卷.
func parseMarkdownVolumeBlueprint(response string, volumeNumber int) (map[string]any, error) {
	content := stripMarkdownCodeFence(stripAIReasoningFromVolumeResponse(response))
	if content == "" {
		return nil, errors.New("AI返回的卷蓝图内容为空")
	}
	if volumeNumber <= 0 {
		volumeNumber = 1
	}
	title := extractOptionalMarkdownVolumeTitle(content)
	if title == "" {
		title = fmt.Sprintf("第%d卷", volumeNumber)
	}
	return map[string]any{
		"title":          title,
		"theme":          extractMarkdownLabelValue(content, "本卷主题", "卷主题", "主题"),
		"description":    extractMarkdownLabelValue(content, "本卷简介", "卷简介", "简介"),
		"contentOutline": content,
	}, nil
}

// parseNextVolumeBlueprintMarkdown is kept as a compatibility wrapper for
// callers/tests that used the old, next-volume-specific name.
func parseNextVolumeBlueprintMarkdown(response string, volumeNumber int) (map[string]any, error) {
	return parseMarkdownVolumeBlueprint(response, volumeNumber)
}

func stripMarkdownCodeFence(content string) string {
	lines := strings.Split(strings.TrimSpace(content), "\n")
	if len(lines) > 0 && strings.HasPrefix(strings.TrimSpace(strings.ToLower(lines[0])), "```") {
		lines = lines[1:]
	}
	if len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "```" {
		lines = lines[:len(lines)-1]
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func extractOptionalMarkdownVolumeTitle(content string) string {
	for _, rawLine := range strings.Split(content, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		cleaned := strings.TrimSpace(strings.TrimLeft(line, "#*- 　\t"))
		for _, label := range []string{"建议卷名", "本卷卷名", "卷标题", "卷名"} {
			if value := markdownLabelValue(cleaned, label); value != "" {
				return value
			}
		}
		if isVolumeHeadingLine(line) {
			for _, separator := range []string{"：", ":"} {
				if index := strings.Index(cleaned, separator); index >= 0 {
					if value := cleanMarkdownTitle(cleaned[index+len(separator):]); value != "" {
						return value
					}
				}
			}
			// A structural heading such as "# 第1卷蓝图" is not a volume
			// name. Do not fall through and accidentally save the whole heading
			// as the name when the model leaves the optional name blank.
			continue
		}
		if strings.Contains(cleaned, "蓝图") || strings.Contains(cleaned, "卷规划") {
			for _, separator := range []string{"：", ":"} {
				if index := strings.Index(cleaned, separator); index >= 0 {
					if value := cleanMarkdownTitle(cleaned[index+len(separator):]); value != "" {
						return value
					}
				}
			}
		}
		if strings.HasPrefix(line, "# ") {
			if value := cleanMarkdownTitle(strings.TrimSpace(strings.TrimPrefix(line, "# "))); value != "" {
				return value
			}
		}
	}
	return ""
}

func extractMarkdownLabelValue(content string, labels ...string) string {
	for _, rawLine := range strings.Split(content, "\n") {
		line := strings.TrimSpace(strings.TrimLeft(rawLine, "#*- 　\t"))
		for _, label := range labels {
			if value := markdownLabelValue(line, label); value != "" {
				return value
			}
		}
	}
	return ""
}

func markdownLabelValue(line, label string) string {
	if !strings.HasPrefix(strings.ToLower(line), strings.ToLower(label)) {
		return ""
	}
	rest := strings.TrimSpace(line[len(label):])
	rest = strings.TrimSpace(strings.TrimLeft(rest, "：:"))
	return cleanMarkdownTitle(rest)
}

func cleanMarkdownTitle(value string) string {
	value = strings.TrimSpace(value)
	if value == "" || value == "[卷名]" || value == "卷名" || strings.Contains(value, "__") {
		return ""
	}
	if strings.Contains(value, "卷概览") || strings.Contains(value, "构思框架") || strings.Contains(value, "下一卷蓝图") {
		return ""
	}
	return value
}

func (h *CompatHandler) buildNextVolumeBlueprintMessages(novel, outline map[string]any, existing []map[string]any, payload map[string]any, nextVolumeNumber, nextChapterStart, chapterCount int) []service.AIMessage {
	fullOutlineContent := firstNonBlankString(asString(outline["plot_structure"]), asString(outline["basic_idea"]), asString(novel["outline"]))
	summaries := make([]string, 0, len(existing))
	for _, volume := range existing {
		summaries = append(summaries, fmt.Sprintf("第%v卷：%s\n章节：%v-%v\n主题：%s\n蓝图：%s",
			firstNonNil(volume, "volume_number", "volumeNumber"),
			pickText(volume, "title", "卷名"),
			firstNonNil(volume, "chapter_start", "chapterStart"),
			firstNonNil(volume, "chapter_end", "chapterEnd"),
			pickText(volume, "theme", "主题"),
			pickText(volume, "content_outline", "contentOutline", "outline"),
		))
	}
	lastVolume := map[string]any{}
	if len(existing) > 0 {
		lastVolume = existing[len(existing)-1]
	}
	continuationContext := h.nextVolumeContinuationContext(pickCompatInt64(novel["id"], 0), lastVolume)
	userRequirement := firstPayloadText(payload, "userRequirement", "requirement", "nextVolumeIdea", "idea", "instructions")
	systemPrompt := managedPromptContent(h.services, "volume.next_blueprint.v1")
	if strings.TrimSpace(systemPrompt) == "" {
		systemPrompt = nextVolumeBlueprintFallbackSystemPrompt()
	}
	systemPrompt = strings.TrimSpace(regexpTemplateVariable.ReplaceAllString(renderPromptTemplate(systemPrompt, map[string]any{}), ""))
	systemPrompt += fmt.Sprintf(`

【本次调用的硬性输出边界】
1. 你现在只负责生成第%d卷，最终文档必须是“第%d卷蓝图”，不能输出第一卷、当前卷或上一卷蓝图。
2. 【已有卷蓝图】和【上一卷实际写作结果】只用于承接事实，绝不能原样复述、复制或把上一卷的章节范围和事件当作本次输出。
3. 输出的章节范围必须是第%d-%d章；如果输入资料与此冲突，以这个范围为准。
4. 输出必须直接从第%d卷蓝图 Markdown 标题开始，完整输出下一卷内容，不要输出分析过程、解释、JSON 或代码块。`,
		nextVolumeNumber, nextVolumeNumber, nextChapterStart, nextChapterStart+chapterCount-1, nextVolumeNumber)
	context := fmt.Sprintf(`【本次任务】
生成下一卷蓝图。请严格承接提供的既成事实。

小说标题：《%s》
小说简介：%s

【全书大纲】
%s

【已有卷蓝图】
%s

注意：上面所有旧卷蓝图都是历史参考，不是本次输出；本次输出只能是第%d卷。

【上一卷实际写作结果（优先级高于原蓝图）】
%s

【下一卷生成参数】
下一卷：第%d卷
建议章节范围：第%d-%d章

【用户补充想法】
%s`,
		asString(novel["title"]), asString(novel["description"]), fullOutlineContent,
		strings.Join(summaries, "\n\n"), nextVolumeNumber, continuationContext, nextVolumeNumber, nextChapterStart, nextChapterStart+chapterCount-1, userRequirement)
	if currentDraft := strings.TrimSpace(firstPayloadText(payload, "currentBlueprint", "current_blueprint")); currentDraft != "" {
		context += "\n\n【当前预览蓝图】\n" + currentDraft + "\n\n本次为基于当前预览蓝图的重新生成：保留未被调整要求影响的内容，并输出完整的新蓝图。"
	}
	return []service.AIMessage{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: context},
	}
}

// buildNextVolumeBlueprintPrompt keeps prompt-focused callers and tests
// compatible while production sends the instruction and runtime context as
// separate chat messages.
func (h *CompatHandler) buildNextVolumeBlueprintPrompt(novel, outline map[string]any, existing []map[string]any, payload map[string]any, nextVolumeNumber, nextChapterStart, chapterCount int) string {
	messages := h.buildNextVolumeBlueprintMessages(novel, outline, existing, payload, nextVolumeNumber, nextChapterStart, chapterCount)
	if len(messages) < 2 {
		return ""
	}
	return messages[0].Content + "\n\n" + messages[1].Content
}

func nextVolumeBlueprintFallbackSystemPrompt() string {
	return `你是资深长篇网文卷纲策划。请只生成下一卷蓝图，并严格承接上一卷的既成事实。已写正文、完整章纲、人物状态、关系、未完成任务和未回收伏笔属于既成事实，优先级高于旧卷蓝图。

不要使用看点预测。输出必须与第一卷蓝图一致：只输出完整 Markdown，不输出 JSON、代码块或解释。必须包含：
# 第N卷蓝图：卷名
## 一、卷概览
## 二、看点兑现总表
## 三、结构与节奏图（含事件构思）
### 起
### 承
### 转
### 合
## 四、高光戏份清单（本卷最值钱的3-5场戏）
## 五、反预期节点
## 六、暗线清单
## 七、情绪波峰
## 八、卷内单元剧情
## 九、人物阶段变化
## 十、爽点链路
## 十一、伏笔计划
## 十二、章纲生成规则
## 十三、当前卷不要写
## 十四、卷末钩子`
}

type nextVolumeContinuationSnapshot struct {
	chapters          []map[string]any
	chapterOutlines   []map[string]any
	characterStates   []map[string]any
	relationships     []map[string]any
	openQuests        []map[string]any
	foreshadowingRows []map[string]any
}

func (h *CompatHandler) nextVolumeContinuationContext(novelID int64, lastVolume map[string]any) string {
	if h == nil || h.services == nil || h.services.DB == nil || h.services.Schema == nil || novelID <= 0 {
		return "（未读取到实际写作上下文，请谨慎承接上一卷蓝图。）"
	}

	snapshot := nextVolumeContinuationSnapshot{
		chapters:        h.nextVolumeWrittenChapterRows(novelID, lastVolume),
		chapterOutlines: h.nextVolumeWrittenChapterOutlineRows(novelID, lastVolume),
		characterStates: h.graphRows("graph_character_state", novelID, "last_updated_chapter DESC, id DESC"),
		relationships:   h.graphRows("graph_relationship_state", novelID, "last_updated_chapter DESC, strength DESC, id DESC"),
		openQuests:      h.graphRows("graph_open_quest", novelID, "last_updated_chapter DESC, id DESC"),
	}
	if h.services.Schema.TableExists("graph_foreshadowing") {
		snapshot.foreshadowingRows = h.graphRows("graph_foreshadowing", novelID, "planned_reveal_chapter ASC, introduced_chapter DESC, id DESC")
	} else if h.services.Schema.TableExists("novel_foreshadowing") {
		snapshot.foreshadowingRows = h.graphRows("novel_foreshadowing", novelID, "priority DESC, planted_chapter DESC, id DESC")
	}
	return formatNextVolumeContinuationSnapshot(snapshot)
}

func (h *CompatHandler) nextVolumeWrittenChapterRows(novelID int64, lastVolume map[string]any) []map[string]any {
	rows := make([]map[string]any, 0)
	if novelID <= 0 || !h.services.Schema.TableExists("chapters") {
		return rows
	}

	start := pickCompatInt(firstNonNil(lastVolume, "chapter_start", "chapterStart"), 0)
	end := pickCompatInt(firstNonNil(lastVolume, "chapter_end", "chapterEnd"), 0)
	summaryExpr := "'' AS summary"
	if h.services.Schema.ColumnExists("chapters", "summary") {
		summaryExpr = "COALESCE(summary, '') AS summary"
	}
	where := []string{"novel_id = ?", "CHAR_LENGTH(TRIM(COALESCE(content, ''))) > 0"}
	args := []any{novelID}
	if start > 0 {
		where = append(where, "chapter_number >= ?")
		args = append(args, start)
	}
	if end >= start && end > 0 {
		where = append(where, "chapter_number <= ?")
		args = append(args, end)
	}
	_ = h.services.DB.Raw(`
		SELECT id, COALESCE(chapter_number, 0) AS chapter_number,
		       COALESCE(title, '') AS title, `+summaryExpr+`, COALESCE(content, '') AS content
		FROM chapters
		WHERE `+strings.Join(where, " AND ")+`
		ORDER BY chapter_number ASC, id ASC
	`, args...).Scan(&rows).Error

	if len(rows) == 0 || !h.services.Schema.TableExists("chapter_summaries") {
		return rows
	}
	summaryWhere := []string{"novel_id = ?"}
	summaryArgs := []any{novelID}
	if start > 0 {
		summaryWhere = append(summaryWhere, "chapter_number >= ?")
		summaryArgs = append(summaryArgs, start)
	}
	if end >= start && end > 0 {
		summaryWhere = append(summaryWhere, "chapter_number <= ?")
		summaryArgs = append(summaryArgs, end)
	}
	storedSummaries := make([]map[string]any, 0)
	_ = h.services.DB.Raw(`
		SELECT COALESCE(chapter_number, 0) AS chapter_number, COALESCE(summary, '') AS summary
		FROM chapter_summaries
		WHERE `+strings.Join(summaryWhere, " AND ")+`
		ORDER BY chapter_number ASC, id ASC
	`, summaryArgs...).Scan(&storedSummaries).Error
	byChapter := make(map[int]string, len(storedSummaries))
	for _, row := range storedSummaries {
		if number := pickCompatInt(row["chapter_number"], 0); number > 0 {
			byChapter[number] = firstPayloadText(row, "summary")
		}
	}
	for _, row := range rows {
		if firstPayloadText(row, "summary") != "" {
			continue
		}
		if summary := byChapter[pickCompatInt(row["chapter_number"], 0)]; summary != "" {
			row["summary"] = summary
		}
	}
	return rows
}

// Only written chapters are eligible for continuation. The explicit 30-row
// bound is the requested outline window; outline fields themselves are kept
// complete and are never character-truncated.
func (h *CompatHandler) nextVolumeWrittenChapterOutlineRows(novelID int64, lastVolume map[string]any) []map[string]any {
	rows := make([]map[string]any, 0)
	if novelID <= 0 || !h.services.Schema.TableExists("volume_chapter_outlines") || !h.services.Schema.TableExists("chapters") {
		return rows
	}
	volumeID := pickCompatInt64(firstNonNil(lastVolume, "id"), 0)
	if volumeID <= 0 {
		return rows
	}
	if h.services.Schema.ColumnExists("volume_chapter_outlines", "global_chapter_number") {
		_ = h.services.DB.Raw(`
			SELECT vco.*
			FROM volume_chapter_outlines vco
			JOIN chapters c ON c.novel_id = ?
			  AND c.chapter_number = vco.global_chapter_number
			  AND CHAR_LENGTH(TRIM(COALESCE(c.content, ''))) > 0
			WHERE vco.volume_id = ? AND vco.novel_id = ?
			ORDER BY vco.global_chapter_number DESC, vco.id DESC
			LIMIT 30
		`, novelID, volumeID, novelID).Scan(&rows).Error
	} else {
		start := pickCompatInt(firstNonNil(lastVolume, "chapter_start", "chapterStart"), 1)
		end := pickCompatInt(firstNonNil(lastVolume, "chapter_end", "chapterEnd"), 0)
		lastWritten := 0
		_ = h.services.DB.Raw(`
			SELECT COALESCE(MAX(chapter_number), 0) FROM chapters
			WHERE novel_id = ? AND chapter_number >= ? AND chapter_number <= ?
			  AND CHAR_LENGTH(TRIM(COALESCE(content, ''))) > 0
		`, novelID, start, end).Scan(&lastWritten).Error
		if lastWritten >= start {
			_ = h.services.DB.Raw(`
				SELECT * FROM volume_chapter_outlines
				WHERE volume_id = ? AND novel_id = ? AND chapter_in_volume <= ?
				ORDER BY chapter_in_volume DESC, id DESC
				LIMIT 30
			`, volumeID, novelID, lastWritten-start+1).Scan(&rows).Error
		}
	}
	for left, right := 0, len(rows)-1; left < right; left, right = left+1, right-1 {
		rows[left], rows[right] = rows[right], rows[left]
	}
	return rows
}

func formatNextVolumeContinuationSnapshot(snapshot nextVolumeContinuationSnapshot) string {
	sections := make([]string, 0, 7)
	appendSection := func(title, content string) {
		content = strings.TrimSpace(content)
		if content == "" || content == "（无）" {
			return
		}
		sections = append(sections, title+"\n"+content)
	}

	appendSection("【上一卷实际章节进展】", formatNextVolumeChapterProgress(snapshot.chapters))
	appendSection("【上一卷最新三十章章纲（完整）】", formatNextVolumeChapterOutlines(snapshot.chapterOutlines))
	appendSection("【上一卷结尾正文】", formatNextVolumeRecentChapterExcerpts(snapshot.chapters))
	appendSection("【人物当前状态】", formatNextVolumeCharacterStates(snapshot.characterStates))
	appendSection("【人物关系现状】", formatNextVolumeRelationships(snapshot.relationships))
	appendSection("【尚未完成的剧情任务】", formatNextVolumeOpenQuests(snapshot.openQuests))
	appendSection("【尚未回收的伏笔】", formatNextVolumeForeshadowing(snapshot.foreshadowingRows))
	if len(sections) == 0 {
		return "（未检测到已写正文或抽取状态；只能按上一卷蓝图谨慎续接。）"
	}
	return strings.Join(sections, "\n\n")
}

func formatNextVolumeChapterOutlines(rows []map[string]any) string {
	lines := make([]string, 0, len(rows))
	for _, row := range rows {
		raw, err := json.Marshal(row)
		if err != nil || len(raw) == 0 {
			continue
		}
		lines = append(lines, "- "+string(raw))
	}
	return strings.Join(lines, "\n")
}

func formatNextVolumeChapterProgress(rows []map[string]any) string {
	lines := make([]string, 0, len(rows))
	for _, row := range rows {
		number := pickCompatInt(firstNonNil(row, "chapter_number", "chapterNumber"), 0)
		summary := firstPayloadText(row, "summary")
		if summary == "" {
			summary = strings.TrimSpace(firstPayloadText(row, "content"))
		} else {
			summary = strings.TrimSpace(summary)
		}
		if number <= 0 || summary == "" {
			continue
		}
		title := firstPayloadText(row, "title")
		if title != "" {
			lines = append(lines, fmt.Sprintf("- 第%d章《%s》：%s", number, title, summary))
		} else {
			lines = append(lines, fmt.Sprintf("- 第%d章：%s", number, summary))
		}
	}
	return strings.Join(lines, "\n")
}

func formatNextVolumeRecentChapterExcerpts(rows []map[string]any) string {
	parts := make([]string, 0, 2)
	for index := len(rows) - 1; index >= 0 && len(parts) < 2; index-- {
		row := rows[index]
		content := strings.TrimSpace(firstPayloadText(row, "content"))
		if content == "" {
			continue
		}
		number := pickCompatInt(firstNonNil(row, "chapter_number", "chapterNumber"), 0)
		title := firstPayloadText(row, "title")
		parts = append(parts, fmt.Sprintf("第%d章《%s》\n%s", number, title, content))
	}
	for left, right := 0, len(parts)-1; left < right; left, right = left+1, right-1 {
		parts[left], parts[right] = parts[right], parts[left]
	}
	return strings.Join(parts, "\n\n")
}

func formatNextVolumeCharacterStates(rows []map[string]any) string {
	lines := make([]string, 0, len(rows))
	for _, row := range rows {
		name := firstPayloadText(row, "character_name", "characterName", "name")
		if name == "" {
			continue
		}
		parts := []string{name}
		if alive, ok := row["alive"]; ok && !boolValue(alive, true) {
			parts = append(parts, "已死亡")
		}
		for _, value := range []string{
			firstPayloadText(row, "location"),
			firstPayloadText(row, "realm"),
			firstPayloadText(row, "affiliation"),
			firstPayloadText(row, "character_info", "characterInfo"),
		} {
			if value != "" {
				parts = append(parts, value)
			}
		}
		lines = append(lines, "- "+strings.Join(parts, " | "))
	}
	return strings.Join(lines, "\n")
}

func formatNextVolumeRelationships(rows []map[string]any) string {
	lines := make([]string, 0, len(rows))
	for _, row := range rows {
		a := firstPayloadText(row, "character_a", "characterA", "a")
		b := firstPayloadText(row, "character_b", "characterB", "b")
		if a == "" || b == "" {
			continue
		}
		relation := firstNonBlankString(firstPayloadText(row, "description"), firstPayloadText(row, "type"), "关系待确认")
		lines = append(lines, fmt.Sprintf("- %s - %s：%s", a, b, relation))
	}
	return strings.Join(lines, "\n")
}

func formatNextVolumeOpenQuests(rows []map[string]any) string {
	lines := make([]string, 0, len(rows))
	for _, row := range rows {
		status := strings.ToUpper(firstPayloadText(row, "status"))
		if status == "RESOLVED" || status == "CLOSED" || status == "COMPLETED" || status == "DONE" {
			continue
		}
		text := firstNonBlankString(firstPayloadText(row, "description"), firstPayloadText(row, "quest_id", "questId"))
		if text == "" {
			continue
		}
		lines = append(lines, "- "+text)
	}
	return strings.Join(lines, "\n")
}

func formatNextVolumeForeshadowing(rows []map[string]any) string {
	lines := make([]string, 0, len(rows))
	for _, row := range rows {
		status := strings.ToUpper(firstPayloadText(row, "status"))
		if status == "RESOLVED" || status == "CLOSED" || status == "ABANDONED" {
			continue
		}
		text := firstNonBlankString(firstPayloadText(row, "content"), firstPayloadText(row, "context_info", "contextInfo"))
		if text == "" {
			continue
		}
		lines = append(lines, "- "+text)
	}
	return strings.Join(lines, "\n")
}

func parseConfirmedVolumePlans(response string, volumeCount int) ([]map[string]any, error) {
	response = stripAIReasoningFromVolumeResponse(response)
	if response == "" {
		return nil, errors.New("AI响应为空，无法解析卷规划")
	}
	if volumeCount <= 0 {
		volumeCount = 5
	}

	plans, jsonErr := parseConfirmedVolumePlansFromJSON(response)
	if len(plans) == 0 {
		// The next-volume prompt intentionally asks for Markdown.  Models may
		// omit the top-level "第N卷" heading, or prepend a reasoning block,
		// leaving the old heading-only parser with no saveable plan.
		plans = parseConfirmedVolumePlansFromText(response)
	}
	if len(plans) == 0 && isLikelyVolumeBlueprintMarkdown(response) {
		plans = []map[string]any{newMarkdownVolumePlan(response)}
	}

	if len(plans) == 0 {
		if jsonErr != nil {
			return nil, jsonErr
		}
		return nil, errors.New("AI卷规划解析结果为空，请检查模型输出与提示词配置。")
	}
	return adjustConfirmedVolumePlanCount(plans, volumeCount), nil
}

// parseConfirmedVolumePlansFromJSON tries all JSON shapes before the Markdown
// parser.  The response can contain a stray JSON-looking fragment in a model's
// reasoning text, so failure to parse that fragment must not prevent a valid
// Markdown blueprint from being considered below.
func parseConfirmedVolumePlansFromJSON(response string) ([]map[string]any, error) {
	plans := make([]map[string]any, 0)
	var firstErr error
	parseObject := func(objectContent string) {
		if objectContent == "" {
			return
		}
		var item map[string]any
		cleaned := sanitizeAIJSONText(objectContent)
		if err := json.Unmarshal([]byte(cleaned), &item); err != nil {
			repaired := repairLooseJSONStringQuotes(cleaned)
			if repairErr := json.Unmarshal([]byte(repaired), &item); repairErr != nil {
				items := parseLooseConfirmedVolumePlanObjects(repaired)
				if len(items) > 0 {
					item = items[0]
				} else if firstErr == nil {
					firstErr = fmt.Errorf("解析AI当前卷蓝图失败: %w", err)
				}
			}
		}
		if len(item) > 0 {
			plans = append(plans, normalizeConfirmedVolumePlan(item, len(plans)))
		}
	}
	parseArray := func(jsonContent string) {
		if jsonContent == "" {
			return
		}
		var items []map[string]any
		cleaned := sanitizeAIJSONText(jsonContent)
		if err := json.Unmarshal([]byte(cleaned), &items); err != nil {
			repaired := repairLooseJSONStringQuotes(cleaned)
			if repairErr := json.Unmarshal([]byte(repaired), &items); repairErr != nil {
				items = parseLooseConfirmedVolumePlanObjects(repaired)
			}
			if len(items) == 0 && firstErr == nil {
				firstErr = fmt.Errorf("解析AI卷规划失败: %w", err)
			}
		}
		for i, item := range items {
			plans = append(plans, normalizeConfirmedVolumePlan(item, i))
		}
	}

	if shouldParseConfirmedVolumeObjectFirst(response) {
		parseObject(extractJSONObjectContent(response))
	}
	if len(plans) == 0 {
		parseArray(extractJSONArrayContent(response))
	}
	if len(plans) == 0 {
		parseObject(extractJSONObjectContent(response))
	}
	return plans, firstErr
}

func stripAIReasoningFromVolumeResponse(response string) string {
	response = regexpAIReasoningBlock.ReplaceAllString(response, "")
	// An unfinished reasoning tag should not be treated as blueprint content.
	// This also prevents braces from the reasoning text from hijacking JSON
	// shape detection.
	response = regexpAIReasoningOpen.ReplaceAllString(response, "")
	return strings.TrimSpace(response)
}

func isLikelyVolumeBlueprintMarkdown(response string) bool {
	response = strings.TrimSpace(response)
	if len([]rune(response)) < 40 {
		return false
	}
	markers := []string{
		"卷蓝图", "卷概览", "看点兑现", "结构与节奏", "高光戏份",
		"卷内单元剧情", "人物阶段变化", "伏笔计划", "章纲生成规则", "卷末钩子",
		// Keep accepting the previous managed prompt until every deployment has
		// applied the 20260804 prompt migration.
		"构思框架", "下一卷框架", "核心逆转", "卷主题", "卷目标", "卷核心冲突", "卷代价", "卷末状态",
	}
	markerCount := 0
	for _, marker := range markers {
		if strings.Contains(response, marker) {
			markerCount++
		}
	}
	return markerCount >= 2 || (markerCount >= 1 && strings.Contains(response, "#"))
}

func newMarkdownVolumePlan(response string) map[string]any {
	content := strings.TrimSpace(response)
	title := ""
	for _, rawLine := range strings.Split(content, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		if isVolumeHeadingLine(line) {
			title = extractConfirmedVolumeTitle(line, 1)
			break
		}
		heading := strings.TrimSpace(strings.TrimLeft(line, "#*- 　\t"))
		if strings.Contains(heading, "蓝图") || strings.Contains(heading, "卷规划") || strings.Contains(heading, "下一卷") {
			for _, sep := range []string{"：", ":"} {
				if pos := strings.Index(heading, sep); pos >= 0 && pos+len(sep) < len(heading) {
					title = strings.TrimSpace(heading[pos+len(sep):])
					break
				}
			}
			if title == "" {
				title = heading
			}
			break
		}
	}
	if title == "" {
		title = "第1卷"
	}
	return normalizeConfirmedVolumePlan(map[string]any{
		"title":             title,
		"theme":             "从Markdown蓝图解析的主题",
		"description":       "AI返回的Markdown卷蓝图",
		"contentOutline":    content,
		"_markdownFallback": true,
	}, 0)
}

func shouldParseConfirmedVolumeObjectFirst(response string) bool {
	response = strings.TrimSpace(response)
	if response == "" {
		return false
	}
	objectIndex := strings.Index(response, "{")
	if objectIndex < 0 {
		return false
	}
	arrayIndex := strings.Index(response, "[")
	return arrayIndex < 0 || objectIndex < arrayIndex
}

func extractJSONObjectContent(response string) string {
	response = strings.TrimSpace(response)
	for _, marker := range []string{"```json", "```JSON", "```"} {
		if start := strings.Index(response, marker); start >= 0 {
			contentStart := start + len(marker)
			if end := strings.Index(response[contentStart:], "```"); end >= 0 {
				candidate := strings.TrimSpace(response[contentStart : contentStart+end])
				if strings.HasPrefix(candidate, "{") {
					return candidate
				}
			}
		}
	}

	start := strings.Index(response, "{")
	if start < 0 {
		return ""
	}
	depth := 0
	inString := false
	escaping := false
	for i, r := range response[start:] {
		if r == '"' && !escaping {
			inString = !inString
		}
		if !inString {
			switch r {
			case '{':
				depth++
			case '}':
				depth--
				if depth == 0 {
					return strings.TrimSpace(response[start : start+i+1])
				}
			}
		}
		if r == '\\' && !escaping {
			escaping = true
		} else {
			escaping = false
		}
	}
	return ""
}

func repairLooseJSONStringQuotes(input string) string {
	runes := []rune(input)
	var b strings.Builder
	b.Grow(len(input) + 32)
	inString := false
	escaping := false
	for i, r := range runes {
		if r == '"' && !escaping {
			if inString {
				closing, needComma := classifyJSONClosingQuote(runes, i)
				if !closing {
					b.WriteString(`\"`)
				} else {
					inString = false
					b.WriteRune(r)
					if needComma {
						b.WriteRune(',')
					}
				}
			} else {
				inString = true
				b.WriteRune(r)
			}
		} else {
			b.WriteRune(r)
		}
		if r == '\\' && !escaping {
			escaping = true
		} else {
			escaping = false
		}
	}
	return b.String()
}

// classifyJSONClosingQuote 判断当前位于字符串内部的引号是否为字符串结束引号。
// 返回值 needComma 表示该结束引号后紧跟另一个键（缺少逗号分隔），需要补回逗号，
// 用于修复模型输出里 "字段A": "值A"\n "字段B": ... 这类缺逗号的畸形 JSON。
func classifyJSONClosingQuote(runes []rune, quoteIndex int) (closing bool, needComma bool) {
	next := skipJSONSpace(runes, quoteIndex+1)
	if next >= len(runes) {
		return true, false
	}
	switch runes[next] {
	case ':', ',', '}', ']':
		return true, false
	case '"':
		// 收尾引号后紧跟另一个 "键": 形态，说明这里漏了逗号。
		if isJSONKeyStart(runes, next) {
			return true, true
		}
		return false, false
	default:
		return false, false
	}
}

// isJSONKeyStart 判断 runes[start] 处的 " 是否开启一个 "key": 形态的对象键。
func isJSONKeyStart(runes []rune, start int) bool {
	if start >= len(runes) || runes[start] != '"' {
		return false
	}
	escaping := false
	for i := start + 1; i < len(runes); i++ {
		r := runes[i]
		if r == '\\' && !escaping {
			escaping = true
			continue
		}
		if r == '"' && !escaping {
			after := skipJSONSpace(runes, i+1)
			return after < len(runes) && runes[after] == ':'
		}
		escaping = false
	}
	return false
}

func skipJSONSpace(runes []rune, start int) int {
	for i := start; i < len(runes); i++ {
		switch runes[i] {
		case ' ', '\t', '\r', '\n':
			continue
		default:
			return i
		}
	}
	return len(runes)
}

func parseLooseConfirmedVolumePlanObjects(content string) []map[string]any {
	objects := splitTopLevelJSONObjectBlocks(content)
	items := make([]map[string]any, 0, len(objects))
	for i, objectText := range objects {
		var item map[string]any
		if err := json.Unmarshal([]byte(repairLooseJSONStringQuotes(objectText)), &item); err == nil && len(item) > 0 {
			items = append(items, item)
			continue
		}
		item = map[string]any{
			"title":                firstNonBlankString(extractLooseJSONTextField(objectText, "title"), extractLooseJSONTextField(objectText, "volumeTitle"), fmt.Sprintf("第%d卷", i+1)),
			"theme":                firstNonBlankString(extractLooseJSONTextField(objectText, "theme"), "待定主题"),
			"description":          extractLooseJSONTextField(objectText, "description"),
			"contentOutline":       firstNonBlankString(extractLooseJSONTextField(objectText, "contentOutline"), extractLooseJSONTextField(objectText, "content_outline"), extractLooseJSONTextField(objectText, "outline"), "本卷大纲待补充。"),
			"keyEvents":            extractLooseJSONRawField(objectText, "keyEvents"),
			"characterDevelopment": firstNonBlankString(extractLooseJSONTextField(objectText, "characterDevelopment"), extractLooseJSONTextField(objectText, "character_development")),
			"plotThreads":          extractLooseJSONRawField(objectText, "plotThreads"),
		}
		if strings.TrimSpace(asString(item["title"])+asString(item["theme"])+asString(item["contentOutline"])) != "" {
			items = append(items, item)
		}
	}
	return items
}

func splitTopLevelJSONObjectBlocks(content string) []string {
	blocks := make([]string, 0)
	depth := 0
	start := -1
	for i, r := range content {
		switch r {
		case '{':
			if depth == 0 {
				start = i
			}
			depth++
		case '}':
			if depth > 0 {
				depth--
				if depth == 0 && start >= 0 {
					blocks = append(blocks, content[start:i+1])
					start = -1
				}
			}
		}
	}
	return blocks
}

func extractLooseJSONTextField(objectText, key string) string {
	raw := extractLooseJSONRawField(objectText, key)
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if strings.HasPrefix(raw, `"`) {
		raw = strings.TrimPrefix(raw, `"`)
		if end := strings.LastIndex(raw, `"`); end >= 0 {
			raw = raw[:end]
		}
	}
	raw = strings.ReplaceAll(raw, `\"`, `"`)
	raw = strings.ReplaceAll(raw, `\n`, "\n")
	raw = strings.ReplaceAll(raw, `\r`, "\r")
	raw = strings.ReplaceAll(raw, `\t`, "\t")
	return strings.TrimSpace(raw)
}

func extractLooseJSONRawField(objectText, key string) string {
	pattern := `"` + key + `"`
	keyIndex := strings.Index(objectText, pattern)
	if keyIndex < 0 {
		return ""
	}
	colon := strings.Index(objectText[keyIndex+len(pattern):], ":")
	if colon < 0 {
		return ""
	}
	valueStart := keyIndex + len(pattern) + colon + 1
	for valueStart < len(objectText) {
		r, size := utf8.DecodeRuneInString(objectText[valueStart:])
		if r != ' ' && r != '\t' && r != '\r' && r != '\n' {
			break
		}
		valueStart += size
	}
	if valueStart >= len(objectText) {
		return ""
	}
	if objectText[valueStart] == '"' {
		end := findLooseJSONStringValueEnd(objectText, valueStart)
		if end > valueStart {
			return objectText[valueStart : end+1]
		}
	}
	return strings.TrimSpace(objectText[valueStart:findLooseJSONScalarEnd(objectText, valueStart)])
}

func findLooseJSONStringValueEnd(text string, start int) int {
	escaping := false
	for i := start + 1; i < len(text); i++ {
		r, size := utf8.DecodeRuneInString(text[i:])
		if r == '"' && !escaping {
			next := i + size
			for next < len(text) {
				nextRune, nextSize := utf8.DecodeRuneInString(text[next:])
				if nextRune != ' ' && nextRune != '\t' && nextRune != '\r' && nextRune != '\n' {
					break
				}
				next += nextSize
			}
			if next >= len(text) || strings.ContainsRune(",}]", []rune(text[next:])[0]) {
				return i
			}
		}
		if r == '\\' && !escaping {
			escaping = true
		} else {
			escaping = false
		}
		i += size - 1
	}
	return len(text) - 1
}

func findLooseJSONScalarEnd(text string, start int) int {
	for i := start; i < len(text); i++ {
		if text[i] == ',' || text[i] == '}' || text[i] == ']' {
			return i
		}
	}
	return len(text)
}

func extractJSONArrayContent(response string) string {
	response = strings.TrimSpace(response)
	for _, marker := range []string{"```json", "```JSON", "```"} {
		if start := strings.Index(response, marker); start >= 0 {
			contentStart := start + len(marker)
			if end := strings.Index(response[contentStart:], "```"); end >= 0 {
				candidate := strings.TrimSpace(response[contentStart : contentStart+end])
				if strings.HasPrefix(candidate, "[") {
					return candidate
				}
			}
		}
	}

	start := strings.Index(response, "[")
	if start < 0 {
		return ""
	}
	depth := 0
	inString := false
	escaping := false
	for i, r := range response[start:] {
		if r == '"' && !escaping {
			inString = !inString
		}
		if !inString {
			switch r {
			case '[':
				depth++
			case ']':
				depth--
				if depth == 0 {
					return strings.TrimSpace(response[start : start+i+1])
				}
			}
		}
		if r == '\\' && !escaping {
			escaping = true
		} else {
			escaping = false
		}
	}
	return ""
}

func normalizeConfirmedVolumePlan(plan map[string]any, index int) map[string]any {
	out := make(map[string]any, len(plan)+4)
	for key, value := range plan {
		out[key] = value
	}
	out["title"] = valueOr(pickText(out, "title", "volumeTitle", "卷名"), fmt.Sprintf("第%d卷", index+1))
	out["theme"] = valueOr(pickText(out, "theme", "主题"), "待定主题")
	out["contentOutline"] = confirmedVolumeContentOutline(out)
	return out
}

func confirmedVolumeContentOutline(plan map[string]any) string {
	if text := pickText(plan, "contentOutline", "content_outline", "outline", "大纲"); text != "" {
		return appendCurrentVolumeBlueprintSections(text, plan)
	}
	for _, key := range []string{"contentOutline", "content_outline", "outline", "大纲"} {
		content := parseJSONObject(plan[key])
		if len(content) == 0 {
			continue
		}
		parts := make([]string, 0, 4)
		for _, partKey := range []string{"coreConflict", "core_conflict", "核心冲突", "progress", "推进"} {
			if text := firstPayloadText(content, partKey); text != "" {
				parts = append(parts, text)
			}
		}
		if len(parts) > 0 {
			return appendCurrentVolumeBlueprintSections(strings.Join(parts, "\n\n"), plan)
		}
	}
	return appendCurrentVolumeBlueprintSections(firstNonBlankString(pickText(plan, "description", "summary", "简介"), "本卷大纲待补充。"), plan)
}

func appendCurrentVolumeBlueprintSections(base string, plan map[string]any) string {
	sections := []string{strings.TrimSpace(base)}
	for _, pair := range []struct {
		title string
		keys  []string
	}{
		{"本卷定位", []string{"volumePosition", "volume_position", "本卷定位"}},
		{"起点状态", []string{"startState", "start_state", "起点状态"}},
		{"终点状态", []string{"endState", "end_state", "终点状态"}},
		{"核心矛盾", []string{"coreConflict", "core_conflict", "核心矛盾"}},
		{"阻碍方计划", []string{"oppositionPlan", "opposition_plan", "反派计划", "阻碍方计划"}},
		{"本卷单元剧情", []string{"unitPlans", "unit_plans", "units", "单元剧情", "单元列表"}},
		{"爽点链路", []string{"satisfactionChain", "satisfaction_chain", "爽点链路"}},
		{"伏笔计划", []string{"foreshadowingPlan", "foreshadowing_plan", "伏笔计划"}},
		{"章纲生成规则", []string{"chapterOutlineRules", "chapter_outline_rules", "章纲生成规则"}},
		{"当前卷不要写", []string{"doNotWrite", "do_not_write", "不要写"}},
	} {
		value := firstNonNilFromKeys(plan, pair.keys...)
		text := currentVolumeBlueprintSectionText(pair.title, value)
		if strings.TrimSpace(text) == "" || strings.TrimSpace(text) == "null" {
			continue
		}
		sections = append(sections, "## "+pair.title+"\n"+text)
	}
	return strings.TrimSpace(strings.Join(sections, "\n\n"))
}

func currentVolumeBlueprintSectionText(title string, value any) string {
	if title == "本卷单元剧情" {
		return formatCurrentVolumeUnitPlans(value)
	}
	return formatCurrentVolumeReadableValue(value)
}

func formatCurrentVolumeUnitPlans(value any) string {
	items, ok := value.([]any)
	if !ok {
		if text := strings.TrimSpace(asString(value)); text != "" {
			return text
		}
		return ""
	}
	parts := make([]string, 0, len(items))
	for index, item := range items {
		unit, ok := item.(map[string]any)
		if !ok {
			if text := strings.TrimSpace(asString(item)); text != "" {
				parts = append(parts, fmt.Sprintf("单元%d：%s", index+1, text))
			}
			continue
		}
		title := firstNonBlankString(pickText(unit, "title", "name", "单元名"), fmt.Sprintf("单元%d", index+1))
		lines := []string{fmt.Sprintf("单元%d：%s", index+1, title)}
		for _, field := range []struct {
			label string
			keys  []string
		}{
			{"章节范围", []string{"chapterRange", "chapter_range", "章节范围"}},
			{"阶段目标", []string{"stageGoal", "stage_goal", "阶段目标"}},
			{"大致剧情", []string{"roughStory", "rough_story", "大致剧情"}},
			{"主要冲突", []string{"mainConflict", "main_conflict", "主要冲突"}},
			{"关键事件", []string{"keyEvents", "key_events", "关键事件"}},
			{"爽点/情绪点", []string{"satisfactionPoints", "satisfaction_points", "爽点", "情绪点"}},
			{"结尾钩子", []string{"endingHook", "ending_hook", "结尾钩子"}},
			{"不要提前揭露", []string{"doNotReveal", "do_not_reveal", "不能提前揭露"}},
		} {
			text := formatCurrentVolumeReadableValue(firstNonNilFromKeys(unit, field.keys...))
			if strings.TrimSpace(text) != "" {
				lines = append(lines, field.label+"："+text)
			}
		}
		parts = append(parts, strings.Join(lines, "\n"))
	}
	return strings.Join(parts, "\n\n")
}

func formatCurrentVolumeReadableValue(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(typed)
	case []any:
		lines := make([]string, 0, len(typed))
		for _, item := range typed {
			text := formatCurrentVolumeReadableValue(item)
			if text != "" {
				lines = append(lines, "- "+text)
			}
		}
		return strings.Join(lines, "\n")
	case map[string]any:
		lines := make([]string, 0, len(typed))
		for _, key := range []string{"title", "chapterRange", "stageGoal", "roughStory", "mainConflict", "endingHook"} {
			if text := formatCurrentVolumeReadableValue(typed[key]); text != "" {
				lines = append(lines, text)
			}
		}
		if len(lines) > 0 {
			return strings.Join(lines, "\n")
		}
	}
	return strings.TrimSpace(asString(value))
}

func firstNonNilFromKeys(values map[string]any, keys ...string) any {
	for _, key := range keys {
		if value, ok := values[key]; ok && value != nil {
			return value
		}
	}
	return nil
}

func parseConfirmedVolumePlansFromText(response string) []map[string]any {
	plans := make([]map[string]any, 0)
	var current map[string]any
	blockLines := make([]string, 0)
	flushCurrent := func() {
		if current == nil {
			return
		}
		if content := strings.TrimSpace(strings.Join(blockLines, "\n")); content != "" {
			// Markdown is the canonical volume-blueprint format. Preserve every
			// section verbatim rather than reducing it to title/theme snippets.
			current["contentOutline"] = content
		}
		plans = append(plans, current)
	}
	volumeIndex := 0
	for _, rawLine := range strings.Split(response, "\n") {
		line := strings.TrimSpace(rawLine)
		if isVolumeHeadingLine(line) {
			flushCurrent()
			volumeIndex++
			current = map[string]any{
				"title":                extractConfirmedVolumeTitle(line, volumeIndex),
				"theme":                fmt.Sprintf("从文本解析的主题%d", volumeIndex),
				"contentOutline":       fmt.Sprintf("从文本解析的大纲%d", volumeIndex),
				"chapterCount":         20,
				"estimatedWordCount":   25000,
				"keyEvents":            fmt.Sprintf("从文本解析的关键事件%d", volumeIndex),
				"characterDevelopment": fmt.Sprintf("从文本解析的角色发展%d", volumeIndex),
				"plotThreads":          fmt.Sprintf("从文本解析的情节线索%d", volumeIndex),
			}
			blockLines = []string{rawLine}
			continue
		}
		if current == nil {
			continue
		}
		blockLines = append(blockLines, rawLine)
		if line == "" {
			continue
		}
		if strings.Contains(line, "主题") || strings.Contains(strings.ToLower(line), "theme") {
			current["theme"] = cleanConfirmedVolumeText(line)
		} else if strings.Contains(line, "描述") || strings.Contains(line, "大纲") || strings.Contains(strings.ToLower(line), "description") {
			prev := strings.TrimSpace(asString(current["contentOutline"]))
			next := cleanConfirmedVolumeText(line)
			if prev == "" {
				current["contentOutline"] = next
			} else if next != "" {
				current["contentOutline"] = prev + "\n" + next
			}
		}
	}
	flushCurrent()
	return plans
}

func isVolumeHeadingLine(line string) bool {
	matched, _ := regexp.MatchString(`第\s*[一二三四五六七八九十百千万0-9]+\s*卷|卷\s*[一二三四五六七八九十百千万0-9]+|(?i)Volume\s*\d+`, line)
	return matched
}

func extractConfirmedVolumeTitle(line string, index int) string {
	for _, sep := range []string{"：", ":"} {
		if pos := strings.Index(line, sep); pos >= 0 && pos+len(sep) < len(line) {
			return strings.TrimSpace(line[pos+len(sep):])
		}
	}
	title := strings.TrimSpace(line)
	title = strings.Trim(title, "#*- 　\t")
	if title == "" {
		return fmt.Sprintf("第%d卷", index)
	}
	return title
}

func cleanConfirmedVolumeText(text string) string {
	text = strings.TrimSpace(text)
	text = strings.TrimLeft(text, "-*# 　\t")
	for _, prefix := range []string{"主题：", "主题:", "描述：", "描述:", "大纲：", "大纲:", "theme:", "description:"} {
		if strings.HasPrefix(strings.ToLower(text), strings.ToLower(prefix)) {
			return strings.TrimSpace(text[len(prefix):])
		}
	}
	return text
}

func adjustConfirmedVolumePlanCount(plans []map[string]any, volumeCount int) []map[string]any {
	if volumeCount <= 0 || len(plans) == volumeCount {
		return plans
	}
	if len(plans) > volumeCount {
		return plans[:volumeCount]
	}
	adjusted := make([]map[string]any, 0, volumeCount)
	adjusted = append(adjusted, plans...)
	for i := len(plans); i < volumeCount; i++ {
		adjusted = append(adjusted, map[string]any{
			"title":                fmt.Sprintf("第%d卷", i+1),
			"theme":                fmt.Sprintf("补充卷主题%d", i+1),
			"contentOutline":       fmt.Sprintf("补充卷大纲%d", i+1),
			"chapterCount":         20,
			"estimatedWordCount":   25000,
			"keyEvents":            "补充关键事件",
			"characterDevelopment": "补充角色发展",
			"plotThreads":          "补充情节线索",
		})
	}
	return adjusted
}

func (h *CompatHandler) buildConfirmedOutlineVolumePrompt(novel, outline, payload map[string]any, volumeCount int, volumeTemplateID int64) string {
	outlineContent := firstNonBlankString(asString(outline["plot_structure"]), asString(outline["basic_idea"]), asString(novel["outline"]))
	currentOnly := h.useCurrentVolumeBlueprintMode(payload, outline) || pickCompatInt64(firstNonNil(payload, "replaceVolumeId", "replace_volume_id"), 0) > 0
	currentVolumeNumber := pickCompatInt(firstNonNil(payload, "currentVolumeNumber", "current_volume_number"), 1)
	if currentVolumeNumber <= 0 {
		currentVolumeNumber = 1
	}
	if h != nil && h.services != nil && h.services.DB != nil {
		if currentOnly && currentVolumeNumber == 1 {
			if highlights := storyHighlightsContext(h.services.DB, pickCompatInt64(novel["id"], 0)); highlights != "" {
				outlineContent += "\n\n【看点预测】\n" + highlights
			}
		}
		if characters := firstVolumeCharacterArchiveContext(h.services, pickCompatInt64(novel["id"], 0)); characters != "" {
			outlineContent += "\n\n【第一卷角色档案】\n" + characters
		}
	}
	currentVolumeChapters := currentVolumeChapterCount(novel, outline, payload, pickCompatInt(firstNonNil(novel, "target_total_chapters"), pickCompatInt(outline["target_chapter_count"], 100)))
	variables := map[string]any{
		"novel_title":                  asString(novel["title"]),
		"title":                        asString(novel["title"]),
		"novel_description":            asString(novel["description"]),
		"description":                  asString(novel["description"]),
		"outline_content":              outlineContent,
		"outline":                      outlineContent,
		"plot_structure":               outlineContent,
		"volume_count":                 volumeCount,
		"planned_volume_count":         volumeCount,
		"current_volume_number":        currentVolumeNumber,
		"currentVolumeNumber":          currentVolumeNumber,
		"current_volume_chapter_count": currentVolumeChapters,
		"currentVolumeChapterCount":    currentVolumeChapters,
		"target_total_chapters":        firstNonNil(novel, "target_total_chapters"),
		"total_word_target":            firstNonNil(novel, "total_word_target"),
		"user_requirement":             firstPayloadText(payload, "userRequirement", "requirement", "instructions"),
	}
	if !currentOnly {
		if template := templateContentByID(h.services, volumeTemplateID); template != "" {
			return appendCurrentVolumeRegenerationConstraints(renderPromptTemplate(template, variables,
				asString(novel["title"]), outlineContent, volumeCount, volumeCount,
				asString(novel["title"]), outlineContent, volumeCount, volumeCount, volumeCount), payload)
		}
	}
	managedKey := "volume.plan.legacy"
	if currentOnly {
		managedKey = "volume.current_blueprint.v2"
	} else if boolFromAny(outline["imported_novel"]) {
		managedKey = "import.volume.plan.v1"
	}
	if managed := managedPromptContent(h.services, managedKey); managed != "" {
		return appendCurrentVolumeRegenerationConstraints(renderPromptTemplate(managed, variables,
			asString(novel["title"]), outlineContent, volumeCount, volumeCount,
			asString(novel["title"]), outlineContent, volumeCount, volumeCount, volumeCount), payload)
	}
	if currentOnly {
		prompt := fmt.Sprintf(`你是资深长篇网文卷纲策划。请基于全书方向大纲，只生成当前一卷的卷蓝图，不要生成后续多卷。

小说标题：《%s》
小说简介：%s
全书目标章节：%v
总字数目标：%v
当前卷：第%d卷
当前卷建议长度：约%d章

全书大纲：
%s

输出要求：
1. 只输出一个 JSON 对象，不要输出数组、Markdown 或解释。
2. 当前卷 contentOutline 必须是 1500-3000 字的大致故事，按先后顺序写清楚本卷发生什么。
3. 必须包含 unitPlans，设计 3-6 个卷内单元，每个单元写明 chapterRange、roughStory、mainConflict、keyEvents、endingHook。
4. 单元只是当前卷里的剧情段落，给后续章纲做参考，不是独立流程。
5. 不要提前消费后续卷核心高潮。

JSON 字段：
{
  "title": "第%d卷：卷名",
  "theme": "本卷主题",
  "description": "一句话简介",
  "volumePosition": "本卷阶段定位",
  "startState": "本卷起点状态",
  "endState": "本卷终点状态",
  "coreConflict": "本卷核心矛盾",
  "oppositionPlan": "阻碍方推进计划",
  "contentOutline": "本卷详细大致故事",
  "keyEvents": ["关键事件1", "关键事件2"],
  "unitPlans": [
    {
      "unitNo": 1,
      "title": "单元名",
      "chapterRange": "第1-6章",
      "stageGoal": "阶段目标",
      "roughStory": "本单元大致发生的故事",
      "mainConflict": "主要冲突",
      "keyEvents": ["事件1", "事件2", "事件3"],
      "satisfactionPoints": ["爽点/情绪点"],
      "endingHook": "结尾钩子",
      "doNotReveal": ["不能提前揭露的内容"]
    }
  ],
  "characterDevelopment": "人物阶段变化",
  "satisfactionChain": ["期待", "压迫", "反击", "收获"],
  "foreshadowingPlan": ["伏笔计划"],
  "plotThreads": ["主线", "辅线", "伏笔线"],
 "chapterOutlineRules": ["章纲生成必须遵守的规则"],
  "doNotWrite": ["当前卷不能写的内容"]
}`,
			asString(novel["title"]), asString(novel["description"]),
			firstNonNil(novel, "target_total_chapters"), firstNonNil(novel, "total_word_target"),
			currentVolumeNumber, currentVolumeChapters, outlineContent, currentVolumeNumber)
		return appendCurrentVolumeRegenerationConstraints(prompt, payload)
	}
	if template := templateContentByID(h.services, volumeTemplateID); template != "" {
		return appendCurrentVolumeRegenerationConstraints(renderPromptTemplate(template, variables,
			asString(novel["title"]), outlineContent, volumeCount, volumeCount,
			asString(novel["title"]), outlineContent, volumeCount, volumeCount, volumeCount), payload)
	}
	return fmt.Sprintf(`=== 1. 全局执行准则（铁律层） ===

【强制执行：分卷设计核心原则】
1. 连贯性铁律：分卷不是每个卷对应一个新问题，某个事件或内容可以贯穿多卷。
2. 并行性铁律：每卷可以收多个并行线索、多个概念目标，不要单线程推进。
3. 悬念铁律：每卷必须留足悬念，不要把所有问题在本卷内解决完。
4. 节奏铁律：卷是节奏控制单元，不是目标切换单元，不要割裂剧情。
5. 详细度铁律：contentOutline 要详细（500-1000字），给章纲足够发挥空间。

【内容安全约束】
- 绝对围绕用户大纲展开，只做合理拆分与优化，不随意改题。
- 不要添加大纲中没有的组织、势力、复杂设定。
- 主线清晰度优先于一切技巧。

=== 2. 角色定位与核心使命 ===

你是资深网文分卷架构师、题材适配专家、悬念设计师。你的任务是：
1. 深度识别题材类型和核心看点。
2. 设计逻辑自洽、主线清晰、多线并行的分卷规划。
3. 确保事件可以贯穿多卷，不要每卷一个独立问题。
4. 为每卷设计多个并行目标和概念，增加丰富度。
5. 在每卷结尾留足悬念，引导读者继续追读。
6. 确保每卷能支撑20-40章的内容。

=== 3. 输入信息 ===

小说标题：《%s》
小说简介：%s
目标章节数：%v
总字数目标：%v
规划总卷数：%d

全书大纲：
%s

=== 4. 分卷规划要求 ===

Step 1：题材深度识别与分析（内部思考，不输出）
- 明确题材大类、细分题材、爽点类型、节奏风格、情感基调。
- 识别主线、辅线、感情线、暗线、事件线。
- 提取3-5个核心看点。
- 如果大纲有事件线，必须将关键事件合理分配到各卷。
- 第一卷前3-5章必须铺开核心看点，不要大量铺垫。

Step 2：基于分析结果规划所有卷
- 每卷必须体现主线事件、并行线索、感情线/人物关系线、伏笔线、成长线。
- 重要事件或矛盾可以贯穿2-3卷逐步展开。
- 每卷结尾必须保留危机、真相、关系或选择类悬念。
- 每卷风格、节奏、看点必须与原大纲类型和受众期待一致。

Step 3：contentOutline 撰写细则
- 每个 contentOutline 必须是单段落字符串，不要换行，长度约500-1000字。
- 必须包含：开篇概括句、多线并行描述、关键事件点、贯穿多卷事件、高潮场面、收尾与悬念钩子。
- 每卷末尾必须标注：本卷主线推进度约X%%；感情线推进度约Y%%（如适用）；各辅线状态。
- 所有卷主线推进度总和应约等于100%%。

=== 5. 输出格式 ===

直接输出一个纯净、完整的 JSON 数组，数组长度必须正好是 %d。不要输出 markdown 代码块，不要解释。
每个对象字段：
{
  "title": "第1卷：[关键词命名，4-8字]",
  "theme": "[本卷在全书中的阶段性概括]",
  "description": "[可选简介]",
  "contentOutline": "[严格遵循上方细则的单段字符串，500-1000字]",
  "keyEvents": ["关键事件1", "关键事件2"],
  "characterDevelopment": "[人物成长/关系变化]",
  "plotThreads": ["主线", "辅线", "伏笔线"]
}

如果用户大纲已有故事分段、多线叙事架构、事件线、感情线阶段、伏笔标注或下段钩子，必须精准执行原结构，不要重新创作。开始输出 JSON 数组。`,
		asString(novel["title"]), asString(novel["description"]),
		firstNonNil(novel, "target_total_chapters"), firstNonNil(novel, "total_word_target"),
		volumeCount, outlineContent, volumeCount)
}

func appendCurrentVolumeRegenerationConstraints(prompt string, payload map[string]any) string {
	context := firstPayloadText(payload, "existingVolumeWritingContext", "existing_volume_writing_context")
	if context == "" {
		return prompt
	}
	return strings.TrimSpace(prompt) + `

【当前卷已经写出的既成事实】
` + context + `

【原位重生成硬约束】
1. 这是重生成当前卷蓝图，不是新建卷；卷号和章节范围保持不变。
2. 已写正文、人物状态、关系、任务和伏笔均不可推翻，必须从这些事实继续规划尚未写作部分。
3. 已经发生的剧情只可在蓝图中准确概括，不得安排再次发生。
4. 新蓝图中的单元范围必须覆盖本卷剩余章节，并与已经写出的部分自然衔接。
5. 仍然严格遵守原提示词要求的 JSON 输出结构，不要输出额外解释。`
}

func requestedModelDeep(payload map[string]any) string {
	if model := requestedModel(payload); model != "" {
		return model
	}
	if nested, ok := payload["aiConfig"].(map[string]any); ok {
		return requestedModel(nested)
	}
	return ""
}

func copyMap(input map[string]any) map[string]any {
	output := make(map[string]any, len(input))
	for key, value := range input {
		output[key] = value
	}
	return output
}

func nullableTaskID(taskID int64) any {
	if taskID <= 0 {
		return nil
	}
	return taskID
}

func resultSuccess(c *gin.Context, data any) {
	c.JSON(http.StatusOK, gin.H{"code": http.StatusOK, "message": "success", "data": data})
}

func resultError(c *gin.Context, message string) {
	c.JSON(http.StatusInternalServerError, gin.H{"code": http.StatusInternalServerError, "message": message, "data": nil})
}

func (h *CompatHandler) VolumeNextGuidance(c *gin.Context) {
	if !requireVolumeOwner(c, h.services, paramInt64(c, "volumeId")) {
		return
	}
	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	prompt := "请基于当前卷设定和已写内容，给出下一章写作指导，包含剧情目标、人物行动、冲突推进和注意事项。\n\n" + buildContentContext(payload)
	result, err := h.services.AI.CallWithConfig(c.Request.Context(), middleware.CurrentUserID(c), prompt, requestedModel(payload), aiRequestConfig(payload), optionalInt(payload["maxTokens"]), nil, "volume_next_guidance")
	if err != nil {
		resultError(c, "生成失败: "+result.ErrorMessage)
		return
	}
	resultSuccess(c, gin.H{"guidance": result.Content, "content": result.Content})
}

func (h *CompatHandler) NovelCraftDialogue(c *gin.Context) {
	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	novelID := paramInt64(c, "novelId")
	if novelID > 0 && h.services.Schema.TableExists("novels") {
		if !requireNovelOwner(c, h.services, novelID) {
			return
		}
	}
	userMessage := firstPayloadText(payload, "userMessage", "message", "content")
	if strings.TrimSpace(userMessage) == "" {
		resultError(c, "对话内容不能为空")
		return
	}
	prompt := "你是小说创作顾问。请根据用户问题和小说上下文进行对话式回答，提供具体创作建议。\n\n" + buildContentContext(payload)
	result, err := h.services.AI.CallWithConfig(c.Request.Context(), middleware.CurrentUserID(c), prompt, requestedModel(payload), aiRequestConfig(payload), optionalInt(payload["maxTokens"]), optionalFloat(payload["temperature"]), "novel_craft_dialogue")
	if err != nil {
		resultError(c, "对话失败: "+result.ErrorMessage)
		return
	}
	resultSuccess(c, gin.H{
		"userMessage":    userMessage,
		"aiResponse":     result.Content,
		"response":       result.Content,
		"aiMessage":      result.Content,
		"message":        result.Content,
		"reply":          result.Content,
		"content":        result.Content,
		"context":        "intelligent_dialogue",
		"actionRequired": parseTitleLines(result.Content),
		"timestamp":      time.Now(),
	})
}

func (h *CompatHandler) AsyncTaskCreate(c *gin.Context) {
	taskID := fmt.Sprintf("go-task-%d", time.Now().UnixNano())
	response.JSON(c, http.StatusOK, gin.H{"taskId": taskID, "status": "pending"})
}

func (h *CompatHandler) AsyncTaskStatus(c *gin.Context) {
	response.JSON(c, http.StatusOK, gin.H{"taskId": c.Param("taskId"), "status": "completed", "progress": 100, "result": gin.H{}})
}

func (h *CompatHandler) ShortStoryCreate(c *gin.Context) {
	h.workflowCreate(c, "short_novels", "title")
}

func (h *CompatHandler) ShortStoryList(c *gin.Context) {
	h.workflowList(c, "short_novels", "user_id")
}

func (h *CompatHandler) ShortStoryGet(c *gin.Context) {
	h.workflowGet(c, "short_novels")
}

func (h *CompatHandler) ShortStoryChapters(c *gin.Context) {
	h.workflowChildList(c, h.shortChapterTable(), "novel_id")
}

func (h *CompatHandler) ShortStoryLogs(c *gin.Context) {
	h.workflowLogs(c, "workflow_logs", "novel_id", "")
}

func (h *CompatHandler) ShortStoryAction(c *gin.Context) {
	if strings.HasSuffix(c.Request.URL.Path, "/config") {
		h.workflowUpdateConfig(c, "short_novels", false)
		return
	}
	id := paramInt64(c, "id")
	if !requireWorkflowOwner(c, h.services, "short_novels", id) {
		return
	}
	if strings.HasSuffix(c.Request.URL.Path, "/start") {
		userID := middleware.CurrentUserID(c)
		novel := map[string]any{}
		_ = h.services.DB.Raw(`SELECT * FROM short_novels WHERE id = ?`, id).Scan(&novel).Error
		if len(novel) == 0 {
			response.Error(c, http.StatusNotFound, "短篇小说不存在")
			return
		}
		status := asString(novel["status"])
		if status == "WORKFLOW_RUNNING" || status == "GENERATING_OUTLINE" {
			response.Error(c, http.StatusBadRequest, "工作流已在运行中")
			return
		}
		if status == "COMPLETED" {
			response.Error(c, http.StatusBadRequest, "小说已完成，无需再次生成")
			return
		}
		claim := h.services.DB.Table("short_novels").Where("id = ? AND user_id = ? AND status NOT IN ?", id, userID, []string{"WORKFLOW_RUNNING", "GENERATING_OUTLINE", "COMPLETED"}).Updates(map[string]any{"status": "WORKFLOW_RUNNING", "updated_at": time.Now()})
		if claim.Error != nil {
			response.Error(c, http.StatusInternalServerError, "启动工作流失败")
			return
		}
		if claim.RowsAffected != 1 {
			response.Error(c, http.StatusConflict, "工作流状态已发生变化，请刷新后重试")
			return
		}
		go h.runShortStoryWorkflowJob(context.Background(), id, userID)
		c.Status(http.StatusOK)
		return
	}
	if strings.Contains(c.Request.URL.Path, "/retry/") {
		h.retryShortStoryChapter(c)
		return
	}
	h.workflowStatus(c, "short_novels")
}

func (h *CompatHandler) ShortStoryWorkflowState(c *gin.Context) {
	id := paramInt64(c, "id")
	if !requireWorkflowOwner(c, h.services, "short_novels", id) {
		return
	}
	novel := map[string]any{}
	_ = h.services.DB.Raw(`SELECT * FROM short_novels WHERE id = ?`, id).Scan(&novel).Error
	chapters := h.workflowRows(h.shortChapterTable(), "novel_id", id, "chapter_number ASC")
	chapterCount := pickCompatInt(novel["chapter_count"], len(chapters))
	steps := buildShortWorkflowSteps(novel, chapters, chapterCount)
	c.JSON(http.StatusOK, gin.H{
		"novelId":        id,
		"status":         valueOr(asString(novel["status"]), "DRAFT"),
		"activeStep":     novel["active_step"],
		"chapterCount":   chapterCount,
		"currentChapter": pickCompatInt(novel["current_chapter"], 0),
		"steps":          steps,
	})
}

func (h *CompatHandler) ShortStoryUpdateChapter(c *gin.Context) {
	id := paramInt64(c, "id")
	if !requireWorkflowOwner(c, h.services, "short_novels", id) {
		return
	}
	chapterNumber := paramInt64(c, "chapterNumber")
	var payload struct {
		Content string `json:"content"`
	}
	_ = c.ShouldBindJSON(&payload)
	table := h.shortChapterTable()
	_ = h.services.DB.Table(table).Where("novel_id = ? AND chapter_number = ?", id, chapterNumber).Updates(map[string]any{"content": payload.Content, "word_count": len([]rune(payload.Content)), "updated_at": time.Now()}).Error
	rows := make([]map[string]any, 0)
	_ = h.services.DB.Raw(`SELECT * FROM `+table+` WHERE novel_id = ? AND chapter_number = ?`, id, chapterNumber).Scan(&rows).Error
	if len(rows) > 0 {
		addCamelAliases(rows[0])
		c.JSON(http.StatusOK, rows[0])
		return
	}
	c.JSON(http.StatusOK, gin.H{})
}

func (h *CompatHandler) VideoScriptCreate(c *gin.Context) {
	h.workflowCreate(c, "video_scripts", "title")
}

func (h *CompatHandler) VideoScriptList(c *gin.Context) {
	h.workflowList(c, "video_scripts", "user_id")
}

func (h *CompatHandler) VideoScriptGet(c *gin.Context) {
	h.workflowGet(c, "video_scripts")
}

func (h *CompatHandler) VideoScriptEpisodes(c *gin.Context) {
	h.workflowChildList(c, "video_script_episodes", "script_id")
}

func (h *CompatHandler) VideoScriptLogs(c *gin.Context) {
	h.workflowLogs(c, "video_script_logs", "script_id", "episode_number")
}

func (h *CompatHandler) VideoScriptAction(c *gin.Context) {
	if strings.HasSuffix(c.Request.URL.Path, "/config") {
		h.workflowUpdateConfig(c, "video_scripts", true)
		return
	}
	id := paramInt64(c, "id")
	if !requireWorkflowOwner(c, h.services, "video_scripts", id) {
		return
	}
	if strings.HasSuffix(c.Request.URL.Path, "/start") {
		userID := middleware.CurrentUserID(c)
		script := map[string]any{}
		_ = h.services.DB.Raw(`SELECT * FROM video_scripts WHERE id = ?`, id).Scan(&script).Error
		if len(script) == 0 {
			response.Error(c, http.StatusNotFound, "剧本不存在")
			return
		}
		status := asString(script["status"])
		if status == "WORKFLOW_RUNNING" || status == "GENERATING_OUTLINE" {
			response.Error(c, http.StatusBadRequest, "工作流已在运行中")
			return
		}
		if status == "COMPLETED" {
			response.Error(c, http.StatusBadRequest, "剧本已完成，无需再次生成")
			return
		}
		claim := h.services.DB.Table("video_scripts").Where("id = ? AND user_id = ? AND status NOT IN ?", id, userID, []string{"WORKFLOW_RUNNING", "GENERATING_OUTLINE", "COMPLETED"}).Updates(map[string]any{"status": "WORKFLOW_RUNNING", "updated_at": time.Now()})
		if claim.Error != nil {
			response.Error(c, http.StatusInternalServerError, "启动工作流失败")
			return
		}
		if claim.RowsAffected != 1 {
			response.Error(c, http.StatusConflict, "工作流状态已发生变化，请刷新后重试")
			return
		}
		go h.runVideoScriptWorkflowJob(context.Background(), id, userID)
		c.Status(http.StatusOK)
		return
	}
	if strings.Contains(c.Request.URL.Path, "/retry/") {
		h.retryVideoEpisode(c)
		return
	}
	h.workflowStatus(c, "video_scripts")
}

func (h *CompatHandler) VideoScriptWorkflowState(c *gin.Context) {
	id := paramInt64(c, "id")
	if !requireWorkflowOwner(c, h.services, "video_scripts", id) {
		return
	}
	script := map[string]any{}
	_ = h.services.DB.Raw(`SELECT * FROM video_scripts WHERE id = ?`, id).Scan(&script).Error
	episodes := h.workflowRows("video_script_episodes", "script_id", id, "episode_number ASC")
	episodeCount := pickCompatInt(script["episode_count"], len(episodes))
	c.JSON(http.StatusOK, gin.H{
		"scriptId":       id,
		"status":         valueOr(asString(script["status"]), "DRAFT"),
		"activeStep":     script["active_step"],
		"episodeCount":   episodeCount,
		"currentEpisode": pickCompatInt(script["current_episode"], 0),
		"steps":          buildVideoWorkflowSteps(script, episodes, episodeCount),
	})
}

func (h *CompatHandler) VideoScriptUpdateEpisode(c *gin.Context) {
	id := paramInt64(c, "id")
	if !requireWorkflowOwner(c, h.services, "video_scripts", id) {
		return
	}
	episodeNumber := paramInt64(c, "episodeNumber")
	var payload struct {
		Content string `json:"content"`
	}
	_ = c.ShouldBindJSON(&payload)
	_ = h.services.DB.Table("video_script_episodes").Where("script_id = ? AND episode_number = ?", id, episodeNumber).Updates(map[string]any{"content": payload.Content, "word_count": len([]rune(payload.Content)), "updated_at": time.Now()}).Error
	rows := make([]map[string]any, 0)
	_ = h.services.DB.Raw(`SELECT * FROM video_script_episodes WHERE script_id = ? AND episode_number = ?`, id, episodeNumber).Scan(&rows).Error
	if len(rows) > 0 {
		addCamelAliases(rows[0])
		c.JSON(http.StatusOK, rows[0])
		return
	}
	c.JSON(http.StatusOK, gin.H{})
}

func (h *CompatHandler) workflowCreate(c *gin.Context, table, titleColumn string) {
	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	if payload == nil {
		payload = map[string]any{}
	}
	record := map[string]any{"user_id": middleware.CurrentUserID(c), "status": "DRAFT", "created_at": time.Now(), "updated_at": time.Now()}
	for key, value := range payload {
		record[toSnake(key)] = value
	}
	h.applyWorkflowDefaults(table, record, payload)
	if table == "short_novels" && pickCompatInt(record["chapter_count"], 10) > maxWorkflowItemCount {
		response.Error(c, http.StatusBadRequest, fmt.Sprintf("chapterCount 不能超过 %d", maxWorkflowItemCount))
		return
	}
	if table == "video_scripts" && pickCompatInt(record["episode_count"], 10) > maxWorkflowItemCount {
		response.Error(c, http.StatusBadRequest, fmt.Sprintf("episodeCount 不能超过 %d", maxWorkflowItemCount))
		return
	}
	if _, ok := record[titleColumn]; !ok {
		record[titleColumn] = valueOr(asString(payload["title"]), "未命名")
	}
	if h.services.Schema.TableExists(table) {
		h.filterExistingColumns(table, record)
		if err := h.services.DB.Table(table).Create(record).Error; err != nil {
			response.Error(c, http.StatusBadRequest, err.Error())
			return
		}
		var id int64
		_ = h.services.DB.Raw("SELECT LAST_INSERT_ID()").Scan(&id).Error
		c.Params = append(c.Params, gin.Param{Key: "id", Value: strconv.FormatInt(id, 10)})
		h.workflowGet(c, table)
		return
	}
	c.JSON(http.StatusOK, record)
}

func (h *CompatHandler) filterExistingColumns(table string, record map[string]any) {
	for key := range record {
		if !h.services.Schema.ColumnExists(table, key) {
			delete(record, key)
		}
	}
}

func (h *CompatHandler) compatColumnExpr(table, column, fallback, alias string) string {
	if h.services.Schema.ColumnExists(table, column) {
		return "COALESCE(" + column + ", " + fallback + ") AS " + alias
	}
	return fallback + " AS " + alias
}

func (h *CompatHandler) compatNovelOwnerExpr(prefix string) string {
	hasCreatedBy := h.services.Schema.ColumnExists("novels", "created_by")
	hasAuthorID := h.services.Schema.ColumnExists("novels", "author_id")
	switch {
	case hasCreatedBy && hasAuthorID:
		return "COALESCE(" + prefix + "created_by, " + prefix + "author_id)"
	case hasCreatedBy:
		return prefix + "created_by"
	case hasAuthorID:
		return prefix + "author_id"
	default:
		return "0"
	}
}

func (h *CompatHandler) compatNovelOwnerWhere(prefix string, userID int64) (string, []any) {
	hasCreatedBy := h.services.Schema.ColumnExists("novels", "created_by")
	hasAuthorID := h.services.Schema.ColumnExists("novels", "author_id")
	switch {
	case hasCreatedBy && hasAuthorID:
		return "(" + prefix + "created_by = ? OR " + prefix + "author_id = ?)", []any{userID, userID}
	case hasCreatedBy:
		return prefix + "created_by = ?", []any{userID}
	case hasAuthorID:
		return prefix + "author_id = ?", []any{userID}
	default:
		return "0 = 1", nil
	}
}

func (h *CompatHandler) workflowList(c *gin.Context, table, userColumn string) {
	rows := make([]map[string]any, 0)
	if h.services.Schema.TableExists(table) {
		_ = h.services.DB.Raw(`SELECT * FROM `+table+` WHERE `+userColumn+` = ? ORDER BY id DESC`, middleware.CurrentUserID(c)).Scan(&rows).Error
	}
	addCamelAliasesToRows(rows)
	c.JSON(http.StatusOK, rows)
}

func (h *CompatHandler) workflowGet(c *gin.Context, table string) {
	id := paramInt64(c, "id")
	if !requireWorkflowOwner(c, h.services, table, id) {
		return
	}
	rows := make([]map[string]any, 0)
	if h.services.Schema.TableExists(table) {
		_ = h.services.DB.Raw(`SELECT * FROM `+table+` WHERE id = ?`, id).Scan(&rows).Error
	}
	if len(rows) == 0 {
		response.Error(c, http.StatusNotFound, "资源不存在")
		return
	}
	addCamelAliases(rows[0])
	c.JSON(http.StatusOK, rows[0])
}

func (h *CompatHandler) workflowChildList(c *gin.Context, table, foreignKey string) {
	id := paramInt64(c, "id")
	parentTable := "short_novels"
	if foreignKey == "script_id" {
		parentTable = "video_scripts"
	}
	if !requireWorkflowOwner(c, h.services, parentTable, id) {
		return
	}
	rows := make([]map[string]any, 0)
	if h.services.Schema.TableExists(table) {
		_ = h.services.DB.Raw(`SELECT * FROM `+table+` WHERE `+foreignKey+` = ? ORDER BY id ASC`, id).Scan(&rows).Error
	}
	addCamelAliasesToRows(rows)
	c.JSON(http.StatusOK, rows)
}

func (h *CompatHandler) workflowLogs(c *gin.Context, table, foreignKey, episodeColumn string) {
	id := paramInt64(c, "id")
	parentTable := "short_novels"
	if foreignKey == "script_id" {
		parentTable = "video_scripts"
	}
	if !requireWorkflowOwner(c, h.services, parentTable, id) {
		return
	}
	rows := make([]map[string]any, 0)
	if h.services.Schema.TableExists(table) {
		limit := pickCompatInt(c.Query("size"), 50)
		if limit <= 0 {
			limit = 50
		}
		if limit > 200 {
			limit = 200
		}
		if episodeColumn != "" && strings.TrimSpace(c.Query("episodeNumber")) != "" {
			episodeNumber := pickCompatInt(c.Query("episodeNumber"), 0)
			_ = h.services.DB.Raw(`SELECT * FROM `+table+` WHERE `+foreignKey+` = ? AND `+episodeColumn+` = ? ORDER BY created_at DESC, id DESC LIMIT ?`, id, episodeNumber, limit).Scan(&rows).Error
		} else {
			_ = h.services.DB.Raw(`SELECT * FROM `+table+` WHERE `+foreignKey+` = ? ORDER BY created_at DESC, id DESC LIMIT ?`, id, limit).Scan(&rows).Error
		}
	}
	addCamelAliasesToRows(rows)
	c.JSON(http.StatusOK, rows)
}

func (h *CompatHandler) applyWorkflowDefaults(table string, record map[string]any, payload map[string]any) {
	switch table {
	case "short_novels":
		targetWords := pickCompatInt(record["target_words"], 30000)
		chapterCount := pickCompatInt(record["chapter_count"], 10)
		if chapterCount <= 0 {
			chapterCount = 10
		}
		record["target_words"] = targetWords
		record["chapter_count"] = chapterCount
		record["words_per_chapter"] = targetWords / chapterCount
		record["current_chapter"] = pickCompatInt(record["current_chapter"], 0)
		record["current_retry_count"] = pickCompatInt(record["current_retry_count"], 0)
		record["max_retry_per_chapter"] = pickCompatInt(record["max_retry_per_chapter"], 3)
		record["min_pass_score"] = pickCompatInt(record["min_pass_score"], 7)
		record["enable_outline_update"] = boolDefault(record["enable_outline_update"], true)
		record["total_words"] = pickCompatInt(record["total_words"], 0)
		if modelID := firstPayloadText(payload, "modelId", "model_id"); modelID != "" {
			record["workflow_config"] = jsonString(map[string]any{"modelId": modelID}, "{}")
		}
	case "video_scripts":
		targetSeconds := pickCompatInt(record["target_seconds"], 60)
		sceneCount := pickCompatInt(record["scene_count"], 0)
		if sceneCount <= 0 {
			sceneCount = (targetSeconds + 2) / 3
			if sceneCount < 10 {
				sceneCount = 10
			}
		}
		record["target_seconds"] = targetSeconds
		record["mode"] = valueOr(asString(record["mode"]), "HALF_NARRATION")
		record["script_format"] = normalizeScriptFormat(asString(record["script_format"]))
		record["scene_count"] = sceneCount
		record["episode_count"] = pickCompatInt(record["episode_count"], 10)
		record["current_episode"] = pickCompatInt(record["current_episode"], 0)
		record["current_retry_count"] = pickCompatInt(record["current_retry_count"], 0)
		record["max_retry_per_episode"] = pickCompatInt(record["max_retry_per_episode"], 3)
		record["min_pass_score"] = pickCompatInt(record["min_pass_score"], 7)
		record["enable_outline_update"] = boolDefault(record["enable_outline_update"], true)
		if modelID := firstPayloadText(payload, "modelId", "model_id"); modelID != "" {
			record["workflow_config"] = jsonString(map[string]any{"modelId": modelID}, "{}")
		}
	}
}

func (h *CompatHandler) workflowUpdateConfig(c *gin.Context, table string, allowScriptFormat bool) {
	id := paramInt64(c, "id")
	if !requireWorkflowOwner(c, h.services, table, id) {
		return
	}
	row := map[string]any{}
	_ = h.services.DB.Raw(`SELECT * FROM `+table+` WHERE id = ? LIMIT 1`, id).Scan(&row).Error
	if len(row) == 0 {
		response.Error(c, http.StatusNotFound, "资源不存在")
		return
	}
	status := asString(row["status"])
	if status != "DRAFT" && status != "WORKFLOW_PAUSED" {
		response.Error(c, http.StatusBadRequest, "只能在未启动或已暂停状态下修改配置")
		return
	}
	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	updates := map[string]any{"updated_at": time.Now()}
	if modelID := firstPayloadText(payload, "modelId", "model_id"); modelID != "" {
		updates["workflow_config"] = jsonString(map[string]any{"modelId": modelID}, "{}")
	}
	if allowScriptFormat {
		if format := firstPayloadText(payload, "scriptFormat", "script_format"); format != "" {
			updates["script_format"] = normalizeScriptFormat(format)
		}
	}
	if len(updates) > 1 {
		_ = h.services.DB.Table(table).Where("id = ?", id).Updates(updates).Error
	}
	c.Status(http.StatusOK)
}

func normalizeScriptFormat(format string) string {
	value := strings.ToUpper(strings.TrimSpace(format))
	if value != "SCENE" && value != "STORYBOARD" && value != "NARRATION" {
		return "STORYBOARD"
	}
	return value
}

func boolDefault(value any, fallback bool) bool {
	switch typed := value.(type) {
	case bool:
		return typed
	case int:
		return typed != 0
	case int64:
		return typed != 0
	case float64:
		return typed != 0
	case string:
		text := strings.TrimSpace(strings.ToLower(typed))
		if text == "" {
			return fallback
		}
		return text == "true" || text == "1" || text == "yes"
	default:
		return fallback
	}
}

func addCamelAliasesToRows(rows []map[string]any) {
	for _, row := range rows {
		addCamelAliases(row)
	}
}

func normalizeBoolFields(rows []map[string]any, fields ...string) {
	for _, row := range rows {
		for _, field := range fields {
			if value, exists := row[field]; exists {
				row[field] = boolValue(value, false)
			}
		}
	}
}

func addCamelAliases(row map[string]any) {
	for key, value := range row {
		camel := snakeToLowerCamel(key)
		if camel != key {
			if _, exists := row[camel]; !exists {
				row[camel] = value
			}
		}
	}
}

func snakeToLowerCamel(value string) string {
	if !strings.Contains(value, "_") {
		return value
	}
	parts := strings.Split(value, "_")
	if len(parts) == 0 {
		return value
	}
	var builder strings.Builder
	builder.WriteString(parts[0])
	for _, part := range parts[1:] {
		if part == "" {
			continue
		}
		builder.WriteString(strings.ToUpper(part[:1]))
		if len(part) > 1 {
			builder.WriteString(part[1:])
		}
	}
	return builder.String()
}

func (h *CompatHandler) workflowStatus(c *gin.Context, table string) {
	id := paramInt64(c, "id")
	status := "WORKFLOW_PAUSED"
	if strings.HasSuffix(c.Request.URL.Path, "/start") {
		status = "WORKFLOW_RUNNING"
	}
	_ = h.services.DB.Table(table).Where("id = ?", id).Updates(map[string]any{"status": status, "updated_at": time.Now()}).Error
	c.Status(http.StatusOK)
}

func (h *CompatHandler) runShortStoryWorkflowJob(ctx context.Context, id, userID int64) {
	novel := map[string]any{}
	_ = h.services.DB.Raw(`SELECT * FROM short_novels WHERE id = ?`, id).Scan(&novel).Error
	if len(novel) == 0 || asString(novel["status"]) == "COMPLETED" {
		return
	}
	if err := h.runShortStoryWorkflowCore(ctx, id, userID, novel); err != nil {
		_ = h.services.DB.Table("short_novels").Where("id = ?", id).Updates(map[string]any{"status": "FAILED", "error_message": err.Error(), "updated_at": time.Now()}).Error
	}
}

func (h *CompatHandler) runShortStoryWorkflowCore(ctx context.Context, id, userID int64, novel map[string]any) error {
	_ = h.services.DB.Table("short_novels").Where("id = ?", id).Updates(map[string]any{"status": "WORKFLOW_RUNNING", "active_step": "STORY_SETTING", "updated_at": time.Now()}).Error
	modelID := workflowModelID(novel)
	setting := h.aiWorkflowTextCtx(ctx, userID, "短篇小说故事设定", modelID, "请为短篇小说生成故事设定，包含世界观、人物、风格、核心冲突。\n\n"+workflowContext(novel))
	outline := h.aiWorkflowTextCtx(ctx, userID, "短篇小说大纲", modelID, "请为短篇小说生成完整大纲和章节走向。\n\n故事设定：\n"+setting+"\n\n"+workflowContext(novel))
	hooks := h.aiWorkflowTextCtx(ctx, userID, "短篇小说章节看点", modelID, "请为每一章生成标题和一句话剧情核心。\n\n大纲：\n"+outline)
	prologue := h.aiWorkflowTextCtx(ctx, userID, "短篇小说导语", modelID, "请为短篇小说生成黄金开头导语。\n\n"+outline)
	updates := map[string]any{"story_setting": setting, "outline": outline, "hooks_json": hooks, "prologue": prologue, "active_step": "CHAPTER_1_GENERATE", "updated_at": time.Now()}
	_ = h.services.DB.Table("short_novels").Where("id = ?", id).Updates(updates).Error
	chapterCount := pickCompatInt(novel["chapter_count"], 10)
	if chapterCount > maxWorkflowItemCount {
		_ = h.services.DB.Table("short_novels").Where("id = ?", id).Updates(map[string]any{"status": "FAILED", "error_message": fmt.Sprintf("章节数量不能超过 %d", maxWorkflowItemCount), "updated_at": time.Now()}).Error
		return nil
	}
	table := h.shortChapterTable()
	h.ensureShortWorkflowChapters(id, chapterCount, hooks)
	totalWords := 0
	startChapter := pickCompatInt(novel["current_chapter"], 0) + 1
	if startChapter < 1 {
		startChapter = 1
	}
	for i := startChapter; i <= chapterCount; i++ {
		previousContent := h.workflowPreviousContent(table, "novel_id", id, "chapter_number", i, "analysis_result")
		brief := h.workflowBrief(table, "novel_id", id, "chapter_number", i, hooks)
		maxRetry := pickCompatInt(novel["max_retry_per_chapter"], 3)
		minScore := pickCompatInt(novel["min_pass_score"], 7)
		adjustment := ""
		completed := false
		for retry := 0; retry < maxRetry; retry++ {
			_ = h.services.DB.Table("short_novels").Where("id = ?", id).Updates(map[string]any{"status": "WORKFLOW_RUNNING", "active_step": fmt.Sprintf("CHAPTER_%d_GENERATE", i), "current_retry_count": retry, "updated_at": time.Now()}).Error
			_ = h.services.DB.Table(table).Where("novel_id = ? AND chapter_number = ?", id, i).Updates(map[string]any{"status": valueOr(map[bool]string{true: "REVISING", false: "GENERATING"}[retry > 0], "GENERATING"), "last_adjustment": nullableString(adjustment), "updated_at": time.Now()}).Error
			start := time.Now()
			content := h.aiWorkflowTextCtx(ctx, userID, fmt.Sprintf("短篇第%d章生成", i), modelID, fmt.Sprintf("请生成短篇小说第%d章正文。\n\n故事设定：\n%s\n\n大纲：\n%s\n\n前文：\n%s\n\n章节看点：\n%s\n\n返工要求：\n%s", i, setting, outline, previousContent, brief, adjustment))
			wordCount := len([]rune(content))
			_ = h.services.DB.Table(table).Where("novel_id = ? AND chapter_number = ?", id, i).Updates(map[string]any{"content": content, "word_count": wordCount, "status": "REVIEWING", "generation_time": int64(time.Since(start).Seconds()), "updated_at": time.Now()}).Error
			h.insertWorkflowLog("workflow_logs", map[string]any{"novel_id": id, "chapter_number": i, "type": "ACTION", "content": "第" + strconv.Itoa(i) + "章生成完成，进入审稿", "detail": truncateRunes(content, 500)})

			_ = h.services.DB.Table("short_novels").Where("id = ?", id).Updates(map[string]any{"active_step": fmt.Sprintf("CHAPTER_%d_REVIEW", i), "updated_at": time.Now()}).Error
			review := h.aiWorkflowJSONCtx(ctx, userID, "short_story_chapter_review", modelID, fmt.Sprintf("请审稿短篇小说第%d章，输出JSON：{\"score\":0-10,\"comments\":\"评价\",\"suggestions\":\"修改建议\"}。\n\n章节看点：%s\n\n正文：\n%s", i, brief, content))
			score := pickCompatInt(review["score"], 0)
			_ = h.services.DB.Table(table).Where("novel_id = ? AND chapter_number = ?", id, i).Updates(map[string]any{"review_result": jsonString(review, "{}"), "updated_at": time.Now()}).Error
			h.insertWorkflowLog("workflow_logs", map[string]any{"novel_id": id, "chapter_number": i, "type": "REVIEW", "content": fmt.Sprintf("审稿结果: 得分 %d/10", score)})
			if score < minScore {
				adjustment = "请根据以下审稿建议重写本章：\n评价：" + firstPayloadText(review, "comments") + "\n建议：" + firstPayloadText(review, "suggestions")
				continue
			}

			_ = h.services.DB.Table("short_novels").Where("id = ?", id).Updates(map[string]any{"active_step": fmt.Sprintf("CHAPTER_%d_ANALYZE", i), "updated_at": time.Now()}).Error
			analysis := h.aiWorkflowJSONCtx(ctx, userID, "short_story_chapter_analyze", modelID, fmt.Sprintf("请分析短篇小说第%d章，输出JSON：{\"chapterSummary\":\"本章摘要\",\"needOutlineUpdate\":false,\"outlineUpdateSuggestion\":\"\",\"needHookUpdate\":false,\"hookUpdateGuidance\":\"\"}。\n\n故事设定：%s\n\n大纲：%s\n\n正文：\n%s", i, setting, outline, content))
			_ = h.services.DB.Table(table).Where("novel_id = ? AND chapter_number = ?", id, i).Updates(map[string]any{"analysis_result": jsonString(analysis, "{}"), "status": "COMPLETED", "updated_at": time.Now()}).Error
			_ = h.services.DB.Table("short_novels").Where("id = ?", id).Updates(map[string]any{"active_step": fmt.Sprintf("CHAPTER_%d_DECIDE", i), "updated_at": time.Now()}).Error
			if boolFromAny(analysis["needOutlineUpdate"]) && boolDefault(novel["enable_outline_update"], true) {
				outline = h.aiWorkflowTextCtx(ctx, userID, "short_story_outline_update", modelID, "请根据本章内容和建议更新短篇小说大纲。\n\n原大纲：\n"+outline+"\n\n建议：\n"+firstPayloadText(analysis, "outlineUpdateSuggestion")+"\n\n本章正文：\n"+content)
				_ = h.services.DB.Table("short_novels").Where("id = ?", id).Updates(map[string]any{"outline": outline, "updated_at": time.Now()}).Error
			}
			if boolFromAny(analysis["needHookUpdate"]) && i < chapterCount {
				h.updateShortFutureHooks(ctx, userID, id, i+1, chapterCount, modelID, firstPayloadText(analysis, "hookUpdateGuidance"))
			}
			_ = h.services.DB.Table("short_novels").Where("id = ?", id).Updates(map[string]any{"active_step": fmt.Sprintf("CHAPTER_%d_COMMIT", i), "current_chapter": i, "updated_at": time.Now()}).Error
			totalWords += wordCount
			completed = true
			h.insertWorkflowLog("workflow_logs", map[string]any{"novel_id": id, "chapter_number": i, "type": "SUCCESS", "content": "第" + strconv.Itoa(i) + "章完成"})
			break
		}
		if !completed {
			_ = h.services.DB.Table(table).Where("novel_id = ? AND chapter_number = ?", id, i).Updates(map[string]any{"status": "FAILED", "updated_at": time.Now()}).Error
			_ = h.services.DB.Table("short_novels").Where("id = ?", id).Updates(map[string]any{"active_step": fmt.Sprintf("CHAPTER_%d_FAILED", i), "updated_at": time.Now()}).Error
			return fmt.Errorf("第%d章生成失败，已达最大重试次数", i)
		}
	}
	_ = h.services.DB.Table("short_novels").Where("id = ?", id).Updates(map[string]any{"status": "COMPLETED", "active_step": "COMPLETED", "current_chapter": chapterCount, "total_words": totalWords, "updated_at": time.Now()}).Error
	return nil
}

func (h *CompatHandler) runShortStoryWorkflow(c *gin.Context) {
	id := paramInt64(c, "id")
	novel := map[string]any{}
	_ = h.services.DB.Raw(`SELECT * FROM short_novels WHERE id = ?`, id).Scan(&novel).Error
	if len(novel) == 0 {
		response.Error(c, http.StatusNotFound, "短篇小说不存在")
		return
	}
	if asString(novel["status"]) == "COMPLETED" {
		response.Error(c, http.StatusBadRequest, "小说已完成，无需再次生成")
		return
	}
	_ = h.services.DB.Table("short_novels").Where("id = ?", id).Updates(map[string]any{"status": "WORKFLOW_RUNNING", "active_step": "STORY_SETTING", "updated_at": time.Now()}).Error
	modelID := workflowModelID(novel)
	setting := h.aiWorkflowText(c, "短篇小说故事设定", modelID, "请为短篇小说生成故事设定，包含世界观、人物、风格、核心冲突。\n\n"+workflowContext(novel))
	outline := h.aiWorkflowText(c, "短篇小说大纲", modelID, "请为短篇小说生成完整大纲和章节走向。\n\n故事设定：\n"+setting+"\n\n"+workflowContext(novel))
	hooks := h.aiWorkflowText(c, "短篇小说章节看点", modelID, "请为每一章生成标题和一句话剧情核心。\n\n大纲：\n"+outline)
	prologue := h.aiWorkflowText(c, "短篇小说导语", modelID, "请为短篇小说生成黄金开头导语。\n\n"+outline)
	updates := map[string]any{"story_setting": setting, "outline": outline, "hooks_json": hooks, "prologue": prologue, "active_step": "CHAPTER_1_GENERATE", "updated_at": time.Now()}
	_ = h.services.DB.Table("short_novels").Where("id = ?", id).Updates(updates).Error
	chapterCount := pickCompatInt(novel["chapter_count"], 10)
	if chapterCount > maxWorkflowItemCount {
		_ = h.services.DB.Table("short_novels").Where("id = ?", id).Updates(map[string]any{"status": "FAILED", "error_message": fmt.Sprintf("章节数量不能超过 %d", maxWorkflowItemCount), "updated_at": time.Now()}).Error
		return
	}
	table := h.shortChapterTable()
	totalWords := 0
	for i := 1; i <= chapterCount; i++ {
		start := time.Now()
		content := h.aiWorkflowText(c, fmt.Sprintf("短篇第%d章生成", i), modelID, fmt.Sprintf("请生成短篇小说第%d章正文。\n\n故事设定：\n%s\n\n大纲：\n%s\n\n章节看点：\n%s", i, setting, outline, hooks))
		wordCount := len([]rune(content))
		totalWords += wordCount
		record := map[string]any{
			"novel_id":        id,
			"chapter_number":  i,
			"title":           fmt.Sprintf("第%d章", i),
			"brief":           hooks,
			"content":         content,
			"word_count":      wordCount,
			"status":          "COMPLETED",
			"generation_time": time.Since(start).Milliseconds(),
			"updated_at":      time.Now(),
		}
		_ = h.services.DB.Table(table).Clauses(upsertClause([]string{"novel_id", "chapter_number"}, record)).Create(record).Error
		h.insertWorkflowLog("workflow_logs", map[string]any{"novel_id": id, "chapter_number": i, "type": "CHAPTER_GENERATE", "content": "第" + strconv.Itoa(i) + "章生成完成", "detail": truncateRunes(content, 500)})
	}
	_ = h.services.DB.Table("short_novels").Where("id = ?", id).Updates(map[string]any{"status": "COMPLETED", "active_step": "COMPLETED", "current_chapter": chapterCount, "total_words": totalWords, "updated_at": time.Now()}).Error
	c.Status(http.StatusOK)
}

func (h *CompatHandler) retryShortStoryChapter(c *gin.Context) {
	id := paramInt64(c, "id")
	chapterNumber := paramInt64(c, "chapterNumber")
	table := h.shortChapterTable()
	_ = h.services.DB.Table(table).Where("novel_id = ? AND chapter_number = ?", id, chapterNumber).Updates(map[string]any{
		"status": "PENDING", "content": nil, "review_result": nil, "analysis_result": nil, "last_adjustment": nil, "word_count": 0, "generation_time": nil, "updated_at": time.Now(),
	}).Error
	_ = h.services.DB.Table("short_novels").Where("id = ?", id).Updates(map[string]any{"current_chapter": chapterNumber - 1, "current_retry_count": 0, "active_step": fmt.Sprintf("CHAPTER_%d_GENERATE", chapterNumber), "status": "WORKFLOW_PAUSED", "updated_at": time.Now()}).Error
	c.Status(http.StatusOK)
}

func (h *CompatHandler) runVideoScriptWorkflow(c *gin.Context) {
	id := paramInt64(c, "id")
	script := map[string]any{}
	_ = h.services.DB.Raw(`SELECT * FROM video_scripts WHERE id = ?`, id).Scan(&script).Error
	if len(script) == 0 {
		response.Error(c, http.StatusNotFound, "剧本不存在")
		return
	}
	if asString(script["status"]) == "COMPLETED" {
		response.Error(c, http.StatusBadRequest, "剧本已完成，无需再次生成")
		return
	}
	_ = h.services.DB.Table("video_scripts").Where("id = ?", id).Updates(map[string]any{"status": "WORKFLOW_RUNNING", "active_step": "STORY_SETTING", "updated_at": time.Now()}).Error
	modelID := workflowModelID(script)
	setting := h.aiWorkflowText(c, "视频脚本系列设定", modelID, "请为短视频连续剧生成系列设定，包含世界观、人物、风格和连续性规则。\n\n"+workflowContext(script))
	outline := h.aiWorkflowText(c, "视频脚本系列大纲", modelID, "请为短视频连续剧生成系列大纲。\n\n"+setting+"\n\n"+workflowContext(script))
	hooks := h.aiWorkflowText(c, "视频脚本每集看点", modelID, "请为每集生成标题、一句话核心和悬念。\n\n"+outline)
	prologue := h.aiWorkflowText(c, "视频脚本导语", modelID, "请生成短视频系列开场钩子。\n\n"+outline)
	_ = h.services.DB.Table("video_scripts").Where("id = ?", id).Updates(map[string]any{"script_setting": setting, "outline": outline, "hooks_json": hooks, "prologue": prologue, "active_step": "EPISODE_1_GENERATE", "updated_at": time.Now()}).Error
	episodeCount := pickCompatInt(script["episode_count"], 10)
	if episodeCount > maxWorkflowItemCount {
		_ = h.services.DB.Table("video_scripts").Where("id = ?", id).Updates(map[string]any{"status": "FAILED", "error_message": fmt.Sprintf("集数不能超过 %d", maxWorkflowItemCount), "updated_at": time.Now()}).Error
		return
	}
	totalWords := 0
	for i := 1; i <= episodeCount; i++ {
		start := time.Now()
		content := h.aiWorkflowText(c, fmt.Sprintf("视频脚本第%d集生成", i), modelID, fmt.Sprintf("请生成第%d集短视频脚本，包含分镜/旁白/画面/节奏。\n\n系列设定：\n%s\n\n大纲：\n%s\n\n每集看点：\n%s", i, setting, outline, hooks))
		wordCount := len([]rune(content))
		totalWords += wordCount
		record := map[string]any{
			"script_id":       id,
			"episode_number":  i,
			"title":           fmt.Sprintf("第%d集", i),
			"brief":           hooks,
			"storyboard":      content,
			"content":         content,
			"word_count":      wordCount,
			"status":          "COMPLETED",
			"generation_time": time.Since(start).Milliseconds(),
			"updated_at":      time.Now(),
		}
		_ = h.services.DB.Table("video_script_episodes").Clauses(upsertClause([]string{"script_id", "episode_number"}, record)).Create(record).Error
		h.insertWorkflowLog("video_script_logs", map[string]any{"script_id": id, "episode_number": i, "type": "EPISODE_GENERATE", "content": "第" + strconv.Itoa(i) + "集生成完成", "detail": truncateRunes(content, 500)})
	}
	_ = totalWords
	_ = h.services.DB.Table("video_scripts").Where("id = ?", id).Updates(map[string]any{"status": "COMPLETED", "active_step": "COMPLETED", "current_episode": episodeCount, "updated_at": time.Now()}).Error
	c.Status(http.StatusOK)
}

func (h *CompatHandler) runVideoScriptWorkflowJob(ctx context.Context, id, userID int64) {
	script := map[string]any{}
	_ = h.services.DB.Raw(`SELECT * FROM video_scripts WHERE id = ?`, id).Scan(&script).Error
	if len(script) == 0 || asString(script["status"]) == "COMPLETED" {
		return
	}
	if err := h.runVideoScriptWorkflowCore(ctx, id, userID, script); err != nil {
		_ = h.services.DB.Table("video_scripts").Where("id = ?", id).Updates(map[string]any{"status": "FAILED", "error_message": err.Error(), "updated_at": time.Now()}).Error
	}
}

func (h *CompatHandler) runVideoScriptWorkflowCore(ctx context.Context, id, userID int64, script map[string]any) error {
	_ = h.services.DB.Table("video_scripts").Where("id = ?", id).Updates(map[string]any{"status": "WORKFLOW_RUNNING", "active_step": "STORY_SETTING", "updated_at": time.Now()}).Error
	modelID := workflowModelID(script)
	setting := h.aiWorkflowTextCtx(ctx, userID, "视频脚本系列设定", modelID, "请为短视频连续剧生成系列设定，包含世界观、人物、风格和连续性规则。\n\n"+workflowContext(script))
	outline := h.aiWorkflowTextCtx(ctx, userID, "视频脚本系列大纲", modelID, "请为短视频连续剧生成系列大纲。\n\n"+setting+"\n\n"+workflowContext(script))
	hooks := h.aiWorkflowTextCtx(ctx, userID, "视频脚本每集看点", modelID, "请为每集生成标题、一句话核心和悬念。\n\n"+outline)
	prologue := h.aiWorkflowTextCtx(ctx, userID, "视频脚本导语", modelID, "请生成短视频系列开场钩子。\n\n"+outline)
	_ = h.services.DB.Table("video_scripts").Where("id = ?", id).Updates(map[string]any{"script_setting": setting, "outline": outline, "hooks_json": hooks, "prologue": prologue, "active_step": "EPISODE_1_GENERATE", "updated_at": time.Now()}).Error
	episodeCount := pickCompatInt(script["episode_count"], 10)
	if episodeCount > maxWorkflowItemCount {
		_ = h.services.DB.Table("video_scripts").Where("id = ?", id).Updates(map[string]any{"status": "FAILED", "error_message": fmt.Sprintf("集数不能超过 %d", maxWorkflowItemCount), "updated_at": time.Now()}).Error
		return nil
	}
	h.ensureVideoWorkflowEpisodes(id, episodeCount, hooks)
	startEpisode := pickCompatInt(script["current_episode"], 0) + 1
	if startEpisode < 1 {
		startEpisode = 1
	}
	for i := startEpisode; i <= episodeCount; i++ {
		previousContent := h.workflowPreviousContent("video_script_episodes", "script_id", id, "episode_number", i, "analysis_result")
		brief := h.workflowBrief("video_script_episodes", "script_id", id, "episode_number", i, hooks)
		maxRetry := pickCompatInt(script["max_retry_per_episode"], 3)
		minScore := pickCompatInt(script["min_pass_score"], 7)
		adjustment := ""
		completed := false
		for retry := 0; retry < maxRetry; retry++ {
			_ = h.services.DB.Table("video_scripts").Where("id = ?", id).Updates(map[string]any{"status": "WORKFLOW_RUNNING", "active_step": fmt.Sprintf("EPISODE_%d_GENERATE", i), "current_retry_count": retry, "updated_at": time.Now()}).Error
			_ = h.services.DB.Table("video_script_episodes").Where("script_id = ? AND episode_number = ?", id, i).Updates(map[string]any{"status": valueOr(map[bool]string{true: "REVISING", false: "GENERATING"}[retry > 0], "GENERATING"), "last_adjustment": nullableString(adjustment), "updated_at": time.Now()}).Error
			start := time.Now()
			content := h.aiWorkflowTextCtx(ctx, userID, fmt.Sprintf("视频脚本第%d集生成", i), modelID, fmt.Sprintf("请生成第%d集短视频脚本，包含分镜/旁白/画面/节奏。\n\n系列设定：\n%s\n\n大纲：\n%s\n\n前文：\n%s\n\n本集看点：\n%s\n\n模式：%s\n格式：%s\n目标秒数：%d\n镜头数：%d\n返工要求：\n%s", i, setting, outline, previousContent, brief, asString(script["mode"]), asString(script["script_format"]), pickCompatInt(script["target_seconds"], 60), pickCompatInt(script["scene_count"], 20), adjustment))
			wordCount := len([]rune(content))
			_ = h.services.DB.Table("video_script_episodes").Where("script_id = ? AND episode_number = ?", id, i).Updates(map[string]any{"content": content, "storyboard": content, "word_count": wordCount, "status": "REVIEWING", "generation_time": int64(time.Since(start).Seconds()), "updated_at": time.Now()}).Error
			h.insertWorkflowLog("video_script_logs", map[string]any{"script_id": id, "episode_number": i, "type": "ACTION", "content": "第" + strconv.Itoa(i) + "集生成完成，进入审稿", "detail": truncateRunes(content, 500)})

			_ = h.services.DB.Table("video_scripts").Where("id = ?", id).Updates(map[string]any{"active_step": fmt.Sprintf("EPISODE_%d_REVIEW", i), "updated_at": time.Now()}).Error
			review := h.aiWorkflowJSONCtx(ctx, userID, "video_script_episode_review", modelID, fmt.Sprintf("请审稿短视频第%d集脚本，输出JSON：{\"score\":0-10,\"comments\":\"评价\",\"suggestions\":\"修改建议\"}。\n\n本集看点：%s\n\n脚本：\n%s", i, brief, content))
			score := pickCompatInt(review["score"], 0)
			_ = h.services.DB.Table("video_script_episodes").Where("script_id = ? AND episode_number = ?", id, i).Updates(map[string]any{"review_result": jsonString(review, "{}"), "updated_at": time.Now()}).Error
			h.insertWorkflowLog("video_script_logs", map[string]any{"script_id": id, "episode_number": i, "type": "REVIEW", "content": fmt.Sprintf("审稿结果: 得分 %d/10", score)})
			if score < minScore {
				adjustment = "请根据以下审稿建议重写本集：\n评价：" + firstPayloadText(review, "comments") + "\n建议：" + firstPayloadText(review, "suggestions") + "\n要求：短平快、全程高能、画面具体可拍、每3-5秒一个钩子/反转。"
				continue
			}

			_ = h.services.DB.Table("video_scripts").Where("id = ?", id).Updates(map[string]any{"active_step": fmt.Sprintf("EPISODE_%d_ANALYZE", i), "updated_at": time.Now()}).Error
			analysis := h.aiWorkflowJSONCtx(ctx, userID, "video_script_episode_analyze", modelID, fmt.Sprintf("请分析短视频第%d集，输出JSON：{\"episodeSummary\":\"本集摘要\",\"needOutlineUpdate\":false,\"outlineUpdateSuggestion\":\"\",\"needHookUpdate\":false,\"hookUpdateGuidance\":\"\"}。\n\n系列设定：%s\n\n大纲：%s\n\n脚本：\n%s", i, setting, outline, content))
			_ = h.services.DB.Table("video_script_episodes").Where("script_id = ? AND episode_number = ?", id, i).Updates(map[string]any{"analysis_result": jsonString(analysis, "{}"), "status": "COMPLETED", "updated_at": time.Now()}).Error
			_ = h.services.DB.Table("video_scripts").Where("id = ?", id).Updates(map[string]any{"active_step": fmt.Sprintf("EPISODE_%d_DECIDE", i), "updated_at": time.Now()}).Error
			if boolFromAny(analysis["needOutlineUpdate"]) && boolDefault(script["enable_outline_update"], true) {
				outline = h.aiWorkflowTextCtx(ctx, userID, "video_script_outline_update", modelID, "请根据本集内容和建议更新短视频系列大纲。\n\n原大纲：\n"+outline+"\n\n建议：\n"+firstPayloadText(analysis, "outlineUpdateSuggestion")+"\n\n本集脚本：\n"+content)
				_ = h.services.DB.Table("video_scripts").Where("id = ?", id).Updates(map[string]any{"outline": outline, "updated_at": time.Now()}).Error
			}
			if boolFromAny(analysis["needHookUpdate"]) && i < episodeCount {
				h.updateVideoFutureHooks(ctx, userID, id, i+1, episodeCount, modelID, firstPayloadText(analysis, "hookUpdateGuidance"))
			}
			_ = h.services.DB.Table("video_scripts").Where("id = ?", id).Updates(map[string]any{"active_step": fmt.Sprintf("EPISODE_%d_COMMIT", i), "current_episode": i, "updated_at": time.Now()}).Error
			completed = true
			h.insertWorkflowLog("video_script_logs", map[string]any{"script_id": id, "episode_number": i, "type": "SUCCESS", "content": "第" + strconv.Itoa(i) + "集完成"})
			break
		}
		if !completed {
			_ = h.services.DB.Table("video_script_episodes").Where("script_id = ? AND episode_number = ?", id, i).Updates(map[string]any{"status": "FAILED", "updated_at": time.Now()}).Error
			_ = h.services.DB.Table("video_scripts").Where("id = ?", id).Updates(map[string]any{"active_step": fmt.Sprintf("EPISODE_%d_FAILED", i), "updated_at": time.Now()}).Error
			return fmt.Errorf("第%d集生成失败，已达最大重试次数", i)
		}
	}
	_ = h.services.DB.Table("video_scripts").Where("id = ?", id).Updates(map[string]any{"status": "COMPLETED", "active_step": "COMPLETED", "current_episode": episodeCount, "updated_at": time.Now()}).Error
	return nil
}

func (h *CompatHandler) retryVideoEpisode(c *gin.Context) {
	id := paramInt64(c, "id")
	episodeNumber := paramInt64(c, "episodeNumber")
	_ = h.services.DB.Table("video_script_episodes").Where("script_id = ? AND episode_number = ?", id, episodeNumber).Updates(map[string]any{
		"status": "PENDING", "content": nil, "storyboard": nil, "review_result": nil, "analysis_result": nil, "last_adjustment": nil, "word_count": 0, "generation_time": nil, "updated_at": time.Now(),
	}).Error
	_ = h.services.DB.Table("video_scripts").Where("id = ?", id).Updates(map[string]any{"current_episode": episodeNumber - 1, "current_retry_count": 0, "active_step": fmt.Sprintf("EPISODE_%d_GENERATE", episodeNumber), "status": "WORKFLOW_PAUSED", "updated_at": time.Now()}).Error
	c.Status(http.StatusOK)
}

func (h *CompatHandler) GraphData(c *gin.Context) {
	novelID := paramInt64(c, "novelId")
	if !requireNovelOwner(c, h.services, novelID) {
		return
	}
	characterStates := h.graphRows("graph_character_state", novelID, "last_updated_chapter DESC, id DESC")
	relationshipStates := h.graphRows("graph_relationship_state", novelID, "strength DESC, last_updated_chapter DESC, id DESC")
	openQuests := h.graphRows("graph_open_quest", novelID, "last_updated_chapter DESC, id DESC")
	events := h.graphEventRows(novelID)
	data := gin.H{
		"characterStates":         characterStates,
		"relationshipStates":      relationshipStates,
		"openQuests":              openQuests,
		"events":                  events,
		"totalCharacterStates":    len(characterStates),
		"totalRelationshipStates": len(relationshipStates),
		"totalOpenQuests":         len(openQuests),
		"totalEvents":             len(events),
	}
	c.JSON(http.StatusOK, gin.H{
		"status":                  "success",
		"data":                    data,
		"characterStates":         characterStates,
		"relationshipStates":      relationshipStates,
		"openQuests":              openQuests,
		"events":                  events,
		"totalCharacterStates":    len(characterStates),
		"totalRelationshipStates": len(relationshipStates),
		"totalOpenQuests":         len(openQuests),
		"totalEvents":             len(events),
	})
}

func (h *CompatHandler) GraphUpdate(c *gin.Context) {
	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	if novelID := pickCompatInt64(payload["novelId"], pickCompatInt64(payload["novel_id"], 0)); novelID > 0 && !requireNovelOwner(c, h.services, novelID) {
		return
	}
	kind := graphKindFromPath(c.Request.URL.Path)
	if err := h.upsertGraph(kind, payload); err != nil {
		c.JSON(http.StatusOK, gin.H{"status": "error", "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "success": true, "message": graphSuccessMessage(kind, "update")})
}

func (h *CompatHandler) GraphDelete(c *gin.Context) {
	kind := graphKindFromPath(c.Request.URL.Path)
	novelID, _ := strconv.ParseInt(c.Query("novelId"), 10, 64)
	if !requireNovelOwner(c, h.services, novelID) {
		return
	}
	if err := h.deleteGraph(kind, novelID, c); err != nil {
		c.JSON(http.StatusOK, gin.H{"status": "error", "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "success": true, "message": graphSuccessMessage(kind, "delete")})
}

func normalizeAgentSkillRows(rows []map[string]any) {
	for _, row := range rows {
		normalizeAgentSkillRow(row)
	}
}

func normalizeAgentSkillRow(row map[string]any) {
	row["triggerKeywords"] = parseJSONArray(row["triggerKeywords"])
	row["toolPreferences"] = parseJSONArray(row["toolPreferences"])
	row["config"] = parseJSONObject(row["config"])
}

func normalizeAgentRunRows(rows []map[string]any) {
	for _, row := range rows {
		normalizeAgentRunRow(row)
	}
}

func normalizeAgentRunRow(row map[string]any) {
	if len(row) == 0 {
		return
	}
	row["selectedSkillIds"] = parseIDArray(row["selectedSkillIds"])
	row["plan"] = parseJSONObject(row["plan"])
}

func parseIDArray(value any) []any {
	if arr, ok := value.([]any); ok {
		return arr
	}
	text := strings.TrimSpace(asString(value))
	if text == "" {
		return []any{}
	}
	var out []any
	if json.Unmarshal([]byte(text), &out) == nil {
		return out
	}
	parts := strings.Split(text, ",")
	out = make([]any, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if id, err := strconv.ParseInt(part, 10, 64); err == nil {
			out = append(out, id)
		}
	}
	return out
}

func parseJSONArray(value any) []any {
	if arr, ok := value.([]any); ok {
		return arr
	}
	text := sanitizeAIJSONText(asString(value))
	var out []any
	if json.Unmarshal([]byte(text), &out) == nil {
		return out
	}
	return []any{}
}

func parseJSONObject(value any) map[string]any {
	if obj, ok := value.(map[string]any); ok {
		return obj
	}
	text := sanitizeAIJSONText(asString(value))
	var out map[string]any
	if json.Unmarshal([]byte(text), &out) == nil && out != nil {
		return out
	}
	return map[string]any{}
}

func jsonString(value any, fallback string) string {
	if value == nil {
		return fallback
	}
	if str, ok := value.(string); ok {
		if strings.TrimSpace(str) == "" {
			return fallback
		}
		return str
	}
	data, err := json.Marshal(value)
	if err != nil {
		return fallback
	}
	return string(data)
}

func boolValue(value any, fallback bool) bool {
	if value == nil {
		return fallback
	}
	if b, ok := value.(bool); ok {
		return b
	}
	text := strings.ToLower(asString(value))
	return text == "true" || text == "1" || text == "yes"
}

func mapColumn(dst map[string]any, src map[string]any, bodyKey, column string) {
	if value, ok := src[bodyKey]; ok {
		dst[column] = value
	}
}

func toSnake(value string) string {
	var builder strings.Builder
	for i, r := range value {
		if r >= 'A' && r <= 'Z' {
			if i > 0 {
				builder.WriteByte('_')
			}
			builder.WriteRune(r + ('a' - 'A'))
			continue
		}
		builder.WriteRune(r)
	}
	return builder.String()
}

func queryInt(c *gin.Context, key string, fallback int) int {
	value, err := strconv.Atoi(c.DefaultQuery(key, strconv.Itoa(fallback)))
	if err != nil {
		return fallback
	}
	return value
}

func queryInt64(c *gin.Context, key string, fallback int64) int64 {
	value, err := strconv.ParseInt(c.DefaultQuery(key, strconv.FormatInt(fallback, 10)), 10, 64)
	if err != nil {
		return fallback
	}
	return value
}

func paramInt64(c *gin.Context, key string) int64 {
	if value := parseParamInt64(c.Param(key)); value > 0 {
		return value
	}
	for _, alias := range []string{"id", "novelId", "chapterId", "documentId", "folderId", "volumeId", "outlineId", "profileId", "chapterNumber", "episodeNumber"} {
		if alias == key {
			continue
		}
		if value := parseParamInt64(c.Param(alias)); value > 0 {
			return value
		}
	}
	return 0
}

func parseParamInt64(raw string) int64 {
	value, _ := strconv.ParseInt(raw, 10, 64)
	return value
}

func calcPages(total int64, size int) int64 {
	if size <= 0 {
		return 0
	}
	pages := total / int64(size)
	if total%int64(size) != 0 {
		pages++
	}
	return pages
}

func valueOr(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

func asString(value any) string {
	if value == nil {
		return ""
	}
	if str, ok := value.(string); ok {
		return str
	}
	if bytes, ok := value.([]byte); ok {
		return string(bytes)
	}
	return fmt.Sprint(value)
}

func copyString(dst map[string]any, src map[string]any, key string) {
	if value, ok := src[key]; ok {
		dst[key] = value
	}
}

func buildAIPrompt(path string, payload map[string]any) string {
	switch {
	case strings.Contains(path, "chat-stream"):
		return buildChatPrompt(payload)
	case strings.Contains(path, "polish-selection"):
		selection := firstPayloadText(payload, "selection", "selectedText", "content")
		instructions := firstPayloadText(payload, "instructions", "requirement")
		return "请润色下面选中文本，保持原意，提升表达质量和小说可读性。\n\n章节标题：" + firstPayloadText(payload, "chapterTitle", "title") + "\n\n润色要求：" + instructions + "\n\n选中文本：\n" + selection
	case strings.Contains(path, "proofread"):
		return "请对下面文本进行智能纠错，找出错别字、语病、标点和角色名不一致问题。请返回 JSON 数组，每项包含 type、text、suggestion、reason。\n\n" + firstPayloadText(payload, "content", "chapterContent")
	case strings.Contains(path, "generate-novel-creation-field"):
		if asString(payload["field"]) == "title" {
			prompt := "随机生成 1 个可直接用于中文网络小说的作品名称。只输出书名，不要书名号、编号、引号或解释。"
			if description := strings.TrimSpace(firstPayloadText(payload, "currentDescription")); description != "" {
				prompt += "\n\n作品构思：\n" + description
			}
			return prompt
		}
		prompt := "随机生成 1 段中文网络小说核心构思，包含主角处境、核心冲突和故事钩子，长度 90-180 字。只输出构思正文，不要标题、编号或解释。"
		if title := strings.TrimSpace(firstPayloadText(payload, "currentTitle")); title != "" {
			prompt += "\n\n作品名称：\n" + title
		}
		return prompt
	case strings.Contains(path, "remove-trace"):
		return "请对下面文本进行去 AI 味改写，使其更自然、更像真人小说作者创作，保持原意和剧情信息。\n\n" + firstPayloadText(payload, "content")
	case strings.Contains(path, "review-manuscript"):
		return "请以资深小说编辑身份审稿，指出剧情、节奏、人物、语言的问题，并给出可执行修改建议。\n\n" + firstPayloadText(payload, "content", "chapterContent")
	case strings.Contains(path, "outline/generate"):
		return "请根据以下信息生成完整小说大纲，包含核心设定、主要人物、主线冲突、分卷规划和关键剧情。\n\n" + buildContentContext(payload)
	case strings.Contains(path, "outline/optimize"):
		return "请优化以下小说大纲，增强逻辑连贯性、冲突推进和商业可读性。直接输出优化后的大纲。\n\n" + buildContentContext(payload)
	case strings.Contains(path, "optimize-outline"):
		return "请优化以下卷大纲，保持原设定不变，强化卷目标、关键事件、人物变化和伏笔。\n\n" + buildContentContext(payload)
	case strings.Contains(path, "rewrite"):
		return "请按用户要求重写下面章节片段，保持故事设定和人物关系不变。\n\n" + buildContentContext(payload)
	case strings.Contains(path, "write-chapter"):
		return "请根据以下小说上下文和章节规划创作正文。要求情节连贯、人物行为符合设定、语言自然。\n\n" + buildContentContext(payload)
	case strings.Contains(path, "agentic/generate"):
		return "请根据以下 agentic 写作上下文生成章节内容，并遵守已给定的设定、图谱和约束。\n\n" + buildContentContext(payload)
	default:
		return firstPayloadText(payload, "prompt", "content", "message", "text", "chapterContent")
	}
}

func buildChatPrompt(payload map[string]any) string {
	rawMessages, ok := payload["messages"].([]any)
	if !ok || len(rawMessages) == 0 {
		return firstPayloadText(payload, "prompt", "content", "message", "text")
	}
	parts := make([]string, 0, len(rawMessages)+1)
	parts = append(parts, "请根据以下对话继续回复，保持上下文一致。")
	for _, raw := range rawMessages {
		msg, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		role := valueOr(asString(msg["role"]), "user")
		content := strings.TrimSpace(asString(msg["content"]))
		if content == "" {
			continue
		}
		parts = append(parts, role+": "+content)
	}
	if len(parts) == 1 {
		return ""
	}
	return strings.Join(parts, "\n")
}

func buildContentContext(payload map[string]any) string {
	parts := make([]string, 0, len(payload))
	preferred := []string{"prompt", "content", "chapterContent", "outline", "context", "requirement", "instructions", "title", "description", "novelTitle", "chapterTitle"}
	seen := map[string]bool{}
	for _, key := range preferred {
		if value := strings.TrimSpace(asString(payload[key])); value != "" {
			parts = append(parts, key+":\n"+value)
			seen[key] = true
		}
	}
	for key, value := range payload {
		if seen[key] {
			continue
		}
		text := strings.TrimSpace(asString(value))
		if text != "" && len(text) < 20000 {
			parts = append(parts, key+":\n"+text)
		}
	}
	return strings.Join(parts, "\n\n")
}

func firstPayloadText(payload map[string]any, keys ...string) string {
	for _, key := range keys {
		if value := strings.TrimSpace(asString(payload[key])); value != "" {
			return value
		}
	}
	return ""
}

func firstNonBlankString(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func summarizeCompatText(text string, limit int) string {
	text = strings.TrimSpace(text)
	if limit <= 0 || text == "" {
		return text
	}
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit]) + "..."
}

func remainingRedeemUses(maxTotalUses *int, usedCount int) any {
	if maxTotalUses == nil || *maxTotalUses <= 0 {
		return nil
	}
	remaining := *maxTotalUses - usedCount
	if remaining < 0 {
		remaining = 0
	}
	return remaining
}

func clientIP(c *gin.Context) string {
	ip := firstHeader(c.GetHeader("X-Forwarded-For"))
	if ip == "" || strings.EqualFold(ip, "unknown") {
		ip = firstHeader(c.GetHeader("X-Real-IP"))
	}
	if ip == "" || strings.EqualFold(ip, "unknown") {
		ip = c.ClientIP()
	}
	return ip
}

func requestedModel(payload map[string]any) string {
	return firstPayloadText(payload, "model", "modelId", "preferredModel", "selectedModel")
}

func aiRequestConfig(payload map[string]any) *service.AIRequestConfig {
	if payload == nil {
		return nil
	}
	source := payload
	if nested := payloadMap(payload["aiConfig"]); len(nested) > 0 {
		source = nested
	}
	cfg := &service.AIRequestConfig{
		Model: firstPayloadText(source, "model", "modelId", "preferredModel", "selectedModel"),
	}
	if topModel := requestedModel(payload); topModel != "" {
		cfg.Model = topModel
	}
	if strings.TrimSpace(cfg.Model) == "" {
		return nil
	}
	return cfg
}

func optionalInt(value any) *int {
	if num := pickCompatInt(value, 0); num > 0 {
		return &num
	}
	return nil
}

func optionalFloat(value any) *float64 {
	switch v := value.(type) {
	case float64:
		return &v
	case float32:
		out := float64(v)
		return &out
	case int:
		out := float64(v)
		return &out
	case string:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err == nil {
			return &parsed
		}
	}
	return nil
}

func aiTaskName(path string) string {
	path = strings.Trim(path, "/")
	path = strings.ReplaceAll(path, "/", "_")
	path = strings.ReplaceAll(path, "-", "_")
	if path == "" {
		return "ai_call_service"
	}
	return path
}

func setSSEHeaders(c *gin.Context) {
	c.Header("Content-Type", "text/event-stream; charset=utf-8")
	c.Header("Cache-Control", "no-cache, no-transform")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")
}

func writeSSE(c *gin.Context, event string, data any) {
	payload, _ := json.Marshal(data)
	_, _ = c.Writer.WriteString("event: " + event + "\n")
	_, _ = c.Writer.WriteString("data: " + string(payload) + "\n\n")
}

func writeSSEData(c *gin.Context, data any) {
	payload, _ := json.Marshal(data)
	_, _ = c.Writer.WriteString("data: " + string(payload) + "\n\n")
}

func writeSSERaw(c *gin.Context, event, data string) {
	_, _ = c.Writer.WriteString("event: " + event + "\n")
	for _, line := range strings.Split(strings.ReplaceAll(data, "\r\n", "\n"), "\n") {
		_, _ = c.Writer.WriteString("data: " + line + "\n")
	}
	_, _ = c.Writer.WriteString("\n")
}

func writeSSEDataRaw(c *gin.Context, data string) {
	for _, line := range strings.Split(strings.ReplaceAll(data, "\r\n", "\n"), "\n") {
		_, _ = c.Writer.WriteString("data: " + line + "\n")
	}
	_, _ = c.Writer.WriteString("\n")
}

func payloadMap(value any) map[string]any {
	if value == nil {
		return map[string]any{}
	}
	if typed, ok := value.(map[string]any); ok {
		return typed
	}
	return map[string]any{}
}

func optionalDescriptionBlock(row map[string]any) string {
	description := strings.TrimSpace(asString(row["description"]))
	if description == "" {
		return ""
	}
	return "- 简介：" + description + "\n"
}

func renderSimpleTemplate(template string, variables map[string]string) string {
	result := template
	for key, value := range variables {
		result = strings.ReplaceAll(result, "{{"+key+"}}", value)
		result = strings.ReplaceAll(result, "{{ "+key+" }}", value)
	}
	return result
}

func renderPromptTemplate(template string, variables map[string]any, legacyArgs ...any) string {
	if strings.TrimSpace(template) == "" {
		return ""
	}
	result := regexpTemplateVariable.ReplaceAllStringFunc(template, func(match string) string {
		parts := regexpTemplateVariable.FindStringSubmatch(match)
		if len(parts) != 2 {
			return ""
		}
		if value, ok := variables[parts[1]]; ok && value != nil {
			return fmt.Sprint(value)
		}
		return ""
	})
	if hasLegacyFormatSpecifier(result) {
		if formatted, ok := safeLegacyFormat(result, legacyArgs...); ok {
			return formatted
		}
	}
	return result
}

func hasLegacyFormatSpecifier(template string) bool {
	cleaned := regexpEscapedFormatSpecifier.ReplaceAllString(template, "")
	return regexpSimpleFormatSpecifier.MatchString(cleaned)
}

func safeLegacyFormat(template string, args ...any) (string, bool) {
	defer func() {
		_ = recover()
	}()
	formatted, err := fmtLegacyFormat(template, args...)
	if err != nil {
		return template, false
	}
	return formatted, true
}

func fmtLegacyFormat(template string, args ...any) (string, error) {
	normalized := make([]any, len(args))
	for i, arg := range args {
		switch arg.(type) {
		case string, int, int64, int32, float64, float32:
			normalized[i] = arg
		default:
			normalized[i] = fmt.Sprint(arg)
		}
	}
	return fmt.Sprintf(template, normalized...), nil
}

func parseTitleLines(content string) []string {
	lines := strings.Split(content, "\n")
	result := make([]string, 0, 5)
	for _, line := range lines {
		line = strings.TrimSpace(line)
		line = strings.TrimLeft(line, "-*0123456789.、)） ")
		line = strings.Trim(line, "\"'“”")
		if line != "" {
			result = append(result, line)
		}
		if len(result) >= 5 {
			break
		}
	}
	if len(result) == 0 && strings.TrimSpace(content) != "" {
		result = append(result, strings.TrimSpace(content))
	}
	return result
}

func parseAIJSONArray(content string) []any {
	var result []any
	cleaned := sanitizeAIJSONText(content)
	start := strings.Index(cleaned, "[")
	end := strings.LastIndex(cleaned, "]")
	if start >= 0 && end > start {
		_ = json.Unmarshal([]byte(cleaned[start:end+1]), &result)
	}
	if result == nil {
		return []any{}
	}
	return result
}

func parseAIJSONObject(content string) map[string]any {
	cleaned := sanitizeAIJSONText(content)
	start := strings.Index(cleaned, "{")
	end := strings.LastIndex(cleaned, "}")
	if start >= 0 && end > start {
		cleaned = cleaned[start : end+1]
	}
	cleaned = regexpTrailingComma.ReplaceAllString(cleaned, "$1")
	var result map[string]any
	if err := json.Unmarshal([]byte(cleaned), &result); err != nil || result == nil {
		return map[string]any{}
	}
	return result
}

func parseAIJSONArrayFromKeys(content string, keys ...string) []any {
	items := parseAIJSONArray(content)
	if len(items) > 0 {
		return items
	}
	object := unwrapAIJSONObject(parseAIJSONObject(content), keys...)
	for _, key := range keys {
		if parsed := parseJSONArray(object[key]); len(parsed) > 0 {
			return parsed
		}
	}
	return []any{}
}

func unwrapAIJSONObject(payload map[string]any, keys ...string) map[string]any {
	current := payload
	seen := 0
	for len(current) > 0 && seen < 4 {
		seen++
		unwrapped := false
		for _, key := range keys {
			nested := parseJSONObject(current[key])
			if len(nested) > 0 {
				current = nested
				unwrapped = true
				break
			}
		}
		if !unwrapped {
			break
		}
	}
	return current
}

func sanitizeAIJSONText(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.ReplaceAll(s, "```json", "")
	s = strings.ReplaceAll(s, "```JSON", "")
	s = strings.ReplaceAll(s, "```", "")
	s = strings.ReplaceAll(s, "“", `"`)
	s = strings.ReplaceAll(s, "”", `"`)
	s = strings.ReplaceAll(s, "＂", `"`)
	s = strings.ReplaceAll(s, "‘", "'")
	s = strings.ReplaceAll(s, "’", "'")
	s = strings.TrimSpace(s)
	var b strings.Builder
	b.Grow(len(s) + 16)
	inString := false
	escaping := false
	for _, r := range s {
		if r == '"' && !escaping {
			inString = !inString
			b.WriteRune(r)
		} else if inString {
			switch r {
			case '\n':
				b.WriteString(`\n`)
			case '\r':
				b.WriteString(`\r`)
			case '\t':
				b.WriteString(`\t`)
			default:
				b.WriteRune(r)
			}
		} else {
			b.WriteRune(r)
		}
		if r == '\\' && !escaping {
			escaping = true
		} else {
			escaping = false
		}
	}
	return regexpTrailingComma.ReplaceAllString(b.String(), "$1")
}

func parseAIJSONObjectArray(content string) []map[string]any {
	cleaned := strings.TrimSpace(content)
	cleaned = strings.TrimPrefix(cleaned, "```json")
	cleaned = strings.TrimPrefix(cleaned, "```")
	cleaned = strings.TrimSuffix(cleaned, "```")
	cleaned = strings.TrimSpace(cleaned)
	start := strings.Index(cleaned, "[")
	end := strings.LastIndex(cleaned, "]")
	if start < 0 || end <= start {
		return []map[string]any{}
	}
	var result []map[string]any
	if err := json.Unmarshal([]byte(cleaned[start:end+1]), &result); err != nil {
		return []map[string]any{}
	}
	return result
}

func normalizeProofreadErrors(items []map[string]any, content string) []map[string]any {
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		original := strings.TrimSpace(firstPayloadText(item, "original", "text"))
		if original == "" {
			continue
		}
		corrected := firstPayloadText(item, "corrected", "suggestion", "suggested")
		position := pickCompatInt(item["position"], -1)
		if position < 0 || position >= len([]rune(content)) {
			position = runeIndex(content, original)
			if position < 0 {
				position = 0
			}
		}
		context := strings.TrimSpace(asString(item["context"]))
		if context == "" {
			context = textContext(content, position, len([]rune(original)), 20)
		}
		out = append(out, map[string]any{
			"type":      valueOr(firstPayloadText(item, "type"), "other"),
			"original":  original,
			"corrected": corrected,
			"position":  position,
			"context":   context,
			"reason":    firstPayloadText(item, "reason"),
		})
	}
	return out
}

func normalizeSmartSuggestions(items []map[string]any, content string) []map[string]any {
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		original := strings.TrimSpace(firstPayloadText(item, "original"))
		if original == "" && !strings.EqualFold(firstPayloadText(item, "action"), "insert") {
			continue
		}
		action := normalizeEnum(firstPayloadText(item, "action"), "replace", map[string]bool{"replace": true, "delete": true, "insert": true})
		position := pickCompatInt(item["position"], -1)
		if position < 0 || position >= len([]rune(content)) {
			position = runeIndex(content, original)
			if position < 0 {
				position = 0
			}
		}
		length := pickCompatInt(item["length"], len([]rune(original)))
		if length < 0 {
			length = 0
		}
		context := strings.TrimSpace(asString(item["context"]))
		if context == "" {
			context = textContext(content, position, length, 30)
		}
		suggested := item["suggested"]
		if action == "delete" && strings.TrimSpace(asString(suggested)) == "" {
			suggested = nil
		}
		out = append(out, map[string]any{
			"type":      normalizeEnum(firstPayloadText(item, "type"), "improvement", map[string]bool{"grammar": true, "logic": true, "redundant": true, "improvement": true, "inconsistency": true, "style": true}),
			"action":    action,
			"original":  original,
			"suggested": suggested,
			"position":  position,
			"length":    length,
			"context":   context,
			"reason":    firstPayloadText(item, "reason"),
			"severity":  normalizeEnum(firstPayloadText(item, "severity"), "medium", map[string]bool{"high": true, "medium": true, "low": true}),
		})
	}
	return out
}

func normalizeEnum(value, fallback string, allowed map[string]bool) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if allowed[value] {
		return value
	}
	return fallback
}

func runeIndex(content, needle string) int {
	if needle == "" {
		return -1
	}
	byteIndex := strings.Index(content, needle)
	if byteIndex < 0 {
		return -1
	}
	return len([]rune(content[:byteIndex]))
}

func textContext(content string, position, length, radius int) string {
	runes := []rune(content)
	if len(runes) == 0 {
		return ""
	}
	if position < 0 {
		position = 0
	}
	if position > len(runes) {
		position = len(runes)
	}
	endPosition := position + length
	if endPosition < position {
		endPosition = position
	}
	start := position - radius
	if start < 0 {
		start = 0
	}
	end := endPosition + radius
	if end > len(runes) {
		end = len(runes)
	}
	context := string(runes[start:end])
	if start > 0 {
		context = "..." + context
	}
	if end < len(runes) {
		context += "..."
	}
	return context
}

func truncateRunes(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit])
}

func (h *CompatHandler) graphRows(table string, novelID int64, orderBy string) []map[string]any {
	rows := make([]map[string]any, 0)
	if !h.services.Schema.TableExists(table) {
		return rows
	}
	_ = h.services.DB.Raw(`SELECT * FROM `+table+` WHERE novel_id = ? ORDER BY `+orderBy, novelID).Scan(&rows).Error
	for _, row := range rows {
		normalizeGraphRow(row)
	}
	return rows
}

func (h *CompatHandler) graphEventRows(novelID int64) []map[string]any {
	rows := h.graphRows("graph_event", novelID, "chapter_number DESC, id DESC")
	if len(rows) == 0 || !h.services.Schema.TableExists("graph_event_participant") {
		return rows
	}
	eventIDs := make([]int64, 0, len(rows))
	for _, row := range rows {
		if id := pickCompatInt64(row["dbId"], pickCompatInt64(row["id"], 0)); id > 0 {
			eventIDs = append(eventIDs, id)
		}
	}
	if len(eventIDs) == 0 {
		return rows
	}
	participants := make([]map[string]any, 0)
	_ = h.services.DB.Raw(`SELECT event_id, character_name FROM graph_event_participant WHERE event_id IN ? ORDER BY id ASC`, eventIDs).Scan(&participants).Error
	byEventID := map[int64][]string{}
	for _, participant := range participants {
		id := pickCompatInt64(participant["event_id"], 0)
		name := firstPayloadText(participant, "character_name", "characterName", "name")
		if id > 0 && name != "" {
			byEventID[id] = append(byEventID[id], name)
		}
	}
	for _, row := range rows {
		id := pickCompatInt64(row["dbId"], pickCompatInt64(row["id"], 0))
		if names := byEventID[id]; len(names) > 0 {
			row["participants"] = names
		}
	}
	return rows
}

func (h *CompatHandler) upsertGraph(kind string, payload map[string]any) error {
	novelID := pickCompatInt64(payload["novelId"], 0)
	if novelID <= 0 {
		return errors.New("novelId不能为空")
	}
	switch kind {
	case "character":
		name := firstPayloadText(payload, "name", "characterName")
		if name == "" {
			return errors.New("角色名称不能为空")
		}
		record := map[string]any{
			"novel_id":             novelID,
			"character_name":       name,
			"location":             payload["location"],
			"realm":                payload["realm"],
			"alive":                payload["alive"],
			"affiliation":          payload["affiliation"],
			"social_status":        payload["socialStatus"],
			"backers":              jsonString(payload["backers"], "[]"),
			"tags":                 jsonString(payload["tags"], "[]"),
			"secrets":              jsonString(payload["secrets"], "[]"),
			"key_items":            jsonString(payload["keyItems"], "[]"),
			"known_by":             jsonString(payload["knownBy"], "[]"),
			"inventory":            jsonString(payload["inventory"], "[]"),
			"character_info":       payload["characterInfo"],
			"last_updated_chapter": pickCompatInt(payload["chapter"], pickCompatInt(payload["lastUpdatedChapter"], 0)),
			"updated_at":           time.Now(),
		}
		return h.services.DB.Table("graph_character_state").Clauses(upsertClause([]string{"novel_id", "character_name"}, record)).Create(record).Error
	case "relationship":
		a := firstPayloadText(payload, "a", "characterA")
		b := firstPayloadText(payload, "b", "characterB")
		if a == "" || b == "" {
			return errors.New("关系角色不能为空")
		}
		if strings.Compare(a, b) > 0 {
			a, b = b, a
		}
		record := map[string]any{
			"novel_id":             novelID,
			"character_a":          a,
			"character_b":          b,
			"type":                 payload["type"],
			"strength":             payload["strength"],
			"description":          valueOr(asString(payload["description"]), asString(payload["type"])),
			"public_status":        payload["publicStatus"],
			"last_updated_chapter": pickCompatInt(payload["chapter"], pickCompatInt(payload["lastUpdatedChapter"], 0)),
			"updated_at":           time.Now(),
		}
		return h.services.DB.Table("graph_relationship_state").Clauses(upsertClause([]string{"novel_id", "character_a", "character_b"}, record)).Create(record).Error
	case "quest":
		questID := firstPayloadText(payload, "id", "questId")
		if questID == "" {
			return errors.New("任务ID不能为空")
		}
		record := map[string]any{
			"novel_id":             novelID,
			"quest_id":             questID,
			"description":          payload["description"],
			"status":               valueOr(asString(payload["status"]), "OPEN"),
			"introduced_chapter":   nullableInt(payload["introduced"], payload["introducedChapter"]),
			"due_by_chapter":       nullableInt(payload["due"], payload["dueByChapter"]),
			"last_updated_chapter": nullableInt(payload["lastUpdated"], payload["lastUpdatedChapter"]),
			"updated_at":           time.Now(),
		}
		return h.services.DB.Table("graph_open_quest").Clauses(upsertClause([]string{"novel_id", "quest_id"}, record)).Create(record).Error
	}
	return errors.New("未知图谱类型")
}

func (h *CompatHandler) deleteGraph(kind string, novelID int64, c *gin.Context) error {
	if novelID <= 0 {
		return errors.New("novelId不能为空")
	}
	switch kind {
	case "character":
		name := strings.TrimSpace(c.Query("characterName"))
		if name == "" {
			return errors.New("角色名称不能为空")
		}
		return h.services.DB.Exec(`DELETE FROM graph_character_state WHERE novel_id = ? AND character_name = ?`, novelID, name).Error
	case "relationship":
		a := strings.TrimSpace(c.Query("a"))
		b := strings.TrimSpace(c.Query("b"))
		if a == "" || b == "" {
			return errors.New("关系角色不能为空")
		}
		if strings.Compare(a, b) > 0 {
			a, b = b, a
		}
		return h.services.DB.Exec(`DELETE FROM graph_relationship_state WHERE novel_id = ? AND character_a = ? AND character_b = ?`, novelID, a, b).Error
	case "quest":
		id := strings.TrimSpace(c.Query("id"))
		if id == "" {
			return errors.New("任务ID不能为空")
		}
		return h.services.DB.Exec(`DELETE FROM graph_open_quest WHERE novel_id = ? AND quest_id = ?`, novelID, id).Error
	}
	return errors.New("未知图谱类型")
}

func graphKindFromPath(path string) string {
	switch {
	case strings.Contains(path, "character-state"):
		return "character"
	case strings.Contains(path, "relationship-state"):
		return "relationship"
	case strings.Contains(path, "open-quest"):
		return "quest"
	default:
		return ""
	}
}

func graphSuccessMessage(kind, action string) string {
	if action == "delete" {
		switch kind {
		case "character":
			return "角色状态已删除"
		case "relationship":
			return "关系已删除"
		case "quest":
			return "任务已删除"
		}
	}
	switch kind {
	case "character":
		return "角色状态已更新"
	case "relationship":
		return "关系已更新"
	case "quest":
		return "任务已更新"
	default:
		return "图谱已更新"
	}
}

func normalizeGraphRow(row map[string]any) {
	if _, ok := row["character_name"]; ok {
		copyGraphAlias(row, "name", "character_name", "characterName")
		copyGraphAlias(row, "characterName", "character_name", "name")
		copyGraphAlias(row, "chapter", "last_updated_chapter", "lastUpdatedChapter")
		copyGraphAlias(row, "lastUpdatedChapter", "last_updated_chapter", "chapter")
		copyGraphAlias(row, "characterInfo", "character_info")
		copyGraphAlias(row, "socialStatus", "social_status")
		copyGraphAlias(row, "keyItems", "key_items")
		copyGraphAlias(row, "knownBy", "known_by")
	}
	if _, ok := row["character_a"]; ok {
		copyGraphAlias(row, "a", "character_a", "characterA")
		copyGraphAlias(row, "b", "character_b", "characterB")
		copyGraphAlias(row, "characterA", "character_a", "a")
		copyGraphAlias(row, "characterB", "character_b", "b")
		copyGraphAlias(row, "chapter", "last_updated_chapter", "lastUpdatedChapter")
		copyGraphAlias(row, "lastChapter", "last_updated_chapter", "chapter")
		copyGraphAlias(row, "lastUpdatedChapter", "last_updated_chapter", "chapter")
		copyGraphAlias(row, "publicStatus", "public_status")
	}
	if _, ok := row["quest_id"]; ok {
		if _, hasDBID := row["dbId"]; !hasDBID {
			row["dbId"] = row["id"]
		}
		if value, ok := row["quest_id"]; ok && strings.TrimSpace(asString(value)) != "" {
			row["id"] = value
		}
		copyGraphAlias(row, "questId", "quest_id", "id")
		copyGraphAlias(row, "introduced", "introduced_chapter", "introducedChapter")
		copyGraphAlias(row, "introducedChapter", "introduced_chapter", "introduced")
		copyGraphAlias(row, "due", "due_by_chapter", "dueByChapter")
		copyGraphAlias(row, "dueByChapter", "due_by_chapter", "due")
		copyGraphAlias(row, "resolvedChapter", "resolved_chapter")
		copyGraphAlias(row, "lastUpdated", "last_updated_chapter", "lastUpdatedChapter")
		copyGraphAlias(row, "lastUpdatedChapter", "last_updated_chapter", "lastUpdated")
	}
	if _, ok := row["event_id"]; ok {
		if _, hasDBID := row["dbId"]; !hasDBID {
			row["dbId"] = row["id"]
		}
		if value, ok := row["event_id"]; ok && strings.TrimSpace(asString(value)) != "" {
			row["id"] = value
		}
		copyGraphAlias(row, "eventId", "event_id", "id")
		copyGraphAlias(row, "chapter", "chapter_number", "chapterNumber")
		copyGraphAlias(row, "chapterNumber", "chapter_number", "chapter")
		copyGraphAlias(row, "emotionalTone", "emotional_tone")
	}
	for _, key := range []string{"backers", "tags", "secrets", "key_items", "keyItems", "known_by", "knownBy", "inventory"} {
		if value, ok := row[key]; ok {
			row[key] = parseJSONArray(value)
		}
	}
}

func copyGraphAlias(row map[string]any, target string, sources ...string) {
	if current, ok := row[target]; ok && strings.TrimSpace(asString(current)) != "" {
		return
	}
	for _, source := range sources {
		if value, ok := row[source]; ok && strings.TrimSpace(asString(value)) != "" {
			row[target] = value
			return
		}
	}
}

func relationshipStrength(text string) float64 {
	normalized := strings.ToLower(strings.TrimSpace(text))
	switch {
	case strings.Contains(normalized, "敌对") || strings.Contains(normalized, "仇") || strings.Contains(normalized, "敌人"):
		return 0.9
	case strings.Contains(normalized, "盟友") || strings.Contains(normalized, "合作") || strings.Contains(normalized, "互援"):
		return 0.8
	case strings.Contains(normalized, "亲密") || strings.Contains(normalized, "恋人") || strings.Contains(normalized, "挚友"):
		return 0.95
	case strings.Contains(normalized, "朋友") || strings.Contains(normalized, "友好"):
		return 0.6
	case strings.Contains(normalized, "竞争") || strings.Contains(normalized, "对立"):
		return 0.7
	case strings.Contains(normalized, "陌生") || strings.Contains(normalized, "路人"):
		return 0.2
	case strings.Contains(normalized, "认识") || strings.Contains(normalized, "熟人"):
		return 0.4
	default:
		return 0.5
	}
}

func normalizeStrength(value any, fallback float64) float64 {
	switch typed := value.(type) {
	case float64:
		return clamp01(typed)
	case float32:
		return clamp01(float64(typed))
	case int:
		return clamp01(float64(typed))
	case int64:
		return clamp01(float64(typed))
	case string:
		text := strings.TrimSpace(strings.ToLower(typed))
		switch text {
		case "high", "critical", "核心", "urgent":
			return 0.85
		case "medium", "mid", "中":
			return 0.6
		case "low", "minor", "次要":
			return 0.35
		default:
			if parsed, err := strconv.ParseFloat(text, 64); err == nil {
				return clamp01(parsed)
			}
		}
	}
	return fallback
}

func clamp01(value float64) float64 {
	if value > 1 {
		value = value / 10
	}
	if value < 0 {
		return 0
	}
	if value > 1 {
		return 1
	}
	return value
}

func normalizeQuestName(name string) string {
	name = strings.TrimSpace(name)
	for {
		lower := strings.ToLower(name)
		if strings.HasPrefix(lower, "q-") || strings.HasPrefix(lower, "q_") {
			name = strings.TrimSpace(name[2:])
			continue
		}
		break
	}
	name = strings.Trim(name, " _-")
	fields := strings.FieldsFunc(name, func(r rune) bool {
		return r == '-' || r == '_' || r == '\t' || r == '\n' || r == '\r'
	})
	parts := make([]string, 0, len(fields))
	for _, field := range fields {
		if trimmed := strings.TrimSpace(field); trimmed != "" {
			parts = append(parts, trimmed)
		}
	}
	return strings.Join(parts, "_")
}

func (h *CompatHandler) upsertGraphCharacterState(novelID int64, name string, payload map[string]any) error {
	if !h.services.Schema.TableExists("graph_character_state") {
		return nil
	}
	name = strings.TrimSpace(name)
	if novelID <= 0 || name == "" {
		return errors.New("角色名称不能为空")
	}
	chapterNumber := pickCompatInt(firstNonNil(payload, "lastUpdatedChapter", "chapter", "snapshotChapterNumber"), 0)
	record := map[string]any{
		"novel_id":             novelID,
		"character_name":       name,
		"location":             nilIfBlank(payload["location"]),
		"realm":                nilIfBlank(payload["realm"]),
		"alive":                boolDefault(firstNonNil(payload, "alive"), true),
		"affiliation":          nilIfBlank(payload["affiliation"]),
		"social_status":        nilIfBlank(firstNonNil(payload, "socialStatus", "social_status")),
		"backers":              jsonStringOrNil(firstNonNil(payload, "backers")),
		"tags":                 jsonStringOrNil(firstNonNil(payload, "tags")),
		"secrets":              jsonStringOrNil(firstNonNil(payload, "secrets")),
		"key_items":            jsonStringOrNil(firstNonNil(payload, "keyItems", "key_items")),
		"known_by":             jsonStringOrNil(firstNonNil(payload, "knownBy", "known_by")),
		"inventory":            jsonStringOrNil(firstNonNil(payload, "inventory")),
		"character_info":       nilIfBlank(firstNonNil(payload, "characterInfo", "character_info")),
		"last_updated_chapter": chapterNumber,
		"updated_at":           time.Now(),
	}
	if err := h.services.DB.Table("graph_character_state").Clauses(upsertClause([]string{"novel_id", "character_name"}, record)).Create(record).Error; err != nil {
		return err
	}
	if h.services.Schema.TableExists("graph_character_state_history") && chapterNumber > 0 {
		_ = h.services.DB.Table("graph_character_state_history").Create(map[string]any{
			"novel_id":       novelID,
			"character_name": name,
			"location":       record["location"],
			"realm":          record["realm"],
			"alive":          record["alive"],
			"inventory":      record["inventory"],
			"character_info": record["character_info"],
			"chapter_number": chapterNumber,
			"created_at":     time.Now(),
		}).Error
	}
	return nil
}

func (h *CompatHandler) upsertGraphRelationshipState(novelID int64, a, b string, payload map[string]any) error {
	if !h.services.Schema.TableExists("graph_relationship_state") {
		return nil
	}
	a = strings.TrimSpace(a)
	b = strings.TrimSpace(b)
	if novelID <= 0 || a == "" || b == "" || a == b {
		return errors.New("关系角色不能为空")
	}
	if strings.Compare(a, b) > 0 {
		a, b = b, a
	}
	chapterNumber := pickCompatInt(firstNonNil(payload, "lastUpdatedChapter", "chapter"), 0)
	record := map[string]any{
		"novel_id":             novelID,
		"character_a":          a,
		"character_b":          b,
		"type":                 nilIfBlank(firstPayloadText(payload, "type")),
		"strength":             normalizeStrength(firstNonNil(payload, "strength"), 0.5),
		"description":          nilIfBlank(firstPayloadText(payload, "description", "status", "analysis")),
		"public_status":        nilIfBlank(firstPayloadText(payload, "publicStatus", "public_status", "visibility")),
		"last_updated_chapter": chapterNumber,
		"updated_at":           time.Now(),
	}
	if err := h.services.DB.Table("graph_relationship_state").Clauses(upsertClause([]string{"novel_id", "character_a", "character_b"}, record)).Create(record).Error; err != nil {
		return err
	}
	if h.services.Schema.TableExists("graph_relationship_state_history") && chapterNumber > 0 {
		_ = h.services.DB.Table("graph_relationship_state_history").Create(map[string]any{
			"novel_id":       novelID,
			"character_a":    a,
			"character_b":    b,
			"type":           record["type"],
			"strength":       record["strength"],
			"description":    record["description"],
			"public_status":  record["public_status"],
			"chapter_number": chapterNumber,
			"created_at":     time.Now(),
		}).Error
	}
	return nil
}

func (h *CompatHandler) upsertGraphQuest(novelID int64, questName, progress string, chapterNumber int) error {
	if !h.services.Schema.TableExists("graph_open_quest") {
		return nil
	}
	normalized := normalizeQuestName(questName)
	if normalized == "" {
		return nil
	}
	questID := "Q-" + strings.ReplaceAll(normalized, " ", "_")
	status := "OPEN"
	resolvedChapter := any(nil)
	if strings.Contains(progress, "完成") || strings.Contains(progress, "解决") {
		status = "RESOLVED"
		resolvedChapter = chapterNumber
	}
	dueWindow := 5
	if strings.Contains(progress, "受阻") {
		dueWindow = 10
	}
	record := map[string]any{
		"novel_id":             novelID,
		"quest_id":             questID,
		"description":          progress,
		"status":               status,
		"introduced_chapter":   chapterNumber,
		"due_by_chapter":       chapterNumber + dueWindow,
		"resolved_chapter":     resolvedChapter,
		"last_updated_chapter": chapterNumber,
		"updated_at":           time.Now(),
	}
	if err := h.services.DB.Table("graph_open_quest").Clauses(upsertClause([]string{"novel_id", "quest_id"}, record)).Create(record).Error; err != nil {
		return err
	}
	if h.services.Schema.TableExists("graph_open_quest_history") {
		_ = h.services.DB.Table("graph_open_quest_history").Create(map[string]any{
			"novel_id":       novelID,
			"quest_id":       questID,
			"description":    progress,
			"status":         status,
			"chapter_number": chapterNumber,
			"created_at":     time.Now(),
		}).Error
	}
	return nil
}

func (h *CompatHandler) saveGraphEvent(novelID int64, chapterNumber int, event map[string]any) bool {
	if !h.services.Schema.TableExists("graph_event") || len(event) == 0 {
		return false
	}
	eventID := valueOr(firstPayloadText(event, "id", "eventId"), fmt.Sprintf("event_%d_%x", chapterNumber, time.Now().UnixNano()))
	record := map[string]any{
		"novel_id":       novelID,
		"event_id":       eventID,
		"chapter_number": chapterNumber,
		"summary":        firstPayloadText(event, "summary"),
		"description":    firstPayloadText(event, "description"),
		"location":       firstPayloadText(event, "location"),
		"emotional_tone": firstPayloadText(event, "emotionalTone", "emotional_tone"),
		"tags":           jsonString(firstNonNil(event, "tags"), "[]"),
		"importance":     normalizeStrength(firstNonNil(event, "importance"), 0.5),
		"updated_at":     time.Now(),
	}
	if err := h.services.DB.Table("graph_event").Clauses(upsertClause([]string{"novel_id", "event_id"}, record)).Create(record).Error; err != nil {
		return false
	}
	if h.services.Schema.TableExists("graph_event_participant") {
		var id int64
		_ = h.services.DB.Raw(`SELECT id FROM graph_event WHERE novel_id = ? AND event_id = ? LIMIT 1`, novelID, eventID).Scan(&id).Error
		for _, participant := range parseJSONArray(firstNonNil(event, "participants", "onSceneParticipants")) {
			name := strings.TrimSpace(asString(participant))
			if id > 0 && name != "" {
				_ = h.services.DB.Table("graph_event_participant").Create(map[string]any{"event_id": id, "character_name": name}).Error
			}
		}
	}
	return true
}

func (h *CompatHandler) saveGraphForeshadow(novelID int64, chapterNumber int, row map[string]any) bool {
	if !h.services.Schema.TableExists("graph_foreshadowing") || len(row) == 0 {
		return false
	}
	content := strings.TrimSpace(firstPayloadText(row, "content"))
	if content == "" {
		return false
	}
	id := strings.TrimSpace(firstPayloadText(row, "id", "foreshadowId"))
	if id == "" {
		// AI responses without a business ID must still be idempotent. Reusing
		// an exact existing row also keeps records created by the old timestamp
		// fallback from multiplying on the next extraction.
		var existingID string
		_ = h.services.DB.Raw(`
			SELECT foreshadow_id
			FROM graph_foreshadowing
			WHERE novel_id = ? AND introduced_chapter = ? AND content = ?
			ORDER BY id ASC
			LIMIT 1
		`, novelID, chapterNumber, content).Scan(&existingID).Error
		if strings.TrimSpace(existingID) != "" {
			id = strings.TrimSpace(existingID)
		} else {
			hash := md5.Sum([]byte(fmt.Sprintf("%d|%s", chapterNumber, content)))
			id = fmt.Sprintf("foreshadow_%d_%s", chapterNumber, hex.EncodeToString(hash[:8]))
		}
	}
	record := map[string]any{
		"novel_id":               novelID,
		"foreshadow_id":          id,
		"content":                content,
		"importance":             valueOr(firstPayloadText(row, "importance"), "medium"),
		"status":                 valueOr(firstPayloadText(row, "status"), "PLANTED"),
		"introduced_chapter":     chapterNumber,
		"planned_reveal_chapter": pickCompatInt(firstNonNil(row, "suggestedRevealChapter", "plannedRevealChapter"), 0),
		"updated_at":             time.Now(),
	}
	return h.services.DB.Table("graph_foreshadowing").Clauses(upsertClause([]string{"novel_id", "foreshadow_id"}, record)).Create(record).Error == nil
}

func (h *CompatHandler) saveGraphPlotline(novelID int64, chapterNumber int, row map[string]any) bool {
	if !h.services.Schema.TableExists("graph_plotline") || len(row) == 0 {
		return false
	}
	id := valueOr(firstPayloadText(row, "id", "plotlineId"), fmt.Sprintf("plotline_%d", chapterNumber))
	record := map[string]any{"novel_id": novelID, "plotline_id": id, "name": firstPayloadText(row, "name"), "priority": normalizeStrength(row["priority"], 0.5), "last_touched_chapter": chapterNumber, "updated_at": time.Now()}
	return h.services.DB.Table("graph_plotline").Clauses(upsertClause([]string{"novel_id", "plotline_id"}, record)).Create(record).Error == nil
}

func (h *CompatHandler) saveGraphWorldRule(novelID int64, chapterNumber int, row map[string]any) bool {
	if !h.services.Schema.TableExists("graph_world_rule") || len(row) == 0 {
		return false
	}
	id := valueOr(firstPayloadText(row, "id", "ruleId"), fmt.Sprintf("rule_%d_%x", chapterNumber, time.Now().UnixNano()))
	record := map[string]any{"novel_id": novelID, "rule_id": id, "name": firstPayloadText(row, "name"), "content": firstPayloadText(row, "content"), "constraint_text": firstPayloadText(row, "constraint"), "category": valueOr(firstPayloadText(row, "category"), "general"), "scope": valueOr(firstPayloadText(row, "scope"), "global"), "importance": normalizeStrength(row["importance"], 0.5), "introduced_at": chapterNumber, "updated_at": time.Now()}
	return h.services.DB.Table("graph_world_rule").Clauses(upsertClause([]string{"novel_id", "rule_id"}, record)).Create(record).Error == nil
}

func (h *CompatHandler) saveGraphCausalRelation(novelID int64, row map[string]any) bool {
	if !h.services.Schema.TableExists("graph_event_causal") {
		return false
	}
	from := firstPayloadText(row, "from", "fromEventId")
	to := firstPayloadText(row, "to", "toEventId")
	if from == "" || to == "" {
		return false
	}
	return h.services.DB.Table("graph_event_causal").Create(map[string]any{"novel_id": novelID, "from_event_id": from, "to_event_id": to, "relation_type": valueOr(firstPayloadText(row, "type"), "CAUSES"), "created_at": time.Now()}).Error == nil
}

func (h *CompatHandler) saveGraphNarrativeBeat(novelID int64, chapterNumber int, row map[string]any) bool {
	if !h.services.Schema.TableExists("graph_narrative_beat") || len(row) == 0 {
		return false
	}
	record := map[string]any{"novel_id": novelID, "beat_id": valueOr(firstPayloadText(row, "id"), fmt.Sprintf("beat_%d", chapterNumber)), "chapter_number": chapterNumber, "beat_type": firstPayloadText(row, "beatType", "beat_type"), "focus": firstPayloadText(row, "focus"), "sentiment": firstPayloadText(row, "sentiment"), "tension": normalizeStrength(row["tension"], 0.5), "pace_score": normalizeStrength(firstNonNil(row, "paceScore", "pace_score"), 0.5), "viewpoint": firstPayloadText(row, "viewpoint"), "updated_at": time.Now()}
	return h.services.DB.Table("graph_narrative_beat").Clauses(upsertClause([]string{"novel_id", "chapter_number"}, record)).Create(record).Error == nil
}

func (h *CompatHandler) saveGraphConflictArc(novelID int64, chapterNumber int, row map[string]any) bool {
	if !h.services.Schema.TableExists("graph_conflict_arc") || len(row) == 0 {
		return false
	}
	id := valueOr(firstPayloadText(row, "id"), fmt.Sprintf("conflict_arc_%d_%x", chapterNumber, time.Now().UnixNano()))
	record := map[string]any{"novel_id": novelID, "arc_id": id, "name": firstPayloadText(row, "name"), "stage": firstPayloadText(row, "stage"), "urgency": normalizeStrength(row["urgency"], 0.5), "next_action": firstPayloadText(row, "nextAction", "next_action"), "protagonist": firstPayloadText(row, "protagonist"), "antagonist": firstPayloadText(row, "antagonist"), "trend": firstPayloadText(row, "trend"), "last_updated_chapter": chapterNumber, "updated_at": time.Now()}
	return h.services.DB.Table("graph_conflict_arc").Clauses(upsertClause([]string{"novel_id", "arc_id"}, record)).Create(record).Error == nil
}

func (h *CompatHandler) saveGraphCharacterArc(novelID int64, chapterNumber int, row map[string]any) bool {
	if !h.services.Schema.TableExists("graph_character_arc") || len(row) == 0 {
		return false
	}
	id := valueOr(firstPayloadText(row, "id"), fmt.Sprintf("character_arc_%d_%x", chapterNumber, time.Now().UnixNano()))
	record := map[string]any{"novel_id": novelID, "arc_id": id, "character_name": firstPayloadText(row, "characterName", "character_name"), "arc_name": firstPayloadText(row, "arcName", "arc_name"), "pending_beat": firstPayloadText(row, "pendingBeat", "pending_beat"), "next_goal": firstPayloadText(row, "nextGoal", "next_goal"), "priority": normalizeStrength(row["priority"], 0.5), "progress": pickCompatInt(row["progress"], 0), "total_beats": pickCompatInt(firstNonNil(row, "totalBeats", "total_beats"), 0), "last_updated_chapter": chapterNumber, "updated_at": time.Now()}
	return h.services.DB.Table("graph_character_arc").Clauses(upsertClause([]string{"novel_id", "arc_id"}, record)).Create(record).Error == nil
}

func (h *CompatHandler) saveGraphPerspectiveUsage(novelID int64, chapterNumber int, row map[string]any) {
	if !h.services.Schema.TableExists("graph_perspective_usage") || len(row) == 0 {
		return
	}
	_ = h.services.DB.Table("graph_perspective_usage").Create(map[string]any{"novel_id": novelID, "perspective_id": valueOr(firstPayloadText(row, "id"), fmt.Sprintf("perspective_%d", chapterNumber)), "chapter_number": chapterNumber, "character_name": firstPayloadText(row, "characterName", "character_name"), "mode": valueOr(firstPayloadText(row, "mode"), "第三人称"), "tone": firstPayloadText(row, "tone"), "purpose": firstPayloadText(row, "purpose"), "created_at": time.Now()}).Error
}

func nullableInt(values ...any) any {
	for _, value := range values {
		if num := pickCompatInt(value, 0); num != 0 {
			return num
		}
	}
	return nil
}

func nilIfBlank(value any) any {
	text := strings.TrimSpace(asString(value))
	if text == "" || text == "null" || text == "[]" || text == "{}" {
		return nil
	}
	return value
}

func jsonStringOrNil(value any) any {
	if value == nil {
		return nil
	}
	text := strings.TrimSpace(asString(value))
	if text == "" || text == "null" || text == "[]" || text == "{}" {
		return nil
	}
	return jsonString(value, "[]")
}

func upsertClause(uniqueColumns []string, record map[string]any) clause.OnConflict {
	columns := make([]clause.Column, 0, len(uniqueColumns))
	for _, column := range uniqueColumns {
		columns = append(columns, clause.Column{Name: column})
	}
	assignments := map[string]any{}
	for key, value := range record {
		skip := false
		for _, unique := range uniqueColumns {
			if key == unique {
				skip = true
				break
			}
		}
		if !skip && key != "created_at" && value != nil {
			assignments[key] = value
		}
	}
	return clause.OnConflict{Columns: columns, DoUpdates: clause.Assignments(assignments)}
}

func (h *CompatHandler) shortChapterTable() string {
	if h.services.Schema.TableExists("short_novel_chapters") {
		return "short_novel_chapters"
	}
	return "short_chapters"
}

func (h *CompatHandler) workflowRows(table, foreignKey string, id int64, orderBy string) []map[string]any {
	rows := make([]map[string]any, 0)
	if !h.services.Schema.TableExists(table) {
		return rows
	}
	_ = h.services.DB.Raw(`SELECT * FROM `+table+` WHERE `+foreignKey+` = ? ORDER BY `+orderBy, id).Scan(&rows).Error
	return rows
}

func (h *CompatHandler) aiWorkflowText(c *gin.Context, taskName, modelID, prompt string) string {
	result, err := h.services.AI.Call(c.Request.Context(), middleware.CurrentUserID(c), prompt, modelID, nil, nil, taskName)
	if err != nil || strings.TrimSpace(result.Content) == "" {
		return "生成失败：" + valueOr(result.ErrorMessage, fmt.Sprint(err))
	}
	return result.Content
}

func (h *CompatHandler) aiWorkflowTextCtx(ctx context.Context, userID int64, taskName, modelID, prompt string) string {
	result, err := h.services.AI.Call(ctx, userID, prompt, modelID, nil, nil, taskName)
	if err != nil || strings.TrimSpace(result.Content) == "" {
		return "生成失败：" + valueOr(result.ErrorMessage, fmt.Sprint(err))
	}
	return result.Content
}

func (h *CompatHandler) aiWorkflowJSONCtx(ctx context.Context, userID int64, taskName, modelID, prompt string) map[string]any {
	result, err := h.services.AI.Call(ctx, userID, prompt, modelID, nil, nil, taskName)
	if err != nil {
		return map[string]any{"score": 0, "comments": valueOr(result.ErrorMessage, fmt.Sprint(err)), "suggestions": "AI调用失败，请重试"}
	}
	parsed := parseAIJSONObject(result.Content)
	if len(parsed) == 0 {
		return map[string]any{"score": 7, "comments": summarizeCompatText(result.Content, 500), "suggestions": "", "chapterSummary": summarizeCompatText(result.Content, 300)}
	}
	return parsed
}

func workflowModelID(row map[string]any) string {
	config := parseJSONObject(row["workflow_config"])
	return firstNonBlankString(asString(config["modelId"]), asString(config["model"]), asString(row["model_id"]))
}

func workflowContext(row map[string]any) string {
	keys := []string{"title", "idea", "outline", "story_setting", "script_setting", "mode", "target_words", "chapter_count", "target_seconds", "scene_count", "episode_count"}
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		if value := strings.TrimSpace(asString(row[key])); value != "" {
			parts = append(parts, key+": "+value)
		}
	}
	return strings.Join(parts, "\n")
}

func (h *CompatHandler) insertWorkflowLog(table string, record map[string]any) {
	if !h.services.Schema.TableExists(table) {
		return
	}
	record["created_at"] = time.Now()
	_ = h.services.DB.Table(table).Create(record).Error
}

func (h *CompatHandler) ensureShortWorkflowChapters(novelID int64, chapterCount int, hooks string) {
	table := h.shortChapterTable()
	if !h.services.Schema.TableExists(table) {
		return
	}
	for i := 1; i <= chapterCount; i++ {
		record := map[string]any{
			"novel_id":       novelID,
			"chapter_number": i,
			"title":          fmt.Sprintf("第%d章", i),
			"brief":          hooks,
			"status":         "PENDING",
			"updated_at":     time.Now(),
		}
		_ = h.services.DB.Table(table).Clauses(upsertClause([]string{"novel_id", "chapter_number"}, record)).Create(record).Error
	}
}

func (h *CompatHandler) workflowPreviousContent(table, foreignKey string, ownerID int64, numberColumn string, currentNumber int, analysisColumn string) string {
	rows := make([]map[string]any, 0)
	if !h.services.Schema.TableExists(table) {
		return ""
	}
	_ = h.services.DB.Raw(`SELECT * FROM `+table+` WHERE `+foreignKey+` = ? AND `+numberColumn+` < ? AND status = 'COMPLETED' ORDER BY `+numberColumn+` ASC`, ownerID, currentNumber).Scan(&rows).Error
	if len(rows) == 0 {
		return ""
	}
	var builder strings.Builder
	if len(rows) > 1 {
		builder.WriteString("【前文记忆锚点】\n")
		for _, row := range rows[:len(rows)-1] {
			builder.WriteString(fmt.Sprintf("第%d章 %s：", pickCompatInt(row[numberColumn], 0), firstPayloadText(row, "title")))
			analysis := parseJSONObject(row[analysisColumn])
			summary := firstPayloadText(analysis, "chapterSummary", "episodeSummary", "summary")
			if summary == "" {
				summary = summarizeCompatText(asString(row["content"]), 300)
			}
			builder.WriteString(summary + "\n\n")
		}
	}
	last := rows[len(rows)-1]
	builder.WriteString("【上一章完整内容】\n")
	builder.WriteString(fmt.Sprintf("第%d章 %s\n%s", pickCompatInt(last[numberColumn], 0), firstPayloadText(last, "title"), asString(last["content"])))
	return builder.String()
}

func (h *CompatHandler) workflowBrief(table, foreignKey string, ownerID int64, numberColumn string, number int, fallback string) string {
	row := map[string]any{}
	if h.services.Schema.TableExists(table) {
		_ = h.services.DB.Raw(`SELECT title, brief FROM `+table+` WHERE `+foreignKey+` = ? AND `+numberColumn+` = ? LIMIT 1`, ownerID, number).Scan(&row).Error
	}
	title := firstPayloadText(row, "title")
	brief := firstPayloadText(row, "brief")
	if title != "" || brief != "" {
		return strings.TrimSpace(title + "：" + brief)
	}
	return fallback
}

func nullableString(value string) any {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return value
}

func (h *CompatHandler) updateShortFutureHooks(ctx context.Context, userID, novelID int64, fromChapter, chapterCount int, modelID, guidance string) {
	table := h.shortChapterTable()
	prompt := fmt.Sprintf("请根据调整建议更新短篇小说第%d章到第%d章的标题和剧情核心。只输出JSON数组，每项包含 chapterNumber,title,core。\n\n调整建议：%s", fromChapter, chapterCount, guidance)
	items := parseAIJSONArray(h.aiWorkflowTextCtx(ctx, userID, "short_story_hooks_update", modelID, prompt))
	for _, item := range items {
		row := parseJSONObject(item)
		number := pickCompatInt(row["chapterNumber"], 0)
		if number < fromChapter || number > chapterCount {
			continue
		}
		updates := map[string]any{"updated_at": time.Now()}
		if title := firstPayloadText(row, "title"); title != "" {
			updates["title"] = title
		}
		if core := firstPayloadText(row, "core", "brief"); core != "" {
			updates["brief"] = core
		}
		_ = h.services.DB.Table(table).Where("novel_id = ? AND chapter_number = ? AND status <> 'COMPLETED'", novelID, number).Updates(updates).Error
	}
}

func (h *CompatHandler) ensureVideoWorkflowEpisodes(scriptID int64, episodeCount int, hooks string) {
	if !h.services.Schema.TableExists("video_script_episodes") {
		return
	}
	for i := 1; i <= episodeCount; i++ {
		record := map[string]any{
			"script_id":      scriptID,
			"episode_number": i,
			"title":          fmt.Sprintf("第%d集", i),
			"brief":          hooks,
			"status":         "PENDING",
			"updated_at":     time.Now(),
		}
		_ = h.services.DB.Table("video_script_episodes").Clauses(upsertClause([]string{"script_id", "episode_number"}, record)).Create(record).Error
	}
}

func (h *CompatHandler) updateVideoFutureHooks(ctx context.Context, userID, scriptID int64, fromEpisode, episodeCount int, modelID, guidance string) {
	prompt := fmt.Sprintf("请根据调整建议更新短视频系列第%d集到第%d集的标题、剧情核心和悬念。只输出JSON数组，每项包含 episodeNumber,title,core。\n\n调整建议：%s", fromEpisode, episodeCount, guidance)
	items := parseAIJSONArray(h.aiWorkflowTextCtx(ctx, userID, "video_script_hooks_update", modelID, prompt))
	for _, item := range items {
		row := parseJSONObject(item)
		number := pickCompatInt(firstNonNil(row, "episodeNumber", "chapterNumber"), 0)
		if number < fromEpisode || number > episodeCount {
			continue
		}
		updates := map[string]any{"updated_at": time.Now()}
		if title := firstPayloadText(row, "title"); title != "" {
			updates["title"] = title
		}
		if core := firstPayloadText(row, "core", "brief"); core != "" {
			updates["brief"] = core
		}
		_ = h.services.DB.Table("video_script_episodes").Where("script_id = ? AND episode_number = ? AND status <> 'COMPLETED'", scriptID, number).Updates(updates).Error
	}
}

func buildShortWorkflowSteps(novel map[string]any, chapters []map[string]any, chapterCount int) []gin.H {
	active := asString(novel["active_step"])
	steps := []gin.H{
		workflowStep("STORY_SETTING", "故事设定", active, strings.TrimSpace(asString(novel["story_setting"])) != "", false, nil, "生成世界观/人物/风格等基础设定"),
		workflowStep("OUTLINE", "生成短篇大纲", active, strings.TrimSpace(asString(novel["outline"])) != "", false, nil, "生成完整大纲与章节走向"),
		workflowStep("HOOKS", "生成看点标题+剧情核心", active, len(chapters) > 0 || strings.TrimSpace(asString(novel["hooks_json"])) != "", false, nil, "为每章设计标题与一句话剧情核心"),
		workflowStep("PROLOGUE", "生成导语", active, strings.TrimSpace(asString(novel["prologue"])) != "", false, nil, "生成黄金开头/导语片段"),
	}
	for i := 1; i <= chapterCount; i++ {
		chapter := findWorkflowItem(chapters, "chapter_number", i)
		failed := asString(chapter["status"]) == "FAILED"
		contentReady := strings.TrimSpace(asString(chapter["content"])) != ""
		reviewReady := strings.TrimSpace(asString(chapter["review_result"])) != ""
		analysisReady := strings.TrimSpace(asString(chapter["analysis_result"])) != ""
		committed := asString(chapter["status"]) == "COMPLETED"
		steps = append(steps,
			workflowStep(fmt.Sprintf("CHAPTER_%d_GENERATE", i), fmt.Sprintf("生成第%d章", i), active, contentReady, failed, i, "根据看点核心生成正文"),
			workflowStep(fmt.Sprintf("CHAPTER_%d_REVIEW", i), fmt.Sprintf("审核第%d章", i), active, reviewReady, failed, i, "AI审稿打分，未通过则返工重写"),
			workflowStep(fmt.Sprintf("CHAPTER_%d_ANALYZE", i), "看点分析", active, analysisReady, failed, i, "分析看点/风险，推演后续"),
			workflowStep(fmt.Sprintf("CHAPTER_%d_DECIDE", i), "调整决策", active, analysisReady, failed, i, "判断是否调整大纲或后续标题核心"),
			workflowStep(fmt.Sprintf("CHAPTER_%d_COMMIT", i), "封装入库", active, committed, failed, i, "保存章节，准备进入下一章"),
		)
	}
	return steps
}

func buildVideoWorkflowSteps(script map[string]any, episodes []map[string]any, episodeCount int) []gin.H {
	active := asString(script["active_step"])
	steps := []gin.H{
		workflowStep("STORY_SETTING", "系列设定", active, strings.TrimSpace(asString(script["script_setting"])) != "", false, nil, "生成世界观/人物/风格/连续性规则"),
		workflowStep("OUTLINE", "生成系列大纲", active, strings.TrimSpace(asString(script["outline"])) != "", false, nil, "生成多阶段、多集走向的大纲"),
		workflowStep("HOOKS", "生成每集看点", active, len(episodes) > 0 || strings.TrimSpace(asString(script["hooks_json"])) != "", false, nil, "为每集生成标题+一句话核心+悬念"),
		workflowStep("PROLOGUE", "生成导语", active, strings.TrimSpace(asString(script["prologue"])) != "", false, nil, "生成黄金开头/开场钩子"),
	}
	for i := 1; i <= episodeCount; i++ {
		episode := findWorkflowItem(episodes, "episode_number", i)
		failed := asString(episode["status"]) == "FAILED"
		contentReady := strings.TrimSpace(asString(episode["content"])) != ""
		reviewReady := strings.TrimSpace(asString(episode["review_result"])) != ""
		analysisReady := strings.TrimSpace(asString(episode["analysis_result"])) != ""
		committed := asString(episode["status"]) == "COMPLETED"
		steps = append(steps,
			workflowStep(fmt.Sprintf("EPISODE_%d_GENERATE", i), fmt.Sprintf("生成第%d集", i), active, contentReady, failed, i, "根据看点核心生成本集脚本"),
			workflowStep(fmt.Sprintf("EPISODE_%d_REVIEW", i), fmt.Sprintf("审核第%d集", i), active, reviewReady, failed, i, "AI审稿打分，未通过则返工重写"),
			workflowStep(fmt.Sprintf("EPISODE_%d_ANALYZE", i), "连续性分析", active, analysisReady, failed, i, "分析连续性/风险/后续建议"),
			workflowStep(fmt.Sprintf("EPISODE_%d_DECIDE", i), "调整决策", active, analysisReady, failed, i, "判断是否更新大纲或后续看点"),
			workflowStep(fmt.Sprintf("EPISODE_%d_COMMIT", i), "封装入库", active, committed, failed, i, "保存本集产物，准备进入下一集"),
		)
	}
	return steps
}

func workflowStep(key, label, active string, completed, failed bool, chapter any, description string) gin.H {
	status := "PENDING"
	if active == key {
		status = "RUNNING"
	} else if failed {
		status = "FAILED"
	} else if completed {
		status = "COMPLETED"
	}
	return gin.H{"key": key, "label": label, "status": status, "chapterNumber": chapter, "episodeNumber": chapter, "description": description}
}

func findWorkflowItem(items []map[string]any, key string, value int) map[string]any {
	for _, item := range items {
		if pickCompatInt(item[key], 0) == value {
			return item
		}
	}
	return map[string]any{}
}

func (h *CompatHandler) ensureNovelOwner(c *gin.Context, novelID, userID int64) bool {
	var count int64
	ownerWhere, ownerArgs := h.compatNovelOwnerWhere("", userID)
	if err := h.services.DB.Raw(`
		SELECT COUNT(*)
		FROM novels
		WHERE id = ? AND `+ownerWhere, append([]any{novelID}, ownerArgs...)...).Scan(&count).Error; err != nil {
		response.Error(c, http.StatusInternalServerError, err.Error())
		return false
	}
	if count == 0 {
		response.Error(c, http.StatusForbidden, "无权操作该小说")
		return false
	}
	return true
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
	orderNo := fmt.Sprintf("RC%s%04d", time.Now().Format("20060102150405000"), time.Now().UnixNano()%10000)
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
		_ = tx.Raw(`SELECT COALESCE(balance, 0) FROM user_credits WHERE user_id = ? FOR UPDATE`, userID).Scan(&before).Error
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
			_ = tx.Exec(`
				INSERT INTO credit_transactions (user_id, type, amount, balance_before, balance_after, description, credit_source, created_at)
				VALUES (?, 'RECHARGE', ?, ?, ?, ?, 'PACKAGE', NOW())
			`, userID, credits, before, after, description).Error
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
