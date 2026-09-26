# WatchState account linking

Research date: 2026-09-26. Source inspection: WatchState `master`, commit `23a7fb2eff8fe268974f2ac3bd97616d9e4c179c` (2026-09-16), from a local clone. This review inspected first-party documentation and implementation. It did not run a WatchState installation.

## Finding

WatchState uses drag and drop to associate remote accounts with identities. Its **Match & Provision** page has named identity groups and a shared pool of unmatched accounts. Accounts appear as small chips. The administrator moves chips between groups to describe which accounts belong to the same person. This is account linking, not sync direction. The normal identities page is separate and uses summary cards. [Provision page](https://github.com/arabcoders/watchstate/blob/23a7fb2eff8fe268974f2ac3bd97616d9e4c179c/frontend/app/pages/identities/provision.vue#L91-L241), [identity list](https://github.com/arabcoders/watchstate/blob/23a7fb2eff8fe268974f2ac3bd97616d9e4c179c/frontend/app/pages/identities/index.vue#L164-L224).

## Interaction details

- WatchState first attempts to group users by matching names across backends. The administrator can correct the groups when account names differ. [Identity setup guide](https://github.com/arabcoders/watchstate/blob/23a7fb2eff8fe268974f2ac3bd97616d9e4c179c/guides/identities.md#4-access-the-identity-match--provision-tool).
- Each group contains one account per backend. The drop handler rejects a second account from the same backend and displays an error. Moving accounts within the same group or back to the unmatched pool is allowed. [Drop validation](https://github.com/arabcoders/watchstate/blob/23a7fb2eff8fe268974f2ac3bd97616d9e4c179c/frontend/app/pages/identities/provision.vue#L656-L701).
- The groups use a two-column grid on wide screens. Their chips wrap, and empty groups keep a visible drop zone. Each chip includes the backend and username; a different original username is shown too. [Group layout](https://github.com/arabcoders/watchstate/blob/23a7fb2eff8fe268974f2ac3bd97616d9e4c179c/frontend/app/pages/identities/provision.vue#L91-L169), [chip styles](https://github.com/arabcoders/watchstate/blob/23a7fb2eff8fe268974f2ac3bd97616d9e4c179c/frontend/app/pages/identities/provision.vue#L940-L967).
- Deleting a group returns its accounts to the unmatched pool. Drag operations change local arrays. Separate actions save the mapping or provision identities. Saving the mapping alone does not create identities. [Group removal and mapping save](https://github.com/arabcoders/watchstate/blob/23a7fb2eff8fe268974f2ac3bd97616d9e4c179c/frontend/app/pages/identities/provision.vue#L703-L752), [provision request](https://github.com/arabcoders/watchstate/blob/23a7fb2eff8fe268974f2ac3bd97616d9e4c179c/frontend/app/pages/identities/provision.vue#L802-L838).

## Sync permissions

WatchState exposes independent **Import** and **Export** switches. Import reads playback state from that backend. Disabling import retains metadata refresh but excludes watched state and progress. Export sends state updates to that backend. These settings live in each identity's backend configuration. [Settings form](https://github.com/arabcoders/watchstate/blob/23a7fb2eff8fe268974f2ac3bd97616d9e4c179c/frontend/app/components/BackendEditForm.vue#L426-L480), [identity configuration guide](https://github.com/arabcoders/watchstate/blob/23a7fb2eff8fe268974f2ac3bd97616d9e4c179c/guides/identities.md#managing-identity-configurations).

Its strict one-way setup enables import and disables export for the source. It disables import and enables export for destinations. Two-way sync enables both switches on all participating backends. [One-way guide](https://github.com/arabcoders/watchstate/blob/23a7fb2eff8fe268974f2ac3bd97616d9e4c179c/guides/one-way-sync.md), [two-way guide](https://github.com/arabcoders/watchstate/blob/23a7fb2eff8fe268974f2ac3bd97616d9e4c179c/guides/two-way-sync.md).

The Seigo request defines two modes: read only and read and write. A read-only account can supply state and cannot receive writes. A read-and-write account can supply and receive state. This protects a source from writes, but does not make it the only authority: writable accounts can still contribute state. A future strict source mode would need a separate rule to exclude destination observations. This distinction is an inference from the requested contract and WatchState's independent switches.

## Seigo prototype direction

Proposed experiment, not an adopted production design:

1. Compact person rows containing account chips, with one drop slot per missing server. This keeps several people visible together.
2. A searchable unlinked-account tray beside the people. Show server and account name on every chip.
3. Drag an account onto a person to link it, or into the tray to unlink it. Highlight valid destinations before drop. Preserve Seigo's one-account-per-server and one-person-per-account constraints.
4. Provide the same operation through selecting an account and pressing a named link button. Dragging must be optional for touch and keyboard users.
5. Keep all trial links in memory, show the changed state, and retain the existing A/B/C prototypes for comparison.

The compact rows and search address Seigo's density problem. WatchState's large provisioning cards and configuration-generation options are unnecessary for this experiment. The useful pattern is direct account grouping with visible destinations.
