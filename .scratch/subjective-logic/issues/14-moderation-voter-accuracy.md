# 14: score moderation voters for their own accuracy

Type: task
Status: done

## Context

A design-review (2026-11-04) found moderation's flag-vote mechanism is
one-directional: a flagger IS scored for accuracy (an agree/disagree vote
moves the flagger's trust via `adjustFlagTrust`), but the voter who cast
that agree/disagree is never scored for whether their vote was any good.
`applyVote`'s skill accrual (`moderation.go:1230-1248`) is unconditionally
positive regardless of which way the voter voted — "every vote cast,
agree or disagree alike, adds voteSkillMass... voting is practice, and
practice earns; the penalty side of a verdict stays on the flagger" (code
comment, ~1183-1189). A voter who mass-disagrees with every flag from a
rival, or rubber-stamps every flag from an ally, accrues judgment-skill
exactly as if they'd voted carefully.

The design-review's own follow-up fact-finding confirmed this is fixable
without inventing a network-wide "ground truth" concept, which would
contradict ADR 0030's explicit design ("every viewer's walk decides their
effect" — no global verdict exists or should exist). Moderation has no
`Pending`/`Resolve`/`Valid` concept at all (unlike rating's
`handleResolveDispute`), and "settled majority" isn't coherent here since
two viewers legitimately get different tallies for the identical flag.

The fix: mirror rating's existing "mechanism A" — `EndorserAlignmentForTag`
/ `alignmentEvidence` (`rating/endorsements.go:993-998`, `335-350`) already
scores an endorser's alignment against **this node's own** eventual quality
verdict on the same post, not a network majority. `recomputeEndorserTrust`
(`endorsements.go:290-321`) fuses the matched fraction into Dirichlet
evidence. This pattern is fully per-viewer and has no global-truth
dependency — exactly what ADR 0030 requires.

## Decision

- Score a moderation voter's accuracy only against **the viewer's own**
  eventual agree/disagree vote on the same flag — never a network-wide
  majority or tally direction.
- Applies **only** when the viewer has also cast their own explicit vote
  on that flag. Do not infer an implicit verdict from other actions (e.g.
  muting the post) — that's a noisier signal and a new design surface,
  explicitly out of scope for this pass.
- Mirror `alignmentEvidence`'s shape: a match between the scored voter's
  vote and the viewer's own vote on the same flag accrues positive
  evidence on the voter's standing (on moderation's existing `flag`-family
  axes, not a new axis — this is scoring accuracy on an axis that already
  exists, unlike the wiki ticket which needed a new one); a mismatch
  accrues negative evidence, same shape as `alignmentEvidence`'s matched/
  unmatched fraction, re-cut with moderation's own constant rather than
  reusing rating's value by reference (per this codebase's "re-cut, don't
  share" convention).

## Scope

- `backend/pkg/v3/modules/moderation/moderation.go`: add the alignment
  check, likely triggered the same place `applyVote`'s existing skill
  accrual fires (~1230-1248) — when a second vote (the viewer's own) on the
  same flag becomes available, retroactively score any already-seen votes
  from others against it, not just newly-arriving ones (a voter who voted
  before the viewer did shouldn't be exempt from being scored once the
  viewer's own verdict lands).
- Study `rating/endorsements.go`'s `EndorserAlignmentForTag`/
  `alignmentEvidence`/`recomputeEndorserTrust` as the literal template —
  this should be a close structural mirror, not a reinvention.

## Out of scope

- Any global/network-wide ground-truth concept — explicitly rejected as
  incompatible with ADR 0030.
- Inferring implicit verdicts from mutes or other non-vote actions.
- Flood control on vote emission — covered by flood-control ticket 01.

## Testing

Mirror whatever test pattern covers `recomputeEndorserTrust`'s alignment
scoring in rating's test suite, applied to moderation's vote data: a voter
whose votes consistently match the viewer's own eventual votes gains
standing; one who consistently diverges loses it; a voter the viewer has
never agreed-or-disagreed with on anything is unaffected (no vacuous
penalty for simply not yet having a comparison point).

## Comments

Implemented. Votes are now persisted, not just momentarily applied as WoT
evidence: new `repository.FlagVote` type + `SaveFlagVote`/`ListFlagVotes`
on `NoteRepository` (mirroring `CheckVote`/`SaveCheckVote`/`ListCheckVotes`
exactly), backed by a new `flag_votes` table (schema.sql) and sqlc
queries/generated code — before this ticket there was no way to ask "what
did everyone vote on this flag," which retroactive scoring needs.

`applyVote` now saves the cast vote via `SaveFlagVote`, then calls the new
`scoreVoterAlignment`, which:

- Reads every current vote on the flag via `ListFlagVotes`.
- Finds this node's own vote among them; if absent, returns immediately
  (no comparison point, no vacuous scoring — satisfies ADR 0030's "no
  global verdict" and the "unaffected" test case).
- **Retroactive case** (the vote that just arrived is this node's own,
  first time or a re-vote): scores every OTHER currently-known voter on
  the flag against it — a voter who voted before this node did is not
  exempt, since all current rows exist in the one `ListFlagVotes` read
  this call makes.
- **Ordinary case** (the vote that just arrived is someone else's, and
  this node already has a verdict): scores only that one arriving voter,
  not the whole list again — avoids double-counting a voter already
  scored when their row first appeared.

New constant `voterAlignmentMass = 0.5` (re-cut from `voteSkillMass`'s
value, not shared by reference, per convention), applied via
`applyVoterAlignment` onto the existing `flag` / `flag:<value>` /
`flag:tag/<tag>` axes `adjustFlagTrust`'s other callers already use —
match accrues `{R: voterAlignmentMass}`, mismatch `{W: voterAlignmentMass}`.
No new axis, as scoped.

**Known, accepted simplification** (not in the ticket, found while
implementing): because accrual here is additive (ADD, not the
recompute-and-overwrite shape `rating/endorsements.go`'s mechanism A
uses), a RE-vote by either party causes one additional re-score rather
than a perfectly idempotent recompute — e.g. if a voter changes their
vote after already being scored once, they get scored again against
whatever this node's current verdict is, on top of their earlier score,
rather than the earlier score being retracted first. This matches the
rest of this file's existing tolerance for additive-on-repeat behavior
(a flagger re-voting already re-accrues the flagger's trust the same
way), and is bounded in practice by flood-control ticket 01's emission
limiter, which now gates `KindVote` ingestion per (pubkey, kind)
regardless of trust tier — re-voting to farm alignment evidence costs
the re-voter their own budget headroom. Not worth a full recompute
architecture for this pass; flagged here for whoever next touches this
mechanism.

**Retroactive-scoring trigger**: lives inside `applyVote` itself (both the
`handleVote` own-vote path and the `moderation-votes` subscription's
foreign-vote path already funnel through it), keyed on whether
`evt.PubKey == m.self` to distinguish the two cases above — no second
code path was needed.

**Files changed**: `backend/pkg/v3/modules/moderation/moderation.go`
(constant, `applyVote`'s save+score call, `scoreVoterAlignment`,
`applyVoterAlignment`), `backend/pkg/v3/modules/moderation/moderation_test.go`
(new `TestModeration_VoterAlignmentScoredAgainstSelfVote`, covering the
retroactive case, the ordinary case, and the no-comparison-point case in
one scenario), `backend/pkg/v3/repository/repository.go` (`FlagVote` type
+ interface methods), `backend/pkg/v3/repository/sql/notes.go` (SQL
implementation), `backend/pkg/v3/repository/sql/schema.sql` +
`queries/notes.sql` + generated `db/` package (new table/queries, via
`sqlc generate`).

**Build/test**: `go build`/`go vet`/`go test` clean on every touched
package (`moderation`, `rating`, `repository`, `repository/sql`). A
sibling fork's concurrent, unrelated work (seeder-kind retirement, ticket
13) transiently broke `go build ./...` on the whole repo mid-session;
confirmed via isolated package builds that this ticket's own packages
were never at fault, and the whole-repo build is expected clean once that
ticket's fork finishes (it has, per that ticket's own `Status: done`).

**One self-caught mistake worth noting**: an early draft used
`sed`'s global flag to rename a helper call across the whole test file
while adding the new test, which silently rewrote 5 unrelated
pre-existing tests' post-authorship (`bob.handle` → `alice.handle`),
breaking their self-label-rule assumptions. Caught by running the full
suite before finishing, not by design — reverted via exact line-number
patches after diffing against the prior revision. No lingering effect;
flagging only because a future editor should prefer targeted edits over
file-wide `sed` in a file this dense with near-duplicate lines.
