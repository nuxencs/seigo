package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/nuxencs/seigo/internal/auth"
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
	Address         string
	DatabaseURL     string
	SessionTTL      time.Duration
	CookieSecure    bool
	SecretKeyFile   string
	LogLevel        zerolog.Level
	AuthEnvironment *auth.LoginConfig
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

	authentication, err := loadAuthentication()
	if err != nil {
		return Config{}, err
	}
	config.AuthEnvironment = authentication
	return config, nil
}

func loadAuthentication() (*auth.LoginConfig, error) {
	keys := []string{"SEIGO_OIDC_ISSUER_URL", "SEIGO_OIDC_CLIENT_ID", "SEIGO_OIDC_CLIENT_SECRET", "SEIGO_OIDC_SUBJECT", "SEIGO_OIDC_PUBLIC_URL", "SEIGO_OIDC_NAME", "SEIGO_PASSWORD_LOGIN_ENABLED"}
	present := false
	for _, key := range keys {
		if _, exists := os.LookupEnv(key); exists {
			present = true
		}
	}
	if !present {
		return nil, nil
	}
	config := &auth.LoginConfig{PasswordEnabled: true, OIDC: &auth.OIDCConfig{
		Name:         valueOrDefault("SEIGO_OIDC_NAME", "OpenID Connect"),
		IssuerURL:    strings.TrimSpace(os.Getenv("SEIGO_OIDC_ISSUER_URL")),
		ClientID:     strings.TrimSpace(os.Getenv("SEIGO_OIDC_CLIENT_ID")),
		ClientSecret: os.Getenv("SEIGO_OIDC_CLIENT_SECRET"),
		Subject:      os.Getenv("SEIGO_OIDC_SUBJECT"),
		PublicURL:    strings.TrimSpace(os.Getenv("SEIGO_OIDC_PUBLIC_URL")),
	}}
	if raw, exists := os.LookupEnv("SEIGO_PASSWORD_LOGIN_ENABLED"); exists {
		value, err := strconv.ParseBool(raw)
		if err != nil {
			return nil, fmt.Errorf("SEIGO_PASSWORD_LOGIN_ENABLED must be true or false")
		}
		config.PasswordEnabled = value
	}
	if err := config.OIDC.Validate(true); err != nil {
		return nil, fmt.Errorf("invalid environment authentication configuration: %w", err)
	}
	return config, nil
}

func valueOrDefault(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}
