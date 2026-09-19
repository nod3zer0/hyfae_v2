# 20: Topic-aware relay routing for feed queries

**What to build:** When a tag-scoped query (a `post.feed` over tag T, a wiki
`search`, a wiki `trending`) has little or nothing locally AND the node has
discovered better relay candidates for that tag via ticket 10's signals, the
query reaches those relays before falling back to whatever the day-zero seed
happens to hold. The discovery comes entirely from ticket 10 — this ticket is
only the *routing* half: wiring query dispatch so the UI-visible fix ("my feed
isn't stuck on bootstrap relays for tags nobody I trust has written about")
actually lands. Split out of ticket 10 during the tracker-reconciliation
review (see `.scratch/tracker-reconciliation/issues/02-ticket-10-disposition.md`)
because ticket 10's four criteria describe the signaling half only; a fully
green ticket 10 would not by itself change what any feed serves.

**Blocked by:** 10

**Status:** open

- [ ] A tag-scoped query (post feed by tag, wiki search, wiki trending) that
      returns thin local results consults ticket 10's per-tag relay candidates
      before answering from the day-zero bootstrap seed alone.
- [ ] The ordering preserves ticket 13's existing rule: direct mode to an
      authenticated peer remains the first try; signal-informed relays are a
      fallback *before* the bootstrap seed, not a replacement for either.
- [ ] A query with no discovered candidates behaves exactly as today
      (bootstrap seed), so this ticket can never make a feed worse than the
      status quo.
- [ ] The `ffi_roundtrip_test.dart` (or its successor) can observe the
      routing decision — one test where a known signal flips which relay a
      thin-tag query asks.

Part of ticket 17 Phase B's *promise*, not its checklist: 17's own criteria
don't name per-tag routing, and this ticket is what keeps 17's post/wiki UI
from being shipped against a day-zero seed. Ticket 17's Blocked-by line should
name 20 for the same reason it names 18/19: the UI isn't finished until the
surface it's built against is.
