package handlers

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"novel-backend-go/internal/service"
)

type ReferenceHandler struct {
	services *service.Services
}

func NewReferenceHandler(services *service.Services) *ReferenceHandler {
	return &ReferenceHandler{services: services}
}

func (h *ReferenceHandler) List(c *gin.Context) {
	novelID, _ := strconv.ParseInt(c.Param("novelId"), 10, 64)
	if !requireNovelOwner(c, h.services, novelID) {
		return
	}
	result, err := h.services.Reference.ListByNovel(novelID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": result})
}

func (h *ReferenceHandler) Get(c *gin.Context) {
	novelID, _ := strconv.ParseInt(c.Param("novelId"), 10, 64)
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	if !requireNovelOwner(c, h.services, novelID) {
		return
	}
	result, err := h.services.Reference.GetByNovelAndID(novelID, id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": result})
}

func (h *ReferenceHandler) Upload(c *gin.Context) {
	novelID, _ := strconv.ParseInt(c.Param("novelId"), 10, 64)
	if !requireNovelOwner(c, h.services, novelID) {
		return
	}
	result, err := h.services.Reference.Upload(novelID, c.Request)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": result, "message": "Reference file uploaded successfully"})
}

func (h *ReferenceHandler) Delete(c *gin.Context) {
	novelID, _ := strconv.ParseInt(c.Param("novelId"), 10, 64)
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	if !requireNovelOwner(c, h.services, novelID) {
		return
	}
	if err := h.services.Reference.Delete(novelID, id); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "Reference file deleted successfully"})
}
