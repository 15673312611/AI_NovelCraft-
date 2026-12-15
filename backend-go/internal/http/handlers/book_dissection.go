package handlers

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"novel-backend-go/internal/http/middleware"
	"novel-backend-go/internal/model"
	"novel-backend-go/internal/service"
)

type BookDissectionHandler struct {
	services *service.Services
}

func NewBookDissectionHandler(services *service.Services) *BookDissectionHandler {
	return &BookDissectionHandler{services: services}
}

func (h *BookDissectionHandler) ImportPreview(c *gin.Context) {
	contentType := c.GetHeader("Content-Type")
	var files []service.ImportFile
	var rawText, title string

	if strings.Contains(contentType, "multipart/form-data") {
		form, err := c.MultipartForm()
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "解析上传表单失败: " + err.Error()})
			return
		}
		uploaded := form.File["files"]
		if len(uploaded) == 0 {
			uploaded = form.File["file"]
		}
		sort.Slice(uploaded, func(i, j int) bool { return uploaded[i].Filename < uploaded[j].Filename })
		var totalSize int64
		for _, fh := range uploaded {
			totalSize += fh.Size
			if totalSize > 30*1024*1024 {
				c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "文件总大小超过 30MB 上限，建议分卷导入"})
				return
			}
			f, err := fh.Open()
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "读取文件失败: " + err.Error()})
				return
			}
			data, readErr := io.ReadAll(f)
			_ = f.Close()
			if readErr != nil {
				c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "读取文件失败: " + readErr.Error()})
				return
			}
			files = append(files, service.ImportFile{Name: fh.Filename, Data: data})
		}
		if vals := form.Value["title"]; len(vals) > 0 {
			title = vals[0]
		}
	} else {
		var body struct {
			Title   string `json:"title"`
			RawText string `json:"rawText"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "请求参数错误"})
			return
		}
		title = body.Title
		rawText = body.RawText
	}

	preview, err := service.SplitChaptersForDissection(files, rawText, title)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": preview})
}

func (h *BookDissectionHandler) CreateBook(c *gin.Context) {
	userID := middleware.CurrentUserID(c)
	var input service.CreateBookInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "参数解析失败: " + err.Error()})
		return
	}
	book, err := h.services.BookDissection.CreateBook(userID, input)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": book})
}

func (h *BookDissectionHandler) ListBooks(c *gin.Context) {
	userID := middleware.CurrentUserID(c)
	books, err := h.services.BookDissection.ListBooks(userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": books})
}

func (h *BookDissectionHandler) GetBook(c *gin.Context) {
	userID := middleware.CurrentUserID(c)
	bookID := paramInt64(c, "id")
	book, err := h.services.BookDissection.GetBookSummary(userID, bookID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": book})
}

func (h *BookDissectionHandler) PatchBook(c *gin.Context) {
	userID := middleware.CurrentUserID(c)
	bookID := paramInt64(c, "id")
	var input service.PatchBookInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "参数错误"})
		return
	}
	book, err := h.services.BookDissection.PatchBook(userID, bookID, input)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": book})
}

func (h *BookDissectionHandler) DeleteBook(c *gin.Context) {
	userID := middleware.CurrentUserID(c)
	bookID := paramInt64(c, "id")
	if err := h.services.BookDissection.DeleteBook(userID, bookID); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}

// ---------------- 任务与 SSE ----------------

func (h *BookDissectionHandler) EstimateJob(c *gin.Context) {
	userID := middleware.CurrentUserID(c)
	bookID := paramInt64(c, "id")
	var in service.JobPlanInput
	_ = c.ShouldBindJSON(&in)
	est, err := h.services.BookDissection.EstimateJob(userID, bookID, in)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": est})
}

func (h *BookDissectionHandler) CreateJob(c *gin.Context) {
	userID := middleware.CurrentUserID(c)
	bookID := paramInt64(c, "id")
	var in service.JobPlanInput
	_ = c.ShouldBindJSON(&in)
	job, err := h.services.BookDissection.CreateAndStartJob(userID, bookID, in)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": job})
}

func (h *BookDissectionHandler) GetJob(c *gin.Context) {
	userID := middleware.CurrentUserID(c)
	jobID := paramInt64(c, "jobId")
	job, err := h.services.BookDissection.GetJob(userID, jobID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": job})
}

func (h *BookDissectionHandler) JobEventsSSE(c *gin.Context) {
	userID := middleware.CurrentUserID(c)
	jobID := paramInt64(c, "jobId")
	snap, err := h.services.BookDissection.GetJob(userID, jobID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": err.Error()})
		return
	}

	ch, unsub := h.services.BookDissection.SubscribeJob(jobID)
	defer unsub()
	prepareBDSSEHeaders(c)
	sendSnapshot := func(snapshot *service.JobSnapshotDTO) bool {
		writeBDSSEEvent(c, "snapshot", snapshot)
		switch snapshot.Status {
		case "DONE", "PARTIAL", "FAILED", "CANCELLED":
			writeBDSSEEvent(c, "job_done", gin.H{"jobId": jobID, "status": snapshot.Status})
			return false
		case "PAUSED", "PAUSED_NO_CREDIT":
			writeBDSSEEvent(c, "job_paused", gin.H{"jobId": jobID, "status": snapshot.Status})
			return false
		default:
			return true
		}
	}
	if latest, err := h.services.BookDissection.GetJob(userID, jobID); err == nil {
		snap = latest
	}
	if !sendSnapshot(snap) {
		return
	}
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-c.Request.Context().Done():
			return
		case <-ticker.C:
			latest, err := h.services.BookDissection.GetJob(userID, jobID)
			if err != nil || !sendSnapshot(latest) {
				return
			}
		case evt, ok := <-ch:
			if !ok {
				return
			}
			writeBDSSEEvent(c, evt.Type, evt.Payload)
			if evt.Type == "job_done" || evt.Type == "job_paused" {
				return
			}
		}
	}
}

func (h *BookDissectionHandler) PauseJob(c *gin.Context) {
	userID := middleware.CurrentUserID(c)
	if err := h.services.BookDissection.PauseJob(userID, paramInt64(c, "jobId")); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}

func (h *BookDissectionHandler) ResumeJob(c *gin.Context) {
	userID := middleware.CurrentUserID(c)
	if err := h.services.BookDissection.ResumeJob(userID, paramInt64(c, "jobId")); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}

func (h *BookDissectionHandler) CancelJob(c *gin.Context) {
	userID := middleware.CurrentUserID(c)
	if err := h.services.BookDissection.CancelJob(userID, paramInt64(c, "jobId")); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}

func (h *BookDissectionHandler) RetryJob(c *gin.Context) {
	userID := middleware.CurrentUserID(c)
	var body struct {
		ItemID *int64 `json:"itemId"`
	}
	_ = c.ShouldBindJSON(&body)
	if err := h.services.BookDissection.RetryJob(userID, paramInt64(c, "jobId"), body.ItemID); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}

// ---------------- 洞察、结构、人物、伏笔 ----------------

func (h *BookDissectionHandler) GetOverview(c *gin.Context) {
	data, err := h.services.BookDissection.GetOverview(middleware.CurrentUserID(c), paramInt64(c, "id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": data})
}

func (h *BookDissectionHandler) GetStructure(c *gin.Context) {
	data, err := h.services.BookDissection.GetStructure(middleware.CurrentUserID(c), paramInt64(c, "id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": data})
}

func (h *BookDissectionHandler) UpdateArc(c *gin.Context) {
	var body struct {
		StartNo int    `json:"startNo"`
		EndNo   int    `json:"endNo"`
		Name    string `json:"name"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "参数错误"})
		return
	}
	data, err := h.services.BookDissection.UpdateArcBoundary(middleware.CurrentUserID(c), paramInt64(c, "id"), paramInt64(c, "arcId"), body.StartNo, body.EndNo, body.Name)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": data})
}

func (h *BookDissectionHandler) ReviewArcStream(c *gin.Context) {
	var body struct {
		ModelID string `json:"modelId"`
	}
	_ = c.ShouldBindJSON(&body)
	prepareBDSSEHeaders(c)
	content, err := h.services.BookDissection.ReviewArcStream(
		c.Request.Context(),
		middleware.CurrentUserID(c),
		paramInt64(c, "id"),
		paramInt64(c, "arcId"),
		body.ModelID,
		func(delta string) error {
			writeBDSSEEvent(c, "chunk", gin.H{"content": delta})
			return nil
		},
	)
	if err != nil {
		writeBDSSEEvent(c, "error", gin.H{"message": err.Error()})
		return
	}
	writeBDSSEEvent(c, "done", gin.H{"content": content})
}

func (h *BookDissectionHandler) GetCast(c *gin.Context) {
	data, err := h.services.BookDissection.GetCast(middleware.CurrentUserID(c), paramInt64(c, "id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": data})
}

func (h *BookDissectionHandler) GetThreads(c *gin.Context) {
	data, err := h.services.BookDissection.GetThreads(middleware.CurrentUserID(c), paramInt64(c, "id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": data})
}

// ---------------- 阅读台与精批 ----------------

func (h *BookDissectionHandler) ListChapters(c *gin.Context) {
	data, err := h.services.BookDissection.ListChapters(middleware.CurrentUserID(c), paramInt64(c, "id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": data})
}

func (h *BookDissectionHandler) GetChapterDetail(c *gin.Context) {
	no, _ := strconv.Atoi(c.Param("no"))
	data, err := h.services.BookDissection.GetChapterDetail(middleware.CurrentUserID(c), paramInt64(c, "id"), no)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": data})
}

func (h *BookDissectionHandler) UpdateChapterCard(c *gin.Context) {
	no, _ := strconv.Atoi(c.Param("no"))
	var payload model.BDChapterCardPayload
	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "参数错误"})
		return
	}
	data, err := h.services.BookDissection.UpdateChapterCard(middleware.CurrentUserID(c), paramInt64(c, "id"), no, payload)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": data})
}

func (h *BookDissectionHandler) SaveChapterNotes(c *gin.Context) {
	no, _ := strconv.Atoi(c.Param("no"))
	var body struct {
		Marginalia []model.BDMarginaliaItem `json:"marginalia"`
		UserNotes  []model.BDUserNote       `json:"userNotes"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "参数错误"})
		return
	}
	if err := h.services.BookDissection.SaveChapterUserAnnotations(middleware.CurrentUserID(c), paramInt64(c, "id"), no, body.Marginalia, body.UserNotes); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}

func (h *BookDissectionHandler) AnnotateChapterStream(c *gin.Context) {
	no, _ := strconv.Atoi(c.Param("no"))
	var body struct {
		ModelID string `json:"modelId"`
	}
	_ = c.ShouldBindJSON(&body)
	prepareBDSSEHeaders(c)
	result, err := h.services.BookDissection.AnnotateChapterStream(
		c.Request.Context(),
		middleware.CurrentUserID(c),
		paramInt64(c, "id"),
		no,
		body.ModelID,
		func(delta string) error {
			writeBDSSEEvent(c, "chunk", gin.H{"content": delta})
			return nil
		},
	)
	if err != nil {
		writeBDSSEEvent(c, "error", gin.H{"message": err.Error()})
		return
	}
	writeBDSSEEvent(c, "done", result)
}

func (h *BookDissectionHandler) AskPassageStream(c *gin.Context) {
	no, _ := strconv.Atoi(c.Param("no"))
	var body struct {
		SelectedText string `json:"selectedText"`
		ParaStart    int    `json:"paraStart"`
		ParaEnd      int    `json:"paraEnd"`
		Question     string `json:"question"`
		ModelID      string `json:"modelId"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "参数错误"})
		return
	}
	prepareBDSSEHeaders(c)
	content, err := h.services.BookDissection.AskPassageStream(
		c.Request.Context(),
		middleware.CurrentUserID(c),
		paramInt64(c, "id"),
		no,
		body.SelectedText,
		body.ParaStart,
		body.ParaEnd,
		body.Question,
		body.ModelID,
		func(delta string) error {
			writeBDSSEEvent(c, "chunk", gin.H{"content": delta})
			return nil
		},
	)
	if err != nil {
		writeBDSSEEvent(c, "error", gin.H{"message": err.Error()})
		return
	}
	writeBDSSEEvent(c, "done", gin.H{"content": content})
}

// ---------------- 专题报告 ----------------

func (h *BookDissectionHandler) ListReports(c *gin.Context) {
	data, err := h.services.BookDissection.ListReports(middleware.CurrentUserID(c), paramInt64(c, "id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": gin.H{
		"kinds":   service.DissectionReportKinds,
		"reports": data,
	}})
}

func (h *BookDissectionHandler) GenerateReportStream(c *gin.Context) {
	var body struct {
		Kind    string `json:"kind"`
		ModelID string `json:"modelId"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "参数错误"})
		return
	}
	prepareBDSSEHeaders(c)
	rep, _, err := h.services.BookDissection.GenerateReportStream(
		c.Request.Context(),
		middleware.CurrentUserID(c),
		paramInt64(c, "id"),
		body.Kind,
		body.ModelID,
		func(delta string) error {
			writeBDSSEEvent(c, "chunk", gin.H{"content": delta})
			return nil
		},
	)
	if err != nil {
		writeBDSSEEvent(c, "error", gin.H{"message": err.Error()})
		return
	}
	writeBDSSEEvent(c, "done", rep)
}

func (h *BookDissectionHandler) PatchReport(c *gin.Context) {
	var body struct {
		ContentMD     string   `json:"contentMd"`
		SummaryPoints []string `json:"summaryPoints"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "参数错误"})
		return
	}
	rep, err := h.services.BookDissection.PatchReport(middleware.CurrentUserID(c), paramInt64(c, "id"), paramInt64(c, "reportId"), body.ContentMD, body.SummaryPoints)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": rep})
}

func (h *BookDissectionHandler) DeleteReport(c *gin.Context) {
	if err := h.services.BookDissection.DeleteReport(middleware.CurrentUserID(c), paramInt64(c, "id"), paramInt64(c, "reportId")); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}

// ---------------- 模板与创作闭环 ----------------

func (h *BookDissectionHandler) ListTemplates(c *gin.Context) {
	var bookID *int64
	if raw := c.Query("bookId"); raw != "" {
		if id, err := strconv.ParseInt(raw, 10, 64); err == nil && id > 0 {
			bookID = &id
		}
	}
	data, err := h.services.BookDissection.ListTemplates(
		middleware.CurrentUserID(c),
		bookID,
		c.Query("type"),
		c.Query("status"),
		c.Query("q"),
	)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": data})
}

func (h *BookDissectionHandler) ExtractTemplate(c *gin.Context) {
	var in service.ExtractTemplateInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "参数错误"})
		return
	}
	tpl, err := h.services.BookDissection.ExtractTemplate(c.Request.Context(), middleware.CurrentUserID(c), paramInt64(c, "id"), in)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": tpl})
}

func (h *BookDissectionHandler) PatchTemplate(c *gin.Context) {
	var in service.PatchTemplateInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "参数错误"})
		return
	}
	tpl, err := h.services.BookDissection.PatchTemplate(middleware.CurrentUserID(c), paramInt64(c, "tplId"), in)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": tpl})
}

func (h *BookDissectionHandler) DeleteTemplate(c *gin.Context) {
	if err := h.services.BookDissection.DeleteTemplate(middleware.CurrentUserID(c), paramInt64(c, "tplId")); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}

func (h *BookDissectionHandler) ReDeorigTemplate(c *gin.Context) {
	var body struct {
		ModelID string `json:"modelId"`
	}
	_ = c.ShouldBindJSON(&body)
	tpl, err := h.services.BookDissection.ReDeorigTemplate(c.Request.Context(), middleware.CurrentUserID(c), paramInt64(c, "tplId"), body.ModelID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": tpl})
}

func (h *BookDissectionHandler) AttachTemplatesToNovel(c *gin.Context) {
	var body struct {
		NovelID     int64   `json:"novelId"`
		TemplateIDs []int64 `json:"templateIds"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "参数错误"})
		return
	}
	if !requireNovelOwner(c, h.services, body.NovelID) {
		return
	}
	count, err := h.services.BookDissection.AttachTemplatesToNovel(middleware.CurrentUserID(c), body.NovelID, body.TemplateIDs)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": gin.H{"attached": count}})
}

// ---------------- 改写开书会话与流 ----------------

func (h *BookDissectionHandler) ListForkSessions(c *gin.Context) {
	data, err := h.services.BookDissection.ListForkSessions(middleware.CurrentUserID(c), paramInt64(c, "id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": data})
}

func (h *BookDissectionHandler) SaveForkSession(c *gin.Context) {
	var in service.SaveForkSessionInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "参数错误"})
		return
	}
	data, err := h.services.BookDissection.SaveForkSession(middleware.CurrentUserID(c), paramInt64(c, "id"), in)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": data})
}

func (h *BookDissectionHandler) DeleteForkSession(c *gin.Context) {
	if err := h.services.BookDissection.DeleteForkSession(middleware.CurrentUserID(c), paramInt64(c, "id"), paramInt64(c, "sessionId")); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}

func (h *BookDissectionHandler) ForkStream(c *gin.Context) {
	var in service.ForkStreamInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "参数错误"})
		return
	}
	prepareBDSSEHeaders(c)
	content, err := h.services.BookDissection.ForkStream(
		c.Request.Context(),
		middleware.CurrentUserID(c),
		paramInt64(c, "id"),
		in,
		func(delta string) error {
			writeBDSSEEvent(c, "chunk", gin.H{"content": delta})
			return nil
		},
	)
	if err != nil {
		writeBDSSEEvent(c, "error", gin.H{"message": err.Error()})
		return
	}
	writeBDSSEEvent(c, "done", gin.H{"content": content})
}

// ---------------- 导出 Word / Markdown ----------------

func (h *BookDissectionHandler) ExportBook(c *gin.Context) {
	var in service.ExportDissectionInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "导出参数错误"})
		return
	}
	filename, contentType, data, err := h.services.BookDissection.ExportBookDissection(middleware.CurrentUserID(c), paramInt64(c, "id"), in)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
		return
	}
	encoded := url.PathEscape(filename)
	c.Header("Content-Type", contentType)
	c.Header("Content-Disposition", `attachment; filename="dissection.`+in.Format+`"; filename*=UTF-8''`+encoded)
	c.Data(http.StatusOK, contentType, data)
}

// ---------------- 旧数据迁移 ----------------

func (h *BookDissectionHandler) MigrateLocal(c *gin.Context) {
	var in service.LegacyMigrationInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "迁移数据格式错误"})
		return
	}
	summary, err := h.services.BookDissection.MigrateLocalData(middleware.CurrentUserID(c), in)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": summary})
}

// ---------------- SSE 工具 ----------------

func prepareBDSSEHeaders(c *gin.Context) {
	c.Header("Content-Type", "text/event-stream; charset=utf-8")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)
	c.Writer.Flush()
}

func writeBDSSEEvent(c *gin.Context, event string, payload any) {
	b, _ := json.Marshal(payload)
	_, _ = c.Writer.WriteString("event: " + event + "\ndata: " + string(b) + "\n\n")
	c.Writer.Flush()
}
