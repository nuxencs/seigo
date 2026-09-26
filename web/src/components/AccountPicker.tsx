import { Plus, Search } from "lucide-react";
import { useEffect, useId, useRef, useState, type KeyboardEvent, type RefObject } from "react";
import type { AccountLinkGroup } from "../lib/account-link-options";
import { PillButton } from "./Pill";
import { InlineMessage } from "./InlineMessage";
import { ProviderMark } from "./ProviderMark";
import { WorkingIcon } from "./WorkingIcon";

type AccountPickerProps = {
  personName: string;
  groups: (query: string) => AccountLinkGroup[];
  busy: boolean;
  onLink: (accountID: string) => Promise<unknown>;
  triggerRef: RefObject<HTMLButtonElement | null>;
};

function positionPicker(popover: HTMLElement, trigger: HTMLElement) {
  const rect = trigger.getBoundingClientRect();
  const viewport = window.visualViewport;
  const leftEdge = viewport?.offsetLeft ?? 0;
  const topEdge = viewport?.offsetTop ?? 0;
  const viewportWidth = viewport?.width ?? window.innerWidth;
  const viewportHeight = viewport?.height ?? window.innerHeight;
  const width = Math.min(328, viewportWidth - 24);
  const spaceBelow = topEdge + viewportHeight - rect.bottom - 12;
  const spaceAbove = rect.top - topEdge - 12;
  const above = spaceBelow < 300 && spaceAbove > spaceBelow;
  const availableHeight = Math.max(120, Math.min(360, above ? spaceAbove : spaceBelow));
  const height = Math.min(popover.scrollHeight || availableHeight, availableHeight);
  Object.assign(popover.style, {
    width: `${width}px`,
    left: `${Math.max(leftEdge + 12, Math.min(rect.left, leftEdge + viewportWidth - width - 12))}px`,
    top: `${Math.max(topEdge + 12, Math.min(above ? rect.top - height - 6 : rect.bottom + 6, topEdge + viewportHeight - height - 12))}px`,
    maxHeight: `${availableHeight}px`,
  });
}

export function AccountPicker({ personName, groups: getGroups, busy, onLink, triggerRef }: AccountPickerProps) {
  const id = useId();
  const popover = useRef<HTMLDivElement>(null);
  const search = useRef<HTMLInputElement>(null);
  const inFlight = useRef(false);
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const [pendingID, setPendingID] = useState("");
  const [error, setError] = useState("");
  const groups = getGroups(query);

  useEffect(() => {
    if (!open || !popover.current || !triggerRef.current) return;
    const surface = popover.current;
    const button = triggerRef.current;
    const reposition = () => positionPicker(surface, button);
    const onScroll = (event: Event) => { if (!(event.target instanceof Node) || !surface.contains(event.target)) reposition(); };
    const observer = new ResizeObserver(reposition);
    observer.observe(surface);
    window.addEventListener("resize", reposition);
    window.addEventListener("scroll", onScroll, true);
    window.visualViewport?.addEventListener("resize", reposition);
    window.visualViewport?.addEventListener("scroll", reposition);
    reposition();
    return () => {
      observer.disconnect();
      window.removeEventListener("resize", reposition);
      window.removeEventListener("scroll", onScroll, true);
      window.visualViewport?.removeEventListener("resize", reposition);
      window.visualViewport?.removeEventListener("scroll", reposition);
    };
  }, [open, triggerRef]);

  async function link(accountID: string) {
    if (busy || inFlight.current) return;
    inFlight.current = true;
    setPendingID(accountID);
    setError("");
    try {
      await onLink(accountID);
      if (popover.current?.matches(":popover-open")) {
        popover.current.hidePopover();
        requestAnimationFrame(() => triggerRef.current?.focus({ preventScroll: true }));
      }
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Could not link this account. Try again.");
    } finally {
      inFlight.current = false;
      setPendingID("");
    }
  }

  function navigateOptions(event: KeyboardEvent<HTMLDivElement>) {
    const options = [...event.currentTarget.querySelectorAll<HTMLButtonElement>("[data-account-option]:not(:disabled)")];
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
    <PillButton aria-expanded={open} aria-haspopup="dialog" aria-label={`Link account to ${personName}`} disabled={busy} onClick={() => { if (popover.current && triggerRef.current && !popover.current.matches(":popover-open")) { if (!error) setQuery(""); positionPicker(popover.current, triggerRef.current); } }} popoverTarget={id} ref={triggerRef} type="button"><Plus aria-hidden="true" /> Link account</PillButton>
    <div aria-busy={Boolean(pendingID)} aria-label={`Link account to ${personName}`} className="people-table__picker" id={id} onKeyDown={navigateOptions} onToggle={(event) => { const isOpen = event.newState === "open"; setOpen(isOpen); if (isOpen) search.current?.focus({ preventScroll: true }); }} popover="auto" ref={popover} role="dialog">
      <label className="people-table__search"><Search aria-hidden="true" /><input aria-label={`Find an account for ${personName}`} onChange={(event) => setQuery(event.target.value)} placeholder="Find account or server" ref={search} value={query} /></label>
      {error && <InlineMessage className="people-table__error" compact>{error}</InlineMessage>}
      <div className="people-table__options">
        {groups.map((group) => <section aria-labelledby={`${id}-${group.id}`} key={group.id}>
          <h3 id={`${id}-${group.id}`}><ProviderMark kind={group.kind} />{group.name}</h3>
          {group.linked ? <p>{group.linked.name} is already linked for this server.</p> : group.accounts.length > 0 ? group.accounts.map((account) => <button data-account-option disabled={busy || Boolean(pendingID)} key={account.id} onClick={() => { void link(account.id); }} type="button"><span>{account.name}{account.credential_state === "requires_pin" && <small>PIN needed</small>}</span>{pendingID === account.id ? <><span className="sr-only">Linking...</span><WorkingIcon active /></> : <Plus aria-hidden="true" />}</button>) : <p>{query.trim() ? "No available accounts match this search." : "All accounts are already linked."}</p>}
        </section>)}
        {groups.length === 0 && <p className="people-table__no-results">{query.trim() ? "No available accounts match this search." : "No server accounts are available."}</p>}
      </div>
      <footer>Only unlinked accounts. One account per server.</footer>
    </div>
  </>;
}
