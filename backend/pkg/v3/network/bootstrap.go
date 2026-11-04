package network

// DefaultBootstrapRelays are the well-known relays a fresh install connects
// to before it has learned any relay lists from the people it follows — day-
// zero ignition only. Convergence moves off them the moment coverage
// selection has anything better to offer.
//
// Membership here is a claim about somebody else's server, so it is measured
// rather than remembered: `go run ./cmd/relayprobe` dials each host and asks
// it, over a websocket, for the app's OWN kinds (30007/8801/30008 — 30005
// was in this set before community notes were retired, ticket 11, and the
// want-list leg moved from 21000 to 30008 when relays-as-trackers ticket 12
// took it out of the ephemeral range). A
// relay that happily serves kind:1 is no evidence at all about the
// annotations, wiki revisions and wantlists this app is built on (ADR 0023) —
// those are exactly the kinds an operator may not have whitelisted, and a seed
// that drops them makes a fresh node look empty for reasons no screen can
// reconstruct. The latencies quoted per entry below are from that probe run on
// 2026-10-24; re-run it before quoting any of them, and note that a host which
// is merely DOWN from one network looks identical to one that is gone, so a
// seed removed on one measurement should come back if a later run sees it
// answer.
//
// Two entries were dropped when this list was last measured, both for the same
// reason as the additions below — they were not answering, and a seed that
// never answers is not free: it holds a cold read open for the whole round-trip
// budget while the relays that would have answered sit idle.
//   - wss://relay.nostr.band: no NIP-11 document and no websocket handshake
//     from either of two networks this tree was measured from (the same
//     observation connection_manager.go's fan-out comment records).
//   - Nothing else. The additions are primal.net, nostr.net and offchain.pub.
//
// Hosts measured as WORKING today and still deliberately left out, with the
// reason, because "it answered" is not the only test a seed has to pass:
//   - wss://nostr21.com and wss://nostr.wine answer the custom kinds fast, but
//     both declare payment_required in their NIP-11 document (nostr.wine also
//     restricted_writes). Seeds are Publish's day-zero fallback too
//     (post.go, relay.go), so a write-only-if-you-paid relay is a node that
//     silently fails to publish on its first post.
//   - wss://nostr.bitcoiner.social: fine, and its document says it is monitored
//     and backed up — but its relay pubkey (ece3317b…) is the same one
//     offchain.pub publishes, i.e. the same operator. Only one of the two buys
//     anything.
//   - wss://relay.snort.social: an in-memory relay (memlay) declaring
//     idle_timeout 10, which is a standing subscription dropped every ten
//     seconds of quiet — exactly the churn the ingestion pump exists to avoid.
//
// What this set does NOT fix, stated rather than hidden: all five run strfry,
// so a strfry-wide handling difference for the app's kinds would hit every seed
// at once. Breaking that monoculture needs a relay this project operates, which
// is also the only way the project's own relay becomes a seed (it could not be
// reached at all when this list was measured, let alone carry a NIP-11
// document — see the ticket).
var DefaultBootstrapRelays = []Relay{
	// Damus' strfry relay, with an operator contact in its NIP-11 document.
	// The seed this tree has always been able to reach, and the one the fan-out
	// comment's measurements are anchored to. Custom kinds: 191 ms. It does
	// rate-limit repeat handshakes from one address — it refused the upgrade
	// twice during the probing that produced these numbers while answering
	// either side of them — which is worth knowing about a host a reconnecting
	// node will come back to, and the reason to keep four others.
	{ID: "wss://relay.damus.io", Addresses: []Address{{Transport: TransportWSS, Addr: "wss://relay.damus.io"}}, Type: RelayTemp},
	// Community strfry relay with a NIP-11 document that carries terms of
	// service — a human to ask when a kind goes missing. Fastest answer of the
	// set (37 ms). Independent operator.
	{ID: "wss://nos.lol", Addresses: []Address{{Transport: TransportWSS, Addr: "wss://nos.lol"}}, Type: RelayTemp},
	// Primal's public strfry relay: a third independent operator, and the same
	// answer for kind:1 and for the custom kinds (62 ms), so nothing it holds
	// is filtered by kind. max_subscriptions is 20, which a day-zero node's
	// handful of standing subscriptions does not approach.
	{ID: "wss://relay.primal.net", Addresses: []Address{{Transport: TransportWSS, Addr: "wss://relay.primal.net"}}, Type: RelayTemp},
	// strfry relay naming its operator (aljaz@nostr.si) and reachable over Tor
	// as well as wss, which is the only entry here a user behind a hostile
	// network has a documented second route to. 78 ms; max_limit is 100, the
	// smallest here, so it is a seed and not a backfill source.
	{ID: "wss://relay.nostr.net", Addresses: []Address{{Transport: TransportWSS, Addr: "wss://relay.nostr.net"}}, Type: RelayTemp},
	// strfry relay run by the same operator as nostr.bitcoiner.social (their
	// NIP-11 documents carry the same relay pubkey), kept as the better of that
	// pair because it answered sooner; 156 ms. The set stops at five because
	// every other host measured answering today is paid, undocumented, an
	// in-memory relay, or this same operator again.
	{ID: "wss://offchain.pub", Addresses: []Address{{Transport: TransportWSS, Addr: "wss://offchain.pub"}}, Type: RelayTemp},
}
