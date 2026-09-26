import { Check, RotateCcw, X } from "lucide-react";
import { useId } from "react";
import type { AccountLinkSuggestion, Person } from "../lib/api";
import { isPersonNameTaken } from "../lib/account-link-suggestions";
import { AccountChip } from "./AccountChip";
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

export function SuggestedAccountLinks({ suggestion, controls, busy }: SuggestionProps) {
  return <div className={`people-table__suggestion${suggestion.dismissed ? " people-table__suggestion--hidden" : ""}`}>
    <span className="people-table__suggestion-label">{suggestion.dismissed ? "Hidden suggestion" : "Suggested links"}</span>
    <div className="people-table__suggestion-content"><div aria-label="Proposed accounts, not linked" className="people-table__accounts">{suggestion.accounts.map((account) => <AccountChip account={account} key={account.id} proposed />)}</div><SuggestionActions busy={busy} controls={controls} suggestion={suggestion} /></div>
  </div>;
}

export function ProposedPersonRow({ suggestion, controls, busy, people }: SuggestionProps & { people: Person[] }) {
  const errorID = useId();
  const name = controls.names[suggestion.fingerprint] ?? suggestion.name.trim();
  const nameTaken = isPersonNameTaken(people, name);

  return <tr className={`people-table__proposed-person${suggestion.dismissed ? " people-table__proposed-person--hidden" : ""}`}>
    <th scope="row"><label className="people-table__proposed-name"><span>{suggestion.dismissed ? "Hidden proposal" : "Proposed person"}</span><input aria-describedby={nameTaken ? errorID : undefined} aria-invalid={nameTaken || undefined} aria-label={`Person name for ${suggestion.name} suggestion`} disabled={busy || suggestion.dismissed} maxLength={80} onChange={(event) => controls.onNameChange(suggestion.fingerprint, event.target.value)} value={name} /></label>{nameTaken && <p className="people-table__name-error" id={errorID}>Name already used. Enter a different name.</p>}</th>
    <td><div className="people-table__proposal-content"><span className="people-table__suggestion-label">Suggested accounts, not linked</span><div aria-label="Proposed accounts, not linked" className="people-table__accounts">{suggestion.accounts.map((account) => <AccountChip account={account} key={account.id} proposed />)}</div><SuggestionActions busy={busy} controls={controls} nameTaken={nameTaken} suggestion={suggestion} /></div></td>
    <td><span className="state-tag">Not created</span></td>
    <td />
  </tr>;
}

function SuggestionActions({ suggestion, controls, busy, nameTaken = false }: SuggestionProps & { nameTaken?: boolean }) {
  const name = controls.names[suggestion.fingerprint] ?? suggestion.person_name ?? suggestion.name.trim();
  const approving = controls.approvingID === suggestion.fingerprint;
  const dismissing = controls.dismissingID === suggestion.fingerprint;

  return <div className="people-table__suggestion-actions">{suggestion.dismissed ? <button className="button button--compact" disabled={busy} onClick={() => controls.onDismiss(suggestion.fingerprint, false)} type="button">{dismissing ? <WorkingIcon active /> : <RotateCcw aria-hidden="true" />}{dismissing ? "Restoring..." : "Restore"}</button> : <>
    <button className="button button--primary button--compact" disabled={busy || nameTaken || (!suggestion.person_id && !name.trim())} onClick={() => controls.onApprove(suggestion.fingerprint, name)} type="button">{approving ? <WorkingIcon active /> : <Check aria-hidden="true" />}{approving ? "Linking..." : suggestion.person_id ? "Link accounts" : "Create and link"}</button>
    <button className="button button--compact" disabled={busy} onClick={() => controls.onDismiss(suggestion.fingerprint, true)} type="button">{dismissing ? <WorkingIcon active /> : <X aria-hidden="true" />}{dismissing ? "Hiding..." : "Not the same person"}</button>
  </>}</div>;
}
