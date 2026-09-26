import { ChevronDown, KeyRound } from "lucide-react";
import { useState } from "react";
import type { Connection, RemoteAccount } from "../lib/api";
import { ServerSyncDirectionSelect, SyncDirectionSelect } from "./SyncDirectionSelect";
import { StatefulButton } from "./StatefulButton";
import { WorkingIcon } from "./WorkingIcon";

type ServerAccountsProps = {
  connection: Connection;
  onSavePIN: (accountID: string, pin: string) => void;
  provisioningAccountID: string;
  saving: boolean;
};

export function ServerAccounts({ connection, onSavePIN, provisioningAccountID, saving }: ServerAccountsProps) {
  const overrides = connection.accounts.filter((account) => account.sync_direction_override != null).length;
  const pinsNeeded = connection.accounts.filter((account) => account.credential_state === "requires_pin").length;
  return <section className="detail-section server-accounts">
    <div className="server-accounts__default"><div><h3>Sync direction</h3><p>Accounts follow this default unless overridden.</p></div><ServerSyncDirectionSelect connection={connection} disabled={saving} /></div>
    {connection.accounts.length === 0 ? <p className="detail-empty">No accounts reported.</p> : <details className="server-accounts__details">
      <summary><ChevronDown aria-hidden="true" /><span>Accounts and overrides</span><span className="server-accounts__counts">{connection.accounts.length} accounts · {overrides} {overrides === 1 ? "override" : "overrides"}</span>{pinsNeeded > 0 && <span className="server-accounts__pins">{pinsNeeded} {pinsNeeded === 1 ? "PIN" : "PINs"} needed</span>}</summary>
      <ul className={`detail-list account-manage-list${connection.accounts.some((account) => canSetPIN(connection, account)) ? " account-manage-list--with-pins" : ""}`}>{connection.accounts.map((account) => <li key={account.id}>
        <span><strong>{account.name}</strong>{account.is_administrator && <small>Administrator</small>}</span>
        <SyncDirectionSelect account={{ ...account, connection_name: connection.name }} disabled={saving} serverDirection={connection.sync_direction} />
        {canSetPIN(connection, account) && <PlexPINControl account={account} onSave={onSavePIN} pending={provisioningAccountID === account.id} />}
      </li>)}</ul>
    </details>}
  </section>;
}

function PlexPINControl({ account, onSave, pending }: { account: RemoteAccount; onSave: (accountID: string, pin: string) => void; pending: boolean }) {
  const [editing, setEditing] = useState(account.credential_state === "requires_pin");
  const [pin, setPIN] = useState("");
  if (!editing) return <span className="pin-ready"><span className="state-tag state-tag--good">Ready</span><button className="button button--compact" onClick={() => setEditing(true)} type="button">Change PIN</button></span>;
  return <form className="pin-form" onSubmit={(event) => { event.preventDefault(); onSave(account.id, pin); }}><KeyRound aria-hidden="true" /><input aria-label={`PIN for ${account.name}`} inputMode="numeric" maxLength={4} minLength={4} onChange={(event) => setPIN(event.target.value.replace(/\D/g, "").slice(0, 4))} pattern="[0-9]{4}" placeholder={account.credential_state === "requires_pin" ? "PIN required" : "New PIN"} required type="password" value={pin} /><StatefulButton active={pending} activeContent={<><WorkingIcon active /> Saving...</>} className="button" disabled={pending} idleContent="Save PIN" type="submit" />{account.credential_state !== "requires_pin" && <button className="button" disabled={pending} onClick={() => { setEditing(false); setPIN(""); }} type="button">Cancel</button>}</form>;
}
function canSetPIN(connection: Connection, account: RemoteAccount) { return connection.kind === "plex" && (account.credential_state === "requires_pin" || account.credential_state === "account"); }
