package model

import "time"

type AIImageModel struct {
	ID             int64     `gorm:"primaryKey;column:id" json:"id"`
	ModelID        string    `gorm:"column:model_id" json:"modelId"`
	DisplayName    string    `gorm:"column:display_name" json:"displayName"`
	Provider       string    `gorm:"column:provider" json:"provider"`
	APIBaseURL     string    `gorm:"column:api_base_url" json:"apiBaseUrl"`
	APIKey         string    `gorm:"column:api_key" json:"apiKey,omitempty"`
	CostCredits    float64   `gorm:"column:cost_credits" json:"costCredits"`
	DefaultSize    string    `gorm:"column:default_size" json:"defaultSize"`
	SupportedSizes string    `gorm:"column:supported_sizes" json:"supportedSizes"`
	PromptTemplate string    `gorm:"column:prompt_template" json:"promptTemplate"`
	Available      bool      `gorm:"column:available" json:"available"`
	IsDefault      bool      `gorm:"column:is_default" json:"isDefault"`
	SortOrder      int       `gorm:"column:sort_order" json:"sortOrder"`
	Description    string    `gorm:"column:description" json:"description"`
	CreatedAt      time.Time `gorm:"column:created_at" json:"createdAt"`
	UpdatedAt      time.Time `gorm:"column:updated_at" json:"updatedAt"`
}

func (AIImageModel) TableName() string { return "ai_image_models" }

type NovelCoverHistory struct {
	ID               int64     `gorm:"primaryKey;column:id" json:"id"`
	UserID           int64     `gorm:"column:user_id" json:"userId"`
	NovelID          *int64    `gorm:"column:novel_id" json:"novelId,omitempty"`
	NovelTitle       string    `gorm:"column:novel_title" json:"novelTitle"`
	NovelDescription string    `gorm:"column:novel_description" json:"novelDescription"`
	Style            string    `gorm:"column:style" json:"style"`
	Prompt           string    `gorm:"column:prompt" json:"prompt"`
	EnhancedPrompt   string    `gorm:"column:enhanced_prompt" json:"enhancedPrompt"`
	ModelID          string    `gorm:"column:model_id" json:"modelId"`
	ImageURLs        string    `gorm:"column:image_urls" json:"imageUrls"` // JSON array of string
	AspectRatio      string    `gorm:"column:aspect_ratio" json:"aspectRatio"`
	CostCredits      float64   `gorm:"column:cost_credits" json:"costCredits"`
	Status           string    `gorm:"column:status" json:"status"`
	CreatedAt        time.Time `gorm:"column:created_at" json:"createdAt"`
}

func (NovelCoverHistory) TableName() string { return "novel_cover_history" }
