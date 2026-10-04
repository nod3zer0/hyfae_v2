# 03: Tag block-mute — the missing exit

Type: grilling
Status: resolved

## Question

A test user who hits an unwanted tag in their feed has no exit except
unsubscribing from everything: there is no tag block/mute op anywhere
(topic, post, relay modules), and the frontend's moderation sheet
self-documents as report-only by decision ("block/mute has no op").

Decide the way forward:

- **Backend**: a blocked-tags store (local-only verdict, like
  relay.set_enabled's disabled flag) with an op shape — where does it
  live (post module? topic module? a follow-module sibling?), and what
  does it affect: feed assembly (the pump's subscription plan and the
  client-side feed merge), the discovery ring, tagCounts' chip rail,
  retention scope?
- **Frontend**: where does a user block a tag — long-press on the tag
  chip, the moderation sheet gaining its documented missing half, the
  feed filter sheet? Where do they see and undo their blocked list?
- **Relation to moderation labels**: a blocked tag is a *personal*
  verdict; a flag is a *social* one. Keep them strictly separate (no
  signal event, no tally contribution) or wire the block into the
  moderation signal fabric?

Ship-blocking by the settled triage: no test user should be trapped in
a feed they cannot shape.

## Comments

## Answer

**Resolved 2026-10-04, two grilling rounds (user answered every
question):**

**1. One verb: "block", strong semantics.** Remove from everywhere:
feeds, discovery ring, chip rail, retention scope; unpins the tag if
pinned. Pinning and blocking are mutually exclusive (the user's
answer to round 1 Q5, restated flat in round 2: "pinning and blocking
is mutually exclusive"). No mute tier — a softer verb can graduate
later if a need shows; starting with two is speculative generality.

**2. Op lives in the post module.** `post.blockTag` /
`post.unblockTag`, local-only verdict (no signal event, like
relay.set_enabled's disabled flag), the blocked list riding on
tagCounts rows (a `blocked` field). Every consumer of the verdict is
a post-module read (feed, discoveryFeed, tagCounts), so the store
sits where the reads are — the topic module is social signal on
tags, which this personal verdict deliberately isn't.

**3. Storage-level, not read-time — the user's override of my
recommendation.** A post carrying a blocked tag is never stored, and
its other tags don't matter ("If it contains blocked tag its
blocked"). The gate sits at the single funnel every ingest path
passes through (note-save layer / shared ingest helper — exact spot
verified while building), so subscription delivery, wantlist
answers, relay queries, and discovery ingest all reject uniformly.
The search module's tag scope excludes blocked tags too (no
advertising a banned tag).

**4. Purge on block, with one exception.** Blocking a tag deletes
every held post carrying it, comment trees included (comments carry
their root's tags — coherent totality). EXCEPTION (the user's round-2
addition): **content created by this user survives the purge** —
one's own posts are not collateral of one's own verdict, the same
"the user's own acts survive the block" rule the one-off fetch
follows. A later re-block after unblock purges again (the fetch
exception does not outlive the verdict).

**5. Lossy unblock.** Nothing carrying a blocked tag is stored
during the block, so unblocking starts the tag cold — it refills
only through the normal wantlist/backfill machinery when visited,
exactly like a freshly pinned tag. No retroactive catch-up.

**6. Frontend: two entry points, one home for undo.** The moderation
sheet gains its documented missing half (a "Block this tag" section
listing the post's tags) AND long-press on a tag chip in the post
card and the rail (the fast path). The tag browser is the single
home for the blocked list: blocked tags as struck-through rows with
an unblock action, beside pin/unpin management. Settings stays out.

**7. Dead references get a rescue dialog, not a tombstone.** A
blocked-tag post can still be referenced (reply notification,
repost, pasted id). Clicking the reference opens a dialog naming
the tag ("This post is under the blocked tag #x") with "Fetch it
anyway" (one-off; the post and its comment tree are STORED — an
explicit user request outranks the standing verdict) and "Unblock
#x and fetch", plus dismiss. One dialog shape works identically
wherever the dead reference appears.

**Map impact**: no tickets newly surfaced; the search-module
exclusion (3) is a small rider on this ticket's implementation, not
a new decision. Ticket 08 (aliasing) is unaffected — blocked-tag
matching is by exact tag string, and vocabulary splits are already
that ticket's subject.
