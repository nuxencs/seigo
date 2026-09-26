import { Copy, KeyRound, RefreshCw, Webhook } from "lucide-react";
import { useState, type FormEvent } from "react";
import type { Connection, RemoteAccount, Webhook as WebhookConfiguration } from "../lib/api";
import { DetailDialog } from "./DetailDialog";
import { SyncDirectionSelect } from "./SyncDirectionSelect";
import { StatefulButton } from "./StatefulButton";
import { WorkingIcon } from "./WorkingIcon";

type ConnectionDetailDialogProps = {
  connection: Connection | null;
  onClose: () => void;
  onSave: (input: { name: string; base_url: string; token: string; storage_group: string }) => void;
  onSavePIN: (accountID: string, pin: string) => void;
  onConfigureWebhook: (rotate: boolean) => void;
  onCopyWebhook: () => void;
  onSetLibrary: (libraryID: string, enabled: boolean) => void;
  provisioningAccountID: string;
  saving: boolean;
  storageGroups: string[];
  updatingLibraryID: string;
  webhook: WebhookConfiguration | null;
  webhookLoading: boolean;
  webhookSaving: boolean;
};

export function ConnectionDetailDialog({
  connection, onClose, onConfigureWebhook, onCopyWebhook, onSave, onSavePIN, onSetLibrary,
  provisioningAccountID, saving, storageGroups, updatingLibraryID, webhook, webhookLoading, webhookSaving,
}: ConnectionDetailDialogProps) {
  const [name, setName] = useState(connection?.name ?? "");
  const [baseURL, setBaseURL] = useState(connection?.base_url ?? "");
  const [token, setToken] = useState("");
  const [storageGroup, setStorageGroup] = useState(connection?.storage_group ?? "");
  const [confirmWebhookReplace, setConfirmWebhookReplace] = useState(false);

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    onSave({ name, base_url: baseURL, token, storage_group: storageGroup });
  }

  return (
    <DetailDialog onClose={onClose} open={connection !== null} title={connection ? `Manage ${connection.name}` : "Manage server"} wide>
      {connection && <>
        <section className="detail-section detail-section--first"><h3>Server settings</h3><form className="server-manage-form" onSubmit={submit}>
          <label><span>Name</span><input maxLength={80} minLength={2} onChange={(event) => setName(event.target.value)} required value={name} /></label>
          <label><span>URL</span><input onChange={(event) => setBaseURL(event.target.value)} required type="url" value={baseURL} /></label>
          <label className="server-manage-form__storage"><span>Shared storage group</span><input aria-describedby="shared-storage-help" list="shared-storage-groups" maxLength={80} onChange={(event) => setStorageGroup(event.target.value)} placeholder="Optional" value={storageGroup} /><small id="shared-storage-help">Use the same name only when servers expose the same files at the same full paths. Exact paths can then resolve metadata conflicts.</small></label>
          <datalist id="shared-storage-groups">{storageGroups.map((group) => <option key={group} value={group} />)}</datalist>
          <label className="server-manage-form__credential"><span>{credentialLabel(connection.kind)}</span><input autoComplete="off" maxLength={4096} onChange={(event) => setToken(event.target.value)} placeholder="Leave blank to keep the current value" type="password" value={token} /></label>
          <StatefulButton active={saving} activeContent={<><WorkingIcon active /> Testing...</>} className="button button--primary" disabled={saving} idleContent="Test and save" type="submit" />
        </form></section>
        <section className="detail-section"><div className="detail-section__heading"><div><h3><Webhook aria-hidden="true" /> Server webhook</h3><p>Use this URL in {providerLabel(connection.kind)} to start checks sooner. Scheduled checks still work without it.</p></div><span>Optional</span></div>{webhookLoading ? <p className="detail-empty">Loading webhook configuration...</p> : <div className="webhook-manage">{webhook ? <><code>{window.location.origin}{webhook.path}</code><div className="webhook-manage__actions"><button aria-label="Copy webhook URL" className="icon-button icon-button--compact" onClick={onCopyWebhook} title="Copy webhook URL" type="button"><Copy aria-hidden="true" /></button>{confirmWebhookReplace ? <span className="confirm-actions"><button className="button button--danger button--compact" disabled={webhookSaving} onClick={() => onConfigureWebhook(true)} type="button">Replace</button><button className="button button--compact" disabled={webhookSaving} onClick={() => setConfirmWebhookReplace(false)} type="button">Cancel</button></span> : <button className="button button--compact" disabled={webhookSaving} onClick={() => setConfirmWebhookReplace(true)} type="button"><RefreshCw aria-hidden="true" /> Replace URL</button>}</div></> : <><p className="detail-empty">No webhook URL has been created for this server.</p><StatefulButton active={webhookSaving} activeContent={<><WorkingIcon active /> Creating...</>} className="button button--compact" disabled={webhookSaving} idleContent={<><Webhook aria-hidden="true" /> Create URL</>} onClick={() => onConfigureWebhook(false)} type="button" /></>}</div>}</section>
        <section className="detail-section"><div className="detail-section__heading"><div><h3>Libraries</h3><p>Excluded libraries are removed from matching and sync. Run a scan after including one.</p></div><span>{connection.libraries.filter((library) => library.enabled).length} included</span></div>{connection.libraries.length === 0 ? <p className="detail-empty">No libraries reported.</p> : <ul className="detail-list library-manage-list">{connection.libraries.map((library) => <li key={library.id}><span><strong>{library.name}</strong><small>{library.collection_type}</small></span><label className="switch-field"><input checked={library.enabled} disabled={!library.supported || Boolean(updatingLibraryID)} onChange={(event) => onSetLibrary(library.id, event.target.checked)} type="checkbox" /><span aria-hidden="true" className="switch-control" /><span>{library.supported ? updatingLibraryID === library.id ? "Saving..." : library.enabled ? "Included" : "Excluded" : "Unsupported"}</span></label></li>)}</ul>}</section>
        <section className="detail-section"><div className="detail-section__heading"><div><h3>Users</h3><p>Send only supplies watch state. Send and receive also accepts sync changes.</p></div></div>{connection.accounts.length === 0 ? <p className="detail-empty">No users reported.</p> : <ul className="detail-list account-manage-list">{connection.accounts.map((account) => <li key={account.id}><span><strong>{account.name}</strong><small>{account.is_administrator ? "Administrator" : "User"}</small></span><SyncDirectionSelect account={{ ...account, connection_name: connection.name }} disabled={saving} />{canSetPIN(connection, account) ? <PlexPINControl account={account} onSave={onSavePIN} pending={provisioningAccountID === account.id} /> : <span className="state-tag state-tag--good">Ready</span>}</li>)}</ul>}</section>
        <section className="detail-section"><h3>Server details</h3><dl className="detail-grid">
          <div><dt>Provider</dt><dd>{providerLabel(connection.kind)}</dd></div>
          <div><dt>Status</dt><dd><span className="state-tag state-tag--good">Available</span></dd></div>
          <div><dt>Server name</dt><dd>{connection.server_name}</dd></div>
          <div><dt>Version</dt><dd>{connection.server_version || "Not reported"}</dd></div>
          <div><dt>Last checked</dt><dd>{formatTime(connection.last_checked_at)}</dd></div>
          <div><dt>Server ID</dt><dd><code>{connection.server_id}</code></dd></div>
        </dl></section>
        <section className="detail-section"><h3>Sync capabilities</h3><dl className="detail-grid"><Capability label="Playback status" value={connection.capabilities.playback_states} /><Capability label="Resume position" value={connection.capabilities.resume_position} /><Capability label="Last played time" value={connection.capabilities.last_played_at_write} /><Capability label="Active-session guard" value={connection.capabilities.active_session_guard} /></dl></section>
      </>}
    </DetailDialog>
  );
}

function Capability({ label, value }: { label: string; value: boolean }) { return <div><dt>{label}</dt><dd>{value ? "Supported" : "Not supported"}</dd></div>; }
function PlexPINControl({ account, onSave, pending }: { account: RemoteAccount; onSave: (accountID: string, pin: string) => void; pending: boolean }) {
  const [editing, setEditing] = useState(account.credential_state === "requires_pin");
  const [pin, setPIN] = useState("");
  if (!editing) return <span className="pin-ready"><span className="state-tag state-tag--good">Ready</span><button className="button button--compact" onClick={() => setEditing(true)} type="button">Change PIN</button></span>;
  return <form className="pin-form" onSubmit={(event) => { event.preventDefault(); onSave(account.id, pin); }}><KeyRound aria-hidden="true" /><input aria-label={`PIN for ${account.name}`} inputMode="numeric" maxLength={4} minLength={4} onChange={(event) => setPIN(event.target.value.replace(/\D/g, "").slice(0, 4))} pattern="[0-9]{4}" placeholder={account.credential_state === "requires_pin" ? "PIN required" : "New PIN"} required type="password" value={pin} /><StatefulButton active={pending} activeContent={<><WorkingIcon active /> Saving...</>} className="button" disabled={pending} idleContent="Save PIN" type="submit" />{account.credential_state !== "requires_pin" && <button className="button" disabled={pending} onClick={() => { setEditing(false); setPIN(""); }} type="button">Cancel</button>}</form>;
}
function canSetPIN(connection: Connection, account: RemoteAccount) { return connection.kind === "plex" && (account.credential_state === "requires_pin" || account.credential_state === "account"); }
function credentialLabel(value: Connection["kind"]) { return value === "plex" ? "Plex token" : "API key"; }
function providerLabel(value: Connection["kind"]) { return value === "plex" ? "Plex" : value === "jellyfin" ? "Jellyfin" : "Emby"; }
function formatTime(value: string) { return value ? new Date(value).toLocaleString() : "Not yet"; }
