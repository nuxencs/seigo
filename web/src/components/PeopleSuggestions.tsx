import { Check, RotateCcw, X } from "lucide-react";
import { useId } from "react";
import type { AccountLinkSuggestion, Person } from "../lib/api";
import { isPersonNameTaken } from "../lib/account-link-suggestions";
import { AccountChipContent } from "./AccountChip";
import { WorkingIcon } from "./WorkingIcon";

export type PeopleSuggestionControls = {
  items: AccountLinkSuggestion[];
  showDismissed: boolean;
  names: Record<string, string>;
  approvingID?: string;
  dismissingID?: string;
  onNameChange: (fingerprint: string, name: string) => void;
  onApprove: (fingerprint: string, name: string) => void;
  onDismiss: (fingerprint: string, dismissed: boolean) => void;
};

type SuggestionProps = { suggestion: AccountLinkSuggestion; controls: PeopleSuggestionControls; busy: boolean };

export function SuggestedAccountLinks({ suggestion, controls, busy, nameTaken = false }: SuggestionProps & { nameTaken?: boolean }) {
  const name = controls.names[suggestion.fingerprint] ?? suggestion.person_name ?? suggestion.name.trim();
  const approving = controls.approvingID === suggestion.fingerprint;
  const dismissing = controls.dismissingID === suggestion.fingerprint;
  const accounts = suggestion.accounts.map((account) => `${account.name} on ${account.connection_name}`).join(", ");
  const approveLabel = suggestion.person_id ? `Link ${accounts} to ${name}` : `Create ${name} and link ${accounts}`;
  const restoreLabel = `Restore suggestion: ${accounts}`;
  const dismissLabel = `Not the same person: ${accounts}`;

  return <span aria-label={`${suggestion.dismissed ? "Hidden suggestion" : "Suggested links, not linked"}: ${accounts}`} className={`people-table__account people-table__account--proposed${suggestion.dismissed ? " people-table__account--hidden" : ""}`} role="group">
    {suggestion.dismissed ? <button aria-label={dismissing ? "Restoring suggestion" : restoreLabel} className="people-table__accept" disabled={busy} onClick={() => controls.onDismiss(suggestion.fingerprint, false)} title={restoreLabel} type="button">{dismissing ? <WorkingIcon active /> : <RotateCcw aria-hidden="true" />}</button> : <button aria-label={approving ? "Linking suggested accounts" : approveLabel} className="people-table__accept" disabled={busy || nameTaken || !name.trim()} onClick={() => controls.onApprove(suggestion.fingerprint, name)} title={approveLabel} type="button">{approving ? <WorkingIcon active /> : <Check aria-hidden="true" />}</button>}
    <span className="people-table__suggested-accounts">{suggestion.accounts.map((account) => <span className="people-table__suggested-account" key={account.id}><AccountChipContent account={account} /></span>)}</span>
    {!suggestion.dismissed && <button aria-label={dismissing ? "Hiding suggestion" : dismissLabel} className="people-table__dismiss" disabled={busy} onClick={() => controls.onDismiss(suggestion.fingerprint, true)} title={dismissLabel} type="button">{dismissing ? <WorkingIcon active /> : <X aria-hidden="true" />}</button>}
  </span>;
}

export function ProposedPersonRow({ suggestion, controls, busy, people }: SuggestionProps & { people: Person[] }) {
  const errorID = useId();
  const name = controls.names[suggestion.fingerprint] ?? suggestion.name.trim();
  const nameTaken = isPersonNameTaken(people, name);

  return <tr className={`people-table__proposed-person${suggestion.dismissed ? " people-table__proposed-person--hidden" : ""}`}>
    <th scope="row"><label className="people-table__proposed-name"><span>{suggestion.dismissed ? "Hidden proposal" : "Proposed person"}</span><input aria-describedby={nameTaken ? errorID : undefined} aria-invalid={nameTaken || undefined} aria-label={`Person name for ${suggestion.name} suggestion`} disabled={busy || suggestion.dismissed} maxLength={80} onChange={(event) => controls.onNameChange(suggestion.fingerprint, event.target.value)} value={name} /></label>{nameTaken && <p className="people-table__name-error" id={errorID}>Name already used. Enter a different name.</p>}</th>
    <td><div className="people-table__accounts"><SuggestedAccountLinks busy={busy} controls={controls} nameTaken={nameTaken} suggestion={suggestion} /></div></td>
    <td><span className="state-tag">Not created</span></td>
    <td />
  </tr>;
}
