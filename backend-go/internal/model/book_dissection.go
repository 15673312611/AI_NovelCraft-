package model

import "time"

// ================================================================
// 拆书系统 V2（朱批）数据模型与 JSON 结构定义
// ================================================================

// BDBook 参考作品（bd_books）
type BDBook struct {
	ID                    int64     `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	UserID                int64     `gorm:"column:user_id;not null;index:idx_bd_books_user" json:"userId"`
	Title                 string    `gorm:"column:title;type:varchar(200);not null" json:"title"`
	Author                string    `gorm:"column:author;type:varchar(100);default:''" json:"author"`
	GenreTags             string    `gorm:"column:genre_tags;type:text" json:"-"`
	WordCount             int       `gorm:"column:word_count;default:0" json:"wordCount"`
	ChapterCount          int       `gorm:"column:chapter_count;default:0" json:"chapterCount"`
	DissectedChapterCount int       `gorm:"column:dissected_chapter_count;default:0" json:"dissectedChapterCount"`
	Status                string    `gorm:"column:status;type:varchar(24);default:'IDLE'" json:"status"` // IDLE | RUNNING | PARTIAL | DONE
	HasRawText            bool      `gorm:"column:has_raw_text;default:true" json:"hasRawText"`
	MiniCurve             string    `gorm:"column:mini_curve;type:text" json:"-"`
	CoverSeed             int       `gorm:"column:cover_seed;default:0" json:"coverSeed"`
	CreatedAt             time.Time `gorm:"column:created_at;autoCreateTime" json:"createdAt"`
	UpdatedAt             time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updatedAt"`
}

func (BDBook) TableName() string { return "bd_books" }

// BDChapter 参考章节（bd_chapters）
type BDChapter struct {
	ID         int64     `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	BookID     int64     `gorm:"column:book_id;not null;uniqueIndex:uk_bd_chap" json:"bookId"`
	ChapterNo  int       `gorm:"column:chapter_no;not null;uniqueIndex:uk_bd_chap" json:"chapterNo"`
	Title      string    `gorm:"column:title;type:varchar(255);default:''" json:"title"`
	WordCount  int       `gorm:"column:word_count;default:0" json:"wordCount"`
	Paragraphs *string   `gorm:"column:paragraphs;type:mediumtext" json:"-"` // JSON string[]，清理原文后为 NULL
	CardStatus string    `gorm:"column:card_status;type:varchar(20);default:'PENDING'" json:"cardStatus"` // PENDING | DONE | FAILED
	Annotated  bool      `gorm:"column:annotated;default:false" json:"annotated"`
	CreatedAt  time.Time `gorm:"column:created_at;autoCreateTime" json:"createdAt"`
}

func (BDChapter) TableName() string { return "bd_chapters" }

// BDChapterCard L1 逐章结构卡（bd_chapter_cards）
type BDChapterCard struct {
	ID         int64     `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	BookID     int64     `gorm:"column:book_id;not null;index:idx_bd_cards_book" json:"bookId"`
	ChapterID  int64     `gorm:"column:chapter_id;not null;uniqueIndex:uk_bd_card_chap" json:"chapterId"`
	ChapterNo  int       `gorm:"column:chapter_no;not null;index:idx_bd_cards_book" json:"chapterNo"`
	CardJSON   string    `gorm:"column:card_json;type:longtext" json:"-"`
	UserEdited bool      `gorm:"column:user_edited;default:false" json:"userEdited"`
	ModelID    string    `gorm:"column:model_id;type:varchar(120);default:''" json:"modelId"`
	ErrorMsg   string    `gorm:"column:error_msg;type:text" json:"errorMsg"`
	UpdatedAt  time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updatedAt"`
}

func (BDChapterCard) TableName() string { return "bd_chapter_cards" }

// BDChapterAnnotation L4 精批与个人笔记（bd_chapter_annotations）
type BDChapterAnnotation struct {
	ID             int64     `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	BookID         int64     `gorm:"column:book_id;not null;index:idx_bd_annot_book" json:"bookId"`
	ChapterID      int64     `gorm:"column:chapter_id;not null;uniqueIndex:uk_bd_annot_chap" json:"chapterId"`
	ChapterNo      int       `gorm:"column:chapter_no;not null" json:"chapterNo"`
	AnalysisJSON   string    `gorm:"column:analysis_json;type:longtext" json:"-"`
	MarginaliaJSON string    `gorm:"column:marginalia_json;type:longtext" json:"-"`
	UserNotesJSON  string    `gorm:"column:user_notes_json;type:longtext" json:"-"`
	ModelID        string    `gorm:"column:model_id;type:varchar(120);default:''" json:"modelId"`
	UpdatedAt      time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updatedAt"`
}

func (BDChapterAnnotation) TableName() string { return "bd_chapter_annotations" }

// BDArc L2 剧情弧（bd_arcs）
type BDArc struct {
	ID            int64     `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	BookID        int64     `gorm:"column:book_id;not null;index:idx_bd_arcs_book" json:"bookId"`
	ArcIndex      int       `gorm:"column:arc_index;default:0" json:"arcIndex"`
	StartNo       int       `gorm:"column:start_no;not null" json:"startNo"`
	EndNo         int       `gorm:"column:end_no;not null" json:"endNo"`
	Name          string    `gorm:"column:name;type:varchar(160);not null" json:"name"`
	Stage         string    `gorm:"column:stage;type:varchar(64);default:''" json:"stage"`
	Goal          string    `gorm:"column:goal;type:text" json:"goal"`
	Obstacle      string    `gorm:"column:obstacle;type:text" json:"obstacle"`
	ClimaxNo      int       `gorm:"column:climax_no;default:0" json:"climaxNo"`
	Outcome       string    `gorm:"column:outcome;type:text" json:"outcome"`
	Formula       string    `gorm:"column:formula;type:text" json:"formula"`
	FunctionsJSON string    `gorm:"column:functions_json;type:text" json:"-"`
	DeepReviewMD  string    `gorm:"column:deep_review_md;type:mediumtext" json:"deepReviewMd"`
	UserAdjusted  bool      `gorm:"column:user_adjusted;default:false" json:"userAdjusted"`
	UpdatedAt     time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updatedAt"`
}

func (BDArc) TableName() string { return "bd_arcs" }

// BDPayoffChain L2 爽点链路（bd_payoff_chains）
type BDPayoffChain struct {
	ID                  int64     `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	BookID              int64     `gorm:"column:book_id;not null;index:idx_bd_payoff_book" json:"bookId"`
	ArcID               *int64    `gorm:"column:arc_id" json:"arcId"`
	Name                string    `gorm:"column:name;type:varchar(160);not null" json:"name"`
	PayoffType          string    `gorm:"column:payoff_type;type:varchar(64);default:''" json:"payoffType"`
	StartNo             int       `gorm:"column:start_no;default:0" json:"startNo"`
	ReleaseNo           int       `gorm:"column:release_no;default:0" json:"releaseNo"`
	EndNo               int       `gorm:"column:end_no;default:0" json:"endNo"`
	SuppressionChapters int       `gorm:"column:suppression_chapters;default:0" json:"suppressionChapters"`
	ReleaseType         string    `gorm:"column:release_type;type:varchar(20);default:'单次'" json:"releaseType"`
	WitnessScale        string    `gorm:"column:witness_scale;type:varchar(32);default:'小群'" json:"witnessScale"`
	WinCost             string    `gorm:"column:win_cost;type:text" json:"winCost"`
	StepsJSON           string    `gorm:"column:steps_json;type:text" json:"-"`
	UpdatedAt           time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updatedAt"`
}

func (BDPayoffChain) TableName() string { return "bd_payoff_chains" }

// BDCharacter L2 人物谱（bd_characters）
type BDCharacter struct {
	ID              int64     `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	BookID          int64     `gorm:"column:book_id;not null;index:idx_bd_char_book" json:"bookId"`
	Name            string    `gorm:"column:name;type:varchar(100);not null" json:"name"`
	AliasesJSON     string    `gorm:"column:aliases_json;type:text" json:"-"`
	Role            string    `gorm:"column:role;type:varchar(32);default:''" json:"role"`
	AppearancesJSON string    `gorm:"column:appearances_json;type:text" json:"-"`
	AppearanceCount int       `gorm:"column:appearance_count;default:0" json:"appearanceCount"`
	ProfileJSON     string    `gorm:"column:profile_json;type:text" json:"-"`
	RelationsJSON   string    `gorm:"column:relations_json;type:text" json:"-"`
	UpdatedAt       time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updatedAt"`
}

func (BDCharacter) TableName() string { return "bd_characters" }

// BDSetting L2 世界设定集（bd_settings）
type BDSetting struct {
	ID             int64     `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	BookID         int64     `gorm:"column:book_id;not null;index:idx_bd_set_book" json:"bookId"`
	Category       string    `gorm:"column:category;type:varchar(32);default:'规则'" json:"category"`
	Name           string    `gorm:"column:name;type:varchar(120);not null" json:"name"`
	FirstChapterNo int       `gorm:"column:first_chapter_no;default:1" json:"firstChapterNo"`
	Description    string    `gorm:"column:description;type:text" json:"description"`
	ConstraintNote string    `gorm:"column:constraint_note;type:text" json:"constraintNote"`
	UpdatedAt      time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updatedAt"`
}

func (BDSetting) TableName() string { return "bd_settings" }

// BDThread L2 伏笔链（bd_threads）
type BDThread struct {
	ID            int64     `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	BookID        int64     `gorm:"column:book_id;not null;index:idx_bd_thread_book" json:"bookId"`
	ThreadKey     string    `gorm:"column:thread_key;type:varchar(160);not null" json:"threadKey"`
	Category      string    `gorm:"column:category;type:varchar(32);default:'剧情'" json:"category"`
	PlantNo       int       `gorm:"column:plant_no;default:1" json:"plantNo"`
	PlantDesc     string    `gorm:"column:plant_desc;type:text" json:"plantDesc"`
	RemindsJSON   string    `gorm:"column:reminds_json;type:text" json:"-"`
	PayoffNo      *int      `gorm:"column:payoff_no" json:"payoffNo"`
	PayoffDesc    string    `gorm:"column:payoff_desc;type:text" json:"payoffDesc"`
	Span          int       `gorm:"column:span;default:0" json:"span"`
	Status        string    `gorm:"column:status;type:varchar(20);default:'OPEN'" json:"status"` // PAID_OFF | OPEN | ABANDONED
	TechniqueNote string    `gorm:"column:technique_note;type:text" json:"techniqueNote"`
	UpdatedAt     time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updatedAt"`
}

func (BDThread) TableName() string { return "bd_threads" }

// BDInsight L3 书级洞察（bd_insights）
type BDInsight struct {
	BookID            int64     `gorm:"column:book_id;primaryKey" json:"bookId"`
	DNAJSON           string    `gorm:"column:dna_json;type:longtext" json:"-"`
	GoldenThreeJSON   string    `gorm:"column:golden_three_json;type:longtext" json:"-"`
	LearnJSON         string    `gorm:"column:learn_json;type:text" json:"-"`
	AvoidJSON         string    `gorm:"column:avoid_json;type:text" json:"-"`
	MetricsJSON       string    `gorm:"column:metrics_json;type:text" json:"-"`
	TensionSeriesJSON string    `gorm:"column:tension_series_json;type:longtext" json:"-"`
	UpdatedAt         time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updatedAt"`
}

func (BDInsight) TableName() string { return "bd_insights" }

// BDReport 专题深度报告（bd_reports）
type BDReport struct {
	ID                int64     `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	BookID            int64     `gorm:"column:book_id;not null;index:idx_bd_rep_book" json:"bookId"`
	Kind              string    `gorm:"column:kind;type:varchar(48);not null" json:"kind"`
	Title             string    `gorm:"column:title;type:varchar(200);not null" json:"title"`
	SummaryPointsJSON string    `gorm:"column:summary_points_json;type:text" json:"-"`
	ContentMD         string    `gorm:"column:content_md;type:longtext" json:"contentMd"`
	Status            string    `gorm:"column:status;type:varchar(20);default:'DONE'" json:"status"` // RUNNING | DONE | ERROR
	ModelID           string    `gorm:"column:model_id;type:varchar(120);default:''" json:"modelId"`
	UserEdited        bool      `gorm:"column:user_edited;default:false" json:"userEdited"`
	ErrorMsg          string    `gorm:"column:error_msg;type:text" json:"errorMsg"`
	CreatedAt         time.Time `gorm:"column:created_at;autoCreateTime" json:"createdAt"`
	UpdatedAt         time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updatedAt"`
}

func (BDReport) TableName() string { return "bd_reports" }

// BDTemplate 七类去原作化模板（bd_templates）
type BDTemplate struct {
	ID                int64     `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	UserID            int64     `gorm:"column:user_id;not null;index:idx_bd_tpl_user" json:"userId"`
	BookID            *int64    `gorm:"column:book_id" json:"bookId"`
	BookTitle         string    `gorm:"column:book_title;type:varchar(200);default:''" json:"bookTitle"`
	Type              string    `gorm:"column:type;type:varchar(32);not null" json:"type"` // opening | pacing | payoff_chain | plot_unit | character | golden_finger | scene_craft
	Name              string    `gorm:"column:name;type:varchar(200);not null" json:"name"`
	GenreTags         string    `gorm:"column:genre_tags;type:text" json:"-"`
	StageTags         string    `gorm:"column:stage_tags;type:text" json:"-"`
	OriginalJSON      string    `gorm:"column:original_json;type:longtext" json:"-"`
	DeorigJSON        string    `gorm:"column:deorig_json;type:longtext" json:"-"`
	ResidualTermsJSON string    `gorm:"column:residual_terms_json;type:text" json:"-"`
	Status            string    `gorm:"column:status;type:varchar(20);default:'DRAFT'" json:"status"` // DRAFT | CONFIRMED
	UseCount          int       `gorm:"column:use_count;default:0" json:"useCount"`
	CreatedAt         time.Time `gorm:"column:created_at;autoCreateTime" json:"createdAt"`
	UpdatedAt         time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updatedAt"`
}

func (BDTemplate) TableName() string { return "bd_templates" }

// BDJob 拆书异步任务（bd_jobs）
type BDJob struct {
	ID               int64      `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	UserID           int64      `gorm:"column:user_id;not null;index:idx_bd_jobs_user" json:"userId"`
	BookID           int64      `gorm:"column:book_id;not null;index:idx_bd_jobs_book" json:"bookId"`
	Plan             string     `gorm:"column:plan;type:varchar(24);default:'standard'" json:"plan"` // quick | standard | full | custom | extend
	StartNo          int        `gorm:"column:start_no;default:1" json:"startNo"`
	EndNo            int        `gorm:"column:end_no;default:100" json:"endNo"`
	ModelL1          string     `gorm:"column:model_l1;type:varchar(120);default:''" json:"modelL1"`
	ModelDeep        string     `gorm:"column:model_deep;type:varchar(120);default:''" json:"modelDeep"`
	IncludeReports   bool       `gorm:"column:include_reports;default:false" json:"includeReports"`
	Status           string     `gorm:"column:status;type:varchar(24);default:'PENDING'" json:"status"` // PENDING | RUNNING | PAUSED | PAUSED_NO_CREDIT | DONE | FAILED | CANCELLED
	TotalItems       int        `gorm:"column:total_items;default:0" json:"totalItems"`
	DoneItems        int        `gorm:"column:done_items;default:0" json:"doneItems"`
	FailedItems      int        `gorm:"column:failed_items;default:0" json:"failedItems"`
	CurrentStage     string     `gorm:"column:current_stage;type:varchar(24);default:'L1'" json:"currentStage"`
	CreditsEstimated float64    `gorm:"column:credits_estimated;type:decimal(12,4);default:0" json:"creditsEstimated"`
	CreditsUsed      float64    `gorm:"column:credits_used;type:decimal(12,4);default:0" json:"creditsUsed"`
	StartedAt        *time.Time `gorm:"column:started_at" json:"startedAt"`
	FinishedAt       *time.Time `gorm:"column:finished_at" json:"finishedAt"`
	CreatedAt        time.Time  `gorm:"column:created_at;autoCreateTime" json:"createdAt"`
	UpdatedAt        time.Time  `gorm:"column:updated_at;autoUpdateTime" json:"updatedAt"`
}

func (BDJob) TableName() string { return "bd_jobs" }

// BDJobItem 拆书任务子项（bd_job_items）
type BDJobItem struct {
	ID          int64     `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	JobID       int64     `gorm:"column:job_id;not null;index:idx_bd_items_job" json:"jobId"`
	Stage       string    `gorm:"column:stage;type:varchar(16);not null" json:"stage"` // L1 | L2 | L3 | TPL | REPORT
	TargetKey   string    `gorm:"column:target_key;type:varchar(64);not null" json:"targetKey"`
	Status      string    `gorm:"column:status;type:varchar(16);default:'PENDING'" json:"status"` // PENDING | RUNNING | DONE | FAILED
	Attempts    int       `gorm:"column:attempts;default:0" json:"attempts"`
	ErrorMsg    string    `gorm:"column:error_msg;type:text" json:"errorMsg"`
	CreditsUsed float64   `gorm:"column:credits_used;type:decimal(12,4);default:0" json:"creditsUsed"`
	UpdatedAt   time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updatedAt"`
}

func (BDJobItem) TableName() string { return "bd_job_items" }

// BDForkSession 改写开书会话（bd_fork_sessions）
type BDForkSession struct {
	ID                int64     `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	UserID            int64     `gorm:"column:user_id;not null;index:idx_bd_fork_user" json:"userId"`
	BookID            int64     `gorm:"column:book_id;not null;index:idx_bd_fork_book" json:"bookId"`
	ConfigJSON        string    `gorm:"column:config_json;type:text" json:"-"`
	TemplateIDsJSON   string    `gorm:"column:template_ids_json;type:text" json:"-"`
	PitchesJSON       string    `gorm:"column:pitches_json;type:longtext" json:"-"`
	SelectedPitchID   string    `gorm:"column:selected_pitch_id;type:varchar(64);default:''" json:"selectedPitchId"`
	DraftTitle        string    `gorm:"column:draft_title;type:varchar(200);default:''" json:"draftTitle"`
	DraftDescription  string    `gorm:"column:draft_description;type:mediumtext" json:"draftDescription"`
	CreatedNovelID    *int64    `gorm:"column:created_novel_id" json:"createdNovelId"`
	CreatedNovelTitle string    `gorm:"column:created_novel_title;type:varchar(200);default:''" json:"createdNovelTitle"`
	CreatedAt         time.Time `gorm:"column:created_at;autoCreateTime" json:"createdAt"`
	UpdatedAt         time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updatedAt"`
}

func (BDForkSession) TableName() string { return "bd_fork_sessions" }

// ================================================================
// 结构化 JSON 负载定义（前后端统一契约）
// ================================================================

type BDChapterBeat struct {
	Type      string `json:"type"`
	Text      string `json:"text"`
	ParaRange []int  `json:"paraRange"`
}

type BDChapterFunction struct {
	Primary   string   `json:"primary"`
	Secondary []string `json:"secondary"`
}

type BDChapterCharacter struct {
	Name   string `json:"name"`
	Role   string `json:"role"`
	Action string `json:"action"`
	Desire string `json:"desire"`
}

type BDChapterPayoff struct {
	Type      string `json:"type"`
	Intensity int    `json:"intensity"`
	Witness   string `json:"witness"`
	Summary   string `json:"summary"`
}

type BDChapterHook struct {
	Type     string `json:"type"`
	Text     string `json:"text"`
	Strength int    `json:"strength"`
}

type BDChapterForeshadow struct {
	Op   string `json:"op"` // plant | remind | payoff
	Key  string `json:"key"`
	Text string `json:"text"`
}

type BDChapterSetting struct {
	Category string `json:"category"`
	Name     string `json:"name"`
	Desc     string `json:"desc"`
}

// BDChapterCardPayload L1 逐章结构卡内容
type BDChapterCardPayload struct {
	ChapterNo    int                   `json:"chapterNo"`
	Summary      string                `json:"summary"`
	Beats        []BDChapterBeat       `json:"beats"`
	Function     BDChapterFunction     `json:"function"`
	Characters   []BDChapterCharacter  `json:"characters"`
	Tension      int                   `json:"tension"`
	Mood         int                   `json:"mood"`
	Payoff       *BDChapterPayoff      `json:"payoff"`
	Hook         *BDChapterHook        `json:"hook"`
	Foreshadows  []BDChapterForeshadow `json:"foreshadows"`
	Settings     []BDChapterSetting    `json:"settings"`
	Location     string                `json:"location"`
	Deletability string                `json:"deletability"` // 核心 | 过渡 | 疑似水章
	AuthorIntent string                `json:"authorIntent"`
}

// BDMarginaliaItem 段落级批注（支持 AI 批注与用户手动划词拆书标记）
type BDMarginaliaItem struct {
	ID           string `json:"id"`
	ParaIndex    int    `json:"paraIndex"` // 1-based
	Kind         string `json:"kind"`      // 意图 | 技法 | 伏笔 | 爽点 | 节奏 | 钩子 | 金句 | 毒点
	Title        string `json:"title"`
	Note         string `json:"note"`
	SelectedText string `json:"selectedText,omitempty"`
	Source       string `json:"source"` // ai | user
	CreatedAt    string `json:"createdAt,omitempty"`
}

// BDAnalysisGroup L4 精批 6 组之一
type BDAnalysisGroup struct {
	Key    string   `json:"key"`
	Title  string   `json:"title"`
	Points []string `json:"points"`
}

// BDUserNote 阅读台个人笔记/问书收藏
type BDUserNote struct {
	ID           string `json:"id"`
	ParaIndex    int    `json:"paraIndex"`
	SelectedText string `json:"selectedText,omitempty"`
	Question     string `json:"question,omitempty"`
	Content      string `json:"content"`
	CreatedAt    string `json:"createdAt"`
}

// BDTensionPoint 节奏曲线点
type BDTensionPoint struct {
	ChapterNo    int    `json:"chapterNo"`
	Title        string `json:"title"`
	Tension      int    `json:"tension"`
	Mood         int    `json:"mood"`
	Function     string `json:"function"`
	Summary      string `json:"summary"`
	PayoffType   string `json:"payoffType,omitempty"`
	PayoffPower  int    `json:"payoffPower,omitempty"`
	HookStrength int    `json:"hookStrength,omitempty"`
	Deletability string `json:"deletability,omitempty"`
}

// BDBookDNA L3 作品 DNA
type BDBookDNA struct {
	OneLineHook      string   `json:"oneLineHook"`
	GenreTags        []string `json:"genreTags"`
	PaceTags         []string `json:"paceTags"`
	ReaderTarget     string   `json:"readerTarget"`
	CoreFormula      []string `json:"coreFormula"`
	TopPayoffs       []string `json:"topPayoffs"`
	MainConflicts    []string `json:"mainConflicts"`
	Protagonist      struct {
		Name        string   `json:"name"`
		Archetype   string   `json:"archetype"`
		Desire      string   `json:"desire"`
		Traits      []string `json:"traits"`
		BehaviorLaw string   `json:"behaviorLaw"`
	} `json:"protagonist"`
	GoldenFinger struct {
		Name         string `json:"name"`
		Mechanism    string `json:"mechanism"`
		Limitation   string `json:"limitation"`
		GrowthPath   string `json:"growthPath"`
		RevealRhythm string `json:"revealRhythm"`
	} `json:"goldenFinger"`
}

// BDGoldenThreeItem 黄金三章单项
type BDGoldenThreeItem struct {
	ChapterNo      int    `json:"chapterNo"`
	Title          string `json:"title"`
	CoreTask       string `json:"coreTask"`
	SellingPoint   string `json:"sellingPoint"`
	PressureDesign string `json:"pressureDesign"`
	HookDesign     string `json:"hookDesign"`
	FirstPayoffAt  string `json:"firstPayoffAt"`
}

// BDGoldenThreePayload 黄金三章精析
type BDGoldenThreePayload struct {
	Summary       string              `json:"summary"`
	FirstHookAt   string              `json:"firstHookAt"`
	FirstPayoffAt string              `json:"firstPayoffAt"`
	Chapters      []BDGoldenThreeItem `json:"chapters"`
	FormulaSteps  []string            `json:"formulaSteps"`
}

// BDInsightAdvice 值得学 / 不建议照搬条目
type BDInsightAdvice struct {
	Title      string `json:"title"`
	Detail     string `json:"detail"`
	IfFlowTip  string `json:"ifFlowTip,omitempty"`
	ChapterRef int    `json:"chapterRef,omitempty"`
}

// BDInsightMetrics 节奏统计指标
type BDInsightMetrics struct {
	TotalChapters         int     `json:"totalChapters"`
	DissectedChapters     int     `json:"dissectedChapters"`
	TotalWords            int     `json:"totalWords"`
	AvgPayoffInterval     float64 `json:"avgPayoffInterval"`
	MaxSuppressionRun     int     `json:"maxSuppressionRun"`
	FillerRatio           float64 `json:"fillerRatio"`
	ClimaxChapters        []int   `json:"climaxChapters"`
	PayoffCount           int     `json:"payoffCount"`
	ForeshadowPaidOffRate float64 `json:"foreshadowPaidOffRate"`
}
