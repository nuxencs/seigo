import type { Person, RemoteAccount } from "./api";

export type AccountLinkGroup = {
  id: string;
  name: string;
  kind?: RemoteAccount["provider_kind"];
  linked?: RemoteAccount;
  accounts: RemoteAccount[];
};

// Filter both ownership rules even when available-account data predates a mapping refresh.
export function accountLinkGroups(people: Person[], accounts: RemoteAccount[], person: Person, query: string): AccountLinkGroup[] {
  const assigned = new Set(people.flatMap((entry) => entry.mappings.map((mapping) => mapping.account.id)));
  const allAccounts = [...new Map([...accounts, ...people.flatMap((entry) => entry.mappings.map((mapping) => mapping.account))].map((account) => [account.id, account])).values()];
  const groups = new Map<string, AccountLinkGroup>();
  const search = query.trim().toLocaleLowerCase();

  for (const account of allAccounts) {
    let group = groups.get(account.connection_id);
    if (!group) {
      group = { id: account.connection_id, name: account.connection_name || "Server", kind: account.provider_kind, linked: person.mappings.find((mapping) => mapping.account.connection_id === account.connection_id)?.account, accounts: [] };
      groups.set(group.id, group);
    }
    if (!group.linked && !assigned.has(account.id) && `${account.name} ${group.name}`.toLocaleLowerCase().includes(search)) group.accounts.push(account);
  }

  return [...groups.values()].filter((group) => !search || group.name.toLocaleLowerCase().includes(search) || group.accounts.length > 0);
}
