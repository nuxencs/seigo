import { describe, expect, test } from "bun:test";
import { groupAccountLinkSuggestions, isPersonNameTaken } from "../src/lib/account-link-suggestions";
import type { AccountLinkSuggestion, Person, RemoteAccount } from "../src/lib/api";

function account(id: string): RemoteAccount {
  return { id, connection_id: id, connection_name: id, remote_id: id, name: "Alex", is_administrator: false, is_disabled: false, credential_state: "connection", sync_direction: "send_receive", sync_direction_override: null, last_seen_at: "" };
}

const linked = account("plex");
const proposed = account("jellyfin");
const person: Person = { id: "existing-alex", name: "Alex", created_at: "", updated_at: "", mappings: [{ id: "mapping", person_id: "existing-alex", account: linked, created_at: "" }] };
const suggestion: AccountLinkSuggestion = { fingerprint: "existing-suggestion", name: "Alex", person_id: person.id, person_name: person.name, accounts: [linked, proposed], dismissed: false };

describe("suggestions in the People table", () => {
  test("rejects an existing name regardless of case or outer whitespace, and allows a different name", () => {
    expect(isPersonNameTaken([person], "Alex")).toBe(true);
    expect(isPersonNameTaken([person], "  aLeX  ")).toBe(true);
    expect(isPersonNameTaken([{ name: "  Alex  " }], "alex")).toBe(true);
    expect(isPersonNameTaken([person], "Rowan")).toBe(false);
    expect(isPersonNameTaken([person], "Rowan Home")).toBe(false);
  });

  test("attaches to the exact Person and shows only additional accounts", () => {
    const other: Person = { ...person, id: "different-alex", mappings: [] };
    const result = groupAccountLinkSuggestions([person, other], [suggestion], false);

    expect(result.byPerson.get(person.id)?.[0].accounts).toEqual([proposed]);
    expect(result.byPerson.has(other.id)).toBe(false);
    expect(result.proposedPeople).toEqual([]);
    expect(suggestion.accounts).toEqual([linked, proposed]);
  });

  test("keeps a new-person proposal distinct even when its name matches an existing Person", () => {
    const newPerson = { ...suggestion, fingerprint: "new-suggestion", person_id: undefined, person_name: undefined };
    const result = groupAccountLinkSuggestions([person], [suggestion, newPerson], false);

    expect(result.proposedPeople).toEqual([newPerson]);
    expect(result.byPerson.get(person.id)).toHaveLength(1);
  });

  test("Show hidden reveals dismissed suggestions in their original location", () => {
    const hiddenExisting = { ...suggestion, dismissed: true };
    const hiddenNew = { ...hiddenExisting, fingerprint: "new-suggestion", person_id: undefined };

    expect(groupAccountLinkSuggestions([person], [hiddenExisting, hiddenNew], false)).toEqual({ byPerson: new Map(), proposedPeople: [] });
    const shown = groupAccountLinkSuggestions([person], [hiddenExisting, hiddenNew], true);
    expect(shown.byPerson.get(person.id)?.[0].dismissed).toBe(true);
    expect(shown.proposedPeople).toEqual([hiddenNew]);
  });

  test("does not turn stale or fulfilled existing-person suggestions into new People", () => {
    const missingPerson = { ...suggestion, person_id: "removed-person" };
    const completed = { ...suggestion, accounts: [linked] };

    expect(groupAccountLinkSuggestions([person], [missingPerson, completed], true)).toEqual({ byPerson: new Map(), proposedPeople: [] });
  });
});
