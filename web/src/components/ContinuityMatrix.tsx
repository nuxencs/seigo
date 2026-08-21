import type { ReactNode } from "react";
import { AlertTriangle, Check, CircleDashed, Server, UserRound } from "lucide-react";
import { Link } from "react-router-dom";
import type { Overview, ProviderKind } from "../lib/api";

const providers: { name: string; code: string; kind: ProviderKind }[] = [
  { name: "Plex", code: "PLX", kind: "plex" },
  { name: "Jellyfin", code: "JFN", kind: "jellyfin" },
  { name: "Emby", code: "EMY", kind: "emby" },
];

export function ContinuityMatrix({ overview, reviewAction }: { overview: Overview | null; reviewAction?: ReactNode }) {
  const people = overview?.people ?? [];
  const connections = overview?.connections ?? [];
  const blocked = overview?.counts.blocked ?? 0;
  const statusState = overview?.status.state ?? "ready";

  return (
    <section className="continuity-panel" aria-labelledby="continuity-title">
      <div className="panel-heading">
        <h1 id="continuity-title">{connections.length === 0 ? "No channels connected" : `${people.length} ${people.length === 1 ? "Person lane" : "Person lanes"}`}</h1>
        <div className="panel-heading__actions">
          <span className={`state-chip state-chip--${statusState}`}>{blocked > 0 ? <AlertTriangle aria-hidden="true" /> : <Check aria-hidden="true" />} {blocked > 0 ? `${blocked} blocked` : connections.length > 0 ? "Operational" : "Safe idle"}</span>
          {reviewAction}
        </div>
      </div>

      <div className="channel-grid" aria-label="Provider connection channels">
        <div className="channel-grid__corner">
          <span>Person lanes</span>
          <small>{people.length} mapped</small>
        </div>
        {providers.map((provider, index) => {
          const providerConnections = connections.filter((connection) => connection.kind === provider.kind);
          return (
          <div className="channel-head" key={provider.code}>
            <span className={`provider-mark provider-mark--${index + 1}`}><Server aria-hidden="true" /></span>
            <div><strong>{provider.name}</strong><small>{provider.code} · {providerConnections.length === 0 ? "offline" : `${providerConnections.length} available`}</small></div>
          </div>
          );
        })}

        {connections.length === 0 ? <div className="empty-lane">
          <div className="lane-label">
            <UserRound aria-hidden="true" />
            <div><strong>Your first Person</strong><small>appears after account mapping</small></div>
          </div>
          <div className="empty-route" aria-hidden="true">
            <span><CircleDashed /></span><i /><span><CircleDashed /></span><i /><span><CircleDashed /></span>
          </div>
          <div className="setup-sequence" id="next-step">
            <span className="sequence-number">01</span>
            <div>
              <strong>Connect a media server</strong>
              <p>Add Plex, Jellyfin, or Emby. seigo will test access before it stores the connection.</p>
            </div>
            <span className="next-bucket">Next setup step</span>
          </div>
        </div> : people.length === 0 ? (
          <div className="matrix-callout"><UserRound aria-hidden="true" /><div><strong>Connections ready</strong><p>Create a Person and map the accounts that belong to the same human.</p></div><Link className="button button--primary button--compact" to="/people">Map a Person</Link></div>
        ) : people.map((person) => (
          <div className="matrix-person-row" role="row" key={person.id}>
            <div className="matrix-person"><UserRound aria-hidden="true" /><div><strong>{person.name}</strong><small>{person.initialized_at ? "Steady sync active" : "Baseline pending"}</small></div></div>
            {providers.map((provider) => {
              const mappings = person.mappings.filter((mapping) => mapping.account.provider_kind === provider.kind);
              return (
                <div className={`matrix-provider-cell${mappings.length > 0 ? " matrix-provider-cell--mapped" : ""}`} key={provider.kind}>
                  <span className="route-signal" aria-hidden="true" />
                  {mappings.length > 0 ? <div><strong>{mappings.length} {mappings.length === 1 ? "account" : "accounts"}</strong><small>{mappings.map((mapping) => mapping.account.connection_name || mapping.account.name).join(" · ")}</small></div> : <div><strong>No route</strong><small>Not mapped</small></div>}
                </div>
              );
            })}
          </div>
        ))}
      </div>

      <footer className="matrix-legend">
        <span><i className="legend-mark legend-mark--aligned" />Aligned</span>
        <span><i className="legend-mark legend-mark--route" />Synchronized</span>
        <span><i className="legend-mark legend-mark--blocked" />Blocked</span>
        <span><i className="legend-mark legend-mark--empty" />No data</span>
        <small>{people.some((person) => !person.initialized_at) ? "A baseline preview is required before first writes." : "Newest explicit action wins after initialization."}</small>
      </footer>
    </section>
  );
}
