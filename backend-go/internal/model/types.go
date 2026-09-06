package model

import "time"

type User struct {
	ID            int64      `gorm:"primaryKey;column:id" json:"id"`
	Username      string     `gorm:"column:username" json:"username"`
	Email         string     `gorm:"column:email" json:"email"`
	Password      string     `gorm:"column:password" json:"-"`
	Nickname      string     `gorm:"column:nickname" json:"nickname"`
	AvatarURL     string     `gorm:"column:avatar_url" json:"avatarUrl"`
	Bio           string     `gorm:"column:bio" json:"bio"`
	Status        string     `gorm:"column:status" json:"status"`
	Role          string     `gorm:"column:role" json:"role"`
	EmailVerified bool       `gorm:"column:email_verified" json:"emailVerified"`
	WechatOpenid  string     `gorm:"column:wechat_openid" json:"wechatOpenid"`
	LoginType     string     `gorm:"column:login_type" json:"loginType"`
	LastLoginAt   *time.Time `gorm:"column:last_login_at" json:"lastLoginAt"`
	CreatedAt     time.Time  `gorm:"column:created_at" json:"createdAt"`
	UpdatedAt     time.Time  `gorm:"column:updated_at" json:"updatedAt"`
}

func (User) TableName() string { return "users" }

type SafeUser struct {
	ID            int64      `json:"id"`
	Username      string     `json:"username"`
	Email         string     `json:"email"`
	Nickname      string     `json:"nickname"`
	AvatarURL     string     `json:"avatarUrl"`
	Bio           string     `json:"bio"`
	Status        string     `json:"status"`
	LastLoginAt   *time.Time `json:"lastLoginAt"`
	EmailVerified bool       `json:"emailVerified"`
	LoginType     string     `json:"loginType"`
	CreatedAt     time.Time  `json:"createdAt"`
	UpdatedAt     time.Time  `json:"updatedAt"`
}

func ToSafeUser(user User) SafeUser {
	return SafeUser{
		ID:            user.ID,
		Username:      user.Username,
		Email:         user.Email,
		Nickname:      user.Nickname,
		AvatarURL:     user.AvatarURL,
		Bio:           user.Bio,
		Status:        user.Status,
		LastLoginAt:   user.LastLoginAt,
		EmailVerified: user.EmailVerified,
		LoginType:     user.LoginType,
		CreatedAt:     user.CreatedAt,
		UpdatedAt:     user.UpdatedAt,
	}
}

type AuthResponse struct {
	User      SafeUser `json:"user"`
	Token     string   `json:"token"`
	TokenType string   `json:"tokenType"`
}

type APIResponse[T any] struct {
	Code      int       `json:"code"`
	Message   string    `json:"message"`
	Data      T         `json:"data,omitempty"`
	Success   bool      `json:"success"`
	Timestamp time.Time `json:"timestamp"`
}

type PageResult struct {
	Records       any   `json:"records"`
	Content       any   `json:"content"`
	Total         int64 `json:"total"`
	TotalElements int64 `json:"totalElements"`
	Pages         int64 `json:"pages"`
	TotalPages    int64 `json:"totalPages"`
	Current       int64 `json:"current"`
	CurrentPage   int64 `json:"currentPage"`
	Number        int64 `json:"number"`
	Size          int64 `json:"size"`
	First         bool  `json:"first"`
	Last          bool  `json:"last"`
	Empty         bool  `json:"empty"`
}

func NewPageResult(records any, total int64, page, size int) PageResult {
	pages := int64(0)
	if size > 0 {
		pages = total / int64(size)
		if total%int64(size) != 0 {
			pages++
		}
	}
	current := int64(page + 1)
	if current <= 0 {
		current = 1
	}
	number := current - 1
	return PageResult{
		Records:       records,
		Content:       records,
		Total:         total,
		TotalElements: total,
		Pages:         pages,
		TotalPages:    pages,
		Current:       current,
		CurrentPage:   current,
		Number:        number,
		Size:          int64(size),
		First:         number == 0,
		Last:          pages == 0 || current >= pages,
		Empty:         total == 0,
	}
}

type NovelOverview struct {
	ID                  int64      `json:"id"`
	Title               string     `json:"title"`
	Subtitle            string     `json:"subtitle"`
	AuthorID            int64      `json:"authorId"`
	CreatedBy           int64      `json:"createdBy"`
	AuthorName          string     `json:"authorName"`
	Description         string     `json:"description"`
	CoverImageURL       string     `json:"coverImageUrl"`
	Genre               string     `json:"genre"`
	Tags                string     `json:"tags"`
	TargetAudience      string     `json:"targetAudience"`
	Status              string     `json:"status"`
	CreationStage       string     `json:"creationStage"`
	IsPublic            bool       `json:"isPublic"`
	WordCount           int        `json:"wordCount"`
	ChapterCount        int        `json:"chapterCount"`
	TargetTotalChapters int        `json:"targetTotalChapters"`
	WordsPerChapter     int        `json:"wordsPerChapter"`
	PlannedVolumeCount  int        `json:"plannedVolumeCount"`
	TotalWordTarget     int        `json:"totalWordTarget"`
	Rating              float64    `json:"rating"`
	RatingCount         int        `json:"ratingCount"`
	Outline             string     `json:"outline"`
	StartedAt           *time.Time `json:"startedAt"`
	CompletedAt         *time.Time `json:"completedAt"`
	EstimatedCompletion *time.Time `json:"estimatedCompletion"`
	CreatedAt           *time.Time `json:"createdAt"`
	UpdatedAt           *time.Time `json:"updatedAt"`
}

type NovelListItem struct {
	ID                    int64      `json:"id"`
	Title                 string     `json:"title"`
	Subtitle              string     `json:"subtitle"`
	AuthorName            string     `json:"authorName"`
	Genre                 string     `json:"genre"`
	Status                string     `json:"status"`
	CreationStage         string     `json:"creationStage"`
	OutlineStatus         string     `json:"outlineStatus"`
	IsPublic              bool       `json:"isPublic"`
	WordCount             int        `json:"wordCount"`
	ChapterCount          int        `json:"chapterCount"`
	VolumeCount           int        `json:"volumeCount"`
	TargetTotalChapters   int        `json:"targetTotalChapters"`
	PlannedVolumeCount    int        `json:"plannedVolumeCount"`
	TotalWordTarget       int        `json:"totalWordTarget"`
	CharacterCount        int        `json:"characterCount"`
	CharacterProfileCount int        `json:"characterProfileCount"`
	ChapterOutlineCount   int        `json:"chapterOutlineCount"`
	ForeshadowingCount    int        `json:"foreshadowingCount"`
	ChronicleCount        int        `json:"chronicleCount"`
	WorldTermCount        int        `json:"worldTermCount"`
	Description           string     `json:"description"`
	LastWritingAt         *time.Time `json:"lastWritingAt"`
	LatestActivityAt      *time.Time `json:"latestActivityAt"`
	CreatedAt             *time.Time `json:"createdAt"`
	UpdatedAt             *time.Time `json:"updatedAt"`
}

type ChapterDetail struct {
	ID                 int64      `json:"id"`
	NovelID            int64      `json:"novelId"`
	Title              string     `json:"title"`
	Subtitle           string     `json:"subtitle"`
	Content            string     `json:"content"`
	SimpleContent      string     `json:"simpleContent"`
	OrderNum           int        `json:"orderNum"`
	Status             string     `json:"status"`
	WordCount          int        `json:"wordCount"`
	ChapterNumber      int        `json:"chapterNumber"`
	Summary            string     `json:"summary"`
	Notes              string     `json:"notes"`
	IsPublic           bool       `json:"isPublic"`
	PublishedAt        *time.Time `json:"publishedAt"`
	ReadingTimeMinutes int        `json:"readingTimeMinutes"`
	PreviousChapterID  int64      `json:"previousChapterId"`
	NextChapterID      int64      `json:"nextChapterId"`
	CreatedAt          *time.Time `json:"createdAt"`
	UpdatedAt          *time.Time `json:"updatedAt"`
}

type NovelOutlineDetail struct {
	ID                 int64      `json:"id"`
	NovelID            int64      `json:"novelId"`
	Title              string     `json:"title"`
	Genre              string     `json:"genre"`
	BasicIdea          string     `json:"basicIdea"`
	CoreTheme          string     `json:"coreTheme"`
	MainCharacters     string     `json:"mainCharacters"`
	PlotStructure      string     `json:"plotStructure"`
	CoreSettings       string     `json:"coreSettings"`
	WorldSetting       string     `json:"worldSetting"`
	KeyElements        string     `json:"keyElements"`
	ConflictTypes      string     `json:"conflictTypes"`
	TargetWordCount    int        `json:"targetWordCount"`
	TargetChapterCount int        `json:"targetChapterCount"`
	Status             string     `json:"status"`
	FeedbackHistory    string     `json:"feedbackHistory"`
	RevisionCount      int        `json:"revisionCount"`
	IsAIGenerated      bool       `json:"isAiGenerated"`
	LastModifiedByAI   string     `json:"lastModifiedByAi"`
	CreatedBy          int64      `json:"createdBy"`
	CreatedAt          *time.Time `json:"createdAt"`
	UpdatedAt          *time.Time `json:"updatedAt"`
}

type NovelVolumeDetail struct {
	ID                   int64      `json:"id"`
	NovelID              int64      `json:"novelId"`
	OutlineID            int64      `json:"outlineId"`
	Title                string     `json:"title"`
	Theme                string     `json:"theme"`
	Description          string     `json:"description"`
	ContentOutline       string     `json:"contentOutline"`
	VolumeNumber         int        `json:"volumeNumber"`
	ChapterStart         int        `json:"chapterStart"`
	ChapterEnd           int        `json:"chapterEnd"`
	EstimatedWordCount   int        `json:"estimatedWordCount"`
	ActualWordCount      int        `json:"actualWordCount"`
	KeyEvents            string     `json:"keyEvents"`
	CharacterDevelopment string     `json:"characterDevelopment"`
	PlotThreads          string     `json:"plotThreads"`
	Status               string     `json:"status"`
	IsAIGenerated        bool       `json:"isAiGenerated"`
	LastModifiedByAI     string     `json:"lastModifiedByAi"`
	CreatedBy            int64      `json:"createdBy"`
	CreatedAt            *time.Time `json:"createdAt"`
	UpdatedAt            *time.Time `json:"updatedAt"`
}

type VolumeChapterOutlineDetail struct {
	ID                  int64      `json:"id"`
	NovelID             int64      `json:"novelId"`
	VolumeID            int64      `json:"volumeId"`
	VolumeNumber        int        `json:"volumeNumber"`
	ChapterInVolume     int        `json:"chapterInVolume"`
	GlobalChapterNumber int        `json:"globalChapterNumber"`
	Direction           string     `json:"direction"`
	KeyPlotPoints       string     `json:"keyPlotPoints"`
	EmotionalTone       string     `json:"emotionalTone"`
	ForeshadowAction    string     `json:"foreshadowAction"`
	ForeshadowDetail    string     `json:"foreshadowDetail"`
	Subplot             string     `json:"subplot"`
	Antagonism          string     `json:"antagonism"`
	Status              string     `json:"status"`
	CreatedAt           *time.Time `json:"createdAt"`
	UpdatedAt           *time.Time `json:"updatedAt"`
}

type VolumeCharacterProfileDetail struct {
	ID                      int64      `json:"id"`
	NovelID                 int64      `json:"novelId"`
	VolumeID                int64      `json:"volumeId"`
	VolumeNumber            int        `json:"volumeNumber"`
	CharacterName           string     `json:"characterName"`
	Name                    string     `json:"name"`
	Summary                 string     `json:"summary"`
	Description             string     `json:"description"`
	RoleFunctionInVolume    string     `json:"roleFunctionInVolume"`
	CurrentPersona          string     `json:"currentPersona"`
	CoreMotivation          string     `json:"coreMotivation"`
	HiddenTrumpCard         string     `json:"hiddenTrumpCard"`
	StanceRelationships     string     `json:"stanceRelationships"`
	RelationshipMatrix      string     `json:"relationshipMatrix"`
	IrreconcilableConflicts string     `json:"irreconcilableConflicts"`
	UnfinishedGoals         string     `json:"unfinishedGoals"`
	BehaviorBottomLine      string     `json:"behaviorBottomLine"`
	VolumeRole              string     `json:"volumeRole"`
	ExpectedAppearance      string     `json:"expectedAppearance"`
	RawProfile              string     `json:"rawProfile"`
	CreatedAt               *time.Time `json:"createdAt"`
	UpdatedAt               *time.Time `json:"updatedAt"`
}

type NovelFolder struct {
	ID         int64      `json:"id"`
	NovelID    int64      `json:"novelId"`
	FolderName string     `json:"folderName"`
	ParentID   *int64     `json:"parentId"`
	SortOrder  int        `json:"sortOrder"`
	IsSystem   bool       `json:"isSystem"`
	CreatedAt  *time.Time `json:"createdAt"`
	UpdatedAt  *time.Time `json:"updatedAt"`
}

type NovelDocument struct {
	ID        int64      `json:"id"`
	NovelID   int64      `json:"novelId"`
	FolderID  int64      `json:"folderId"`
	Title     string     `json:"title"`
	Content   string     `json:"content"`
	SortOrder int        `json:"sortOrder"`
	WordCount int        `json:"wordCount"`
	CreatedAt *time.Time `json:"createdAt"`
	UpdatedAt *time.Time `json:"updatedAt"`
}

type ReferenceFile struct {
	ID           int64      `json:"id"`
	NovelID      int64      `json:"novelId"`
	FileName     string     `json:"fileName"`
	FileType     string     `json:"fileType"`
	FileContent  string     `json:"fileContent"`
	FileSize     int64      `json:"fileSize"`
	OriginalPath string     `json:"originalPath"`
	WordCount    int        `json:"wordCount"`
	CreatedAt    *time.Time `json:"createdAt"`
	UpdatedAt    *time.Time `json:"updatedAt"`
}

type WritingVersionHistory struct {
	ID         int64      `json:"id"`
	NovelID    int64      `json:"novelId"`
	ChapterID  *int64     `json:"chapterId"`
	DocumentID *int64     `json:"documentId"`
	SourceType string     `json:"sourceType"`
	Content    string     `json:"content"`
	WordCount  int        `json:"wordCount"`
	DiffRatio  *float64   `json:"diffRatio"`
	CreatedAt  *time.Time `json:"createdAt"`
}
