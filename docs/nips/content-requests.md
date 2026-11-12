# NIP-HR: Content Requests and Fulfillment

`draft` `optional`

> **Hyfae implementation status (ADR 0051):** direct event sessions and their
> kind-21008/11003 vocabulary are retired. Implemented discovery and fetch
> responses are relay events published to the responder's `SeenOn` relays;
> WebRTC carries media blob bytes only. The general transport-negotiation text
> below is a historical draft, not a claim that Hyfae supports direct event
> transfer.

A **two-phase** protocol that lets a client reconstruct content it is missing —
at its simplest *"does anyone have the replies to this note?"* — and lets other
clients answer by **re-publishing the original events verbatim**.

The two phases separate cheap coordination from heavy transfer:

1. **Discovery** — *"which events matching this filter do you hold?"* Peers answer
   with the event **ids** they have. Answers are **additive**: each peer announces
   only ids not already announced, so the id set converges toward completeness
   **without a responder cap** — many peers can each contribute the few ids they
   uniquely hold.
2. **Fetch** — *"send me these specific ids, over one of these transports."* A peer
   either **delivers the originals verbatim** over a supported transport, or
   **rejects with the transports it does support** so the requester can re-issue
   over a compatible route. A jitter + marker backoff bounds how many peers deliver
   the same bytes (default: at most two).

Discovery wants **completeness** (small messages, many contributors, no cap); fetch
wants **exactly-once-ish transfer** (large messages, capped). Making the transport
explicit lets mesh/p2p peers decline traffic they cannot carry instead of going
silent — and, as [Amplification & abuse](#amplification-abuse--trust) explains, it
is also the primary defence against reflection.

The discovery request is a **generic filter**, so the same events cover replies,
thread completion, author backfill, tag archives, reactions, or any specific
missing event id — new historical searches are new filters, not new event kinds.

## Motivation

A relay `REQ` returns only what the queried relay currently holds. *Complete*
history — old replies and comments, a user's early posts — is scattered and often
retained by no single relay. Peers who already fetched that content still hold it.
This NIP lets them share it back on demand:

- **verbatim**, so the requester verifies the original signature (no trust needed
  for correctness);
- **without wrapping** (no "repost" event);
- **without every peer answering at once**; and
- **over a transport the peer can actually serve** (WSS, yggdrasil, p2p, …).

It is the read-side counterpart to relay-coordination signalling: instead of
"this relay is crowded," it is "who has the events matching this filter, and how do
I get them."

## Delivery model — answers go where the request came from

An answer is **never** sent to a destination named in the request payload. There is
no `deliver` field, and a responder never trusts a requester-supplied relay URL or
inbox list. Instead there are exactly two delivery modes, chosen by the fetch's
transport preference:

- **Relay mode (default).** The answer is published to the relay(s) the responder
  **received the request on** — its own `SeenOn` provenance, a fact about the
  responder's own subscriptions, not anything the requester asserts. The requester
  reads answers by keeping its subscription open on the relays it published the
  request to (which is where a responder that read the request will reply). This is
  also the natural pub/sub outcome: one delivery to a shared relay serves *every*
  client subscribed there that wanted the same content, not N private copies.
- **Direct mode.** When the fetch prefers a connection-oriented transport
  (yggdrasil, libp2p, WebRTC) and the responder holds an **authenticated session
  bound to the requester's identity** (`From`), it delivers over that session. The
  destination is the cryptographic peer on the other end of the socket, not an
  address in the payload, so it cannot be redirected at a third party.

Why the payload can name no destination: a Nostr relay list (kind 10002) is
**self-asserted and replaceable**, so a requester can legitimately publish a relay
list that names an arbitrary *victim* as its own inbox. Binding delivery to the
requester's advertised inbox therefore does **not** stop reflection — the only
non-spoofable anchors are (a) the relay the responder itself saw the request on,
and (b) a transport-authenticated session to `From`. Both are used; nothing else is.

## Events

Four of the five events are ephemeral and sit in the reserved want-list family
(`2100x`). The discovery request is the exception (relays-as-trackers ticket 12,
hyfae implementation): it moved to the parameterized-replaceable range (`30008`)
so a fulfiller offline when it first went out can still read it off the relay
later — see [Implementation mapping](#implementation-mapping-hyfae-v3) for why.
On parse the sender pubkey is always taken from the **event author**, never the
payload. The family has a sixth ephemeral member, `21006`, which is *not* one of
these five: it signals **blob** transfer over WebRTC rather than event fetch, and
is specified in `docs/nips/webrtc-signaling.md` (ADR 0038).

| kind | name | role |
|------|------|------|
| `30008` | **Discovery request** | "which events matching this filter do you hold?" (phase A request); parameterized-replaceable, d-tag = the request handle |
| `21003` | **Have** | "for request R, I hold these ids" (phase A response, additive) |
| `21004` | **Fetch request** | "send me these ids, over one of these transports" (phase B request) |
| `21001` | **Fulfillment marker** | "I am delivering the content for fetch R" (phase B cap coordination) |
| `21005` | **Fetch reject** | "I hold some of R but can't serve your transports; I support these" (phase B negotiation) |

### Discovery request — kind `30008`

> *Which events matching this filter do you hold?*

The wanted filter mirrors the fields of a relay `REQ`. All optional; a
request with **no** selective constraint is rejected (it would match the
whole store).

The filter rides the event **twice, by design** (relays-as-trackers
ticket 25):

1. **Tags — the projection.** The NIP-documented tag grammar below is
   what a generic relay client can filter on (`#k`, `#e`, `#p`, `#t`,
   `#i`, `#d`) and what a client that does not understand the content
   JSON can read. `Authors` have no single-letter tag form and stay
   content-only.
2. **Content JSON — the source of truth.** Hyfae's own parser reads
   the richer payload (the free-text `query`, and the exact
   `ids`-vs-`ref_events` distinction one-letter tags cannot carry).
   When both are present on a received note, the content wins and the
   tags are advisory — they were signed by the same key either way.
   A note carrying **only** the tags is valid and parses: the parser
   reconstructs the filter from them.

| tag | meaning |
|-----|---------|
| `["k", "<kind>"]` | wanted event kind *(repeatable)* |
| `["e", "<event-id>"]` | events **referencing** the id — e.g. replies/reactions to it *(repeatable)* |
| `["p", "<pubkey>"]` | events referencing the pubkey *(repeatable)* |
| `["t", "<hashtag>"]` | wanted topic tags *(repeatable)* |
| `["i", "<event-id>"]` | a specific wanted event id — the closed form a retraction retracts *(repeatable)* |
| `["since", "<unix-seconds>"]` | lower time bound |
| `["until", "<unix-seconds>"]` | upper time bound (also pagination cursor) |
| `["limit", "<n>"]` | soft cap on ids to return |
| `["handle", "<token>"]` | request handle responses key off; the `d` tag addresses the same replaceable row |

There is **no `deliver` tag** — answers go to the relay the responder saw the
request on (see [Delivery model](#delivery-model--answers-go-where-the-request-came-from)).
The **request handle** doubles as the event's `d` tag (parameterized-replaceable
address): the hyfae implementation always mints one if the caller left it unset,
since the d-tag must be known before signing, unlike an ephemeral event's `id`.
`Have` responses and dedup key off the handle.

A **closed** request (`k`/`e`/`p`/`a`/`t` naming specific ids via the `e`-tag
form, or any filter with a determinate answer) retracts itself — republished at
the same `d` tag with no constraint and a `retracted` marker — once every id it
named is held, so a fulfiller reading the relay after the fact does not spend
effort on a stale claim. An **open** request (no specific ids — "replies to post
X" is the canonical case) has no satisfied state and is never retracted; it is
simply superseded by the requester's next, updated filter at a fresh handle.

Example — *"who has replies to note `E`?"*:

```json
{ "kind": 30008, "tags": [["k", "1"], ["e", "E"], ["handle", "R"], ["d", "R"]], "content": "" }
```

### Have — kind `21003`

> *For request R, I hold these event ids.*

The phase-A response. Answers are **additive**: a responder announces only ids
it holds that have **not already been announced** for R (by itself or peers it
has observed). This delta-suppression lets the id set converge without a cap — each
peer contributes only what it uniquely adds.

The ephemeral 2100x family (this kind, 21001, 21004, 21005, 21007) rides
JSON-in-**content** — no tag grammar: a relay stores and forwards them like
any event, and only the two coordination ends read the content (see the
resolution note under *Anti-amplification: implementation status*).

```json
{ "kind": 21003, "content": "{\"from\":\"…\",\"request\":\"R\",\"ids\":[\"id1\",\"id2\"]}" }
```

A `Have` naming no request, or listing no ids, is ignored.

### Fetch request — kind `21004`

> *Send me these specific ids, over one of these transports (most preferred first).*

Phase B. After discovery (or immediately, for ids it already knows), the requester
asks for the bytes. `transports` lists acceptable delivery transports in preference
order; omitting it means relay mode over whatever relay the responder saw the fetch
on. Naming a connection-oriented transport requests direct mode.

The payload rides JSON-in-content (the 2100x family's rule above):
`{"from":"…","handle":"F","ids":["id1"],"transports":["yggdrasil","wss"]}` —
`transports` lists acceptable delivery transports in preference order
(empty = any; naming a connection-oriented transport requests direct
mode), `ids` are the specific wanted ids, and `handle` is the key
responses correlate on (defaults to the event `id`).

There is **no `deliver` field**. Relay-mode answers go to the relay the
responder saw the fetch on; direct-mode answers go over an authenticated
session to `From`.

```json
{ "kind": 21004, "content": "{\"from\":\"…\",\"handle\":\"F\",\"ids\":[\"id1\"],\"transports\":[\"yggdrasil\",\"wss\"]}" }
```

### Fulfillment marker — kind `21001`

> *I am delivering (or about to deliver) the content for fetch R.*

Used only so responders can coordinate the delivery cap. It carries the fetch
handle. Scoped to phase B — discovery has no marker and no cap. Published to the
relay the fetch was seen on, so still-waiting peers count it.

```json
{ "kind": 21001, "content": "{\"from\":\"…\",\"request\":\"F\"}" }
```

### Fetch reject — kind `21005`

> *I hold some of R but cannot deliver over any transport you asked for; here are
> the transports I can serve.*

Transport negotiation, **not** a refusal to serve. It names only transports (never
peer addresses); the requester re-issues a fetch preferring one of them. Because
transport also sets the delivery mode (and its budget — see below), a reject can
nudge a requester toward the non-reflective direct path.

```json
{ "kind": 21005, "content": "{\"from\":\"…\",\"request\":\"F\",\"supported\":[\"wss\"]}" }
```

## Responder procedure

A client subscribed to requests it is willing to serve runs two independent
handlers. Both are governed by the [budget](#amplification-abuse--trust): a
responder that is over its self-emission budget, or that has no budget for this
requester, stays silent.

### Discovery (kind 30008 → Have 21003)

1. **Match.** Parse R's filter; collect the ids of matching events in its local
   store. If none, ignore R.
2. **Delta.** Subtract ids already announced for R — its own prior `Have`s and any
   peer `Have`s (21003) it has observed for R. If nothing remains, ignore R.
3. **Jitter.** Wait `d = random(0, JITTER_MAX)`; re-check the delta (peers may have
   announced the same ids while it waited). If nothing remains, stop.
4. **Announce.** Publish a `Have` for R listing the remaining ids **to the relay(s)
   R was seen on** — which is both where the requester reads and where other
   still-deciding responders observe it and suppress those ids. **No cap** —
   completeness is the goal; `Have`s are small and charged only a token against the
   requester's budget.

### Fetch (kind 21004 → verbatim delivery, or reject 21005)

1. **Hold.** Look up the requested ids in its store; keep the ones it has. If none,
   ignore the fetch.
2. **Mode + transport.** Pick the delivery mode from the fetch's transport
   preference: a connection-oriented transport it can serve to an **authenticated
   session bound to `From`** → direct mode; otherwise relay mode over the relay the
   fetch was seen on. If it can serve none of the requested transports, reject.
3. **Budget.** Compute the cost (bytes of the held originals) and charge it against
   the per-requester budget for the chosen mode (direct budgets are larger than
   relay budgets — see below) and the global self-emission budget. If either is
   exhausted, stay silent (do not reject — rejection is only for transport, not for
   throttling).
4. **Reject or claim.** If no requested transport is servable, publish a
   `FetchReject` for the handle carrying the transports it *can* serve, and stop
   (unless a peer already rejected this handle — one alternative is enough).
   Otherwise proceed.
5. **Jitter + cap.** Wait `d = random(0, JITTER_MAX)`; count distinct fulfillment
   markers (21001) seen for the handle. If that count ≥ `MAX_FULFILLERS`
   (default `2`), abort — enough peers are already delivering.
6. **Claim + deliver.** Publish a fulfillment marker (so peers still counting back
   off), then re-publish the requested **original events verbatim** — unchanged
   `id`, `pubkey`, `sig`, `kind`, `created_at`, `content`, `tags`. Relay mode
   publishes them to the relay(s) the fetch was seen on; direct mode sends them over
   the authenticated session to `From`. Deduct the delivered bytes from both budgets.

Responders SHOULD remember recently served fetch handles to avoid re-delivering,
and SHOULD bound how many request handlers run concurrently so a request flood
cannot exhaust local resources. The discovery and fetch caps are **probabilistic**,
not guaranteed (marker/HAVE propagation has latency).

## Requester procedure

1. **Discover** (for content whose ids it cannot name — e.g. replies): publish a
   discovery request (30008) to relays where an answer is likely (thread-home,
   author outboxes, peer relays) with a `handle`, and **keep a subscription open on
   those relays** — that is where answers arrive.
2. **Collect** `Have` responses (21003): accumulate the announced ids it does not
   already hold.
3. **Fetch**: for the still-missing ids — those learned via `Have`, or ids it could
   already name — publish a fetch request (21004) listing them and its transport
   preference. Prefer a direct, authenticated transport (yggdrasil / libp2p /
   WebRTC) when reachable, both for throughput and because responders grant it a
   larger budget; fall back to relay mode. Keep the subscription open.
4. **Ingest** delivered verbatim events, **verify signatures**, dedup by `id`.
5. **Re-negotiate** on `FetchReject` (21005): intersect the responder's `supported`
   transports with its own reachable ones, pick the next untried compatible
   transport, and re-issue the fetch. Give up when no compatible transport remains.
6. Stop when satisfied, or after `REQUEST_TTL`; it MAY re-issue with a wider relay
   set. Treat silence as *"retry wider,"* never as *"nobody has it."*

## Amplification, abuse & trust

Because a fetch answer is a small request that triggers large verbatim content, an
unbounded design is a potent **reflection/amplification** weapon. The defence is
layered; correctness is independent of all of it.

**Correctness needs no trust.** Delivered events are verbatim and self-verifying; a
hostile responder can at worst send irrelevant *valid* events (discarded by the
requester's filter and dedup) or announce ids in `Have` it never delivers (wasting a
fetch). None of the measures below are needed to keep the content *correct* — they
exist only to bound *volume* and *whom you amplify for*.

**1. No requester-named destination (structural).** The reflection primitive is a
destination the attacker controls. This NIP removes it: there is no `deliver` field,
and relay lists are not trusted as delivery targets (they are self-asserted and
replaceable — an attacker can name a victim as its own inbox). Answers go only to
(a) the relay the responder itself saw the request on, or (b) a transport-
authenticated session to `From`. A relay-mode flood is therefore confined to relays
already in the honest responders' read sets, the victim is always a *relay* (defended
infrastructure that transits the traffic and can rate-limit it), and a responder can
never be aimed at a relay it has no relationship with.

**2. Transport tiers (structural).** Reflective potential differs by transport, so
the per-requester budget does too:

| mode | destination | reflective? | budget |
|------|-------------|-------------|--------|
| relay (WSS publish to `SeenOn`) | confined to relays in honest read sets | partial | **low** |
| WebRTC via TURN / other relayed | authenticated client, but a middlebox | slight | **medium** |
| direct authenticated session (yggdrasil, libp2p, WebRTC host/srflx) | the socket *is* the identity | **no** | **high** |

Direct delivery over a session cryptographically bound to `From` cannot be redirected
at a third party — the requester can only "flood" itself — so it is safe to grant a
large budget. A self-authenticating address (a yggdrasil address is derived from the
key) counts as bound; a bare address hint over any transport does **not** and gets
relay-tier budget. The incentive aligns: to earn more service, prove you are
reachable non-reflectively.

**3. WoT-scaled per-identity budget (rationing).** The only unforgeable,
non-replaceable part of a request is the signed `From` identity, so budgets are keyed
to it — **not** to the handle (an attacker can mint unlimited handles) and **not** to
the relay. A token bucket per `From`, refilled per window, is charged for *every*
emission on that identity's behalf (HAVE, marker, and fetched bytes) across all
handles and modes. Capacity scales with Web-of-Trust standing: a Sybil-cheap or
unknown identity gets a near-zero budget (relay mode) — collapsing the cross-responder
fan-out that makes amplification worse than sending directly — while an accountable,
trusted peer gets a real budget it can lose by abusing it.

**4. Global self-emission cap (self-protection).** Independent of who is asking, a
responder never spends more than a fixed share of its uplink on fulfilment per window.
This protects the amplifier itself (including on the non-reflective direct path, where
a requester can still pull data to itself) and can be weighted by observed relay
congestion (kind 21002).

**5. Bounded concurrency.** Request handling is dispatched through a bounded worker
pool, and rapidly repeated handles are deduplicated, so a request flood cannot
exhaust goroutines/CPU even before the budget checks apply.

**Residuals.** Relay mode still lets an attacker concentrate `K responders × content`
on a *relay they can publish to*; this is confined and self-defensible but not zero —
the self-emission cap and `MAX_FULFILLERS` bound it. True destination *consent* (a
capability token signed by the delivery relay, à la DNS cookies / BCP38) is the only
mechanism that would eliminate relay-mode reflection outright; it needs relay-side
support and a round trip, so it is **future work**, not part of this draft.

## Extensibility

One discovery kind, many searches — the filter is the only thing that changes:

| search | filter |
|--------|--------|
| replies to an event | `k:1` + `e:<id>` |
| reactions / zaps to an event | `k:7` (etc.) + `e:<id>` |
| a specific missing event | fetch by id directly (skip discovery) |
| a user's older history | `a:<pubkey>` + `until:<cursor>` |
| a topic's archive | `t:<hashtag>` + `until` |

Ids a requester can already name (dangling thread refs) skip discovery entirely and
go straight to a fetch.

## Parameters (recommended defaults)

| name | default | role |
|------|---------|------|
| `JITTER_MAX` | 5 s | responder decorrelation window (discovery announce + fetch deliver) |
| `MAX_FULFILLERS` | 2 | soft cap on peers **delivering** one fetch (phase B only) |
| `REQUEST_TTL` | 30 s | requester wait before giving up / re-issuing; responder coordination-memory TTL |
| `SELF_EMIT_BUDGET` | uplink-dependent | max fulfilment bytes a responder emits per window, all requesters |
| `BUDGET_RELAY` | small | per-requester bytes per window over relay mode (untrusted ⇒ ~0) |
| `BUDGET_DIRECT` | large | per-requester bytes per window over an authenticated direct session |
| `MAX_HANDLERS` | small | concurrent request handlers before new requests are shed |

Discovery has **no** responder cap — its `Have`s are bounded by delta-suppression and
the per-identity token charge, not a count.

## Implementation mapping (hyfae v3)

- Kinds `21001`/`21003`/`21004`/`21005` sit in the reserved want-list family,
  alongside `21002` (relay congestion) and `11002` (relay migration). The
  discovery request itself moved to `30008` (parameterized-replaceable,
  relays-as-trackers ticket 12) for offline catch-up; emission is metered on
  the responder side at `EmissionBudgetDiscovery` per sender per
  `EmissionWindow` (flood-control ticket 01), since every subscriber of the
  coordination plane pays the processing cost of every want it sees.
- A discovery filter maps to `network.WantList`; `WantList.matchingIDs` produces
  the responder's candidate id set. Relay-expressible fetches also map to a
  `network.Filter` with `Mode = QueryHistorical` (`Rendezvous.GetHistoricalRelays`).
- **Verbatim delivery reuses `Note.Raw`.** Every stored note keeps its original
  signed bytes in the one **note store of record** — there is *no* separate mirror
  cache; mirroring and fulfillment both read the same store.
- **Answers go to `Note.SeenOn`.** `SeenOn` is stamped by the `ConnectionManager` on
  receipt (the relay the request arrived on) and is transient — never a wire field —
  so it cannot be forged in the payload. The `Fulfiller`'s answer targets are its
  `SeenOn` only; there is no `Deliver` field on `WantList`/`FetchRequest`.
- **Transport preference / tiers** map to the `Transport` enum; relay delivery uses
  `ConnectionManager.Fulfill` (to `SeenOn`), direct delivery would use
  `FulfillOn` / `resolveEndpointsOn` over a transport whose session is authenticated
  to `From`. Only WSS has a live dialer for *event* delivery today; yggdrasil
  (self-authenticating addresses) and libp2p remain follow-ups for the high-budget
  direct tier. WebRTC landed since — but on the **blob** plane (kind `21006`,
  `docs/nips/webrtc-signaling.md`, ADR 0038), and with public STUN only: TURN is
  retired by owner decision, the HTTP/Blossom mirror is the restrictive-NAT answer.
  The event-path `Fulfiller` does not mark `webrtc` servable, so a `21004` naming
  it correctly degrades to the next transport.
- The responder (`Fulfiller`: `OnDiscovery`, `OnFetch`, `RecordHave`,
  `RecordMarker`, `RecordReject`) and the requester (`Backfill`: gap detection,
  `RequestReplies`, `RecordHave`, `RecordReject`) are BackgroundServices reusing the
  `DeliveryQueue` send path. `Subscriber.ingest` routes each kind to both sides.

### Anti-amplification: implementation status

The five layers above are the **design**; not all are built. What actually exists
on the `Fulfiller` today:

- **Shipped.** Layer 1 (no requester-named destination — every answer targets
  `SeenOn` only; there is no `Deliver`/`deliver` field or tag anywhere) and Layer 5
  (bounded worker pool: `OfferDiscovery`/`OfferFetch` acquire a `MaxHandlers`-bounded
  slot and shed the request when saturated, plus per-handle dedup via `claim`).
  A **binary** trust gate (`serves`, backed by the `TrustOracle`) also exists.
- **Planned (not coded).** Layers 2–4 — the WoT-scaled per-`From` token bucket, the
  global self-emission cap, and per-emission byte accounting. Today's only rationing
  is the binary `serves` gate; there is no byte budget, no bucket, and no
  `SELF_EMIT_BUDGET`/`BUDGET_RELAY`/`BUDGET_DIRECT` enforcement. **Direct-mode
  delivery to an authenticated `From` session is unbuilt** — every answer currently
  targets `SeenOn` relays, which is *stricter* than the documented relay/direct split
  (so no security gap), but the transport-tier budget rationale depends on the direct
  tier landing. **Tier budgets** remain planned-not-coded. Of the transports,
  `TransportWebRTC` now exists (blob plane, kind `21006`, ADR 0038, public STUN
  only); **TURN does not exist and none is planned** — for restrictive NATs the
  fallback is the HTTP/mirror tier, and that posture is a decision, not a gap.
- **Wire encoding — resolved (relays-as-trackers ticket 25).** The
  discovery request (30008) now carries the tag projection this doc
  documents alongside the content JSON: tags are the relay-filterable
  grammar (`#k`, `#e`, `#p`, `#t`, `#i`, `#d`, plus
  `since`/`until`/`limit`/`handle`) a generic client can read, the
  content JSON remains the full-fidelity channel, and a tag-only note
  parses (see [Discovery request](#discovery-request--kind-30008)).
  The ephemeral 2100x family (Have, fetch, marker, reject, referral)
  remains JSON-in-content with no tag grammar: relays store and
  forward them like any event, and only the two coordination ends read
  the content — their earlier tag tables in this doc were aspirational
  and are replaced by this note.
```
