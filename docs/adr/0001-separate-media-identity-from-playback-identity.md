# Separate media identity from playback identity

Seigo stores media metadata once per server item, stores visibility and playback state per remote account, and keeps synchronization state per Person. Media matching is global because it identifies server items, while playback comparison and propagation remain Person-scoped. This replaces the simpler Person-owned inventory model, which had fewer joins but duplicated metadata, repeated match decisions, and deleted server facts when a Person was removed. The normalized model adds joins and keeps stale account snapshots until their account is scanned or removed, but it gives clearer ownership, reusable match decisions, safer relinking, and lower storage and matching cost.

## Consequences

A manual match applies to every Person because it establishes media identity. Account-specific scans remain necessary because access and playback state can differ. Removing a Person deletes mappings and Person-specific synchronization data, but it does not delete server items or account snapshots. The migration rebuilds global media groups and maps retained playback observations and pending sync mutations to their new canonical IDs.
