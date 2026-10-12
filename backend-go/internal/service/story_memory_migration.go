package service

import (
	"encoding/json"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Existing rolling snapshots should not require paid re-extraction merely
// because version tracking was added. Only adopt a valid snapshot saved at or
// after its prose; older/unknown snapshots remain pending. Never replace jobs.
func (s *Services) adoptLegacyStoryMemory() error {
	if !s.Schema.TableExists("chapter_narrative_states") || !s.Schema.TableExists("chapters") {
		return nil
	}
	var novels []int64
	if err := s.DB.Table("chapter_narrative_states n").Distinct("n.novel_id").Joins("JOIN novels v ON v.id = n.novel_id").Joins("LEFT JOIN chapter_memory_jobs j ON j.novel_id = n.novel_id AND j.chapter_number = n.chapter_number").Where("j.id IS NULL").Pluck("n.novel_id", &novels).Error; err != nil {
		return err
	}
	for _, novelID := range novels {
		if err := s.DB.Transaction(func(tx *gorm.DB) error {
			if err := LockStoryNovel(tx, novelID); err != nil {
				return err
			}
			var rows []struct {
				ChapterNumber int
				Content       string
				StateJSON     string
				UpdatedAt     time.Time
			}
			if err := tx.Table("chapter_narrative_states n").Select("n.chapter_number, c.content, n.state_json, n.updated_at").Joins("JOIN chapters c ON c.novel_id = n.novel_id AND c.chapter_number = n.chapter_number").Joins("LEFT JOIN chapter_memory_jobs j ON j.novel_id = n.novel_id AND j.chapter_number = n.chapter_number").Where("n.novel_id = ? AND j.id IS NULL AND n.updated_at IS NOT NULL AND c.updated_at IS NOT NULL AND n.updated_at >= c.updated_at AND TRIM(COALESCE(c.content, '')) <> ''", novelID).Order("n.chapter_number ASC").Scan(&rows).Error; err != nil {
				return err
			}
			for _, row := range rows {
				var ledger struct {
					Protagonist struct {
						Name string `json:"name"`
					} `json:"protagonist"`
				}
				if json.Unmarshal([]byte(row.StateJSON), &ledger) != nil || strings.TrimSpace(ledger.Protagonist.Name) == "" {
					continue
				}
				hash := ContentHash(row.Content)
				archive := StoryMemoryArchive{NovelID: novelID, ChapterNumber: row.ChapterNumber, SourceHash: hash, StateJSON: row.StateJSON, CreatedAt: row.UpdatedAt}
				if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&archive).Error; err != nil {
					return err
				}
				job := ChapterMemoryJob{NovelID: novelID, ChapterNumber: row.ChapterNumber, SourceHash: hash, AcceptedHash: hash, SourceContent: row.Content, State: "ready", UpdatedAt: row.UpdatedAt}
				if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&job).Error; err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return err
		}
	}
	return nil
}
