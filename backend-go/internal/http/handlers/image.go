package handlers

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"novel-backend-go/internal/http/middleware"
	"novel-backend-go/internal/http/response"
	"novel-backend-go/internal/service"
)

type ImageHandler struct {
	services *service.Services
}

func NewImageHandler(services *service.Services) *ImageHandler {
	return &ImageHandler{services: services}
}

func (h *ImageHandler) ListAvailableImageModels(c *gin.Context) {
	models, err := h.services.Image.ListAvailableImageModels(c.Request.Context())
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    models,
	})
}

func (h *ImageHandler) GenerateCover(c *gin.Context) {
	var req service.GenerateCoverRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "请求参数解析失败")
		return
	}

	userID := middleware.CurrentUserID(c)
	res, err := h.services.Image.GenerateCover(c.Request.Context(), userID, req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    res,
		"message": "封面生成成功",
	})
}

func (h *ImageHandler) TestCoverPrompt(c *gin.Context) {
	var req service.GenerateCoverRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "请求参数解析失败")
		return
	}

	userID := middleware.CurrentUserID(c)
	rawOutput, err := h.services.Image.TestCoverPrompt(c.Request.Context(), userID, req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data": gin.H{
			"rawOutput": rawOutput,
		},
	})
}

func (h *ImageHandler) GetCoverHistory(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("size", "20"))
	userID := middleware.CurrentUserID(c)

	list, total, err := h.services.Image.GetCoverHistory(c.Request.Context(), userID, page, size)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err.Error())
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data": gin.H{
			"records": list,
			"total":   total,
			"page":    page,
			"size":    size,
		},
	})
}

func (h *ImageHandler) ApplyCoverToNovel(c *gin.Context) {
	novelID := paramInt64(c, "novelId")
	var payload struct {
		ImageURL string `json:"imageUrl"`
	}
	if err := c.ShouldBindJSON(&payload); err != nil {
		response.Error(c, http.StatusBadRequest, "参数解析错误")
		return
	}

	userID := middleware.CurrentUserID(c)
	if err := h.services.Image.ApplyCoverToNovel(c.Request.Context(), userID, novelID, payload.ImageURL); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "封面应用成功",
	})
}

func (h *ImageHandler) GetNovelCover(c *gin.Context) {
	novelID := paramInt64(c, "novelId")
	userID := middleware.CurrentUserID(c)
	data, mimeType, err := h.services.Image.GetNovelCover(c.Request.Context(), userID, novelID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.Data(http.StatusOK, mimeType, data)
}

func (h *ImageHandler) GetNovelCoverPublic(c *gin.Context) {
	novelID := paramInt64(c, "novelId")
	data, mimeType, err := h.services.Image.GetNovelCoverPublic(c.Request.Context(), novelID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.Header("Cache-Control", "private, max-age=86400")
	c.Data(http.StatusOK, mimeType, data)
}
