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

func GenerateToken(username string, userID int64, expHours int) (string, error) {
	claims := jwt.MapClaims{
		"sub": username,
		"uid": userID,
		"iat": time.Now().Unix(),
		"exp": time.Now().Add(time.Duration(expHours) * time.Hour).Unix(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS512, claims)
	return token.SignedString(jwtSecret)
}

func ParseToken(tokenStr string) (string, int64, error) {
	token, err := jwt.Parse(tokenStr, func(t *jwt.Token) (interface{}, error) {
		if t.Method == nil || t.Method.Alg() != jwt.SigningMethodHS512.Alg() {
			return nil, fmt.Errorf("unexpected jwt signing method: %v", t.Header["alg"])
		}
		return jwtSecret, nil
	})
	if err != nil || !token.Valid {
		return "", 0, err
	}

	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return "", 0, jwt.ErrTokenInvalidClaims
	}

	username, _ := claims["sub"].(string)
	if strings.TrimSpace(username) == "" {
		return "", 0, jwt.ErrTokenInvalidSubject
	}
	uid := int64(0)
	switch raw := claims["uid"].(type) {
	case float64:
		uid = int64(raw)
	case int64:
		uid = raw
	}
	if uid <= 0 {
		return "", 0, jwt.ErrTokenInvalidClaims
	}
	return username, uid, nil
}

func AuthRequired() gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		if header == "" || !strings.HasPrefix(header, "Bearer ") {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"message": "认证失败，请重新登录"})
			return
		}

		username, userID, err := ParseToken(strings.TrimPrefix(header, "Bearer "))
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"message": "认证失败，请重新登录"})
			return
		}

		c.Set("username", username)
		c.Set("userID", userID)
		c.Next()
	}
}

func AdminRequired(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID := CurrentUserID(c)
		if userID <= 0 || db == nil {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"message": "需要管理员权限"})
			return
		}

		if isAdminUser(db, userID) {
			c.Next()
			return
		}

		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"message": "需要管理员权限"})
	}
}

func isAdminUser(db *gorm.DB, userID int64) bool {
	var directRole string
	if err := db.Raw(`SELECT COALESCE(role, '') FROM users WHERE id = ? LIMIT 1`, userID).Scan(&directRole).Error; err == nil {
		if strings.EqualFold(strings.TrimSpace(directRole), "ADMIN") {
			return true
		}
	}

	var roleCount int64
	err := db.Raw(`
		SELECT COUNT(*)
		FROM user_roles ur
		JOIN roles r ON r.id = ur.role_id
		WHERE ur.user_id = ? AND UPPER(r.name) = 'ADMIN'
	`, userID).Scan(&roleCount).Error
	return err == nil && roleCount > 0
}

func CurrentUserID(c *gin.Context) int64 {
	value, exists := c.Get("userID")
	if !exists {
		return 0
	}
	if userID, ok := value.(int64); ok {
		return userID
	}
	return 0
}
