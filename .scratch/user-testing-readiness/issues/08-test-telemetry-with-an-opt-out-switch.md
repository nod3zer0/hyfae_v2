# 08: Test telemetry: local buffer, opt-out switch, our own collector

Type: task
Status: open
Owner decision (2026-10-24): collector we host, and **opt-out** — this is a
closed user test, not a public release.

## What is worth knowing during the test

- Where people get stuck: screen entered/left, op issued, op latency, op result
  (ok / engine error / transport error / timeout).
- What the fabric is doing for them: relays connected, hubs-per-node (the ADR
  0036 number), feed page sizes, cold-start time to first post, subscription
  re-stands after churn (the ticket 03 number).
- What hurts: engine error families by module (the hyfsim report's taxonomy,
  reused rather than reinvented), render errors, failed media fetches by source
  kind.

Deliberately absent: post content, article text, contact graph edges, search
terms. Not because a test cohort needs privacy theatre, but because the
instrument stays honest — a log that cannot carry content cannot start
carrying it by accident, and the same file is what we would hand to a tester
who asks what we collected.

## Shape

- **Client**: one append path for engine events (the FFI already has
  `hy_poll_event_json` and the event callback) plus navigation and op-result
  events from Dart, written to a bounded local file, batched to the collector
  with jitter. On the browser tier that is a `fetch` POST, which means the
  collector needs CORS and the wasm build needs the request to be same-origin-
  or explicitly-allowed — settle that before writing client code.
- **Identity in the log**: a per-install random install id, rotated on account
  delete. Never the npub — an npub in the collector would let the log be
  joined against the public relay record of the same person, which is exactly
  the thing this app argues against.
- **Collector**: a small Go `cmd/` binary, JSONL on disk, one file per day,
  plus a count-by-event summary so the daily read is one command. No database,
  no dashboard, until there is enough traffic to need one.
- **The switch**: Settings → Diagnostics → "share diagnostics with the
  developers", **on** by default, with the "what we collect" list on the same
  screen in the user's language, and an immediate effect (flipping it off stops
  the next batch, and says so).

## Tests

- Opt-out actually stops sends (and the pending batch is dropped, not held).
- The event schema test: an event with a payload field is serialized without
  it, so the no-content rule is enforced by a test rather than by intent.
- The collector's ingest endpoint test: accepts a batch, rejects an oversized
  one, writes parseable JSONL.
