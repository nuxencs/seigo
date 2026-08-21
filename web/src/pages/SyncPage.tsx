import { useEffect, useMemo, useState } from "react";
import { ArrowRight, CheckCircle2, ClipboardCheck, Eye, RadioTower, RefreshCw, ShieldAlert, ShieldCheck } from "lucide-react";
import { Link } from "react-router-dom";
import { AppShell } from "../components/AppShell";
import { api, type Person, type PlaybackConflict, type SyncPlan, type SyncView } from "../lib/api";

type SyncPageProps = { username: string; onLogout: () => void };

export function SyncPage({ username, onLogout }: SyncPageProps) {
  const [people, setPeople] = useState<Person[]>([]);
  const [view, setView] = useState<SyncView>({ plans: [], observations: [], conflicts: [] });
  const [personID, setPersonID] = useState("");
  const [baselineID, setBaselineID] = useState("");
  const [activePlan, setActivePlan] = useState<SyncPlan | null>(null);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");

  useEffect(() => {
    const controller = new AbortController();
    Promise.all([api.people(controller.signal), api.syncView(controller.signal)])
      .then(([peopleResult, syncResult]) => {
        setPeople(peopleResult.people);
        setView(syncResult);
        const first = peopleResult.people.find((person) => !person.initialized_at) ?? peopleResult.people[0];
        if (first) {
          setPersonID(first.id);
          setBaselineID(first.baseline_account_id ?? first.mappings[0]?.account.id ?? "");
        }
      })
      .catch((requestError: unknown) => {
        if (requestError instanceof DOMException && requestError.name === "AbortError") return;
        setError(requestError instanceof Error ? requestError.message : "Synchronization setup could not be loaded.");
      })
      .finally(() => setLoading(false));
    return () => controller.abort();
  }, []);

  const selectedPerson = useMemo(() => people.find((person) => person.id === personID), [people, personID]);

  const destinationCount = activePlan ? new Set(activePlan.mutations.map((mutation) => mutation.destination.connection_id)).size : 0;

  function selectPerson(nextID: string) {
    setPersonID(nextID);
    const person = people.find((value) => value.id === nextID);
    setBaselineID(person?.baseline_account_id ?? person?.mappings[0]?.account.id ?? "");
    setActivePlan(null);
  }

  async function preview() {
    if (!personID || !baselineID) return;
    setBusy(true);
    setError("");
    setNotice("");
    try {
      const plan = await api.previewInitialSync(personID, baselineID);
      setActivePlan(plan);
      setNotice(`Preview ready. ${plan.mutations.length} provider changes are staged. Nothing has been written.`);
    } catch (requestError) {
      setError(requestError instanceof Error ? requestError.message : "The preview could not be created.");
    } finally {
      setBusy(false);
    }
  }

  async function apply() {
    if (!activePlan) return;
    setBusy(true);
    setError("");
    try {
      const plan = await api.applySyncPlan(activePlan.id);
      setActivePlan(plan);
      const nextView = await api.syncView();
      setView(nextView);
      setNotice(plan.status === "applied" ? "Initial synchronization applied. Every write is in the journal." : "Some writes failed. The plan can be applied again safely.");
    } catch (requestError) {
      setError(requestError instanceof Error ? requestError.message : "The plan could not be applied.");
    } finally {
      setBusy(false);
    }
  }

  async function reconcile() {
	setBusy(true);
	setError("");
	try {
	  const report = await api.reconcile();
	  setView(await api.syncView());
	  setNotice(`Reconciliation complete: ${report.writes} writes, ${report.active} active-session holds, ${report.conflicts} conflicts.`);
	} catch (requestError) {
	  setError(requestError instanceof Error ? requestError.message : "Reconciliation failed.");
	} finally {
	  setBusy(false);
	}
  }

  async function resolve(conflict: PlaybackConflict, observationID: string) {
	setBusy(true);
	setError("");
	try {
	  const report = await api.resolvePlaybackConflict(conflict.id, observationID);
	  setView(await api.syncView());
	  setNotice(`Conflict resolved. ${report.writes} destination writes applied.`);
	} catch (requestError) {
	  setError(requestError instanceof Error ? requestError.message : "The conflict could not be resolved.");
	} finally {
	  setBusy(false);
	}
  }

  async function logout() { try { await api.logout(); } finally { onLogout(); } }

  return (
    <AppShell username={username} statusLabel="Preview gate" statusDetail="No initial write without Operator approval" onLogout={logout}>
      <main className="resource-page sync-page">
        <header className="resource-header sync-header"><h1>Choose the baseline</h1><div><p>The selected account seeds this Person once. After initialization, no server remains the master.</p><button className="button button--compact" disabled={busy} onClick={() => void reconcile()} type="button"><RefreshCw aria-hidden="true" /> Reconcile now</button></div></header>
        {(error || notice) && <div className={`page-message${error ? " page-message--error" : ""}`} role={error ? "alert" : "status"}>{error || notice}</div>}

        <section className="baseline-console" aria-labelledby="baseline-title">
          <div className="baseline-console__intro"><h2 id="baseline-title">Build a write preview</h2><p>seigo reads the current matched inventory, freezes the baseline state, and lists every destination change.</p></div>
          <label>Person<select disabled={loading || busy} onChange={(event) => selectPerson(event.target.value)} value={personID}><option value="">Select a Person</option>{people.map((person) => <option key={person.id} value={person.id}>{person.name}{person.initialized_at ? " · initialized" : ""}</option>)}</select></label>
          <span className="baseline-arrow"><ArrowRight aria-hidden="true" /></span>
          <label>Baseline account<select disabled={!selectedPerson || busy} onChange={(event) => setBaselineID(event.target.value)} value={baselineID}><option value="">Select an account</option>{selectedPerson?.mappings.map((mapping) => <option key={mapping.account.id} value={mapping.account.id}>{mapping.account.connection_name} · {mapping.account.name}</option>)}</select></label>
          <button className="button button--primary" disabled={busy || !personID || !baselineID || (selectedPerson?.mappings.length ?? 0) < 2} onClick={() => void preview()} type="button"><Eye aria-hidden="true" /> {busy ? "Building preview" : "Preview changes"}</button>
          {selectedPerson && selectedPerson.mappings.length < 2 && <p className="baseline-console__guard"><ShieldCheck aria-hidden="true" /> Map at least two server accounts before initialization. <Link to="/people">Review mappings</Link></p>}
        </section>

        {activePlan && (
          <section className="sync-preview" aria-labelledby="sync-preview-title">
            <div className="section-heading sync-preview__heading"><h2 id="sync-preview-title">{activePlan.mutations.length} staged changes</h2><span className={`plan-state plan-state--${activePlan.status}`}>{activePlan.status}</span></div>
            <div className="preview-route"><span><RadioTower aria-hidden="true" /><small>Baseline</small><strong>{activePlan.baseline_name}</strong></span><ArrowRight aria-hidden="true" /><span><ClipboardCheck aria-hidden="true" /><small>Destinations</small><strong>{destinationCount} {destinationCount === 1 ? "server" : "servers"}</strong></span></div>
            {activePlan.mutations.length === 0 ? <div className="sync-zero"><CheckCircle2 aria-hidden="true" /><strong>Already aligned</strong><p>Apply this empty plan to finish initialization without provider writes.</p></div> : <div className="mutation-list">{activePlan.mutations.map((mutation) => <article className="mutation-row" key={mutation.id}><div><strong>{mutation.destination.media_type === "episode" ? `${mutation.destination.series_title} · S${String(mutation.destination.season_number).padStart(2, "0")}E${String(mutation.destination.episode_number).padStart(2, "0")}` : mutation.destination.title}</strong><small>{mutation.destination.connection_name} · {mutation.destination.account_name}</small></div><StateValue status={mutation.from.status} position={mutation.from.position_ms} /><ArrowRight aria-hidden="true" /><StateValue status={mutation.to.status} position={mutation.to.position_ms} /><span className={`mutation-state mutation-state--${mutation.state}`}>{mutation.state}</span>{mutation.error_message && <p>{mutation.error_message}</p>}</article>)}</div>}
            {activePlan.status !== "applied" && <footer className="sync-preview__apply"><div><strong>Operator gate</strong><p>Apply only this frozen plan. Successful mutations will not repeat.</p></div><button className="button button--primary" disabled={busy} onClick={() => void apply()} type="button"><ClipboardCheck aria-hidden="true" /> Apply initial sync</button></footer>}
          </section>
        )}

        {view.conflicts.length > 0 && <section className="playback-conflicts" aria-labelledby="playback-conflicts-title"><div className="section-heading"><h2 id="playback-conflicts-title">Playback conflicts</h2></div>{view.conflicts.map((conflict) => <article className="playback-conflict" key={conflict.id}><ShieldAlert aria-hidden="true" /><div><strong>{conflict.reason}</strong><p>Two explicit actions are too close to order safely. Select the state that should continue.</p></div><ConflictChoice label={conflict.left.provider_kind} conflict={conflict} side="left" busy={busy} onResolve={resolve} /><ConflictChoice label={conflict.right.provider_kind} conflict={conflict} side="right" busy={busy} onResolve={resolve} /></article>)}</section>}

        {view.plans.length > 0 && <section className="plan-history" aria-labelledby="plan-history-title"><div className="section-heading"><h2 id="plan-history-title">Recent plans</h2></div>{view.plans.map((plan) => <button className="plan-history__row" key={plan.id} onClick={() => setActivePlan(plan)} type="button"><span><strong>{plan.person_name}</strong><small>{plan.baseline_name}</small></span><span>{plan.mutations.length} changes</span><span className={`plan-state plan-state--${plan.status}`}>{plan.status}</span><time>{new Date(plan.created_at).toLocaleString()}</time></button>)}</section>}
      </main>
    </AppShell>
  );
}

function ConflictChoice({ label, conflict, side, busy, onResolve }: { label: string; conflict: PlaybackConflict; side: "left" | "right"; busy: boolean; onResolve: (conflict: PlaybackConflict, observationID: string) => Promise<void> }) {
  const observation = conflict[side];
  return <button className="conflict-choice" disabled={busy} onClick={() => void onResolve(conflict, observation.id)} type="button"><span>{label}</span><strong>{observation.playback.status.replace("_", " ")}</strong>{observation.playback.status === "in_progress" && <small>{formatDuration(observation.playback.position_ms)}</small>}<time>{new Date(observation.action_at).toLocaleString()}</time></button>;
}

function StateValue({ status, position }: { status: string; position: number }) {
  return <span className={`state-value state-value--${status}`}><strong>{status.replace("_", " ")}</strong>{status === "in_progress" && <small>{formatDuration(position)}</small>}</span>;
}

function formatDuration(milliseconds: number) {
  const minutes = Math.floor(milliseconds / 60_000);
  return `${Math.floor(minutes / 60)}h ${minutes % 60}m`;
}
