package handlers

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"novel-backend-go/internal/http/response"
	"novel-backend-go/internal/service"
)

type HistoryHandler struct {
	services *service.Services
}

func NewHistoryHandler(services *service.Services) *HistoryHandler {
	return &HistoryHandler{services: services}
}

func (h *HistoryHandler) ChapterHistory(c *gin.Context) {
	chapterID := paramInt64(c, "chapterId")
	if !requireChapterOwner(c, h.services, chapterID) {
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	result, err := h.services.History.ListByChapter(chapterID, limit)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err.Error())
		return
	}
	response.JSON(c, http.StatusOK, result)
}

func (h *HistoryHandler) DocumentHistory(c *gin.Context) {
	documentID := paramInt64(c, "documentId")
	if !requireDocumentOwner(c, h.services, documentID) {
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	result, err := h.services.History.ListByDocument(documentID, limit)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err.Error())
		return
	}
	response.JSON(c, http.StatusOK, result)
}
