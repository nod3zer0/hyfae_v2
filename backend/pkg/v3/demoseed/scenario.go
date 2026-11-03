package demoseed

// demoName is the cast slot the seeded account plays — the only
// persona whose store lands in Options.SlotDir.
const demoName = "demo"

// The article dTag the fact-check story hangs off: bee publishes it
// on day -14, demo attaches it to art's showcase post on day -10, and
// bee revises it on day -2.
const pasteDTag = "substrate-pasteurization"

// castEntries is the scenario's dramatis personae. Mnemonics are
// pinned constants — deterministic pubkeys on every device, which the
// FFI layer's slot identity and any reproducible screenshot fixture
// depend on. Generated once (identity.Generate) and frozen; the demo
// identity is public knowledge by design (see spec.md's threat-model
// note), and so are its castmates'.
func castEntries() []castEntry {
	return []castEntry{
		{name: demoName, mnemonic: "deny bind melody alert invest gap bread expect genre under crunch turtle caution drift sign wire moment filter coach push critic negative main furnace"},         // Demo Explorer — the account being seeded
		{name: "art", mnemonic: "exile card liquid direct author trap goose sad cargo grace kiwi until clump inherit next spring desk steel frost ready cabin tone age snap"},                        // Ari Tiller — showcase post author
		{name: "bee", mnemonic: "path damage day victory keep bunker depend similar cause general raw oxygen term whale ozone mixed rescue episode provide cluster figure very country army"},        // Bea Morel — wiki author
		{name: "cay", mnemonic: "lady response assist glance rigid trend test obvious nominee smoke rebel dove industry kid dwarf spoon exact tuition language fashion tragic budget travel cherry"}, // Cato Moss — skeptic, disputed post
		{name: "dee", mnemonic: "left lake save fruit rural attend beach flock giggle opinion weapon scatter insane brisk dance special upon benefit giraffe tiger man benefit mercy lemon"},         // Dana Field — the demo's accepted friend
		{name: "elm", mnemonic: "theory effort kitchen family tonight wood attend female marriage drop smart odor minor food melt disorder tortoise bonus lock slight taxi auto mule joke"},          // Eli Spore — flagger
		{name: "fay", mnemonic: "talent cat ceiling devote motion wreck section sniff ivory giant future space desert tenant method target evil creek canvas crew grid gun powder nice"},             // Faye Cap — follow-only rater, commenter, DM partner
		{name: "gus", mnemonic: "again circle enact crystal claim symbol street process siege shallow movie sunny cook balance tower eager drill sudden poet loud insane eager miracle wedding"},     // Gus Brine — spam persona, carries the person label
	}
}

// DemoMnemonic returns the demo account's pinned recovery phrase — the
// identity the FFI layer seals into the demo slot and the pubkey it
// derives the slot directory from. Public by design (spec.md's
// threat-model note: the demo signs nothing of value and its content
// is 100% scripted, so a known phrase costs nothing and buys
// zero-friction re-login on every device).
func DemoMnemonic() string {
	for _, e := range castEntries() {
		if e.name == demoName {
			return e.mnemonic
		}
	}
	return "" // unreachable while the cast holds demoName
}

// scenario is the full showcase story, one batch per story-day. The
// trust chain from ticket 01 is preserved verbatim (edges first,
// dissent from the friend, setTrust sender gating, a third share
// sender on day -2); every later batch only adds surfaces the demo
// account will show: the attached check card and community notes on
// the showcase post, the disputed skeptic post with an untrusted-side
// label, a flagged spam persona, reposts, a DM thread, the wiki
// revision the demo staked on, comments, and a shelf-mention.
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
				{Who: "cay", Module: "post", Op: "create", Request: map[string]any{
					"content": "Bleach-dunk your straw and skip pasteurizing entirely. The whole temperature-control thing is mythology my grandfather sold to urban farmers.",
					"tags":    []any{"cultivation"},
				}},
				{Who: "dee", Module: "post", Op: "create", Request: map[string]any{
					"content": "Chicken of the woods on the old oak behind the mill. Took a third of the shelf, left the rest to spore.",
					"tags":    []any{"foraging"},
				}},
				{Who: "gus", Module: "post", Op: "create", Request: map[string]any{
					"content": "MIRACLE SPORE KIT - triple your yield in SEVEN DAYS - message me now, only 3 left!!!",
					"tags":    []any{"foraging"},
				}},
				{Who: "fay", Module: "post", Op: "create", Request: map[string]any{
					"content": "Brined king oysters in the last of the summer savory. Two weeks in, the snap is unreal.",
					"tags":    []any{"fermentation"},
				}},

				// The article demo will attach as the fact check on
				// day -10 (and bee revises on day -2, so its revision
				// history reads two-deep).
				{Who: "bee", Module: "wiki", Op: "publish", Request: map[string]any{
					"dTag":    pasteDTag,
					"title":   "Substrate pasteurization",
					"content": "Hold hydrated straw at 60-80 C for ninety minutes and let it drain hot. Never boil: the surviving thermophiles are the ones that keep mold out while mycelium takes the jar.",
					"tags":    []any{"cultivation", "substrate"},
				}},
			},
		},
		{
			DayOffset: -10,
			Acts: []Act{
				// Ratings on the showcase post: art rates demo's P0,
				// then the P1 jury. dee dissents from the pack — the
				// friend-split badge on the showcase card needs a
				// friend who disagrees, not three echoing rows.
				{Who: "art", Module: "rating", Op: "rate", Request: map[string]any{"postId": "@by:demo", "quality": 0.8, "agreement": 0.7}},
				{Who: "fay", Module: "rating", Op: "rate", Request: map[string]any{"postId": "@by:art", "quality": 0.9, "agreement": 0.8}},
				{Who: "dee", Module: "rating", Op: "rate", Request: map[string]any{"postId": "@by:art", "quality": 0.5, "agreement": -0.5}},
				{Who: demoName, Module: "rating", Op: "rate", Request: map[string]any{"postId": "@by:art", "quality": 0.9, "agreement": 0.8}},
				// The demo's negative rating on cay's post: the
				// Corrections tab's disagreement row.
				{Who: demoName, Module: "rating", Op: "rate", Request: map[string]any{"postId": "@by:cay", "quality": 0.4, "agreement": -0.6}},

				// Sender gating: a peer's report only enters the fused
				// pot weighted by D's own decayed trust in THAT peer
				// under this tag (wot.go's computeTag gate). The demo
				// reader trusts the friend strongly and the
				// follow-only rater less — different discount weights
				// in the fan-in map, on purpose.
				{Who: demoName, Module: "rating", Op: "setTrust", Request: map[string]any{"tag": "cultivation", "person": "@pk:dee", "score": 0.9}},
				{Who: demoName, Module: "rating", Op: "setTrust", Request: map[string]any{"tag": "cultivation", "person": "@pk:fay", "score": 0.6}},
				// The community votes' weight: a check vote counts for
				// this viewer only when they hold fn:fact-checking
				// judgment of the voter (checkWeight reads the
				// expertise axis, community.go:614) — without these two
				// rows dee's and fay's ballots on bee's note carry zero
				// and the note reads hidden for the demo, the gap
				// ticket 05's spec cross-check caught in the making.
				{Who: demoName, Module: "rating", Op: "setTrust", Request: map[string]any{"tag": "fn:fact-checking", "person": "@pk:dee", "score": 0.9}},
				{Who: demoName, Module: "rating", Op: "setTrust", Request: map[string]any{"tag": "fn:fact-checking", "person": "@pk:fay", "score": 0.6}},

				// The fact check: demo hangs bee's article off art's
				// showcase post (kind 30007), then bee adds community
				// notes on the showcase post and dee's foraging find.
				// Two votes put the showcase note over the plain tier.
				{Who: demoName, Module: "post", Op: "attachContext", Request: map[string]any{
					"postId":       "@by:art",
					"authorPubkey": "@pk:bee",
					"dTag":         pasteDTag,
					"revisionId":   "@wiki:bee",
				}},
				{Who: "bee", Module: "community", Op: "create", Request: map[string]any{
					"postId":  "@by:art",
					"content": "Lime pasteurization is cold and the article's window is about heat - they are alternatives, not steps of one tek.",
				}},
				{Who: "bee", Module: "community", Op: "create", Request: map[string]any{
					"postId":  "@by:dee",
					"content": "Chicken of the woods fruits on living oak through summer - a third of the shelf left to spore is good foraging practice.",
				}},
				{Who: "dee", Module: "community", Op: "vote", Request: map[string]any{"postId": "@by:art", "target": "note", "checkAuthor": "@pk:bee", "agree": true}},
				{Who: "fay", Module: "community", Op: "vote", Request: map[string]any{"postId": "@by:art", "target": "note", "checkAuthor": "@pk:bee", "agree": true}},
				// The foraging note gets its one vote so it clears the
				// plain floor too — the showcase note is not the only
				// note a seeded reader sees.
				{Who: "fay", Module: "community", Op: "vote", Request: map[string]any{"postId": "@by:dee", "target": "note", "checkAuthor": "@pk:bee", "agree": true}},
				// No attachment vote on purpose: an attachment check's
				// tier hides below the reader's check-vote thresholds
				// until someone they hold fn:fact-checking judgment of
				// vouches for it (community.go's checkWeight — a
				// stranger's vote is not evidence). A vote from art,
				// whom demo has no fact-checking judgment of, would
				// sink the card to hidden; no vote leaves the card
				// visible with no verdict state.
			},
		},
		{
			DayOffset: -6,
			Acts: []Act{
				// Moderation: the demo itself flags cay's bleach post (a
				// self-label is the one flag a reader always trusts —
				// it is what pushes the misinformation tally over the
				// apply cut), elm corroborates from outside the demo's
				// trust graph, and two people flag gus's spam so its
				// tally clears the prompt floor. fay and dee back elm's
				// flags with votes so the flagging-trust tallies move.
				{Who: demoName, Module: "moderation", Op: "flag", Request: map[string]any{
					"postId": "@by:cay", "namespace": "ugc", "value": "misinformation",
					"reason": "Bleach-dunk advice contradicts every cultivation guide; following it ruins the substrate.",
				}},
				{Who: "elm", Module: "moderation", Op: "flag", Request: map[string]any{
					"postId": "@by:cay", "namespace": "ugc", "value": "misinformation",
					"reason": "Same bleach claim as the forum spam wave; pasteurization is not optional.",
				}},
				{Who: "fay", Module: "moderation", Op: "vote", Request: map[string]any{
					"postId": "@by:cay", "labeler": "@pk:elm", "namespace": "ugc", "value": "misinformation", "agree": true,
				}},
				{Who: "elm", Module: "moderation", Op: "flag", Request: map[string]any{
					"postId": "@by:gus", "namespace": "ugc", "value": "spam",
					"reason": "Commercial pitch, all caps, zero foraging content.",
				}},
				{Who: "fay", Module: "moderation", Op: "flag", Request: map[string]any{
					"postId": "@by:gus", "namespace": "ugc", "value": "spam",
					"reason": "Same pitch across tags.",
				}},
				{Who: "dee", Module: "moderation", Op: "vote", Request: map[string]any{
					"postId": "@by:gus", "labeler": "@pk:elm", "namespace": "ugc", "value": "spam", "agree": true,
				}},
				{Who: "elm", Module: "moderation", Op: "flagPerson", Request: map[string]any{
					"pubkey": "@pk:gus", "namespace": "appreciation", "value": "spammer",
					"reason": "Repeated commercial spam in foraging tags.",
				}},

				// Reposts: dee and fay resurface the showcase post
				// (RepostCount 2 on the card), demo reposts dee's find
				// (repostedBySelf on P3).
				{Who: "dee", Module: "post", Op: "repost", Request: map[string]any{"postId": "@by:art"}},
				{Who: "fay", Module: "post", Op: "repost", Request: map[string]any{"postId": "@by:art"}},
				{Who: demoName, Module: "post", Op: "repost", Request: map[string]any{"postId": "@by:dee"}},

				// The DM thread, both directions.
				{Who: "fay", Module: "dm", Op: "send", Request: map[string]any{
					"peerPubkey": "@pk:demo",
					"content":    "Your oyster block on the shelf - is that the coffee-ground tek from your first post? Mine stalled at pinning.",
				}},
				{Who: demoName, Module: "dm", Op: "send", Request: map[string]any{
					"peerPubkey": "@pk:fay",
					"content":    "Same tek. When pins stall, back off misting and give it fresh air - the culture wants gas exchange more than humidity once knots form.",
				}},
			},
		},
		{
			DayOffset: -2,
			Acts: []Act{
				// Stake before revision: wiki.revised fires to savers,
				// so the demo must hold the article in its library
				// before bee publishes the second revision.
				{Who: demoName, Module: "wiki", Op: "save", Request: map[string]any{"authorPubkey": "@pk:bee", "dTag": pasteDTag}},
				{Who: "bee", Module: "wiki", Op: "publish", Request: map[string]any{
					"dTag":    pasteDTag,
					"title":   "Substrate pasteurization",
					"content": "Two valid roads: hold hydrated straw at 60-80 C for ninety minutes, or cold-pasteurize with hydrated lime at pH 12 for sixteen hours. Either way, never boil - the surviving thermophiles are the ones that keep mold out while mycelium takes the jar.",
					"tags":    []any{"cultivation", "substrate"},
				}},
				{Who: "cay", Module: "comment", Op: "create", Request: map[string]any{
					"rootId":  "@by:art",
					"content": "Heat is not mythology, but I run mine cold and it works too. Keep notes either way.",
				}},
				// post.commented fires to the root's author on ingest:
				// dee comments demo's P0.
				{Who: "dee", Module: "comment", Op: "create", Request: map[string]any{
					"rootId":  "@by:demo",
					"content": "Coffee grounds run dense - how deep is your substrate layer?",
				}},
				// post.mentioned fires on INGEST of a shelf-mention
				// (post.go:3103), so fay must create a post that
				// references demo's P0, not just comment it.
				{Who: "fay", Module: "post", Op: "create", Request: map[string]any{
					"content":        "Trying the coffee-ground tek from the block below on my second kit - pins in three days this time.",
					"tags":           []any{"cultivation"},
					"mentionsPostId": "@by:demo",
				}},
				// art rates dee's foraging post: a third share sender
				// (art's broadcast reaches D because D follows art),
				// so the drained matrix proves the follower leg and
				// the friendship leg in the same run.
				{Who: "art", Module: "rating", Op: "rate", Request: map[string]any{"postId": "@by:dee", "quality": 0.8, "agreement": 0.6}},
			},
		},
		{
			DayOffset: 0,
			Acts: []Act{
				// A same-day rating on demo's own post: the feed's
				// fresh row and a second fay share, fired when the
				// clock is already back at read-now.
				{Who: "fay", Module: "rating", Op: "rate", Request: map[string]any{"postId": "@by:demo", "quality": 0.7, "agreement": 0.5}},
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
