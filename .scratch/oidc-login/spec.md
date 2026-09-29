# OIDC login

Status: ready-for-agent
Category: enhancement
Implementation: complete (2026-09-29)

## Goal

Add OIDC login for Seigo's single Administrator. Verify browser login locally
with Tailscale TSIDP and support other prominent OIDC providers.

## Confirmed decisions

- Keep one Administrator with full access. People and remote accounts do not
  receive application logins.
- Configure one OIDC provider per installation.
- Bind one external identity by issuer and subject. Provider authentication
  alone does not grant access. See
  [ADR 0004](../../docs/adr/0004-bind-oidc-to-the-single-administrator.md).
- Keep password login enabled by default. Allow the Administrator to disable it.
- Provide recovery through the server command line when password login is
  disabled.
- Support configuration in Settings and through environment variables, so a
  deployment can define OIDC settings before its first start.
- Use one complete configuration source at a time. When environment variables
  configure OIDC, they control the complete OIDC configuration and its Settings
  controls are read-only. Do not combine individual variables with saved fields.
- Support first-run OIDC-only setup without creating a local password when
  deployment variables explicitly disable password login and specify the
  Administrator's exact subject ID. Otherwise, keep local first-run setup and
  link OIDC afterward.
- Support TSIDP, Authentik, Authelia, and Keycloak in the first version. Google
  and Microsoft Entra are not required compatibility targets for this version.
- Use independent Seigo sessions with the existing configurable lifetime.
  Removing access at the provider blocks later logins but does not end existing
  Seigo sessions before expiry. Recovery or replacement of the linked identity
  revokes existing sessions.
- Sign out of Seigo only. The provider session remains active, so the next OIDC
  login can complete without another provider prompt.
- In Settings, the signed-in Administrator completes an OIDC login to bind the
  returned identity. Keep the active configuration until a proposed replacement
  login succeeds. Then replace the binding and revoke the old sessions.
- Allow Settings to disable password login only from a session created by a
  successful OIDC login. Disabling password login revokes password sessions.
  Explicit environment-managed OIDC-only setup is a separate first-run path.
- Command-line recovery creates or resets the local password and revokes all
  sessions. It enables password login for UI-managed settings. For
  environment-managed settings, the deployment must also explicitly change its
  variables to enable password login. Recovery does not override the environment.
- Always show an explicit OIDC sign-in button, including in OIDC-only mode.
  Do not automatically redirect after Seigo sign-out.
- Require successful live browser login tests with TSIDP, Authentik, Authelia,
  and Keycloak. Test TSIDP locally and the other providers in isolated test
  deployments.
- Removing all OIDC environment configuration restores the saved UI
  configuration. Explain this behavior in Settings. Revoke sessions when the
  effective identity or login policy changes. If no usable login method remains,
  require recovery. Incomplete environment configuration produces an error
  instead of falling back.

## Implementation requirements

The user confirmed these requirements before implementation.

### Protocol and session handling

- Use server-side authorization code flow with PKCE S256, discovery, and a
  maintained OIDC verifier. Preserve issuer paths and discover provider endpoints.
- Bind each short-lived, single-use login transaction to its initiating browser.
  Validate state, nonce, token signature, issuer, audience, expiry, and subject.
  Bind identity-linking transactions to the initiating administrator session too.
- Use the existing opaque Seigo sessions after authentication. Keep provider
  tokens and client secrets out of browser storage and logs. Do not request
  offline access or retain refresh tokens for login.
- Use issuer and subject for access decisions. Treat email, display name, and
  preferred username as optional display data. Do not require group claims or
  a verified-email claim.
- Use an explicit public application URL for callback construction. Display the
  exact callback URL in Settings. Require HTTPS outside loopback development;
  keep TLS certificate verification enabled.
- Handle the cross-site callback without weakening protection of authenticated
  application requests. Reject callback replay, invalid transactions, and
  redirects to unapproved destinations.

### Configuration and failures

- Encrypt saved client secrets with Seigo's existing credential storage.
  Show the active configuration source in Settings and never return a saved
  client secret to the browser.
- Keep local-only installations working without OIDC configuration. Do not change
  existing administrator credentials during upgrade.
- Prevent public local-account setup from taking over an installation configured
  for OIDC-only first run. Only the configured identity can gain access.
- Keep Seigo and synchronization running during a provider outage. Existing
  sessions remain valid under the agreed policy. New OIDC logins show a retryable
  error. An outage never enables another login method automatically.
- Treat invalid deployment configuration as an error. Do not fall back to saved
  settings when environment configuration is present but incomplete.
- Provide actionable errors for canceled login, denied identity, expired login
  transaction, failed discovery, and failed token exchange. Keep secrets out of
  those errors.

### Local TSIDP test setup

- Use the pinned TSIDP v0.0.15 image with persistent test state and a separate
  tailnet node. Keep Funnel and local-tailscaled mode disabled.
- Run the built Seigo application on the host at a consistent loopback origin.
  Register that exact callback with a confidential TSIDP client. Use the
  tailnet HTTPS issuer for discovery and token exchange.
- Complete tailnet enrollment and the required TSIDP administration grant before
  client registration. Keep credentials outside tracked files and chat.
- Record exact tested provider versions and configurations. No live provider
  verification has occurred during this design interview.

### Acceptance criteria

- Live browser login succeeds with each of the four named providers.
- A different subject or issuer cannot become the Administrator. A changed
  email or display name does not change the bound identity.
- Local-only upgrade, UI setup, environment setup, and OIDC-only first run work.
- Failed linking or replacement preserves the active configuration. Successful
  replacement revokes old sessions.
- Password disablement, sign-out, expiry, and command-line recovery enforce the
  agreed session rules.
- Automated tests cover invalid state, nonce, issuer, audience, signature,
  expired tokens, transaction replay, provider errors, and configuration
  precedence. Storage changes pass SQLite and PostgreSQL verification.
- Inspect setup, sign-in, Settings, and error states in the browser, including
  narrow screens, keyboard use, and both themes.
- Update configuration, setup, recovery, and provider test instructions.

## Verified constraints

- Seigo currently requires a local password during first-run setup and has no
  password recovery command.
- TSIDP v0.0.15 supports discovery, authorization code flow, PKCE S256, and
  confidential clients. It accepts an exact registered HTTP loopback callback
  for local browser tests.
- Normal TSIDP mode runs a separate tailnet node. Local testing still uses real
  Tailscale identity and a tailnet HTTPS issuer.
- TSIDP does not provide a provider logout endpoint. Email can be synthetic;
  it is not a suitable administrator identity key.

Sources:

- [TSIDP setup](https://tailscale.com/docs/features/tsidp)
- [TSIDP v0.0.15 discovery metadata](https://github.com/tailscale/tsidp/blob/v0.0.15/server/oauth-metadata.go)
- [TSIDP callback registration](https://github.com/tailscale/tsidp/blob/v0.0.15/server/ui.go)
- [TSIDP authorization](https://github.com/tailscale/tsidp/blob/v0.0.15/server/authorize.go)
- [TSIDP startup](https://github.com/tailscale/tsidp/blob/v0.0.15/tsidp-server.go)

## Design status

The user confirmed the complete design. Implementation uses the public
authentication HTTP API, configuration loader, and storage API as the test
boundaries for the agreed protocol, precedence, and database acceptance tests.
Review the implementation against its starting commit before the local commit.

## Comments

2026-09-29: Implemented and verified. Live browser login passed with all four
providers. SQLite and PostgreSQL tests, the full local gate, targeted race tests,
and recovery passed. Review findings were fixed before the local commit. See
[verification](verification.md) for versions, results, and review details.
