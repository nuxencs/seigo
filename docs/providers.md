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

Create a separate URL for every server in its server dialog. Treat the full URL as a secret. Playback payloads that identify a known account and item use a targeted state read. Queued events for different known items stay in one targeted batch. Library events, incomplete payloads, and failed item lookups use a full scan. The check details in Activity and the logs identify the fallback reason.

Playback events for a known account are ignored when that account is unlinked, its Person has fewer than two linked accounts, or initial sync is incomplete. These events do not start checks or create activity. Plex identifies the account by its display name. Jellyfin and Emby can provide the account ID. Events with missing, unknown, or ambiguous account identity keep the full-scan fallback so updates are not silently lost. Library events still request a scan.

Seigo batches routine playback start, resume, and progress events for each account and item. The first event waits up to one minute. Repeated arrivals adjust the window to twice their average interval, between 30 seconds and two minutes from the first event. Pause, stop, watched, and manual watch-state changes process immediately and flush pending progress for that item. Each refresh reads the provider's current state, not an earlier webhook position.

Plex provides play, resume, pause, stop, and watched events. It does not document a periodic progress webhook. Jellyfin's Webhook plugin can send frequent `PlaybackProgress` and `UserDataSaved` events. Keep stop notifications enabled. Polling still recovers state when a client disconnects without a final event.

Plex sends the required account and item fields in its standard multipart webhook payload. For Jellyfin or Emby, use this JSON body in the webhook template:

```json
{"NotificationType":"{{NotificationType}}","SaveReason":"{{SaveReason}}","UserId":"{{UserId}}","ItemId":"{{ItemId}}","ItemType":"{{ItemType}}"}
```

Enable playback notifications for the users that seigo maps. Include `SaveReason` so Seigo can batch progress saves while processing manual watch-state changes immediately. Existing templates without that field still work, but all `UserDataSaved` events process immediately. Scheduled polling and full reconciliation remain the recovery path.

Rotating a URL invalidates the previous URL immediately. Replace it in the provider before relying on the webhook. Polling and scheduled full scans remain active during the change.

## Library scope

Use the server management dialog to include or exclude supported libraries. Excluding a library removes its media from matching and sync. Run a scan after you include a library so `seigo` can discover its media again.
