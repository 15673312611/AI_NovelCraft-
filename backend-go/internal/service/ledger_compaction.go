package service

import (
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Derived view only: never overwrites archives, chapter snapshots or prose.
// A valid prefix revision and policy hash tie it to exactly its source state.
type LedgerCompaction struct {
	ID             int64  `gorm:"primaryKey"`
	NovelID        int64  `gorm:"uniqueIndex:ledger_compaction_revision"`
	ThroughChapter int    `gorm:"uniqueIndex:ledger_compaction_revision"`
	Revision       string `gorm:"size:64;uniqueIndex:ledger_compaction_revision"`
	PolicyHash     string `gorm:"size:64;uniqueIndex:ledger_compaction_revision"`
	State          string `gorm:"size:20"`
	Attempt        int
	ViewJSON       string `gorm:"type:longtext"`
	UpdatedAt      time.Time
}

func (s *Services) LatestLedgerCompaction(novelID int64, before int, policyHash string) (*LedgerCompaction, error) {
	if !s.Schema.TableExists("ledger_compactions") {
		return nil, nil
	}
	var rows []LedgerCompaction
	if err := s.DB.Where("novel_id = ? AND through_chapter < ? AND policy_hash = ? AND state = ?", novelID, before, policyHash, "ready").Order("through_chapter DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		revision, err := StoryMemoryRevision(s.DB, novelID, row.ThroughChapter+1)
		if err != nil {
			return nil, err
		}
		if revision == row.Revision {
			return &row, nil
		}
	}
	return nil, nil
}

// Novel lock serializes claims with chapter edits. The short lease prevents two
// outline requests from paying for the same consolidation simultaneously.
func (s *Services) ClaimLedgerCompaction(novelID int64, through int, revision, policyHash string, leaseSeconds int) (*LedgerCompaction, error) {
	var result *LedgerCompaction
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		if err := LockStoryNovel(tx, novelID); err != nil {
			return err
		}
		current, err := StoryMemoryRevision(tx, novelID, through+1)
		if err != nil {
			return err
		}
		if current != revision {
			return fmt.Errorf("ledger changed before consolidation")
		}
		var rows []LedgerCompaction
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("novel_id = ? AND through_chapter = ? AND revision = ? AND policy_hash = ?", novelID, through, revision, policyHash).Limit(1).Find(&rows).Error; err != nil {
			return err
		}
		row := LedgerCompaction{NovelID: novelID, ThroughChapter: through, Revision: revision, PolicyHash: policyHash}
		if len(rows) > 0 {
			row = rows[0]
			if row.State == "ready" || row.State == "running" && time.Since(row.UpdatedAt) < time.Duration(leaseSeconds)*time.Second {
				return nil
			}
		}
		row.State = "running"
		row.Attempt++
		row.UpdatedAt = time.Now()
		if err := tx.Save(&row).Error; err != nil {
			return err
		}
		result = &row
		return nil
	})
	return result, err
}

func (s *Services) FinishLedgerCompaction(ticket LedgerCompaction, viewJSON string, cause error) error {
	if cause != nil {
		return s.DB.Model(&LedgerCompaction{}).Where("id = ? AND state = ? AND attempt = ?", ticket.ID, "running", ticket.Attempt).Updates(map[string]any{"state": "failed", "updated_at": time.Now()}).Error
	}
	return s.DB.Transaction(func(tx *gorm.DB) error {
		if err := LockStoryNovel(tx, ticket.NovelID); err != nil {
			return err
		}
		revision, err := StoryMemoryRevision(tx, ticket.NovelID, ticket.ThroughChapter+1)
		if err != nil {
			return err
		}
		if revision != ticket.Revision {
			return fmt.Errorf("ledger changed during consolidation")
		}
		result := tx.Model(&LedgerCompaction{}).Where("id = ? AND state = ? AND attempt = ?", ticket.ID, "running", ticket.Attempt).Updates(map[string]any{"state": "ready", "view_json": viewJSON, "updated_at": time.Now()})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return fmt.Errorf("consolidation lease was replaced")
		}
		// Each ready view contains flattened original IDs and is self-contained.
		// Older derived views can be rebuilt from archives; do not accumulate a
		// second history of cumulative snapshots in this optimization table.
		return tx.Where("novel_id = ? AND through_chapter <= ? AND id <> ? AND state <> ?", ticket.NovelID, ticket.ThroughChapter, ticket.ID, "running").Delete(&LedgerCompaction{}).Error
	})
}
