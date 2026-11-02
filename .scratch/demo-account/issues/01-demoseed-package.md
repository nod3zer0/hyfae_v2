# 01 — demoseed package: the deterministic runner

Type: task
Status: open

## Body

Build `backend/pkg/v3/demoseed` with:

- `Seed(ctx, Options) (Result, error)`. `Options{SlotDir, WorkDir,
  AnchorDays []int...}`; `Result{Pubkey, Counters}`.
- Engine composition following `newPersona`
  (`pkg/hyfsim/world.go:189-366`): per persona — identity from a pinned
  mnemonic (deterministic pubkeys), `sqlstore.NewStore(<dir>/
  hyfae_v3.db, WithLocalPubkey)`, `engine.New(module.Registered(),
  WithSigner, WithPublisher, WithStore, WithDataDir, WithNotifier(...))`,
  all eight registered on one `enginetest.FakeNetwork`.
- Copies (with citation comments) of the unexported hyfsim pieces:
  `storeNotifier` (world.go:447 — MemoryNotifier swallows notification
  rows), `simRelayHost` (world.go:87 — module boot must not stand a real
  relay stack), `preSeedSwarmDisabled` (world.go:679).
- Clock: pin `rating.Now` to an anchor behind real now, step by whole
  days between act batches (wot.DecayFactor floors to days,
  wot.go:139-146); `defer` restore `rating.Now = time.Now` and
  `rating.TrustShareDebounce` (shrink before engine construction so
  share broadcasts drain fast).
- Act runner: `{persona, module.op, request}` triples via
  `engine.Handle`; `@by:<name>[#N]` / `@pk:<name>` refs resolved from
  recorded op responses.
- Drain waits poll store-row counters with a bounded deadline — never
  sleeps (doctrine: counters over wall-clock).
- Graceful shutdown of all engines and stores; fake personas' WorkDir is
  caller-owned.

Blocking: none — everything stands on this.

## Comments
