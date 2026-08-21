import { useEffect, useMemo, useState } from "react";
import { AlertTriangle, CheckCircle2, Eye, Radio, Send } from "lucide-react";
import { AppShell } from "../components/AppShell";
import { api, type ActivityItem } from "../lib/api";

type ActivityPageProps = {
  username: string;
  onLogout: () => void;
};

const filters = ["all", "playback", "conflict", "run"] as const;

export function ActivityPage({ username, onLogout }: ActivityPageProps) {
  const [activity, setActivity] = useState<ActivityItem[]>([]);
  const [filter, setFilter] = useState<(typeof filters)[number]>("all");
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  useEffect(() => {
    const controller = new AbortController();
    api.activity(controller.signal)
      .then((result) => setActivity(result.activity))
      .catch((requestError: unknown) => {
        if (requestError instanceof DOMException && requestError.name === "AbortError") return;
        setError(requestError instanceof Error ? requestError.message : "Activity could not be loaded.");
      })
      .finally(() => setLoading(false));
    return () => controller.abort();
  }, []);

  const visible = useMemo(() => filter === "all" ? activity : activity.filter((item) => item.kind === filter), [activity, filter]);

  async function logout() {
    try {
      await api.logout();
    } finally {
      onLogout();
    }
  }

  return (
    <AppShell username={username} statusLabel="Observation journal" statusDetail={`${activity.length} retained events`} onLogout={logout}>
      <main className="resource-page activity-page">
        <header className="resource-header">
          <h1>Activity</h1>
          <p>Every observed state, outbound write, blocked decision, and reconciliation run stays visible here with its source.</p>
        </header>
        {error && <div className="page-message page-message--error" role="alert">{error}</div>}
        <section className="activity-ledger" aria-labelledby="activity-ledger-title">
          <header><h2 id="activity-ledger-title">Observation journal</h2><div className="activity-filters" aria-label="Filter journal">
            {filters.map((value) => <button aria-pressed={filter === value} key={value} onClick={() => setFilter(value)} type="button">{value}</button>)}
          </div></header>
          {!loading && visible.length === 0 && <div className="resource-empty"><Radio aria-hidden="true" /><strong>No matching activity</strong><p>Run a synchronization or change playback state on a mapped server.</p></div>}
          <ol className="activity-list">
            {visible.map((item) => <li key={item.id}>
              <span className={`activity-icon activity-icon--${item.state}`}>{item.state === "blocked" || item.state === "failed" ? <AlertTriangle aria-hidden="true" /> : item.state === "observation" ? <Eye aria-hidden="true" /> : item.state === "write" ? <Send aria-hidden="true" /> : <CheckCircle2 aria-hidden="true" />}</span>
              <div><strong>{item.title}</strong><p>{item.detail}</p><small className="event-meta">{item.kind} · {item.state}</small></div>
              <time dateTime={item.at}>{new Date(item.at).toLocaleString()}</time>
            </li>)}
          </ol>
        </section>
      </main>
    </AppShell>
  );
}
