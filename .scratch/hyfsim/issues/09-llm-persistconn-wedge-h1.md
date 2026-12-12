# 09 — LLM persistConn wedge on http/1.1 (run 5 relaunch #3, 2026-12-09)

## Symptom

At sim turn ~400 (140 min in), the driver stalled: zero events after
12:43:27, state.json frozen at turn 401, one ESTAB socket to the gateway
idle. SIGQUIT dump: the MAIN goroutine (the LLM call's roundTrip select)
slept 140 minutes inside `net/http.(*persistConn).roundTrip` — the 60s
client.Timeout never fired, the 10-minute turn deadline never cut the
turn (no turn-timeout event), 20 threads alive, no CPU.

## Context

`pkg/hyfsim/llm.go:96` documents the h2 variant of this wedge
(relay100-sl-run2-wedge) and the h1 mitigation: empty `TLSNextProto`
forces http/1.1, "a timed-out request tears its connection down instead
of parking a stream on a live one". The mitigation did NOT hold: on
h1.1 a `persistConn.roundTrip` can still park forever when the
connection is silently dead but the TCP stack keeps ESTAB (NAT/conntrack
idle drop) AND the client timeout racing logic misses — the select waits
on `resc`/`delivered` without an independent deadline channel on this
path.

## Suspects

1. `http.Client.Timeout` cancels via `setRequestCancel` racing the
   persistConn's write loop; when the conn died without RST, the cancel
   closes `req.Cancel` but the parked select's `ctx.Done()` arm was the
   TURN's ctx — and the turn deadline had already been consumed by a
   PRIOR attempt's retry backoff? (retry loop re-derives deadline?)
2. The turn ctx deadline (10 min) should fire `ctx.Done()` in the same
   select — it did not, suggesting the ctx carried by the request was
   NOT the turn-scoped ctx at this call depth (attempt() gets ctx from
   Complete(); Complete gets it from the brain; the brain's turn ctx).
   Needs a trace to pin.

## Repro

Run 5 relaunch #3 ng arm: 23:40-style solo run, 400+ turns, gateway
under afternoon load. Resume works (checkpoint intact; beats never
refire).

## Ask

Bound the wedge at the client layer: wrap `attempt`'s HTTP call with a
wall-clock watchdog (`time.AfterFunc(cfg.Timeout*2)`) that closes the
underlying conn (`pc.Close()` via a custom Transport dial hook or a
context-carrying cancel func) so no select can outlive 2x timeout. The
10-min turn deadline must also be verified to actually reach
`attempt`'s ctx — add a test with a server that accepts and never
responds.
