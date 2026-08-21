import { AlertTriangle, CircleCheck, Eye, LockKeyhole, Radio } from "lucide-react";
import { Link } from "react-router-dom";
import type { ActivityItem } from "../lib/api";

export function CueSheet({ activity, loading }: { activity: ActivityItem[]; loading: boolean }) {
  return (
    <aside className="cue-sheet" aria-labelledby="cue-sheet-title">
      <header>
        <h2 id="cue-sheet-title">Recent activity</h2>
        <Link aria-label="Open full activity journal" className="icon-button" to="/activity"><Radio aria-hidden="true" /></Link>
      </header>
      {activity.length === 0 && <div className="cue-sheet__empty">
        <span className="cue-icon"><LockKeyhole aria-hidden="true" /></span>
        <strong>{loading ? "Reading the journal" : "The journal is ready"}</strong>
        <p>{loading ? "Collecting recent provider and synchronization activity." : "Provider observations, resolution decisions, and outbound writes will appear here with provenance."}</p>
      </div>}
      <ol className="cue-list" aria-label="System activity">
        {activity.map((item) => <li key={item.id}>
          <span className={`cue-dot cue-dot--${item.state}`}>{item.state === "blocked" || item.state === "failed" ? <AlertTriangle aria-hidden="true" /> : item.state === "observation" ? <Eye aria-hidden="true" /> : <CircleCheck aria-hidden="true" />}</span>
          <time dateTime={item.at}>{new Date(item.at).toLocaleString()}</time>
          <strong>{item.title}</strong>
          <span>{item.detail}</span>
        </li>)}
      </ol>
      <footer>{activity.length} recent events · Times use this browser’s local zone.</footer>
    </aside>
  );
}
