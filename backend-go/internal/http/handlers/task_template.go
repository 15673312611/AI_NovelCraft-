package handlers

import (
	"fmt"
	"novel-backend-go/internal/service"
	"strings"
)

// Task templates support official templates and the current user's active custom templates within the same category.
func taskTemplateContent(services *service.Services, id int64, category, fallbackKey string) (string, error) {
	return taskTemplateContentForUser(services, id, 0, category, fallbackKey)
}

func taskTemplateContentForUser(services *service.Services, id, userID int64, category, fallbackKey string) (string, error) {
	var row struct{ Content string }
	query := services.DB.Table("prompt_templates").Select("content").Where("is_active = 1 AND category = ?", category)
	if id > 0 {
		if userID > 0 {
			query = query.Where("(type = ? OR (type = ? AND user_id = ?))", "official", "custom", userID)
		} else {
			query = query.Where("type = ?", "official")
		}
		query = query.Where("id = ?", id)
	} else {
		query = query.Where("type = ? AND is_default = 1", "official").Order("sort_order ASC, id ASC")
	}
	if err := query.Limit(1).Scan(&row).Error; err != nil {
		return "", err
	}
	if strings.TrimSpace(row.Content) != "" {
		return row.Content, nil
	}
	if id > 0 {
		return "", fmt.Errorf("所选提示词不可用，请重新选择")
	}
	return managedPromptContent(services, fallbackKey), nil
}
