# Relay convergence and topic→relay discovery

Real, working discovery is required — a fixed, manually-configured relay list was rejected as failing to demonstrate the product's core resilience claim. Two mechanisms, layered:

**Connection selection** (which relays to be connected to) reuses the greedy set-cover already live and wired in production (`pkg/rendezvous/selector.go`, generalized by `NetworkView.SelectByCoverage`), computed over NIP-65 outbox lists — active, ongoing switching toward better-coverage relays as a client learns about friends, which is the actual differentiator versus other Nostr clients sitting on a static list.

**Topic→relay discovery** (which relay to ask about a tag you haven't found yet) is the one genuinely new mechanic: `kind:30002` WoT-aggregated relay-set signaling — a client periodically signals "I find this relay useful for this tag," and readers filter and adopt those signals through their own WoT, the same social pattern as tag-repair rather than a scored-aggregation algorithm. Friend-to-friend direct exchange of this signal (versus reading it back off public relays) is named as real future work, not built now.

A small hardcoded relay seed ships with the app purely as day-zero ignition before real discovery takes over; it is not the design, only the boot loader.
