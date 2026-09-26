# First setup

## 1. Start seigo

Use the Docker image or a release binary. Open the configured HTTP address. When a reverse proxy terminates HTTPS, set `SEIGO_COOKIE_SECURE=true`.

## 2. Create the administrator

Create the only local administrator account. Use a unique password. `seigo` does not support self-registration or viewer accounts.

## 3. Connect media servers

Add each Plex, Jellyfin, or Emby server from Servers. Use an administrator token or API key so `seigo` can discover users, libraries, playback state, and active sessions.

Open the server management dialog to select the libraries that must take part in matching and sync. Excluded libraries are not scanned.

Plex Home users can require a four-digit PIN. Enter or change the PIN beside that discovered account in the server management dialog. `seigo` exchanges it with Plex for a server-specific account token. It does not store the PIN.

## 4. Map People

Create one Person for each human whose state must synchronize. Map that Person's existing remote accounts. A remote account can belong to only one Person.

Set each account to **Read only** or **Read and write** on People or in the server management dialog. All accounts start as **Read and write**. A read-only account supplies watch state but never receives sync writes. The setting remains after a server refresh. Set all linked accounts to **Read and write** for sync in both directions.

Read-only protects an account from writes. Other accounts can still supply later playback changes. This setting does not make one account the exclusive source of state. If you change a destination to read-only after creating a preview, create a new preview. An older plan cannot write to that account and reports its blocked changes as failed.

## 5. Review matching

Select **Scan and match** on the Matches page. You can leave the page while the scan runs. Episodes match by a shared series ID plus season and episode coordinates. A comparable series-ID disagreement requires review. Direct episode IDs remain available for diagnostics but do not create or veto episode matches. If two servers expose the same files at the same full paths, place them in the same Shared storage group in their server dialogs. Exact paths in that group can resolve metadata conflicts. Title and year only create suggestions. Resolve remaining conflicts before synchronization.

## 6. Preview the initial sync

Open Sync. Select the Person and the server account whose current state must seed the other mapped accounts. Select **Preview changes**. The review loads 50 changes at a time. Use the page controls to review the full plan, then apply it only when it is correct. The **Apply changes** action covers every change in the plan, including changes on other pages.

The apply operation does not change an item that is active on its destination server. The plan remains failed and retryable until all provider writes succeed and no destination item is active. A retry skips mutations that already succeeded.

The starting server is used once. After initialization, no server remains authoritative. The newest explicit action wins.

## 7. Enable automation

Open Settings. Keep the default 30-minute check and 24-hour full scan unless the server size requires another schedule. Create a webhook URL in each server dialog and add it to that media server's webhook configuration. See [Provider notes](providers.md#webhooks) for the Jellyfin and Emby payload template. This step is optional because polling works without webhooks.

If needed, enable problem notifications and add a generic webhook URL. The default sends an alert after three failed checks and sends a recovery message when synchronization works again.

A working V1 setup is complete when Overview reports that automatic sync is working, Sync has an applied plan, and Settings shows successful checks.
