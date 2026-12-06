# 08 - The media signaling leg holds a removed relay's wire for the process lifetime

Type: bug
Status: open
Found by: `TestRelayModuleFfiRoundTrip` (residual flake, ~7/60 after ticket 07's
anchor-drop fix and the mid-dial gate correction), 2026-12-06.

## Symptom

After the user removes a pinned relay, `relay.list` keeps reporting it
`connected: true, source: "discovered"` for the rest of the session whenever the
media signaling leg's boot-time Subscribe landed on that relay.

Trace of the failing interleaving (`HYFSIM_NOTICE_TRACE=1`):

```
advertised-trace: repoRows=0 []                              <- remove cleared the pin table
media: signaling leg standing self=… relays=[wss://pinned.example]   <- the leg's kind-21006
                                                                     Subscribe is on the removed relay
… 5s of polling …
dial-trace: DISCONNECT … relay=wss://pinned.example          <- only at ShutdownEngine
```

The leg's subscription holds an attention-role lease on the relay, so
`RelayHealth.SubCount` stays 1 and every removal-path disconnect correctly
declines: `handleRemove`'s `SubCount == 0` gate, the pump's superseded-stand
`ForgetIdle`, and `SetHomeAnchors`' dropped-anchor `ForgetIdle` all keep a
live-subscription wire. The wire is not a ghost — it is genuinely owned — but
the owner never lets go: **the media leg has no pins-changed hook and never
re-plans**, so a relay the user removed carries a live read stream until the
process exits.

## Mechanism

- `pkg/rtc/relayleg/leg.go` `Stand()` calls `l.deps.Conn.Subscribe(...)` once at
  boot; the only re-stand paths are the 10-minute resubscribe watchdog and
  `Stop()`. Neither consults the current pin set.
- `relayMod.OnPinsChanged` listeners are wired in `cmd/hyfae_ffi/engine.go`
  (`wireOwnRelayList`, `replanNetPump`) but nothing registers the media leg.
- The planner (`network.SignalFilter`, graph-scoped) puts the removed relay out
  of every future plan, but the standing subscription rides the OLD plan until
  something re-stands it.

## Why this is not ticket 07

Ticket 07's ghost was a pooled connection with NO live subscription (a
superseded stand's leftover dial). That is closed: the swap now forgets dropped
anchors and the mid-dial regression's second gate waits for pool insertion, not
a Subscribe that the post-remove plan no longer produces. This defect is the
opposite case: a subscription that is legitimately live but whose relay the user
just removed.

## Consequence

User-visible: the Node Status list keeps showing the removed relay as connected
for the whole session (the notification centre renders `connected` as a status
dot), and a removal that visibly "did nothing" invites a second press. The same
lease also keeps the 5-second cleanup windows in both relay-removal tests
indeterminate when the leg's plan lands on the target.

## Candidate directions (not decided here)

1. Register the leg on `relayMod.OnPinsChanged` with an incremental re-stand
   (cancel the sub whose relays no longer intersect the plan; keep it when they
   do — the resubscribeQuiet watermark discipline already exists).
2. Fold the leg into the pump's replan path so pins, follows and convergence
   gains all re-plan it with the same debouncer.
3. At minimum: make the leg's `sub.Relays` visible in diagnostics so an
   operator can see which relay the leg is pinning open.

## Definition of done

- `TestRelayModuleFfiRoundTrip` and
  `TestRelayRemovalWhileSupersededPumpIsDialing` each `-count=20` green with the
  media leg enabled (the fixture must not paper over this by disabling the
  tier — the leg standing on a just-removed relay is the product behavior under
  test).
- A removed relay that the leg was standing on drops out of `relay.list`'s
  connected rows within the pump's replan window (seconds), not at shutdown.
- The leg's re-stand preserves the watermark resumption discipline
  (`restandSince`), never replaying the full archive.
