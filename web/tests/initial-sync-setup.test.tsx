import { describe, expect, test } from "bun:test";
import { renderToStaticMarkup } from "react-dom/server";
import type { Person } from "../src/lib/api";
import { InitialSyncSetup } from "../src/pages/SyncPage";

const person: Person = {
  id: "person-1", name: "Alex", created_at: "2026-01-01T12:00:00Z", updated_at: "2026-01-01T12:00:00Z",
  mappings: [
    {
      id: "mapping-1", person_id: "person-1", created_at: "2026-01-01T12:00:00Z",
      account: {
        id: "plex-account", connection_id: "plex", connection_name: "Plex", provider_kind: "plex", remote_id: "alex",
        name: "Alex", is_administrator: false, is_disabled: false, credential_state: "connection",
        sync_direction: "send_only", sync_direction_override: null, last_seen_at: "2026-01-01T12:00:00Z",
      },
    },
    {
      id: "mapping-2", person_id: "person-1", created_at: "2026-01-01T12:00:00Z",
      account: {
        id: "jellyfin-account", connection_id: "jellyfin", connection_name: "Jellyfin", provider_kind: "jellyfin", remote_id: "alex",
        name: "Alex", is_administrator: false, is_disabled: false, credential_state: "connection",
        sync_direction: "send_receive", sync_direction_override: null, last_seen_at: "2026-01-01T12:00:00Z",
      },
    },
  ],
};

function renderSetup(startingAccountID: string, busy = false) {
  return renderToStaticMarkup(<InitialSyncSetup busy={busy} onPreview={() => {}} onSelectPerson={() => {}} onSelectStartingAccount={() => {}} people={[person]} personID={person.id} preparing={false} startingAccountID={startingAccountID} />);
}

describe("InitialSyncSetup", () => {
  test("allows a send-only source to supply a receiving account", () => {
    const html = renderSetup("plex-account");

    expect(html).toContain("To linked users");
    expect(html).toContain("<li><strong>Jellyfin</strong> - Alex</li>");
    expect(html).not.toContain("No users can receive changes");
    expect(html.match(/<button\b[^>]*>/)?.[0]).not.toContain("disabled");
  });

  test("keeps the destination context and disables preview when every other account is send-only", () => {
    const html = renderSetup("jellyfin-account");

    expect(html).toContain("To linked users");
    expect(html).toContain("No users can receive changes");
    expect(html).not.toContain("<li>");
    expect(html.match(/<button\b[^>]*>/)?.[0]).toContain("disabled");
  });

  test.each(["", "unlinked-account"])("requires a current source before showing destinations: %s", (startingAccountID) => {
    const html = renderSetup(startingAccountID);

    expect(html).toContain("Select a starting server first");
    expect(html).not.toContain("<li>");
    expect(html.match(/<button\b[^>]*>/)?.[0]).toContain("disabled");
  });

  test("disables another preview while work is active", () => {
    expect(renderSetup("plex-account", true).match(/<button\b[^>]*>/)?.[0]).toContain("disabled");
  });
});
