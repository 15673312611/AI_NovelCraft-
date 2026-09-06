package handler

import (
	"sync"

	"gorm.io/gorm"
)

type schemaInspector struct {
	db           *gorm.DB
	schema       string
	schemaLoaded bool
	mu           sync.RWMutex
	tables       map[string]bool
	columns      map[string]bool
}

func newSchemaInspector(db *gorm.DB) *schemaInspector {
	return &schemaInspector{
		db:      db,
		tables:  make(map[string]bool),
		columns: make(map[string]bool),
	}
}

func (s *schemaInspector) currentSchema() string {
	s.mu.RLock()
	if s.schemaLoaded {
		defer s.mu.RUnlock()
		return s.schema
	}
	s.mu.RUnlock()

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.schemaLoaded {
		return s.schema
	}
	_ = s.db.Raw("SELECT DATABASE()").Scan(&s.schema).Error
	s.schemaLoaded = true
	return s.schema
}

func (s *schemaInspector) TableExists(table string) bool {
	s.mu.RLock()
	if exists, ok := s.tables[table]; ok {
		s.mu.RUnlock()
		return exists
	}
	s.mu.RUnlock()

	var count int64
	_ = s.db.Raw(
		"SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = ? AND table_name = ?",
		s.currentSchema(),
		table,
	).Scan(&count).Error

	exists := count > 0
	s.mu.Lock()
	s.tables[table] = exists
	s.mu.Unlock()
	return exists
}

func (s *schemaInspector) ColumnExists(table, column string) bool {
	key := table + "." + column

	s.mu.RLock()
	if exists, ok := s.columns[key]; ok {
		s.mu.RUnlock()
		return exists
	}
	s.mu.RUnlock()

	var count int64
	_ = s.db.Raw(
		"SELECT COUNT(*) FROM information_schema.columns WHERE table_schema = ? AND table_name = ? AND column_name = ?",
		s.currentSchema(),
		table,
		column,
	).Scan(&count).Error

	exists := count > 0
	s.mu.Lock()
	s.columns[key] = exists
	s.mu.Unlock()
	return exists
}
