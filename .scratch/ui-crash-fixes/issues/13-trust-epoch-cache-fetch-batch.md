# 13 — one rehydrate per trust epoch; one profile.fetch per scroll burst

Date: 2026-12-11 ~13:40. Evidence: the 12:59 live run — `post.feed`
5.7s, twenty `post.getContext` at ~500ms each, `profile.fetch`
7–10s × up to 12 in flight, every scroll a timeout storm.

## Trust cache (backend)

`Post.sharedWot`: ONE rehydrated WoT engine for every read that needs
one (engagement batches, getContext, related, editions, the
structural emission gate) — validated by `TrustEpoch`, one scalar
probe (MAX(materialized_at) over wot_self, MAX(stamp) over
wot_peers) that rebuilds only when a trust write landed. The
per-call `wot.Rehydrate` was two full graph scans plus two score
recomputes per read; the feed page ran several per screen. A failed
load answers nil without caching the failure (neutral-trust paths).

Interface: `repository.WoTRepository.TrustEpoch`; `wotCacheMinTTL`
(3s) bounds only the probe's frequency, not staleness — the epoch
decides.

## profile.fetch batch (frontend)

`AuthorProfiles._enqueueProfileFetch`: a scroll burst's per-card
fetches coalesce in a 120ms window into ONE profile.fetch command
with the full pubkey list (the handler always took a list) — one
relay round-trip, not twelve competing on the single connection.
Waiters resolve off the batch's landing; the fetch's post-fetch
profile.get stays per-author (local, cheap).

Test-invariant fallout: the batch timer must die with the container
(`dispose` cancels + completes the queue), and `_notify`'s deferred
microtask must not touch the closed controller. 18 pinning tests
failed on those two shapes; all green after the fix, no assertions
changed.

## Why native never showed this (answered to the owner)

Same waste existed natively: 8 pool connections + WAL absorbed it in
parallel (5ms scans nobody saw, 12 real sockets, lock-free readers).
Wasm removes the headroom (one thread, one connection, no WAL), so
op COST and FAN-OUT became the visible timeout storm. The fixes
remove the waste itself — right for both tiers.

## Verification

post/repository/sql/wot suites green; analyze 0 errors; full
`flutter test` +896 ~5 all passed; wasm bundles rebuilt.
