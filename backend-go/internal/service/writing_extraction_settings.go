package service

func (s *Services) EnsureWritingExtractionSettingsSchema() error {
	if !s.Schema.ColumnExists("novels", "writing_extraction_model_id") {
		if err := s.DB.Exec(`ALTER TABLE novels ADD COLUMN writing_extraction_model_id BIGINT NOT NULL DEFAULT 0`).Error; err != nil {
			return err
		}
		s.Schema.MarkColumnExists("novels", "writing_extraction_model_id")
	}
	return nil
}

func (s *Services) WritingExtractionModelID(novelID int64) (int64, error) {
	// Existing databases without a saved preference follow the admin route.
	if !s.Schema.ColumnExists("novels", "writing_extraction_model_id") {
		return 0, nil
	}
	var modelID int64
	err := s.DB.Table("novels").Where("id = ?", novelID).Select("writing_extraction_model_id").Scan(&modelID).Error
	return modelID, err
}

func (s *Services) WritingExtractionModelAvailable(modelID int64) (bool, error) {
	if modelID <= 0 || !s.Schema.TableExists("ai_model") {
		return false, nil
	}
	var count int64
	err := s.DB.Table("ai_model").Where("id = ? AND available = 1 AND TRIM(model_id) <> ''", modelID).Count(&count).Error
	return count > 0, err
}

func (s *Services) SaveWritingExtractionModelID(novelID, modelID int64) error {
	return s.DB.Table("novels").Where("id = ?", novelID).UpdateColumn("writing_extraction_model_id", modelID).Error
}
