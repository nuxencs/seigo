# First setup

## 1. Start seigo

Use the Docker image or a release binary. Open the configured HTTP address. When a reverse proxy terminates HTTPS, set `SEIGO_COOKIE_SECURE=true`.

## 2. Create the Operator

Create the only local administrator account. Use a unique password. `seigo` does not support self-registration or viewer accounts.

## 3. Connect media servers

Add each Plex, Jellyfin, or Emby server from Connections. Use an administrator token or API key so `seigo` can discover users, libraries, playback state, and active sessions.

Plex Home users can require a four-digit PIN. Enter the PIN beside that discovered account. `seigo` exchanges it with Plex for a server-specific account token. It does not store the PIN.

## 4. Map Persons

Create one Person for each human whose state must synchronize. Map that Person's existing remote accounts. A remote account can belong to only one Person.

## 5. Review matching

Run the inventory scan from Matches. Exact provider IDs and exact episode identities match automatically. Title and year only create suggestions. Resolve conflicts before synchronization.

## 6. Preview the baseline

Open Sync. Select the Person and the account whose current state must seed the other mapped accounts. Review every proposed write. Apply the frozen plan only when it is correct.

The baseline is used once. After initialization, no server remains authoritative. The newest explicit action wins.

## 7. Enable automation

Open Settings. Keep the default 5-minute poll and 24-hour reconciliation unless the server size requires another cadence. Create a webhook URL for each Connection and add it to that media server's webhook configuration.

A working V1 setup is complete when Continuity shows the Person lane as active, Sync has an applied baseline plan, and Settings shows successful runs.
