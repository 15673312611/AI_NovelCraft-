package model

import "time"

type DeviceActivityCluster struct {
	GroupBy         string     `gorm:"column:group_by" json:"groupBy"`
	GroupKey        string     `gorm:"column:group_key" json:"groupKey"`
	UniqueUserCount int        `gorm:"column:unique_user_count" json:"uniqueUserCount"`
	RegisterCount   int        `gorm:"column:register_count" json:"registerCount"`
	LoginCount      int        `gorm:"column:login_count" json:"loginCount"`
	FirstSeenAt     *time.Time `gorm:"column:first_seen_at" json:"firstSeenAt"`
	LastSeenAt      *time.Time `gorm:"column:last_seen_at" json:"lastSeenAt"`
	Usernames       string     `gorm:"column:usernames" json:"usernames"`
	UserIDs         string     `gorm:"column:user_ids" json:"userIds"`
	SampleIP        string     `gorm:"column:sample_ip" json:"sampleIp"`
	SampleUserAgent string     `gorm:"column:sample_user_agent" json:"sampleUserAgent"`
}

type DeviceActivityClusterPageResult struct {
	PageResult
	TableReady bool `json:"tableReady"`
}

func NewDeviceActivityClusterPageResult(records interface{}, total int64, page, size int, tableReady bool) DeviceActivityClusterPageResult {
	return DeviceActivityClusterPageResult{
		PageResult: NewPageResult(records, total, page, size),
		TableReady: tableReady,
	}
}
