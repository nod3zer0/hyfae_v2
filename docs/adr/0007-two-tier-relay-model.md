# Two-tier relay model: permanent inbox/outbox + temp rendezvous

NIP-65 inbox/outbox relays remain the durable, always-reachable source of truth for reachability; ephemeral, TTL'd "temp relays" are a latency/rendezvous optimization layer only, and always fall back to the permanent tier if they die or a peer drops offline. This keeps a hard invariant explicit — temp relays can never become the only path to a peer — so future features don't accidentally make ephemeral infrastructure load-bearing.
