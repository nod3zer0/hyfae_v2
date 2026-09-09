# Friend-bridge notifications: in or out?

Type: grilling
Status: resolved

## Question

Unresolved scope contradiction, recorded during charting.

Friend-bridge was ruled **out of scope** when confirming exclusions. But when listing what did not work in the live tree and what v3 exists to fix, "bridging notifications of new messages from common friends" was named explicitly. Those cannot both hold.

Decide which it is:

- **If in**: is it the full FriendBridge design (ADR 0012 — rebroadcast a friend's original signed event verbatim to a relay they can reach), or only the notification half: telling a friend that content exists without carrying the bytes?
- **If out**: confirm the missing-notification symptom is either addressed another way (relay convergence making it moot) or knowingly accepted for the least-viable product.

Outcome keeps, rewrites, or deletes ADR 0012.

## Answer

### FriendBridge: out for the LVP, and rescoped rather than deleted

FriendBridge's real purpose is narrower and different from ADR 0012's framing. It is **not** a general gap-filler for relay-convergence lag — it's specifically for bridging users isolated on **different transports** (a Tor-only user and a clearnet user, or I2P and clearnet) who cannot share a relay at all, regardless of how well convergence works, because they are not on the same network layer. A friend running multiple transports acts as the courier between two otherwise-disconnected networks.

This ties FriendBridge directly to Tor/I2P support, which is enum-only in both trees today and is not part of the WSS + Yggdrasil transport scope already settled for the LVP (see [Minimum rendezvous](06-minimum-rendezvous.md) and the in-progress [P2P layer scope](09-p2p-scope.md)). **Out for now, for a specific and durable reason** — not "convergence made it redundant," but "its entire purpose doesn't exist yet." ADR 0012 should be rewritten to describe this narrower, transport-bridging purpose rather than deleted, and revisited whenever Tor/I2P support is actually built.

### New scope surfaced by this ticket's own research: a basic in-app Notifier

The audit found **no notification system exists anywhere in Hyfae** — no `Notifier` type, no notification table, no OS push integration, no in-app notification center. Concretely: reactions emit nothing to the UI at all (silent, visible only by reopening the exact post); comments fire an event unconditionally to *everyone*, with no check for whether the recipient authored the root, and the frontend only acts on it if that exact thread happens to already be open. There is no concept anywhere of "this happened to me."

This is a real gap in the LVP workflow, not a future nice-to-have: the confirmed 10-friend test explicitly includes commenting and reacting, and right now neither is discoverable without manually reopening the relevant screen.

**Resolved: a basic in-app Notifier is in scope for the LVP.** Minimal shape — in-app only, no OS push — covering author-aware events: someone commented on your post, someone reacted to your post, someone accepted your friend request. This connects to work already underway: [What a module author needs](11-module-author-research.md) flagged a "bound emitter" as a real duplication cost across modules, and [The substrate contract](12-substrate-contract.md) is already designing how modules register things with the engine — the Notifier's registration shape belongs there, not as a bespoke mechanism.

### Consequence

`design_notes.md` §17 originally bundled FriendBridge and the Notifier together, with FriendBridge as one of several registered sources feeding a shared `NotificationRegistry`. That coupling is now broken: the Notifier is in scope and needed immediately, FriendBridge is out and tied to unbuilt transports. Build them as independent primitives — the Notifier does not depend on FriendBridge, and nothing about the Notifier's design should assume FriendBridge exists.
