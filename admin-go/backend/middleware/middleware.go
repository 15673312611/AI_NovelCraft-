package middleware

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"gorm.io/gorm"
)

var jwtSecret []byte

func SetJWTSecret(secret string) {
	jwtSecret = []byte(secret)
}

func GenerateToken(username string, expMs int64) (string, error) {
	claims := jwt.MapClaims{
		"sub": username,
		"iat": time.Now().Unix(),
		"exp": time.Now().Add(time.Duration(expMs) * time.Millisecond).Unix(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS512, claims)
	return token.SignedString(jwtSecret)
}

func ParseToken(tokenStr string) (string, error) {
	token, err := jwt.Parse(tokenStr, func(t *jwt.Token) (interface{}, error) {
		if t.Method == nil || t.Method.Alg() != jwt.SigningMethodHS512.Alg() {
			return nil, fmt.Errorf("unexpected jwt signing method: %v", t.Header["alg"])
		}
		return jwtSecret, nil
	})
	if err != nil || !token.Valid {
		return "", err
	}
	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return "", jwt.ErrTokenInvalidClaims
	}
	username, _ := claims["sub"].(string)
	if strings.TrimSpace(username) == "" {
		return "", jwt.ErrTokenInvalidSubject
	}
	return username, nil
}

func Auth(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" || !strings.HasPrefix(authHeader, "Bearer ") {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"message": "未授权"})
			return
		}
		tokenStr := strings.TrimPrefix(authHeader, "Bearer ")
		username, err := ParseToken(tokenStr)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"message": "token 无效或已过期"})
			return
		}
		// Reject tokens whose account no longer exists or has been banned,
		// so a ban takes effect immediately instead of at token expiry.
		if status, exists := userStatus(db, username); !exists || strings.EqualFold(status, "BANNED") {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"message": "账号不存在或已被封禁"})
			return
		}
		if !isAdminUser(db, username) {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"message": "需要管理员权限"})
			return
		}
		c.Set("username", username)
		c.Next()
	}
}

// userStatus returns the user's status and whether the account exists.
func userStatus(db *gorm.DB, username string) (string, bool) {
	if db == nil || strings.TrimSpace(username) == "" {
		return "", false
	}
	var status string
	if err := db.Raw(`SELECT COALESCE(status, '') FROM users WHERE username = ? LIMIT 1`, username).Row().Scan(&status); err != nil {
		return "", false
	}
	return status, true
}

func isAdminUser(db *gorm.DB, username string) bool {
	if db == nil || strings.TrimSpace(username) == "" {
		return false
	}

	var directRole string
	if err := db.Raw(`SELECT COALESCE(role, '') FROM users WHERE username = ? LIMIT 1`, username).Scan(&directRole).Error; err == nil {
		if strings.EqualFold(strings.TrimSpace(directRole), "ADMIN") {
			return true
		}
	}

	var roleCount int64
	err := db.Raw(`
		SELECT COUNT(*)
		FROM users u
		JOIN user_roles ur ON ur.user_id = u.id
		JOIN roles r ON r.id = ur.role_id
		WHERE u.username = ? AND UPPER(r.name) = 'ADMIN'
	`, username).Scan(&roleCount).Error
	return err == nil && roleCount > 0
}

func CORS() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Access-Control-Allow-Methods", "GET,POST,PUT,DELETE,OPTIONS,PATCH")
		c.Header("Access-Control-Allow-Headers", "Content-Type,Authorization,X-Requested-With")
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}
