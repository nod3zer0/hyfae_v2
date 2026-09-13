# 04: Relay transport + convergence

**What to build:** A live connection to real Nostr relays over WSS on the new network layer, plus the relay-selection behavior that makes Hyfae's networking actually resilient rather than a fixed list a user types in once. On first run, the client connects to a small hardcoded set of bootstrap relays (day-zero ignition only). From there, it actively converges toward better-coverage relays as it learns which relays the people it follows actually use — reusing the existing greedy set-cover selection logic already proven in the old codebase, not reinventing the algorithm. This selection keeps running and adjusting over time; it isn't a one-time choice made at startup.

**Blocked by:** 02 (publishing/reading relay lists needs a signer)

**Status:** ready-for-agent

- [x] A fresh install with no configured relays can still connect to the network and start operating, via the hardcoded bootstrap seed.
- [x] The client can publish an event to and read events from a real relay over WSS.
- [x] As the client learns which relays the people it follows use (via their published relay lists), it converges its connections toward better-coverage relays rather than staying fixed on the bootstrap set.
- [x] Convergence is ongoing, not one-time — introducing a new followed person with different relay usage visibly shifts which relays the client prefers.
- [x] A user can still manually add a relay, and manual and automatic selection coexist without one silently overriding the other in a surprising way.

## Done

Added `WSSDialer`/`wssConn` (`pkg/v3/network/dialer_wss.go`) — the first real, non-fake `Dialer`/`Conn` implementation, built on go-nostr's `Relay`, verified against a real relay (`pkg/testbench/localrelay`) over an actual WSS connection for publish/query/subscribe.

Added `DefaultBootstrapRelays` (`bootstrap.go`) for day-zero ignition, pinned-relay support on `NetworkView` (`PinRelay`/`UnpinRelay`/`PinnedRelays`), `SelectByCoverageOutbox` (the read-side counterpart to the existing `SelectByCoverage`, sharing its greedy set-cover core via a new `selectByCoverageLocked`, parameterized by `RelayType` — reusing the algorithm rather than reinventing it), and exported `Connect`/`Disconnect`/`ConnectedRelayIDs` on `ConnectionManager`.

Added `Convergence`, a `BackgroundService` (mirroring `Healer`'s Start/Loop/Stop shape) that on every tick computes pinned relays + up to `MaxRelays` covering the outboxes of the people we follow (falling back to the bootstrap seed when nothing is known yet) and reconciles live connections to match.

Code review found 7 issues; resolved:

- **Break-then-make relay migration**: `converge()` now connects to every target relay first and, if any target relay fails to dial, skips pruning entirely for that tick — a relay falling out of the target set stays connected until its replacement is *confirmed* reachable, never opening a connectivity gap.
- **Convergence could silently kill a live subscription**: a relay carrying a live subscription (`NetworkView.Health(id).SubCount > 0`) is now never disconnected by convergence, regardless of coverage — this also narrows the most likely trigger for concurrent Close()-vs-in-use access on the same relay connection.
- **`ConnectionManager.dial` held its mutex across the blocking network I/O**, so one slow/hanging relay dial stalled every other Publish/Query/Subscribe/Connect/Disconnect call app-wide. The lock is now held only for the map lookup/insert; a benign double-dial race (two goroutines dialing the same not-yet-pooled relay) is resolved by keeping whichever pooled first and closing the loser.
- **`wssConn.Subscribe`'s forwarding goroutine leaked** when cancelled while blocked mid-send with nobody reading: added a `done` channel guarding the send, matching the idiom already used one layer up in `ConnectionManager.Subscribe`.
- **`Convergence.weight` was unsynchronized** despite `SetCoverageWeight` being callable after `Start()`: guarded with an `RWMutex`. `MaxRelays` remains a plain field, documented as configure-before-`Start()`-only, consistent with `Healer`'s tuning fields.
- **`PinnedRelays()` was fetched twice per tick**: `converge()` now fetches it once and threads it through `targetRelaysFor`.

Added regression tests for each fix, including a goroutine-leak detector for the Subscribe fix and a concurrent-dial/slow-dial test pair for the `dial()` fix. Full backend suite green (`go build ./...`, `go vet ./...`, `go test ./... -count=1`), and the whole `pkg/v3/network` suite is race-clean except two tests (`TestWSSDialer_SubscribeReceivesALiveEvent` and its sibling leak test) that trip a pre-existing data race entirely inside go-nostr v0.52.3's own `Relay.Close()`/`ConnectWithTLS` internals — documented in-line on both tests, not fixable from this codebase, and confirmed functionally correct (passes reliably without `-race`).
