# 01 — NIP-11 relay facts at runtime

Status: resolved

## Target

`backend/pkg/v3/network/` — `netview.go` (RelayHealth extension), `connection_manager.go` (dial hook), new `nip11.go`.

## Change

1. `fetchNIP11` (already written for `cmd/relayprobe/main.go:274`) moves into `network/nip11.go` as the runtime fetcher: HTTP GET `Accept: application/nostr+json` on the relay's WS URL, parse `supported_nips`, `limitation.max_subscriptions`, `max_limit`, `auth_required`, `payment_required`, `min_pow_difficulty`.
2. On dial success (`ConnectionManager.Connect`), fetch once, store into a new `RelayFacts` struct on `NetworkView` (`RelayHealth`-adjacent, same mutex discipline), TTL 7 days, exponential backoff on failure (1h → 1d cap). No fetch for relays not in a plan; no parallel fetches for the same relay.
3. Consumers: `max_subscriptions` bounds how many standing subscriptions the connection manager places on that relay; `auth_required`/`payment_required` relays are skipped in `GetPublishRelays` unless pinned; `max_limit` caps `Filter.Limit` in `paginate`/`widenThinTagFeed` queries aimed at that relay.

## Acceptance

- Dialing a mock relay serving a NIP-11 doc populates facts; second dial within TTL issues no HTTP request (assert on a counter).
- A relay declaring `payment_required` is absent from a publish plan that doesn't pin it.
- Facts expire: after TTL the next dial refetches.
- No fetch is issued for a relay only ever seen in `DiscoveredRelaysByTag` without a plan slot.

## Non-goals

- No NIP-11 fetch on the js/browser tier (no direct HTTP socket shape there) — facts stay empty there.

## Comments

Resolved in workspace change (2026-11-16). Implementation: `network/nip11.go` (fetcher, `OnDialFetchFacts` dial hook, TTL/backoff in `budgets.go`), consumers wired — publish plan skips payment/auth walls unless pinned/outbox (`relay.go` GetPublishRelays), `WithinSubCap` drops at-cap relays from read plans, `max_limit` clamps per-endpoint page requests (`connection_manager.go` queryAll), fetcher installed in the engine root js-guarded. Note: js-tier fetch stays empty by design (documented in the ticket's non-goals). Tests: `nip11_test.go` — fetch-once-per-TTL, backoff doubling, no-fetcher no-op, non-HTTP never fetched, real httptest document parse, publish-plan wall + pin exemption, sub-cap filter, max-limit clamp (fakeConn filter recording). All green under `go test -tags sqlite_fts5 ./pkg/v3/network/`.
