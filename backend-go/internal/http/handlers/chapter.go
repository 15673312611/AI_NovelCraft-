package handlers

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"novel-backend-go/internal/http/middleware"
	"novel-backend-go/internal/http/response"
	"novel-backend-go/internal/service"
)

type ChapterHandler struct {
	services *service.Services
}

func NewChapterHandler(services *service.Services) *ChapterHandler {
	return &ChapterHandler{services: services}
}

func (h *ChapterHandler) Get(c *gin.Context) {
	id := paramInt64(c, "chapterId")
	chapter, err := h.services.Chapter.GetByID(id)
	if err != nil {
		response.Error(c, http.StatusNotFound, "章节不存在")
		return
	}
	if !requireChapterOwner(c, h.services, id) {
		return
	}
	c.JSON(http.StatusOK, chapter)
}

func (h *ChapterHandler) GetSummary(c *gin.Context) {
	id := paramInt64(c, "chapterId")
	result, err := h.services.Chapter.GetSummary(id)
	if err != nil {
		response.Error(c, http.StatusNotFound, "章节不存在")
		return
	}
	if !requireChapterOwner(c, h.services, id) {
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *ChapterHandler) ListByNovel(c *gin.Context) {
	novelID := paramInt64(c, "novelId")
	if !requireNovelOwner(c, h.services, novelID) {
		return
	}
	summary := c.DefaultQuery("summary", "false") == "true"
	rows, err := h.services.Chapter.ListByNovel(novelID, summary)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err.Error())
		return
	}
	c.JSON(http.StatusOK, rows)
}

func (h *ChapterHandler) Create(c *gin.Context) {
	var payload map[string]any
	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误", "message": err.Error()})
		return
	}
	if novelID := pickCompatInt64(payload["novelId"], 0); novelID > 0 && !requireNovelOwner(c, h.services, novelID) {
		return
	}
	result, err := h.services.Chapter.Create(payload)
	if err != nil {
		message := err.Error()
		errorType := "业务错误"
		if strings.Contains(message, "不能为空") {
			errorType = "参数错误"
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": errorType, "message": message})
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *ChapterHandler) Update(c *gin.Context) {
	id := paramInt64(c, "chapterId")
	var payload map[string]any
	if err := c.ShouldBindJSON(&payload); err != nil {
		response.Error(c, http.StatusBadRequest, "参数错误")
		return
	}
	if _, err := h.services.Chapter.GetByID(id); err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	owns, err := h.services.Chapter.OwnsChapter(id, middleware.CurrentUserID(c))
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	if !owns {
		response.Error(c, http.StatusForbidden, "无权限修改该章节")
		return
	}
	result, err := h.services.Chapter.Update(id, payload)
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *ChapterHandler) Delete(c *gin.Context) {
	id := paramInt64(c, "chapterId")
	if _, err := h.services.Chapter.GetByID(id); err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	owns, err := h.services.Chapter.OwnsChapter(id, middleware.CurrentUserID(c))
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	if !owns {
		response.Error(c, http.StatusForbidden, "无权限删除该章节")
		return
	}
	if err := h.services.Chapter.Delete(id); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.Status(http.StatusNotFound)
			return
		}
		c.Status(http.StatusInternalServerError)
		return
	}
	c.Status(http.StatusOK)
}
