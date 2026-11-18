# Fix continuation and network resilience spec — 2026-11-18

This is the working document for the next implementation round. It turns the two
audits into a fix queue, and adds the missing network-resilience / participation
design. Use this as the grilling target: challenge the priorities, thresholds,
wire choices, and acceptance criteria before implementing.

Related audit notes:

- `.scratch/audits/2026-11-18-quality-performance.md`
- `.scratch/audits/2026-11-18-protocols.md`

## Repo rules for this work

- Use `jj`, not `git`.
- Do not run `dart format` across whole trees; format only edited files.
- Backend tests need `-tags=sqlite_fts5`.
- Local CI: `make ci`.
- No invented default Blossom server.

## Current state

Already landed in the current branch:

- DM delivery now works across real localrelay fabric: NIP-59 gift-wrap REQs
  no longer use the ordinary one-minute `since` cutoff.
- The raw note cache is bounded at 10,000 entries.
- Browser/wasm media cache defaults to 256 MiB.
- Malformed boot config fails at the `config` stage.
- `post.delete`/`post.create` use the shared engine helper.
- Wiki feed teasers no longer query retired wiki/community modules.
- Avatars decode at display resolution.
- ERD freshness and fatal analyzer warnings are clean.

The backend, wasm, and analyzer gates pass. The full Flutter suite still has
24 failures that are present on `main`; they should be triaged separately
because they are not caused by this branch.

## Fix queue

### P0 — protocol hardening

These are the audit's high-severity coordination holes.

1. **Admission control for markers and Haves**
   - Files: `backend/pkg/v3/network/fulfiller.go`,
     `backend/pkg/v3/network/subscriber.go`, `backend/pkg/v3/network/budgets.go`.
   - Problem: forged markers can exhaust the fulfiller cap; forged Haves can
     delta-suppress a whole discovery phase.
   - Fix shape:
     - Count a marker only when its fetch actually contributes delivered bytes
       or events.
     - Do not let an unknown peer's Have suppress later responders until that
       peer has completed a prior delivery.
     - Put marker and Have intake behind per-sender emission limits.
   - Tests: forged marker before fetch; forged Have covering all wanted ids.

2. **WebRTC whole-file policy enforcement**
   - Files: `backend/pkg/rtc/manager.go`, serve-policy/meter plumbing.
   - Problem: the direct whole-file path does not consult `ServePolicy` or the
     content meter.
   - Fix shape: charge the same one-shot policy/meter before the first DATA
     frame.
   - Test: distrusted requester receives zero DATA frames.

3. **Bounded fetch/want ledgers**
   - Files: `backend/pkg/v3/network/fulfiller.go`, parse paths for
     WantList/Haves/FetchRequests.
   - Problem: string-concatenated keys and unbounded id lists allow memory
     exhaustion.
   - Fix shape: hash normalized key material and cap ids/authors per request.
   - Test: oversized requests with one held id do not grow memory unboundedly.

4. **Bound WebRTC claim bookkeeping**
   - Files: `backend/pkg/rtc/manager.go`.
   - Problem: fresh-handle Have flood grows `claimsSeen` indefinitely.
   - Fix shape: prune stale/empty handle state immediately and add a per-sender
     21006 intake limiter.
   - Test: many fresh-handle Haves leave no unbounded map.

### P0/P1 — device performance

1. **Feed query batching**
   - Files: `backend/pkg/v3/modules/post/post.go`,
     `backend/pkg/v3/repository/sql/notes.go`, `queries/notes.sql`.
   - Problem: per-author queries, no SQL kind/limit, then per-row tag queries.
   - Fix shape:
     - Push kind and limit/cursor into the author query.
     - Batch tags with the existing `json_each` pattern.
     - Prefer one `author IN (...)` query over the per-author loop.
   - Test: one bounded page read; no whole-table fetch before UI truncation.

2. **Hot-path snapshots**
   - Files: `backend/pkg/v3/network/shelf_history.go`,
     `backend/pkg/v3/network/notestore.go`, `backfill.go`.
   - Problem: `countShelf` and related readiness checks copy the whole note
     cache repeatedly.
   - Fix shape: counted/predicate read instead of full `Snapshot()`; consider a
     `Count(filter)`-style `ContentSource` method.
   - Test: shelf readiness does not copy the full cache.

3. **Browser event pump**
   - Files: `frontend/web/hyfae_worker.js`.
   - Problem: fixed 50 ms polling even when idle.
   - Fix shape: adaptive interval with immediate wake on new engine output.
   - Test: idle interval backs off; event burst latency remains bounded.

4. **Boot model and fan-out**
   - Files: `frontend/web/hyfae_worker.js`,
     `backend/cmd/hyfae_ffi/engine.go`.
   - Problem: the suggestion model is re-base64ed at boot and boot components
     independently dial relays.
   - Fix shape: persist/lazily load the model; add a shared network-readiness
     or dial-budget gate.

### P1 — code cleanup

- Scope profile-version rebuilds to the card/avatar provider instead of the
  whole feed screen.
- Rate-limit repeated undecryptable-signal logs.
- Split only where a new file genuinely improves reviewability; avoid
  cosmetic reorganization.
- Remove `hy_poll_event_json` only when the ABI allows; keep ABI stability.

## Participation measurement

The app should show, and later be able to act on, local evidence of who is
actually carrying the network. Torrent-style seed/leech semantics are the model,
but Hyfae's units are signed events, verified media chunks, and relay routing,
not arbitrary bytes.

### What exists

- `backend/pkg/v3/repository/contribution.go` records observed serving rows:
  peer, served ids, weight, timestamp, kind, requester.
- `backend/pkg/v3/modules/rendezvous/rendezvous.go` already exposes
  `rendezvous.contribution`, decays entries with a seven-day half-life, and
  writes the local `fn:contribution` axis.
- `backend/pkg/v3/network/netstate.go` already reports wants received, answered,
  declined, served items/peers, welcome usage, relay health/usefulness, pending
  requests, and emitted coordination events.
- The frontend reads `net.state` in the diagnostics and standing-request
  screens.

### Gaps

- No single "participation" read combining item and byte volume, request
  outcomes, and relay usefulness.
- No per-contact inbound/outbound ratio.
- No durable rolling-window snapshot, only current process counters.
- No user-facing seed/leech panel.
- Marker credit can be recorded before actual delivery in some paths.

### Design

1. **Local participation record**

   Add one durable, privacy-preserving local record per peer and direction:

   - `peer`
   - `direction`: `served_by_peer`, `served_to_peer`
   - `plane`: `event`, `blob`, `relay`
   - window bucket: 24h / 7d / 30d
   - `items`
   - `bytes`
   - `requests`
   - `answered`
   - `declined`
   - `lastAt`

   Do not store note bodies, blob paths, search text, or per-note timelines in
   this table. Existing detailed request history can remain separate.

2. **Metrics**

   Compute all of these locally, with a decayed or rolling-window denominator:

   - `served_ratio = served_bytes / received_bytes`
   - `exchange_ratio = served_items / received_items`
   - `service_ratio = answered_requests / received_requests`
   - `availability = held_relevant_items / requested_items`
   - `relay_usefulness` from `RelayRanker`
   - `coordination_burden = received_wants / answered_wants`

   A simple UI classification, not an enforcement gate:

   - seed: `served_ratio >= 1.0` and non-trivial volume
   - balanced: near 1.0
   - leech: `served_ratio < 1.0`
   - idle: negligible volume

   Classification should never be shown as punishment while it is
   measurement-only.

3. **Backend surface**

   Prefer one new read over changing the existing public contribution axis:

   - `rendezvous.participation` returns:
     - `own`: the local node's counters and ratios
     - `peers`: per-contact observed participation
     - `relays`: relay usefulness and route-health rows
   - Extend `net.state` with a compact `participation` panel only if that does
     not duplicate the same data.
   - Extend `ContributionRepository` or add a sibling participation repository
     with byte counters. Do not put raw content into the table.

4. **Instrumentation points**

   - `Fulfiller` successful event delivery
   - `Backfill` successful fetched-event ingestion
   - `rtc.Manager` successful blob/chunk delivery
   - relay query/subscription/publish success and failure
   - HTTP/Blossom fallback may be counted separately because it is not
     peer-cooperative participation

5. **Privacy**

   Participation counters are local by default. Do not publish byte-level
   participation. The existing decayed contribution axis may remain, but it must
   not become a self-reported global byte counter.

### Acceptance

- A two-engine relay test produces correct inbound/outbound counters.
- A three-node test produces a per-peer ratio that distinguishes seed, leech,
  and idle.
- Restarting the app preserves the 24h/7d/30d buckets.
- The diagnostics screen shows the same values as `net.state`/`participation`.
- Sybil floods cannot grow the table unboundedly.

## Relay resilience, rendezvous, and friend routing

The goal is that relays behave like internet routers: useful, replaceable, and
ephemeral as routing hints. Identity and content remain nostr events; a relay is
not an identity anchor.

The current implementation already has most of the pieces:

- Kind `10002` NIP-65 relay lists are ingested into `NetworkView`.
- `InboxRelays`/`OutboxRelays` drive publish/query planning.
- `Convergence` keeps pinned relays plus coverage relays for followed authors.
- `ConnectionManager.unreachableFallbackEndpoints()` already falls back to
  bootstrap relays plus followed friends' advertised outboxes.
- `RelayRanker` credits relays that actually served wanted content.
- Kind `21007 Referral` carries "this author was last seen here", with the
  author's own `kind:10002` stamp.
- Kind `11002 RelayMigration` can rewrite a trusted peer's relay list.
- `rendezvous.relayList.fetch` queries known people for current kind `10002`.
- `rendezvous.wantlist.broadcast` can publish generic author/tag/event wants.

### Missing behavior

1. No unified route table with source, freshness, health, and trust.
2. Only total-unreachability uses friend relays; partial plan degradation is
   less adaptive.
3. Friend relay lists are fetched by relay REQ, not through the peer-to-peer
   wantlist plane.
4. There is no explicit failover lifecycle for a dead pinned/home relay.
5. There is no visible route-coverage metric: which follows are reachable
   through which relays, and which relays are load-bearing.
6. Migration and fallback behavior are not integration-tested as one path.

### Proposed design

#### 1. Peer route table

Add a route record per `(peer, relay, role)`:

- `peer`
- `relay_id`
- `role`: inbox/outbox/both
- `addresses`
- `source`: `pin`, `self_list`, `peer_list`, `migration`, `referral`,
  `wantlist`, `topic_signal`, `bootstrap`
- `seen_at` / `verified_at`
- `health`: healthy/degraded/unreachable
- `usefulness`
- `trust`
- `temporary`

The table is a routing cache, not a pinned configuration. Only user pins are
permanent. Temporary routes expire or are demoted when they stop answering.

#### 2. Planning hierarchy

Publish/query planning should use:

1. Own pins and own advertised relays.
2. Fresh canonical `kind:10002` lists for the target peer.
3. Healthy relay-ranked routes from the route table.
4. Fresh friend-list routes.
5. Fresh referral routes.
6. Bootstrap only as the last-resort ignition set.

Bootstrap must never become the stable answer when a fresh friend list exists.

#### 3. Failover lifecycle

Triggers:

- dial failure
- publish round failure
- query timeout
- subscription death/restand failure
- repeated canary miss
- congestion notice
- wipe/migration verdict
- fresh relay-list change

Behavior:

- Prefer remaining healthy relays; do not abandon the whole plan on partial
  failure.
- If the whole current plan is unreachable, build a temporary fallback set from
  fresh friend lists, referrals, and finally bootstrap.
- Mark temporary relays as `Temp`, not pins.
- Re-stand subscriptions on the new plan.
- Backfill gaps missed during the outage.
- Use backoff for the failed old route; do not forget it immediately.
- If the fallback proves stable over several successful rounds, it may become a
  preferred temporary route, but still not a user pin without explicit action.

#### 4. Wantlist-based relay-list discovery

Use the existing generic wantlist, not a new kind:

- Ask: `WantList{Authors: [<contacts missing lists>], Kinds: [10002]}`.
- Peers answer with `Have` for the kind-10002 editions they hold.
- The requester fetches the named editions verbatim and ingests them through
  the normal kind-10002 path.
- Use existing kind `21007 Referral` as the immediate hint when a peer holds no
  list edition but knows where an author was last seen.

This keeps relay discovery peer-cooperative instead of assuming every relay is
permanently reachable.

#### 5. Migration and backward compatibility

- `kind:10002` remains the canonical, wire-compatible source of truth.
- `kind:11002` is an optional fast-path update, not a replacement for `10002`.
- A migration is accepted only from a trusted author and must match the
  announced relay role.
- When changing own outbox/inbox:
  - publish the new `10002` edition;
  - publish `11002` as a hint;
  - keep the old relay in the read plan during a grace window;
  - do not silently unpin or delete a user relay;
  - avoid rapid oscillation with debounce and overlap.

This preserves compatibility with generic NIP-65-aware clients while letting
Hyfae react faster when a route dies.

#### 6. Visibility

Add to network diagnostics or a new network map panel:

- reachable follows / total follows
- relay coverage per followed author
- routes learned from each source
- failed-route age and next retry
- temporary fallback usage
- friend-list freshness
- relay usefulness

This should make "our home relay died but friend relays carried us" observable
rather than accidental.

### Acceptance

- If the only pinned/home relay dies, a node still publishes and reads through
  fresh friend routes.
- `net.state` reports the old route unhealthy and the temporary fallback active.
- Relay-list discovery through wantlists obtains current friend lists without
  assuming the friend's relay is reachable.
- A trusted peer's relay migration is reflected without breaking a generic
  client reading only `10002`.
- Rapid relay migration does not flap outbox/inbox planning.
- A Sybil flood of relay lists/referrals cannot grow the route table unboundedly.

## Open questions for grilling

1. Should participation be counts only, bytes only, or both? Which is the
   default user-facing number?
2. Should seed/leech classification gate any future serving behavior, or remain
   read-only for now?
3. Is a friend a direct follow, mutual follow, trust-scored peer, or every
   connected peer?
4. How many fallback relays may be dialed automatically before asking the user?
5. Should automatic fallback ever persist a relay after repeated success, or
   must the user pin it explicitly?
6. How fresh must a friend relay list be before it outranks bootstrap?
7. Should `kind:11002` become normative or stay optional?
8. What grace window should the old outbox stay readable during migration?
9. Should referral routes be usable for publish targets, or only query targets?
10. Should topic-signal relays participate in failover, or remain topical only?
11. What is the minimum evidence before a temporary route is preferred over the
    canonical friend list?
12. Should we expose byte counts in diagnostics if they are never published?
13. Which plane defines participation: signed events, media blobs, relay
    routing, or all three?
14. What is the minimum useful participation window: 24h, 7d, or both?
