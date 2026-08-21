package secrets

import (
	"bytes"
	"testing"
)

func TestSealRoundTripAndPurposeBinding(t *testing.T) {
	t.Parallel()

	manager, err := New(bytes.Repeat([]byte{0x42}, keyLength))
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	sealed, err := manager.Seal("provider-token", "connection:alpha")
	if err != nil {
		t.Fatalf("Seal() error = %v", err)
	}
	opened, err := manager.Open(sealed, "connection:alpha")
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	if opened != "provider-token" {
		t.Fatalf("Open() = %q, want provider-token", opened)
	}
	if _, err := manager.Open(sealed, "connection:other"); err == nil {
		t.Fatal("Open() with different purpose error = nil, want error")
	}
}
