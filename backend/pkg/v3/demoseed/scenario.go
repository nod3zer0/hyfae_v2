package demoseed

// demoName is the cast slot the seeded account plays — the only
// persona whose store lands in Options.SlotDir.
const demoName = "demo"

// castEntries is the scenario's dramatis personae. Mnemonics are
// pinned constants — deterministic pubkeys on every device, which the
// FFI layer's slot identity and any reproducible screenshot fixture
// depend on. Generated once (identity.Generate) and frozen; the demo
// identity is public knowledge by design (see spec.md's threat-model
// note), and so are its castmates'.
func castEntries() []castEntry {
	return []castEntry{
		{name: demoName, mnemonic: "deny bind melody alert invest gap bread expect genre under crunch turtle caution drift sign wire moment filter coach push critic negative main furnace"},
		{name: "art", mnemonic: "exile card liquid direct author trap goose sad cargo grace kiwi until clump inherit next spring desk steel frost ready cabin tone age snap"},                // Ari Tiller — showcase post author
		{name: "dee", mnemonic: "left lake save fruit rural attend beach flock giggle opinion weapon scatter insane brisk dance special upon benefit giraffe tiger man benefit mercy lemon"}, // Dana Field — the demo's accepted friend
		{name: "fay", mnemonic: "talent cat ceiling devote motion wreck section sniff ivory giant future space desert tenant method target evil creek canvas crew grid gun powder nice"},     // Faye Cap — follow-only rater
	}
}

// scenario is the ticket-01 trust-chain story: small, but it stands up
// the whole mechanic on one post — D follows art/fay, friends dee,
// everyone rates art's showcase post, dee dissents from D, and D's own
// setTrust rows gate the two share senders into the fan-in. Ticket 02
// replaces this with the full seven-persona script (fact checks,
// labels, reposts, wiki revisions, notifications, DMs); keep this
// version's every assertion green when it does.
func scenario() []Batch {
	return []Batch{
		{
			DayOffset: -14,
			Acts: []Act{
				// Graph first: the share broadcast reads followers and
				// accepted friends at fire time (rating.go's
				// broadcastTrustShare), and the ingest side
				// (trustedShareSender) honors friends and self's
				// followees — every edge the later ratings ride must
				// already exist in BOTH stores, and FakeNetwork
				// delivery is synchronous, so today is early enough.
				{Who: demoName, Module: "follow", Op: "add", Request: map[string]any{"pubkey": "@pk:art"}},
				{Who: demoName, Module: "follow", Op: "add", Request: map[string]any{"pubkey": "@pk:fay"}},
				{Who: demoName, Module: "friendship", Op: "request", Request: map[string]any{"peerPubkey": "@pk:dee"}},
				{Who: "dee", Module: "friendship", Op: "respond", Request: map[string]any{"peerPubkey": "@pk:demo", "accept": true}},

				{Who: demoName, Module: "post", Op: "create", Request: map[string]any{
					"content": "First oyster pins on the coffee-ground block this morning. Four days from soak, right on schedule.",
					"tags":    []any{"cultivation"},
				}},
				{Who: "art", Module: "post", Op: "create", Request: map[string]any{
					"content": "Tried the modified pasteurized straw tek with lime instead of heat: eight days to full colonization, no green in any bag.",
					"tags":    []any{"cultivation", "substrate"},
				}},
				{Who: "dee", Module: "post", Op: "create", Request: map[string]any{
					"content": "Chicken of the woods on the old oak behind the mill. Took a third of the shelf, left the rest to spore.",
					"tags":    []any{"foraging"},
				}},
			},
		},
		{
			DayOffset: -10,
			Acts: []Act{
				// dee dissents from the pack: the friend-split badge on
				// the showcase card needs a friend who disagrees, not
				// three echoing rows.
				{Who: "fay", Module: "rating", Op: "rate", Request: map[string]any{"postId": "@by:art", "quality": 0.9, "agreement": 0.8}},
				{Who: "dee", Module: "rating", Op: "rate", Request: map[string]any{"postId": "@by:art", "quality": 0.5, "agreement": -0.5}},
				{Who: demoName, Module: "rating", Op: "rate", Request: map[string]any{"postId": "@by:art", "quality": 0.9, "agreement": 0.8}},

				// Sender gating: a peer's report only enters the fused
				// pot weighted by D's own decayed trust in THAT peer
				// under this tag (wot.go's computeTag gate). The demo
				// reader trusts the friend strongly and the
				// follow-only rater less — different discount weights
				// in the fan-in map, on purpose.
				{Who: demoName, Module: "rating", Op: "setTrust", Request: map[string]any{"tag": "cultivation", "person": "@pk:dee", "score": 0.9}},
				{Who: demoName, Module: "rating", Op: "setTrust", Request: map[string]any{"tag": "cultivation", "person": "@pk:fay", "score": 0.6}},
			},
		},
		{
			DayOffset: -2,
			Acts: []Act{
				// art rates dee's foraging post: a third share sender
				// (art's broadcast reaches D because D follows art),
				// so the drained matrix proves the follower leg and
				// the friendship leg in the same run.
				{Who: "art", Module: "rating", Op: "rate", Request: map[string]any{"postId": "@by:dee", "quality": 0.8, "agreement": 0.6}},
			},
		},
	}
}

// expectShareSenders names the personas whose kind-8803 trust shares
// the scenario counts on landing in the demo store: every rater whose
// broadcast audience (accepted friends + own followers) contains the
// demo account. The drain treats any other arrival as fine, but these
// are load-bearing.
func expectShareSenders(cast map[string]*persona) []string {
	names := []string{"art", "dee", "fay"}
	out := make([]string, 0, len(names))
	for _, n := range names {
		if p := cast[n]; p != nil {
			out = append(out, p.pubkey())
		}
	}
	return out
}
