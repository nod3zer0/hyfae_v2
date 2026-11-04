# 15: interest/trust-scoped local storage eviction

Type: task
Status: done

## Context

A design-review grilling session (2026-11-04) found the main `notes` table
has no eviction at all — unlike media blobs, the contribution ledger, and
P2P hints, which all get pruned, it grows unbounded forever
(`repository/sql/notes.go` only has targeted `Delete`/`DeleteForAuthor`/
`DeleteByKindOutsideAuthors`, never a retention sweep).

This isn't an accident to simply fix with a generic TTL — the session
settled on a specific philosophy first: hyfae is not Freenet. Nobody is
forced to host random strangers' content for plausible deniability. The
model is **interest-based caching**: you keep what's relevant to you and
the people you care about, "provide what you cache, read." Redundancy for
popular content is **emergent**, not engineered — many people independently
caching something they're each interested in is what keeps it alive;
content nobody cares about is *supposed* to fade, not a failure to patch.
There is deliberately no "check if a friend still has a copy before I
evict" mechanism, now or later (see ticket 16 for why that's a different,
separate thing).

## Decision

Two-tier eviction policy, nothing more:

1. **Always retained, no eviction ever**: your own authored content (the
   "few articles, comments, ratings" a base user actually produces) and
   anything explicitly saved/bookmarked (wiki's `SaveRequest`/
   `ListLibrarySaved`, `wiki.go:524-556,1133-1155`) — saved content is a
   **pin**, same concept as IPFS pinning: deliberate, permanent, not
   subject to any relevance scoring.
2. **Interest/trust-scored, can be pruned**: everything else you've
   incidentally cached while reading — other people's posts, replies,
   articles you've seen but never explicitly saved. Keep what's still
   socially relevant (authored by, replied to by, or tagged with something
   followed/trusted); allow eviction once relevance is gone. No redundancy
   check against anyone else's holdings — popularity naturally produces
   multiple independent holders; obscurity naturally produces few, and
   that's an accepted outcome, not a gap.

Explicitly out of scope, permanently (not "for now"): guaranteed
persistence regardless of popularity. That's a different, future,
opt-in feature (a creator/professional pinning a "dedicated server" for
their own content) — not something the base eviction model should try to
solve by making every node a de facto archive of everything anyone
publishes.

## Scope

- `backend/pkg/v3/repository/`: a new eviction sweep (periodic, like
  `PruneContributions`'s pattern in `sql/contribution.go:50`) that computes,
  per note, whether it's (a) self-authored, (b) saved/pinned, or (c)
  neither — and for (c), whether it has any remaining social relevance
  signal (author/replier/tagger in the follow/trust graph). Only (c) with
  zero relevance is eligible for eviction.
- Needs a read path into the follow/trust graph and the wiki save-list from
  wherever the sweep runs — check whether `PostReadRepository`'s
  deliberate no-FK-to-notes design (`repository.go:810-817`) needs any
  adjustment, or whether it's already fine for read-state to outlive a
  pruned note (it is, per that file's own stated design — don't change it).
- A retention/relevance threshold (how "cold" something must get before
  it's eligible) is a named, exported constant — follow this codebase's
  existing convention (`budgets.go`'s documented-rationale style), not a
  bare literal.

## Out of scope

- Any redundancy-aware check against other peers' holdings — see ticket 16.
- Media blob eviction — already has its own LRU mechanism, untouched.
- The "dedicated server for guaranteed persistence" feature — future,
  unscoped, not this ticket.

## Testing

A note that's self-authored or saved survives the sweep regardless of
relevance score. A note from a followed/trusted author with a live social
connection survives. A note with zero remaining social connection (no
longer authored/replied/tagged by anyone in the graph) is evicted. Pinned
status always wins even if the pin is stale by every other measure.

## Comments

**Major finding, changes the premise of this ticket's Context section**:
this codebase already has a retention module —
`backend/pkg/v3/modules/retention/retention.go`, shipped from a prior
"implicit-endorsement" effort (spec Q14-Q19), fully implemented and
tested before this ticket started. It is NOT a greenfield "no eviction at
all" situation; it already does count-based budgets (newest N) per
followed author and per subscribed tag, with protections for self-authored,
self-rated, self-reposted, and self-commented-on notes, plus an orphaned-
comment sweep (dangling comment roots). "Saved/pinned" doesn't apply to
this ticket's scope as literally written — wiki articles live in their own
`wiki_revisions`/`wiki_library` tables, never in `notes`, so there is
nothing to check against a save-list here; the existing self-authored
protection already covers this ticket's tier-1 requirement.

**The real, still-open gap**, found by tracing what the existing module's
two budget loops actually enumerate: a note whose author is NOT followed
AND that carries NO subscribed tag is invisible to both loops — never
budgeted, never protected, never evicted, growing unbounded. That's
exactly the "other people's posts and replies you've only incidentally
cached" case this ticket's Decision section describes. Implemented as a
third pass, `sweepIrrelevantOrphans`, added to the existing module rather
than building a parallel one:

- A note is an "orphan" if its author isn't followed and none of its tags
  are subscribed (the two existing passes' own coverage criteria, reused
  rather than reinvented).
- An orphan survives if its author has a WoT opinion at or above
  `OrphanRelevanceFloor` (0.5 — the engine's own base rate, "not actively
  distrusted," deliberately looser than `ServingTrustLine`'s 0.6 since
  eviction isn't a serve-bytes-to-a-stranger decision), OR if any reply to
  it comes from a followed author (a thread a friend is part of stays even
  if the note being judged is a stranger's).
- `OrphanMinimumAge` (7 days, mirroring `ReferralFreshnessFloor`'s "a week"
  calibration elsewhere in this codebase) gates the whole pass — a note
  hasn't had a chance to accrue a reply or an opinion the moment it
  arrives, so judging it instantly would make "incidentally cached"
  indistinguishable from "never cached."
- No redundancy check against any other peer's holdings anywhere in this
  pass — confirmed deliberately out of scope per the Decision section and
  ticket 16.

**Files changed**: `backend/pkg/v3/modules/retention/retention.go` (new
constants, `wotStore` field wired in `Provision`, `sweepIrrelevantOrphans`/
`orphanIsRelevant`/`hasAny`, called from `handleRun`), `retention_test.go`
(4 new tests: orphan evicted when disconnected and old enough, survives
when too young, survives via a followed author's reply, survives via a
positive WoT opinion).

**Verification**: `go build ./...` and `go vet ./pkg/v3/modules/retention/...`
clean. Full `go test ./pkg/v3/modules/retention/...`: all 9 tests green
(5 pre-existing, unchanged; 4 new). No other package touched.
