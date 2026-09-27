import { StatusLabel } from "./StatusLabel";
import type { MatchCandidate, MediaGroup, ServerItem } from "../lib/api";
import { displayMediaTitle, identityLabel, plainMatchStatus } from "../lib/match-presentation";
import { DetailDialog } from "./DetailDialog";

type MatchDetailDialogProps = {
  candidate: MatchCandidate | null;
  item: ServerItem | null;
  group?: MediaGroup | null;
  onClose: () => void;
};

export function MatchDetailDialog({ candidate, group, item, onClose }: MatchDetailDialogProps) {
  const source = item ?? group?.copies[0] ?? candidate?.left ?? null;
  return (
    <DetailDialog onClose={onClose} open={source !== null} title={source ? displayMediaTitle(source) : "Match details"} wide>
      {candidate && <section className="detail-section detail-section--first">
        <h3>Decision</h3>
        <dl className="detail-grid">
          <div><dt>Status</dt><dd><StatusLabel state={candidate.dismissed ? "unmatched" : candidate.status}>{candidate.dismissed ? "Dismissed" : plainMatchStatus(candidate.status)}</StatusLabel></dd></div>
          <div><dt>Reason</dt><dd>{candidate.reason}</dd></div>
          <div className="detail-grid__wide"><dt>Evidence</dt><dd>{candidate.evidence || "No additional evidence recorded."}</dd></div>
        </dl>
      </section>}
      {item && <section className="detail-section detail-section--first">
        <h3>Match result</h3>
        <dl className="detail-grid">
          <div><dt>Status</dt><dd><StatusLabel state={item.match_status}>{plainMatchStatus(item.match_status)}</StatusLabel></dd></div>
          <div><dt>Reason</dt><dd>{item.match_reason || "No reason recorded."}</dd></div>
        </dl>
      </section>}
      {group && <section className="detail-section detail-section--first"><h3>Media group</h3><dl className="detail-grid"><div><dt>Server items</dt><dd>{group.copies.length}</dd></div><div><dt>Media</dt><dd>{group.media_type === "movie" ? "Movie" : "Episode"}</dd></div><div className="detail-grid__wide"><dt>Canonical ID</dt><dd><code>{group.canonical_id}</code></dd></div></dl></section>}
      {candidate ? <div className="detail-comparison"><SourceDetails heading="First server item" item={candidate.left} /><SourceDetails heading="Second server item" item={candidate.right} /></div> : group ? <div className="detail-source-list">{group.copies.map((copy) => <SourceDetails heading={copy.connection_name} item={copy} key={copy.id} />)}</div> : item && <SourceDetails heading="Server item" item={item} />}
    </DetailDialog>
  );
}

function SourceDetails({ heading, item }: { heading: string; item: ServerItem }) {
  return <section className="detail-section"><h3>{heading}</h3><dl className="detail-grid">
    <div><dt>Server</dt><dd>{item.connection_name}</dd></div>
    <div><dt>Provider</dt><dd>{item.provider_kind}</dd></div>
    <div><dt>Media</dt><dd>{item.media_type === "movie" ? "Movie" : "Episode"}</dd></div>
    <div><dt>Library ID</dt><dd><code>{item.library_id}</code></dd></div>
    <div className="detail-grid__wide"><dt>Provider IDs</dt><dd><code>{identityLabel(item)}</code></dd></div>
    {item.canonical_id && <div className="detail-grid__wide"><dt>Canonical ID</dt><dd><code>{item.canonical_id}</code></dd></div>}
    {item.path && <div className="detail-grid__wide"><dt>Path</dt><dd><code>{item.path}</code></dd></div>}
    <div><dt>Remote ID</dt><dd><code>{item.remote_id}</code></dd></div>
    <div><dt>Scanned</dt><dd><time dateTime={item.scanned_at}>{new Date(item.scanned_at).toLocaleString()}</time></dd></div>
  </dl></section>;
}
