# 05: Feed filter dials (Component 1)

Type: task
Status: resolved
Blocked by: 01, 02, 03

The four sketched dials are a **feed filter**, not a rating (map decision,
Q4): axes along which the feed can be filtered/ranked, with saveable
presets (`save` button in the sketch). The two-axis compass is out of
scope and untouched. Opened via the `+` action in the feed chrome.

## Scope

- Dial widget with four axes (labels from the sketch; final semantics
  chosen during implementation from what the backend supports — see the
  open question), `presets` row, `save` action.
- Preset persistence: saved preset sets of axis values, applied to the
  feed's sort/filter.
- Research inside this ticket (map Fog): how the axes map onto backend
  support — is there a sort/filter parameter on the feed op at all, or is
  ranking client-side? Options: (a) feed op takes sort params; (b)
  client-side re-ranking over the fetched page; (c) axes influence
  fetch parameters (tags, WoT scope) rather than ordering. The honest
  fallback if no backend support: client-side ranking of already-fetched
  items, with a note that backend support is future work.
- Do not couple to the rating system in any way — the dials never write
  ratings, they only read/rank.

## Done when

A feed item can be filtered/ranked by the four axes, presets save and
reload, no rating state is touched, tokens from 01.

## Answer

**Route: client-side ranking (option b/c), decided by backend audit.**
`post.feed` (backend/pkg/v3/modules/post/post.go `handleFeed`) takes only
`tag`/`authors` and always returns recency order — there is no sort
parameter to talk to. But `attachEngagement` already puts
`avgQuality`/`avgAgreement`/`numRaters`/`repostCount` on every post's
wire shape, so ranking over the fetched page is honest and needs zero
backend work. Backend sort support stays future fog if the feed grows
past one page's worth of re-ranking.

**Axis semantics** (each 0..1, 0.5 = neutral; the score is the sum of
per-axis `(dial − 0.5) × postValue`, so a neutral dial contributes
nothing):

- **quality** — the post's `avgQuality`, normalized 0..1. Unrated posts
  score 0 on the axis, not a fake middling 0.5.
- **agreement** — `|avgAgreement|`: consensus *strength*, not direction.
  `avgAgreement` was previously discarded by the post serializer; it's
  now on the `Post` wire model (null when `numRaters == 0`).
- **trust** — the author's `wotScore`. **Currently inert on post feeds**:
  the feed's wire `Profile` leaves `wotScore` null (serializer doesn't
  walk authors), so this axis ranks nothing today. Kept wired for when
  an author-walk lands — backend note, not a frontend TODO.
- **recency** — linear decay over a 7-day horizon.

**What landed:**

- `frontend/lib/modules/twitter/feed_filter_provider.dart` — `FeedFilter`
  (axes, `score()`, JSON round-trip), `feedFilterProvider` Notifier with
  preset persistence in SharedPreferences (same device-local stance as
  pinned tags; optimistic writes with revert on failure).
- `frontend/lib/modules/twitter/widgets/feed_filter_sheet.dart` — the
  four-dial sheet (snap-to-neutral sliders, presets as chips, save by
  name, Apply). Opened from the feed's filter FAB.
- `twitter_feed_screen.dart` — when the filter is non-neutral, posts are
  re-sorted by `FeedFilter.score`; neutral leaves the feed's recency
  order untouched.

No rating op is read or written anywhere in the feature — the dials only
rank. Analyzer clean (10 pre-existing infos, zero errors/warnings).

