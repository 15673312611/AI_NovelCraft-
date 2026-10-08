package service

import (
	"encoding/json"
	"errors"
	"strings"

	"gorm.io/gorm"

	"novel-backend-go/internal/model"
	"novel-backend-go/internal/store"
)

type VolumeService struct {
	db     *gorm.DB
	schema *store.SchemaInspector
}

func NewVolumeService(db *gorm.DB, schema *store.SchemaInspector) *VolumeService {
	return &VolumeService{db: db, schema: schema}
}

func (s *VolumeService) ListByNovel(novelID int64) ([]model.NovelVolumeDetail, error) {
	result := make([]model.NovelVolumeDetail, 0)
	if !s.schema.TableExists("novel_volumes") {
		return result, nil
	}
	err := s.db.Raw(`
		SELECT *
		FROM novel_volumes
		WHERE novel_id = ?
		ORDER BY `+s.volumeOrderBy()+`
	`, novelID).Scan(&result).Error
	return result, err
}

func (s *VolumeService) GetDetail(volumeID int64) (*model.NovelVolumeDetail, error) {
	if !s.schema.TableExists("novel_volumes") {
		return nil, gorm.ErrRecordNotFound
	}
	var result model.NovelVolumeDetail
	err := s.db.Raw(`
		SELECT *
		FROM novel_volumes
		WHERE id = ?
	`, volumeID).Scan(&result).Error
	if err != nil {
		return nil, err
	}
	if result.ID == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	return &result, nil
}

func (s *VolumeService) Update(volumeID int64, payload map[string]any) (*model.NovelVolumeDetail, error) {
	existing, err := s.GetDetail(volumeID)
	if err != nil {
		return nil, err
	}
	updates := map[string]any{}
	assignOptionalString(updates, payload, "title", "title")
	assignOptionalString(updates, payload, "theme", "theme")
	assignOptionalString(updates, payload, "description", "description")
	assignOptionalString(updates, payload, "contentOutline", "content_outline")
	assignOptionalString(updates, payload, "keyEvents", "key_events")
	assignOptionalString(updates, payload, "characterDevelopment", "character_development")
	assignOptionalString(updates, payload, "plotThreads", "plot_threads")
	assignOptionalString(updates, payload, "status", "status")
	assignOptionalString(updates, payload, "lastModifiedByAi", "last_modified_by_ai")
	assignOptionalInt(updates, payload, "volumeNumber", "volume_number")
	assignOptionalInt(updates, payload, "chapterStart", "chapter_start")
	assignOptionalInt(updates, payload, "chapterEnd", "chapter_end")
	assignOptionalInt(updates, payload, "estimatedWordCount", "estimated_word_count")
	assignOptionalInt(updates, payload, "actualWordCount", "actual_word_count")
	for column := range updates {
		if !s.schema.ColumnExists("novel_volumes", column) {
			delete(updates, column)
		}
	}
	if len(updates) == 0 {
		return existing, nil
	}
	if err := s.db.Table("novel_volumes").Where("id = ?", volumeID).Updates(updates).Error; err != nil {
		return nil, err
	}
	_ = existing
	return s.GetDetail(volumeID)
}

func (s *VolumeService) volumeOrderBy() string {
	if s.schema.ColumnExists("novel_volumes", "volume_number") {
		return "volume_number ASC, id ASC"
	}
	return "id ASC"
}

func (s *VolumeService) GetChapterOutlines(volumeID int64, novelID int64, summary bool) ([]model.VolumeChapterOutlineDetail, error) {
	result := make([]model.VolumeChapterOutlineDetail, 0)
	if !s.schema.TableExists("volume_chapter_outlines") || !s.schema.TableExists("novel_volumes") {
		return result, nil
	}
	selectClause := `
			id, novel_id, COALESCE(volume_id, 0) AS volume_id, COALESCE(volume_number, 0) AS volume_number,
			COALESCE(chapter_in_volume, 0) AS chapter_in_volume, COALESCE(global_chapter_number, 0) AS global_chapter_number,
			COALESCE(direction, '') AS direction, COALESCE(key_plot_points, '') AS key_plot_points,
			COALESCE(emotional_tone, '') AS emotional_tone, COALESCE(foreshadow_action, '') AS foreshadow_action,
			COALESCE(foreshadow_detail, '') AS foreshadow_detail, COALESCE(subplot, '') AS subplot,
			COALESCE(antagonism, '') AS antagonism, COALESCE(status, '') AS status, created_at, updated_at`
	if summary {
		selectClause = `
			id, novel_id, COALESCE(volume_id, 0) AS volume_id, COALESCE(volume_number, 0) AS volume_number,
			COALESCE(chapter_in_volume, 0) AS chapter_in_volume, COALESCE(global_chapter_number, 0) AS global_chapter_number,
			COALESCE(NULLIF(direction, ''), key_plot_points, '') AS direction,
			COALESCE(NULLIF(direction, ''), key_plot_points, '') AS key_plot_points,
			COALESCE(emotional_tone, '') AS emotional_tone,
			'' AS foreshadow_action, '' AS foreshadow_detail, '' AS subplot, '' AS antagonism,
			COALESCE(status, '') AS status, created_at, updated_at`
	}
	err := s.db.Raw(`
		SELECT
`+selectClause+`
		FROM volume_chapter_outlines
		WHERE volume_id = ?
		  AND (? <= 0 OR novel_id = ?)
		  AND EXISTS (
			SELECT 1 FROM novel_volumes v
			WHERE v.id = volume_chapter_outlines.volume_id
			  AND v.novel_id = volume_chapter_outlines.novel_id
		  )
		ORDER BY global_chapter_number ASC, chapter_in_volume ASC, id ASC
	`, volumeID, novelID, novelID).Scan(&result).Error
	return result, err
}

func (s *VolumeService) GetChapterOutlineByNovelChapter(novelID int64, chapterNumber int) (map[string]any, error) {
	if !s.schema.TableExists("volume_chapter_outlines") || !s.schema.TableExists("novel_volumes") {
		return map[string]any{"hasOutline": false}, nil
	}
	var outline model.VolumeChapterOutlineDetail
	err := s.db.Raw(`
		SELECT
			o.id, o.novel_id, COALESCE(o.volume_id, 0) AS volume_id, COALESCE(o.volume_number, 0) AS volume_number,
			COALESCE(o.chapter_in_volume, 0) AS chapter_in_volume, COALESCE(o.global_chapter_number, 0) AS global_chapter_number,
			COALESCE(o.direction, '') AS direction, COALESCE(o.key_plot_points, '') AS key_plot_points,
			COALESCE(o.emotional_tone, '') AS emotional_tone, COALESCE(o.foreshadow_action, '') AS foreshadow_action,
			COALESCE(o.foreshadow_detail, '') AS foreshadow_detail, COALESCE(o.subplot, '') AS subplot,
			COALESCE(o.antagonism, '') AS antagonism, COALESCE(o.status, '') AS status, o.created_at, o.updated_at
		FROM volume_chapter_outlines o
		INNER JOIN novel_volumes v
			ON v.id = o.volume_id AND v.novel_id = o.novel_id
		WHERE o.novel_id = ? AND o.global_chapter_number = ?
		ORDER BY o.id DESC
		LIMIT 1
	`, novelID, chapterNumber).Scan(&outline).Error
	if err != nil {
		return nil, err
	}
	if outline.ID == 0 {
		return map[string]any{"hasOutline": false}, nil
	}
	return map[string]any{"hasOutline": true, "outline": outline}, nil
}

func (s *VolumeService) UpdateChapterOutline(outlineID int64, payload map[string]any) (*model.VolumeChapterOutlineDetail, error) {
	existing, err := s.getChapterOutlineByID(outlineID)
	if err != nil {
		return nil, err
	}
	updates := map[string]any{}
	assignOptionalString(updates, payload, "direction", "direction")
	assignOptionalJSON(updates, payload, "keyPlotPoints", "key_plot_points")
	assignOptionalString(updates, payload, "emotionalTone", "emotional_tone")
	assignOptionalString(updates, payload, "foreshadowAction", "foreshadow_action")
	assignOptionalJSON(updates, payload, "foreshadowDetail", "foreshadow_detail")
	assignOptionalString(updates, payload, "subplot", "subplot")
	assignOptionalJSON(updates, payload, "antagonism", "antagonism")
	assignOptionalString(updates, payload, "status", "status")
	if len(updates) == 0 {
		return existing, nil
	}
	if err := s.db.Table("volume_chapter_outlines").Where("id = ?", outlineID).Updates(updates).Error; err != nil {
		return nil, err
	}
	return s.getChapterOutlineByID(outlineID)
}

func (s *VolumeService) CreateChapterOutline(payload map[string]any) (*model.VolumeChapterOutlineDetail, error) {
	novelID, _ := toInt64(payload["novelId"])
	volumeID, _ := toInt64(payload["volumeId"])
	globalChapter := pickInt(payload["globalChapterNumber"], 0)
	if novelID <= 0 || volumeID <= 0 || globalChapter <= 0 {
		return nil, errors.New("缺少必填字段: novelId, volumeId, globalChapterNumber")
	}
	if !s.schema.TableExists("volume_chapter_outlines") || !s.schema.TableExists("novel_volumes") {
		return nil, errors.New("章纲或分卷表不存在")
	}
	volume, err := s.GetDetail(volumeID)
	if err != nil {
		return nil, errors.New("卷不存在")
	}
	if volume.NovelID != novelID {
		return nil, errors.New("卷不属于该小说")
	}
	var existingID int64
	_ = s.db.Raw(`
		SELECT o.id
		FROM volume_chapter_outlines o
		INNER JOIN novel_volumes v ON v.id = o.volume_id AND v.novel_id = o.novel_id
		WHERE o.novel_id = ? AND o.global_chapter_number = ?
		LIMIT 1
	`, novelID, globalChapter).Scan(&existingID).Error
	if existingID > 0 {
		return nil, errors.New("该章节已存在章纲，请使用更新接口")
	}
	record := map[string]any{
		"novel_id":              novelID,
		"volume_id":             volumeID,
		"volume_number":         volume.VolumeNumber,
		"chapter_in_volume":     pickInt(payload["chapterInVolume"], 0),
		"global_chapter_number": globalChapter,
		"direction":             asString(payload["direction"]),
		"key_plot_points":       normalizeJSONColumn(payload["keyPlotPoints"]),
		"foreshadow_action":     asString(payload["foreshadowAction"]),
		"foreshadow_detail":     normalizeJSONColumn(payload["foreshadowDetail"]),
		"status":                valueOrDefault(asString(payload["status"]), "PENDING"),
	}
	var id int64
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Table("volume_chapter_outlines").Create(record).Error; err != nil {
			return err
		}
		return tx.Raw("SELECT LAST_INSERT_ID()").Scan(&id).Error
	})
	if err != nil {
		return nil, err
	}
	return s.getChapterOutlineByID(id)
}

func assignOptionalJSON(updates map[string]any, payload map[string]any, jsonKey, column string) {
	if value, ok := payload[jsonKey]; ok {
		updates[column] = normalizeJSONColumn(value)
	}
}

func normalizeJSONColumn(value any) any {
	if value == nil {
		return nil
	}
	switch typed := value.(type) {
	case string:
		text := strings.TrimSpace(typed)
		if text == "" {
			return nil
		}
		if json.Valid([]byte(text)) && (strings.HasPrefix(text, "{") || strings.HasPrefix(text, "[")) {
			return text
		}
		wrapped, err := json.Marshal(map[string]string{"content": text})
		if err != nil {
			return nil
		}
		return string(wrapped)
	default:
		data, err := json.Marshal(typed)
		if err != nil || !json.Valid(data) {
			return nil
		}
		return string(data)
	}
}

func (s *VolumeService) GenerateChapterOutlines(volumeID int64, payload map[string]any) (map[string]any, error) {
	outlines, err := s.GetChapterOutlines(volumeID, 0, true)
	if err != nil {
		return nil, err
	}
	novelID := int64(0)
	if len(outlines) > 0 {
		novelID = outlines[0].NovelID
	}
	return map[string]any{
		"volumeId": volumeID,
		"novelId":  novelID,
		"count":    len(outlines),
		"outlines": outlines,
		"input":    payload,
	}, nil
}

func (s *VolumeService) RegenerateChapterOutlines(volumeID int64, payload map[string]any) (map[string]any, error) {
	result, err := s.GenerateChapterOutlines(volumeID, payload)
	if err != nil {
		return nil, err
	}
	result["batchStartInVolume"] = nil
	result["batchEndInVolume"] = nil
	return result, nil
}

func (s *VolumeService) GetCharacterProfiles(volumeID int64) (map[string]any, error) {
	result := make([]model.VolumeCharacterProfileDetail, 0)
	err := s.db.Raw(`
		SELECT
			id, novel_id, volume_id, COALESCE(volume_number, 0) AS volume_number,
			COALESCE(name, character_name) AS name, COALESCE(name, character_name) AS character_name, COALESCE(summary, '') AS summary, COALESCE(description, '') AS description,
			COALESCE(role_function_in_volume, '') AS role_function_in_volume, COALESCE(current_persona, '') AS current_persona,
			COALESCE(core_motivation, '') AS core_motivation, COALESCE(hidden_trump_card, '') AS hidden_trump_card,
			COALESCE(stance_relationships, '') AS stance_relationships, COALESCE(relationship_matrix, '') AS relationship_matrix,
			COALESCE(irreconcilable_conflicts, '') AS irreconcilable_conflicts, COALESCE(unfinished_goals, '') AS unfinished_goals,
			COALESCE(behavior_bottom_line, '') AS behavior_bottom_line, COALESCE(volume_role, '') AS volume_role,
			COALESCE(expected_appearance, '') AS expected_appearance, COALESCE(raw_profile, '') AS raw_profile,
			created_at, updated_at
		FROM volume_character_profiles
		WHERE volume_id = ?
		ORDER BY id ASC
	`, volumeID).Scan(&result).Error
	return map[string]any{
		"volumeId": volumeID,
		"count":    len(result),
		"profiles": result,
	}, err
}

func (s *VolumeService) GenerateCharacterProfiles(volumeID int64, payload map[string]any) (map[string]any, error) {
	result, err := s.GetCharacterProfiles(volumeID)
	if err != nil {
		return nil, err
	}
	result["input"] = payload
	return result, nil
}

func (s *VolumeService) CreateCharacterProfile(volumeID int64, payload map[string]any) (*model.VolumeCharacterProfileDetail, error) {
	volume, err := s.GetDetail(volumeID)
	if err != nil {
		return nil, errors.New("卷不存在")
	}
	characterName := firstNonEmpty(asString(payload["characterName"]), asString(payload["character_name"]), asString(payload["name"]))
	if strings.TrimSpace(characterName) == "" {
		return nil, errors.New("角色名不能为空")
	}
	var existingID int64
	_ = s.db.Raw(`SELECT id FROM volume_character_profiles WHERE volume_id = ? AND character_name = ? LIMIT 1`, volumeID, characterName).Scan(&existingID).Error
	if existingID > 0 {
		return nil, errors.New("本卷已存在同名人设: " + characterName)
	}
	record := map[string]any{
		"volume_id":      volumeID,
		"novel_id":       volume.NovelID,
		"volume_number":  volume.VolumeNumber,
		"character_name": characterName,
		"name":           characterName,
		"summary":        firstNonEmpty(asString(payload["summary"])),
		"description":    firstNonEmpty(asString(payload["description"])),
	}
	var id int64
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Table("volume_character_profiles").Create(record).Error; err != nil {
			return err
		}
		return tx.Raw("SELECT LAST_INSERT_ID()").Scan(&id).Error
	})
	if err != nil {
		return nil, err
	}
	return s.getCharacterProfileByID(id)
}

func (s *VolumeService) UpdateCharacterProfile(profileID int64, payload map[string]any) (*model.VolumeCharacterProfileDetail, error) {
	updates := map[string]any{}
	assignOptionalStringAlias(updates, payload, "name", "name", "characterName", "character_name")
	if value, ok := updates["name"]; ok {
		updates["character_name"] = value
	}
	assignOptionalStringAlias(updates, payload, "summary", "summary")
	assignOptionalStringAlias(updates, payload, "description", "description")
	if err := s.db.Table("volume_character_profiles").Where("id = ?", profileID).Updates(updates).Error; err != nil {
		return nil, err
	}
	return s.getCharacterProfileByID(profileID)
}

func assignOptionalStringAlias(updates map[string]any, payload map[string]any, column string, keys ...string) {
	for _, key := range keys {
		if value, ok := payload[key]; ok {
			text := strings.TrimSpace(asString(value))
			if text == "" {
				updates[column] = nil
			} else {
				updates[column] = text
			}
			return
		}
	}
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func (s *VolumeService) DeleteCharacterProfile(profileID int64) error {
	return s.db.Table("volume_character_profiles").Where("id = ?", profileID).Delete(nil).Error
}

func (s *VolumeService) getCharacterProfileByID(profileID int64) (*model.VolumeCharacterProfileDetail, error) {
	var result model.VolumeCharacterProfileDetail
	err := s.db.Raw(`
		SELECT
			id, novel_id, volume_id, COALESCE(volume_number, 0) AS volume_number,
			COALESCE(name, character_name) AS name, COALESCE(name, character_name) AS character_name, COALESCE(summary, '') AS summary, COALESCE(description, '') AS description,
			COALESCE(role_function_in_volume, '') AS role_function_in_volume, COALESCE(current_persona, '') AS current_persona,
			COALESCE(core_motivation, '') AS core_motivation, COALESCE(hidden_trump_card, '') AS hidden_trump_card,
			COALESCE(stance_relationships, '') AS stance_relationships, COALESCE(relationship_matrix, '') AS relationship_matrix,
			COALESCE(irreconcilable_conflicts, '') AS irreconcilable_conflicts, COALESCE(unfinished_goals, '') AS unfinished_goals,
			COALESCE(behavior_bottom_line, '') AS behavior_bottom_line, COALESCE(volume_role, '') AS volume_role,
			COALESCE(expected_appearance, '') AS expected_appearance, COALESCE(raw_profile, '') AS raw_profile,
			created_at, updated_at
		FROM volume_character_profiles
		WHERE id = ?
	`, profileID).Scan(&result).Error
	if err != nil {
		return nil, err
	}
	if result.ID == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	return &result, nil
}

func (s *VolumeService) getChapterOutlineByID(outlineID int64) (*model.VolumeChapterOutlineDetail, error) {
	var result model.VolumeChapterOutlineDetail
	err := s.db.Raw(`
		SELECT
			id, novel_id, COALESCE(volume_id, 0) AS volume_id, COALESCE(volume_number, 0) AS volume_number,
			COALESCE(chapter_in_volume, 0) AS chapter_in_volume, COALESCE(global_chapter_number, 0) AS global_chapter_number,
			COALESCE(direction, '') AS direction, COALESCE(key_plot_points, '') AS key_plot_points,
			COALESCE(emotional_tone, '') AS emotional_tone, COALESCE(foreshadow_action, '') AS foreshadow_action,
			COALESCE(foreshadow_detail, '') AS foreshadow_detail, COALESCE(subplot, '') AS subplot,
			COALESCE(antagonism, '') AS antagonism, COALESCE(status, '') AS status, created_at, updated_at
		FROM volume_chapter_outlines o
		WHERE o.id = ?
		  AND EXISTS (
			SELECT 1 FROM novel_volumes v
			WHERE v.id = o.volume_id AND v.novel_id = o.novel_id
		  )
	`, outlineID).Scan(&result).Error
	if err != nil {
		return nil, err
	}
	if result.ID == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	return &result, nil
}

func pickInt64(value any, fallback int64) int64 {
	if num, ok := toInt64(value); ok {
		return num
	}
	return fallback
}
