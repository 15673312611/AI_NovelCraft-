package service

import (
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	mathrand "math/rand"
	"net"
	"net/http"
	"net/smtp"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"novel-backend-go/internal/http/middleware"
	"novel-backend-go/internal/model"
	"novel-backend-go/internal/store"
)

const (
	captchaTokenExpire  = 5 * time.Minute
	captchaVerifiedTTL  = 2 * time.Minute
	captchaMaxPerMinute = 30
	wechatStateTTL      = 10 * time.Minute
)

type ExternalAuthService struct {
	db           *gorm.DB
	schema       *store.SchemaInspector
	auth         *AuthService
	captchas     map[string]*captchaTokenInfo
	ipHits       map[string][]time.Time
	wechatStates map[string]time.Time
	mu           sync.Mutex
	client       *http.Client
}

type captchaTokenInfo struct {
	ExpiresAt time.Time
	Verified  bool
	IP        string
}

func NewExternalAuthService(db *gorm.DB, schema *store.SchemaInspector, auth *AuthService) *ExternalAuthService {
	return &ExternalAuthService{
		db:           db,
		schema:       schema,
		auth:         auth,
		captchas:     map[string]*captchaTokenInfo{},
		ipHits:       map[string][]time.Time{},
		wechatStates: map[string]time.Time{},
		client:       &http.Client{Timeout: 20 * time.Second},
	}
}

func (s *ExternalAuthService) GenerateCaptchaToken(ip string) (map[string]any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cleanCaptchaLocked()
	now := time.Now()
	hits := s.ipHits[ip]
	filtered := make([]time.Time, 0, len(hits)+1)
	for _, hit := range hits {
		if now.Sub(hit) <= time.Minute {
			filtered = append(filtered, hit)
		}
	}
	if len(filtered) >= captchaMaxPerMinute {
		return nil, errors.New("请求太频繁，请稍后再试")
	}
	filtered = append(filtered, now)
	s.ipHits[ip] = filtered
	token, err := randomToken(32)
	if err != nil {
		return nil, err
	}
	s.captchas[token] = &captchaTokenInfo{ExpiresAt: now.Add(captchaTokenExpire), IP: ip}
	return map[string]any{"token": token}, nil
}

func (s *ExternalAuthService) VerifyCaptcha(token, ip string, mouseTrack []map[string]any, clickTime int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	info := s.captchas[token]
	if info == nil || time.Now().After(info.ExpiresAt) || info.Verified || info.IP != ip {
		delete(s.captchas, token)
		return false
	}
	if !analyzeHumanBehavior(mouseTrack, clickTime) {
		delete(s.captchas, token)
		return false
	}
	info.Verified = true
	info.ExpiresAt = time.Now().Add(captchaVerifiedTTL)
	return true
}

func (s *ExternalAuthService) SendEmailCode(email, codeType, captchaToken string, ip, userAgent string) (err error) {
	email = strings.TrimSpace(email)
	codeType = strings.ToUpper(strings.TrimSpace(valueOrDefault(codeType, "REGISTER")))
	if codeType == "" {
		codeType = "REGISTER"
	}
	defer func() {
		s.recordEmailVerificationLog(email, codeType, ip, userAgent, err)
	}()

	if email == "" {
		return errors.New("请输入邮箱地址")
	}
	if strings.EqualFold(codeType, "REGISTER") {
		normalizedEmail, validationErr := validateRegistrationEmail(email)
		if validationErr != nil {
			return validationErr
		}
		email = normalizedEmail
	}
	if !s.consumeCaptcha(strings.TrimSpace(captchaToken), ip) {
		return errors.New("请先完成人机验证")
	}
	if strings.EqualFold(codeType, "REGISTER") {
		if !configBool(s.SystemConfig("registration_enabled", "true"), true) {
			return errors.New("注册功能暂未开放")
		}
	} else if !strings.EqualFold(s.SystemConfig("email_login_enabled", "false"), "true") {
		return errors.New("邮箱验证码登录未启用")
	}
	if !strings.EqualFold(codeType, "REGISTER") {
		normalizedEmail, validationErr := normalizeEmailAddress(email)
		if validationErr != nil {
			return validationErr
		}
		email = normalizedEmail
	} else if err := s.checkRegistrationEmailSendRateLimit(ip); err != nil {
		return err
	}
	var recent int64
	_ = s.db.Raw(`SELECT COUNT(*) FROM verification_codes WHERE email = ? AND created_at > ?`, email, time.Now().Add(-30*time.Second)).Scan(&recent).Error
	if recent > 0 {
		return errors.New("发送太频繁，请30秒后再试")
	}
	var hourly int64
	_ = s.db.Raw(`SELECT COUNT(*) FROM verification_codes WHERE email = ? AND created_at > ?`, email, time.Now().Add(-time.Hour)).Scan(&hourly).Error
	if hourly >= 10 {
		return errors.New("发送次数过多，请1小时后再试")
	}
	code := fmt.Sprintf("%06d", 100000+mathrand.Intn(900000))
	expireMinutes, _ := strconv.Atoi(s.SystemConfig("email_code_expire_minutes", "5"))
	if expireMinutes <= 0 {
		expireMinutes = 5
	}
	if err := s.db.Table("verification_codes").Create(map[string]any{
		"email":      email,
		"code":       code,
		"type":       codeType,
		"used":       false,
		"expires_at": time.Now().Add(time.Duration(expireMinutes) * time.Minute),
		"created_at": time.Now(),
	}).Error; err != nil {
		return err
	}
	return s.sendSMTP(email, code, expireMinutes)
}

func (s *ExternalAuthService) recordEmailVerificationLog(email, codeType, ip, userAgent string, sendErr error) {
	// Successful registration sends are needed for the hourly IP rate limit.
	if sendErr == nil && !strings.EqualFold(codeType, "REGISTER") {
		return
	}
	if !s.schema.TableExists("email_verification_logs") {
		return
	}
	errorMessage := ""
	if sendErr != nil {
		errorMessage = SanitizeErrorLog(sendErr.Error(), 255)
	}
	_ = s.db.Table("email_verification_logs").Create(map[string]any{
		"email":         truncateAuthLogValue(email, 191),
		"code_type":     truncateAuthLogValue(valueOrDefault(codeType, "REGISTER"), 32),
		"ip":            truncateAuthLogValue(valueOrDefault(ip, "-"), 64),
		"user_agent":    truncateAuthLogValue(userAgent, 512),
		"success":       sendErr == nil,
		"error_message": truncateAuthLogValue(errorMessage, 255),
		"created_at":    time.Now(),
	}).Error
}

func (s *ExternalAuthService) EmailLogin(email, code, inviteCode string) (*model.AuthResponse, error) {
	if !strings.EqualFold(s.SystemConfig("email_login_enabled", "false"), "true") {
		return nil, errors.New("邮箱验证码登录未启用")
	}
	normalizedEmail, err := normalizeEmailAddress(email)
	if err != nil {
		return nil, err
	}
	email = normalizedEmail
	var row struct {
		ID int64
	}
	if err := s.db.Raw(`
		SELECT id FROM verification_codes
		WHERE email = ? AND code = ? AND type = 'LOGIN' AND used = 0 AND expires_at > NOW()
		ORDER BY id DESC LIMIT 1
	`, email, code).Scan(&row).Error; err != nil {
		return nil, err
	}
	if row.ID == 0 {
		return nil, errors.New("验证码无效或已过期")
	}
	// 先查后改在并发下可被重放，原子判定以这条 UPDATE 为准。
	result := s.db.Exec(`UPDATE verification_codes SET used = 1 WHERE id = ? AND used = 0`, row.ID)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, errors.New("验证码无效或已使用")
	}
	user, err := s.findOrCreateEmailUser(email, inviteCode)
	if err != nil {
		return nil, err
	}
	return s.authResponse(user)
}

func (s *ExternalAuthService) WechatConfig() map[string]any {
	enabled := strings.EqualFold(s.SystemConfig("wechat_mp_enabled", "false"), "true")
	result := map[string]any{
		"mpEnabled":   enabled,
		"enabled":     enabled,
		"redirectUri": s.SystemConfig("wechat_redirect_uri", ""),
	}
	if enabled {
		result["mpAppId"] = s.SystemConfig("wechat_mp_app_id", "")
		result["appId"] = s.SystemConfig("wechat_mp_app_id", "")
	}
	return result
}

func (s *ExternalAuthService) WechatAuthURL(authType, state string) (string, error) {
	if !strings.EqualFold(s.SystemConfig("wechat_mp_enabled", "false"), "true") {
		return "", errors.New("微信登录未启用")
	}
	appID := s.SystemConfig("wechat_mp_app_id", "")
	redirectURI := s.SystemConfig("wechat_redirect_uri", "")
	if appID == "" {
		return "", errors.New("微信AppID未配置")
	}
	if redirectURI == "" {
		return "", errors.New("微信回调地址未配置")
	}
	if state == "" {
		token, _ := randomToken(16)
		state = token
	}
	// Register the state so WechatLogin can verify it was issued by this
	// server (and consumed at most once), preventing login CSRF.
	s.registerWechatState(state)
	values := url.Values{}
	values.Set("appid", appID)
	values.Set("redirect_uri", redirectURI)
	values.Set("response_type", "code")
	values.Set("scope", "snsapi_userinfo")
	values.Set("state", state)
	return "https://open.weixin.qq.com/connect/oauth2/authorize?" + values.Encode() + "#wechat_redirect", nil
}

func (s *ExternalAuthService) WechatLogin(authType, code, state, inviteCode string) (*model.AuthResponse, error) {
	if !strings.EqualFold(s.SystemConfig("wechat_mp_enabled", "false"), "true") {
		return nil, errors.New("微信登录未启用")
	}
	if strings.TrimSpace(code) == "" {
		return nil, errors.New("微信授权code不能为空")
	}
	if !s.consumeWechatState(strings.TrimSpace(state)) {
		return nil, errors.New("微信登录state无效或已过期，请重新发起登录")
	}
	token, err := s.wechatAccessToken(code)
	if err != nil {
		return nil, err
	}
	userInfo, err := s.wechatUserInfo(token.AccessToken, token.OpenID)
	if err != nil {
		return nil, err
	}
	if userInfo.OpenID == "" {
		userInfo.OpenID = token.OpenID
	}
	if userInfo.UnionID == "" {
		userInfo.UnionID = token.UnionID
	}
	user, err := s.findOrCreateWechatUser(userInfo, inviteCode)
	if err != nil {
		return nil, err
	}
	return s.authResponse(user)
}

func (s *ExternalAuthService) SystemConfig(key, fallback string) string {
	if !s.schema.TableExists("system_ai_config") {
		return fallback
	}
	var value string
	_ = s.db.Raw(`SELECT COALESCE(config_value, '') FROM system_ai_config WHERE config_key = ? LIMIT 1`, key).Scan(&value).Error
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

func (s *ExternalAuthService) consumeCaptcha(token, ip string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	info := s.captchas[token]
	delete(s.captchas, token)
	return info != nil && info.Verified && time.Now().Before(info.ExpiresAt) && info.IP == ip
}

func (s *ExternalAuthService) registerWechatState(state string) {
	if strings.TrimSpace(state) == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cleanWechatStatesLocked()
	s.wechatStates[state] = time.Now().Add(wechatStateTTL)
}

func (s *ExternalAuthService) consumeWechatState(state string) bool {
	if state == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	deadline, ok := s.wechatStates[state]
	delete(s.wechatStates, state)
	return ok && time.Now().Before(deadline)
}

func (s *ExternalAuthService) cleanWechatStatesLocked() {
	now := time.Now()
	for state, deadline := range s.wechatStates {
		if now.After(deadline) {
			delete(s.wechatStates, state)
		}
	}
}

func (s *ExternalAuthService) cleanCaptchaLocked() {
	now := time.Now()
	for token, info := range s.captchas {
		if now.After(info.ExpiresAt) {
			delete(s.captchas, token)
		}
	}
	for ip, hits := range s.ipHits {
		filtered := hits[:0]
		for _, hit := range hits {
			if now.Sub(hit) <= time.Hour {
				filtered = append(filtered, hit)
			}
		}
		if len(filtered) == 0 {
			delete(s.ipHits, ip)
		} else {
			s.ipHits[ip] = filtered
		}
	}
}

func (s *ExternalAuthService) sendSMTP(toEmail, code string, expireMinutes int) error {
	host := strings.TrimSpace(s.SystemConfig("email_smtp_host", ""))
	port := strings.TrimSpace(s.SystemConfig("email_smtp_port", "465"))
	username := strings.TrimSpace(s.SystemConfig("email_smtp_username", ""))
	password := strings.TrimSpace(s.SystemConfig("email_smtp_password", ""))
	fromName := valueOrDefault(s.SystemConfig("email_from_name", ""), "妙笔写作")
	if host == "" {
		return errors.New("邮箱SMTP服务器未配置")
	}
	if username == "" {
		return errors.New("邮箱账号未配置")
	}
	if password == "" {
		return errors.New("邮箱授权码未配置")
	}
	addr := net.JoinHostPort(host, port)
	subject := "【" + fromName + "】登录验证码"
	body := buildVerificationEmailContent(code, fromName, expireMinutes)
	message := buildMIMEMessage(username, fromName, toEmail, subject, body)
	useSSL := strings.EqualFold(s.SystemConfig("email_smtp_ssl", "false"), "true") || port == "465" || port == "994"
	if useSSL {
		// 校验SMTP服务器证书；自签证书部署可通过
		// email_smtp_tls_skip_verify 配置回退旧行为。
		skipVerify := strings.EqualFold(s.SystemConfig("email_smtp_tls_skip_verify", "false"), "true")
		conn, err := tls.Dial("tcp", addr, &tls.Config{ServerName: host, InsecureSkipVerify: skipVerify})
		if err != nil {
			return fmt.Errorf("邮件发送失败: %w", err)
		}
		defer conn.Close()
		client, err := smtp.NewClient(conn, host)
		if err != nil {
			return err
		}
		defer client.Quit()
		auth := smtp.PlainAuth("", username, password, host)
		if err := client.Auth(auth); err != nil {
			return err
		}
		return smtpSend(client, username, toEmail, []byte(message))
	}
	auth := smtp.PlainAuth("", username, password, host)
	return smtp.SendMail(addr, auth, username, []string{toEmail}, []byte(message))
}

func (s *ExternalAuthService) findOrCreateEmailUser(email, inviteCode string) (model.User, error) {
	var user model.User
	normalizedEmail, err := normalizeEmailAddress(email)
	if err != nil {
		return user, err
	}
	email = normalizedEmail
	if err := s.db.Table("users").Where("email = ?", email).First(&user).Error; err == nil {
		return user, nil
	}
	if email, err = validateRegistrationEmail(email); err != nil {
		return user, err
	}
	username := "user_" + shortRandomID()
	user = model.User{
		Username:      username,
		Email:         email,
		Password:      "",
		Nickname:      maskEmail(email),
		Status:        "ACTIVE",
		Role:          "USER",
		EmailVerified: true,
		LoginType:     "EMAIL",
	}
	if err := s.db.Table("users").Omit("WechatOpenid").Create(&user).Error; err != nil {
		return user, err
	}
	s.initUserCredits(user.ID)
	s.bindInviteForNewUser(user.ID, email, inviteCode)
	return user, nil
}

func (s *ExternalAuthService) findOrCreateWechatUser(info wechatUserInfo, inviteCode string) (model.User, error) {
	var user model.User
	if strings.TrimSpace(info.OpenID) == "" {
		return user, errors.New("微信OpenID为空")
	}
	if err := s.db.Table("users").Where("wechat_openid = ?", info.OpenID).First(&user).Error; err == nil {
		updates := map[string]any{"updated_at": time.Now()}
		if strings.TrimSpace(info.Nickname) != "" {
			updates["nickname"] = info.Nickname
		}
		if strings.TrimSpace(info.HeadImgURL) != "" {
			updates["avatar_url"] = info.HeadImgURL
		}
		_ = s.db.Table("users").Where("id = ?", user.ID).Updates(updates).Error
		_ = s.db.Table("users").Where("id = ?", user.ID).First(&user).Error
		return user, nil
	}
	if !configBool(s.SystemConfig("registration_enabled", "true"), true) {
		return user, errors.New("注册功能暂未开放")
	}
	username := "wx_" + shortRandomID()
	nickname := valueOrDefault(info.Nickname, "微信用户")
	user = model.User{
		Username:      username,
		Email:         "wx_" + info.OpenID + "@wechat.placeholder",
		Password:      "",
		Nickname:      nickname,
		AvatarURL:     info.HeadImgURL,
		Status:        "ACTIVE",
		Role:          "USER",
		EmailVerified: false,
		WechatOpenid:  info.OpenID,
		LoginType:     "WECHAT",
	}
	if err := s.db.Table("users").Create(&user).Error; err != nil {
		return user, err
	}
	updates := map[string]any{"wechat_openid": info.OpenID, "wechat_unionid": info.UnionID, "login_type": "WECHAT"}
	_ = s.db.Table("users").Where("id = ?", user.ID).Updates(updates).Error
	s.initUserCredits(user.ID)
	s.bindInviteForNewUser(user.ID, user.Email, inviteCode)
	return user, nil
}

// bindInviteForNewUser 在邮箱验证码登录/微信登录首次建号后绑定邀请关系（独立事务，失败不阻断登录）。
func (s *ExternalAuthService) bindInviteForNewUser(userID int64, email, inviteCode string) {
	if strings.TrimSpace(inviteCode) == "" {
		return
	}
	invite := NewInviteService(s.db, s.schema)
	err := s.db.Transaction(func(tx *gorm.DB) error {
		return invite.BindInvite(tx, userID, email, inviteCode, InviteIdentity{})
	})
	if err != nil {
		log.Printf("bind invite for new user %d: %v", userID, err)
	}
}

func (s *ExternalAuthService) authResponse(user model.User) (*model.AuthResponse, error) {
	now := time.Now()
	_ = s.db.Table("users").Where("id = ?", user.ID).Updates(map[string]any{"last_login_at": now, "updated_at": now}).Error
	user.LastLoginAt = &now
	token, err := middleware.GenerateToken(user.Username, user.ID, s.auth.cfg.JWT.ExpirationHours)
	if err != nil {
		return nil, err
	}
	return &model.AuthResponse{User: model.ToSafeUser(user), Token: token, TokenType: "Bearer"}, nil
}

func (s *ExternalAuthService) initUserCredits(userID int64) {
	gift := safeInitialGiftCredits(s.SystemConfig("new_user_gift_credits", "100"), 100)
	record := map[string]any{
		"user_id":         userID,
		"balance":         gift,
		"total_gifted":    gift,
		"total_recharged": 0,
		"total_consumed":  0,
		"frozen_amount":   0,
		"created_at":      time.Now(),
		"updated_at":      time.Now(),
	}
	for key := range record {
		if !s.schema.ColumnExists("user_credits", key) {
			delete(record, key)
		}
	}
	_ = s.db.Table("user_credits").Clauses(clause.OnConflict{DoNothing: true}).Create(record).Error
}

type wechatAccessToken struct {
	AccessToken  string `json:"access_token"`
	ExpiresIn    int    `json:"expires_in"`
	RefreshToken string `json:"refresh_token"`
	OpenID       string `json:"openid"`
	Scope        string `json:"scope"`
	UnionID      string `json:"unionid"`
	ErrCode      int    `json:"errcode"`
	ErrMsg       string `json:"errmsg"`
}

type wechatUserInfo struct {
	OpenID     string   `json:"openid"`
	UnionID    string   `json:"unionid"`
	Nickname   string   `json:"nickname"`
	Sex        int      `json:"sex"`
	Province   string   `json:"province"`
	City       string   `json:"city"`
	Country    string   `json:"country"`
	HeadImgURL string   `json:"headimgurl"`
	Privilege  []string `json:"privilege"`
	ErrCode    int      `json:"errcode"`
	ErrMsg     string   `json:"errmsg"`
}

func (s *ExternalAuthService) wechatAccessToken(code string) (wechatAccessToken, error) {
	values := url.Values{}
	values.Set("appid", s.SystemConfig("wechat_mp_app_id", ""))
	values.Set("secret", s.SystemConfig("wechat_mp_app_secret", ""))
	values.Set("code", code)
	values.Set("grant_type", "authorization_code")
	resp, err := s.client.Get("https://api.weixin.qq.com/sns/oauth2/access_token?" + values.Encode())
	if err != nil {
		return wechatAccessToken{}, fmt.Errorf("获取微信access_token失败: %w", err)
	}
	defer resp.Body.Close()
	var token wechatAccessToken
	if err := json.NewDecoder(resp.Body).Decode(&token); err != nil {
		return token, err
	}
	if token.ErrCode != 0 {
		return token, errors.New("微信授权失败: " + token.ErrMsg)
	}
	return token, nil
}

func (s *ExternalAuthService) wechatUserInfo(accessToken, openID string) (wechatUserInfo, error) {
	values := url.Values{}
	values.Set("access_token", accessToken)
	values.Set("openid", openID)
	values.Set("lang", "zh_CN")
	resp, err := s.client.Get("https://api.weixin.qq.com/sns/userinfo?" + values.Encode())
	if err != nil {
		return wechatUserInfo{}, fmt.Errorf("获取微信用户信息失败: %w", err)
	}
	defer resp.Body.Close()
	var info wechatUserInfo
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
		return info, err
	}
	if info.ErrCode != 0 {
		return info, errors.New("获取微信用户信息失败: " + info.ErrMsg)
	}
	return info, nil
}

func analyzeHumanBehavior(track []map[string]any, clickTime int64) bool {
	if clickTime < 500 || len(track) < 3 {
		return false
	}
	hasMovement := false
	lastX, lastY := math.NaN(), math.NaN()
	for _, point := range track {
		x := anyFloat(point["x"])
		y := anyFloat(point["y"])
		if !math.IsNaN(lastX) {
			if math.Abs(x-lastX) > 1 || math.Abs(y-lastY) > 1 {
				hasMovement = true
			}
		}
		lastX, lastY = x, y
	}
	firstTime := anyInt64(track[0]["t"])
	lastTime := anyInt64(track[len(track)-1]["t"])
	return hasMovement && lastTime-firstTime >= 100
}

func randomToken(length int) (string, error) {
	data := make([]byte, length)
	if _, err := rand.Read(data); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(data), nil
}

func truncateAuthLogValue(value string, limit int) string {
	value = strings.TrimSpace(value)
	if limit <= 0 {
		return value
	}
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit])
}

func shortRandomID() string {
	token, err := randomToken(6)
	if err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	if len(token) > 8 {
		return token[:8]
	}
	return token
}

func maskEmail(email string) string {
	at := strings.Index(email, "@")
	if at <= 2 {
		return email[:1] + "***" + email[at:]
	}
	return email[:2] + "***" + email[at:]
}

func buildVerificationEmailContent(code, appName string, expireMinutes int) string {
	return "<!DOCTYPE html><html><head><meta charset='UTF-8'></head><body style='font-family: Arial, sans-serif; max-width: 600px; margin: 0 auto; padding: 20px;'>" +
		"<div style='background: linear-gradient(135deg, #667eea 0%, #764ba2 100%); padding: 30px; border-radius: 10px 10px 0 0;'>" +
		"<h1 style='color: white; margin: 0; text-align: center;'>" + appName + "</h1></div>" +
		"<div style='background: #f9f9f9; padding: 30px; border-radius: 0 0 10px 10px;'>" +
		"<p style='font-size: 16px; color: #333;'>您好！</p><p style='font-size: 16px; color: #333;'>您正在进行登录验证，验证码为：</p>" +
		"<div style='background: #fff; border: 2px dashed #667eea; padding: 20px; text-align: center; margin: 20px 0; border-radius: 8px;'>" +
		"<span style='font-size: 32px; font-weight: bold; color: #667eea; letter-spacing: 8px;'>" + code + "</span></div>" +
		"<p style='font-size: 14px; color: #666;'>验证码有效期为 <strong>" + strconv.Itoa(expireMinutes) + " 分钟</strong>，请尽快使用。</p>" +
		"<p style='font-size: 14px; color: #999;'>如果这不是您本人的操作，请忽略此邮件。</p></div></body></html>"
}

func buildMIMEMessage(fromEmail, fromName, to, subject, html string) string {
	encodedSubject := "=?UTF-8?B?" + base64.StdEncoding.EncodeToString([]byte(subject)) + "?="
	encodedFrom := "=?UTF-8?B?" + base64.StdEncoding.EncodeToString([]byte(fromName)) + "?= <" + fromEmail + ">"
	// SMTP limits each physical DATA line to 998 octets. The previous raw HTML
	// body was emitted as one long line and was rejected by stricter servers.
	// Base64 keeps the HTML/UTF-8 content intact while the 76-character MIME
	// wrapping guarantees compliant physical line lengths.
	encodedBody := wrapMIMEBase64([]byte(html), 76)
	return strings.Join([]string{
		"From: " + encodedFrom,
		"To: " + to,
		"Subject: " + encodedSubject,
		"MIME-Version: 1.0",
		"Content-Type: text/html; charset=UTF-8",
		"Content-Transfer-Encoding: base64",
		"",
		encodedBody,
	}, "\r\n")
}

func wrapMIMEBase64(content []byte, width int) string {
	if width <= 0 {
		width = 76
	}
	encoded := base64.StdEncoding.EncodeToString(content)
	if encoded == "" {
		return ""
	}
	lines := make([]string, 0, (len(encoded)+width-1)/width)
	for start := 0; start < len(encoded); start += width {
		end := start + width
		if end > len(encoded) {
			end = len(encoded)
		}
		lines = append(lines, encoded[start:end])
	}
	return strings.Join(lines, "\r\n")
}

func smtpSend(client *smtp.Client, from, to string, message []byte) error {
	if err := client.Mail(from); err != nil {
		return err
	}
	if err := client.Rcpt(to); err != nil {
		return err
	}
	writer, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := writer.Write(message); err != nil {
		_ = writer.Close()
		return err
	}
	return writer.Close()
}

func anyFloat(value any) float64 {
	switch v := value.(type) {
	case float64:
		return v
	case float32:
		return float64(v)
	case int:
		return float64(v)
	case int64:
		return float64(v)
	default:
		return 0
	}
}

func anyInt64(value any) int64 {
	switch v := value.(type) {
	case int64:
		return v
	case int:
		return int64(v)
	case float64:
		return int64(v)
	default:
		return 0
	}
}
