package network

// DefaultBootstrapRelays are the well-known relays a fresh install connects
// to before it has learned any relay lists from the people it follows — day-
// zero ignition only. Convergence moves off them the moment coverage
// selection has anything better to offer.
var DefaultBootstrapRelays = []Relay{
	{ID: "wss://relay.damus.io", Addresses: []Address{{Transport: TransportWSS, Addr: "wss://relay.damus.io"}}, Type: RelayTemp},
	{ID: "wss://nos.lol", Addresses: []Address{{Transport: TransportWSS, Addr: "wss://nos.lol"}}, Type: RelayTemp},
	{ID: "wss://relay.nostr.band", Addresses: []Address{{Transport: TransportWSS, Addr: "wss://relay.nostr.band"}}, Type: RelayTemp},
}
