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

## Settled (grilling 2026-11-20)

- **Q1**: all five metric groups, minimal per group (feed loads,
  bytes/day, sessions, disk+resources, interaction counts). Full
  capture at this scale; sampling later.
- **Q2**: the consented TELEMETRY_URL upload — the build-config
  posture (empty = sends nothing) extended with a visible settings
  toggle naming what is collected, with an off that means off.
- **Q3**: aggregate daily — daily counters per metric, raw events keep
  24h, then drop.
- **Q4 (amended by the owner)**: reports go through the TELEMETRY_URL
  too, and **an ingester must be built** — a server-side receiver for
  telemetry batches and reports (new component, not part of the
  node's engine).
- **Q5**: NOT ANSWERED — the recommendation stands provisionally:
  no report entry on DM surfaces + a pre-send private-content check
  everywhere else. Owner confirmation pending.
- **Q6**: freehand draw only in v1 (one color, one width).
- **Q7**: automatic context always attached (app version, screen id,
  the last 20 telemetry events) — counters and durations, no content.

### Status (2026-11-20, the batch landed)

- The ingester: `backend/cmd/ingester` - POST /v1/telemetry (the
  client's own NDJSON wire shape, normalized server-side to
  metric=kind.module.op), POST /v1/report (multipart, description
  required, optional PNG), GET /v1/reports. Optional bearer auth, the
  8 MiB bound, the refusal shapes. Tests cover batch storage, the
  metric naming, screenshot disk round-trip, token gating.
- The client: daily counters (prefs-backed, day-rolled with yesterday
  flushed as its own summary line), byte counting at the EngineHelper
  choke point, the consent toggle in settings (off drops the pending
  batch and stops buffering), the Q5-recommended report posture (no
  report entry on DM surfaces + a pre-send check) PENDING OWNER
  CONFIRMATION.
