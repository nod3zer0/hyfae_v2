# 04 - Feed/search/settings/media audit: post language key, inert composer compass, filter-FAB honesty, spinning backfill bar

Status: done (2026-10-12)

The feed/search/settings/media leg of the standing audit ask ("try
testing other defined aspects of app if they actually work and then
fix it"). An audit agent traced every feed provider, the search
screen, the settings screens, and the media plane end to end; every
file/line claim it made was re-verified before acting on it. The
search leg came back fully green (payload keys, response shapes,
npub routing, network widen all verified) — the findings were all on
the other three legs.

## Fixed

### 1. The post language never decoded: the serializer read `Lang`, the wire emits `lang` (BROKEN — the biggest one)

`PostSerializer` read `note['Lang']`, but network.Note is Go-cased
on the wire EXCEPT its two json-tagged fields — `json:"lang"` and
`json:"anchor"` — so the backend emits lowercase `lang` and every
post's declared language decoded as null. Downstream damage, all of
it one key: the understood-languages feed filter never engaged
(every post counted as "language unspecified"), the language chip on
post cards never rendered, pickDisplayEdition never matched a
locale rung (translations displayed as originals), the thread screen
said "language not specified" on every post. The tests stayed
green because the fixtures shared the wrong key — three test files
used `'Lang'` in hand-built payloads, validating the serializer
against a shape the backend never emits.

Fix: the serializer reads `note['lang']` (the wire's one lowercase
key, documented at the read site); the three fixtures corrected.
Pinned by `post_serializer_lang_test.dart` — a payload shaped
exactly as the backend emits it decodes its language, and a payload
without the key stays null (the honest unspecified). The same
lowercase-key rule fixed the wiki's `anchor` earlier in this stack
(ticket 03, finding 3a) — the note's two tagged fields are now both
handled correctly.

### 2. The composer's intent compass was inert (DEAD — state collected and discarded)

The composer rendered a draggable intent compass whose `_intentX/_intentY`
state `_submitPost` never read — the createPost payload has no intent
field, and the backend's CreateRequest has none either. The control
collected a position and threw it away on submit. (The thread screen's
compass IS wired — it rates via rating.rate; only the composer copy
was dead.)

Fix, the thread screen's own rule applied here: "replying with the
compass set is also an evaluation of the post being replied to" —
the composer's analog is "a mention with the compass set is an
evaluation of the mentioned post." The compass toggle now renders
only when a mention is set (without one there is nothing for it to
rate), and submit fires rating.rate for the mentioned post id with
the compass's (x, y) mapped onto agreement/quality — best-effort
after the create, so a failed rating never loses the compose.
Pinned by `twitter_compose_intent_test.dart` (the rating rides the
submit for the mentioned id; without a mention there is no compass
at all).

### 3. The feed-filter FAB promised composition on slices that never compose (DEAD control with a lying accent)

The filter FAB rendered on every slice of the feed screen and turned
accent when a dial was non-neutral — implying the whole feed
recomposed. In reality only the tag/multi-tag requests carry the rank
block; All/Friends/Discovery ignore the dials entirely, and the
screen's own comment records this as deliberate (ticket 04 answer 5:
friends are curated at follow time, discovery is a bounded stranger
sample — recency-first by design, not an oversight).

Fix: honesty in the chrome, not a redesign of the slices — the FAB
renders only on the composing slices (tag, aggregate, and Home with
subscriptions; Home with none IS All, the slice's own rule). The
deliberate recency-first design stands; what went away is the
control that promised otherwise.

### 4. The backfill status bar could spin forever (DEAD — no v3 push, no timeout)

The provider's own header documents the gap: no v3 code emits the
`rendezvous`/`backfill_status` push event (the v2 wantlist manager
did, but nothing wires it into the v3 engine), so a `markStarted`
row stays in the querying state forever — the bar shows
"Querying network..." with no receiving/completed/timeout
transition, ever. The audit's minimal fix offered two options; the
push-emitter one is a real backend feature (query-keyed state
v3's Backfill does not track — its `wanted` set is a flat id set,
not per-query), while the honest-degrade one is small and true.

Fix: the degrade. `markStarted` rows now age into a new `settled`
state after 30 seconds — the fetch itself keeps running backend-side
(the want-list is on the wire), but the bar stops promising a
transition that will never arrive, saying "Still fetching in the
background — new items appear as they arrive" (dismissable). A push
landing within the window wins (only a still-`started` row degrades;
a future push emitter overwrites rows unchanged, the same key and
states). New string `backfillStillFetching`, EN+CS.

### 5. The settings version tile was hardcoded and stale (WRONG)

`subtitle: Text('v0.2.0-alpha')` while pubspec declares 1.0.0+1.
Fix: the tile reads the real build version via
PackageInfo.fromPlatform() (package_info_plus added as a direct
dependency — it was already in the lock as a transitive dep),
rendering `v{version}+{buildNumber}`.

### 6. MediaPlane.stats() had no caller (DEAD — minor)

The method (and its MediaStats class) had no call site anywhere —
media stats surface via swarm.media.cached instead, which IS wired.
The unused method dropped; the backend op and its endpoint-manifest
entry stay (the contract test covers them, and the op remains a
legitimate future surface).

## Verified OK (no action) — the audit's green legs, re-confirmed

- Search: query/scopes/limit sent and matched; response section
  keys match the Go rows; npub short-circuit routes to ProfileScreen;
  askNetwork fires the name-search wantlist.
- All five feed providers' payload keys vs backend json tags;
  empty-authors friends feed stays empty; discovery paging
  (append-vs-rewrite, exhaustion, dedupe) sound.
- createPost/repost/post.get payloads match; comment reply payloads
  match; suggestTags/tagCounts/topic.candidates/related-posts keys
  all correct.
- Settings: moderation effects, swarm toggle, node status relay
  mutations, retention get/set/run, cached media screen — all wired
  with matching keys and surfaced errors. WoT stubs render honest
  placeholder copy.
- Media: put/get payload keys, composer upload path, media viewer,
  cid resolution, download path all wired.

## Not fixed (recorded, by design)

- All/Friends feeds have no pagination beyond the first viewport
  page + pull-to-refresh — the screen comment records this as
  deliberate (finding 7, a note not a defect).
- The audit's claim that discoveryFeed's handler "already reads
  Rank" was wrong (DiscoveryFeedRequest has no Rank field) —
  moot for the fix chosen (the FAB gating), but recorded so the
  misclaim does not propagate: only FeedRequest (post.feed) reads
  Rank, which is why the tag-shaped slices compose and the ring
  slice cannot.

## Comments
