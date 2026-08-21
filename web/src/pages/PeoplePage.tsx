import { useEffect, useMemo, useState, type FormEvent } from "react";
import { Link2, Plus, Trash2, Unlink, UserRound, UsersRound } from "lucide-react";
import { Link } from "react-router-dom";
import { AppShell } from "../components/AppShell";
import { api, type Person, type RemoteAccount } from "../lib/api";

type PeoplePageProps = {
  username: string;
  onLogout: () => void;
};

export function PeoplePage({ username, onLogout }: PeoplePageProps) {
  const [people, setPeople] = useState<Person[]>([]);
  const [accounts, setAccounts] = useState<RemoteAccount[]>([]);
  const [name, setName] = useState("");
  const [selectedAccounts, setSelectedAccounts] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState(false);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [pendingDelete, setPendingDelete] = useState("");

  async function reload() {
    try {
      const [peopleResult, accountResult] = await Promise.all([api.people(), api.availableAccounts()]);
      setPeople(peopleResult.people);
      setAccounts(accountResult.accounts);
      setError("");
    } catch (requestError) {
      setError(requestError instanceof Error ? requestError.message : "People could not be loaded.");
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    const controller = new AbortController();
    Promise.all([api.people(controller.signal), api.availableAccounts(controller.signal)])
      .then(([peopleResult, accountResult]) => {
        setPeople(peopleResult.people);
        setAccounts(accountResult.accounts);
        setError("");
      })
      .catch((requestError: unknown) => {
        if (requestError instanceof DOMException && requestError.name === "AbortError") return;
        setError(requestError instanceof Error ? requestError.message : "People could not be loaded.");
      })
      .finally(() => setLoading(false));
    return () => controller.abort();
  }, []);

  const mappedCount = useMemo(() => people.reduce((total, person) => total + person.mappings.length, 0), [people]);

  async function createPerson(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setBusy(true);
    setError("");
    try {
      const created = await api.createPerson(name);
      setPeople((current) => [...current, created].sort((left, right) => left.name.localeCompare(right.name)));
      setName("");
      setNotice(`${created.name} is ready for account mapping.`);
    } catch (requestError) {
      setError(requestError instanceof Error ? requestError.message : "The Person could not be created.");
    } finally {
      setBusy(false);
    }
  }

  async function mapAccount(personID: string) {
    const accountID = selectedAccounts[personID];
    if (!accountID) return;
    setBusy(true);
    setError("");
    try {
      await api.mapAccount(personID, accountID);
      await reload();
      setSelectedAccounts((current) => ({ ...current, [personID]: "" }));
      setNotice("Remote account mapped. No playback state has been written.");
    } catch (requestError) {
      setError(requestError instanceof Error ? requestError.message : "The account could not be mapped.");
    } finally {
      setBusy(false);
    }
  }

  async function unmap(personID: string, mappingID: string) {
    setBusy(true);
    try {
      await api.unmapAccount(personID, mappingID);
      await reload();
      setNotice("Account mapping removed.");
    } catch (requestError) {
      setError(requestError instanceof Error ? requestError.message : "The mapping could not be removed.");
    } finally {
      setBusy(false);
    }
  }

  async function removePerson(personID: string) {
    setBusy(true);
    try {
      await api.deletePerson(personID);
      await reload();
      setPendingDelete("");
      setNotice("Person removed. Remote media-server accounts were not changed.");
    } catch (requestError) {
      setError(requestError instanceof Error ? requestError.message : "The Person could not be removed.");
    } finally {
      setBusy(false);
    }
  }

  async function logout() {
    try {
      await api.logout();
    } finally {
      onLogout();
    }
  }

  return (
    <AppShell username={username} statusLabel="Identity map" statusDetail={`${mappedCount} remote accounts mapped`} onLogout={logout}>
      <main className="resource-page">
        <header className="resource-header">
          <h1>People and accounts</h1>
          <p>A Person is one human. Map one account from each media-server connection into that lane.</p>
        </header>
        {(error || notice) && <div className={`page-message${error ? " page-message--error" : ""}`} role={error ? "alert" : "status"}>{error || notice}</div>}

        <section className="person-create-strip" aria-labelledby="create-person-title">
          <h2 id="create-person-title">Add a Person</h2>
          <form onSubmit={createPerson}><label htmlFor="person-name">Name</label><input id="person-name" maxLength={80} onChange={(event) => setName(event.target.value)} placeholder="Alex" required value={name} /><button className="button button--primary" disabled={busy} type="submit"><Plus aria-hidden="true" /> Add Person</button></form>
        </section>

        <section className="people-board" aria-labelledby="people-title">
          <div className="section-heading"><h2 id="people-title">{loading ? "Reading identities" : `${people.length} ${people.length === 1 ? "Person" : "People"}`}</h2></div>
          {!loading && people.length === 0 && (
            <div className="resource-empty resource-empty--wide"><UsersRound aria-hidden="true" /><strong>No Person yet</strong><p>Create the first canonical identity, then attach discovered accounts.</p>{accounts.length === 0 && <Link to="/connections">Connect a media server first</Link>}</div>
          )}
          {people.map((person, index) => (
            <article className="person-lane" key={person.id}>
              <header><span className="lane-index">{String(index + 1).padStart(2, "0")}</span><span className="person-symbol"><UserRound aria-hidden="true" /></span><h3>{person.name}</h3><span className="mapping-count">{person.mappings.length} mapped</span></header>
              <div className="mapping-track">
                {person.mappings.map((mapping) => (
                  <div className="mapping-node" key={mapping.id}>
                    <span className={`provider-badge provider-badge--${mapping.account.provider_kind}`}><Link2 aria-hidden="true" /></span>
                    <div><strong>{mapping.account.name}</strong><span>{mapping.account.connection_name} · {mapping.account.provider_kind}</span></div>
                    {mapping.account.credential_state === "requires_pin" && <span className="credential-warning">PIN needed</span>}
                    <button aria-label={`Unmap ${mapping.account.name}`} className="icon-button" disabled={busy} onClick={() => void unmap(person.id, mapping.id)} type="button"><Unlink aria-hidden="true" /></button>
                  </div>
                ))}
                {person.mappings.length === 0 && <div className="mapping-placeholder"><span /><p>No remote account mapped. This lane cannot synchronize yet.</p></div>}
              </div>
              <footer>
                <div className="mapping-control"><label htmlFor={`account-${person.id}`}>Attach account</label><select id={`account-${person.id}`} onChange={(event) => setSelectedAccounts((current) => ({ ...current, [person.id]: event.target.value }))} value={selectedAccounts[person.id] ?? ""}><option value="">Select an unmapped account</option>{accounts.map((account) => <option key={account.id} value={account.id}>{account.connection_name} · {account.name}</option>)}</select><button className="button button--compact" disabled={busy || !selectedAccounts[person.id]} onClick={() => void mapAccount(person.id)} type="button">Map account</button></div>
                {pendingDelete === person.id ? <span className="confirm-actions"><button className="button button--danger button--compact" disabled={busy} onClick={() => void removePerson(person.id)} type="button">Confirm removal</button><button className="button button--compact" onClick={() => setPendingDelete("")} type="button">Cancel</button></span> : <button aria-label={`Remove ${person.name}`} className="icon-button" onClick={() => setPendingDelete(person.id)} type="button"><Trash2 aria-hidden="true" /></button>}
              </footer>
            </article>
          ))}
        </section>
      </main>
    </AppShell>
  );
}
