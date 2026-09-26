import { Button } from "../components/Button";
import { PanelHeader } from "../components/PanelHeader";
import { EmptyState } from "../components/EmptyState";
import { PageHeader } from "../components/PageHeader";
import { InlineMessage } from "../components/InlineMessage";
import { Toggle } from "../components/Toggle";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { Plus, UsersRound } from "lucide-react";
import { lazy, Suspense, useState, type FormEvent } from "react";
import { ConfirmationDialog } from "../components/ConfirmationDialog";
import { PeopleTable } from "../components/PeopleTable";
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
  const map = useMutation({ mutationFn: ({ personID, accountID }: { personID: string; accountID: string }) => api.mapAccount(personID, accountID), onSuccess: async () => { pushToast("Account linked."); await refresh(); }, onError: toastError });
  const unmap = useMutation({ mutationFn: ({ personID, mappingID }: { personID: string; mappingID: string }) => api.unmapAccount(personID, mappingID), onSuccess: async () => { pushToast("Account unlinked."); await refresh(); }, onError: toastError });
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
        <PageHeader title="People" description="Link the same person’s user account from each server." />
        {error && <InlineMessage tone="error">{error}</InlineMessage>}

        <section className="panel form-panel form-panel--inline" aria-labelledby="add-person-title">
          <div><h2 id="add-person-title">Add person</h2><p>Use a name you will recognize.</p></div>
          <form onSubmit={submit}><label><span className="sr-only">Name</span><input maxLength={80} onChange={(event) => setName(event.target.value)} placeholder="Person name" required value={name} /></label><Button variant="primary" disabled={busy} type="submit"><Plus aria-hidden="true" /> Add</Button></form>
        </section>

        <section className="panel" aria-labelledby="people-list-title">
          <PanelHeader actions={suggestions.length > 0 && <Toggle checked={showDismissed} label="Show hidden" onChange={(event) => setShowDismissed(event.target.checked)} size="compact" />} description={suggestionsQuery.isPending ? <span role="status">Checking suggested links...</span> : undefined} id="people-list-title" title={<>People <span className="people-table__count">{people.length}</span></>} />
          {peopleQuery.isPending ? <LoadingSkeleton count={2} label="Loading people" /> : people.length === 0 && !visibleSuggestions.some((suggestion) => !suggestion.person_id) ? (
            <EmptyState action={accounts.length === 0 && <Link to="/connections">Add a server first</Link>} description="Add a person, then link server users." icon={<UsersRound aria-hidden="true" />} title="No people added" />
          ) : (
            <PeopleTable
              accounts={accounts}
              busy={busy || accountsQuery.isPending}
              onLink={(personID, accountID) => map.mutateAsync({ personID, accountID })}
              onRemove={(personID) => { remove.reset(); setPendingDelete(personID); }}
              onUnlink={(personID, mappingID) => unmap.mutateAsync({ personID, mappingID })}
              people={people}
              suggestions={{
                items: suggestions,
                showDismissed,
                names: suggestedNames,
                approvingID: approveSuggestion.isPending ? approveSuggestion.variables?.fingerprint : undefined,
                dismissingID: dismissSuggestion.isPending ? dismissSuggestion.variables?.fingerprint : undefined,
                onNameChange: (fingerprint, value) => setSuggestedNames((current) => ({ ...current, [fingerprint]: value })),
                onApprove: (fingerprint, proposedName) => approveSuggestion.mutate({ fingerprint, name: proposedName }),
                onDismiss: (fingerprint, dismissed) => dismissSuggestion.mutate({ fingerprint, dismissed }),
              }}
              unlinkingID={unmap.isPending ? unmap.variables?.mappingID : undefined}
            />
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
