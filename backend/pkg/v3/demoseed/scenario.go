package demoseed

// demoName is the cast slot the seeded account plays — the only
// persona whose store lands in Options.SlotDir.
const demoName = "demo"

// The article dTag the fact-check story hangs off: bee publishes it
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
		{name: "bee", mnemonic: "path damage day victory keep bunker depend similar cause general raw oxygen term whale ozone mixed rescue episode provide cluster figure very country army"},        // Bea Morel
		{name: "cay", mnemonic: "lady response assist glance rigid trend test obvious nominee smoke rebel dove industry kid dwarf spoon exact tuition language fashion tragic budget travel cherry"}, // Cato Moss — skeptic, disputed post
		{name: "dee", mnemonic: "left lake save fruit rural attend beach flock giggle opinion weapon scatter insane brisk dance special upon benefit giraffe tiger man benefit mercy lemon"},         // Dana Field — a demo followee
		{name: "elm", mnemonic: "theory effort kitchen family tonight wood attend female marriage drop smart odor minor food melt disorder tortoise bonus lock slight taxi auto mule joke"},          // Eli Spore — flagger
		{name: "fay", mnemonic: "talent cat ceiling devote motion wreck section sniff ivory giant future space desert tenant method target evil creek canvas crew grid gun powder nice"},             // Faye Cap — follow-only rater, commenter, DM partner
		{name: "gus", mnemonic: "again circle enact crystal claim symbol street process siege shallow movie sunny cook balance tower eager drill sudden poet loud insane eager miracle wedding"},     // Gus Brine — spam persona, carries the person label
		{name: "hal", mnemonic: "twelve budget boil olive celery sadness inside ability laundry reward emotion where slogan suffer know host flip coin river science marine bicycle forest bicycle"}, // Henri Vale — bikes, baking, and workshop projects
		{name: "ivy", mnemonic: "penalty energy earn miracle supreme notable picnic suffer unaware bacon empty filter rice city syrup concert tenant swap joy ship onion cat lake pony"},             // Iris Fen — gardening, cooking, and her cat
		{name: "jo", mnemonic: "february there easy helmet switch palm diagram youth canvas marble echo timber duck vibrant project produce tip impose select height cruel shield disease skill"},    // June Park — rehearsals, records, and rainy commutes
		{name: "kit", mnemonic: "capable home era input weekend tank cry spin return above strong romance moment bird fault pupil nasty deny foot sadness spray biology armor artwork"},              // Kit Rowan — pets, repairing things, and early mornings
		{name: "liv", mnemonic: "move opinion hammer mixed report pipe old utility box submit claim glimpse once margin fine since merit electric again twin push table buffalo expand"},             // Liv Hart — ceramics, libraries, and swimming
		{name: "noa", mnemonic: "hood lecture rate float prevent three stuff sphere noise someone twice away used sick bread blame opinion duty rate thank domain muscle virtual wrist"},             // Noa Brooks — trains, travel, and family meals
		{name: "ren", mnemonic: "legal wave wool spatial taste trap betray bus test caution sample lecture quit mouse reopen hat doctor recall deer coast artist enable dwarf assume"},               // Ren Ellis — work, climbing, and weekend cooking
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
// sender on day -2); every other batch only adds surfaces the demo
// account will show: the disputed skeptic post with an untrusted-side
// label, a flagged spam persona, reposts, a DM thread, comments, and a
// shelf-mention. Ticket 07's web-run findings appended their deltas at
// the END of the existing batches (day -2 and day 0: the
// radar-splitting posts and ratings for Findings B and C) because bare
// @by: refs resolve to the author's newest entry - inserting before an
// existing ref would silently retarget it.
func scenario() []Batch {
	batches := []Batch{
		{
			DayOffset: -14,
			Acts: []Act{
				// Graph first: followed-author relationships feed the
				// opinions, flags, and relay-list fallback surfaces.
				{Who: demoName, Module: "follow", Op: "add", Request: map[string]any{"pubkey": "@pk:art"}},
				{Who: demoName, Module: "follow", Op: "add", Request: map[string]any{"pubkey": "@pk:fay"}},
				{Who: demoName, Module: "follow", Op: "add", Request: map[string]any{"pubkey": "@pk:dee"}},
				// Direct follows publish real kind-3 lists, giving the map a
				// second social hop to existing content authors. Their NIP-65
				// advertisements use the same deterministic unreachable relay;
				// this describes routing metadata, never physical connectivity.
				{Who: "art", Module: "follow", Op: "add", Request: map[string]any{"pubkey": "@pk:bee"}},
				{Who: "art", Module: "follow", Op: "add", Request: map[string]any{"pubkey": "@pk:hal"}},
				{Who: "fay", Module: "follow", Op: "add", Request: map[string]any{"pubkey": "@pk:ivy"}},
				{Who: "fay", Module: "follow", Op: "add", Request: map[string]any{"pubkey": "@pk:jo"}},
				{Who: "dee", Module: "follow", Op: "add", Request: map[string]any{"pubkey": "@pk:kit"}},
				{Who: "dee", Module: "follow", Op: "add", Request: map[string]any{"pubkey": "@pk:liv"}},
				{Who: "art", Module: "rendezvous", Op: "relayList.publish", Request: map[string]any{}},
				{Who: "fay", Module: "rendezvous", Op: "relayList.publish", Request: map[string]any{}},
				{Who: "dee", Module: "rendezvous", Op: "relayList.publish", Request: map[string]any{}},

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

				// Ticket 08: names. Without a profile.set each card
				// renders a pubkey prefix - these kind-0 publishes are
				// the names the cast comments only talk about.
				{Who: demoName, Module: "profile", Op: "set", Request: map[string]any{"name": "Demo Explorer"}},
				{Who: "art", Module: "profile", Op: "set", Request: map[string]any{"name": "Ari Tiller"}},
				{Who: "bee", Module: "profile", Op: "set", Request: map[string]any{"name": "Bea Morel"}},
				{Who: "cay", Module: "profile", Op: "set", Request: map[string]any{"name": "Cato Moss"}},
				{Who: "dee", Module: "profile", Op: "set", Request: map[string]any{"name": "Dana Field"}},
				{Who: "elm", Module: "profile", Op: "set", Request: map[string]any{"name": "Eli Spore"}},
				{Who: "fay", Module: "profile", Op: "set", Request: map[string]any{"name": "Faye Cap"}},
				{Who: "gus", Module: "profile", Op: "set", Request: map[string]any{"name": "Gus Brine"}},
				// dee and cay join the followed set (the friends feed
				// lists follow.list, not friends): The following tab
				// goes from art+fay's three cards to eight across four
				// tags, and cay's distrusted bleach post lands IN the
				// curated feed as the negative-trust showcase. gus is
				// deliberately never followed - the spam card stays in
				// All only, which is what moderation is for.
				{Who: demoName, Module: "follow", Op: "add", Request: map[string]any{"pubkey": "@pk:dee"}},
				{Who: demoName, Module: "follow", Op: "add", Request: map[string]any{"pubkey": "@pk:cay"}},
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
				// rows dee's and fay's ballots on the attached checks
				// carry zero and the checks read hidden for the demo,
				// the gap ticket 05's spec cross-check caught in the
				// making.
				{Who: demoName, Module: "rating", Op: "setTrust", Request: map[string]any{"tag": "fn:fact-checking", "person": "@pk:dee", "score": 0.9}},
				{Who: demoName, Module: "rating", Op: "setTrust", Request: map[string]any{"tag": "fn:fact-checking", "person": "@pk:fay", "score": 0.6}},

				// The fact check (ticket 11: article-backed checks only,
				// community notes retired): demo hangs bee's article off
				// art's showcase post (kind 30007), then bee hangs dee's
				// own foraging article off dee's find — a second checked
				// post so a seeded reader sees more than one. Two votes
				// put the showcase check over the plain tier.
				// The foraging check gets its one vote so it clears the
				// plain floor too — the showcase check is not the only
				// one a seeded reader sees.
				// art never votes on purpose: an attachment check's tier
				// hides below the reader's check-vote thresholds until
				// someone they hold fn:fact-checking judgment of vouches
				// for it (community.go's checkWeight — a stranger's vote
				// is not evidence). A vote from art, whom demo has no
				// fact-checking judgment of, would carry zero weight for
				// the demo either way.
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
				// The skeptic debate's dissent.
				{Who: "cay", Module: "comment", Op: "create", Request: map[string]any{
					"rootId":    "@by:art",
					"agreement": 0.3, "quality": 0.5,
					"content": "Heat is not mythology, but I run mine cold and it works too. Keep notes either way.",
				}},
				// post.commented fires to the root's author on ingest:
				// dee comments demo's P0.
				{Who: "dee", Module: "comment", Op: "create", Request: map[string]any{
					"rootId":    "@by:demo",
					"agreement": 0.0, "quality": 0.5,
					"content": "Coffee grounds run dense - how deep is your substrate layer?",
				}},
				// post.mentioned fires on INGEST of a shelf-mention
				// (post.go:3103), so fay must create a post that
				// references demo's P0, not just comment it. Ticket 09:
				// her flop carries substrate as well - a spent-ground
				// block is as much a substrate story as a cultivation
				// one - so the demo's day-0 0.3 rating feeds TWO axes
				// and fay's radar reads fermentation vs cultivation vs
				// substrate instead of two flat leaves.
				{Who: "fay", Module: "post", Op: "create", Request: map[string]any{
					"content":        "Trying the coffee-ground tek from the block below on my second kit - pins in three days this time.",
					"tags":           []any{"cultivation", "substrate"},
					"mentionsPostId": "@by:demo",
				}},
				// art rates dee's foraging post: a third share sender
				// whose public vector lands in the demo peer matrix.
				{Who: "art", Module: "rating", Op: "rate", Request: map[string]any{"postId": "@by:dee", "quality": 0.8, "agreement": 0.6}},

				// Ticket 07 Finding C: the friends-tab radars were
				// flat because a rating stamps identical evidence under
				// every tag of the rated post (rating.go's per-tag
				// applyTrust loop). These three posts exist ONLY to give
				// the day-0 demo ratings distinct tag taxonomies - dee
				// needs rated posts under foraging AND fermentation
				// (ticket 09 made the brine dual-tag, so it feeds both),
				// and art needs a substrate-only post so a cheaper
				// rating re-computes substrate without touching
				// cultivation (ticket 09 considered re-tagging it
				// [substrate, cultivation]; declined - the mixed
				// compass would homogenize BOTH of art's axes to ~2.3,
				// re-creating the flatness these posts fixed). The new
				// foraging post has to be a SECOND one: demo's stated
				// rating of the original chicken post would shadow the
				// repost-derived history row it carries (one history
				// row per post, stated beats derived), losing the
				// provenance surface the WoT history pins. Appended
				// after the day's last bare @by:dee / @by:art refs, so
				// no earlier ref retargets onto these.
				{Who: "dee", Module: "post", Op: "create", Request: map[string]any{
					"content": "Back to the old oak behind the mill - a second, smaller shelf this time. Left this one entirely to spore; the log has earned a rest.",
					"tags":    []any{"foraging"},
				}},
				// dee's brine carries foraging too (ticket 09): one
				// rating feeds two axes, and her card shows two valued
				// chips instead of the single-tag rows the second
				// browser pass complained about.
				{Who: "dee", Module: "post", Op: "create", Request: map[string]any{
					"content": "Chanterelles in a three percent brine with juniper, day six: the fizz is right and the color held. Starting a second jar for the stragglers.",
					"tags":    []any{"fermentation", "foraging"},
				}},
				{Who: "art", Module: "post", Op: "create", Request: map[string]any{
					"content": "Ran the straw through the chipper instead of the knife this week - colonization is lagging at the edges of every bag. The fines compacted; easy to overdo.",
					"tags":    []any{"substrate"},
				}},

				// Ticket 08: cross-ratings so cards outside the
				// showcase carry visible ratings too, and trust values
				// interact on shared posts instead of sitting alone in
				// one cell. cay's rating makes him a fourth share
				// sender (the demo follows him since day -14, so the
				// follow-only moderation surfaces also include him) - the
				// showcase card's fused trust visibly splits between
				// the dee/cay dissent and the endorsement pack. His
				// rating stays on the SAME post demo rates high: that
				// overlap is the product ("expertise interacting"),
				// while the day-0 demo ratings deliberately sit on
				// distinct posts so their axes stay separable.
				// dee's rating of fay's flop is the counterweight to
				// his load-bearing showcase dissent. fay#1 carries
				// cultivation, and dee is a graph member since the
				// day -14 follow, so every doubly-judged post under
				// that tag rewrites his cultivation cell from
				// alignment alone (applyTrust SETs; the setTrust 0.9
				// is not fused in). A pair matches only when the
				// lean signs agree: against the demo's day-0 quality
				// 0.3 (negative side), dee's agreement must be
				// NEGATIVE - he shares the demo's "this batch
				// failed" verdict. With one matched and the one
				// unmatched dissent pair, his cultivation belief
				// clears zero and his fan-in leg re-enters
				// discounted, not muted - the friend who dissented
				// once, visibly half-heavy on the showcase card.
				// (A positive agreement here leaves BOTH pairs
				// unmatched: belief exactly zero, discountedW 0 -
				// observed live before this sign flip.)
				{Who: "cay", Module: "rating", Op: "rate", Request: map[string]any{"postId": "@by:art#0", "quality": 0.5, "agreement": -0.4}},
				{Who: "art", Module: "rating", Op: "rate", Request: map[string]any{"postId": "@by:fay#0", "quality": 0.85, "agreement": 0.7}},
				{Who: "fay", Module: "rating", Op: "rate", Request: map[string]any{"postId": "@by:dee#2", "quality": 0.75, "agreement": 0.6}},
				{Who: "dee", Module: "rating", Op: "rate", Request: map[string]any{"postId": "@by:fay#1", "quality": 0.35, "agreement": -0.3}},

				// Ticket 09, finding 3: a feed full of "Thread (0)"
				// cards. Two more threads fire, both indexed refs, so
				// nothing above retargets. post.commented lands on the
				// ROOT author (fay, dee) - neither notification touches
				// the demo store, so the notifications pin stands.
				{Who: "art", Module: "comment", Op: "create", Request: map[string]any{
					"rootId":    "@by:fay#1",
					"agreement": 0.6, "quality": 0.5,
					"content": "Whole batches fail quietly at my place too - the second kit usually redeems the tek. Watch the moisture on the grounds block.",
				}},
				{Who: "fay", Module: "comment", Op: "create", Request: map[string]any{
					"rootId":    "@by:dee#2",
					"agreement": 0.5, "quality": 0.5,
					"content": "Juniper in the brine is inspired - how cold is your cellar holding? Mine drifts warm and the jars over-fizz.",
				}},

				// Ticket 09, findings 1+2: dee's radar read two leaves
				// because she had no rated post under a third tag.
				// Drying ceps is a third-axis story on its own word,
				// "preservation" - the demo rates it on day 0, so the
				// axis gets a real compass row. Appended at the end of
				// day -2: every earlier @by:dee ref has already
				// resolved, and the day-0 demo rating names #3
				// explicitly.
				{Who: "dee", Module: "post", Op: "create", Request: map[string]any{
					"content": "Drying the season's ceps over the wood stove in slices - three trays down, the room smells like a pine forest. Jars for winter.",
					"tags":    []any{"preservation", "foraging"},
				}},
			},
		},
		{
			DayOffset: 0,
			Acts: []Act{
				// A same-day rating on demo's own post: the feed's
				// fresh row and a second fay share, fired when the
				// clock is already back at read-now.
				{Who: "fay", Module: "rating", Op: "rate", Request: map[string]any{"postId": "@by:demo", "quality": 0.7, "agreement": 0.5}},

				// Ticket 07 Finding C: split the radars. UI axes derive
				// from the tags of posts the demo rated, so each person
				// gets opposite-lean axes on their own pair of tags -
				// dee foraging 0.55 vs fermentation 0.9 (the ORIGINAL
				// chicken find #0 stays unrated: a stated rating there
				// would shadow the repost-derived history row it
				// carries), fay fermentation 0.95 vs cultivation 0.3,
				// art cultivation (the day -10 0.9, left alone) vs
				// substrate (0.9's evidence plus a fresh 0.45
				// recompute). Ticket 09 adds dee's third axis:
				// preservation, via the ceps post. dee#2's dual tag
				// means its 0.9 rating fills dee/foraging AND
				// dee/fermentation. Every ref is indexed: a bare @by:
				// retargets to the author's newest post, which is
				// exactly the post these must NOT hit.
				{Who: demoName, Module: "rating", Op: "rate", Request: map[string]any{"postId": "@by:dee#1", "quality": 0.55, "agreement": 0.4}},
				{Who: demoName, Module: "rating", Op: "rate", Request: map[string]any{"postId": "@by:dee#2", "quality": 0.9, "agreement": 0.8}},
				{Who: demoName, Module: "rating", Op: "rate", Request: map[string]any{"postId": "@by:dee#3", "quality": 0.8, "agreement": 0.6}},
				{Who: demoName, Module: "rating", Op: "rate", Request: map[string]any{"postId": "@by:fay#0", "quality": 0.95, "agreement": 0.9}},
				{Who: demoName, Module: "rating", Op: "rate", Request: map[string]any{"postId": "@by:fay#1", "quality": 0.3, "agreement": 0.2}},
				{Who: demoName, Module: "rating", Op: "rate", Request: map[string]any{"postId": "@by:art#1", "quality": 0.45, "agreement": 0.3}},

				// The demo's own second post-tag axis (Finding C's
				// "second own-profile axis"): dee rates a fresh demo
				// foraging post so the demo's profile reads received
				// trust under foraging next to cultivation. Must sit
				// after fay's rate above - the last bare @by:demo ref
				// in the story - or that rating would retarget here.
				{Who: demoName, Module: "post", Op: "create", Request: map[string]any{
					"content": "Chanterelle flush behind the spruce line today - two baskets before noon, all slope-grown. Frost is close; this may be the last pass.",
					"tags":    []any{"foraging"},
				}},
				{Who: "dee", Module: "rating", Op: "rate", Request: map[string]any{"postId": "@by:demo#1", "quality": 0.7, "agreement": 0.6}},
			},
		},
	}

	// The social chapter is deliberately one final day-zero batch. Appending
	// it keeps every ordinal reference in the original trust story stable:
	// demo#0/#1, art#0/#1, dee#0..#3, and bee's attached revision all retain
	// their original meanings. None of these ordinary posts is rated or
	// reposted by demo, so the established history and trust narrative stand.
	batches = append(batches, Batch{DayOffset: 0, Acts: socialAndCollaborativeActs()})
	return batches
}

// socialAndCollaborativeActs gives the demo the ordinary density of a
// lived social network. All content is emitted through public engine
// operations.
func socialAndCollaborativeActs() []Act {
	acts := []Act{
		// Names for the seven new members of the fifteen-person cast.
		{Who: "hal", Module: "profile", Op: "set", Request: map[string]any{"name": "Henri Vale"}},
		{Who: "ivy", Module: "profile", Op: "set", Request: map[string]any{"name": "Iris Fen"}},
		{Who: "jo", Module: "profile", Op: "set", Request: map[string]any{"name": "June Park"}},
		{Who: "kit", Module: "profile", Op: "set", Request: map[string]any{"name": "Kit Rowan"}},
		{Who: "liv", Module: "profile", Op: "set", Request: map[string]any{"name": "Liv Hart"}},
		{Who: "noa", Module: "profile", Op: "set", Request: map[string]any{"name": "Noa Brooks"}},
		{Who: "ren", Module: "profile", Op: "set", Request: map[string]any{"name": "Ren Ellis"}},

		// Forty-one ordinary posts. Meals, pets, music, weather, bikes,
		// travel, Linux, peer-to-peer sharing, team sports, and making things
		// are the main timeline rather than a frame around the twelve
		// fact-checking fixtures.
		{Who: "hal", Module: "post", Op: "create", Request: map[string]any{
			"content": "Rain started halfway through my ride, so the long way home became the underpass way home. At least the new brake pads are finally quiet.",
			"tags":    []any{"cycling", "weather"},
		}},
		{Who: "hal", Module: "post", Op: "create", Request: map[string]any{
			"content": "Saturday sourdough came out pale and a little flat, but the crumb smelled wonderful. Toasted with too much butter, nobody here is complaining.",
			"tags":    []any{"baking", "food"},
		}},
		{Who: "hal", Module: "post", Op: "create", Request: map[string]any{
			"content": "Rescued a ten-year-old laptop with Debian and a lightweight window manager. It is quiet, quick enough for writing, and finally back in use instead of in a drawer.",
			"tags":    []any{"linux", "repair"},
		}},
		{Who: "ivy", Module: "post", Op: "create", Request: map[string]any{
			"content": "The windowsill tomatoes survived their first cold night indoors. One tiny green fruit is still hanging on, so I have moved the whole pot into the best patch of sun.",
			"tags":    []any{"gardening", "weather"},
		}},
		{Who: "ivy", Module: "post", Op: "create", Request: map[string]any{
			"content": "Miso has decided the basil pot is her afternoon bed. I rescued the plant; she relocated to my clean laundry with exactly zero remorse.",
			"tags":    []any{"pets", "gardening"},
		}},
		{Who: "ivy", Module: "post", Op: "create", Request: map[string]any{
			"content": "Sunday badminton was three close games and one impossible dive that actually returned the shuttle. My legs have already filed a complaint.",
			"tags":    []any{"sports", "badminton"},
		}},
		{Who: "jo", Module: "post", Op: "create", Request: map[string]any{
			"content": "Rehearsal finally clicked on the bridge we have been avoiding all month. We played it four more times just to hear that little harmony land.",
			"tags":    []any{"music", "band"},
		}},
		{Who: "jo", Module: "post", Op: "create", Request: map[string]any{
			"content": "Wet tram windows, headphones on, and a delayed connection across town. Not every commute needs to be productive; this one gets the whole side two.",
			"tags":    []any{"travel", "weather", "music"},
		}},
		{Who: "jo", Module: "post", Op: "create", Request: map[string]any{
			"content": "Found a scratched old soul record with an immaculate B side. The shop dog supervised while I brushed off fifty years of attic dust.",
			"tags":    []any{"music", "records"},
		}},
		{Who: "kit", Module: "post", Op: "create", Request: map[string]any{
			"content": "Took Biscuit on the muddy trail by the reservoir. She found every puddle, then fell asleep on my foot before I could finish my tea.",
			"tags":    []any{"pets", "outdoors"},
		}},
		{Who: "kit", Module: "post", Op: "create", Request: map[string]any{
			"content": "Replaced the torn shoulder strap on my old backpack instead of buying another. The stitching is visibly amateur, but it survived a fully loaded trip to the shops.",
			"tags":    []any{"repair", "making"},
		}},
		{Who: "kit", Module: "post", Op: "create", Request: map[string]any{
			"content": "Balcony coffee just after sunrise: cold fingers, pink clouds, and three sparrows arguing over the feeder. Worth setting the alarm for once.",
			"tags":    []any{"morning", "birds", "weather"},
		}},
		{Who: "liv", Module: "post", Op: "create", Request: map[string]any{
			"content": "Opened the test kiln to six blue-green bowls and one dramatic mystery blob. The good ones are already holding tonight's noodle soup.",
			"tags":    []any{"ceramics", "making"},
		}},
		{Who: "liv", Module: "post", Op: "create", Request: map[string]any{
			"content": "Five-a-side in the park turned into a slippery 4-4 draw. Nobody kept track after the third argument about whether the ball crossed the bag.",
			"tags":    []any{"sports", "football"},
		}},
		{Who: "liv", Module: "post", Op: "create", Request: map[string]any{
			"content": "First lake swim of the season was brief, freezing, and completely brilliant. Hot chocolate afterwards may have been the actual training plan.",
			"tags":    []any{"swimming", "outdoors"},
		}},
		{Who: "noa", Module: "post", Op: "create", Request: map[string]any{
			"content": "The night train stopped somewhere outside Brno for forty minutes with no announcement. Shared biscuits with the couple opposite me; arrived tired but with two new friends.",
			"tags":    []any{"travel", "trains"},
		}},
		{Who: "noa", Module: "post", Op: "create", Request: map[string]any{
			"content": "Cycled the coastal road before the holiday traffic woke up. Salt on my sunglasses, a tailwind home, and peaches from a roadside honesty box.",
			"tags":    []any{"cycling", "travel", "food"},
		}},
		{Who: "noa", Module: "post", Op: "create", Request: map[string]any{
			"content": "My aunt taught me her dumpling folding method today. Mine looked like little pillows beside her perfect crescents, but all thirty disappeared at dinner.",
			"tags":    []any{"cooking", "family", "food"},
		}},
		{Who: "ren", Module: "post", Op: "create", Request: map[string]any{
			"content": "A quiet production deploy, a useful code review, and out of the office before dark. Some good workdays are pleasantly uneventful.",
			"tags":    []any{"work", "programming"},
		}},
		{Who: "ren", Module: "post", Op: "create", Request: map[string]any{
			"content": "Bouldering after work: finally stopped muscling the green route and used my feet like everyone kept telling me. Felt easier almost immediately.",
			"tags":    []any{"climbing", "hobbies"},
		}},
		{Who: "ren", Module: "post", Op: "create", Request: map[string]any{
			"content": "Made blueberry pancakes for a slow Sunday breakfast. The first was a mess as tradition demands; the rest got berries in every bite.",
			"tags":    []any{"cooking", "breakfast"},
		}},
		{Who: "art", Module: "post", Op: "create", Request: map[string]any{
			"content": "Rode to the bakery before work and came home with flour on my handlebar bag and two still-warm rolls. Small errands are better by bike.",
			"tags":    []any{"cycling", "food"},
		}},
		{Who: "art", Module: "post", Op: "create", Request: map[string]any{
			"content": "Sent a folder of workshop photos straight from my laptop to a friend's phone over the local network. No upload, no account, and done before the coffee arrived.",
			"tags":    []any{"p2p", "photography"},
		}},
		{Who: "bee", Module: "post", Op: "create", Request: map[string]any{
			"content": "Late-night radio played a jazz version of a song my grandmother used to hum. I sat in the kitchen until it finished instead of washing the dishes.",
			"tags":    []any{"music", "home"},
		}},
		{Who: "bee", Module: "post", Op: "create", Request: map[string]any{
			"content": "A neighbour left a bag of plums by my door with no note. Turned half into compote and left a jar where the bag had been; the exchange continues.",
			"tags":    []any{"food", "neighbours"},
		}},
		{Who: "cay", Module: "post", Op: "create", Request: map[string]any{
			"content": "The bus was late, the sun came out, and everybody at the stop pretended they had not been complaining about the rain five minutes earlier.",
			"tags":    []any{"weather", "commute"},
		}},
		{Who: "dee", Module: "post", Op: "create", Request: map[string]any{
			"content": "Quick river swim after work with towels still warm from the radiator. We lasted twelve minutes and then bought chips on the walk home.",
			"tags":    []any{"swimming", "evening"},
		}},
		{Who: demoName, Module: "post", Op: "create", Request: map[string]any{
			"content": "Finally got the home server running NixOS. One rollback, two new services, zero regrets.",
			"tags":    []any{"linux", "selfhosting"},
		}},
		{Who: demoName, Module: "post", Op: "create", Request: map[string]any{
			"content": "Local peer-to-peer sync finally works between the laptop and the old tower. Same folder, no cloud, one very smug cable.",
			"tags":    []any{"p2p", "networking"},
		}},
		{Who: demoName, Module: "post", Op: "create", Request: map[string]any{
			"content": "Five-a-side football tonight: one goal, two assists, and a very serious debate about who buys the drinks.",
			"tags":    []any{"sports", "football"},
		}},
		{Who: "elm", Module: "post", Op: "create", Request: map[string]any{
			"content": "Sunday-league football in horizontal rain: lost 2-1, made one decent save, and discovered my gloves were not waterproof. Soup has never tasted better.",
			"tags":    []any{"sports", "football"},
		}},
		{Who: "elm", Module: "post", Op: "create", Request: map[string]any{
			"content": "Went to the tiny cinema for an old noir double bill. Half the audience stayed to argue about the ending over paper cups of tea.",
			"tags":    []any{"film", "hobbies"},
		}},
		{Who: "fay", Module: "post", Op: "create", Request: map[string]any{
			"content": "The festival had no usable signal, so three of us swapped photos directly between our phones on the bus home. Peer-to-peer sharing for the win.",
			"tags":    []any{"p2p", "photos", "friends"},
		}},
		{Who: "fay", Module: "post", Op: "create", Request: map[string]any{
			"content": "Practised the same eight piano bars until my hands finally remembered them. The neighbour's cat listened from the windowsill for the whole performance.",
			"tags":    []any{"music", "piano", "pets"},
		}},
		{Who: "bee", Module: "post", Op: "create", Request: map[string]any{
			"content": "Bruno dragged a branch the size of a small tree onto the porch, then barked until I admired it. Good dog; questionable landscaping assistant.",
			"tags":    []any{"pets", "home"},
		}},
		{Who: "hal", Module: "post", Op: "create", Request: map[string]any{
			"content": "Led the slow Sunday ride and nobody checked their average speed once. Coffee at the lock took longer than the first ten kilometres, exactly as planned.",
			"tags":    []any{"cycling", "community"},
		}},
		{Who: "ivy", Module: "post", Op: "create", Request: map[string]any{
			"content": "Toasted cheese and pickle sandwich at my desk, apple on the side, fifteen quiet minutes before meetings restart. Today's small luxury.",
			"tags":    []any{"food", "work", "lunch"},
		}},
		{Who: "jo", Module: "post", Op: "create", Request: map[string]any{
			"content": "The cat slept directly on the score I needed to annotate. I worked on the other page and accepted that this is how rehearsals happen now.",
			"tags":    []any{"music", "pets"},
		}},
		{Who: "kit", Module: "post", Op: "create", Request: map[string]any{
			"content": "Thunder rattled the windows just as the kettle boiled. Tea, a blanket, and one unimpressed dog watching the lightning from a safe hallway.",
			"tags":    []any{"weather", "pets", "home"},
		}},
		{Who: "liv", Module: "post", Op: "create", Request: map[string]any{
			"content": "Bought armfuls of late dahlias at the Saturday market and spent breakfast moving them from vase to vase around the flat.",
			"tags":    []any{"flowers", "market", "weekend"},
		}},
		{Who: "noa", Module: "post", Op: "create", Request: map[string]any{
			"content": "Built a narrow hallway shelf from an offcut and three brackets. It is level, the books fit, and the drill has earned its weekend rest.",
			"tags":    []any{"making", "woodworking", "home"},
		}},

		// Nineteen replies spread over everyday cards. These roots never
		// belong to demo, keeping the original seven-notification narrative
		// independent from the extra social activity.
		{Who: "jo", Module: "comment", Op: "create", Request: map[string]any{
			"rootId": "@by:hal#0", "agreement": 0.5, "quality": 0.5, "content": "Quiet brakes make even a soggy ride feel like an upgrade. Did you adjust them yourself?",
		}},
		{Who: "ivy", Module: "comment", Op: "create", Request: map[string]any{
			"rootId": "@by:hal#0", "agreement": 0.5, "quality": 0.5, "content": "The underpass has rescued my commute more than once this week.",
		}},
		{Who: "kit", Module: "comment", Op: "create", Request: map[string]any{
			"rootId": "@by:hal#1", "agreement": 0.5, "quality": 0.5, "content": "Flat sourdough still makes the best toast. What hydration did you use?",
		}},
		{Who: "liv", Module: "comment", Op: "create", Request: map[string]any{
			"rootId": "@by:hal#2", "agreement": 0.5, "quality": 0.5, "content": "A lightweight distro is such a good way to keep an old laptop useful. Which window manager did you pick?",
		}},
		{Who: "noa", Module: "comment", Op: "create", Request: map[string]any{
			"rootId": "@by:ivy#1", "agreement": 0.5, "quality": 0.5, "content": "Miso has correctly identified the two softest places in the flat. How is the basil recovering?",
		}},
		{Who: "ren", Module: "comment", Op: "create", Request: map[string]any{
			"rootId": "@by:ivy#2", "agreement": 0.5, "quality": 0.5, "content": "The dives that work are worth every complaint from your legs the next morning.",
		}},
		{Who: demoName, Module: "comment", Op: "create", Request: map[string]any{
			"rootId": "@by:jo#0", "agreement": 0.5, "quality": 0.5, "content": "That feeling when a difficult bridge finally lands is the best part of playing together.",
		}},
		{Who: "art", Module: "comment", Op: "create", Request: map[string]any{
			"rootId": "@by:jo#2", "agreement": 0.5, "quality": 0.5, "content": "An immaculate B side is such a good find. Which record was it?",
		}},
		{Who: "bee", Module: "comment", Op: "create", Request: map[string]any{
			"rootId": "@by:kit#0", "agreement": 0.5, "quality": 0.5, "content": "Biscuit and my branch-collecting dog need a very muddy play date.",
		}},
		{Who: "cay", Module: "comment", Op: "create", Request: map[string]any{
			"rootId": "@by:kit#1", "agreement": 0.5, "quality": 0.5, "content": "Visible amateur stitches are proof of repair. Mine never look tidy either.",
		}},
		{Who: "dee", Module: "comment", Op: "create", Request: map[string]any{
			"rootId": "@by:liv#0", "agreement": 0.5, "quality": 0.5, "content": "Mystery blobs make the useful bowls feel even more victorious. Any glaze photos?",
		}},
		{Who: "elm", Module: "comment", Op: "create", Request: map[string]any{
			"rootId": "@by:liv#3", "agreement": 0.5, "quality": 0.5, "content": "Late dahlias are worth rearranging a whole flat for.",
		}},
		{Who: "fay", Module: "comment", Op: "create", Request: map[string]any{
			"rootId": "@by:noa#1", "agreement": 0.5, "quality": 0.5, "content": "Roadside peaches and a tailwind sounds like the ideal ride home.",
		}},
		{Who: "hal", Module: "comment", Op: "create", Request: map[string]any{
			"rootId": "@by:noa#2", "agreement": 0.5, "quality": 0.5, "content": "Dumpling geometry is always defeated by dinner. The shape matters much less than the filling.",
		}},
		{Who: "ivy", Module: "comment", Op: "create", Request: map[string]any{
			"rootId": "@by:ren#0", "agreement": 0.5, "quality": 0.5, "content": "A quiet deploy is definitely something to celebrate. What did the review catch?",
		}},
		{Who: "jo", Module: "comment", Op: "create", Request: map[string]any{
			"rootId": "@by:ren#2", "agreement": 0.5, "quality": 0.5, "content": "The sacrificial first pancake is a rule I have never managed to escape either.",
		}},
		{Who: "kit", Module: "comment", Op: "create", Request: map[string]any{
			"rootId": "@by:art#2", "agreement": 0.5, "quality": 0.5, "content": "Warm rolls and a bike ride are a very persuasive reason to run errands early.",
		}},
		{Who: "liv", Module: "comment", Op: "create", Request: map[string]any{
			"rootId": "@by:elm#1", "agreement": 0.5, "quality": 0.5, "content": "An audience staying to argue about the ending is half the reason to see an old film in a cinema.",
		}},
		{Who: "noa", Module: "comment", Op: "create", Request: map[string]any{
			"rootId": "@by:fay#2", "agreement": 0.5, "quality": 0.5, "content": "Direct phone-to-phone transfer is perfect for a crowded festival with no signal.",
		}},

		// Reposts surface eight more ordinary cards; none targets a demo
		// post, so demo's one self-repost and derived history row are intact.
		{Who: "ivy", Module: "post", Op: "repost", Request: map[string]any{"postId": "@by:hal#0"}},
		{Who: "jo", Module: "post", Op: "repost", Request: map[string]any{"postId": "@by:ivy#1"}},
		{Who: "kit", Module: "post", Op: "repost", Request: map[string]any{"postId": "@by:jo#2"}},
		{Who: "liv", Module: "post", Op: "repost", Request: map[string]any{"postId": "@by:kit#0"}},
		{Who: "noa", Module: "post", Op: "repost", Request: map[string]any{"postId": "@by:liv#0"}},
		{Who: "ren", Module: "post", Op: "repost", Request: map[string]any{"postId": "@by:noa#2"}},
		{Who: "hal", Module: "post", Op: "repost", Request: map[string]any{"postId": "@by:ren#1"}},
		{Who: "bee", Module: "post", Op: "repost", Request: map[string]any{"postId": "@by:art#2"}},
	}
	return acts
}

// expectShareSenders names every persona whose kind-8803 self-vector trust
// share the scenario counts on landing in the demo store. Delivery is public
// and no longer depends on a friend or follow audience; the demo's trust
// threshold still decides which testimony the peer matrix honors.
func expectShareSenders(cast map[string]*persona) []string {
	// Cato's only current direct rating is neutral, so his self vector is
	// empty; Bea's single directional entry was the retired fact-check
	// vote (the community module is gone), so her vector is empty too.
	// Art, dee and fay supply the directional testimony expected here.
	names := []string{"art", "dee", "fay"}
	out := make([]string, 0, len(names))
	for _, n := range names {
		if p := cast[n]; p != nil {
			out = append(out, p.pubkey())
		}
	}
	return out
}
