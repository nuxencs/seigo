import { DetailButton } from "../components/DetailButton";
import { PageHeader } from "../components/PageHeader";
import { InlineMessage } from "../components/InlineMessage";
import { PanelHeader } from "../components/PanelHeader";
import { EmptyState } from "../components/EmptyState";
import { useMutation, useMutationState, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { AlertTriangle, CheckCircle2, Clock3, Server, UsersRound } from "lucide-react";
import { useState } from "react";
import { ActivityDetailDialog } from "../components/ActivityDetailDialog";
import { LoadingSkeleton } from "../components/LoadingSkeleton";
import { MotionPage } from "../components/MotionPage";
import { ProviderMark } from "../components/ProviderMark";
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
        <PageHeader title="Overview" description="Watch-state sync for Plex, Jellyfin, and Emby." actions={<><StatefulButton active={syncPending} activeContent={<><WorkingIcon active /> Syncing...</>} aria-busy={syncPending} variant="primary" size="compact" disabled={syncPending} idleContent={<><WorkingIcon active={false} /> Sync now</>} onClick={() => reconcile.mutate()} type="button" /></>} />

        {error && <InlineMessage>{error}</InlineMessage>}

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
            <PanelHeader id="setup-title" title="Finish setup" />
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
            <PanelHeader id="servers-title" title="Servers" actions={<><Link to="/connections">Manage</Link></>} />
            {overview.isPending ? <LoadingSkeleton count={3} label="Loading servers" /> : !data?.connections.length ? <EmptyState description="No servers connected." icon={<Clock3 aria-hidden="true" />} /> : (
              <div className="compact-list">
                {data.connections.map((connection) => (
                  <div className="compact-row compact-row--server" key={connection.id}>
                    <ProviderMark kind={connection.kind} variant="tile" />
                    <div><strong>{connection.name}</strong><small>{connection.server_name} {connection.server_version}</small></div>
                    <span>{connection.accounts.length} users</span>
                  </div>
                ))}
              </div>
            )}
          </section>

          <section className="panel" aria-labelledby="activity-title">
            <PanelHeader id="activity-title" title="Recent activity" actions={<><Link search={{ kind: "all", page: 1 }} to="/activity">View all</Link></>} />
            {overview.isPending ? <LoadingSkeleton count={4} label="Loading recent activity" /> : !data?.activity.length ? <EmptyState description="No sync activity yet." icon={<Clock3 aria-hidden="true" />} /> : (
              <div className="compact-list">
                {data.activity.slice(0, 6).map((item) => (
                  <div className="compact-row activity-row" key={item.id}>
                    <span className={`event-dot event-dot--${item.state}`} aria-hidden="true" />
                    <div><DetailButton onClick={() => setSelectedActivity(item)} type="button">{item.title}</DetailButton><small>{item.detail}</small></div>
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


function formatTime(value?: string) {
  if (!value) return "Not yet";
  return new Date(value).toLocaleString();
}
