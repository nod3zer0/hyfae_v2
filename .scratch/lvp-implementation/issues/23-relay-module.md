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

**Status:** open

- [ ] `relay` module registered in the manifest, exposing at least the four ops
      the app already calls: `list`, `add`, `remove`, `set_type`.
      Request/response types built via `module.Op[Req,Resp]` so `apidoc` reflects
      them (swarm is the cautionary counter-example — it bypasses `module.Op`, so
      `API.md` documents all 15 of its ops as "_Unknown_" and the real shapes live
      only in `pkg/swarm/service.go`).
- [ ] `list` returns connected relays with the fields the UI renders today:
      `url`, `isCustom`, `relayType` — `isCustom` derived from the pinned set,
      `relayType` from `RelayType` (general/inbox/outbox).
- [ ] `add` **pins** (`PinRelay`) *and* connects, so the relay is usable
      immediately instead of waiting for the next convergence tick. `remove`
      unpins; whether it also disconnects follows ticket 04's existing break-then-make
      rule (a relay carrying a live subscription is never dropped — confirm the
      same guard applies to an explicit user removal, or state the difference).
- [ ] Pinned relays survive convergence: a regression test proving a pinned relay
      stays in `Convergence`'s target set when coverage would otherwise drop it.
      (The invariant test already exists — `TestConvergence_PinnedRelayCoexistsAndIsNeverAutoDisconnected`,
      `convergence_test.go:222`; this box reduces to: the same guarantee holds
      when pinning happens through the new `relay` module ops, not raw NetworkView.)
- [ ] `set_type` changes a relay's `RelayType` without dropping the connection.
- [ ] `API.md` regenerated (`TestAPIDoc_IsUpToDate` fails until it is).
- [ ] Dart: `relay_list_provider.dart` payload keys confirmed against the real
      shapes; Node Status list, add-field, per-relay type menu and removal all work
      end to end. `relay_provider.dart`'s `relay.bootstrap` trigger either gets an
      op or is deleted — today it fires into the same unknown-module void.
- [ ] Live round-trip test in the FFI suite: `relay.add` → `relay.list` shows it
      → `relay.remove` → gone.

## Comments
