# 04: fallback relays invisible in settings, no way to turn them off

## Status

done 2026-09-29

## Report

The user's report, verbatim:

> one more issue. The settings page does not show the relays that
> are used as fallback and no option to turn them off

## Diagnosis

Both halves trace to one root cause in `relay.handleList`
(pkg/v3/modules/relay/relay.go): it listed only **connected** relays
(plus rows carrying stored disable verdicts). On a host where the
bootstrap seeds are unreachable — this machine, and any
relay-restricted network — they never connect, so:

1. The three `DefaultBootstrapRelays` seeds (wss://relay.damus.io,
   wss://nos.lol, wss://relay.nostr.band) — actively used by the
   fallback paths (Publish's day-zero rule, the cold-tag read and
   profile.fetch's `FallbackToBootstrap`) — never appeared in the
   Node Status list. Used but unmanageable.
2. The off-switch already existed and already worked everywhere it
   matters: `relay.set_enabled` records the verdict (view +
   persisted), and `rankEndpoints` skips user-disabled relays even
   when ranking the seeds themselves, plus the pump's fallback
   union drops them and Convergence neither connects nor keeps
   them. The toggle was simply unreachable — a verdict the user
   can't see is a verdict they can't make.

## Fix

`handleList` now always appends the bootstrap seeds that aren't
already listed (connected or verdict-listed), each with
`source: fallback` and its current disabled flag. Nothing else
changes: the existing UI already renders the "Bootstrap fallback"
provenance badge and the Enable/Disable popup entry, and the
existing `set_enabled` verdict is the whole off-switch — one toggle
per seed, honored by every fallback path at once.

## Tests

- `TestListShowsBootstrapSeedsWhenNothingConnected` (renamed from
  `TestListEmptyWhenNothingConnected`, which pinned the
  connected-only view the user overruled): all three seeds list
  with nothing connected, enabled, sourced fallback.
- `TestBootstrapSeedsAlwaysListAndToggle` — the exact report: seeds
  list with nothing connected; disabling one keeps it listed but
  flagged; and a fallback Query dials the two enabled seeds while
  the disabled one stays out of the pool (the off-switch reaches
  the wire).
- `TestAddPinsAndConnects` / `TestPinnedRelaysSurviveRestart`
  updated for the seeds now appearing alongside pins, with the
  reasoning recorded inline.

Full backend suite green, 144 frontend tests green (no frontend
change needed — the UI already had the badges and toggle; it just
never received the rows), analyze clean, libhyfae.so rebuilt.
