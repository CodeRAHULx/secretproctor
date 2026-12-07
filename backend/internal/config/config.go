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
	Env               string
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

	appEnv := strings.ToLower(env("APP_ENV", env("NODE_ENV", "development")))
	defaultHost := "127.0.0.1"
	if appEnv == "production" {
		defaultHost = "0.0.0.0"
	}

	cfg := Config{
		Env:               appEnv,
		Port:              env("PORT", "3000"),
		Host:              env("HOST", defaultHost),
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
	const devSecret = "securemeet-local-development-only-secret"
	if secret := os.Getenv("SESSION_SECRET"); secret != "" {
		cfg.SessionSecret = []byte(secret)
	} else if appEnv == "production" {
		return cfg, errors.New("SESSION_SECRET must be set in production")
	} else {
		cfg.SessionSecret = []byte(devSecret)
	}
	if len(cfg.SessionSecret) < 32 {
		return cfg, errors.New("SESSION_SECRET must contain at least 32 characters")
	}
	if appEnv == "production" && string(cfg.SessionSecret) == devSecret {
		return cfg, errors.New("SESSION_SECRET must not use the development default in production")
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
