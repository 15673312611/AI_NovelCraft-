package handlers

import (
	"novel-backend-go/internal/http/middleware"
	"novel-backend-go/internal/model"

	"github.com/gin-gonic/gin"
)

// InviteInfo 返回当前用户的邀请码、统计与规则摘要。
func (h *CompatHandler) InviteInfo(c *gin.Context) {
	userID := middleware.CurrentUserID(c)
	if h.services.Invite == nil {
		resultError(c, "邀请功能未初始化")
		return
	}
	info, err := h.services.Invite.GetInviteSummary(userID)
	if err != nil {
		resultError(c, err.Error())
		return
	}
	resultSuccess(c, info)
}

// InviteRecords 返回当前用户的邀请记录（分页）。
func (h *CompatHandler) InviteRecords(c *gin.Context) {
	userID := middleware.CurrentUserID(c)
	if h.services.Invite == nil {
		resultError(c, "邀请功能未初始化")
		return
	}
	page := queryInt(c, "page", 0)
	if page < 0 {
		page = 0
	}
	size := queryInt(c, "size", 20)
	if size <= 0 {
		size = 20
	}
	if size > 100 {
		size = 100
	}
	rows, total := h.services.Invite.GetInviteRecords(userID, page, size)
	pageResult := model.NewPageResult(rows, total, page, size)
	resultSuccess(c, gin.H{
		"content":       pageResult.Content,
		"totalElements": pageResult.TotalElements,
		"totalPages":    pageResult.TotalPages,
		"currentPage":   pageResult.Number,
		"size":          pageResult.Size,
	})
}
