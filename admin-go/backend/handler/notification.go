package handler

import (
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"novel-admin/model"
)

type NotificationHandler struct {
	db     *gorm.DB
	schema *schemaInspector
}

func NewNotificationHandler(db *gorm.DB) *NotificationHandler {
	return &NotificationHandler{db: db, schema: newSchemaInspector(db)}
}

type notificationPayload struct {
	Title         string  `json:"title"`
	Summary       string  `json:"summary"`
	Content       string  `json:"content"`
	Category      string  `json:"category"`
	Priority      int     `json:"priority"`
	PopupType     string  `json:"popupType"`
	ReceiverType  string  `json:"receiverType"`
	ActionText    string  `json:"actionText"`
	ActionURL     string  `json:"actionUrl"`
	PublishTime   *string `json:"publishTime"`
	ExpireTime    *string `json:"expireTime"`
	TargetUserIDs []int64 `json:"targetUserIds"`
}

func (h *NotificationHandler) List(c *gin.Context) {
	if !h.schema.TableExists("notifications") {
		c.JSON(http.StatusOK, model.NewPageResult([]model.NotificationListItem{}, 0, queryIntDefault(c, "page", 1), queryIntDefault(c, "size", 10)))
		return
	}

	page := queryIntDefault(c, "page", 1)
	size := queryIntDefault(c, "size", 10)
	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = 10
	}
	if size > 100 {
		size = 100
	}

	keyword := strings.TrimSpace(c.Query("keyword"))
	status := strings.ToUpper(strings.TrimSpace(c.Query("status")))
	offset := (page - 1) * size

	where := []string{"1 = 1"}
	args := make([]interface{}, 0, 8)
	if keyword != "" {
		where = append(where, "(n.title LIKE ? OR COALESCE(n.summary, '') LIKE ?)")
		args = append(args, "%"+keyword+"%", "%"+keyword+"%")
	}
	if status != "" {
		where = append(where, "n.status = ?")
		args = append(args, status)
	}

	whereSQL := strings.Join(where, " AND ")

	rows := make([]model.NotificationListItem, 0, size)
	listArgs := append([]interface{}{}, args...)
	listArgs = append(listArgs, size, offset)

	h.db.Raw(`
		SELECT
			n.id,
			n.title,
			COALESCE(n.summary, '') AS summary,
			n.category,
			n.priority,
			COALESCE(n.popup_type, 'ONCE') AS popup_type,
			n.receiver_type,
			n.status,
			COALESCE(n.action_text, '') AS action_text,
			COALESCE(n.action_url, '') AS action_url,
			COALESCE(DATE_FORMAT(n.publish_time, '%Y-%m-%d %H:%i:%s'), '') AS publish_time,
			COALESCE(DATE_FORMAT(n.expire_time, '%Y-%m-%d %H:%i:%s'), '') AS expire_time,
			COALESCE(DATE_FORMAT(n.published_at, '%Y-%m-%d %H:%i:%s'), '') AS published_at,
			DATE_FORMAT(n.created_at, '%Y-%m-%d %H:%i:%s') AS created_at,
			DATE_FORMAT(n.updated_at, '%Y-%m-%d %H:%i:%s') AS updated_at,
			COALESCE(tc.target_user_count, 0) AS target_user_count,
			COALESCE(NULLIF(cu.nickname, ''), cu.username, '') AS created_by_name,
			COALESCE(NULLIF(pu.nickname, ''), pu.username, '') AS published_by_name
		FROM notifications n
		LEFT JOIN (
			SELECT notification_id, COUNT(*) AS target_user_count
			FROM notification_target_users
			GROUP BY notification_id
		) tc ON tc.notification_id = n.id
		LEFT JOIN users cu ON cu.id = n.created_by
		LEFT JOIN users pu ON pu.id = n.published_by
		WHERE `+whereSQL+`
		ORDER BY n.created_at DESC, n.id DESC
		LIMIT ? OFFSET ?
	`, listArgs...).Scan(&rows)

	var total int64
	h.db.Raw(`SELECT COUNT(*) FROM notifications n WHERE `+whereSQL, args...).Scan(&total)

	c.JSON(http.StatusOK, model.NewPageResult(rows, total, page, size))
}

func (h *NotificationHandler) Get(c *gin.Context) {
	id := c.Param("id")

	var row model.NotificationDetail
	err := h.db.Raw(`
		SELECT
			n.id,
			n.title,
			COALESCE(n.summary, '') AS summary,
			n.content,
			n.content_format,
			n.category,
			n.priority,
			COALESCE(n.popup_type, 'ONCE') AS popup_type,
			n.receiver_type,
			n.status,
			COALESCE(n.action_text, '') AS action_text,
			COALESCE(n.action_url, '') AS action_url,
			COALESCE(DATE_FORMAT(n.publish_time, '%Y-%m-%d %H:%i:%s'), '') AS publish_time,
			COALESCE(DATE_FORMAT(n.expire_time, '%Y-%m-%d %H:%i:%s'), '') AS expire_time,
			COALESCE(DATE_FORMAT(n.published_at, '%Y-%m-%d %H:%i:%s'), '') AS published_at,
			DATE_FORMAT(n.created_at, '%Y-%m-%d %H:%i:%s') AS created_at,
			DATE_FORMAT(n.updated_at, '%Y-%m-%d %H:%i:%s') AS updated_at,
			COALESCE(tc.target_user_count, 0) AS target_user_count,
			COALESCE(NULLIF(cu.nickname, ''), cu.username, '') AS created_by_name,
			COALESCE(NULLIF(pu.nickname, ''), pu.username, '') AS published_by_name
		FROM notifications n
		LEFT JOIN (
			SELECT notification_id, COUNT(*) AS target_user_count
			FROM notification_target_users
			GROUP BY notification_id
		) tc ON tc.notification_id = n.id
		LEFT JOIN users cu ON cu.id = n.created_by
		LEFT JOIN users pu ON pu.id = n.published_by
		WHERE n.id = ?
		LIMIT 1
	`, id).Scan(&row).Error
	if err != nil || row.ID == 0 {
		c.JSON(http.StatusNotFound, gin.H{"message": "通知不存在"})
		return
	}

	targetUsers := make([]model.NotificationUserOption, 0)
	h.db.Raw(`
		SELECT
			u.id AS value,
			COALESCE(NULLIF(u.nickname, ''), u.username) AS label
		FROM notification_target_users ntu
		JOIN users u ON u.id = ntu.user_id
		WHERE ntu.notification_id = ?
		ORDER BY u.id ASC
	`, id).Scan(&targetUsers)

	row.TargetUsers = targetUsers
	row.TargetUserIDs = make([]int64, 0, len(targetUsers))
	for _, option := range targetUsers {
		row.TargetUserIDs = append(row.TargetUserIDs, option.Value)
	}

	c.JSON(http.StatusOK, row)
}

func (h *NotificationHandler) Create(c *gin.Context) {
	var payload notificationPayload
	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "参数错误"})
		return
	}

	if err := validateNotificationPayload(payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
		return
	}

	adminID, err := h.currentAdminID(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"message": err.Error()})
		return
	}

	publishTime, expireTime, err := parseNotificationTimes(payload.PublishTime, payload.ExpireTime)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
		return
	}

	notification := model.Notification{
		Title:         strings.TrimSpace(payload.Title),
		Summary:       strings.TrimSpace(payload.Summary),
		Content:       strings.TrimSpace(payload.Content),
		ContentFormat: "HTML",
		Category:      normalizeNotificationCategory(payload.Category),
		Priority:      payload.Priority,
		PopupType:     normalizePopupType(payload.PopupType),
		ReceiverType:  normalizeReceiverType(payload.ReceiverType),
		Status:        "DRAFT",
		ActionText:    strings.TrimSpace(payload.ActionText),
		ActionURL:     strings.TrimSpace(payload.ActionURL),
		PublishTime:   publishTime,
		ExpireTime:    expireTime,
		CreatedBy:     adminID,
	}

	targetUserIDs := normalizeTargetUserIDs(payload.TargetUserIDs)

	tx := h.db.Begin()
	if err := tx.Create(&notification).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"message": "创建通知失败"})
		return
	}

	if err := saveNotificationTargets(tx, notification.ID, notification.ReceiverType, targetUserIDs); err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"message": "保存通知目标失败"})
		return
	}

	if err := tx.Commit().Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "创建通知失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"id": notification.ID, "message": "通知已创建"})
}

func (h *NotificationHandler) Update(c *gin.Context) {
	var payload notificationPayload
	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "参数错误"})
		return
	}

	if err := validateNotificationPayload(payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
		return
	}

	id := c.Param("id")
	publishTime, expireTime, err := parseNotificationTimes(payload.PublishTime, payload.ExpireTime)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
		return
	}

	targetUserIDs := normalizeTargetUserIDs(payload.TargetUserIDs)

	tx := h.db.Begin()
	var notification model.Notification
	if err := tx.First(&notification, "id = ?", id).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusNotFound, gin.H{"message": "通知不存在"})
		return
	}

	notification.Title = strings.TrimSpace(payload.Title)
	notification.Summary = strings.TrimSpace(payload.Summary)
	notification.Content = strings.TrimSpace(payload.Content)
	notification.Category = normalizeNotificationCategory(payload.Category)
	notification.Priority = payload.Priority
	notification.PopupType = normalizePopupType(payload.PopupType)
	notification.ReceiverType = normalizeReceiverType(payload.ReceiverType)
	notification.ActionText = strings.TrimSpace(payload.ActionText)
	notification.ActionURL = strings.TrimSpace(payload.ActionURL)
	notification.PublishTime = publishTime
	notification.ExpireTime = expireTime

	if err := tx.Save(&notification).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"message": "更新通知失败"})
		return
	}

	if err := saveNotificationTargets(tx, notification.ID, notification.ReceiverType, targetUserIDs); err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"message": "保存通知目标失败"})
		return
	}

	if err := tx.Commit().Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "更新通知失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "通知已更新"})
}

func (h *NotificationHandler) Publish(c *gin.Context) {
	id := c.Param("id")
	adminID, err := h.currentAdminID(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"message": err.Error()})
		return
	}

	result := h.db.Exec(`
		UPDATE notifications
		SET status = 'PUBLISHED',
			published_by = ?,
			published_at = NOW(),
			publish_time = COALESCE(publish_time, NOW()),
			updated_at = NOW()
		WHERE id = ?
	`, adminID, id)
	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "发布通知失败"})
		return
	}
	if result.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"message": "通知不存在"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "通知已发布"})
}

func (h *NotificationHandler) Revoke(c *gin.Context) {
	id := c.Param("id")

	result := h.db.Exec(`
		UPDATE notifications
		SET status = 'REVOKED',
			updated_at = NOW()
		WHERE id = ?
	`, id)
	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "撤回通知失败"})
		return
	}
	if result.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"message": "通知不存在"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "通知已撤回"})
}

func (h *NotificationHandler) currentAdminID(c *gin.Context) (int64, error) {
	username := strings.TrimSpace(c.GetString("username"))
	if username == "" {
		return 0, errors.New("登录状态已失效")
	}

	var adminID int64
	if err := h.db.Raw("SELECT id FROM users WHERE username = ? LIMIT 1", username).Scan(&adminID).Error; err != nil {
		return 0, errors.New("读取当前管理员失败")
	}
	if adminID == 0 {
		return 0, errors.New("当前管理员不存在")
	}
	return adminID, nil
}

func validateNotificationPayload(payload notificationPayload) error {
	if strings.TrimSpace(payload.Title) == "" {
		return errors.New("请输入通知标题")
	}
	if strings.TrimSpace(payload.Content) == "" {
		return errors.New("请输入通知正文")
	}

	receiverType := normalizeReceiverType(payload.ReceiverType)
	if receiverType == "USER" && len(normalizeTargetUserIDs(payload.TargetUserIDs)) == 0 {
		return errors.New("指定用户通知至少选择一个用户")
	}

	return nil
}

func normalizeReceiverType(raw string) string {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "USER":
		return "USER"
	default:
		return "ALL"
	}
}

func normalizePopupType(raw string) string {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "NONE":
		return "NONE"
	case "DAILY":
		return "DAILY"
	default:
		return "ONCE"
	}
}

func normalizeNotificationCategory(raw string) string {
	value := strings.ToUpper(strings.TrimSpace(raw))
	switch value {
	case "ACTIVITY", "CREDIT", "SECURITY", "OTHER":
		return value
	default:
		return "SYSTEM"
	}
}

func normalizeTargetUserIDs(ids []int64) []int64 {
	if len(ids) == 0 {
		return nil
	}

	seen := make(map[int64]struct{}, len(ids))
	result := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		result = append(result, id)
	}

	sort.Slice(result, func(i, j int) bool { return result[i] < result[j] })
	return result
}

func parseNotificationTimes(publishRaw, expireRaw *string) (*time.Time, *time.Time, error) {
	publishTime, err := parseOptionalTime(publishRaw)
	if err != nil {
		return nil, nil, err
	}

	expireTime, err := parseOptionalTime(expireRaw)
	if err != nil {
		return nil, nil, err
	}

	if publishTime != nil && expireTime != nil && !expireTime.After(*publishTime) {
		return nil, nil, errors.New("过期时间必须晚于生效时间")
	}

	return publishTime, expireTime, nil
}

func parseOptionalTime(raw *string) (*time.Time, error) {
	if raw == nil {
		return nil, nil
	}

	value := strings.TrimSpace(*raw)
	if value == "" {
		return nil, nil
	}

	layouts := []string{
		time.RFC3339,
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05",
	}
	for _, layout := range layouts {
		parsed, err := time.Parse(layout, value)
		if err == nil {
			return &parsed, nil
		}
	}

	return nil, errors.New("时间格式无效")
}

func saveNotificationTargets(tx *gorm.DB, notificationID int64, receiverType string, userIDs []int64) error {
	if err := tx.Where("notification_id = ?", notificationID).Delete(&model.NotificationTargetUser{}).Error; err != nil {
		return err
	}

	if receiverType != "USER" || len(userIDs) == 0 {
		return nil
	}

	rows := make([]model.NotificationTargetUser, 0, len(userIDs))
	for _, userID := range userIDs {
		rows = append(rows, model.NotificationTargetUser{
			NotificationID: notificationID,
			UserID:         userID,
		})
	}
	return tx.Create(&rows).Error
}
