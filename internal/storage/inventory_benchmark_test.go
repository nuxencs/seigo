package storage

import (
	"context"
	"os"
	"testing"

	"github.com/nuxencs/seigo/internal/inventory"
)

func BenchmarkInventoryPages(b *testing.B) {
	databasePath := os.Getenv("SEIGO_BENCHMARK_DATABASE")
	if databasePath == "" {
		b.Skip("set SEIGO_BENCHMARK_DATABASE to an isolated SQLite database copy")
	}
	store, err := Open(context.Background(), "sqlite://"+databasePath)
	if err != nil {
		b.Fatalf("Open() error = %v", err)
	}
	b.Cleanup(func() { _ = store.Close() })
	ctx := context.Background()
	matched := inventory.PageRequest{View: inventory.PageViewMatched, Limit: 50, SkipSummary: true}
	first, err := store.InventoryPage(ctx, matched)
	if err != nil {
		b.Fatalf("InventoryPage() error = %v", err)
	}
	last := matched
	last.Offset = max(0, first.Pagination.Total-first.Pagination.Limit)

	benchmarks := []struct {
		name string
		run  func() error
	}{
		{name: "summary", run: func() error { _, err := store.InventorySummary(ctx, ""); return err }},
		{name: "matched_first", run: func() error { _, err := store.InventoryPage(ctx, matched); return err }},
		{name: "matched_last", run: func() error { _, err := store.InventoryPage(ctx, last); return err }},
		{name: "needs_review", run: func() error {
			_, err := store.InventoryPage(ctx, inventory.PageRequest{View: inventory.PageViewReview, Limit: 50, SkipSummary: true})
			return err
		}},
		{name: "unmatched", run: func() error {
			_, err := store.InventoryPage(ctx, inventory.PageRequest{View: inventory.PageViewUnmatched, Limit: 50, SkipSummary: true})
			return err
		}},
	}
	for _, benchmark := range benchmarks {
		b.Run(benchmark.name, func(b *testing.B) {
			for range b.N {
				if err := benchmark.run(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkInventoryViews(b *testing.B) {
	databasePath := os.Getenv("SEIGO_BENCHMARK_DATABASE")
	if databasePath == "" {
		b.Skip("set SEIGO_BENCHMARK_DATABASE to an isolated SQLite database copy")
	}
	store, err := Open(context.Background(), "sqlite://"+databasePath)
	if err != nil {
		b.Fatalf("Open() error = %v", err)
	}
	b.Cleanup(func() { _ = store.Close() })
	ctx := context.Background()
	benchmarks := []struct {
		name string
		run  func() error
	}{
		{name: "full", run: func() error { _, err := store.InventoryView(ctx); return err }},
		{name: "playback", run: func() error { _, err := store.PlaybackInventory(ctx, ""); return err }},
	}
	for _, benchmark := range benchmarks {
		b.Run(benchmark.name, func(b *testing.B) {
			for range b.N {
				if err := benchmark.run(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
