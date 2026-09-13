# Two-tier relay model: permanent inbox/outbox, temp tier deferred

NIP-65 inbox/outbox relays remain the durable, always-reachable source of truth for reachability. An ephemeral "temp relay" tier (session-scoped rendezvous points) is deferred entirely for the least-viable product — persistent bootstrap and discovered relays are sufficient at this scale. If built later, the invariant carries forward unchanged: a temp relay is strictly an optimization layer and must always fall back to the permanent tier, never become the only path to a peer.
