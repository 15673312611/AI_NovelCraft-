package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"novel-backend-go/internal/service"
)

type FolderHandler struct {
	services *service.Services
}

func NewFolderHandler(services *service.Services) *FolderHandler {
	return &FolderHandler{services: services}
}

func (h *FolderHandler) List(c *gin.Context) {
	novelID := paramInt64(c, "novelId")
	if !requireNovelOwner(c, h.services, novelID) {
		return
	}
	result, err := h.services.Folder.ListByNovel(novelID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": result})
}

func (h *FolderHandler) Create(c *gin.Context) {
	novelID := paramInt64(c, "novelId")
	if !requireNovelOwner(c, h.services, novelID) {
		return
	}
	var payload map[string]any
	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "参数错误"})
		return
	}
	result, err := h.services.Folder.Create(novelID, payload)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": result})
}

func (h *FolderHandler) Update(c *gin.Context) {
	folderID := paramInt64(c, "folderId")
	if !requireFolderOwner(c, h.services, folderID) {
		return
	}
	var payload map[string]any
	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "参数错误"})
		return
	}
	result, err := h.services.Folder.Update(folderID, payload)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": result})
}

func (h *FolderHandler) Delete(c *gin.Context) {
	folderID := paramInt64(c, "folderId")
	if !requireFolderOwner(c, h.services, folderID) {
		return
	}
	if err := h.services.Folder.Delete(folderID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "文件夹删除成功"})
}
