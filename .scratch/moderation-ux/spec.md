# Moderation UX rework — CW picker, flag options, flag inbox, interactive flagging

Status: open — owner directions recorded 2026-11-14; design needs a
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
