import { describe, expect, test } from "bun:test";
import { QueryClient, QueryObserver } from "@tanstack/react-query";
import type { InventoryView } from "../src/lib/api";
import { refreshAfterInventoryScan, refreshAfterMatchConfigurationChange, withInventoryScanStatus } from "../src/lib/inventory-cache";

const runningView = {
  summary: { items: 1, matched: 1, suggested: 0, conflicts: 0, unmatched: 0 },
  items: [],
  candidates: [],
  pagination: { offset: 0, limit: 50, total: 1 },
  scan: { state: "running", started_at: "2026-08-22T12:00:00Z" },
} satisfies InventoryView;

describe("withInventoryScanStatus", () => {
  test("replaces a stale running state after another view observes completion", () => {
    const completed = { state: "completed", started_at: "2026-08-22T12:00:00Z", completed_at: "2026-08-22T12:02:00Z" } as const;

    expect(withInventoryScanStatus(runningView, completed)?.scan).toEqual(completed);
  });

  test("keeps the cached object stable when the status did not change", () => {
    expect(withInventoryScanStatus(runningView, runningView.scan)).toBe(runningView);
  });
});

describe("refreshAfterMatchConfigurationChange", () => {
  test("removes every cached inventory view and invalidates the overview", async () => {
    const queryClient = new QueryClient();
    queryClient.setQueryData(["inventory", "review", "all", "", 0], { summary: { items: 9 } });
    queryClient.setQueryData(["inventory", "matched", "movie", "", 0], { summary: { items: 7 } });
    queryClient.setQueryData(["overview"], { inventory: { items: 9 } });

    await refreshAfterMatchConfigurationChange(queryClient);

    expect(queryClient.getQueriesData({ queryKey: ["inventory"] })).toEqual([]);
    expect(queryClient.getQueryState(["overview"])?.isInvalidated).toBe(true);
  });
});

describe("refreshAfterInventoryScan", () => {
  test("keeps the active view and removes stale inactive views", async () => {
    const queryClient = new QueryClient();
    const activeKey = ["inventory", "review", "all", "", 0] as const;
    const inactiveKey = ["inventory", "matched", "all", "", 0] as const;
    const activeView = { ...runningView, summary: { ...runningView.summary, items: 36_033 } };
    queryClient.setQueryData(activeKey, activeView);
    queryClient.setQueryData(inactiveKey, { ...runningView, summary: { ...runningView.summary, items: 0 } });
    queryClient.setQueryData(["overview"], { inventory: { items: 0 } });
    const observer = new QueryObserver(queryClient, {
      queryKey: activeKey,
      queryFn: () => Promise.resolve(activeView),
      staleTime: Number.POSITIVE_INFINITY,
    });
    const unsubscribe = observer.subscribe(() => undefined);

    await refreshAfterInventoryScan(queryClient);

    expect(queryClient.getQueryData(activeKey)).toEqual(activeView);
    expect(queryClient.getQueryData(inactiveKey)).toBeUndefined();
    expect(queryClient.getQueryState(["overview"])?.isInvalidated).toBe(true);
    unsubscribe();
  });
});
