package handlers

import "testing"

func TestAgenticChapterOutlineUsesCurrentVolumeAndSkipsAbandoned(t *testing.T) {
	services := ledgerTestServices(t)
	for _, ddl := range []string{
		`CREATE TABLE novel_volumes (id BIGINT PRIMARY KEY, novel_id BIGINT, volume_number INT, title TEXT, chapter_start INT, chapter_end INT)`,
		`CREATE TABLE volume_chapter_outlines (id BIGINT PRIMARY KEY, novel_id BIGINT, volume_id BIGINT, global_chapter_number INT, chapter_in_volume INT, direction TEXT, key_plot_points TEXT, status VARCHAR(30))`,
		`INSERT INTO novel_volumes (id, novel_id, volume_number, title, chapter_start, chapter_end) VALUES (10, 1, 1, '旧卷', 1, 43), (20, 1, 2, '当前卷', 44, 60)`,
		`INSERT INTO volume_chapter_outlines (id, novel_id, volume_id, global_chapter_number, chapter_in_volume, direction, status) VALUES (100, 1, 10, 44, 44, '', 'ABANDONED'), (200, 1, 20, 44, 1, '当前卷第1章细纲', 'PENDING')`,
	} {
		if err := services.DB.Exec(ddl).Error; err != nil {
			t.Fatal(err)
		}
	}

	h := &CompatHandler{services: services}
	row := h.agenticChapterOutlineRow(1, 44)
	if got := pickCompatInt64(firstNonNil(row, "id"), 0); got != 200 {
		t.Fatalf("selected outline id = %d, want current-volume outline 200", got)
	}
	if got := firstPayloadText(row, "direction"); got != "当前卷第1章细纲" {
		t.Fatalf("selected outline direction = %q", got)
	}
}
