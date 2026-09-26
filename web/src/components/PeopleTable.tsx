import { ArrowUpRight, Check, Link2, Trash2, Unlink } from "lucide-react";
import { useRef } from "react";
import type { Person, RemoteAccount } from "../lib/api";
import { accountLinkGroups } from "../lib/account-link-options";
import { AccountPicker } from "./AccountPicker";
import { WorkingIcon } from "./WorkingIcon";

type PeopleTableProps = {
  people: Person[];
  accounts: RemoteAccount[];
  busy?: boolean;
  unlinkingID?: string;
  onLink: (personID: string, accountID: string) => Promise<unknown>;
  onUnlink: (personID: string, mappingID: string) => Promise<unknown>;
  onRemove: (personID: string) => void;
};

export function PeopleTable(props: PeopleTableProps) {
  return <div className="people-table">
    <table aria-label="People and linked accounts">
      <thead><tr><th scope="col">Person</th><th scope="col">Linked accounts</th><th scope="col">Sync</th><th scope="col"><span className="sr-only">Actions</span></th></tr></thead>
      <tbody>{props.people.map((person) => <PersonRow key={person.id} person={person} {...props} />)}{props.people.length === 0 && <tr><td colSpan={4}>Add a person to start linking accounts.</td></tr>}</tbody>
    </table>
  </div>;
}

function PersonRow({ person, people, accounts, busy = false, unlinkingID, onLink, onUnlink, onRemove }: PeopleTableProps & { person: Person }) {
  const linkTrigger = useRef<HTMLButtonElement>(null);

  return <tr>
    <th scope="row">{person.name}</th>
    <td><div aria-label={`Linked accounts for ${person.name}`} className="people-table__accounts">
      {person.mappings.map(({ id, account }) => <span className="people-table__account" key={id}>
        <button aria-label={`Unlink ${account.name} on ${account.connection_name} from ${person.name}`} disabled={busy} onClick={async (event) => { const hadFocus = document.activeElement === event.currentTarget; try { await onUnlink(person.id, id); if (hadFocus) requestAnimationFrame(() => linkTrigger.current?.focus({ preventScroll: true })); } catch { /* The page keeps mutation errors visible in its toast. */ } }} title={`Unlink ${account.name}`} type="button">{unlinkingID === id ? <WorkingIcon active /> : <Unlink aria-hidden="true" />}</button>
        <span aria-hidden="true" className={`provider-dot provider-dot--${account.provider_kind}`} />
        <span className="people-table__label"><span>{account.connection_name}</span><span aria-hidden="true"> · </span><strong>{account.name}</strong></span>
        {account.sync_direction === "send_only" && <span className="people-table__direction" title="Send only. Supplies watch state and receives no changes."><ArrowUpRight aria-hidden="true" /><span className="sr-only">Send only</span></span>}
        {account.credential_state === "requires_pin" && <span className="people-table__pin" title="Set the account PIN in Servers before syncing.">PIN needed</span>}
      </span>)}
      <AccountPicker busy={busy} groups={(query) => accountLinkGroups(people, accounts, person, query)} onLink={(accountID) => onLink(person.id, accountID)} personName={person.name} triggerRef={linkTrigger} />
    </div></td>
    <td><span className={`state-tag ${person.initialized_at ? "state-tag--good" : "state-tag--warning"}`} title={person.initialized_at ? "Automatic sync active" : "Initial sync not complete"}>{person.initialized_at ? <Check aria-hidden="true" /> : <Link2 aria-hidden="true" />}{person.initialized_at ? "Sync active" : "Setup needed"}</span></td>
    <td><button aria-label={`Remove ${person.name}`} className="icon-button icon-button--danger" disabled={busy} onClick={() => onRemove(person.id)} title={`Remove ${person.name}`} type="button"><Trash2 aria-hidden="true" /></button></td>
  </tr>;
}
