package config

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

type Config struct {
	Port              string
	Host              string
	SessionSecret     []byte
	FrontendURL       string
	AllowedOrigins    map[string]bool
	GoogleClientID    string
	GoogleSecret      string
	GoogleRedirectURI string
	RedisURL          string
	AuditDir          string
	FrontendDir       string
	DetectorPath      string
}

func Load() (Config, error) {
	if err := loadDotEnv(".env"); err != nil {
		return Config{}, err
	}

	cfg := Config{
		Port:              env("PORT", "3000"),
		Host:              env("HOST", "127.0.0.1"),
		FrontendURL:       strings.TrimRight(env("FRONTEND_URL", "http://localhost:5173"), "/"),
		GoogleClientID:    os.Getenv("GOOGLE_CLIENT_ID"),
		GoogleSecret:      os.Getenv("GOOGLE_CLIENT_SECRET"),
		GoogleRedirectURI: os.Getenv("GOOGLE_REDIRECT_URI"),
		RedisURL:          strings.TrimSpace(os.Getenv("REDIS_URL")),
		AuditDir:          env("AUDIT_LOGS_DIR", filepath.Join("backend", "logs")),
		FrontendDir:       env("FRONTEND_DIST", filepath.Join("frontend", "dist")),
		DetectorPath:      env("DETECTOR_PATH", filepath.Join("native", "bin", detectorName())),
		AllowedOrigins:    make(map[string]bool),
	}
	for _, origin := range strings.Split(os.Getenv("ALLOWED_ORIGINS"), ",") {
		if origin = strings.TrimRight(strings.TrimSpace(origin), "/"); origin != "" {
			cfg.AllowedOrigins[origin] = true
		}
	}
	if cfg.FrontendURL != "" {
		cfg.AllowedOrigins[cfg.FrontendURL] = true
	}
	if secret := os.Getenv("SESSION_SECRET"); secret != "" {
		cfg.SessionSecret = []byte(secret)
	} else {
		cfg.SessionSecret = []byte("securemeet-local-development-only-secret")
	}
	if len(cfg.SessionSecret) < 32 {
		return cfg, errors.New("SESSION_SECRET must contain at least 32 characters")
	}
	if cfg.GoogleRedirectURI == "" {
		cfg.GoogleRedirectURI = "http://localhost:3000/api/auth/google/callback"
	}
	cfg.AllowedOrigins["http://localhost:3000"] = true
	cfg.AllowedOrigins["http://localhost:5173"] = true
	return cfg, nil
}

func loadDotEnv(path string) error {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("open %s: %w", path, err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if !ok || key == "" {
			continue
		}
		value = strings.Trim(value, `"'`)
		if _, exists := os.LookupEnv(key); !exists {
			if err := os.Setenv(key, value); err != nil {
				return fmt.Errorf("load %s: %w", key, err)
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	return nil
}

func detectorName() string {
	if runtime.GOOS == "windows" {
		return "display_affinity_detector.exe"
	}
	return "display_affinity_detector"
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
