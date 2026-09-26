import { Check, Link2, Trash2, Unlink } from "lucide-react";
import { useRef } from "react";
import type { Person, RemoteAccount } from "../lib/api";
import { accountLinkGroups } from "../lib/account-link-options";
import { groupAccountLinkSuggestions } from "../lib/account-link-suggestions";
import { AccountChip } from "./AccountChip";
import { AccountPicker } from "./AccountPicker";
import { ProposedPersonRow, SuggestedAccountLinks, type PeopleSuggestionControls } from "./PeopleSuggestions";
import { Pill } from "./Pill";
import { PillAction } from "./ActionPill";
import { WorkingIcon } from "./WorkingIcon";

type PeopleTableProps = {
  people: Person[];
  accounts: RemoteAccount[];
  busy?: boolean;
  unlinkingID?: string;
  suggestions?: PeopleSuggestionControls;
  onLink: (personID: string, accountID: string) => Promise<unknown>;
  onUnlink: (personID: string, mappingID: string) => Promise<unknown>;
  onRemove: (personID: string) => void;
};

export function PeopleTable(props: PeopleTableProps) {
  const { byPerson, proposedPeople } = groupAccountLinkSuggestions(props.people, props.suggestions?.items ?? [], props.suggestions?.showDismissed ?? false);
  return <div className="people-table">
    <table aria-label="People and linked accounts">
      <thead><tr><th scope="col">Person</th><th scope="col">Linked accounts</th><th scope="col">Sync</th><th scope="col"><span className="sr-only">Actions</span></th></tr></thead>
      <tbody>{props.people.map((person) => <PersonRow key={person.id} person={person} {...props} suggestions={props.suggestions ? { ...props.suggestions, items: byPerson.get(person.id) ?? [] } : undefined} />)}{props.suggestions && proposedPeople.map((suggestion) => <ProposedPersonRow busy={props.busy ?? false} controls={props.suggestions!} key={suggestion.fingerprint} people={props.people} suggestion={suggestion} />)}{props.people.length === 0 && proposedPeople.length === 0 && <tr><td colSpan={4}>Add a person to start linking accounts.</td></tr>}</tbody>
    </table>
  </div>;
}

function PersonRow({ person, people, accounts, busy = false, unlinkingID, suggestions, onLink, onUnlink, onRemove }: PeopleTableProps & { person: Person }) {
  const linkTrigger = useRef<HTMLButtonElement>(null);

  return <tr>
    <th scope="row">{person.name}</th>
    <td><div aria-label={`Linked accounts for ${person.name}`} className="people-table__accounts">
      {person.mappings.map(({ id, account }) => <AccountChip account={account} key={id}>
        <PillAction tone="danger" aria-label={`Unlink ${account.name} on ${account.connection_name} from ${person.name}`} disabled={busy} onClick={async (event) => { const hadFocus = document.activeElement === event.currentTarget; try { await onUnlink(person.id, id); if (hadFocus) requestAnimationFrame(() => linkTrigger.current?.focus({ preventScroll: true })); } catch { /* The page keeps mutation errors visible in its toast. */ } }} title={`Unlink ${account.name}`} type="button">{unlinkingID === id ? <WorkingIcon active /> : <Unlink aria-hidden="true" />}</PillAction>
      </AccountChip>)}
      {suggestions?.items.map((suggestion) => <SuggestedAccountLinks busy={busy} controls={suggestions} key={suggestion.fingerprint} suggestion={suggestion} />)}
      <AccountPicker busy={busy} groups={(query) => accountLinkGroups(people, accounts, person, query)} onLink={(accountID) => onLink(person.id, accountID)} personName={person.name} triggerRef={linkTrigger} />
    </div></td>
    <td><Pill tone={person.initialized_at ? "success" : "warning"} title={person.initialized_at ? "Automatic sync active" : "Initial sync not complete"}>{person.initialized_at ? <Check aria-hidden="true" /> : <Link2 aria-hidden="true" />}{person.initialized_at ? "Sync active" : "Setup needed"}</Pill></td>
    <td><button aria-label={`Remove ${person.name}`} className="icon-button icon-button--danger" disabled={busy} onClick={() => onRemove(person.id)} title={`Remove ${person.name}`} type="button"><Trash2 aria-hidden="true" /></button></td>
  </tr>;
}
