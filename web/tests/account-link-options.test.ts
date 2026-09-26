import { describe, expect, test } from "bun:test";
import { accountLinkGroups } from "../src/lib/account-link-options";
import type { Person, RemoteAccount } from "../src/lib/api";

function account(id: string, server: string, name = id): RemoteAccount {
  return { id, connection_id: server, connection_name: server, remote_id: id, name, is_administrator: false, is_disabled: false, credential_state: "connection", sync_direction: "send_receive", sync_direction_override: null, last_seen_at: "" };
}

function person(id: string, accounts: RemoteAccount[] = []): Person {
  return { id, name: id, created_at: "", updated_at: "", mappings: accounts.map((entry) => ({ id: `${id}-${entry.id}`, person_id: id, account: entry, created_at: "" })) };
}

describe("account linking choices", () => {
  test("cannot offer another person's account from a stale available-account response", () => {
    const linked = account("jordan-plex", "Plex");
    const free = account("alex-plex", "Plex");
    const alex = person("Alex");
    const choices = accountLinkGroups([alex, person("Jordan", [linked])], [linked, free], alex, "");

    expect(choices.flatMap((group) => group.accounts.map((entry) => entry.id))).toEqual([free.id]);
  });

  test("explains an occupied server and keeps other servers available", () => {
    const plex = account("alex-plex", "Plex");
    const alternate = account("second-plex", "Plex");
    const jellyfin = account("alex-jellyfin", "Jellyfin");
    const alex = person("Alex", [plex]);
    const choices = accountLinkGroups([alex], [alternate, jellyfin], alex, "");

    expect(choices.find((group) => group.id === "Plex")?.linked?.id).toBe(plex.id);
    expect(choices.find((group) => group.id === "Plex")?.accounts).toEqual([]);
    expect(choices.find((group) => group.id === "Jellyfin")?.accounts).toEqual([jellyfin]);
  });

  test("searches account and server names, and makes an unlinked account selectable again", () => {
    const plex = account("alex-plex", "Plex", "Alex Home");
    const jellyfin = account("alex-jellyfin", "Jellyfin", "Alex");
    const alex = person("Alex");

    expect(accountLinkGroups([alex], [plex, jellyfin], alex, "  HOME ").flatMap((group) => group.accounts)).toEqual([plex]);
    expect(accountLinkGroups([alex], [plex, jellyfin], alex, "jElLyFiN").flatMap((group) => group.accounts)).toEqual([jellyfin]);
    expect(accountLinkGroups([alex], [plex, jellyfin], alex, "missing")).toEqual([]);
  });
});
