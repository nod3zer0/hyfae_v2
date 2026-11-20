# 02: User report flow - screenshot, draw, describe, categorize

Type: task
Status: open - needs its grilling round (owner note 2026-11-20).

## Owner's ask (verbatim)

> "for users easy way to report when something is not working (allow
> them to take screenshot and describe what happened and send it.
> Screenshot should be able to draw so they can circle things they
> dont like. Also categories are needed so we can filter bugs,
> improvements, UX issues etc...)"

## Candidate shape (the grilling refines)

- The report entry point: a row in the drawer (the redesign just
  landed it) and/or the options sheets.
- Capture: screenshot the current screen (both tiers have different
  capture paths - the desktop embed and wasm), then an annotate layer
  (draw/circle over the still).
- The description field + the category picker (bug / improvement /
  UX / performance / other) - filterable on the receiving side.
- The delivery channel: the grilling decides (a nostr event to the
  owner's inbox, the telemetry endpoint, or a relays-hosted surface).

## Open questions (grilling)

- The delivery channel and its trust posture (who can read reports).
- Screenshot capture per tier; what redacts (DMs must never ride a
  shared screenshot by accident).
- The annotation tool's scope (freehand only vs arrows/text).
- The category taxonomy and whether reports carry automatic context
  (the app version, the current screen id, the recent telemetry tail).
