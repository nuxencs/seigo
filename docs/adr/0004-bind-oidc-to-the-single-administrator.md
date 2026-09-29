# Bind OIDC to the single administrator

Seigo supports one OIDC provider per installation and binds one external identity
to its sole Administrator by issuer and subject, the stable identity pair defined
by [OpenID Connect](https://openid.net/specs/openid-connect-core-1_0.html#ClaimStability).
Successful provider authentication alone does not grant access, and matching
names or email addresses do not link identities.
This preserves the single-administrator model without depending solely on
provider access policy, at the cost of explicitly managing the identity binding.

## Consequences

OIDC proves identity at login; Seigo owns the subsequent session lifetime.
Removing access at the provider does not end an existing Seigo session before
expiry. Recovery or replacement of the linked identity revokes existing
sessions. Sign-out ends only the current Seigo session.

This extends the local-only authentication assumption in the
[original design intent](../design/intent.md#technical-givens). Password login
remains enabled by default but can be disabled after a successful OIDC login.
Explicit environment configuration can also establish OIDC-only first-run
setup with a specified administrator subject.
