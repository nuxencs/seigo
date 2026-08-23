package logging

import (
	"bytes"
	"encoding/json/v2"
	"testing"

	"github.com/rs/zerolog"
)

func TestNewCreatesLeveledStructuredLogger(t *testing.T) {
	var output bytes.Buffer
	logger := New(&output, zerolog.InfoLevel)

	logger.Debug().Msg("hidden")
	logger.Info().Str("component", "test").Msg("ready")

	var event map[string]any
	if err := json.Unmarshal(output.Bytes(), &event); err != nil {
		t.Fatalf("decode log event: %v", err)
	}
	if event["level"] != "info" || event["component"] != "test" || event["message"] != "ready" {
		t.Fatalf("log event = %#v", event)
	}
	if _, found := event["service"]; found {
		t.Fatalf("log event has redundant service field: %#v", event)
	}
	if event["time"] == nil {
		t.Fatalf("log event has no timestamp: %#v", event)
	}
}
