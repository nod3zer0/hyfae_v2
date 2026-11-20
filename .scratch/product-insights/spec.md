# Product insights - telemetry + the user report flow

Status: open - both tickets need their grilling round (owner added
2026-11-20, verbatim notes below).

## Owner's ask (verbatim)

> "we will need gather more data. Like how long took feed loads, how
> mutch data it gathered per day, how mutch users used it, how mutch
> resources it used from availible ones, how mutch user interacted
> with others etc..."

> "for users easy way to report when something is not working (allow
> them to take screenshot and describe what happened and send it.
> Screenshot should be able to draw so they can circle things they
> dont like. Also categories are needed so we can filter bugs,
> improvements, UX issues etc...)"

## Existing plumbing to compose

- `TelemetryService` (lib/shared/telemetry/telemetry_service.dart):
  buffered events, flushes to a `--dart-define=TELEMETRY_URL` endpoint;
  empty URL = "this build sends nothing, ever" (debug/CI safe).
- `recordNav` already rides the tab switches; the diagnostics screen
  reads the store.
- The media plane's blob catalog (sizes, pin states) and the
  rendezvous participation ledger are the resource-usage ground truth
  the backend already holds.

## Grilling frontier (when this slug activates)

- Which metrics are in scope v1 (feed loads, daily bytes, session
  length, resource pressure, interaction counts) vs deferred.
- Where the data lives: viewer-local only, or the consented
  TELEMETRY_URL upload; consent UX.
- The report flow's channel: where reports GO (a nostr event? the
  telemetry endpoint? a relays-hosted inbox?).
- Screenshot capture on both tiers (the desktop embed and wasm have
  different capture paths) and the draw-to-annotate surface.
- The category taxonomy (bug / improvement / UX / performance / ...).
