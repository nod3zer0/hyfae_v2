# 10 — Retheme to an ordinary feed + the objects chapter

`Type: task` `Status: resolved`

Owner direction (2026-11-27): the seeded demo should read like a normal
social network, not the mushroom-cultivation scenario; and the objects
feature ships in the seed.

## Done

- The trust-chain fixtures (day -14 to 0) rethemed to everyday topics
  with the same structural roles: cooking (demo P0, art's showcase,
  cay's disputed skip-the-chill cookie claim), baking (fay),
  photography (dee's kingfisher finds, gus's detox-tea spam),
  woodwork (art's second axis), stargazing (dee's third axis).
  Every rating, setTrust, flag, vote, repost, DM, comment and indexed
  ref keeps its original position and meaning.
- Cast names de-mycologized: Eli Spore → Eli Stone, Gus Brine →
  Gus Barr, Bea Morel → Bea Moran, Faye Cap → Faye Calder.
- The stale article/fact-check comment blocks (the wiki-less
  scenario's leftover prose) deleted; demo_seed.go's born-purged
  comment corrected (the demo follows dee and cay too).
- The objects chapter (social batch tail): three deterministic PNG
  fixtures (`fixtures.go`) put through the demo's own `media.put`
  (content-addressing makes the imeta identity match the demo store's
  bytes), three photo posts, three link posts — one shared URL across
  two people so a trend card is eligible — and one object
  subscription. Counters gained `linkPosts`/`mediaPosts`.
- `demoSeedVersion` 2 → 3: existing demo slots re-seed on next tap.
  The public passphrase is deliberately unchanged (the frontend
  mirrors it; changing it would strand a pre-update demo slot's
  envelope).

## Found and fixed along the way

- `retention_active_interests`' CHECK constraint refused the
  `url`/`sha256` kinds — the seed was the first real write against
  the store and caught it. Fixed with
  `ensureInterestKinds` (rebuild-before-schema migration preserving
  subscribed rows), pinned by
  `TestObjects_InterestKindsMigrationFromOldShape` in
  `repository/sql/objects_test.go`.
- The seed's `media.put` staging failed on a forced re-seed of a
  booted-then-removed slot: `InitEngine` pins the process-global
  `blobfile.SetTempBase` to the booted account's `tmp`, and the
  re-seed removes that directory without recreating its `tmp`
  subdir. `demoSeedJSON` now points the seam at the seed's own work
  dir for the run; the next `InitEngine` re-pins it.

## Tests

`pkg/v3/demoseed` suite re-pinned to the rethemed scenario
(counters 59 feed rows, 3 link posts, 3 media posts, 7 notifications).
