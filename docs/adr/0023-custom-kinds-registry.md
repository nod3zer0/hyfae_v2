# Hyfae custom event kinds — the registry

One indexed answer to "which event kinds are Hyfae's own?" The reuse-NIP-by-default policy (ADR 0011) still holds — a kind lands here only when no existing NIP covers it. Three classes, because not every custom kind lives on public relays:

**Public, non-replaceable** — one signed event is one fact (a revision, a rating, a dispute), and Nostr's replaceable space would conflate successive facts under one address. The `88xx` block is deliberately outside every reserved NIP range.

| Kind  | Module          | Constant           | What one event is                                    |
| ----- | --------------- | ------------------ | ---------------------------------------------------- |
| 8801  | `pkg/v3/rating` | `KindRating`       | One user's quality/agreement judgement of one note.  |
| 8802  | `pkg/v3/rating` | `KindDispute`      | One user's tag-repair claim that a tag is irrelevant to a post — not a disagreement with another rating. |
| 8803  | `pkg/v3/rating` | `KindTrustShare`   | One public signed self-vector trust update (ADR 0050); no audience tags or wrapping. |
| 8804 | `pkg/v3/rating` | `KindAlias` | One user's signed declaration that two literal tag spellings name the same community. Immutable attributable history: two `t` tags; lexical pair order is storage normalization, never a preferred spelling. Foreign declarations become viewer suggestions only and never auto-merge. |
| 8805 | `pkg/v3/rating` | `KindAliasWithdrawal` | One original declarer's signed withdrawal of exactly one kind-8804 declaration: `e` names its original event ID and both `t` tags repeat the pair. The declaration remains raw history; different-signer/pair withdrawals are invalid. |
| 8818  | `pkg/v3/wiki`   | `KindRevision`     | One immutable revision of a wiki article (ADR 0016). |
| 8819  | `pkg/v3/wiki`   | `KindMergeRequest` | One merge proposal against a target article (0016).  |
| 8820  | `pkg/v3/wiki`   | `KindEndorsement`  | One user's endorsement of a wiki revision (ticket 19 Group B). |
| 8822  | `pkg/v3/wiki`   | `KindResolution`   | One user's currently honored revision of one article (ADR 0034). |
| 8823  | `community`     | `KindCheckVote`   | One user's vote on whether a fact check belongs to a post (ADR 0034). |
| 8824  | `pkg/v3/wiki`   | `KindMergeResponse` | One signed accept/decline of a merge request (ticket 27). |
| 8825 | `pkg/v3/moderation` | `KindVote` | One published agree/disagree verdict on one flagger's label. Moved from 8805, which now belongs to same-signer tag-alias withdrawals. |

**Sealed-message kinds** — only ever seen gift-wrapped, so they need to be unique only across this node's own rumor kinds (the same reasoning post gives for its own kind); collision with another Hyfae sealed kind is what matters, not with the public space.

| Kind  | Module               | Constant         | What one event is                                     |
| ----- | -------------------- | ---------------- | ----------------------------------------------------- |
| 30117 | —                    | —                | **Retired** (ADR 0050): the friendship protocol is gone. The number is not reused. |
| 8821  | `pkg/v3/modules/dm`  | `Kind`           | One direct message rumor, gift-wrapped (ADR 0025).    |

**Ephemeral coordination kinds** — transient relay coordination and media signaling (ADR 0015/0038): replaceable/ephemeral by design, never stored as content. Direct event transport is retired by ADR 0051.

| Kind  | Package          | Constant                | What one event is                                  |
| ----- | ---------------- | ----------------------- | -------------------------------------------------- |
| 21001 | `pkg/v3/network` | `KindFulfillmentMarker` | Marks a want-list entry as fulfilled.              |
| 21002 | `pkg/v3/network` | `KindRelayCongestion`   | Congestion signal between relay-facing peers.      |
| 21003 | `pkg/v3/network` | `KindHave`              | "For request R I hold these event ids" (NIP-HR phase A response). |
| 21004 | `pkg/v3/network` | `KindFetchRequest`      | "Send me these ids over one of these transports" (NIP-HR phase B request). |
| 21005 | `pkg/v3/network` | `KindFetchReject`       | A transport-only reject naming the transports the responder can serve. |
| 21006 | `pkg/v3/network` | `KindMediaSignal`       | One WebRTC signaling message for one blob transfer, `p`-tagged to its recipients (ADR 0038). |
| 21007 | — | — (was `KindReferral`) | **Retired** (relays-as-trackers 02): relay-list discovery fetches the author's `kind:10002` list verbatim over `kind:30008` instead of taking location hints. Number not reused for media or any other payload. |
| 21008 | — | — (was `KindPeerSignal`) | **Retired** (ADR 0051): direct WebRTC event sessions duplicated relay want-list retrieval. The event-ask payload is retired with it; the number is not reused for media or any other payload. |

**Public, regular replaceable** — NIP-01's 10000-19999 space, where one current event per (kind, author) *is* the wanted semantics: a statement about the author's own infrastructure, superseded rather than accumulated. Numbers are taken above the NIP-assigned 10002-10006 block and clear of Blossom BUD-03's 10063 server list; both rows below were missing until 2026-11-01, when reserving 11003 is what put 11002 next to the constants.

| Kind  | Package          | Constant             | What one event is                                                |
| ----- | ---------------- | -------------------- | ---------------------------------------------------------------- |
| 11002 | `pkg/v3/network` | `KindRelayMigration` | The author retired one of its own relays in favour of another, naming the replacement's addresses — the healer's relay-rotation signal, signed. |
| 11003 | — | — (was `KindPeerCapability`) | **Retired** (ADR 0051): announced willingness to serve direct event sessions over the retired kind 21008. The number is not reused; it is not media-peer discovery. |
| 11004 | `pkg/v3/network` | `KindCapabilities` | The universal capabilities person-document (network-pooling ticket 10): the protocols this node speaks, support flags only per ADR 0046's claim boundary. Successor in spirit to the retired 11003 — wider payload, new number, same plain-replaceable semantics. |
| 11005 | `pkg/v3/modules/moderation` | `KindVouchList` | The author's current vouch set (moderation-standing ticket 05): "these are the people I endorse as trustworthy flaggers" — one JSON array of hex pubkeys per author, each new edition replacing the stored one wholesale. Plain-replaceable: the set is a statement about the author's own endorsements, superseded rather than accumulated. Renumbering `KindPresence` to 11006 freed the number; the renumber is build-incompatible by the no-back-compat directive and every producer/consumer in this tree updated in the same change. |
| 11006 | `pkg/v3/network` | `KindPresence` (was 11005) | The forwarding family's periodic presence emission (notification-forwarding): "I currently hold standing connections to these relays", replaceable, republished on PresenceRepublishCadence and stale after PresenceFreshnessWindow — the freshness anchor the forwarder claims borrow. Consumed as replaceable coordination (readers take the latest edition and age it out), not as an accumulated statement, so it stays in the plain-replaceable table at its new number. |

Reused-but-loaded kinds that belong on the same map even though a NIP owns them: `kind:1` (posts), `kind:6` (reposts), `kind:1111` (comments), `kind:30002` (ticket 10's topic→relay signaling, per ADR 0013), and `kind:1985` (ticket 14's three-namespace flag scheme per ADR 0022 as amended — NIP-32 labels on `ugc`/`annotation`/`appreciation`).

**Public, parameterized replaceable** — NIP-33 kinds whose (kind, pubkey, d-tag) address *is* the one-per-person-replaceable semantics, so the module registers the kind rather than reusing a comment kind:

| Kind  | Module      | Constant           | What one event is                                          |
| ----- | ----------- | ------------------ | ---------------------------------------------------------- |
| 30005 | — | — (was `community.KindCommunityNote`) | **Retired** (ticket 11): community notes are gone, replaced by attachment-only check votes (kind 8823 above). The number is not reused. |
| 30006 | `pkg/v3/network` | `KindWatermark` | One author's per-kind publication counters for one ISO week (relay-robustness 06); the d-tag is the ISO week (`2026-W41`). |
| 30007 | `pkg/v3/post` | `KindContextAttach` | One user's current wiki attachment on one post (ADR 0035); the d-tag is the post id. |
| 30008 | `pkg/v3/network` | `KindWantList` | A backfill discovery want-list (NIP-HR phase A), moved here from the ephemeral range (relays-as-trackers ticket 12) so a late-arriving fulfiller can read it off the relay instead of needing to be online when it first went out; the d-tag is the request's Handle. A closed want (specific `IDs`) retracts itself once satisfied; an open want (`RefEvents`/`RefPubkeys`/`Query`/broad filters) never does — superseded only by the next sweep's updated want. |

Renumbering note: `KindMergeResponse` shipped as 8821 without a row here and silently collided with `dm.Kind` until 2026-10-22, when it moved to 8824 (the row above). That is what "add a row here, don't write a new ADR per module" is for — the collision was invisible precisely because the table was the only place either module's kind was written down. The same invisibility, minus the collision, was how 21003/21004/21005 sat unlisted since ADR 0015/0017 while the code shipped them; their rows landed 2026-10-25 alongside 21006, found only because reserving the new number meant reading the table against the constants. Reading the table against the constants found it again on 2026-11-01, one ticket later than the last time: `KindReferral` (21007) shipped with relays-as-trackers ticket 02 and reached this ADR only when ticket 04 went looking for a free number. Third time is the argument for the rule being mechanical rather than careful.

The same read, the same day, found a fourth: `KindRelayMigration` (11002) had been in `pkg/v3/network/events.go` since the healer shipped with no row anywhere, and would still be there had 11003 not needed a neighbour. No collision came of it — the replaceable range has room and nothing else in this tree takes a number in it — which is exactly why the omission survived: the table's absence costs nothing until the day someone reserves the number next to it.

**Retired** (relays-as-trackers ticket 13): the seeder module's own announcement kinds — `KindSeederAnnouncement` (20094), `KindPeerAddress` (10094) and `KindSeedingReport` (30094), formerly in `pkg/v3/network/p2p/swarm/events.go` — were deleted outright rather than classified. A design review traced all three end to end and found the whole announcement/discovery layer dead in production (no reachable publisher, no reachable subscriber); the swarm's actual Bitswap block-exchange machinery is unaffected and remains live. If swarm-peer-discovery is ever needed again, it needs a fresh protocol review; the historical kind-11003 direct-event pattern is retired by ADR 0051 — numbers not reused.

Future custom kinds: add a row here, don't write a new ADR per module. A kind graduates off this table only if a NIP absorbs it, at which point the module's constant points at the NIP and the row moves to the reused-but-loaded list.
