package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"math"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"novel-backend-go/internal/model"
	"novel-backend-go/internal/store"
)

// BookDissectionService 拆书系统 V2 核心服务
type BookDissectionService struct {
	db        *gorm.DB
	schema    *store.SchemaInspector
	ai        *AIService
	reference *ReferenceService

	hubMu       sync.RWMutex
	subscribers map[int64]map[chan BDEvent]struct{}

	jobMu      sync.Mutex
	jobCancels map[int64]context.CancelFunc
}

// BDEvent SSE 任务事件
type BDEvent struct {
	Type    string `json:"type"` // stage | progress | card_ready | item_failed | job_done | job_paused | job_error
	Payload any    `json:"payload"`
}

func NewBookDissectionService(db *gorm.DB, schema *store.SchemaInspector, ai *AIService, reference *ReferenceService) *BookDissectionService {
	return &BookDissectionService{
		db:          db,
		schema:      schema,
		ai:          ai,
		reference:   reference,
		subscribers: make(map[int64]map[chan BDEvent]struct{}),
		jobCancels:  make(map[int64]context.CancelFunc),
	}
}

// ================================================================
// 作品与章节管理
// ================================================================

type CreateBookChapterInput struct {
	ChapterNo int    `json:"chapterNo"`
	Title     string `json:"title"`
	Content   string `json:"content"`
}

type CreateBookInput struct {
	Title     string                   `json:"title"`
	Author    string                   `json:"author"`
	GenreTags []string                 `json:"genreTags"`
	Chapters  []CreateBookChapterInput `json:"chapters"`
}

type BookSummaryDTO struct {
	ID                    int64     `json:"id"`
	Title                 string    `json:"title"`
	Author                string    `json:"author"`
	GenreTags             []string  `json:"genreTags"`
	WordCount             int       `json:"wordCount"`
	ChapterCount          int       `json:"chapterCount"`
	DissectedChapterCount int       `json:"dissectedChapterCount"`
	Status                string    `json:"status"`
	HasRawText            bool      `json:"hasRawText"`
	MiniCurve             []int     `json:"miniCurve"`
	CoverSeed             int       `json:"coverSeed"`
	TemplateCount         int64     `json:"templateCount"`
	ReportCount           int64     `json:"reportCount"`
	ActiveJobID           *int64    `json:"activeJobId,omitempty"`
	ActiveJobProgress     *int      `json:"activeJobProgress,omitempty"`
	ActiveJobStage        string    `json:"activeJobStage,omitempty"`
	LinkedNovelID         *int64    `json:"linkedNovelId,omitempty"`
	LinkedNovelTitle      string    `json:"linkedNovelTitle,omitempty"`
	CreatedAt             time.Time `json:"createdAt"`
	UpdatedAt             time.Time `json:"updatedAt"`
}

func computeCoverSeed(title string) int {
	h := fnv.New32a()
	_, _ = h.Write([]byte(title))
	return int(h.Sum32() % 1000)
}

func (s *BookDissectionService) CreateBook(userID int64, input CreateBookInput) (*BookSummaryDTO, error) {
	var book *model.BDBook
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		var err error
		book, err = insertDissectionBook(tx, userID, input)
		return err
	}); err != nil {
		return nil, err
	}
	return s.GetBookSummary(userID, book.ID)
}

func insertDissectionBook(tx *gorm.DB, userID int64, input CreateBookInput) (*model.BDBook, error) {
	title := strings.TrimSpace(input.Title)
	if title == "" {
		return nil, errors.New("请填写作品名称")
	}
	if len(input.Chapters) == 0 {
		return nil, errors.New("至少需要导入 1 个章节")
	}

	genreBytes, _ := json.Marshal(normalizeStringSlice(input.GenreTags))
	totalWords := 0
	chapters := make([]model.BDChapter, 0, len(input.Chapters))
	for i, ch := range input.Chapters {
		no := ch.ChapterNo
		if no <= 0 {
			no = i + 1
		}
		chTitle := strings.TrimSpace(ch.Title)
		if chTitle == "" {
			chTitle = fmt.Sprintf("第%d章", no)
		}
		paras := SplitParagraphs(ch.Content)
		wc := 0
		for _, p := range paras {
			wc += utf8.RuneCountInString(p)
		}
		totalWords += wc
		paraBytes, _ := json.Marshal(paras)
		paraStr := string(paraBytes)
		chapters = append(chapters, model.BDChapter{
			ChapterNo:  no,
			Title:      chTitle,
			WordCount:  wc,
			Paragraphs: &paraStr,
			CardStatus: "PENDING",
		})
	}

	// 确保章号连续唯一
	for i := range chapters {
		chapters[i].ChapterNo = i + 1
	}

	book := model.BDBook{
		UserID:       userID,
		Title:        title,
		Author:       strings.TrimSpace(input.Author),
		GenreTags:    string(genreBytes),
		WordCount:    totalWords,
		ChapterCount: len(chapters),
		Status:       "IDLE",
		HasRawText:   true,
		MiniCurve:    "[]",
		CoverSeed:    computeCoverSeed(title),
	}

	if err := tx.Create(&book).Error; err != nil {
		return nil, err
	}
	for i := range chapters {
		chapters[i].BookID = book.ID
	}
	if err := tx.CreateInBatches(chapters, 100).Error; err != nil {
		return nil, err
	}
	return &book, nil
}

func (s *BookDissectionService) requireBookOwner(userID, bookID int64) (*model.BDBook, error) {
	var book model.BDBook
	if err := s.db.Where("id = ? AND user_id = ?", bookID, userID).First(&book).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("未找到该拆书作品")
		}
		return nil, err
	}
	return &book, nil
}

func (s *BookDissectionService) ListBooks(userID int64) ([]BookSummaryDTO, error) {
	var books []model.BDBook
	if err := s.db.Where("user_id = ?", userID).Order("updated_at DESC").Find(&books).Error; err != nil {
		return nil, err
	}
	result := make([]BookSummaryDTO, 0, len(books))
	for _, b := range books {
		dto := s.enrichBookSummary(b)
		result = append(result, dto)
	}
	return result, nil
}

func (s *BookDissectionService) GetBookSummary(userID, bookID int64) (*BookSummaryDTO, error) {
	book, err := s.requireBookOwner(userID, bookID)
	if err != nil {
		return nil, err
	}
	dto := s.enrichBookSummary(*book)
	return &dto, nil
}

func (s *BookDissectionService) enrichBookSummary(b model.BDBook) BookSummaryDTO {
	var genres []string
	_ = json.Unmarshal([]byte(b.GenreTags), &genres)
	if genres == nil {
		genres = []string{}
	}
	var mini []int
	_ = json.Unmarshal([]byte(b.MiniCurve), &mini)
	if mini == nil {
		mini = []int{}
	}

	var tplCount int64
	_ = s.db.Model(&model.BDTemplate{}).Where("book_id = ?", b.ID).Count(&tplCount).Error
	var repCount int64
	_ = s.db.Model(&model.BDReport{}).Where("book_id = ? AND status = ?", b.ID, "DONE").Count(&repCount).Error

	dto := BookSummaryDTO{
		ID:                    b.ID,
		Title:                 b.Title,
		Author:                b.Author,
		GenreTags:             genres,
		WordCount:             b.WordCount,
		ChapterCount:          b.ChapterCount,
		DissectedChapterCount: b.DissectedChapterCount,
		Status:                b.Status,
		HasRawText:            b.HasRawText,
		MiniCurve:             mini,
		CoverSeed:             b.CoverSeed,
		TemplateCount:         tplCount,
		ReportCount:           repCount,
		CreatedAt:             b.CreatedAt,
		UpdatedAt:             b.UpdatedAt,
	}

	var activeJob model.BDJob
	if err := s.db.Where("book_id = ?", b.ID).
		Order("CASE WHEN status IN ('PENDING', 'RUNNING', 'PAUSED', 'PAUSED_NO_CREDIT') THEN 0 ELSE 1 END, id DESC").First(&activeJob).Error; err == nil && activeJob.Status != "DONE" && activeJob.Status != "CANCELLED" {
		dto.ActiveJobID = &activeJob.ID
		pct := 0
		if activeJob.TotalItems > 0 {
			pct = int(math.Round(float64(activeJob.DoneItems) / float64(activeJob.TotalItems) * 100))
		}
		dto.ActiveJobProgress = &pct
		dto.ActiveJobStage = activeJob.CurrentStage
	}

	var fork model.BDForkSession
	if err := s.db.Where("book_id = ? AND created_novel_id IS NOT NULL", b.ID).
		Order("updated_at DESC").First(&fork).Error; err == nil {
		dto.LinkedNovelID = fork.CreatedNovelID
		dto.LinkedNovelTitle = fork.CreatedNovelTitle
	}
	return dto
}

type PatchBookInput struct {
	Title        *string  `json:"title"`
	Author       *string  `json:"author"`
	GenreTags    []string `json:"genreTags"`
	ClearRawText bool     `json:"clearRawText"`
}

func (s *BookDissectionService) PatchBook(userID, bookID int64, input PatchBookInput) (*BookSummaryDTO, error) {
	book, err := s.requireBookOwner(userID, bookID)
	if err != nil {
		return nil, err
	}
	updates := map[string]any{}
	if input.Title != nil && strings.TrimSpace(*input.Title) != "" {
		updates["title"] = strings.TrimSpace(*input.Title)
	}
	if input.Author != nil {
		updates["author"] = strings.TrimSpace(*input.Author)
	}
	if input.GenreTags != nil {
		b, _ := json.Marshal(normalizeStringSlice(input.GenreTags))
		updates["genre_tags"] = string(b)
	}
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", book.ID).Take(book).Error; err != nil {
			return err
		}
		if input.ClearRawText {
			var active int64
			if err := tx.Model(&model.BDJob{}).Where("book_id = ? AND status IN ?", book.ID, dissectionOpenJobStates).Count(&active).Error; err != nil {
				return err
			}
			if active > 0 {
				return errors.New("请先结束当前拆书任务再清理原文")
			}
			updates["has_raw_text"] = false
			if err := tx.Model(&model.BDChapter{}).Where("book_id = ?", book.ID).Update("paragraphs", nil).Error; err != nil {
				return err
			}
		}
		return tx.Model(book).Updates(updates).Error
	}); err != nil {
		return nil, err
	}
	return s.GetBookSummary(userID, book.ID)
}

func (s *BookDissectionService) DeleteBook(userID, bookID int64) error {
	var jobIDs []int64
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var book model.BDBook
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").Where("id = ? AND user_id = ?", bookID, userID).Take(&book).Error; err != nil {
			return err
		}
		// Lock job rows before removing data written by background settlements.
		if err := tx.Model(&model.BDJob{}).Clauses(clause.Locking{Strength: "UPDATE"}).Where("book_id = ?", bookID).Pluck("id", &jobIDs).Error; err != nil {
			return err
		}
		if len(jobIDs) > 0 {
			if err := tx.Where("job_id IN ?", jobIDs).Delete(&model.BDJobItem{}).Error; err != nil {
				return err
			}
		}
		for _, table := range []any{&model.BDJob{}, &model.BDChapterCard{}, &model.BDChapterAnnotation{}, &model.BDChapter{}, &model.BDArc{}, &model.BDPayoffChain{}, &model.BDCharacter{}, &model.BDSetting{}, &model.BDThread{}, &model.BDInsight{}, &model.BDReport{}, &model.BDForkSession{}} {
			if err := tx.Where("book_id = ?", bookID).Delete(table).Error; err != nil {
				return err
			}
		}
		if err := tx.Where("book_id = ? AND status <> 'CONFIRMED'", bookID).Delete(&model.BDTemplate{}).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.BDTemplate{}).Where("book_id = ? AND status = 'CONFIRMED'", bookID).Update("book_id", nil).Error; err != nil {
			return err
		}
		return tx.Delete(&book).Error
	})
	if err != nil {
		return err
	}
	s.jobMu.Lock()
	defer s.jobMu.Unlock()
	for _, id := range jobIDs {
		if cancel := s.jobCancels[id]; cancel != nil {
			cancel()
		}
		s.publishJobEvent(id, BDEvent{Type: "job_done", Payload: map[string]any{"jobId": id, "status": "CANCELLED"}})
	}
	return nil
}

// ================================================================
// 章节目录与单章阅读台数据
// ================================================================

type ChapterListItemDTO struct {
	ID         int64  `json:"id"`
	ChapterNo  int    `json:"chapterNo"`
	Title      string `json:"title"`
	WordCount  int    `json:"wordCount"`
	CardStatus string `json:"cardStatus"`
	Annotated  bool   `json:"annotated"`
	Summary    string `json:"summary,omitempty"`
	Function   string `json:"function,omitempty"`
	Tension    int    `json:"tension"`
	Mood       int    `json:"mood"`
	ArcName    string `json:"arcName,omitempty"`
	ArcID      int64  `json:"arcId,omitempty"`
}

func (s *BookDissectionService) ListChapters(userID, bookID int64) ([]ChapterListItemDTO, error) {
	if _, err := s.requireBookOwner(userID, bookID); err != nil {
		return nil, err
	}
	var chapters []model.BDChapter
	if err := s.db.Select("id, book_id, chapter_no, title, word_count, card_status, annotated").
		Where("book_id = ?", bookID).Order("chapter_no ASC").Find(&chapters).Error; err != nil {
		return nil, err
	}
	var cards []model.BDChapterCard
	_ = s.db.Where("book_id = ?", bookID).Find(&cards).Error
	cardMap := make(map[int]model.BDChapterCardPayload, len(cards))
	for _, c := range cards {
		var p model.BDChapterCardPayload
		if json.Unmarshal([]byte(c.CardJSON), &p) == nil {
			cardMap[c.ChapterNo] = p
		}
	}
	var arcs []model.BDArc
	_ = s.db.Where("book_id = ?", bookID).Order("start_no ASC").Find(&arcs).Error

	out := make([]ChapterListItemDTO, 0, len(chapters))
	for _, ch := range chapters {
		item := ChapterListItemDTO{
			ID:         ch.ID,
			ChapterNo:  ch.ChapterNo,
			Title:      ch.Title,
			WordCount:  ch.WordCount,
			CardStatus: ch.CardStatus,
			Annotated:  ch.Annotated,
		}
		if card, ok := cardMap[ch.ChapterNo]; ok {
			item.Summary = card.Summary
			item.Function = card.Function.Primary
			item.Tension = card.Tension
			item.Mood = card.Mood
		}
		for _, a := range arcs {
			if ch.ChapterNo >= a.StartNo && ch.ChapterNo <= a.EndNo {
				item.ArcID = a.ID
				item.ArcName = a.Name
				break
			}
		}
		out = append(out, item)
	}
	return out, nil
}

type ChapterDetailDTO struct {
	ID         int64                       `json:"id"`
	BookID     int64                       `json:"bookId"`
	ChapterNo  int                         `json:"chapterNo"`
	Title      string                      `json:"title"`
	WordCount  int                         `json:"wordCount"`
	HasRawText bool                        `json:"hasRawText"`
	Paragraphs []string                    `json:"paragraphs"`
	CardStatus string                      `json:"cardStatus"`
	Annotated  bool                        `json:"annotated"`
	Card       *model.BDChapterCardPayload `json:"card"`
	CardEdited bool                        `json:"cardEdited"`
	Analysis   []model.BDAnalysisGroup     `json:"analysis"`
	Marginalia []model.BDMarginaliaItem    `json:"marginalia"`
	UserNotes  []model.BDUserNote          `json:"userNotes"`
	AnnotModel string                      `json:"annotModel,omitempty"`
}

func (s *BookDissectionService) GetChapterDetail(userID, bookID int64, chapterNo int) (*ChapterDetailDTO, error) {
	if _, err := s.requireBookOwner(userID, bookID); err != nil {
		return nil, err
	}
	var ch model.BDChapter
	if err := s.db.Where("book_id = ? AND chapter_no = ?", bookID, chapterNo).First(&ch).Error; err != nil {
		return nil, errors.New("未找到该章节")
	}

	paras := []string{}
	hasRaw := false
	if ch.Paragraphs != nil && *ch.Paragraphs != "" {
		_ = json.Unmarshal([]byte(*ch.Paragraphs), &paras)
		hasRaw = len(paras) > 0
	}

	dto := &ChapterDetailDTO{
		ID:         ch.ID,
		BookID:     ch.BookID,
		ChapterNo:  ch.ChapterNo,
		Title:      ch.Title,
		WordCount:  ch.WordCount,
		HasRawText: hasRaw,
		Paragraphs: paras,
		CardStatus: ch.CardStatus,
		Annotated:  ch.Annotated,
		Analysis:   []model.BDAnalysisGroup{},
		Marginalia: []model.BDMarginaliaItem{},
		UserNotes:  []model.BDUserNote{},
	}

	var cardRow model.BDChapterCard
	if err := s.db.Where("chapter_id = ?", ch.ID).First(&cardRow).Error; err == nil && cardRow.CardJSON != "" {
		var p model.BDChapterCardPayload
		if json.Unmarshal([]byte(cardRow.CardJSON), &p) == nil {
			dto.Card = &p
			dto.CardEdited = cardRow.UserEdited
		}
	}

	var annotRow model.BDChapterAnnotation
	if err := s.db.Where("chapter_id = ?", ch.ID).First(&annotRow).Error; err == nil {
		if annotRow.AnalysisJSON != "" {
			_ = json.Unmarshal([]byte(annotRow.AnalysisJSON), &dto.Analysis)
		}
		if annotRow.MarginaliaJSON != "" {
			_ = json.Unmarshal([]byte(annotRow.MarginaliaJSON), &dto.Marginalia)
		}
		if annotRow.UserNotesJSON != "" {
			_ = json.Unmarshal([]byte(annotRow.UserNotesJSON), &dto.UserNotes)
		}
		dto.AnnotModel = annotRow.ModelID
	}

	return dto, nil
}

// UpdateChapterCard 允许用户在阅读台手动修正结构卡，并实时重算节奏曲线
func (s *BookDissectionService) UpdateChapterCard(userID, bookID int64, chapterNo int, payload model.BDChapterCardPayload) (*model.BDChapterCardPayload, error) {
	if _, err := s.requireBookOwner(userID, bookID); err != nil {
		return nil, err
	}
	var ch model.BDChapter
	if err := s.db.Where("book_id = ? AND chapter_no = ?", bookID, chapterNo).First(&ch).Error; err != nil {
		return nil, errors.New("未找到该章节")
	}
	payload.ChapterNo = chapterNo
	b, _ := json.Marshal(payload)

	var existing model.BDChapterCard
	err := s.db.Where("chapter_id = ?", ch.ID).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		existing = model.BDChapterCard{
			BookID:     bookID,
			ChapterID:  ch.ID,
			ChapterNo:  chapterNo,
			CardJSON:   string(b),
			UserEdited: true,
		}
		if err := s.db.Create(&existing).Error; err != nil {
			return nil, err
		}
	} else if err == nil {
		if err := s.db.Model(&existing).Updates(map[string]any{
			"card_json":   string(b),
			"user_edited": true,
			"error_msg":   "",
		}).Error; err != nil {
			return nil, err
		}
	} else {
		return nil, err
	}

	_ = s.db.Model(&model.BDChapter{}).Where("id = ?", ch.ID).Update("card_status", "DONE").Error
	s.RecomputeBookCurveAndMetrics(bookID)
	return &payload, nil
}

// SaveChapterUserAnnotations 保存阅读台用户自定义批注或问书笔记
func (s *BookDissectionService) SaveChapterUserAnnotations(userID, bookID int64, chapterNo int, marginalia []model.BDMarginaliaItem, notes []model.BDUserNote) error {
	if _, err := s.requireBookOwner(userID, bookID); err != nil {
		return err
	}
	var ch model.BDChapter
	if err := s.db.Where("book_id = ? AND chapter_no = ?", bookID, chapterNo).First(&ch).Error; err != nil {
		return errors.New("未找到该章节")
	}
	var row model.BDChapterAnnotation
	err := s.db.Where("chapter_id = ?", ch.ID).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		mBytes, _ := json.Marshal(marginalia)
		nBytes, _ := json.Marshal(notes)
		row = model.BDChapterAnnotation{
			BookID:         bookID,
			ChapterID:      ch.ID,
			ChapterNo:      chapterNo,
			AnalysisJSON:   "[]",
			MarginaliaJSON: string(mBytes),
			UserNotesJSON:  string(nBytes),
		}
		return s.db.Create(&row).Error
	}
	if err != nil {
		return err
	}
	updates := map[string]any{}
	if marginalia != nil {
		mBytes, _ := json.Marshal(marginalia)
		updates["marginalia_json"] = string(mBytes)
	}
	if notes != nil {
		nBytes, _ := json.Marshal(notes)
		updates["user_notes_json"] = string(nBytes)
	}
	if len(updates) == 0 {
		return nil
	}
	return s.db.Model(&row).Updates(updates).Error
}

// ================================================================
// 洞察、结构、人物、伏笔查询
// ================================================================

type OverviewDTO struct {
	Book          BookSummaryDTO              `json:"book"`
	HasInsight    bool                        `json:"hasInsight"`
	DNA           *model.BDBookDNA            `json:"dna"`
	GoldenThree   *model.BDGoldenThreePayload `json:"goldenThree"`
	Learn         []model.BDInsightAdvice     `json:"learn"`
	Avoid         []model.BDInsightAdvice     `json:"avoid"`
	Metrics       model.BDInsightMetrics      `json:"metrics"`
	TensionSeries []model.BDTensionPoint      `json:"tensionSeries"`
	Arcs          []ArcDTO                    `json:"arcs"`
}

type ArcDTO struct {
	ID           int64             `json:"id"`
	ArcIndex     int               `json:"arcIndex"`
	StartNo      int               `json:"startNo"`
	EndNo        int               `json:"endNo"`
	Name         string            `json:"name"`
	Stage        string            `json:"stage"`
	Goal         string            `json:"goal"`
	Obstacle     string            `json:"obstacle"`
	ClimaxNo     int               `json:"climaxNo"`
	Outcome      string            `json:"outcome"`
	Formula      string            `json:"formula"`
	Functions    []ArcFunctionItem `json:"functions"`
	DeepReviewMD string            `json:"deepReviewMd"`
	UserAdjusted bool              `json:"userAdjusted"`
}

type ArcFunctionItem struct {
	ChapterNo int    `json:"chapterNo"`
	Func      string `json:"func"`
	Note      string `json:"note,omitempty"`
}

type PayoffChainStep struct {
	Phase        string `json:"phase"`
	ChapterRange string `json:"chapterRange"`
	ChapterCount int    `json:"chapterCount"`
	Action       string `json:"action"`
}

type PayoffChainDTO struct {
	ID                  int64             `json:"id"`
	ArcID               *int64            `json:"arcId"`
	Name                string            `json:"name"`
	PayoffType          string            `json:"payoffType"`
	StartNo             int               `json:"startNo"`
	ReleaseNo           int               `json:"releaseNo"`
	EndNo               int               `json:"endNo"`
	SuppressionChapters int               `json:"suppressionChapters"`
	ReleaseType         string            `json:"releaseType"`
	WitnessScale        string            `json:"witnessScale"`
	WinCost             string            `json:"winCost"`
	Steps               []PayoffChainStep `json:"steps"`
}

type StructureDTO struct {
	Chapters     []model.BDTensionPoint `json:"chapters"`
	Arcs         []ArcDTO               `json:"arcs"`
	PayoffChains []PayoffChainDTO       `json:"payoffChains"`
}

type CharacterProfile struct {
	Desire      string `json:"desire"`
	Fear        string `json:"fear"`
	Misjudgment string `json:"misjudgment"`
	Arc         string `json:"arc"`
	Function    string `json:"function"`
}

type CharacterRelationChange struct {
	ChapterNo int    `json:"chapterNo"`
	Target    string `json:"target"`
	Change    string `json:"change"`
}

type CharacterDTO struct {
	ID              int64                     `json:"id"`
	Name            string                    `json:"name"`
	Aliases         []string                  `json:"aliases"`
	Role            string                    `json:"role"`
	Appearances     []int                     `json:"appearances"`
	AppearanceCount int                       `json:"appearanceCount"`
	Profile         CharacterProfile          `json:"profile"`
	Relations       []CharacterRelationChange `json:"relations"`
}

type CastDTO struct {
	TotalChapters int               `json:"totalChapters"`
	Characters    []CharacterDTO    `json:"characters"`
	Settings      []model.BDSetting `json:"settings"`
}

type ThreadRemind struct {
	ChapterNo int    `json:"chapterNo"`
	Desc      string `json:"desc"`
}

type ThreadDTO struct {
	ID            int64          `json:"id"`
	ThreadKey     string         `json:"threadKey"`
	Category      string         `json:"category"`
	PlantNo       int            `json:"plantNo"`
	PlantDesc     string         `json:"plantDesc"`
	Reminds       []ThreadRemind `json:"reminds"`
	PayoffNo      *int           `json:"payoffNo"`
	PayoffDesc    string         `json:"payoffDesc"`
	Span          int            `json:"span"`
	Status        string         `json:"status"`
	TechniqueNote string         `json:"techniqueNote"`
}

func (s *BookDissectionService) GetOverview(userID, bookID int64) (*OverviewDTO, error) {
	book, err := s.requireBookOwner(userID, bookID)
	if err != nil {
		return nil, err
	}
	dto := &OverviewDTO{
		Book:          s.enrichBookSummary(*book),
		Learn:         []model.BDInsightAdvice{},
		Avoid:         []model.BDInsightAdvice{},
		TensionSeries: []model.BDTensionPoint{},
		Arcs:          s.loadArcDTOs(bookID),
	}

	var insight model.BDInsight
	if err := s.db.Where("book_id = ?", bookID).First(&insight).Error; err == nil {
		if insight.DNAJSON != "" {
			var dna model.BDBookDNA
			if json.Unmarshal([]byte(insight.DNAJSON), &dna) == nil && dna.OneLineHook != "" {
				dto.DNA = &dna
				dto.HasInsight = true
			}
		}
		if insight.GoldenThreeJSON != "" {
			var g3 model.BDGoldenThreePayload
			if json.Unmarshal([]byte(insight.GoldenThreeJSON), &g3) == nil && (g3.Summary != "" || len(g3.Chapters) > 0) {
				dto.GoldenThree = &g3
			}
		}
		if insight.LearnJSON != "" {
			_ = json.Unmarshal([]byte(insight.LearnJSON), &dto.Learn)
		}
		if insight.AvoidJSON != "" {
			_ = json.Unmarshal([]byte(insight.AvoidJSON), &dto.Avoid)
		}
		if insight.MetricsJSON != "" {
			_ = json.Unmarshal([]byte(insight.MetricsJSON), &dto.Metrics)
		}
		if insight.TensionSeriesJSON != "" {
			_ = json.Unmarshal([]byte(insight.TensionSeriesJSON), &dto.TensionSeries)
		}
	}
	if len(dto.TensionSeries) == 0 && book.DissectedChapterCount > 0 {
		dto.TensionSeries, dto.Metrics = s.computeTensionSeriesAndMetrics(bookID)
	}
	return dto, nil
}

func (s *BookDissectionService) GetStructure(userID, bookID int64) (*StructureDTO, error) {
	if _, err := s.requireBookOwner(userID, bookID); err != nil {
		return nil, err
	}
	series, _ := s.computeTensionSeriesAndMetrics(bookID)
	arcs := s.loadArcDTOs(bookID)

	var chains []model.BDPayoffChain
	_ = s.db.Where("book_id = ?", bookID).Order("start_no ASC").Find(&chains).Error
	chainDTOs := make([]PayoffChainDTO, 0, len(chains))
	for _, c := range chains {
		var steps []PayoffChainStep
		_ = json.Unmarshal([]byte(c.StepsJSON), &steps)
		if steps == nil {
			steps = []PayoffChainStep{}
		}
		chainDTOs = append(chainDTOs, PayoffChainDTO{
			ID:                  c.ID,
			ArcID:               c.ArcID,
			Name:                c.Name,
			PayoffType:          c.PayoffType,
			StartNo:             c.StartNo,
			ReleaseNo:           c.ReleaseNo,
			EndNo:               c.EndNo,
			SuppressionChapters: c.SuppressionChapters,
			ReleaseType:         c.ReleaseType,
			WitnessScale:        c.WitnessScale,
			WinCost:             c.WinCost,
			Steps:               steps,
		})
	}
	return &StructureDTO{
		Chapters:     series,
		Arcs:         arcs,
		PayoffChains: chainDTOs,
	}, nil
}

func (s *BookDissectionService) UpdateArcBoundary(userID, bookID, arcID int64, startNo, endNo int, name string) (*ArcDTO, error) {
	if _, err := s.requireBookOwner(userID, bookID); err != nil {
		return nil, err
	}
	var arc model.BDArc
	if err := s.db.Where("id = ? AND book_id = ?", arcID, bookID).First(&arc).Error; err != nil {
		return nil, errors.New("未找到该剧情弧")
	}
	if startNo < 1 || endNo < startNo {
		return nil, errors.New("起止章节范围无效")
	}
	updates := map[string]any{
		"start_no":      startNo,
		"end_no":        endNo,
		"user_adjusted": true,
	}
	if strings.TrimSpace(name) != "" {
		updates["name"] = strings.TrimSpace(name)
	}
	if err := s.db.Model(&arc).Updates(updates).Error; err != nil {
		return nil, err
	}
	arcs := s.loadArcDTOs(bookID)
	for _, a := range arcs {
		if a.ID == arcID {
			return &a, nil
		}
	}
	return nil, errors.New("更新后未找到剧情弧")
}

func (s *BookDissectionService) GetCast(userID, bookID int64) (*CastDTO, error) {
	book, err := s.requireBookOwner(userID, bookID)
	if err != nil {
		return nil, err
	}
	var chars []model.BDCharacter
	_ = s.db.Where("book_id = ?", bookID).Order("appearance_count DESC, id ASC").Find(&chars).Error
	charDTOs := make([]CharacterDTO, 0, len(chars))
	for _, c := range chars {
		var aliases []string
		_ = json.Unmarshal([]byte(c.AliasesJSON), &aliases)
		var apps []int
		_ = json.Unmarshal([]byte(c.AppearancesJSON), &apps)
		var prof CharacterProfile
		_ = json.Unmarshal([]byte(c.ProfileJSON), &prof)
		var rels []CharacterRelationChange
		_ = json.Unmarshal([]byte(c.RelationsJSON), &rels)
		if aliases == nil {
			aliases = []string{}
		}
		if apps == nil {
			apps = []int{}
		}
		if rels == nil {
			rels = []CharacterRelationChange{}
		}
		charDTOs = append(charDTOs, CharacterDTO{
			ID:              c.ID,
			Name:            c.Name,
			Aliases:         aliases,
			Role:            c.Role,
			Appearances:     apps,
			AppearanceCount: c.AppearanceCount,
			Profile:         prof,
			Relations:       rels,
		})
	}
	var settings []model.BDSetting
	_ = s.db.Where("book_id = ?", bookID).Order("category ASC, first_chapter_no ASC").Find(&settings).Error
	if settings == nil {
		settings = []model.BDSetting{}
	}
	return &CastDTO{
		TotalChapters: book.ChapterCount,
		Characters:    charDTOs,
		Settings:      settings,
	}, nil
}

func (s *BookDissectionService) GetThreads(userID, bookID int64) ([]ThreadDTO, error) {
	if _, err := s.requireBookOwner(userID, bookID); err != nil {
		return nil, err
	}
	var rows []model.BDThread
	_ = s.db.Where("book_id = ?", bookID).Order("plant_no ASC, id ASC").Find(&rows).Error
	out := make([]ThreadDTO, 0, len(rows))
	for _, t := range rows {
		var reminds []ThreadRemind
		_ = json.Unmarshal([]byte(t.RemindsJSON), &reminds)
		if reminds == nil {
			reminds = []ThreadRemind{}
		}
		out = append(out, ThreadDTO{
			ID:            t.ID,
			ThreadKey:     t.ThreadKey,
			Category:      t.Category,
			PlantNo:       t.PlantNo,
			PlantDesc:     t.PlantDesc,
			Reminds:       reminds,
			PayoffNo:      t.PayoffNo,
			PayoffDesc:    t.PayoffDesc,
			Span:          t.Span,
			Status:        t.Status,
			TechniqueNote: t.TechniqueNote,
		})
	}
	return out, nil
}

func (s *BookDissectionService) loadArcDTOs(bookID int64) []ArcDTO {
	var arcs []model.BDArc
	_ = s.db.Where("book_id = ?", bookID).Order("start_no ASC, arc_index ASC").Find(&arcs).Error
	out := make([]ArcDTO, 0, len(arcs))
	for _, a := range arcs {
		var funcs []ArcFunctionItem
		_ = json.Unmarshal([]byte(a.FunctionsJSON), &funcs)
		if funcs == nil {
			funcs = []ArcFunctionItem{}
		}
		out = append(out, ArcDTO{
			ID:           a.ID,
			ArcIndex:     a.ArcIndex,
			StartNo:      a.StartNo,
			EndNo:        a.EndNo,
			Name:         a.Name,
			Stage:        a.Stage,
			Goal:         a.Goal,
			Obstacle:     a.Obstacle,
			ClimaxNo:     a.ClimaxNo,
			Outcome:      a.Outcome,
			Formula:      a.Formula,
			Functions:    funcs,
			DeepReviewMD: a.DeepReviewMD,
			UserAdjusted: a.UserAdjusted,
		})
	}
	return out
}

// RecomputeBookCurveAndMetrics 根据已有结构卡重算节奏序列、核心指标与书架迷你曲线
func (s *BookDissectionService) RecomputeBookCurveAndMetrics(bookID int64) {
	series, metrics := s.computeTensionSeriesAndMetrics(bookID)
	mini := downsampleMiniCurve(series, 40)
	miniBytes, _ := json.Marshal(mini)
	seriesBytes, _ := json.Marshal(series)
	metricsBytes, _ := json.Marshal(metrics)

	bookUpdates := map[string]any{
		"dissected_chapter_count": metrics.DissectedChapters,
		"mini_curve":              string(miniBytes),
	}
	if metrics.DissectedChapters > 0 && metrics.DissectedChapters >= metrics.TotalChapters && metrics.TotalChapters > 0 {
		// 若无运行中任务则标记 DONE
		var cnt int64
		_ = s.db.Model(&model.BDJob{}).Where("book_id = ? AND status IN ?", bookID, []string{"PENDING", "RUNNING"}).Count(&cnt).Error
		if cnt == 0 {
			bookUpdates["status"] = "DONE"
		}
	}
	_ = s.db.Model(&model.BDBook{}).Where("id = ?", bookID).Updates(bookUpdates).Error

	var insight model.BDInsight
	if err := s.db.Where("book_id = ?", bookID).First(&insight).Error; errors.Is(err, gorm.ErrRecordNotFound) {
		insight = model.BDInsight{
			BookID:            bookID,
			MetricsJSON:       string(metricsBytes),
			TensionSeriesJSON: string(seriesBytes),
		}
		_ = s.db.Create(&insight).Error
	} else if err == nil {
		_ = s.db.Model(&insight).Updates(map[string]any{
			"metrics_json":        string(metricsBytes),
			"tension_series_json": string(seriesBytes),
		}).Error
	}
}

func (s *BookDissectionService) computeTensionSeriesAndMetrics(bookID int64) ([]model.BDTensionPoint, model.BDInsightMetrics) {
	var book model.BDBook
	_ = s.db.Where("id = ?", bookID).First(&book).Error
	var chapters []model.BDChapter
	_ = s.db.Select("id, chapter_no, title, card_status").Where("book_id = ?", bookID).Order("chapter_no ASC").Find(&chapters).Error
	titleByNo := make(map[int]string, len(chapters))
	for _, c := range chapters {
		titleByNo[c.ChapterNo] = c.Title
	}

	var cards []model.BDChapterCard
	_ = s.db.Where("book_id = ?", bookID).Order("chapter_no ASC").Find(&cards).Error

	series := make([]model.BDTensionPoint, 0, len(cards))
	payoffCount := 0
	fillerCount := 0
	maxSup := 0
	curSup := 0
	climaxChapters := []int{}

	for _, c := range cards {
		var p model.BDChapterCardPayload
		if json.Unmarshal([]byte(c.CardJSON), &p) != nil {
			continue
		}
		pt := model.BDTensionPoint{
			ChapterNo:    c.ChapterNo,
			Title:        titleByNo[c.ChapterNo],
			Tension:      clampInt(p.Tension, 0, 10),
			Mood:         clampInt(p.Mood, -5, 5),
			Function:     p.Function.Primary,
			Summary:      p.Summary,
			Deletability: p.Deletability,
		}
		if p.Payoff != nil && p.Payoff.Type != "" {
			pt.PayoffType = p.Payoff.Type
			pt.PayoffPower = clampInt(p.Payoff.Intensity, 1, 5)
			payoffCount++
			if p.Payoff.Intensity >= 4 || p.Tension >= 8 {
				climaxChapters = append(climaxChapters, c.ChapterNo)
			}
			curSup = 0
		} else if p.Mood < 0 || p.Function.Primary == "压抑积累" || p.Function.Primary == "低估主角" || p.Function.Primary == "反派出招" {
			curSup++
			if curSup > maxSup {
				maxSup = curSup
			}
		} else {
			curSup = 0
		}
		if p.Hook != nil {
			pt.HookStrength = clampInt(p.Hook.Strength, 1, 5)
		}
		if p.Deletability == "疑似水章" {
			fillerCount++
		}
		series = append(series, pt)
	}

	avgPayoff := 0.0
	if payoffCount > 0 {
		avgPayoff = math.Round((float64(len(series))/float64(payoffCount))*10) / 10
	}
	fillerRatio := 0.0
	if len(series) > 0 {
		fillerRatio = math.Round((float64(fillerCount)/float64(len(series)))*1000) / 10
	}

	var totalThreads, paidThreads int64
	_ = s.db.Model(&model.BDThread{}).Where("book_id = ?", bookID).Count(&totalThreads).Error
	_ = s.db.Model(&model.BDThread{}).Where("book_id = ? AND status = ?", bookID, "PAID_OFF").Count(&paidThreads).Error
	paidRate := 0.0
	if totalThreads > 0 {
		paidRate = math.Round((float64(paidThreads)/float64(totalThreads))*1000) / 10
	}

	metrics := model.BDInsightMetrics{
		TotalChapters:         book.ChapterCount,
		DissectedChapters:     len(series),
		TotalWords:            book.WordCount,
		AvgPayoffInterval:     avgPayoff,
		MaxSuppressionRun:     maxSup,
		FillerRatio:           fillerRatio,
		ClimaxChapters:        climaxChapters,
		PayoffCount:           payoffCount,
		ForeshadowPaidOffRate: paidRate,
	}
	return series, metrics
}

func downsampleMiniCurve(series []model.BDTensionPoint, maxPoints int) []int {
	if len(series) == 0 {
		return []int{}
	}
	if len(series) <= maxPoints {
		out := make([]int, len(series))
		for i, p := range series {
			out[i] = p.Tension
		}
		return out
	}
	out := make([]int, maxPoints)
	step := float64(len(series)) / float64(maxPoints)
	for i := 0; i < maxPoints; i++ {
		start := int(math.Floor(float64(i) * step))
		end := int(math.Floor(float64(i+1) * step))
		if end <= start {
			end = start + 1
		}
		if end > len(series) {
			end = len(series)
		}
		sum := 0
		for j := start; j < end; j++ {
			sum += series[j].Tension
		}
		out[i] = int(math.Round(float64(sum) / float64(end-start)))
	}
	return out
}

// ================================================================
// 模板库、专名残留扫描、挂载到小说参考资料
// ================================================================

type TemplateDTO struct {
	ID            int64          `json:"id"`
	BookID        *int64         `json:"bookId"`
	BookTitle     string         `json:"bookTitle"`
	Type          string         `json:"type"`
	Name          string         `json:"name"`
	GenreTags     []string       `json:"genreTags"`
	StageTags     []string       `json:"stageTags"`
	Original      map[string]any `json:"original"`
	Deorig        map[string]any `json:"deorig"`
	ResidualTerms []string       `json:"residualTerms"`
	Status        string         `json:"status"`
	UseCount      int            `json:"useCount"`
	CreatedAt     time.Time      `json:"createdAt"`
	UpdatedAt     time.Time      `json:"updatedAt"`
}

func toTemplateDTO(t model.BDTemplate) TemplateDTO {
	var genres, stages, residual []string
	var orig, deorig map[string]any
	_ = json.Unmarshal([]byte(t.GenreTags), &genres)
	_ = json.Unmarshal([]byte(t.StageTags), &stages)
	_ = json.Unmarshal([]byte(t.ResidualTermsJSON), &residual)
	_ = json.Unmarshal([]byte(t.OriginalJSON), &orig)
	_ = json.Unmarshal([]byte(t.DeorigJSON), &deorig)
	if genres == nil {
		genres = []string{}
	}
	if stages == nil {
		stages = []string{}
	}
	if residual == nil {
		residual = []string{}
	}
	if orig == nil {
		orig = map[string]any{}
	}
	if deorig == nil {
		deorig = map[string]any{}
	}
	return TemplateDTO{
		ID:            t.ID,
		BookID:        t.BookID,
		BookTitle:     t.BookTitle,
		Type:          t.Type,
		Name:          t.Name,
		GenreTags:     genres,
		StageTags:     stages,
		Original:      orig,
		Deorig:        deorig,
		ResidualTerms: residual,
		Status:        t.Status,
		UseCount:      t.UseCount,
		CreatedAt:     t.CreatedAt,
		UpdatedAt:     t.UpdatedAt,
	}
}

// ScanResidualTerms 用作品人物谱与设定集对去原作化内容做专名残留扫描
func (s *BookDissectionService) ScanResidualTerms(bookID int64, deorigJSON string) []string {
	if bookID <= 0 || strings.TrimSpace(deorigJSON) == "" {
		return []string{}
	}
	terms := make(map[string]struct{})
	var chars []model.BDCharacter
	_ = s.db.Select("name, aliases_json").Where("book_id = ?", bookID).Find(&chars).Error
	for _, c := range chars {
		if utf8.RuneCountInString(c.Name) >= 2 {
			terms[c.Name] = struct{}{}
		}
		var aliases []string
		_ = json.Unmarshal([]byte(c.AliasesJSON), &aliases)
		for _, a := range aliases {
			if utf8.RuneCountInString(strings.TrimSpace(a)) >= 2 {
				terms[strings.TrimSpace(a)] = struct{}{}
			}
		}
	}
	var settings []model.BDSetting
	_ = s.db.Select("name").Where("book_id = ?", bookID).Find(&settings).Error
	for _, st := range settings {
		if utf8.RuneCountInString(strings.TrimSpace(st.Name)) >= 2 {
			terms[strings.TrimSpace(st.Name)] = struct{}{}
		}
	}

	// 排除通用结构词
	ignore := map[string]bool{
		"主角": true, "反派": true, "配角": true, "长老": true, "执事": true, "宗门": true,
		"系统": true, "法则": true, "规则": true, "境界": true, "秘境": true, "家族": true,
	}
	found := make([]string, 0)
	for term := range terms {
		if ignore[term] {
			continue
		}
		if strings.Contains(deorigJSON, term) {
			found = append(found, term)
		}
	}
	sort.Strings(found)
	return found
}

func (s *BookDissectionService) ListTemplates(userID int64, bookID *int64, tplType, status, query string) ([]TemplateDTO, error) {
	tx := s.db.Where("user_id = ?", userID)
	if bookID != nil && *bookID > 0 {
		tx = tx.Where("book_id = ?", *bookID)
	}
	if strings.TrimSpace(tplType) != "" {
		tx = tx.Where("type = ?", strings.TrimSpace(tplType))
	}
	if strings.TrimSpace(status) != "" {
		tx = tx.Where("status = ?", strings.TrimSpace(status))
	}
	if strings.TrimSpace(query) != "" {
		like := "%" + strings.TrimSpace(query) + "%"
		tx = tx.Where("name LIKE ? OR book_title LIKE ? OR deorig_json LIKE ?", like, like, like)
	}
	var rows []model.BDTemplate
	if err := tx.Order("status DESC, updated_at DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]TemplateDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, toTemplateDTO(r))
	}
	return out, nil
}

type PatchTemplateInput struct {
	Name      *string        `json:"name"`
	GenreTags []string       `json:"genreTags"`
	StageTags []string       `json:"stageTags"`
	Deorig    map[string]any `json:"deorig"`
	Status    *string        `json:"status"`
}

func (s *BookDissectionService) PatchTemplate(userID, tplID int64, input PatchTemplateInput) (*TemplateDTO, error) {
	var row model.BDTemplate
	if err := s.db.Where("id = ? AND user_id = ?", tplID, userID).First(&row).Error; err != nil {
		return nil, errors.New("未找到该模板")
	}
	updates := map[string]any{}
	if input.Name != nil && strings.TrimSpace(*input.Name) != "" {
		updates["name"] = strings.TrimSpace(*input.Name)
	}
	if input.GenreTags != nil {
		b, _ := json.Marshal(normalizeStringSlice(input.GenreTags))
		updates["genre_tags"] = string(b)
	}
	if input.StageTags != nil {
		b, _ := json.Marshal(normalizeStringSlice(input.StageTags))
		updates["stage_tags"] = string(b)
	}
	if input.Deorig != nil {
		b, _ := json.Marshal(input.Deorig)
		updates["deorig_json"] = string(b)
		if row.BookID != nil {
			res := s.ScanResidualTerms(*row.BookID, string(b))
			rb, _ := json.Marshal(res)
			updates["residual_terms_json"] = string(rb)
		}
	}
	if input.Status != nil && (*input.Status == "DRAFT" || *input.Status == "CONFIRMED") {
		updates["status"] = *input.Status
	}
	if len(updates) > 0 {
		if err := s.db.Model(&row).Updates(updates).Error; err != nil {
			return nil, err
		}
	}
	_ = s.db.Where("id = ?", tplID).First(&row).Error
	dto := toTemplateDTO(row)
	return &dto, nil
}

func (s *BookDissectionService) DeleteTemplate(userID, tplID int64) error {
	res := s.db.Where("id = ? AND user_id = ?", tplID, userID).Delete(&model.BDTemplate{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return errors.New("未找到该模板")
	}
	return nil
}

// RenderTemplateMarkdown 将去原作化模板渲染为结构化 Markdown，供参考资料挂载与提示词注入
func RenderTemplateMarkdown(t TemplateDTO) string {
	typeLabel := templateTypeLabel(t.Type)
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("# 【拆书模板 · %s】%s\n\n", typeLabel, t.Name))
	if len(t.GenreTags) > 0 {
		sb.WriteString(fmt.Sprintf("- 适用题材：%s\n", strings.Join(t.GenreTags, " / ")))
	}
	if len(t.StageTags) > 0 {
		sb.WriteString(fmt.Sprintf("- 适用阶段：%s\n", strings.Join(t.StageTags, " / ")))
	}
	sb.WriteString("\n## 可复用结构（已去原作化）\n")
	for k, v := range t.Deorig {
		switch val := v.(type) {
		case string:
			if strings.TrimSpace(val) != "" {
				sb.WriteString(fmt.Sprintf("- **%s**：%s\n", k, strings.TrimSpace(val)))
			}
		case []any:
			if len(val) > 0 {
				sb.WriteString(fmt.Sprintf("- **%s**：\n", k))
				for _, item := range val {
					if m, ok := item.(map[string]any); ok {
						b, _ := json.Marshal(m)
						sb.WriteString(fmt.Sprintf("  - %s\n", string(b)))
					} else {
						sb.WriteString(fmt.Sprintf("  - %v\n", item))
					}
				}
			}
		default:
			if v != nil {
				b, _ := json.Marshal(v)
				sb.WriteString(fmt.Sprintf("- **%s**：%s\n", k, string(b)))
			}
		}
	}
	return sb.String()
}

func templateTypeLabel(t string) string {
	switch t {
	case "opening":
		return "开局模板"
	case "pacing":
		return "节奏模板"
	case "payoff_chain":
		return "爽点链路"
	case "plot_unit":
		return "剧情单元"
	case "character":
		return "人设模板"
	case "golden_finger":
		return "金手指设计"
	case "scene_craft":
		return "场景技法"
	default:
		return "结构模板"
	}
}

// AttachTemplatesToNovel 把去原作化模板写入指定小说的 reference_files，实现拆书→写作闭环
func (s *BookDissectionService) AttachTemplatesToNovel(userID, novelID int64, templateIDs []int64) (int, error) {
	if novelID <= 0 || len(templateIDs) == 0 {
		return 0, errors.New("请选择目标小说与模板")
	}
	if s.reference != nil {
		if err := s.reference.ensureReferenceFilesTable(); err != nil {
			return 0, err
		}
	}
	var rows []model.BDTemplate
	if err := s.db.Where("user_id = ? AND id IN ?", userID, templateIDs).Find(&rows).Error; err != nil {
		return 0, err
	}
	if len(rows) == 0 {
		return 0, errors.New("未找到可挂载的模板")
	}
	attached := 0
	for _, r := range rows {
		dto := toTemplateDTO(r)
		content := RenderTemplateMarkdown(dto)
		fileName := fmt.Sprintf("[拆书-%s] %s.md", templateTypeLabel(r.Type), r.Name)
		rec := map[string]any{
			"novel_id":      novelID,
			"file_name":     fileName,
			"file_type":     "md",
			"file_content":  content,
			"file_size":     len(content),
			"original_path": fmt.Sprintf("book_dissection_template:%d", r.ID),
			"word_count":    utf8.RuneCountInString(content),
			"created_at":    time.Now(),
			"updated_at":    time.Now(),
		}
		if err := s.db.Table("reference_files").Create(rec).Error; err != nil {
			return attached, err
		}
		_ = s.db.Model(&model.BDTemplate{}).Where("id = ?", r.ID).Update("use_count", gorm.Expr("use_count + 1")).Error
		attached++
	}
	return attached, nil
}

// FormatTemplatesForPrompt 把选中的模板格式化成可直接注入卷纲/章纲生成的约束文本
func (s *BookDissectionService) FormatTemplatesForPrompt(userID int64, templateIDs []int64) string {
	if len(templateIDs) == 0 {
		return ""
	}
	var rows []model.BDTemplate
	if err := s.db.Where("user_id = ? AND id IN ?", userID, templateIDs).Find(&rows).Error; err != nil || len(rows) == 0 {
		return ""
	}
	var sb strings.Builder
	sb.WriteString("【参考拆书结构模板（仅复用结构节奏，严禁出现任何原作名词）】\n")
	for _, r := range rows {
		sb.WriteString(RenderTemplateMarkdown(toTemplateDTO(r)))
		sb.WriteString("\n")
		_ = s.db.Model(&model.BDTemplate{}).Where("id = ?", r.ID).Update("use_count", gorm.Expr("use_count + 1")).Error
	}
	return sb.String()
}

// ================================================================
// 专题报告 CRUD
// ================================================================

type ReportDTO struct {
	ID            int64     `json:"id"`
	BookID        int64     `json:"bookId"`
	Kind          string    `json:"kind"`
	Title         string    `json:"title"`
	SummaryPoints []string  `json:"summaryPoints"`
	ContentMD     string    `json:"contentMd"`
	Status        string    `json:"status"`
	ModelID       string    `json:"modelId"`
	UserEdited    bool      `json:"userEdited"`
	ErrorMsg      string    `json:"errorMsg,omitempty"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

func toReportDTO(r model.BDReport) ReportDTO {
	var pts []string
	_ = json.Unmarshal([]byte(r.SummaryPointsJSON), &pts)
	if pts == nil {
		pts = []string{}
	}
	return ReportDTO{
		ID:            r.ID,
		BookID:        r.BookID,
		Kind:          r.Kind,
		Title:         r.Title,
		SummaryPoints: pts,
		ContentMD:     r.ContentMD,
		Status:        r.Status,
		ModelID:       r.ModelID,
		UserEdited:    r.UserEdited,
		ErrorMsg:      r.ErrorMsg,
		CreatedAt:     r.CreatedAt,
		UpdatedAt:     r.UpdatedAt,
	}
}

func (s *BookDissectionService) ListReports(userID, bookID int64) ([]ReportDTO, error) {
	if _, err := s.requireBookOwner(userID, bookID); err != nil {
		return nil, err
	}
	var rows []model.BDReport
	if err := s.db.Where("book_id = ?", bookID).Order("updated_at DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]ReportDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, toReportDTO(r))
	}
	return out, nil
}

func (s *BookDissectionService) PatchReport(userID, bookID, reportID int64, contentMD string, summaryPoints []string) (*ReportDTO, error) {
	if _, err := s.requireBookOwner(userID, bookID); err != nil {
		return nil, err
	}
	var row model.BDReport
	if err := s.db.Where("id = ? AND book_id = ?", reportID, bookID).First(&row).Error; err != nil {
		return nil, errors.New("未找到该报告")
	}
	updates := map[string]any{
		"content_md":  contentMD,
		"user_edited": true,
	}
	if summaryPoints != nil {
		b, _ := json.Marshal(summaryPoints)
		updates["summary_points_json"] = string(b)
	}
	if err := s.db.Model(&row).Updates(updates).Error; err != nil {
		return nil, err
	}
	_ = s.db.Where("id = ?", reportID).First(&row).Error
	dto := toReportDTO(row)
	return &dto, nil
}

func (s *BookDissectionService) DeleteReport(userID, bookID, reportID int64) error {
	if _, err := s.requireBookOwner(userID, bookID); err != nil {
		return err
	}
	return s.db.Where("id = ? AND book_id = ?", reportID, bookID).Delete(&model.BDReport{}).Error
}

// ================================================================
// 改写开书会话 CRUD
// ================================================================

type ForkSessionDTO struct {
	ID                int64          `json:"id"`
	BookID            int64          `json:"bookId"`
	Config            map[string]any `json:"config"`
	TemplateIDs       []int64        `json:"templateIds"`
	Pitches           []any          `json:"pitches"`
	SelectedPitchID   string         `json:"selectedPitchId"`
	DraftTitle        string         `json:"draftTitle"`
	DraftDescription  string         `json:"draftDescription"`
	CreatedNovelID    *int64         `json:"createdNovelId"`
	CreatedNovelTitle string         `json:"createdNovelTitle"`
	CreatedAt         time.Time      `json:"createdAt"`
	UpdatedAt         time.Time      `json:"updatedAt"`
}

func toForkSessionDTO(f model.BDForkSession) ForkSessionDTO {
	var cfg map[string]any
	var tplIDs []int64
	var pitches []any
	_ = json.Unmarshal([]byte(f.ConfigJSON), &cfg)
	_ = json.Unmarshal([]byte(f.TemplateIDsJSON), &tplIDs)
	_ = json.Unmarshal([]byte(f.PitchesJSON), &pitches)
	if cfg == nil {
		cfg = map[string]any{}
	}
	if tplIDs == nil {
		tplIDs = []int64{}
	}
	if pitches == nil {
		pitches = []any{}
	}
	return ForkSessionDTO{
		ID:                f.ID,
		BookID:            f.BookID,
		Config:            cfg,
		TemplateIDs:       tplIDs,
		Pitches:           pitches,
		SelectedPitchID:   f.SelectedPitchID,
		DraftTitle:        f.DraftTitle,
		DraftDescription:  f.DraftDescription,
		CreatedNovelID:    f.CreatedNovelID,
		CreatedNovelTitle: f.CreatedNovelTitle,
		CreatedAt:         f.CreatedAt,
		UpdatedAt:         f.UpdatedAt,
	}
}

func (s *BookDissectionService) ListForkSessions(userID, bookID int64) ([]ForkSessionDTO, error) {
	if _, err := s.requireBookOwner(userID, bookID); err != nil {
		return nil, err
	}
	var rows []model.BDForkSession
	if err := s.db.Where("book_id = ? AND user_id = ?", bookID, userID).Order("updated_at DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]ForkSessionDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, toForkSessionDTO(r))
	}
	return out, nil
}

type SaveForkSessionInput struct {
	ID                *int64         `json:"id"`
	Config            map[string]any `json:"config"`
	TemplateIDs       []int64        `json:"templateIds"`
	Pitches           []any          `json:"pitches"`
	SelectedPitchID   string         `json:"selectedPitchId"`
	DraftTitle        string         `json:"draftTitle"`
	DraftDescription  string         `json:"draftDescription"`
	CreatedNovelID    *int64         `json:"createdNovelId"`
	CreatedNovelTitle string         `json:"createdNovelTitle"`
}

func (s *BookDissectionService) SaveForkSession(userID, bookID int64, input SaveForkSessionInput) (*ForkSessionDTO, error) {
	if _, err := s.requireBookOwner(userID, bookID); err != nil {
		return nil, err
	}
	cfgB, _ := json.Marshal(input.Config)
	tplB, _ := json.Marshal(input.TemplateIDs)
	pitchB, _ := json.Marshal(input.Pitches)

	if input.ID != nil && *input.ID > 0 {
		var row model.BDForkSession
		if err := s.db.Where("id = ? AND user_id = ? AND book_id = ?", *input.ID, userID, bookID).First(&row).Error; err == nil {
			updates := map[string]any{
				"config_json":         string(cfgB),
				"template_ids_json":   string(tplB),
				"pitches_json":        string(pitchB),
				"selected_pitch_id":   input.SelectedPitchID,
				"draft_title":         input.DraftTitle,
				"draft_description":   input.DraftDescription,
				"created_novel_id":    input.CreatedNovelID,
				"created_novel_title": input.CreatedNovelTitle,
			}
			if err := s.db.Model(&row).Updates(updates).Error; err != nil {
				return nil, err
			}
			_ = s.db.Where("id = ?", row.ID).First(&row).Error
			dto := toForkSessionDTO(row)
			return &dto, nil
		}
	}

	row := model.BDForkSession{
		UserID:            userID,
		BookID:            bookID,
		ConfigJSON:        string(cfgB),
		TemplateIDsJSON:   string(tplB),
		PitchesJSON:       string(pitchB),
		SelectedPitchID:   input.SelectedPitchID,
		DraftTitle:        input.DraftTitle,
		DraftDescription:  input.DraftDescription,
		CreatedNovelID:    input.CreatedNovelID,
		CreatedNovelTitle: input.CreatedNovelTitle,
	}
	if err := s.db.Create(&row).Error; err != nil {
		return nil, err
	}
	dto := toForkSessionDTO(row)
	return &dto, nil
}

func (s *BookDissectionService) DeleteForkSession(userID, bookID, sessionID int64) error {
	if _, err := s.requireBookOwner(userID, bookID); err != nil {
		return err
	}
	return s.db.Where("id = ? AND user_id = ? AND book_id = ?", sessionID, userID, bookID).Delete(&model.BDForkSession{}).Error
}

// ================================================================
// 旧 localStorage 数据一次性云端迁移
// ================================================================

type LegacyMigrationInput struct {
	Sources []struct {
		ID       string   `json:"id"`
		Title    string   `json:"title"`
		Author   string   `json:"author"`
		Genre    []string `json:"genre"`
		Chapters []struct {
			ChapterNumber int    `json:"chapterNumber"`
			ChapterTitle  string `json:"chapterTitle"`
			RawText       string `json:"rawText"`
		} `json:"chapters"`
		Documents []struct {
			ID          string `json:"id"`
			Title       string `json:"title"`
			OptionLabel string `json:"optionLabel"`
			Content     string `json:"content"`
		} `json:"documents"`
	} `json:"sources"`
	Units []struct {
		ID              string   `json:"id"`
		Name            string   `json:"name"`
		GenreTags       []string `json:"genreTags"`
		AbstractFormula string   `json:"abstractFormula"`
	} `json:"units"`
}

func (s *BookDissectionService) MigrateLocalData(userID int64, input LegacyMigrationInput) (map[string]int, error) {
	counts := map[string]int{"books": 0, "reports": 0, "templates": 0}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		// Serialize migration for this account, including retries from another tab.
		var user struct{ ID int64 }
		if err := tx.Table("users").Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").Where("id = ?", userID).Take(&user).Error; err != nil {
			return err
		}
		for _, src := range input.Sources {
			if strings.TrimSpace(src.Title) == "" || len(src.Chapters) == 0 {
				continue
			}
			key := legacyDissectionKey("book", src.ID, src)
			bookID, err := findDissectionMigration(tx, userID, key)
			if err != nil {
				return err
			}
			if bookID == 0 {
				chapters := make([]CreateBookChapterInput, 0, len(src.Chapters))
				for _, ch := range src.Chapters {
					chapters = append(chapters, CreateBookChapterInput{ChapterNo: ch.ChapterNumber, Title: ch.ChapterTitle, Content: ch.RawText})
				}
				book, err := insertDissectionBook(tx, userID, CreateBookInput{
					Title: src.Title, Author: src.Author, GenreTags: src.Genre, Chapters: chapters,
				})
				if err != nil {
					return err
				}
				bookID = book.ID
				if err := saveDissectionMigration(tx, userID, key, bookID); err != nil {
					return err
				}
				counts["books"]++
			} else if err := tx.Select("id").Where("id = ? AND user_id = ?", bookID, userID).Take(&model.BDBook{}).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					continue // A previously migrated book was deliberately deleted.
				}
				return err
			}
			for _, doc := range src.Documents {
				if strings.TrimSpace(doc.Content) == "" {
					continue
				}
				docKey := legacyDissectionKey("report:"+key, doc.ID, doc)
				id, err := findDissectionMigration(tx, userID, docKey)
				if err != nil {
					return err
				}
				if id != 0 {
					continue
				}
				report := model.BDReport{BookID: bookID, Kind: "legacy",
					Title:             firstNonBlankStr(doc.Title, "旧版拆解报告 · "+doc.OptionLabel),
					SummaryPointsJSON: "[\"来自旧版拆书工具的历史报告\"]", ContentMD: doc.Content, Status: "DONE"}
				if err := tx.Create(&report).Error; err != nil {
					return err
				}
				if err := saveDissectionMigration(tx, userID, docKey, report.ID); err != nil {
					return err
				}
				counts["reports"]++
			}
		}
		for _, unit := range input.Units {
			if strings.TrimSpace(unit.AbstractFormula) == "" {
				continue
			}
			key := legacyDissectionKey("template", unit.ID, unit)
			id, err := findDissectionMigration(tx, userID, key)
			if err != nil {
				return err
			}
			if id != 0 {
				continue
			}
			genres, _ := json.Marshal(normalizeStringSlice(unit.GenreTags))
			formula, _ := json.Marshal(map[string]string{"内容": unit.AbstractFormula})
			template := model.BDTemplate{UserID: userID, BookTitle: "旧版迁移", Type: "plot_unit",
				Name: strings.TrimSpace(unit.Name), GenreTags: string(genres), StageTags: "[]",
				OriginalJSON: string(formula), DeorigJSON: string(formula), ResidualTermsJSON: "[]", Status: "DRAFT"}
			if err := tx.Create(&template).Error; err != nil {
				return err
			}
			if err := saveDissectionMigration(tx, userID, key, template.ID); err != nil {
				return err
			}
			counts["templates"]++
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return counts, nil
}

func legacyDissectionKey(kind, id string, value any) string {
	if id == "" {
		data, _ := json.Marshal(value)
		id = string(data)
	}
	return ContentHash(kind + ":" + id)
}

func findDissectionMigration(tx *gorm.DB, userID int64, key string) (int64, error) {
	var id int64
	err := tx.Table("bd_local_migrations").Select("target_id").Where("user_id = ? AND source_key = ?", userID, key).Scan(&id).Error
	return id, err
}

func saveDissectionMigration(tx *gorm.DB, userID int64, key string, targetID int64) error {
	return tx.Exec("INSERT INTO bd_local_migrations (user_id, source_key, target_id) VALUES (?, ?, ?)", userID, key, targetID).Error
}

// ================================================================
// 工具函数
// ================================================================

func normalizeStringSlice(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		trimmed := strings.TrimSpace(s)
		if trimmed == "" {
			continue
		}
		if _, ok := seen[trimmed]; ok {
			continue
		}
		seen[trimmed] = struct{}{}
		out = append(out, trimmed)
	}
	return out
}

func clampInt(v, minVal, maxVal int) int {
	if v < minVal {
		return minVal
	}
	if v > maxVal {
		return maxVal
	}
	return v
}
