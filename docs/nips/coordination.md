# Hyfae coordination and notice protocols

`draft` `optional` `Hyfae-specific`

This document covers the active coordination protocols that are not fully
described by [content-requests.md](content-requests.md),
[webrtc-signaling.md](webrtc-signaling.md), or
[trust-refresh.md](trust-refresh.md). The normative inventory is
[ADR 0023](../adr/0023-custom-kinds-registry.md); ADR 0054 and ADR 0056 record
the shared-transport and subscription-liveness decisions.

## Shared encoding and trust rules

Unless stated otherwise, payloads use JSON in Nostr event `content`. The
sender is always taken from the verified event author, not from the payload's
`from` value. Events travel through Nostr relays. Coordination evidence is
subject to signature verification, emission bounds, and the receiving node's
trust/serving policy; publication alone does not make a claim true.

## Relay health, migration, and observation

### Congestion — kind 21002

An ephemeral advisory notice with `crowded_relay`, `suggested_relay`, optional
`tag`, and `expires_at`. Receivers may avoid the crowded relay when a healthy
alternative exists. It is not a latency leaderboard or an instruction to trust
an arbitrary destination.

### Relay verdict — kind 21008

A reporter publishes one fixed verdict:

- `dead`
- `wiped-content`
- `wiped-identity`

The payload contains `relay`, `verdict`, and `since`, where `since` is the
reporter's observation start. Reports are trust-gated and expire after 30
days. **Two distinct reporters** must agree before the verdict affects relay
planning; one report is only an anecdote. A local healthy observation clears
stored verdicts for that relay.

Kind 21008 previously belonged to a retired direct-event experiment. Its
current reassignment is deliberate and is not backward-compatible with that
old meaning.

### Relay migration — kind 11002

A replaceable statement with `old_relay`, `new_relay`, `relay_type` (inbox or
outbox), and `addresses`. The author moves their own relay role; receivers
update future discovery/delivery toward the replacement.

### Topic-relay signal — kind 30002

A parameterized-replaceable signal associating topic evidence with useful
relays. Readers weigh and bound adoption rather than treating every signal as
a relay nomination. It supports topic discovery, not a global relay ranking.

### Publication watermark — kind 30006

One parameterized-replaceable event per author and ISO week (`d` = `YYYY-Www`)
with:

```json
{
  "from": "<author>",
  "week": "2026-W51",
  "counts": {"1": 12, "1111": 4}
}
```

Followers compare per-kind publication counts with locally observed events
and use ordinary wants to investigate gaps. A watermark is gap evidence, not
proof that a relay holds every event.

### Follow-observed report — kind 30009

One parameterized-replaceable report at `d=follow-observed`. Each followed
author's stamp contains the latest observed timestamp and current/previous
ISO-week per-kind observation counts. Zero and absent remain distinct.
Reports are bounded and only compare followed authors; a peer being ahead is
a reason to reconcile, not proof of completeness.

## Capabilities and standing

### Capabilities — kind 11004

One replaceable `v=1` document per author:

```json
{
  "from": "<pubkey>",
  "v": 1,
  "protocols": {
    "wantlist-v1": true,
    "negentropy-v1": true,
    "webrtc-media": true,
    "trust-shares": true
  }
}
```

Keys are support claims only. They do not assert storage volume, trust,
availability, or service quality. Missing document/key means unsupported, so
stock Nostr clients receive no capability-specific probes.

### Presence — kind 11006

One replaceable list of relay IDs the node currently holds standing
connections to. Presence is periodically republished and ages out. It anchors
notice-forwarding freshness; it does not prove that every listed relay is
publicly reachable to every reader.

### Vouch list — kind 11005

One replaceable JSON array of hex pubkeys the author currently endorses as
trustworthy flaggers. A new edition replaces the whole set. Vouches feed each
reader's own moderation-standing policy; they do not appoint global
moderators. This kind previously belonged to presence, which now uses 11006.

## Notice forwarding

Notice forwarding lets a connected co-follower announce new activity without
moving the post body into a custom wrapper. The original event is still
retrieved and verified through the ordinary event network.

| Kind | Coordinate and purpose |
|---:|---|
| 30010 | `d=<subject_type>:<subject_id>`; a forwarder's current author/tag/thread claim, or its retraction |
| 30011 | `d=<subject-author>`; latest pointer to one author's new post |
| 31007 | `d=<subject_type>:<subject_id>:<subscriber>`; stored acknowledgment of one subscription want |

Subject types are the closed set `author`, `tag`, and `thread`. Claims start
and end with the forwarding relationship rather than being republished on a
timer. Coverage evaluation uses presence crosschecks, trust, and
ack/freshness evidence; a claim alone is not proof of service.

A post notice carries `author`, `post_id`, `note_kind`, topic `tags`, optional
`published_at`, and optional `root_id`. Topic tags are projected as `t` tags
and a thread root as `e`, allowing relay and `WantList` matching. A burst of
posts collapses to the latest edition per forwarder/author pair; watermarks
and reconciliation remain the completeness net.

```mermaid
sequenceDiagram
    participant S as Subscriber
    participant R as Nostr relay(s)
    participant F as Forwarder
    participant A as Author

    S->>R: kind 30008 notice want
    F->>R: kind 11006 presence + kind 30010 claim
    F->>R: kind 31007 ack (p = subscriber)
    A->>R: New signed post or comment
    F->>R: kind 30011 notice (post ID + coordinates)
    R-->>S: Notice, not the post body
    S->>R: Ordinary event want/fetch for post ID
    R-->>S: Original signed event
```

## Author-scoped reconciliation

Kind **21009** carries one negentropy frame for one author and handle. It uses
the go-nostr NIP-77 algorithm inside Hyfae's relay coordination envelope; it
is not an upstream NIP-77 relay message kind.

1. The requester opens only when the peer advertised `negentropy-v1`.
2. Each side materializes one author's event-ID set. The opening frame is
   `p`-tagged to the selected peer; later rounds lock to the first responder.
3. Frames carry `from`, `handle`, `author`, and `frame`, plus the handle tag
   and routing `p` tag.
4. The requester learns IDs the responder holds that it lacks and fetches them
   through ordinary kind-21004 fulfillment. Reconciliation replaces only
   phase-A enumeration.
5. Missing capability means no session and no timer: use a plain author want.
   A capable but silent peer falls back after the five-minute answer TTL.

Implementation bounds include a 4,096 hex-byte frame-note target, a 10,000-ID
materialized-set cap, bounded responder sessions, and one outstanding session
per `(author, peer)`. Per-author outcomes are `fresh`, `peer-ahead`,
`unsupported`, `no-evidence`, or `failed`; these are fresh evidence for the
next pass, not permanent equivalence proofs.

**Privacy boundary:** fingerprints reveal approximately which of the author's
events the requester already holds. Scoping to one author bounds that
disclosure but does not eliminate it.

ADR 0056's hub batch adds at most eight concurrent child sessions across at
most four Home-connected capable co-followers, reusing shared relay leases
instead of opening a socket per author.

## Implementation and verification map

| Protocol family | Source and representative tests |
|---|---|
| Congestion/migration/watermark | `network/events.go`, `events_test.go`; `network/watermark.go`, `watermark_test.go` |
| Relay verdicts | `network/verdicts.go`, `verdicts_test.go`, `notice_coverage_test.go` |
| Capabilities and reconciliation | `network/capabilities.go`, `network/negentropy.go`, `negentropy_test.go` |
| Follow observations and hub batches | `network/followobserved.go`, `followobserved_test.go`, `notice_coverage_test.go` |
| Presence, claims, notices, acks | `network/forwarding.go`, `forwarding_test.go`, `notice_forwarder_test.go` |
| Shared response leases and lifecycle | `network/backfill.go`, `network/response_delivery_test.go`, ADR 0056 |
| Vouches and moderation standing | `modules/moderation`, ADR 0055 |

For all active assignments and retired numbers, use
[ADR 0023](../adr/0023-custom-kinds-registry.md).
