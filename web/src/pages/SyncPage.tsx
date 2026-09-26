import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { ArrowRight, CheckCircle2, Eye, UsersRound } from "lucide-react";
import { useEffect, useMemo, useRef, useState } from "react";
import { MatchDetailDialog } from "../components/MatchDetailDialog";
import { MotionPage } from "../components/MotionPage";
import { StatefulButton } from "../components/StatefulButton";
import { WorkingIcon } from "../components/WorkingIcon";
import { api, type AccountItem, type PlaybackConflict, type SyncPlan } from "../lib/api";
import { useToast } from "../lib/toast-context";
import "./sync-page.css";

const emptyPeople: NonNullable<Awaited<ReturnType<typeof api.people>>>["people"] = [];

export function SyncPage() {
  const queryClient = useQueryClient();
  const { pushToast } = useToast();
  const initialized = useRef(false);
  const [personID, setPersonID] = useState("");
  const [startingAccountID, setStartingAccountID] = useState("");
  const [activePlan, setActivePlan] = useState<SyncPlan | null>(null);
  const [selectedItem, setSelectedItem] = useState<AccountItem | null>(null);
  const peopleQuery = useQuery({ queryKey: ["people"], queryFn: ({ signal }) => api.people(signal) });
  const syncQuery = useQuery({ queryKey: ["sync"], queryFn: ({ signal }) => api.syncView(signal) });
  const people = peopleQuery.data?.people ?? emptyPeople;
  const view = syncQuery.data ?? { plans: [], observations: [], conflicts: [] };

  useEffect(() => {
    if (initialized.current || people.length === 0) return;
    const first = people.find((person) => !person.initialized_at) ?? people[0];
    setPersonID(first.id);
    setStartingAccountID(first.baseline_account_id ?? first.mappings[0]?.account.id ?? "");
    initialized.current = true;
  }, [people]);

  const selectedPerson = useMemo(() => people.find((person) => person.id === personID), [people, personID]);
  const destinationMappings = selectedPerson?.mappings.filter((mapping) => mapping.account.id !== startingAccountID) ?? [];
  const refresh = async () => Promise.all([
    queryClient.invalidateQueries({ queryKey: ["sync"] }),
    queryClient.invalidateQueries({ queryKey: ["people"] }),
    queryClient.invalidateQueries({ queryKey: ["overview"] }),
  ]);
  const preview = useMutation({
    mutationFn: () => api.previewInitialSync(personID, startingAccountID),
    onSuccess: (plan) => { setActivePlan(plan); pushToast(`${plan.mutation_count} changes are ready to review. Nothing has been changed yet.`, { tone: "info" }); },
    onError: (error) => pushToast(error.message, { tone: "error" }),
  });
  const loadPlan = useMutation({
    mutationFn: (planID: string) => api.syncPlan(planID),
    onSuccess: (plan) => setActivePlan(plan),
    onError: (error) => pushToast(error.message, { tone: "error" }),
  });
  const apply = useMutation({
    mutationFn: (planID: string) => api.applySyncPlan(planID),
    onSuccess: async (plan) => { setActivePlan(plan); pushToast(plan.status === "applied" ? "Initial sync complete. Automatic sync is now active." : "Some changes failed. You can try again safely.", { tone: plan.status === "applied" ? "success" : "warning" }); await refresh(); },
    onError: (error) => pushToast(error.message, { tone: "error" }),
  });
  const resolve = useMutation({
    mutationFn: ({ conflictID, observationID }: { conflictID: string; observationID: string }) => api.resolvePlaybackConflict(conflictID, observationID),
    onSuccess: async (report) => { pushToast(`Choice saved. ${report.writes} changes made.`); await refresh(); },
    onError: (error) => pushToast(error.message, { tone: "error" }),
  });
  const busy = preview.isPending || loadPlan.isPending || apply.isPending || resolve.isPending;
  const error = peopleQuery.error?.message || syncQuery.error?.message || "";
  const activeMutations = activePlan?.mutations ?? [];

  function selectPerson(nextID: string) {
    setPersonID(nextID);
    const person = people.find((value) => value.id === nextID);
    setStartingAccountID(person?.baseline_account_id ?? person?.mappings[0]?.account.id ?? "");
    setActivePlan(null);
  }

  function selectStartingAccount(nextID: string) {
    setStartingAccountID(nextID);
    setActivePlan(null);
  }

  return (
    <MotionPage>
        <header className="page-header">
          <div><h1>Initial sync</h1><p>Choose which server supplies the watch state for the first sync only.</p></div>
        </header>
        {error && <div className="message message--error" role="alert">{error}</div>}

        <section className="panel initial-sync-panel" aria-labelledby="starting-state-title">
          <div className="panel-heading"><h2 id="starting-state-title">Choose starting state</h2></div>
          <p className="panel-description">After this step, the latest watch-state change wins. No server stays in charge.</p>
          <div className="initial-sync-setup">
            <label className="initial-sync-person"><span>Person</span><select disabled={busy} onChange={(event) => selectPerson(event.target.value)} value={personID}><option value="">Select a person</option>{people.map((person) => <option key={person.id} value={person.id}>{person.name}{person.initialized_at ? " - complete" : ""}</option>)}</select></label>
            <div className="initial-sync-transfer">
              <label><span>Copy watch state from</span><select disabled={!selectedPerson || busy} onChange={(event) => selectStartingAccount(event.target.value)} value={startingAccountID}><option value="">Select a server user</option>{selectedPerson?.mappings.map((mapping) => <option key={mapping.account.id} value={mapping.account.id}>{mapping.account.connection_name} - {mapping.account.name}</option>)}</select></label>
              <ArrowRight aria-hidden="true" className="initial-sync-transfer__arrow" />
              <div className="initial-sync-destinations" role="group" aria-labelledby="sync-destinations-label">
                <span id="sync-destinations-label">To linked users</span>
                {startingAccountID && destinationMappings.length > 0 ? (
                  <ul>{destinationMappings.map(({ account }) => <li key={account.id}><strong>{account.connection_name}</strong><span>{account.name}</span></li>)}</ul>
                ) : <p>{!selectedPerson ? "Select a person first" : !startingAccountID ? "Select a starting server first" : "No destination users"}</p>}
              </div>
            </div>
            <div className="initial-sync-actions"><StatefulButton active={preview.isPending} activeContent={<><WorkingIcon active /> Preparing...</>} className="button button--primary" disabled={busy || !personID || !startingAccountID || (selectedPerson?.mappings.length ?? 0) < 2} idleContent={<><Eye aria-hidden="true" /> Preview changes</>} onClick={() => preview.mutate()} type="button" /></div>
          </div>
          {selectedPerson && selectedPerson.mappings.length < 2 && <p className="page-note initial-sync-note"><UsersRound aria-hidden="true" /> <span>Link at least two server users first. <Link to="/people">Open people</Link></span></p>}
        </section>

        {activePlan && (
          <section className="panel table-panel" aria-labelledby="preview-title">
            <div className="panel-heading"><h2 id="preview-title">Changes to apply</h2><span className={`state-tag state-tag--${activePlan.status}`}>{activePlan.status}</span></div>
            {activeMutations.length === 0 ? <div className="empty-panel"><CheckCircle2 aria-hidden="true" /><div><h2>Nothing needs to change</h2><p>Apply the empty plan to turn on automatic sync.</p></div></div> : (
              <div className="table-scroll"><table className="data-table"><thead><tr><th>Title</th><th>Server</th><th>Current</th><th>New</th><th>Status</th></tr></thead><tbody>{activeMutations.map((mutation) => <tr key={mutation.id}><td><button className="detail-trigger detail-trigger--strong" onClick={() => setSelectedItem(mutation.destination)} type="button">{displayMutationTitle(mutation.destination)}</button></td><td>{mutation.destination.connection_name}<small>{mutation.destination.account_name}</small></td><td><PlaybackValue status={mutation.from.status} position={mutation.from.position_ms} /></td><td><PlaybackValue status={mutation.to.status} position={mutation.to.position_ms} /></td><td><span className={`state-tag state-tag--${mutation.state}`}>{mutation.state}</span>{mutation.error_message && <small>{mutation.error_message}</small>}</td></tr>)}</tbody></table></div>
            )}
            {activePlan.status !== "applied" && <footer className="panel-footer"><p>This applies only the listed changes. Successful changes will not repeat.</p><button className="button button--primary" disabled={busy} onClick={() => apply.mutate(activePlan.id)} type="button">Apply initial sync</button></footer>}
          </section>
        )}

        {view.conflicts.filter((item) => item.status === "open").length > 0 && (
          <section className="panel" aria-labelledby="conflicts-title">
            <div className="panel-heading"><h2 id="conflicts-title">Needs attention</h2></div>
            <div className="conflict-list">{view.conflicts.filter((item) => item.status === "open").map((conflict) => <ConflictRow busy={busy} conflict={conflict} key={conflict.id} onResolve={(observationID) => resolve.mutate({ conflictID: conflict.id, observationID })} />)}</div>
          </section>
        )}

        {view.plans.length > 0 && (
          <section className="panel table-panel" aria-labelledby="history-title"><div className="panel-heading"><h2 id="history-title">Previous initial syncs</h2></div><div className="table-scroll"><table className="data-table"><thead><tr><th>Person</th><th>Starting server</th><th>Changes</th><th>Status</th><th>Time</th></tr></thead><tbody>{view.plans.map((plan) => <tr key={plan.id} onClick={() => loadPlan.mutate(plan.id)}><td>{plan.person_name}</td><td>{plan.baseline_name}</td><td>{plan.mutation_count}</td><td><span className={`state-tag state-tag--${plan.status}`}>{plan.status}</span></td><td>{new Date(plan.created_at).toLocaleString()}</td></tr>)}</tbody></table></div></section>
        )}
        <MatchDetailDialog candidate={null} item={selectedItem} onClose={() => setSelectedItem(null)} />
    </MotionPage>
  );
}

function ConflictRow({ conflict, busy, onResolve }: { conflict: PlaybackConflict; busy: boolean; onResolve: (observationID: string) => void }) {
  return <article className="conflict-row"><div><strong>Two servers changed at nearly the same time</strong><p>Choose the state that seigo should keep.</p></div><ConflictChoice conflict={conflict} side="left" busy={busy} onResolve={onResolve} /><ConflictChoice conflict={conflict} side="right" busy={busy} onResolve={onResolve} /></article>;
}

function ConflictChoice({ conflict, side, busy, onResolve }: { conflict: PlaybackConflict; side: "left" | "right"; busy: boolean; onResolve: (observationID: string) => void }) {
  const observation = conflict[side];
  return <button className="conflict-choice" disabled={busy} onClick={() => onResolve(observation.id)} type="button"><strong>{observation.provider_kind}</strong><span>{plainPlayback(observation.playback.status)}</span><small>{new Date(observation.action_at).toLocaleString()}</small></button>;
}

function PlaybackValue({ status, position }: { status: string; position: number }) {
  return <span>{plainPlayback(status)}{status === "in_progress" ? <small>{formatDuration(position)}</small> : null}</span>;
}

function plainPlayback(status: string) {
  if (status === "in_progress") return "In progress";
  return status.slice(0, 1).toUpperCase() + status.slice(1);
}

function formatDuration(milliseconds: number) {
  const minutes = Math.floor(milliseconds / 60_000);
  return `${Math.floor(minutes / 60)}h ${minutes % 60}m`;
}

function displayMutationTitle(item: { media_type: string; series_title?: string; season_number?: number; episode_number?: number; title: string }) {
  return item.media_type === "episode" ? `${item.series_title} S${String(item.season_number ?? 0).padStart(2, "0")}E${String(item.episode_number ?? 0).padStart(2, "0")}` : item.title;
}
