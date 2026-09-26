import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { Check, Link2, Plus, RotateCcw, Trash2, Unlink, UserRoundCheck, UsersRound, X } from "lucide-react";
import { lazy, Suspense, useState, type FormEvent } from "react";
import { ConfirmationDialog } from "../components/ConfirmationDialog";
import { AccountAccessSelect } from "../components/AccountAccessSelect";
import { LoadingSkeleton } from "../components/LoadingSkeleton";
import { MotionPage } from "../components/MotionPage";
import { api } from "../lib/api";
import { useToast } from "../lib/toast-context";
import { peopleRoute } from "../router";
import "./people-page.css";

const emptyPeople: NonNullable<Awaited<ReturnType<typeof api.people>>>["people"] = [];
const emptyAccounts: NonNullable<Awaited<ReturnType<typeof api.availableAccounts>>>["accounts"] = [];
const PeoplePagePrototype = import.meta.env.DEV ? lazy(() => import("./PeoplePage.prototype").then((module) => ({ default: module.PeoplePagePrototype }))) : null;

export function PeoplePage() {
  const { variant } = peopleRoute.useSearch();
  const navigate = peopleRoute.useNavigate();
  const queryClient = useQueryClient();
  const { pushToast } = useToast();
  const [name, setName] = useState("");
  const [selectedAccounts, setSelectedAccounts] = useState<Record<string, string>>({});
  const [linkingPersonID, setLinkingPersonID] = useState("");
  const [pendingDelete, setPendingDelete] = useState("");
  const [showDismissed, setShowDismissed] = useState(false);
  const [suggestedNames, setSuggestedNames] = useState<Record<string, string>>({});
  const peopleQuery = useQuery({ queryKey: ["people"], queryFn: ({ signal }) => api.people(signal) });
  const accountsQuery = useQuery({ queryKey: ["available-accounts"], queryFn: ({ signal }) => api.availableAccounts(signal) });
  const suggestionsQuery = useQuery({ queryKey: ["account-link-suggestions"], queryFn: ({ signal }) => api.accountLinkSuggestions(true, signal) });
  const people = peopleQuery.data?.people ?? emptyPeople;
  const accounts = accountsQuery.data?.accounts ?? emptyAccounts;
  const suggestions = suggestionsQuery.data?.suggestions ?? [];
  const personToDelete = people.find((person) => person.id === pendingDelete);
  const visibleSuggestions = suggestions.filter((suggestion) => showDismissed || !suggestion.dismissed);
  const refresh = async () => Promise.all([
    queryClient.invalidateQueries({ queryKey: ["people"] }),
    queryClient.invalidateQueries({ queryKey: ["available-accounts"] }),
    queryClient.invalidateQueries({ queryKey: ["overview"] }),
    queryClient.invalidateQueries({ queryKey: ["account-link-suggestions"] }),
  ]);
  const toastError = (error: Error) => pushToast(error.message, { tone: "error" });
  const create = useMutation({ mutationFn: api.createPerson, onSuccess: async (person) => { setName(""); pushToast(`${person.name} added.`); await refresh(); }, onError: toastError });
  const map = useMutation({ mutationFn: ({ personID, accountID }: { personID: string; accountID: string }) => api.mapAccount(personID, accountID), onSuccess: async (_, variables) => { setSelectedAccounts((current) => ({ ...current, [variables.personID]: "" })); setLinkingPersonID(""); pushToast("Server user linked."); await refresh(); }, onError: toastError });
  const unmap = useMutation({ mutationFn: ({ personID, mappingID }: { personID: string; mappingID: string }) => api.unmapAccount(personID, mappingID), onSuccess: async () => { pushToast("Server user unlinked."); await refresh(); }, onError: toastError });
  const remove = useMutation({ mutationFn: api.deletePerson, onSuccess: async () => { setPendingDelete(""); pushToast("Person removed. Media servers were not changed."); await refresh(); }, onError: toastError });
  const approveSuggestion = useMutation({ mutationFn: ({ fingerprint, name }: { fingerprint: string; name: string }) => api.approveAccountLinkSuggestion(fingerprint, name), onSuccess: async (person) => { pushToast(`${person.name} linked across servers.`); await refresh(); }, onError: toastError });
  const dismissSuggestion = useMutation({ mutationFn: ({ fingerprint, dismissed }: { fingerprint: string; dismissed: boolean }) => api.setAccountLinkSuggestionDismissed(fingerprint, dismissed), onSuccess: async (_, variables) => { pushToast(variables.dismissed ? "Suggestion hidden. Manual linking is still available." : "Suggestion restored."); await refresh(); }, onError: toastError });
  const busy = create.isPending || map.isPending || unmap.isPending || remove.isPending || approveSuggestion.isPending || dismissSuggestion.isPending;
  const error = peopleQuery.error?.message || accountsQuery.error?.message || suggestionsQuery.error?.message || "";

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    create.mutate(name);
  }

  if (import.meta.env.DEV && variant && PeoplePagePrototype) return <Suspense fallback={<MotionPage><LoadingSkeleton count={3} label="Loading prototype" /></MotionPage>}><PeoplePagePrototype accounts={accounts} error={error} loading={peopleQuery.isPending || accountsQuery.isPending} onVariantChange={(nextVariant) => { void navigate({ search: { variant: nextVariant }, replace: true }); }} people={people} variant={variant} /></Suspense>;

  return (
    <MotionPage>
        <header className="page-header"><div><h1>People</h1><p>Link the same person’s user account from each server.</p></div></header>
        {error && <div className="message message--error" role="alert">{error}</div>}

        <section className="panel form-panel form-panel--inline" aria-labelledby="add-person-title">
          <div><h2 id="add-person-title">Add person</h2><p>Use a name you will recognize.</p></div>
          <form onSubmit={submit}><label><span className="sr-only">Name</span><input maxLength={80} onChange={(event) => setName(event.target.value)} placeholder="Person name" required value={name} /></label><button className="button button--primary" disabled={busy} type="submit"><Plus aria-hidden="true" /> Add</button></form>
        </section>

        {(suggestionsQuery.isPending || suggestions.length > 0) && <section className="panel" aria-labelledby="suggestions-title">
          <div className="panel-heading"><div><h2 id="suggestions-title">Suggested links</h2><p>Same-name users found on different servers.</p></div><label className="toggle-label"><input checked={showDismissed} onChange={(event) => setShowDismissed(event.target.checked)} type="checkbox" /><span>Show hidden</span></label></div>
          {suggestionsQuery.isPending ? <LoadingSkeleton count={2} label="Loading account link suggestions" /> : visibleSuggestions.length === 0 ? <div className="empty-row">{showDismissed ? "No account link suggestions found." : "No active suggestions. Turn on Show hidden to review dismissed suggestions."}</div> : <div className="account-suggestions">{visibleSuggestions.map((suggestion) => {
            const proposedName = suggestedNames[suggestion.fingerprint] ?? suggestion.person_name ?? suggestion.name.trim();
            return <article className={`account-suggestion${suggestion.dismissed ? " account-suggestion--dismissed" : ""}`} key={suggestion.fingerprint}>
              <div className="account-suggestion__identity"><span className="provider-icon"><UserRoundCheck aria-hidden="true" /></span><div><strong>{suggestion.person_name || "Create a person"}</strong><small>{suggestion.person_id ? `Link ${suggestion.accounts.filter((account) => accounts.some((available) => available.id === account.id)).length} available users` : "Review the proposed name before approval"}</small></div></div>
              <div className="suggested-accounts">{suggestion.accounts.map((account) => <span className="suggested-account" key={account.id}><span aria-hidden="true" className={`provider-dot provider-dot--${account.provider_kind}`} /><span><strong>{account.name}</strong><small>{account.connection_name}</small></span></span>)}</div>
              {!suggestion.person_id && <label className="suggestion-name"><span>Person name</span><input maxLength={80} onChange={(event) => setSuggestedNames((current) => ({ ...current, [suggestion.fingerprint]: event.target.value }))} value={proposedName} /></label>}
              <div className="account-suggestion__actions">{suggestion.dismissed ? <button className="button button--compact" disabled={busy} onClick={() => dismissSuggestion.mutate({ fingerprint: suggestion.fingerprint, dismissed: false })} type="button"><RotateCcw aria-hidden="true" /> Restore</button> : <><button className="button button--primary button--compact" disabled={busy || (!suggestion.person_id && proposedName.trim() === "")} onClick={() => approveSuggestion.mutate({ fingerprint: suggestion.fingerprint, name: proposedName })} type="button"><Check aria-hidden="true" /> {suggestion.person_id ? "Link users" : "Create and link"}</button><button className="button button--compact" disabled={busy} onClick={() => dismissSuggestion.mutate({ fingerprint: suggestion.fingerprint, dismissed: true })} type="button"><X aria-hidden="true" /> Not the same person</button></>}</div>
            </article>;
          })}</div>}
        </section>}

        <section className="panel" aria-labelledby="people-list-title">
          <div className="panel-heading"><h2 id="people-list-title">Linked users</h2><span>{people.length}</span></div>
          {peopleQuery.isPending ? <LoadingSkeleton count={2} label="Loading people" /> : people.length === 0 ? (
            <div className="empty-panel"><UsersRound aria-hidden="true" /><div><h2>No people added</h2><p>Add a person, then link server users.</p>{accounts.length === 0 && <Link to="/connections">Add a server first</Link>}</div></div>
          ) : (
            <div className="people-list">
              {people.map((person) => (
                <article aria-labelledby={`person-${person.id}-name`} className="person-record" key={person.id}>
                  <header className="person-record__identity"><h3 id={`person-${person.id}-name`}>{person.name}</h3><span className={`state-tag ${person.initialized_at ? "state-tag--good" : "state-tag--warning"}`} title={person.initialized_at ? "Automatic sync active" : "Initial sync not complete"}>{person.initialized_at ? "Sync active" : "Setup needed"}</span></header>
                  <ul aria-label={`Linked users for ${person.name}`} className="person-record__accounts">
                    {person.mappings.map((mapping) => (
                      <li className="person-record__account" key={mapping.id}>
                        <span aria-hidden="true" className={`provider-dot provider-dot--${mapping.account.provider_kind}`} />
                        <div className="person-record__account-identity"><strong>{mapping.account.name}</strong><small>{mapping.account.connection_name}</small></div>
                        {mapping.account.credential_state === "requires_pin" && <span className="state-tag state-tag--warning">PIN needed</span>}
                        <AccountAccessSelect account={mapping.account} disabled={busy} />
                        <button aria-label={`Unlink ${mapping.account.name} on ${mapping.account.connection_name} from ${person.name}`} className="icon-button person-record__unlink" disabled={busy} onClick={() => unmap.mutate({ personID: person.id, mappingID: mapping.id })} title={`Unlink ${mapping.account.name} on ${mapping.account.connection_name}`} type="button"><Unlink aria-hidden="true" /></button>
                      </li>
                    ))}
                    {person.mappings.length === 0 && <li className="person-record__empty">No server users linked.</li>}
                  </ul>
                  <div className="person-record__actions">
                    <button aria-controls={`person-${person.id}-link`} aria-expanded={linkingPersonID === person.id} aria-label={`Link a server user to ${person.name}`} className="button button--compact" disabled={busy} onClick={() => setLinkingPersonID(linkingPersonID === person.id ? "" : person.id)} type="button"><Link2 aria-hidden="true" /> Link user</button>
                    <button aria-label={`Remove ${person.name}`} className="icon-button icon-button--control icon-button--danger" disabled={busy} onClick={() => { remove.reset(); setPendingDelete(person.id); }} title={`Remove ${person.name}`} type="button"><Trash2 aria-hidden="true" /></button>
                  </div>
                  {linkingPersonID === person.id && <form className="person-record__link-form" id={`person-${person.id}-link`} onSubmit={(event) => { event.preventDefault(); if (selectedAccounts[person.id]) map.mutate({ personID: person.id, accountID: selectedAccounts[person.id] }); }}>
                    {accounts.length === 0 ? <p>No unlinked server users are available.</p> : <><label><span>Server user for {person.name}</span><select disabled={busy} onChange={(event) => setSelectedAccounts((current) => ({ ...current, [person.id]: event.target.value }))} required value={selectedAccounts[person.id] ?? ""}><option value="">Select a user</option>{accounts.map((account) => <option key={account.id} value={account.id}>{account.connection_name} - {account.name}</option>)}</select></label><button className="button button--primary" disabled={busy || !selectedAccounts[person.id]} type="submit">{map.isPending ? "Linking..." : "Link user"}</button></>}
                    <button className="button" disabled={busy} onClick={() => setLinkingPersonID("")} type="button">Cancel</button>
                  </form>}
                </article>
              ))}
            </div>
          )}
        </section>
        <ConfirmationDialog
          busy={remove.isPending}
          confirmLabel="Remove person"
          description="This removes the Person, linked users, and local sync history. Cached server inventory remains available for relinking. It does not change your media servers."
          error=""
          onClose={() => { if (!remove.isPending) { setPendingDelete(""); remove.reset(); } }}
          onConfirm={() => { if (personToDelete) remove.mutate(personToDelete.id); }}
          open={Boolean(personToDelete)}
          pendingLabel="Removing..."
          title={`Remove ${personToDelete?.name ?? "Person"}?`}
        />
    </MotionPage>
  );
}
