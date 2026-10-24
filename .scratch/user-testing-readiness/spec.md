# Getting the app in front of real test users

Status: open
Opened: 2026-10-24

## Goal

Hand the app to a cohort of named humans, have them use it for days, and get
back feedback we can act on plus diagnostics we can debug from. This is the
shortest path from "all engine tracks green" to "a stranger can be given a
build", and it is deliberately narrower than feature work: everything here is
about surviving contact with other people's devices, habits and mistakes.

## Constraints agreed with the owner (2026-10-24)

- **No data migrations.** The owner is the only existing user, so an identity
  format change may simply not read the old file. A legacy file must fail
  loudly, never be silently discarded.
- **The browser/WASM tier is the primary target** — it is what testers get
  handed and what iOS will run. Android and Linux must keep working, and all
  three tiers get rebuilt from the same tree.
- **Telemetry is opt-out, not opt-in.** This is a closed user test, not a
  public release, so collection is on by default with a visible switch in
  settings, and it pushes to a collector the project runs.
- iOS/native-iOS is explicitly out of scope; `frontend/ios/` stays as it is.

## What is already covered elsewhere

- `next-horizon/issues/07-key-custody-ux.md` argued for showing the key once
  with "write this down" framing. Ticket 05 here is that recommendation
  taken further (a real account flow with a sealing password), so 07's Q1 is
  considered absorbed by this track, and its answer belongs on 07.
- `wiki-reading-experience/issues/01` owns the `[[Target]]` render path;
  ticket 09 here is a dependency note, not a duplicate.
- `relay-topology/issues/06` owns the want-list pull path. Ticket 03 here is
  deliberately narrower: keep the standing subscription alive, and do not
  invent a backfill that ticket 06 is about to design properly.

## Ticket order

1. `01` an engine init failure must not kill the host app
2. `02` more bootstrap relays, so day zero does not hang on one host
3. `03` the ingestion subscription survives connection churn
4. `04` media above one chunk is addressable by another node
5. `05` account: create, log in, log out, sealed key at rest
6. `06` first-run onboarding: what this app actually does
7. `07` the error surface: nothing fails invisibly
8. `08` test telemetry: local buffer, opt-out switch, our own collector
9. `09` build identity: a release artifact per tier that is not a debug stub
10. `10` the test-build checklist (what must be true before handing anything over)
