package handlers

import (
	"context"
	"strings"
	"testing"

	"novel-backend-go/internal/service"
	"novel-backend-go/internal/store"
)

func nextVolumeHandoffTestServices(t *testing.T) *service.Services {
	t.Helper()
	s := ledgerTestServices(t)
	for _, query := range []string{
		`ALTER TABLE novels ADD COLUMN creation_stage VARCHAR(40)`,
		`ALTER TABLE novels ADD COLUMN updated_at DATETIME(3)`,
		`CREATE TABLE novel_volumes (id BIGINT AUTO_INCREMENT PRIMARY KEY, novel_id BIGINT, outline_id BIGINT NULL, volume_number INT, title TEXT, theme TEXT, description TEXT, content_outline TEXT, chapter_start INT, chapter_end INT, status VARCHAR(30), estimated_word_count INT, actual_word_count INT, key_events TEXT, character_development TEXT, plot_threads TEXT, is_ai_generated TINYINT, last_modified_by_ai VARCHAR(40), created_by BIGINT, created_at DATETIME(3), updated_at DATETIME(3))`,
		`CREATE TABLE volume_chapter_outlines (id BIGINT AUTO_INCREMENT PRIMARY KEY, novel_id BIGINT, volume_id BIGINT, global_chapter_number INT, status VARCHAR(30), updated_at DATETIME(3))`,
		`INSERT INTO novel_volumes (id, novel_id, volume_number, title, content_outline, chapter_start, chapter_end, status) VALUES (10, 1, 1, '第一卷', '原定高潮', 1, 100, 'IN_PROGRESS')`,
		`INSERT INTO volume_chapter_outlines (novel_id, volume_id, global_chapter_number, status) VALUES (1, 10, 40, 'PENDING'), (1, 10, 41, 'PENDING')`,
		`INSERT INTO chapters (novel_id, chapter_number, title, content) VALUES (1, 40, '实际交接', '已经解决旧冲突。')`,
	} {
		if err := s.DB.Exec(query).Error; err != nil {
			t.Fatal(err)
		}
	}
	s.Schema = store.NewSchemaInspector(s.DB)
	s.EnsureFoundationAssetsSchema()
	return s
}

func TestNextVolumeHandoffRollsBackClosingAndSupportsRetry(t *testing.T) {
	s := nextVolumeHandoffTestServices(t)
	h := &CompatHandler{services: s}
	novel := map[string]any{"id": int64(1), "target_total_chapters": 200, "planned_volume_count": 2}
	payload := map[string]any{"forceCloseVolumeId": int64(10)}
	planContext, err := h.prepareNextVolumeBlueprintContext(novel, nil, payload)
	if err != nil || planContext.nextChapterStart != 41 {
		t.Fatalf("prepare handoff: %+v, %v", planContext, err)
	}
	if err := s.DB.Exec(`CREATE TRIGGER reject_next_volume BEFORE INSERT ON novel_volumes FOR EACH ROW SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'injected next-volume insert failure'`).Error; err != nil {
		t.Fatal(err)
	}
	plan := map[string]any{"title": "第二卷", "contentOutline": "作者确认并手动修改的蓝图"}
	if _, err := h.saveNextVolumeBlueprint(context.Background(), 1, 1, 0, novel, planContext, plan, payload); err == nil {
		t.Fatal("expected injected insert failure")
	}
	var original struct {
		ChapterEnd int
		Status     string
	}
	if err := s.DB.Table("novel_volumes").Select("chapter_end, status").Where("id = 10").Scan(&original).Error; err != nil || original.ChapterEnd != 100 || original.Status != "IN_PROGRESS" {
		t.Fatalf("failed save closed the source: %+v, %v", original, err)
	}
	var status string
	_ = s.DB.Table("volume_chapter_outlines").Select("status").Where("global_chapter_number = 41").Scan(&status).Error
	if status != "PENDING" {
		t.Fatal("failed save abandoned future outlines")
	}
	if err := s.DB.Exec(`DROP TRIGGER reject_next_volume`).Error; err != nil {
		t.Fatal(err)
	}
	saved, err := h.saveNextVolumeBlueprint(context.Background(), 1, 1, 0, novel, planContext, plan, payload)
	if err != nil || len(saved) != 1 || pickCompatInt(saved[0]["chapter_start"], 0) != 41 || asString(saved[0]["content_outline"]) != asString(plan["contentOutline"]) {
		t.Fatalf("retry did not preserve handoff and edited blueprint: %+v, %v", saved, err)
	}
	_ = s.DB.Table("novel_volumes").Select("chapter_end, status").Where("id = 10").Scan(&original).Error
	_ = s.DB.Table("volume_chapter_outlines").Select("status").Where("global_chapter_number = 41").Scan(&status).Error
	if original.ChapterEnd != 40 || original.Status != "COMPLETED" || status != "ABANDONED" {
		t.Fatalf("successful save did not close source and abandon future plans: %+v, %s", original, status)
	}
	var originalBlueprint string
	_ = s.DB.Table("novel_volumes").Select("content_outline").Where("id = 10").Scan(&originalBlueprint).Error
	if originalBlueprint != "原定高潮" {
		t.Fatal("closing a volume rewrote the author's stored blueprint")
	}
	messages := h.buildNextVolumeBlueprintMessages(novel, nil, []map[string]any{
		{"id": int64(10), "volume_number": 1, "chapter_start": 1, "chapter_end": 40, "content_outline": originalBlueprint},
		saved[0],
	}, nil, 3, pickCompatInt(saved[0]["chapter_end"], 0)+1, 30)
	if strings.Contains(messages[1].Content, originalBlueprint) || !strings.Contains(messages[1].Content, "已经解决旧冲突。") {
		t.Fatal("later planning must inherit actual historical progress instead of abandoned blueprint events")
	}
	again, err := h.saveNextVolumeBlueprint(context.Background(), 1, 1, 0, novel, planContext, plan, payload)
	if err != nil || len(again) != 1 || pickCompatInt64(again[0]["id"], 0) != pickCompatInt64(saved[0]["id"], 0) {
		t.Fatalf("repeated confirmation did not reuse successor: %+v, %v", again, err)
	}
}

func TestNextVolumePreviewRejectsChangedProseAndKeepsSourceOpen(t *testing.T) {
	s := nextVolumeHandoffTestServices(t)
	h := &CompatHandler{services: s}
	novel := map[string]any{"id": int64(1), "target_total_chapters": 200}
	for _, change := range []string{
		`UPDATE chapters SET content = '旧冲突并未解决，人物状态已变化。' WHERE novel_id = 1 AND chapter_number = 40`,
		`INSERT INTO chapters (novel_id, chapter_number, content) VALUES (1, 41, '交接进度又向前推进了一章。')`,
	} {
		planContext, err := h.prepareNextVolumeBlueprintContext(novel, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		// A no-op autosave must keep a valid preview usable.
		if err := s.DB.Exec(`UPDATE chapters SET updated_at = NOW() WHERE novel_id = 1`).Error; err != nil {
			t.Fatal(err)
		}
		if err := h.validateNextVolumeSource(s.DB, 1, planContext.sourceRevision); err != nil {
			t.Fatal(err)
		}
		if err := s.DB.Exec(change).Error; err != nil {
			t.Fatal(err)
		}
		_, err = h.saveNextVolumeBlueprint(context.Background(), 1, 1, 0, novel, planContext, map[string]any{"contentOutline": "过期蓝图"}, map[string]any{"forceCloseVolumeId": int64(10)})
		if err == nil || !strings.Contains(err.Error(), "交接进度已过期") {
			t.Fatalf("changed prose accepted stale preview: %v", err)
		}
		var openCount int64
		_ = s.DB.Table("novel_volumes").Where("novel_id = 1 AND status = 'IN_PROGRESS' AND chapter_end = 100").Count(&openCount).Error
		if openCount != 1 {
			t.Fatal("rejecting a stale preview modified the source volume")
		}
	}
}
