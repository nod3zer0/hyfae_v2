# 06: Make nop2p the default build; overlay stays tagged

Status: **deferred by decision** (2026-10-31 grilling, spec decision 5) —
do not start until ticket 04 has shipped and ticket 08's media-rung
tallies have run in staging. Flipping the desktop default *before* the
replacement rungs exist in production makes the change untestable in
place; once 04 is live the flip itself is a one-commit build-flag change
plus the soak gate below.
Blocked by: ticket 04 (direct event path replaces the ygg one), ticket
08 (it is the measurement source for the gate below), and the gate itself

## Problem

Desktop and wasm currently run different network stacks: the desktop
boots the yggdrasil overlay + libp2p swarm (pkg/v3/network/p2p) whose
only live production role is the Bitswap media rung, while events/news
already flow over relays everywhere and media has its WebRTC + mirror +
Blossom rungs (media.go:69). One stack for all tiers removes the tier
divergence, the bootstrap infrastructure, and the wasm question (the
compile probe in `.scratch/wasm-yggdrasil/research.md` becomes moot).

## Design

1. Build tags: `nop2p` becomes the default for all shipped builds
   (desktop, FFI, wasm); the overlay stays compilable via an explicit
   `-tags p2p` escape hatch for one release cycle, then ticket-gated
   from metrics.
2. Parity check (the only real risk): with the swarm stub, the media
   ladder loses exactly one rung (Bitswap). Assert the remaining
   rungs — cache → WebRTC (ADR 0038) → hinted mirror → Blossom — cover
   the fetch classes the swarm served, incl. the swarm module's UI
   status contract (the nop2p stub's "announcing" shapes, service_stub).
3. The overlay is retained, not deleted: parked for
   `parked-yggdrasil-ephemeral-relays.md`. Removal of pkg/v3/network/p2p
   is a future ADR, mirroring the v2-retirement discipline
   (precedent exists — old pkg/{swarm,relay,yggdrasil,store} retirement).

## Where

- `cmd/hyfae_ffi/wire_swarm.go` / `wire_swarm_stub.go` — already
  platform-shaped; extend the same split to build defaults.
- `pkg/v3/modules/media/media.go:69` — ladder docs + rung wiring.
- Packaging/CI build flags wherever `-tags nop2p` is set today.

## Acceptance

- Default desktop build boots nop2p; media fetches traverse the four
  remaining rungs; swarm status surfaces report the tier as absent
  through the same shapes the wasm tier already renders.
- `-tags p2p` build still boots the overlay (CI keeps both green).
- Fallback-metrics gate recorded: share of media fetches landing on
  mirror/Blossom after ticket 04 ships, measured across one staging
  period, must be ≤ the budget agreed in the spec's open questions
  before the escape-hatch tag is ever dropped.

## Tests

- Build-matrix CI: default and `-tags p2p` builds both compile+unit green.
- Wire (doctrine 1): media fetch with no swarm host walks cache →
  WebRTC → mirror → Blossom in order, sha256-verified at the store
  boundary (existing handleGet discipline) — assert rung order with
  instrumented sources.
- Soak: staging window with fetch-rung telemetry on, metrics exported to
  the ticket (this is the gate's evidence).
