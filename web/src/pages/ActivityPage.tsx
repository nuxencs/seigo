import { DetailButton } from "../components/DetailButton";
import { PageHeader } from "../components/PageHeader";
import { InlineMessage } from "../components/InlineMessage";
import { PanelHeader } from "../components/PanelHeader";
import { StatusLabel } from "../components/StatusLabel";
import { useQuery } from "@tanstack/react-query";
import { createColumnHelper, tableFeatures, useTable } from "@tanstack/react-table";
import { useNavigate } from "@tanstack/react-router";
import { useEffect, useMemo, useState } from "react";
import { ActivityDetailDialog } from "../components/ActivityDetailDialog";
import { ActivityTableSkeletonRows } from "../components/LoadingSkeleton";
import { MotionPage } from "../components/MotionPage";
import { PaginationBar } from "../components/PaginationBar";
import { api, type ActivityItem, type ActivityKind, type ActivityPage as ActivityPageData } from "../lib/api";
import { activityFilterLabel, plainActivityKind, plainActivityState } from "../lib/activity-presentation";
import { paginationRangeLabel } from "../lib/pagination";
import { activityRoute } from "../router";

const filters: ActivityKind[] = ["all", "playback", "conflict", "run"];
const features = tableFeatures({});
const columnHelper = createColumnHelper<typeof features, ActivityItem>();

const emptyPage: ActivityPageData = { activity: [], pagination: { offset: 0, limit: 50, total: 0, has_more: false } };

export function ActivityPage() {
  const navigate = useNavigate({ from: "/activity" });
  const search = activityRoute.useSearch();
  const filter = search.kind;
  const offset = (search.page - 1) * 50;
  const [selectedActivity, setSelectedActivity] = useState<ActivityItem | null>(null);
  const activity = useQuery({
    queryKey: ["activity", filter, offset],
    queryFn: ({ signal }) => api.activity(filter, offset, signal),
    placeholderData: (previousData, previousQuery) => previousQuery?.queryKey[1] === filter ? previousData : undefined,
    refetchInterval: 30_000,
  });
  const page = activity.data ?? emptyPage;
  const visibleRange = activity.isPending ? "Loading..." : paginationRangeLabel(page.pagination);
  const columns = useMemo(() => columnHelper.columns([
    columnHelper.accessor("title", {
      header: "Event",
      cell: (cell) => <div className="table-primary"><DetailButton onClick={() => setSelectedActivity(cell.row.original)} type="button">{cell.getValue()}</DetailButton><small>{cell.row.original.detail}</small></div>,
    }),
    columnHelper.accessor("kind", { header: "Type", cell: (cell) => plainActivityKind(cell.getValue()) }),
    columnHelper.accessor("state", { header: "Status", cell: (cell) => <StatusLabel state={cell.getValue()}>{plainActivityState(cell.getValue())}</StatusLabel> }),
    columnHelper.accessor("at", { header: "Time", cell: (cell) => <time dateTime={cell.getValue()}>{new Date(cell.getValue()).toLocaleString()}</time> }),
  ]), []);
  const table = useTable({ features, columns, data: page.activity });

  const totalPages = Math.max(1, Math.ceil(page.pagination.total / page.pagination.limit));
  useEffect(() => {
    if (!activity.isFetching && search.page > totalPages) {
      void navigate({ search: (current) => ({ ...current, page: totalPages }), replace: true, resetScroll: false });
    }
  }, [activity.isFetching, navigate, search.page, totalPages]);

  function changeFilter(nextFilter: ActivityKind) { void navigate({ search: { kind: nextFilter, page: 1 } }); }
  function changePage(nextPage: number) { void navigate({ search: (current) => ({ ...current, page: nextPage }), resetScroll: false }); }

  return (
    <MotionPage>
      <PageHeader title="Activity" description="Recent checks, changes, and items that need attention." actions={<><div className="segmented" aria-label="Filter activity">{filters.map((value) => <button aria-pressed={filter === value} key={value} onClick={() => changeFilter(value)} type="button">{activityFilterLabel(value)}</button>)}</div></>} />

      {activity.isError && <InlineMessage tone="error">{activity.error.message}</InlineMessage>}

      <section aria-busy={activity.isFetching} className="panel table-panel" aria-label="Activity list">
        <PanelHeader title={<>{filter === "all" ? "All activity" : activityFilterLabel(filter)}</>} actions={<><span>{visibleRange}</span></>} />
        <div className="table-scroll"><table className="data-table activity-table"><colgroup><col /><col /><col /><col /></colgroup><thead>{table.getHeaderGroups().map((group) => <tr key={group.id}>{group.headers.map((header) => <th key={header.id}>{header.isPlaceholder ? null : <table.FlexRender header={header} />}</th>)}</tr>)}</thead><tbody>{activity.isPending
          ? <ActivityTableSkeletonRows />
          : page.activity.length === 0
            ? <tr><td className="table-empty-cell" colSpan={4}>No activity matches this filter.</td></tr>
            : table.getRowModel().rows.map((row) => <tr key={row.id}>{row.getAllCells().map((cell) => <td key={cell.id}><table.FlexRender cell={cell} /></td>)}</tr>)}</tbody></table>{activity.isPending && <span className="sr-only" role="status">Loading activity</span>}</div>
        <PaginationBar fetching={activity.isFetching} onPage={changePage} page={search.page} pagination={page.pagination} />
      </section>
      <ActivityDetailDialog activity={selectedActivity} onClose={() => setSelectedActivity(null)} />
    </MotionPage>
  );
}
