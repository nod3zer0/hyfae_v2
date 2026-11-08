# 09: Rebuild public self-authored WoT state on same-key restore

Type: task
Status: open
Blocked by: (none)

## Prerequisite

Next-horizon ticket 07 is owner-approved. A recovery phrase or NIP-49 import
restores the same pubkey and needs no migration claim. It currently does not
reliably rebuild local follows and trust history: self-authored kind-3 events
are ignored on ingest, and rating history reads the local repository.

## Deliverable

- On same-account restore, trigger bounded backfill of the account's public
  self-authored follow lists, ratings, and applicable WoT inputs from the
  configured/discovered relays available to this client.
- Repair self-event ingestion where necessary so a restored empty store can
  accept its own latest authentic records without allowing delayed echoes to
  roll back newer local writes. Preserve signature checks and replaceable-event
  ordering, including same-second behavior.
- Rebuild derived follow/rating/WoT state from those authentic public records.
  Do not mint migration claims and do not introduce a second private backup
  format for data already published to relays.
- Make restoration observable: distinguish waiting, partial coverage, relay
  failure, retry, and a finished backfill attempt. Never claim a complete global
  history when only a subset of relays answered. Allow ordinary app use without
  silently presenting partial reconstruction as complete.
- Preserve scoped pulls and relay budgets. This is an explicitly scoped
  same-author restoration, not permission to drink every hub or widen standing
  push subscriptions.

## Verification

Use public boot/identity, follow, rating, and retrieval contracts. Start with an
empty restored store, replay authentic self-authored records in fresh, stale,
and same-second orders, and verify the derived state. Add multi-relay acceptance
showing restored records and incomplete-coverage reporting when a relay is
absent. Unit tests alone do not establish actual relay receipt or completeness.

Run affected Go suites with tags where required, manifest/conformance gates if
the public contract changes, focused Flutter analysis/tests, and the full
Flutter suite. Any broader relay failures must be reported with an actual
baseline comparison before being called pre-existing.
