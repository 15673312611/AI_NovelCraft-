package service

import (
	"errors"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"novel-backend-go/internal/config"
	"novel-backend-go/internal/http/middleware"
	"novel-backend-go/internal/model"
	"novel-backend-go/internal/store"
)

type AuthService struct {
	db     *gorm.DB
	schema *store.SchemaInspector
	cfg    *config.Config
	invite *InviteService
}

type LoginInput struct {
	UsernameOrEmail string `json:"usernameOrEmail"`
	Password        string `json:"password"`
}

type RegisterInput struct {
	Username   string `json:"username"`
	Email      string `json:"email"`
	Code       string `json:"code"`
	Password   string `json:"password"`
	InviteCode string `json:"inviteCode"`
}

type ChangePasswordInput struct {
	OldPassword string `json:"oldPassword"`
	NewPassword string `json:"newPassword"`
}

func NewAuthService(db *gorm.DB, schema *store.SchemaInspector, cfg *config.Config) *AuthService {
	return &AuthService{db: db, schema: schema, cfg: cfg, invite: NewInviteService(db, schema)}
}

func (s *AuthService) Login(input LoginInput) (*model.AuthResponse, error) {
	var user model.User
	identifier := strings.TrimSpace(input.UsernameOrEmail)
	if identifier == "" || input.Password == "" {
		return nil, errors.New("用户名和密码不能为空")
	}

	err := s.db.Where("username = ? OR email = ?", identifier, identifier).First(&user).Error
	if err != nil {
		return nil, errors.New("用户名或密码错误")
	}
	if bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(input.Password)) != nil {
		return nil, errors.New("用户名或密码错误")
	}
	if strings.EqualFold(user.Status, "BANNED") || strings.EqualFold(user.Status, "SUSPENDED") {
		return nil, errors.New("账号已被禁用")
	}

	now := time.Now()
	_ = s.db.Table("users").Where("id = ?", user.ID).Updates(map[string]any{
		"last_login_at": now,
		"updated_at":    now,
	}).Error
	user.LastLoginAt = &now

	token, err := middleware.GenerateToken(user.Username, user.ID, s.cfg.JWT.ExpirationHours)
	if err != nil {
		return nil, err
	}

	return &model.AuthResponse{
		User:      model.ToSafeUser(user),
		Token:     token,
		TokenType: "Bearer",
	}, nil
}

func (s *AuthService) Register(input RegisterInput, context RegistrationContext) (*model.AuthResponse, error) {
	if !s.registrationEnabled() {
		return nil, errors.New("注册功能暂未开放")
	}
	if strings.TrimSpace(input.Username) == "" || strings.TrimSpace(input.Email) == "" || input.Password == "" {
		return nil, errors.New("用户名、邮箱和密码不能为空")
	}
	normalizedEmail, err := validateRegistrationEmail(input.Email)
	if err != nil {
		return nil, err
	}
	input.Username = strings.TrimSpace(input.Username)
	input.Email = normalizedEmail
	if err := s.checkRegistrationRateLimit(context); err != nil {
		return nil, err
	}

	var user model.User
	err = s.db.Transaction(func(tx *gorm.DB) error {
		codeID, err := s.validRegisterCode(tx, input.Email, input.Code)
		if err != nil {
			return err
		}
		if err := tx.Exec(`UPDATE verification_codes SET used = 1 WHERE id = ?`, codeID).Error; err != nil {
			return err
		}

		var usernameCount int64
		if err := tx.Table("users").Where("username = ?", input.Username).Count(&usernameCount).Error; err != nil {
			return err
		}
		if usernameCount > 0 {
			return errors.New("用户名已存在")
		}
		var emailCount int64
		if err := tx.Table("users").Where("email = ?", input.Email).Count(&emailCount).Error; err != nil {
			return err
		}
		if emailCount > 0 {
			return errors.New("邮箱已存在")
		}

		hashedPassword, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
		if err != nil {
			return err
		}
		now := time.Now()
		user = model.User{
			Username:      input.Username,
			Email:         input.Email,
			Password:      string(hashedPassword),
			Nickname:      input.Username,
			Status:        "ACTIVE",
			Role:          "USER",
			LoginType:     "PASSWORD",
			EmailVerified: true,
			LastLoginAt:   &now,
			CreatedAt:     now,
			UpdatedAt:     now,
		}
		if err := tx.Table("users").Omit("WechatOpenid").Create(&user).Error; err != nil {
			return err
		}
		if err := s.initUserCreditsTx(tx, user.ID); err != nil {
			return err
		}
		if err := s.invite.BindInvite(tx, user.ID, input.Email, input.InviteCode, InviteIdentity{
			IP:          context.IP,
			BrowserID:   context.BrowserID,
			Fingerprint: context.FingerprintHash,
		}); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	token, err := middleware.GenerateToken(user.Username, user.ID, s.cfg.JWT.ExpirationHours)
	if err != nil {
		return nil, err
	}

	return &model.AuthResponse{
		User:      model.ToSafeUser(user),
		Token:     token,
		TokenType: "Bearer",
	}, nil
}

func (s *AuthService) validRegisterCode(tx *gorm.DB, email, code string) (int64, error) {
	if !s.schema.TableExists("verification_codes") {
		return 0, errors.New("验证码功能未初始化")
	}
	email = strings.TrimSpace(email)
	code = strings.TrimSpace(code)
	if email == "" || code == "" {
		return 0, errors.New("验证码无效或已过期")
	}
	var row struct {
		ID int64
	}
	if err := tx.Raw(`
		SELECT id
		FROM verification_codes
		WHERE email = ? AND code = ? AND type = 'REGISTER' AND used = 0 AND expires_at > NOW()
		ORDER BY id DESC
		LIMIT 1
	`, email, code).Scan(&row).Error; err != nil {
		return 0, err
	}
	if row.ID == 0 {
		return 0, errors.New("验证码无效或已过期")
	}
	return row.ID, nil
}

func (s *AuthService) initUserCreditsTx(tx *gorm.DB, userID int64) error {
	if !s.schema.TableExists("user_credits") {
		return nil
	}
	gift := safeInitialGiftCredits(s.systemConfig("new_user_gift_credits", "100"), 100)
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
	return tx.Table("user_credits").Clauses(clause.OnConflict{DoUpdates: clause.Assignments(map[string]any{"updated_at": gorm.Expr("updated_at")})}).Create(record).Error
}

func (s *AuthService) registrationEnabled() bool {
	return configBool(s.systemConfig("registration_enabled", "true"), true)
}

func (s *AuthService) systemConfig(key, fallback string) string {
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

func (s *AuthService) GetProfile(userID int64) (*model.SafeUser, error) {
	var user model.User
	if err := s.db.Table("users").Where("id = ?", userID).First(&user).Error; err != nil {
		return nil, errors.New("用户不存在")
	}
	safeUser := model.ToSafeUser(user)
	return &safeUser, nil
}

func (s *AuthService) ChangePassword(userID int64, input ChangePasswordInput) error {
	var user model.User
	if err := s.db.Table("users").Where("id = ?", userID).First(&user).Error; err != nil {
		return errors.New("用户不存在")
	}
	if bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(input.OldPassword)) != nil {
		return errors.New("旧密码错误")
	}
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(input.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return s.db.Table("users").Where("id = ?", userID).Updates(map[string]any{
		"password":   string(hashedPassword),
		"updated_at": time.Now(),
	}).Error
}
