package handlers

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"novel-backend-go/internal/http/middleware"
	"novel-backend-go/internal/http/response"
	"novel-backend-go/internal/service"
)

type NovelHandler struct {
	services *service.Services
}

func NewNovelHandler(services *service.Services) *NovelHandler {
	return &NovelHandler{services: services}
}

func (h *NovelHandler) List(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "0"))
	size, _ := strconv.Atoi(c.DefaultQuery("size", "10"))
	userID := middleware.CurrentUserID(c)
	result, err := h.services.Novel.ListByAuthor(userID, page, size)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err.Error())
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *NovelHandler) Get(c *gin.Context) {
	id := paramInt64(c, "novelId")
	novel, err := h.services.Novel.GetByID(id)
	if err != nil {
		response.Error(c, http.StatusNotFound, "小说不存在")
		return
	}
	userID := middleware.CurrentUserID(c)
	if novel.AuthorID != userID && novel.CreatedBy != userID {
		c.Status(http.StatusForbidden)
		return
	}
	c.JSON(http.StatusOK, novel)
}

func (h *NovelHandler) Create(c *gin.Context) {
	var payload map[string]any
	if err := c.ShouldBindJSON(&payload); err != nil {
		response.Error(c, http.StatusBadRequest, "参数错误")
		return
	}
	userID := middleware.CurrentUserID(c)
	novel, err := h.services.Novel.CreateSimple(userID, payload)
	if err != nil {
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	c.JSON(http.StatusOK, novel)
}

func (h *NovelHandler) Update(c *gin.Context) {
	id := paramInt64(c, "novelId")
	var payload map[string]any
	if err := c.ShouldBindJSON(&payload); err != nil {
		response.Error(c, http.StatusBadRequest, "参数错误")
		return
	}
	userID := middleware.CurrentUserID(c)
	novel, err := h.services.Novel.Update(id, userID, payload)
	if err != nil {
		if err.Error() == "无权操作该小说" {
			response.Error(c, http.StatusForbidden, err.Error())
			return
		}
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	c.JSON(http.StatusOK, novel)
}

func (h *NovelHandler) Delete(c *gin.Context) {
	id := paramInt64(c, "novelId")
	userID := middleware.CurrentUserID(c)
	if err := h.services.Novel.Delete(id, userID); err != nil {
		if err.Error() == "无权操作该小说" {
			response.Error(c, http.StatusForbidden, err.Error())
			return
		}
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	c.Status(http.StatusOK)
}

func (h *NovelHandler) GetOutlineText(c *gin.Context) {
	id := paramInt64(c, "novelId")
	if !requireNovelOwner(c, h.services, id) {
		return
	}
	result, err := h.services.Novel.GetOutlineText(id)
	if err != nil {
		response.Error(c, http.StatusNotFound, "小说不存在")
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *NovelHandler) ListNovelChapters(c *gin.Context) {
	novelID := paramInt64(c, "novelId")
	if !requireNovelOwner(c, h.services, novelID) {
		return
	}
	page, err := strconv.Atoi(c.DefaultQuery("page", "0"))
	if err != nil || page < 0 {
		response.Error(c, http.StatusBadRequest, "page 必须是非负整数")
		return
	}
	size, err := strconv.Atoi(c.DefaultQuery("size", "10"))
	if err != nil || size < 0 || size > 200 {
		response.Error(c, http.StatusBadRequest, "size 必须在 0 到 200 之间")
		return
	}
	rows, err := h.services.Chapter.ListByNovel(novelID, true)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err.Error())
		return
	}
	if size == 0 {
		c.JSON(http.StatusOK, rows)
		return
	}
	start := page * size
	if start > len(rows) {
		start = len(rows)
	}
	end := start + size
	if end > len(rows) {
		end = len(rows)
	}
	c.JSON(http.StatusOK, gin.H{
		"content":       rows[start:end],
		"totalElements": len(rows),
		"totalPages":    calcTotalPages(len(rows), size),
		"size":          size,
		"number":        page,
		"first":         page == 0,
		"last":          end == len(rows),
		"empty":         len(rows) == 0,
	})
}

func calcTotalPages(total, size int) int {
	if size <= 0 {
		return 0
	}
	pages := total / size
	if total%size != 0 {
		pages++
	}
	return pages
}
