# 05: Network map — people without names (profile backfill for the graph's people set)

Status: done (2026-10-20, option b)

Blocked by: nothing (independent; feeds off 01's graph read and 04's relayList.fetch leg)

## Problem

User report (2026-10-12, after the first map session): "too much users
without name" — most people on the map render as raw pubkey prefixes
(`NetworkGraphPerson.label`'s 8-hex-char fallback), because the graph
read's name join only covers kind-0 node rows already stored, and
nothing fetches profiles for the graph's people set.

Two real causes, both worth fixing:

1. **The graph's people set is wider than the profile backfill's.**
   The boot-time profile backfill fetches kind-0s for self + *follows*
   only. The graph's people set is follows ∪ **trust targets** —
   everyone rated through the Trust Compass or trust settings but not
   followed has no reason to have been fetched, ever. These render
   nameless forever.
2. **The relay-list fetch leg (ticket 04's sibling) widened the gap.**
   Now that relay lists arrive for the whole people set, the map shows
   MORE people than the profile backfill ever fetched for — the
   nameless share grew with the feature.

The user said they will resolve the "grilling" (thesis defense
preparation) themselves — this ticket is the implementation side, to
be picked when they ask.

## What exists (verified 2026-10-12)

- `profile.fetch` op (profile module): takes `pubkeys`, queries the
  network for missing kind-0s (bootstrap fallback, best-effort),
  ingests through the same parse the subscription uses. Missing =
  no stored node row at all (`nodes.Get` → ErrNotFound) — a re-fetch
  is safe and cheap, but note it does NOT refetch authors whose
  stored name is merely stale.
- The FFI root's boot-time profile backfill
  (`cmd/hyfae_ffi/engine.go`, "Profile backfill" goroutine): self +
  `graphRef.Following(ownerRef)` — the follow-only author list.
- `rendezvous.relayList.fetch` (ticket 04, just landed): derives the
  people set itself (follows ∪ trust targets) when handed an empty
  request — the exact derivation this ticket needs for profiles.
- The graph read's name join: `nodeRepo.List` over the people set;
  empty name stays empty, no fallback fetch inside the read (a read
  that queries the network would be a read that can hang).

## Approach

1. **A `profile` backfill over the graph's own people set** — the
   same shape as the existing boot-time profile backfill, but with the
   author list = follows ∪ trust targets (the rendezvous module's
   derivation, or a small shared helper if one is warranted). Options
   for where:
   - (a) extend the FFI root's existing profile-backfill goroutine to
     read the WoT self vector too (it already has the engine handle);
   - (b) make `profile.fetch` accept an empty request meaning
     "self + follows + trust targets" (the `relayList.fetch` empty
     request convention, symmetric with what just landed).
   (b) is the cleaner convention: one module owns its people-set
   derivation, callers stay dumb. But it couples profile to the WoT
   store — check whether profile already holds a WoT handle; if not,
   (a) avoids a new dependency and stays in the composition root
   where the follow graph and store already both live.
2. **Follow-change hook**: the follow flip already triggers
   `relayList.fetch` (ticket 04); the same hook should trigger the
   profile fetch for the newly followed set — decide whether one
   combined "people changed" hook or two parallel ones reads better.
3. **Stale names** (optional, decide at implementation): the fetch
   only fills never-fetched authors. A stored name can be years old.
   The relay-list leg has no such problem (kind-10002 is guarded by
   updated_at); kind-0 has the same replaceable shape, so a
   refetch-with-guard is possible but is new work in profile.ingestNote
   — record it as a scope decision, default to NOT doing it here.

## Acceptance

- A person who is a trust target but never followed renders with a
  name after the boot backfill + a network that has their kind-0.
- The map's nameless share drops to people the network genuinely has
  no kind-0 for (their label stays the pubkey prefix — honest).
- Full Go tree green; wasm tier builds.

## Comments

**Resolution (2026-10-20, sixth screenshot pass).** Option (b), as
recommended: an empty `profile.fetch` request derives self ∪ follows ∪
WoT self-vector targets inside the profile module (`fetchPeopleSet`,
sorted; a nil leg degrades, an erroring leg fails derivation to a
best-effort no-op), then runs the pre-existing missing-only fetch.
Fired at boot and on every follow change by a shared
`fireProfileFetch` in `cmd/hyfae_ffi/engine.go` (the
`fireRelayListFetch` idiom; two parallel hooks, not one combined —
each op owns its own request). The profile module now holds the
follows and WoT handles from `ctx.Store` (its option-b precondition
passed as predicted). Trust-target-only changes (no follow flip)
refresh on the next boot or follow change — accepted scope, recorded
at the hook. Stale names: **not done**, per approach step 3's default
— missing-only is the contract, refetch-with-guard over kind-0's
updated_at is new work if it is ever wanted. Acceptance: covered by
`TestProfile_FetchEmptyDerivesPeopleSet` (trust target never followed
gets its kind-0 fetched; a follow with a name is not refetched); the
harness fixture keeps one nameless trust target on stage so the
honest 8-hex fallback stays photographed until the network has the
kind-0. Full Go tree green at land time.
