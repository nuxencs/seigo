package config

import (
	"os"
	"path/filepath"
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

func TestLoadReadsSecretsFromFiles(t *testing.T) {
	directory := t.TempDir()
	write := func(name, contents string) string {
		path := filepath.Join(directory, name)
		if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	t.Setenv("SEIGO_DATABASE_URL_FILE", write("database-url", "postgres://seigo:secret@db/seigo\n"))
	t.Setenv("SEIGO_OIDC_CLIENT_SECRET_FILE", write("client-secret", "file-secret\r\n"))
	t.Setenv("SEIGO_OIDC_ISSUER_URL", "https://identity.example/realms/seigo")
	t.Setenv("SEIGO_OIDC_CLIENT_ID", "seigo")
	t.Setenv("SEIGO_OIDC_SUBJECT", "administrator-id")
	t.Setenv("SEIGO_OIDC_PUBLIC_URL", "https://seigo.example")

	loaded, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if loaded.DatabaseURL != "postgres://seigo:secret@db/seigo" {
		t.Fatalf("DatabaseURL = %q, want file value without newline", loaded.DatabaseURL)
	}
	if loaded.AuthEnvironment == nil || loaded.AuthEnvironment.OIDC.ClientSecret != "file-secret" {
		t.Fatal("client secret must come from SEIGO_OIDC_CLIENT_SECRET_FILE without the trailing newline")
	}
}

func TestLoadRejectsInvalidSecretFiles(t *testing.T) {
	directory := t.TempDir()
	empty := filepath.Join(directory, "empty")
	if err := os.WriteFile(empty, []byte("\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name string
		env  map[string]string
	}{
		{"both database variables", map[string]string{"SEIGO_DATABASE_URL": "sqlite://./seigo.db", "SEIGO_DATABASE_URL_FILE": empty}},
		{"missing database file", map[string]string{"SEIGO_DATABASE_URL_FILE": filepath.Join(directory, "missing")}},
		{"empty database file", map[string]string{"SEIGO_DATABASE_URL_FILE": empty}},
		{"both client secret variables", map[string]string{"SEIGO_OIDC_CLIENT_SECRET": "secret", "SEIGO_OIDC_CLIENT_SECRET_FILE": empty}},
		{"empty client secret file", map[string]string{"SEIGO_OIDC_CLIENT_SECRET_FILE": empty}},
	} {
		t.Run(test.name, func(t *testing.T) {
			for key, value := range test.env {
				t.Setenv(key, value)
			}
			if _, err := Load(); err == nil {
				t.Fatal("Load() error = nil, want rejected secret configuration")
			}
		})
	}
}

func TestClientSecretFileAloneSelectsEnvironmentConfiguration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "client-secret")
	if err := os.WriteFile(path, []byte("file-secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SEIGO_OIDC_CLIENT_SECRET_FILE", path)
	if _, err := Load(); err == nil {
		t.Fatal("a secret file without the remaining OIDC variables must fail instead of being ignored")
	}
}
