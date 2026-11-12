# 25: Want-list family wire encoding and doc drift (NIP-HR interop)

Type: task

Status: done 2026-11-12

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

## Done (2026-11-12)

Decision: **(a) for kind 30008, (b)-honest for the 2100x family** — the
dual encoding the ticket's recommendation pointed at:

- `WantList.ToNote` emits the NIP-documented tag projection
  (`k`/`e`/`p`/`t`/`i`/`since`/`until`/`limit`/`handle`, plus the
  existing `d`) alongside the content JSON. `Note.ExtraTags` (new,
  transient like Raw) carries the full tag array in both directions;
  `SignNote` projects it into the signed event.
- `ParseWantList` gains a tag-only fallback: a note with no content
  JSON but the tag grammar parses (the generic-client path). Content
  JSON remains the source of truth when present — it carries `query`
  and the ids-vs-ref-events distinction one-letter tags cannot.
- The 2100x family (Have/fetch/marker/reject/referral) stays
  JSON-in-content, now **documented** as such instead of aspirational
  tag tables; the NIP's examples were rewritten to the real payload
  shapes from `events.go`.
- Doc drift fixed: `21000` references in `content-requests.md`
  (procedure headings), `compromise-and-migration.md`, and an
  amendment note in ADR 0036.

Verification: `TestWantListFilterTagsRoundTrip` (projection complete on
the signed event, content round-trip intact, tag-only note parses,
empty tag-only note refused); `grep -rn 21000 docs/` clean except the
ADR's self-describing historical note; full network suite + full
backend suite green.
