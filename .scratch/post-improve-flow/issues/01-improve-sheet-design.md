# 01: The Improve sheet as the post's context arena (design)

Type: design
Status: design recorded 2026-10-30 (owner decisions in; burndown to be
filed below as 02+)
ADR: 0034 (trust-weighted fact checks and per-viewer wiki resolution),
0035 (attached context federates on kind 30007), 0039 (trust as
evidence, opinion as view)

## Why

The Improve verb drifted. What it does today (`openWikiEscalation`,
both the post-card button and the low-rating nudge) is fork a NEW
article from the post, blind to every article anyone already attached
- the same action Add Context's "New" tab performs, while Add Context's
"Note" tab secretly posts a plain comment that is not the community
note at all. The thing the verb was for - escalate a post into the
community's shared, improving answer to it - is nowhere on the path.

Owner direction, verbatim in substance:

1. If contexts already exist from other people, Improve shows them
   FIRST: a list you can vote on (up/down) and fork.
2. You attach at most one context of your own; attaching another
   replaces it - enforced by (post id + attacher npub), which is the
   parameterized-replaceable address.
3. Contexts being wiki articles is where the distributed wiki's power
   shows: after you fork and improve one, your fork attaches as your
   context, and the community - votes, with the subjective-logic trust
   discount automatic - chooses whether it trusts your fork more than
   the original. No repo-style upstream permission gate on that path.

## Research: does the machinery work like that today?

Asked by the owner: "same mechanism in wiki should have been - check
if they work like this."

- **One context per person is already the wire and the storage.**
  kind 30007 carries `["d", postID]`, so NIP-33 makes relays keep one
  attach event per (attacher, post); local storage is
  `ON CONFLICT(post_id, attacher_pubkey) DO UPDATE` latest-wins
  (`repository/sql/queries/notes.sql` SavePostWikiContext, with the
  same-second caveat community notes already document). What is
  missing is only that the UI never TELLS the attacher this.
- **Voting on contexts exists, weighted, per viewer.**
  `community.vote` (kind 8823) verdicts on attached-article checks
  fuse into carrier-weighted tallies and prominent/plain/hidden tiers
  per viewer (ADR 0034); `post.getContext` already orders by tally and
  drops the viewer-hidden tier. `ContextListWidget` renders the vote
  buttons on the card today. "Up/down" maps onto valid/invalid with no
  new kind.
- **Version choice inside one article is exactly "community chooses,
  trust automatic."** `wiki.resolveCurrent` (ADR 0034, re-shaped to
  full subjective logic by lvp ticket 07) fuses endorse/debunk
  testimony discounted by the viewer's own trust opinions of the
  endorsers (Def 14.6 DiscountOpinion, projected probability,
  contested verdicts), and `kind:8822` broadcasts the revision each
  viewer honors, so the trust graph is public. No author's say gates
  it.
- **Across forks - competing article identities - there is no global
  winner, and that is correct.** A fork is a sibling article (its own
  author + d-tag, fork edge on the e-tag), and `resolveCurrent` is
  per-article by construction. The competition happens per surface:
  on a post, the attach-vote tallies above; in the delegates feeds,
  trending and the reader's own trust in each author. This is the
  design, not a gap: "which fork is right" is a question with a
  different answer per viewer, and the surfaces each answer their own.
- **The repo-like residue is merge requests, and it is optional by
  construction.** `wiki.respondMerge` requires the target author -
  upstream permission - but adoption is the explicit `Adopt` flag, and
  neither `resolveCurrent` nor the attachment tallies consult merge
  state at all. A merge request folds an improvement into a lineage
  when BOTH sides want that; it is not the canonization mechanism.
  The design below keeps it as the secondary, collaborative verb.

## Owner decisions (2026-10-30)

1. **Votes reuse the check-vote, no new kind.** `community.vote`
   valid/invalid with the existing tally/tier machinery is the
   up/down; copy may call it up/down, the wire and weighting stay.
2. **Fork attaches; the community, not an upstream author, sorts fork
   against original.** After publishing the improved fork, the flow
   attaches it as MY context on the post (replacing any I had), and
   the vote+trust machinery does the choosing. Research ask answered
   above: inside an article it already works this way; across forks
   the attach votes are the arena.
3. **One verb: Improve.** The Add Context sheet dissolves into the
   Improve sheet; its "Link"/"New" tabs become the sheet's attach-mine
   section; its "Note" tab (a plain comment in disguise) dies - real
   community notes stay on the prose-selection composer, which is a
   different verb with its own one-per-person story and is untouched.
4. **New effort dir `.scratch/post-improve-flow/`**, absorbing the
   Improve-related leftovers of main-functions-readiness 07
   (escalation tail): the "merge-hint" question IS this design, and
   `wiki.seedFromPost` is the attach-mine-new-article prefill this
   design finally wires.

## The design

**Improve sheet**, opened by the post card's one Improve verb and by
the low-rating nudge (the nudge's Improve button now lands here, which
is the linked-article routing next-horizon 05 wanted, without a
special branch):

- *The community's contexts.* `post.getContext` rows: article title,
  author, attacher with the WoT badge the card already uses, the
  viewer-local tally/tier, and the valid/invalid vote buttons. Vote
  state renders honestly from the same seam the card uses - a vote I
  already cast shows as cast (8823 is latest-verdict-wins; changing
  one's mind is one more vote, and the row reflects it on the next
  read).
- *Fork.* Per row: fork the PINNED revision (`wiki.fork` takes
  sourceRevisionId - the attachment's exact revision, so a later
  revision of the upstream never silently changes what I forked from)
  into the wiki editor. A row whose revision this node does not hold
  (backfill ordering: the reference outlives the fetch) shows the fork
  button disabled with the sentence why - copy never offers an action
  the engine would refuse, and "the article is not on this device yet"
  is a state, not an error.
- *Yours.* One slot. When empty: attach one of my articles (the old
  Link tab's search, scoped to articles I author) or write a new one
  seeded from the post (`wiki.seedFromPost` - its first call site).
  When filled: the same actions, with the replacement said in plain
  words BEFORE the commit - "This replaces the article you attached
  before" - because NIP-33 makes the old one vanish from relays the
  moment the new one lands, and a destructive replace in one tap is
  fine only when the sentence says so. Also an unattach of my own (the
  same replaceable event with the resolution "delete" semantics the
  kind allows - recorded as a burndown decision, not assumed).
- *After a fork publishes*, the sheet returns as its own success
  state: my fork attached as my context (the primary motion - the
  competitive path, sorted by votes and trust), and propose merge
  upstream offered as the secondary, collaborative verb (the
  author-gated path, for when both sides want one lineage). Neither is
  automatic.

**Verb map afterward** (post card): Rate, Thread, Improve, Repost,
Tags. The editor entry "new article from post" survives only inside
the sheet's yours-section, seeded by `seedFromPost`.

## Mechanism: what exists vs what this costs

Exists and reused unchanged: kinds 30007/8823 and their storage
rules, `post.attachContext`/`post.getContext`, `community.vote` and
AttachmentVerdicts, `wiki.fork`/`proposeMerge`/`respondMerge`,
`resolveCurrent`, the card's mute/tier filtering, `ContextListWidget`'s
vote affordance, `wiki.seedFromPost` (backend op, never called).

New work the burndown cuts:

1. **getContext rows must carry their verdict state.** Tallies and
   tiers today only steer ordering inside the handler; the sheet needs
   per-row tally/tier (and the viewer's own vote, to render cast
   votes) on the wire. One response-shape change plus its readers.
2. **The Improve sheet itself** - the Flutter surface: list section,
   yours section, fork affordances, the post-fork success state, the
   replace sentence, the unattach decision.
3. **Verb fold and nudge routing**: delete the Add Context sheet,
   point Improve and the rating nudge at the new sheet.
4. `wiki.seedFromPost` wired as the new-article prefill (or deleted -
   that is the leftover ticket's exact question, answered here as
   "wire it").

## Boundaries

- Community notes (kind 30005, anchored quote, one per person) are a
  different annotation and out of scope; only the misleading "Note"
  tab that impersonated one is removed.
- No new wire kinds, no vote-kind change, no resolver change.
- resolveCurrent and merge requests stay as they are; this flow adds a
  surface where the existing community-choice machinery is what the
  reader touches, not a new mechanism underneath it.
- `post.getContext`'s per-row verdict wire shape (1) is the one
  backend burndown item; everything else is UI.
