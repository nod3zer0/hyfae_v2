# 02: Publish fallback for empty plans + relay provenance/disable UI

**What to build:** Two halves of the same invisibility fix.

**A. Publish fallback:** `GetPublishRelays` (or its caller) falls back
to `DefaultBootstrapRelays` when the plan is otherwise empty — the same
treatment `ConnectionManager.Subscribe` already got (ticket 35 of
lvp-implementation). Without it, a day-zero node with no pins, no
kind:10002 outbox, and no followers still stores friend requests / DMs /
gift wraps locally and silently never sends them (Published: false, no
error surfaced). A message that goes somewhere public is the nostr
model's own assumption.

**B. Relay provenance + disable UI:** the Node Status relay list becomes
a three-source view of every relay the node is actually using, each row
labeled with provenance: pinned (user-added), discovered (trusted peers'
kind:30002 signals / rendezvous convergence), bootstrap fallback (default
seeds). Each row removable/disable-able.

- `relay.list` response gains a `source` field per item (pinned /
  discovered / fallback).
- A `user_disabled` flag persisted in the relay store (survives
  restarts): disabling a fallback or discovered relay overrides both
  the pump's fallback union and discovered-set adoption, and the publish
  plan. Both directions (pump subscription + publish) — per-direction
  toggles are v2 if ever needed; relay-type (inbox/outbox) already
  expresses direction.
- UI: provenance chip per row + disable/remove per row (existing remove
  for pins; disable for the other two sources).

**Root cause context:** friend requests not being received was the
day-zero empty-publish-plan bug (wiring itself is correct both sides;
the gift wrap never left the node).

**Status:** done (2026-09-20)

Implemented as designed. Notes:
- Publish fallback lives in ConnectionManager.Publish (same place as
  Subscribe's): empty plan -> DefaultBootstrapRelays through
  rankEndpoints, which filters user-disabled relays.
- user_disabled is a column on the relays table (ensureRelayColumns
  data-preserving migration); SetDisabled upserts the flag without
  touching relay_type, so a disable on a pinned relay survives a re-add.
- rankEndpoints filters disabled relays everywhere; Convergence's
  targetRelaysFor skips disabled pins too.
- relay.set_enabled fires the pump replan asynchronously (unlike
  remove's synchronous fire -- nothing in its flow depends on the
  replan ordering, and a replan re-dials live relays).
- handleList is now a three-source view: connected relays tagged
  pinned/discovered/fallback, plus disabled-but-unconnected verdicts from
  the store so a verdict is always visible and reversible.
- New FFI init flag disableBootstrapRelays pre-seeds off-verdicts before
  the engine starts, making the roundtrip suite hermetic (its post.create
  previously sent real test events to damus.io/nos.lol/nostr.band!).
- Environmental, not this ticket: swarm Go tests + gateway still fail on
  port 4002 held by the running desktop app.
