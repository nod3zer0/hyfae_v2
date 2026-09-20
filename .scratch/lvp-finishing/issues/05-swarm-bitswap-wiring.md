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

**Status:** unstarted
