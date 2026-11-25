# 01 — Event kinds: presence, claim, post notice, subscription ack + budgets

Status: resolved
Type: task

## Body

Implement the four new event kinds per spec §Event kinds (backend/pkg/v3/network/events.go), following the existing kind-constant + KindSpec patterns:

1. **Presence** — signed, TTL'd; lists relays currently held. Republished ~5 min, stale after ~30 min.
2. **Forwarder claim** — parameterized-replaceable per (signaler, subject); d-tag encodes subject type+id (author pubkey / tag / thread root).
3. **Post notice** — replaceable-latest per (forwarder, author); carries author pubkey, latest post ID, timestamp, kind/tags hint.
4. **Subscription ack** — coordination kind; subject served + addressed subscriber; needs a case in `Subscriber.ingest` (subscriber.go coordination switch).

Budget constants in network/budgets.go per ADR 0048 (named constant + quoting test): notice emission at `EmissionBudgetSocialSignal`-class (20/hr unknown sender), ack at `EmissionBudgetCoordinationSignal`-class; wire caps for any list fields.

Note **post notice** naming: in-app Notifier concept (CONTEXT.md) is untouched.

Spec: .scratch/notif-forwarding/spec.md §Event kinds, §Collision audit.

## Acceptance

- Kinds compile, KindSpec Reach/Scope/Cacheable declared per existing precedent.
- Budget constants + quoting tests land together.
- Ack case routes in Subscriber.ingest without breaking existing coordination kinds.

## Answer

Landed on change lymwqxol. KindSpec turned out to be a CONTEXT-level concept expressed through doc comments + routing membership, not a code type — each kind's doc comment states its lifetime (presence replaceable 11005; claims/notices parameterized-replaceable 30010/30011 with d-tag coordinates; ack ephemeral 21007 in the coordination family). 11004/21006 were taken (Capabilities, MediaSignal) — numbers shifted accordingly. Two design refinements landed with the kinds: (1) claims are static while the relationship holds and borrow freshness from the presence edition, making presence the family's single periodic emission (per-subject claim republication would burn any per-sender tier — EmissionBudgetPresence=24 covers the honest 12/hr); (2) notices are parameterized-replaceable, not plain-replaceable, because plain replaceable would collapse different forwarders' notices for the same author. Budgets: BudgetPresenceRelays=16, BudgetNoticeTags=8, PresenceRepublishCadence/PresenceFreshnessWindow, EmissionBudgetPresence=24, all with relationship pins in budgets_test.go; ack rides EmissionBudgetCoordinationSignal, claims/notices ride EmissionBudgetSocialSignal (tier choice pinned by TestBudgets_AckTierIsTighterThanNoticeTier). Ack routes through a nil-safe Subscriber.SetSubscriptionAckHandler seam (SubscriptionAckHandler interface, Requester precedent); coordination membership via IsCoordinationKind/CoordinationKinds. 16 forwarding tests + full network suite green (only the pre-existing FTS5-tag env failure remains, identical on main).

## Comments
