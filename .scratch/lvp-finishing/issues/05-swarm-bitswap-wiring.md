# 05: Swarm — wire the media Bitswap source (minimal)

**What to build:** The recorded follow-up from ticket 21 of
lvp-implementation, chosen scope (b) of three: minimal wiring so one
honest end-to-end path works — blob put by one node is fetchable by
another over the swarm — leaving upload fan-out and restart-survival
still deferred.

Current state: the swarm module itself runs (registered via the
standard manifest), but the media module's Bitswap source was never
wired in the FFI composition root — `cmd/hyfae_ffi/engine.go` adds only
`media.HTTPSource{}`, and `swarm.go:105-114`'s SetManager doc comment
records the not-yet-wired state. Media caching over the swarm does not
function end-to-end today; that's why "swarm caching does not seem to
work" — it isn't, yet.

- Wire `media.AddSource(bitswapSource)` in the FFI root behind the
  swarm host's real Bitswap manager (resolving the same
  not-yet-wired-lifecycle seam SetManager documents).
- Update swarm.go's SetManager comment + ticket-21 notes when the state
  changes from not-wired to wired.
- Still deferred (recorded, not built): upload fan-out, restart
  survival, corrupt-bytes self-healing, precache pin cap.

**Status:** done

**Implementation notes:**

- `media.BitswapSource` (new pkg/v3/modules/media/bitswap.go): the P2P
  tier of the fixed fetch priority. Storage- and swarm-agnostic — the
  composition root hands it a fetch closure via SetFetch. Declines
  fast with os.ErrNotExist when there is no CID to ask for or no live
  host wired, so the priority walk falls straight through to HTTP; the
  45s fetch timeout bounds the whole-file reconstruction.
- Host lifecycle seam: `swarm.Service` gains Host() + OnHostChanged
  (hooks guarded by a dedicated hookMu, deliberately NOT the host-state
  mu — fireHostHooks is called from inside start/stop's write-locked
  spans, and Go's RWMutex is not reentrant; the first version of this
  deadlocked exactly there, caught by the hook tests hanging). The v3
  Swarm module forwards these through its own OnHostChanged (with the
  register-after-start catch-up so a late hook never misses a live
  host), and registers the forwarder in Provision so a Restart's no-op
  re-Provision can't double it.
- FFI root (cmd/hyfae_ffi/engine.go): swarm module pre-made-instance
  pattern (like relay's), OnHostChanged installs/clears the fetch
  closure — reconstruct via host.BS.OpenFile(ctx, root, host.Bitswap)
  to a media-prefixed temp file; media.handleGet then sha256-verifies
  before the bytes enter the v3 store, so a peer serving wrong blocks
  can only fail the fetch, never poison the store. swarm.go's
  SetManager comment updated to record the sibling seam is now wired
  (the relay Manager bridge remains the pattern's not-yet-wired
  instance).
- Tests: BitswapSource unit tests (decline without CID/host, closure
  use, clear-after-set), the e2e
  `TestMedia_BitswapSourceFetchesFromAnotherNodeEndToEnd` (mocknet pair
  mirroring NewSwarmHost's exact bsnet/bitswap/SQLiteBlockstore wiring
  minus sockets — a 600KiB chunked DAG put on the seeder, fetched
  through media.get by a node that started empty, verified, cached,
  second get served local), and two OnHostChanged lifecycle tests
  (start/stop edges, late registration). Hook tests use free port
  pairs so they're hermetic against a running desktop app.
- Still deferred (unchanged): upload fan-out on put, restart survival,
  corrupt-bytes self-healing, precache pin cap. libhyfae.so rebuilt;
  all 29 Go v3 packages + FFI roundtrip suite pass.
