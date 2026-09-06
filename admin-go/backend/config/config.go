package config

import (
	"bufio"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Server   ServerConfig
	Database DatabaseConfig
	JWT      JWTConfig
}

type ServerConfig struct {
	Port int
}

type DatabaseConfig struct {
	DSN string
}

type JWTConfig struct {
	Secret     string
	Expiration int64 // milliseconds
}

var envFileValues = map[string]string{}

func Load() *Config {
	envPath := ensureEnvFile()
	if envPath != "" {
		log.Printf("Admin config env file: %s", envPath)
	}

	port, _ := strconv.Atoi(getEnv("SERVER_PORT", "8081"))
	jwtExp, _ := strconv.ParseInt(getEnv("JWT_EXPIRATION", "86400000"), 10, 64)

	dbHost := getEnv("DB_HOST", "127.0.0.1")
	dbPort := getEnv("DB_PORT", "3306")
	dbName := getEnv("DB_NAME", "ai_novel")
	dbUser := getEnv("DB_USER", "root")
	dbPass := getEnv("DB_PASS", "root")

	dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?charset=utf8mb4&parseTime=True&loc=Local",
		dbUser, dbPass, dbHost, dbPort, dbName)

	cfg := &Config{
		Server:   ServerConfig{Port: port},
		Database: DatabaseConfig{DSN: dsn},
		JWT: JWTConfig{
			Secret:     getEnv("JWT_SECRET", ""),
			Expiration: jwtExp,
		},
	}
	if strings.TrimSpace(cfg.JWT.Secret) == "" {
		cfg.JWT.Secret = mustRuntimeSecret()
		log.Printf("WARNING: JWT_SECRET is empty; using an in-memory secret for this process. Set JWT_SECRET in .env before deploying.")
	}

	log.Printf("Config loaded: port=%d, db=%s:%s/%s", port, dbHost, dbPort, dbName)
	return cfg
}

func getEnv(key, defaultVal string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	if v := strings.TrimSpace(envFileValues[key]); v != "" {
		return v
	}
	return defaultVal
}

func ensureEnvFile() string {
	candidates := candidateEnvPaths()
	for _, path := range candidates {
		values, ok := readEnvFile(path)
		if !ok {
			continue
		}
		envFileValues = values
		applyEnvFileValues(values)
		return path
	}

	target := preferredEnvPath()
	if target == "" {
		return ""
	}
	if err := writeDefaultEnvFile(target); err != nil {
		log.Printf("Failed to create default .env file at %s: %v", target, err)
		return ""
	}

	values, ok := readEnvFile(target)
	if ok {
		envFileValues = values
		applyEnvFileValues(values)
	}
	log.Printf("Created default .env file at %s", target)
	return target
}

func applyEnvFileValues(values map[string]string) {
	for key, value := range values {
		if strings.TrimSpace(os.Getenv(key)) != "" {
			continue
		}
		_ = os.Setenv(key, strings.TrimSpace(value))
	}
}

func candidateEnvPaths() []string {
	paths := make([]string, 0, 5)
	seen := map[string]struct{}{}

	add := func(path string) {
		if path == "" {
			return
		}
		clean := filepath.Clean(path)
		if _, exists := seen[clean]; exists {
			return
		}
		seen[clean] = struct{}{}
		paths = append(paths, clean)
	}

	if cwd, err := os.Getwd(); err == nil && cwd != "" {
		add(filepath.Join(cwd, ".env"))
		add(filepath.Join(filepath.Dir(cwd), ".env"))
		add(filepath.Join(filepath.Dir(filepath.Dir(cwd)), ".env"))
	}

	if exeDir := executableDir(); exeDir != "" {
		add(filepath.Join(exeDir, ".env"))
		add(filepath.Join(filepath.Dir(exeDir), ".env"))
	}

	return paths
}

func preferredEnvPath() string {
	if cwd, err := os.Getwd(); err == nil && cwd != "" && !isTemporaryBuildDir(cwd) {
		return filepath.Join(cwd, ".env")
	}
	if exeDir := executableDir(); exeDir != "" {
		return filepath.Join(exeDir, ".env")
	}
	return ""
}

func executableDir() string {
	exePath, err := os.Executable()
	if err != nil || exePath == "" {
		return ""
	}
	return filepath.Dir(exePath)
}

func isTemporaryBuildDir(path string) bool {
	lower := strings.ToLower(filepath.Clean(path))
	return strings.Contains(lower, "go-build") || strings.Contains(lower, strings.ToLower(os.TempDir()))
}

func readEnvFile(path string) (map[string]string, bool) {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return nil, false
	}

	file, err := os.Open(path)
	if err != nil {
		log.Printf("Failed to open .env file %s: %v", path, err)
		return nil, false
	}
	defer file.Close()

	values := make(map[string]string)
	scanner := bufio.NewScanner(file)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := strings.TrimSpace(strings.TrimPrefix(scanner.Text(), "\ufeff"))
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "export ") {
			line = strings.TrimSpace(strings.TrimPrefix(line, "export "))
		}

		idx := strings.Index(line, "=")
		if idx <= 0 {
			log.Printf("Ignoring invalid .env line %d in %s", lineNo, path)
			continue
		}

		key := strings.TrimSpace(line[:idx])
		value := strings.TrimSpace(line[idx+1:])
		if key == "" {
			continue
		}

		if len(value) >= 2 {
			if (strings.HasPrefix(value, "\"") && strings.HasSuffix(value, "\"")) ||
				(strings.HasPrefix(value, "'") && strings.HasSuffix(value, "'")) {
				value = value[1 : len(value)-1]
			}
		}

		values[key] = value
	}

	if err := scanner.Err(); err != nil {
		log.Printf("Failed to read .env file %s: %v", path, err)
		return nil, false
	}

	return values, true
}

func writeDefaultEnvFile(path string) error {
	if _, err := os.Stat(path); err == nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(defaultEnvContent()), 0644)
}

func defaultEnvContent() string {
	secret, err := generateJWTSecret()
	if err != nil {
		log.Printf("Failed to generate JWT_SECRET for default .env: %v", err)
		secret = ""
	}
	return strings.Join([]string{
		"# Admin Go backend environment config",
		"# This file can live in the same directory as the executable",
		"",
		"SERVER_PORT=8081",
		"DB_HOST=127.0.0.1",
		"DB_PORT=3306",
		"DB_NAME=ai_novel",
		"DB_USER=root",
		"DB_PASS=root",
		"JWT_SECRET=" + secret,
		"JWT_EXPIRATION=86400000",
		"# Optional first-run admin password. If left blank, a random password is logged once.",
		"ADMIN_INITIAL_PASSWORD=",
		"# Optional bcrypt hash override for the first-run admin account.",
		"ADMIN_INITIAL_PASSWORD_HASH=",
		"",
	}, "\n")
}

func mustRuntimeSecret() string {
	secret, err := generateJWTSecret()
	if err != nil {
		log.Printf("Failed to generate runtime JWT_SECRET: %v", err)
		return fmt.Sprintf("runtime-secret-%d", time.Now().UnixNano())
	}
	return secret
}

func generateJWTSecret() (string, error) {
	buf := make([]byte, 48)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}
