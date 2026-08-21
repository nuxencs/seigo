import { useEffect, useMemo, useState } from "react";
import { AlertTriangle, Check, Film, RefreshCw, ScanSearch, ShieldAlert, Tv2 } from "lucide-react";
import { Link } from "react-router-dom";
import { AppShell } from "../components/AppShell";
import { api, type InventoryView, type MatchCandidate, type SourceItem } from "../lib/api";

type MatchesPageProps = { username: string; onLogout: () => void };

const emptyView: InventoryView = {
  summary: { items: 0, matched: 0, suggested: 0, conflicts: 0, unmatched: 0 },
  items: [],
  candidates: [],
};

export function MatchesPage({ username, onLogout }: MatchesPageProps) {
  const [view, setView] = useState<InventoryView>(emptyView);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");

  useEffect(() => {
    const controller = new AbortController();
    api.inventory(controller.signal)
      .then(setView)
      .catch((requestError: unknown) => {
        if (requestError instanceof DOMException && requestError.name === "AbortError") return;
        setError(requestError instanceof Error ? requestError.message : "Inventory could not be loaded.");
      })
      .finally(() => setLoading(false));
    return () => controller.abort();
  }, []);

  const conflicts = useMemo(() => view.candidates.filter((candidate) => candidate.status === "conflict"), [view]);
  const suggestions = useMemo(() => view.candidates.filter((candidate) => candidate.status === "suggested"), [view]);
  const unmatched = useMemo(() => view.items.filter((item) => item.match_status === "unmatched"), [view]);

  async function scan() {
    setBusy(true);
    setError("");
    setNotice("");
    try {
      const result = await api.scanInventory();
      setView(result);
      setNotice(`Read ${result.summary.items} source items. No playback state was written.`);
    } catch (requestError) {
      setError(requestError instanceof Error ? requestError.message : "The inventory scan failed.");
    } finally {
      setBusy(false);
      setLoading(false);
    }
  }

  async function approve(candidate: MatchCandidate) {
    setBusy(true);
    setError("");
    try {
      const result = await api.approveMatchCandidate(candidate.id);
      setView(result);
      setNotice("Manual identity approved. The override will survive later inventory scans.");
    } catch (requestError) {
      setError(requestError instanceof Error ? requestError.message : "The match could not be approved.");
    } finally {
      setBusy(false);
    }
  }

  async function logout() {
    try { await api.logout(); } finally { onLogout(); }
  }

  return (
    <AppShell username={username} statusLabel={conflicts.length ? "Identity blocked" : "Identity guard"} statusDetail={`${conflicts.length} conflicts require review`} onLogout={logout}>
      <main className="resource-page match-page">
        <header className="resource-header match-header">
          <h1>Inventory and matches</h1>
          <div className="match-header__action"><p>Read provider metadata, compare exact evidence, and repair uncertain identities before synchronization.</p><button className="button button--primary" disabled={busy} onClick={() => void scan()} type="button"><RefreshCw aria-hidden="true" /> {busy ? "Reading servers" : "Scan inventory"}</button></div>
        </header>
        {(error || notice) && <div className={`page-message${error ? " page-message--error" : ""}`} role={error ? "alert" : "status"}>{error || notice}</div>}

        <section className="match-tally" aria-label="Inventory status">
          <Tally label="Source items" value={view.summary.items} />
          <Tally label="Exact or approved" value={view.summary.matched} tone="good" />
          <Tally label="Review suggestions" value={view.summary.suggested} tone="review" />
          <Tally label="Blocked conflicts" value={view.summary.conflicts} tone="danger" />
          <Tally label="Unmatched" value={view.summary.unmatched} />
        </section>

        {!loading && view.items.length === 0 && (
          <section className="match-empty"><ScanSearch aria-hidden="true" /><div><h2>No inventory has been scanned</h2><p>Map at least two server accounts to a Person, then read their enabled movie and TV libraries.</p><Link to="/people">Review Person mappings</Link></div></section>
        )}

        {(conflicts.length > 0 || suggestions.length > 0) && (
          <section className="evidence-queue" aria-labelledby="review-queue-title">
            <div className="section-heading"><h2 id="review-queue-title">Evidence review</h2></div>
            {[...conflicts, ...suggestions].map((candidate) => <CandidateRow candidate={candidate} busy={busy} key={candidate.id} onApprove={approve} />)}
          </section>
        )}

        {view.items.length > 0 && (
          <section className="inventory-ledger" aria-labelledby="inventory-ledger-title">
            <div className="section-heading"><h2 id="inventory-ledger-title">Every observed media identity</h2></div>
            <div className="inventory-table" role="table">
              <div className="inventory-table__head" role="row"><span>Title</span><span>Source</span><span>Evidence</span><span>Decision</span></div>
              {view.items.map((item) => <InventoryRow item={item} key={item.id} />)}
            </div>
          </section>
        )}

        {unmatched.length > 0 && <p className="match-footnote"><AlertTriangle aria-hidden="true" /> {unmatched.length} source items remain isolated. They cannot cause a cross-server state write.</p>}
      </main>
    </AppShell>
  );
}

function Tally({ label, value, tone = "neutral" }: { label: string; value: number; tone?: "neutral" | "good" | "review" | "danger" }) {
  return <div className={`tally tally--${tone}`}><span>{label}</span><strong>{value}</strong></div>;
}

function CandidateRow({ candidate, busy, onApprove }: { candidate: MatchCandidate; busy: boolean; onApprove: (candidate: MatchCandidate) => Promise<void> }) {
  const conflict = candidate.status === "conflict";
  return (
    <article className={`candidate-row candidate-row--${candidate.status}`}>
      <span className="candidate-row__signal">{conflict ? <ShieldAlert aria-hidden="true" /> : <ScanSearch aria-hidden="true" />}</span>
      <div className="candidate-row__summary"><h3>{candidate.reason}</h3><p>{candidate.evidence}</p><span className={`decision-label${conflict ? " decision-label--blocked" : ""}`}>{conflict ? "Write blocked" : "Review suggested"}</span></div>
      <SourceComparison item={candidate.left} />
      <span className="candidate-row__join">↔</span>
      <SourceComparison item={candidate.right} />
      <button className="button button--compact" disabled={busy} onClick={() => void onApprove(candidate)} type="button"><Check aria-hidden="true" /> Approve identity</button>
    </article>
  );
}

function SourceComparison({ item }: { item: SourceItem }) {
  return <div className="source-comparison"><strong>{displayTitle(item)}</strong><span>{item.connection_name} · {item.account_name}</span><code>{identityLabel(item)}</code></div>;
}

function InventoryRow({ item }: { item: SourceItem }) {
  return (
    <div className="inventory-table__row" role="row">
      <div className="inventory-title">{item.media_type === "movie" ? <Film aria-hidden="true" /> : <Tv2 aria-hidden="true" />}<span><strong>{displayTitle(item)}</strong><small>{item.person_name}</small></span></div>
      <div><strong>{item.connection_name}</strong><small>{item.account_name} · {item.provider_kind}</small></div>
      <code>{identityLabel(item)}</code>
      <div><span className={`decision-mark decision-mark--${item.match_status}`}>{item.match_status}</span><small>{item.match_reason}</small></div>
    </div>
  );
}

function displayTitle(item: SourceItem) {
  return item.media_type === "episode" ? `${item.series_title} · S${String(item.season_number ?? 0).padStart(2, "0")}E${String(item.episode_number ?? 0).padStart(2, "0")} · ${item.title}` : `${item.title}${item.year ? ` (${item.year})` : ""}`;
}

function identityLabel(item: SourceItem) {
  const ids = item.media_type === "episode" ? item.series_ids : item.direct_ids;
  if (ids.length > 0) return ids.map((value) => `${value.namespace}:${value.value}`).join(" · ");
  if (item.path) return item.path;
  return "No strong identity";
}
