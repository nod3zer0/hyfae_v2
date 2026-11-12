# 25: Want-list family wire encoding and doc drift (NIP-HR interop)

Type: task

Status: open

Blocked by: none

Origin: 2026-11-12 prior-art analysis
(`.scratch/media-webrtc/research-prior-art.md`, recommendation 3) —
owner agreed to the recommendation set the same day.

## Problem

Two defects make the want-list family (kinds 30008, 21001–21005,
21007) Hyfae-internal rather than a cooperation protocol other Nostr
software could adopt:

1. **Wire encoding mismatch** (flagged unresolved in
   `docs/nips/content-requests.md` "Implementation mapping"): the NIP
   specifies Nostr tag arrays (`tags`), but the code JSON-marshals
   each event struct into `Note.Content` with no `Tags`. A generic
   relay stores and forwards either shape, but a generic *client*
   cannot filter on the documented tag grammar — the doc's tag tables
   are aspirational.
2. **Doc drift**: the NIP's prose still says kind `21000` for the
   discovery request in several places (procedure headings, the
   "Discovery (kind 21000 → 21003)" section, and
   `docs/nips/compromise-and-migration.md`'s discovery reference);
   the kind has been `30008` since the relays-as-trackers work
   (events.go: `KindWantList = 30008`).

## Scope decision to make (first implementation step)

Pick one encoding and make doc and code agree:

- (a) Move events to real Nostr tags — full generic-relay and
  tag-filter interop, matches the documented NIP tables;
- (b) Keep JSON-in-content, and rewrite the NIP to document that
  honestly (kind 30008's filter grammar then only applies
  client-side).

Recommendation: (a) for kind 30008 at minimum (its replaceable
d-tag and filterable constraint tags are what make offline catch-up
work on relays), with the ephemeral 2100x family following.

## Acceptance

1. `grep -rn "21000" docs/` returns only historical-context
   references that explicitly say "now 30008".
2. The NIP's tag tables match what the builder emits and the parser
   reads (round-trip test).
3. A generic Nostr client can construct the discovery request's
   filter from the event's actual tags (or the NIP documents
   JSON-in-content, if (b) is chosen).
