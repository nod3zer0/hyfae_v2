# 05: Local participation ledger and seed/leech ratios

## Problem

The app cannot show how much the local node and its peers participate in
carrying the network.

## Scope

- Add durable per-account participation aggregates.
- Record peer, direction, plane, window, bytes, items, requests, answered,
  declined, and timestamp.
- Count requested deliveries and verified coordination help.
- Count event, blob, and relay/coordination planes separately.
- Do not store note bodies, blob paths, search text, or per-note timelines.
- Compute:
  - served ratio,
  - exchange ratio,
  - service ratio,
  - relay-help bonus,
  - 24h/7d/30d views.
- Use 70% event / 20% blob / 10% relay help.
- Use 70% 24h / 30% 7d for ranking.
- Damp volume with log/sqrt behavior.
- Require 64 KiB or 16 items before classification.
- Bound the table by retention and peer count.
- Keep HTTP/Blossom traffic separate and outside the score.
- Expose `rendezvous.participation` and payload-free diagnostics export.

## Acceptance

- Two-engine relay test produces correct inbound/outbound counters.
- Seed, balanced, leech, and idle classifications are distinguishable.
- Restart preserves 24h/7d/30d aggregates.
- A Sybil flood cannot grow the table unboundedly.
- Raw content is not persisted in the participation table.
