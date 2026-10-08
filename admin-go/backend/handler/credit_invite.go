package handler

import (
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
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

func (h *CreditHandler) GetInviteConfig(c *gin.Context) {
	if !h.schema.TableExists("invite_relations") {
		c.JSON(http.StatusOK, gin.H{"enabled": false, "uninitialized": true})
		return
	}
	result := gin.H{}
	for field, key := range inviteConfigFieldMap {
		raw := h.getConfig(key)
		switch field {
		case "enabled", "blockSameIP", "blockSameDevice", "requireInviteeVerified":
			result[field] = raw == "true" || raw == "1"
		case "rewardMode":
			mode := strings.ToUpper(strings.TrimSpace(raw))
			if mode == "" {
				mode = "RECHARGE_ONLY"
			}
			result[field] = mode
		case "maxRewardedInvitees", "maxBindPerIPPerDay":
			result[field] = parseConfigInt(raw, 0)
		default:
			result[field] = parseConfigFloat(raw, 0)
		}
	}
	c.JSON(http.StatusOK, result)
}

func (h *CreditHandler) UpdateInviteConfig(c *gin.Context) {
	var body map[string]interface{}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "参数错误"})
		return
	}
	if mode, ok := body["rewardMode"]; ok {
		modeStr := strings.ToUpper(strings.TrimSpace(stringifyPaymentConfigValue(mode)))
		switch modeStr {
		case "REGISTER_ONLY", "RECHARGE_ONLY", "BOTH":
			h.upsertConfig(inviteConfigFieldMap["rewardMode"], modeStr)
		case "":
			// skip empty
		default:
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "奖励模式不合法"})
			return
		}
	}
	for field, key := range inviteConfigFieldMap {
		if field == "rewardMode" {
			continue
		}
		value, exists := body[field]
		if !exists {
			continue
		}
		h.upsertConfig(key, stringifyPaymentConfigValue(value))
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
	size := queryIntDefault(c, "size", 20)
	if size <= 0 {
		size = 20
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
		WHERE ` + where + `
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
