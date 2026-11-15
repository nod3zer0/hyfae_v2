# 01 — NIP-11 relay facts at runtime

Status: open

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
