import { useMutation, useMutationState, useQuery, useQueryClient } from "@tanstack/react-query";
import { Pencil, Plus, Server, Trash2 } from "lucide-react";
import { m } from "motion/react";
import { useEffect, useState, type FormEvent } from "react";
import { ConnectionDetailDialog } from "../components/ConnectionDetailDialog";
import { DetailDialog } from "../components/DetailDialog";
import { LoadingSkeleton } from "../components/LoadingSkeleton";
import { MotionPage } from "../components/MotionPage";
import { Pill } from "../components/Pill";
import { StatefulButton } from "../components/StatefulButton";
import { WorkingIcon } from "../components/WorkingIcon";
import { api, type AutomationView, type Connection, type ProviderKind, type SyncDirection } from "../lib/api";
import { type ConnectionsCache, withLibraryEnabled } from "../lib/connection-cache";
import { refreshAfterMatchConfigurationChange } from "../lib/inventory-cache";
import { useToast } from "../lib/toast-context";

const providerDefaults: Record<ProviderKind, { label: string; url: string; credential: string }> = {
  plex: { label: "Plex", url: "http://plex.local:32400", credential: "Plex token" },
  jellyfin: { label: "Jellyfin", url: "http://jellyfin.local:8096", credential: "API key" },
  emby: { label: "Emby", url: "http://emby.local:8096", credential: "API key" },
};

export function ConnectionsPage() {
  const queryClient = useQueryClient();
  const { pushToast } = useToast();
  const [showForm, setShowForm] = useState(false);
  const [kind, setKind] = useState<ProviderKind>("plex");
  const [name, setName] = useState("Plex");
  const [baseURL, setBaseURL] = useState("");
  const [token, setToken] = useState("");
  const [syncDirection, setSyncDirection] = useState<SyncDirection>("send_receive");
  const [pendingDelete, setPendingDelete] = useState("");
  const [selectedConnectionID, setSelectedConnectionID] = useState("");

  const query = useQuery({ queryKey: ["connections"], queryFn: ({ signal }) => api.connections(signal) });
  const connections = query.data?.connections ?? [];
  const storageGroups = [...new Set(connections.map((connection) => connection.storage_group).filter(Boolean))]
    .sort((left, right) => left.localeCompare(right));
  const selectedConnection = connections.find((connection) => connection.id === selectedConnectionID) ?? null;
  const automation = useQuery({
    queryKey: ["automation"],
    queryFn: ({ signal }) => api.automation(signal),
    enabled: Boolean(selectedConnectionID),
    staleTime: 30_000,
  });
  const selectedWebhook = automation.data?.webhooks.find((webhook) => webhook.connection_id === selectedConnectionID) ?? null;
  const refreshingConnectionIDs = useMutationState<string>({
    filters: { mutationKey: ["refresh-connection"], status: "pending" },
    select: (mutation) => mutation.state.variables as string,
  });
  const updateConnection = (connection: Connection) => queryClient.setQueryData<{ connections: Connection[] }>(["connections"], (current) => ({
    connections: [...(current?.connections ?? []).filter((item) => item.id !== connection.id), connection]
      .sort((left, right) => left.name.localeCompare(right.name)),
  }));
  const create = useMutation({
    mutationFn: api.createConnection,
    onSuccess: (connection) => {
      updateConnection(connection);
      setToken("");
      setBaseURL("");
      setSyncDirection("send_receive");
      setShowForm(false);
      pushToast(`${connection.name} connected. ${connection.accounts.length} users and ${connection.libraries.length} libraries found.`);
    },
    onError: (error) => pushToast(error.message, { tone: "error" }),
  });
  const refresh = useMutation({
    mutationKey: ["refresh-connection"],
    mutationFn: api.refreshConnection,
    onSuccess: (connection) => {
      updateConnection(connection);
      pushToast(`${connection.name} refreshed.`);
    },
    onError: (error) => pushToast(error.message, { tone: "error" }),
  });
  const update = useMutation({
    mutationFn: ({ id, name, baseURL, token, storageGroup }: { id: string; name: string; baseURL: string; token: string; storageGroup: string }) => api.updateConnection(id, { name, base_url: baseURL, token, storage_group: storageGroup }),
    onSuccess: async (connection) => {
      updateConnection(connection);
      pushToast(`${connection.name} updated.`);
      await refreshAfterMatchConfigurationChange(queryClient);
    },
    onError: (error) => pushToast(error.message, { tone: "error" }),
  });
  const remove = useMutation({
    mutationFn: api.deleteConnection,
    onSuccess: (_, id) => {
      queryClient.setQueryData<{ connections: Connection[] }>(["connections"], (current) => ({ connections: (current?.connections ?? []).filter((item) => item.id !== id) }));
      setPendingDelete("");
      pushToast("Server removed.");
    },
    onError: (error) => pushToast(error.message, { tone: "error" }),
  });
  const provision = useMutation({
    mutationFn: ({ accountID, pin }: { connectionID: string; accountID: string; pin: string }) => api.provisionAccountCredential(accountID, pin),
    onSuccess: (account, variables) => {
      const connection = connections.find((item) => item.id === variables.connectionID);
      if (connection) updateConnection({ ...connection, accounts: connection.accounts.map((item) => item.id === account.id ? account : item) });
      pushToast(`${account.name} PIN saved.`);
    },
    onError: (error) => pushToast(error.message, { tone: "error" }),
  });
  const updateLibrary = useMutation({
    mutationFn: ({ connectionID, libraryID, enabled }: { connectionID: string; libraryID: string; enabled: boolean }) => api.updateLibrary(connectionID, libraryID, enabled),
    onMutate: async (variables) => {
      await queryClient.cancelQueries({ queryKey: ["connections"] });
      const previous = queryClient.getQueryData<ConnectionsCache>(["connections"]);
      queryClient.setQueryData<ConnectionsCache>(["connections"], (current) => current
        ? withLibraryEnabled(current, variables.connectionID, variables.libraryID, variables.enabled)
        : current);
      return { previous };
    },
    onError: (_error, _variables, context) => {
      if (context?.previous) queryClient.setQueryData(["connections"], context.previous);
      pushToast(_error.message, { tone: "error" });
    },
    onSuccess: async (connection, variables) => {
      updateConnection(connection);
      const library = connection.libraries.find((item) => item.id === variables.libraryID);
      pushToast(`${library?.name ?? "Library"} ${variables.enabled ? "included" : "excluded"}.`);
      await refreshAfterMatchConfigurationChange(queryClient);
    },
  });
  const configureWebhook = useMutation({
    mutationFn: ({ connectionID, rotate }: { connectionID: string; rotate: boolean }) => api.ensureWebhook(connectionID, rotate),
    onSuccess: (webhook, variables) => {
      queryClient.setQueryData<AutomationView>(["automation"], (current) => current ? {
        ...current,
        webhooks: [...current.webhooks.filter((item) => item.connection_id !== webhook.connection_id), webhook],
      } : current);
      pushToast(variables.rotate ? "Webhook URL replaced." : "Webhook URL created.");
    },
    onError: (error) => pushToast(error.message, { tone: "error" }),
  });
  const error = query.error?.message || "";
  const refreshPending = refreshingConnectionIDs.length > 0;
  const busy = create.isPending || update.isPending || refreshPending || remove.isPending || provision.isPending || updateLibrary.isPending || configureWebhook.isPending;

  useEffect(() => {
    if (automation.error) pushToast(automation.error.message, { tone: "error" });
  }, [automation.error, pushToast]);

  function chooseProvider(nextKind: ProviderKind) {
    setKind(nextKind);
    setName(providerDefaults[nextKind].label);
    setBaseURL("");
  }

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    create.mutate({ kind, name, base_url: baseURL, token, sync_direction: syncDirection });
  }

  async function copyWebhook() {
    if (!selectedWebhook) return;
    try {
      await navigator.clipboard.writeText(`${window.location.origin}${selectedWebhook.path}`);
      pushToast("Webhook URL copied.");
    } catch {
      pushToast("Could not copy the webhook URL. Select and copy it manually.", { tone: "error" });
    }
  }

  return (
    <MotionPage>
        <header className="page-header">
          <div><h1>Servers</h1><p>Connect Plex, Jellyfin, and Emby.</p></div>
          <button aria-haspopup="dialog" className="button button--primary" onClick={() => setShowForm(true)} type="button"><Plus aria-hidden="true" /> Add server</button>
        </header>

        {error && <div className="message message--error" role="alert">{error}</div>}

        <DetailDialog onClose={() => setShowForm(false)} open={showForm} title="Add server" wide>
          <form className="form-grid p-0" onSubmit={submit}>
            <fieldset className="provider-picker"><legend>Server type</legend><div>{(Object.keys(providerDefaults) as ProviderKind[]).map((value) => <button aria-pressed={kind === value} key={value} onClick={() => chooseProvider(value)} type="button">{providerDefaults[value].label}</button>)}</div></fieldset>
            <label><span>Name</span><input maxLength={80} minLength={2} onChange={(event) => setName(event.target.value)} required value={name} /></label>
            <label><span>URL</span><input onChange={(event) => setBaseURL(event.target.value)} placeholder={providerDefaults[kind].url} required type="url" value={baseURL} /></label>
            <label><span>{providerDefaults[kind].credential}</span><input autoComplete="off" maxLength={4096} onChange={(event) => setToken(event.target.value)} required type="password" value={token} /><small>Encrypted before it is stored.</small></label>
            <label className="server-create-direction"><span className="sr-only">Sync direction</span><select aria-describedby="new-server-direction-help" disabled={create.isPending} onChange={(event) => setSyncDirection(event.target.value as SyncDirection)} value={syncDirection}><option value="send_receive">Send and receive</option><option value="send_only">Send only</option></select><small id="new-server-direction-help">Send only supplies watch state and receives no changes. Accounts follow this default unless overridden.</small></label>
            <div className="form-actions gap-2"><button className="button" onClick={() => setShowForm(false)} type="button">Cancel</button><StatefulButton active={create.isPending} activeContent={<><WorkingIcon active /> Testing...</>} className="button button--primary" disabled={create.isPending} idleContent="Test and add" type="submit" /></div>
          </form>
        </DetailDialog>

        <section className="panel" aria-labelledby="server-list-title">
          <div className="panel-heading"><h2 id="server-list-title">Connected servers</h2><span>{connections.length}</span></div>
          {query.isPending ? <LoadingSkeleton count={3} label="Loading servers" /> : connections.length === 0 ? (
            <div className="empty-panel"><Server aria-hidden="true" /><div><h2>No servers connected</h2><p>Add a server to start.</p></div></div>
          ) : (
            <div className="server-list">
              {connections.map((connection) => {
                const overrides = connection.accounts.filter((account) => account.sync_direction_override != null).length;
                return (
                <m.article className="server-row" key={connection.id}>
                  <span className={`provider-icon provider-icon--${connection.kind}`}>{connection.kind.slice(0, 1).toUpperCase()}</span>
                  <div className="server-row__name"><h3><button className="detail-trigger detail-trigger--heading" onClick={() => setSelectedConnectionID(connection.id)} type="button">{connection.name}</button></h3><p>{connection.server_name} {connection.server_version}</p><code>{connection.base_url}</code></div>
                  <dl>
                    <div><dt>Sync direction</dt><dd className="server-row__direction"><Pill tone={connection.sync_direction === "send_only" ? "info" : "neutral"}>{connection.sync_direction === "send_only" ? "Send only" : "Send and receive"}</Pill>{overrides > 0 && <small>{overrides} account {overrides === 1 ? "override" : "overrides"}</small>}</dd></div>
                    <div><dt>Users</dt><dd>{connection.accounts.length}</dd></div>
                    <div><dt>Libraries</dt><dd>{connection.libraries.filter((library) => library.enabled).length} of {connection.libraries.filter((library) => library.supported).length}</dd></div>
                  </dl>
                  <div className="server-row__actions">
                    <button aria-label={`Edit ${connection.name}`} className="icon-button icon-button--compact" disabled={busy} onClick={() => setSelectedConnectionID(connection.id)} title={`Edit ${connection.name}`} type="button"><Pencil aria-hidden="true" /></button>
                    <button aria-busy={refreshingConnectionIDs.includes(connection.id)} aria-label={refreshingConnectionIDs.includes(connection.id) ? `Refreshing ${connection.name}` : `Refresh ${connection.name}`} className="icon-button icon-button--compact" disabled={busy} onClick={() => refresh.mutate(connection.id)} title={`Refresh ${connection.name}`} type="button"><WorkingIcon active={refreshingConnectionIDs.includes(connection.id)} /></button>
                    {pendingDelete === connection.id ? <span className="confirm-actions"><button className="button button--danger button--compact" disabled={busy} onClick={() => remove.mutate(connection.id)} type="button">Remove</button><button className="button button--compact" onClick={() => setPendingDelete("")} type="button">Cancel</button></span> : <button aria-label={`Remove ${connection.name}`} className="icon-button icon-button--compact icon-button--danger" onClick={() => setPendingDelete(connection.id)} title={`Remove ${connection.name}`} type="button"><Trash2 aria-hidden="true" /></button>}
                  </div>
                </m.article>
                );
              })}
            </div>
          )}
        </section>
        <ConnectionDetailDialog
          connection={selectedConnection}
          onClose={() => setSelectedConnectionID("")}
          onConfigureWebhook={(rotate) => { if (selectedConnection) configureWebhook.mutate({ connectionID: selectedConnection.id, rotate }); }}
          onCopyWebhook={() => void copyWebhook()}
          onSave={(input) => { if (selectedConnection) update.mutate({ id: selectedConnection.id, name: input.name, baseURL: input.base_url, token: input.token, storageGroup: input.storage_group }); }}
          onSavePIN={(accountID, pin) => { if (selectedConnection) provision.mutate({ connectionID: selectedConnection.id, accountID, pin }); }}
          onSetLibrary={(libraryID, enabled) => { if (selectedConnection) updateLibrary.mutate({ connectionID: selectedConnection.id, libraryID, enabled }); }}
          provisioningAccountID={provision.isPending ? provision.variables?.accountID ?? "" : ""}
          saving={update.isPending}
          storageGroups={storageGroups}
          updatingLibraryID={updateLibrary.isPending ? updateLibrary.variables?.libraryID ?? "" : ""}
          webhook={selectedWebhook}
          webhookLoading={automation.isPending}
          webhookSaving={configureWebhook.isPending}
          key={selectedConnectionID || "closed"}
        />
    </MotionPage>
  );
}
