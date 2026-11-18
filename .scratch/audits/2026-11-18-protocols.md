# Hyfae v2 custom-protocol audit — 2026-11-18

Read-only audit of NIP-HR/content requests, WebRTC media signaling, capability
and referral coordination, swarm/chunk serving, and local store policy. No wire
integrity break was found: delivered content is verified by event signature or
piece CID/sha256, authors are stamped from provenance rather than payload, and
requests are answered only from `SeenOn` evidence. The main holes are in
coordination-state admission and rate limiting.

## High

1. **Forged markers/Haves can suppress both phases of content discovery.**
   - Affected: kind 21001/21003 intake, `Fulfiller.RecordMarker`,
     `Fulfiller.RecordHave`, and subscriber dispatch.
   - Failure: both messages are unauthenticated claims with no per-sender
     intake budget. A peer can publish markers for a fetch handle to exhaust
     the fulfiller cap, or pre-announce every id in a closed want so
     delta-suppression makes responders answer "nothing new".
   - Fix: count markers only after bytes actually land for that handle; do not
     trust another peer's Have for delta suppression until that peer has
     completed a prior delivery; put marker/Have intake behind the existing
     emission limiter.
   - Test: forged marker before `OnFetch` must not prevent service; a forged
     Have covering all wanted ids must not suppress the want.
   - Compat: local admission policy only; old peers unaffected.

2. **WebRTC whole-file serving bypasses `ServePolicy`/content metering.**
   - Affected: `rtc.Manager.considerClaim` and the direct opener path in
     `streamBlob`; only the chunk dialect and compatibility path call
     `allowChunk`.
   - Failure: an unknown or distrusted candidate can stream up to the
     per-session cap with no policy decision; session caps repeat indefinitely.
   - Fix: apply the same one-shot policy/meter charge before the first DATA
     frame.
   - Test: distrusted requester with a fake opener must receive no DATA frames.

3. **Unbounded coordination key material.**
   - Affected: fetch/want ledger keys and parse limits for ids/authors.
   - Failure: one held id plus thousands of junk ids creates very large string
     keys; at the 4096-answer FIFO bound this is multi-GB memory potential.
   - Fix: hash normalized key fields, and cap ids/authors accepted per request.
   - Test: many oversized requests with one held id must keep memory bounded.

4. **Blob-plane `claimsSeen` can grow forever.**
   - Affected: WebRTC `OpHave` intake; pruning runs only at claim gates.
   - Failure: fresh-handle have flood inserts unbounded state even when this
     node asked nothing.
   - Fix: prune stale/empty handle sets immediately and add a per-sender
     21006 intake limiter.
   - Test: 10k haves with fresh handles must leave no unbounded map.

## Medium

- **Candidate selection favors Sybils**: media candidates sort by pubkey before
  truncation. Rank followed/trusted peers first; strangers fill only remaining
  slots.
- **Author hint dead on the WebRTC path**: the fetch-provided peer list is
  ignored by `relayleg.Stand`'s closure. Union the passed peers with resolved
  candidates, author first.
- **Tag-group wants collide on one d-tag**: multiple literal expansions share
  one handle/parameterized address, so only the last survives. Mint one handle
  per expansion.
- **First-valid manifest can be attacker-poisoned**: pick the manifest shared by
  the plurality of valid claims.
- **Unsolicited Haves mutate `wanted`**: only fold ids from a Have whose
  request matches an outstanding tracked want.
- **Referrals ignore referrer trust**: gate referral intake by trust/serve
  policy before using its relay hints.
- **Oversized Have/fetch emission**: enforce `WantList.Limit` in the note
  matcher and batch `FetchRequest` ids; avoid draining the wanted set into one
  oversized event.
- **TURN credentials unsupported**: extend ICE config to
  URL + username + credential triples.
- **Reconciliation responder churn**: author-set scans, LRU eviction, and
  uncapped trusted senders make trusted peers able to drive CPU. Cache/index
  author sets and rate-limit trusted peers on CPU-bound paths.

## Low

- Attribute contribution credit only after actual delivery, not marker receipt.
- Check NIP-40 expiration on 21006 locally as well as at relays.
- Add a tag-only `retracted` spelling to the 30008 projection.
- Rate-limit undecryptable signal logging.
- Bound `peerCapabilities` with LRU/TTL.

## Not covered

`followobserved.go`, `verdicts.go`, healer/canary relay behavior, `OpenServe`
internals, Blossom endpoints, wasm TURN wiring, repository chunkstore, and
hyfsim fabric tests.

## Verification plan

Each fix needs an adversarial unit test at its intake seam: forged marker/Have,
oversized request, fresh-handle have flood, distrusted WebRTC claim, and
trusted-peer reconciliation flood.
