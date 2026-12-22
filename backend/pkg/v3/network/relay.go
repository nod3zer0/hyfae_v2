package network

import (
	"fmt"
	"log"
	"os"
	"sort"

	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// Relay-selection caps — how many relays to add from each coverage
// dimension, so a note fans out to a handful of well-chosen relays, not
// everywhere — are both ratchet symbols now (ticket 07):
// BudgetCoverageRelays for the follower cover, BudgetTagRelays per topic
// tag. They used to be a const block here; the call sites below read the
// symbols, and their measurements moved with them to graphscope_test.go
// and coverage_test.go.

// RelayType classifies why we hold a connection to a relay, following the
// NIP-65 inbox/outbox model.
type RelayType int

const (
	RelayUnknown RelayType = iota
	RelayInbox             // where we read mentions/DMs addressed to us
	RelayOutbox            // where we publish so others can find our notes
	RelayTemp              // opportunistic / discovery only
)

// RelayTypeName is the wire/UI vocabulary for a relay's routing tier.
func RelayTypeName(t RelayType) string {
	switch t {
	case RelayInbox:
		return "inbox"
	case RelayOutbox:
		return "outbox"
	case RelayTemp:
		return "temp"
	default:
		return "general"
	}
}

// Relay is a relay identity, not a URL: the same relay may be reachable over
// several transports (Addresses), and Rendezvous chooses which one to use.
type Relay struct {
	ID        string    // stable identity (pubkey), NOT a URL
	Addresses []Address // the same relay reachable multiple ways
	Type      RelayType
}

// Rendezvous is the network layer's planner: given a Filter (read) or a Note
// (write) it produces a ranked list of concrete Endpoints — which relay, over
// which transport. It is pure policy: it reads the shared NetworkView but never
// dials anything, so it stays fully testable. ConnectionManager executes its
// plans.
type Rendezvous struct {
	view    *NetworkView
	self    string              // local user's pubkey; its outbox is always in the write set
	follows *social.FollowGraph // source of our follower audience; may be nil
}

// NewRendezvous creates a planner reading from view. self is the local user's
// pubkey, whose outbox relays every published note is sent to. follows supplies
// the follower audience relay selection maximises coverage over; it may be nil
// (coverage is then skipped).
func NewRendezvous(view *NetworkView, self string, follows *social.FollowGraph) *Rendezvous {
	return &Rendezvous{view: view, self: self, follows: follows}
}

// GetOptimalRelays returns the read-side endpoints best suited to satisfy filter:
// the outbox relays of the authors it names, plus the relays where each requested
// tag is most active, ranked by liveness/latency/congestion. Used by Query and
// Subscribe.
//
// Per tag it also consults the discovered-relay surface (ticket 20): the
// relays adopted from trusted peers' kind:30002 signals (ticket 10) —
// appended *after* the locally-observed tag-activity relays, so a signal
// can only ever add a relay to the set, never displace one this node has
// actually watched traffic on. A tag with no adopted candidates selects
// exactly what it did before this surface existed: the status quo is a
// subset of the new behaviour, which is what makes the addition safe to
// ship behind no flag.
//
// A GraphScoped filter (ADR 0036) additionally reads from the relays the
// social graph publishes to: the same greedy outbox set-cover Convergence
// uses to choose what to keep CONNECTED, so a standing control-plane
// subscription listens on the relays the node is already dialled into
// instead of defaulting to the pin alone. Coverage selects whom to ask;
// the filter still says what matches — which is why the directive cannot
// be replaced by Authors.
func (r *Rendezvous) GetOptimalRelays(filter Filter) []Endpoint {
	var relays []Relay
	// The serve-read leg plans before the author outboxes on purpose
	// (ticket 12): its endpoints are self's own NIP-65 inbox relays, not
	// a function of the filter's authors — which a serve-read REQ does
	// not name at all. The pump gates on the list being non-empty, so an
	// empty inbox keeps the leg off the day-zero fallback.
	if filter.ServeRead {
		relays = append(relays, r.view.InboxRelays(r.self)...)
	}
	// The coordination reception leg: the Subscriber's coordination
	// subscription is kinds-only, so without a leg of its own its plan is
	// empty and falls back to pins+bootstrap — and a want published onto
	// a hub this node's NIP-65 inbox list names never reaches the
	// forwarder that could serve it. The want's audience leg lands on the
	// followers' inbox relays; for a claimant those are exactly the served
	// hubs this leg covers. The user's pins join alongside: the home hub
	// is pinned but OUTBOX-only in the advertised list, so the inbox read
	// alone misses it — and the wants a co-homed subscriber publishes land
	// on the claimant's home first, before any served hub is knowable.
	// A pure subscriber's inbox is its own pinned home hub, so the leg is
	// inert there.
	if coordinationOnlyKinds(filter.Kinds) {
		relays = append(relays, r.view.InboxRelays(r.self)...)
		relays = append(relays, r.view.PinnedRelays()...)
	}
	coveredAuthors := r.view.NoticeCoveredAuthors(r.view.clock())
	if os.Getenv("HYFSIM_EXCL_TRACE") != "" && len(coveredAuthors) > 0 {
		names := make([]string, 0, len(coveredAuthors))
		for pk := range coveredAuthors {
			names = append(names, pk[:8])
		}
		sort.Strings(names)
		log.Printf("plan-trace: self=%.8s graphScoped=%v covered=%v authorsIn=%d",
			r.self[:8], filter.GraphScoped, names, len(filter.Authors))
	}
	for _, author := range filter.Authors {
		// The covered-set exclusion applies only to GraphScoped plans
		// (the control leg's set-cover audience). The posts leg (no
		// GraphScoped) must include covered authors — the content
		// plane keeps their hubs so the resolve-on-act fetch has a
		// source the trim never removed.
		if filter.GraphScoped {
			if _, isCovered := coveredAuthors[author]; isCovered {
				continue
			}
		}
		relays = append(relays, r.view.OutboxRelays(author)...)
	}
	// Topical reads go to the relays where the tag actually lives…
	for _, tag := range filter.Tags {
		relays = append(relays, r.view.RelaysByTagActivity(tag, BudgetTagRelays)...)
		// …plus the ones trusted peers have signalled about (ticket 10's
		// discovered surface), consulted alongside local observation.
		relays = append(relays, r.view.DiscoveredRelaysByTag(tag, BudgetTagRelays)...)
	}
	// Thread-home relays (the surface legs' post context): a referenced
	// note's context lives where the note lives - the replies, the
	// ratings and the labels are stored on the hub that served the note,
	// and a surface-scoped REQ asking for them lands here instead of
	// falling back to the seeds. Same rule GetHistoricalRelays applies;
	// the optimal planner needs it too once screens stand live context
	// REQs instead of one-shot fetches.
	for _, hint := range filter.RelayHints {
		if relay, ok := r.view.RelayByID(hint); ok {
			relays = append(relays, relay)
		}
	}
	if filter.GraphScoped {
		// Graph reads go where followed authors publish. self is in
		// audience so node's own outbox is in plan too —
		// annotations on its own posts live there.
		audience := append([]string{r.self}, r.followed()...)
		// Post-notice forwarding: an author covered by >=2 fresh trusted
		// forwarder claims needs no standing outbox relay here — the notice
		// leg carries its new posts and the post resolves on demand — so
		// the coverage budget's slots go to authors nothing covers. The
		// gate itself (freshness, trust, presence cross-check) lives in
		// NoticeCoverage; the planner only consumes its verdict.
		if covered := r.view.NoticeCoveredAuthors(r.view.clock()); len(covered) > 0 {
			filtered := make([]string, 0, len(audience))
			for _, pk := range audience {
				if _, isCovered := covered[pk]; !isCovered {
					filtered = append(filtered, pk)
				}
			}
			audience = filtered
		}
		relays = append(relays, r.view.SelectByCoverageOutbox(audience, BudgetCoverageRelays, nil)...)
		// Post-notice forwarding: the qualifying claimants' outbox hubs
		// are the notice plane's INFRASTRUCTURE — the claims, presence
		// and notices that keep the covered set alive arrive through
		// them, so they join the plan unconditionally while the covered
		// set holds. The trim drops the covered AUTHORS' hubs; the
		// claimants' hubs are what keeps the coverage working — without
		// them the claim/presence ingestion starves, the qualifying count
		// falls under K, and the plan flaps (observed in the static-overlay
		// study's death spiral).
		for _, subjectRelays := range r.view.NoticeCoverage(r.view.clock()) {
			relays = append(relays, subjectRelays...)
		}
		// The claimant's own INBOX relays join the control plan: the
		// WANTS (kind 30008) for the subjects this node serves arrive on
		// the served hubs — the subscriber's want's audience leg covers
		// the followers' inbox relays, which are exactly these — and the
		// claimant's control REQ must cover them to observe the wants.
		// Without them the wants stop reaching the claimant, the re-acks
		// stop, and the subscriber-side covered set opens — the
		// want-routing half of the coverage spiral. A pure subscriber's
		// inbox is its own home hub, already pinned, so this is inert for
		// the subscribers the trim serves.
		relays = append(relays, r.view.InboxRelays(r.self)...)
		// The pin is not a coverage survivor: whatever the set-cover
		// picks, the user's own relay keeps carrying the subscription.
		// (An empty graph plan still reaches Subscribe's day-zero
		// fallback, which this branch deliberately does not replace.)
		relays = append(relays, r.view.PinnedRelays()...)
	}
	// Network-pooling ticket 01: a relay whose fetched NIP-11 facts declare
	// a subscription ceiling it is already at (RelayHealth.SubCount mirrors
	// the live legs) gets no further standing subscription from this plan —
	// the relay would silently ignore it. Pins are exempt (the user's
	// choice is not a budget question) and unknown facts never drop a relay.
	// A failover fallback is a read route too, not only a publish route:
	// when the ordinary plan degrades, its subscriptions must move onto
	// the live temporary relay rather than staying subscribed to the dead
	// Home anchor. Healthy temporary relays join every read plan; the
	// endpoint dedupe below folds any that coverage already selected.
	for _, id := range r.view.TemporaryRelays() {
		if r.view.Health(id).Degraded {
			continue
		}
		if relay, ok := r.view.RelayByID(id); ok {
			relays = append(relays, relay)
		}
	}
	eps := r.rankEndpoints(r.view.WithinSubCap(relays, r.view.PinnedRelayIDs()))
	// Post-notice forwarding (ticket 07): the notice reception leg's plan
	// caps at BudgetNoticeLegRelays. The leg substitutes for the coverage
	// slots the covered authors vacated — an uncapped union of claimant
	// outboxes over many subjects would defeat the connection savings it
	// exists to buy, so scattered coverage keeps its best hubs and loses
	// the long tail (the honest tradeoff, documented on the constant).
	// Best-N, post-ranking: the cap keeps the ranked head, never a
	// lexicographic accident.
	if len(filter.Kinds) == 1 && filter.Kinds[0] == KindPostNotice && len(eps) > BudgetNoticeLegRelays {
		eps = eps[:BudgetNoticeLegRelays]
	}
	return eps
}

// followed is the audience a graph-scoped read covers: everyone self
// follows, or nobody when the planner was built without a graph — the
// day-zero case, where a graph-scoped read plans exactly what it did
// before the directive existed.
func (r *Rendezvous) followed() []string {
	if r.follows == nil {
		return nil
	}
	return r.follows.Following(r.self)
}

// coordinationOnlyKinds reports whether the filter's kind list is exactly
// the coordination set — the Subscriber's standing coordination
// subscription's shape. A notice REQ (one kind) or a pump leg (several
// content kinds) must not trip the inbox reception leg.
func coordinationOnlyKinds(kinds []int) bool {
	if len(kinds) == 0 {
		return false
	}
	coord := CoordinationKinds()
	if len(kinds) != len(coord) {
		return false
	}
	seen := make(map[int]struct{}, len(coord))
	for _, k := range coord {
		seen[k] = struct{}{}
	}
	for _, k := range kinds {
		if _, ok := seen[k]; !ok {
			return false
		}
	}
	return true
}

// GetHistoricalRelays returns read-side endpoints best suited to reconstruct
// *older* history for filter, which differs from the recent planner:
//
//   - thread-home relays (filter.RelayHints) — where a referenced note was seen,
//     history for a thread lives where the thread lives;
//   - author outboxes — a user's full archive is on their own write relays;
//   - tag archives — the relays a topic is most active on;
//
// and it drops temp/ephemeral relays, which are not expected to retain history.
// Query selects this planner when filter.Mode is QueryHistorical.
func (r *Rendezvous) GetHistoricalRelays(filter Filter) []Endpoint {
	var relays []Relay

	// Thread-home hints first: for an id-targeted fetch, the note lives where the
	// thread that referenced it was seen.
	for _, hint := range filter.RelayHints {
		if relay, ok := r.view.RelayByID(hint); ok {
			relays = append(relays, relay)
		} else {
			relays = append(relays, Relay{
				ID:        hint,
				Addresses: []Address{{Transport: TransportWSS, Addr: hint}},
			})
		}
	}
	// Author archives live on their own outbox relays.
	for _, author := range filter.Authors {
		relays = append(relays, r.view.OutboxRelays(author)...)
	}
	// Topic archives.
	for _, tag := range filter.Tags {
		relays = append(relays, r.view.RelaysByTagActivity(tag, BudgetTagRelays)...)
	}

	// Drop temp relays: they serve discovery, not retention.
	kept := relays[:0]
	for _, relay := range relays {
		if relay.Type == RelayTemp {
			continue
		}
		kept = append(kept, relay)
	}
	return r.rankEndpoints(kept)
}

// GetPublishRelays returns the write-side endpoints a note must reach:
//
//   - the author's own outbox so followers discover it — always, post or
//     reply. For self that list is no longer empty at day zero: the
//     rendezvous module seeds it from the local relay config at boot and
//     publishes it as our kind:10002 (relays-as-trackers ticket 01), which
//     is the closure of the cold corner the pin bullet below describes. A
//     node with no pins is still the corner case — it owns no relay to
//     advertise, so its first post reaches the bootstrap fallback and
//     nothing else.
//   - the inbox relays of everyone the note addresses (note.Recipients) so those
//     parties actually receive it;
//   - any RelayHints on the referenced note so a reply lands where the thread
//     already lives.
//   - every manually pinned relay (ticket 35): a pin is the user saying
//     "this relay is mine", so day-zero — before any outbox/coverage/tag
//     signal exists — a post still leaves the node somewhere. Without
//     this, a first post with no kind:10002 list and no followers has an
//     empty plan and is stored-but-never-sent (Published: false), which
//     reads to the user as "my posts don't show up".
//
// For a top-level post the recipient set is empty and this reduces to outbox +
// pins + temp. Because the recipient set is derived from the note, Publish never
// has to branch on post-vs-reply.
func (r *Rendezvous) GetPublishRelays(note Note) []Endpoint {
	var relays []Relay

	// Always: the author's own outbox.
	relays = append(relays, r.view.OutboxRelays(r.self)...)

	// Always: the user's manually pinned relays.
	relays = append(relays, r.view.PinnedRelays()...)

	// Plus: relays covering the most of our followers, so a post reaches them
	// with the fewest connections. The typed selector is deliberate (the
	// follow-churn pin): the author publishes to the followers' inboxes —
	// where they read — never onto the follower's own outbox turf. A
	// follower whose author migrated pulls the content from the author's
	// advertised route after their own reconciliation, which the edition's
	// audience leg below serves.
	if r.follows != nil {
		audience := r.follows.Followers(r.self)
		relays = append(relays, r.view.SelectByCoverage(audience, BudgetCoverageRelays, nil)...)
	}

	// Plus: for each topic tag, the relays where that tag is most active.
	for _, tag := range note.Tags {
		relays = append(relays, r.view.RelaysByTagActivity(tag, BudgetTagRelays)...)
	}

	// Post-notice forwarding: a forwarder claim is a declaration ABOUT a
	// subject, and the audience that needs to see it is the subject's own
	// community — the readers whose covered-set gate consumes the claim.
	// Those readers stand on the subject's advertised outbox hubs, so the
	// claim joins its subject's hubs alongside the claimant's own outbox.
	// Without this leg a claim publishes only where the claimant already
	// listens, and a reader homed on the subject's hub never learns the
	// coverage exists (the static-overlay study's negotiation gap).
	if note.Kind == KindForwarderClaim {
		if subject, ok := parseNoticeSubjectKey(note.DTag); ok {
			switch subject.Type {
			case ClaimSubjectAuthor:
				relays = append(relays, r.view.OutboxRelays(subject.ID)...)
			case ClaimSubjectTag:
				relays = append(relays, r.view.RelaysByTagActivity(subject.ID, BudgetTagRelays)...)
			case ClaimSubjectThread:
				if note.ReplyTo != nil {
					for _, hint := range note.ReplyTo.RelayHints {
						relays = append(relays, Relay{ID: hint, Addresses: []Address{{Transport: TransportWSS, Addr: hint}}, Type: RelayTemp})
					}
				}
			}
		}
	}

	// Plus: the inbox of everyone the note addresses.
	for _, pubkey := range note.Recipients() {
		relays = append(relays, r.view.InboxRelays(pubkey)...)
	}

	// Network-pooling ticket 10 (consumer 4): a coordination note — a
	// want, fetch, or frame — additionally lands on the relays where
	// recently-active capable peers listen, so asks go where peers who
	// can actually answer are. Additive-only: after coverage, tags, and
	// pins, and bounded by the tag-relay budget.
	if IsCoordinationKind(note.Kind) {
		relays = append(relays, r.view.CapablePeerRelays(BudgetTagRelays)...)
	}

	// Relays-as-trackers ticket 04's own first sentence: use temporary
	// relays before advertising them. The failover's fallback set is
	// where this node's ears ride while its plan is dark, and a write
	// that stays aimed at a dead outbox is a write nobody hears — so the
	// fallback joins the publish plan for every kind, for as long as it
	// lasts (the set drops a fallback the moment it is no longer
	// connected, so a recovered node stops dual-writing on its own).
	// Each fallback folds through the registry, which keeps the address
	// a pin or a dial recorded — the same rule the capable-peer
	// candidates above need — and the gate below still refuses kinds the
	// relay itself refused, still honours pins and the outbox, and the
	// rank still drops whatever has no dialable address.
	for _, id := range r.view.TemporaryRelays() {
		if relay, ok := r.view.RelayByID(id); ok {
			relays = append(relays, relay)
		}
	}

	// The edition's own audience (the outbox-migration finding): a relay
	// list must reach the hubs of the people self follows — the same
	// hubs the follow's introduction taught the follower — so the
	// followed authors learn where the new follower listens and every
	// coverage leg on both sides stays sighted. The FOLLOW edition
	// (kind-3) needs the same leg for the same reason in the other
	// direction: a new follow must reach the person being followed, or
	// they never learn they have a follower, and their follower set —
	// the audience every coverage plan reads — stays empty. Content
	// notes don't get this leg: their audience rides coverage, tags, and
	// the fallback set.
	if r.follows != nil && (note.Kind == KindRelayList || note.Kind == KindFollowList) {
		for _, followed := range r.follows.Following(r.self) {
			relays = append(relays, r.view.OutboxRelays(followed)...)
		}
	}

	// Plus: thread relay hints, so a reply lands where the thread already lives.
	if note.ReplyTo != nil {
		for _, hint := range note.ReplyTo.RelayHints {
			relays = append(relays, Relay{
				ID:        hint,
				Addresses: []Address{{Transport: TransportWSS, Addr: hint}},
				Type:      RelayTemp,
			})
		}
	}
	// Network-pooling ticket 01: a relay whose fetched NIP-11 facts say it
	// demands payment or auth for writes is not a publish target — the
	// event would be stored-never-delivered, the exact failure the pin
	// fallback in this plan exists to prevent. Exemptions are deliberate:
	// the user's pins (their explicit choice wins, per the pinned-relay
	// contract) and the author's own outbox (we chose those relays; a paid
	// outbox relay the user declared is their retention promise, not a
	// surprise). Unknown facts (nothing fetched yet) never exclude a relay.
	kept := make([]Relay, 0, len(relays))
	pinned := r.view.PinnedRelays()
	pinnedIDs := make(map[string]struct{}, len(pinned))
	for _, p := range pinned {
		pinnedIDs[p.ID] = struct{}{}
	}
	ownOutbox := r.view.OutboxRelays(r.self)
	outboxIDs := make(map[string]struct{}, len(ownOutbox))
	for _, o := range ownOutbox {
		outboxIDs[o.ID] = struct{}{}
	}
	for _, relay := range relays {
		// Network-pooling ticket 02, checked FIRST and above the exemptions:
		// a consensus-established kind refusal is enforced by the relay
		// itself — whose outbox it is makes no difference to the rejection,
		// so unlike the payment wall (a policy choice the outbox owner may
		// have already paid for) a refused kind skips even the author's own
		// outbox. A pin is exempt below (the user's fiat overrides — their
		// refusal to route around is their choice, and the publish attempt
		// itself is harmless). Unknown is accepting.
		if _, isPinned := pinnedIDs[relay.ID]; !isPinned && !r.view.RelayAcceptsKind(relay.ID, note.Kind) {
			continue
		}
		if _, isPinned := pinnedIDs[relay.ID]; isPinned {
			kept = append(kept, relay)
			continue
		}
		if _, isOutbox := outboxIDs[relay.ID]; isOutbox {
			kept = append(kept, relay)
			continue
		}
		if facts, ok := r.view.RelayFact(relay.ID); ok && (facts.PaymentRequired || facts.AuthRequired) {
			continue
		}
		// Network-pooling ticket 04: an active wiped verdict (K=2 reporters)
		// is a retention-quality signal — a bad place to STORE, and this is
		// the storing plan. Never read coverage or convergence: a relay that
		// lost one author's notes may hold everyone else's perfectly well.
		if r.view.RelayVerdictActive(relay.ID, VerdictWipedContent) ||
			r.view.RelayVerdictActive(relay.ID, VerdictWipedIdentity) {
			continue
		}
		kept = append(kept, relay)
	}

	if os.Getenv("HYFSIM_PLAN_TRACE") != "" && (note.Kind == KindWantList || note.Kind == KindPostNotice) {
		ids := make([]string, 0, len(relays))
		for _, r := range relays {
			ids = append(ids, r.ID)
		}
		fmt.Fprintf(os.Stderr, "plan-trace: kind=%d self=%.8s assembled=%v\n", note.Kind, r.self[:8], ids)
	}
	endpoints := r.rankEndpoints(kept)
	// A degraded self-outbox is a recovery target, not an optional
	// fallback. Otherwise the first post after a reconnect can succeed to a
	// healthy temporary route and never retry the author's own archive —
	// the delivery queue considers that publish complete and the restarted
	// hub misses the note permanently.
	seen := make(map[string]struct{}, len(endpoints))
	for _, ep := range endpoints {
		seen[ep.Relay.ID] = struct{}{}
	}
	publishable := make(map[string]struct{}, len(kept))
	for _, relay := range kept {
		publishable[relay.ID] = struct{}{}
	}
	for _, relay := range ownOutbox {
		if !r.view.Health(relay.ID).Degraded {
			continue
		}
		if _, allowed := publishable[relay.ID]; !allowed {
			continue
		}
		if _, present := seen[relay.ID]; present || r.view.IsUserDisabled(relay.ID) {
			continue
		}
		if ep, ok := r.bestEndpoint(relay); ok {
			endpoints = append(endpoints, ep)
			seen[relay.ID] = struct{}{}
		}
	}
	return endpoints
}

// GetMirrorRelays returns where to copy a trusted note so more of the network
// sees it: relays covering our followers, the relays its tags are active on, and
// our own outbox — minus every relay it was already seen on, since those already
// have it. The result is ranked like any other plan, so mirroring prefers live,
// uncrowded relays.
func (r *Rendezvous) GetMirrorRelays(note Note) []Endpoint {
	var relays []Relay

	if r.follows != nil {
		relays = append(relays, r.view.SelectByCoverage(r.follows.Followers(r.self), BudgetCoverageRelays, nil)...)
	}
	for _, tag := range note.Tags {
		relays = append(relays, r.view.RelaysByTagActivity(tag, BudgetTagRelays)...)
	}
	relays = append(relays, r.view.OutboxRelays(r.self)...)

	// Drop relays that already carry the note.
	seen := make(map[string]struct{}, len(note.SeenOn))
	for _, id := range note.SeenOn {
		seen[id] = struct{}{}
	}
	kept := make([]Relay, 0, len(relays))
	for _, relay := range relays {
		if _, have := seen[relay.ID]; have {
			continue
		}
		kept = append(kept, relay)
	}

	return r.rankEndpoints(kept)
}

// rankEndpoints turns relays into concrete endpoints, choosing the best usable
// transport for each, dropping duplicates, and ranking by observed health. This
// is the single place transport preference, liveness and congestion are folded
// together: live, low-latency, uncrowded relays sort first.
//
// Confirmed congestion controls membership, not just order. A congested relay
// remains a fallback only when every usable source in this plan is congested.
// Clearing local congestion or expiring the last trusted peer report therefore
// re-admits it on the next plan, without a second recovery state machine.
func (r *Rendezvous) rankEndpoints(relays []Relay) []Endpoint {
	seen := make(map[string]struct{}, len(relays))
	out := make([]Endpoint, 0, len(relays))
	fallback := make([]Endpoint, 0, len(relays))
	for _, relay := range relays {
		if _, dup := seen[relay.ID]; dup {
			continue
		}
		// The user's off-verdict outranks every planner (lvp-finishing
		// ticket 02): a disabled relay never lands in any plan, whichever
		// source proposed it -- pin, coverage, discovery, or fallback.
		if r.view.IsUserDisabled(relay.ID) {
			continue
		}
		ep, ok := r.bestEndpoint(relay)
		if !ok {
			// Deliberately NOT marked seen. An address-less copy of a relay is not
			// the relay's only chance to be considered: a later copy in this same
			// list may carry the address (the pin after the peer's claim, say), and
			// marking it here shadowed that copy — the leg came back empty for a
			// relay the node can actually dial (issue 09). A relay nothing in this
			// list can resolve still contributes nothing, as before.
			continue
		}
		seen[relay.ID] = struct{}{}
		// Network-pooling ticket 04: an active dead verdict (K=2 reporters)
		// demotes like congestion does — fallback tier, still present when
		// nothing healthier exists, never removed: reachability
		// demotion, not an exclusion, and pin wins anyway above.
		// Relays-as-trackers ticket 03 adds the failover trigger's degraded mark
		// to the same tier: two failures in the window sink the relay below every
		// healthy candidate — the "prefer remaining healthy relays" rule — while
		// staying dialable, because the next success clears the mark and a
		// recovering relay must be able to prove it.
		if r.view.RelayVerdictActive(relay.ID, VerdictDead) || r.view.CongestionPenalty(relay.ID) > 0 || r.view.Health(relay.ID).Degraded {
			fallback = append(fallback, ep)
			continue
		}
		out = append(out, ep)
	}
	byScore := func(out []Endpoint) {
		// Stable sort by score desc so equal-score relays keep their append
		// order (outbox, coverage, tags, recipients, hints).
		sort.SliceStable(out, func(i, j int) bool {
			return r.score(out[i].Relay.ID) > r.score(out[j].Relay.ID)
		})
	}
	byScore(out)
	if len(out) > 0 {
		return out
	}
	byScore(fallback)
	return fallback
}

// score rates a relay for ranking: higher is better. Liveness dominates (a known
// dead relay sinks below an unprobed one), then latency and congestion shave the
// score down, and a canary wiped verdict sinks the relay outright (relay-
// robustness ticket 06: it lost our content — republishing to it or routing
// through it just risks losing more). Units are arbitrary and shared with the
// congestion penalties.
func (r *Rendezvous) score(relayID string) float64 {
	h := r.view.Health(relayID)
	s := 0.0
	switch {
	case h.Alive:
		s += 10 // confirmed reachable
	case !h.LastSeen.IsZero():
		s -= 10 // probed and found dead
		// else: never probed → neutral 0
	}
	s -= float64(h.LatencyMS) / 100 // ~1 point per 100ms
	s -= r.view.CongestionPenalty(relayID)
	if h.WipedForMe {
		s -= wipedPenalty
	}
	if r.view.IsDemoted(relayID) {
		// The automatic migration's deprioritization (relays-as-trackers
		// ticket 04): the old relay ranks below the healthy alternatives
		// for its window, but stays above wiped and stays dialable.
		s -= demotedPenalty
	}
	return s
}

// wipedPenalty is what a canary wiped verdict subtracts from a relay's
// publish score — larger than the alive bonus (10) plus any congestion
// penalty, so a wiped relay ranks below even a never-probed one until
// the canary's next hit clears the verdict.
const wipedPenalty = 50.0

// demotedPenalty is what the automatic migration's deprioritization
// subtracts (relays-as-trackers ticket 04): the old relay stays dialable —
// pins always connect — but ranks below every healthy non-demoted
// candidate. Half the wiped penalty: a demoted relay lost our confidence
// for a day, not our content, and the rollback rule needs it dialable and
// reachable the moment its replacement stumbles.
const demotedPenalty = 25.0

// bestEndpoint picks the preferred usable transport address for a relay. Address
// order encodes preference; the first currently-usable transport wins.
func (r *Rendezvous) bestEndpoint(relay Relay) (Endpoint, bool) {
	for _, addr := range relay.Addresses {
		if r.view.TransportUsable(addr.Transport) {
			return Endpoint{Relay: relay, Address: addr}, true
		}
	}
	return Endpoint{}, false
}
