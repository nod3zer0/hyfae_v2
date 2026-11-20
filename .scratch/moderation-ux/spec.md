# Moderation UX rework — CW picker, flag options, flag inbox, interactive flagging

Status: settled - tickets 09-17 and 04 landed (2026-11-19). Owner directions recorded 2026-11-14; design needs a
grilling round before implementation.

Owner notes, verbatim:

> For CWs I would not reuse reason. Should open like for blocking
> tags: existing CWs we loaded, and option to add new one. CW should
> not [have] spaces. Author contains weird flag options (missing
> source, outdated, well sourced, good faith). We should [in] some
> place see all flags about people we received — will allow us to do
> further decisions (this guy flagged for harassment: block/unblock,
> agree/disagree). Also flagging needs to be more interactive: if you
> flag [an] author [for] harassment you should be able to select which
> posts/comments it concerns (open window with all posts/comments and
> ability to select them).

## Tickets

- [01-cw-picker-like-tag-blocking.md](issues/01-cw-picker-like-tag-blocking.md)
- [02-flag-vocabulary-cleanup.md](issues/02-flag-vocabulary-cleanup.md)
- [03-person-flag-inbox.md](issues/03-person-flag-inbox.md)
- [04-interactive-evidence-selection.md](issues/04-interactive-evidence-selection.md)
- [05-flagger-influence-gate.md](issues/05-flagger-influence-gate.md)
- [06-flagger-roster-and-details.md](issues/06-flagger-roster-and-details.md)
- [07-profile-moderation-tab.md](issues/07-profile-moderation-tab.md)
- [08-local-only-mutes.md](issues/08-local-only-mutes.md)

The backend already carries the semantics these UIs need: the
open value vocabulary (any `cw-<category>` blurs at the applied tier,
cw.go), person flags with the acting set + agree/disagree votes
(person_block.go), and the per-post flag surface.

## Grill topics (before building)

- The CW picker's "existing CWs we loaded": loaded from where — this
  node's seen labels only, or the starter set + seen? Cap?
- Interactive evidence selection: multi-target flags exist (post +
  author + media in one sheet submission); the selected posts/comments
  fan out as multiple flag events with one reason, or a new
  "flag bundle" shape?
- Person-flag inbox ordering: most-trusted-flagger first? Unresolved
  (no agree/disagree vote yet from this viewer) first?

## Settled (grilling 2026-11-14, rounds 1–2)

- **CW picker (01)**: the vocabulary is this node's seen cw-label
  values (distinct, most-frequent-first, capped 8) with the three
  starter categories pinned at top — local truth, no global registry.
  Add-new input normalizes (trim, lowercase, spaces→dashes). On
  collision with an existing category: **silently auto-select the
  existing chip** (no "already exists" text — the owner called it
  redundant); one category never exists twice.
- **Person-flag inbox (03)**: a **Flags tab in the notification
  center**. Row: flagger (with viewer's trust), value, standing block
  state, actions Agree/Disagree (8825 vote) + Mute/Unmute (personal,
  tally-independent). Order: unresolved-first (no viewer vote yet),
  then most-trusted flagger. Cap 30 rows. **Vote semantics: one vote
  per flag, latest wins** — the replaceable-event shape; re-casting
  flips the evidence, never stacks it; verify the vote ingest honors
  latest-valid-revision per rater and the row renders its state from
  it.
- **Evidence selection (04)**: fan-out, no bundle event. Cap 10
  selected items. The submit button states the count ("Flag author +
  4 posts for harassment").
- **Vocabulary cleanup (02)**: unchanged from the ticket — remove
  missing-source/outdated/well-sourced/good-faith from the sheet
  (they remain valid wire values; this is UI grouping).

## Settled (grilling 2026-11-17, rounds 1–2 — trusted-flagger management)
Owner's vision, verbatim: "list of people affecting us, and slider that
will disable/enable that. If you open it you get more granular control
for tags. You also can click details and see there which posts they
flagged and it affected us. This should also be shown in the profile
detail in new moderation tab."

- **Scope (Q1)**: one roster covers all three flagger kinds — post
  labels, person labels, media labels. One flagger, one row; no kind
  split into separate screens.
- **"We accept their flagging" (Q2)**: the organizing question is
  effective influence (flags currently acting on this viewer via the
  tally), not votes cast; per-flag rows show the viewer's own vote.
- **Mechanism (Q3)**: flagging-specific exclusion — a **hard local
  gate**. Excluded flagger's labels contribute zero evidence
  (post tallies + FeedEffects, person-label trusted split, media-label
  trusted split). General trust, feed ranking, wiki, ratings are
  untouched. Facts: `rating.setTrust` on the `flag`/`flag:<value>`/
  `flag:tag/<tag>` axes exists but lean-0 is pruned *absence* (falls
  back to the overall leg) — an honest "off" needs the gate, not the
  axis write.
- **Control shape (Q1 r2)**: **binary Switch**, not a continuous
  slider. Master switch = everywhere; expanding the row exposes
  per-tag switches **only for tags where that flagger has held flags**
  (that is where they can act — Q2 r2). No per-value scoping in v1.
- **Locality (Q3 r2)**: exclusions are **local-only** (protected local
  state), never published. Owner, verbatim: "we should not publish
  mutes" — the kind:10000 mute publication goes too (ticket 08).
- **Roster membership (Q4 r2)**: every flagger the node holds labels
  from, ordered by impact (acting-flag count desc, then flagging
  standing); rows with active effects carry a visible marker. Rows
  show fetched avatar + name, are clickable to the Shelf.
- **Trust display (Q6 r1)**: overall trust **and** flagging standing
  (the `flag` axis — note today's row-level `flaggerTrust` is overall
  trust only; `currentFlagTrust` is the flag-axis read), plus per-tag
  breakdown on expansion.
- **Notifications (Q5 r1)**: notification-center Flags tab keeps the
  quick agree/disagree triage; it links to the roster screen. Roster
  screen reached from settings (moderation section) + menu sheet.
- **Profile (owner addition r2)**: the flagger **detail** view (their
  cast flags + effects + the same controls) is also embedded as a new
  **Moderation tab on the profile screen**.
- **Backend gap (scouts 2026-11-17)**: no exclusion mechanism, no
  by-labeler aggregation (indexes `idx_person_labels_labeler` /
  `idx_post_labels_labeler` exist; media labels analogous), no
  per-flag acting-state-by-labeler read. New: gate + storage,
  `flaggerRoster` read, `flaggerDetail` read, exclusion ops.

## Moderation hardening — audit 2026-11-18 grilling

Findings: [.scratch/audits/2026-11-18-moderation.md](../audits/2026-11-18-moderation.md)
(H1–H5, M1–M8, Low). Mechanical, no decision: M1 inbox ordering
(settled ticket-03 order over `created_at DESC` + vote-split display),
M3 contribution-weight display on inbox/profile tab, M8 one
rehydrate + one exclusion load per feed page, hiddenLog spec's
"unflag" name resolved with the retraction ticket.

### Settled (round 1, 2026-11-18)

- **H1 counter-evidence**: full symmetric W — disagree votes add
  `Discount(voterTrust, W:1)` to the (post, value) row; rows become
  two-sided opinions; un-apply directly reachable.
- **H2 blends**: both legs (value shrink, domain blend) confidence-weighted
  c = 1−u; constants re-cut, absent legs stay whole.
- **H3 BoD**: apply tier requires ≥1 scored-belief carrier AND BoD mass
  capped at half the row's evidence; BoD can still reach prompt alone.
- **H3b prompt budget**: per-flagger budget on surfaced prompt rows;
  overflow = one aggregate row linking to the roster.
- **H4 transparency**: applied-tier hides enter `hiddenLog` (value, carrier
  count, trust, postLabels link) and the feed hidden summary.
- **H4 override**, owner verbatim: "show anyway and then ask if you
  agree/disagree with hide" — reveal flows into a vote on the acting flags
  (H1's mass path). Persistence shape: round 2.
- **H5 retraction**: NIP-09 kind:5 naming the label event, honored like
  rating's `ingestDeletion`.
- **H5 decay**: 180-day half-life on label evidence, rating/decay.go
  convention.
- **M6 domain leg**: blend across all the post's tags (c-weighted per H2).
- **M5 + Low effect prefs** (owner verbatim: "we should add option to
  settings nsfw -> blur, hide, do nothing. Maybe it should also be per feed
  so you can create nsfw only feeds") — per-effect/per-value preference
  set; per-feed scope: round 2.
- **Low cross-camp**: display hint only on applied/prompt rows; no
  structural gate pending M2.
- **Home**: hardening lands here as tickets 09+ (round 2 numbers the
  bundles).

### Settled (round 2, 2026-11-18)

- **M2 independence**: adopt now, owner clarified on the fast-response
  concern — the discount is not a vote threshold; a lone trusted flagger
  applies unchanged (no co-flaggers to discount against; thin-history floor
  = 1). Only correlated rings shrink.
- **Vote-to-row mapping (M4 follow-up)**: both directions — own agree = full
  R unit on the row, foreign agree = `Discount(voterTrust, R:1)`, disagree
  symmetric W. Vote = unpersisted assertion, flag = persisted assertion; the
  agree label-row write is removed (ticket-02's "applies for the voter" was
  UI semantics, owner-confirmed misinterpretation).
- **Effect prefs scope**: per-value effect table (hide/blur/none per value),
  global in v1; per-feed nsfw-only feeds = follow-up ticket.
- **H1 gate interactions**: exclusion gates votes too (excluded flagger's
  disagree = zero); a retracted flag's R mass leaves the row while votes
  cast on it persist as facts, discounted by voter trust at read.
- **Defaults**: prompt budget 3 rows/flagger (overflow aggregates),
  independence min shared history 5 (CoRatedStats convention), vote mass
  unit 1.0 re-cut per convention.
- **Bundling**: nine tickets 09–17 as proposed (see round-3 record).
- **Show-anyway**, owner verbatim: "depends on if you agree or disagree.
  If you agree blur if you disagree dont blur and remove the label
  locally." — reveal flows into a vote; disagree removes the label's local
  effect. Exact semantics (deterministic local suppression vs tally-driven;
  agree-on-hide target effect): round 3.
- **Bundling**: nine tickets 09–17 as proposed (renumbered after round 3 —
  see the final list).

### Settled (round 3, 2026-11-18) — session closed

- **M7 self-attested skill**: delete the act-count self-write from
  `applyVote`. Voter standing accrues from ticket-14 alignment scoring,
  **extended**: voters are also scored against tag-trust comparisons before
  the viewer casts their own vote — this deliberately reverses ticket 14's
  no-implicit-verdicts ruling. Accepted tradeoff, on the record: implicit
  scoring manufactures echo-chamber reinforcement (votes aligned with the
  circle's lean raise standing, which strengthens the lean). Mitigations
  for the ticket: implicit alignment accrues at reduced mass (re-cut, not
  shared), and the network-resilience echo-chamber scenarios
  (ticket 06) must cover it. Self-labels untouched (they already apply
  outright).
- **Show-anyaway disagree**: suppress + vote — the disagree publishes
  (W mass for everyone) AND the (post, value) label deterministically stops
  acting for this viewer regardless of the tally, exclusion-gate precedent.
- **Show-anyaway agree**: keep effect — agree confirms the current effect;
  a hidden post re-hides after the prompt, a blurred one stays blurred.
- **Trusted-voter vote mass (ticket 09 clarification)**, owner: "if our
  trusted flagger votes on some flag it should be as if they themselves
  casted it" — already true in the settled mapping: a flag and a vote from
  the same person enter the row identically (`Discount(trust, {R:1})` on
  both; full trust → R = 1.0, numerically the own-vote unit). Owner
  confirmed **proportional** scaling for partial trust (no step to full
  unit at any belief mass) — the Def 14.6 rule flags already follow.

All frontier questions answered; no open branches.

### Final ticket list (renumbered after M7's ticket was dropped)

- **09** tally counter-evidence + vote semantics (H1 + M4 + M7: symmetric
  vote-to-row mass, no own-label-row write on agree, exclusion gates votes,
  retraction leaves votes as read-time-discounted facts; act-count
  self-write deleted, alignment extended to tag-trust comparison)
- **10** confidence-weighted blends + all-tag domain leg (H2 + M6)
- **11** BoD believer gate + half-cap + per-flagger prompt budget (H3)
- **12** applied-hide transparency + show-anyaway flow (H4)
- **13** label retraction (NIP-09 kind:5) + 180-day evidence decay (H5)
- **14** per-value effect preferences, global v1 (M5 + Low prefs;
  per-feed nsfw feeds = follow-up ticket)
- **15** independence discount on tallies (M2, min shared history 5)
- **16** mechanical: inbox settled ordering + vote split (M1), contribution
  weight display (M3), one-rehydrate-per-page feed pass (M8), hiddenLog
  "unflag" name cleanup
