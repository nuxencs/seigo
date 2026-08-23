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
