package model

import "time"

type DashboardStats struct {
	TotalUsers      int64   `json:"totalUsers"`
	ActiveUsers     int64   `json:"activeUsers"`
	TotalNovels     int64   `json:"totalNovels"`
	DraftNovels     int64   `json:"draftNovels"`
	TotalChapters   int64   `json:"totalChapters"`
	TotalVolumes    int64   `json:"totalVolumes"`
	TotalWords      int64   `json:"totalWords"`
	TotalAITasks    int64   `json:"totalAITasks"`
	RunningAITasks  int64   `json:"runningAITasks"`
	FailedAITasks   int64   `json:"failedAITasks"`
	CompletedAITasks int64  `json:"completedAITasks"`
	TotalCost       float64 `json:"totalCost"`
	TodayNewUsers   int64   `json:"todayNewUsers"`
	TodayNewNovels  int64   `json:"todayNewNovels"`
}

type TrendPoint struct {
	Date  string `json:"date"`
	Count int64  `json:"count"`
}

type AITaskTypeStat struct {
	Type  string `json:"type"`
	Count int64  `json:"count"`
}

type RecentTask struct {
	ID                 int64      `json:"id"`
	Name               string     `json:"name"`
	Type               string     `json:"type"`
	Status             string     `json:"status"`
	ProgressPercentage int        `json:"progressPercentage"`
	ActualCost         float64    `json:"actualCost"`
	Username           string     `json:"username"`
	NovelTitle         string     `json:"novelTitle"`
	RetryCount         int        `json:"retryCount"`
	CreatedAt          time.Time  `json:"createdAt"`
	CompletedAt        *time.Time `json:"completedAt"`
}

type AITaskListItem struct {
	ID                 int64      `json:"id"`
	Name               string     `json:"name"`
	Type               string     `json:"type"`
	Status             string     `json:"status"`
	ProgressPercentage int        `json:"progressPercentage"`
	CostEstimate       float64    `json:"costEstimate"`
	ActualCost         float64    `json:"actualCost"`
	RetryCount         int        `json:"retryCount"`
	MaxRetries         int        `json:"maxRetries"`
	Username           string     `json:"username"`
	NovelTitle         string     `json:"novelTitle"`
	CreatedAt          time.Time  `json:"createdAt"`
	StartedAt          *time.Time `json:"startedAt"`
	CompletedAt        *time.Time `json:"completedAt"`
	Error              string     `json:"error,omitempty"`
}

type AITaskDetail struct {
	AITaskListItem
	UserID     int64  `json:"userId"`
	CreatedBy  int64  `json:"createdBy"`
	NovelID    int64  `json:"novelId"`
	Input      string `json:"input"`
	Output     string `json:"output"`
	Parameters string `json:"parameters"`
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

type NovelOutlineDetail struct {
	ID                 int64      `json:"id"`
	NovelID            int64      `json:"novelId"`
	Title              string     `json:"title"`
	Genre              string     `json:"genre"`
	BasicIdea          string     `json:"basicIdea"`
	CoreTheme          string     `json:"coreTheme"`
	MainCharacters     string     `json:"mainCharacters"`
	PlotStructure      string     `json:"plotStructure"`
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

type CharacterDetail struct {
	ID                    int64      `json:"id"`
	NovelID               int64      `json:"novelId"`
	Name                  string     `json:"name"`
	Alias                 string     `json:"alias"`
	Description           string     `json:"description"`
	Appearance            string     `json:"appearance"`
	Personality           string     `json:"personality"`
	Background            string     `json:"background"`
	Motivation            string     `json:"motivation"`
	Goals                 string     `json:"goals"`
	Conflicts             string     `json:"conflicts"`
	Relationships         string     `json:"relationships"`
	CharacterArc          string     `json:"characterArc"`
	IsProtagonist         bool       `json:"isProtagonist"`
	IsAntagonist          bool       `json:"isAntagonist"`
	IsMajorCharacter      bool       `json:"isMajorCharacter"`
	FirstAppearanceChapter int       `json:"firstAppearanceChapter"`
	LastAppearanceChapter int        `json:"lastAppearanceChapter"`
	AppearanceCount       int        `json:"appearanceCount"`
	CharacterType         string     `json:"characterType"`
	Status                string     `json:"status"`
	ImportanceScore       int        `json:"importanceScore"`
	Tags                  string     `json:"tags"`
	CharacterImageURL     string     `json:"characterImageUrl"`
	CreatedAt             *time.Time `json:"createdAt"`
	UpdatedAt             *time.Time `json:"updatedAt"`
}

type CharacterProfileDetail struct {
	ID                  int64      `json:"id"`
	NovelID             int64      `json:"novelId"`
	Name                string     `json:"name"`
	FirstAppearance     int        `json:"firstAppearance"`
	LastAppearance      int        `json:"lastAppearance"`
	AppearanceCount     int        `json:"appearanceCount"`
	Status              string     `json:"status"`
	StatusChangeChapter int        `json:"statusChangeChapter"`
	PersonalityTraits   string     `json:"personalityTraits"`
	KeyEvents           string     `json:"keyEvents"`
	Relationships       string     `json:"relationships"`
	ActionsHistory      string     `json:"actionsHistory"`
	ImportanceScore     int        `json:"importanceScore"`
	CreatedTime         *time.Time `json:"createdTime"`
	UpdatedTime         *time.Time `json:"updatedTime"`
}

type ForeshadowingDetail struct {
	ID              int64      `json:"id"`
	NovelID         int64      `json:"novelId"`
	Content         string     `json:"content"`
	PlantedChapter  int        `json:"plantedChapter"`
	ResolvedChapter int        `json:"resolvedChapter"`
	Status          string     `json:"status"`
	Type            string     `json:"type"`
	Priority        int        `json:"priority"`
	ContextInfo     string     `json:"contextInfo"`
	CreatedTime     *time.Time `json:"createdTime"`
	ResolvedTime    *time.Time `json:"resolvedTime"`
}

type ChronicleDetail struct {
	ID              int64      `json:"id"`
	NovelID         int64      `json:"novelId"`
	ChapterNumber   int        `json:"chapterNumber"`
	Events          string     `json:"events"`
	TimelineInfo    string     `json:"timelineInfo"`
	EventType       string     `json:"eventType"`
	ImportanceLevel int        `json:"importanceLevel"`
	CreatedTime     *time.Time `json:"createdTime"`
}

type WorldDictionaryDetail struct {
	ID          int64      `json:"id"`
	NovelID     int64      `json:"novelId"`
	Term        string     `json:"term"`
	Type        string     `json:"type"`
	FirstMention int       `json:"firstMention"`
	Description string     `json:"description"`
	ContextInfo string     `json:"contextInfo"`
	UsageCount  int        `json:"usageCount"`
	IsImportant bool       `json:"isImportant"`
	CreatedTime *time.Time `json:"createdTime"`
	UpdatedTime *time.Time `json:"updatedTime"`
}

type NovelStatistics struct {
	TotalWords             int64   `json:"totalWords"`
	TotalChapters          int64   `json:"totalChapters"`
	PublishedChapters      int64   `json:"publishedChapters"`
	DraftChapters          int64   `json:"draftChapters"`
	TotalVolumes           int64   `json:"totalVolumes"`
	CharacterCount         int64   `json:"characterCount"`
	CharacterProfileCount  int64   `json:"characterProfileCount"`
	ForeshadowingCount     int64   `json:"foreshadowingCount"`
	OpenForeshadowingCount int64   `json:"openForeshadowingCount"`
	ChronicleCount         int64   `json:"chronicleCount"`
	WorldTermCount         int64   `json:"worldTermCount"`
	ChapterOutlineCount    int64   `json:"chapterOutlineCount"`
	AverageChapterWords    float64 `json:"averageChapterWords"`
	VolumeProgress         float64 `json:"volumeProgress"`
}
