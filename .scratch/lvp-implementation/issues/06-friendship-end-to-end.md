# 06: Add a friend end-to-end

**What to build:** The friendship slice — the first module running on the new substrate, and the smallest surface that exercises all of it (identity, network, storage, encrypted delivery, notification). One user can send a friend request to another; the recipient can accept or reject it; on acceptance, both sides persist the relationship and each is notified. This is verified through the HTTP or testbench frontend — the Flutter app is not switched over yet (that happens in the final cutover ticket).

**Blocked by:** 01, 02, 03, 04, 05

**Status:** ready-for-agent

- [x] User A can send a friend request to User B, delivered as an encrypted message via the Sealer primitive.
- [x] User B can see the incoming request and accept or reject it.
- [x] On acceptance, both users' relationship state persists as "accepted" and is queryable.
- [x] Both users receive a notification appropriate to the event (request received; request accepted).
- [x] The whole flow is demonstrable end-to-end via the HTTP or testbench frontend without touching the Flutter app.

## Done

Added `pkg/v3/modules/friendship`, the first real module on the new substrate: a bilateral friend request/accept/reject flow (`Provisioner`/`Validator`/`Handler`/`Subscriber`) delivered via the existing `Sealer` (NIP-59 gift wrap, own rumor `Kind` constant to tell friendship messages apart from other modules' sealed content sharing the same outer filter) and persisted via the existing `repository.FriendshipRepository`. Exposes `request`/`respond`/`get`/`list` operations.

Verification path (per discussion): a comprehensive two/three-identity Go test suite (`friendship_test.go`) driving real `engine.Handle`/`DeliverEvent` calls end-to-end, mirroring the established `engine/sealer_test.go` pattern, rather than standing up a new HTTP binary — neither existing frontend (`cmd/httpapi`, `cmd/testbench`) is wired to `pkg/v3/engine` yet, and this is consistent with how tickets 01–05 were verified all session.

Supporting changes: added `Store repository.Store` to `module.Context`/`ContextParams` and a new `engine.WithStore` option (no `SetStore` — nothing needs to swap the store at runtime, unlike signer/publisher). Deleted the throwaway `pkg/v3/modules/demo` module per its own doc comment, now that friendship exercises the same paths; `pkg/v3/modules/standard`'s manifest registers `friendship` instead.

Code review found 5 issues; resolved:

- **Send-before-persist ordering**: `request` and `respond` sealed-and-sent *before* persisting local state, so a storage failure after a successful send left the peer's and local state permanently inconsistent (and, for `respond`, could let a user "respond" twice). Reordered to persist first, send second, in both operations.
- **`contextFor` read `e.store` outside the lock** that guards `e.signer`/`e.publisher`, breaking the established wiring-consistency pattern (harmless today with no `SetStore`, but a latent trap for whoever adds one later by copying `SetSigner`). Moved under the same `RLock`.
- **Misleading `Kind` doc comment** claimed the rumor kind only needed to be unique "within this module's own protocol," when the subscription's own logic requires it to be unique across every Sealer-using module in the process (they all share the same outer gift-wrap+p-tag filter). Corrected the comment to state the real requirement and the fact that nothing currently enforces it.
- **Duplicated `fakeNetwork` test double** between `engine/sealer_test.go` and the new `friendship_test.go`: extracted to a shared `pkg/v3/engine/enginetest` package, both call sites updated.
- **Stale `self` on a Provision that later loses its identity** (e.g. `SetSigner(nil)` + `Restart`): `self` only got set when `ctx.Identity != nil`, never reset otherwise, so `Validate` reported a misleading "no sealer configured" instead of "no identity configured." Fixed by resetting `self`/`friendships` unconditionally at the top of `Provision`.

Added regression tests for every fix, including two using `SetPublisher`/`SetSigner` + `Restart` to exercise the send-failure and stale-identity scenarios precisely. Full backend suite green (`go build ./...`, `go vet ./...`, `go test ./... -count=1`), all new tests also race-clean.

**Deliberately out of scope** (documented in-line): two peers sending each other a request at the same moment is not specially reconciled — `Upsert`'s existing last-write-wins-by-timestamp semantics apply as-is. Flagged during ticket 05's review as "the friendship module's responsibility," and left unhandled here as a narrow, golden-path-only ticket per its own "smallest surface" scope.
