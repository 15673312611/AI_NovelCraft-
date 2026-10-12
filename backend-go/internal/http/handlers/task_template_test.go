package handlers

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	drivermysql "github.com/go-sql-driver/mysql"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"novel-backend-go/internal/config"
	"novel-backend-go/internal/service"
	"novel-backend-go/internal/store"
)

func TestTaskTemplateSelection(t *testing.T) {
	if os.Getenv("TASK_TEMPLATE_INTEGRATION") != "1" {
		t.Skip("set TASK_TEMPLATE_INTEGRATION=1 for isolated MySQL test")
	}
	cwd, _ := os.Getwd()
	if err := os.Chdir(filepath.Join(cwd, "..", "..", "..")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(cwd) })
	t.Setenv("JWT_SECRET", "isolated-task-template-test-secret")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal("cannot read database configuration")
	}
	dsn, err := drivermysql.ParseDSN(cfg.Database.DSN)
	if err != nil {
		t.Fatal("invalid database configuration")
	}
	dsn.DBName = ""
	admin, err := gorm.Open(mysql.Open(dsn.FormatDSN()), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal("cannot connect to local MySQL")
	}
	name := fmt.Sprintf("task_template_test_%d", time.Now().UnixNano())
	if err := admin.Exec("CREATE DATABASE `" + name + "` CHARACTER SET utf8mb4").Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = admin.Exec("DROP DATABASE `" + name + "`").Error; db, _ := admin.DB(); _ = db.Close() })
	dsn.DBName = name
	db, err := gorm.Open(mysql.Open(dsn.FormatDSN()), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sqlDB, _ := db.DB(); _ = sqlDB.Close() })
	if err := db.Exec(`CREATE TABLE prompt_templates (id BIGINT PRIMARY KEY, content TEXT, category VARCHAR(100), type VARCHAR(20), is_active BOOL, is_default BOOL, sort_order INT, prompt_key VARCHAR(100))`).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`INSERT INTO prompt_templates VALUES
		(1, 'original', 'chapter_outline', 'official', 1, 1, 10, 'volume.chapter_outline.next_batch.json.v2'),
		(2, 'alternative', 'chapter_outline', 'official', 1, 0, 20, NULL),
		(3, 'disabled', 'chapter_outline', 'official', 0, 0, 0, NULL),
		(4, 'private', 'chapter_outline', 'custom', 1, 0, 0, NULL),
		(5, 'review', 'review', 'official', 1, 1, 0, NULL)`).Error; err != nil {
		t.Fatal(err)
	}
	s := &service.Services{DB: db, Schema: store.NewSchemaInspector(db)}
	for _, tc := range []struct {
		id      int64
		want    string
		invalid bool
	}{
		{0, "original", false}, {2, "alternative", false}, {3, "", true}, {4, "", true}, {5, "", true}, {99, "", true},
	} {
		got, err := taskTemplateContent(s, tc.id, "chapter_outline", "volume.chapter_outline.next_batch.json.v2")
		if (err != nil) != tc.invalid || got != tc.want {
			t.Fatalf("id %d: content %q, error %v", tc.id, got, err)
		}
	}
	if err := db.Exec("UPDATE prompt_templates SET is_default = (id = 2) WHERE category = 'chapter_outline'").Error; err != nil {
		t.Fatal(err)
	}
	if got, err := taskTemplateContent(s, 0, "chapter_outline", "volume.chapter_outline.next_batch.json.v2"); err != nil || got != "alternative" {
		t.Fatalf("changed default: %q, %v", got, err)
	}
}
