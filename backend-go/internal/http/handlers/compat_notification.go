package handlers

import (
	"novel-backend-go/internal/http/middleware"

	"github.com/gin-gonic/gin"
)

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
		popupTypeExpr := "'ONCE' AS popupType"
		if h.services.Schema.ColumnExists("notifications", "popup_type") {
			popupTypeExpr = "COALESCE(n.popup_type, 'ONCE') AS popupType"
		}
		_ = h.services.DB.Raw(`
			SELECT n.id, n.title, COALESCE(n.summary, '') AS summary, n.category, n.priority,
			       `+popupTypeExpr+`,
			       n.receiver_type AS receiverType,
			       n.publish_time AS publishTime, n.expire_time AS expireTime, n.published_at AS publishedAt,
			       DATE_FORMAT(n.updated_at, '%Y-%m-%d %H:%i:%s') AS updatedAt,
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
	popupTypeExpr := "'ONCE' AS popupType"
	if h.services.Schema.ColumnExists("notifications", "popup_type") {
		popupTypeExpr = "COALESCE(n.popup_type, 'ONCE') AS popupType"
	}
	_ = h.services.DB.Raw(`
		SELECT id, title, COALESCE(summary, '') AS summary, content, content_format AS contentFormat,
		       category, priority, `+popupTypeExpr+`, receiver_type AS receiverType, action_text AS actionText, action_url AS actionUrl,
		       publish_time AS publishTime, expire_time AS expireTime, published_at AS publishedAt,
		       DATE_FORMAT(n.updated_at, '%Y-%m-%d %H:%i:%s') AS updatedAt,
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
