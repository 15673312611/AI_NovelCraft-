package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"novel-backend-go/internal/lifecycle"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"novel-backend-go/internal/model"
)

// ================================================================
// SSE 事件订阅与广播
// ================================================================

func (s *BookDissectionService) SubscribeJob(jobID int64) (chan BDEvent, func()) {
	ch := make(chan BDEvent, 32)
	s.hubMu.Lock()
	if s.subscribers[jobID] == nil {
		s.subscribers[jobID] = make(map[chan BDEvent]struct{})
	}
	s.subscribers[jobID][ch] = struct{}{}
	s.hubMu.Unlock()

	unsub := func() {
		s.hubMu.Lock()
		if set, ok := s.subscribers[jobID]; ok {
			delete(set, ch)
			if len(set) == 0 {
				delete(s.subscribers, jobID)
			}
		}
		s.hubMu.Unlock()
		close(ch)
	}
	return ch, unsub
}

func (s *BookDissectionService) publishJobEvent(jobID int64, evt BDEvent) {
	s.hubMu.RLock()
	set := s.subscribers[jobID]
	for ch := range set {
		select {
		case ch <- evt:
		default:
		}
	}
	s.hubMu.RUnlock()
}

// ================================================================
// 任务预估、创建、控制与重启恢复
// ================================================================

type JobPlanInput struct {
	Plan           string `json:"plan"` // quick | standard | full | custom | extend
	StartNo        int    `json:"startNo"`
	EndNo          int    `json:"endNo"`
	ModelL1        string `json:"modelL1"`   // 空表示自动推荐（省积分路由）
	ModelDeep      string `json:"modelDeep"` // 空表示自动推荐（默认主力模型）
	IncludeReports bool   `json:"includeReports"`
}

type JobEstimateDTO struct {
	Plan               string  `json:"plan"`
	StartNo            int     `json:"startNo"`
	EndNo              int     `json:"endNo"`
	TargetChapterCount int     `json:"targetChapterCount"`
	NewChapterCount    int     `json:"newChapterCount"`
	EstimatedMinutes   int     `json:"estimatedMinutes"`
	EstimatedCredits   float64 `json:"estimatedCredits"`
	CurrentBalance     float64 `json:"currentBalance"`
	EnoughBalance      bool    `json:"enoughBalance"`
	ResolvedModelL1    string  `json:"resolvedModelL1"`
	ResolvedModelDeep  string  `json:"resolvedModelDeep"`
	BatchCount         int     `json:"batchCount"`
}

func (s *BookDissectionService) resolvePlanRange(book *model.BDBook, in JobPlanInput) (string, int, int, bool) {
	plan := strings.TrimSpace(in.Plan)
	if plan == "" {
		plan = "standard"
	}
	startNo := in.StartNo
	endNo := in.EndNo
	includeReports := in.IncludeReports

	switch plan {
	case "quick":
		startNo = 1
		endNo = minInt(30, book.ChapterCount)
	case "standard":
		startNo = 1
		endNo = minInt(100, book.ChapterCount)
	case "full":
		startNo = 1
		endNo = book.ChapterCount
		includeReports = true
	case "extend":
		// 从首个尚未拆解的章节开始，默认续拆 100 章
		if startNo <= 0 {
			var firstPending int
			_ = s.db.Model(&model.BDChapter{}).Where("book_id = ? AND card_status <> ?", book.ID, "DONE").
				Select("COALESCE(MIN(chapter_no), 0)").Scan(&firstPending).Error
			startNo = maxInt(1, firstPending)
		}
		if startNo > book.ChapterCount {
			startNo = book.ChapterCount
		}
		if endNo < startNo {
			endNo = minInt(startNo+99, book.ChapterCount)
		} else {
			endNo = minInt(endNo, book.ChapterCount)
		}
	default:
		if startNo <= 0 {
			startNo = 1
		}
		if endNo <= 0 || endNo > book.ChapterCount {
			endNo = book.ChapterCount
		}
		if endNo < startNo {
			endNo = startNo
		}
	}
	return plan, startNo, endNo, includeReports
}

func (s *BookDissectionService) resolveModelsForDissection(modelL1, modelDeep string) (string, string, AIModelConfig, AIModelConfig) {
	deepID := strings.TrimSpace(modelDeep)
	l1ID := strings.TrimSpace(modelL1)

	deepCfg, _ := s.ai.ResolveModel(deepID)
	deepCfgIDStr := ""
	if deepCfg.ID > 0 {
		deepCfgIDStr = strconv.FormatInt(deepCfg.ID, 10)
	}
	if deepID == "" {
		deepID = deepCfgIDStr
	}

	var l1Cfg AIModelConfig
	if l1ID != "" {
		l1Cfg, _ = s.ai.ResolveModel(l1ID)
	} else {
		// 默认 L1 走省积分任务路由
		routed := s.ai.TaskModelID("book_dissection.chapter_card", deepCfgIDStr)
		l1Cfg, _ = s.ai.ResolveModel(routed)
		if l1Cfg.ID > 0 {
			l1ID = strconv.FormatInt(l1Cfg.ID, 10)
		} else {
			l1ID = routed
		}
	}
	return l1ID, deepID, l1Cfg, deepCfg
}

func (s *BookDissectionService) EstimateJob(userID, bookID int64, in JobPlanInput) (*JobEstimateDTO, error) {
	book, err := s.requireBookOwner(userID, bookID)
	if err != nil {
		return nil, err
	}
	plan, startNo, endNo, includeReports := s.resolvePlanRange(book, in)
	_, _, l1Cfg, deepCfg := s.resolveModelsForDissection(in.ModelL1, in.ModelDeep)

	var chapters []model.BDChapter
	if err := s.db.Select("chapter_no, word_count, card_status").
		Where("book_id = ? AND chapter_no >= ? AND chapter_no <= ?", book.ID, startNo, endNo).
		Order("chapter_no ASC").Find(&chapters).Error; err != nil {
		return nil, err
	}

	newWords := 0
	newCount := 0
	for _, c := range chapters {
		if c.CardStatus != "DONE" {
			newWords += c.WordCount
			newCount++
		}
	}
	batches := buildChapterBatches(chapters, false)
	// L1 费用预估
	estCredits := s.ai.CalculateCost(l1Cfg, newWords+len(batches)*1200, newCount*420)
	// L2 + L3 + 模板费用预估
	var existingCards int64
	if err := s.db.Model(&model.BDChapterCard{}).Where("book_id = ?", book.ID).Count(&existingCards).Error; err != nil {
		return nil, err
	}
	digestChars := minInt((int(existingCards)+newCount)*260, 24000)
	estCredits += s.ai.CalculateCost(deepCfg, digestChars*3+12000, 9000)
	if includeReports {
		estCredits += s.ai.CalculateCost(deepCfg, (digestChars+8000)*4, 12000)
	}
	estCredits = math.Round(estCredits*100) / 100

	// 耗时估算（3路并发，每批约12秒 + L2/L3 约 40 秒）
	estSec := int(math.Ceil(float64(len(batches))/3.0))*12 + 40
	if includeReports {
		estSec += 60
	}
	estMin := maxInt(1, int(math.Ceil(float64(estSec)/60.0)))

	balance := s.getUserAvailableBalance(userID)
	return &JobEstimateDTO{
		Plan:               plan,
		StartNo:            startNo,
		EndNo:              endNo,
		TargetChapterCount: len(chapters),
		NewChapterCount:    newCount,
		EstimatedMinutes:   estMin,
		EstimatedCredits:   estCredits,
		CurrentBalance:     balance,
		EnoughBalance:      balance >= estCredits || estCredits <= 0,
		ResolvedModelL1:    firstNonBlankStr(l1Cfg.DisplayName, "系统默认模型"),
		ResolvedModelDeep:  firstNonBlankStr(deepCfg.DisplayName, "系统默认模型"),
		BatchCount:         len(batches),
	}, nil
}

func (s *BookDissectionService) getUserAvailableBalance(userID int64) float64 {
	s.ai.ensureCreditAccount(userID)
	var balance float64
	_ = s.db.Raw("SELECT "+s.ai.creditAvailableExpr()+" FROM user_credits WHERE user_id = ? LIMIT 1", userID).Scan(&balance).Error
	return math.Round(math.Max(0, balance)*100) / 100
}

type JobSnapshotDTO struct {
	model.BDJob
	Items []model.BDJobItem `json:"items"`
}

func (s *BookDissectionService) CreateAndStartJob(userID, bookID int64, in JobPlanInput) (*JobSnapshotDTO, error) {
	book, err := s.requireBookOwner(userID, bookID)
	if err != nil {
		return nil, err
	}
	est, err := s.EstimateJob(userID, bookID, in)
	if err != nil {
		return nil, err
	}

	plan, startNo, endNo, includeReports := est.Plan, est.StartNo, est.EndNo, in.IncludeReports || est.Plan == "full"
	var chapters []model.BDChapter
	if err := s.db.Select("chapter_no, word_count, card_status").
		Where("book_id = ? AND chapter_no >= ? AND chapter_no <= ?", book.ID, startNo, endNo).
		Order("chapter_no ASC").Find(&chapters).Error; err != nil {
		return nil, err
	}
	if len(chapters) == 0 {
		return nil, errors.New("所选范围内没有章节")
	}

	batches := buildChapterBatches(chapters, false)
	if len(batches) > 0 && !book.HasRawText {
		return nil, errors.New("所选范围含未拆解的章节，且原文已清理")
	}
	items := make([]model.BDJobItem, 0, len(batches)+10)
	for _, b := range batches {
		items = append(items, model.BDJobItem{
			Stage:     "L1",
			TargetKey: fmt.Sprintf("%d-%d", b.StartNo, b.EndNo),
			Status:    "PENDING",
		})
	}
	items = append(items,
		model.BDJobItem{Stage: "L2", TargetKey: "arcs", Status: "PENDING"},
		model.BDJobItem{Stage: "L2", TargetKey: "payoff_chains", Status: "PENDING"},
		model.BDJobItem{Stage: "L2", TargetKey: "threads", Status: "PENDING"},
		model.BDJobItem{Stage: "L2", TargetKey: "cast", Status: "PENDING"},
		model.BDJobItem{Stage: "L3", TargetKey: "dna_golden3", Status: "PENDING"},
	)
	for _, kind := range dissectionAutoTemplateKinds {
		items = append(items, model.BDJobItem{Stage: "TPL", TargetKey: kind, Status: "PENDING"})
	}
	if includeReports {
		for _, k := range []string{"opening", "main_plot", "pacing", "critique"} {
			items = append(items, model.BDJobItem{Stage: "REPORT", TargetKey: k, Status: "PENDING"})
		}
	}

	now := time.Now()
	job := model.BDJob{
		UserID:           userID,
		BookID:           book.ID,
		Plan:             plan,
		StartNo:          startNo,
		EndNo:            endNo,
		ModelL1:          strings.TrimSpace(in.ModelL1),
		ModelDeep:        strings.TrimSpace(in.ModelDeep),
		IncludeReports:   includeReports,
		Status:           "PENDING",
		TotalItems:       len(items),
		CurrentStage:     "L1",
		CreditsEstimated: est.EstimatedCredits,
		StartedAt:        &now,
	}

	err = s.db.Transaction(func(tx *gorm.DB) error {
		var locked model.BDBook
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND user_id = ?", book.ID, userID).Take(&locked).Error; err != nil {
			return err
		}
		var existing model.BDJob
		err := tx.Where("book_id = ? AND status IN ?", book.ID, dissectionOpenJobStates).Order("id DESC").Take(&existing).Error
		if err == nil {
			job = existing
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if !locked.HasRawText && len(batches) > 0 {
			return errors.New("所选范围含未拆解的章节，且原文已清理")
		}
		if err := tx.Create(&job).Error; err != nil {
			return err
		}
		for i := range items {
			items[i].JobID = job.ID
		}
		if err := tx.Create(&items).Error; err != nil {
			return err
		}
		return tx.Model(&model.BDBook{}).Where("id = ?", book.ID).Update("status", "RUNNING").Error
	})
	if err != nil {
		return nil, err
	}

	s.launchJobAsync(job.ID)
	return s.GetJob(userID, job.ID)
}

func (s *BookDissectionService) GetJob(userID, jobID int64) (*JobSnapshotDTO, error) {
	var job model.BDJob
	if err := s.db.Where("id = ? AND user_id = ?", jobID, userID).First(&job).Error; err != nil {
		return nil, errors.New("未找到拆书任务")
	}
	var items []model.BDJobItem
	if err := s.db.Where("job_id = ?", job.ID).Order("id ASC").Find(&items).Error; err != nil {
		return nil, err
	}
	if items == nil {
		items = []model.BDJobItem{}
	}
	job.TotalItems, job.DoneItems, job.FailedItems, job.CreditsUsed = len(items), 0, 0, 0
	for _, item := range items {
		if item.Status == "DONE" {
			job.DoneItems++
		} else if item.Status == "FAILED" {
			job.FailedItems++
		}
		job.CreditsUsed += item.CreditsUsed
	}
	return &JobSnapshotDTO{BDJob: job, Items: items}, nil
}

var dissectionOpenJobStates = []string{"PENDING", "RUNNING", "PAUSED", "PAUSED_NO_CREDIT"}
var dissectionAutoTemplateKinds = []string{"opening", "golden_finger", "pacing", "payoff_chain"}

func (s *BookDissectionService) PauseJob(userID, jobID int64) error {
	return s.stopDissectionJob(userID, jobID, "PAUSED", dissectionOpenJobStates[:2])
}

func (s *BookDissectionService) CancelJob(userID, jobID int64) error {
	return s.stopDissectionJob(userID, jobID, "CANCELLED", dissectionOpenJobStates)
}

func (s *BookDissectionService) stopDissectionJob(userID, jobID int64, status string, from []string) error {
	job, err := s.GetJob(userID, jobID)
	if err != nil {
		return err
	}
	s.jobMu.Lock()
	defer s.jobMu.Unlock()
	updates := map[string]any{"status": status}
	if status == "CANCELLED" {
		updates["finished_at"] = time.Now()
	}
	result := s.db.Model(&model.BDJob{}).Where("id = ? AND user_id = ? AND status IN ?", jobID, userID, from).Updates(updates)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return errors.New("任务状态已变化，请刷新后重试")
	}
	if cancel := s.jobCancels[jobID]; cancel != nil {
		cancel()
	}
	event := "job_paused"
	if status == "CANCELLED" {
		event = "job_done"
		s.refreshBookStatusAfterJob(job.BookID)
	}
	s.publishJobEvent(jobID, BDEvent{Type: event, Payload: map[string]any{"jobId": jobID, "status": status}})
	return nil
}

func (s *BookDissectionService) ResumeJob(userID, jobID int64) error {
	return s.requeueDissectionJob(userID, jobID, nil, false)
}

func (s *BookDissectionService) RetryJob(userID, jobID int64, itemID *int64) error {
	return s.requeueDissectionJob(userID, jobID, itemID, true)
}

func (s *BookDissectionService) requeueDissectionJob(userID, jobID int64, itemID *int64, retry bool) error {
	initial, err := s.GetJob(userID, jobID)
	if err != nil {
		return err
	}
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		var book model.BDBook
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND user_id = ?", initial.BookID, userID).Take(&book).Error; err != nil {
			return err
		}
		var job model.BDJob
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND user_id = ?", jobID, userID).Take(&job).Error; err != nil {
			return err
		}
		if retry {
			if job.Status != "FAILED" && job.Status != "PARTIAL" {
				return errors.New("请等待任务停止后再重试")
			}
			items := tx.Model(&model.BDJobItem{}).Where("job_id = ? AND status = ?", jobID, "FAILED")
			if itemID != nil && *itemID > 0 {
				items = items.Where("id = ?", *itemID)
			}
			result := items.Updates(map[string]any{"status": "PENDING", "error_msg": ""})
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected == 0 {
				return errors.New("没有可重试的失败批次")
			}
		} else if job.Status != "PAUSED" && job.Status != "PAUSED_NO_CREDIT" {
			return errors.New("只能继续已暂停的任务")
		}
		var other int64
		if err := tx.Model(&model.BDJob{}).Where("book_id = ? AND id <> ? AND status IN ?", book.ID, jobID, dissectionOpenJobStates).Count(&other).Error; err != nil {
			return err
		}
		if other > 0 {
			return errors.New("本书还有进行中的拆书任务")
		}
		if err := tx.Model(&job).Updates(map[string]any{"status": "PENDING", "finished_at": nil}).Error; err != nil {
			return err
		}
		return tx.Model(&book).Update("status", "RUNNING").Error
	}); err != nil {
		return err
	}
	s.launchJobAsync(jobID)
	return nil
}

// StartJobRecovery retries pending claims, including work interrupted by a restart.
func (s *BookDissectionService) StartJobRecovery(ctx context.Context) {
	lifecycle.Start(func() {
		ticker := time.NewTicker(3 * time.Second)
		defer ticker.Stop()
		for {
			var ids []int64
			err := s.db.WithContext(ctx).Model(&model.BDJob{}).Where("status IN ?", dissectionOpenJobStates[:2]).
				Order("id ASC").Pluck("id", &ids).Error
			if err == nil {
				for _, id := range ids {
					s.launchJobAsync(id)
				}
			}
			select {
			case <-ctx.Done():
				s.jobMu.Lock()
				for _, cancel := range s.jobCancels {
					cancel()
				}
				s.jobMu.Unlock()
				return
			case <-lifecycle.Draining():
				return
			case <-ticker.C:
			}
		}
	})
}

func (s *BookDissectionService) launchJobAsync(jobID int64) {
	s.jobMu.Lock()
	if s.jobCancels[jobID] != nil {
		s.jobMu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.jobCancels[jobID] = cancel
	s.jobMu.Unlock()

	lifecycle.Start(func() {
		defer func() {
			cancel()
			s.jobMu.Lock()
			delete(s.jobCancels, jobID)
			s.jobMu.Unlock()
		}()
		_, err := WithAIWorkLock(ctx, s.db, fmt.Sprintf("bd-job:%d", jobID), func() error {
			return s.executeJob(ctx, jobID)
		})
		if err != nil && ctx.Err() == nil {
			if !errors.Is(err, errDissectionStopped) {
				log.Printf("[book-dissection] job %d: %v", jobID, err)
			}
		}
	})
}

// ================================================================
// 后台 Map-Reduce 执行引擎
// ================================================================

type chapterBatch struct {
	StartNo int
	EndNo   int
}

func buildChapterBatches(chapters []model.BDChapter, includeDone bool) []chapterBatch {
	pending := make([]model.BDChapter, 0, len(chapters))
	for _, c := range chapters {
		if includeDone || c.CardStatus != "DONE" {
			pending = append(pending, c)
		}
	}
	if len(pending) == 0 {
		return []chapterBatch{}
	}
	batches := make([]chapterBatch, 0)
	curStart := pending[0].ChapterNo
	curEnd := pending[0].ChapterNo
	curWords := pending[0].WordCount
	curCnt := 1
	for i := 1; i < len(pending); i++ {
		ch := pending[i]
		if curCnt >= 3 || curWords+ch.WordCount > 11000 || ch.ChapterNo != curEnd+1 {
			batches = append(batches, chapterBatch{StartNo: curStart, EndNo: curEnd})
			curStart = ch.ChapterNo
			curEnd = ch.ChapterNo
			curWords = ch.WordCount
			curCnt = 1
		} else {
			curEnd = ch.ChapterNo
			curWords += ch.WordCount
			curCnt++
		}
	}
	batches = append(batches, chapterBatch{StartNo: curStart, EndNo: curEnd})
	return batches
}

func (s *BookDissectionService) executeJob(ctx context.Context, jobID int64) error {
	var job model.BDJob
	var book model.BDBook
	if err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND status IN ?", jobID, dissectionOpenJobStates[:2]).Take(&job).Error; err != nil {
			return err
		}
		if err := tx.First(&book, job.BookID).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.BDJobItem{}).Where("job_id = ? AND status = ?", jobID, "RUNNING").Update("status", "PENDING").Error; err != nil {
			return err
		}
		var oldTemplate model.BDJobItem
		err := tx.Where("job_id = ? AND stage = 'TPL' AND target_key = 'auto_templates' AND status = 'PENDING'", jobID).Take(&oldTemplate).Error
		if err == nil {
			if err := tx.Delete(&oldTemplate).Error; err != nil {
				return err
			}
			for _, kind := range dissectionAutoTemplateKinds {
				if err := tx.Create(&model.BDJobItem{JobID: jobID, Stage: "TPL", TargetKey: kind, Status: "PENDING"}).Error; err != nil {
					return err
				}
			}
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if err := tx.Model(&job).Update("status", "RUNNING").Error; err != nil {
			return err
		}
		return nil
	}); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		return err
	}

	modelL1, modelDeep, _, _ := s.resolveModelsForDissection(job.ModelL1, job.ModelDeep)
	for _, stage := range []string{"L1", "L2", "L3", "TPL", "REPORT"} {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		failed, err := s.runDissectionStage(ctx, &job, &book, stage, modelL1, modelDeep)
		if err != nil {
			return err
		}
		if stage == "L1" || stage == "L2" {
			s.RecomputeBookCurveAndMetrics(book.ID)
		}
		if failed && (stage == "L1" || stage == "L2" || stage == "L3") {
			break
		}
	}
	return s.finalizeJob(&job, book.ID)
}

func (s *BookDissectionService) runDissectionStage(ctx context.Context, job *model.BDJob, book *model.BDBook, stage, modelL1, modelDeep string) (bool, error) {
	var items []model.BDJobItem
	if err := s.db.WithContext(ctx).Where("job_id = ? AND stage = ? AND status = 'PENDING'", job.ID, stage).Order("id ASC").Find(&items).Error; err != nil {
		return false, err
	}
	if len(items) > 0 {
		if err := s.updateJobCounters(job.ID, stage); err != nil {
			return false, err
		}
	}
	var mainDigest, fsDigest, charDigest string
	var maxNo int
	if stage == "L2" && len(items) > 0 {
		mainDigest, fsDigest, charDigest, maxNo = s.buildCardsDigest(book.ID, job.StartNo, job.EndNo)
	}
	workerLimit := 1
	if stage == "L1" {
		workerLimit = 3
	}
	stageCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	var wg sync.WaitGroup
	slots := make(chan struct{}, workerLimit)
	errs := make(chan error, len(items))
	for _, item := range items {
		slots <- struct{}{}
		if stageCtx.Err() != nil {
			<-slots
			break
		}
		wg.Add(1)
		go func(item model.BDJobItem) {
			defer wg.Done()
			defer func() { <-slots }()
			err := s.runDissectionItem(stageCtx, job, item, func(itemCtx context.Context) error {
				var err error
				switch stage {
				case "L1":
					start, end := parseRangeKey(item.TargetKey)
					_, err = s.processL1Batch(itemCtx, job.UserID, book, start, end, modelL1)
					if err == nil {
						s.publishJobEvent(job.ID, BDEvent{Type: "card_ready", Payload: map[string]any{"startNo": start, "endNo": end}})
					}
				case "L2":
					if mainDigest == "" {
						return errors.New("暂无可供分析的章节结构卡")
					}
					switch item.TargetKey {
					case "arcs":
						_, err = s.computeL2Arcs(itemCtx, job.UserID, book, mainDigest, modelDeep)
					case "payoff_chains":
						_, err = s.computeL2PayoffChains(itemCtx, job.UserID, book, mainDigest, modelDeep)
					case "threads":
						if fsDigest != "" {
							_, err = s.computeL2Threads(itemCtx, job.UserID, book, fsDigest, maxNo, modelDeep)
						}
					case "cast":
						if charDigest != "" {
							_, err = s.computeL2Cast(itemCtx, job.UserID, book, charDigest, modelDeep)
						}
					}
				case "L3":
					err = s.generateDissectionDNA(itemCtx, job, book, modelDeep)
				case "TPL":
					err = s.generateDissectionTemplate(itemCtx, job, book, item.TargetKey, modelDeep)
				case "REPORT":
					_, _, err = s.GenerateReportStream(itemCtx, job.UserID, book.ID, item.TargetKey, modelDeep, nil)
				}
				return err
			})
			if err != nil {
				errs <- err
				cancel()
			}
		}(item)
	}
	wg.Wait()
	close(errs)
	if err := <-errs; err != nil {
		return false, err
	}
	var failed int64
	err := s.db.WithContext(ctx).Model(&model.BDJobItem{}).Where("job_id = ? AND stage = ? AND status = 'FAILED'", job.ID, stage).Count(&failed).Error
	return failed > 0, err
}

var errDissectionStopped = errors.New("拆书任务已暂停或结束")

func lockRunningDissectionJob(tx *gorm.DB, jobID int64) error {
	var job model.BDJob
	err := tx.Select("id").Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND status = 'RUNNING'", jobID).Take(&job).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return errDissectionStopped
	}
	return err
}

func (s *BookDissectionService) runDissectionItem(ctx context.Context, job *model.BDJob, item model.BDJobItem, work func(context.Context) error) error {
	if err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockRunningDissectionJob(tx, job.ID); err != nil {
			return err
		}
		return tx.Model(&item).UpdateColumns(map[string]any{"status": "RUNNING", "attempts": gorm.Expr("attempts + 1")}).Error
	}); err != nil {
		return err
	}
	commit := func(tx *gorm.DB, result AICallResult) error {
		if err := tx.Select("id").Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", job.BookID).Take(&model.BDBook{}).Error; err != nil {
			return err
		}
		if err := lockRunningDissectionJob(tx, job.ID); err != nil {
			return err
		}
		return tx.Model(&item).Where("status = 'RUNNING'").Updates(map[string]any{"status": "DONE", "error_msg": "", "credits_used": result.Cost}).Error
	}
	err := work(withAIResultCommit(ctx, commit))
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if errors.Is(err, errDissectionStopped) {
		return err
	}
	if err == nil {
		// Optional items can complete without an AI call if there is no source for them.
		if err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if err := lockRunningDissectionJob(tx, job.ID); err != nil {
				return err
			}
			return tx.Model(&item).Where("status = 'RUNNING'").Updates(map[string]any{"status": "DONE", "error_msg": ""}).Error
		}); err != nil {
			return err
		}
	} else {
		noCredit := strings.Contains(err.Error(), "余额不足")
		if err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if err := lockRunningDissectionJob(tx, job.ID); err != nil {
				return err
			}
			status := "FAILED"
			if noCredit {
				status = "PENDING"
				if err := tx.Model(job).Update("status", "PAUSED_NO_CREDIT").Error; err != nil {
					return err
				}
			}
			if status == "FAILED" && item.Stage == "L1" {
				start, end := parseRangeKey(item.TargetKey)
				if err := tx.Model(&model.BDChapter{}).Where("book_id = ? AND chapter_no BETWEEN ? AND ? AND card_status <> 'DONE'", job.BookID, start, end).Update("card_status", "FAILED").Error; err != nil {
					return err
				}
			}
			return tx.Model(&item).Where("status = 'RUNNING'").Updates(map[string]any{"status": status, "error_msg": err.Error()}).Error
		}); err != nil {
			return err
		}
		if noCredit {
			s.publishJobEvent(job.ID, BDEvent{Type: "job_paused", Payload: map[string]any{"jobId": job.ID, "status": "PAUSED_NO_CREDIT", "message": "积分不足，已暂停拆书"}})
			return errDissectionStopped
		}
		s.publishJobEvent(job.ID, BDEvent{Type: "item_failed", Payload: map[string]any{"itemId": item.ID, "stage": item.Stage, "targetKey": item.TargetKey, "error": err.Error()}})
	}
	return s.updateJobCounters(job.ID, item.Stage)
}

type dissectionJobCounters struct {
	Total   int
	Done    int
	Failed  int
	Credits float64
}

func countDissectionJobItems(tx *gorm.DB, jobID int64) (dissectionJobCounters, error) {
	var counts dissectionJobCounters
	err := tx.Model(&model.BDJobItem{}).Where("job_id = ?", jobID).
		Select("COUNT(*) AS total, COALESCE(SUM(status = 'DONE'), 0) AS done, COALESCE(SUM(status = 'FAILED'), 0) AS failed, COALESCE(SUM(credits_used), 0) AS credits").
		Scan(&counts).Error
	return counts, err
}

func (s *BookDissectionService) updateJobCounters(jobID int64, stage string) error {
	var counts dissectionJobCounters
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := lockRunningDissectionJob(tx, jobID); err != nil {
			return err
		}
		var err error
		counts, err = countDissectionJobItems(tx, jobID)
		if err != nil {
			return err
		}
		return tx.Model(&model.BDJob{}).Where("id = ?", jobID).Updates(map[string]any{
			"total_items": counts.Total, "done_items": counts.Done, "failed_items": counts.Failed, "credits_used": counts.Credits, "current_stage": stage,
		}).Error
	})
	if err == nil {
		s.publishJobEvent(jobID, BDEvent{Type: "progress", Payload: map[string]any{
			"stage": stage, "totalItems": counts.Total, "doneItems": counts.Done, "failedItems": counts.Failed, "creditsUsed": counts.Credits,
		}})
	}
	return err
}

func (s *BookDissectionService) processL1Batch(ctx context.Context, userID int64, book *model.BDBook, startNo, endNo int, modelID string) (float64, error) {
	var chapters []model.BDChapter
	if err := s.db.Where("book_id = ? AND chapter_no >= ? AND chapter_no <= ?", book.ID, startNo, endNo).
		Order("chapter_no ASC").Find(&chapters).Error; err != nil {
		return 0, err
	}
	if len(chapters) == 0 {
		return 0, errors.New("批次章节不存在")
	}
	pending := chapters[:0]
	for _, chapter := range chapters {
		if chapter.CardStatus != "DONE" {
			pending = append(pending, chapter)
		}
	}
	chapters = pending
	if len(chapters) == 0 {
		return 0, nil
	}

	// 读取上一章结构卡摘要作为承接上下文
	prevSummary := ""
	if startNo > 1 {
		var prevCard model.BDChapterCard
		if err := s.db.Where("book_id = ? AND chapter_no = ?", book.ID, startNo-1).First(&prevCard).Error; err == nil {
			var p model.BDChapterCardPayload
			if json.Unmarshal([]byte(prevCard.CardJSON), &p) == nil {
				prevSummary = fmt.Sprintf("第%d章：%s（功能：%s）", p.ChapterNo, p.Summary, p.Function.Primary)
			}
		}
	}

	var sb strings.Builder
	for _, ch := range chapters {
		var paragraphs []string
		if ch.Paragraphs == nil || json.Unmarshal([]byte(*ch.Paragraphs), &paragraphs) != nil || len(paragraphs) == 0 {
			return 0, fmt.Errorf("第%d章没有可拆解的原文", ch.ChapterNo)
		}
		sb.WriteString(fmt.Sprintf("\n=== 第%d章 %s ===\n", ch.ChapterNo, ch.Title))
		for idx, paragraph := range paragraphs {
			sb.WriteString(fmt.Sprintf("[P%d] %s\n", idx+1, paragraph))
		}
	}

	prompt := buildL1ChapterCardsPrompt(book.Title, prevSummary, sb.String())
	maxTok := 4096
	temp := 0.2
	modelConfig, _ := s.ai.ResolveModel(modelID)
	var cards []model.BDChapterCardPayload
	call := func(prompt string) (AICallResult, error) {
		return s.ai.CallWithValidation(ctx, userID, prompt, modelID, nil, &maxTok, &temp, "book_dissection.chapter_card", func(content string) error {
			return validateDissectionCards(content, chapters, &cards)
		}, func(tx *gorm.DB) error {
			for i, card := range cards {
				card.Tension = clampInt(card.Tension, 0, 10)
				card.Mood = clampInt(card.Mood, -5, 5)
				data, err := json.Marshal(card)
				if err != nil {
					return err
				}
				row := model.BDChapterCard{BookID: book.ID, ChapterID: chapters[i].ID, ChapterNo: card.ChapterNo, CardJSON: string(data), ModelID: modelConfig.ModelID}
				if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "chapter_id"}},
					DoUpdates: clause.AssignmentColumns([]string{"card_json", "model_id", "error_msg"})}).Create(&row).Error; err != nil {
					return err
				}
				if err := tx.Model(&model.BDChapter{}).Where("id = ?", row.ChapterID).Update("card_status", "DONE").Error; err != nil {
					return err
				}
			}
			return tx.Model(&model.BDBook{}).Where("id = ?", book.ID).
				Update("dissected_chapter_count", gorm.Expr("dissected_chapter_count + ?", len(cards))).Error
		})
	}

	res, err := call(prompt)
	var invalid *AIOutputValidationError
	if errors.As(err, &invalid) && ctx.Err() == nil {
		res, err = call(prompt + "\n\n校验失败：" + invalid.Error() + "。请严格按原章号为每一章返回一张完整结构卡，只输出 JSON 数组。")
	}
	return res.Cost, err
}

func validateDissectionCards(content string, chapters []model.BDChapter, output *[]model.BDChapterCardPayload) error {
	var cards []model.BDChapterCardPayload
	if err := decodeJSONStrict(content, &cards); err != nil {
		return fmt.Errorf("结构卡 JSON 解析失败: %w", err)
	}
	if len(cards) != len(chapters) {
		return fmt.Errorf("预计 %d 张结构卡，收到 %d 张", len(chapters), len(cards))
	}
	byChapter := make(map[int]model.BDChapterCardPayload, len(cards))
	for _, card := range cards {
		if _, duplicate := byChapter[card.ChapterNo]; duplicate {
			return fmt.Errorf("重复返回第%d章结构卡", card.ChapterNo)
		}
		if strings.TrimSpace(card.Summary) == "" || strings.TrimSpace(card.Function.Primary) == "" {
			return fmt.Errorf("第%d章结构卡缺少摘要或主要功能", card.ChapterNo)
		}
		byChapter[card.ChapterNo] = card
	}
	for i, chapter := range chapters {
		card, found := byChapter[chapter.ChapterNo]
		if !found {
			return fmt.Errorf("缺少第%d章结构卡", chapter.ChapterNo)
		}
		cards[i] = card
	}
	*output = cards
	return nil
}

func (s *BookDissectionService) buildCardsDigest(bookID int64, preferredStart, preferredEnd int) (string, string, string, int) {
	var cards []model.BDChapterCard
	_ = s.db.Where("book_id = ?", bookID).Order("chapter_no ASC").Find(&cards).Error

	var mainSB, fsSB, charSB strings.Builder
	mainLines, fsLines, charLines := make(map[int]string), make(map[int]string), make(map[int]string)
	maxNo := 0
	for _, c := range cards {
		var p model.BDChapterCardPayload
		if json.Unmarshal([]byte(c.CardJSON), &p) != nil {
			continue
		}
		if c.ChapterNo > maxNo {
			maxNo = c.ChapterNo
		}
		mainSB.Reset()
		fsSB.Reset()
		charSB.Reset()
		payoffStr := ""
		if p.Payoff != nil && p.Payoff.Type != "" {
			payoffStr = fmt.Sprintf(" 爽点:%s(%d)", p.Payoff.Type, p.Payoff.Intensity)
		}
		hookStr := ""
		if p.Hook != nil && p.Hook.Text != "" {
			hookStr = fmt.Sprintf(" 钩子:%s", p.Hook.Text)
		}
		mainSB.WriteString(fmt.Sprintf("第%d章[%s|张力%d|情绪%+d|%s]: %s%s%s\n",
			c.ChapterNo, p.Function.Primary, p.Tension, p.Mood, p.Deletability, p.Summary, payoffStr, hookStr))

		for _, f := range p.Foreshadows {
			fsSB.WriteString(fmt.Sprintf("第%d章[%s] %s: %s\n", c.ChapterNo, f.Op, f.Key, f.Text))
		}
		if len(p.Characters) > 0 || len(p.Settings) > 0 {
			names := make([]string, 0, len(p.Characters))
			for _, ch := range p.Characters {
				names = append(names, fmt.Sprintf("%s(%s:%s)", ch.Name, ch.Role, ch.Action))
			}
			sets := make([]string, 0, len(p.Settings))
			for _, st := range p.Settings {
				sets = append(sets, fmt.Sprintf("[%s]%s:%s", st.Category, st.Name, st.Desc))
			}
			charSB.WriteString(fmt.Sprintf("第%d章 人物:%s | 设定:%s\n", c.ChapterNo, strings.Join(names, "、"), strings.Join(sets, "；")))
		}
		mainLines[c.ChapterNo], fsLines[c.ChapterNo], charLines[c.ChapterNo] = mainSB.String(), fsSB.String(), charSB.String()
	}
	return selectDissectionDigest(mainLines, preferredStart, preferredEnd, 24000),
		selectDissectionDigest(fsLines, preferredStart, preferredEnd, 20000),
		selectDissectionDigest(charLines, preferredStart, preferredEnd, 24000), maxNo
}

// Use a bounded sample across the analyzed chapters, giving the requested range
// most of the budget when a continuation has already accumulated many cards.
func selectDissectionDigest(lines map[int]string, start, end, limit int) string {
	var numbers, preferred, other []int
	total := 0
	for chapter, line := range lines {
		if line == "" {
			continue
		}
		numbers = append(numbers, chapter)
		total += utf8.RuneCountInString(line)
	}
	sort.Ints(numbers)
	var out strings.Builder
	if total <= limit {
		if len(numbers) > 0 {
			out.WriteString("【仅列出已有结构卡的章节，章号缺口没有分析证据】\n")
		}
		for _, chapter := range numbers {
			out.WriteString(lines[chapter])
		}
		return out.String()
	}
	for _, chapter := range numbers {
		if chapter >= start && chapter <= end {
			preferred = append(preferred, chapter)
		} else {
			other = append(other, chapter)
		}
	}
	const notice = "【以下为已拆章节的抽样；章号缺口没有原文证据，不可补写】\n"
	remaining := limit - utf8.RuneCountInString(notice)
	selected := make(map[int]string)
	sample := func(chapters []int, budget int) int {
		count := minInt(len(chapters), maxInt(1, budget/220))
		spent := 0
		for i := 0; i < count; i++ {
			position := len(chapters) - 1
			if count > 1 {
				position = i * (len(chapters) - 1) / (count - 1)
			}
			chapter := chapters[position]
			line := truncateRunes(strings.TrimSpace(lines[chapter]), budget/count-1) + "\n"
			selected[chapter] = line
			spent += utf8.RuneCountInString(line)
		}
		return spent
	}
	if len(preferred) > 0 {
		budget := remaining
		if len(other) > 0 {
			budget = remaining * 3 / 4
		}
		remaining -= sample(preferred, budget)
	}
	if remaining > 1 && len(other) > 0 {
		sample(other, remaining)
	}
	out.WriteString(notice)
	for _, chapter := range numbers {
		out.WriteString(selected[chapter])
	}
	return out.String()
}

func boundedDissectionDigest(digest string, limit int) string {
	runes := []rune(digest)
	if len(runes) <= limit {
		return digest
	}
	const omission = "\n【中段部分条目省略】\n"
	half := (limit - len([]rune(omission))) / 2
	head := string(runes[:half])
	tail := string(runes[len(runes)-half:])
	if boundary := strings.LastIndexByte(head, '\n'); boundary >= 0 {
		head = head[:boundary]
	}
	if boundary := strings.IndexByte(tail, '\n'); boundary >= 0 {
		tail = tail[boundary+1:]
	}
	return head + omission + tail
}

func (s *BookDissectionService) computeL2Arcs(ctx context.Context, userID int64, book *model.BDBook, digest, modelID string) (float64, error) {
	prompt := buildL2ArcsPrompt(book.Title, truncateRunes(digest, 26000))
	maxTok := 4096
	temp := 0.25
	var arcs []ArcDTO
	res, err := s.ai.CallMessagesWithValidation(ctx, userID, []AIMessage{{Role: "user", Content: prompt}}, modelID, nil, &maxTok, &temp, "book_dissection.arc_segment", func(content string) error {
		if err := decodeJSONStrict(content, &arcs); err != nil {
			return err
		}
		if len(arcs) == 0 {
			return errors.New("未返回剧情弧")
		}
		return nil
	}, func(tx *gorm.DB) error {
		if err := tx.Where("book_id = ? AND user_adjusted = ?", book.ID, false).Delete(&model.BDArc{}).Error; err != nil {
			return err
		}
		for i, a := range arcs {
			fb, _ := json.Marshal(a.Functions)
			idx := a.ArcIndex
			if idx <= 0 {
				idx = i + 1
			}
			if err := tx.Create(&model.BDArc{
				BookID:        book.ID,
				ArcIndex:      idx,
				StartNo:       maxInt(1, a.StartNo),
				EndNo:         maxInt(a.StartNo, a.EndNo),
				Name:          firstNonBlankStr(a.Name, fmt.Sprintf("剧情弧 %d", idx)),
				Stage:         a.Stage,
				Goal:          a.Goal,
				Obstacle:      a.Obstacle,
				ClimaxNo:      a.ClimaxNo,
				Outcome:       a.Outcome,
				Formula:       a.Formula,
				FunctionsJSON: string(fb),
			}).Error; err != nil {
				return err
			}
		}
		return nil
	})
	return res.Cost, err
}

func (s *BookDissectionService) computeL2PayoffChains(ctx context.Context, userID int64, book *model.BDBook, digest, modelID string) (float64, error) {
	prompt := buildL2PayoffChainsPrompt(book.Title, truncateRunes(digest, 24000))
	maxTok := 4096
	temp := 0.25
	var chains []PayoffChainDTO
	res, err := s.ai.CallMessagesWithValidation(ctx, userID, []AIMessage{{Role: "user", Content: prompt}}, modelID, nil, &maxTok, &temp, "book_dissection.payoff_chains", func(content string) error {
		return decodeJSONStrict(content, &chains)
	}, func(tx *gorm.DB) error {
		if err := tx.Where("book_id = ?", book.ID).Delete(&model.BDPayoffChain{}).Error; err != nil {
			return err
		}
		for _, c := range chains {
			sb, _ := json.Marshal(c.Steps)
			if err := tx.Create(&model.BDPayoffChain{
				BookID:              book.ID,
				Name:                firstNonBlankStr(c.Name, c.PayoffType, "爽点链路"),
				PayoffType:          c.PayoffType,
				StartNo:             c.StartNo,
				ReleaseNo:           c.ReleaseNo,
				EndNo:               c.EndNo,
				SuppressionChapters: c.SuppressionChapters,
				ReleaseType:         firstNonBlankStr(c.ReleaseType, "单次"),
				WitnessScale:        firstNonBlankStr(c.WitnessScale, "小群"),
				WinCost:             c.WinCost,
				StepsJSON:           string(sb),
			}).Error; err != nil {
				return err
			}
		}
		return nil
	})
	return res.Cost, err
}

func (s *BookDissectionService) computeL2Threads(ctx context.Context, userID int64, book *model.BDBook, fsDigest string, maxNo int, modelID string) (float64, error) {
	prompt := buildL2ThreadsPrompt(book.Title, truncateRunes(fsDigest, 20000), maxNo)
	maxTok := 4096
	temp := 0.2
	var threads []ThreadDTO
	res, err := s.ai.CallMessagesWithValidation(ctx, userID, []AIMessage{{Role: "user", Content: prompt}}, modelID, nil, &maxTok, &temp, "book_dissection.thread_merge", func(content string) error {
		return decodeJSONStrict(content, &threads)
	}, func(tx *gorm.DB) error {
		if err := tx.Where("book_id = ?", book.ID).Delete(&model.BDThread{}).Error; err != nil {
			return err
		}
		for _, t := range threads {
			rb, _ := json.Marshal(t.Reminds)
			span := 0
			if t.PayoffNo != nil && *t.PayoffNo >= t.PlantNo {
				span = *t.PayoffNo - t.PlantNo
			} else if maxNo >= t.PlantNo {
				span = maxNo - t.PlantNo
			}
			status := strings.ToUpper(strings.TrimSpace(t.Status))
			if status != "PAID_OFF" && status != "OPEN" && status != "ABANDONED" {
				if t.PayoffNo != nil && *t.PayoffNo > 0 {
					status = "PAID_OFF"
				} else {
					status = "OPEN"
				}
			}
			if err := tx.Create(&model.BDThread{
				BookID:        book.ID,
				ThreadKey:     firstNonBlankStr(t.ThreadKey, "未命名伏笔"),
				Category:      firstNonBlankStr(t.Category, "剧情"),
				PlantNo:       maxInt(1, t.PlantNo),
				PlantDesc:     t.PlantDesc,
				RemindsJSON:   string(rb),
				PayoffNo:      t.PayoffNo,
				PayoffDesc:    t.PayoffDesc,
				Span:          span,
				Status:        status,
				TechniqueNote: t.TechniqueNote,
			}).Error; err != nil {
				return err
			}
		}
		return nil
	})
	return res.Cost, err
}

func (s *BookDissectionService) computeL2Cast(ctx context.Context, userID int64, book *model.BDBook, charDigest, modelID string) (float64, error) {
	prompt := buildL2CharactersAndSettingsPrompt(book.Title, truncateRunes(charDigest, 24000))
	maxTok := 4096
	temp := 0.25
	var payload struct {
		Characters []CharacterDTO    `json:"characters"`
		Settings   []model.BDSetting `json:"settings"`
	}
	res, err := s.ai.CallMessagesWithValidation(ctx, userID, []AIMessage{{Role: "user", Content: prompt}}, modelID, nil, &maxTok, &temp, "book_dissection.character_profile", func(content string) error {
		return decodeJSONStrict(content, &payload)
	}, func(tx *gorm.DB) error {
		if err := tx.Where("book_id = ?", book.ID).Delete(&model.BDCharacter{}).Error; err != nil {
			return err
		}
		for _, c := range payload.Characters {
			sort.Ints(c.Appearances)
			ab, _ := json.Marshal(c.Aliases)
			apb, _ := json.Marshal(c.Appearances)
			pb, _ := json.Marshal(c.Profile)
			rb, _ := json.Marshal(c.Relations)
			if err := tx.Create(&model.BDCharacter{
				BookID:          book.ID,
				Name:            strings.TrimSpace(c.Name),
				AliasesJSON:     string(ab),
				Role:            firstNonBlankStr(c.Role, "配角"),
				AppearancesJSON: string(apb),
				AppearanceCount: len(c.Appearances),
				ProfileJSON:     string(pb),
				RelationsJSON:   string(rb),
			}).Error; err != nil {
				return err
			}
		}
		if err := tx.Where("book_id = ?", book.ID).Delete(&model.BDSetting{}).Error; err != nil {
			return err
		}
		for _, st := range payload.Settings {
			if err := tx.Create(&model.BDSetting{
				BookID:         book.ID,
				Category:       firstNonBlankStr(st.Category, "规则"),
				Name:           strings.TrimSpace(st.Name),
				FirstChapterNo: maxInt(1, st.FirstChapterNo),
				Description:    st.Description,
				ConstraintNote: st.ConstraintNote,
			}).Error; err != nil {
				return err
			}
		}
		return nil
	})
	return res.Cost, err
}

func (s *BookDissectionService) generateDissectionDNA(ctx context.Context, job *model.BDJob, book *model.BDBook, modelDeep string) error {
	l2Summary := s.buildL2SummaryText(book.ID)
	first3 := s.loadFirstChaptersText(book.ID, 3, 9000)
	if first3 == "" {
		first3 = "本次没有可引用的开篇原文，请基于已拆章节分析，开局判断只填写有依据的部分。"
	}
	prompt := buildL3BookDNAPrompt(book.Title, l2Summary, first3)
	var out struct {
		DNA         model.BDBookDNA            `json:"dna"`
		GoldenThree model.BDGoldenThreePayload `json:"goldenThree"`
		Learn       []model.BDInsightAdvice    `json:"learn"`
		Avoid       []model.BDInsightAdvice    `json:"avoid"`
	}
	maxTok := 4096
	temp := 0.3
	_, err := s.ai.CallWithValidation(ctx, job.UserID, prompt, modelDeep, nil, &maxTok, &temp, "book_dissection.book_dna", func(content string) error {
		if err := decodeJSONStrict(content, &out); err != nil {
			return err
		}
		if strings.TrimSpace(out.DNA.OneLineHook) == "" && len(out.DNA.CoreFormula) == 0 {
			return errors.New("作品 DNA 缺少核心看点或结构公式")
		}
		return nil
	}, func(tx *gorm.DB) error {
		dna, _ := json.Marshal(out.DNA)
		opening, _ := json.Marshal(out.GoldenThree)
		learn, _ := json.Marshal(out.Learn)
		avoid, _ := json.Marshal(out.Avoid)
		insight := model.BDInsight{BookID: book.ID, DNAJSON: string(dna), GoldenThreeJSON: string(opening), LearnJSON: string(learn), AvoidJSON: string(avoid)}
		if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "book_id"}},
			DoUpdates: clause.AssignmentColumns([]string{"dna_json", "golden_three_json", "learn_json", "avoid_json"})}).Create(&insight).Error; err != nil {
			return err
		}
		if len(out.DNA.GenreTags) > 0 {
			tags, _ := json.Marshal(normalizeStringSlice(out.DNA.GenreTags))
			return tx.Model(book).Where("(genre_tags IS NULL OR genre_tags IN ('', '[]'))").Update("genre_tags", string(tags)).Error
		}
		return nil
	})
	return err
}

func (s *BookDissectionService) generateDissectionTemplate(ctx context.Context, job *model.BDJob, book *model.BDBook, kind, modelDeep string) error {
	var name string
	var tags []string
	var source any
	switch kind {
	case "opening", "golden_finger":
		var insight model.BDInsight
		if err := s.db.Where("book_id = ?", book.ID).Take(&insight).Error; err != nil {
			return err
		}
		if kind == "opening" {
			if insight.GoldenThreeJSON == "" || !s.hasDissectionOpening(book.ID) {
				return nil
			}
			name, tags, source = "黄金三章开局模板", []string{"开局"}, json.RawMessage(insight.GoldenThreeJSON)
		} else {
			var dna model.BDBookDNA
			if err := json.Unmarshal([]byte(insight.DNAJSON), &dna); err != nil {
				return err
			}
			if dna.GoldenFinger.Name == "" {
				return nil
			}
			name, tags, source = "核心金手指机制模板", []string{"开局", "全书"}, dna.GoldenFinger
		}
	case "pacing":
		arcs := s.loadArcDTOs(book.ID)
		if len(arcs) == 0 {
			return nil
		}
		name, tags, source = arcs[0].Name+"·剧情节奏模板", []string{firstNonBlankStr(arcs[0].Stage, "开局")}, arcs[0]
	case "payoff_chain":
		var chain model.BDPayoffChain
		err := s.db.Where("book_id = ?", book.ID).Order("start_no ASC").Take(&chain).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		name, tags, source = chain.Name, []string{"高潮"}, chain
	default:
		return fmt.Errorf("未知模板类型 %s", kind)
	}
	data, err := json.Marshal(source)
	if err != nil {
		return err
	}
	var duplicate int64
	if err := s.db.Model(&model.BDTemplate{}).Where("book_id = ? AND type = ? AND original_json = ?", book.ID, kind, string(data)).Count(&duplicate).Error; err != nil || duplicate > 0 {
		return err
	}
	_, _, err = s.createDeorigTemplate(ctx, job.UserID, book, kind, name, tags, string(data), modelDeep)
	return err
}

func (s *BookDissectionService) finalizeJob(job *model.BDJob, bookID int64) error {
	var counts dissectionJobCounters
	var status string
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := lockRunningDissectionJob(tx, job.ID); err != nil {
			return err
		}
		var err error
		counts, err = countDissectionJobItems(tx, job.ID)
		if err != nil {
			return err
		}
		switch {
		case counts.Total > 0 && counts.Done == counts.Total:
			status = "DONE"
		case counts.Done > 0:
			status = "PARTIAL"
		default:
			status = "FAILED"
		}
		if counts.Failed == 0 && counts.Total > counts.Done {
			if err := tx.Model(&model.BDJobItem{}).Where("job_id = ? AND status IN ('PENDING', 'RUNNING')", job.ID).
				Updates(map[string]any{"status": "FAILED", "error_msg": "任务未完成，请重试"}).Error; err != nil {
				return err
			}
			counts.Failed = counts.Total - counts.Done
		}
		return tx.Model(job).Updates(map[string]any{
			"status": status, "finished_at": time.Now(), "total_items": counts.Total,
			"done_items": counts.Done, "failed_items": counts.Failed, "credits_used": counts.Credits,
		}).Error
	})
	if err != nil {
		return err
	}
	s.refreshBookStatusAfterJob(bookID)
	s.publishJobEvent(job.ID, BDEvent{Type: "job_done", Payload: map[string]any{"jobId": job.ID, "status": status, "failedItems": counts.Failed}})
	return nil
}

func (s *BookDissectionService) refreshBookStatusAfterJob(bookID int64) {
	var book model.BDBook
	if err := s.db.Where("id = ?", bookID).First(&book).Error; err != nil {
		return
	}
	var active int64
	if err := s.db.Model(&model.BDJob{}).Where("book_id = ? AND status IN ?", bookID, dissectionOpenJobStates).Count(&active).Error; err != nil || active > 0 {
		return
	}
	nextStatus := "IDLE"
	if book.DissectedChapterCount > 0 {
		if book.DissectedChapterCount >= book.ChapterCount && book.ChapterCount > 0 {
			nextStatus = "DONE"
		} else {
			nextStatus = "PARTIAL"
		}
	}
	_ = s.db.Model(&model.BDBook{}).Where("id = ? AND NOT EXISTS (SELECT 1 FROM bd_jobs WHERE book_id = ? AND status IN ?)", bookID, bookID, dissectionOpenJobStates).Update("status", nextStatus).Error
}

func (s *BookDissectionService) buildL2SummaryText(bookID int64) string {
	var sb strings.Builder
	arcs := s.loadArcDTOs(bookID)
	if len(arcs) > 0 {
		sb.WriteString("【剧情弧】\n")
		for _, a := range arcs {
			sb.WriteString(fmt.Sprintf("- 第%d-%d章 %s（%s）：目标=%s；阻碍=%s；高潮=第%d章；公式=%s\n",
				a.StartNo, a.EndNo, a.Name, a.Stage, a.Goal, a.Obstacle, a.ClimaxNo, a.Formula))
		}
	}
	var chains []model.BDPayoffChain
	_ = s.db.Where("book_id = ?", bookID).Order("start_no ASC").Limit(8).Find(&chains).Error
	if len(chains) > 0 {
		sb.WriteString("\n【爽点链路】\n")
		for _, c := range chains {
			sb.WriteString(fmt.Sprintf("- %s（%s，第%d-%d章，压抑%d章，%s，代价:%s）\n",
				c.Name, c.PayoffType, c.StartNo, c.EndNo, c.SuppressionChapters, c.WitnessScale, c.WinCost))
		}
	}
	var chars []model.BDCharacter
	_ = s.db.Where("book_id = ?", bookID).Order("appearance_count DESC").Limit(8).Find(&chars).Error
	if len(chars) > 0 {
		sb.WriteString("\n【核心人物】\n")
		for _, c := range chars {
			sb.WriteString(fmt.Sprintf("- %s（%s，出场%d章）：%s\n", c.Name, c.Role, c.AppearanceCount, c.ProfileJSON))
		}
	}
	var settings []model.BDSetting
	_ = s.db.Where("book_id = ?", bookID).Limit(12).Find(&settings).Error
	if len(settings) > 0 {
		sb.WriteString("\n【核心设定】\n")
		for _, st := range settings {
			sb.WriteString(fmt.Sprintf("- [%s] %s（第%d章）：%s\n", st.Category, st.Name, st.FirstChapterNo, st.Description))
		}
	}
	mainDigest, _, _, _ := s.buildCardsDigest(bookID, 0, 0)
	if mainDigest != "" {
		sb.WriteString("\n【章节节奏摘要】\n")
		sb.WriteString(boundedDissectionDigest(mainDigest, 12000))
	}
	return sb.String()
}

func (s *BookDissectionService) hasDissectionOpening(bookID int64) bool {
	var count int64
	return s.db.Model(&model.BDChapter{}).Where("book_id = ? AND chapter_no = 1 AND card_status = 'DONE'", bookID).Count(&count).Error == nil && count > 0
}

func (s *BookDissectionService) loadFirstChaptersText(bookID int64, count, maxRunes int) string {
	var chapters []model.BDChapter
	_ = s.db.Where("book_id = ? AND chapter_no <= ? AND card_status = ? AND paragraphs IS NOT NULL", bookID, count, "DONE").Order("chapter_no ASC").Find(&chapters).Error
	var sb strings.Builder
	for _, ch := range chapters {
		sb.WriteString(fmt.Sprintf("\n=== 第%d章 %s ===\n", ch.ChapterNo, ch.Title))
		var paras []string
		if ch.Paragraphs != nil {
			_ = json.Unmarshal([]byte(*ch.Paragraphs), &paras)
		}
		sb.WriteString(strings.Join(paras, "\n"))
	}
	return truncateRunes(sb.String(), maxRunes)
}

func parseRangeKey(key string) (int, int) {
	parts := strings.Split(key, "-")
	if len(parts) != 2 {
		n, _ := strconv.Atoi(key)
		return maxInt(1, n), maxInt(1, n)
	}
	a, _ := strconv.Atoi(parts[0])
	b, _ := strconv.Atoi(parts[1])
	return maxInt(1, a), maxInt(a, b)
}

func truncateRunes(s string, maxRunes int) string {
	if maxRunes <= 0 || utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	r := []rune(s)
	return string(r[:maxRunes])
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func firstNonBlankStr(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
