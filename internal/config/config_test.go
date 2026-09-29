package config

import (
	"testing"

	"github.com/rs/zerolog"
)

func TestLoadParsesLogLevel(t *testing.T) {
	t.Setenv("SEIGO_LOG_LEVEL", "debug")

	loaded, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if loaded.LogLevel != zerolog.DebugLevel {
		t.Fatalf("LogLevel = %s, want debug", loaded.LogLevel)
	}
}

func TestLoadRejectsInvalidLogLevel(t *testing.T) {
	t.Setenv("SEIGO_LOG_LEVEL", "verbose")

	if _, err := Load(); err == nil {
		t.Fatal("Load() error = nil, want invalid log level error")
	}
}

func TestLoadOIDCEnvironmentIsCompleteAndExclusive(t *testing.T) {
	t.Setenv("SEIGO_OIDC_ISSUER_URL", "https://identity.example/realms/seigo")
	if _, err := Load(); err == nil {
		t.Fatal("partial OIDC configuration must fail instead of falling back")
	}
	t.Setenv("SEIGO_OIDC_CLIENT_ID", "seigo")
	t.Setenv("SEIGO_OIDC_CLIENT_SECRET", "test-secret")
	t.Setenv("SEIGO_OIDC_SUBJECT", "administrator-id")
	t.Setenv("SEIGO_OIDC_PUBLIC_URL", "https://seigo.example")
	t.Setenv("SEIGO_PASSWORD_LOGIN_ENABLED", "false")
	loaded, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.AuthEnvironment == nil || loaded.AuthEnvironment.PasswordEnabled || loaded.AuthEnvironment.OIDC.Subject != "administrator-id" {
		t.Fatal("complete environment must select the configured identity and OIDC-only login")
	}
}
