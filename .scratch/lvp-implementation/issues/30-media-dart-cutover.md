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

**Status:** open

- [ ] Compose attach-upload cut onto the v3 media path (per 21's chosen surface —
      presumably a media/block op on `swarm` or a dedicated module; 21's `API.md`
      output is the contract). Real progress/failure UI: an upload that fails says
      so; an attachment that resolves renders.
- [ ] The NIP-92 `imeta`/`cid`/`fallback` tagging 18 built is driven from this
      path — attaching media actually produces the tags on `post.create`.
- [ ] Post cards and media viewer resolve attachments through the plane instead
      of raw urls only; `cached_media_screen.dart` keeps working against
      `swarm.media.cached` (note its `nop2p` build-tag gap — under `nop2p` that op
      doesn't exist and the provider re-throws; decide whether that screen hides
      itself or says why).
- [ ] Settings: Blossom-fallback toggle either gets a real v3 config surface or is
      removed with the rest of its plumbing — decide against what 21 actually
      exposes, don't invent a `media.config` module for a toggle unless the
      fallback behavior is real.
- [ ] 22's compose stub and any `mediaUpload`-era dead constant removed.
- [ ] Live round trip: attach → post shows media → second node (testbench peer)
      resolves it through the plane.

## Comments
