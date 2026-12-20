# Hyfae custom event kinds — the registry

**Effective registry audited 2026-12-15.** This is the inventory of active
Hyfae-specific event kinds and the retired assignments that a reader may meet
in old ADRs, tickets, or run artifacts. The reuse-NIP-by-default policy
(ADR 0011) still holds: custom semantics exist only where an upstream NIP does
not cover the need.

The detailed protocol entry point is [../nips/README.md](../nips/README.md).
“Current” below means implemented by production source, not that every
external relay or client supports the protocol.

## Common wire invariants

- Events are signed Nostr events. Payload `from` values are informational:
  parsers stamp the sender from the authenticated event author, never from
  attacker-controlled JSON.
- **Relays carry every event.** WebRTC carries media blob bytes only
  (ADR 0051). No direct event-delivery session exists.
- Backfill answers target relay provenance (`SeenOn`), not a requester-named
  destination.
- Ephemeral coordination is transient. Replaceable documents supersede prior
  editions; parameterized-replaceable events use a documented `d` coordinate.
- Numeric retirement does not implicitly reserve a number forever: this repo
  permits explicit wire-incompatible reassignment, but it must be recorded.
  Current kind 21008 is the important example.

## Active social and moderation kinds

| Kind | Producer / constant | Current meaning | Specification |
|---:|---|---|---|
| 8801 | `modules/rating.KindRating` | One user's Quality/Agreement judgment of a note; permanent public history | ADR 0008/0009/0039 and the rating module |
| 8802 | `modules/rating.KindDispute` | One tag-repair claim that a tag is irrelevant to a post; not a disagreement with another rating | ADR 0008 and the rating module |
| 8803 | `modules/rating.KindTrustShare` | One public signed trust-evidence slice or complete-refresh chunk | [trust-refresh](../nips/trust-refresh.md) |
| 8804 | `modules/rating.KindAlias` | One permanent declaration that two literal tag spellings name the same community; two `t` tags | This registry and the alias module; acceptance remains viewer-local |
| 8805 | `modules/rating.KindAliasWithdrawal` | Same-signer withdrawal of one kind-8804 declaration, addressed by `e` and repeating both `t` tags | This registry and the alias module; original history is retained |
| 8821 | `modules/dm.Kind` | One Hyfae-specific direct-message rumor, visible only inside NIP-59 gift wrap | ADR 0025 and [limitations](../limitations.md); not full NIP-17 |
| 8825 | `modules/moderation.KindVote` | One published agree/disagree vote on a flagger's label | ADR 0030/0052/0055 |
| 8826 | `modules/moderation.KindModerationProposal` | One public add/remove proposal for a curated list, or a subject response to an existing person report | ADR 0060 |
| 8827 | `modules/moderation.KindModerationDecision` | One curator's public accept/reject decision on a list proposal | ADR 0060 |
| 30012 | `modules/moderation.KindModerationList` | Parameterized-replaceable complete curated-list revision; `d` = list id | ADR 0060 |
| 30013 | `modules/moderation.KindModerationLabelDefinition` | Parameterized-replaceable custom-label meaning, targets, evidence guidance, and recommended local effect; `d` = label value | ADR 0060 |

Kinds 8804 and 8805 are wire history, not a global naming authority. Alias
acceptance, grouping, display spelling, dismissal, and removal are computed
per viewer.

## Active multidevice and circle kinds

| Kind | Producer / constant | Current meaning | Specification |
|---:|---|---|---|
| 21012 | `modules/sync.KindRecord` | Self-addressed protected account-state revision, outbox event, or sibling-apply descriptor inside NIP-59 | ADR 0058 |
| 21013 | `modules/circle.KindRosterRumor` | Member-addressed signed circle roster/history and join-forward epoch key delivery inside NIP-59 | ADR 0058 |
| 21014 | `modules/circle.KindPost` | Signed circle post whose body, tags, and media descriptors are encrypted under the current epoch key; member-delivered and optionally publicly mailboxed as ciphertext | ADR 0058 |
| 21015 | `modules/circle.KindDeliveryRumor` | Member-addressed delivery of the encrypted signed circle post inside NIP-59 | ADR 0058 |
| 21016 | `modules/circle.KindSyncRumor` | Self-addressed circle epoch reconciliation and roster refresh request inside NIP-59 | ADR 0058 |

Every kind above is a rumor or payload distinction inside NIP-59; the ordinary
outer relay event is kind 1059. Kind 21014 is the exception only when a circle
explicitly enables `publicMailbox`, and even then its content is ciphertext.

## Active backfill, reconciliation, and media kinds

| Kind | Producer / constant | Current meaning | Specification |
|---:|---|---|---|
| 30008 | `network.KindWantList` | Parameterized-replaceable discovery want; `d` = request handle | [content-requests](../nips/content-requests.md) |
| 21003 | `network.KindHave` | Additive “for request R I hold these event IDs” answer | [content-requests](../nips/content-requests.md) |
| 21004 | `network.KindFetchRequest` | Request specific original events over acceptable transports | [content-requests](../nips/content-requests.md) |
| 21001 | `network.KindFulfillmentMarker` | Coordinates the fulfillment cap for one fetch handle | [content-requests](../nips/content-requests.md) |
| 21005 | `network.KindFetchReject` | Names transports a responder can serve when none requested are usable | [content-requests](../nips/content-requests.md) |
| 21006 | `network.KindMediaSignal` | One addressed WebRTC blob-signaling message (`who-has`, `have`, `choose`, `offer`, `answer`, `ice`, `end`) | [webrtc-signaling](../nips/webrtc-signaling.md) |
| 21009 | `network.KindReconciliation` | One author-scoped negentropy frame replacing phase-A enumeration for a capable peer | [coordination](../nips/coordination.md) and ADR 0056 |
| 21010 | `network.KindTrustAsk` | Ephemeral `p`-tagged request for an author's complete trust-vector refresh | [trust-refresh](../nips/trust-refresh.md) |

Kinds 21001–21006, 21009, and 21010 are coordination events, not user content.
Reconciliation replaces only discovery enumeration; missing IDs are still
fetched through ordinary phase-B fulfillment.

## Active relay, capability, and notice kinds

| Kind | Producer / constant | Lifetime and meaning | Specification |
|---:|---|---|---|
| 21002 | `network.KindRelayCongestion` | Ephemeral advisory congestion/suggested-relay notice with expiry | [coordination](../nips/coordination.md) |
| 21008 | `network.KindRelayVerdict` | Ephemeral `dead` / `wiped-content` / `wiped-identity` observation; two independent reporters required within the TTL | [coordination](../nips/coordination.md) |
| 11002 | `network.KindRelayMigration` | Replaceable statement that the author moved an inbox/outbox relay | [coordination](../nips/coordination.md) |
| 11004 | `network.KindCapabilities` | Replaceable `v=1` support-flag document (`wantlist-v1`, `negentropy-v1`, `webrtc-media`, `trust-shares`) | [coordination](../nips/coordination.md) and ADR 0046 |
| 11005 | `network.KindVouchList` | Replaceable JSON array of pubkeys the author currently vouches for as flaggers | ADR 0055 and [coordination](../nips/coordination.md) |
| 11006 | `network.KindPresence` | Replaceable list of currently standing relay connections; freshness anchor for forwarding claims | [coordination](../nips/coordination.md) |
| 11007 | `family.KindDeviceList` | Replaceable full family roster signed by the social key; independently signed device proofs and revocation flags | ADR 0057 |
| 21011 | `family.KindDeviceProof` | Device-signed proof of possession embedded in the family roster; not an independent membership claim | ADR 0057 |
| 30002 | `modules/topic.KindSignal` | Parameterized-replaceable topic→relay signal | ADR 0013 and [coordination](../nips/coordination.md) |
| 30006 | `network.KindWatermark` | Parameterized-replaceable per-kind publication counters for one ISO week (`d` = week) | [coordination](../nips/coordination.md) |
| 30009 | `network.KindFollowObserved` | Parameterized-replaceable (`d=follow-observed`) observation summary for followed authors | [coordination](../nips/coordination.md) and ADR 0056 |
| 30010 | `network.KindForwarderClaim` | Parameterized-replaceable author/tag/thread forwarding claim; retracted at the same coordinate when it ends | [coordination](../nips/coordination.md) |
| 30011 | `network.KindPostNotice` | Parameterized-replaceable latest pointer to a subject author's new post; carries no post body | [coordination](../nips/coordination.md) |
| 31007 | `network.KindSubscriptionAck` | Stored parameterized-replaceable acknowledgment of one subscription want; `d` = subject type, ID, subscriber | [coordination](../nips/coordination.md) |

## Important reused standard kinds

These are not claimed as Hyfae inventions. Their standard protocol semantics
are reused, sometimes with Hyfae-specific payload conventions.

| Kind | Upstream protocol | Hyfae use |
|---:|---|---|
| 0 | NIP-01 metadata | Profile metadata |
| 1 | NIP-01 text note | Tagged posts |
| 3 | NIP-02 follow list | Public one-way follow graph |
| 5 | NIP-09 deletion | Deletion/retraction handling where supported; not global guaranteed deletion |
| 6 | NIP-18 repost | Repost of a kind-1 event |
| 1059 | NIP-59 gift wrap | Outer wrapper for Hyfae's kind-8821 DM rumor |
| 1111 | NIP-22 comment | Unified post/comment discussion |
| 1985 | NIP-32 label | Moderation and identity labels using `L`/`l` namespaces and `e`, `p`, `x`, or `r` targets |
| 10002 | NIP-65 relay list | Author inbox/outbox relay discovery |
| 10166 | NIP-66 monitor announcement | Relay-monitoring capability advertisement |
| 30166 | NIP-66 relay discovery | Relay discovery announcement |
| 27235 | Blossom BUD-02 authorization | Blossom mirror upload authorization |

NIP-44 supplies DM/signaling encryption, NIP-77 supplies the negentropy
algorithm used inside custom kind-21009 frames, and NIP-92 supplies media
`imeta` conventions. Their algorithms do not make the surrounding Hyfae event
kinds upstream standards.

## Retired or legacy assignments

Nothing in this section is a current feature claim.

| Kind | Historical meaning | Current status |
|---:|---|---|
| 8818, 8819, 8820, 8822, 8824 | Wiki revisions, merge requests, endorsements, resolutions, merge responses | Retired with wiki product |
| 8823 | Fact-check attachment vote | Retired with fact-check/community product |
| 30005 | Community note | Retired; number not reused |
| 30007 | Wiki context attachment (`post.KindContextAttach` remains in source for legacy fixtures/diagnostics) | No current producer or UI |
| 30117 | Friendship protocol | Retired by ADR 0050; number not reused |
| 21007 | Relay referrals | Retired; stored subscription acks use **31007**, not this number |
| 11003 | Direct-event peer capability | Retired by ADR 0051; number not reused |
| 21008 (old) | Direct WebRTC event signaling | Retired by ADR 0051; **later reassigned** to relay-health verdicts after a separate network-pooling review |
| 20094, 10094, 30094 | Seeder, peer-address, and seeding-report announcements | Retired with native Yggdrasil/libp2p/Bitswap transport |
| 11005 (old presence assignment) | Forwarding presence | Moved to 11006; 11005 now means vouch list under the no-backward-compatibility rule |

The native Yggdrasil/libp2p host and Bitswap exchange are retired. Local
UnixFS/CID chunk storage and multi-source WebRTC transfer do not make those
old protocols live.

## Maintenance rule

Adding or changing a custom kind requires, in the same change:

1. the producer, parser, and every consumer;
2. an update to this registry and the relevant specification under
   [../nips/](../nips/README.md);
3. round-trip and rejection tests, including author-stamping and retraction or
   replacement semantics where applicable;
4. explicit retirement of the old shape—no compatibility shims or dual-field
   encodings.

Do not create a separate ADR merely to allocate a number. Create an ADR when
the protocol semantics or trade-off itself needs a durable decision record.
