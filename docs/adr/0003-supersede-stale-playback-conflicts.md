# Supersede stale playback conflicts

Synchronization writes can return through a webhook or a later inventory scan.
Match these returns against writes after the account's previous observation,
including when that observation was an explicit action. Preserve observation
timestamp precision so a quick rewatch does not match an older write from the
same second. An older explicit action stops competing after a newer observation
or outbound write for that account.

An open conflict can be superseded by forward progress or completion from one
participating account. The other account must have no new competing state. Read
that account from the provider before automatic propagation, since a targeted
webhook can leave its cached state stale. Keep the conflict open for rewinds,
resets, competing advances, active destinations, and failed writes.

A manual resolution selects an account. Read its current provider state and
record a new observation before propagation. Close the conflict only after the
required writes succeed. Retain the original conflict observations for history.
