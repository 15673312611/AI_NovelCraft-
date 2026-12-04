package model

import (
	"encoding/json"
	"time"
)

type BDJSON = json.RawMessage

type BDBook struct {
	ID int64 `json:"id" gorm:"primaryKey"`
	UserID int64 `json:"-" gorm:"index:idx_bd_book_user;uniqueIndex:idx_bd_legacy"`
	LegacyID *string `json:"-" gorm:"size:160;uniqueIndex:idx_bd_legacy"`
	Title string `json:"title" gorm:"size:200"`
	Author string `json:"author" gorm:"size:100"`
	GenreTags BDJSON `json:"genreTags" gorm:"type:json"`
	WordCount int `json:"wordCount"`
	ChapterCount int `json:"chapterCount"`
	DissectedChapterCount int `json:"dissectedChapterCount"`
	Status string `json:"status" gorm:"size:24"`
	HasRawText bool `json:"hasRawText"`
	MiniCurve BDJSON `json:"miniCurve" gorm:"type:json"`
	CoverSeed int `json:"coverSeed"`
	ActiveJobID int64 `json:"activeJobId" gorm:"-"`
	TemplateCount int64 `json:"templateCount" gorm:"-"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt" gorm:"index:idx_bd_book_user"`
}
func (BDBook) TableName() string { return "bd_books" }

type BDChapter struct {
	ID int64 `json:"-" gorm:"primaryKey"`
	UserID int64 `json:"-" gorm:"index"`
	BookID int64 `json:"-" gorm:"uniqueIndex:idx_bd_chapter"`
	ChapterNo int `json:"chapterNo" gorm:"uniqueIndex:idx_bd_chapter"`
	Title string `json:"title" gorm:"size:255"`
	WordCount int `json:"wordCount"`
	Paragraphs BDJSON `json:"paragraphs,omitempty" gorm:"type:mediumtext"`
	CardStatus string `json:"cardStatus" gorm:"size:20"`
	Annotated bool `json:"annotated"`
	CreatedAt time.Time `json:"-"`
}
func (BDChapter) TableName() string { return "bd_chapters" }

type BDCard struct {
	UserID int64 `json:"-" gorm:"index"`
	BookID int64 `json:"-" gorm:"primaryKey;autoIncrement:false"`
	ChapterNo int `json:"chapterNo" gorm:"primaryKey;autoIncrement:false"`
	Data BDJSON `json:"card" gorm:"type:json"`
	UserEdited bool `json:"userEdited"`
	UpdatedAt time.Time `json:"updatedAt"`
}
func (BDCard) TableName() string { return "bd_chapter_cards" }

type BDAnnotation struct {
	UserID int64 `json:"-" gorm:"index"`
	BookID int64 `json:"-" gorm:"primaryKey;autoIncrement:false"`
	ChapterNo int `json:"chapterNo" gorm:"primaryKey;autoIncrement:false"`
	Data BDJSON `json:"annotation" gorm:"type:json"`
	Notes BDJSON `json:"notes" gorm:"type:json"`
}
func (BDAnnotation) TableName() string { return "bd_chapter_annotations" }

type BDArtifact struct {
	ID int64 `json:"id" gorm:"primaryKey"`
	UserID int64 `json:"-" gorm:"index"`
	BookID int64 `json:"-" gorm:"uniqueIndex:idx_bd_artifact"`
	ArtifactKey string `json:"-" gorm:"size:160;uniqueIndex:idx_bd_artifact"`
	Data BDJSON `json:"data" gorm:"type:json"`
	UserEdited bool `json:"userEdited,omitempty"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type BDReport struct {
	ID int64 `json:"id" gorm:"primaryKey"`
	UserID int64 `json:"-" gorm:"index"`
	BookID int64 `json:"-" gorm:"index:idx_bd_report"`
	Kind string `json:"kind" gorm:"size:48;index:idx_bd_report"`
	Title string `json:"title" gorm:"size:200"`
	SummaryPoints BDJSON `json:"summaryPoints" gorm:"type:json"`
	Content string `json:"content" gorm:"type:longtext"`
	Status string `json:"status" gorm:"size:20"`
	ModelID string `json:"modelId" gorm:"size:120"`
	UserEdited bool `json:"userEdited"`
	ErrorMsg string `json:"errorMsg,omitempty" gorm:"type:text"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}
func (BDReport) TableName() string { return "bd_reports" }

type BDTemplate struct {
	ID int64 `json:"id" gorm:"primaryKey"`
	UserID int64 `json:"-" gorm:"index:idx_bd_template_user"`
	BookID *int64 `json:"bookId" gorm:"index"`
	BookTitle string `json:"bookTitle" gorm:"size:200"`
	Type string `json:"type" gorm:"size:32;index:idx_bd_template_user"`
	Name string `json:"name" gorm:"size:200"`
	GenreTags BDJSON `json:"genreTags" gorm:"type:json"`
	StageTags BDJSON `json:"stageTags" gorm:"type:json"`
	OriginalData BDJSON `json:"originalData" gorm:"type:json"`
	DeorigData BDJSON `json:"deorigData" gorm:"type:json"`
	ResidualTerms BDJSON `json:"residualTerms" gorm:"type:json"`
	Status string `json:"status" gorm:"size:20;index:idx_bd_template_user"`
	UseCount int `json:"useCount"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}
func (BDTemplate) TableName() string { return "bd_templates" }

type BDTemplateAttachment struct {
	UserID int64 `gorm:"index"`
	NovelID int64 `gorm:"primaryKey;autoIncrement:false"`
	TemplateID int64 `gorm:"primaryKey;autoIncrement:false"`
	ReferenceID int64
}
func (BDTemplateAttachment) TableName() string { return "bd_template_attachments" }

type BDJobConfig struct {
	Plan string `json:"plan"`
	StartNo int `json:"startNo"`
	EndNo int `json:"endNo"`
	ModelL1 string `json:"modelL1"`
	ModelDeep string `json:"modelDeep"`
	IncludeReports bool `json:"includeReports"`
}
type BDJob struct {
	ID int64 `json:"id" gorm:"primaryKey"`
	UserID int64 `json:"-" gorm:"index"`
	BookID int64 `json:"bookId" gorm:"index:idx_bd_job_book"`
	BDJobConfig `gorm:"embedded"`
	Status string `json:"status" gorm:"size:24;index"`
	CurrentStage string `json:"currentStage" gorm:"size:24"`
	CreditsEstimated float64 `json:"creditsEstimated" gorm:"type:decimal(14,4)"`
	CreditsUsed float64 `json:"creditsUsed" gorm:"type:decimal(14,4)"`
	StartedAt *time.Time `json:"startedAt"`
	FinishedAt *time.Time `json:"finishedAt"`
	CreatedAt time.Time `json:"createdAt" gorm:"index:idx_bd_job_book"`
	UpdatedAt time.Time `json:"updatedAt"`
}
func (BDJob) TableName() string { return "bd_jobs" }

type BDJobItem struct {
	ID int64 `json:"id" gorm:"primaryKey"`
	UserID int64 `json:"-" gorm:"index"`
	JobID int64 `json:"jobId" gorm:"uniqueIndex:idx_bd_job_item"`
	Stage string `json:"stage" gorm:"size:16;uniqueIndex:idx_bd_job_item"`
	TargetKey string `json:"targetKey" gorm:"size:64;uniqueIndex:idx_bd_job_item"`
	ChapterNos BDJSON `json:"chapterNos,omitempty" gorm:"type:json"`
	Status string `json:"status" gorm:"size:16"`
	Attempts int `json:"attempts"`
	ErrorMsg string `json:"errorMsg,omitempty" gorm:"type:text"`
	CreditsUsed float64 `json:"creditsUsed" gorm:"type:decimal(14,4)"`
	Result BDJSON `json:"-" gorm:"type:json"`
	UpdatedAt time.Time `json:"updatedAt"`
}
func (BDJobItem) TableName() string { return "bd_job_items" }

type BDForkSession struct {
	ID int64 `json:"id" gorm:"primaryKey"`
	UserID int64 `json:"-" gorm:"index"`
	BookID int64 `json:"bookId" gorm:"index"`
	Data BDJSON `json:"data" gorm:"type:json"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}
func (BDForkSession) TableName() string { return "bd_fork_sessions" }

type BDChapterInput struct {
	Title string `json:"title"`
	SourceNo *int `json:"sourceNo,omitempty"`
	Paragraphs []string `json:"paragraphs"`
	WordCount int `json:"wordCount"`
	Issues []string `json:"issues"`
}
type BDBookInput struct {
	Title string `json:"title"`
	Author string `json:"author"`
	GenreTags []string `json:"genreTags"`
	Chapters []BDChapterInput `json:"chapters"`
}

type BDBeat struct {
	Type string `json:"type"`
	Text string `json:"text"`
	ParaRange [2]int `json:"paraRange"`
}
type BDFunction struct {
	Primary string `json:"primary"`
	Secondary []string `json:"secondary"`
}
type BDCharacterMention struct {
	Name string `json:"name"`
	Role string `json:"role"`
	Action string `json:"action"`
	Desire string `json:"desire"`
}
type BDPayoff struct {
	Type string `json:"type"`
	Intensity int `json:"intensity"`
	Witness string `json:"witness"`
	Summary string `json:"summary"`
}
type BDHook struct {
	Type string `json:"type"`
	Text string `json:"text"`
	Strength int `json:"strength"`
}
type BDForeshadow struct {
	Op string `json:"op"`
	Key string `json:"key"`
	Text string `json:"text"`
}
type BDSettingMention struct {
	Category string `json:"category"`
	Name string `json:"name"`
	Desc string `json:"desc"`
}
type BDChapterCard struct {
	ChapterNo int `json:"chapterNo"`
	Summary string `json:"summary"`
	Beats []BDBeat `json:"beats"`
	Function BDFunction `json:"function"`
	Characters []BDCharacterMention `json:"characters"`
	Tension int `json:"tension"`
	Mood int `json:"mood"`
	Payoff *BDPayoff `json:"payoff"`
	Hook *BDHook `json:"hook"`
	Foreshadows []BDForeshadow `json:"foreshadows"`
	Settings []BDSettingMention `json:"settings"`
	Location string `json:"location"`
	Deletability string `json:"deletability"`
	AuthorIntent string `json:"authorIntent"`
}

