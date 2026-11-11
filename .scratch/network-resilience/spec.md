# Network resilience — adversarial scenario suite and real-data calibration

Status: open

## Problem

Hyfae's network and moderation layers have unit-level tests, but no shared
adversarial suite that answers the owner's six failure questions together:

1. What happens to rendezvous when relays go down?
2. How do clients act when data is spread thin across many relays and most
   users are plain Nostr clients rather than Hyfae?
3. How does the network handle ostracization of minorities?
4. How does it handle a guided bot attack?
5. How does it handle users locking themselves into echo chambers?
6. How does it handle people on the network picking on one person — the
   gay/trans-pile-on shape, not merely a single bad post?

These questions cross three layers that currently have no shared test
language:

- relay topology and convergence;
- trust, rating, and moderation;
- feed composition and notification load.

A scenario suite that tests them together is the missing bridge between the
existing unit tests and the real user-visible harms the network is supposed
to resist.

## Success

A shared adversarial suite with:

- a deterministic regression core for CI;
- an exploratory sweep harness for tuning;
- a reference population of **200 users across 50 relays**, with **70%
  Hyfae-aware and 30% plain Nostr** clients;
- pass criteria expressed as **network-visible outcomes**, not internal
  state;
- comparisons against **current policy** and **targeted policy variants**;
- a bot model with both **zero-trust bots** and a **trust-acquired bot ring**;
- real-data calibration from public Twitter datasets for the human-behavior
  half of the scenarios.

## Out of scope

- No production code changes in this ticket.
- No new moderation policy is chosen here; the suite only measures what the
  current policy does and what targeted variants would change.
- No privacy/circles design; that remains a separate workstream.
- No free-text search scenarios; tag feeds only.

## Real-data calibration boundary

Twitter data can calibrate:

- pile-on size;
- reply timing;
- target selection;
- toxicity prevalence;
- polarization metrics;
- how a target's visibility changes after an attack.

Twitter data cannot calibrate:

- relay fan-out;
- connection budgets;
- topic-tunnel behavior;
- Nostr-specific federation.

The transport side must still be measured on the local relay fabric.
