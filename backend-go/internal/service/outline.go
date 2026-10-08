package service

import (
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"

	"novel-backend-go/internal/model"
	"novel-backend-go/internal/store"
)

type OutlineService struct {
	db     *gorm.DB
	schema *store.SchemaInspector
}

func NewOutlineService(db *gorm.DB, schema *store.SchemaInspector) *OutlineService {
	return &OutlineService{db: db, schema: schema}
}

func (s *OutlineService) GetByNovelID(novelID int64) (*model.NovelOutlineDetail, error) {
	if !s.schema.TableExists("novel_outlines") {
		return nil, gorm.ErrRecordNotFound
	}
	coreSettingsSelect := "'' AS core_settings"
	if s.schema.ColumnExists("novel_outlines", "core_settings") {
		coreSettingsSelect = "COALESCE(core_settings, '') AS core_settings"
	}
	var outline model.NovelOutlineDetail
	err := s.db.Raw(`
		SELECT
			id, novel_id, COALESCE(title, '') AS title, COALESCE(genre, '') AS genre,
			COALESCE(basic_idea, '') AS basic_idea, COALESCE(core_theme, '') AS core_theme,
			COALESCE(main_characters, '') AS main_characters, COALESCE(plot_structure, '') AS plot_structure,
			`+coreSettingsSelect+`,
			COALESCE(world_setting, '') AS world_setting, COALESCE(key_elements, '') AS key_elements,
			COALESCE(conflict_types, '') AS conflict_types, COALESCE(target_word_count, 0) AS target_word_count,
			COALESCE(target_chapter_count, 0) AS target_chapter_count, COALESCE(status, '') AS status,
			COALESCE(feedback_history, '') AS feedback_history, COALESCE(revision_count, 0) AS revision_count,
			COALESCE(is_ai_generated, 0) AS is_ai_generated, COALESCE(last_modified_by_ai, '') AS last_modified_by_ai,
			COALESCE(created_by, 0) AS created_by, created_at, updated_at
		FROM novel_outlines
		WHERE novel_id = ?
		ORDER BY CASE WHEN status = 'CONFIRMED' THEN 0 ELSE 1 END, updated_at DESC, id DESC
		LIMIT 1
	`, novelID).Scan(&outline).Error
	if err != nil {
		return nil, err
	}
	if outline.ID == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	return &outline, nil
}

func (s *OutlineService) UpdateByNovelID(novelID int64, payload map[string]any) (*model.NovelOutlineDetail, error) {
	outlineText := strings.TrimSpace(asString(payload["outline"]))
	if outlineText == "" {
		return nil, errors.New("大纲内容不能为空")
	}
	now := time.Now()
	if !s.schema.TableExists("novel_outlines") {
		if err := s.db.Table("novels").Where("id = ?", novelID).Updates(map[string]any{
			"outline":    outlineText,
			"updated_at": now,
		}).Error; err != nil {
			return nil, err
		}
		return &model.NovelOutlineDetail{
			NovelID:       novelID,
			PlotStructure: outlineText,
			Status:        "DRAFT",
		}, nil
	}

	// 两步写（novels.outline + novel_outlines）必须同事务提交；create 分支
	// 先 FOR UPDATE 锁定已存在行，避免并发插入重复大纲。
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Table("novels").Where("id = ?", novelID).Updates(map[string]any{
			"outline":    outlineText,
			"updated_at": now,
		}).Error; err != nil {
			return err
		}
		var existingID int64
		if err := tx.Raw(`
			SELECT id
			FROM novel_outlines
			WHERE novel_id = ?
			ORDER BY CASE WHEN status = 'CONFIRMED' THEN 0 ELSE 1 END, updated_at DESC, id DESC
			LIMIT 1
			FOR UPDATE
		`, novelID).Scan(&existingID).Error; err != nil {
			return err
		}
		if existingID > 0 {
			return tx.Table("novel_outlines").Where("id = ?", existingID).Updates(map[string]any{
				"plot_structure": outlineText,
				"updated_at":     now,
			}).Error
		}
		return tx.Table("novel_outlines").Create(map[string]any{
			"novel_id":        novelID,
			"title":           "小说大纲",
			"plot_structure":  outlineText,
			"status":          "DRAFT",
			"is_ai_generated": false,
			"created_at":      now,
			"updated_at":      now,
		}).Error
	})
	if err != nil {
		return nil, err
	}
	return s.GetByNovelID(novelID)
}
