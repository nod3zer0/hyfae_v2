# NIP-HR: Content Requests and Fulfillment

`draft` `optional` `Hyfae-specific`

This is the current Hyfae wire specification for discovering and fetching
missing Nostr events. Earlier direct-transport drafts are preserved in
[../archive/content-requests-draft.md](../archive/content-requests-draft.md)
and are **not** current. Design decisions: ADR 0015 and ADR 0051. Primary
implementation: `backend/pkg/v3/network/events.go`, `fulfiller.go`, and
`backfill.go`.

## Scope and invariants

The protocol has two phases:

1. **Discovery:** “which events matching this filter do you hold?”
2. **Fetch:** “send me these specific original events.”

Current invariants:

- **Relays carry every event.** Direct WebRTC/Yggdrasil/libp2p event sessions
  are retired. WebRTC is exclusively a media-blob transport.
- Fulfillment returns the original signed event bytes, so the requester can
  verify the event ID and signature rather than trusting the responder.
- The authenticated event author establishes `From`; payload JSON cannot
  spoof it.
- Answers target the responder's own `SeenOn` relay provenance. There is no
  requester-selected `deliver` destination.
- Discovery and fetch are requests, not a guarantee that any peer holds or
  will serve the content.

```mermaid
sequenceDiagram
    participant Q as Requester
    participant R as Nostr relay(s)
    participant H as Holder

    Q->>R: kind 30008 WantList
    R-->>H: WantList on coordination subscription
    H->>R: kind 21003 Have (new matching IDs)
    R-->>Q: Have
    Q->>R: kind 21004 FetchRequest (IDs, transports)
    H->>R: kind 21001 FulfillmentMarker
    H->>R: Original signed events
    R-->>Q: Original signed events
```

## Event kinds

| Kind | Name | Role | Lifetime |
|---:|---|---|---|
| 30008 | Discovery request (`WantList`) | Phase-A filter | Parameterized-replaceable; `d` = handle |
| 21003 | `Have` | Additive phase-A response | Ephemeral |
| 21004 | `FetchRequest` | Phase-B request for specific IDs | Ephemeral |
| 21001 | `FulfillmentMarker` | Coordinates duplicate fulfillment | Ephemeral |
| 21005 | `FetchReject` | Names usable alternative transports | Ephemeral |

Capability discovery can replace phase A for one author's set with
kind-21009 reconciliation frames. That does not replace phase-B fetch. See
[coordination.md](coordination.md#author-scoped-reconciliation).

## Discovery request — kind 30008

The request has a rich JSON `content` payload and a relay-filterable tag
projection. **Content is authoritative when both exist.** A tag-only request
is also valid and is reconstructed into the same `WantList` shape.

### Content fields

| Field | Meaning |
|---|---|
| `from` | Requester pubkey; overwritten from the event author on parse |
| `handle` | Correlation handle; minted before signing when absent |
| `ids` | Specific wanted event IDs |
| `authors` | Wanted author pubkeys |
| `kinds` | Wanted event kinds |
| `tags` | Wanted topic tags |
| `ref_events` | Events referencing these IDs, such as thread replies |
| `ref_pubkeys` | Events referencing these pubkeys |
| `d_tag` | Wanted parameterized-replaceable `d` coordinate, distinct from the want's own outer `d` |
| `query` | Local-index text search; kind 0 searches profile names and kind 1 searches post content |
| `since`, `until` | Time bounds; JSON time values in content |
| `limit` | Soft result bound |
| `retracted` | Withdraws the earlier want at the same handle; valid without other constraints |

A request with no selective constraint is rejected unless it is a retraction;
an unconstrained request would otherwise enumerate the responder's whole
store.

A **closed** want names specific `ids` or a `d_tag` and retracts after its
target is satisfied. Open-ended wants do not auto-retract. Explicit standing
searches can also be withdrawn with `retracted`.

### Tag projection

| Tag | Projected meaning |
|---|---|
| `k` | Wanted kind; repeatable |
| `e` | Referenced event ID (`ref_events`); repeatable |
| `p` | Referenced pubkey (`ref_pubkeys`); repeatable |
| `t` | Wanted topic tag; repeatable |
| `i` | Specific wanted event ID (`ids`); repeatable |
| `since`, `until` | Unix-second time bounds |
| `limit` | Soft result bound |
| `handle` | Correlation handle |
| `d` | Outer NIP-33 address; also the want handle |

`authors`, `d_tag`, and `query` have no projected one-letter tag form and
remain content-only. The outer `d` tag is emitted through the note's
parameterized-replaceable address.

Example content for a reply discovery request:

```json
{
  "from": "<requester-pubkey>",
  "handle": "R",
  "kinds": [1111],
  "ref_events": ["<root-event-id>"]
}
```

## Have — kind 21003

A `Have` announces only IDs not already announced for the request handle.
Delta suppression makes answers additive without a responder-count cap.

```json
{
  "from": "<holder-pubkey>",
  "request": "R",
  "ids": ["<event-id-1>", "<event-id-2>"]
}
```

`request` and at least one ID are required. Name-search answers may also carry
`authors` and `query`, allowing the requester to retrieve current kind-0
metadata through its recent-profile path rather than dropping an old profile
at a session watermark.

## Fetch request — kind 21004

```json
{
  "from": "<requester-pubkey>",
  "handle": "F",
  "ids": ["<event-id-1>"],
  "transports": ["wss"]
}
```

`ids` is required. `transports` is ordered by preference; empty means any
responder-supported transport. **WSS/relay delivery is the only current event
transport.** A request naming only an unsupported transport receives a
`FetchReject` when the responder is willing to answer.

A fulfillment marker has `{from, request}` and tells other potential holders
that one responder is handling the fetch, allowing the configured fulfiller
cap to suppress duplicate delivery.

## Fetch reject — kind 21005

```json
{
  "from": "<holder-pubkey>",
  "request": "F",
  "supported": ["wss"]
}
```

A reject is transport negotiation, not a trust verdict or a refusal to serve
content under every policy. The requester may retry over an untried supported
transport. A distrusted requester receives silence instead: even a rejection
is an emission.

## Serving, budgets, and delivery

The current implementation is not the older “binary gate only” draft:

- `ServePolicy` distinguishes **trusted**, **unknown**, and **distrusted**
  requesters rather than treating the subjective-logic base rate as absence.
- Trusted requesters receive location and content service.
- Unknown requesters can receive discovery/location help and a bounded welcome
  allowance of content; an exhausted allowance produces no content emission.
- Distrusted requesters receive no content, rejection, or location answer.
- Fetch fulfillment is truncated to the remaining item/byte allowance when
  necessary. Event and blob planes have separate fair-serving treatment.
- `trustGating` defaults on. Explicitly disabling it changes serving policy,
  not ordinary relay subscriptions.
- Delivery targets only `request.SeenOn`; marker targets use the same
  provenance. `Note.Raw` carries the original signed bytes through storage
  and fulfillment.

These controls reduce abuse; they do not prove completeness, prevent every
amplification pattern, or make an untrusted public relay honest.

## Implementation and verification map

| Concern | Source and representative tests |
|---|---|
| Payloads and tag/content round trips | `network/events.go`, `events_test.go`, `hardening_test.go` |
| Discovery matching and retraction | `network/events.go`, `backfill_test.go`, `backfill_searchwant_test.go` |
| Verbatim fetch, SeenOn, rejection, duplicate caps | `network/fulfiller.go`, `fulfiller_test.go` |
| Trust and allowance policy | `network/serve_policy.go`, `wire_serve_policy_test.go` |
| Request/response lifecycle | `network/backfill.go`, `response_delivery_test.go`, ADR 0056 |
| Author-set reconciliation alternative | `network/negentropy.go`, `negentropy_test.go`, [coordination.md](coordination.md) |

The complete event-kind inventory is [ADR 0023](../adr/0023-custom-kinds-registry.md).
For media bytes, use [webrtc-signaling.md](webrtc-signaling.md), not this
protocol's retired direct-event alternatives.
