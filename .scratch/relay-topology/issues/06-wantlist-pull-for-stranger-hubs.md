# 06 — Pull path: what a stranger hub holds that no push will ever reach

Status: open

Blocked by: 05

Ticket 05 widened the standing control subscription to the relays the
reader's social graph publishes to, and stopped there on purpose:
`pkg/hyfsim/relayfanout_test.go` asserts that a hub where nobody in the
graph publishes delivers nothing, with the row sitting in that hub's own
store to prove the absence is a scope decision rather than a failed publish.
That is the correct shape for a *push* subscription — the alternative is
every node drinking every hub, which is the firehose ADR 0024 exists to
avoid — but it leaves a real hole for the fact-check tiering, whose whole
premise is that the useful check is often authored by a stranger:

- a check attached to a post the reader can see, by an author who publishes
  to a hub the reader's graph does not touch, is invisible to that reader;
- relayrun sized the population: 975 posts could have crossed between hub
  pairs, and 26,268 of 26,982 (viewer, post) pairs never crossed —
  ticket 05 fixes the ones inside the graph, and this is the remainder;
- the same hole swallows a stranger's community note, rating or wiki
  revision on any post, and it survives ticket 05 by construction rather
  than by omission.

## Task

Decide and build the pull half, using the machinery that already exists
rather than a new protocol:

- `pkg/v3/network/events.go` already speaks NIP-HR: `KindWantList` (21000),
  `KindHave` (21003), `KindFetchRequest` (21004), `KindFetchReject` (21005);
  `pkg/v3/network/subscriber.go` routes Have answers to the requesting
  subscription; `network.Backfill` and `network.Fulfiller` are the
  request/response halves and are wired in the FFI root (`newNode` in the
  network e2e suite is the reference composition).
- `rendezvous.wantlist.broadcast` is the client-facing entry point and
  already has author-range / tag-range / event / d-tag / name-search
  variants; ticket 03's verification run recorded that nothing in a sim run
  self-generates the call, so today it is a manual op with no policy behind
  it.
- The open design questions are policy questions, not protocol ones: when
  does a node pull (on a feed render that shows a post with no visible
  check? on a viewer opening a thread? never unprompted?), from whom (the
  hub a post was *seen* on, which the note's `SeenOn` records, versus every
  hub learnable for the post's author), how often (a per-post budget, or a
  per-turn one), and what trust applies to pulled rows (the tiering already
  weights by WoT, but a pulled row has the additional property that the
  reader asked for it — worth recording, because it changes what "anyone may
  attach" costs).
- The pull is also what makes rows the reader *already has* usable. Ticket 05's
  run measured the shape of that backlog: 85 % of the attached-context rows in
  the cast's stores reference a post absent from that reader's own `notes` table
  (15,080 of 17,660 in `runs/relayfanout`; the share is identical in
  `runs/relayrun`, so it is a property of the ingest paths, not of the new
  fan-out). `post_wiki_context`, `community_notes` and `post_labels` have no
  foreign key to `notes` and keep such rows silently; `ratings.post_id` does
  `REFERENCES notes(id)` and rejects them, which is why the run's hub log carries
  5.2 `module=rating ... FOREIGN KEY constraint failed` lines per turn against
  2.8 before. Whatever the pull policy turns out to be, it should decide this
  asymmetry on purpose: either an annotation for an unknown post is a thing worth
  buffering (and `ratings` should buffer it too), or it is not (and the other
  three should drop it instead of accruing rows no render will ever show).
- Success needs a measurement on the fabric, not just a unit test: the
  relayfanout cast, extended with a stranger attacher on a hub outside the
  reader's graph, whose check must become visible after a pull — while the
  push-side assertion in that same test keeps failing closed, so widening
  the pull cannot quietly re-widen the push.

## Comments

- 2026-10-23, filed from ticket 05's residual: deliberately *not* solved by
  ticket 05. ADR 0036's Consequences name this ticket as the home of the
  gap, and `Filter.GraphScoped` should not grow a "when in doubt, read
  everywhere" mode to pre-empt it.
- 2026-10-23, after ticket 05's re-run (`runs/relayfanout`): ticket 05 landed
  and moved the in-graph case as designed — cross-hub attachment rows 0 →
  5,904, check-reach 3/68 → 98/100 — which leaves this ticket's population
  where its own text put it and adds a second, sharper framing measured in the
  same run: rows naming a post the reader has never fetched (85 % of stored
  context rows, in both runs). The post side is also still this ticket's: the
  re-run sighted 629 off-hub viewer-post pairs against relayrun's 714 with the
  same 34-turn median, because the posts REQ stayed author-scoped, so a
  stranger's *post* no more crosses today than it did before.
