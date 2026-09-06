package handlers

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"novel-backend-go/internal/http/response"
	"novel-backend-go/internal/service"
)

type OutlineHandler struct {
	services *service.Services
}

func NewOutlineHandler(services *service.Services) *OutlineHandler {
	return &OutlineHandler{services: services}
}

func (h *OutlineHandler) GetByNovelID(c *gin.Context) {
	novelID, _ := strconv.ParseInt(c.Param("novelId"), 10, 64)
	if !requireNovelOwner(c, h.services, novelID) {
		return
	}
	result, err := h.services.Outline.GetByNovelID(novelID)
	if err != nil {
		response.Error(c, http.StatusNotFound, "大纲不存在")
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *OutlineHandler) UpdateByNovelID(c *gin.Context) {
	novelID, _ := strconv.ParseInt(c.Param("novelId"), 10, 64)
	if !requireNovelOwner(c, h.services, novelID) {
		return
	}
	var payload map[string]any
	if err := c.ShouldBindJSON(&payload); err != nil {
		response.Error(c, http.StatusBadRequest, "参数错误")
		return
	}
	result, err := h.services.Outline.UpdateByNovelID(novelID, payload)
	if err != nil {
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	c.JSON(http.StatusOK, result)
}
