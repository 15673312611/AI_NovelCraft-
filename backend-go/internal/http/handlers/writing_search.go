package handlers

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"novel-backend-go/internal/service"
)

func writingSearchError(c *gin.Context, err error) {
	status := http.StatusInternalServerError
	if errors.Is(err, service.ErrWritingSearchChanged) {
		status = http.StatusConflict
	}
	if errors.Is(err, service.ErrWritingSearchInput) {
		status = http.StatusBadRequest
	}
	c.JSON(status, gin.H{"success": false, "message": err.Error()})
}

func (h *DocumentHandler) SearchWriting(c *gin.Context) {
	novelID := paramInt64(c, "novelId")
	if !requireNovelOwner(c, h.services, novelID) {
		return
	}
	result, err := h.services.Document.SearchWriting(novelID, c.Query("keyword"))
	if err != nil {
		writingSearchError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": result})
}

func (h *DocumentHandler) ReplaceWriting(c *gin.Context) {
	novelID := paramInt64(c, "novelId")
	if !requireNovelOwner(c, h.services, novelID) {
		return
	}
	var payload struct {
		Keyword     string  `json:"keyword" binding:"required"`
		Replacement *string `json:"replacement" binding:"required"`
		Revision    string  `json:"revision" binding:"required"`
	}
	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "请提供查找内容、替换内容和搜索版本"})
		return
	}
	result, err := h.services.Document.ReplaceWriting(novelID, payload.Keyword, *payload.Replacement, payload.Revision)
	if err != nil {
		writingSearchError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": result})
}
