# 23: `relay` module — expose pin/unpin/list over the wire

**What to build:** A v3 module so the app can see and change its own relay set.
Ticket 04 built the whole mechanism and marked "a user can still manually add a
relay" as done — true, but it lives one layer below the wire: `NetworkView.PinRelay`/
`UnpinRelay`/`PinnedRelays` (`pkg/v3/network/netview.go:101-120`) and
`ConnectionManager.Connect`/`Disconnect`/`ConnectedRelayIDs` are real, tested,
and unreachable from Dart because `cmd/hyfae_ffi` builds `module.Registered()`,
whose eight modules do not include `relay`. Every `relay.*` call the app makes is
answered `engine: unknown module "relay"` and discarded. Per the decision recorded
in `CONTEXT.md`, a manually-added relay is a **Pinned relay**: convergence keeps
it in its target set and never prunes it, so manual choice and automatic
convergence coexist rather than one silently overriding the other.

**Blocked by:** None (can start immediately; the Dart side wants 22 first)

**Status:** done

- [x] `relay` module registered in the manifest, exposing at least the four ops
      the app already calls: `list`, `add`, `remove`, `set_type`.
      Request/response types built via `module.Op[Req,Resp]` so `apidoc` reflects
      them (swarm is the cautionary counter-example — it bypasses `module.Op`, so
      `API.md` documents all 15 of its ops as "_Unknown_" and the real shapes live
      only in `pkg/swarm/service.go`).
- [x] `list` returns connected relays with the fields the UI renders today:
      `url`, `isCustom`, `relayType` — `isCustom` derived from the pinned set,
      `relayType` from `RelayType` (general/inbox/outbox).
- [x] `add` **pins** (`PinRelay`) *and* connects, so the relay is usable
      immediately instead of waiting for the next convergence tick. `remove`
      unpins; whether it also disconnects follows ticket 04's existing break-then-make
      rule (a relay carrying a live subscription is never dropped — confirm the
      same guard applies to an explicit user removal, or state the difference).
- [x] Pinned relays survive convergence: a regression test proving a pinned relay
      stays in `Convergence`'s target set when coverage would otherwise drop it.
      (The invariant test already exists — `TestConvergence_PinnedRelayCoexistsAndIsNeverAutoDisconnected`,
      `convergence_test.go:222`; this box reduces to: the same guarantee holds
      when pinning happens through the new `relay` module ops, not raw NetworkView.)
- [x] `set_type` changes a relay's `RelayType` without dropping the connection.
- [x] `API.md` regenerated (`TestAPIDoc_IsUpToDate` fails until it is).
- [x] Dart: `relay_list_provider.dart` payload keys confirmed against the real
      shapes; Node Status list, add-field, per-relay type menu and removal all work
      end to end. `relay_provider.dart`'s `relay.bootstrap` trigger either gets an
      op or is deleted — today it fires into the same unknown-module void.
- [x] Live round-trip test in the FFI suite: `relay.add` → `relay.list` shows it
      → `relay.remove` → gone.

## Comments

## Comments

**2026-09-19 — implemented.** Module at `pkg/v3/modules/relay/relay.go`, ops
`list/add/remove/set_type` all via `module.Op` (API.md regenerated — the four
ops are typed there, unlike swarm). Host handles (NetworkView +
ConnectionManager) arrive through a `relayhost` pseudo-module the FFI root
registers into the module map before `engine.New`; the relay module resolves
it via `ctx.Module("relayhost")` at Provision — avoids widening
`module.Context` for composition-root artefacts. `remove` only unpins; the
wire is Convergence's call (ticket 04's break-then-make rule — a live
subscription never loses its relay to a UI button). `set_type` re-pins with
the new `RelayType` so registry + pinned set stay in sync; connection
untouched. Added `Convergence.Tick(ctx)` (synchronous single pass) for the
pinned-survives-convergence regression test, driven through `relay.add` not
raw view calls. FFI round-trip test `TestRelayModuleFfiRoundTrip`:
add → list (isCustom) → set_type → remove → re-add. Dart side unchanged —
`relay_list_provider.dart` keys (url/isCustom/relayType) match the Go
`ListItem` JSON tags exactly; `relay.bootstrap`'s provider was deleted in
ticket 22.

**2026-09-19 — review follow-up.** Spec-review found the round-trip test
didn't actually assert "remove → gone from list" (remove only unpinned, and
list shows connected relays — a removed relay stayed visible until the next
convergence tick, i.e. the UI would show a ghost entry). Fixed: handleRemove
now also disconnects, guarded by the same SubCount > 0 check Convergence
applies — a live subscription still outranks the user's removal, but an
idle pin dies immediately. FFI round-trip test now asserts the relay is
absent from relay.list after remove.
