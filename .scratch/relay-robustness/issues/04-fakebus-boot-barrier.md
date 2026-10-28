# 04 - Subscriptions-up boot barrier for fake-bus worlds

Type: task
Status: resolved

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

## Comments

Implemented as `enginetest.FakeNetwork`'s boot buffer
(`ArmBootBuffer`/`ReleaseBoot`), armed by `NewWorld` before any persona
boots and released after every engine is registered: while armed,
`Publish` buffers instead of fanning out, and the release flushes each
buffered event to every engine exactly once, in publish order. Blocking
was the wrong primitive — a module's synchronous boot publish would
deadlock on a release the boot itself performs — so buffering is the
rendezvous: the first delivery to any engine happens on a bus where every
subscription is attached, and "first turn sees a fully attached bus" is
enforced rather than incidental. An unarmed bus (every module test's
usage) delivers exactly as before.

Measurement first, as the DoD demands: `TestFakeBusBootRaceNoDanglingThreads`
boots 20 fake worlds of 6 personas that author a post, comment and rating
the instant the world returns — radek's exact shape — and asserts every
persona holds every post, every comment under its root, and every rating
row. It passes **without** the barrier too (20/20, no FK log lines): the
pilot-era instance of the race predates the current boot ordering ("the
pump last … fully provisioned engine"; subscriptions install synchronously
inside `engine.New`, before `Register`). What that ordering did not close
is the window the barrier now closes structurally: any boot-time publish
(provisioning, a module worker, bootstrap) reached only the engines
registered so far, and for the not-yet-booted personas of a multi-second
fake-world boot that miss is permanent — this wire has no retention to
recover from. The test stands as the permanent regression gate; engine,
hyfsim and post/comment/rating suites re-ran green with the buffer wired.
