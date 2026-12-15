package service

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"novel-backend-go/internal/model"
)

func TestSplitChaptersForDissectionAndAnomalies(t *testing.T) {
	body := strings.Repeat("林夜站在青云宗外门广场的石阶下，清晨的雾气还没散尽，周围弟子窃窃私语。", 15)
	raw := "书名：夜行者\n\n第一章 少年入宗\n" + body + "\n\n第二章 上架感言\n求订阅求月票。\n\n第三章 测灵石\n" + body
	preview, err := SplitChaptersForDissection(nil, raw, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if preview.ChapterCount != 3 {
		t.Fatalf("expected 3 chapters, got %d", preview.ChapterCount)
	}
	if preview.AnomalyCount < 1 {
		t.Fatalf("expected announcement anomaly to be detected, got %d", preview.AnomalyCount)
	}
	if preview.Chapters[1].Anomaly != "announcement" {
		t.Fatalf("expected chapter 2 anomaly=announcement, got %q", preview.Chapters[1].Anomaly)
	}
}

func TestExtractCleanJSONAndReportSplit(t *testing.T) {
	raw := "好的，以下是结果：\n```json\n[{\"chapterNo\":1,\"summary\":\"测试\"}]\n```\n希望对你有帮助"
	var arr []map[string]any
	if err := decodeJSONStrict(raw, &arr); err != nil {
		t.Fatalf("decodeJSONStrict failed: %v", err)
	}
	if len(arr) != 1 || arr[0]["summary"] != "测试" {
		t.Fatalf("unexpected decoded json: %+v", arr)
	}

	repRaw := `{"summaryPoints":["结论一","结论二","结论三"]}` + "\n---REPORT---\n## 一、开局\n这里引用 [[第1章]]。"
	pts, md := splitReportSummaryAndBody(repRaw)
	if len(pts) != 3 || !strings.Contains(md, "[[第1章]]") {
		t.Fatalf("splitReportSummaryAndBody mismatch: pts=%v md=%q", pts, md)
	}
}

func TestDownsampleMiniCurve(t *testing.T) {
	series := make([]model.BDTensionPoint, 100)
	for i := range series {
		series[i] = model.BDTensionPoint{ChapterNo: i + 1, Tension: i % 10}
	}
	mini := downsampleMiniCurve(series, 40)
	if len(mini) != 40 {
		t.Fatalf("expected 40 points, got %d", len(mini))
	}
}

func TestRenderBlocksToDocxValidZip(t *testing.T) {
	data, err := renderBlocksToDocx([]exportBlock{
		{Kind: "h1", Text: "《测试小说》拆书笔记"},
		{Kind: "quote", Text: "[第3段原文] 测灵石先是一暗，随即亮得刺眼。"},
		{Kind: "user_box", Head: "我的标记 · [爽点] 先抑后扬", Text: "用0.5秒落差把期待值拉满"},
		{Kind: "ai_box", Head: "AI 批注 · [意图] 公开反转", Text: "借围观群像放大打脸爽感"},
	})
	if err != nil {
		t.Fatalf("renderBlocksToDocx failed: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("invalid docx zip: %v", err)
	}
	foundDoc := false
	for _, f := range zr.File {
		if f.Name == "word/document.xml" {
			foundDoc = true
		}
	}
	if !foundDoc {
		t.Fatalf("word/document.xml not found in docx archive")
	}
}

func TestBuildForkBrainstormPromptPrioritizesSameGenre(t *testing.T) {
	scope := buildDissectionScopeNotice(5, 120)
	prompt := buildForkBrainstormPrompt("", "凡人剑道", "玄幻修仙", scope, "【原书作品 DNA】剑道凡人逆袭", map[string]any{
		"platform":     "番茄小说",
		"pitchCount":   float64(3),
		"targetGenre":  "都市爽文",
		"desiredTitle": "离婚当天，前妻发现我是幕后首富",
		"mutateDirs":   []any{"跨题材土壤嫁接", "金手指微创新"},
	})
	if strings.Contains(prompt, "{{") {
		t.Fatalf("unreplaced template variable in fork prompt")
	}
	if !strings.Contains(prompt, "【锁定目标题材】都市爽文") {
		t.Fatalf("expected locked targetGenre in prompt")
	}
	if !strings.Contains(prompt, "《离婚当天，前妻发现我是幕后首富》") {
		t.Fatalf("expected user desiredTitle constraint in prompt")
	}
	if !strings.Contains(prompt, "本次仅拆解了原书前 5 章（共导入 120 章）") {
		t.Fatalf("expected partial-chapter dissection scope warning in prompt")
	}
	for _, bannedLeak := range []string{"废土", "辐射矿坑", "培养槽", "溶解血肉", "赛博朋克"} {
		if strings.Contains(prompt, bannedLeak) {
			t.Fatalf("prompt should not contain negative-example leak word %q", bannedLeak)
		}
	}
}

func TestDissectionMigrationIsAtomicAndIdempotent(t *testing.T) {
	s := memoryTestServices(t)
	if err := s.EnsureBookDissectionSchema(); err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		"CREATE TABLE users (id BIGINT PRIMARY KEY)",
		"INSERT INTO users VALUES (1)",
		"CREATE TRIGGER reject_report BEFORE INSERT ON bd_reports FOR EACH ROW SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'injected report failure'",
	} {
		if err := s.DB.Exec(statement).Error; err != nil {
			t.Fatal(err)
		}
	}
	const payload = `{"sources":[{"id":"book-1","title":"示例","chapters":[{"chapterNumber":1,"rawText":"正文"}],"documents":[{"id":"report-1","title":"报告","content":"第一份"},{"id":"report-2","title":"报告","content":"第二份"}]}],"units":[{"id":"unit-1","name":"模板","abstractFormula":"内容"}]}`
	var input LegacyMigrationInput
	if err := json.Unmarshal([]byte(payload), &input); err != nil {
		t.Fatal(err)
	}
	if _, err := s.BookDissection.MigrateLocalData(1, input); err == nil {
		t.Fatal("partial failure must reach the client")
	}
	var books int64
	if err := s.DB.Model(&model.BDBook{}).Count(&books).Error; err != nil || books != 0 {
		t.Fatalf("migration committed before reports: %d, %v", books, err)
	}
	if err := s.DB.Exec("DROP TRIGGER reject_report").Error; err != nil {
		t.Fatal(err)
	}
	created, err := s.BookDissection.MigrateLocalData(1, input)
	if err != nil || created["books"] != 1 || created["reports"] != 2 || created["templates"] != 1 {
		t.Fatalf("migration failed: %v, %v", created, err)
	}
	retry, err := s.BookDissection.MigrateLocalData(1, input)
	if err != nil || retry["books"] != 0 || retry["reports"] != 0 || retry["templates"] != 0 {
		t.Fatalf("retry duplicated output: %v, %v", retry, err)
	}
}

func TestDissectionRejectsMissingCardsAndRollsBackIncompleteWrites(t *testing.T) {
	s := memoryTestServices(t)
	if err := s.EnsureBookDissectionSchema(); err != nil {
		t.Fatal(err)
	}
	output := `[{"chapterNo":1,"summary":"一","function":{"primary":"铺垫"}}]`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": output}}}})
	}))
	defer server.Close()
	for _, statement := range []string{
		"CREATE TABLE ai_model (id BIGINT PRIMARY KEY, model_id VARCHAR(100), display_name VARCHAR(100), provider VARCHAR(40), api_base_url TEXT, api_key_ref TEXT, max_tokens INT, cost_multiplier DOUBLE, temperature DOUBLE NULL, available BOOL, is_default BOOL, sort_order INT)",
		"CREATE TABLE system_ai_config (config_key VARCHAR(100) PRIMARY KEY, config_value TEXT)",
		"CREATE TABLE user_credits (user_id BIGINT PRIMARY KEY, balance DOUBLE, total_consumed DOUBLE DEFAULT 0, total_gifted DOUBLE DEFAULT 0, frozen_amount DOUBLE DEFAULT 0, created_at DATETIME, updated_at DATETIME)",
		"INSERT INTO user_credits (user_id,balance) VALUES (1,1000000)",
		"INSERT INTO system_ai_config VALUES ('ai_api_key','local-test-key')",
	} {
		if err := s.DB.Exec(statement).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := s.DB.Exec("INSERT INTO ai_model VALUES (1,'test','test','openai',?,'',8192,1,NULL,1,1,0)", server.URL).Error; err != nil {
		t.Fatal(err)
	}
	dto, err := s.BookDissection.CreateBook(1, CreateBookInput{Title: "两章", Chapters: []CreateBookChapterInput{{Title: "一", Content: "甲乙丙"}, {Title: "二", Content: "丁戊己"}}})
	if err != nil {
		t.Fatal(err)
	}
	var book model.BDBook
	if err := s.DB.First(&book, dto.ID).Error; err != nil {
		t.Fatal(err)
	}
	assertState := func(wantCards int64, wantCharge bool) {
		t.Helper()
		var cards int64
		var consumed float64
		if err := s.DB.Model(&model.BDChapterCard{}).Count(&cards).Error; err != nil {
			t.Fatal(err)
		}
		if err := s.DB.Table("user_credits").Select("total_consumed").Scan(&consumed).Error; err != nil {
			t.Fatal(err)
		}
		if cards != wantCards || (consumed > 0) != wantCharge {
			t.Fatalf("cards=%d, consumed=%.2f", cards, consumed)
		}
	}
	if _, err := s.BookDissection.processL1Batch(context.Background(), 1, &book, 1, 2, "1"); err == nil {
		t.Fatal("accepted an incomplete batch")
	}
	assertState(0, false)
	output = `[{"chapterNo":2,"summary":"二","function":{"primary":"推进"}},{"chapterNo":1,"summary":"一","function":{"primary":"铺垫"}}]`
	if err := s.DB.Exec("CREATE TRIGGER reject_second_card BEFORE INSERT ON bd_chapter_cards FOR EACH ROW BEGIN IF NEW.chapter_no = 2 THEN SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'injected card failure'; END IF; END").Error; err != nil {
		t.Fatal(err)
	}
	if _, err := s.BookDissection.processL1Batch(context.Background(), 1, &book, 1, 2, "1"); err == nil {
		t.Fatal("reported success after the second insert failed")
	}
	assertState(0, false)
	if err := s.DB.Exec("DROP TRIGGER reject_second_card").Error; err != nil {
		t.Fatal(err)
	}
	if _, err := s.BookDissection.processL1Batch(context.Background(), 1, &book, 1, 2, "1"); err != nil {
		t.Fatal(err)
	}
	assertState(2, true)
	if err := s.AI.Freeze(1, 20); err != nil {
		t.Fatal(err)
	}
	if err := s.AI.Consume(1, 1000000, "test", 0, 0, "reservation isolation"); err != nil {
		t.Fatal(err)
	}
	var credit struct {
		Balance      float64
		FrozenAmount float64
	}
	if err := s.DB.Table("user_credits").Select("balance, frozen_amount").Take(&credit).Error; err != nil {
		t.Fatal(err)
	}
	if credit.Balance != 20 || credit.FrozenAmount != 20 {
		t.Fatalf("another call consumed reserved credits: %+v", credit)
	}
}

func TestDissectionFinalizationDistinguishesFailedAndPartialJobs(t *testing.T) {
	s := memoryTestServices(t)
	if err := s.EnsureBookDissectionSchema(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ first, want string }{{"FAILED", "FAILED"}, {"DONE", "PARTIAL"}} {
		job := model.BDJob{UserID: 1, BookID: 1, Status: "RUNNING"}
		if err := s.DB.Create(&job).Error; err != nil {
			t.Fatal(err)
		}
		items := []model.BDJobItem{{JobID: job.ID, Stage: "L1", Status: tc.first}, {JobID: job.ID, Stage: "L2", Status: "PENDING"}}
		if err := s.DB.Create(&items).Error; err != nil {
			t.Fatal(err)
		}
		if err := s.BookDissection.finalizeJob(&job, job.BookID); err != nil {
			t.Fatal(err)
		}
		if job.Status != tc.want {
			t.Fatalf("first %s: got %s, want %s", tc.first, job.Status, tc.want)
		}
	}
}

func TestDissectionConcurrentStartsKeepOneResumableJob(t *testing.T) {
	s := memoryTestServices(t)
	if err := s.EnsureBookDissectionSchema(); err != nil {
		t.Fatal(err)
	}
	book, err := s.BookDissection.CreateBook(1, CreateBookInput{
		Title: "部分拆书", Chapters: []CreateBookChapterInput{{Content: "第一章"}, {Content: "第二章"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	// Use a second service instance to cover concurrent claims across processes.
	other := NewBookDissectionService(s.DB, s.Schema, s.AI, s.Reference)
	hold := make(chan struct{})
	entered := make(chan struct{})
	results := make(chan error, 1)
	go func() {
		_, err := WithAIWorkLock(context.Background(), s.DB, "bd-job:1", func() error {
			close(entered)
			<-hold
			return nil
		})
		results <- err
	}()
	defer func() {
		close(hold)
		if err := <-results; err != nil {
			t.Error(err)
		}
	}()
	select {
	case <-entered:
	case err := <-results:
		results <- err
		t.Fatalf("worker lock not available: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("worker lock timed out")
	}
	var wg sync.WaitGroup
	started := make(chan *JobSnapshotDTO, 2)
	for _, engine := range []*BookDissectionService{s.BookDissection, other} {
		wg.Add(1)
		go func(engine *BookDissectionService) {
			defer wg.Done()
			job, err := engine.CreateAndStartJob(1, book.ID, JobPlanInput{Plan: "custom", StartNo: 2, EndNo: 2})
			if err != nil {
				t.Error(err)
				return
			}
			started <- job
		}(engine)
	}
	wg.Wait()
	close(started)
	for job := range started {
		if job.ID != 1 || job.StartNo != 2 || job.EndNo != 2 || job.Items[0].TargetKey != "2-2" {
			t.Fatalf("request did not retain its partial range and single task: %+v", job)
		}
	}
	var count int64
	if err := s.DB.Model(&model.BDJob{}).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("duplicate jobs: %d %v", count, err)
	}
	if err := s.BookDissection.PauseJob(1, 1); err != nil {
		t.Fatal(err)
	}
	if err := other.ResumeJob(1, 1); err != nil {
		t.Fatal(err)
	}
	if err := s.BookDissection.CancelJob(1, 1); err != nil {
		t.Fatal(err)
	}
	job, err := other.GetJob(1, 1)
	if err != nil || job.Status != "CANCELLED" {
		t.Fatalf("cancelled state lost: %+v %v", job, err)
	}
}
