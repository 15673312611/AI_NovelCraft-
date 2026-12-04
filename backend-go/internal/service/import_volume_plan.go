package service

import (
	"fmt"
	"sort"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type ImportedVolumePlan struct {
	Volumes             []map[string]any
	TargetTotalChapters int
	PlannedVolumeCount  int
	NextChapterNumber   int
	ActiveVolumeID      int64
	ActiveVolumeNumber  int
}

// Import initialization is deliberately independent of destructive regeneration.
// Existing volume IDs, blueprints, chapter outlines and profiles survive retries.
func (s *ImportService) InitializeImportedVolumes(novelID, outlineID int64) (*ImportedVolumePlan, error) {
	result := &ImportedVolumePlan{Volumes: []map[string]any{}}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		novel := map[string]any{}
		if err := tx.Table("novels").Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", novelID).Take(&novel).Error; err != nil {
			return err
		}
		var chapters []struct {
			ChapterNumber int
			Content       string
			WordCount     int
		}
		if err := tx.Table("chapters").Select("chapter_number, content, COALESCE(word_count, 0) AS word_count").Where("novel_id = ? AND TRIM(COALESCE(content, '')) <> ''", novelID).Order("chapter_number ASC").Scan(&chapters).Error; err != nil {
			return err
		}
		lastWritten := 0
		for _, chapter := range chapters {
			if chapter.ChapterNumber > lastWritten {
				lastWritten = chapter.ChapterNumber
			}
		}
		total := pickInt(novel["target_total_chapters"], 0)
		if total <= 0 {
			total = lastWritten
		}
		if total < lastWritten {
			return fmt.Errorf("目标总章数为%d章，小于已导入的第%d章；请先调整总章数，已导入正文保留", total, lastWritten)
		}
		volumes := pickInt(novel["planned_volume_count"], 0)
		if volumes <= 0 {
			volumes = (total + 44) / 45
		}
		ranges, err := PlanNovelVolumes(total, volumes)
		if err != nil {
			return err
		}
		result.TargetTotalChapters = total
		result.PlannedVolumeCount = volumes
		result.NextChapterNumber = lastWritten + 1
		if !s.schema.TableExists("novel_volumes") {
			return fmt.Errorf("卷规划表尚未初始化，已导入正文保留")
		}
		if err := tx.Table("novel_volumes").Where("novel_id = ?", novelID).Order("volume_number ASC, id ASC").Find(&result.Volumes).Error; err != nil {
			return err
		}
		{
			averageWords := pickInt(novel["words_per_chapter"], 2200)
			if averageWords <= 0 {
				averageWords = 2200
			}
			for _, span := range ranges {
				if span.Start > result.NextChapterNumber {
					break
				}
				exists := false
				for _, existing := range result.Volumes {
					if pickInt(existing["volume_number"], 0) == span.Number {
						exists = true
						break
					}
				}
				if exists {
					continue
				}
				written, actualWords := 0, 0
				for _, chapter := range chapters {
					if chapter.ChapterNumber < span.Start || chapter.ChapterNumber > span.End {
						continue
					}
					written++
					words := chapter.WordCount
					if words <= 0 {
						words = countTextUnits(chapter.Content)
					}
					actualWords += words
				}
				status := "PLANNED"
				if written == span.End-span.Start+1 {
					status = "COMPLETED"
				} else if written > 0 {
					status = "IN_PROGRESS"
				} else if result.NextChapterNumber >= span.Start && result.NextChapterNumber <= span.End {
					status = "IN_PROGRESS"
				}
				now := time.Now()
				record := map[string]any{
					"novel_id": novelID, "title": fmt.Sprintf("第%d卷", span.Number), "volume_number": span.Number,
					"chapter_start": span.Start, "chapter_end": span.End, "content_outline": "",
					"estimated_word_count": (span.End - span.Start + 1) * averageWords, "actual_word_count": actualWords,
					"status": status, "is_ai_generated": false, "created_at": now, "updated_at": now,
				}
				if outlineID > 0 {
					record["outline_id"] = outlineID
				}
				if author := pickInt64(novel["created_by"], 0); author > 0 {
					record["created_by"] = author
				}
				for column := range record {
					if !s.schema.ColumnExists("novel_volumes", column) {
						delete(record, column)
					}
				}
				if err := tx.Table("novel_volumes").Create(record).Error; err != nil {
					return err
				}
				var id int64
				if err := tx.Raw("SELECT LAST_INSERT_ID()").Scan(&id).Error; err != nil {
					return err
				}
				record["id"] = id
				result.Volumes = append(result.Volumes, record)
			}
		}
		sort.Slice(result.Volumes, func(i, j int) bool {
			return pickInt(result.Volumes[i]["volume_number"], 0) < pickInt(result.Volumes[j]["volume_number"], 0)
		})
		for _, volume := range result.Volumes {
			result.ActiveVolumeID = pickInt64(volume["id"], 0)
			result.ActiveVolumeNumber = pickInt(volume["volume_number"], 1)
			if result.NextChapterNumber <= pickInt(volume["chapter_end"], 0) {
				break
			}
		}
		if s.schema.ColumnExists("novels", "creation_stage") && asString(novel["creation_stage"]) != "WRITING_COMPLETED" {
			stage := "VOLUMES_GENERATED"
			if lastWritten > 0 {
				stage = "WRITING_IN_PROGRESS"
			}
			if err := tx.Table("novels").Where("id = ?", novelID).Update("creation_stage", stage).Error; err != nil {
				return err
			}
		}
		return nil
	})
	return result, err
}
