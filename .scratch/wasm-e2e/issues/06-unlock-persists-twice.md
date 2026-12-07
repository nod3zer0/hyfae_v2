# 06 — Flow: unlock persists across reload (OPFS + IndexedDB, twice in a row)

Status: resolved (resolved — two reloads, same pubkey, marker persisted)
Blocked by: 01

## The ticket

Ticket 06 (browser-wasm) proved persistence once, by hand, in a probe.
It has never run twice in a row, never after an app update, never in
CI. This flow makes it a routine: boot → create → unlock → reload →
unlock → same pubkey → feed reachable. The two persistence planes the
tier leans on (OPFS sqlite for the node's data, IndexedDB for the
identity envelope) are both exercised; a regression in either turns
this red.

## The flow

1. fresh profile (the harness passes a per-run user-data-dir; the
   driver notes the pubkey from `identity.whoami` after create);
2. set the profile name to a unique marker;
3. reload; unlock with the passphrase;
4. `identity.whoami` answers the SAME pubkey; `profile.get` returns
   the marker;
5. reload AGAIN (the twice-in-a-row the ticket is named for) — same
   assertions.

## Acceptance

Green, twice; added to the tag-run CI job (ticket 07) as the first
flow executed, since every later flow depends on a working unlock.

## Notes

- Headless Chrome denies `navigator.storage.persist()` grants (ticket
  06's finding) — the flows must not depend on the grant; OPFS +
  IndexedDB survive eviction in a short-lived runner process either
  way.
- The lock screen's unlock path is the one UI flow every later ticket
  reuses; its stable markers land in ticket 01.
