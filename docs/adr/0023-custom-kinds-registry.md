# Hyfae custom event kinds — the registry

One indexed answer to "which event kinds are Hyfae's own?" The reuse-NIP-by-default policy (ADR 0011) still holds — a kind lands here only when no existing NIP covers it. Every custom kind Hyfae publishes today is **non-replaceable** for the same reason: one signed event is one fact (a revision, a rating, a trust-share), and Nostr's parameterized-replaceable space would conflate successive facts under one address. The `88xx` block is deliberately outside every reserved NIP range.

| Kind  | Module              | Constant          | What one event is                                                                 |
| ----- | ------------------- | ----------------- | --------------------------------------------------------------------------------- |
| 8801  | `pkg/v3/rating`     | `KindRating`      | One user's quality/agreement judgement of one note.                               |
| 8802  | `pkg/v3/rating`     | `KindDispute`     | One user's disagreement with another user's rating.                               |
| 8803  | `pkg/v3/rating`     | `KindTrustShare`  | One trust-share payload, only ever seen gift-wrapped; unique only within sealed messages. |
| 8818  | `pkg/v3/wiki`       | `KindRevision`    | One immutable revision of a wiki article (ADR 0016).                              |
| 8819  | `pkg/v3/wiki`       | `KindMergeRequest`| One merge proposal against a target article (ADR 0016).                           |

Reused-but-loaded kinds that belong on the same map even though a NIP owns them: `kind:30002` (ticket 10's topic→relay signaling, per ADR 0013) and `kind:1985` (NIP-32 — wiki endorsements under the `wiki-endorse` namespace, and ticket 14's three-namespace flag scheme per ADR 0022 as amended by the tracker-reconciliation review).

Future custom kinds: add a row here, don't write a new ADR per module. A kind graduates off this table only if a NIP absorbs it, at which point the module's constant points at the NIP and the row moves to the reused-but-loaded list.
