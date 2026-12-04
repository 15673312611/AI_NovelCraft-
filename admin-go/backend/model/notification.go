package model

import "time"

type Notification struct {
	ID           int64      `gorm:"primaryKey" json:"id"`
	Title        string     `json:"title"`
	Summary      string     `json:"summary"`
	Content      string     `json:"content"`
	ContentFormat string    `json:"contentFormat"`
	Category     string     `json:"category"`
	Priority     int        `json:"priority"`
	PopupType    string     `gorm:"column:popup_type" json:"popupType"`
	ReceiverType string     `json:"receiverType"`
	Status       string     `json:"status"`
	ActionText   string     `json:"actionText"`
	ActionURL    string     `json:"actionUrl"`
	PublishTime  *time.Time `json:"publishTime"`
	ExpireTime   *time.Time `json:"expireTime"`
	CreatedBy    int64      `json:"createdBy"`
	PublishedBy  *int64     `json:"publishedBy"`
	PublishedAt  *time.Time `json:"publishedAt"`
	CreatedAt    time.Time  `json:"createdAt"`
	UpdatedAt    time.Time  `json:"updatedAt"`
}

func (Notification) TableName() string { return "notifications" }

type NotificationTargetUser struct {
	ID             int64     `gorm:"primaryKey" json:"id"`
	NotificationID int64     `json:"notificationId"`
	UserID         int64     `json:"userId"`
	CreatedAt      time.Time `json:"createdAt"`
}

func (NotificationTargetUser) TableName() string { return "notification_target_users" }

type NotificationUserOption struct {
	Value int64  `json:"value"`
	Label string `json:"label"`
}

type NotificationListItem struct {
	ID              int64  `json:"id"`
	Title           string `json:"title"`
	Summary         string `json:"summary"`
	Category        string `json:"category"`
	Priority        int    `json:"priority"`
	PopupType       string `json:"popupType"`
	ReceiverType    string `json:"receiverType"`
	Status          string `json:"status"`
	ActionText      string `json:"actionText"`
	ActionURL       string `json:"actionUrl"`
	PublishTime     string `json:"publishTime"`
	ExpireTime      string `json:"expireTime"`
	PublishedAt     string `json:"publishedAt"`
	CreatedAt       string `json:"createdAt"`
	UpdatedAt       string `json:"updatedAt"`
	TargetUserCount int64  `json:"targetUserCount"`
	CreatedByName   string `json:"createdByName"`
	PublishedByName string `json:"publishedByName"`
}

type NotificationDetail struct {
	NotificationListItem
	Content       string                   `json:"content"`
	ContentFormat string                   `json:"contentFormat"`
	TargetUserIDs []int64                  `gorm:"-" json:"targetUserIds"`
	TargetUsers   []NotificationUserOption `gorm:"-" json:"targetUsers"`
}
