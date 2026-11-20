# 01: Usage and performance telemetry

Type: task
Status: open - needs its grilling round (owner note 2026-11-20).

## Owner's ask (verbatim)

> "gather more data. Like how long took feed loads, how mutch data it
> gathered per day, how mutch users used it, how mutch resources it
> used from availible ones, how mutch user interacted with others
> etc..."

## Candidate metric groups (the grilling picks v1)

- **Feed loads**: time from request to first painted row, per slice
  (home/tag/discovery), p50/p95, empty-load rate.
- **Data volume**: bytes in/out per day (the relay plane sees it), per
  kind; the store's daily growth.
- **Usage**: session length and count per day, screens visited
  (recordNav already feeds this), DAU-shaped local counters.
- **Resources**: battery/memory where the platform exposes it, disk
  footprint (the media blob catalog + the notes store), relay serving
  load (the participation ledger).
- **Interactions**: replies, rates, flags, follows, DMs sent, posts
  composed - per day, per surface.

## Open questions (grilling)

- v1 scope vs deferred; the event schema; sampling vs full capture.
- Local-only vs the consented TELEMETRY_URL upload; the consent UX and
  the settings toggle.
- Retention of the local buffer; what the diagnostics screen shows.
