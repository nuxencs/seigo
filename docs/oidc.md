# Administrator login with OpenID Connect

Seigo can use one OpenID Connect (OIDC) provider to sign in to its single
administrator account. Only one identity can sign in. Seigo identifies it by the
provider's issuer URL and subject (`sub`), not its email address or display name.
People and media-server accounts do not receive application logins.

You can configure OIDC in **Settings > Administrator login**, or define the complete
configuration with environment variables before starting Seigo.

## Connect a provider in Settings

1. Create the local administrator and sign in with its password.
2. In your identity provider, create a confidential OIDC client. Enable the
   authorization code flow and PKCE with `S256`. Allow the `openid`, `profile`,
   and `email` scopes. Use client secret authentication at the token endpoint.
3. In **Settings > Administrator login**, enter the provider name, issuer URL,
   client ID, and client secret. For **Seigo URL**, enter the browser origin of
   this installation, such as `https://seigo.example.com`. Do not include a path.
4. Copy the displayed **Callback URL** to the client's allowed redirect URLs.
   The exact path is `/api/v1/oidc/callback`. Avoid wildcard redirect URLs.
5. Select **Connect identity provider**. Sign in to the provider as the identity
   that must own the Seigo administrator.
6. Check that Settings shows **OIDC login is connected** and the expected
   **Linked administrator subject**. Seigo ends previous sessions and gives this
   browser a new OIDC session.

A failed or canceled connection leaves the current login settings active. To
replace a provider or identity, change the fields and select **Verify and replace
connection**. The replacement takes effect only after successful provider login.
A blank client secret keeps the saved secret only when the issuer and client ID
are unchanged. Saved secrets are encrypted with Seigo's credential key and are
never returned to the browser.

Use HTTPS for both Seigo and the issuer. HTTP is accepted only for `localhost` or
loopback IP addresses during development. TLS certificate verification remains
enabled. Both the Seigo server and the browser must reach the issuer.

## Choose whether to keep password login

Password login stays enabled by default. To disable it, first sign in through the
connected provider. Then turn off **Allow password login** in Settings. This ends
all password sessions. OIDC sessions remain valid.

You can enable password login again if a local password exists. If the installation
started without one, use [server recovery](#recover-administrator-access) to create
it. Environment-managed installations change the login policy through variables.

## Configure the complete installation through variables

The presence of any variable below selects environment configuration. Supply all
required values. Seigo does not combine them with saved fields. Empty or incomplete
configuration stops startup with an error.

| Variable | Required | Value or default |
| --- | --- | --- |
| `SEIGO_OIDC_ISSUER_URL` | Yes | Exact discovery issuer, including its path and trailing slash if present |
| `SEIGO_OIDC_CLIENT_ID` | Yes | Confidential client ID |
| `SEIGO_OIDC_CLIENT_SECRET` or `SEIGO_OIDC_CLIENT_SECRET_FILE` | Yes | Client secret, or the path of a file that contains it |
| `SEIGO_OIDC_SUBJECT` | Yes | Exact administrator `sub` claim |
| `SEIGO_OIDC_PUBLIC_URL` | Yes | Seigo's browser origin, without a path |
| `SEIGO_OIDC_NAME` | No | Sign-in button label; defaults to `OpenID Connect`, at most 80 characters |
| `SEIGO_PASSWORD_LOGIN_ENABLED` | No | `true` by default; set `false` for OIDC-only login |

For an installation with no local password, use this complete configuration:

```sh
export SEIGO_OIDC_ISSUER_URL='https://identity.example.com'
export SEIGO_OIDC_CLIENT_ID='seigo'
export SEIGO_OIDC_CLIENT_SECRET='<client-secret>'
export SEIGO_OIDC_SUBJECT='<exact-administrator-subject>'
export SEIGO_OIDC_PUBLIC_URL='https://seigo.example.com'
export SEIGO_OIDC_NAME='Identity provider'
export SEIGO_PASSWORD_LOGIN_ENABLED=false
./seigo
```

Replace the angle-bracket placeholders. Register
`https://seigo.example.com/api/v1/oidc/callback` with the provider before starting.
Keep secrets in your deployment's protected environment or secret injection
mechanism, outside version control.

To keep the client secret out of the environment, set
`SEIGO_OIDC_CLIENT_SECRET_FILE` to the path of a file that contains only the
secret, such as a Docker Compose secret at `/run/secrets/seigo-oidc-client-secret`.
Seigo removes a trailing line break. Set the variable or its `_FILE` form, not both.
A missing or empty file stops startup with an error.

```yaml
services:
  seigo:
    environment:
      SEIGO_OIDC_CLIENT_SECRET_FILE: /run/secrets/seigo-oidc-client-secret
    secrets:
      - seigo-oidc-client-secret
secrets:
  seigo-oidc-client-secret:
    file: ./secrets/seigo-oidc-client-secret
```

Explicit OIDC-only setup creates the administrator without a password. Public
local-account setup cannot claim that installation. With password login enabled,
a fresh installation retains the local first-run setup. To enable password login
later on an OIDC-only installation, first create a password with server recovery.

Settings shows the environment configuration as read-only. Removing **all
`SEIGO_OIDC_*` variables and `SEIGO_PASSWORD_LOGIN_ENABLED`** restores the last saved UI
configuration. An identity or login-policy change ends existing sessions. If the
restored settings have no usable login method, startup requires recovery.

## Provider configuration

Live browser login was verified with these versions on 2026-09-29. Other standard
OIDC providers can work, but Google and Microsoft Entra have not been verified.

| Provider | Tested version | Client configuration |
| --- | --- | --- |
| Tailscale TSIDP | `v0.0.15` | Confidential client, exact loopback callback, tailnet HTTPS issuer |
| Authentik | `2026.8.3` | Confidential OAuth2/OIDC provider, authorization code grant, signing key, `openid`/`profile`/`email` scope mappings, per-provider issuer |
| Authelia | `4.39.28` | Confidential client, `authorization_code`, `S256` required, `client_secret_basic`, HTTPS issuer |
| Keycloak | `26.7.4` | OpenID Connect client, client authentication on, Standard flow on, PKCE `S256` |

For Authentik, use the issuer shown in discovery, normally
`https://identity.example.com/application/o/seigo/`. Select the **per-provider**
issuer mode. A global issuer with a different discovery location is not supported.
For Keycloak, include the realm path, such as
`https://identity.example.com/realms/home`.

For Authelia, store a hashed client secret in Authelia and enter its original
plaintext value in Seigo. Configure the authorization policy appropriate for your
installation. The compatibility test used `one_factor` with a disposable user.
Seigo does not require group or verified-email claims.

Provider references: [TSIDP](https://tailscale.com/docs/features/tsidp),
[Authentik OAuth2/OIDC](https://docs.goauthentik.io/add-secure-apps/providers/oauth2/),
[Authelia clients](https://www.authelia.com/configuration/identity-providers/openid-connect/clients/),
and [Keycloak OIDC clients](https://www.keycloak.org/docs/latest/server_admin/#_oidc_clients).

### Test TSIDP locally

Use a separate test node and persistent state. Connect the host browser to your
tailnet through an untagged, user-owned Tailscale device.

1. Start the pinned image:

   ```sh
   docker run -d --name seigo-oidc-tsidp \
     -e TAILSCALE_USE_WIP_CODE=1 \
     -e TS_HOSTNAME=seigo-oidc-test \
     -e TS_STATE_DIR=/data \
     -v seigo-oidc-tsidp-state:/data \
     ghcr.io/tailscale/tsidp:v0.0.15
   docker logs seigo-oidc-tsidp
   ```

2. Open the enrollment URL from the log and enroll the node. Note its HTTPS
   issuer URL and tailnet IP. Keep Funnel and local-tailscaled mode disabled.
3. Give only your administrator access to this node's admin UI. Add an application
   grant to your existing Tailscale policy, using your own account and test-node
   IP in place of these placeholders:

   ```json
   {
     "src": ["<administrator-login>"],
     "dst": ["<test-node-tailnet-ip>"],
     "app": {"tailscale.com/cap/tsidp": [{"allow_admin_ui": true}]}
   }
   ```

   Your network policy must also allow this device to reach the node on TCP 443.
   Dynamic client registration and STS permissions are not needed.
4. Run a built Seigo binary on a fixed loopback origin with separate test data:

   ```sh
   mkdir -p /tmp/seigo-oidc-test
   SEIGO_ADDR=127.0.0.1:17346 \
   SEIGO_DATABASE_URL=sqlite:///tmp/seigo-oidc-test/seigo.db \
   SEIGO_SECRET_KEY_FILE=/tmp/seigo-oidc-test/seigo.key \
   ./seigo
   ```

5. Open the TSIDP issuer URL. Create a client with the exact callback
   `http://127.0.0.1:17346/api/v1/oidc/callback`. Save its generated secret.
6. Open `http://127.0.0.1:17346` and follow the Settings procedure above. TSIDP
   uses your Tailscale identity and can return without a password prompt.
7. Confirm the linked subject, sign out, then use **Sign in with TSIDP** to return.
   The tested TSIDP version uses a subject such as `userid:12345`. For environment
   setup, copy the full verified subject. Do not use the numeric ID alone.

When testing ends, stop both test applications. Remove the temporary grant and
expire or remove the test node through the Tailscale console. Keep or dispose of
the test state according to whether you intend to reuse its client registration.

## Sessions, sign-out, and failures

Seigo creates its own session after provider login. The default lifetime is seven
days, controlled by `SEIGO_SESSION_TTL`. Provider access removal blocks subsequent
logins; existing Seigo sessions last until expiry. Identity replacement and server
recovery end existing sessions.

**Sign out** ends only the Seigo session. The provider session stays active, so the
next sign-in can be immediate. Seigo always waits for a sign-in button click.
It does not retain provider refresh tokens or perform provider logout.

When both login methods are enabled, the password form appears first. The OIDC
button appears below the **Or continue with** divider, with the OpenID icon.

A provider outage does not stop synchronization or existing Seigo sessions. It
also does not enable password login automatically. Retry a failed sign-in when
the provider is available, or use your configured password or server recovery.

A sign-in request expires after ten minutes and can be used only once. Restarting
Seigo or changing login settings invalidates pending requests. If login expires,
start again in the same browser. For a denied identity, use the exact linked
account. For a rejected provider request, check the client grant, scopes, secret,
and exact callback URL.

## Recover administrator access

Recovery changes the local administrator password and ends **all** Seigo sessions.
It retains the username and OIDC binding. Stop Seigo first, and run recovery with
the same database configuration as the stopped server:

```sh
./seigo auth recover
```

The terminal prompts for a password without echo and asks you to confirm it. For
automation, provide one password line on standard input. Do not put a password in
command arguments. For example, redirect a protected password file:

```sh
./seigo auth recover < /path/to/protected-password-file
```

For UI-managed settings, recovery enables password login. For environment-managed
settings, keep the complete OIDC configuration and explicitly set
`SEIGO_PASSWORD_LOGIN_ENABLED=true` before restarting. Recovery does not override
that variable. If your environment configuration is invalid, correct it first or
remove all `SEIGO_OIDC_*` variables and `SEIGO_PASSWORD_LOGIN_ENABLED` before
recovery and restart.

For Docker, stop the main container and use a one-off container with the same
image, volume, database variables, and login variables. For example, with the
release image and default SQLite storage:

```sh
docker stop seigo
docker run --rm -it -v seigo-data:/data ghcr.io/nuxencs/seigo:latest auth recover
docker start seigo
```

If the original container uses OIDC environment variables, pass the same variables
to recovery. Recreate the main container with password login enabled before you
start it. Confirm recovery by signing in with the username printed by the command
and the new password.
