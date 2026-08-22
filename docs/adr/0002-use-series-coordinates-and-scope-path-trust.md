# Use series coordinates and scoped path trust

Seigo matches episodes by a shared series provider ID plus equal season and episode coordinates. A comparable series provider-ID disagreement requires review. Direct episode IDs remain diagnostic metadata and do not generate candidate pairs or veto a match. Exact normalized paths can override provider conflicts only when both connections belong to the same non-empty shared storage group. Manual matches continue to override automatic decisions.

## Consequences

The matcher avoids false conflict candidates when a provider swaps or reuses direct episode IDs across different episode coordinates. A wrong series ID can still block an automatic match. Operators can resolve safe same-file cases by placing servers that expose identical full paths in one shared storage group. An incorrect group can create false positives, so storage trust is explicit and disabled by default. Different mount roots do not match until path mapping has a separate design.
