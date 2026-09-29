# OIDC implementation verification

Date: 2026-09-29
Review baseline: `d90551ad3a498d58bd498ee948e4617da85ba124`

## Live provider tests

| Provider | Version | Result |
| --- | --- | --- |
| Tailscale TSIDP | v0.0.15 | Passed browser login, environment OIDC-only setup, local sign-out, and explicit sign-in |
| Authentik | 2026.8.3 | Passed browser login and replacement through Settings |
| Authelia | 4.39.28 | Passed browser login, consent, and replacement through Settings |
| Keycloak | 26.7.4 | Passed browser login, replacement, and final rebuilt-application smoke test |

Seigo used a fixed loopback origin and separate SQLite test data. TSIDP ran as
a separate, user-enrolled tailnet node with HTTPS. Authelia used a temporary
Tailscale Serve HTTPS listener. Authentik and Keycloak used loopback HTTP issuers.
TLS verification remained enabled. Other providers used isolated local containers
and synthetic accounts. Client configurations are recorded in [the guide](../../docs/oidc.md).

Browser checks covered local setup, UI and environment configuration, saved
secret masking, identity binding, failed replacement, password disablement,
environment removal, sign-out, and command-line recovery. Recovery restored
password login and retained the OIDC connection. The rebuilt application then
completed another Keycloak connection. Callback feedback appeared once and its
query parameter was removed.

Desktop and mobile screenshots covered both themes, login errors, and keyboard
focus. The independent UI review opened all six captures and returned `ship`.
The generic review and documenter agents substituted for unavailable named roles.
The existing design system remains unchanged; the local surface brief records
the new login surface. Screenshots and detector output remain in the ignored
`.impeccable/review/` directory.

## Automated checks

- `make check` passed with Go 1.27.1 and Bun 1.4.0. PostgreSQL tests were enabled
  against a dedicated PostgreSQL 18 database; SQLite tests also passed.
- Targeted race tests passed for `internal/auth`, `internal/httpapi`, and
  `internal/storage`, with both database backends enabled.
- Frontend lint, type checks, and the production build passed after review fixes.
- `govulncheck ./...` found no affected code. Three module-level advisories had
  no affected imported packages or called symbols.
- Targeted `deadcode -test` and `go fix -diff` produced no findings.

Regression coverage includes issuer, subject, audience, signature, nonce, expiry,
authorized party, browser binding, initiating-session binding, replay, provider
errors and outages, insecure discovery endpoints, configuration precedence,
restart invalidation, OIDC-only setup, password policy, atomic replacement, and
recovery. Shared storage tests run against SQLite and PostgreSQL.

## Standards

The review found one documented violation: connection success used a persistent
inline result, contrary to the shared-toast rule in `DESIGN.md`. Fixed by showing
a toast and consuming callback query parameters once.

One maintenance heuristic identified repeated session insert construction and
unpacked session fields. Fixed by passing `SessionRecord` and sharing SQL
construction between normal insertion and transactional replacement.

## Spec

The review found one partial requirement: environment-removal guidance omitted
`SEIGO_PASSWORD_LOGIN_ENABLED`. Fixed by naming all seven authentication variables
and that flag explicitly. No scope creep or substantive implementation defect
was found by the static review.

Standards: two findings, both resolved. Spec: one finding, resolved.

## Test cleanup

The temporary TSIDP admin grant was removed. The temporary HTTPS listener was
stopped and the previous empty Serve configuration restored. After the preview,
the test applications, containers, volumes, and network were removed. Temporary
test files and binaries were moved to Trash. The TSIDP test node was removed from
the tailnet with user approval. No credentials were added to the repository.

## Sign-in layout follow-up

Password login now appears before the OIDC action, with an **Or continue with**
divider and the OpenID icon. The redundant introduction was removed. The shared
authentication layout stacks at tablet widths to prevent horizontal clipping.

Targeted lint, the OIDC-only frontend test, type checks, and the production build
passed. Browser verification covered password and OIDC login, keyboard order,
desktop, mobile, tablet, and both themes. An independent layout review found no
unresolved material issues. The user approved the rendered result.
