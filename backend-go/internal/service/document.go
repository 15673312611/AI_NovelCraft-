package service

import (
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"

	"novel-backend-go/internal/model"
	"novel-backend-go/internal/store"
)

type DocumentService struct {
	db      *gorm.DB
	schema  *store.SchemaInspector
	history *HistoryService
}

func NewDocumentService(db *gorm.DB, schema *store.SchemaInspector, history *HistoryService) *DocumentService {
	return &DocumentService{db: db, schema: schema, history: history}
}

func (s *DocumentService) tableName() string {
	if s.schema.TableExists("novel_document") {
		return "novel_document"
	}
	if s.schema.TableExists("novel_documents") {
		return "novel_documents"
	}
	return ""
}

func (s *DocumentService) folderTableName() string {
	if s.schema.TableExists("novel_folder") {
		return "novel_folder"
	}
	return "novel_folders"
}

func (s *DocumentService) ListByFolder(folderID int64, summary bool) ([]model.NovelDocument, error) {
	table := s.tableName()
	result := make([]model.NovelDocument, 0)
	if table == "" {
		return result, nil
	}
	selectClause := "*"
	if summary && s.schema.ColumnExists(table, "content") {
		selectClause = strings.Join([]string{
			"*",
			"'' AS content",
		}, ", ")
	}
	err := s.db.Raw(`
		SELECT `+selectClause+`
		FROM `+table+`
		WHERE folder_id = ?
		ORDER BY `+s.documentOrderBy(table)+`
	`, folderID).Scan(&result).Error
	return result, err
}

func (s *DocumentService) GetByID(id int64) (*model.NovelDocument, error) {
	table := s.tableName()
	if table == "" {
		return nil, gorm.ErrRecordNotFound
	}
	var document model.NovelDocument
	err := s.db.Raw(`
		SELECT *
		FROM `+table+`
		WHERE id = ?
	`, id).Scan(&document).Error
	if err != nil {
		return nil, err
	}
	if document.ID == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	return &document, nil
}

func (s *DocumentService) Create(folderID int64, payload map[string]any) (*model.NovelDocument, error) {
	title := asString(payload["title"])
	if title == "" {
		return nil, errors.New("文档标题不能为空")
	}
	var folder model.NovelFolder
	if err := s.db.Raw(`
		SELECT id, novel_id, folder_name, parent_id, COALESCE(sort_order, 0) AS sort_order, COALESCE(is_system, 0) AS is_system, created_at, updated_at
		FROM `+s.folderTableName()+` WHERE id = ?
	`, folderID).Scan(&folder).Error; err != nil {
		return nil, err
	}
	if folder.ID == 0 {
		return nil, errors.New("文件夹不存在")
	}
	content := asString(payload["content"])
	wordCount := countTextUnits(content)
	record := map[string]any{
		"novel_id":   folder.NovelID,
		"folder_id":  folderID,
		"title":      title,
		"content":    content,
		"sort_order": pickInt(payload["sortOrder"], 0),
	}
	table := s.tableName()
	if s.schema.ColumnExists(table, "word_count") {
		record["word_count"] = wordCount
	}
	if s.schema.ColumnExists(table, "created_at") {
		record["created_at"] = time.Now()
	}
	if s.schema.ColumnExists(table, "updated_at") {
		record["updated_at"] = time.Now()
	}
	var id int64
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Table(table).Create(record).Error; err != nil {
			return err
		}
		return tx.Raw("SELECT LAST_INSERT_ID()").Scan(&id).Error
	})
	if err != nil {
		return nil, err
	}
	return s.GetByID(id)
}

func (s *DocumentService) Update(id int64, payload map[string]any) (*model.NovelDocument, error) {
	existing, err := s.GetByID(id)
	if err != nil {
		return nil, err
	}
	updates := map[string]any{"updated_at": time.Now()}
	assignOptionalString(updates, payload, "title", "title")
	assignOptionalString(updates, payload, "content", "content")
	assignOptionalInt(updates, payload, "sortOrder", "sort_order")
	table := s.tableName()
	if content, ok := payload["content"].(string); ok && s.schema.ColumnExists(table, "word_count") {
		updates["word_count"] = countTextUnits(content)
	}
	if !s.schema.ColumnExists(table, "updated_at") {
		delete(updates, "updated_at")
	}
	if err := s.db.Table(table).Where("id = ?", id).Updates(updates).Error; err != nil {
		return nil, err
	}
	updated, err := s.GetByID(id)
	if err == nil {
		s.history.RecordDocumentVersion(*updated, existing.Content, updated.Content, "MANUAL_SAVE")
	}
	return updated, err
}

func (s *DocumentService) AutoSave(id int64, content string) error {
	existing, err := s.GetByID(id)
	if err != nil {
		return err
	}
	wordCount := countTextUnits(content)
	table := s.tableName()
	updates := map[string]any{"content": content}
	if s.schema.ColumnExists(table, "word_count") {
		updates["word_count"] = wordCount
	}
	if s.schema.ColumnExists(table, "updated_at") {
		updates["updated_at"] = time.Now()
	}
	if err := s.db.Table(table).Where("id = ?", id).Updates(updates).Error; err != nil {
		return err
	}
	updated, err := s.GetByID(id)
	if err == nil {
		s.history.RecordDocumentVersion(*updated, existing.Content, updated.Content, "AUTO_SAVE")
	}
	return err
}

func (s *DocumentService) Delete(id int64) error {
	table := s.tableName()
	if table == "" {
		return nil
	}
	return s.db.Table(table).Where("id = ?", id).Delete(nil).Error
}

func (s *DocumentService) SearchByNovel(novelID int64, keyword string) ([]model.NovelDocument, error) {
	table := s.tableName()
	result := make([]model.NovelDocument, 0)
	keyword = strings.TrimSpace(keyword)
	if table == "" || novelID <= 0 || keyword == "" {
		return result, nil
	}
	like := "%" + keyword + "%"
	where := "novel_id = ? AND title LIKE ?"
	args := []any{novelID, like}
	contentExpr := "'' AS content"
	if s.schema.ColumnExists(table, "content") {
		where = "novel_id = ? AND (title LIKE ? OR content LIKE ?)"
		args = []any{novelID, like, like}
		contentExpr = "SUBSTRING(COALESCE(content, ''), 1, 500) AS content"
	}
	orderBy := "id DESC"
	if s.schema.ColumnExists(table, "updated_at") {
		orderBy = "updated_at DESC, id DESC"
	}
	wordCountExpr := "0 AS word_count"
	if s.schema.ColumnExists(table, "word_count") {
		wordCountExpr = "COALESCE(word_count, 0) AS word_count"
	} else if s.schema.ColumnExists(table, "content") {
		wordCountExpr = "CHAR_LENGTH(COALESCE(content, '')) AS word_count"
	}
	err := s.db.Raw(`
		SELECT id, novel_id, folder_id, title, `+contentExpr+`,
		       COALESCE(sort_order, 0) AS sort_order, `+wordCountExpr+`,
		       created_at, updated_at
		FROM `+table+`
		WHERE `+where+`
		ORDER BY `+orderBy+`
		LIMIT 50
	`, args...).Scan(&result).Error
	return result, err
}

func (s *DocumentService) documentOrderBy(table string) string {
	if s.schema.ColumnExists(table, "sort_order") {
		return "sort_order ASC, id ASC"
	}
	return "id ASC"
}
