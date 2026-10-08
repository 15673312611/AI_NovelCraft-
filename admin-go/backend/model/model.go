package model

import "time"

type User struct {
	ID            int64      `gorm:"primaryKey" json:"id"`
	Username      string     `json:"username"`
	Email         string     `json:"email"`
	Password      string     `json:"-"`
	Nickname      string     `json:"nickname"`
	AvatarURL     string     `json:"avatarUrl"`
	Status        string     `json:"status"`
	Role          string     `json:"role"`
	EmailVerified bool       `json:"emailVerified"`
	WechatOpenid  string     `json:"wechatOpenid"`
	LoginType     string     `json:"loginType"`
	CreatedAt     time.Time  `json:"createdAt"`
	UpdatedAt     time.Time  `json:"updatedAt"`
	LastLoginAt   *time.Time `json:"lastLoginAt"`
}

func (User) TableName() string { return "users" }

type UserDTO struct {
	ID               int64      `json:"id"`
	Username         string     `json:"username"`
	Email            string     `json:"email"`
	Password         string     `json:"password,omitempty"`
	Nickname         string     `json:"nickname"`
	AvatarURL        string     `json:"avatarUrl"`
	Roles            string     `json:"roles"`
	Status           string     `json:"status"`
	NovelCount       int        `json:"novelCount"`
	AITaskCount      int        `json:"aiTaskCount"`
	Balance          float64    `json:"balance"`
	TotalRecharged   float64    `json:"totalRecharged"`
	TotalConsumed    float64    `json:"totalConsumed"`
	TotalGifted      float64    `json:"totalGifted"`
	FrozenAmount     float64    `json:"frozenAmount"`
	DailyFreeBalance float64    `json:"dailyFreeBalance"`
	CreatedAt        *time.Time `json:"createdAt"`
	UpdatedAt        *time.Time `json:"updatedAt"`
	LastLoginAt      *time.Time `json:"lastLoginAt"`
	LastLoginIP      string     `json:"lastLoginIp"`
	LastAuthAt       *time.Time `json:"lastAuthAt"`
	RegisterIP       string     `json:"registerIp"`
	BrowserID        string     `json:"browserId"`
	FingerprintHash  string     `json:"fingerprintHash"`
	AuthUserAgent    string     `json:"authUserAgent"`
}

type Novel struct {
	ID                  int64     `gorm:"primaryKey" json:"id"`
	Title               string    `json:"title"`
	Subtitle            string    `json:"subtitle"`
	CoverImageURL       string    `json:"coverImageUrl"`
	Description         string    `json:"description"`
	Genre               string    `json:"genre"`
	Tags                string    `json:"tags"`
	Status              string    `json:"status"`
	WordCount           int       `json:"wordCount"`
	ChapterCount        int       `json:"chapterCount"`
	AuthorID            int64     `json:"authorId"`
	CreatedBy           int64     `json:"createdBy"`
	CreationStage       string    `json:"creationStage"`
	TargetTotalChapters int       `json:"targetTotalChapters"`
	WordsPerChapter     int       `json:"wordsPerChapter"`
	PlannedVolumeCount  int       `json:"plannedVolumeCount"`
	Outline             string    `json:"outline"`
	CreatedAt           time.Time `json:"createdAt"`
	UpdatedAt           time.Time `json:"updatedAt"`
}

func (Novel) TableName() string { return "novels" }

type NovelDTO struct {
	ID           int64      `json:"id"`
	Title        string     `json:"title"`
	Author       string     `json:"author"`
	Genre        string     `json:"genre"`
	Status       string     `json:"status"`
	ChapterCount int        `json:"chapterCount"`
	WordCount    int        `json:"wordCount"`
	CreatedAt    *time.Time `json:"createdAt"`
	UpdatedAt    *time.Time `json:"updatedAt"`
}

type Chapter struct {
	ID            int64     `gorm:"primaryKey" json:"id"`
	NovelID       int64     `json:"novelId"`
	Title         string    `json:"title"`
	Content       string    `json:"content"`
	SimpleContent string    `json:"simpleContent"`
	ChapterNumber int       `json:"chapterNumber"`
	Status        string    `json:"status"`
	WordCount     int       `json:"wordCount"`
	Summary       string    `json:"summary"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

func (Chapter) TableName() string { return "chapters" }

type NovelOutline struct {
	ID                 int64     `gorm:"primaryKey" json:"id"`
	NovelID            int64     `json:"novelId"`
	Title              string    `json:"title"`
	Status             string    `json:"status"`
	TargetChapterCount int       `json:"targetChapterCount"`
	CoreTheme          string    `json:"coreTheme"`
	PlotStructure      string    `json:"plotStructure"`
	CreatedAt          time.Time `json:"createdAt"`
	UpdatedAt          time.Time `json:"updatedAt"`
}

func (NovelOutline) TableName() string { return "novel_outlines" }

type NovelVolume struct {
	ID                 int64     `gorm:"primaryKey" json:"id"`
	NovelID            int64     `json:"novelId"`
	Title              string    `json:"title"`
	VolumeNumber       int       `json:"volumeNumber"`
	ChapterStart       int       `json:"chapterStart"`
	ChapterEnd         int       `json:"chapterEnd"`
	Status             string    `json:"status"`
	Theme              string    `json:"theme"`
	Description        string    `json:"description"`
	ContentOutline     string    `json:"contentOutline"`
	EstimatedWordCount int       `json:"estimatedWordCount"`
	ActualWordCount    int       `json:"actualWordCount"`
	CreatedAt          time.Time `json:"createdAt"`
	UpdatedAt          time.Time `json:"updatedAt"`
}

func (NovelVolume) TableName() string { return "novel_volumes" }

type VolumeChapterOutline struct {
	ID            int64     `gorm:"primaryKey" json:"id"`
	NovelID       int64     `json:"novelId"`
	VolumeID      int64     `json:"volumeId"`
	ChapterNumber int       `json:"chapterNumber"`
	Title         string    `json:"title"`
	Phase         string    `json:"phase"`
	Status        string    `json:"status"`
	Priority      int       `json:"priority"`
	MainGoal      string    `json:"mainGoal"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

func (VolumeChapterOutline) TableName() string { return "volume_chapter_outlines" }

type AIModel struct {
	ID               int64     `gorm:"column:id;primaryKey" json:"id"`
	ModelID          string    `gorm:"column:model_id" json:"modelId"`
	DisplayName      string    `gorm:"column:display_name" json:"displayName"`
	Provider         string    `gorm:"column:provider" json:"provider"`
	APIBaseURL       string    `gorm:"column:api_base_url" json:"apiBaseUrl"`
	APIKeyRef        string    `gorm:"column:api_key_ref" json:"apiKeyRef"`
	MaxTokens        int       `gorm:"column:max_tokens" json:"maxTokens"`
	CostPer1k        float64   `gorm:"column:cost_per_1k" json:"costPer1k"`
	InputPricePer1k  float64   `gorm:"column:input_price_per_1k" json:"inputPricePer1k"`
	OutputPricePer1k float64   `gorm:"column:output_price_per_1k" json:"outputPricePer1k"`
	CostMultiplier   float64   `gorm:"column:cost_multiplier" json:"costMultiplier"`
	Temperature      float64   `gorm:"column:temperature" json:"temperature"`
	Available        bool      `gorm:"column:available" json:"available"`
	IsDefault        bool      `gorm:"column:is_default" json:"isDefault"`
	SortOrder        int       `gorm:"column:sort_order" json:"sortOrder"`
	Description      string    `gorm:"column:description" json:"description"`
	CreatedAt        time.Time `gorm:"column:created_at" json:"createdAt"`
	UpdatedAt        time.Time `gorm:"column:updated_at" json:"updatedAt"`
}

func (AIModel) TableName() string { return "ai_model" }

type AIImageModel struct {
	ID             int64     `gorm:"column:id;primaryKey" json:"id"`
	ModelID        string    `gorm:"column:model_id" json:"modelId"`
	DisplayName    string    `gorm:"column:display_name" json:"displayName"`
	Provider       string    `gorm:"column:provider" json:"provider"`
	APIBaseURL     string    `gorm:"column:api_base_url" json:"apiBaseUrl"`
	APIKey         string    `gorm:"column:api_key" json:"-"`
	// APIKeyMasked is a read-only display hint (e.g. "sk-1***abcd"), populated by handlers; never the raw key.
	APIKeyMasked   string    `gorm:"-" json:"apiKeyMasked,omitempty"`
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

type SystemAIConfig struct {
	ID          int64  `gorm:"primaryKey" json:"id"`
	ConfigKey   string `json:"configKey"`
	ConfigValue string `json:"configValue"`
	Description string `json:"description"`
	IsEncrypted bool   `json:"isEncrypted"`
}

func (SystemAIConfig) TableName() string { return "system_ai_config" }

type UserCredit struct {
	ID                 int64      `gorm:"primaryKey" json:"id"`
	UserID             int64      `json:"userId"`
	Balance            float64    `json:"balance"`
	TotalRecharged     float64    `json:"totalRecharged"`
	TotalConsumed      float64    `json:"totalConsumed"`
	TotalGifted        float64    `json:"totalGifted"`
	FrozenAmount       float64    `json:"frozenAmount"`
	DailyFreeBalance   float64    `json:"dailyFreeBalance"`
	DailyFreeLastReset *time.Time `json:"dailyFreeLastReset"`
	CreatedAt          time.Time  `json:"createdAt"`
	UpdatedAt          time.Time  `json:"updatedAt"`
	// joined fields
	Username        string     `gorm:"-" json:"username"`
	Email           string     `gorm:"-" json:"email"`
	Nickname        string     `gorm:"-" json:"nickname"`
	Role            string     `gorm:"-" json:"role"`
	Status          string     `gorm:"-" json:"status"`
	UserCreatedAt   *time.Time `gorm:"-" json:"userCreatedAt"`
	LastLoginAt     *time.Time `gorm:"-" json:"lastLoginAt"`
	LastLoginIP     string     `gorm:"-" json:"lastLoginIp"`
	RegisterIP      string     `gorm:"-" json:"registerIp"`
	BrowserID       string     `gorm:"-" json:"browserId"`
	FingerprintHash string     `gorm:"-" json:"fingerprintHash"`
}

func (UserCredit) TableName() string { return "user_credits" }

type CreditTransaction struct {
	ID            int64     `gorm:"primaryKey" json:"id"`
	UserID        int64     `json:"userId"`
	Type          string    `json:"type"`
	Amount        float64   `json:"amount"`
	BalanceBefore float64   `json:"balanceBefore"`
	BalanceAfter  float64   `json:"balanceAfter"`
	Description   string    `json:"description"`
	ModelID       string    `json:"modelId"`
	InputTokens   int       `json:"inputTokens"`
	OutputTokens  int       `json:"outputTokens"`
	CreditSource  string    `json:"creditSource"`
	OperatorID    *int64    `json:"operatorId"`
	CreatedAt     time.Time `json:"createdAt"`
	// joined
	Username     string `gorm:"-" json:"username"`
	OperatorName string `gorm:"-" json:"operatorName"`
}

func (CreditTransaction) TableName() string { return "credit_transactions" }

type CreditPackage struct {
	ID          int64   `gorm:"primaryKey" json:"id"`
	Name        string  `json:"name"`
	Price       float64 `json:"price"`
	Credits     float64 `json:"credits"`
	Description string  `json:"description"`
	IsActive    bool    `json:"isActive"`
	SortOrder   int     `json:"sortOrder"`
}

func (CreditPackage) TableName() string { return "credit_packages" }

type CreditRedeemCode struct {
	ID             int64      `gorm:"primaryKey" json:"id"`
	Code           string     `json:"code"`
	Name           string     `json:"name"`
	Credits        float64    `json:"credits"`
	Description    string     `json:"description"`
	Status         string     `json:"status"`
	ExpiresAt      *time.Time `json:"expiresAt"`
	UsedBy         *int64     `json:"usedBy"`
	UsedAt         *time.Time `json:"usedAt"`
	UsedCount      int        `json:"usedCount"`
	MaxTotalUses   *int       `json:"maxTotalUses"`
	MaxUsesPerUser int        `json:"maxUsesPerUser"`
	CreatedBy      *int64     `json:"createdBy"`
	CreatedAt      time.Time  `json:"createdAt"`
	UpdatedAt      time.Time  `json:"updatedAt"`
	UsedByUsername string     `gorm:"-" json:"usedByUsername"`
}

func (CreditRedeemCode) TableName() string { return "credit_redeem_codes" }

type AITask struct {
	ID          int64      `gorm:"primaryKey" json:"id"`
	Name        string     `json:"name"`
	Type        string     `json:"type"`
	Status      string     `json:"status"`
	Progress    int        `json:"progress"`
	ActualCost  float64    `json:"actualCost"`
	UserID      int64      `json:"userId"`
	CreatedAt   time.Time  `json:"createdAt"`
	CompletedAt *time.Time `json:"completedAt"`
	// joined
	Username string `gorm:"-" json:"username"`
}

func (AITask) TableName() string { return "ai_tasks" }

type Prompt struct {
	ID          int64     `gorm:"primaryKey" json:"id"`
	Name        string    `json:"name"`
	Category    string    `json:"category"`
	Type        string    `json:"type"`
	UserID      *int64    `json:"userId"`
	Content     string    `json:"content"`
	Description string    `json:"description"`
	Remark      string    `json:"remark"`
	PromptKey   string    `json:"promptKey"`
	Variables   string    `json:"variables"`
	UsageCount  *int      `json:"usageCount"`
	IsActive    bool      `json:"isActive"`
	IsDefault   bool      `json:"isDefault"`
	SortOrder   int       `json:"sortOrder"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
	// joined
	FavoriteCount int `gorm:"-" json:"favoriteCount"`
}

func (Prompt) TableName() string { return "prompt_templates" }

type AgentSkill struct {
	ID               int64     `gorm:"primaryKey" json:"id"`
	Name             string    `json:"name"`
	Slug             string    `json:"slug"`
	Description      string    `json:"description"`
	Category         string    `json:"category"`
	Scope            string    `json:"scope"`
	OwnerUserID      *int64    `json:"ownerUserId"`
	PromptTemplateID *int64    `json:"promptTemplateId"`
	ConfigJSON       string    `json:"configJson"`
	TriggerKeywords  string    `json:"triggerKeywords"`
	ToolPreferences  string    `json:"toolPreferences"`
	IsEnabled        bool      `json:"isEnabled"`
	IsManualOnly     bool      `json:"isManualOnly"`
	IsSystem         bool      `json:"isSystem"`
	UsageCount       int       `json:"usageCount"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt"`
}

func (AgentSkill) TableName() string { return "agent_skills" }

type QimaoNovel struct {
	ID           int64      `gorm:"primaryKey" json:"id"`
	NovelTitle   string     `json:"novelTitle"`
	Author       string     `json:"author"`
	Category     string     `json:"category"`
	ChapterCount int        `json:"chapterCount"`
	Status       string     `json:"status"`
	CoverURL     string     `json:"coverUrl"`
	Description  string     `json:"description"`
	WordCount    int        `json:"wordCount"`
	ScrapedAt    *time.Time `json:"scrapedAt"`
	CreatedAt    time.Time  `json:"createdAt"`
}

func (QimaoNovel) TableName() string { return "qimao_novels" }

// Pagination helpers
type PageResult struct {
	Records       interface{} `json:"records"`
	Content       interface{} `json:"content"`
	Total         int64       `json:"total"`
	TotalElements int64       `json:"totalElements"`
	Pages         int64       `json:"pages"`
	TotalPages    int64       `json:"totalPages"`
	Current       int64       `json:"current"`
	CurrentPage   int64       `json:"currentPage"`
	Number        int64       `json:"number"`
	Size          int64       `json:"size"`
	First         bool        `json:"first"`
	Last          bool        `json:"last"`
	Empty         bool        `json:"empty"`
}

func NewPageResult(records interface{}, total int64, page, size int) PageResult {
	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = 10
	}
	pages := total / int64(size)
	if total%int64(size) != 0 {
		pages++
	}
	current := int64(page)
	number := current - 1
	if number < 0 {
		number = 0
	}
	first := current <= 1
	last := pages == 0 || current >= pages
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
		First:         first,
		Last:          last,
		Empty:         total == 0,
	}
}

// Spring-style page response (for credit endpoints that use content/totalElements)
type SpringPageResult struct {
	Records       interface{} `json:"records"`
	Content       interface{} `json:"content"`
	Total         int64       `json:"total"`
	TotalElements int64       `json:"totalElements"`
	Pages         int64       `json:"pages"`
	TotalPages    int64       `json:"totalPages"`
	Current       int64       `json:"current"`
	CurrentPage   int64       `json:"currentPage"`
	Number        int64       `json:"number"`
	Size          int64       `json:"size"`
	First         bool        `json:"first"`
	Last          bool        `json:"last"`
	Empty         bool        `json:"empty"`
}

func NewSpringPageResult(content interface{}, total int64, page, size int) SpringPageResult {
	if page < 0 {
		page = 0
	}
	if size < 1 {
		size = 20
	}
	pages := total / int64(size)
	if total%int64(size) != 0 {
		pages++
	}
	current := int64(page)
	first := current <= 0
	last := pages == 0 || current >= pages-1
	return SpringPageResult{
		Records:       content,
		Content:       content,
		Total:         total,
		TotalElements: total,
		Pages:         pages,
		TotalPages:    pages,
		Current:       current,
		CurrentPage:   current,
		Number:        current,
		Size:          int64(size),
		First:         first,
		Last:          last,
		Empty:         total == 0,
	}
}
