# Shelf, tag-based related posts, and post Mentions

**Status:** ready-for-agent

## Problem Statement

Users want to share something they found interesting — a book, video, manga,
website, or fact — along with their own thoughts, the way they already can
with any tagged post. But right now there's no way to:

- See what a specific person has posted, narrowed to a topic you both care
  about, after noticing one of their posts.
- Discover other people's posts about the same thing without already knowing
  the right tag, or having their content buried in a general timeline.
- See who in your own trust network has already engaged with a topic before
  you post about it, so your post lands in a conversation rather than a void.
- Put a new post explicitly in context with something specific someone else
  (or you) posted earlier, the way you'd link a source when writing, rather
  than relying on a shared tag alone to imply the connection.
- Trust that these discovery mechanisms surface people worth listening to
  first, rather than an undifferentiated firehose of anyone who used the same
  tag, including bots and low-effort spam.

## Solution

- A **`Shelf`**: a person's public activity page, filterable by `Tag`.
- An automatic, `Tag`-driven **related-posts rail**: shown live while
  composing a post (as tags are added) and on the published post, listing
  other posts sharing a tag (or an `Alias`-linked tag), scoped to people the
  viewer `Follow`s, ranked by trust so credible, followed voices surface
  first.
- **`Alias`**: a trust-weighted declaration that two tags name the same
  community (e.g. `#dune` / `#dune-herbert`), consulted by both `Shelf` and
  the related-posts rail so near-duplicate tags don't fragment discovery.
- **`Mention`**: an inline, plain (no-stance) reference from one post to a
  specific other post (`[[post x]]`), scoped to exactly one per post for v1.
  Mentioning a post notifies its author and adds a visible "N posts mention
  this" panel on the mentioned post, reusing existing inbox-relay delivery
  and the existing in-app `Notifier` — no new delivery mechanism.
- No new content type: the shared book/video/manga/fact stays a plain
  `Idea space` post, tagged normally — there is no canonical `Work` object,
  deliberately, since nothing in the network has authority to curate one.
  "Spark debate" reuses existing `Comment`/`Escalation` as-is; no new debate
  structure.

## User Stories

1. As a user, I want to post about a book/video/manga/website/fact with my
   own thoughts, tagged normally, so that it's discoverable the same way any
   other tagged post is.
2. As a user, I want to click into another user's `Shelf`, so that I can see
   everything they've posted.
3. As a user, I want to filter someone's `Shelf` by a specific tag, so that I
   can see just what they've said about a topic I care about, not everything
   they've ever posted.
4. As a user, I want to see other posts sharing a tag with mine appear below
   the post as I'm typing it, so that I can see who else is already talking
   about this before I even publish.
5. As a user, I want that same related-posts list to keep showing on my post
   after I publish it, so that readers can jump to other posts on the same
   topic.
6. As a user, I want the related-posts list to be scoped to people I follow,
   so that I'm not shown strangers, bots, or spam.
7. As a user, I want the related-posts list ordered by how much I trust each
   author, so that the most credible people I follow surface first.
8. As a user, when a post carries multiple tags, I want an author who is
   highly trusted under just one of those tags to still rank well, so that a
   recognized authority in one of my interests isn't buried for being a
   stranger in another.
9. As a user, I want tags that mean the same thing but are spelled
   differently (`#dune` vs `#dune-herbert`) to still connect posts together,
   so that a spelling difference doesn't silently fragment a conversation.
10. As a user, I want to declare that two tags mean the same community, so
    that I can help fix fragmentation I notice.
11. As a user, I want my `Alias` declarations to matter more when people
    trust me, so that a stranger's random or bad-faith alias claim doesn't
    pollute everyone's tag-matching.
12. As a user, I want to reference a specific earlier post from within a new
    post (`[[post x]]`), so that I can put my new post in explicit context
    with something specific, not just a shared topic.
13. As a user, I want to search for and select the specific post I mean when
    I write a `Mention`, so that I don't have to know or type its raw ID.
14. As a user, I want to be limited to one `Mention` per post for now, so
    that composing and reading a post stays simple while this feature is
    proven out.
15. As a user, I want to be notified when someone mentions my post, so that I
    discover engagement with my content even if I'm not watching every tag.
16. As a user, I want that notification to actually reach me over the
    network (not just work if I happen to already be subscribed to the
    mentioner's tags), so that mentions work regardless of whether our
    interests otherwise overlap.
17. As a user, I want anyone reading the mentioned post to see that it's been
    referenced elsewhere ("N posts mention this"), not just have the author
    privately notified, so that other readers can also follow the
    connection.
18. As a user, I want a `Mention` to carry no stance (agree/disagree) by
    itself, so that referencing something doesn't force me to take a
    position on it just to link it.
19. As a user, I want to still be able to comment on and debate any post
    (mine or someone else's) the normal way, so that mentions and tags are
    additive to discussion, not a replacement for it.
20. As a user, I want the existing low-quality-rating-nudges-an-improvement
    and disagree-nudges-a-reply mechanisms to apply to these posts exactly
    like any other post, so that I don't need to learn a separate set of
    behaviors just because a post is about a book or video.
21. As a developer, I want `Shelf` and the related-posts rail built without
    a first-class canonical object for "the book/video" itself, so that no
    part of the system implicitly assumes a moderation authority that
    doesn't exist in this network.
22. As a developer, I want the related-posts rail to work off already-local
    data, so that it doesn't require new network-fetch or prefetch machinery
    to ship.

## Implementation Decisions

- **`post` module (`backend/pkg/v3/modules/post`) gains three new
  operations** alongside the existing `create`/`feed`:
  - `shelf`: lists a specific author's posts, optionally filtered by tag.
    Backed by a new `repository.NoteRepository.ListByAuthorAndTag` method,
    symmetric with the existing `ListByTag`, rather than filtering
    `ListByAuthor`'s full result in memory.
  - `related`: given a post's tags, returns other posts sharing a tag (or a
    tag in the same `Alias` group) authored by someone in
    `social.FollowGraph.Following(self)`, ranked by the **maximum** per-tag
    `Trust` score across any shared/aliased tag (not an average — an author
    who is a recognized authority in one shared tag should not be penalized
    for being unranked in another). Trust is looked up via a sibling-module
    call to `rating`'s existing `trust` operation (`ctx.Module("rating")`),
    not a new WoT surface. This is a distinct ranking rule from `rating`'s
    own `averageTrust` helper, which exists to order a single post's direct
    friend-agreements and is not reused here.
  - `mentions`: reverse lookup — given a post ID, returns every post that
    mentions it (the backlinks panel).
  - `create` is extended to accept an optional single mentioned post ID. No
    UI/search mechanism for finding that post is specified here (out of
    scope for backend behavior); the operation takes an already-resolved
    post ID.
- **Mention storage and wire shape**: a `Mention` is carried as an `e` tag
  pointing at the mentioned post (marked distinctly from a reply's `e` tag,
  matching the `ReplyTo`/`NoteRef` precedent of reusing NIP-10-style tags
  rather than inventing a new kind) plus a `p` tag for the mentioned post's
  author. The `p` tag is what populates `network.Note.Mentions`, which
  `Note.Recipients()` already folds in — so `Rendezvous.GetPublishRelays`
  routes the post to the mentioned author's inbox relay with no new
  delivery code. A new repository method persists the mention edge
  (mentioning post ID → mentioned post ID) with a reverse index for the
  `mentions` operation's backlinks lookup.
- **Notification**: `handleCreate` calls `ctx.Notify.Notify` with a new
  notification type (e.g. `post.mentioned`), `For` set to the mentioned
  post's author, once the mention is persisted — the same pattern
  `friendship` already uses for its own notifications. This is purely the
  local, in-app alert once the event is received; it performs no network
  send itself.
- **`rating` module (`backend/pkg/v3/modules/rating`) gains `Alias`**, as
  two new operations alongside the existing tag-repair (`dispute`/
  `resolveDispute`), reusing the same signed-declaration shape:
  - `declareAlias`: publishes a signed claim that two tags name the same
    community.
  - `aliasesFor`: given a tag, returns every tag declared as an alias of it,
    each still tagged with its declarer so a caller (`post`'s `related`/
    `shelf`) can weight or discard a declaration by how much the caller
    trusts the declarer, the same way `friendAgreements` already orders by
    trust rather than blending it into the returned values.
  - Unlike tag-repair, `Alias` v1 has **no dispute/resolution flow**: a
    declaration is a soft signal weighted by trust at read time (matching
    `CONTEXT.md`'s "surfaced via similarity search," not a hard-consensus
    mechanism), not a claim that gets formally adjudicated. A
    dispute/resolution counterpart, symmetric to tag-repair's, is a
    plausible future extension but is not built here.
- **No new ingestion/prefetch work**: `post.Subscriptions()` already
  ingests every tagged `kind:1` event network-wide today, so the `related`
  operation's candidate pool is already local data — it is a pure read/rank
  query, not a fetch.
- **`Shelf` and `related` share one seam**: both are read operations on
  `post`, requiring no new module.

## Testing Decisions

- Tests exercise the same seam the code already uses elsewhere in this
  package: construct the module (`post` or `rating`) with an in-memory
  `Store`, `Notify`, and `Identity`, call the relevant `Operations()`
  handler directly, and assert on (a) the returned response and (b) what
  was actually persisted/notified as a result — never on internal SQL or
  private helper functions. `post_test.go` and `rating_test.go` are the
  direct prior art for this shape.
- `post` module: cover `shelf` (author+tag filtering), `related` (Follow
  scoping, max-trust-across-shared-tags ranking, `Alias`-expanded matching,
  correct exclusion of non-followed authors), `mentions` (backlinks lookup),
  and `create` (mention persisted, `Mentions`/`Recipients()` populated
  correctly, `Notify` called with the right `For`).
- `rating` module: cover `declareAlias`/`aliasesFor` (declaration
  round-trips, multiple declarers on the same tag pair, trust-weighting
  left to the caller rather than baked into the response).
- A repository-level test for the new `ListByAuthorAndTag` method and the
  mention-edge storage, matching existing repository test conventions for
  `ListByTag`.

## Out of Scope

- A first-class `Work`/canonical-object entity for the book/video/manga
  itself — rejected; no entity in this network has authority to curate one.
- Stance on a `Mention` (an `Intent`-carrying mention) — deferred; noted in
  `CONTEXT.md` as tentative future work, flagged as possibly adding
  unwanted friction to a casual reference.
- More than one `Mention` per post — deferred future work; v1 is
  hard-limited to one.
- Any new debate/discussion structure — `Comment` and `Escalation` are
  reused exactly as they exist today; nothing here touches them.
- Building or wiring the two-axis Trust Compass nudges (low-quality →
  propose-improvement, disagree → reply) described in
  `docs/product-vision.md` — that is pre-existing, separately-tracked,
  not-yet-built work this feature assumes but does not implement.
- `Alias` dispute/resolution (a hard-consensus counterpart to
  `declareAlias`, symmetric to tag-repair's `dispute`/`resolveDispute`).
- **Backfill bandwidth-prioritization.** Deciding which content to fetch
  first under real P2P bandwidth/resource constraints — weighted by
  `Follow`, explicitly subscribed tags, and tags recently read/interacted
  with, with a settings surface to tune it — is a real, named gap, but it's
  a separate, general-purpose concern living at a different seam
  (`backend/pkg/v3/network/backfill.go`'s gap-fill ordering, not the module
  `Operations` layer this spec touches). It's the requester-side analogue of
  the anti-amplification work already tracked as unbuilt in
  `docs/nips/content-requests.md` ("Layers 2-4: Planned, not coded") for the
  emission side. Recorded here explicitly so it isn't forgotten, but it
  should be its own future spec, not folded into this one.
- The implicit-`Subscription`-creation behavior (reading/interacting with a
  tag strengthens or creates a `Subscription`) noted in `CONTEXT.md` is
  related to the backfill-prioritization item above and is likewise out of
  scope here — this spec's related-posts rail needs no prefetching to work.

## Further Notes

- `CONTEXT.md` was updated over the course of this spec's design
  conversation with: `Shelf`, `Mention` (including its v1 single-mention
  scope and deferred `Intent`/multi-mention extensions), `Subscription`'s
  implicit-creation path, and clarifications distinguishing `Mention` from
  the wire-level `Mentions`/`Recipients()` field and `Notifier` from actual
  network delivery. Treat that file as the authoritative vocabulary for
  this work, not this spec's prose.
- Relevant existing ADRs: 0002 (module contract — the seam this spec
  builds on), 0008 (content and person trust — `rating.trust`, reused for
  ranking), 0009 (trust propagation — the `WoTEngine` behind it), 0010
  (flat tags, dual representation — what `related`/`shelf`/`Alias` all
  match against), 0011 (reuse-NIP-by-default — followed for `Mention`'s
  `e`/`p` tag reuse), 0019 (comments unify discussion — the precedent for
  keeping `Mention` stance-free rather than resurrecting `Refinement`).
- The naming distinction between `Mention` (a post-to-post reference) and
  the pre-existing `network.Note.Mentions` field (pubkeys addressed, for
  delivery routing) is easy to blur in conversation; the code should keep
  the operation/type names for the new feature clearly post-scoped (e.g.
  avoid a bare `Mentions` identifier in the `post` module) to avoid
  colliding with the existing field name.
