# 18: bootstrap fallback when the whole convergence set is unreachable

Type: task
Status: done

## Context

A design-review grilling session (2026-11-04) found `DefaultBootstrapRelays`
(`bootstrap.go:52`) only triggers when a computed relay plan is **empty**
(`connection_manager.go:242-254,332-356`) — a day-zero node with no
pins/outbox/followers. If a node *has* a populated plan and every endpoint
in it is simply unreachable (a coordinated outage, or "all relays deleted
everything" at once), `GetPublishRelays`/the query plan still returns that
stale non-empty plan, every endpoint fails, and the operation just errors
out — no bootstrap retry, `DeliveryQueue` recomputes and fails against the
same dead plan on every retry.

## Decision

Three additions, all confirmed in the grilling session:

1. **Fallback on total unreachability, not just emptiness.** When a
   publish or query attempt finds its plan non-empty but every endpoint
   failed, fall back to bootstrap relays for *that one operation* —
   mirroring the existing empty-plan behavior. Do not permanently overwrite
   the node's longer-term relay-list state based on one failed attempt
   (avoid flapping on a transient outage).
2. **Trigger real recovery on success.** A successful bootstrap-fallback
   publish/query also kicks off a background relay-list refresh (rediscover
   and re-publish a real NIP-65 list), so the node doesn't just quietly
   keep using bootstrap relays forever without ever retrying its actual
   convergence set.
3. **Second fallback source: trusted peers' own relay lists.** Confirmed
   this doesn't exist today (`targetRelaysFor`, `convergence.go:310-339`,
   only unions followed-authors'-outbox coverage and topic-tag discovery —
   neither is "adopt a trusted peer's own kind:10002 list as a general
   fallback"). Add it: when falling back, also try relay lists already
   locally cached from trusted friends (NIP-65 data already ingested for
   ranking purposes elsewhere) alongside the static bootstrap list — this
   data is already being collected, just reuse it for a new purpose.

## Scope

- `backend/pkg/v3/network/connection_manager.go`: detect "plan non-empty,
  every endpoint failed" as a distinct case from "plan empty," on both the
  publish path (`Publish`) and the query path (wherever `Query`/`Plan`
  currently only check emptiness).
- A per-operation fallback, not a persistent state change — don't call
  whatever currently writes the node's pinned/outbox relay state.
- `backend/pkg/v3/network/bootstrap.go` or wherever `DefaultBootstrapRelays`
  lives: extend the fallback candidate list with trusted friends' cached
  relay lists (read from wherever rendezvous already stores ingested NIP-65
  lists — `node_relay_lists` per earlier research — filtered to accepted
  friends, not arbitrary followed/discovered authors).
- Trigger a background relay-list refresh/re-publish on a successful
  fallback — reuse whatever mechanism already does this on normal startup
  or relay-list change, don't build a second one.

## Testing

A populated-but-fully-unreachable plan falls back to bootstrap relays and
the operation succeeds. The node's persisted relay-list state is unchanged
by the fallback itself (only a subsequent, separate refresh changes it). A
trusted friend's cached relay list is tried as a candidate alongside the
static bootstrap list. A transient single-relay failure (plan has other
healthy endpoints) does NOT trigger bootstrap fallback — only total
unreachability does.

## Comments

Implemented all three legs, in `backend/pkg/v3/network/`:

**Fallback on total unreachability** (`connection_manager.go`): `Publish`
now retries via a new `unreachableFallbackEndpoints()` helper whenever the
plan was non-empty but every endpoint failed — distinct from the pre-existing
empty-plan case, which is left untouched and still only tries the static
bootstrap list. `Query` was refactored to extract its dial/merge logic into
`runQueryRound` so the same fallback retry could reuse it without
duplicating ~35 lines of merge logic. `Plan` was deliberately left
unchanged — it only computes an endpoint list, never executes anything, so
there is no "every endpoint failed" state for it to react to.

**Trigger real recovery on success**: a new `RelayListRefresher` interface
(`type RelayListRefresher interface { RelayListChanged() }`) plus
`ConnectionManager.SetRelayListRefresher`. `modules/rendezvous.Rendezvous`
already implements the one method it needs (`RelayListChanged`, which
re-syncs and re-publishes this node's own relay list — the exact existing
mechanism the ticket said to reuse rather than duplicate) and registers
itself during `Provision` (`r.conn.SetRelayListRefresher(r)`), since it
already holds the same `*network.ConnectionManager` instance.

**Second fallback source — trusted friends' relays**: rather than threading
a new cross-package interface for this, the data lives where
`ConnectionManager` can already reach it: `NetworkView` gained
`SetTrustedFriends([]string)` and `TrustedFriendRelays() []Relay` (the
union of `OutboxRelays` for each trusted pubkey, deduped). `modules/
rendezvous.Rendezvous` (the only thing in this module tree holding both
`friendRepo` and a reference to the shared view) computes the accepted-friend
set via `friendRepo.ListByStatus(ctx, repository.FriendshipAccepted)` and
pushes it in — once at `Provision` (best-effort, same posture as the
existing relay-list seed beside it) and again on the pre-existing relay-list
reconcile ticker's tick, so a rejected/removed friend ages out within one
reconcile cadence rather than staying a fallback candidate forever. No new
goroutine or ticker was added — this rides the existing `runRelayListLeg`
cadence.

**A real pre-existing-test interaction found and fixed, not a new bug**:
`delivery_queue_test.go`'s fixture registered a `fakeDialer{conn:
&conn.fakeConn}` — the EMBEDDED struct field, not the `*controlledConn`
wrapper that actually honors `shouldFail`. Four tests that expected a
publish to keep failing started silently succeeding once the new fallback
dialed bootstrap relays through that same dialer, because the embedded
`fakeConn`'s default `Publish` always succeeds regardless of `shouldFail`.
Fixed by widening `fakeDialer.conn`'s type from `*fakeConn` to the `Conn`
interface (one field, one call site changed: `delivery_queue_test.go` now
passes `conn` itself) so the override actually applies to every endpoint
the dialer answers for, including fallback ones — not a workaround, the
fix makes the fake dialer behave like a real one would.

**Verification**: `go build ./...`, `go vet ./...` clean. Full `go test
./...` clean except `pkg/erddoc`'s `TestERD_IsUpToDate`/
`TestERD_MermaidShape` — confirmed pre-existing, caused by a sibling
ticket's (moderation voter-accuracy) new `flag_votes` table, unrelated to
this diff. New tests in `connection_manager_test.go`:
`TestPublish_TotalUnreachabilityFallsBackToBootstrap` (and confirms the
recovery hook fires exactly once),
`TestPublish_TotalUnreachabilityDoesNotPersistFallbackState`,
`TestPublish_TrustedFriendRelayIsASecondFallbackSource` (bootstrap seeds are
also made to fail in this test, so success is only possible via the friend
relay — proving it's actually consulted, not just present),
`TestPublish_PartialSuccessNeverTriesFallback` (asserts no bootstrap address
is ever dialed when the original plan already has a surviving relay).

**Not done, out of scope per the ticket**: no equivalent fallback-retry was
added to `Subscribe` (long-lived streams) — the ticket's scope explicitly
named `Publish`/`Query`/`Plan` only; `Subscribe`'s liveness/re-standing
story is a different mechanism (ticket 20's territory) and wasn't touched
here.
