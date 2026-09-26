import { DetailButton } from "../components/DetailButton";
import { PageHeader } from "../components/PageHeader";
import { InlineMessage } from "../components/InlineMessage";
import { PanelHeader } from "../components/PanelHeader";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { ArrowRight, Eye, UsersRound } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { MatchDetailDialog } from "../components/MatchDetailDialog";
import { MotionPage } from "../components/MotionPage";
import { StatusLabel } from "../components/StatusLabel";
import { StatefulButton } from "../components/StatefulButton";
import { SyncPlanPreview } from "../components/SyncPlanPreview";
import { WorkingIcon } from "../components/WorkingIcon";
import { api, type AccountItem, type Person, type PlaybackConflict, type SyncPlan } from "../lib/api";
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
    onSuccess: async (plan) => {
      setActivePlan(plan);
      pushToast(plan.status === "applied" ? "Initial sync complete. Automatic sync is now active." : "Some changes failed. You can try again safely.", { tone: plan.status === "applied" ? "success" : "warning" });
      await Promise.all([refresh(), queryClient.invalidateQueries({ queryKey: ["sync-plan-mutations", plan.id] })]);
    },
    onError: (error) => pushToast(error.message, { tone: "error" }),
  });
  const resolve = useMutation({
    mutationFn: ({ conflictID, observationID }: { conflictID: string; observationID: string }) => api.resolvePlaybackConflict(conflictID, observationID),
    onSuccess: async (report) => { pushToast(`Choice saved. ${report.writes} changes made.`); await refresh(); },
    onError: (error) => pushToast(error.message, { tone: "error" }),
  });
  const busy = preview.isPending || loadPlan.isPending || apply.isPending || resolve.isPending;
  const error = peopleQuery.error?.message || syncQuery.error?.message || "";
  const activeBaseline = activePlan && people.find((person) => person.id === activePlan.person_id)?.mappings.find((mapping) => mapping.account.id === activePlan.baseline_account_id)?.account;
  const activeBaselineName = activeBaseline ? `${activeBaseline.connection_name} - ${activeBaseline.name}` : activePlan?.baseline_name ?? "";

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
        <PageHeader title="Initial sync" description="Choose the starting watch state. Later changes sync automatically." />
        {error && <InlineMessage tone="error">{error}</InlineMessage>}

        <InitialSyncSetup busy={busy} onPreview={() => preview.mutate()} onSelectPerson={selectPerson} onSelectStartingAccount={selectStartingAccount} people={people} personID={personID} preparing={preview.isPending} startingAccountID={startingAccountID} />

        {activePlan && <SyncPlanPreview applying={apply.isPending} baselineName={activeBaselineName} busy={busy} key={activePlan.id} onApply={() => apply.mutate(activePlan.id)} onSelectItem={setSelectedItem} plan={activePlan} />}

        {view.conflicts.filter((item) => item.status === "open").length > 0 && (
          <section className="panel" aria-labelledby="conflicts-title">
            <PanelHeader id="conflicts-title" title="Needs attention" />
            <div className="conflict-list">{view.conflicts.filter((item) => item.status === "open").map((conflict) => <ConflictRow busy={busy} conflict={conflict} key={conflict.id} onResolve={(observationID) => resolve.mutate({ conflictID: conflict.id, observationID })} />)}</div>
          </section>
        )}

        {view.plans.length > 0 && (
          <section className="panel table-panel" aria-labelledby="history-title"><PanelHeader id="history-title" title="Previous initial syncs" /><div className="table-scroll"><table className="data-table"><thead><tr><th>Person</th><th>Starting server</th><th>Changes</th><th>Status</th><th>Time</th></tr></thead><tbody>{view.plans.map((plan) => <tr key={plan.id}><td><DetailButton disabled={busy} onClick={() => loadPlan.mutate(plan.id)} type="button">{plan.person_name}</DetailButton></td><td>{plan.baseline_name}</td><td>{plan.mutation_count}</td><td><StatusLabel state={plan.status} /></td><td>{new Date(plan.created_at).toLocaleString()}</td></tr>)}</tbody></table></div></section>
        )}
        <MatchDetailDialog candidate={null} item={selectedItem} onClose={() => setSelectedItem(null)} />
    </MotionPage>
  );
}

type InitialSyncSetupProps = {
  people: Person[];
  personID: string;
  startingAccountID: string;
  busy: boolean;
  preparing: boolean;
  onSelectPerson: (personID: string) => void;
  onSelectStartingAccount: (accountID: string) => void;
  onPreview: () => void;
};

export function InitialSyncSetup({ people, personID, startingAccountID, busy, preparing, onSelectPerson, onSelectStartingAccount, onPreview }: InitialSyncSetupProps) {
  const selectedPerson = people.find((person) => person.id === personID);
  const startingAccount = selectedPerson?.mappings.find((mapping) => mapping.account.id === startingAccountID)?.account;
  const destinationMappings = startingAccount ? selectedPerson?.mappings.filter((mapping) => mapping.account.id !== startingAccountID && mapping.account.sync_direction !== "send_only") ?? [] : [];

  return (
    <section className="panel initial-sync-panel" aria-labelledby="starting-state-title">
      <h2 className="sr-only" id="starting-state-title">Choose starting state</h2>
      <div className="initial-sync-setup">
        <label className="initial-sync-person"><span>Person</span><select disabled={busy} onChange={(event) => onSelectPerson(event.target.value)} value={personID}><option value="">Select a person</option>{people.map((person) => <option key={person.id} value={person.id}>{person.name}{person.initialized_at ? " - complete" : ""}</option>)}</select></label>
        <div className="initial-sync-transfer">
          <label><span>Copy from</span><select disabled={!selectedPerson || busy} onChange={(event) => onSelectStartingAccount(event.target.value)} value={startingAccountID}><option value="">Select a server user</option>{selectedPerson?.mappings.map((mapping) => <option key={mapping.account.id} value={mapping.account.id}>{mapping.account.connection_name} - {mapping.account.name}</option>)}</select></label>
          <ArrowRight aria-hidden="true" className="initial-sync-transfer__arrow" />
          <div className="initial-sync-destinations" role="group" aria-labelledby="sync-destinations-label">
            <span id="sync-destinations-label">To linked users</span>
            <div className="initial-sync-destinations__content">
              {destinationMappings.length > 0 ? (
                <ul>{destinationMappings.map(({ account }) => <li key={account.id}><strong>{account.connection_name}</strong> - {account.name}</li>)}</ul>
              ) : <p>{!selectedPerson ? "Select a person first" : !startingAccount ? "Select a starting server first" : "No users can receive changes"}</p>}
            </div>
          </div>
        </div>
        <div className="initial-sync-actions"><StatefulButton active={preparing} activeContent={<><WorkingIcon active /> Preparing...</>} variant="primary" disabled={busy || !startingAccount || destinationMappings.length === 0} idleContent={<><Eye aria-hidden="true" /> Preview changes</>} onClick={onPreview} type="button" /></div>
      </div>
      {selectedPerson && selectedPerson.mappings.length < 2 && <p className="page-note initial-sync-note"><UsersRound aria-hidden="true" /> <span>Link at least two server users first. <Link to="/people">Open people</Link></span></p>}
    </section>
  );
}

function ConflictRow({ conflict, busy, onResolve }: { conflict: PlaybackConflict; busy: boolean; onResolve: (observationID: string) => void }) {
  return <article className="conflict-row"><div><strong>Two servers changed at nearly the same time</strong><p>Choose the state that seigo should keep.</p></div><ConflictChoice conflict={conflict} side="left" busy={busy} onResolve={onResolve} /><ConflictChoice conflict={conflict} side="right" busy={busy} onResolve={onResolve} /></article>;
}

function ConflictChoice({ conflict, side, busy, onResolve }: { conflict: PlaybackConflict; side: "left" | "right"; busy: boolean; onResolve: (observationID: string) => void }) {
  const observation = conflict[side];
  return <button className="conflict-choice" disabled={busy} onClick={() => onResolve(observation.id)} type="button"><strong>{observation.provider_kind}</strong><span>{plainPlayback(observation.playback.status)}</span><small>{new Date(observation.action_at).toLocaleString()}</small></button>;
}

function plainPlayback(status: string) {
  if (status === "in_progress") return "In progress";
  return status.slice(0, 1).toUpperCase() + status.slice(1);
}
