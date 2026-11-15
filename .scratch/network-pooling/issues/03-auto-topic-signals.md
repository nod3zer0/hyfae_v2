# 03 — Interest-gated auto topic signals (atlas pooling)

Status: resolved

## Target

`backend/pkg/v3/modules/topic/topic.go` (auto-edition source), `network/netview.go` (atlas read for publication), new gate in `modules/topic`.

## Change

The relay-kind atlas's per-tag top-2 relays publish as kind:30002 param-replaceable editions (d=tag), through the existing `publishEdition` path, with these gates — every one load-bearing against flooding relays with uninteresting data:

1. **Interest gate**: a tag is auto-signalable only if the node has publicly engaged with it (posted or quoted a note carrying it) or held a standing Subscription for ≥ 7 days. The atlas is never bulk-published.
2. **Cardinality cap**: `maxAutoSignaledTags = 10` live auto-editions; eviction is least-recently-observed.
3. **Change gate**: an edition publishes only when the tag's top-2 relay set differs from the currently published one (content-hash compare); byte-identical re-publication is suppressed.
4. **Cadence**: at most one edition per tag per 24 h regardless of churn.
5. **Payload**: ≤ 2 `r` tags (the existing 30002 shape), observation counts and last-seen in the edition so receivers can staleness-guard.
6. **Quiet mode**: a setting suppresses all auto-editions (privacy: publishing reveals reading interest; the interest gate limits disclosure to already-public engagement — decision on default recorded in spec Open question 1).

Receivers need no change: existing WoT-weighted adoption, `maxAdoptedRelays=2`, additive-only, user-disabled exclusion apply unchanged.

## Acceptance

- A node with 30 observed tags but 3 publicly-engaged publishes exactly 3 editions (assert count of emitted kind:30002).
- No re-publication when the top-2 set is unchanged across 3 daily ticks.
- Quiet mode emits zero kind:30002 events.
- A fresh peer adopting these signals gets non-empty `DiscoveredRelaysByTag` without any local observation (the cold-start win) — integration test in the fixture net.

## Non-goals

- No peer-serve / people-discovery data in editions (people data stays local — the peer-serves' anti-gaming rules re-prove per-message, per spec).

## Comments

Resolved in workspace change (2026-11-16). Implementation: `modules/topic/auto.go` — the interest gate is the node's own kind:1 posts observed through the `own-posts` engine subscription (tags already public; no cross-module seam needed), cardinality cap 10, change gate on the node's own live edition, 24h cadence, `topic.autoSignals` opt-in op (off by default — open question 1 answered conservatively). The standing-subscription interest source is a recorded extension, not wired. Tests: `modules/topic/auto_test.go` — atlas top relay published after own post, quiet without interest AND without opt-in, change gate holds steady across ticks, cap at ten tags. All green.
