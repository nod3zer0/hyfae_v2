# DM: gift-wrapped, append-only, client-derived

> **Current status (2026-12-15):** relay gift wrap is the only active DM
> transport; the direct Yggdrasil/libp2p alternative discussed below is retired.
> Kind 8821 is Hyfae-specific, not full NIP-17, and sent history is local-only.
> Identifier-collision and delivery-state limitations are recorded in
> `docs/limitations.md`; the idempotence text below is not a claim that distinct
> same-second messages can never collide.

Direct messaging is the last surface the v3 cutover left as an honest placeholder (ticket 31 phase 1). Phase 2 settles its shape, and the three open questions all resolve toward what the platform already runs.

**Transport: gift wrap over relays, through the Sealer.** A DM is a NIP-59 gift-wrapped rumor, sent and received through `messaging.Sealer`. The recipient routes by the gift wrap's p-tag, which is what NIP-65 inbox-relay routing keys on; no new delivery machinery is invented. Direct P2P (Yggdrasil/libp2p, ADR 0012's substrate) is deliberately deferred: the swarm host's lifecycle is not reachable at the composition root yet — the same not-yet-wired state ticket 21 recorded for Bitswap — and the Sealer is the seam that lets a second transport tier join later without the module changing shape. When it does, this ADR grows a transport section rather than being replaced.

**Message state: append-only.** One gift-wrapped rumor is one message, immutable once sent. No read receipts, no deletion, no editing: each would need a new event kind plus reconciliation semantics, and nothing in the product asks for them yet. Idempotence is by rumor id (`GiftUnwrap` recomputes it from the rumor's content), so the same wrap arriving over two relays or being replayed after a restart stores one row, not two.

**Conversation state: client-derived.** The module stores every decrypted message — from its own `send` and from ingest alike — in one `dm_messages` table (id, author, peer, content, created_at). A conversation is a query (`dm.conversations` groups by peer, `dm.history` selects one peer ordered by time), not a stored thread entity like the old engine's `chat` had. v3's grain — repository rows plus module ops, no server-side conversation bookkeeping — argued for derived from the start; there is no second copy of thread state to drift out of sync with the events.

**Kind.** The rumor kind is 8821 (`dm.Kind`), a row in ADR 0023's sealed-message table: never seen unwrapped on the wire, so it needs uniqueness only across this node's own rumor kinds. The old engine's kind-4 (NIP-01 DM) was rejected on purpose — kind-4 is unsealed-and-plaintext-by-convention with its own deprecation story in the wider Nostr ecosystem, while the kind-8821 rumor is gift-wrapped end-to-end rather than relying on a NIP that means something slightly different.

**Delivery.** Inbound rides ticket 32's standing subscription (the module declares the kind-1059 + own-p-tag filter) and the recipient's UI refreshes notification-driven, per ADR 0024's no-replay-over-push model: a `dm.message.received` notification invalidates the conversation/history providers, and app-resume re-query covers anything that happened while backgrounded.
