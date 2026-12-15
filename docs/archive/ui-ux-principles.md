# Hyfae — UI/UX Principles (historical)

> **Historical design study.** References to Twitter/Reddit/Wiki/Market/Bazaar
> describe an older app, not the current `feed`, `dm`, `profile`, `network`,
> `notifications`, `search` and `settings` surfaces. Keep the durable
> principles (honest trust signals, no passive fake controls, approachable
> posting) but do not implement retired wiki flows from this document.
> Current UI requirements are in [`../agents/design-doctrine.md`](../agents/design-doctrine.md).

Companion to `docs/archive/product-vision.md`. That doc defines the three surfaces
(idea space → refinement → wiki) and WoT's role as a filter, never a gate.
This doc translates that into interface rules, and audits the current
Flutter UI (`frontend/lib/`) against them — the current UI predates the
vision and was built module-first (Twitter/Reddit/Wiki/Market/Bazaar as
parallel, equal-weight tabs), so several things need rethinking, not just
polishing.

## Principles

### 1. Idea space must stay approachable — never a courtroom

Casual/experiential posts (a festival photo, "I was there") should not look
or feel like they're being put on trial. Trust affordances on this kind of
post should be quiet and easy to ignore; they should not be quiet and easy
to ignore on a contestable claim (a news article, a research claim). The UI
currently treats every post identically — same card, same trust affordances,
regardless of whether it's a claim or a moment. There is no visual signal
telling a user "this one invites scrutiny" vs. "this one doesn't."
**Rethink**: the post card (and the compose flow) should let/ask the author
mark a post as a claim vs. a moment, and render trust UI accordingly —
prominent on claims, minimal on moments. This doesn't need a rigid taxonomy;
even a lightweight default-on-heuristic (does it link an article / quote a
statistic) with a manual override is enough to start.

### 2. WoT is signal, not gate — and the UI must not lie about which one it's doing

A trust score may re-rank what's already visible, or offer a "collapse if
you want" affordance — but it must never silently decide what a user does or
doesn't see, and it must never be automated set-dressing that isn't real.
Concretely: `reddit_feed_screen.dart:56-63` renders a permanent **"Sorted by
WoT" chip**, but `RedditFeedController` never actually sorts by `wotScore`
(`reddit_providers.dart:141-146` — posts are kept in server order). That's
not a minor bug, it's a UI making a trust claim about ordering it doesn't
back up — exactly the kind of thing that erodes trust in the trust system
itself. **Rethink**: either implement real WoT-weighted sort behind that
chip and make it a toggle the user controls (matches the WoT-integration
plan's Phase 1 design, sort as opt-in not implicit), or remove the chip
until it's real. Never ship a passive-looking control that claims active
behavior.

### 3. Escalation is a visible, first-class, low-friction action

Moving content up a tier (idea → refinement, refinement → wiki, or a casual
post → a wiki tip/clip) is the core mechanic of the whole product thesis —
it should not be buried behind a generic action sheet. Today it's
`AddContextSheet`'s third tab, labeled "New Article," reached via a
low-visibility "Add Context" entry point on the post card
(`twitter_post_card.dart:497`, `reddit_post_card.dart:188`). Nothing in the
UI communicates that this is *the* mechanism for building the network's
memory — it reads as a minor annotation feature. **Rethink**: give
escalation its own clearly-labeled, always-visible affordance per content
type ("Turn into wiki article" / "Start a refinement thread"), not a tab
inside a context-notes sheet.

### 4. The escalation step must be near-free, not a blank page

This is the single open design question flagged in the product vision: wiki
writing is high-effort/delayed-reward, tweeting is zero-effort/instant-reward,
and that asymmetry is why sensemaking tools historically fail to get written
up even when the debate was good. The good news: **the fix is half-built and
disconnected**. `WikiEditScreen` already has `boundPostId`/`boundPostSnippet`
params with a "Bound to post: …" UI (`wiki_edit_screen.dart:217-249`), but no
call site ever passes them — it's dead on the input side. Meanwhile the
actual "New Article" flow in `AddContextSheet` (lines 132-161) calls
`wikiCreateFromPost` directly and bypasses `WikiEditScreen` entirely, so the
user never even sees a drafted starting point. **Rethink**: route "New
Article" through `WikiEditScreen` with `boundPostId` wired up, and have the
initial draft body pre-filled from the source post/thread content rather
than blank. This is the single highest-leverage UI change relative to the
product vision — it turns an already-designed-but-orphaned code path into
the frictionless write-up lever the vision explicitly calls for.

### 5. Refinement has to actually exist as a distinct structure, or the three-tier thesis is invisible

Right now "boards" (Reddit module) is the closest thing to the refinement
tier, but its comments are a **hardcoded 5-item demo list**
(`reddit_post_screen.dart:24-30`) with no live fetch, flat (not threaded)
beyond a cosmetic `depth` indent, and "Rate"/"Reply" actions that only pop a
`SnackBar` (`RedditCommentWidget`). There's currently no structural
difference between "a reply in idea space" and "a refinement" — both would
just be flat text replies if wired up as-is. **Rethink**: refinement needs a
visibly different interaction shape from an idea-space reply — e.g. a
for/against stance tag, a required source/citation field, or a comparison
view — something that makes it obvious to a user that they've moved from
"reacting" to "arguing a case." Without that, users have no way to
distinguish the tier they're in, which defeats the point of having tiers.

### 6. One connected graph, not five parallel silos

The nav bar presents feed / boards / wiki / market / bazaar / chat / profile
(`app.dart:76-178`) as co-equal, unrelated destinations. Nothing in the chrome
shows lineage — that a wiki article came from a specific thread, or that a
board debate spawned three competing wiki forks. **Rethink**: surface
lineage in-place rather than only in a separate DAG inspector
(`wiki_revision_screen.dart`) — e.g. a wiki article shows "started from
[this post]" inline, and a hot idea-space thread that has already been
escalated shows a "3 wiki articles cite this" affordance, so the connective
tissue between tiers is visible from wherever a user happens to be, not just
to someone who goes looking for it.

## Things that are already right, keep them

- **Passive-only WoT displays are fine as-is**: `WotBadge`/`WotScoreBadge`
  (plain colored score) and `ContextListWidget`'s in-list sort of *attached
  context notes* by `wotScore` (`context_list_widget.dart:18-20`) are exactly
  the "filter, don't gate" pattern — they reorder or annotate something
  already fully visible, nothing is hidden. Don't "fix" these; extend the
  pattern.
- **`AggregatedContextBox`** ("N users in your network rated this as X") is a
  good passive-trust pattern worth reusing for principle #1's claim-vs-moment
  distinction — it's already trust-as-context, not trust-as-verdict.
- **Stories** are a legitimately good home for pure-presence content — keep
  ephemeral, keep light on trust chrome. Don't be tempted to add scoring
  here just for consistency with Twitter/Reddit cards.

## Out of scope for this doc

`market` and `bazaar` being two structurally similar, largely parallel
marketplace modules looks like accidental duplication rather than a
deliberate design choice, but it's orthogonal to the idea/refinement/wiki
thesis — worth a separate cleanup pass, not addressed here.
