package handlers

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"novel-backend-go/internal/http/response"
)

type writingExtractionSettings struct {
	ModelID *int64 `json:"modelId" binding:"required,gte=0"`
}

func (h *CompatHandler) GetWritingExtractionSettings(c *gin.Context) {
	novelID := paramInt64(c, "novelId")
	if !requireNovelOwner(c, h.services, novelID) {
		return
	}
	modelID, err := h.services.WritingExtractionModelID(novelID)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "读取提取模型设置失败")
		return
	}
	response.JSON(c, http.StatusOK, writingExtractionSettings{ModelID: &modelID})
}

func (h *CompatHandler) SaveWritingExtractionSettings(c *gin.Context) {
	novelID := paramInt64(c, "novelId")
	if !requireNovelOwner(c, h.services, novelID) {
		return
	}
	var settings writingExtractionSettings
	if err := c.ShouldBindJSON(&settings); err != nil {
		response.Error(c, http.StatusBadRequest, "请选择可用模型或跟随后台配置")
		return
	}
	modelID := *settings.ModelID
	if modelID != 0 {
		available, err := h.services.WritingExtractionModelAvailable(modelID)
		if err != nil {
			response.Error(c, http.StatusInternalServerError, "校验提取模型失败")
			return
		}
		if !available {
			response.Error(c, http.StatusBadRequest, "所选模型已不可用，请重新选择")
			return
		}
	}
	if err := h.services.SaveWritingExtractionModelID(novelID, modelID); err != nil {
		response.Error(c, http.StatusInternalServerError, "保存提取模型设置失败")
		return
	}
	response.JSON(c, http.StatusOK, settings)
}

// 灵感提取、灵感整合、账本提取（含导入）和账本整合都从这里取主模型。
// 自动写章、手动同步和章纲前整合共用小说设置。新增入口应复用对应的处理函数。
// 以用户可选模型的数据库 ID 保存设置，模型下架后回到该任务的后台路由。
// 各任务自己的备用模型继续由后台配置，写作请求里的 AIConfig 不能覆盖这里的首选。
func (h *CompatHandler) writingPostProcessingModel(novelID int64, task string) (string, error) {
	modelID, err := h.services.WritingExtractionModelID(novelID)
	if err != nil {
		return "", err
	}
	available, err := h.services.WritingExtractionModelAvailable(modelID)
	if err != nil {
		return "", err
	}
	if available {
		return strconv.FormatInt(modelID, 10), nil
	}
	return h.services.AI.TaskModelID(task, h.baseModelIDForExtraction("")), nil
}
