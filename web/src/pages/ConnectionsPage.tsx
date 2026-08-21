import { useEffect, useState, type FormEvent } from "react";
import { Check, KeyRound, RefreshCw, Server, Trash2, UsersRound } from "lucide-react";
import { AppShell } from "../components/AppShell";
import { api, type Connection, type ProviderKind } from "../lib/api";

type ConnectionsPageProps = {
  username: string;
  onLogout: () => void;
};

const providerDefaults: Record<ProviderKind, { label: string; url: string; credential: string }> = {
  plex: { label: "Plex", url: "http://plex.local:32400", credential: "Plex token" },
  jellyfin: { label: "Jellyfin", url: "http://jellyfin.local:8096", credential: "API key" },
  emby: { label: "Emby", url: "http://emby.local:8096", credential: "API key" },
};

export function ConnectionsPage({ username, onLogout }: ConnectionsPageProps) {
  const [connections, setConnections] = useState<Connection[]>([]);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [kind, setKind] = useState<ProviderKind>("plex");
  const [name, setName] = useState("Plex");
  const [baseURL, setBaseURL] = useState("");
  const [token, setToken] = useState("");
  const [pendingDelete, setPendingDelete] = useState("");
  const [pins, setPins] = useState<Record<string, string>>({});
  const [provisioningID, setProvisioningID] = useState("");

  useEffect(() => {
    const controller = new AbortController();
    api
      .connections(controller.signal)
      .then((result) => {
        setConnections(result.connections);
        setError("");
      })
      .catch((requestError: unknown) => {
        if (requestError instanceof DOMException && requestError.name === "AbortError") return;
        setError(requestError instanceof Error ? requestError.message : "Connections could not be loaded.");
      })
      .finally(() => setLoading(false));
    return () => controller.abort();
  }, []);

  function chooseProvider(nextKind: ProviderKind) {
    setKind(nextKind);
    setName(providerDefaults[nextKind].label);
    setBaseURL("");
  }

  async function createConnection(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setBusy(true);
    setError("");
    setNotice("");
    try {
      const created = await api.createConnection({ kind, name, base_url: baseURL, token });
      setConnections((current) => [...current, created].sort((left, right) => left.name.localeCompare(right.name)));
      setToken("");
      setNotice(`${created.server_name} connected. ${created.accounts.length} accounts and ${created.libraries.length} libraries discovered.`);
    } catch (requestError) {
      setError(requestError instanceof Error ? requestError.message : "The connection could not be created.");
    } finally {
      setBusy(false);
    }
  }

  async function refresh(connectionID: string) {
    setBusy(true);
    setError("");
    try {
      const refreshed = await api.refreshConnection(connectionID);
      setConnections((current) => current.map((item) => (item.id === refreshed.id ? refreshed : item)));
      setNotice(`${refreshed.name} discovery refreshed.`);
    } catch (requestError) {
      setError(requestError instanceof Error ? requestError.message : "The connection could not be refreshed.");
    } finally {
      setBusy(false);
    }
  }

  async function remove(connectionID: string) {
    setBusy(true);
    setError("");
    try {
      await api.deleteConnection(connectionID);
      setConnections((current) => current.filter((item) => item.id !== connectionID));
      setPendingDelete("");
      setNotice("Connection removed. Its account mappings were removed with it.");
    } catch (requestError) {
      setError(requestError instanceof Error ? requestError.message : "The connection could not be removed.");
    } finally {
      setBusy(false);
    }
  }

  async function provisionCredential(event: FormEvent<HTMLFormElement>, connectionID: string, accountID: string) {
    event.preventDefault();
    setProvisioningID(accountID);
    setError("");
    setNotice("");
    try {
      const updated = await api.provisionAccountCredential(accountID, pins[accountID] ?? "");
      setConnections((current) => current.map((connection) => connection.id === connectionID ? {
        ...connection,
        accounts: connection.accounts.map((account) => account.id === updated.id ? updated : account),
      } : connection));
      setPins((current) => ({ ...current, [accountID]: "" }));
      setNotice(`${updated.name} is ready to synchronize.`);
    } catch (requestError) {
      setError(requestError instanceof Error ? requestError.message : "The Plex account credential could not be prepared.");
    } finally {
      setProvisioningID("");
    }
  }

  async function logout() {
    try {
      await api.logout();
    } finally {
      onLogout();
    }
  }

  return (
    <AppShell username={username} statusLabel="Connection control" statusDetail={`${connections.length} configured`} onLogout={logout}>
      <main className="resource-page">
        <header className="resource-header">
          <h1>Media connections</h1>
          <p>Add an administrator credential once. seigo encrypts it locally, tests the server, then discovers accounts and libraries.</p>
        </header>

        {(error || notice) && <div className={`page-message${error ? " page-message--error" : ""}`} role={error ? "alert" : "status"}>{error || notice}</div>}

        <div className="resource-layout">
          <section className="connection-form-panel" aria-labelledby="add-connection-title">
            <h2 id="add-connection-title">Connect a server</h2>
            <form className="resource-form" onSubmit={createConnection}>
              <fieldset className="provider-picker">
                <legend>Provider</legend>
                <div>
                  {(Object.keys(providerDefaults) as ProviderKind[]).map((providerKind) => (
                    <button aria-pressed={kind === providerKind} key={providerKind} onClick={() => chooseProvider(providerKind)} type="button">
                      {providerDefaults[providerKind].label}
                    </button>
                  ))}
                </div>
              </fieldset>
              <label><span>Connection name</span><input maxLength={80} minLength={2} onChange={(event) => setName(event.target.value)} required value={name} /></label>
              <label><span>Server URL</span><input inputMode="url" onChange={(event) => setBaseURL(event.target.value)} placeholder={providerDefaults[kind].url} required type="url" value={baseURL} /></label>
              <div className="form-field"><label htmlFor="provider-token">{providerDefaults[kind].credential}</label><input aria-describedby="provider-token-help" autoComplete="off" id="provider-token" maxLength={4096} onChange={(event) => setToken(event.target.value)} required type="password" value={token} /><small id="provider-token-help">Stored with AES-256-GCM. It is never returned by the API.</small></div>
              <button className="button button--primary button--wide" disabled={busy} type="submit">{busy ? "Testing server…" : "Test and connect"}</button>
            </form>
          </section>

          <section className="connection-list" aria-labelledby="configured-title">
            <div className="section-heading"><h2 id="configured-title">{loading ? "Reading channels" : `${connections.length} ${connections.length === 1 ? "server" : "servers"}`}</h2></div>
            {!loading && connections.length === 0 && (
              <div className="resource-empty"><Server aria-hidden="true" /><strong>No connection yet</strong><p>Use the form to open the first provider channel. Nothing is written to that server during discovery.</p></div>
            )}
            {connections.map((connection) => (
              <article className="connection-row" key={connection.id}>
                <header>
                  <span className={`provider-badge provider-badge--${connection.kind}`}><Server aria-hidden="true" /></span>
                  <div><h3>{connection.name}</h3><p>{connection.kind} · {connection.server_name} · {connection.server_version || "version unknown"}</p></div>
                  <span className="availability"><Check aria-hidden="true" /> Available</span>
                </header>
                <div className="connection-facts">
                  <span><UsersRound aria-hidden="true" /><strong>{connection.accounts.length}</strong> accounts</span>
                  <span><Server aria-hidden="true" /><strong>{connection.libraries.filter((library) => library.supported).length}</strong> supported libraries</span>
                  <span><KeyRound aria-hidden="true" /><strong>{connection.accounts.filter((account) => account.credential_state === "requires_pin").length}</strong> credentials pending</span>
                </div>
                <div className="capability-ribbon" aria-label={`${connection.name} synchronization capabilities`}>
                  <span><Check aria-hidden="true" /> Watch state and resume</span>
                  <span><Check aria-hidden="true" /> Active-play protection</span>
                  <span>{connection.capabilities.last_played_at_write ? <Check aria-hidden="true" /> : <span aria-hidden="true">~</span>} Last played {connection.capabilities.last_played_at_write ? "written" : "read only"}</span>
                </div>
                <div className="discovery-strip">
                  <div className="account-discovery"><span>Accounts</span>
                    {connection.accounts.length === 0 ? <p>None returned</p> : (
                      <div className="account-credential-list">
                        {connection.accounts.map((account) => (
                          <div className="account-credential" key={account.id}>
                            <div><strong>{account.name}</strong><small>{account.credential_state === "requires_pin" ? "PIN required" : "Ready"}</small></div>
                            {account.credential_state === "requires_pin" && (
                              <form onSubmit={(event) => void provisionCredential(event, connection.id, account.id)}>
                                <label className="sr-only" htmlFor={`plex-pin-${account.id}`}>Plex PIN for {account.name}</label>
                                <input autoComplete="off" id={`plex-pin-${account.id}`} inputMode="numeric" maxLength={4} minLength={4} onChange={(event) => setPins((current) => ({ ...current, [account.id]: event.target.value.replace(/\D/g, "").slice(0, 4) }))} pattern="[0-9]{4}" placeholder="4-digit PIN" required type="password" value={pins[account.id] ?? ""} />
                                <button className="button button--compact" disabled={provisioningID === account.id} type="submit">{provisioningID === account.id ? "Checking…" : "Unlock"}</button>
                              </form>
                            )}
                          </div>
                        ))}
                      </div>
                    )}
                  </div>
                  <div><span>Libraries</span><p>{connection.libraries.map((library) => `${library.name}${library.supported ? "" : " (ignored)"}`).join(" · ") || "None returned"}</p></div>
                </div>
                <footer>
                  <code>{connection.base_url}</code>
                  <div className="row-actions">
                    <button className="button button--compact" disabled={busy} onClick={() => void refresh(connection.id)} type="button"><RefreshCw aria-hidden="true" /> Refresh</button>
                    {pendingDelete === connection.id ? (
                      <span className="confirm-actions"><button className="button button--danger button--compact" disabled={busy} onClick={() => void remove(connection.id)} type="button">Confirm removal</button><button className="button button--compact" onClick={() => setPendingDelete("")} type="button">Cancel</button></span>
                    ) : (
                      <button aria-label={`Remove ${connection.name}`} className="icon-button" onClick={() => setPendingDelete(connection.id)} type="button"><Trash2 aria-hidden="true" /></button>
                    )}
                  </div>
                </footer>
              </article>
            ))}
          </section>
        </div>
      </main>
    </AppShell>
  );
}
