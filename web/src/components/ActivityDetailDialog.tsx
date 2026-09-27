import { plainActivityKind, plainActivityState } from "../lib/activity-presentation";
import { StatusLabel } from "./StatusLabel";
import type { ActivityItem } from "../lib/api";
import { DetailDialog } from "./DetailDialog";

export function ActivityDetailDialog({ activity, onClose }: { activity: ActivityItem | null; onClose: () => void }) {
  return (
    <DetailDialog onClose={onClose} open={activity !== null} title={activity?.title ?? "Activity details"}>
      {activity && <>
        <p className="detail-dialog__lead">{activity.detail}</p>
        <dl className="detail-grid">
          <div><dt>Type</dt><dd>{plainActivityKind(activity.kind)}</dd></div>
          <div><dt>Status</dt><dd><StatusLabel state={activity.state}>{plainActivityState(activity.state)}</StatusLabel></dd></div>
          <div><dt>Time</dt><dd><time dateTime={activity.at}>{new Date(activity.at).toLocaleString()}</time></dd></div>
          {activity.facts?.map((fact, index) => <div key={`${fact.label}-${index}`}><dt>{fact.label}</dt><dd>{fact.value}</dd></div>)}
          <div><dt>Event ID</dt><dd><code>{activity.id}</code></dd></div>
        </dl>
        {activity.diagnostic && <section className="detail-section"><h3>Technical details</h3><code className="detail-code">{activity.diagnostic}</code></section>}
      </>}
    </DetailDialog>
  );
}
