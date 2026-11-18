# 04: Stable automatic relay publication and migration

## Problem

A node can use temporary fallback relays, but peers cannot find it there unless
the advertised relay list eventually follows the working route.

## Scope

- Use temporary relays before advertising them.
- Advertise a temporary relay after 3 successful uses over 10 minutes.
- Automatically advertise at most 2 relays.
- Advertise the role actually used.
- On migration publish both `kind:10002` and `kind:11002`.
- Publish immediately for stable route add/remove only.
- Do not publish transient health changes.
- Keep the old relay usable but deprioritized for 24h.
- Remove the old relay only after repeated failure plus a stable replacement.
- If the new relay fails during migration, return to the old relay when it
  works; if both fail, seek another route.
- User pins always override automatic advertisement.

## Acceptance

- A migrating node remains reachable by generic NIP-65 clients.
- Rapid temporary candidates do not churn `kind:10002`.
- A failed migration rolls back without losing the old route immediately.
- Relay-list publication remains bounded and debounced by stability, not by
  every health probe.
