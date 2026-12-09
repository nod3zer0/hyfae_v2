# 03 — Flow: avatar upload survives reload (pinned-row regression)

Status: resolved (resolved — the full mirror recovery loop proven: local Blossom + transport.set + HTTP rung + readBlob after a real reload)
Blocked by: 01

## The ticket

The e2e pin for the 2026-12-06 pinned-row fix. Pre-fix, this flow died
on every reload: the avatar's row (pinned) pointed at js-twin memory
the reload emptied, the corrupt-row posture deleted it, and the avatar
was gone for good. The wasmtest pins the Go half under Node; this flow
pins the WHOLE loop — upload, reload (real page reload, not a state
reset), unlock, render — in the real browser with real OPFS.

## The flow

1. unlock (account exists from ticket 01's boot flow);
2. profile editor → pick avatar file → save;
3. assert the avatar renders NOW (the hero circle carries pixels);
4. `page.reload()` (the harness's reload — the browser's own);
5. unlock again;
6. open the profile screen: the avatar renders — assert pixels, not
   just absence-of-error (the fallback mark ALSO renders in the same
   circle shape; "no errorBuilder fired" is the honest assertion:
   the `_ResolvedAvatar` path produced an Image.memory, verifiable by
   reading the rendered widget tree? NO — the browser-tool rule:
   assert through the page. The honest page-level assertion is the
   pixel one: screenshot the circle region and check non-background
   variance. The driver helper `pixelsDifferFromBackground(x,y,w,h)`
   (CDP screenshot + a byte histogram) carries it.)

## Acceptance

Green on the fixed build; the same flow re-run against a build with
`blobfile.IsVolatilePath`'s pinned-keep reverted goes red (the
regression proof — run once by hand, record the red in the ticket,
revert back).

## Notes

- The avatar upload goes through `media.put` → profile.set with
  avatarCid/sha256 — the same path the live finding rode; no mocks.
- If the reload lands mid-engine-boot, the unlock screen may lag —
  wait on a stable marker, not a timer.
