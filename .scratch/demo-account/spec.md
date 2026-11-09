# Spec: demo account

2026-11-02. User brief: one mock account that shows every feature of the
app — posts with fact checks, reposts, trust-ordered feed, labels, the
full trust story, wiki corrections, notifications and DMs — so the app
can be clicked through on demand. Data is seeded through the backend;
relays and users may be fake.

## Decisions (taken with the user)

- **Delivery.** A "Demo" row in the account picker. First tap seeds and
  boots the account automatically; no CLI step, no passphrase prompt.
- **Content.** A deterministic scripted scenario in-repo (no LLM run,
  no committed store blob). Reviewable in a diff, identical on every
  device (pinned mnemonics), doubles as regression material.
- **Through the backend.** The demo store is a real `hyfae_v3.db`
  produced by real op calls on real engines over a fake wire
  (`enginetest.FakeNetwork`). Never SQL fixtures, never
  `MockHyfaeEngine` (tests-only, ticket 35 doctrine).
- **Scope.** Everything: feed trust ordering, attached fact-check cards
  with vote tallies, community notes, moderation labels (trusted and
  untrusted tiers), reposts, rating/trustBreakdown fan-in with friend
  and follow-only peers, Corrections tab, wiki revisions + wiki.revised,
  notifications (commented/mentioned/rated/DM), a DM thread, network
  map, WoT history, diagnostics.

## Architecture

- `pkg/v3/demoseed`: library `Seed(ctx, Options) (Result, error)`.
  Composes 15 engines (demo + 14 scripted personas) on one FakeNetwork
  following the `newPersona` wiring in `pkg/hyfsim/world.go` (with the
  three small unexported pieces copied: storeNotifier, simRelayHost,
  preSeedSwarmDisabled — cited to world.go; production must not import
  the sim harness). Acts are `{persona, module.op, request}` triples
  driven through `engine.Handle`.
- `cmd/hyfae_ffi/demo_seed.go`: `//export hy_demo_seed(requestJSON)`,
  following the `hy_slots_json` precedent (free-standing, works with no
  booted engine, errors inside the JSON). Idempotent (existing
  `mode:"demo"` slot → `reseeded:false`), `force:true` deletes only
  demo-mode slots (hard refusal otherwise) and re-seeds. Seals the demo
  identity, writes `slot.json` with `mode:"demo"`, places the DB at
  `<dataDir>/<pubkey8>/hyfae_v3.db`.
- Frontend: defensive autoload of the symbol (row hidden on old .so and
  on web), `_DemoAccountRow` in the picker, busy/failure/reset states,
  auto-boot via `BootRequest(passphrase: kDemoPassphrase, accountPubkey)`
  — `createAccount` stays false so phrase/name/tour screens are skipped.

## Threat model — the public demo passphrase

The demo envelope is sealed with a public constant passphrase
(`demo-mushroom-grove`, ≥8 chars per sealedkey.MinPasswordLength). This
is deliberate: the account signs nothing of value, its content is 100%
scripted, and any reader of this repo can regenerate the byte-identical
account. A random passphrase returned once cannot survive logout without
persisting a secret the envelope design explicitly refuses to persist.
The constant buys zero-friction re-entry at zero custody cost.

## Known limitations (do not ticket promises against these)

- Only the rating module clock (`rating.Now`) is fakeable. `nostr.Now()`
  event timestamps are not: post/wiki/comment/DM/notification times all
  read as "today" in a seeded account, while trust decay, Corrections
  rows, and WoT history show real day-age variety.
- The seed runs inside the app process. `rating.Now` and
  `TrustShareDebounce` are restored before `Seed` returns, or the next
  `hy_init` inherits a pinned clock.
- Trust shares are timer-debounced; the seeder waits on store-row
  counters, never on sleeps.

## Richer social and collaborative scenario (2026-11-09)

The scripted scenario now contains 15 named people and 40 additional ordinary social posts alongside the original moderation/trust story. Feed reading returns 52 posts. Everyday content includes meals, pets, music, weather, bikes, travel, work, crafts, and home life rather than making every card a contested factual claim. It also includes ordinary comments and reposts.

Two existing articles now carry collaborative histories across ten editors, including competing signed forks, mainline synthesis revisions, merge proposals, reasoned whole-version endorsements, and 15 ordinary comments rooted at immutable revision events. These are generated through real operations and signed events, not UI-only fixture objects. When `q = 0.5`, the seed is an abstention: it does not produce a trust-share row merely to satisfy the old balanced-evidence fan-in count.

## Tickets

- `issues/01-demoseed-package.md` — the runner.
- `issues/02-scenario-script.md` — cast, acts, counter table (blocked by 01).
- `issues/03-ffi-abi.md` — `hy_demo_seed` (parallel with 02).
- `issues/04-frontend-picker-row.md` — picker UX (blocked by 03).
- `issues/05-hardening-and-polish.md` — determinism + latency + docs (blocked by 02-04).
