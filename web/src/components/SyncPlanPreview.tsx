import { DetailButton } from "./DetailButton";
import { Button } from "./Button";
import { PanelHeader } from "./PanelHeader";
import { EmptyState } from "./EmptyState";
import { InlineMessage } from "./InlineMessage";
import { StatusLabel } from "./StatusLabel";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { Check, CheckCircle2 } from "lucide-react";
import { useRef, useState, type ReactNode } from "react";
import { api, type AccountItem, type SyncPlan } from "../lib/api";
import { PaginationBar } from "./PaginationBar";
import { StatefulButton } from "./StatefulButton";
import { WorkingIcon } from "./WorkingIcon";

type SyncPlanPreviewProps = {
  applying: boolean;
  baselineName: string;
  busy: boolean;
  onApply: () => void;
  onSelectItem: (item: AccountItem) => void;
  plan: SyncPlan;
};

export function SyncPlanPreview({ applying, baselineName, busy, onApply, onSelectItem, plan }: SyncPlanPreviewProps) {
  const [page, setPage] = useState(1);
  const tableScroll = useRef<HTMLDivElement>(null);
  const offset = (page - 1) * 50;
  const mutations = useQuery({
    queryKey: ["sync-plan-mutations", plan.id, offset],
    queryFn: ({ signal }) => api.syncPlanMutations(plan.id, offset, signal),
    enabled: plan.mutation_count > 0,
    gcTime: 60_000,
    placeholderData: keepPreviousData,
  });
  const pagination = !mutations.isPlaceholderData && mutations.data ? mutations.data.pagination : { total: plan.mutation_count, limit: 50, offset };
  const changeCount = plan.mutation_count.toLocaleString();
  const canApply = plan.status !== "applied" && plan.status !== "applying";
  const reviewUnavailable = plan.mutation_count > 0 && (!mutations.data || mutations.isError);
  const applyLabel = plan.mutation_count === 0 ? "Enable automatic sync" : plan.status === "failed" ? "Retry remaining changes" : "Apply changes";
  const loadingPage = mutations.isPending || mutations.isPlaceholderData;

  function changePage(nextPage: number) {
    setPage(nextPage);
    if (tableScroll.current) tableScroll.current.scrollTop = 0;
  }

  return (
    <section className="panel table-panel sync-preview" aria-labelledby="preview-title">
      <PanelHeader actions={<div className="sync-preview__actions">
        <StatusLabel state={plan.status} />
        {canApply && <StatefulButton active={applying} activeContent={<><WorkingIcon active /> Applying...</>} variant="primary" disabled={busy || reviewUnavailable} idleContent={<><Check aria-hidden="true" />{applyLabel}</>} onClick={onApply} type="button" />}
      </div>} className="sync-preview__heading" description={<>From {baselineName}</>} id="preview-title" title={<>{plan.person_name}: {changeCount} changes</>} />
      {plan.status === "failed" && <p className="sync-preview__notice">Successful changes will not repeat.</p>}
      {plan.mutation_count === 0 ? (
        <EmptyState description={plan.status === "applied" ? "Automatic sync is active." : "Enable automatic sync to keep future changes in sync."} icon={<CheckCircle2 aria-hidden="true" />} title="Nothing needs to change" />
      ) : (
        <>
          {mutations.isError && <InlineMessage actions={<Button size="compact" onClick={() => void mutations.refetch()} type="button">Try again</Button>} className="sync-preview__error">{mutations.error.message}</InlineMessage>}
          <div aria-busy={mutations.isFetching} className={`table-scroll sync-preview__table-scroll${plan.mutation_count > 50 ? " sync-preview__table-scroll--paged" : ""}`} ref={tableScroll} tabIndex={0} role="region" aria-label="Sync changes">
            <table className="data-table sync-preview__table">
              <colgroup><col /><col /><col /><col /><col /></colgroup>
              <thead><tr><th>Title</th><th>Destination</th><th>Current</th><th>New</th><th>Status</th></tr></thead>
              <tbody>{mutations.isPending ? <SyncPreviewSkeletonRows /> : (mutations.data?.mutations ?? []).map((mutation) => (
                <tr key={mutation.id}>
                  <SyncPreviewCell loading={loadingPage} kind="title"><DetailButton disabled={loadingPage} onClick={() => onSelectItem(mutation.destination)} type="button">{displayMutationTitle(mutation.destination)}</DetailButton></SyncPreviewCell>
                  <SyncPreviewCell loading={loadingPage} kind="server" secondary>{mutation.destination.connection_name}<small>{mutation.destination.account_name}</small></SyncPreviewCell>
                  <SyncPreviewCell loading={loadingPage} kind="status" secondary={mutation.from.status === "in_progress"}><PlaybackValue status={mutation.from.status} position={mutation.from.position_ms} /></SyncPreviewCell>
                  <SyncPreviewCell loading={loadingPage} kind="status" secondary={mutation.to.status === "in_progress"}><PlaybackValue status={mutation.to.status} position={mutation.to.position_ms} /></SyncPreviewCell>
                  <SyncPreviewCell loading={loadingPage} kind="status" secondary={Boolean(mutation.error_message)}><StatusLabel state={mutation.state} />{mutation.error_message && <small>{mutation.error_message}</small>}</SyncPreviewCell>
                </tr>
              ))}</tbody>
            </table>
            {loadingPage && <span className="sr-only" role="status">Loading changes, page {page}</span>}
          </div>
          <PaginationBar fetching={mutations.isFetching || busy} onPage={changePage} page={page} pagination={pagination} />
        </>
      )}
    </section>
  );
}

function SyncPreviewCell({ children, kind, loading, secondary = false }: { children: ReactNode; kind: string; loading: boolean; secondary?: boolean }) {
  // Hidden previous content preserves each cell's geometry while the next page loads.
  return <td><div className="sync-preview__cell">
    <div aria-hidden={loading || undefined} className={loading ? "sync-preview__cell-content--loading" : undefined}>{children}</div>
    {loading && <span aria-hidden="true" className="skeleton-cell sync-preview__cell-skeleton"><span className={`skeleton-block skeleton-block--${kind}`} />{secondary && <span className="skeleton-block skeleton-block--metadata" />}</span>}
  </div></td>;
}

function SyncPreviewSkeletonRows() {
  return Array.from({ length: 6 }, (_, index) => <tr aria-hidden="true" className="skeleton-table-row" key={index}>
    <td><span className="skeleton-block skeleton-block--title" /></td>
    <td><span className="skeleton-cell"><span className="skeleton-block skeleton-block--server" /><span className="skeleton-block skeleton-block--metadata" /></span></td>
    <td><span className="skeleton-block skeleton-block--status" /></td>
    <td><span className="skeleton-block skeleton-block--status" /></td>
    <td><span className="skeleton-block skeleton-block--status" /></td>
  </tr>);
}

function PlaybackValue({ status, position }: { status: string; position: number }) {
  const label = status === "in_progress" ? "In progress" : status.slice(0, 1).toUpperCase() + status.slice(1);
  const minutes = Math.floor(position / 60_000);
  return <span>{label}{status === "in_progress" ? <small>{Math.floor(minutes / 60)}h {minutes % 60}m</small> : null}</span>;
}

function displayMutationTitle(item: AccountItem) {
  return item.media_type === "episode" ? `${item.series_title} S${String(item.season_number ?? 0).padStart(2, "0")}E${String(item.episode_number ?? 0).padStart(2, "0")}` : item.title;
}
