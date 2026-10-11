# 11: Pinned-tags overhaul — declutter, new-content signals, per-tag settings, aggregates, Home

Status: in progress

## Problem

The user's report (product owner, this session): "we need to improve
UI/UX for the pinned tags. It gets cluttered fast. We need something
to easily see where is something new, what we are subscribed to,
right click settings per tag. Also we could add there the tag
aggregates (like named subscription for multiple tags for one tab) We
also should do something like Home tab which would combine all new
posts from subscribed tags to one feed."

Five asks, one surface (the pinned-tag rail):

1. **Declutter**: the rail renders All / Friends / Discover + every
   pinned tag + add button in one horizontal line — with many pins
   it's noise, and counts baked into labels make it worse.
2. **New-content signal**: no way to see where something new is
   without visiting every tag.
3. **Subscription visibility**: "what we are subscribed to" is the
   pin list itself, but it is not readable as a *list* anywhere
   except the tag browser sheet.
4. **Per-tag settings (right click)**: long-press a pinned chip is
   the block fast path today — the only per-tag action. Rename?
   Unpin? Block? Notification toggle? All buried or absent.
5. **Aggregates + Home**: named bundles of multiple tags rendered as
   one tab ("tech: #go #rust #compilers"), and a Home slice that
   merges all subscribed tags into one feed.

## What exists (verified)

- `FeedRequest.Tags []string` + `MatchAll` + `Exclude` — the backend
  already answers multi-tag feeds (any-of / all-of / minus), shipped
  day-one for exactly this shape. A Home slice or an aggregate tab is
  a `post.feed` with `tags: [subscribed set]`, `matchAll: false`.
- `pinnedTagsProvider` (SharedPreferences `pinned_feed_tags`) —
  device-local list; pin/unpin trigger retention with the new list.
- `tagCountsProvider` (`post.tagCounts`) — census of held posts per
  tag. No per-tag recency: the census has no timestamp, so "new
  since last visit" needs a frontend-side last-visited marker.
- `_TagRail` — the cluttered horizontal rail; `_TagSlice` — the
  single-tag slice; `twitterTagFeedProvider` — family keyed by the
  single tag string.
- Long-press a pinned chip = block confirm (wayfinder ticket 03).

## Approach

Three changes, one per seam, each independently shippable:

### Change A — the tag sheet (declutter + settings + new signals)

- Scope A1: the rail keeps All / Friends / Discover + **one**
  "Subscriptions" chip (its label carries an unread-dot count) +
  the add button. Pinned tags and aggregates move OFF the rail.
- Scope A2: tapping Subscriptions opens a tag sheet (full-screen
  route, not a bottom sheet — it is a management surface now):
  every subscribed tag as a row (name, held count, new-dot), every
  aggregate as a sectioned row, per-row actions behind a trailing
  menu (unpin, block, for aggregates: edit members, delete).
- Scope A3: new-content dot — `tagLastSeenProvider`: a
  SharedPreferences map tag → epoch-ms of last visit (set when the
  tag's slice is opened). The dot renders when the census count for
  the tag is greater than at... no — counts change by deletion too.
  Simpler honest signal: store the held-count observed at last visit;
  dot = census count now differs. Recorded deviation from "something
  new" (a deletion also trips the dot) — accepted: the cheap
  approximation, no new backend op, and the dot clears on visit.
- Scope A4: tapping a tag row opens its feed slice (same as before);
  the dot clears on open.
- Scope A5: the sheet is where the aggregate editor lives (create,
  name, pick tags).

### Change B — aggregates (named multi-tag subscriptions)

- Scope B1: `tagAggregatesProvider` — SharedPreferences
  `tag_aggregates`: a list of {id, name, tags[]}. Device-local, same
  stance as pinned tags (nothing on the wire, retention keeps using
  the flat pin list — an aggregate's tags are also individually
  pinned on creation, so the backend's retention scope follows).
- Scope B2: `twitterAggregateFeedProvider` — family keyed by
  aggregate id; requests `post.feed` with `tags: members,
  matchAll: false` and the same rank params the tag feed sends.
- Scope B3: the feed screen grows `_AggregateSlice` — a slice per
  aggregate, opened from the tag sheet's aggregate rows (and
  long-press-free: the rail stays clean).
- Scope B4: editing an aggregate (rename, add/remove members)
  updates the provider and, if the aggregate's slice is open,
  invalidates its feed family entry.

### Change C — the Home slice

- Scope C1: `_HomeSlice` — first position in the rail, the default
  slice. Requests `post.feed` with `tags:` the union of all
  subscribed tags (pins + every aggregate member), `matchAll: false`.
  With nothing subscribed it renders the All feed's own behaviour
  (the same provider read) — Home with no subscriptions IS All, and
  hiding that collapse would be a lie of omission.
- Scope C2: `twitterHomeFeedProvider` — the same shape as the
  aggregate provider (family not needed; singleton), reacting to
  pin/aggregate changes by re-requesting.

## Notes / open questions recorded

- "Right click" on touch is long-press; the desktop context menu is
  the same gesture handler. The rail's chips keep only navigation.
- The aggregates' retention stance: aggregate membership pins each
  member tag (B1) so retention sees the flat list — no backend
  change. Recorded as the deliberate shortcut.
- Per-tag notification toggle (ask #4's "settings" possibility):
  NOT in this ticket — no per-tag push machinery exists, and a
  toggle that silences nothing is a lie. Recorded as out of scope.
- The rail's counts ("#tag · 12") go away with the rail declutter;
  counts live in the sheet rows where they have room to breathe.
