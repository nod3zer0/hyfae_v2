# 04: Network map "Future not complete" + relay intel 0 reachable

Status: resolved 2026-10-30 (closeout below)
Blocked by: none

## Question

The network map screen surfaces "Future not complete" — a Dart async error
rendered as text instead of being handled — and relay intelligence shows 0
follows reachable. Check network_graph_provider / network_map_screen and the
profile.networkMap op path; determine whether the zero-reach is purely
downstream of ticket 01's dead subscription or a separate fetch/parse break,
and make the UI render handled error states, not raw exceptions.

## Closeout (2026-10-30 — resolved)

Status: **resolved** (both root causes traced to tickets 01/02; the UI
defect fixed and pinned here; live confirmation owed on next run).

**"Future not complete":** a raw Dart `TimeoutException("...Future not
completed")` from `EngineHelper`'s 4 s window, rendered as prose by the
network map's error branch. The graph read itself is several index-friendly
store queries (follow_edges PK-prefix follow list, idx_ratings agreement
average, small nodes/relay-list reads) — nothing slow on a healthy pool.
The timeouts happened because ticket 02's per-ingest full-scan ring trim
(~100-150 ms each, measured) serialized a catchup burst into seconds of
continuous single-connection hold; any store-read query issued in that
window, rendezvous.graph included, starved past its timeout. Fixed at the
source by ticket 02's `idx_notes_discovered_ts`.

**Relay intelligence 0:** downstream of ticket 01. The only configured
relay was the undialable `wss:/nrl.ceskar.xyz`, so the subscription never
stood and neither the contact list nor kind-10002 relay lists arrived —
`node_relay_lists` stayed empty for every follow, which is what "0 follows
reachable" counts. After the ticket-01 heal the next boot dials a
canonical URL and the boot-time `fireRelayListFetch` (engine.go:586) plus
the follow-change refetch populate the lists — no separate fetch-path
break to fix.

**The UI half (this ticket's own change):** the error branch now speaks a
handled sentence for timeouts instead of the raw exception —
`networkMapErrorCopy` maps `TimeoutException` to a new localized string
(`networkMapLoadTimedOut`, en + cs; pull-to-retry was already the
affordance there); unanticipated errors keep their raw detail, which is
the only clue a bug report can carry. Pinned by a new case in
`test/network_map_screen_test.dart`. Full flutter suite 569/569 green,
analyze clean (one pre-existing FFI-bindings info lint, untouched).
