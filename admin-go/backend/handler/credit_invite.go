package handler

import (
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// parseConfigFloat 解析浮点配置，失败返回默认值。
func parseConfigFloat(value string, def float64) float64 {
	if strings.TrimSpace(value) == "" {
		return def
	}
	n, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
		return def
	}
	return n
}

var inviteConfigKeys = []string{
	"invite_enabled",
	"invite_reward_mode",
	"invite_register_inviter_credits",
	"invite_register_invitee_credits",
	"invite_recharge_rebate_percent",
	"invite_recharge_invitee_bonus_percent",
	"invite_recharge_min_amount",
	"invite_rebate_max_per_order",
	"invite_max_rewarded_invitees",
	"invite_daily_reward_cap",
	"invite_block_same_ip",
	"invite_block_same_device",
	"invite_require_invitee_verified",
	"invite_max_bind_per_ip_per_day",
}

// storage keys are written/read directly; camelCase body fields map onto them.
var inviteConfigFieldMap = map[string]string{
	"enabled":                "invite_enabled",
	"rewardMode":             "invite_reward_mode",
	"registerInviterCredits": "invite_register_inviter_credits",
	"registerInviteeCredits": "invite_register_invitee_credits",
	"rebatePercent":          "invite_recharge_rebate_percent",
	"inviteeBonusPercent":    "invite_recharge_invitee_bonus_percent",
	"rechargeMinAmount":      "invite_recharge_min_amount",
	"rebateMaxPerOrder":      "invite_rebate_max_per_order",
	"maxRewardedInvitees":    "invite_max_rewarded_invitees",
	"dailyRewardCap":         "invite_daily_reward_cap",
	"blockSameIP":            "invite_block_same_ip",
	"blockSameDevice":        "invite_block_same_device",
	"requireInviteeVerified": "invite_require_invitee_verified",
	"maxBindPerIPPerDay":     "invite_max_bind_per_ip_per_day",
}

var inviteConfigDefaults = map[string]string{
	"enabled": "true", "rewardMode": "BOTH", "registerInviterCredits": "100000",
	"rebatePercent": "10", "blockSameIP": "true", "blockSameDevice": "true",
	"requireInviteeVerified": "true", "maxBindPerIPPerDay": "2",
}

// Validate the entire request before writing any key. Zero explicitly disables a reward/cap.
func validateInviteConfig(body map[string]interface{}) (map[string]string, error) {
	values := make(map[string]string, len(body))
	for field, value := range body {
		key, exists := inviteConfigFieldMap[field]
		if !exists {
			return nil, fmt.Errorf("未知邀请配置项: %s", field)
		}
		switch field {
		case "enabled", "blockSameIP", "blockSameDevice", "requireInviteeVerified":
			flag, ok := value.(bool)
			if !ok {
				return nil, fmt.Errorf("%s 必须是布尔值", field)
			}
			values[key] = strconv.FormatBool(flag)
		case "rewardMode":
			mode, ok := value.(string)
			mode = strings.ToUpper(strings.TrimSpace(mode))
			if !ok || (mode != "REGISTER_ONLY" && mode != "RECHARGE_ONLY" && mode != "BOTH") {
				return nil, fmt.Errorf("奖励模式不合法")
			}
			values[key] = mode
		default:
			number, ok := value.(float64)
			if !ok || math.IsNaN(number) || math.IsInf(number, 0) || number < 0 {
				return nil, fmt.Errorf("%s 必须是非负数", field)
			}
			limit := 100000000.0
			if field == "rebatePercent" || field == "inviteeBonusPercent" {
				limit = 100
			}
			if number > limit {
				return nil, fmt.Errorf("%s 不能超过 %g", field, limit)
			}
			if (field == "maxRewardedInvitees" || field == "maxBindPerIPPerDay") && number != math.Trunc(number) {
				return nil, fmt.Errorf("%s 必须是整数", field)
			}
			if math.Abs(number*100-math.Round(number*100)) > 0.00001 {
				return nil, fmt.Errorf("%s 最多保留两位小数", field)
			}
			values[key] = strconv.FormatFloat(number, 'f', -1, 64)
		}
	}
	return values, nil
}

func (h *CreditHandler) GetInviteConfig(c *gin.Context) {
	if !h.schema.TableExists("invite_relations") {
		c.JSON(http.StatusOK, gin.H{"enabled": false, "uninitialized": true})
		return
	}
	result := gin.H{}
	for field, key := range inviteConfigFieldMap {
		raw := h.getConfig(key)
		if strings.TrimSpace(raw) == "" {
			raw = inviteConfigDefaults[field]
		}
		switch field {
		case "enabled", "blockSameIP", "blockSameDevice", "requireInviteeVerified":
			result[field] = raw == "true" || raw == "1"
		case "rewardMode":
			mode := strings.ToUpper(strings.TrimSpace(raw))
			if mode == "" {
				mode = "BOTH"
			}
			result[field] = mode
		case "maxRewardedInvitees", "maxBindPerIPPerDay":
			result[field] = parseConfigInt(raw, 0)
		default:
			result[field] = parseConfigFloat(raw, 0)
		}
	}
	result["rewardAsset"] = "CREDITS"
	result["cashbackEnabled"] = false
	c.JSON(http.StatusOK, result)
}

func (h *CreditHandler) UpdateInviteConfig(c *gin.Context) {
	var body map[string]interface{}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "参数错误"})
		return
	}
	values, err := validateInviteConfig(body)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
		return
	}
	err = h.db.Transaction(func(tx *gorm.DB) error {
		for key, value := range values {
			if err := tx.Exec(`INSERT INTO system_ai_config (config_key, config_value) VALUES (?, ?) ON DUPLICATE KEY UPDATE config_value = VALUES(config_value)`, key, value).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "保存邀请配置失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}

// GetInviteRecords 管理端邀请记录分页列表。
func (h *CreditHandler) GetInviteRecords(c *gin.Context) {
	if !h.schema.TableExists("invite_relations") {
		c.JSON(http.StatusOK, gin.H{"content": []interface{}{}, "totalElements": 0, "totalPages": 0, "currentPage": 0, "size": 0})
		return
	}
	page := queryIntDefault(c, "page", 0)
	if page < 0 {
		page = 0
	}
	size := queryIntDefault(c, "size", 20)
	if size <= 0 {
		size = 20
	}
	if size > 100 {
		size = 100
	}
	keyword := strings.TrimSpace(c.Query("keyword"))

	where := "1 = 1"
	args := []interface{}{}
	if keyword != "" {
		where = "u1.username LIKE ? OR u1.email LIKE ? OR u2.username LIKE ? OR u2.email LIKE ?"
		like := "%" + keyword + "%"
		args = append(args, like, like, like, like)
	}

	var total int64
	h.db.Raw(`SELECT COUNT(*) FROM invite_relations r
		JOIN users u1 ON u1.id = r.inviter_id
		JOIN users u2 ON u2.id = r.invitee_id
		WHERE `+where, args...).Scan(&total)

	rows := []map[string]interface{}{}
	selectArgs := append([]interface{}{}, args...)
	h.db.Raw(`
		SELECT r.id, r.inviter_id AS inviterId,
		       COALESCE(u1.nickname, u1.username, u1.email, '') AS inviterName,
		       r.invitee_id AS inviteeId,
		       COALESCE(u2.nickname, u2.username, u2.email, '') AS inviteeName,
		       u2.email AS inviteeEmail,
		       r.register_reward_credits AS registerReward,
		       COALESCE((SELECT SUM(re.credits) FROM invite_rewards re
		                 WHERE re.inviter_id = r.inviter_id AND re.invitee_id = r.invitee_id
		                   AND re.reward_type = 'RECHARGE_REBATE'), 0) AS rebateTotal,
		       r.invitee_ip AS inviteeIP,
		       r.status,
		       r.created_at AS createdAt
		FROM invite_relations r
		JOIN users u1 ON u1.id = r.inviter_id
		JOIN users u2 ON u2.id = r.invitee_id
		WHERE `+where+`
		ORDER BY r.id DESC
		LIMIT ? OFFSET ?
	`, append(selectArgs, size, page*size)...).Scan(&rows)

	totalPages := int64(0)
	if size > 0 {
		totalPages = total / int64(size)
		if total%int64(size) != 0 {
			totalPages++
		}
	}
	c.JSON(http.StatusOK, gin.H{
		"content":       rows,
		"totalElements": total,
		"totalPages":    totalPages,
		"currentPage":   page,
		"size":          size,
	})
}

// BlockInviteRelation 封禁邀请关系：阻断后续返利，不回收已发奖励。
func (h *CreditHandler) BlockInviteRelation(c *gin.Context) {
	id, err := strconv.ParseInt(strings.TrimSpace(c.Param("id")), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "参数错误"})
		return
	}
	if !h.schema.TableExists("invite_relations") {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "邀请功能未初始化"})
		return
	}
	if err := h.db.Exec(`UPDATE invite_relations SET status = 'BLOCKED' WHERE id = ?`, id).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}
