# Next-horizon — what comes after the LVP, and in what shape

## Destination

The LVP is done: every track closed (lvp-implementation 01–33, lvp-finishing
01–06, shelf-mentions 01–05; tracker-reconciliation fully resolved). What
is left unsaid is what the *next* implementation track is. This effort
settles that: a selected next track, its spec, and a decomposed ticket
queue — the same job common-vision did once already.

## Notes

- **Fact review, 2026-09-21**: survey of the codebase against
  `docs/product-vision.md` found the vision doc **stale in three places** —
  it describes a "Two-axis Trust Compass" as unbuilt redesign work, but it
  is substantially *landed* (rating.go stores agreement∈[-1,1] ×
  quality∈[0,1] per rating, trust derived from quality only, strictly
  per-tag; the frontend has one canonical compass path — `ContentRatingMixin`
  + `CompassGrid` on every content item — with TrustCompassSheet and
  WotRatingSheet deleted and WotRatingHoldWrapper dead; and *both* escalation
  legs exist: a low-quality rating offers "Improve" →
  `WikiEditScreen(boundPostId)` pre-filled with the quoted post, a disagree
  rating offers "Reply" → the thread compose bar
  (`content_rating_mixin.dart:85-118`)). What verifiably does *not* exist
  yet: the quality > 0.3 → merge-rather-than-fork hint ("already linked to
  article X, propose a merge?"), the frontend `wiki.seedFromPost` call
  (backend op exists, no call site), a contestable/experiential content
  marker ("Add intent" exists in compose but pins nothing into the post
  model), and any stance/citation structure on comments (comment.go:9 is
  explicit: "no stance, source, or citation").
- Candidate asks after the fact review, re-ranked by what is actually
  missing rather than what the vision lists:
  1. **Refinement tier** — the middle surface of the three-surface vision:
     stance-annotated comments grouped under a root (supports/disputes,
     the CITES `meta.basis` shape of topic-graph-architecture.md), possibly
     with citation lists; the only vision tier with *no* corresponding
     surface today. The Compass's disagree-leg already nudges into a reply;
     what a reply *is* when the debate gets serious is unbuilt.
  2. **Escalation tail** — small leftovers under the otherwise-landed
     Compass: merge-hint on >0.3 quality ratings, wire `seedFromPost`,
     decide whether the contestable/experiential distinction gets a
     content marker (and therefore whether feed filters can treat them
     differently).
  3. **Trust-weighted flagging** (vision): shared kind:1985 label code +
     WoT-weighted tally on top of the moderation module's storage. A
     kind:1985 `appreciation` namespace already exists inside moderation
     with zero call sites — the tally question and the appreciation-or-
     remove question travel together.
  4. **Relay robustness** (vision): self-healing on relay loss (the
     detection question is explicit: no trigger exists anywhere today —
     Healer probes, Convergence re-timer, silent subscription exits are
     the *nearest* things) + thread-scoped convergence (relay roles:
     inbox/outbox/general/topic — no `thread` role yet).
  5. **Context-scoped trust for market/bazaar** (vision open question):
     the rating engine is already strictly per-tag — the cheap reading is
     "tag-scoped evidence filtering," not a new multi-axis trust number.
     The expensive reading (2D trust propagation: X's quality-judgments
     are reliable even where we disagree) is a research question the
     Compass data would be input to, not an implementation ask.
  6. **Topic-graph substrate** (topic-graph-architecture.md): an Edge
     projection table (REPLY_TO/CITES/FORK/REVISE/TAGGED) — with
     shelf-mentions ticket 01 the *first edge table* (post_mentions
     ingest edges) is already live; stance-comments from ask 1 are the
     second. Soil, not a track of its own: each prong lands when a
     feature needs it.
  7. **Media deferral register** (ticket 21): DAG chunking for >256KiB
     puts, v3 Blossom upload client, seed-on-fetch re-serve, device-class
     policy surface. All trigger-based; none on the feature critical path.
     (Yep: `p2p_ledger` has zero writers; "who am I serving to" stats are
     plumbed to nothing.)
  8. **Key custody UX** (not in any doc, but load-bearing now that rating
     history = reputation): nsec backup/export; NIP-46 remote signing is
     park-until-asked (identity seam is already an interface).
- The vision asks to keep *out* of scope per its own explicit stances:
  automated tier escalation, WoT as a gate anywhere, DHT (ADR 0012),
  racing/latency-adaptive media fetch per ticket 21.

## Decisions so far

- [What is the next track](issues/01-what-is-the-next-track.md): superseded by the main-functions-readiness map (2026-09-29) — "what next" is now answered by "what is ship-blocking for a test user," with a survey-backed severity triage.
- [Refinement tier design](issues/02-refinement-tier-design.md): superseded — not selected as the next track; the escalation tail that blocked on it is re-charted unblocked as main-functions-readiness issue 07.
- [Relay robustness track](issues/03-relay-robustness-track.md): absorbed — re-charted as main-functions-readiness issue 06 (relay churn is the standing live-test pain).
- [Trust-weighted flagging](issues/04-trust-weighted-flagging.md): absorbed — re-charted as main-functions-readiness issue 02 (the vote-tally gap is ship-blocking).
- [Escalation tail](issues/05-escalation-tail.md): absorbed — re-charted unblocked as main-functions-readiness issue 07.
- [Media deferral register](issues/06-media-deferral-register.md): absorbed — stays a register; rides as input to the readiness map's media verdict (media ruled ready-by-evidence).
- [Key custody UX](issues/07-key-custody-ux.md): resolved 2026-11-08 — fresh recovery authentication, NIP-49 re-export and encrypted QR, public-WoT restoration, manifest-as-API without pre-release compatibility promises, and reconciled NIP-46 triggers. Delivery is key-custody-and-recovery 06–10.

## Fog

- Whether the stance structure (ask 1) arrives as comment-schema extension
  or a distinct kind; whether citations are media attachments or inline.
- Whether the relay-loss trigger is a per-relay canary, a social signal,
  or deferred entirely — now main-functions-readiness issue 06's question.

## Status

This effort is dormant (2026-09-29): the planning frame moved to
`.scratch/main-functions-readiness/`. Its final open ticket,
[key custody UX](issues/07-key-custody-ux.md), was resolved on 2026-11-08;
the other tickets are superseded or absorbed. All answers point at the
readiness map or a concrete delivery effort.
