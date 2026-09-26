// Prototype E: compact People table with account pills; all mutations use trial state.
import { Check, Link2, Plus, Search, Trash2, Unlink } from "lucide-react";
import { useEffect, useId, useRef, useState, type KeyboardEvent } from "react";
import type { Person } from "../lib/api";
import type { VariantProps } from "./PeoplePage.prototype";
import "./people-pills.prototype.css";

export function PeoplePillsPrototype({ people, accounts, servers, assign, remove }: VariantProps) {
  const assigned = new Set(people.flatMap((person) => person.mappings.map((mapping) => mapping.account.id)));

  return <section aria-label="People and linked accounts" className="panel people-pills-prototype">
    <table>
      <thead><tr><th scope="col">Person</th><th scope="col">Linked accounts</th><th scope="col">Sync</th><th scope="col"><span className="sr-only">Actions</span></th></tr></thead>
      <tbody>{people.map((person) => <tr key={person.id}>
        <th scope="row">{person.name}</th>
        <td><div className="people-pills-prototype__accounts">
          {person.mappings.map(({ id, account }) => <span className="people-pills-prototype__account" key={id}>
            <button aria-label={`Unlink ${account.name} on ${account.connection_name} from ${person.name}`} onClick={() => assign(account.id, "")} title={`Unlink ${account.name}`} type="button"><Unlink aria-hidden="true" /></button>
            <span aria-hidden="true" className={`provider-dot provider-dot--${account.provider_kind}`} />
            <span className="people-pills-prototype__label"><span>{account.connection_name}</span><span aria-hidden="true"> · </span><strong>{account.name}</strong></span>
          </span>)}
          <AccountPicker accounts={accounts} assign={assign} assigned={assigned} person={person} servers={servers} />
        </div></td>
        <td><span className={`state-tag ${person.initialized_at ? "state-tag--good" : "state-tag--warning"}`}>{person.initialized_at ? <Check aria-hidden="true" /> : <Link2 aria-hidden="true" />}{person.initialized_at ? "Sync active" : "Setup needed"}</span></td>
        <td><button aria-label={`Remove ${person.name}`} className="icon-button icon-button--danger" onClick={() => remove(person.id)} title={`Remove ${person.name}`} type="button"><Trash2 aria-hidden="true" /></button></td>
      </tr>)}{people.length === 0 && <tr><td colSpan={4}>Add a person to start linking accounts.</td></tr>}</tbody>
    </table>
  </section>;
}

function AccountPicker({ accounts, servers, assign, person, assigned }: Pick<VariantProps, "accounts" | "servers" | "assign"> & { person: Person; assigned: Set<string> }) {
  const id = useId();
  const popover = useRef<HTMLDivElement>(null);
  const trigger = useRef<HTMLButtonElement>(null);
  const search = useRef<HTMLInputElement>(null);
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const normalizedQuery = query.trim().toLowerCase();
  const groups = servers.map((server) => {
    const linked = person.mappings.find((mapping) => mapping.account.connection_id === server.id)?.account;
    const available = linked ? [] : accounts.filter((account) => account.connection_id === server.id && !assigned.has(account.id));
    const matches = available.filter((account) => `${account.name} ${server.name}`.toLowerCase().includes(normalizedQuery));
    return { server, linked, available, matches };
  }).filter(({ server, matches }) => !normalizedQuery || server.name.toLowerCase().includes(normalizedQuery) || matches.length > 0);

  useEffect(() => {
    if (!open) return;
    function closeOnPageMovement(event: Event) {
      if (event.target instanceof Node && popover.current?.contains(event.target)) return;
      popover.current?.hidePopover();
    }
    window.addEventListener("resize", closeOnPageMovement);
    window.addEventListener("scroll", closeOnPageMovement, true);
    return () => {
      window.removeEventListener("resize", closeOnPageMovement);
      window.removeEventListener("scroll", closeOnPageMovement, true);
    };
  }, [open]);

  function positionPicker() {
    if (!popover.current || !trigger.current || popover.current.matches(":popover-open")) return;
    setQuery("");
    const rect = trigger.current.getBoundingClientRect();
    const width = Math.min(328, window.innerWidth - 24);
    const spaceBelow = window.innerHeight - rect.bottom - 12;
    const above = spaceBelow < 300 && rect.top > spaceBelow;
    Object.assign(popover.current.style, {
      width: `${width}px`,
      left: `${Math.max(12, Math.min(rect.left, window.innerWidth - width - 12))}px`,
      top: above ? "auto" : `${rect.bottom + 6}px`,
      bottom: above ? `${window.innerHeight - rect.top + 6}px` : "auto",
      maxHeight: `${Math.max(120, Math.min(360, above ? rect.top - 18 : spaceBelow))}px`,
    });
  }

  function navigateOptions(event: KeyboardEvent<HTMLDivElement>) {
    const options = [...event.currentTarget.querySelectorAll<HTMLButtonElement>("[data-account-option]")];
    if (options.length === 0) return;
    const index = options.indexOf(event.target as HTMLButtonElement);
    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      options[event.key === "ArrowDown" ? (index + 1) % options.length : (index < 0 ? options.length - 1 : (index - 1 + options.length) % options.length)].focus();
    } else if (index >= 0 && (event.key === "Home" || event.key === "End")) {
      event.preventDefault();
      options[event.key === "Home" ? 0 : options.length - 1].focus();
    }
  }

  return <>
    <button aria-expanded={open} aria-haspopup="dialog" aria-label={`Link account to ${person.name}`} className="people-pills-prototype__link" onClick={positionPicker} popoverTarget={id} ref={trigger} type="button"><Plus aria-hidden="true" /> Link account</button>
    <div aria-label={`Link account to ${person.name}`} className="people-pills-prototype__picker" id={id} onKeyDown={navigateOptions} onToggle={(event) => { const isOpen = event.newState === "open"; setOpen(isOpen); if (isOpen) search.current?.focus({ preventScroll: true }); }} popover="auto" ref={popover} role="dialog">
      <label className="people-pills-prototype__search"><Search aria-hidden="true" /><input aria-label={`Find an account for ${person.name}`} onChange={(event) => setQuery(event.target.value)} placeholder="Find account or server" ref={search} value={query} /></label>
      <div className="people-pills-prototype__options">
        {groups.map(({ server, linked, available, matches }) => <section aria-labelledby={`${id}-${server.id}`} key={server.id}>
          <h3 id={`${id}-${server.id}`}><span aria-hidden="true" className={`provider-dot provider-dot--${server.kind}`} />{server.name}</h3>
          {linked ? <p>{linked.name} is already linked for this server.</p> : matches.length > 0 ? matches.map((account) => <button data-account-option key={account.id} onClick={() => { assign(account.id, person.id); popover.current?.hidePopover(); trigger.current?.focus(); }} type="button"><span>{account.name}</span><Plus aria-hidden="true" /></button>) : <p>{available.length > 0 ? "No matching accounts." : "All accounts are already linked."}</p>}
        </section>)}
        {groups.length === 0 && <p className="people-pills-prototype__no-results">No available accounts match this search.</p>}
      </div>
      <footer>Only unlinked accounts. One account per server.</footer>
    </div>
  </>;
}
