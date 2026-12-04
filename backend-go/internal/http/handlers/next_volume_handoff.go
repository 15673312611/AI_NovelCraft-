package handlers

import (
	"encoding/json"
	"errors"

	"gorm.io/gorm"
	"novel-backend-go/internal/service"
)

var errNextVolumeSourceChanged = errors.New("正文或卷规划已变化，当前蓝图的交接进度已过期；请保留草稿并重新生成下一卷蓝图")

// Hash saved prose and volume boundaries, rather than updated_at: autosave of
// identical content must not invalidate a preview. Include all written chapters
// so extending the handoff or editing an earlier fact is detected as well.
func (h *CompatHandler) nextVolumeSourceRevision(db *gorm.DB, novelID int64) (string, error) {
	var volumes []struct {
		ID             int64
		VolumeNumber   int
		ChapterStart   int
		ChapterEnd     int
		ContentOutline string
	}
	if err := db.Table("novel_volumes").Select("id, volume_number, chapter_start, chapter_end, content_outline").Where("novel_id = ?", novelID).Order("id ASC").Scan(&volumes).Error; err != nil {
		return "", err
	}
	var chapters []struct {
		ID            int64
		ChapterNumber int
		ContentHash   string
	}
	if h.services.Schema.TableExists("chapters") {
		if err := db.Table("chapters").Select("id, chapter_number, SHA2(content, 256) AS content_hash").Where("novel_id = ? AND CHAR_LENGTH(TRIM(COALESCE(content, ''))) > 0", novelID).Order("chapter_number ASC, id ASC").Scan(&chapters).Error; err != nil {
			return "", err
		}
	}
	raw, err := json.Marshal(struct {
		Volumes  any
		Chapters any
	}{volumes, chapters})
	if err != nil {
		return "", err
	}
	return service.ContentHash(string(raw)), nil
}

func (h *CompatHandler) validateNextVolumeSource(db *gorm.DB, novelID int64, expected string) error {
	if expected == "" { // Compatibility for callers predating preview revisions.
		return nil
	}
	actual, err := h.nextVolumeSourceRevision(db, novelID)
	if err != nil {
		return err
	}
	if actual != expected {
		return errNextVolumeSourceChanged
	}
	return nil
}
