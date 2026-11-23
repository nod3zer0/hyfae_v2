# 08: Screenshot harness is a month behind the app — ten red cases to re-pin

Type: task
Status: open

## Question

The 2026-11-21 harness run (first on this tree since the third
screenshot pass of 2026-10-19) fails ten cases deterministically —
each in isolation too, so this is not parallel-run flake:

- interaction state: own attachment removal / the rating panel opens
- relay map: the local network picture, populated
- czech copy: the strings that fit in English must fit here
- 280dp: the doctrine narrowest width, worst case
- profile: own node, corrections, reputation / another person, from a
  tap on the author
- trust breakdown sheet (en + cs)
- storage overview, local profile data, media and purge preview
- quote post: source preview (flaky — passes standalone)

## Findings

- One verified signature: "rating panel opens" taps
  `find.text('Rate')` and finds nothing — the label exists
  (`postActionRate`), so the feed under the case renders no post card
  action row at all. The month of tree movement (tabs removed 6→2,
  action row → Wrap, storage dialogs, wiki retirement) outpaced the
  fixtures the cases pump.
- The doctrine's own rule applies: an artifact is a review input only
  when the case first asserts the surface it claims to photograph —
  these cases fail at that assert, which is correct behavior, and the
  re-pinning is the work.
- The report sheet (ticket 02, now reachable) and the new hidden
  section have no artifact coverage at all.

## Open

Re-pin each case against the current surface one at a time (fixture
first, assertion on visible copy, capture last), starting with
"rating panel opens" (feed fixture → Home slice questions) and
"storage overview" (likely the fixed-width 560 dialogs overflowing
the harness viewport).

## 2026-11-22: the cache-first fix (the empty-feed report)

Live reports: "feeds being empty — posts previously there are gone on
reopen", "when I sent a wantlist for more data about profile the posts
are gone for some time". Root cause: the feed controllers' state
lifecycle — an invalidate/rebuild re-ran `build()`, which returned an
empty state until the read answered (the profile backfill's re-read
plus a follow.list timeout produced exactly the blank window), and the
home provider's catch path actively wiped posts on a failed read.

Fixed with `feedPageCache` (twitter_feed_provider.dart): every
controller's last read lands in a keyed cache and `build()` seeds from
it — held posts render immediately, the refresh appends/merges, a
failed read keeps the held page (home's wipe removed). All three
controllers (all/tag/home) seed and write the cache.

The user's phrasing is the design statement: "first use cached posts
from database, then append to feed new ones as they go. Not wait for 5
seconds if everything fails and have empty feed meanwhile."
