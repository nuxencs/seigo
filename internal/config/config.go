package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/rs/zerolog"
)

const (
	defaultAddress     = "127.0.0.1:7346"
	defaultDatabaseURL = "sqlite://./seigo.db"
	defaultKeyFile     = "./seigo.key"
	defaultSessionTTL  = 7 * 24 * time.Hour
	minimumSessionTTL  = time.Hour
	maximumSessionTTL  = 30 * 24 * time.Hour
)

type Config struct {
	Address       string
	DatabaseURL   string
	SessionTTL    time.Duration
	CookieSecure  bool
	SecretKeyFile string
	LogLevel      zerolog.Level
}

func Load() (Config, error) {
	config := Config{
		Address:       valueOrDefault("SEIGO_ADDR", defaultAddress),
		DatabaseURL:   valueOrDefault("SEIGO_DATABASE_URL", defaultDatabaseURL),
		SessionTTL:    defaultSessionTTL,
		SecretKeyFile: valueOrDefault("SEIGO_SECRET_KEY_FILE", defaultKeyFile),
		LogLevel:      zerolog.InfoLevel,
	}

	if raw := strings.TrimSpace(os.Getenv("SEIGO_LOG_LEVEL")); raw != "" {
		level, err := zerolog.ParseLevel(raw)
		if err != nil {
			return Config{}, fmt.Errorf("parse SEIGO_LOG_LEVEL: %w", err)
		}
		config.LogLevel = level
	}

	if raw := strings.TrimSpace(os.Getenv("SEIGO_SESSION_TTL")); raw != "" {
		ttl, err := time.ParseDuration(raw)
		if err != nil {
			return Config{}, fmt.Errorf("parse SEIGO_SESSION_TTL: %w", err)
		}
		if ttl < minimumSessionTTL || ttl > maximumSessionTTL {
			return Config{}, fmt.Errorf("SEIGO_SESSION_TTL must be between %s and %s", minimumSessionTTL, maximumSessionTTL)
		}
		config.SessionTTL = ttl
	}

	if raw := strings.TrimSpace(os.Getenv("SEIGO_COOKIE_SECURE")); raw != "" {
		secure, err := strconv.ParseBool(raw)
		if err != nil {
			return Config{}, fmt.Errorf("parse SEIGO_COOKIE_SECURE: %w", err)
		}
		config.CookieSecure = secure
	}

	if !strings.HasPrefix(config.DatabaseURL, "sqlite://") &&
		!strings.HasPrefix(config.DatabaseURL, "postgres://") &&
		!strings.HasPrefix(config.DatabaseURL, "postgresql://") {
		return Config{}, fmt.Errorf("SEIGO_DATABASE_URL must use sqlite, postgres, or postgresql scheme")
	}

	return config, nil
}

func valueOrDefault(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}
