# 05 — hardening and polish

Type: task
Status: resolved (2026-11-03)
Blocked by: 02, 03, 04

## Body

- `seed_determinism_test.go`: two fresh runs produce identical store
  counters (compare counters, never event IDs — wall clock differs).
- Seed-latency budget check: log how long a full Seed takes in tests;
  target seconds, not minutes.
- `seed_clock_test.go`: old vs new rating rows decay to provably
  different masses under one read clock; `rating.Now` and
  `TrustShareDebounce` verified restored after Seed.
- Spec cross-check: every "Visible after boot" claim in the spec has a
  test or a manual-verification note in this ticket.
- Optional: point one integration_test screenshot at the seeded demo
  account so the docs get real-data frames.

## Comments

## Answer

Done 2026-11-03. The ticket's four named deliverables plus the three
coverage gaps the spec cross-check surfaced.

**Determinism** (seed_determinism_test.go): two fresh seeds compared on
Pubkey + the whole counter table (reflect.DeepEqual). Counters, never
event IDs — nostr.Now stamps and payload-hashed notification ids are
exactly the part determinism does not promise.

**Latency** (seed_latency_test.go): one timed seed per run, logged with
the counter totals. Measured 0.31-0.6s on this machine; the ceiling is
pinned at 30s so a loaded CI runner cannot flake — the failure mode
this test exists to catch is an order of magnitude (a sleep-based
drain, a per-act engine rebuild), not a few slow seconds.

**Clock** (seed_clock_test.go): both halves. (1) The fresh row is
rated by the test itself through the booted demo engine — same compass
position as the day -10 art rating (quality 0.9, agreement 0.8) on
fay's brine post — so ticket 02's counter table stays pinned and the
test owns its setup. rating.history proves the stamps (the scripted
rows sit ten story-days back, the fresh one just now), and
trustBreakdown proves the decay: same lean (R/(R+W) equal to 1e-9 —
decay moves mass, never lean, wot.Decayed's own rule), strictly
lighter mass for the older row. (2) Restoration at the moment of Seed
return: rating.Now within 5 minutes of wall clock (a leaked stepped
clock is whole days off) and TrustShareDebounce back at the production
2s.

**Spec cross-check** — every Scope claim, test by test:

- feed trust ordering — seed_feed_test.go (art above cay).
- attached fact-check card, joined to its revision — seed_feed_test.go
  (getContext) + counters (attachedChecks 1). The card's verdict state
  is deliberately unvoted (ticket 02's decision, visible with no
  verdict).
- community notes with vote tallies — seed_community_test.go (new).
- moderation labels, both tiers + person label — seed_labels_test.go.
- reposts — seed_feed_test.go (RepostCount 2, repostedBySelf) +
  counters.
- trustBreakdown fan-in, friend and follow-only peers —
  demoseed_test.go (TestSeededStoreReopensWithTrustFanIn).
- Corrections tab — seed_history_test.go (new): exactly the cay
  disagreement row under the profile's agreement<0 filter.
- wiki revisions x2 + wiki.revised — seed_wiki_test.go +
  seed_notifications_test.go.
- notifications >=5 across >=4 types — seed_notifications_test.go.
- DM thread — seed_dm_test.go (new): one conversation with fay, two
  messages, both directions.
- network map (the "why this trust score" fan-in) — the fan-in test's
  peers with friend/follow marks.
- WoT history — seed_history_test.go: rating.history holds three rows —
  the two stated ratings plus the implicit-endorsement row demo's
  repost of dee's find derived (source "repost", now pinned).
- diagnostics — manual note, not seedable: net.state is a
  composition-root module answered from the live NetState
  (cmd/hyfae_ffi/netstate_host.go), never from the store, so no seed
  can populate it. The demo boots through hyfae_ffi's InitEngine
  which registers the module; for a fake-wire demo it answers the
  honest empty snapshot (an empty panel, never an error banner) —
  by design, per that handler's own comment. Verify on the device
  with the flutter-run click-through owed from ticket 04.

**The finding the cross-check caught** — a real scenario bug, the
best argument for this ticket existing. The community votes carried
zero weight: checkWeight reads the viewer's fn:fact-checking
expertise score for the voter, and the demo held none, so dee's and
fay's ballots on bee's note tallied nothing and the note read HIDDEN
for the demo — the community-notes feature would have shown an empty
surface. Fixed in the scenario: the demo states fact-checking trust
in its two raters (setTrust fn:fact-checking, dee 0.9 / fay 0.6 —
the same values as its cultivation trust, one character reading) and
fay votes on bee's foraging note so that note clears the plain floor
too. No pinned counter moved (setTrust and foreign votes touch no
counter the table tracks).

Both notes read tier "plain", tallied 1.36 (showcase, two voters) and
0.59 (foraging, one). "Prominent" is deliberately NOT scripted: the
bridge gate asks the agreeing voters for a SEEN co-rating history of
habitual dissent (bridge.go's five-rating floor), and manufacturing
five co-rated posts between dee and fay purely to flip a tier label
would distort the story for a label. A two-vote note between a
friend and a followee honestly reads plain; the test documents this.

**A test-writing trap worth recording**: postBy(author) is not a
stable selector for fay — she authored two posts (the brine post and
the day -2 shelf-mention), and the trust-ordered feed swaps them
depending on where the seed's wall-clock anchor fell, so the first
fay row in feed order is sometimes the wrong post. The clock test's
first draft flaked 3-in-10 on exactly this (the "fresh" rating landed
on the cultivation-tagged mention post and the fermentation cell
never existed). Fixed by selecting the brine post by tag; the flake
was the test's, not the product's.

**Screenshot harness**: not done — it needs a device with a real
.so, the same debt as ticket 04's manual click-through. One
flutter-run session covers both: click through the surfaces, then
point the screenshot harness at the demo account.

Verification: the full demoseed package green five consecutive runs
(every test x5), cmd/hyfae_ffi green (the scenario change re-seeds
there too), go vet clean, gofmt clean on touched files. Latency log
line: "full 8-persona seed finished in 307ms (budget 30s; 7 feed
rows, 7 notifications)".
