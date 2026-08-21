import { RefreshCw } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { AppShell } from "../components/AppShell";
import { ContinuityMatrix } from "../components/ContinuityMatrix";
import { CueSheet } from "../components/CueSheet";
import { api, type Overview } from "../lib/api";

type OverviewPageProps = {
  username: string;
  onLogout: () => void;
};

export function OverviewPage({ username, onLogout }: OverviewPageProps) {
  const [overview, setOverview] = useState<Overview | null>(null);
  const [error, setError] = useState("");
  const [syncing, setSyncing] = useState(false);

  const loadOverview = useCallback((signal?: AbortSignal) => {
    return api.overview(signal).then((result) => {
      setOverview(result);
      setError("");
    });
  }, []);

  useEffect(() => {
    const controller = new AbortController();
    loadOverview(controller.signal)
      .catch((requestError: unknown) => {
        if (requestError instanceof DOMException && requestError.name === "AbortError") return;
        setError(requestError instanceof Error ? requestError.message : "Overview unavailable.");
      });
    return () => controller.abort();
  }, [loadOverview]);

  async function syncNow() {
    setSyncing(true);
    setError("");
    try {
      await api.reconcile();
      await loadOverview();
    } catch (requestError) {
      setError(requestError instanceof Error ? requestError.message : "Synchronization failed.");
    } finally {
      setSyncing(false);
    }
  }

  async function logout() {
    try {
      await api.logout();
    } finally {
      onLogout();
    }
  }

  const statusLabel = overview?.status.label ?? (error ? "Connection interrupted" : "Checking system");
  const statusDetail = overview?.status.detail ?? (error || "Reading local state");

  return (
    <AppShell
      username={username}
      statusLabel={statusLabel}
      statusDetail={statusDetail}
      onLogout={logout}
      primaryAction={<button className="button button--primary button--compact status-sync" disabled={syncing} onClick={() => void syncNow()} type="button"><RefreshCw aria-hidden="true" /> {syncing ? "Syncing" : "Sync now"}</button>}
    >
      <main className="dashboard">
        <ContinuityMatrix overview={overview} reviewAction={overview?.counts.blocked ? <Link className="button button--compact state-review" to="/matches">Review decision</Link> : null} />
        <CueSheet activity={overview?.activity ?? []} loading={!overview && !error} />
      </main>
    </AppShell>
  );
}
