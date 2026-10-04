# 09: Load-more buttons — the visible backfill trigger

Type: grilling
Status: open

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
