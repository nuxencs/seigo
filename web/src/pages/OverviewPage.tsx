import { useMutation, useMutationState, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { AlertTriangle, CheckCircle2, Clock3, Server, UsersRound } from "lucide-react";
import { useState } from "react";
import { ActivityDetailDialog } from "../components/ActivityDetailDialog";
import { LoadingSkeleton } from "../components/LoadingSkeleton";
import { MotionPage } from "../components/MotionPage";
import { StatefulButton } from "../components/StatefulButton";
import { WorkingIcon } from "../components/WorkingIcon";
import { api, type ActivityItem } from "../lib/api";
import { useToast } from "../lib/toast-context";

export function OverviewPage() {
  const queryClient = useQueryClient();
  const { pushToast } = useToast();
  const [selectedActivity, setSelectedActivity] = useState<ActivityItem | null>(null);
  const pendingSyncs = useMutationState({ filters: { mutationKey: ["reconcile"], status: "pending" }, select: () => true });
  const overview = useQuery({
    queryKey: ["overview"],
    queryFn: ({ signal }) => api.overview(signal),
    refetchInterval: 30_000,
  });
  const reconcile = useMutation({
    mutationKey: ["reconcile"],
    mutationFn: api.reconcile,
    onSuccess: async () => {
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ["overview"] }),
        queryClient.invalidateQueries({ queryKey: ["activity"] }),
        queryClient.invalidateQueries({ queryKey: ["automation"] }),
        queryClient.invalidateQueries({ queryKey: ["inventory"] }),
        queryClient.invalidateQueries({ queryKey: ["inventory-summary"] }),
      ]);
      pushToast("Sync complete.");
    },
    onError: (error) => pushToast(error.message, { tone: "error" }),
  });

  const data = overview.data;
  const error = overview.error?.message || "";
  const state = data?.status.state ?? "checking";
  const statusLabel = data?.status.label ?? "Checking servers";
  const statusDetail = data?.status.detail ?? "This normally takes a few seconds.";
  const needsSetup = data ? data.counts.connections === 0 || data.counts.people === 0 : false;
  const syncPending = pendingSyncs.length > 0;

  return (
    <MotionPage className="page overview-page">
        <header className="page-header">
          <div>
            <h1>Overview</h1>
            <p>Watch-state sync for Plex, Jellyfin, and Emby.</p>
          </div>
          <StatefulButton active={syncPending} activeContent={<><WorkingIcon active /> Syncing...</>} aria-busy={syncPending} className="button button--primary button--compact" disabled={syncPending} idleContent={<><WorkingIcon active={false} /> Sync now</>} onClick={() => reconcile.mutate()} type="button" />
        </header>

        {error && <div className="message message--error" role="alert">{error}</div>}

        <section className={`health-panel health-panel--${state}`} aria-labelledby="sync-status-title">
          <span className="health-panel__icon">
            {state === "degraded" || state === "attention" ? <AlertTriangle aria-hidden="true" /> : <CheckCircle2 aria-hidden="true" />}
          </span>
          <div>
            <h2 id="sync-status-title">{statusLabel}</h2>
            <p>{statusDetail}</p>
          </div>
          <dl className="health-meta">
            <div><dt>Last check</dt><dd>{formatTime(data?.status.sync.last_check_at)}</dd></div>
            <div><dt>Next check</dt><dd>{formatTime(data?.status.sync.next_check_at)}</dd></div>
          </dl>
        </section>

        <section className="summary-strip" aria-label="Setup summary">
          <Link to="/connections"><Server aria-hidden="true" /><span>Servers</span><strong>{data?.counts.connections ?? "–"}</strong></Link>
          <Link to="/people"><UsersRound aria-hidden="true" /><span>People</span><strong>{data?.counts.people ?? "–"}</strong></Link>
          <Link search={{ view: "review", media: "all", query: "", page: 1 }} to="/matches"><AlertTriangle aria-hidden="true" /><span>Needs review</span><strong>{data?.counts.blocked ?? "–"}</strong></Link>
        </section>

        {needsSetup && (
          <section className="panel setup-panel" aria-labelledby="setup-title">
            <div className="panel-heading"><h2 id="setup-title">Finish setup</h2></div>
            <ol className="setup-list">
              <li className={(data?.counts.connections ?? 0) > 0 ? "is-complete" : ""}>
                <CheckCircle2 aria-hidden="true" />
                <div><strong>Add a server</strong><span>Connect Plex, Jellyfin, or Emby.</span></div>
                <Link className="button button--compact" to="/connections">Open servers</Link>
              </li>
              <li className={(data?.counts.people ?? 0) > 0 ? "is-complete" : ""}>
                <CheckCircle2 aria-hidden="true" />
                <div><strong>Link server users</strong><span>Group the accounts that belong to the same person.</span></div>
                <Link className="button button--compact" to="/people">Open people</Link>
              </li>
            </ol>
          </section>
        )}

        <div className="overview-grid">
          <section className="panel" aria-labelledby="servers-title">
            <div className="panel-heading"><h2 id="servers-title">Servers</h2><Link to="/connections">Manage</Link></div>
            {overview.isPending ? <LoadingSkeleton count={3} label="Loading servers" /> : !data?.connections.length ? <EmptyRow text="No servers connected." /> : (
              <div className="compact-list">
                {data.connections.map((connection) => (
                  <div className="compact-row" key={connection.id}>
                    <span className={`provider-icon provider-icon--${connection.kind}`}>{connection.kind.slice(0, 1).toUpperCase()}</span>
                    <div><strong>{connection.name}</strong><small>{connection.server_name} {connection.server_version}</small></div>
                    <span className="state-tag state-tag--good">Available</span>
                    <span>{connection.accounts.length} users</span>
                  </div>
                ))}
              </div>
            )}
          </section>

          <section className="panel" aria-labelledby="activity-title">
            <div className="panel-heading"><h2 id="activity-title">Recent activity</h2><Link search={{ kind: "all", page: 1 }} to="/activity">View all</Link></div>
            {overview.isPending ? <LoadingSkeleton count={4} label="Loading recent activity" /> : !data?.activity.length ? <EmptyRow text="No sync activity yet." /> : (
              <div className="compact-list">
                {data.activity.slice(0, 6).map((item) => (
                  <div className="compact-row activity-row" key={item.id}>
                    <span className={`event-dot event-dot--${item.state}`} aria-hidden="true" />
                    <div><button className="detail-trigger detail-trigger--strong" onClick={() => setSelectedActivity(item)} type="button">{item.title}</button><small>{item.detail}</small></div>
                    <time dateTime={item.at}>{new Date(item.at).toLocaleString()}</time>
                  </div>
                ))}
              </div>
            )}
          </section>
        </div>
        <ActivityDetailDialog activity={selectedActivity} onClose={() => setSelectedActivity(null)} />
    </MotionPage>
  );
}

function EmptyRow({ text }: { text: string }) {
  return <div className="empty-row"><Clock3 aria-hidden="true" /><span>{text}</span></div>;
}

function formatTime(value?: string) {
  if (!value) return "Not yet";
  return new Date(value).toLocaleString();
}
