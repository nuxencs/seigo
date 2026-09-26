// Five throwaway People layouts on /people?variant=A through E; every edit stays in memory.
import { Check, ChevronRight, GripVertical, Link2, Plus, RotateCcw, Search, Server, Trash2, Unlink, UsersRound, X } from "lucide-react";
import { useState, type DragEvent } from "react";
import { LoadingSkeleton } from "../components/LoadingSkeleton";
import { MotionPage } from "../components/MotionPage";
import { PrototypeSwitcher } from "../components/PrototypeSwitcher";
import type { Person, RemoteAccount } from "../lib/api";
import { PeoplePillsPrototype } from "./PeoplePills.prototype";
import "./people-page.prototype.css";

const peoplePrototypeVariants = [
  { key: "A", name: "Account matrix" },
  { key: "B", name: "Person directory" },
  { key: "C", name: "Server lanes" },
  { key: "D", name: "Drag and link" },
  { key: "E", name: "Account pills" },
] as const;

type Variant = "A" | "B" | "C" | "D" | "E";
type ServerColumn = { id: string; name: string; kind?: string };
export type VariantProps = {
  people: Person[];
  accounts: RemoteAccount[];
  servers: ServerColumn[];
  assign: (accountID: string, personID: string) => void;
  remove: (personID: string) => void;
};

export function PeoplePagePrototype({ people: savedPeople, accounts: savedAccounts, loading, error, variant, onVariantChange }: {
  people: Person[];
  accounts: RemoteAccount[];
  loading: boolean;
  error: string;
  variant: Variant;
  onVariantChange: (variant: Variant) => void;
}) {
  const [edits, setEdits] = useState<Record<string, Person | null>>({});
  const [addedPeople, setAddedPeople] = useState<Person[]>([]);
  const [adding, setAdding] = useState(false);
  const [name, setName] = useState("");
  const [notice, setNotice] = useState("");
  const people = [...savedPeople, ...addedPeople].flatMap((person) => {
    const edited = edits[person.id];
    return edited === null ? [] : [edited ?? person];
  });
  const accounts = [...new Map([...savedAccounts, ...savedPeople.flatMap((person) => person.mappings.map((mapping) => mapping.account))].map((account) => [account.id, account])).values()];
  const servers = [...new Map(accounts.map((account) => [account.connection_id, { id: account.connection_id, name: account.connection_name || "Server", kind: account.provider_kind }])).values()];
  const linkedCount = people.reduce((count, person) => count + person.mappings.length, 0);

  function assign(accountID: string, personID: string) {
    const account = accounts.find((candidate) => candidate.id === accountID);
    if (!account) return;
    setEdits((current) => {
      const next = { ...current };
      for (const person of people) {
        const mappings = person.mappings.filter((mapping) => mapping.account.id !== accountID && !(person.id === personID && mapping.account.connection_id === account.connection_id));
        if (person.id === personID) mappings.push({ id: crypto.randomUUID(), person_id: personID, account, created_at: new Date().toISOString() });
        next[person.id] = { ...person, mappings, initialized_at: person.baseline_account_id && !mappings.some((mapping) => mapping.account.id === person.baseline_account_id) ? undefined : person.initialized_at };
      }
      return next;
    });
    const person = people.find((candidate) => candidate.id === personID);
    setNotice(person ? `${account.name} on ${account.connection_name} linked to ${person.name}.` : `${account.name} on ${account.connection_name} unlinked.`);
  }

  function remove(personID: string) {
    setEdits((current) => ({ ...current, [personID]: null }));
    setNotice(`${people.find((person) => person.id === personID)?.name} removed from this prototype.`);
  }

  const props: VariantProps = { people, accounts, servers, assign, remove };
  const question = variant === "A" ? "Can you spot missing links across everyone at once?" : variant === "B" ? "Is it easier to manage one person in a focused workspace?" : variant === "C" ? "Is linking clearer when you start from each server’s users?" : variant === "D" ? "Drag server users to a person, or select a user and choose where to link them." : "Link each person’s accounts across your servers.";

  return <MotionPage className="page people-prototype">
    <header className="page-header"><div><h1>People</h1><p>{question}</p></div><button className="button button--primary" onClick={() => setAdding(!adding)} type="button"><Plus aria-hidden="true" /> Add person</button></header>
    <div className="people-prototype__context"><span>{people.length} people <span aria-hidden="true">·</span> {servers.length} servers <span aria-hidden="true">·</span> {linkedCount} linked users</span><span>Prototype. Changes stay in this tab.</span></div>
    {adding && <form className="panel people-prototype__add" onSubmit={(event) => { event.preventDefault(); const newPerson = { id: crypto.randomUUID(), name: name.trim(), created_at: new Date().toISOString(), updated_at: new Date().toISOString(), mappings: [] }; setAddedPeople((current) => [...current, newPerson]); setNotice(`${newPerson.name} added to this prototype.`); setName(""); setAdding(false); }}><label><span>Person name</span><input maxLength={80} onChange={(event) => setName(event.target.value)} required value={name} /></label><button className="button button--primary" disabled={!name.trim()} type="submit">Add person</button><button className="button" onClick={() => setAdding(false)} type="button">Cancel</button></form>}
    {error && <div className="message message--error" role="alert">{error}</div>}
    {loading ? <LoadingSkeleton count={3} label="Loading people" /> : <>
      {variant === "A" && <PeopleMatrixPrototype {...props} />}
      {variant === "B" && <PeopleDirectoryPrototype {...props} />}
      {variant === "C" && <PeopleServerLanesPrototype {...props} />}
      {variant === "D" && <PeopleDragAndLinkPrototype {...props} />}
      {variant === "E" && <PeoplePillsPrototype {...props} />}
    </>}
    <div className="people-prototype__state"><details><summary>Review trial links ({linkedCount})</summary><ul>{people.map((person) => <li key={person.id}><strong>{person.name}</strong><span>{person.mappings.map((mapping) => `${mapping.account.connection_name}: ${mapping.account.name}`).join("; ") || "No server users linked"}</span></li>)}</ul></details><button className="button button--compact" onClick={() => { setEdits({}); setAddedPeople([]); setNotice("Prototype changes reset."); }} type="button"><RotateCcw aria-hidden="true" /> Reset changes</button></div>
    {notice && <p className="people-prototype__notice" role="status">{notice} Real data is unchanged.</p>}
    <PrototypeSwitcher current={variant} onChange={(key) => onVariantChange(key as Variant)} variants={peoplePrototypeVariants} />
  </MotionPage>;
}

export function PeopleMatrixPrototype({ people, accounts, servers, assign, remove }: VariantProps) {
  const [editing, setEditing] = useState("");
  const assigned = new Set(people.flatMap((person) => person.mappings.map((mapping) => mapping.account.id)));
  return <section aria-label="People and server account matrix" className="panel people-matrix-prototype">
    <table><thead><tr><th scope="col">Person</th>{servers.map((server) => <th key={server.id} scope="col"><span className="people-prototype__server"><span aria-hidden="true" className={`provider-dot provider-dot--${server.kind}`} />{server.name}</span></th>)}<th scope="col">Sync</th><th scope="col"><span className="sr-only">Actions</span></th></tr></thead><tbody>
      {people.map((person) => <tr key={person.id}><th scope="row">{person.name}</th>{servers.map((server) => {
        const mappings = person.mappings.filter((mapping) => mapping.account.connection_id === server.id);
        const available = accounts.filter((account) => account.connection_id === server.id && !assigned.has(account.id));
        const cellID = `${person.id}-${server.id}`;
        return <td key={server.id}><div className="people-matrix-prototype__cell">{mappings.map((mapping) => <div className="people-matrix-prototype__user" key={mapping.id}><Check aria-hidden="true" /><span>{mapping.account.name}</span>{mapping.account.credential_state === "requires_pin" && <span className="state-tag state-tag--warning">PIN</span>}<button aria-label={`Unlink ${mapping.account.name} on ${server.name}`} className="icon-button" onClick={() => assign(mapping.account.id, "")} type="button"><Unlink aria-hidden="true" /></button></div>)}
          {editing === cellID ? <div className="people-matrix-prototype__picker"><select aria-label={`Link a ${server.name} user to ${person.name}`} onChange={(event) => { assign(event.target.value, person.id); setEditing(""); }} value=""><option value="">Select user</option>{available.map((account) => <option key={account.id} value={account.id}>{account.name}</option>)}</select><button className="text-button" onClick={() => setEditing("")} type="button">Cancel</button></div> : (mappings.length === 0 || available.length > 0) && <button className="people-matrix-prototype__link" disabled={available.length === 0} onClick={() => setEditing(cellID)} type="button"><Plus aria-hidden="true" />{mappings.length ? "Change user" : "Link user"}</button>}
        </div></td>;
      })}<td><PrototypeSyncState person={person} /></td><td><button aria-label={`Remove ${person.name}`} className="icon-button icon-button--danger" onClick={() => remove(person.id)} type="button"><Trash2 aria-hidden="true" /></button></td></tr>)}
      {people.length === 0 && <tr><td colSpan={servers.length + 3}>Add a person to start linking server users.</td></tr>}
    </tbody></table>
    <footer>Each row is one person. Each server column shows their linked account.</footer>
  </section>;
}

export function PeopleDirectoryPrototype({ people, accounts, servers, assign, remove }: VariantProps) {
  const [selectedID, setSelectedID] = useState("");
  const [query, setQuery] = useState("");
  const visiblePeople = people.filter((person) => person.name.toLowerCase().includes(query.toLowerCase()));
  const selected = visiblePeople.find((person) => person.id === selectedID) ?? visiblePeople[0];
  const assigned = new Set(people.flatMap((person) => person.mappings.map((mapping) => mapping.account.id)));
  return <section aria-label="Person directory" className="panel people-directory-prototype">
    <aside className="people-directory-prototype__list"><label className="people-directory-prototype__search"><Search aria-hidden="true" /><input aria-label="Find a person" onChange={(event) => setQuery(event.target.value)} placeholder="Find a person" value={query} /></label><nav aria-label="Choose a person">{visiblePeople.map((person) => <button aria-current={person.id === selected?.id ? "true" : undefined} key={person.id} onClick={() => setSelectedID(person.id)} type="button"><span><strong>{person.name}</strong><small>{person.mappings.length} linked users</small></span><ChevronRight aria-hidden="true" /></button>)}</nav>{visiblePeople.length === 0 && <p className="empty-row">No people found.</p>}</aside>
    <div className="people-directory-prototype__detail">{selected ? <><header><div><h2>{selected.name}</h2><PrototypeSyncState person={selected} /></div><button aria-label={`Remove ${selected.name}`} className="button button--compact" onClick={() => remove(selected.id)} type="button"><Trash2 aria-hidden="true" /> Remove person</button></header><h3>Linked server users</h3><div className="people-directory-prototype__servers">{servers.map((server) => {
      const mappings = selected.mappings.filter((mapping) => mapping.account.connection_id === server.id);
      const available = accounts.filter((account) => account.connection_id === server.id && !assigned.has(account.id));
      return <section key={server.id}><div className="people-prototype__server"><span aria-hidden="true" className={`provider-dot provider-dot--${server.kind}`} /><h4>{server.name}</h4></div><div className="people-directory-prototype__accounts">{mappings.map((mapping) => <div key={mapping.id}><strong>{mapping.account.name}</strong><span>{mapping.account.credential_state === "requires_pin" ? <span className="state-tag state-tag--warning">PIN needed</span> : <small>Linked</small>}<button aria-label={`Unlink ${mapping.account.name} on ${server.name}`} className="icon-button" onClick={() => assign(mapping.account.id, "")} type="button"><Unlink aria-hidden="true" /></button></span></div>)}{mappings.length === 0 && <p>No user linked</p>}{available.length > 0 && <select aria-label={`Link a ${server.name} user to ${selected.name}`} onChange={(event) => assign(event.target.value, selected.id)} value=""><option value="">Link a server user...</option>{available.map((account) => <option key={account.id} value={account.id}>{account.name}</option>)}</select>}</div></section>;
    })}</div><p className="people-directory-prototype__help">These accounts belong to {selected.name}. Playback state syncs between them after initial sync.</p></> : <div className="empty-panel"><UsersRound aria-hidden="true" /><p>Add a person to start linking server users.</p></div>}</div>
  </section>;
}

export function PeopleServerLanesPrototype({ people, accounts, servers, assign, remove }: VariantProps) {
  return <div className="people-lanes-prototype"><div className="people-lanes-prototype__lanes">{servers.map((server) => {
    const ownerByAccount = new Map(people.flatMap((person) => person.mappings.map((mapping) => [mapping.account.id, person] as const)));
    const serverAccounts = accounts.filter((account) => account.connection_id === server.id).sort((left, right) => Number(ownerByAccount.has(left.id)) - Number(ownerByAccount.has(right.id)));
    const assignedCount = serverAccounts.filter((account) => people.some((person) => person.mappings.some((mapping) => mapping.account.id === account.id))).length;
    return <section className="panel people-lanes-prototype__lane" key={server.id}><header><span className={`provider-icon provider-icon--${server.kind}`}><Server aria-hidden="true" /></span><div><h2>{server.name}</h2><small>{serverAccounts.length} users, {serverAccounts.length - assignedCount} not linked</small></div></header><div className="people-lanes-prototype__labels"><span>Server user</span><span>Person</span></div><ul>{serverAccounts.map((account) => {
      const owner = ownerByAccount.get(account.id);
      return <li className={owner ? undefined : "people-lanes-prototype__unassigned"} key={account.id}><span className="people-lanes-prototype__account"><strong>{account.name}</strong>{account.credential_state === "requires_pin" && <small>PIN needed</small>}</span><select aria-label={`Person for ${account.name} on ${server.name}`} onChange={(event) => assign(account.id, event.target.value)} value={owner?.id ?? ""}><option value="">Not linked</option>{people.map((person) => <option key={person.id} value={person.id}>{person.name}</option>)}</select></li>;
    })}</ul></section>;
  })}</div><section aria-labelledby="people-lanes-roster" className="people-lanes-prototype__roster"><header><h2 id="people-lanes-roster">People</h2><p>Select a person beside each server user to connect them.</p></header><ul>{people.map((person) => <li key={person.id}><div><strong>{person.name}</strong><small>{person.mappings.length} linked users</small></div><PrototypeSyncState person={person} /><button aria-label={`Remove ${person.name}`} className="icon-button icon-button--danger" onClick={() => remove(person.id)} type="button"><Trash2 aria-hidden="true" /></button></li>)}</ul></section></div>;
}

export function PeopleDragAndLinkPrototype({ people, accounts, assign, remove }: VariantProps) {
  const [query, setQuery] = useState("");
  const [selectedID, setSelectedID] = useState("");
  const [draggedID, setDraggedID] = useState("");
  const [dropTarget, setDropTarget] = useState("");
  const ownerByAccount = new Map(people.flatMap((person) => person.mappings.map((mapping) => [mapping.account.id, person] as const)));
  const selected = accounts.find((account) => account.id === selectedID);
  const active = accounts.find((account) => account.id === (draggedID || selectedID));
  const unlinked = accounts.filter((account) => !ownerByAccount.has(account.id));
  const visible = unlinked.filter((account) => `${account.name} ${account.connection_name}`.toLowerCase().includes(query.trim().toLowerCase()));

  function canLink(account: RemoteAccount, person: Person) {
    return !person.mappings.some((mapping) => mapping.account.connection_id === account.connection_id);
  }

  function link(account: RemoteAccount, personID: string) {
    assign(account.id, personID);
    setSelectedID("");
    setDraggedID("");
    setDropTarget("");
  }

  function drop(event: DragEvent<HTMLElement>, person?: Person) {
    event.preventDefault();
    const account = accounts.find((candidate) => candidate.id === event.dataTransfer.getData("text/plain"));
    if (account && draggedID === account.id && (!person || canLink(account, person))) link(account, person?.id ?? "");
    setDraggedID("");
    setDropTarget("");
  }

  function chip(account: RemoteAccount) {
    return <button aria-label={`Select ${account.name} on ${account.connection_name}`} aria-pressed={selectedID === account.id} className="people-drag-prototype__chip" draggable key={account.id} onClick={() => setSelectedID(selectedID === account.id ? "" : account.id)} onDragEnd={() => { setDraggedID(""); setDropTarget(""); }} onDragStart={(event) => { event.dataTransfer.effectAllowed = "move"; event.dataTransfer.setData("text/plain", account.id); setDraggedID(account.id); setSelectedID(account.id); }} type="button"><GripVertical aria-hidden="true" /><span aria-hidden="true" className={`provider-dot provider-dot--${account.provider_kind}`} /><span><strong>{account.name}</strong><small>{account.connection_name}</small></span>{account.credential_state === "requires_pin" && <small className="people-drag-prototype__pin">PIN</small>}</button>;
  }

  return <section aria-label="Drag and link server users" className="panel people-drag-prototype">
    <div className="people-drag-prototype__selection" role="status"><span>{selected ? <><strong>{selected.name}</strong> on {selected.connection_name}. Choose a person below.</> : "Drag a user onto a person. You can also select a user, then press Link user."}</span>{selected && <button aria-label="Clear selected user" className="icon-button" onClick={() => setSelectedID("")} type="button"><X aria-hidden="true" /></button>}</div>
    <div className="people-drag-prototype__workspace">
      <div className="people-drag-prototype__people"><header><h2>People</h2><span>One user per server</span></header>{people.map((person) => {
        const valid = active ? canLink(active, person) : false;
        const selectedValid = selected ? canLink(selected, person) : false;
        const owner = selected ? ownerByAccount.get(selected.id) : undefined;
        return <section aria-label={`Linked users for ${person.name}`} className={`people-drag-prototype__person${draggedID && valid ? " is-available" : ""}${dropTarget === person.id ? " is-over" : ""}`} key={person.id} onDragLeave={(event) => { if (!event.currentTarget.contains(event.relatedTarget as Node | null)) setDropTarget(""); }} onDragOver={(event) => { if (draggedID && valid) { event.preventDefault(); event.dataTransfer.dropEffect = "move"; setDropTarget(person.id); } }} onDrop={(event) => drop(event, person)}>
          <div className="people-drag-prototype__identity"><h3>{person.name}</h3><PrototypeSyncState person={person} /></div>
          <div className="people-drag-prototype__links"><div className="people-drag-prototype__chips">{person.mappings.map((mapping) => chip(mapping.account))}{person.mappings.length === 0 && <span className="people-drag-prototype__empty">No users linked</span>}</div>{selected ? <div className="people-drag-prototype__destination"><button aria-label={`${owner ? "Move" : "Link"} selected user to ${person.name}`} className="button button--compact" disabled={!selectedValid} onClick={() => { if (selectedValid) link(selected, person.id); }} type="button"><Link2 aria-hidden="true" />{owner ? "Move here" : "Link user"}</button>{!selectedValid && <small>{owner?.id === person.id ? "Already linked here" : `${selected.connection_name} already linked`}</small>}</div> : <span className="people-drag-prototype__drop-hint">Drop a user here</span>}</div>
          <button aria-label={`Remove ${person.name}`} className="icon-button icon-button--danger" onClick={() => remove(person.id)} type="button"><Trash2 aria-hidden="true" /></button>
        </section>;
      })}{people.length === 0 && <p className="empty-row">Add a person to start linking server users.</p>}</div>
      <aside aria-label="Unlinked server users" className={`people-drag-prototype__tray${dropTarget === "unlinked" ? " is-over" : ""}`} onDragOver={(event) => { if (draggedID && ownerByAccount.has(draggedID)) { event.preventDefault(); event.dataTransfer.dropEffect = "move"; setDropTarget("unlinked"); } }} onDragLeave={(event) => { if (!event.currentTarget.contains(event.relatedTarget as Node | null)) setDropTarget(""); }} onDrop={(event) => drop(event)}><header><h2>Unlinked users</h2><span>{unlinked.length}</span></header><label className="people-drag-prototype__search"><Search aria-hidden="true" /><input aria-label="Find an unlinked user" onChange={(event) => setQuery(event.target.value)} placeholder="Find user or server" value={query} /></label><div className="people-drag-prototype__pool">{visible.map(chip)}{visible.length === 0 && <p>{query ? "No users match this search." : "All users are linked."}</p>}</div><footer>{selected && ownerByAccount.has(selected.id) ? <button className="button button--compact" onClick={() => link(selected, "")} type="button"><Unlink aria-hidden="true" /> Unlink selected user</button> : <span>Drop a linked user here to unlink.</span>}</footer></aside>
    </div>
  </section>;
}

function PrototypeSyncState({ person }: { person: Person }) {
  return <span className={`state-tag ${person.initialized_at ? "state-tag--good" : "state-tag--warning"}`}>{person.initialized_at ? <Check aria-hidden="true" /> : <Link2 aria-hidden="true" />}{person.initialized_at ? "Sync active" : "Setup needed"}</span>;
}
