# 04 — network races: PeerListRelays, RelayFact, subscription leg defer, migration fold

Type: task
Status: resolved
Priority: P0
Source: review P0 #6, #7, #20

- `netview.go:626-648` `PeerListRelays` reads `relayLists`/`withKnownAddresses` after `RUnlock` — collect under the lock (sibling `TrustedFriendRelays` is the pattern).
- `nip11.go:213-216` `RelayFact` reads `relayFacts` with no lock — add `RLock`.
- `subscription_liveness.go:149` `defer current.release()` pins the receiver at defer time; re-stood legs leak live REQs. Fix: `defer func() { current.release() }()`.
- `netview.go:1466-1481` `applyMigrationLocked` replaces the stored relay wholesale (empty Addresses deletes learned dialables; append doesn't dedupe) — fold through `foldedLocked`.

Acceptance: `go build -race` + targeted tests on the subscription re-stand loop and migration path.

## Comments

## Answer (2026-12-01)
All four sites fixed. Key correction to the original report: `PeerListRelays`'s bug was the inverse of the suggested shape — `withKnownAddresses`'s contract says callers hold at least the read lock (`relayByID` is lock-free), so the fix holds `RLock` across the whole body (the `relaysOfType` pattern), not "collect under the lock then call unlocked".
Verification: `go test -tags sqlite_fts5 ./pkg/v3/network/` green; `-race` on Liveness/Subscription/Migration/PeerList/NIP11/decay green after also fixing the test helper.
Notes for later:
- Pre-existing (reproduced at parent revision, NOT from these fixes): `TestHealer_RelayMigrationCrossesRealHubSigned` trips a DATA RACE inside `go-nostr` v0.52.3 `Relay.ConnectWithTLS` — upstream; pin/upgrade or wrap.
- Pre-existing test-infra race fixed here: `fixedClock` in `netview_decay_test.go` was unsynchronized while background goroutines read it — mutexed.
- Full-package `-race` run still flagged nothing else in-scope; healer test needs the upstream race resolved or a skip.
