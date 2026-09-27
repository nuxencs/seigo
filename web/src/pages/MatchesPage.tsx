import { DetailButton } from "../components/DetailButton";
import { Button, IconButton } from "../components/Button";
import { EmptyState } from "../components/EmptyState";
import { PageHeader } from "../components/PageHeader";
import { InlineMessage } from "../components/InlineMessage";
import { PanelHeader } from "../components/PanelHeader";
import { StatusLabel } from "../components/StatusLabel";
import { useMutation, useMutationState, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link, useNavigate } from "@tanstack/react-router";
import { AlertTriangle, Check, CheckCircle2, CircleOff, Film, Library, Lightbulb, ScanSearch, Search, Tv2, Undo2, X } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { MatchDetailDialog } from "../components/MatchDetailDialog";
import { LoadingSkeleton, MatchTableSkeletonRows } from "../components/LoadingSkeleton";
import { MotionPage } from "../components/MotionPage";
import { PaginationBar } from "../components/PaginationBar";
import { StatefulButton } from "../components/StatefulButton";
import { WorkingIcon } from "../components/WorkingIcon";
import {
  api,
  type InventoryMediaType,
  type InventoryPageView,
  type InventoryScanStatus,
  type InventorySummaryView,
  type InventoryView,
  type MatchCandidate,
  type MediaGroup,
  type ServerItem,
} from "../lib/api";
import { displayMediaTitle, identityLabel, plainMatchStatus } from "../lib/match-presentation";
import { refreshAfterInventoryScan, withInventoryScanStatus } from "../lib/inventory-cache";
import { paginationRangeLabel } from "../lib/pagination";
import { useToast } from "../lib/toast-context";
import { matchesRoute } from "../router";

const emptyView: InventoryView = {
  summary: { items: 0, copies: 0, matched: 0, matched_copies: 0, suggested: 0, conflicts: 0, dismissed: 0, unmatched: 0 },
  items: [], groups: [], candidates: [], pagination: { offset: 0, limit: 50, total: 0 }, scan: { state: "idle" },
};

const candidateViews = new Set<InventoryPageView>(["review", "conflict", "suggested", "dismissed"]);

export function MatchesPage() {
  const queryClient = useQueryClient();
  const { pushToast } = useToast();
  const navigate = useNavigate({ from: "/matches" });
  const search = matchesRoute.useSearch();
  const selectedView = search.view;
  const mediaType = search.media;
  const offset = (search.page - 1) * 50;
  const [queryDraft, setQueryDraft] = useState({ source: search.query, value: search.query });
  const queryInput = queryDraft.source === search.query ? queryDraft.value : search.query;
  const [selectedCandidate, setSelectedCandidate] = useState<MatchCandidate | null>(null);
  const [selectedItem, setSelectedItem] = useState<ServerItem | null>(null);
  const [selectedGroup, setSelectedGroup] = useState<MediaGroup | null>(null);
  const previousScanState = useRef(emptyView.scan.state);
  const scanState = useQuery<InventoryScanStatus>({
    queryKey: ["inventory-scan-state"],
    queryFn: () => Promise.resolve(emptyView.scan),
    enabled: false,
    initialData: () => queryClient.getQueryData<InventorySummaryView>(["inventory-summary", mediaType])?.scan
      ?? queryClient.getQueriesData<InventoryView>({ queryKey: ["inventory"] }).find(([, data]) => data)?.[1]?.scan
      ?? emptyView.scan,
  });
  const scanStatus = scanState.data;
  const scanRequests = useMutationState({
    filters: { mutationKey: ["inventory-scan"], status: "pending" },
    select: () => true,
  });
  const inventory = useQuery({
    queryKey: ["inventory", selectedView, mediaType, search.query, offset],
    queryFn: ({ signal }) => api.inventory(selectedView, mediaType, search.query, offset, signal),
    placeholderData: (previousData, previousQuery) => {
      const previousKey = previousQuery?.queryKey;
      return previousKey?.[1] === selectedView && previousKey?.[2] === mediaType && previousKey?.[3] === search.query ? previousData : undefined;
    },
    refetchInterval: (query) => query.state.data?.scan.state === "running" ? 2_000 : false,
  });
  const summary = useQuery({
    queryKey: ["inventory-summary", mediaType],
    queryFn: ({ signal }) => api.inventorySummary(mediaType, signal),
    refetchInterval: (query) => query.state.data?.scan.state === "running" ? 2_000 : false,
  });
  const stableSummary = summary.data?.summary;
  const view = {
    ...(inventory.data ?? emptyView),
    summary: stableSummary ?? emptyView.summary,
    issues: summary.data?.issues ?? inventory.data?.issues,
    scan: summary.data?.scan ?? inventory.data?.scan ?? scanStatus,
  };
  const scan = useMutation({
    mutationKey: ["inventory-scan"],
    mutationFn: api.scanInventory,
    onSuccess: (status) => {
      queryClient.setQueryData(["inventory-scan-state"], status);
      queryClient.setQueriesData<InventoryView>({ queryKey: ["inventory"] }, (current) => withInventoryScanStatus(current, status));
      queryClient.setQueriesData<InventorySummaryView>({ queryKey: ["inventory-summary"] }, (current) => current ? { ...current, scan: status } : current);
      pushToast("Library scan and matching started. You can leave this page.", { tone: "info" });
    },
    onError: (error) => pushToast(error.message, { tone: "error" }),
  });
  const approve = useMutation({
    mutationFn: (candidate: MatchCandidate) => api.approveMatchCandidate(candidate.id),
    onSuccess: async () => {
      await refreshAfterInventoryScan(queryClient);
      await queryClient.invalidateQueries({ queryKey: ["activity"] });
      pushToast("Match approved.");
    },
    onError: (error) => pushToast(error.message, { tone: "error" }),
  });

  const dismiss = useMutation({
    mutationFn: (candidate: MatchCandidate) => api.setMatchDismissed(candidate.id, !candidate.dismissed),
    onSuccess: async (_, candidate) => {
      await refreshAfterInventoryScan(queryClient);
      await queryClient.invalidateQueries({ queryKey: ["activity"] });
      pushToast(candidate.dismissed ? "Match restored for review." : "Match dismissed. You can restore it from the Dismissed tab.");
    },
    onError: (error) => pushToast(error.message, { tone: "error" }),
  });

  useEffect(() => {
    const query = queryInput.trim();
    if (query === search.query) return;
    const timeout = window.setTimeout(() => {
      void navigate({ search: (current) => ({ ...current, query, page: 1 }), replace: true });
    }, 300);
    return () => window.clearTimeout(timeout);
  }, [navigate, queryInput, search.query]);

  useEffect(() => {
    if (inventory.isFetching || !inventory.data) return;
    const status = inventory.data.scan;
    queryClient.setQueryData(["inventory-scan-state"], status);
    queryClient.setQueriesData<InventoryView>({ queryKey: ["inventory"] }, (current) => withInventoryScanStatus(current, status));
  }, [inventory.data, inventory.isFetching, queryClient]);

  useEffect(() => {
    if (summary.isFetching || !summary.data) return;
    const status = summary.data.scan;
    queryClient.setQueryData(["inventory-scan-state"], status);
    queryClient.setQueriesData<InventoryView>({ queryKey: ["inventory"] }, (current) => withInventoryScanStatus(current, status));
  }, [queryClient, summary.data, summary.isFetching]);

  useEffect(() => {
    if (previousScanState.current === "running" && scanStatus.state === "completed") {
      void navigate({ search: (current) => ({ ...current, page: 1 }), replace: true })
        .then(() => refreshAfterInventoryScan(queryClient));
      pushToast(view.issues?.length
        ? `Scan and match finished with ${view.issues.length} server ${view.issues.length === 1 ? "problem" : "problems"}.`
        : `Scan and match finished. ${view.summary.items} items were read.`, { tone: view.issues?.length ? "warning" : "success" });
    } else if (previousScanState.current === "running" && scanStatus.state === "failed") {
      pushToast(scanStatus.error || "Scan and match failed.", { tone: "error" });
    }
    previousScanState.current = scanStatus.state;
  }, [navigate, pushToast, queryClient, scanStatus.error, scanStatus.state, view.issues?.length, view.summary.items]);

  useEffect(() => {
    if (inventory.isFetching || inventory.isPlaceholderData || !inventory.data) return;
    const lastPage = Math.max(1, Math.ceil(inventory.data.pagination.total / inventory.data.pagination.limit));
    if (search.page > lastPage) void navigate({ search: (current) => ({ ...current, page: lastPage }), replace: true, resetScroll: false });
  }, [inventory.data, inventory.isFetching, inventory.isPlaceholderData, navigate, search.page]);

  const scanRunning = scanStatus.state === "running";
  const scanRequestPending = scanRequests.length > 0;
  const busy = scanRequestPending || scanRunning || approve.isPending || dismiss.isPending;
  const error = inventory.error?.message || summary.error?.message || "";
  const showingCandidates = candidateViews.has(selectedView);

  function changeView(nextView: InventoryPageView) { void navigate({ search: (current) => ({ ...current, view: nextView, page: 1 }) }); }
  function changeMediaType(nextMediaType: InventoryMediaType) { void navigate({ search: (current) => ({ ...current, media: nextMediaType, page: 1 }) }); }
  function changePage(page: number) { void navigate({ resetScroll: false, search: (current) => ({ ...current, page }) }); }

  return (
    <MotionPage>
      <PageHeader title="Matches" description="Review uncertain links and inspect how media is identified across servers." actions={<><div className="page-header__actions">
          <label className="compact-search"><span>Search</span><span className="compact-search__field"><Search aria-hidden="true" /><input maxLength={100} onChange={(event) => setQueryDraft({ source: search.query, value: event.target.value })} placeholder="Search titles" type="search" value={queryInput} /></span></label>
          <label className="compact-filter"><span>Media</span><select onChange={(event) => changeMediaType(event.target.value as InventoryMediaType)} value={mediaType}>
            <option value="all">All media</option><option value="movie">Movies</option><option value="episode">Episodes</option>
          </select></label>
          <StatefulButton
            active={scanRunning || scanRequestPending}
            activeContent={<><WorkingIcon active /> Scanning and matching...</>}
            aria-busy={scanRunning || scanRequestPending}
            variant="primary"
            disabled={busy}
            idleContent={<><WorkingIcon active={false} /> Scan and match</>}
            onClick={() => scan.mutate()}
            type="button"
          />
        </div></>} />

      {error && <InlineMessage tone="error">{error}</InlineMessage>}

      <section className="summary-strip summary-strip--views" aria-label="Match views">
        <Link aria-current={selectedView === "review" ? "page" : undefined} className={`summary-link--review${selectedView === "review" ? " summary-link--active" : ""}`} search={{ view: "review", media: mediaType, query: search.query, page: 1 }} to="/matches"><AlertTriangle aria-hidden="true" /><span>Needs review</span><strong>{summaryValue(stableSummary && stableSummary.suggested + stableSummary.conflicts)}</strong></Link>
        <Link aria-current={selectedView === "conflict" ? "page" : undefined} className={`summary-link--conflict${selectedView === "conflict" ? " summary-link--active" : ""}`} search={{ view: "conflict", media: mediaType, query: search.query, page: 1 }} to="/matches"><CircleOff aria-hidden="true" /><span>Conflicts</span><strong>{summaryValue(stableSummary?.conflicts)}</strong></Link>
        <Link aria-current={selectedView === "suggested" ? "page" : undefined} className={`summary-link--suggested${selectedView === "suggested" ? " summary-link--active" : ""}`} search={{ view: "suggested", media: mediaType, query: search.query, page: 1 }} to="/matches"><Lightbulb aria-hidden="true" /><span>Suggested</span><strong>{summaryValue(stableSummary?.suggested)}</strong></Link>
        <Link aria-current={selectedView === "dismissed" ? "page" : undefined} className={`summary-link--dismissed${selectedView === "dismissed" ? " summary-link--active" : ""}`} search={{ view: "dismissed", media: mediaType, query: search.query, page: 1 }} to="/matches"><X aria-hidden="true" /><span>Dismissed</span><strong>{summaryValue(stableSummary?.dismissed)}</strong></Link>
        <Link aria-current={selectedView === "unmatched" ? "page" : undefined} className={`summary-link--unmatched${selectedView === "unmatched" ? " summary-link--active" : ""}`} search={{ view: "unmatched", media: mediaType, query: search.query, page: 1 }} to="/matches"><ScanSearch aria-hidden="true" /><span>Unmatched</span><strong>{summaryValue(stableSummary?.unmatched)}</strong></Link>
        <Link aria-current={selectedView === "matched" ? "page" : undefined} className={`summary-link--matched${selectedView === "matched" ? " summary-link--active" : ""}`} search={{ view: "matched", media: mediaType, query: search.query, page: 1 }} title={stableSummary ? `${stableSummary.matched_copies} server items` : undefined} to="/matches"><CheckCircle2 aria-hidden="true" /><span>Matched media</span><strong>{summaryValue(stableSummary?.matched)}</strong></Link>
        <Link aria-current={selectedView === "all" ? "page" : undefined} className={`summary-link--all${selectedView === "all" ? " summary-link--active" : ""}`} search={{ view: "all", media: mediaType, query: search.query, page: 1 }} title={stableSummary ? `${stableSummary.copies} server items` : undefined} to="/matches"><Library aria-hidden="true" /><span>All media</span><strong>{summaryValue(stableSummary?.items)}</strong></Link>
      </section>

      {view.issues?.map((issue) => <InlineMessage tone="warning" key={`${issue.account_id}-${issue.library_id ?? "all"}`}><strong>{issue.connection_name || "Server"} could not be read.</strong> {issue.message}</InlineMessage>)}

      {!inventory.isPending && !summary.isPending && mediaType === "all" && view.summary.copies === 0 && <section className="panel"><EmptyState action={<Link to="/people">Open people</Link>} description="Link at least two server users to a person, then scan again." icon={<ScanSearch aria-hidden="true" />} title="No media scanned yet" /></section>}
      {!inventory.isPending && !summary.isPending && mediaType !== "all" && view.summary.copies === 0 && <section className="panel"><EmptyState description="The last scan did not find this media type." icon={<ScanSearch aria-hidden="true" />} title={<>No {mediaType === "movie" ? "movies" : "episodes"} found</>} /></section>}

      {showingCandidates && (inventory.isPending || summary.isPending || view.summary.copies > 0) && (
        <section aria-busy={inventory.isFetching} className="panel" aria-labelledby="review-title">
          <PanelHeader id="review-title" title={<>{candidateHeading(selectedView)}</>} actions={<span>{paginationRangeLabel(view.pagination)}</span>} />
          {selectedView === "dismissed" && <p className="panel-note">Dismissed pairs stay separate and do not need attention. Restore a pair to review it again.</p>}
          {inventory.isPending ? <LoadingSkeleton count={5} label="Loading matches" variant="review" /> : view.candidates.length === 0 ? (
            <EmptyState action={selectedView === "review" && view.summary.unmatched > 0 && <Button size="compact" onClick={() => changeView("unmatched")} type="button">View unmatched</Button>} description={emptyCandidateMessage(selectedView, mediaType)} />
          ) : <div className="review-list">{view.candidates.map((candidate) => <CandidateRow candidate={candidate} busy={busy} key={candidate.id} onApprove={(value) => approve.mutate(value)} onDismiss={(value) => dismiss.mutate(value)} onInspect={setSelectedCandidate} />)}</div>}
          <PaginationBar fetching={inventory.isFetching} onPage={changePage} page={search.page} pagination={view.pagination} />
        </section>
      )}

      {!showingCandidates && (inventory.isPending || summary.isPending || view.summary.copies > 0) && (
        <section aria-busy={inventory.isFetching} className="panel table-panel" aria-labelledby="items-title">
          <PanelHeader id="items-title" title={<>{itemHeading(selectedView)}</>} actions={<><span>{paginationRangeLabel(view.pagination)}</span></>} />
          <InventoryResultsTable groups={view.groups} items={view.items} loading={inventory.isPending} mediaType={mediaType} onInspectGroup={setSelectedGroup} onInspectItem={setSelectedItem} view={selectedView} />
          <PaginationBar fetching={inventory.isFetching} onPage={changePage} page={search.page} pagination={view.pagination} />
        </section>
      )}

      {selectedView === "review" && view.summary.unmatched > 0 && <p className="page-note"><AlertTriangle aria-hidden="true" /> {view.summary.unmatched} unmatched {view.summary.unmatched === 1 ? "item is" : "items are"} excluded from sync. <button className="text-button" onClick={() => changeView("unmatched")} type="button">View unmatched</button></p>}
      <MatchDetailDialog candidate={selectedCandidate} group={selectedGroup} item={selectedItem} onClose={() => { setSelectedCandidate(null); setSelectedGroup(null); setSelectedItem(null); }} />
    </MotionPage>
  );
}

function InventoryResultsTable({
  groups, items, loading, mediaType, onInspectGroup, onInspectItem, view,
}: {
  groups: MediaGroup[];
  items: ServerItem[];
  loading: boolean;
  mediaType: InventoryMediaType;
  onInspectGroup: (group: MediaGroup) => void;
  onInspectItem: (item: ServerItem) => void;
  view: InventoryPageView;
}) {
  const grouped = view !== "unmatched";
  const emptyMessage = grouped
    ? "No media groups match these filters."
    : `No ${mediaType === "all" ? "items" : mediaType === "movie" ? "movies" : "episodes"} match these filters.`;
  return <div className="table-scroll"><table className={`data-table inventory-table${grouped ? " inventory-group-table" : ""}`}>
    <colgroup><col /><col /><col /><col /></colgroup>
    <thead><tr><th>Title</th><th>{grouped ? "Server items" : "Server"}</th><th>Match key</th><th>Status</th></tr></thead>
    <tbody>{loading
      ? <MatchTableSkeletonRows grouped={grouped} />
      : grouped
        ? groups.length > 0
          ? groups.map((group) => <MediaGroupRow group={group} key={group.canonical_id} onInspect={onInspectGroup} />)
          : <tr><td className="table-empty-cell" colSpan={4}>{emptyMessage}</td></tr>
        : items.length > 0
          ? items.map((item) => <InventoryRow item={item} key={item.id} onInspect={onInspectItem} />)
          : <tr><td className="table-empty-cell" colSpan={4}>{emptyMessage}</td></tr>}
    </tbody>
  </table>{loading && <span className="sr-only" role="status">{grouped ? "Loading media groups" : "Loading unmatched media"}</span>}</div>;
}

function summaryValue(value: number | undefined) { return value ?? "–"; }

function candidateHeading(view: InventoryPageView) { return view === "dismissed" ? "Dismissed matches" : view === "conflict" ? "Conflicts" : view === "suggested" ? "Suggested matches" : "Needs review"; }
function itemHeading(view: InventoryPageView) { return view === "unmatched" ? "Unmatched items" : view === "matched" ? "Matched media groups" : "All media groups"; }
function emptyCandidateMessage(view: InventoryPageView, mediaType: InventoryMediaType) {
  const media = mediaType === "all" ? "media" : mediaType === "movie" ? "movies" : "episodes";
  return view === "dismissed" ? "No dismissed matches match these filters." : view === "conflict" ? `No ${media} have conflicting identities.` : view === "suggested" ? `No ${media} have suggested matches.` : `No ${media} need a match decision.`;
}

function CandidateRow({ candidate, busy, onApprove, onDismiss, onInspect }: { candidate: MatchCandidate; busy: boolean; onApprove: (candidate: MatchCandidate) => void; onDismiss: (candidate: MatchCandidate) => void; onInspect: (candidate: MatchCandidate) => void }) {
  return <article className="review-row">
    <StatusLabel state={candidate.dismissed ? "unmatched" : candidate.status}>{candidate.dismissed ? "Dismissed" : candidate.status === "conflict" ? "Conflict" : "Suggested"}</StatusLabel>
    <div><DetailButton onClick={() => onInspect(candidate)} type="button">{displayMediaTitle(candidate.left)}</DetailButton><small>{candidate.reason}</small></div>
    <SourceComparison item={candidate.left} /><SourceComparison item={candidate.right} />
    <div className="review-row__actions">
      {candidate.dismissed
        ? <IconButton size="compact" label="Restore match" disabled={busy} onClick={() => onDismiss(candidate)}><Undo2 aria-hidden="true" /></IconButton>
        : <><IconButton size="compact" label="Approve match" disabled={busy} onClick={() => onApprove(candidate)}><Check aria-hidden="true" /></IconButton><IconButton size="compact" label="Dismiss match" disabled={busy} onClick={() => onDismiss(candidate)}><X aria-hidden="true" /></IconButton></>}
    </div>
  </article>;
}

function SourceComparison({ item }: { item: ServerItem }) { return <div className="source-cell"><strong>{item.connection_name}</strong><span>{item.provider_kind}</span><code>{identityLabel(item)}</code></div>; }

function InventoryRow({ item, onInspect }: { item: ServerItem; onInspect: (item: ServerItem) => void }) {
  return <tr><td><div className="table-title">{item.media_type === "movie" ? <Film aria-hidden="true" /> : <Tv2 aria-hidden="true" />}<span><DetailButton onClick={() => onInspect(item)} type="button">{displayMediaTitle(item)}</DetailButton><small>{item.provider_kind}</small></span></div></td><td><strong>{item.connection_name}</strong></td><td><code>{identityLabel(item)}</code></td><td><StatusLabel state={item.match_status}>{plainMatchStatus(item.match_status)}</StatusLabel><small>{item.match_reason}</small></td></tr>;
}

function MediaGroupRow({ group, onInspect }: { group: MediaGroup; onInspect: (group: MediaGroup) => void }) {
  const representative = group.copies[0];
  return <tr><td><div className="table-title">{group.media_type === "movie" ? <Film aria-hidden="true" /> : <Tv2 aria-hidden="true" />}<span><DetailButton onClick={() => onInspect(group)} type="button">{representative ? displayMediaTitle(representative) : group.title}</DetailButton></span></div></td><td><strong>{group.copies.length}</strong><small>{group.copies.map((copy) => copy.connection_name).join(", ")}</small></td><td><code>{group.canonical_id}</code></td><td><StatusLabel state={group.status}>{plainMatchStatus(group.status)}</StatusLabel></td></tr>;
}
