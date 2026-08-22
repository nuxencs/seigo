package storage

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/nuxencs/seigo/internal/inventory"
)

func TestLookupAccountItemsAcceptsLargeActivityLookup(t *testing.T) {
	t.Parallel()
	store, err := Open(context.Background(), "sqlite://"+filepath.Join(t.TempDir(), "seigo.db"))
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	canonicalIDs := make([]string, 40_000)
	for index := range canonicalIDs {
		canonicalIDs[index] = fmt.Sprintf("canonical-%d", index)
	}
	items, err := store.LookupAccountItems(context.Background(), inventory.LookupRequest{CanonicalIDs: canonicalIDs})
	if err != nil {
		t.Fatalf("LookupAccountItems() error = %v", err)
	}
	if len(items) != 0 {
		t.Fatalf("LookupAccountItems() returned %d items, want 0", len(items))
	}
}
