import type { AccountLinkSuggestion, Person } from "./api";

export function isPersonNameTaken(people: Pick<Person, "name">[], name: string): boolean {
  const normalized = name.trim().toLowerCase();
  return normalized !== "" && people.some((person) => person.name.trim().toLowerCase() === normalized);
}

// A cached existing-person suggestion must never become a proposed new person.
export function groupAccountLinkSuggestions(people: Person[], suggestions: AccountLinkSuggestion[], showDismissed: boolean) {
  const byPerson = new Map<string, AccountLinkSuggestion[]>();
  const proposedPeople: AccountLinkSuggestion[] = [];

  for (const suggestion of suggestions) {
    if (suggestion.dismissed && !showDismissed) continue;
    if (!suggestion.person_id) {
      proposedPeople.push(suggestion);
      continue;
    }
    const person = people.find((entry) => entry.id === suggestion.person_id);
    if (!person) continue;
    const linked = new Set(person.mappings.map((mapping) => mapping.account.id));
    const accounts = suggestion.accounts.filter((account) => !linked.has(account.id));
    if (accounts.length === 0) continue;
    byPerson.set(person.id, [...byPerson.get(person.id) ?? [], { ...suggestion, accounts }]);
  }

  return { byPerson, proposedPeople };
}
