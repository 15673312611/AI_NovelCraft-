package service

import (
	"errors"
	"time"

	"gorm.io/gorm"
)

// Called under the novel lock before invalidation. Keep the original archive
// and extraction hash as provenance; accepted_hash records the edited version.
// Manual saves keep valid memory regardless of how much prose changed; they
// never promote a failed, running or missing checkpoint to ready.
func reuseEditorialStoryMemory(tx *gorm.DB, novelID int64, number int, previous, current string) (bool, error) {
	var job ChapterMemoryJob
	if err := tx.Where("novel_id = ? AND chapter_number = ?", novelID, number).Take(&job).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, nil
		}
		return false, err
	}
	accepted := job.AcceptedHash
	if accepted == "" {
		accepted = job.SourceHash
	}
	if job.State != "ready" || accepted != ContentHash(previous) {
		return false, nil
	}
	checkpoint := job
	if job.LegacyThrough > 0 && job.LegacyThrough != number {
		checkpoint = ChapterMemoryJob{}
		if err := tx.Where("novel_id = ? AND chapter_number = ?", novelID, job.LegacyThrough).Take(&checkpoint).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return false, nil
			}
			return false, err
		}
	}
	var count int64
	if err := tx.Model(&StoryMemoryArchive{}).Where("novel_id = ? AND chapter_number = ? AND source_hash = ?", novelID, checkpoint.ChapterNumber, checkpoint.SourceHash).Where(usableStoryLedgerSQL("state_json") + " = 1").Count(&count).Error; err != nil {
		return false, err
	}
	if count == 0 || checkpoint.State != "ready" {
		return false, nil
	}
	if err := tx.Table("chapter_narrative_states").Where("novel_id = ? AND chapter_number = ?", novelID, checkpoint.ChapterNumber).Where(usableStoryLedgerSQL("state_json") + " = 1").Count(&count).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, nil
		}
		return false, err
	}
	if count == 0 {
		return false, nil
	}
	baseline := job.SourceContent
	if baseline == "" {
		baseline = previous
	}
	return true, tx.Model(&job).Updates(map[string]any{"accepted_hash": ContentHash(current), "source_content": baseline, "updated_at": time.Now()}).Error
}
