# 04 - Subscriptions-up boot barrier for fake-bus worlds

Type: task
Status: open

## Purpose

The original radek artifact: on the fake bus, personas began authoring
before every peer's subscriptions were established, and ~1 engine in 50
booted with permanently dangling threads — the pump's `since=now-1min`
window then froze the hole in place. The relay substrate plus ADR 0015
backfill closed this for relay mode (the gates prove healing), but fake-bus
hyfsim runs still manufacture the race as a **harness boot artifact**,
which is what corrupted the first radek readings and would corrupt any
future fake-bus comparison.

## Approach

In the fake-bus world boot (`backend/pkg/hyfsim`, the fake branch of the
net wiring): block the first turn until every persona's subscriptions are
attached to the bus (the fake dialer knows its subscriber set — a
count/rendezvous suffices), then release. No engine change; the fake wire
stays the fake wire.

## Definition of done

- N consecutive fake-bus boots (say 20, scripted in the test) with zero
  dangling-thread events in the first minute — the 1-in-50 race
  measurably gone rather than argued away.
- Fake-bus suites keep passing unchanged otherwise.
