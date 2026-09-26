# Provider notes

## Plex

- Use a Plex token that can inspect the server, users, libraries, and active sessions.
- Plex Home users can need their four-digit PIN once during setup.
- Change a Plex Home PIN from the server management dialog. `seigo` exchanges it for a server-specific token and does not store the PIN.
- Shared users with a server access token are ready without a PIN.
- Watch, unwatch, and resume writes are supported.
- `last_played_at` is read from Plex but not written because the state endpoints do not accept that timestamp.
- Active sessions are associated by the Plex account display name. Keep mapped account names distinct.

## Jellyfin

- Use an administrator API key.
- Jellyfin 12 disables legacy authentication by default. `seigo` sends the key in the supported `Authorization` header. Keep the existing key when you upgrade.
- The connection credential reads and writes all discovered user states.
- Watch, unwatch, resume, duration, last-played time, and active-session protection are supported.

## Emby

- Use an administrator API key.
- Emby uses the shared MediaBrowser protocol adapter and the same V1 state contract as Jellyfin.
- Watch, unwatch, resume, duration, last-played time, and active-session protection are supported.

## Webhooks

Create a separate URL for every server in its server dialog. Treat the full URL as a secret. Playback payloads that identify a known account and item use a targeted state read. This avoids a full catalog scan. Unknown, incomplete, library, and combined events use the full scan path, so provider payload differences cannot bypass matching and conflict rules.

Plex sends the required account and item fields in its standard multipart webhook payload. For Jellyfin or Emby, use this JSON body in the webhook template:

```json
{"NotificationType":"{{NotificationType}}","UserId":"{{UserId}}","ItemId":"{{ItemId}}","ItemType":"{{ItemType}}"}
```

Enable playback notifications for the users that seigo maps. Scheduled polling and full reconciliation remain the correctness fallback.

Rotating a URL invalidates the previous URL immediately. Replace it in the provider before relying on the webhook. Polling and scheduled full scans remain active during the change.

## Library scope

Use the server management dialog to include or exclude supported libraries. Excluding a library removes its media from matching and sync. Run a scan after you include a library so `seigo` can discover its media again.
