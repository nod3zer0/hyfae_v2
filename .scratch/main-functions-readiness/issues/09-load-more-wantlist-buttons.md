# 09: Load-more buttons — the visible backfill trigger

Type: grilling
Status: claimed

## Question

The user's live-test note (2026-09-30, on the ticket-02/01 run): "we
need some button that will say load more posts on profile and load
more comments on posts which will then trigger the wantlist."

Today the wantlist backfill is invisible-labor only: scroll position
(the feed's ~300ms idle debounce near the end), the 2-minute tick,
and RecordHave's early sweep. On the profile and the post detail the
user sees the first page of held data and has no way to say "this
can't be all there is" — the trigger that exists on the feed (scroll
to the end → tag-range want) has no counterpart on the profile's
posts tab or a post's comment thread.

Decide the way forward:

- **Placement**: a "Load more" row at the end of the profile's posts
  list and the post screen's comment thread — trailing the content
  the way the feed's scroll trigger trails the last post. Does the
  notification center's backfill section (backfill_status_provider)
  double as the "fetching…" state for the button, or does the button
  show its own spinner?
- **Want shape**: what does the profile want ask for — the author's
  notes after the oldest held one (a tagless author+range want, which
  the current WantList authors+kinds expression carries), or the same
  capped-verbatim fetch the tag-range backfill uses? For comments:
  the post's ref-events want (ref-event tags) with a range, or ids
  the answering peer resolves from its own held thread?
- **The honesty ceiling**: same as name-search — reachable peers
  answer, the network at large does not owe an answer. The button's
  empty result state ("nothing more held by anyone reachable") needs
  the same framing as the search screen's "ask the network" copy.
- **Relationship to ticket 06 (relay robustness)**: relay coverage is
  the standing live-test pain; a load-more button that only asks
  peers doubles as a relay-independent recovery path and might
  deserve to ride with that ticket's testing.

Degraded today (the data eventually arrives via tick/sweep), but it
is the user's explicitly requested UX affordance — charted per the
live-test note rather than the triage bar.

## Comments

### 2026-11-07 — current contract check and first owner round

The original "no counterpart" premise is stale in one respect: empty
shelves and threads already have explicit network actions. The missing
affordance is specifically a trailing action after nonempty content.

**What exists now (cross-checked against the source, not inferred from the
old ticket):**

- An empty, unfiltered, other-author shelf offers **ask network**
  (`frontend/lib/modules/profile/profile_screen.dart:1654`). An empty
  thread offers the equivalent action
  (`frontend/lib/modules/twitter/twitter_post_screen.dart:736`). A
  nonempty shelf renders only its cards, and a nonempty thread renders
  only its reply tree. Neither has a trailing load-more row.
- The shelf action calls `post.feed` with `askNetwork: true`. Its backend
  calls `Backfill.RequestProfile(author, time.Now())`
  (`backend/pkg/v3/modules/post/post.go:2252`). `RequestProfile` calls
  `paginate`, which uses `ConnectionManager.Query`
  (`backend/pkg/v3/network/backfill.go:968,1505`). This is relay-first
  historical retrieval, not an emitted peer want-list, despite older
  comments describing it as the two-phase path.
- The shelf's ordinary read selects all locally held notes from the
  author, filters to kind 1 and the selected tag, sorts, and caps the head
  at 15. Neither `post.feed` nor its repository has an older-than cursor
  or a `hasMore` result. Therefore a trailing shelf button requires an
  older-page read contract as well as a network request; merely changing
  the 15 cap would show more recent held posts, not load older history.
- `comment.list` returns every locally held descendant oldest-first.
  There is no existing first-page cap to extend with local older pages.
  Its explicit network action calls `RequestReplies(root)`
  (`backend/pkg/v3/modules/comment/comment.go:340`).
- `WantList` supports IDs, authors, kinds, topic tags, referenced events,
  referenced pubkeys, inclusive `Since`/`Until`, and `Limit`. Filter
  dimensions AND together, values within a dimension OR together
  (`backend/pkg/v3/network/events.go:177,292`). Peers answer a reference
  want from their own held events, not by asking the requester for a list
  of peer-resolved IDs. A response matches either the direct parent or
  the thread root (`backend/pkg/v3/network/events.go:460`).
- The existing `WantlistBroadcaster.authorRange` has no call site. Its
  `rendezvous.wantlist.broadcast` request emits an author/range want but
  no kind, tag, or limit (`frontend/lib/shared/providers/backfill_status_provider.dart:186`,
  `backend/pkg/v3/modules/rendezvous/rendezvous.go:661`). As it stands it
  does not match the shelf's kind-1 or optional-tag display contract.
- `Limit` is forwarded to a relay-expressible filter, but generic local
  peer matching applies only `Match` and does not cap its IDs
  (`backend/pkg/v3/network/events.go:276,336`). `Have` answers are
  additive and delta-suppressed rather than a complete, capped result
  (`backend/pkg/v3/network/events.go:371`). Do not present discovery as a
  bounded page or its `Limit` as a network-completeness signal.
- `RequestReplies` currently sets `Kinds: []int{parent.Kind}`. A post root
  is kind 1, while the unified Comment primitive is kind 1111. Because
  kind and references AND, that shape does not match the current comment
  kind (`backend/pkg/v3/network/backfill.go:1083`,
  `backend/pkg/v3/modules/post/post.go:40`,
  `backend/pkg/v3/modules/comment/comment.go:55`). The existing discovery
  and e2e coverage pins legacy kind-1 replies, so this is a concrete
  prerequisite defect, not evidence that current comments successfully
  backfill.

**Status and honesty constraints:**

- `backfillStatusProvider` is an app-wide map keyed by query ID, so the
  notification center and a button can share a query's status. It is not
  an unconditionally-global spinner. However, v3 does not emit its
  `receiving`/`completed`/`timeout` pushes; local `markStarted` supplies
  `started` and a synthetic `settled` after 30 seconds while fetching can
  continue (`frontend/lib/shared/providers/backfill_status_provider.dart:11,126`).
  Its `newItemsCount` and `hasMore` are not authoritative today.
- Shelf and thread also expose operation-specific `pending` values.
  Profile pending is a page-walk/timeout state; reply pending clears
  after the held-reply count rises or its timeout expires. Neither proves
  that every reachable peer answered or that the network has no more.
- Empty discovery answers do not produce an empty `Have`; zero IDs is a
  decline (`backend/pkg/v3/network/fulfiller.go:511`). A broadcast's
  return means the signed want was handed to the delivery queue, not that
  a reachable peer received it (`backend/pkg/v3/modules/rendezvous/rendezvous.go:720`).
  Store silence, no reachable peers, declines, partial answers, and
  genuinely exhausted history must not collapse into a definitive "end
  of history" assertion. A direct command failure is still distinguishable
  from an unanswered asynchronous want.

**Already settled by the recorded request; do not re-ask:** put a
user-triggered load-more action after the shelf's posts and after the
thread's comments, and use the want-list recovery path rather than making
the relay the sole source. Preserve the existing empty-state network
consent gate. Comments keep one peer-resolved `RefEvents` request, not a
new inverse protocol where a peer asks the requester for IDs.

The glossary calls the user's public author page a **Shelf**, not a
Profile. This ticket retains its existing profile wording for continuity
but uses Shelf in the proposed UI contract. No glossary or ADR change is
warranted by this implementation-level contract check.

### Owner question round 1 (open, not answered by this analysis)

**Q1 — Which scope should an older Shelf request preserve?**

The Shelf can currently be filtered by one tag, while the unused
author-range broadcast has neither a kind nor a tag. Should the trailing
action preserve the active tag filter, or always ask for all older notes
from the author?

Recommended answer: request kind-1 notes from that author, carrying the
active tag when selected. Keep the displayed result under the same filter
as the initiating request. Make this filtering explicit in the wire
request and query ID rather than reusing the current unscoped helper and
silently returning out-of-filter history.

**Q2 — Where does the user see work in progress?**

Should each trailing button own its immediate accepted/failed/waiting
state, with the notification center only mirroring the request ID, or
should the existing notification-center backfill section be the primary
progress surface?

Recommended answer: keep the immediate state at the button; optionally
mirror the same request ID in the center. Do not derive "received N" or
"history exhausted" from the current synthetic status. The inline state
must distinguish a failed command from an accepted, still-unanswered
request, and navigation away must not cancel background ingestion.

**Q3 — What is the user-facing result of no new content?**

Neither an unanswered request nor a peer decline establishes that nobody
reachable holds more. Should no-new-content leave a retryable calm status
beside the button, or only dismiss the pending state?

Recommended answer: retain the held content and show "Nothing new arrived
yet; try again later", with retry available. Reserve stronger exhaustion
copy for a future protocol that actually identifies the peers consulted
and their terminal answers. Missing relays must not be omitted when the
user's configured path was relay-only.

**Q4 — How much pagination rigor belongs in the first implementation?**

The Shelf needs local older-page pagination and stable deduplication, but
second-resolution timestamps can tie. An inclusive cursor safely revisits
that second; a strict older-than cursor can lose unseen same-second
posts. Peer discovery has no generic local cap despite the field named
`Limit`.

Recommended answer: use a stable local `(timestamp, event ID)` cursor and
a small visible page size; use an inclusive timestamp cohort for network
rediscovery, deduplicate by event ID, and advance past the whole held
cohort rather than dropping its same-second tail. Keep the full local
thread rendering and make its trailing action request additional comments
by root reference. Do not claim a globally complete or exactly capped
network page. This deterministic read contract and unit/protocol tests
are prerequisites; live peer-and-relay acceptance can then ride with
main-functions-readiness ticket 06 rather than substituting one for the
other.

This completes the technical fact-finding and recommendation pass. The
ticket remains claimed pending the owner's decisions and shared
understanding, per its `grilling` workflow. No load-more behavior has
been implemented, and none of the four answers above is represented as
owner approval.

Follow-up: [relays-as-trackers ticket 24](../../relays-as-trackers/issues/24-on-demand-peer-want-shapes.md)
resolved the two current-code defects found above: unified Comment kind
matching and the missing peer want from `RequestProfile`. The findings
above describe the pre-fix cross-check. Ticket 24 adds no trailing button,
local Shelf pagination, status redesign, or empty-result copy, and does
not decide any of this ticket's four owner questions.

