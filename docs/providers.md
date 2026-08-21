# Provider notes

## Plex

- Use a Plex token that can inspect the server, users, libraries, and active sessions.
- Plex Home users can need their four-digit PIN once during setup.
- Shared users with a server access token are ready without a PIN.
- Watch, unwatch, and resume writes are supported.
- `last_played_at` is read from Plex but not written because the state endpoints do not accept that timestamp.
- Active sessions are associated by the Plex account display name. Keep mapped account names distinct.

## Jellyfin

- Use an administrator API key.
- The connection credential reads and writes all discovered user states.
- Watch, unwatch, resume, duration, last-played time, and active-session protection are supported.

## Emby

- Use an administrator API key.
- Emby uses the shared MediaBrowser protocol adapter and the same V1 state contract as Jellyfin.
- Watch, unwatch, resume, duration, last-played time, and active-session protection are supported.

## Webhooks

Create a separate URL for every Connection in Settings. Treat the full URL as a secret. A valid delivery triggers reconciliation, so provider payload format differences cannot bypass the matching and conflict rules.

Rotating a URL invalidates the previous URL immediately. Replace it in the provider before relying on the webhook fast path. Polling and full reconciliation remain active during the change.
