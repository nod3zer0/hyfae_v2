# 02: Refinement tier — the design questions the middle surface must answer

Type: grilling
Status: superseded
Blocked by: 01

This ticket assumes issue 01's likely answer (refinement as the next track,
scoped to stance-annotated comments). It is where the tier stops being a
vision-tier and becomes a buildable shape: the schema, the rendering, the
escalation symmetry, and the deliberate not-builds.

## Round 2 (claim after 01 resolves; if 01 picks otherwise, park this)

❓ **Q1** - **stance is stored how: tag on the comment event vs column on
the comment row**: stance needs to survive ingest and be queryable ("all
disputes of root X"). Options: (a) a NIP-22-style marker tag on the
comment event (wire-native: any client can read stance without our
schema); (b) a column in the v3 comments table derived at ingest from the
tag (query simplicity; wire is the source of truth regardless); (c) a
sibling label event (kind:1985, the moderation-module route). (c) decouples
stance from comment-author — strangers could assert stance about other
people's comments, which the tier does not need and must not casually
permit.

➡️ Recommendation: **(a) as the wire + (b) as the read model** — a
`stance` marker tag in the comment event (values exactly the CITES
`meta.basis` set: supports / disputes), derived at ingest into a nullable
column. Null = plain reply (the default today). This keeps comment ingest
as the single source of stance truth and makes the topic-graph Edge
projection a mechanical re-read of the same tag later.

❓ **Q2** - **what does "grouped under the root" mean concretely in the
post screen**: today a post's thread shows replies as a flat
chronological list. The tier's *rendering* decision: (a) a section header
above the reply list with "N dispute · M support" counters and a two-
column/two-tab split when counters are nonzero; (b) an inline banner only
when disagreements exist, expanding into the split; (c) full grouped view
always. The escalation promise is "the debate accumulates under the
claim"; that means at minimum that disputes must be *findable* from the
root post without scrolling the whole thread.

➡️ Recommendation: **(a) with the split collapsed by default when both
counts are small** (≤3 total: just render the two-section list anyway; ≤3
items is not a debate). Counters come from the same ingest-derived column
as Q1; ordering inside a section is existing WoT-ranked (the post screen
already ranks by tag-scoped trust; nothing new to invent).

❓ **Q3** - **do citations/sources enter the tier now**: the vision's
refinement description includes "for/against, sources, counter-evidence."
A citation = a link or quoted event the commenter offers as evidence.
Options: (a) citations are just content (markdown links in the comment
body — zero schema); (b) citations are imeta attachments (the media plane
already parses them); (c) citations are a structured tag (`cite` tag with
URL/event id, derived to a column) so the wiki-write-up step later can
lift them mechanically. (c) is the only one that lets the eventual wiki
article's source list be drafted from the thread without a human re-
reading every comment.

➡️ Recommendation: **(c) but read-only in the first ticket-set**: the tag
+ derivable column land with stance (cheap, one ingest rule); the
compose-side UI offers "add a source" as a single optional text field
that just stores the tag; lifting into wiki drafts is the write-up
friction ticket's problem (issue 05's Q3), not refinement's. The honest
reason to put the tag in now is that stance-comments with sources become
unupgradeable data the moment the first one is published without
structure.

❓ **Q4** - **does the contestable/experiential content marker belong to
refinement, and if so is it the compose "Add intent" widget's actual
payload**: the vision distinguishes contestable claims (debate machinery
applies) from experiential posts (no machinery). Today the compose screen
has an "Add intent" affordance (`twitter_compose_screen.dart:598-634`)
that sets `_intentX/_intentY` and — per the fact review — pins nothing
into the post model. Options: (a) the intent widget becomes the
contestable marker (one boolean-ish tag on the post event; feed filters
and the presence/absence of the counters in Q2 read it); (b) the marker
is a rating-derivative (posts above some dispute-volume threshold are
treated as contestable regardless of author intent); (c) no marker —
refinement UI always available, it self-selects.

➡️ Recommendation: **(a), and the widget's axes collapse to the boolean**
— an author-declared "this is a claim" flag (`claim` marker tag) the
compose intent toggle now actually emits. Author-declared because only
the author knows if they're inviting scrutiny; (b)'s volume-derived
reading is a later feed-quality experiment and (c) abandons the
experiential side of the vision. The existing 2D intent UI is dead
gesture until then either way — collapsing it here is the honest fix.

## Open questions (recorded, for later rounds)

- Nested pro/con trees (replies to stance-comments carrying their own
  stance): allowed-but-not-rendered-specially in the first ticket-set;
  whether they rank inside the parent's section or flatten to the root is
  a second-round rendering question.
- Does a stance-comment feed the commenter's *own* trust of the root's
  author (180-degree flip of the existing direction, where ratings of
  your posts score you): no for now — the rating engine's quality-only
  per-tag walk is load-bearing elsewhere; revisiting is an issue-03/Q3
  conversation.

## Answer

**Superseded by main-functions-readiness** (2026-09-29): with the
next-track question answered by the readiness map, the refinement
tier is not selected as the next track. Its stance-annotation
question may return as a ticket under a future effort; nothing here
was decided. The escalation-tail ticket that blocked on this
(05) is re-charted unblocked as main-functions-readiness issue 07.
