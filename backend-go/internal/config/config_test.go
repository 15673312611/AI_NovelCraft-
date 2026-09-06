package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPersistEnvValueAddsAndReplacesJWTSecret(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(path, []byte("DB_HOST=db.example\nJWT_SECRET=\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := persistEnvValue(path, "JWT_SECRET", "first-secret"); err != nil {
		t.Fatalf("persist first secret: %v", err)
	}
	if err := persistEnvValue(path, "JWT_SECRET", "second-secret"); err != nil {
		t.Fatalf("replace secret: %v", err)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	value := string(content)
	if !strings.Contains(value, "DB_HOST=db.example\n") {
		t.Fatalf("unrelated configuration was not preserved: %q", value)
	}
	if strings.Count(value, "JWT_SECRET=") != 1 || !strings.Contains(value, "JWT_SECRET=second-secret\n") {
		t.Fatalf("unexpected JWT_SECRET content: %q", value)
	}
}
