package service

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"

	"gorm.io/gorm"

	"novel-backend-go/internal/model"
	"novel-backend-go/internal/store"
)

const maxReferenceFileSize = 10 * 1024 * 1024

type ReferenceService struct {
	db     *gorm.DB
	schema *store.SchemaInspector
}

func NewReferenceService(db *gorm.DB, schema *store.SchemaInspector) *ReferenceService {
	return &ReferenceService{db: db, schema: schema}
}

func (s *ReferenceService) ListByNovel(novelID int64) ([]model.ReferenceFile, error) {
	result := make([]model.ReferenceFile, 0)
	if !s.schema.TableExists("reference_files") {
		return result, nil
	}
	err := s.db.Raw(`
		SELECT id, novel_id, file_name, file_type, COALESCE(file_content, '') AS file_content, COALESCE(file_size, 0) AS file_size,
		       COALESCE(original_path, '') AS original_path, COALESCE(word_count, 0) AS word_count, created_at, updated_at
		FROM reference_files
		WHERE novel_id = ?
		ORDER BY id DESC
	`, novelID).Scan(&result).Error
	return result, err
}

func (s *ReferenceService) GetByNovelAndID(novelID, id int64) (*model.ReferenceFile, error) {
	if !s.schema.TableExists("reference_files") {
		return nil, gorm.ErrRecordNotFound
	}
	var result model.ReferenceFile
	err := s.db.Raw(`
		SELECT id, novel_id, file_name, file_type, COALESCE(file_content, '') AS file_content, COALESCE(file_size, 0) AS file_size,
		       COALESCE(original_path, '') AS original_path, COALESCE(word_count, 0) AS word_count, created_at, updated_at
		FROM reference_files
		WHERE novel_id = ? AND id = ?
	`, novelID, id).Scan(&result).Error
	if err != nil {
		return nil, err
	}
	if result.ID == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	return &result, nil
}

func (s *ReferenceService) Upload(novelID int64, fileHeader *http.Request) (*model.ReferenceFile, error) {
	if err := s.ensureReferenceFilesTable(); err != nil {
		return nil, err
	}
	formFile, header, err := fileHeader.FormFile("file")
	if err != nil {
		return nil, err
	}
	defer formFile.Close()
	if header.Size > maxReferenceFileSize {
		return nil, errors.New("文件大小超过限制（最大 10MB）")
	}

	fileName := header.Filename
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(fileName), "."))
	if ext != "txt" && ext != "docx" {
		return nil, errors.New("只支持 txt 和 docx 文件")
	}
	data, err := io.ReadAll(formFile)
	if err != nil {
		return nil, err
	}

	content := string(data)
	if ext == "docx" {
		content, err = parseDocxText(data)
		if err != nil {
			return nil, err
		}
	}
	wordCount := countTextUnits(content)
	record := map[string]any{
		"novel_id":      novelID,
		"file_name":     fileName,
		"file_type":     ext,
		"file_content":  content,
		"file_size":     len(data),
		"original_path": "",
		"word_count":    wordCount,
	}
	if err := s.db.Table("reference_files").Create(record).Error; err != nil {
		return nil, err
	}
	var id int64
	_ = s.db.Raw("SELECT LAST_INSERT_ID()").Scan(&id).Error
	return s.GetByNovelAndID(novelID, id)
}

func (s *ReferenceService) Delete(novelID, id int64) error {
	if !s.schema.TableExists("reference_files") {
		return nil
	}
	return s.db.Table("reference_files").Where("novel_id = ? AND id = ?", novelID, id).Delete(nil).Error
}

func (s *ReferenceService) ensureReferenceFilesTable() error {
	if s.schema.TableExists("reference_files") {
		return nil
	}
	if err := s.db.Exec(`
		CREATE TABLE IF NOT EXISTS reference_files (
			id BIGINT NOT NULL AUTO_INCREMENT,
			novel_id BIGINT NOT NULL,
			file_name VARCHAR(255) NOT NULL,
			file_type VARCHAR(32) NOT NULL,
			file_content LONGTEXT,
			file_size BIGINT DEFAULT 0,
			original_path VARCHAR(500),
			word_count INT DEFAULT 0,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
			PRIMARY KEY (id),
			KEY idx_reference_files_novel_id (novel_id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
	`).Error; err != nil {
		return fmt.Errorf("初始化参考文件表失败: %w", err)
	}
	s.schema.MarkTableExists("reference_files")
	return nil
}
