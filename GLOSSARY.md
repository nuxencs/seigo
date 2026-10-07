# Media synchronization

This context identifies media across servers and keeps each Person's playback state consistent without mixing identity, access, and playback ownership.

## Language

**Administrator**:
The single Seigo account with full control of the installation. The Administrator is separate from People and remote accounts.

**Server item**:
One movie or episode stored in one media-server library. It owns provider identity, media metadata, and match evidence independently of any Person or remote account.
_Avoid_: Server copy, source item, Person inventory

**Account item**:
One remote account's visible state for a server item, including playback progress and the latest scan time.
_Avoid_: Server inventory, Person inventory

**Media group**:
A global set of server items that represent the same movie or episode. One match decision applies to the group for every Person.
_Avoid_: Person media group

**Person**:
A local playback identity that owns at most one linked remote account on each connection. A Person owns synchronization state, not server inventory or media identity.

**Remote account**:
A user account discovered on one media-server connection. A remote account can link to at most one Person.

**Sync direction**:
How a remote account sends and receives playback state. It does not give the account priority over other sources.
_Avoid_: Access mode, read/write access

**Send only**:
A sync direction that supplies playback state but receives no sync writes. Several linked accounts can use this direction.
_Avoid_: Read only, authoritative source

**Send and receive**:
A sync direction that supplies and receives playback state. This is the initial server default.
_Avoid_: Read and write

**Server default**:
The sync direction used by a server's existing and new remote accounts unless an account has an override.

**Account override**:
An explicit sync direction for one remote account that remains in effect when its server default changes. Removing the override makes the account follow the server default again.

**Match decision**:
A global decision that two server items represent the same media. It is independent of account visibility and playback state.

**Shared storage group**:
An operator-declared set of connections that expose the same physical media at comparable full paths. An exact normalized path between connections in the same group is trusted media identity and can override conflicting provider metadata.
_Avoid_: Shared server, global path matching

**Account link suggestion**:
A proposed link between remote accounts on different connections that have the same normalized display name. Approval either creates a named Person or adds unmapped accounts to one existing Person.

**Suggestion dismissal**:
A reversible decision to hide one exact account link suggestion. It does not prevent any account in that suggestion from being linked manually.

**Match dismissal**:
A reversible global decision to keep an exact pair of server items separate. It removes the pair from review and attention counts. The decision survives later scans and changes to match evidence. It also prevents an indirect match through another server item. Restoring the pair reapplies current match evidence.
