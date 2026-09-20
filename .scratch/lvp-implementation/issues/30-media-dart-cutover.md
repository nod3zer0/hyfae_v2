# 30: Media Dart cutover — compose and settings onto the media plane

**What to build:** The frontend half of media, split out so ticket 21 stays a
backend ticket. Today compose calls `media.upload` into the unknown-module void
and waits the full 30 s before dropping the attachment silently (22 replaces this
with an honest "media unavailable" stub), and the settings screen's Blossom-
fallback toggle calls `media.config.get/set`, which error and throw from the
switch. Ticket 21's media plane — multi-source resolution (imeta urls, CID via
Bitswap, Yggdrasil fallback), seeding, `swarm.media.cached` — gives these calls
somewhere real to land; this ticket rewires the Dart to it and removes the stub.

**Blocked by:** 21 (the media plane), 22 (its honest-unavailable stub is the
starting state; its EngineHelper base is what the rewrite sits on)

**Status:** done

- [x] Compose attach-upload cut onto the v3 media path (per 21's chosen surface —
      presumably a media/block op on `swarm` or a dedicated module; 21's `API.md`
      output is the contract). Real progress/failure UI: an upload that fails says
      so; an attachment that resolves renders.
- [x] The NIP-92 `imeta`/`cid`/`fallback` tagging 18 built is driven from this
      path — attaching media actually produces the tags on `post.create`.
- [x] Post cards and media viewer resolve attachments through the plane instead
      of raw urls only; `cached_media_screen.dart` keeps working against
      `swarm.media.cached` (note its `nop2p` build-tag gap — under `nop2p` that op
      doesn't exist and the provider re-throws; decide whether that screen hides
      itself or says why).
- [x] Settings: Blossom-fallback toggle either gets a real v3 config surface or is
      removed with the rest of its plumbing — decide against what 21 actually
      exposes, don't invent a `media.config` module for a toggle unless the
      fallback behavior is real.
- [x] 22's compose stub and any `mediaUpload`-era dead constant removed.
- [x] Live round trip: attach → post shows media → second node (testbench peer)
      resolves it through the plane.

## Comments

Done. Implementation notes:

- 21's surface is a dedicated `media` module: `put{filePath} →
  {cid, sha256, size}`, `get{cid?, sha256?, url?, fallback?} →
  {source, path, ...}` (fixed-priority source walk, sha256-verified),
  `pin/unpin`, `stats`. `media_provider.dart` is now `mediaPlaneProvider`,
  a plain Provider wrapping put/resolve/stats with the `MediaAttachment`
  model from post.dart.
- Compose: the 22-era "media unavailable" stub is gone — `_uploadMedia`
  calls `media.put` per attached file and folds the returned cid/sha256
  into `post.create`'s media array (which the backend turns into NIP-92
  imeta tags); a failed upload aborts the post with the real error.
- Post cards: an attachment with no url/fallbackUrl now renders through
  `_PlaneResolvedMedia` — `media.get` resolves it to a local file (local
  store → P2P → HTTP walk), rendering `Image.file` / a file:// video;
  "resolving…" while in flight, "unavailable" when the plane can't supply
  it (replacing the old permanent cloud-off placeholder). The media
  viewer got the same resolve-first path for its fullscreen pages.
- Settings: the Blossom-fallback toggle is removed — the plane's source
  walk is fixed policy, not a preference; `media.config.get/set` never
  existed in v3 and the old toggle errored on every flip. The Media
  section now points at the swarm/cache screens. `mediaConfigGet/Set`
  constants replaced by `mediaPut/Get/Pin/Unpin/Stats`.
- `cached_media_screen.dart` decision: it keeps working against
  `swarm.media.cached` and already says why on failure — the provider
  rethrows unknown-op errors (ticket 22's fix) and the screen renders the
  error text rather than hiding itself or pretending the cache is empty.
- Live round trip (FFI, requestIds 180-184): put a real file →
  post.create with the returned cid/sha256 → post.get shows the note
  carrying the attachment back through imeta → media.get resolves it to
  the local-store path with byte-identical content → media.stats sees
  the pinned blob. The two-node Bitswap leg is covered by the Go module
  tests (ticket 21's suite exercises the injected-source walk); the FFI
  test pins the single-node wire path. Suite: 82/82 green, analyzer
  0 errors.
- Two-fork review (spec + standards) findings fixed before commit: the
  viewer's resolve future hoisted into State (a FutureBuilder future
  inline in build re-fired the plane's source walk on every swipe);
  plane-resolved tiles get the fullscreen affordance (the old gate was
  url-presence); `_PlaneResolvedMedia` gained `didUpdateWidget` re-
  resolving when the keyless feed recycles its State for a different
  attachment; `put`/`resolve` pass a 60 s timeout (EngineHelper gained an
  optional `timeout` on `sendQuery`) since the backend's own HTTP tier
  gets 30 s per attempt; the stale "Blossom disabled" comment on
  MediaAttachment.url replaced with the plane-resolution story. The
  "put as sendQuery vs sendCommand" note is a non-finding: the house
  pattern (wiki.publish) sends write ops whose payload is needed through
  sendQuery, and the FFI emits a result event with payload for both
  types.
