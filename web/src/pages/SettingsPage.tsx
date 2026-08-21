import { useEffect, useMemo, useState, type FormEvent } from "react";
import { Check, Clock3, Copy, RefreshCw, Webhook } from "lucide-react";
import { AppShell } from "../components/AppShell";
import { api, type AutomationView, type Connection, type Webhook as WebhookConfiguration } from "../lib/api";

type SettingsPageProps = {
  username: string;
  onLogout: () => void;
};

export function SettingsPage({ username, onLogout }: SettingsPageProps) {
  const [view, setView] = useState<AutomationView | null>(null);
  const [connections, setConnections] = useState<Connection[]>([]);
  const [pollMinutes, setPollMinutes] = useState(5);
  const [reconcileHours, setReconcileHours] = useState(24);
  const [busy, setBusy] = useState("");
  const [pendingRotate, setPendingRotate] = useState("");
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");

  useEffect(() => {
    const controller = new AbortController();
    Promise.all([api.automation(controller.signal), api.connections(controller.signal)])
      .then(([automation, connectionResult]) => {
        setView(automation);
        setConnections(connectionResult.connections);
        setPollMinutes(automation.settings.poll_interval_seconds / 60);
        setReconcileHours(automation.settings.reconcile_interval_seconds / 3600);
      })
      .catch((requestError: unknown) => {
        if (requestError instanceof DOMException && requestError.name === "AbortError") return;
        setError(requestError instanceof Error ? requestError.message : "Automation settings could not be loaded.");
      });
    return () => controller.abort();
  }, []);

  const webhooks = useMemo(() => new Map((view?.webhooks ?? []).map((item) => [item.connection_id, item])), [view]);

  async function saveSettings(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setBusy("settings");
    setError("");
    setNotice("");
    try {
      const settings = await api.updateAutomationSettings({
        poll_interval_seconds: Math.round(pollMinutes * 60),
        reconcile_interval_seconds: Math.round(reconcileHours * 3600),
      });
      setView((current) => current ? { ...current, settings } : current);
      setNotice("Automation schedule saved. New intervals are active now.");
    } catch (requestError) {
      setError(requestError instanceof Error ? requestError.message : "Automation settings could not be saved.");
    } finally {
      setBusy("");
    }
  }

  async function configureWebhook(connectionID: string, rotate: boolean) {
    setBusy(connectionID);
    setError("");
    setNotice("");
    try {
      const webhook = await api.ensureWebhook(connectionID, rotate);
      setView((current) => current ? {
        ...current,
        webhooks: [...current.webhooks.filter((item) => item.connection_id !== connectionID), webhook],
      } : current);
      setPendingRotate("");
      setNotice(rotate ? "Webhook URL rotated. Replace the old URL in the media server." : "Webhook URL created.");
    } catch (requestError) {
      setError(requestError instanceof Error ? requestError.message : "The webhook URL could not be prepared.");
    } finally {
      setBusy("");
    }
  }

  async function copyWebhook(webhook: WebhookConfiguration) {
    const url = `${window.location.origin}${webhook.path}`;
    try {
      await navigator.clipboard.writeText(url);
      setNotice("Webhook URL copied.");
    } catch {
      setError("The browser could not copy the URL. Select it manually.");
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
    <AppShell username={username} statusLabel="Automation control" statusDetail="Webhook + poll + reconcile" onLogout={logout}>
      <main className="resource-page settings-page">
        <header className="resource-header">
          <h1>Automation</h1>
          <p>Webhooks carry the fast signal. Polling catches ordinary changes. Full reconciliation repairs anything both paths missed.</p>
        </header>

        {(error || notice) && <div className={`page-message${error ? " page-message--error" : ""}`} role={error ? "alert" : "status"}>{error || notice}</div>}

        <div className="settings-grid">
          <section className="settings-panel" aria-labelledby="cadence-title">
            <div className="settings-panel__heading"><Clock3 aria-hidden="true" /><h2 id="cadence-title">Recovery cadence</h2></div>
            <form className="resource-form" onSubmit={saveSettings}>
              <div className="form-field"><label htmlFor="poll-interval">Poll interval</label><div className="unit-input"><input id="poll-interval" max={1440} min={0.5} onChange={(event) => setPollMinutes(event.target.valueAsNumber)} required step={0.5} type="number" value={pollMinutes} /><span>minutes</span></div><small>Default 5 minutes. Allowed range: 30 seconds to 24 hours.</small></div>
              <div className="form-field"><label htmlFor="reconcile-interval">Full reconciliation</label><div className="unit-input"><input id="reconcile-interval" max={168} min={0.25} onChange={(event) => setReconcileHours(event.target.valueAsNumber)} required step={0.25} type="number" value={reconcileHours} /><span>hours</span></div><small>Default 24 hours. Allowed range: 15 minutes to 7 days.</small></div>
              <button className="button button--primary" disabled={busy === "settings"} type="submit">{busy === "settings" ? "Saving…" : "Save cadence"}</button>
            </form>
          </section>

          <section className="settings-panel settings-panel--wide" aria-labelledby="webhooks-title">
            <div className="settings-panel__heading"><Webhook aria-hidden="true" /><h2 id="webhooks-title">Provider webhooks</h2></div>
            <p className="settings-intro">Create one high-entropy URL per connection. Add it to that server's webhook settings. Any valid delivery starts a deduplicated reconciliation run.</p>
            <div className="webhook-list">
              {connections.length === 0 && <p className="settings-empty">Connect a media server before creating webhook URLs.</p>}
              {connections.map((connection) => {
                const webhook = webhooks.get(connection.id);
                const url = webhook ? `${window.location.origin}${webhook.path}` : "";
                return (
                  <article className="webhook-row" key={connection.id}>
                    <div><span className={`provider-dot provider-dot--${connection.kind}`} /><strong>{connection.name}</strong><small>{connection.kind}</small></div>
                    {webhook ? <code>{url}</code> : <p>No webhook credential yet</p>}
                    <div className="row-actions">
                      {webhook && <button aria-label={`Copy ${connection.name} webhook URL`} className="icon-button" onClick={() => void copyWebhook(webhook)} type="button"><Copy aria-hidden="true" /></button>}
                      {webhook && pendingRotate === connection.id ? (
                        <span className="confirm-actions"><button className="button button--danger button--compact" disabled={busy === connection.id} onClick={() => void configureWebhook(connection.id, true)} type="button">Confirm rotation</button><button className="button button--compact" onClick={() => setPendingRotate("")} type="button">Cancel</button></span>
                      ) : (
                        <button className="button button--compact" disabled={busy === connection.id} onClick={() => webhook ? setPendingRotate(connection.id) : void configureWebhook(connection.id, false)} type="button">{webhook ? <><RefreshCw aria-hidden="true" /> Rotate URL</> : <><Check aria-hidden="true" /> Create URL</>}</button>
                      )}
                    </div>
                  </article>
                );
              })}
            </div>
          </section>
        </div>

        <section className="settings-panel run-ledger" aria-labelledby="run-ledger-title">
          <div className="settings-panel__heading"><RefreshCw aria-hidden="true" /><h2 id="run-ledger-title">Recent runs</h2></div>
          {!view || view.runs.length === 0 ? <p className="settings-empty">No automated or manual run has completed yet.</p> : (
            <div className="run-table" role="table" aria-label="Recent synchronization runs">
              {view.runs.map((run) => (
                <div className="run-table__row" role="row" key={run.id}>
                  <span className={`run-state run-state--${run.state}`} role="cell">{run.state}</span>
                  <strong role="cell">{run.trigger}</strong>
                  <time dateTime={run.started_at} role="cell">{new Date(run.started_at).toLocaleString()}</time>
                  <span role="cell">{run.writes} writes · {run.conflicts} conflicts</span>
                  {run.error_message && <small role="cell">{run.error_message}</small>}
                </div>
              ))}
            </div>
          )}
        </section>
      </main>
    </AppShell>
  );
}
