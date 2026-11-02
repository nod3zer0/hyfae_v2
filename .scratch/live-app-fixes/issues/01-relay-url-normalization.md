# 01: Normalize and validate relay URLs on add (and on load)

Status: resolved 2026-10-30 (closeout below)
Blocked by: none

## Question

A relay was persisted as `wss:/nrl.ceskar.xyz` (one slash), so every boot's
subscription/media-signaling dials fail with context-deadline against a bogus
host — push ingestion stays poll-only and relay intelligence shows nothing
reachable. `handleAdd` (pkg/v3/modules/relay/relay.go) stores `req.URL`
verbatim on the happy and unhappy paths alike, and the persistence layer
never canonicalizes either. Where does canonicalization belong, and what
happens to the malformed row already in `relays`?

## Plan

1. One canonicalizer (lowercase scheme+host, default `wss://` when scheme
   absent, reject unparseable/empty-host) in the v3 network or repository
   seam, used by `handleAdd` before pin/persist/connect.
2. Reject on add when the URL cannot be dialed at all (vs. the current
   persist-anyway for *reachable-shaped* URLs whose dial merely fails).
3. Canonicalize when loading persisted relays at boot so the existing
   `wss:/nrl.ceskar.xyz` row heals itself on next boot (and re-persist).
4. Frontend: still refresh the list even when the add op surfaces an error
   (today the throw skips `_refresh` → the "appears only after restart"
   half the user reported). Verify against the settings relay UI path.

## Closeout (2026-10-30 — resolved)

Status: **resolved**.

Root cause turned out one layer lower than planned: go-nostr's own
normalization pair cannot be trusted at this seam. `nostr.NormalizeURL(
"wss:/nrl.ceskar.xyz")` returns the exact artifact from the user's logs
(`wss://wss/nrl.ceskar.xyz`) and `nostr.IsValidRelayURL` accepts it because
a host literally named "wss" parses fine. So item 1 landed as a custom
`canonicalRelayURL(raw) (string, bool)` in
`backend/pkg/v3/modules/relay/relay.go` instead of a go-nostr wrapper:

- Repairs the three shapes seen in the wild: scheme-less (`nrl.ceskar.xyz`),
  dropped slash (`wss:/host`), and the double-prefix artifact
  (`wss://wss/host/...`, unwrapped in a bounded loop).
- Lowercases scheme+host, keeps the port, strips the trailing slash; rejects
  non-ws/wss schemes, empty hosts and parse failures (item 2 — reachable-
  shaped-but-undialed URLs still persist by design; only *malformed* URLs
  are refused at add).
- `handleAdd` canonicalizes before pin/persist/connect — four spellings of
  the user's relay now collapse to one stored row.
- Boot heals (item 3): `Provision` canonicalizes each stored pin; a fixable
  row is re-persisted under its canonical URL (old row deleted), an
  unfixable one is skipped with a log line telling the user to remove and
  re-add it — never pinned, never dialed, so the per-boot deadline loop
  that starved push ingestion and media signaling is gone.
- Frontend (item 4): `RelayListNotifier.addRelay` refreshes in a `finally`
  (removeRelay/setRelayType/setRelayEnabled got the same shape — identical
  skipped-refresh defect), so a stored-but-undialed relay is visible
  immediately; the error still propagates to the caller for the snackbar.

Pinned by `TestAddRepairsAndRejectsByShape`,
`TestProvisionHealsMalformedStoredRow` (backend, `./pkg/v3/modules/relay/`
green) and `test/relay_list_provider_test.dart`'s new "refreshes the list
even when the engine reports an error" case (6/6 green; fake engine errors
the add while the persisted pin appears in the next `relay.list`, mirroring
the backend's durable-pin semantics). `flutter analyze` on both touched
files: clean. Design-doctrine guards re-run: green (no visual change).

Follow-up for the user's live node: the next boot heals the
`wss:/nrl.ceskar.xyz` row by itself; relay-intelligence "0 follows" is
tracked separately in ticket 04 (NI-64 leg), not closed by this ticket.
