package handlers

import (
	"fmt"
	"novel-backend-go/internal/service"
	"strings"
)

// Task templates are official, active and restricted to their own category.
func taskTemplateContent(services *service.Services, id int64, category, fallbackKey string) (string, error) {
	var row struct{ Content string }
	query := services.DB.Table("prompt_templates").Select("content").Where("type = ? AND is_active = 1 AND category = ?", "official", category)
	if id > 0 {
		query = query.Where("id = ?", id)
	} else {
		query = query.Where("is_default = 1").Order("sort_order ASC, id ASC")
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
