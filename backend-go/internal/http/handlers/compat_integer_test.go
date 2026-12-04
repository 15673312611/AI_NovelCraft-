package handlers

import "testing"

func TestCompatIntegerHelpersAcceptMySQLInt32(t *testing.T) {
	for _, value := range []int32{0, 3, 66, 107, -1} {
		if got := pickCompatInt(value, 999); got != int(value) {
			t.Errorf("pickCompatInt(%v) = %d, want %d", value, got, value)
		}
		if got := pickCompatInt64(value, 999); got != int64(value) {
			t.Errorf("pickCompatInt64(%v) = %d, want %d", value, got, value)
		}
	}
}

func TestOutlineBatchUsesMySQLChapterBounds(t *testing.T) {
	s := ledgerTestServices(t)
	for _, query := range []string{
		`CREATE TABLE novel_volumes (id BIGINT PRIMARY KEY, novel_id BIGINT, volume_number INT, chapter_start INT, chapter_end INT, status VARCHAR(30))`,
		`CREATE TABLE volume_chapter_outlines (id BIGINT AUTO_INCREMENT PRIMARY KEY, novel_id BIGINT, volume_id BIGINT, chapter_in_volume INT, global_chapter_number INT, status VARCHAR(30))`,
		`ALTER TABLE chapters MODIFY chapter_number INT`,
		`INSERT INTO novel_volumes VALUES (5194, 1, 1, 1, 35, 'COMPLETED'), (5201, 1, 2, 36, 65, 'COMPLETED'), (5238, 1, 3, 66, 107, 'IN_PROGRESS')`,
		`INSERT INTO chapters (novel_id, chapter_number, content) VALUES (1, 65, '上一卷正文'), (1, 66, '')`,
	} {
		if err := s.DB.Exec(query).Error; err != nil {
			t.Fatal(err)
		}
	}
	h := &VolumeHandler{services: s}
	volume := map[string]any{}
	if err := s.DB.Raw(`SELECT * FROM novel_volumes WHERE id = ?`, 5238).Scan(&volume).Error; err != nil {
		t.Fatal(err)
	}
	assertBatch := func(wantStart, wantEnd, wantNext int) {
		t.Helper()
		start := pickCompatInt(volume["chapter_start"], 1)
		if start != 66 || h.totalChaptersInVolume(volume) != 42 {
			t.Fatalf("database bounds read as start=%d, total=%d; want 66, 42", start, h.totalChaptersInVolume(volume))
		}
		var next int
		if err := s.DB.Raw(`SELECT COALESCE(MIN(chapter_start), 0) FROM novel_volumes WHERE novel_id = ? AND id <> ? AND chapter_start > ?`, volume["novel_id"], volume["id"], start).Scan(&next).Error; err != nil {
			t.Fatal(err)
		}
		localStart := h.nextChapterInVolume(volume, false)
		localEnd := chapterOutlineBatchEnd(localStart, 5, h.totalChaptersInVolume(volume), next, start)
		if gotStart, gotEnd := start+localStart-1, start+localEnd-1; gotStart != wantStart || gotEnd != wantEnd || next != wantNext {
			t.Fatalf("batch=%d-%d, nextVolume=%d; want %d-%d, %d", gotStart, gotEnd, next, wantStart, wantEnd, wantNext)
		}
	}
	assertBatch(66, 70, 0)
	if err := s.DB.Exec(`INSERT INTO novel_volumes VALUES (5239, 1, 4, 108, 150, 'PLANNED')`).Error; err != nil {
		t.Fatal(err)
	}
	assertBatch(66, 70, 108)
	if err := s.DB.Exec(`INSERT INTO volume_chapter_outlines (novel_id, volume_id, chapter_in_volume, global_chapter_number, status) VALUES (1, 5238, 1, 66, 'PENDING')`).Error; err != nil {
		t.Fatal(err)
	}
	assertBatch(67, 71, 108)
	if err := s.DB.Exec(`INSERT INTO chapters (novel_id, chapter_number, content) VALUES (1, 70, '本卷已写正文')`).Error; err != nil {
		t.Fatal(err)
	}
	assertBatch(71, 75, 108)
}
