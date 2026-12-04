package config

import (
	"bufio"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type Config struct {
	Server   ServerConfig
	Database DatabaseConfig
	JWT      JWTConfig
	Storage  StorageConfig
}

type ServerConfig struct {
	Port      int
	APIPrefix string
}

type DatabaseConfig struct {
	DSN string
}

type JWTConfig struct {
	Secret          string
	ExpirationHours int
}

type StorageConfig struct {
	CleanupEnabled bool
	ErrorLogDays   int
}

var envFileValues = map[string]string{}

func Load() (*Config, error) {
	envPath := ensureEnvFile()

	port, _ := strconv.Atoi(getEnv("SERVER_PORT", "8080"))
	expHours, _ := strconv.Atoi(getEnv("JWT_EXPIRATION_HOURS", "168"))

	dbHost := getEnv("DB_HOST", "localhost")
	dbPort := getEnv("DB_PORT", "3306")
	dbName := getEnv("DB_NAME", "ai_novel")
	dbUser := getEnv("DB_USERNAME", getEnv("DB_USER", "root"))
	dbPass := getEnv("DB_PASSWORD", getEnv("DB_PASS", "root"))

	cfg := &Config{
		Storage: loadStorageConfig(),
		Server: ServerConfig{
			Port:      port,
			APIPrefix: getEnv("API_PREFIX", "/api"),
		},
		Database: DatabaseConfig{
			DSN: fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?charset=utf8mb4&parseTime=True&loc=Local",
				dbUser, dbPass, dbHost, dbPort, dbName),
		},
		JWT: JWTConfig{
			Secret:          getEnv("JWT_SECRET", ""),
			ExpirationHours: expHours,
		},
	}
	if strings.TrimSpace(cfg.JWT.Secret) == "" {
		secret, err := generateJWTSecret()
		if err != nil {
			return nil, fmt.Errorf("generate JWT secret: %w", err)
		}
		// A process-local fallback invalidates every signed token after a restart.
		// Persist the first generated secret in the deployment's .env file so a
		// normal restart keeps validating existing sessions. An explicitly set
		// environment variable still takes precedence and is never written here.
		if err := persistEnvValue(envPath, "JWT_SECRET", secret); err != nil {
			return nil, fmt.Errorf("JWT_SECRET is missing and could not be persisted: %w", err)
		}
		cfg.JWT.Secret = secret
	}
	return cfg, nil
}

func loadStorageConfig() StorageConfig {
	enabled, err := strconv.ParseBool(getEnv("STORAGE_CLEANUP_ENABLED", "true"))
	if err != nil {
		enabled = true
	}
	days, err := strconv.Atoi(getEnv("ERROR_LOG_RETENTION_DAYS", "30"))
	if err != nil || days < 1 || days > 3650 {
		days = 30
	}
	return StorageConfig{CleanupEnabled: enabled, ErrorLogDays: days}
}

func getEnv(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	if value := strings.TrimSpace(envFileValues[key]); value != "" {
		return value
	}
	return fallback
}

func ensureEnvFile() string {
	for _, candidate := range candidateEnvPaths() {
		values, ok := readEnvFile(candidate)
		if !ok {
			continue
		}
		envFileValues = values
		return candidate
	}

	target := preferredEnvPath()
	if target == "" {
		return ""
	}
	if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
		return ""
	}
	if _, err := os.Stat(target); err == nil {
		return target
	}
	if err := os.WriteFile(target, []byte(defaultEnvContent()), 0600); err != nil {
		return ""
	}
	values, ok := readEnvFile(target)
	if ok {
		envFileValues = values
	}
	return target
}

// persistEnvValue inserts or updates one unquoted .env value while preserving
// all surrounding configuration and comments. It is only used for a generated
// JWT secret when neither process environment nor .env configured one.
func persistEnvValue(path, key, value string) error {
	if strings.TrimSpace(path) == "" {
		return fmt.Errorf("no writable .env path")
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	lines := strings.Split(strings.ReplaceAll(string(content), "\r\n", "\n"), "\n")
	prefix := key + "="
	found := false
	for i, line := range lines {
		trimmed := strings.TrimSpace(strings.TrimPrefix(line, "export "))
		if !strings.HasPrefix(trimmed, prefix) {
			continue
		}
		lines[i] = prefix + value
		found = true
		break
	}
	if !found {
		if len(lines) > 0 && lines[len(lines)-1] == "" {
			lines = lines[:len(lines)-1]
		}
		lines = append(lines, prefix+value)
	}

	updated := strings.Join(lines, "\n")
	if !strings.HasSuffix(updated, "\n") {
		updated += "\n"
	}
	if err := os.WriteFile(path, []byte(updated), 0600); err != nil {
		return err
	}
	if envFileValues == nil {
		envFileValues = map[string]string{}
	}
	envFileValues[key] = value
	return nil
}

func candidateEnvPaths() []string {
	paths := make([]string, 0, 4)
	seen := map[string]struct{}{}
	add := func(path string) {
		if path == "" {
			return
		}
		path = filepath.Clean(path)
		if _, ok := seen[path]; ok {
			return
		}
		seen[path] = struct{}{}
		paths = append(paths, path)
	}

	if cwd, err := os.Getwd(); err == nil {
		add(filepath.Join(cwd, ".env"))
	}
	if exePath, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exePath)
		add(filepath.Join(exeDir, ".env"))
		add(filepath.Join(filepath.Dir(exeDir), ".env"))
	}
	return paths
}

func preferredEnvPath() string {
	if cwd, err := os.Getwd(); err == nil {
		return filepath.Join(cwd, ".env")
	}
	return ""
}

func readEnvFile(path string) (map[string]string, bool) {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return nil, false
	}

	file, err := os.Open(path)
	if err != nil {
		return nil, false
	}
	defer file.Close()

	result := map[string]string{}
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(strings.TrimPrefix(scanner.Text(), "\ufeff"))
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "export ") {
			line = strings.TrimSpace(strings.TrimPrefix(line, "export "))
		}
		idx := strings.Index(line, "=")
		if idx <= 0 {
			continue
		}

		key := strings.TrimSpace(line[:idx])
		value := strings.TrimSpace(line[idx+1:])
		if len(value) >= 2 {
			if strings.HasPrefix(value, "\"") && strings.HasSuffix(value, "\"") {
				value = value[1 : len(value)-1]
			}
			if strings.HasPrefix(value, "'") && strings.HasSuffix(value, "'") {
				value = value[1 : len(value)-1]
			}
		}
		result[key] = value
	}

	return result, scanner.Err() == nil
}

func defaultEnvContent() string {
	secret, _ := generateJWTSecret()
	return strings.Join([]string{
		"# Only database settings are required here.",
		"# Other defaults follow the Java backend: SERVER_PORT=8080, API_PREFIX=/api.",
		"DB_HOST=localhost",
		"DB_PORT=3306",
		"DB_NAME=ai_novel",
		"DB_USERNAME=root",
		"DB_PASSWORD=root",
		"JWT_SECRET=" + secret,
		"# Clean system logs and old diagnostic snapshots; preserve user content.",
		"STORAGE_CLEANUP_ENABLED=true",
		"ERROR_LOG_RETENTION_DAYS=30",
		"",
	}, "\n")
}

func generateJWTSecret() (string, error) {
	buf := make([]byte, 48)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}
