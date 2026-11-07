# 09: Load-more buttons — the visible backfill trigger

Type: grilling
Status: resolved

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
local Shelf pagination, status redesign, or empty-result copy. Its work
predates the owner answers below.

### Owner round 1 answers, 2026-11-07

The owner accepted all four first-round recommendations:

1. Older Shelf discovery preserves the active scope: kind-1 notes by the
   author, with the active tag when selected. Those filters are explicit
   in the wire request and query ID, and displayed results keep that scope.
2. The trailing button owns immediate accepted, failed, and waiting state;
   the notification center mirrors the same query ID. A synthetic timer
   never means completed retrieval or exhausted history, and navigating
   away does not cancel background ingestion.
3. A wait with no new content retains held content and shows "Nothing new
   arrived yet; try again later", with retry available. Silence is not
   proof of a global end of history.
4. Shelf pages use a stable local timestamp-and-event-ID cursor. Network
   rediscovery includes the same-second cohort and deduplicates by event
   ID. The full held thread stays visible and its trailing action requests
   more comments by root reference. Network discovery is not claimed to be
   an exactly capped page. Live peer/relay acceptance coordinates with
   main-functions-readiness ticket 06 rather than substituting for it.

These are owner-approved decisions. Follow-up contracts and the final
shared-understanding check remain below before implementation; nothing in
this answer section says that load-more behavior has been built.

### Follow-up source correction, 2026-11-07

Rechecking the actual rendering seam exposed a conflation in the earlier
contract analysis: the profile currently renders both
`_AuthorPostsSection` and `ShelfList` for the same author, one after the
other (`frontend/lib/modules/profile/profile_screen.dart:766-789`). They
are two renderings of kind-1 author history with independent reads:

- `_AuthorPostsSection` uses `post.feed`, the ordinary 15-post page size,
  the selected profile tag, and the existing explicit network action.
  Its network request has the peer want and relay page walk restored in
  relays-as-trackers ticket 24.
- `ShelfList` uses local-only `post.shelf`. `ShelfRequest` has only author
  and tag, and its repository reads are unbounded; the 15-post limit does
  not belong to this path (`backend/pkg/v3/modules/post/related.go:14-28`,
  `frontend/lib/shared/providers/shelf_provider.dart:14-47`). There is no
  cursor or `hasMore` field on either path.

The earlier 15-post analysis therefore applied to the rich profile post
section, not the public Shelf widget's `post.shelf` operation. The owner's
round-1 answers settle scope and behavior, not which of these duplicate
renderings is canonical; that is a follow-up question, not an implicit
license to remove either one.

For progress and retry decisions, neither current explicit action arms
`backfillStatusProvider`. Its 30-second timer is a UI settlement window,
not proof that retrieval ended. Backend pending entries can live for ten
minutes; that too is bookkeeping, not a peer-completion guarantee. The
profile relay walk has no single end-to-end wall-clock deadline. Matching
content must therefore drive visible success, scoped to the initiating
request rather than the current all-authored-notes count. Rapid taps are
not synchronously suppressed today: pending UI appears only after a
successful response, and duplicate backend requests can overwrite a
request's baseline while its discovery is still active.

### Owner round 2 answers, 2026-11-07

The owner accepted all four follow-up recommendations:

5. The author page has one rich, paginated Shelf, using its existing rich
   post cards and tag filter. Remove the duplicate compact rendering from
   this profile rather than adding competing load-more controls to two
   representations of the same history.
6. Both own and other Shelves can request signed history. Own-history
   recovery matters after relay loss or key restoration on another
   device. Keep explicit empty-state network consent and determine
   ownership using the actual identity pubkey, not whether navigation
   supplied a nullable author argument.
7. The unchanged action waits up to 30 seconds for matching new content,
   then shows the calm retryable no-new-content message. Matching content
   ends the wait early. Retrieval still running in the background is not
   cancelled, and neither the button nor center calls that wait network
   completion.
8. Coalesce matching in-flight attempts, keyed by author, active tag and
   cursor, or by thread root. Suppress a second tap immediately, including
   before the first command has responded, and protect the request
   baseline in the backend. An explicit retry after the 30-second content
   wait is a new user attempt.

`post.shelf` has no other application widget call site beyond the
duplicate rendering, but it is an existing public operation. The decision
above is to remove the duplicate UI from the profile, not to delete that
operation or break thin-client/API compatibility. No glossary change is
needed: the rich list now owns the existing Shelf term (a person's posts,
filterable by tag). The existing 15-post author-page size stays the
initial page-size default. These cleanup and compatibility boundaries do
not silently turn an obsolete widget or API into a required second view.

### Owner round 3 answers, 2026-11-07

9. For trailing network requests, remember consent for the Shelf or thread
   within the app session. Subsequent requests for that same scope do not
   need another dialog until restart. The exact author/tag boundary needed
   a follow-up answer below; the signed-in-identity boundary remains
   separate and is not removed by that answer.
10. If the earlier backend request is still reported pending after the
    30-second content wait, keep coalescing it. Tell the user that the
    earlier request is still running and do not report a new want as
    accepted. Once it clears, an explicit retry is a fresh attempt with
    its own preserved baseline.

### Existing consent source check and owner round 4, 2026-11-07

The existing gate is `confirmNetworkAsk` in
`frontend/lib/shared/widgets/network_ask_consent.dart`. Its
`NetworkAskConsentController` saves one affirmative boolean to
`SharedPreferences` under `network_ask_consent_given`. The helper skips
future dialogs whenever that value is true, including after restart. It
therefore cannot, by itself, implement a session-scoped consent policy.
Leaving the earlier broad statement that its behavior was "unchanged" in
place would silently contradict the owner's new consent decision; the
scope below supersedes it.

11. Remember consent by **type of action**, not Shelf author/tag/cursor or
    individual thread root. The owner's answer is "Just same type of
    action, like search or profile or comment." Source inspection found
    four `confirmNetworkAsk` callers, matching these action types:

    - the rich Shelf's explicit `post.feed{askNetwork:true}` retrieval;
    - the comment thread's explicit `comment.list{askNetwork:true}`;
    - retrieval of a missing wiki revision by kind-8818 d-tag; and
    - the explicit Search action, including both its content query and
      its people-name want when people are in the selected scopes.

    Search therefore has one consent grant per action, not separate
    grants for its content and people wants. A Shelf grant does not vary
    by author, selected tag, or cursor, and a comments grant does not
    vary by root. Signed-in identities do not silently share grants, as
    established in round 3.
12. Use the new session-scoped, action-type policy for **all explicit
    want-list actions**: trailing Shelf/thread requests, their initial
    empty-state actions, search, and wiki retrieval. Keep the existing
    explanatory and confirm/cancel interaction. Do not import the legacy
    permanent affirmative as fresh consent under this policy; it no
    longer bypasses the session dialog. Ask once per action type and
    identity for the session rather than retaining the old global grant.

### Owner round 5 answers, 2026-11-07

13. A load-more tap reveals the next locally held matching page
    immediately and issues the older-history network request from the
    visible cursor at the start of that tap. While that request remains
    pending, later taps may reveal further locally held history already
    covered by its range, but reuse the original query ID and baseline;
    they do not issue more wants. After the pending request clears, a
    fresh attempt starts from the current visible cursor. The cursor's
    author, optional tag, kind 1, and older-than upper bound remain
    explicit and collision-safe. Cancelling consent publishes no network
    request.
14. The bounded wait measures newly ingested **matching network
    content**, not already-held rows newly revealed in the interface.
    Held rows appear immediately without pretending they arrived from a
    peer or relay. When no matching network content arrives during the
    30-second wait, show "Nothing new arrived from the network yet; try
    again later". This qualifies the earlier no-result wording to
    distinguish held history from network retrieval without making an
    exhaustion claim. Background ingestion and the later update of held
    content or shared status are not cancelled by that wait.

## Answer

The owner confirmed the complete shared contract on 2026-11-07 (Q15).
The numbered decisions above, including the two corrections to earlier
assumptions, are authoritative:

- One rich, paginated Shelf, preserving kind 1, author, optional tag, and
  the existing 15-post page size for own and other authors.
- A stable timestamp/event-ID local cursor and inclusive same-second
  network discovery, with event-ID deduplication.
- Full comment threads remain visible, with a trailing root-reference
  network ask.
- Local held pages appear immediately, while the bounded wait measures
  only newly ingested matching network content. Its retryable timeout
  message is "Nothing new arrived from the network yet; try again later".
- Existing pending queries retain their cursor range, query ID, and
  baseline; local paging within that range does not publish additional
  wants. Duplicate taps are suppressed immediately and in the backend.
- Inline failure, acceptance, and waiting states are distinct and mirrored
  by query ID in the notification center. Navigation and the 30-second UI
  wait do not cancel ingestion.
- Consent is granted per action type (Shelf, comments, search, wiki), per
  signed-in identity and app session, for both initial and trailing
  explicit wants. It does not vary with author, tag, cursor, or root.
  Cancelling publishes nothing. The legacy globally persisted affirmative
  no longer supplies fresh consent after restart.

The owner also confirmed the public test seams: backend `post.feed` page
reads and explicit retrieval, `comment.list` root-reference retrieval,
the actual wire want-list, and frontend controller/widget behavior plus
explicit consent using a fake engine. Synthetic settlement timers and
backend bookkeeping are not network-completion evidence.

This is a design resolution only. No load-more behavior was implemented
in this ticket. Delivery follows in
[load-more-retrieval](../../load-more-retrieval/issues/01-load-more-shelf-and-comments.md),
keeping `post.shelf` intact for existing API consumers while replacing
its duplicate compact profile rendering.

