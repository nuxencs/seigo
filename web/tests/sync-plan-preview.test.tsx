import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { describe, expect, test } from "bun:test";
import { renderToStaticMarkup } from "react-dom/server";
import { SyncPlanPreview } from "../src/components/SyncPlanPreview";
import type { AccountItem, SyncMutationPage, SyncPlan } from "../src/lib/api";

const plan: SyncPlan = {
  id: "plan-1", person_id: "person-1", person_name: "Alex", baseline_account_id: "account-1",
  baseline_name: "Jellyfin - Alex", status: "preview", created_at: "2026-01-01T12:00:00Z", mutation_count: 10_000,
};

const destination: AccountItem = {
  id: "item-1", server_item_id: "server-item-1", person_id: "person-1", person_name: "Alex",
  remote_account_id: "account-2", account_name: "Alex", library_id: "library-1", connection_id: "server-2",
  connection_name: "Plex", provider_kind: "plex", remote_id: "remote-1", media_type: "movie", title: "Example movie",
  direct_ids: [], series_ids: [], playback: { status: "unwatched", position_ms: 0, duration_ms: 120_000 },
  scanned_at: "2026-01-01T12:00:00Z", match_status: "automatic", match_reason: "Shared provider ID",
};

function renderPreview(client: QueryClient) {
  return renderToStaticMarkup(<QueryClientProvider client={client}><SyncPlanPreview applying={false} baselineName="Jellyfin - Alex" busy={false} onApply={() => {}} onSelectItem={() => {}} plan={plan} /></QueryClientProvider>);
}

describe("SyncPlanPreview", () => {
  test("reviews a large plan through one page while applying remains plan-wide", () => {
    const client = new QueryClient();
    const page: SyncMutationPage = {
      pagination: { total: 10_000, limit: 50, offset: 0 },
      mutations: Array.from({ length: 50 }, (_, index) => ({
        id: `mutation-${index}`, plan_id: plan.id, idempotency_key: `key-${index}`, canonical_id: `canonical-${index}`,
        destination: { ...destination, id: `item-${index}` }, from: destination.playback,
        to: { ...destination.playback, status: "watched" }, state: "pending",
      })),
    };
    client.setQueryData(["sync-plan-mutations", plan.id, 0], page);

    const html = renderPreview(client);

    expect((html.match(/class="detail-trigger detail-trigger--strong"/g) ?? []).length).toBe(50);
    expect(html).toContain("Apply changes");
    expect(html).toContain(`${plan.mutation_count.toLocaleString()} changes`);
    expect(html).toContain("1-50 of 10000");
    expect(html).toContain("of 200");
    expect(html).toContain("From Jellyfin - Alex");
    expect(html.match(/<button\b[^>]*>/)?.[0]).not.toContain("disabled");
    client.clear();
  });

  test("does not present an unloaded page as an empty plan", () => {
    const client = new QueryClient();

    const html = renderPreview(client);

    expect(html).toContain("Loading changes");
    expect(html).not.toContain("Nothing needs to change");
    expect(html.match(/<button\b[^>]*>/)?.[0]).toContain("disabled");
    client.clear();
  });
});
