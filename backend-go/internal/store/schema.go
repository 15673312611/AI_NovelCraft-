package store

import (
	"sync"

	"gorm.io/gorm"
)

type SchemaInspector struct {
	db           *gorm.DB
	schema       string
	schemaLoaded bool
	mu           sync.RWMutex
	tables       map[string]bool
	columns      map[string]bool
}

func NewSchemaInspector(db *gorm.DB) *SchemaInspector {
	return &SchemaInspector{
		db:      db,
		tables:  map[string]bool{},
		columns: map[string]bool{},
	}
}

func (s *SchemaInspector) CurrentSchema() string {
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

func (s *SchemaInspector) TableExists(table string) bool {
	s.mu.RLock()
	if exists, ok := s.tables[table]; ok {
		s.mu.RUnlock()
		return exists
	}
	s.mu.RUnlock()

	var count int64
	_ = s.db.Raw(
		"SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = ? AND table_name = ?",
		s.CurrentSchema(),
		table,
	).Scan(&count).Error

	exists := count > 0
	s.mu.Lock()
	s.tables[table] = exists
	s.mu.Unlock()
	return exists
}

func (s *SchemaInspector) MarkTableExists(table string) {
	s.mu.Lock()
	s.tables[table] = true
	s.mu.Unlock()
}

func (s *SchemaInspector) ColumnExists(table, column string) bool {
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
		s.CurrentSchema(),
		table,
		column,
	).Scan(&count).Error

	exists := count > 0
	s.mu.Lock()
	s.columns[key] = exists
	s.mu.Unlock()
	return exists
}

func (s *SchemaInspector) MarkColumnExists(table, column string) {
	s.mu.Lock()
	s.columns[table+"."+column] = true
	s.mu.Unlock()
}
