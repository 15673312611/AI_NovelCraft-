package handler

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	mysqlDriver "github.com/go-sql-driver/mysql"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"novel-admin/model"
)

type UserHandler struct {
	db     *gorm.DB
	schema *schemaInspector
}

func NewUserHandler(db *gorm.DB) *UserHandler {
	return &UserHandler{db: db, schema: newSchemaInspector(db)}
}

func (h *UserHandler) List(c *gin.Context) {
	page := queryIntDefault(c, "page", 1)
	size := queryIntDefault(c, "size", 10)
	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = 10
	}
	if size > 200 {
		size = 200
	}

	keyword := strings.TrimSpace(c.Query("keyword"))
	status := strings.ToUpper(strings.TrimSpace(c.Query("status")))
	role := strings.ToUpper(strings.TrimSpace(c.Query("role")))
	offset := (page - 1) * size

	var rows []model.UserDTO
	var total int64

	if !h.schema.TableExists("users") {
		c.JSON(http.StatusOK, model.NewPageResult([]model.UserDTO{}, 0, page, size))
		return
	}

	creditSelect, creditJoin := h.userCreditListSQL()
	authSelect, authJoin := h.userAuthListSQL()
	keywordCols := []string{"u.username", "u.email", "CAST(u.id AS CHAR)"}
	if h.schema.TableExists("user_auth_activity_logs") {
		keywordCols = append(keywordCols,
			"last_auth.ip_address",
			"register_auth.ip_address",
			"last_auth.browser_id",
			"last_auth.fingerprint_hash",
		)
	}

	whereParts := []string{"1=1"}
	args := make([]interface{}, 0, 8)
	if keyword != "" {
		likeKeyword := "%" + keyword + "%"
		keywordParts := make([]string, 0, len(keywordCols))
		for _, col := range keywordCols {
			keywordParts = append(keywordParts, col+" LIKE ?")
		}
		whereParts = append(whereParts, "("+strings.Join(keywordParts, " OR ")+")")
		for range keywordCols {
			args = append(args, likeKeyword)
		}
	}
	if status != "" {
		whereParts = append(whereParts, "u.status = ?")
		args = append(args, status)
	}
	if role != "" {
		if h.schema.TableExists("user_roles") && h.schema.TableExists("roles") {
			whereParts = append(whereParts, "(u.role = ? OR EXISTS (SELECT 1 FROM user_roles ur JOIN roles r ON r.id = ur.role_id WHERE ur.user_id = u.id AND r.name = ?))")
			args = append(args, role, role)
		} else {
			whereParts = append(whereParts, "u.role = ?")
			args = append(args, role)
		}
	}
	whereSQL := strings.Join(whereParts, " AND ")

	rolesSelect := "u.role AS roles"
	if h.schema.TableExists("user_roles") && h.schema.TableExists("roles") {
		rolesSelect = "COALESCE((SELECT GROUP_CONCAT(DISTINCT r.name) FROM user_roles ur JOIN roles r ON r.id = ur.role_id WHERE ur.user_id = u.id), u.role) AS roles"
	}

	listArgs := append([]interface{}{}, args...)
	listArgs = append(listArgs, size, offset)
	q := h.db.Raw(`SELECT u.id, u.username, u.email, u.nickname, u.avatar_url,
		u.status, u.created_at, u.updated_at, u.last_login_at,
		`+rolesSelect+`,
		(SELECT COUNT(*) FROM novels WHERE created_by = u.id) as novel_count,
		(SELECT COUNT(*) FROM ai_tasks WHERE user_id = u.id) as ai_task_count,
		`+creditSelect+`,
		`+authSelect+`
		FROM users u
		`+creditJoin+`
		`+authJoin+`
		WHERE `+whereSQL+`
		ORDER BY u.created_at DESC LIMIT ? OFFSET ?`, listArgs...)
	if err := q.Scan(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "加载用户列表失败"})
		return
	}

	countQ := `SELECT COUNT(*)
		FROM users u
		` + authJoin + `
		WHERE ` + whereSQL
	if err := h.db.Raw(countQ, args...).Scan(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "统计用户总数失败"})
		return
	}

	c.JSON(http.StatusOK, model.NewPageResult(rows, total, page, size))
}

func (h *UserHandler) Summary(c *gin.Context) {
	if !h.schema.TableExists("users") {
		c.JSON(http.StatusOK, gin.H{
			"total":         int64(0),
			"active":        int64(0),
			"admins":        int64(0),
			"totalBalance":  float64(0),
			"highGiftUsers": int64(0),
		})
		return
	}

	var total, active, admins, highGiftUsers int64
	var totalBalance float64
	h.db.Raw("SELECT COUNT(*) FROM users").Scan(&total)
	h.db.Raw("SELECT COUNT(*) FROM users WHERE status = 'ACTIVE'").Scan(&active)

	if h.schema.TableExists("user_roles") && h.schema.TableExists("roles") {
		h.db.Raw(`
			SELECT COUNT(DISTINCT u.id)
			FROM users u
			LEFT JOIN user_roles ur ON ur.user_id = u.id
			LEFT JOIN roles r ON r.id = ur.role_id
			WHERE u.role = 'ADMIN' OR r.name = 'ADMIN'
		`).Scan(&admins)
	} else {
		h.db.Raw("SELECT COUNT(*) FROM users WHERE role = 'ADMIN'").Scan(&admins)
	}

	if h.schema.TableExists("user_credits") {
		balanceExpr := "COALESCE(balance, 0)"
		if h.schema.ColumnExists("user_credits", "daily_free_balance") {
			balanceExpr = "COALESCE(balance, 0) + COALESCE(daily_free_balance, 0)"
		}
		h.db.Raw("SELECT COALESCE(SUM(" + balanceExpr + "), 0) FROM user_credits").Scan(&totalBalance)

		if h.schema.ColumnExists("user_credits", "total_gifted") {
			h.db.Raw("SELECT COUNT(*) FROM user_credits WHERE COALESCE(total_gifted, 0) >= 1000000").Scan(&highGiftUsers)
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"total":         total,
		"active":        active,
		"admins":        admins,
		"totalBalance":  totalBalance,
		"highGiftUsers": highGiftUsers,
	})
}

func (h *UserHandler) DeviceClusters(c *gin.Context) {
	page := queryIntDefault(c, "page", 1)
	size := queryIntDefault(c, "size", 20)
	minUsers := queryIntDefault(c, "minUsers", 2)
	days := queryIntDefault(c, "days", 30)
	keyword := strings.TrimSpace(c.Query("keyword"))
	groupBy := normalizeGroupBy(c.DefaultQuery("groupBy", "browser_id"))

	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = 20
	}
	if size > 200 {
		size = 200
	}
	if minUsers < 1 {
		minUsers = 1
	}
	if days < 1 {
		days = 30
	}

	if !h.tableExists("user_auth_activity_logs") {
		c.JSON(http.StatusOK, model.NewDeviceActivityClusterPageResult([]model.DeviceActivityCluster{}, 0, page, size, false))
		return
	}

	groupExpr := resolveGroupExpr(groupBy)
	offset := (page - 1) * size
	cutoff := time.Now().Add(-time.Duration(days) * 24 * time.Hour)

	whereParts := []string{
		groupExpr + " IS NOT NULL",
		groupExpr + " <> ''",
		"l.created_at >= ?",
	}
	args := []interface{}{cutoff}

	if keyword != "" {
		likeKeyword := "%" + keyword + "%"
		whereParts = append(whereParts, "("+strings.Join([]string{
			"u.username LIKE ?",
			"u.email LIKE ?",
			groupExpr + " LIKE ?",
			"l.ip_address LIKE ?",
		}, " OR ")+")")
		args = append(args, likeKeyword, likeKeyword, likeKeyword, likeKeyword)
	}

	baseSQL := `
		FROM user_auth_activity_logs l
		INNER JOIN users u ON u.id = l.user_id
		WHERE ` + strings.Join(whereParts, " AND ") + `
		GROUP BY ` + groupExpr + `
		HAVING COUNT(DISTINCT l.user_id) >= ?`

	countSQL := `SELECT COUNT(*) FROM (SELECT 1 ` + baseSQL + `) AS grouped_rows`
	countArgs := append([]interface{}{}, args...)
	countArgs = append(countArgs, minUsers)

	var total int64
	if err := h.db.Raw(countSQL, countArgs...).Scan(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "加载设备线索失败"})
		return
	}

	querySQL := `SELECT ? AS group_by,
		` + groupExpr + ` AS group_key,
		COUNT(DISTINCT l.user_id) AS unique_user_count,
		SUM(CASE WHEN l.event_type = 'REGISTER' THEN 1 ELSE 0 END) AS register_count,
		SUM(CASE WHEN l.event_type = 'LOGIN' THEN 1 ELSE 0 END) AS login_count,
		MIN(l.created_at) AS first_seen_at,
		MAX(l.created_at) AS last_seen_at,
		COALESCE(GROUP_CONCAT(DISTINCT u.username ORDER BY u.username SEPARATOR ', '), '') AS usernames,
		COALESCE(GROUP_CONCAT(DISTINCT CAST(u.id AS CHAR) ORDER BY u.id SEPARATOR ','), '') AS user_ids,
		COALESCE(MAX(NULLIF(l.ip_address, '')), '') AS sample_ip,
		COALESCE(MAX(NULLIF(l.user_agent, '')), '') AS sample_user_agent
	` + baseSQL + `
		ORDER BY unique_user_count DESC, register_count DESC, last_seen_at DESC
		LIMIT ? OFFSET ?`

	queryArgs := []interface{}{groupBy}
	queryArgs = append(queryArgs, args...)
	queryArgs = append(queryArgs, minUsers, size, offset)

	var rows []model.DeviceActivityCluster
	if err := h.db.Raw(querySQL, queryArgs...).Scan(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "加载设备线索失败"})
		return
	}

	c.JSON(http.StatusOK, model.NewDeviceActivityClusterPageResult(rows, total, page, size, true))
}

func (h *UserHandler) Get(c *gin.Context) {
	id := c.Param("id")
	var row model.UserDTO
	if !h.schema.TableExists("users") {
		c.JSON(http.StatusNotFound, gin.H{"message": "用户表不存在"})
		return
	}
	creditSelect, creditJoin := h.userCreditListSQL()
	authSelect, authJoin := h.userAuthListSQL()
	rolesSelect := "u.role AS roles"
	if h.schema.TableExists("user_roles") && h.schema.TableExists("roles") {
		rolesSelect = "COALESCE((SELECT GROUP_CONCAT(DISTINCT r.name) FROM user_roles ur JOIN roles r ON r.id = ur.role_id WHERE ur.user_id = u.id), u.role) AS roles"
	}
	err := h.db.Raw(`SELECT u.id, u.username, u.email, u.nickname, u.avatar_url,
		u.status, u.created_at, u.updated_at, u.last_login_at,
		`+rolesSelect+`,
		(SELECT COUNT(*) FROM novels WHERE created_by = u.id) as novel_count,
		(SELECT COUNT(*) FROM ai_tasks WHERE user_id = u.id) as ai_task_count,
		`+creditSelect+`,
		`+authSelect+`
		FROM users u
		`+creditJoin+`
		`+authJoin+`
		WHERE u.id = ? LIMIT 1`, id).Scan(&row).Error
	if err != nil || row.ID == 0 {
		c.JSON(http.StatusNotFound, gin.H{"message": "用户不存在"})
		return
	}
	c.JSON(http.StatusOK, row)
}

func (h *UserHandler) Create(c *gin.Context) {
	var dto model.UserDTO
	if err := c.ShouldBindJSON(&dto); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "参数错误"})
		return
	}
	if strings.TrimSpace(dto.Username) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"message": "用户名不能为空"})
		return
	}
	if len(strings.TrimSpace(dto.Password)) < 6 {
		c.JSON(http.StatusBadRequest, gin.H{"message": "密码至少需要 6 个字符"})
		return
	}

	hashed, err := bcrypt.GenerateFromPassword([]byte(dto.Password), bcrypt.DefaultCost)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "密码加密失败"})
		return
	}
	status := dto.Status
	if status == "" {
		status = "ACTIVE"
	}
	primaryRole := primaryRoleFromCSV(dto.Roles)

	// Run the insert and the role links in one transaction so LAST_INSERT_ID()
	// is read on the same connection that performed the INSERT.
	err = h.db.Transaction(func(tx *gorm.DB) error {
		var userID int64
		if err := tx.Exec(`INSERT INTO users (username, email, password, nickname, role, status, created_at, updated_at)
			VALUES (?,?,?,?,?,?,NOW(),NOW())`, dto.Username, dto.Email, string(hashed), dto.Nickname, primaryRole, status).Error; err != nil {
			return err
		}
		if err := tx.Raw("SELECT LAST_INSERT_ID()").Scan(&userID).Error; err != nil {
			return err
		}
		for _, roleName := range splitRoleNames(dto.Roles) {
			if err := tx.Exec(`INSERT IGNORE INTO user_roles (user_id, role_id)
				SELECT ?, id FROM roles WHERE name = ?`, userID, roleName).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		var mysqlErr *mysqlDriver.MySQLError
		if errors.As(err, &mysqlErr) && mysqlErr.Number == 1062 {
			c.JSON(http.StatusConflict, gin.H{"message": "用户名已存在"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"message": "创建用户失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "创建成功"})
}

func (h *UserHandler) Update(c *gin.Context) {
	id := c.Param("id")
	var dto model.UserDTO
	if err := c.ShouldBindJSON(&dto); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "参数错误"})
		return
	}

	primaryRole := primaryRoleFromCSV(dto.Roles)
	h.db.Exec(`UPDATE users SET email=?, nickname=?, role=?, status=?, updated_at=NOW() WHERE id=?`,
		dto.Email, dto.Nickname, primaryRole, dto.Status, id)

	h.db.Exec("DELETE FROM user_roles WHERE user_id = ?", id)
	for _, roleName := range splitRoleNames(dto.Roles) {
		h.db.Exec(`INSERT IGNORE INTO user_roles (user_id, role_id)
			SELECT ?, id FROM roles WHERE name = ?`, id, roleName)
	}

	c.JSON(http.StatusOK, gin.H{"message": "更新成功"})
}

func (h *UserHandler) Delete(c *gin.Context) {
	id := c.Param("id")
	h.db.Exec("DELETE FROM user_roles WHERE user_id = ?", id)
	h.db.Exec("DELETE FROM users WHERE id = ?", id)
	c.JSON(http.StatusOK, gin.H{"message": "删除成功"})
}

func (h *UserHandler) Stats(c *gin.Context) {
	id := c.Param("id")
	var novelCount, aiTaskCount, totalWordCount int64
	h.db.Raw("SELECT COUNT(*) FROM novels WHERE created_by = ?", id).Scan(&novelCount)
	h.db.Raw("SELECT COUNT(*) FROM ai_tasks WHERE user_id = ?", id).Scan(&aiTaskCount)
	h.db.Raw("SELECT COALESCE(SUM(word_count),0) FROM chapters c JOIN novels n ON n.id=c.novel_id WHERE n.created_by=?", id).Scan(&totalWordCount)
	c.JSON(http.StatusOK, gin.H{
		"novelCount":     novelCount,
		"aiTaskCount":    aiTaskCount,
		"totalWordCount": totalWordCount,
	})
}

func (h *UserHandler) UpdatePassword(c *gin.Context) {
	id := c.Param("id")
	var req struct {
		Password string `json:"password" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || len(strings.TrimSpace(req.Password)) < 6 {
		c.JSON(http.StatusBadRequest, gin.H{"message": "新密码至少需要 6 个字符"})
		return
	}

	hashed, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "密码加密失败"})
		return
	}

	result := h.db.Exec("UPDATE users SET password = ?, updated_at = NOW() WHERE id = ?", string(hashed), id)
	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "更新密码失败"})
		return
	}
	if result.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"message": "用户不存在"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "密码修改成功"})
}

func (h *UserHandler) UpdateStatus(c *gin.Context) {
	id := c.Param("id")
	var req struct {
		Status string `json:"status" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "状态参数错误"})
		return
	}
	status := strings.ToUpper(strings.TrimSpace(req.Status))
	if status != "ACTIVE" && status != "INACTIVE" && status != "BANNED" {
		status = "ACTIVE"
	}

	result := h.db.Exec("UPDATE users SET status = ?, updated_at = NOW() WHERE id = ?", status, id)
	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "更新状态失败"})
		return
	}
	if result.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"message": "用户不存在"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "状态更新成功", "status": status})
}

func (h *UserHandler) BatchStatus(c *gin.Context) {
	var req struct {
		UserIDs []int64 `json:"userIds" binding:"required"`
		Status  string  `json:"status" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || len(req.UserIDs) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"message": "请选择至少一个用户"})
		return
	}
	status := strings.ToUpper(strings.TrimSpace(req.Status))
	if status != "ACTIVE" && status != "INACTIVE" && status != "BANNED" {
		status = "ACTIVE"
	}

	h.db.Exec("UPDATE users SET status = ?, updated_at = NOW() WHERE id IN (?)", status, req.UserIDs)
	c.JSON(http.StatusOK, gin.H{"message": "批量更新状态成功", "count": len(req.UserIDs)})
}

func (h *UserHandler) BatchGift(c *gin.Context) {
	var req struct {
		UserIDs     []int64 `json:"userIds" binding:"required"`
		Amount      float64 `json:"amount" binding:"required"`
		Description string  `json:"description"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || len(req.UserIDs) == 0 || req.Amount <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"message": "参数错误，字数金额必须大于 0"})
		return
	}
	if req.Amount > 100000000 {
		c.JSON(http.StatusBadRequest, gin.H{"message": "单次赠送额度超出限制"})
		return
	}

	desc := strings.TrimSpace(req.Description)
	if desc == "" {
		desc = "管理员批量赠送"
	}

	for _, uid := range req.UserIDs {
		var count int64
		h.db.Raw("SELECT COUNT(*) FROM user_credits WHERE user_id = ?", uid).Scan(&count)
		if count == 0 {
			h.db.Exec("INSERT INTO user_credits (user_id, balance, total_gifted, created_at, updated_at) VALUES (?, ?, ?, NOW(), NOW())", uid, req.Amount, req.Amount)
		} else {
			h.db.Exec("UPDATE user_credits SET balance = balance + ?, total_gifted = total_gifted + ?, updated_at = NOW() WHERE user_id = ?", req.Amount, req.Amount, uid)
		}

		if h.schema.TableExists("credit_transactions") {
			var balanceAfter float64
			h.db.Raw("SELECT balance FROM user_credits WHERE user_id = ?", uid).Scan(&balanceAfter)
			balanceBefore := balanceAfter - req.Amount
			h.db.Exec("INSERT INTO credit_transactions (user_id, type, amount, balance_before, balance_after, description, created_at) VALUES (?, 'GIFT', ?, ?, ?, ?, NOW())",
				uid, req.Amount, balanceBefore, balanceAfter, desc)
		}
	}

	c.JSON(http.StatusOK, gin.H{"message": "批量赠送成功", "count": len(req.UserIDs)})
}

func (h *UserHandler) BatchDelete(c *gin.Context) {
	var req struct {
		UserIDs []int64 `json:"userIds" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || len(req.UserIDs) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"message": "请选择至少一个用户"})
		return
	}

	h.db.Exec("DELETE FROM user_roles WHERE user_id IN (?)", req.UserIDs)
	h.db.Exec("DELETE FROM users WHERE id IN (?)", req.UserIDs)
	c.JSON(http.StatusOK, gin.H{"message": "批量删除成功", "count": len(req.UserIDs)})
}

func (h *UserHandler) Detail(c *gin.Context) {
	id := c.Param("id")
	var row model.UserDTO
	if !h.schema.TableExists("users") {
		c.JSON(http.StatusNotFound, gin.H{"message": "用户表不存在"})
		return
	}
	creditSelect, creditJoin := h.userCreditListSQL()
	authSelect, authJoin := h.userAuthListSQL()
	rolesSelect := "u.role AS roles"
	if h.schema.TableExists("user_roles") && h.schema.TableExists("roles") {
		rolesSelect = "COALESCE((SELECT GROUP_CONCAT(DISTINCT r.name) FROM user_roles ur JOIN roles r ON r.id = ur.role_id WHERE ur.user_id = u.id), u.role) AS roles"
	}
	err := h.db.Raw(`SELECT u.id, u.username, u.email, u.nickname, u.avatar_url,
		u.status, u.created_at, u.updated_at, u.last_login_at,
		`+rolesSelect+`,
		(SELECT COUNT(*) FROM novels WHERE created_by = u.id) as novel_count,
		(SELECT COUNT(*) FROM ai_tasks WHERE user_id = u.id) as ai_task_count,
		`+creditSelect+`,
		`+authSelect+`
		FROM users u
		`+creditJoin+`
		`+authJoin+`
		WHERE u.id = ? LIMIT 1`, id).Scan(&row).Error
	if err != nil || row.ID == 0 {
		c.JSON(http.StatusNotFound, gin.H{"message": "用户不存在"})
		return
	}

	var novels []map[string]interface{}
	if h.schema.TableExists("novels") {
		h.db.Raw("SELECT id, title, genre, status, word_count, chapter_count, created_at, updated_at FROM novels WHERE created_by = ? ORDER BY updated_at DESC LIMIT 5", id).Scan(&novels)
	}

	var tasks []map[string]interface{}
	if h.schema.TableExists("ai_tasks") {
		h.db.Raw("SELECT id, name, type, status, progress, actual_cost, created_at, completed_at FROM ai_tasks WHERE user_id = ? ORDER BY created_at DESC LIMIT 5", id).Scan(&tasks)
	}

	var authLogs []map[string]interface{}
	if h.schema.TableExists("user_auth_activity_logs") {
		h.db.Raw("SELECT id, event_type, ip_address, browser_id, fingerprint_hash, user_agent, created_at FROM user_auth_activity_logs WHERE user_id = ? ORDER BY id DESC LIMIT 10", id).Scan(&authLogs)
	}

	c.JSON(http.StatusOK, gin.H{
		"user":     row,
		"novels":   novels,
		"tasks":    tasks,
		"authLogs": authLogs,
	})
}

func (h *UserHandler) tableExists(tableName string) bool {
	return h.schema.TableExists(tableName)
}

func (h *UserHandler) userCreditListSQL() (string, string) {
	if !h.schema.TableExists("user_credits") {
		return `0 AS balance,
		0 AS total_recharged,
		0 AS total_consumed,
		0 AS total_gifted,
		0 AS frozen_amount,
		0 AS daily_free_balance`, ""
	}

	dailyFreeExpr := "0"
	if h.schema.ColumnExists("user_credits", "daily_free_balance") {
		dailyFreeExpr = "COALESCE(uc.daily_free_balance, 0)"
	}

	return `COALESCE(uc.balance, 0) AS balance,
		COALESCE(uc.total_recharged, 0) AS total_recharged,
		COALESCE(uc.total_consumed, 0) AS total_consumed,
		COALESCE(uc.total_gifted, 0) AS total_gifted,
		COALESCE(uc.frozen_amount, 0) AS frozen_amount,
		` + dailyFreeExpr + ` AS daily_free_balance`, "LEFT JOIN user_credits uc ON uc.user_id = u.id"
}

func (h *UserHandler) userAuthListSQL() (string, string) {
	if !h.schema.TableExists("user_auth_activity_logs") {
		return `'' AS last_login_ip,
		NULL AS last_auth_at,
		'' AS register_ip,
		'' AS browser_id,
		'' AS fingerprint_hash,
		'' AS auth_user_agent`, ""
	}

	return `COALESCE(last_auth.ip_address, '') AS last_login_ip,
		last_auth.created_at AS last_auth_at,
		COALESCE(register_auth.ip_address, '') AS register_ip,
		COALESCE(last_auth.browser_id, register_auth.browser_id, '') AS browser_id,
		COALESCE(last_auth.fingerprint_hash, register_auth.fingerprint_hash, '') AS fingerprint_hash,
		COALESCE(last_auth.user_agent, '') AS auth_user_agent`, `
		LEFT JOIN (
			SELECT l.*
			FROM user_auth_activity_logs l
			INNER JOIN (
				SELECT user_id, MAX(id) AS id
				FROM user_auth_activity_logs
				GROUP BY user_id
			) latest ON latest.id = l.id
		) last_auth ON last_auth.user_id = u.id
		LEFT JOIN (
			SELECT l.*
			FROM user_auth_activity_logs l
			INNER JOIN (
				SELECT user_id, MIN(id) AS id
				FROM user_auth_activity_logs
				WHERE event_type = 'REGISTER'
				GROUP BY user_id
			) first_register ON first_register.id = l.id
		) register_auth ON register_auth.user_id = u.id`
}

func resolveGroupExpr(groupBy string) string {
	switch groupBy {
	case "fingerprint_hash":
		return "l.fingerprint_hash"
	case "ip_address":
		return "l.ip_address"
	default:
		return "l.browser_id"
	}
}

func normalizeGroupBy(groupBy string) string {
	switch groupBy {
	case "fingerprint_hash", "ip_address":
		return groupBy
	default:
		return "browser_id"
	}
}

func queryIntDefault(c *gin.Context, key string, def int) int {
	v := c.Query(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

// keywordClause builds a parameterized LIKE filter. Column names must come from
// a whitelist (callers pass literal column expressions); the keyword is bound
// as a "?" argument so it can never break out of the string literal.
func keywordClause(keyword string, cols ...string) (string, []interface{}) {
	if keyword == "" {
		return "", nil
	}
	parts := make([]string, len(cols))
	args := make([]interface{}, len(cols))
	for i, col := range cols {
		parts[i] = col + " LIKE ?"
		args[i] = "%" + keyword + "%"
	}
	return " AND (" + strings.Join(parts, " OR ") + ")", args
}

func splitRoleNames(raw string) []string {
	parts := strings.Split(raw, ",")
	roles := make([]string, 0, len(parts))
	seen := make(map[string]struct{}, len(parts))

	for _, role := range parts {
		role = strings.ToUpper(strings.TrimSpace(role))
		if role == "" {
			continue
		}
		if _, exists := seen[role]; exists {
			continue
		}
		seen[role] = struct{}{}
		roles = append(roles, role)
	}

	return roles
}

func primaryRoleFromCSV(raw string) string {
	roles := splitRoleNames(raw)
	if len(roles) == 0 {
		return "USER"
	}
	for _, role := range roles {
		if role == "ADMIN" {
			return "ADMIN"
		}
	}
	return roles[0]
}
