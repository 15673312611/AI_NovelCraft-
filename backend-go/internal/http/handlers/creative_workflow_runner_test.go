package handlers

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestCreativeWorkflowWritingPrompts(t *testing.T) {
	for _, tc := range []struct{ format, want string }{
		{"SCENE", "场号"}, {"STORYBOARD", "12个镜头"}, {"NARRATION", "第一人称口播"},
	} {
		task := episodeWritingTask(map[string]any{"script_format": tc.format, "target_seconds": 45, "scene_count": 12}, 2, 5)
		task.brief = "归还旧钥匙"
		for _, prompt := range []string{task.generatePrompt("", ""), task.reviewPrompt("我把钥匙放回信箱。")} {
			for _, want := range []string{tc.want, "45秒", "归还旧钥匙", "第2集"} {
				if !strings.Contains(prompt, want) {
					t.Errorf("%s missing %s", tc.format, want)
				}
			}
		}
	}
	task := chapterWritingTask(map[string]any{"words_per_chapter": 1600}, 3, 5)
	task.previous = "她还没见过小路。"
	prompt := task.reviewPrompt("她一眼认出了小路。")
	for _, want := range []string{"1600字", task.previous, "她一眼认出了小路", "扣分依据", "score", "comments", "suggestions"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("review prompt missing %s", want)
		}
	}
}

func TestCreativeWorkflowRepeatedLowScores(t *testing.T) {
	s := ledgerTestServices(t)
	for _, statement := range []string{
		"CREATE TABLE video_scripts (id BIGINT PRIMARY KEY, status VARCHAR(32), active_step TEXT, current_retry_count INT, updated_at DATETIME)",
		"INSERT INTO video_scripts (id,status) VALUES (1,'WORKFLOW_RUNNING')",
		"CREATE TABLE video_script_episodes (script_id BIGINT, episode_number INT, status VARCHAR(32), content TEXT, storyboard TEXT, word_count INT, generation_time BIGINT, last_adjustment TEXT, review_result TEXT, updated_at DATETIME)",
		"INSERT INTO video_script_episodes (script_id,episode_number,status) VALUES (1,1,'PENDING')",
	} {
		if err := s.DB.Exec(statement).Error; err != nil {
			t.Fatal(err)
		}
	}
	var calls atomic.Int32
	mockImportedMemoryAI(t, s, func(prompt string) (string, int) {
		switch calls.Add(1) {
		case 1:
			return "她走了。", 200
		case 2:
			return `{"score":6,"comments":"动机缺失","suggestions":"补上告别原因"}`, 200
		case 3:
			if !strings.Contains(prompt, "她走了。") || !strings.Contains(prompt, "补上告别原因") {
				t.Error("revision missing original draft or feedback")
			}
			return "末班车来了，她背起包。", 200
		case 4:
			return `{"score":7.5,"comments":"动机清晰","suggestions":"补上告别动作"}`, 200
		case 5:
			if !strings.Contains(prompt, "末班车来了") || !strings.Contains(prompt, "补上告别动作") {
				t.Error("did not revise improved draft")
			}
			return "车来了。", 200
		case 6:
			return `{"score":4,"comments":"人物消失","suggestions":"恢复人物"}`, 200
		default:
			t.Error("unexpected call beyond limit")
			return "", 400
		}
	})
	h := &CompatHandler{services: s}
	row := map[string]any{"min_pass_score": 8}
	_, err := h.writeAndReview(context.Background(), 1, 1, row, 1, episodeWritingTask(row, 1, 1), true)
	if err == nil || !strings.Contains(err.Error(), "最高7.5分") || calls.Load() != 6 {
		t.Fatalf("calls=%d, error=%v", calls.Load(), err)
	}
	var saved struct {
		Content, Storyboard, ReviewResult, Status string
		WordCount                                 int
	}
	if err := s.DB.Table("video_script_episodes").Take(&saved).Error; err != nil {
		t.Fatal(err)
	}
	review := decodeWorkflowObject(saved.ReviewResult)
	if saved.Status != "FAILED" || saved.Storyboard != saved.Content || saved.Content != "末班车来了，她背起包。" || saved.WordCount != len([]rune(saved.Content)) || review["passed"] != false || review["score"] != 7.5 || review["comments"] != "动机清晰" {
		t.Fatalf("saved wrong version: %+v", saved)
	}
}

func TestCreativeWorkflowRevisionPasses(t *testing.T) {
	s := ledgerTestServices(t)
	for _, statement := range []string{
		"CREATE TABLE short_novels (id BIGINT PRIMARY KEY, status VARCHAR(32), active_step TEXT, current_retry_count INT, updated_at DATETIME)",
		"INSERT INTO short_novels (id,status) VALUES (1,'WORKFLOW_RUNNING')",
		"CREATE TABLE short_novel_chapters (novel_id BIGINT, chapter_number INT, status VARCHAR(32), content TEXT, word_count INT, generation_time BIGINT, last_adjustment TEXT, review_result TEXT, updated_at DATETIME)",
		"INSERT INTO short_novel_chapters (novel_id,chapter_number,status) VALUES (1,1,'REVIEWING')",
	} {
		if err := s.DB.Exec(statement).Error; err != nil {
			t.Fatal(err)
		}
	}
	var calls atomic.Int32
	mockImportedMemoryAI(t, s, func(prompt string) (string, int) {
		switch calls.Add(1) {
		case 1:
			return "她开了门。", 200
		case 2:
			return `{"score":6,"comments":"动作突兀","suggestions":"写清门外是谁"}`, 200
		case 3:
			if !strings.Contains(prompt, "她开了门。") || !strings.Contains(prompt, "写清门外是谁") {
				t.Error("revision missing prior draft")
			}
			return "听见妹妹喊她，她开了门。", 200
		case 4:
			return `{"score":7,"comments":"有铺垫","suggestions":""}`, 200
		default:
			t.Error("unexpected generation after passing")
			return "", 400
		}
	})
	h := &CompatHandler{services: s}
	body, err := h.writeAndReview(context.Background(), 1, 1, nil, 1, chapterWritingTask(nil, 1, 1), false)
	if err != nil || body != "听见妹妹喊她，她开了门。" || calls.Load() != 4 {
		t.Fatalf("body=%q, calls=%d, error=%v", body, calls.Load(), err)
	}
}

func TestParseWorkflowJSON(t *testing.T) {
	const review = "short_story_chapter_review"
	for _, tc := range []struct {
		raw      string
		score    float64
		comments string
	}{
		{`{"score":0,"comments":"台词“别回头”缺少铺垫"}`, 0, "台词“别回头”缺少铺垫"},
		{"结果\n```json\n" + `{"score":"10","comments":"他说"走吧"。",}` + "\n```", 10, `他说"走吧"。`},
		{`{“score”:7,“comments”:“节奏好”}`, 7, "节奏好"},
		{`{“评分”：“8.5分”，“评价”：“节奏好，继续。”，}`, 8.5, "节奏好，继续。"},
		{`{"score"："8 / 10"，"comments"："他说：“别回头”，然后走了。"，}`, 8, "他说：“别回头”，然后走了。"},
		{`{"data":{"review":{"score":7.5,"comments":"有张力"}}}`, 7.5, "有张力"},
		{`"{\"score\":9,\"comments\":\"留白\"}"`, 9, "留白"},
		{`结果：{'score':8,'comments':'台词“快走”有力'}`, 8, "台词“快走”有力"},
		{`{score: 8, comments: "台词：等我，马上到。",}`, 8, "台词：等我，马上到。"},
		{`{"score":8,"comments":"有张力" "suggestions":"删掉重复描述"}`, 8, "有张力"},
		{`{"score":8,"comments":"第一行
第二行"}`, 8, "第一行\n第二行"},
	} {
		got, err := parseWorkflowJSON(review, tc.raw)
		if err != nil || got["score"] != tc.score || got["comments"] != tc.comments {
			t.Errorf("parse %q: %v, %v", tc.raw, got, err)
		}
	}
	for _, raw := range []string{`{"score":0-10}`, `{"score":8`, `{"comments":"无评分"}`, `{"score":-1}`, `{"score":11}`, `{"score":"8/100"}`, `{"score":"NaN"}`, `{"score":"7-9分"}`, `{"score":"0-10"}`} {
		if _, err := parseWorkflowJSON(review, raw); err == nil {
			t.Errorf("accepted invalid review %q", raw)
		}
	}
	analysis, err := parseWorkflowJSON("video_script_episode_analyze", `{"episodeSummary":"她说“回家”"}`)
	if err != nil || analysis["episodeSummary"] != "她说“回家”" {
		t.Fatalf("analysis=%v, err=%v", analysis, err)
	}
}

func TestCreativeWorkflowInvalidReviewStopsWithoutCharge(t *testing.T) {
	s := ledgerTestServices(t)
	var calls atomic.Int32
	mockImportedMemoryAI(t, s, func(string) (string, int) {
		calls.Add(1)
		return `{"comments":"没有评分"}`, 200
	})
	h := &CompatHandler{services: s}
	_, err := h.callWorkflowJSON(context.Background(), 1, "video_script_episode_review", "", "请审稿")
	if err == nil || !strings.Contains(err.Error(), "继续生成") || calls.Load() != 2 {
		t.Fatalf("calls=%d, err=%v", calls.Load(), err)
	}
	var consumed float64
	if err := s.DB.Table("user_credits").Select("total_consumed").Where("user_id = 1").Scan(&consumed).Error; err != nil || consumed != 0 {
		t.Fatalf("consumed=%v, err=%v", consumed, err)
	}
}

func TestCreativeWorkflowResumeReview(t *testing.T) {
	s := ledgerTestServices(t)
	for _, statement := range []string{
		"CREATE TABLE short_novels (id BIGINT PRIMARY KEY, status VARCHAR(32), active_step TEXT, current_chapter INT, total_words INT, error_message TEXT, updated_at DATETIME)",
		"INSERT INTO short_novels (id,status) VALUES (1,'WORKFLOW_RUNNING')",
		"CREATE TABLE short_novel_chapters (novel_id BIGINT, chapter_number INT, title TEXT, brief TEXT, status VARCHAR(32), content TEXT, word_count INT, review_result TEXT, analysis_result TEXT, updated_at DATETIME)",
		"INSERT INTO short_novel_chapters (novel_id,chapter_number,status,content,word_count) VALUES (1,1,'REVIEWING','已保存的正文',6)",
	} {
		if err := s.DB.Exec(statement).Error; err != nil {
			t.Fatal(err)
		}
	}
	var reviews atomic.Int32
	mockImportedMemoryAI(t, s, func(prompt string) (string, int) {
		switch {
		case strings.Contains(prompt, "请审稿") && strings.Contains(prompt, "已保存的正文"):
			if reviews.Add(1) == 1 {
				return `{"score":0-10,"comments":"节奏紧凑"}`, 200
			}
			return `{"score":"8.5分","comments":"“回家”是伏笔","suggestions":"保留","passed":false}`, 200
		case strings.Contains(prompt, "请分析"):
			return `{"chapterSummary":"她说“回家”"}`, 200
		default:
			t.Error("unexpected generation while resuming review")
			return "", 400
		}
	})
	h := &CompatHandler{services: s}
	novel := map[string]any{"story_setting": "设定", "outline": "大纲", "hooks_json": "看点", "prologue": "导语", "chapter_count": 1, "max_retry_per_chapter": 1, "min_pass_score": 8}
	if err := h.runShortStoryWorkflowCore(context.Background(), 1, 1, novel); err != nil {
		t.Fatal(err)
	}
	var row struct{ Status, Content, ReviewResult string }
	if err := s.DB.Table("short_novel_chapters").Take(&row).Error; err != nil {
		t.Fatal(err)
	}
	var review map[string]any
	if err := json.Unmarshal([]byte(row.ReviewResult), &review); err != nil {
		t.Fatal(err)
	}
	if reviews.Load() != 2 || row.Status != "COMPLETED" || row.Content != "已保存的正文" || review["comments"] != "“回家”是伏笔" || review["passed"] != true || review["score"] != 8.5 {
		t.Fatalf("unexpected result after %d review requests: %+v", reviews.Load(), row)
	}
}

func TestCreativeWorkflowVideoReviewQuotes(t *testing.T) {
	s := ledgerTestServices(t)
	var calls atomic.Int32
	mockImportedMemoryAI(t, s, func(string) (string, int) {
		calls.Add(1)
		return `{"result":{"score":"9/10","comments":"台词“别回头”很有张力","suggestions":["保留","缩短转场"],}}`, 200
	})
	h := &CompatHandler{services: s}
	review, err := h.callWorkflowJSON(context.Background(), 1, "video_script_episode_review", "", "请审稿")
	if err != nil || calls.Load() != 1 || review["comments"] != "台词“别回头”很有张力" || review["suggestions"] != "保留\n缩短转场" {
		t.Fatalf("review=%v, calls=%d, err=%v", review, calls.Load(), err)
	}
}

func TestCreativeWorkflowPauseCancelsAndReusesFoundation(t *testing.T) {
	s := ledgerTestServices(t)
	for _, statement := range []string{
		"CREATE TABLE short_novels (id BIGINT PRIMARY KEY, user_id BIGINT, status VARCHAR(32), active_step VARCHAR(40), story_setting TEXT, outline TEXT, hooks_json TEXT, prologue TEXT, chapter_count INT, updated_at DATETIME, error_message TEXT)",
		"INSERT INTO short_novels (id,user_id,status,story_setting,chapter_count) VALUES (1,1,'WORKFLOW_RUNNING','已有设定',101)",
	} {
		if err := s.DB.Exec(statement).Error; err != nil {
			t.Fatal(err)
		}
	}
	called := make(chan struct{})
	release := make(chan struct{})
	var requests atomic.Int32
	mockImportedMemoryAI(t, s, func(prompt string) (string, int) {
		if requests.Add(1) == 1 {
			close(called)
			<-release
		}
		if !strings.Contains(prompt, "已有设定") {
			t.Error("resume regenerated an already completed story setting")
		}
		return "新大纲", 200
	})
	h := &CompatHandler{services: s}
	h.launchCreativeWorkflow("short_novels", 1)
	defer close(release)
	select {
	case <-called:
	case <-time.After(4 * time.Second):
		t.Fatal("background workflow did not reach the model")
	}
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request = httptest.NewRequest("POST", "/short-stories/1/pause", nil)
	c.Params = gin.Params{{Key: "id", Value: "1"}}
	h.workflowStatus(c, "short_novels")
	if response.Code != 200 {
		t.Fatalf("pause failed: %d %s", response.Code, response.Body.String())
	}
	deadline := time.Now().Add(4 * time.Second)
	for {
		if _, running := creativeWorkflowWorkers.Load(creativeWorkflowKey{s.DB, "short_novels", 1}); !running {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("pause did not stop the active worker")
		}
		time.Sleep(10 * time.Millisecond)
	}
	var saved struct {
		Status  string
		Outline *string
	}
	if err := s.DB.Table("short_novels").Take(&saved).Error; err != nil {
		t.Fatal(err)
	}
	if saved.Status != "WORKFLOW_PAUSED" || saved.Outline != nil || requests.Load() != 1 {
		t.Fatalf("work continued after pause: %+v, %d calls", saved, requests.Load())
	}
}

func TestEnsureShortWorkflowChaptersCreatesOnlyMissingRows(t *testing.T) {
	s := ledgerTestServices(t)
	for _, statement := range []string{
		"CREATE TABLE short_novels (id BIGINT PRIMARY KEY)",
		`CREATE TABLE short_novel_chapters (
			id BIGINT AUTO_INCREMENT PRIMARY KEY,
			novel_id BIGINT NOT NULL,
			chapter_number INT NOT NULL,
			title VARCHAR(200) NOT NULL,
			brief TEXT,
			status VARCHAR(32) NOT NULL,
			updated_at DATETIME
		)`,
		"INSERT INTO short_novels (id) VALUES (1)",
		"INSERT INTO short_novel_chapters (novel_id, chapter_number, title, brief, status) VALUES (1, 1, 'existing', 'existing brief', 'COMPLETED')",
	} {
		if err := s.DB.Exec(statement).Error; err != nil {
			t.Fatal(err)
		}
	}
	h := &CompatHandler{services: s}
	if err := h.ensureShortWorkflowChapters(context.Background(), 1, 2, "初始看点"); err != nil {
		t.Fatalf("create chapters: %v", err)
	}
	if err := s.DB.Table("short_novel_chapters").Where("novel_id = ? AND chapter_number = ?", 1, 1).
		Update("title", "作者已编辑").Error; err != nil {
		t.Fatal(err)
	}
	if err := h.ensureShortWorkflowChapters(context.Background(), 1, 2, "更新看点"); err != nil {
		t.Fatalf("re-run chapter creation: %v", err)
	}
	var count int64
	if err := s.DB.Table("short_novel_chapters").Where("novel_id = ?", 1).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	var title string
	if err := s.DB.Table("short_novel_chapters").Select("title").Where("novel_id = ? AND chapter_number = ?", 1, 1).Scan(&title).Error; err != nil {
		t.Fatal(err)
	}
	if count != 2 || title != "作者已编辑" {
		t.Fatalf("re-run changed existing chapter data: count=%d title=%q", count, title)
	}
}

func TestEnsureVideoWorkflowEpisodesCreatesOnlyMissingRows(t *testing.T) {
	s := ledgerTestServices(t)
	for _, statement := range []string{
		"CREATE TABLE video_scripts (id BIGINT PRIMARY KEY)",
		`CREATE TABLE video_script_episodes (
			id BIGINT AUTO_INCREMENT PRIMARY KEY,
		script_id BIGINT NOT NULL,
		episode_number INT NOT NULL,
		title VARCHAR(200) NOT NULL,
		brief TEXT,
		status VARCHAR(32) NOT NULL,
		updated_at DATETIME
	)`,
		"INSERT INTO video_scripts (id) VALUES (1)",
		"INSERT INTO video_script_episodes (script_id, episode_number, title, brief, status) VALUES (1, 1, 'existing', 'existing brief', 'COMPLETED')",
	} {
		if err := s.DB.Exec(statement).Error; err != nil {
			t.Fatal(err)
		}
	}
	h := &CompatHandler{services: s}
	if err := h.ensureVideoWorkflowEpisodes(context.Background(), 1, 2, "初始看点"); err != nil {
		t.Fatalf("create episodes: %v", err)
	}
	if err := s.DB.Table("video_script_episodes").Where("script_id = ? AND episode_number = ?", 1, 1).
		Update("title", "作者已编辑").Error; err != nil {
		t.Fatal(err)
	}
	if err := h.ensureVideoWorkflowEpisodes(context.Background(), 1, 2, "更新看点"); err != nil {
		t.Fatalf("re-run episode creation: %v", err)
	}
	var count int64
	if err := s.DB.Table("video_script_episodes").Where("script_id = ?", 1).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	var title string
	if err := s.DB.Table("video_script_episodes").Select("title").Where("script_id = ? AND episode_number = ?", 1, 1).Scan(&title).Error; err != nil {
		t.Fatal(err)
	}
	if count != 2 || title != "作者已编辑" {
		t.Fatalf("re-run changed existing episode data: count=%d title=%q", count, title)
	}
}

func TestGeneratedOutlinePreservesConcurrentAuthorEdit(t *testing.T) {
	s := ledgerTestServices(t)
	if err := s.DB.Exec("ALTER TABLE novels ADD COLUMN outline TEXT, ADD COLUMN updated_at DATETIME").Error; err != nil {
		t.Fatal(err)
	}
	if err := s.DB.Exec(`CREATE TABLE novel_outlines (
		id BIGINT AUTO_INCREMENT PRIMARY KEY, novel_id BIGINT, title TEXT, genre TEXT, basic_idea TEXT,
		core_theme TEXT, main_characters TEXT, plot_structure LONGTEXT, world_setting TEXT, key_elements TEXT,
		conflict_types TEXT, target_word_count INT, target_chapter_count INT, status VARCHAR(32),
		feedback_history TEXT, revision_count INT, is_ai_generated BOOL, last_modified_by_ai TEXT,
		created_by BIGINT, created_at DATETIME(3), updated_at DATETIME(3), INDEX (novel_id)
	)`).Error; err != nil {
		t.Fatal(err)
	}
	s.Schema.MarkTableExists("novel_outlines")
	h := &CompatHandler{services: s}
	if _, err := s.Outline.UpdateByNovelID(1, map[string]any{"outline": "旧大纲"}); err != nil {
		t.Fatal(err)
	}
	source, err := h.readOutlineGenerationSource(s.DB, 1, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Outline.UpdateByNovelID(1, map[string]any{"outline": "作者新大纲"}); err != nil {
		t.Fatal(err)
	}
	tx := s.DB.WithContext(context.Background()).Begin()
	defer tx.Rollback()
	if _, err := h.saveGeneratedOutline(tx, 1, 1, source, nil, "过期的生成结果"); err == nil {
		t.Fatal("stale generation was accepted")
	}
	if err := tx.Rollback().Error; err != nil {
		t.Fatal(err)
	}
	outline, err := s.Outline.GetByNovelID(1)
	if err != nil || outline.PlotStructure != "作者新大纲" {
		t.Fatalf("concurrent edit was lost: %+v %v", outline, err)
	}
}
