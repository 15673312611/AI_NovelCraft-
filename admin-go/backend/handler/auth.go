package handler

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"novel-admin/middleware"
	"novel-admin/model"
)

type AuthHandler struct {
	db       *gorm.DB
	jwtExpMs int64
}

func NewAuthHandler(db *gorm.DB, jwtExpMs int64) *AuthHandler {
	return &AuthHandler{db: db, jwtExpMs: jwtExpMs}
}

func (h *AuthHandler) Login(c *gin.Context) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "参数错误"})
		return
	}

	var user model.User
	if err := h.db.Where("username = ?", req.Username).First(&user).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "用户名或密码错误"})
		return
	}

	if !checkPassword(req.Password, user.Password) {
		c.JSON(http.StatusBadRequest, gin.H{"message": "用户名或密码错误"})
		return
	}

	if user.Status == "BANNED" {
		c.JSON(http.StatusBadRequest, gin.H{"message": "账号已被禁用"})
		return
	}

	roleNames, isAdmin := h.resolveUserRoles(user)
	if !isAdmin {
		c.JSON(http.StatusBadRequest, gin.H{"message": "无管理员权限"})
		return
	}

	token, err := middleware.GenerateToken(user.Username, h.jwtExpMs)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "生成 token 失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"token":    token,
		"username": user.Username,
		"role":     strings.Join(roleNames, ","),
		"roles":    strings.Join(roleNames, ","),
	})
}

func (h *AuthHandler) Logout(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"message": "已退出登录"})
}

func (h *AuthHandler) Current(c *gin.Context) {
	username, _ := c.Get("username")

	var user model.User
	if err := h.db.Where("username = ?", username).First(&user).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "用户不存在"})
		return
	}

	roleNames, _ := h.resolveUserRoles(user)
	roleStr := strings.Join(roleNames, ",")

	c.JSON(http.StatusOK, gin.H{
		"id":       user.ID,
		"username": user.Username,
		"email":    user.Email,
		"nickname": user.Nickname,
		"role":     roleStr,
		"roles":    roleStr,
	})
}

func (h *AuthHandler) resolveUserRoles(user model.User) ([]string, bool) {
	var dbRoles []string
	h.db.Raw(`SELECT r.name FROM roles r
		JOIN user_roles ur ON ur.role_id = r.id
		WHERE ur.user_id = ?`, user.ID).Scan(&dbRoles)

	roleNames := make([]string, 0, len(dbRoles)+1)
	seenRoles := make(map[string]struct{}, len(dbRoles)+1)
	isAdmin := false

	appendRole := func(role string) {
		role = strings.TrimSpace(role)
		if role == "" {
			return
		}
		normalized := strings.ToUpper(role)
		if _, exists := seenRoles[normalized]; exists {
			return
		}
		seenRoles[normalized] = struct{}{}
		roleNames = append(roleNames, normalized)
		if normalized == "ADMIN" {
			isAdmin = true
		}
	}

	appendRole(user.Role)
	for _, role := range dbRoles {
		appendRole(role)
	}

	if isAdmin {
		h.db.Exec(`INSERT IGNORE INTO user_roles (user_id, role_id)
			SELECT ?, id FROM roles WHERE name = 'ADMIN'`, user.ID)
	}

	return roleNames, isAdmin
}

func checkPassword(plain, hashed string) bool {
	err := bcrypt.CompareHashAndPassword([]byte(hashed), []byte(plain))
	return err == nil
}
