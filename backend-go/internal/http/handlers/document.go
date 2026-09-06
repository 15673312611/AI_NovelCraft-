package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"novel-backend-go/internal/service"
)

type DocumentHandler struct {
	services *service.Services
}

func NewDocumentHandler(services *service.Services) *DocumentHandler {
	return &DocumentHandler{services: services}
}

func (h *DocumentHandler) ListByFolder(c *gin.Context) {
	folderID := paramInt64(c, "folderId")
	if !requireFolderOwner(c, h.services, folderID) {
		return
	}
	summary := c.DefaultQuery("summary", "true") != "false"
	result, err := h.services.Document.ListByFolder(folderID, summary)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": result})
}

func (h *DocumentHandler) Get(c *gin.Context) {
	id := paramInt64(c, "documentId")
	if !requireDocumentOwner(c, h.services, id) {
		return
	}
	result, err := h.services.Document.GetByID(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": result})
}

func (h *DocumentHandler) Create(c *gin.Context) {
	folderID := paramInt64(c, "folderId")
	if !requireFolderOwner(c, h.services, folderID) {
		return
	}
	var payload map[string]any
	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "参数错误"})
		return
	}
	result, err := h.services.Document.Create(folderID, payload)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": result})
}

func (h *DocumentHandler) Update(c *gin.Context) {
	id := paramInt64(c, "documentId")
	if !requireDocumentOwner(c, h.services, id) {
		return
	}
	var payload map[string]any
	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "参数错误"})
		return
	}
	result, err := h.services.Document.Update(id, payload)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": result})
}

func (h *DocumentHandler) AutoSave(c *gin.Context) {
	id := paramInt64(c, "documentId")
	if !requireDocumentOwner(c, h.services, id) {
		return
	}
	var payload struct {
		Content string `json:"content"`
	}
	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "参数错误"})
		return
	}
	if err := h.services.Document.AutoSave(id, payload.Content); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "自动保存成功"})
}

func (h *DocumentHandler) Delete(c *gin.Context) {
	id := paramInt64(c, "documentId")
	if !requireDocumentOwner(c, h.services, id) {
		return
	}
	if err := h.services.Document.Delete(id); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "文档删除成功"})
}

func (h *DocumentHandler) Search(c *gin.Context) {
	novelID := paramInt64(c, "novelId")
	if !requireNovelOwner(c, h.services, novelID) {
		return
	}
	keyword := c.Query("keyword")
	result, err := h.services.Document.SearchByNovel(novelID, keyword)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": result})
}

func (h *DocumentHandler) InitDefaultFolders(c *gin.Context) {
	novelID := paramInt64(c, "novelId")
	if !requireNovelOwner(c, h.services, novelID) {
		return
	}
	if err := h.services.Folder.InitDefaultFolders(novelID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "写作工作室初始化成功"})
}
