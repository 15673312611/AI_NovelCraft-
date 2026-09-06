package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"novel-backend-go/internal/http/middleware"
	"novel-backend-go/internal/http/response"
	"novel-backend-go/internal/service"
)

// requireNovelOwner centralizes ownership checks for handlers that receive a novel ID.
func requireNovelOwner(c *gin.Context, services *service.Services, novelID int64) bool {
	userID := middleware.CurrentUserID(c)
	ownerWhere, ownerArgs := novelOwnerWhere(services, "", userID)
	var count int64
	err := services.DB.Raw("SELECT COUNT(*) FROM novels WHERE id = ? AND "+ownerWhere,
		append([]any{novelID}, ownerArgs...)...).Scan(&count).Error
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "校验小说权限失败")
		return false
	}
	if count == 0 {
		response.Error(c, http.StatusForbidden, "无权访问该小说")
		return false
	}
	return true
}

func novelOwnerWhere(services *service.Services, prefix string, userID int64) (string, []any) {
	hasCreatedBy := services.Schema.ColumnExists("novels", "created_by")
	hasAuthorID := services.Schema.ColumnExists("novels", "author_id")
	switch {
	case hasCreatedBy && hasAuthorID:
		return "(" + prefix + "created_by = ? OR " + prefix + "author_id = ?)", []any{userID, userID}
	case hasCreatedBy:
		return prefix + "created_by = ?", []any{userID}
	case hasAuthorID:
		return prefix + "author_id = ?", []any{userID}
	default:
		return "0 = 1", nil
	}
}

func requireChapterOwner(c *gin.Context, services *service.Services, chapterID int64) bool {
	owned, err := services.Chapter.OwnsChapter(chapterID, middleware.CurrentUserID(c))
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "校验章节权限失败")
		return false
	}
	if !owned {
		response.Error(c, http.StatusForbidden, "无权访问该章节")
		return false
	}
	return true
}

func requireVolumeOwner(c *gin.Context, services *service.Services, volumeID int64) bool {
	ownerWhere, ownerArgs := novelOwnerWhere(services, "n.", middleware.CurrentUserID(c))
	var count int64
	err := services.DB.Raw("SELECT COUNT(*) FROM novel_volumes v JOIN novels n ON n.id = v.novel_id WHERE v.id = ? AND "+ownerWhere,
		append([]any{volumeID}, ownerArgs...)...).Scan(&count).Error
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "校验卷权限失败")
		return false
	}
	if count == 0 {
		response.Error(c, http.StatusForbidden, "无权访问该卷")
		return false
	}
	return true
}

func requireChapterOutlineOwner(c *gin.Context, services *service.Services, outlineID int64) bool {
	ownerWhere, ownerArgs := novelOwnerWhere(services, "n.", middleware.CurrentUserID(c))
	var count int64
	err := services.DB.Raw("SELECT COUNT(*) FROM volume_chapter_outlines o JOIN novel_volumes v ON v.id = o.volume_id JOIN novels n ON n.id = v.novel_id WHERE o.id = ? AND "+ownerWhere,
		append([]any{outlineID}, ownerArgs...)...).Scan(&count).Error
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "校验章纲权限失败")
		return false
	}
	if count == 0 {
		response.Error(c, http.StatusForbidden, "无权访问该章纲")
		return false
	}
	return true
}

func requireProfileOwner(c *gin.Context, services *service.Services, profileID int64) bool {
	ownerWhere, ownerArgs := novelOwnerWhere(services, "n.", middleware.CurrentUserID(c))
	var count int64
	err := services.DB.Raw("SELECT COUNT(*) FROM volume_character_profiles p JOIN novel_volumes v ON v.id = p.volume_id JOIN novels n ON n.id = v.novel_id WHERE p.id = ? AND "+ownerWhere,
		append([]any{profileID}, ownerArgs...)...).Scan(&count).Error
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "校验人物设定权限失败")
		return false
	}
	if count == 0 {
		response.Error(c, http.StatusForbidden, "无权访问该人物设定")
		return false
	}
	return true
}

func requireWorkflowOwner(c *gin.Context, services *service.Services, table string, id int64) bool {
	var count int64
	err := services.DB.Table(table).Where("id = ? AND user_id = ?", id, middleware.CurrentUserID(c)).Count(&count).Error
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "校验工作流权限失败")
		return false
	}
	if count == 0 {
		response.Error(c, http.StatusForbidden, "无权访问该工作流")
		return false
	}
	return true
}

func requireFolderOwner(c *gin.Context, services *service.Services, folderID int64) bool {
	ownerWhere, ownerArgs := novelOwnerWhere(services, "n.", middleware.CurrentUserID(c))
	folderTable := "novel_folders"
	if services.Schema.TableExists("novel_folder") {
		folderTable = "novel_folder"
	}
	var count int64
	err := services.DB.Raw("SELECT COUNT(*) FROM "+folderTable+" f JOIN novels n ON n.id = f.novel_id WHERE f.id = ? AND "+ownerWhere,
		append([]any{folderID}, ownerArgs...)...).Scan(&count).Error
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "校验文件夹权限失败")
		return false
	}
	if count == 0 {
		response.Error(c, http.StatusForbidden, "无权访问该文件夹")
		return false
	}
	return true
}

func requireDocumentOwner(c *gin.Context, services *service.Services, documentID int64) bool {
	ownerWhere, ownerArgs := novelOwnerWhere(services, "n.", middleware.CurrentUserID(c))
	folderTable, documentTable := "novel_folders", "novel_documents"
	if services.Schema.TableExists("novel_folder") {
		folderTable = "novel_folder"
	}
	if services.Schema.TableExists("novel_document") {
		documentTable = "novel_document"
	}
	var count int64
	err := services.DB.Raw("SELECT COUNT(*) FROM "+documentTable+" d JOIN "+folderTable+" f ON f.id = d.folder_id JOIN novels n ON n.id = f.novel_id WHERE d.id = ? AND "+ownerWhere,
		append([]any{documentID}, ownerArgs...)...).Scan(&count).Error
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "校验文档权限失败")
		return false
	}
	if count == 0 {
		response.Error(c, http.StatusForbidden, "无权访问该文档")
		return false
	}
	return true
}
