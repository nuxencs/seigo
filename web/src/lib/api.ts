export type Bootstrap = {
  setup_required: boolean;
  authenticated: boolean;
  username: string;
};

export type Session = {
  username: string;
  expires_at: string;
};

export type Overview = {
  status: {
    state: "ready" | "aligned" | "attention";
    label: string;
    detail: string;
    database: "sqlite" | "postgres";
    started_at: string;
  };
  counts: {
    connections: number;
    people: number;
    blocked: number;
  };
  connections: Connection[];
  people: Person[];
  activity: ActivityItem[];
};

export type ActivityItem = {
  id: string;
  kind: "playback" | "conflict" | "run";
  state: "observation" | "write" | "blocked" | "running" | "completed" | "failed";
  title: string;
  detail: string;
  at: string;
  person_id?: string;
};

export type ProviderKind = "plex" | "jellyfin" | "emby";

export type RemoteAccount = {
  id: string;
  connection_id: string;
  connection_name?: string;
  provider_kind?: ProviderKind;
  remote_id: string;
  name: string;
  is_administrator: boolean;
  is_disabled: boolean;
  credential_state: "connection" | "account" | "requires_pin";
  last_seen_at: string;
};

export type Library = {
  id: string;
  connection_id: string;
  remote_id: string;
  name: string;
  collection_type: string;
  supported: boolean;
  enabled: boolean;
};

export type Connection = {
  id: string;
  kind: ProviderKind;
  name: string;
  base_url: string;
  server_id: string;
  server_name: string;
  server_version: string;
  status: string;
  last_checked_at: string;
  created_at: string;
  updated_at: string;
  accounts: RemoteAccount[];
  libraries: Library[];
  capabilities: {
    playback_states: boolean;
    resume_position: boolean;
    last_played_at_write: boolean;
    active_session_guard: boolean;
    account_credentials: "connection" | "per_account";
    active_session_identity: "remote_id" | "display_name";
  };
};

export type Mapping = {
  id: string;
  person_id: string;
  account: RemoteAccount;
  created_at: string;
};

export type Person = {
  id: string;
  name: string;
  created_at: string;
  updated_at: string;
  baseline_account_id?: string;
  initialized_at?: string;
  mappings: Mapping[];
};

export type ProviderID = { namespace: string; value: string };

export type SourceItem = {
  id: string;
  person_id: string;
  person_name: string;
  remote_account_id: string;
  account_name: string;
  library_id: string;
  connection_id: string;
  connection_name: string;
  provider_kind: ProviderKind;
  remote_id: string;
  media_type: "movie" | "episode";
  title: string;
  year?: number;
  series_title?: string;
  season_number?: number;
  episode_number?: number;
  duration_ms?: number;
  path?: string;
  direct_ids: ProviderID[];
  series_ids: ProviderID[];
  playback: Playback;
  scanned_at: string;
  canonical_id?: string;
  match_status: "automatic" | "manual" | "suggested" | "conflict" | "unmatched";
  match_reason: string;
};

export type Playback = {
  status: "unwatched" | "in_progress" | "watched";
  position_ms: number;
  duration_ms: number;
  last_played_at?: string;
};

export type SyncMutation = {
  id: string;
  plan_id: string;
  idempotency_key: string;
  canonical_id: string;
  destination: SourceItem;
  from: Playback;
  to: Playback;
  state: "pending" | "succeeded" | "failed";
  error_message?: string;
  applied_at?: string;
};

export type SyncPlan = {
  id: string;
  person_id: string;
  person_name: string;
  baseline_account_id: string;
  baseline_name: string;
  status: "preview" | "applying" | "applied" | "failed";
  created_at: string;
  applied_at?: string;
  mutations: SyncMutation[];
};

export type Observation = {
  id: string;
  person_id: string;
  canonical_id: string;
  source_item_id?: string;
  remote_account_id: string;
  provider_kind: ProviderKind;
  event_kind: "observed" | "outbound";
  playback: Playback;
  observed_at: string;
  action_at: string;
  time_quality: "provider" | "observed" | "outbound";
  explicit_action: boolean;
  provenance: string;
};

export type PlaybackConflict = {
  id: string;
  person_id: string;
  canonical_id: string;
  left: Observation;
  right: Observation;
  reason: string;
  status: "open" | "resolved";
  created_at: string;
  resolved_at?: string;
  selected_observation_id?: string;
};

export type ReconcileReport = { observed: number; writes: number; active: number; failed: number; conflicts: number };

export type AutomationSettings = {
  poll_interval_seconds: number;
  reconcile_interval_seconds: number;
  updated_at?: string;
};

export type AutomationRun = ReconcileReport & {
  id: string;
  trigger: "manual" | "webhook" | "poll" | "reconcile";
  state: "running" | "completed" | "failed";
  started_at: string;
  completed_at?: string;
  error_message?: string;
};

export type Webhook = { connection_id: string; path: string; created_at: string };

export type AutomationView = { settings: AutomationSettings; runs: AutomationRun[]; webhooks: Webhook[] };

export type SyncView = { plans: SyncPlan[]; observations: Observation[]; conflicts: PlaybackConflict[] };

export type MatchCandidate = {
  id: string;
  person_id: string;
  left_source_item_id: string;
  right_source_item_id: string;
  status: "suggested" | "conflict";
  reason: string;
  evidence: string;
  left: SourceItem;
  right: SourceItem;
};

export type InventoryView = {
  summary: {
    items: number;
    matched: number;
    suggested: number;
    conflicts: number;
    unmatched: number;
    last_scan_at?: string;
  };
  items: SourceItem[];
  candidates: MatchCandidate[];
};

type Problem = {
  code: string;
  message: string;
};

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;

  constructor(status: number, problem: Problem) {
    super(problem.message);
    this.name = "ApiError";
    this.status = status;
    this.code = problem.code;
  }
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(path, {
    ...init,
    credentials: "same-origin",
    headers: {
      Accept: "application/json",
      ...(init?.body ? { "Content-Type": "application/json" } : {}),
      ...init?.headers,
    },
  });

  if (!response.ok) {
    const fallback: Problem = {
      code: "request_failed",
      message: "The server could not complete the request.",
    };
    let problem = fallback;
    try {
      problem = (await response.json()) as Problem;
    } catch {
      // Keep the stable fallback for non-JSON proxy and server errors.
    }
    throw new ApiError(response.status, problem);
  }

  if (response.status === 204) {
    return undefined as T;
  }
  return (await response.json()) as T;
}

export const api = {
  bootstrap: (signal?: AbortSignal) => request<Bootstrap>("/api/v1/bootstrap", { signal }),
  setup: (username: string, password: string) =>
    request<Session>("/api/v1/setup", {
      method: "POST",
      body: JSON.stringify({ username, password }),
    }),
  login: (username: string, password: string) =>
    request<Session>("/api/v1/session", {
      method: "POST",
      body: JSON.stringify({ username, password }),
    }),
  logout: () => request<void>("/api/v1/session", { method: "DELETE" }),
  overview: (signal?: AbortSignal) => request<Overview>("/api/v1/overview", { signal }),
  activity: (signal?: AbortSignal) => request<{ activity: ActivityItem[] }>("/api/v1/activity", { signal }),
  connections: (signal?: AbortSignal) =>
    request<{ connections: Connection[] }>("/api/v1/connections", { signal }),
  createConnection: (input: { kind: ProviderKind; name: string; base_url: string; token: string }) =>
    request<Connection>("/api/v1/connections", { method: "POST", body: JSON.stringify(input) }),
  refreshConnection: (id: string) =>
    request<Connection>(`/api/v1/connections/${encodeURIComponent(id)}/refresh`, { method: "POST" }),
  provisionAccountCredential: (id: string, pin: string) =>
    request<RemoteAccount>(`/api/v1/remote-accounts/${encodeURIComponent(id)}/credential`, {
      method: "POST",
      body: JSON.stringify({ pin }),
    }),
  deleteConnection: (id: string) =>
    request<void>(`/api/v1/connections/${encodeURIComponent(id)}`, { method: "DELETE" }),
  people: (signal?: AbortSignal) => request<{ people: Person[] }>("/api/v1/people", { signal }),
  createPerson: (name: string) =>
    request<Person>("/api/v1/people", { method: "POST", body: JSON.stringify({ name }) }),
  deletePerson: (id: string) => request<void>(`/api/v1/people/${encodeURIComponent(id)}`, { method: "DELETE" }),
  availableAccounts: (signal?: AbortSignal) =>
    request<{ accounts: RemoteAccount[] }>("/api/v1/remote-accounts", { signal }),
  mapAccount: (personID: string, remoteAccountID: string) =>
    request<Mapping>(`/api/v1/people/${encodeURIComponent(personID)}/mappings`, {
      method: "POST",
      body: JSON.stringify({ remote_account_id: remoteAccountID }),
    }),
  unmapAccount: (personID: string, mappingID: string) =>
    request<void>(
      `/api/v1/people/${encodeURIComponent(personID)}/mappings/${encodeURIComponent(mappingID)}`,
      { method: "DELETE" },
    ),
  inventory: (signal?: AbortSignal) => request<InventoryView>("/api/v1/inventory", { signal }),
  scanInventory: () => request<InventoryView>("/api/v1/inventory/scan", { method: "POST" }),
  approveMatchCandidate: (id: string) =>
    request<InventoryView>(`/api/v1/match-candidates/${encodeURIComponent(id)}/approve`, { method: "POST" }),
  syncView: (signal?: AbortSignal) => request<SyncView>("/api/v1/sync", { signal }),
  previewInitialSync: (personID: string, baselineAccountID: string) =>
    request<SyncPlan>(`/api/v1/people/${encodeURIComponent(personID)}/sync-preview`, {
      method: "POST",
      body: JSON.stringify({ baseline_account_id: baselineAccountID }),
    }),
  applySyncPlan: (planID: string) =>
    request<SyncPlan>(`/api/v1/sync-plans/${encodeURIComponent(planID)}/apply`, { method: "POST" }),
  reconcile: () => request<ReconcileReport>("/api/v1/sync/reconcile", { method: "POST" }),
  resolvePlaybackConflict: (conflictID: string, observationID: string) =>
    request<ReconcileReport>(`/api/v1/playback-conflicts/${encodeURIComponent(conflictID)}/resolve`, {
      method: "POST",
      body: JSON.stringify({ observation_id: observationID }),
    }),
  automation: (signal?: AbortSignal) => request<AutomationView>("/api/v1/automation", { signal }),
  updateAutomationSettings: (settings: AutomationSettings) =>
    request<AutomationSettings>("/api/v1/automation/settings", {
      method: "PUT",
      body: JSON.stringify(settings),
    }),
  ensureWebhook: (connectionID: string, rotate = false) =>
    request<Webhook>(`/api/v1/connections/${encodeURIComponent(connectionID)}/webhook`, {
      method: "POST",
      body: JSON.stringify({ rotate }),
    }),
};
