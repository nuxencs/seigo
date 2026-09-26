import { StatusLabel } from "./StatusLabel";
import type { ActivityItem } from "../lib/api";
import { DetailDialog } from "./DetailDialog";

export function ActivityDetailDialog({ activity, onClose }: { activity: ActivityItem | null; onClose: () => void }) {
  return (
    <DetailDialog onClose={onClose} open={activity !== null} title={activity?.title ?? "Activity details"}>
      {activity && <>
        <p className="detail-dialog__lead">{activity.detail}</p>
        <dl className="detail-grid">
          <div><dt>Type</dt><dd>{plainKind(activity.kind)}</dd></div>
          <div><dt>Status</dt><dd><StatusLabel state={activity.state}>{plainState(activity.state)}</StatusLabel></dd></div>
          <div><dt>Time</dt><dd><time dateTime={activity.at}>{new Date(activity.at).toLocaleString()}</time></dd></div>
          <div><dt>Event ID</dt><dd><code>{activity.id}</code></dd></div>
        </dl>
        {activity.diagnostic && <section className="detail-section"><h3>Technical details</h3><code className="detail-code">{activity.diagnostic}</code></section>}
      </>}
    </DetailDialog>
  );
}

function plainKind(value: ActivityItem["kind"]) { return value === "run" ? "Check" : value === "conflict" ? "Problem" : "Playback"; }
function plainState(value: ActivityItem["state"]) {
  switch (value) {
    case "completed": return "Done";
    case "degraded": return "Problem";
    case "blocked": return "Needs attention";
    case "observation": return "Read";
    case "write": return "Synced";
    default: return value.charAt(0).toUpperCase() + value.slice(1);
  }
}
