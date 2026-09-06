package handler

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"novel-admin/model"
)

type redeemCodeUpsertRequest struct {
	Name           string     `json:"name"`
	Code           string     `json:"code"`
	CodePrefix     string     `json:"codePrefix"`
	GenerateCount  int        `json:"generateCount"`
	Credits        float64    `json:"credits"`
	Description    string     `json:"description"`
	Status         string     `json:"status"`
	ExpiresAt      *time.Time `json:"expiresAt"`
	MaxTotalUses   *int       `json:"maxTotalUses"`
	MaxUsesPerUser *int       `json:"maxUsesPerUser"`
}

func (h *CreditHandler) GetRedeemCodes(c *gin.Context) {
	if !h.schema.TableExists("credit_redeem_codes") {
		page := queryIntDefault(c, "page", 0)
		size := queryIntDefault(c, "size", 20)
		c.JSON(http.StatusOK, model.NewSpringPageResult([]model.CreditRedeemCode{}, 0, page, size))
		return
	}

	h.syncExpiredRedeemCodes()
	h.syncExhaustedRedeemCodes()

	page := queryIntDefault(c, "page", 0)
	size := queryIntDefault(c, "size", 20)
	keyword := strings.TrimSpace(c.Query("keyword"))
	status := strings.ToUpper(strings.TrimSpace(c.Query("status")))
	offset := page * size

	var rows []model.CreditRedeemCode
	var total int64

	query := h.db.Table("credit_redeem_codes crc").
		Select("crc.*, u.username AS used_by_username").
		Joins("LEFT JOIN users u ON u.id = crc.used_by")

	if keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where("crc.code LIKE ? OR crc.name LIKE ? OR crc.description LIKE ?", like, like, like)
	}
	if status != "" {
		query = query.Where("crc.status = ?", status)
	}

	if err := query.Count(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "加载兑换码失败"})
		return
	}
	if err := query.Order("crc.created_at DESC").Limit(size).Offset(offset).Scan(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "加载兑换码失败"})
		return
	}

	c.JSON(http.StatusOK, model.NewSpringPageResult(rows, total, page, size))
}

func (h *CreditHandler) CreateRedeemCodes(c *gin.Context) {
	if !h.schema.TableExists("credit_redeem_codes") {
		c.JSON(http.StatusServiceUnavailable, gin.H{"success": false, "message": "兑换码表不存在"})
		return
	}

	var req redeemCodeUpsertRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "参数错误"})
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "请输入兑换码名称"})
		return
	}
	if req.Credits <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "请输入有效字数"})
		return
	}
	if !validCreditAmount(req.Credits, maxPackageCreditAmount, false) {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "兑换码字数金额异常"})
		return
	}

	count := req.GenerateCount
	if count <= 0 {
		count = 1
	}
	if count > 100 {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "单次最多生成 100 个兑换码"})
		return
	}

	maxTotalUses, maxUsesPerUser, err := normalizeUsageLimits(req.MaxTotalUses, req.MaxUsesPerUser)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
		return
	}

	status := normalizeCreateRedeemCodeStatus(req.Status)
	operatorID := h.currentAdminID(c)
	codes := make([]model.CreditRedeemCode, 0, count)
	seen := make(map[string]struct{}, count)

	for i := 0; i < count; i++ {
		var code string
		if count == 1 && strings.TrimSpace(req.Code) != "" {
			code = sanitizeRedeemCode(req.Code)
		} else {
			generated, generateErr := generateRedeemCode(req.CodePrefix)
			if generateErr != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "生成兑换码失败"})
				return
			}
			code = generated
		}

		for {
			if _, exists := seen[code]; !exists {
				break
			}
			generated, generateErr := generateRedeemCode(req.CodePrefix)
			if generateErr != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "生成兑换码失败"})
				return
			}
			code = generated
		}
		seen[code] = struct{}{}

		codes = append(codes, model.CreditRedeemCode{
			Code:           code,
			Name:           strings.TrimSpace(req.Name),
			Credits:        req.Credits,
			Description:    strings.TrimSpace(req.Description),
			Status:         status,
			ExpiresAt:      req.ExpiresAt,
			MaxTotalUses:   cloneIntPointer(maxTotalUses),
			MaxUsesPerUser: maxUsesPerUser,
			CreatedBy:      operatorID,
		})
	}

	if err := h.db.Create(&codes).Error; err != nil {
		if isDuplicateKeyError(err) {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "兑换码已存在，请更换后重试"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "创建兑换码失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success":      true,
		"message":      fmt.Sprintf("已创建 %d 个兑换码", len(codes)),
		"createdCount": len(codes),
		"codes":        codes,
	})
}

func (h *CreditHandler) UpdateRedeemCode(c *gin.Context) {
	if !h.schema.TableExists("credit_redeem_codes") {
		c.JSON(http.StatusServiceUnavailable, gin.H{"success": false, "message": "兑换码表不存在"})
		return
	}

	var req redeemCodeUpsertRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "参数错误"})
		return
	}

	var row model.CreditRedeemCode
	if err := h.db.First(&row, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "兑换码不存在"})
		return
	}
	if row.Status == "USED" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "已兑完兑换码不支持修改"})
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "请输入兑换码名称"})
		return
	}
	if req.Credits <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "请输入有效字数"})
		return
	}
	if !validCreditAmount(req.Credits, maxPackageCreditAmount, false) {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "兑换码字数金额异常"})
		return
	}

	maxTotalUses, maxUsesPerUser, err := normalizeUsageLimits(req.MaxTotalUses, req.MaxUsesPerUser)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
		return
	}

	if row.UsedCount > 0 {
		if strings.TrimSpace(req.Code) != "" && sanitizeRedeemCode(req.Code) != row.Code {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "已有兑换记录的兑换码不允许修改码值"})
			return
		}
		if !sameNullableInt(row.MaxTotalUses, maxTotalUses) || row.MaxUsesPerUser != maxUsesPerUser {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "已有兑换记录的兑换码不允许修改使用规则"})
			return
		}
	}

	status := normalizeUpdateRedeemCodeStatus(req.Status, row.Status)
	if status == "ACTIVE" && req.ExpiresAt != nil && req.ExpiresAt.Before(time.Now()) {
		status = "EXPIRED"
	}

	updates := map[string]interface{}{
		"name":              strings.TrimSpace(req.Name),
		"credits":           req.Credits,
		"description":       strings.TrimSpace(req.Description),
		"status":            status,
		"expires_at":        req.ExpiresAt,
		"max_total_uses":    maxTotalUses,
		"max_uses_per_user": maxUsesPerUser,
	}
	if strings.TrimSpace(req.Code) != "" && row.UsedCount == 0 {
		updates["code"] = sanitizeRedeemCode(req.Code)
	}

	if err := h.db.Model(&model.CreditRedeemCode{}).Where("id = ?", row.ID).Updates(updates).Error; err != nil {
		if isDuplicateKeyError(err) {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "兑换码已存在，请更换后重试"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "更新兑换码失败"})
		return
	}

	h.db.Table("credit_redeem_codes crc").
		Select("crc.*, u.username AS used_by_username").
		Joins("LEFT JOIN users u ON u.id = crc.used_by").
		Where("crc.id = ?", row.ID).
		Scan(&row)

	c.JSON(http.StatusOK, row)
}

func (h *CreditHandler) DeleteRedeemCode(c *gin.Context) {
	if !h.schema.TableExists("credit_redeem_codes") {
		c.JSON(http.StatusServiceUnavailable, gin.H{"success": false, "message": "兑换码表不存在"})
		return
	}

	var row model.CreditRedeemCode
	if err := h.db.First(&row, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "兑换码不存在"})
		return
	}

	if err := h.db.Delete(&model.CreditRedeemCode{}, row.ID).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "删除兑换码失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"success": true})
}

func (h *CreditHandler) ToggleRedeemCodeStatus(c *gin.Context) {
	if !h.schema.TableExists("credit_redeem_codes") {
		c.JSON(http.StatusServiceUnavailable, gin.H{"success": false, "message": "兑换码表不存在"})
		return
	}

	var row model.CreditRedeemCode
	if err := h.db.First(&row, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "兑换码不存在"})
		return
	}
	if row.Status == "USED" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "已兑完兑换码不支持启停"})
		return
	}

	nextStatus := "ACTIVE"
	if row.Status == "ACTIVE" {
		nextStatus = "DISABLED"
	}

	if err := h.db.Model(&model.CreditRedeemCode{}).Where("id = ?", row.ID).Update("status", nextStatus).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "更新状态失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"success": true, "status": nextStatus})
}

func (h *CreditHandler) syncExpiredRedeemCodes() {
	if !h.schema.TableExists("credit_redeem_codes") {
		return
	}
	h.db.Exec("UPDATE credit_redeem_codes SET status = 'EXPIRED' WHERE status = 'ACTIVE' AND expires_at IS NOT NULL AND expires_at < NOW()")
}

func (h *CreditHandler) syncExhaustedRedeemCodes() {
	if !h.schema.TableExists("credit_redeem_codes") {
		return
	}
	h.db.Exec("UPDATE credit_redeem_codes SET status = 'USED' WHERE status = 'ACTIVE' AND max_total_uses IS NOT NULL AND max_total_uses > 0 AND used_count >= max_total_uses")
}

func (h *CreditHandler) currentAdminID(c *gin.Context) *int64 {
	username, ok := c.Get("username")
	if !ok {
		return nil
	}

	var id int64
	h.db.Raw("SELECT id FROM users WHERE username = ? LIMIT 1", fmt.Sprint(username)).Scan(&id)
	if id <= 0 {
		return nil
	}
	return &id
}

func normalizeCreateRedeemCodeStatus(status string) string {
	normalized := strings.ToUpper(strings.TrimSpace(status))
	switch normalized {
	case "", "ACTIVE":
		return "ACTIVE"
	case "DISABLED":
		return "DISABLED"
	default:
		return "ACTIVE"
	}
}

func normalizeUpdateRedeemCodeStatus(status string, current string) string {
	normalized := strings.ToUpper(strings.TrimSpace(status))
	switch normalized {
	case "":
		return strings.ToUpper(strings.TrimSpace(current))
	case "ACTIVE", "DISABLED", "EXPIRED":
		return normalized
	default:
		return strings.ToUpper(strings.TrimSpace(current))
	}
}

func normalizeUsageLimits(maxTotalUses *int, maxUsesPerUser *int) (*int, int, error) {
	perUserLimit := 1
	if maxUsesPerUser != nil {
		perUserLimit = *maxUsesPerUser
	}
	if perUserLimit <= 0 {
		return nil, 0, fmt.Errorf("每个用户可用次数必须大于 0")
	}

	if maxTotalUses == nil || *maxTotalUses <= 0 {
		return nil, perUserLimit, nil
	}
	if *maxTotalUses < perUserLimit {
		return nil, 0, fmt.Errorf("总可用次数不能小于每用户可用次数")
	}
	value := *maxTotalUses
	return &value, perUserLimit, nil
}

func cloneIntPointer(value *int) *int {
	if value == nil {
		return nil
	}
	cloned := *value
	return &cloned
}

func sameNullableInt(left *int, right *int) bool {
	if left == nil && right == nil {
		return true
	}
	if left == nil || right == nil {
		return false
	}
	return *left == *right
}

func sanitizeRedeemCode(code string) string {
	return strings.ToUpper(strings.TrimSpace(code))
}

func sanitizeRedeemCodePrefix(prefix string) string {
	normalized := strings.ToUpper(strings.TrimSpace(prefix))
	if normalized == "" {
		return "CDK"
	}

	var builder strings.Builder
	for _, ch := range normalized {
		if (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') {
			builder.WriteRune(ch)
		}
	}
	if builder.Len() == 0 {
		return "CDK"
	}
	return builder.String()
}

func generateRedeemCode(prefix string) (string, error) {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

	prefix = sanitizeRedeemCodePrefix(prefix)
	var builder strings.Builder
	builder.WriteString(prefix)
	builder.WriteString("-")

	for i := 0; i < 10; i++ {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		if err != nil {
			return "", err
		}
		builder.WriteByte(alphabet[n.Int64()])
	}

	return builder.String(), nil
}

func isDuplicateKeyError(err error) bool {
	if err == nil {
		return false
	}
	return strings.Contains(strings.ToLower(err.Error()), "duplicate")
}
