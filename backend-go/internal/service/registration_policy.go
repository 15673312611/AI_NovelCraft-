package service

import (
	"errors"
	"regexp"
	"strings"
	"time"
)

const registrationEmailPolicyMessage = "注册仅支持QQ、163、126、139、189、沃邮箱等常用国内邮箱，不支持海外邮箱"

var registrationEmailPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._%+\-]*@[a-zA-Z0-9](?:[a-zA-Z0-9\-]{0,61}[a-zA-Z0-9])?(?:\.[a-zA-Z0-9](?:[a-zA-Z0-9\-]{0,61}[a-zA-Z0-9])?)+$`)

var allowedRegistrationEmailDomains = map[string]struct{}{
	"qq.com":      {},
	"foxmail.com": {},
	"vip.qq.com":  {},
	"163.com":     {},
	"126.com":     {},
	"yeah.net":    {},
	"vip.163.com": {},
	"sina.com":    {},
	"sina.cn":     {},
	"sohu.com":    {},
	"139.com":     {},
	"189.cn":      {},
	"wo.cn":       {},
	"21cn.com":    {},
	"aliyun.com":  {},
	"tom.com":     {},
	"eyou.com":    {},
	"263.net":     {},
	"china.com":   {},
}

const (
	registrationAttemptsPerIPPerHour  = 10
	registrationCodesPerIPPerHour     = 5
	registrationsPerIPPerDay          = 3
	registrationsPerBrowserPerDay     = 2
	registrationsPerFingerprintPerDay = 2
)

// RegistrationContext contains request-side identity hints used only for
// registration abuse prevention. They are signals, not authentication data.
type RegistrationContext struct {
	IP              string
	BrowserID       string
	FingerprintHash string
}

func normalizeEmailAddress(email string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || !registrationEmailPattern.MatchString(email) {
		return "", errors.New("邮箱格式不正确")
	}
	return email, nil
}

func validateRegistrationEmail(email string) (string, error) {
	normalized, err := normalizeEmailAddress(email)
	if err != nil {
		return "", err
	}
	at := strings.LastIndexByte(normalized, '@')
	domain := normalized[at+1:]
	if _, ok := allowedRegistrationEmailDomains[domain]; !ok {
		return "", errors.New(registrationEmailPolicyMessage)
	}
	return normalized, nil
}

func (s *AuthService) checkRegistrationRateLimit(context RegistrationContext) error {
	if s == nil || s.db == nil || s.schema == nil {
		return nil
	}

	context.IP = normalizePolicyValue(context.IP, 64)
	context.BrowserID = normalizePolicyValue(context.BrowserID, 128)
	context.FingerprintHash = normalizePolicyValue(context.FingerprintHash, 128)
	now := time.Now()

	if context.IP != "" {
		if count, ok := s.countSecurityRequests("ip", context.IP, now.Add(-time.Hour)); ok && count >= registrationAttemptsPerIPPerHour {
			return errors.New("注册请求过于频繁，请稍后再试")
		}
		if count, ok := s.countRegistrationActivity("ip_address", context.IP, now.Add(-24*time.Hour)); ok && count >= registrationsPerIPPerDay {
			return errors.New("当前网络注册次数已达上限，请24小时后再试")
		}
	}
	if context.BrowserID != "" {
		if count, ok := s.countRegistrationActivity("browser_id", context.BrowserID, now.Add(-24*time.Hour)); ok && count >= registrationsPerBrowserPerDay {
			return errors.New("该设备注册次数已达上限，请24小时后再试")
		}
	}
	if context.FingerprintHash != "" {
		if count, ok := s.countRegistrationActivity("fingerprint_hash", context.FingerprintHash, now.Add(-24*time.Hour)); ok && count >= registrationsPerFingerprintPerDay {
			return errors.New("该设备注册次数已达上限，请24小时后再试")
		}
	}
	return nil
}

func (s *AuthService) countRegistrationActivity(column, value string, since time.Time) (int64, bool) {
	if value == "" || !s.schema.TableExists("user_auth_activity_logs") {
		return 0, false
	}
	var count int64
	err := s.db.Raw(`
		SELECT COUNT(*)
		FROM user_auth_activity_logs
		WHERE event_type = 'REGISTER' AND `+column+` = ? AND created_at > ?
	`, value, since).Scan(&count).Error
	return count, err == nil
}

func (s *AuthService) countSecurityRequests(column, value string, since time.Time) (int64, bool) {
	if value == "" || !s.schema.TableExists("security_request_logs") {
		return 0, false
	}
	var count int64
	err := s.db.Raw(`
		SELECT COUNT(*)
		FROM security_request_logs
		WHERE path LIKE '%/auth/register' AND `+column+` = ? AND created_at > ?
	`, value, since).Scan(&count).Error
	return count, err == nil
}

func normalizePolicyValue(value string, limit int) string {
	value = strings.TrimSpace(value)
	if limit <= 0 {
		return value
	}
	runes := []rune(value)
	if len(runes) > limit {
		return string(runes[:limit])
	}
	return value
}

func (s *ExternalAuthService) checkRegistrationEmailSendRateLimit(ip string) error {
	ip = normalizePolicyValue(ip, 64)
	if ip == "" || s == nil || s.db == nil || s.schema == nil || !s.schema.TableExists("email_verification_logs") {
		return nil
	}
	var count int64
	err := s.db.Raw(`
		SELECT COUNT(*)
		FROM email_verification_logs
		WHERE code_type = 'REGISTER' AND ip = ? AND created_at > ?
	`, ip, time.Now().Add(-time.Hour)).Scan(&count).Error
	if err != nil {
		return nil
	}
	if count >= registrationCodesPerIPPerHour {
		return errors.New("验证码发送过于频繁，请1小时后再试")
	}
	return nil
}
