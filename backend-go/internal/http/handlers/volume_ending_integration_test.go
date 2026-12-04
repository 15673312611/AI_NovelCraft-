package handlers

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	drivermysql "github.com/go-sql-driver/mysql"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"novel-backend-go/internal/config"
	"novel-backend-go/internal/model"
	"novel-backend-go/internal/service"
	"novel-backend-go/internal/store"
)

func TestVolumeEndingPersistenceIntegration(t *testing.T) {
	if os.Getenv("VOLUME_ENDING_INTEGRATION") != "1" {
		t.Skip("set VOLUME_ENDING_INTEGRATION=1 for isolated MySQL test")
	}
	cwd, _ := os.Getwd()
	if err := os.Chdir(filepath.Join(cwd, "..", "..", "..")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(cwd) })
	t.Setenv("JWT_SECRET", "isolated-volume-ending-test-secret")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal("cannot read database configuration")
	}
	dsn, err := drivermysql.ParseDSN(cfg.Database.DSN)
	if err != nil {
		t.Fatal("invalid database configuration")
	}
	dsn.DBName = ""
	admin, err := gorm.Open(mysql.Open(dsn.FormatDSN()), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal("cannot connect to local MySQL")
	}
	name := fmt.Sprintf("volume_ending_test_%d", time.Now().UnixNano())
	if err := admin.Exec("CREATE DATABASE `" + name + "` CHARACTER SET utf8mb4").Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = admin.Exec("DROP DATABASE `" + name + "`").Error
		sqlDB, _ := admin.DB()
		_ = sqlDB.Close()
	})
	dsn.DBName = name
	db, err := gorm.Open(mysql.Open(dsn.FormatDSN()), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sqlDB, _ := db.DB(); _ = sqlDB.Close() })
	exec := func(query string) {
		t.Helper()
		if err := db.Exec(query).Error; err != nil {
			t.Fatal(err)
		}
	}
	exec(`CREATE TABLE novel_volumes (id BIGINT PRIMARY KEY, novel_id BIGINT, volume_number INT, title TEXT, theme TEXT, content_outline TEXT, chapter_start INT, chapter_end INT, updated_at DATETIME(3))`)
	exec(`CREATE TABLE volume_chapter_outlines (id BIGINT AUTO_INCREMENT PRIMARY KEY, novel_id BIGINT, volume_id BIGINT, volume_number INT, chapter_in_volume INT, global_chapter_number INT, direction TEXT, key_plot_points TEXT, emotional_tone TEXT, foreshadow_action TEXT, foreshadow_detail TEXT, subplot TEXT, antagonism TEXT, status VARCHAR(30), created_at DATETIME(3), updated_at DATETIME(3), UNIQUE KEY novel_chapter (novel_id, global_chapter_number))`)
	exec(`INSERT INTO novel_volumes VALUES (1, 1, 3, '第三卷', '', '', 166, 245, NOW())`)
	s := &service.Services{DB: db, Schema: store.NewSchemaInspector(db)}
	h := &VolumeHandler{services: s}
	volume := map[string]any{"id": 1, "novel_id": 1, "volume_number": 3, "chapter_start": 166, "chapter_end": 255}
	promptVolume := map[string]any{"id": 1, "novel_id": 1, "volume_number": 3, "chapter_start": 166, "chapter_end": 245}
	novel := map[string]any{"id": 1, "target_total_chapters": 245, "planned_volume_count": 3}
	for _, final := range []bool{false, true} {
		start, end := 226, 235
		if final {
			start, end = 236, 245
		}
		prompt := h.volumeOutlineParametersMessage(novel, promptVolume, map[string]any{"plot_structure": "全书大纲"}, "", "", "", "", start-165, end-165, start, end)
		if strings.Contains(prompt, "接力棒") == final || strings.Contains(prompt, "最后一批章纲") != final {
			t.Fatalf("final batch %v has conflicting pacing instructions: %s", final, prompt)
		}
	}
	outline := func(chapter int) map[string]any {
		return map[string]any{"chapterInVolume": chapter, "direction": fmt.Sprintf("第%d章收尾剧情", chapter)}
	}
	assertEnd := func(want int) {
		t.Helper()
		var end int
		if err := db.Raw("SELECT chapter_end FROM novel_volumes WHERE id = 1").Scan(&end).Error; err != nil || end != want {
			t.Fatalf("saved end = %d, want %d (error %v)", end, want, err)
		}
	}

	// A partial AI response extends only through chapters that were saved.
	saved, err := h.persistGeneratedOutlineBatch(volume, []map[string]any{outline(81), outline(82)}, 246, 255)
	if err != nil || len(saved) != 2 {
		t.Fatalf("append failed: %v; rows %d", err, len(saved))
	}
	assertEnd(247)
	if pickCompatInt(volume["chapter_end"], 0) != 247 {
		t.Fatal("returned volume must reflect the saved endpoint")
	}

	// Existing final outlines can still be regenerated in place.
	savedAgain, err := h.persistGeneratedOutlineBatch(volume, []map[string]any{outline(81)}, 246, 246)
	if err != nil || len(savedAgain) != 1 || savedAgain[0]["id"] != saved[0]["id"] {
		t.Fatalf("regeneration did not retain outline identity: %v", err)
	}
	assertEnd(247)

	// Force the second insert to fail, and verify the first insert rolls back too.
	exec(`INSERT INTO volume_chapter_outlines (novel_id, volume_id, global_chapter_number) VALUES (1, 99, 249)`)
	if _, err := h.persistGeneratedOutlineBatch(volume, []map[string]any{outline(83), outline(84)}, 248, 249); err == nil {
		t.Fatal("expected conflicting chapter to fail")
	}
	assertEnd(247)
	var count int64
	if err := db.Table("volume_chapter_outlines").Where("volume_id = 1 AND global_chapter_number = 248").Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("failed batch left a partial insert: %d, %v", count, err)
	}
	if _, err := h.persistGeneratedOutlineBatch(volume, nil, 248, 255); err == nil {
		t.Fatal("empty generation must fail without extending the volume")
	}
	assertEnd(247)

	// A user may create a fourth volume despite the original three-volume plan.
	compat := &CompatHandler{services: s}
	plan, err := compat.prepareNextVolumeBlueprintContext(map[string]any{"id": 1, "target_total_chapters": 245, "planned_volume_count": 3}, nil, nil)
	if err != nil || plan.nextVolumeNumber != 4 || plan.nextChapterStart != 248 || plan.chaptersPerVolume <= 0 {
		t.Fatalf("original plan still blocks a fourth volume: %#v, %v", plan, err)
	}

	// Once that successor exists, appending to the earlier volume must not overlap it.
	exec(`INSERT INTO novel_volumes VALUES (2, 1, 4, '第四卷', '', '', 248, 260, NOW())`)
	if _, err := h.persistGeneratedOutlineBatch(volume, []map[string]any{outline(83)}, 248, 248); err == nil {
		t.Fatal("append must not overlap an existing successor")
	}
	if _, err := service.NewVolumeService(db, s.Schema).CreateChapterOutline(map[string]any{
		"novelId": 1, "volumeId": 1, "globalChapterNumber": 248, "direction": "不能落入下一卷的章纲",
	}); err == nil {
		t.Fatal("manual outline creation must not overlap an existing successor")
	}
	assertEnd(247)

	t.Run("early volume ending preserves chapter numbering", func(t *testing.T) {
		exec(`ALTER TABLE novel_volumes ADD COLUMN status VARCHAR(30)`)
		exec(`CREATE TABLE chapters (id BIGINT AUTO_INCREMENT PRIMARY KEY, novel_id BIGINT, chapter_number INT, content TEXT)`)
		s.Schema = store.NewSchemaInspector(db)
		exec(`INSERT INTO novel_volumes (id, novel_id, volume_number, title, chapter_start, chapter_end, status) VALUES (3, 2, 2, '第二卷', 81, 85, 'IN_PROGRESS')`)
		for global := 81; global <= 85; global++ {
			exec(fmt.Sprintf(`INSERT INTO volume_chapter_outlines (novel_id, volume_id, volume_number, chapter_in_volume, global_chapter_number, direction, status) VALUES (2, 3, 2, %d, %d, '保留的细纲', 'PENDING')`, global, global))
		}
		// Abandoned plans and whitespace-only drafts do not advance the batch.
		exec(`INSERT INTO volume_chapter_outlines (novel_id, volume_id, chapter_in_volume, global_chapter_number, status) VALUES (2, 3, 100, 180, 'ABANDONED')`)
		exec(`INSERT INTO chapters (novel_id, chapter_number, content) VALUES (2, 85, '已写正文'), (2, 86, '   '), (2, 200, '其他卷正文')`)
		current := map[string]any{"id": 3, "novel_id": 2, "volume_number": 2, "chapter_start": 81, "chapter_end": 85}
		if got := h.nextChapterInVolume(current, false); got != 6 {
			t.Fatalf("next local chapter = %d, want 6 (global 86, not 166)", got)
		}
		volumeService := service.NewVolumeService(db, s.Schema)
		for _, summary := range []bool{true, false} {
			rows, err := volumeService.GetChapterOutlines(3, 2, summary)
			if err != nil || len(rows) != 5 || rows[0].ChapterInVolume != 1 || rows[4].ChapterInVolume != 5 {
				t.Fatalf("normalized outline list: %+v, %v", rows, err)
			}
		}
		response, err := volumeService.GetChapterOutlineByNovelChapter(2, 81)
		if err != nil || response["hasOutline"] != true {
			t.Fatalf("single outline read: %+v, %v", response, err)
		}
		if outline := response["outline"].(model.VolumeChapterOutlineDetail); outline.ChapterInVolume != 1 {
			t.Fatalf("single outline local number = %d, want 1", outline.ChapterInVolume)
		}
		var existingID int64
		_ = db.Raw(`SELECT id FROM volume_chapter_outlines WHERE volume_id = 3 AND global_chapter_number = 85`).Scan(&existingID).Error
		saved, err := h.persistGeneratedOutlineBatch(current, []map[string]any{{"chapterInVolume": 5, "direction": "更新后的细纲"}}, 85, 85)
		if err != nil || len(saved) != 1 || pickCompatInt64(saved[0]["id"], 0) != existingID {
			t.Fatalf("legacy outline must regenerate in place: %+v, %v", saved, err)
		}
		// Creation must derive the local number even when a client sends 86.
		created, err := volumeService.CreateChapterOutline(map[string]any{"novelId": 2, "volumeId": 3, "globalChapterNumber": 86, "chapterInVolume": 86, "direction": "下一章"})
		if err != nil || created.ChapterInVolume != 6 {
			t.Fatalf("manual outline local number: %+v, %v", created, err)
		}
		batch := make([]map[string]any, 0, 5)
		for civ := 6; civ <= 10; civ++ {
			batch = append(batch, map[string]any{"chapterInVolume": civ, "direction": fmt.Sprintf("第%d章后续细纲", civ+80)})
		}
		saved, err = h.persistGeneratedOutlineBatch(current, batch, 86, 90)
		if err != nil || len(saved) != 5 || pickCompatInt(saved[0]["global_chapter_number"], 0) != 86 || pickCompatInt(saved[4]["global_chapter_number"], 0) != 90 {
			t.Fatalf("next batch must persist as global 86-90: %+v, %v", saved, err)
		}
		if err := compat.forceCloseVolumeBeforeNextGeneration(2, 3); err != nil {
			t.Fatal(err)
		}
		current["status"] = "COMPLETED"
		if response, err := volumeService.GetChapterOutlineByNovelChapter(2, 86); err != nil || response["hasOutline"] != false {
			t.Fatalf("abandoned outline was returned for writing: %+v, %v", response, err)
		}
		rows, err := volumeService.GetChapterOutlines(3, 2, true)
		if err != nil || len(rows) != 5 || h.nextChapterInVolume(current, false) != 6 {
			t.Fatalf("ending retained abandoned coverage: %+v, %v", rows, err)
		}
		// A generation that started before closing must fail at persistence.
		if _, err := h.persistGeneratedOutlineBatch(current, []map[string]any{{"chapterInVolume": 6, "direction": "迟到的结果"}}, 86, 86); err == nil {
			t.Fatal("late generation reopened a completed volume")
		}
		var end int
		_ = db.Raw(`SELECT chapter_end FROM novel_volumes WHERE id = 3`).Scan(&end).Error
		if end != 85 {
			t.Fatalf("completed volume end = %d, want 85", end)
		}
		exec(`ALTER TABLE novel_volumes ADD COLUMN outline_id BIGINT NULL`)
		exec(`ALTER TABLE novel_volumes ADD COLUMN description TEXT NULL`)
		exec(`ALTER TABLE novel_volumes ADD COLUMN key_events TEXT NULL`)
		exec(`ALTER TABLE novel_volumes ADD COLUMN character_development TEXT NULL`)
		exec(`ALTER TABLE novel_volumes ADD COLUMN plot_threads TEXT NULL`)
		exec(`ALTER TABLE novel_volumes ADD COLUMN is_ai_generated TINYINT NULL`)
		exec(`ALTER TABLE novel_volumes ADD COLUMN last_modified_by_ai VARCHAR(40) NULL`)
		s.Schema = store.NewSchemaInspector(db)
		currentRow := map[string]any{}
		if err := db.Raw(`SELECT * FROM novel_volumes WHERE id = 3`).Scan(&currentRow).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Transaction(func(tx *gorm.DB) error {
			_, err := compat.replaceConfirmedOutlineVolume(tx, 1, 2, 0, currentRow, map[string]any{"contentOutline": "重新整理后的卷纲"})
			return err
		}); err != nil {
			t.Fatalf("regenerate volume blueprint: %v", err)
		}
		var preservedWrittenOutline int64
		_ = db.Raw(`SELECT id FROM volume_chapter_outlines WHERE volume_id = 3 AND global_chapter_number = 85`).Scan(&preservedWrittenOutline).Error
		if preservedWrittenOutline == 0 {
			t.Fatal("regenerating the volume blueprint deleted its written chapter outline")
		}
		var removedFutureCount int64
		_ = db.Table("volume_chapter_outlines").Where("volume_id = 3 AND global_chapter_number > 85").Count(&removedFutureCount).Error
		if removedFutureCount != 0 {
			t.Fatal("regenerating the volume blueprint retained unstarted future outlines")
		}
		// Read compatibility must not rewrite historical rows in the database.
		var legacyLocal int
		_ = db.Raw(`SELECT chapter_in_volume FROM volume_chapter_outlines WHERE volume_id = 3 AND global_chapter_number = 81`).Scan(&legacyLocal).Error
		if legacyLocal != 81 {
			t.Fatal("reading outlines changed stored history")
		}
	})
	t.Run("deleting a chapter outline releases only its derived reservation", func(t *testing.T) {
		if err := db.Exec(`CREATE TABLE novels (id BIGINT PRIMARY KEY)`).Error; err != nil {
			t.Fatal(err)
		}
		exec(`INSERT INTO novels VALUES (1)`)
		if err := s.EnsureInspirationSchema(); err != nil {
			t.Fatal(err)
		}
		exec(`INSERT INTO novel_volumes (id, novel_id, volume_number, title, chapter_start, chapter_end, status) VALUES (10, 1, 1, '第一卷', 1, 3, 'IN_PROGRESS')`)
		exec(`INSERT INTO volume_chapter_outlines (id, novel_id, volume_id, volume_number, chapter_in_volume, global_chapter_number, direction, status) VALUES (30, 1, 10, 1, 2, 2, '用灵感推进', 'PENDING')`)
		if err := s.MutateInspiration(1, func(_ *gorm.DB, state *service.InspirationState) error {
			state.Entries = []service.InspirationEntry{{ID: 1, Stage: "POOL", Status: "ACTIVE", Expectation: "谁寄了信？"}}
			state.Plans = []service.InspirationPlan{{ID: 1, ChapterNumber: 2, Action: "REVEAL", Detail: "揭示来信者", OutlineHash: service.ContentHash("用灵感推进")}}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		volumeService := service.NewVolumeService(db, s.Schema)
		if err := db.Table("chapters").Create(map[string]any{"id": 30, "novel_id": 1, "chapter_number": 2, "content": "已有正文"}).Error; err != nil {
			t.Fatal(err)
		}
		if err := volumeService.DeleteChapterOutline(30); err == nil || !strings.Contains(err.Error(), "已有正文") {
			t.Fatalf("written chapter outline should be protected: %v", err)
		}
		var retained int64
		_ = db.Table("volume_chapter_outlines").Where("id = 30").Count(&retained).Error
		if retained != 1 {
			t.Fatal("rejected deletion removed the outline")
		}
		if err := db.Table("chapters").Where("id = 30").Update("content", "   ").Error; err != nil {
			t.Fatal(err)
		}
		if err := volumeService.DeleteChapterOutline(30); err != nil {
			t.Fatal(err)
		}
		var count int64
		_ = db.Table("volume_chapter_outlines").Where("id = 30").Count(&count).Error
		if count != 0 {
			t.Fatal("outline row remains after delete")
		}
		state, err := s.InspirationState(1)
		if err != nil || len(state.Plans) != 0 || state.Entries[0].Status != "UNUSED" {
			t.Fatalf("deleted outline kept a stale inspiration reservation: %+v, %v", state, err)
		}
		if err := db.Table("chapters").Where("id = 30").Update("content", "正文不得删除").Error; err != nil {
			t.Fatal(err)
		}
		var prose string
		_ = db.Table("chapters").Select("content").Where("id = 30").Scan(&prose).Error
		if prose != "正文不得删除" {
			t.Fatal("deleting outline modified chapter prose")
		}
	})
}
