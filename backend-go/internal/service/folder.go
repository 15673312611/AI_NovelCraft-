package service

import (
	"errors"
	"time"

	"gorm.io/gorm"

	"novel-backend-go/internal/model"
	"novel-backend-go/internal/store"
)

type FolderService struct {
	db     *gorm.DB
	schema *store.SchemaInspector
}

func NewFolderService(db *gorm.DB, schema *store.SchemaInspector) *FolderService {
	return &FolderService{db: db, schema: schema}
}

func (s *FolderService) tableName() string {
	if s.schema.TableExists("novel_folder") {
		return "novel_folder"
	}
	return "novel_folders"
}

func (s *FolderService) documentTableName() string {
	if s.schema.TableExists("novel_document") {
		return "novel_document"
	}
	return "novel_documents"
}

func (s *FolderService) ListByNovel(novelID int64) ([]model.NovelFolder, error) {
	result := make([]model.NovelFolder, 0)
	err := s.db.Raw(`
		SELECT id, novel_id, folder_name, parent_id, COALESCE(sort_order, 0) AS sort_order, COALESCE(is_system, 0) AS is_system, created_at, updated_at
		FROM `+s.tableName()+`
		WHERE novel_id = ?
		ORDER BY COALESCE(parent_id, 0) ASC, sort_order ASC, id ASC
	`, novelID).Scan(&result).Error
	return result, err
}

func (s *FolderService) Create(novelID int64, payload map[string]any) (*model.NovelFolder, error) {
	name := asString(payload["folderName"])
	if name == "" {
		return nil, errors.New("folderName不能为空")
	}
	record := map[string]any{
		"novel_id":    novelID,
		"folder_name": name,
		"sort_order":  pickInt(payload["sortOrder"], 0),
		"is_system":   false,
		"created_at":  time.Now(),
		"updated_at":  time.Now(),
	}
	if parentID, ok := toInt64(payload["parentId"]); ok {
		record["parent_id"] = parentID
	}
	if err := s.db.Table(s.tableName()).Create(record).Error; err != nil {
		return nil, err
	}
	var id int64
	_ = s.db.Raw("SELECT LAST_INSERT_ID()").Scan(&id).Error
	return s.GetByID(id)
}

func (s *FolderService) GetByID(id int64) (*model.NovelFolder, error) {
	var folder model.NovelFolder
	err := s.db.Raw(`
		SELECT id, novel_id, folder_name, parent_id, COALESCE(sort_order, 0) AS sort_order, COALESCE(is_system, 0) AS is_system, created_at, updated_at
		FROM `+s.tableName()+`
		WHERE id = ?
	`, id).Scan(&folder).Error
	if err != nil {
		return nil, err
	}
	if folder.ID == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	return &folder, nil
}

func (s *FolderService) Update(id int64, payload map[string]any) (*model.NovelFolder, error) {
	_, err := s.GetByID(id)
	if err != nil {
		return nil, err
	}
	updates := map[string]any{"updated_at": time.Now()}
	assignOptionalString(updates, payload, "folderName", "folder_name")
	assignOptionalInt(updates, payload, "sortOrder", "sort_order")
	if parentID, ok := toInt64(payload["parentId"]); ok {
		updates["parent_id"] = parentID
	}
	if err := s.db.Table(s.tableName()).Where("id = ?", id).Updates(updates).Error; err != nil {
		return nil, err
	}
	return s.GetByID(id)
}

func (s *FolderService) Delete(id int64) error {
	folder, err := s.GetByID(id)
	if err != nil {
		return err
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		// 按小说限定遍历子树，在同一事务内删除所有文档和文件夹。
		var folders []model.NovelFolder
		if err := tx.Table(s.tableName()).Where("novel_id = ?", folder.NovelID).Find(&folders).Error; err != nil {
			return err
		}
		ids := folderSubtreeIDs(folders, id)
		if err := tx.Table(s.documentTableName()).Where("folder_id IN ?", ids).Delete(nil).Error; err != nil {
			return err
		}
		// 从最深层开始删除，兼容存在父目录外键约束的数据库。
		for i := len(ids) - 1; i >= 0; i-- {
			if err := tx.Table(s.tableName()).Where("id = ? AND novel_id = ?", ids[i], folder.NovelID).Delete(nil).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func folderSubtreeIDs(folders []model.NovelFolder, rootID int64) []int64 {
	children := make(map[int64][]int64)
	for _, folder := range folders {
		if folder.ParentID != nil {
			children[*folder.ParentID] = append(children[*folder.ParentID], folder.ID)
		}
	}
	ids := []int64{rootID}
	seen := map[int64]bool{rootID: true}
	for i := 0; i < len(ids); i++ {
		for _, childID := range children[ids[i]] {
			if !seen[childID] {
				seen[childID] = true
				ids = append(ids, childID)
			}
		}
	}
	return ids
}

func (s *FolderService) InitDefaultFolders(novelID int64) error {
	defaults := []struct {
		Name      string
		SortOrder int
	}{
		{Name: "设定", SortOrder: 0},
		{Name: "角色", SortOrder: 1},
		{Name: "知识库", SortOrder: 2},
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		for _, item := range defaults {
			var count int64
			if err := tx.Raw(`
				SELECT COUNT(*)
				FROM `+s.tableName()+`
				WHERE novel_id = ? AND parent_id IS NULL AND folder_name = ?
			`, novelID, item.Name).Scan(&count).Error; err != nil {
				return err
			}
			if count > 0 {
				continue
			}
			if err := tx.Table(s.tableName()).Create(map[string]any{
				"novel_id":    novelID,
				"folder_name": item.Name,
				"sort_order":  item.SortOrder,
				"is_system":   true,
				"created_at":  time.Now(),
				"updated_at":  time.Now(),
			}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}
