# First setup

## 1. Start seigo

Use the Docker image or a release binary. Open the configured HTTP address. When a reverse proxy terminates HTTPS, set `SEIGO_COOKIE_SECURE=true`.

## 2. Create the administrator

Create the only local administrator account. Use a unique password. `seigo` does not support self-registration or viewer accounts.

## 3. Connect media servers

Add each Plex, Jellyfin, or Emby server from Servers. Use an administrator token or API key so `seigo` can discover users, libraries, playback state, and active sessions.

Choose the sync direction before you select **Test and add**. **Send only** supplies watch state but never receives sync writes. **Send and receive**, the initial choice, supplies and receives watch state. The server list shows each server's default direction and the number of account overrides, if any.

Open the server management dialog to select the libraries that must take part in matching and sync. Excluded libraries are not scanned.

Plex Home users can require a four-digit PIN. Enter or change the PIN beside that discovered account in the server management dialog. `seigo` exchanges it with Plex for a server-specific account token. It does not store the PIN.

## 4. Map People

Create one Person for each human whose state must synchronize. In that Person's table row, select **Link account**. Search by account or server name, then select an account from the server group. Each linked account appears in a compact label. Its unlink control removes only the local link. A remote account can belong to only one Person, and a Person can have only one account from each server.

Suggested accounts appear in dashed pills beside existing links. Select the check mark inside a pill to accept its suggested accounts. For a proposed new Person, first review or edit the name. The check mark creates that Person and links the accounts in the pill. The × control hides the suggestion. Use **Show hidden** and the restore icon to bring it back. Suggestions remain unlinked until approved.

Change the server default under **Sync direction** in the server management dialog. Existing and new accounts follow that default unless you set an override.

Expand **Accounts and overrides** to change one account or manage a Plex Home PIN. Select **Send only** or **Send and receive** to set an override. Select **Server default** to remove it. Changing the server default updates all accounts that follow it and preserves explicit overrides. These settings remain after a server refresh. The People table shows an up-right arrow for **Send only** and opposing up-right and down-left arrows for **Send and receive**. Hover over an icon to read its direction.

A Person can have several **Send only** accounts. All linked accounts can supply playback changes, and only **Send and receive** accounts receive writes. Sync direction does not give an account priority over other sources. If you change a destination to **Send only** after creating a preview, create a new preview. An older plan cannot write to that account and reports its blocked changes as failed.

## 5. Review matching

Select **Scan and match** on the Matches page. You can leave the page while the scan runs. Episodes match by a shared series ID plus season and episode coordinates. A comparable series-ID disagreement requires review. Direct episode IDs remain available for diagnostics but do not create or veto episode matches. If two servers expose the same files at the same full paths, place them in the same Shared storage group in their server dialogs. Exact paths in that group can resolve metadata conflicts. Title and year only create suggestions. Resolve remaining conflicts before synchronization.

## 6. Preview the initial sync

Open Sync. Select the Person and the server account whose current state must seed the other mapped accounts. Select **Preview changes**. The review loads 50 changes at a time. Use the page controls to review the full plan, then apply it only when it is correct. The **Apply changes** action covers every change in the plan, including changes on other pages.

The apply operation does not change an item that is active on its destination server. The plan remains failed and retryable until all provider writes succeed and no destination item is active. A retry skips mutations that already succeeded.

The starting server is used once. After initialization, no server remains authoritative. The newest explicit playback change normally wins. If the latest changes from two accounts disagree within two minutes, Seigo opens a conflict for review. Resolve the conflict on Sync to select the state that receiving accounts must use. Send-only accounts remain unchanged.

## 7. Enable automation

Open Settings. Keep the default 30-minute check and 24-hour full scan unless the server size requires another schedule. Create a webhook URL in each server dialog and add it to that media server's webhook configuration. See [Provider notes](providers.md#webhooks) for the Jellyfin and Emby payload template. This step is optional because polling works without webhooks.

If needed, enable problem notifications and add a generic webhook URL. The default sends an alert after three failed checks and sends a recovery message when synchronization works again.

A working V1 setup is complete when Overview reports that automatic sync is working, Sync has an applied plan, and Settings shows successful checks.
