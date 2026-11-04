package demoseed

// demoName is the cast slot the seeded account plays — the only
// persona whose store lands in Options.SlotDir.
const demoName = "demo"

// The article dTag the fact-check story hangs off: bee publishes it
// on day -14, demo attaches it to art's showcase post on day -10, and
// bee revises it on day -2.
const pasteDTag = "substrate-pasteurization"

// The three articles ticket 07 (web-run Finding B) adds: one per empty
// wiki surface the first browser pass showed. demo's fill My Articles
// (the library's authored section is empty while the demo authors
// zero); fay's and dee's widen Discover and the post-tag feeds past
// the single bee card.
const (
	coffeeDTag  = "coffee-ground-oysters"
	brineDTag   = "brined-oysters"
	chickenDTag = "chicken-of-the-woods-id"
)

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
// sender on day -2); every other batch only adds surfaces the demo
// account will show: the attached check cards on the showcase post and
// dee's foraging find (ticket 11: article-backed only, community notes
// retired), the disputed skeptic post with an untrusted-side
// label, a flagged spam persona, reposts, a DM thread, the wiki
// revision the demo staked on, comments, and a shelf-mention. Ticket
// 07's web-run findings appended their deltas at the END of the
// existing batches (day -14: three more wiki articles; day -2 and
// day 0: the radar-splitting posts and ratings for Findings B and C)
// because bare @by:/@wiki: refs resolve to the author's newest entry
// - inserting before an existing ref would silently retarget it.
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

				// Ticket 07 Finding B: the wiki home's three surfaces
				// were one-card affairs. demo authors one article (My
				// Articles is the library's authored section - empty
				// while the demo authors zero), fay and dee author one
				// apiece under their own tag themes so Discover and the
				// tag feeds show more than bee's. Appended after bee's
				// act: nothing here names a ref, and later bare
				// @wiki:bee refs are untouched.
				{Who: demoName, Module: "wiki", Op: "publish", Request: map[string]any{
					"dTag":    coffeeDTag,
					"title":   "Oysters on spent coffee grounds",
					"content": "Spent espresso grounds arrive pre-pasteurized and hungry for supplement. Fold them into sawdust at no more than one part grounds to two - a pure-ground block compacts and goes anaerobic at the core before the mycelium wins.",
					"tags":    []any{"cultivation"},
				}},
				{Who: "fay", Module: "wiki", Op: "publish", Request: map[string]any{
					"dTag":    brineDTag,
					"title":   "Brining king oysters",
					"content": "Trim the mushrooms and submerge in a 2.5 percent brine with summer savory and black pepper under a weight, lid loose. Two weeks at cellar temperature; the snap improves with cold.",
					"tags":    []any{"fermentation"},
				}},
				{Who: "dee", Module: "wiki", Op: "publish", Request: map[string]any{
					"dTag":    chickenDTag,
					"title":   "Identifying chicken of the woods",
					"content": "Bright orange shelves on living oak, sulphur-yellow pores beneath, never gills. Take at most a third of a shelf and leave the rest to spore - the log keeps fruiting for years.",
					"tags":    []any{"foraging"},
				}},

				// Ticket 08: names and a wider following set. Without a
				// profile.set each card renders a pubkey prefix - these
				// kind-0 publishes are the names the cast comments only
				// talk about. Appended after the wiki acts; a profile
				// event rewrites no post/wiki ref.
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
				{Who: demoName, Module: "post", Op: "attachContext", Request: map[string]any{
					"postId":       "@by:art",
					"authorPubkey": "@pk:bee",
					"dTag":         pasteDTag,
					"revisionId":   "@wiki:bee",
				}},
				{Who: "bee", Module: "post", Op: "attachContext", Request: map[string]any{
					"postId":       "@by:dee",
					"authorPubkey": "@pk:dee",
					"dTag":         chickenDTag,
					"revisionId":   "@wiki:dee",
				}},
				{Who: "dee", Module: "community", Op: "vote", Request: map[string]any{"postId": "@by:art", "target": "attachment", "checkAuthor": "@pk:bee", "attacher": "@pk:demo", "dTag": pasteDTag, "agree": true}},
				{Who: "fay", Module: "community", Op: "vote", Request: map[string]any{"postId": "@by:art", "target": "attachment", "checkAuthor": "@pk:bee", "attacher": "@pk:demo", "dTag": pasteDTag, "agree": true}},
				// The foraging check gets its one vote so it clears the
				// plain floor too — the showcase check is not the only
				// one a seeded reader sees.
				{Who: "fay", Module: "community", Op: "vote", Request: map[string]any{"postId": "@by:dee", "target": "attachment", "checkAuthor": "@pk:dee", "attacher": "@pk:bee", "dTag": chickenDTag, "agree": true}},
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
				// (art's broadcast reaches D because D follows art),
				// so the drained matrix proves the follower leg and
				// the friendship leg in the same run.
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
				// sender (the demo follows him since day -14, so his
				// broadcast audience now includes the demo) - the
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
					"rootId":  "@by:fay#1",
					"content": "Whole batches fail quietly at my place too - the second kit usually redeems the tek. Watch the moisture on the grounds block.",
				}},
				{Who: "fay", Module: "comment", Op: "create", Request: map[string]any{
					"rootId":  "@by:dee#2",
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
}

// expectShareSenders names the personas whose kind-8803 trust shares
// the scenario counts on landing in the demo store: every rater whose
// broadcast audience (accepted friends + own followers) contains the
// demo account. The drain treats any other arrival as fine, but these
// are load-bearing. cay joined with ticket 08 (the demo follows him
// AND he rates - a followee who never rates never shares, so following
// him alone would have changed nothing).
func expectShareSenders(cast map[string]*persona) []string {
	names := []string{"art", "dee", "fay", "cay"}
	out := make([]string, 0, len(names))
	for _, n := range names {
		if p := cast[n]; p != nil {
			out = append(out, p.pubkey())
		}
	}
	return out
}
