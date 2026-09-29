export type Bootstrap = {
  setup_required: boolean;
  authenticated: boolean;
  username: string;
  login_methods?: LoginMethods;
};

export type LoginMethods = {
  password_enabled: boolean;
  oidc_enabled: boolean;
  provider_name: string;
};

export type OIDCConfiguration = {
  name: string;
  issuer_url: string;
  client_id: string;
  client_secret: string;
  public_url: string;
};

export type AuthenticationSettings = {
  source: "settings" | "environment";
  password_enabled: boolean;
  password_configured: boolean;
  session_method: "password" | "oidc";
  oidc: (Omit<OIDCConfiguration, "client_secret"> & { subject: string; callback_url: string; secret_configured: boolean }) | null;
};

export type Session = {
  username: string;
  expires_at: string;
};

export type Overview = {
  status: {
    state: "setup" | "starting" | "checking" | "healthy" | "attention" | "degraded";
    label: string;
    detail: string;
    database: "sqlite" | "postgres";
    started_at: string;
    sync: AutomationStatus;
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
  state: "observation" | "write" | "blocked" | "running" | "completed" | "degraded" | "failed";
  title: string;
  detail: string;
  diagnostic?: string;
  facts?: { label: string; value: string }[];
  at: string;
  person_id?: string;
};

export type ActivityKind = "all" | "playback" | "conflict" | "run";

export type ActivityPage = {
  activity: ActivityItem[];
  pagination: {
    offset: number;
    limit: number;
    total: number;
    has_more: boolean;
  };
};

export type ProviderKind = "plex" | "jellyfin" | "emby";
export type SyncDirection = "send_only" | "send_receive";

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
  sync_direction: SyncDirection;
  sync_direction_override: SyncDirection | null;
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
  sync_direction: SyncDirection;
  kind: ProviderKind;
  name: string;
  base_url: string;
  server_id: string;
  server_name: string;
  server_version: string;
  status: string;
  storage_group: string;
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

export type AccountLinkSuggestion = {
  fingerprint: string;
  name: string;
  person_id?: string;
  person_name?: string;
  accounts: RemoteAccount[];
  dismissed: boolean;
};

export type ProviderID = { namespace: string; value: string };

export type AccountItem = {
  id: string;
  server_item_id: string;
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

export type ServerItem = {
  id: string;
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
  destination: AccountItem;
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
  mutation_count: number;
};

export type SyncMutationPage = {
  mutations: SyncMutation[];
  pagination: { total: number; limit: number; offset: number };
};

export type Observation = {
  id: string;
  person_id: string;
  canonical_id: string;
  account_item_id?: string;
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

export type ScanIssue = {
  connection_id: string;
  connection_name: string;
  account_id: string;
  account_name: string;
  library_id?: string;
  library_name?: string;
  message: string;
};

export type ReconcileReport = {
  observed: number;
  writes: number;
  active: number;
  failed: number;
  conflicts: number;
  issues?: ScanIssue[];
};

export type AutomationSettings = {
  poll_interval_seconds: number;
  reconcile_interval_seconds: number;
  updated_at?: string;
};

export type AutomationRun = ReconcileReport & {
  id: string;
  trigger: "manual" | "webhook" | "poll" | "reconcile" | "startup" | "retry";
  state: "running" | "completed" | "degraded" | "failed";
  started_at: string;
  completed_at?: string;
  error_message?: string;
};

export type Webhook = { connection_id: string; path: string; created_at: string };

export type AutomationStatus = {
  state: "starting" | "checking" | "healthy" | "attention" | "degraded";
  message: string;
  last_check_at?: string;
  last_success_at?: string;
  next_check_at?: string;
  failed: number;
  conflicts: number;
};

export type NotificationSettings = {
  enabled: boolean;
  configured: boolean;
  failure_threshold: number;
  updated_at?: string;
};

export type NotificationSettingsInput = {
  enabled: boolean;
  webhook_url: string;
  clear_webhook_url: boolean;
  failure_threshold: number;
};

export type AutomationView = {
  settings: AutomationSettings;
  status: AutomationStatus;
  notifications: NotificationSettings;
  runs: AutomationRun[];
  webhooks: Webhook[];
};

export type SyncView = { plans: SyncPlan[]; observations: Observation[]; conflicts: PlaybackConflict[] };

export type MatchCandidate = {
  dismissed?: boolean;
  id: string;
  left_server_item_id: string;
  right_server_item_id: string;
  status: "suggested" | "conflict";
  reason: string;
  evidence: string;
  left: ServerItem;
  right: ServerItem;
};

export type InventorySummary = {
  items: number;
  copies: number;
  matched: number;
  matched_copies: number;
  suggested: number;
  conflicts: number;
  dismissed: number;
  unmatched: number;
  last_scan_at?: string;
};

export type InventorySummaryView = {
  summary: InventorySummary;
  issues?: ScanIssue[];
  scan: InventoryScanStatus;
};

export type InventoryView = {
  summary: InventorySummary;
  items: ServerItem[];
  groups: MediaGroup[];
  candidates: MatchCandidate[];
  issues?: ScanIssue[];
  pagination: {
    offset: number;
    limit: number;
    total: number;
  };
  scan: InventoryScanStatus;
};

export type MediaGroup = {
  canonical_id: string;
  media_type: "movie" | "episode";
  title: string;
  year?: number;
  series_title?: string;
  season_number?: number;
  episode_number?: number;
  status: ServerItem["match_status"];
  copies: ServerItem[];
};

export type InventoryPageView = "all" | "review" | "conflict" | "suggested" | "dismissed" | "unmatched" | "matched";
export type InventoryMediaType = "all" | "movie" | "episode";

export type InventoryScanStatus = {
  state: "idle" | "running" | "completed" | "failed";
  started_at?: string;
  completed_at?: string;
  error?: string;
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
  authentication: (signal?: AbortSignal) => request<AuthenticationSettings>("/api/v1/authentication", { signal }),
  linkOIDC: (input: OIDCConfiguration) => request<{ authorization_url: string }>("/api/v1/authentication/oidc", { method: "POST", body: JSON.stringify(input) }),
  setPasswordLogin: (enabled: boolean) => request<AuthenticationSettings>("/api/v1/authentication/password", { method: "PUT", body: JSON.stringify({ enabled }) }),
  overview: (signal?: AbortSignal) => request<Overview>("/api/v1/overview", { signal }),
  activity: (kind: ActivityKind, offset = 0, signal?: AbortSignal) => {
    const parameters = new URLSearchParams({ kind, offset: String(offset), limit: "50" });
    return request<ActivityPage>(`/api/v1/events?${parameters}`, { signal });
  },
  connections: (signal?: AbortSignal) =>
    request<{ connections: Connection[] }>("/api/v1/connections", { signal }),
  createConnection: (input: { kind: ProviderKind; name: string; base_url: string; token: string; storage_group?: string; sync_direction?: SyncDirection }) =>
    request<Connection>("/api/v1/connections", { method: "POST", body: JSON.stringify(input) }),
  updateConnection: (id: string, input: { name: string; base_url: string; token: string; storage_group: string }) =>
    request<Connection>(`/api/v1/connections/${encodeURIComponent(id)}`, { method: "PUT", body: JSON.stringify(input) }),
  updateLibrary: (connectionID: string, libraryID: string, enabled: boolean) =>
    request<Connection>(`/api/v1/connections/${encodeURIComponent(connectionID)}/libraries/${encodeURIComponent(libraryID)}`, {
      method: "PUT",
      body: JSON.stringify({ enabled }),
    }),
  refreshConnection: (id: string) =>
    request<Connection>(`/api/v1/connections/${encodeURIComponent(id)}/refresh`, { method: "POST" }),
  provisionAccountCredential: (id: string, pin: string) =>
    request<RemoteAccount>(`/api/v1/remote-accounts/${encodeURIComponent(id)}/credential`, {
      method: "POST",
      body: JSON.stringify({ pin }),
    }),
  setServerSyncDirection: (id: string, direction: SyncDirection) =>
    request<Connection>(`/api/v1/connections/${encodeURIComponent(id)}/sync-direction`, {
      method: "PUT",
      body: JSON.stringify({ sync_direction: direction }),
    }),
  setAccountSyncDirection: (id: string, direction: SyncDirection | null) =>
    request<RemoteAccount>(`/api/v1/remote-accounts/${encodeURIComponent(id)}/sync-direction`, {
      method: "PUT",
      body: JSON.stringify({ sync_direction: direction }),
    }),
  deleteConnection: (id: string) =>
    request<void>(`/api/v1/connections/${encodeURIComponent(id)}`, { method: "DELETE" }),
  people: (signal?: AbortSignal) => request<{ people: Person[] }>("/api/v1/people", { signal }),
  createPerson: (name: string) =>
    request<Person>("/api/v1/people", { method: "POST", body: JSON.stringify({ name }) }),
  deletePerson: (id: string) => request<void>(`/api/v1/people/${encodeURIComponent(id)}`, { method: "DELETE" }),
  availableAccounts: (signal?: AbortSignal) =>
    request<{ accounts: RemoteAccount[] }>("/api/v1/remote-accounts", { signal }),
  accountLinkSuggestions: (includeDismissed = false, signal?: AbortSignal) =>
    request<{ suggestions: AccountLinkSuggestion[] }>(`/api/v1/account-link-suggestions?include_dismissed=${includeDismissed}`, { signal }),
  approveAccountLinkSuggestion: (fingerprint: string, name: string) =>
    request<Person>(`/api/v1/account-link-suggestions/${encodeURIComponent(fingerprint)}/approve`, {
      method: "POST", body: JSON.stringify({ name }),
    }),
  setAccountLinkSuggestionDismissed: (fingerprint: string, dismissed: boolean) =>
    request<void>(`/api/v1/account-link-suggestions/${encodeURIComponent(fingerprint)}/dismissal`, {
      method: "PUT", body: JSON.stringify({ dismissed }),
    }),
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
  inventory: (view: InventoryPageView, mediaType: InventoryMediaType, query = "", offset = 0, signal?: AbortSignal) => {
    const parameters = new URLSearchParams({ view, offset: String(offset), limit: "50", include_summary: "false" });
    if (mediaType !== "all") parameters.set("media_type", mediaType);
    if (query) parameters.set("q", query);
    return request<InventoryView>(`/api/v1/inventory?${parameters}`, { signal });
  },
  inventorySummary: (mediaType: InventoryMediaType, signal?: AbortSignal) => {
    const parameters = new URLSearchParams();
    if (mediaType !== "all") parameters.set("media_type", mediaType);
    return request<InventorySummaryView>(`/api/v1/inventory/summary?${parameters}`, { signal });
  },
  scanInventory: () => request<InventoryScanStatus>("/api/v1/inventory/scan", { method: "POST" }),
  setMatchDismissed: (id: string, dismissed: boolean) =>
    request<void>(`/api/v1/match-candidates/${encodeURIComponent(id)}/${dismissed ? "dismiss" : "restore"}`, { method: "POST" }),
  approveMatchCandidate: (id: string) =>
    request<void>(`/api/v1/match-candidates/${encodeURIComponent(id)}/approve`, { method: "POST" }),
  syncView: (signal?: AbortSignal) => request<SyncView>("/api/v1/sync", { signal }),
  syncPlan: (planID: string) =>
    request<SyncPlan>(`/api/v1/sync-plans/${encodeURIComponent(planID)}`),
  syncPlanMutations: (planID: string, offset = 0, signal?: AbortSignal) => {
    const parameters = new URLSearchParams({ limit: "50", offset: String(offset) });
    return request<SyncMutationPage>(`/api/v1/sync-plans/${encodeURIComponent(planID)}/mutations?${parameters}`, { signal });
  },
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
  updateNotificationSettings: (settings: NotificationSettingsInput) =>
    request<NotificationSettings>("/api/v1/automation/notifications", {
      method: "PUT",
      body: JSON.stringify(settings),
    }),
  ensureWebhook: (connectionID: string, rotate = false) =>
    request<Webhook>(`/api/v1/connections/${encodeURIComponent(connectionID)}/webhook`, {
      method: "POST",
      body: JSON.stringify({ rotate }),
    }),
};
