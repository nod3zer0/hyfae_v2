// Package rendezvous is the v3 module that makes the network layer's
// self-organisation visible and controllable over the engine wire (ticket
// 24). Relay convergence — the thing CONTEXT.md names as what distinguishes
// Hyfae from clients pinned to a fixed relay list — previously had no
// signal at all: the Node Status card called rendezvous.coverage.get, got
// `unknown module`, and the old frontend rendered "0% coverage", making a
// broken backend indistinguishable from an uncovered network.
//
// Two operations, both thin wrappers over existing, tested machinery:
//
//   - coverage.get reads the FollowGraph's Following list and the
//     NetworkView's relay lists and reports the same shape the old
//     pkg/rendezvous service computed (totalFollows, reachableFollows,
//     coverageRatio, perRelay[]).
//   - wantlist.broadcast turns the four payload variants the frontend's
//     WantlistBroadcaster sends (tag-range, author-range, event, d-tag)
//     into a network.WantList published through the DeliveryQueue — the
//     outbound path archive-mode backfill was missing entirely.
//
// The host handles the module needs (NetworkView, FollowGraph,
// DeliveryQueue) arrive through the same sibling pseudo-module pattern the
// relay module established (relay.HostID): they are composition-root
// artefacts the module.Context contract does not carry.
package rendezvous

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/relay"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// Host is what the FFI root (or a test) registers under relay.HostID
// beyond the relay module's own View/Conn pair. The relay module's Host
// interface stays minimal; this one is the rendezvous module's own,
// because the two modules need different subsets of the same host.
type Host interface {
	View() *network.NetworkView
	Conn() *network.ConnectionManager
	Follows() *social.FollowGraph
	Queue() *network.DeliveryQueue
	// Backfill is the on-demand want emitter (user-search ledger fix,
	// 2026-12-09): the name-search broadcast must ride emitWant, not a
	// hand-rolled enqueue, or the want never enters the standing-query
	// ledger and its owner's UI counts zero answers forever. The FFI
	// root's relayHost already carries the method (the other modules'
	// own narrow widenings share it); nil means this host runs without
	// the backfill layer and the op falls back to the bare enqueue.
	Backfill() *network.Backfill
}

// Rendezvous is the v3 module.
type Rendezvous struct {
	view    *network.NetworkView
	follows *social.FollowGraph
	queue   *network.DeliveryQueue
	// backfill is the on-demand want emitter the name-search op routes
	// through (the standing-query ledger fix): nil in hosts without the
	// backfill layer, where the op degrades to the bare enqueue.
	backfill *network.Backfill
	wotStore repository.WoTRepository
	ledger   repository.ContributionRepository
	self     string
	// notes is the note repository the watermark's author-side count
	// and follower-side seen-count read. Nil in a store-less host —
	// the watermark ops then honestly error rather than count zero.
	notes repository.NoteRepository
	// nodeRelays persists peers' advertised NIP-65 relay lists
	// (network-map-v2 ticket 01). Nil without a store — the relay-
	// list subscription then degrades to view-only learning and the
	// graph read honestly reports no relay edges.
	nodeRelays repository.NodeRelayListRepository
	// followRepo and ratings feed the graph read's people half: direct
	// and second-hop follows, rated authors, and self's agreement averages.
	// Nil without a store.
	followRepo repository.FollowRepository
	ratings    repository.RatingRepository
	reposts    repository.RepostRepository
	// nodeRepo and relayRepo feed the graph read's label and self-
	// relay halves (network-map-v2 ticket 01).
	nodeRepo  repository.NodeRepository
	relayRepo repository.RelayRepository
	// vouches is the vouch layer's read handle (people-recommend trust
	// context): how many of the reader's own vouches also vouch each
	// suggested candidate. Nil without a store — the enrichment
	// honestly reports zero rather than failing the read.
	vouches repository.VouchListRepository
	// tagActivity is the durable people-evidence atlas's read side
	// (people-discovery ticket 01): the people-in-tag read folds its
	// peer and peer-serve rows with the WoT prior.
	tagActivity repository.TagActivityRepository
	// coord is the node's diagnostics recorder (relays-as-trackers ticket
	// 08): our own published relay list and every peer list we ingest report
	// there. Nil until the composition root installs one — use recorder(),
	// which answers the nil-receiver-safe zero, rather than the field.
	// The relay-list worker starts before the composition root installs the
	// recorder, so the interface's read and write need synchronization.
	coordMu sync.RWMutex
	coord   network.CoordRecorder
	// ownProtocols is this node's capabilities document body, computed
	// once at Provision (network-pooling ticket 10): module presence is
	// process-fixed, so the map never changes while running.
	ownProtocols map[string]bool

	// conn queries relays for history the live pump cannot see. The
	// pump's since-cutoff discipline means a kind-10002 published
	// before this session started never arrives on the wire leg —
	// relayList.fetch owns that history, the profile module's fetch
	// shape (network-map-v2 ticket 04).
	conn *network.ConnectionManager
	// signer signs the author-side watermark event; nil disables
	// publication (the op errors).
	signer network.SignerOfEvents
	// resourceBinder, when enrolled as an availability device, adds the current
	// family roster proof to presence/capability documents before they publish.
	resourceBinder func(network.Note) (network.Note, error)

	// cachedWot is the people-half's shared trust engine (ticket 16):
	// one rehydrate per (trust-write epoch, UTC day). The original
	// instance-lifetime shape never refreshed after a trust write — a
	// revoked peer kept contributing through the people reads until
	// restart; the epoch probe now rebuilds on the next read.
	// people reads (people-in-tag, people-recommend) used to run
	// wot.Rehydrate on EVERY call — two full graph scans plus two
	// score recomputes per read — and the feed screen mounts the
	// recommend provider on every build, so on the wasm tier each
	// mount held the single connection for the whole rehydrate and
	// the read burned its ladder. One load per module instance; the
	// engine ages by at most a session (trust changes arrive via
	// events, and a restart rehydrates fresh).
	cachedWot *wot.CachedEngine

	// Own relay-list publication state (relays-as-trackers ticket 01).
	// relayListQueued is the canonical body of the last kind-10002 handed
	// to the delivery queue this session — the dedupe record, so relay-set
	// churn that lands back on the same set publishes nothing — and
	// relayListQueuedAt when that happened (zero ⇒ never, which is also
	// what tells a revocation from silence). relayListTrigger is Run's
	// one-slot debounce signal. relayListMu guards the two records: the
	// publish op and Run's leg both write them. relayListForceQueued is
	// the audience flip's override: a follow change does not change the
	// list's body, but it changes who needs to hear it, so the next
	// staged edition publishes even though the body matches.
	relayListMu          sync.Mutex
	relayListQueued      string
	relayListQueuedAt    time.Time
	relayListTrigger     chan struct{}
	relayListForceQueued bool
	// automaticRelays is the stable-automatic advertisement source
	// (relays-as-trackers ticket 04): the failover service's promoted set,
	// re-read on every edition build. Guarded by relayListMu with the rest
	// of the publication state; nil keeps the pin-set-only edition.
	automaticRelays func(ctx context.Context) []network.StableRoute
	// participation is the ledger's read handle (relays-as-trackers
	// ticket 05), resolved from the store's optional capability at
	// Provision. nil keeps the op answering the empty shape.
	participation repository.ParticipationRepository
}

func init() {
	module.Register(&Rendezvous{})
}

// HyfaeModule identifies the module to the registry.
func (*Rendezvous) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{
		ID:  "rendezvous",
		New: func() module.Module { return &Rendezvous{} },
	}
}

var (
	_ module.Provisioner = (*Rendezvous)(nil)
	_ module.Validator   = (*Rendezvous)(nil)
	_ module.Handler     = (*Rendezvous)(nil)
	_ module.Subscriber  = (*Rendezvous)(nil)
	_ module.Worker      = (*Rendezvous)(nil)
)

// Provision pulls the composition-root handles from the sibling host
// module. A nil FollowGraph is accepted: ticket 25 (follow module) will
// build the live graph; until then coverage honestly reports zero rather
// than failing an engine that legitimately has no follow data yet.
// peopleWotEngine answers the people-half's rehydrated trust engine:
// one load per module instance (the class comment on cachedWot).
// A failed load answers nil — the reads' neutral-trust fallback —
// without retrying on every read (the retry-per-read was the pool
// repo's worker seizure, the same shape).
func (r *Rendezvous) peopleWotEngine(ctx context.Context) *wot.WoTEngine {
	if r.wotStore == nil {
		return nil
	}
	engine, err := r.cachedWot.Get(ctx, r.wotStore)
	if err != nil {
		return nil // the neutral-trust fallback, as before
	}
	return engine
}

// SetResourceBinder installs the availability family's resource-note signer.
// Call before the worker starts; nil restores ordinary social-key signing.
func (r *Rendezvous) SetResourceBinder(binder func(network.Note) (network.Note, error)) {
	r.resourceBinder = binder
}

func (r *Rendezvous) Provision(ctx module.Context) error {
	r.cachedWot = wot.NewCachedEngine()
	anyMod, err := ctx.Module(relay.HostID)
	if err != nil {
		return fmt.Errorf("rendezvous: %q not registered: %w", relay.HostID, err)
	}
	host, ok := anyMod.(Host)
	if !ok {
		return fmt.Errorf("rendezvous: %q does not satisfy rendezvous.Host", relay.HostID)
	}
	r.view = host.View()
	r.queue = host.Queue()
	r.follows = host.Follows()
	r.conn = host.Conn()
	r.backfill = host.Backfill()
	if r.view == nil || r.queue == nil {
		return fmt.Errorf("rendezvous: host has no NetworkView/DeliveryQueue")
	}
	// Ticket 18's recovery hook: a total-unreachability bootstrap fallback
	// in ConnectionManager calls back here (RelayListChanged) rather than
	// silently staying on bootstrap/friend relays forever once it finds a
	// way through.
	if r.conn != nil {
		r.conn.SetRelayListRefresher(r)
	}
	// The contribution ledger's read side (ticket 05): the store-backed
	// half, optional so a host running rendezvous without the repository
	// (none today — the FFI root always configures Store) keeps coverage
	// and broadcast working while contribution reporting honestly errors.
	if ctx.Store != nil {
		r.wotStore = ctx.Store.WoT()
		r.ledger = ctx.Store.Contributions()
		r.notes = ctx.Store.Notes()
		r.nodeRelays = ctx.Store.NodeRelayLists()
		r.followRepo = ctx.Store.Follows()
		r.ratings = ctx.Store.Ratings()
		r.reposts = ctx.Store.Reposts()
		r.nodeRepo = ctx.Store.Nodes()
		r.tagActivity = ctx.Store.TagActivity()
		r.relayRepo = ctx.Store.Relay()
		// The vouch layer's read side (people-recommend trust context):
		// the same store the moderation gate reads. Nil-safe: the
		// enrichment reports zero vouches rather than failing the read.
		r.vouches = ctx.Store.Vouches()
		// The participation ledger's read handle (relays-as-trackers
		// ticket 05): the optional capability assertion, the
		// RequestHistoryStore pattern — a store without the ledger keeps
		// every other read working and the op answers empty.
		if ps, ok := ctx.Store.(repository.ParticipationStore); ok {
			r.participation = ps.Participation()
		}
	}
	if ctx.Identity != nil {
		r.signer = ctx.Identity
		r.self = ctx.Identity.Pubkey()
	}

	// Network-pooling ticket 10: this node's own capabilities, computed
	// once at Provision — module presence is fixed for the process
	// lifetime, so the document cannot change while running and needs no
	// debounce. The optional planes key on their sibling modules
	// resolving: a host without the media or rating module claims less,
	// which is the honest answer for its profile.
	_, mediaErr := ctx.Module("media")
	_, ratingErr := ctx.Module("rating")
	r.ownProtocols = network.NodeProtocolsFor(mediaErr == nil, ratingErr == nil)
	// Seed the view's relay lists from the persisted table, the follow
	// module's seeding rule verbatim: the composition root creates an
	// empty NetworkView each InitEngine, and the seed must be complete
	// before the first op answers — without it a restart loses the
	// relay-list half of the network view (coverage.get, convergence's
	// audience selection) until the next kind-10002 happens to arrive.
	// Skipped, not fatal, without a store or when the read fails for one
	// row: the module degrades to wire-only learning, the state it ran
	// in before this table existed.
	if r.nodeRelays != nil {
		rows, err := r.nodeRelays.ListAll(ctx)
		if err == nil {
			byPubkey := make(map[string][]network.Relay)
			for _, row := range rows {
				byPubkey[row.Pubkey] = append(byPubkey[row.Pubkey], network.Relay{
					ID:   row.Relay.RelayID,
					Type: relayListRoleToRelayType(row.Relay.Role),
				})
			}
			for pubkey, relays := range byPubkey {
				r.view.SetRelayList(pubkey, relays)
			}
		}
	}
	// Ticket 18's second bootstrap-fallback source: seed the view's
	// trusted-friends set at boot, best-effort like the relay-list seed
	// just above — a failed read here just means the fallback has one
	// fewer candidate source until the next reconcile tick retries.
	r.refreshTrustedFriends(ctx)
	// Self's half of that seeding is NOT done here, though the local relay
	// config is its only legitimate writer (relays-as-trackers ticket 01):
	// Provision runs in module order, and the relay module's own Provision
	// is what canonicalises the stored URLs and pins them, so a read here
	// would race that repair and could advertise a row the relay module is
	// about to heal or reject. Run — where the seed happens — is the phase
	// the engine guarantees every module has finished booting in.
	//
	// The reason the seed exists at all: ingestRelayList skips self's
	// echoes precisely because this entry has one local writer, and that
	// writer never wrote, so OutboxRelays(self) was empty in every
	// production boot (only the simulation ever set it) and the map could
	// describe everyone's archive home but our own.
	//
	// Nothing else to set up for the relay-list leg: its signal channel is
	// created on first use under relayListMu (relayListTriggerChan), because
	// RelayListChanged arrives on the relay module's listener goroutines and
	// a boot-time field write they race is not something a comment can
	// prevent.
	return nil
}

// seedOwnRelayList writes self's effective relay set into the view as the
// relay list it advertises, so the planner's "always: the author's own
// outbox" leg has something to add and GetHistoricalRelays can name our
// own archive's home. Same role mapping the wire uses, so the view and the
// published 10002 can never disagree.
//
// The address matters as much as the ID: rankEndpoints hands each candidate
// to bestEndpoint, which accepts a relay only if it carries an address on a
// usable transport, and it marks the ID seen *before* that check — so an
// address-less entry does not merely fail to plan, it also shadows the
// pinned copy of the same relay that appears later in the candidate list
// (measured: the outbox leg returns an empty plan). A self list built from
// bare IDs would therefore have removed the user's own relay from every
// publish plan, which is the opposite of what ticket 01 is for. The address
// is spelled the way the relay module spells its own pins.
//
// An inbox-classified pin is entered twice, which is the one place the view
// and the wire deliberately disagree. A RelayType has no "both" bucket, so
// naming the entry Inbox would leave GetHistoricalRelays' author leg — which
// reads OutboxRelays(author) — unable to name our own archive for a user who
// classified their only relay as read. Locally we can hold both buckets for
// one relay; the wire keeps the user's single `read` marker, because
// broadcasting "I publish here" when they said we do not is a claim about the
// user, not about us. The write→read direction gets no copy: no leg reads
// self's inbox list (GetPublishRelays reads each *recipient's* inbox), so a
// second entry there would be a bucket with no reader.
//
// An empty set is written as an empty list rather than skipped: after the
// user's last pin goes away, the view saying "self publishes nowhere" is
// the same true statement the wire now carries as a revocation.
func (r *Rendezvous) seedOwnRelayList(relays []repository.AdvertisedRelay) {
	if r.view == nil || r.self == "" {
		return
	}
	// Two passes, write bucket first, and the order is load-bearing:
	// SetRelayList writes every entry into the dial registry and the last
	// write for an ID wins (netview.go:253-255), so ending on the inbox copy
	// leaves RelayByID(id).Type the user's own verdict.
	viewRelays := make([]network.Relay, 0, len(relays)+1)
	for _, pass := range []network.RelayType{network.RelayOutbox, network.RelayInbox} {
		for _, relay := range relays {
			own := relayListRoleToRelayType(relay.Role)
			if own == network.RelayInbox && pass == network.RelayOutbox {
				// The write-side copy of a read-classified pin (above).
				viewRelays = append(viewRelays, ownRelayView(relay, network.RelayOutbox))
			}
			if own != pass {
				continue
			}
			viewRelays = append(viewRelays, ownRelayView(relay, own))
		}
	}
	r.view.SetRelayList(r.self, viewRelays)
}

// ownRelayView spells one self-list entry the way the relay module spells its
// own pins: a WSS address derived from the URL, which is what makes the entry
// dialable rather than merely known (see the address note above).
func ownRelayView(relay repository.AdvertisedRelay, relayType network.RelayType) network.Relay {
	return network.Relay{
		ID:        relay.RelayID,
		Addresses: []network.Address{{Transport: network.TransportWSS, Addr: relay.RelayID}},
		Type:      relayType,
	}
}

// syncOwnRelayListView re-reads the effective set and mirrors it into the
// view. The single line both Run (at boot) and a publish (on a change)
// share, so "what the planner thinks we own" and "what we advertise" are
// the same read of the same table, never two sources that can drift.
func (r *Rendezvous) syncOwnRelayListView(ctx context.Context) {
	relays, err := r.ownAdvertisedRelays(ctx)
	if err != nil {
		return // a store read failure leaves the last known truth in place
	}
	r.seedOwnRelayList(relays)
}

// SetCoordRecorder installs the node's diagnostics recorder
// (relays-as-trackers ticket 08): what we advertise and what we learn about
// who advertises what both land in the coordination snapshot. Pass nil to
// count nothing.
func (r *Rendezvous) SetCoordRecorder(rec network.CoordRecorder) {
	r.coordMu.Lock()
	defer r.coordMu.Unlock()
	r.coord = rec
}

// recorder answers the installed recorder, or the nil-receiver-safe zero when
// the host never installed one. The module is built by the engine's New hook,
// so it cannot default the field in a constructor the way Fulfiller and
// Backfill do — this is that default, in the one place every call goes
// through, so no call site has to nil-check.
func (r *Rendezvous) recorder() network.CoordRecorder {
	r.coordMu.RLock()
	defer r.coordMu.RUnlock()
	if r.coord == nil {
		return (*network.NetState)(nil)
	}
	return r.coord
}

// Validate rejects an engine whose FFI root forgot the host handles.
func (r *Rendezvous) Validate() error {
	if r.view == nil || r.queue == nil {
		return fmt.Errorf("rendezvous: no NetworkView/DeliveryQueue (is %q registered?)", relay.HostID)
	}
	return nil
}

// ─── coverage.get ─────────────────────────────────────────────────────────────

// RelayCoverageItem is one relay's contribution: how many followed authors
// it covers, and how many of those it alone covers (no other known relay
// also carries them) — the "is this relay load-bearing?" number.
type RelayCoverageItem struct {
	RelayURL     string `json:"relayUrl"`
	CoveredCount int    `json:"coveredCount"`
	UniqueCount  int    `json:"uniqueCount"`
}

// CoverageResponse is the shape the Dart provider already reads.
type CoverageResponse struct {
	TotalFollows     int                 `json:"totalFollows"`
	ReachableFollows int                 `json:"reachableFollows"`
	CoverageRatio    float64             `json:"coverageRatio"`
	PerRelay         []RelayCoverageItem `json:"perRelay"`
}

// handleCoverage reports how much of the audience we follow we can
// actually read: an author is reachable when at least one of their
// advertised outbox relays is known to the view. Zero follows is a valid
// answer (day-zero), not an error — the frontend distinguishes it from an
// engine error on its own error branch.
func (r *Rendezvous) handleCoverage() (CoverageResponse, error) {
	resp := CoverageResponse{PerRelay: []RelayCoverageItem{}}

	var audience []string
	if r.follows != nil && r.self != "" {
		audience = r.follows.Following(r.self)
	}
	resp.TotalFollows = len(audience)

	// covered[relayID] = the followed authors whose outbox lists that relay.
	covered := make(map[string]map[string]struct{})
	reachable := 0
	for _, author := range audience {
		outboxes := r.view.OutboxRelays(author)
		if len(outboxes) == 0 {
			continue
		}
		reachable++
		for _, relay := range outboxes {
			set := covered[relay.ID]
			if set == nil {
				set = make(map[string]struct{})
				covered[relay.ID] = set
			}
			set[author] = struct{}{}
		}
	}
	resp.ReachableFollows = reachable
	if resp.TotalFollows > 0 {
		resp.CoverageRatio = float64(reachable) / float64(resp.TotalFollows)
	}

	ids := make([]string, 0, len(covered))
	for id := range covered {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		members := covered[id]
		unique := 0
		for author := range members {
			exclusive := true
			for otherID, otherSet := range covered {
				if otherID == id {
					continue
				}
				if _, ok := otherSet[author]; ok {
					exclusive = false
					break
				}
			}
			if exclusive {
				unique++
			}
		}
		resp.PerRelay = append(resp.PerRelay, RelayCoverageItem{
			RelayURL:     id,
			CoveredCount: len(members),
			UniqueCount:  unique,
		})
	}
	return resp, nil
}

// ─── contribution ledger (ticket 05) ──────────────────────────────────────────

// contributionHalfLife is the exponential decay's half-life: one serving
// counts fully today, half as much a week later, a quarter two weeks out.
// Seven days is the anti-gaming rule (c)'s teeth — a burst of serving
// buys a week of credit, not a permanent rank — while being long enough
// that a peer's normal weekly activity keeps its score alive.
const contributionHalfLife = 7 * 24 * time.Hour

// contributionHorizon is how old a ledger row can get before the read
// prunes it: ten half-lives is a ~0.1% decay factor, far below anything
// the axis could see (the 0.1 normalize-and-prune floor), so dropping
// rows past it changes no score — it is purely a size bound on a table
// that only ever grows otherwise. Pruned here rather than by a deletion
// job so the read that computes decay is also the read that bounds it.
const contributionHorizon = 10 * contributionHalfLife

// ContributionPeer is one peer's decayed contribution summary: how many
// note ids they have served this node (or, for the own row, how many this
// node has served others), folded through the exponential decay.
type ContributionPeer struct {
	Peer   string  `json:"peer"`
	Served int     `json:"served"`
	Score  float64 `json:"score"`
	LastAt int64   `json:"lastAt"`
}

// ContributionResponse is `rendezvous.contribution`'s payload: the visible
// contribution summary the ticket's answer 5 decided on — the honest
// inputs (you served X, top serving peers), not just a rank consumed
// elsewhere. The own row is the self summary; Peers is sorted by decayed
// score, best first.
type ContributionResponse struct {
	Self  ContributionPeer   `json:"self"`
	Peers []ContributionPeer `json:"peers"`
}

// decay folds one ledger row into a decayed score: count of note ids
// served, weighted by 2^(-age/halfLife). Counting ids, not bytes, keeps
// the score meaningful across note sizes (the repository contract's own
// note).
func decay(entry repository.ContributionEntry, now time.Time) (ContributionPeer, float64) {
	var ids []string
	if err := json.Unmarshal([]byte(entry.NoteIDs), &ids); err != nil {
		// Not JSON (a hand-seeded row): fall back to treating it as one
		// served id so the row still counts for something.
		ids = []string{entry.NoteIDs}
	}
	age := now.Sub(time.Unix(entry.ServedAt, 0))
	if age < 0 {
		age = 0 // a clock-skewed future row counts fully, never negative
	}
	score := float64(len(ids)) * entry.Weight * math.Pow(2, -age.Hours()/contributionHalfLife.Hours())
	return ContributionPeer{
		Peer:   entry.Peer,
		Served: len(ids),
		LastAt: entry.ServedAt,
	}, score
}

// handleContribution reads the ledger into the visible summary, and
// publishes the result into the WoT self vector under the fn:contribution
// axis (per-peer, via wot.ExpertiseTags) so the axis rides the existing
// recalculation and gossip the same way ticket 02's flag axes do. The
// self row (peer = the local pubkey) never enters the WoT write — a node
// does not vouch for its own contribution.
func (r *Rendezvous) handleContribution(ctx context.Context) (ContributionResponse, error) {
	resp := ContributionResponse{Peers: []ContributionPeer{}}
	if r.ledger == nil {
		return resp, fmt.Errorf("rendezvous: no contribution ledger configured")
	}
	entries, err := r.ledger.ListContributions(ctx)
	if err != nil {
		return ContributionResponse{}, fmt.Errorf("rendezvous: read contribution ledger: %w", err)
	}
	// Bound the table while holding the rows: rows past the horizon
	// read as ~0 through the decay, so dropping them is a size
	// cleanup, not a scoring change.
	if cutoff := time.Now().Add(-contributionHorizon).Unix(); cutoff > 0 && len(entries) > 0 {
		if err := r.ledger.PruneContributions(ctx, cutoff); err != nil {
			return ContributionResponse{}, fmt.Errorf("rendezvous: prune contribution ledger: %w", err)
		}
	}
	now := time.Now()

	scores := make(map[string]float64)
	served := make(map[string]int)
	last := make(map[string]int64)
	for _, e := range entries {
		peer, score := decay(e, now)
		scores[peer.Peer] += score
		served[peer.Peer] += peer.Served
		if peer.LastAt > last[peer.Peer] {
			last[peer.Peer] = peer.LastAt
		}
	}

	self := ContributionPeer{Peer: r.self}
	if s, ok := scores[r.self]; ok {
		self = ContributionPeer{Peer: r.self, Served: served[r.self], Score: s, LastAt: last[r.self]}
	}
	resp.Self = self

	for peer, score := range scores {
		if peer == r.self || peer == "" {
			continue
		}
		resp.Peers = append(resp.Peers, ContributionPeer{
			Peer:   peer,
			Served: served[peer],
			Score:  score,
			LastAt: last[peer],
		})
	}
	sort.Slice(resp.Peers, func(i, j int) bool {
		if resp.Peers[i].Score != resp.Peers[j].Score {
			return resp.Peers[i].Score > resp.Peers[j].Score
		}
		return resp.Peers[i].Peer < resp.Peers[j].Peer // stable tie-break
	})

	// The fn:contribution axis write: one SaveSelfRating per serving peer
	// under the axis's global tag (contribution is not per-tag — serving
	// is a node-level behavior), normalized against the top scorer so
	// the axis lands in [0, 1] the way every other self-vector score
	// does. The sync is a DIFF against the axis's current rows, not an
	// upsert over the response: a peer whose score fell below the
	// engine's own pruning threshold gets its previous row deleted, and
	// so does a peer whose ledger rows were pruned past the horizon
	// entirely (they no longer appear in the response, but their old
	// row would otherwise survive forever) — decay must propagate off
	// the axis either way, or a burst of serving buys a permanent trust
	// rating the ledger no longer supports. That holds even when the
	// top score itself is zero: every listed peer falls below the
	// threshold and every previous row goes.
	if r.wotStore != nil {
		tag := wot.Expertise + wot.AxisContribution
		// keep is who the axis must hold when this read is done: every
		// above-threshold peer. Existing rows not in keep are stale by
		// construction — the read just recomputed the axis's whole
		// source of truth.
		keep := map[string]float64{}
		top := 0.0
		if len(resp.Peers) > 0 {
			top = resp.Peers[0].Score
		}
		for _, p := range resp.Peers {
			score := 0.0
			if top > 0 {
				score = p.Score / top
			}
			if score >= 0.1 {
				keep[p.Peer] = score
			}
		}
		existing, err := r.wotStore.LoadSelfVector(ctx)
		if err != nil {
			return ContributionResponse{}, fmt.Errorf("rendezvous: load contribution ratings: %w", err)
		}
		for peer, score := range keep {
			// ADR 0039: the normalised ledger share is a lean, persisted
			// as pseudo-evidence at the override strength (the axis is
			// recomputed wholesale each read, so history never accrues
			// here — a fixed mass keeps the row shape uniform).
			if err := r.wotStore.SaveSelfRating(ctx, tag, peer, wot.FromLean(score, wot.OverrideMass), time.Now()); err != nil {
				return ContributionResponse{}, fmt.Errorf("rendezvous: save contribution rating: %w", err)
			}
		}
		for peer := range existing[tag] {
			if _, held := keep[peer]; !held {
				if err := r.wotStore.DeleteSelfRating(ctx, tag, peer); err != nil {
					return ContributionResponse{}, fmt.Errorf("rendezvous: delete decayed contribution rating: %w", err)
				}
			}
		}
	}
	return resp, nil
}

// ─── wantlist.broadcast ─────────────────────────────────────────────────────────

// BroadcastRequest is the union payload the Dart WantlistBroadcaster
// sends: exactly one of the four type variants' fields is meaningful.
type BroadcastRequest struct {
	Type    string `json:"type"`
	Tag     string `json:"tag"`
	Author  string `json:"author"`
	Since   int64  `json:"since"`
	Until   int64  `json:"until"`
	Mode    string `json:"mode"`
	EventID string `json:"eventId"`
	DTag    string `json:"dTag"`
	Kind    int    `json:"kind"`
	Query   string `json:"query"`
}

// BroadcastResponse echoes the query id the frontend already predicts
// (the same key format WantQuery.Key used on the old side) plus the wire
// handle responses correlate on.
type BroadcastResponse struct {
	QueryID string `json:"queryId"`
	Handle  string `json:"handle"`
}

// handleBroadcast validates one of the four payload variants, builds the
// corresponding WantList, and publishes it through the DeliveryQueue as
// the node's own request. Publishing is the requester side of the
// two-phase protocol; Have responses accumulate on the Backfill, not here.
func (r *Rendezvous) handleBroadcast(ctx context.Context, req BroadcastRequest) (BroadcastResponse, error) {
	if r.self == "" {
		return BroadcastResponse{}, fmt.Errorf("rendezvous: no identity configured")
	}

	var w network.WantList
	queryID := ""
	switch req.Type {
	case "tag-range":
		if req.Tag == "" {
			return BroadcastResponse{}, fmt.Errorf("rendezvous: tag-range requires a tag")
		}
		if req.Since > req.Until {
			return BroadcastResponse{}, fmt.Errorf("rendezvous: since (%d) is after until (%d)", req.Since, req.Until)
		}
		w = network.WantList{
			Tags:  []string{req.Tag},
			Since: unixTime(req.Since),
			Until: unixTime(req.Until),
		}
		queryID = fmt.Sprintf("tag-range:%s:%d:%d", req.Tag, req.Since, req.Until)
	case "author-range":
		if req.Author == "" {
			return BroadcastResponse{}, fmt.Errorf("rendezvous: author-range requires an author")
		}
		if req.Until == 0 {
			return BroadcastResponse{}, fmt.Errorf("rendezvous: author-range requires until (0 is open-ended and would fan out an author's whole history)")
		}
		if req.Since > req.Until {
			return BroadcastResponse{}, fmt.Errorf("rendezvous: since (%d) is after until (%d)", req.Since, req.Until)
		}
		// Mode is the caller's full/refs delivery hint. v3's two-phase
		// protocol has no refs mode (peers always answer discovery with ids,
		// then the capped fetch delivers verbatim bytes — the refs/full
		// distinction the old engine made is superseded), so anything other
		// than the default "full" is rejected rather than silently ignored.
		if req.Mode != "" && req.Mode != "full" {
			return BroadcastResponse{}, fmt.Errorf("rendezvous: mode %q is not supported (v3 backfill always answers with a capped id discovery then verbatim fetch)", req.Mode)
		}
		w = network.WantList{
			Authors: []string{req.Author},
			Since:   unixTime(req.Since),
			Until:   unixTime(req.Until),
		}
		queryID = fmt.Sprintf("author-range:%s:%d:%d", req.Author, req.Since, req.Until)
	case "event":
		if req.EventID == "" {
			return BroadcastResponse{}, fmt.Errorf("rendezvous: event requires an eventId")
		}
		w = network.WantList{IDs: []string{req.EventID}}
		queryID = "event:" + req.EventID
	case "d-tag":
		if req.DTag == "" {
			return BroadcastResponse{}, fmt.Errorf("rendezvous: d-tag requires a dTag")
		}
		if req.Kind == 0 {
			return BroadcastResponse{}, fmt.Errorf("rendezvous: d-tag requires a kind (0 is not a parameterized-replaceable kind)")
		}
		w = network.WantList{DTag: req.DTag, Kinds: []int{req.Kind}}
		if req.Author != "" {
			w.Authors = []string{req.Author}
		}
		queryID = fmt.Sprintf("d-tag:%d:%s:%s", req.Kind, req.DTag, req.Author)
	case "name-search":
		// User-search ticket 01: a free-text people query. Peers run
		// their own local nodes-table substring search and answer the
		// ids of matching authors' kind-0 events through the same
		// Have->fetch handshake every other variant rides; the
		// originator re-queries its own store once the kind-0s ingest.
		//
		// The emission rides the backfill layer's RequestNameSearch —
		// the standing-query ledger fix (2026-12-09): a want enqueued
		// outside emitWant never entered the ledger, and its owner's
		// search UI read "No answers yet / Nothing gathered yet"
		// forever, even while the Have->fetch handshake worked behind
		// the row's back. Through emitWant the ask gains the full
		// standing lifecycle: responder count, have count, and the
		// retraction-on-gather.
		if req.Query == "" {
			return BroadcastResponse{}, fmt.Errorf("rendezvous: name-search requires a query")
		}
		if r.backfill != nil {
			handle := r.backfill.RequestNameSearch(req.Query, 0)
			if handle != "" {
				return BroadcastResponse{QueryID: "name-search:" + req.Query, Handle: handle}, nil
			}
			// An empty handle means no queue behind the backfill —
			// fall through to the bare enqueue below, the same
			// degrade a host without the backfill layer takes.
		}
		w = network.WantList{Query: req.Query, Kinds: []int{0}}
		queryID = "name-search:" + req.Query
	default:
		return BroadcastResponse{}, fmt.Errorf("rendezvous: unknown wantlist type %q", req.Type)
	}

	// The handle correlates Have/Fetch responses with this request; it is
	// echoed so a future push path (ticket 32) can key status events on it.
	w.Handle = newHandle()
	// Signed at the module edge: the relay leg refuses Raw-less notes
	// ("carry, don't transcode", ADR 0006), and this op's contract is
	// that the want reaches the relays — an unsigned note would be
	// queued, retried for 24 h and never delivered, a silent lie this
	// op must not tell (pkg/hyfsim/signedcoord_test.go). Signing here,
	// not deeper, is the "signing happens above this layer" split the
	// dialer's docstring mandates.
	note, err := network.SignNote(r.signer, w.ToNote(social.Contact{Node: social.NewNode(r.self, "")}))
	if err != nil {
		return BroadcastResponse{}, err
	}
	// Enqueue off the request path, the rule follow.publishEditionAsync
	// established (ui-crash-fixes 01): Enqueue's immediate attempt runs on
	// the caller's goroutine, and an unreachable relay means serial 10s WSS
	// timeouts — the UI's 4s request timeout would fire while the local
	// decision had long since been made. The want-list is handed off the
	// moment this returns; when it reaches the wire is the queue's
	// business, and the retry Loop owns it if the first attempt fails.
	go r.queue.Enqueue(note)
	return BroadcastResponse{QueryID: queryID, Handle: w.Handle}, nil
}

// unixTime converts a unix-seconds boundary (0 = open-ended) to a Time,
// keeping the zero value zero so the want-list omits it.
func unixTime(sec int64) time.Time {
	if sec == 0 {
		return time.Time{}
	}
	return time.Unix(sec, 0)
}

// newHandle generates a fresh correlation handle per request. A package
// var (not a literal) so tests can stub it for determinism if they need.
var newHandle = func() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Operations exposes the module's ops through the typed dispatch.
func (r *Rendezvous) Operations() []module.Operation {
	return []module.Operation{
		module.Op("coverage.get", func(_ context.Context, _ struct{}) (CoverageResponse, error) {
			return r.handleCoverage()
		}),
		module.Op("wantlist.broadcast", r.handleBroadcast),
		module.Op("contribution", func(ctx context.Context, _ struct{}) (ContributionResponse, error) {
			return r.handleContribution(ctx)
		}),
		module.Op("watermark.publish", r.handleWatermarkPublish),
		module.Op("people.activeInTag", func(ctx context.Context, req PeopleInTagRequest) (PeopleInTagResponse, error) {
			return r.handlePeopleInTag(ctx, req)
		}),
		module.Op("people.recommend", func(ctx context.Context, _ struct{}) (PeopleRecommendResponse, error) {
			return r.handlePeopleRecommend(ctx, struct{}{})
		}),
		module.Op("watermark.check", r.handleWatermarkCheck),
		module.Op("graph", func(ctx context.Context, _ struct{}) (GraphResponse, error) {
			return r.handleGraph(ctx)
		}),
		module.Op("studySnapshot", func(ctx context.Context, _ struct{}) (StudySnapshotResponse, error) {
			return r.handleStudySnapshot(ctx)
		}),
		module.Op("studyCohort", func(ctx context.Context, _ struct{}) (StudyCohortSnapshot, error) {
			return r.handleStudyCohort(ctx)
		}),
		module.Op("noticeCoverage", func(ctx context.Context, _ struct{}) (NoticeCoverageResponse, error) {
			return r.handleNoticeCoverage(ctx)
		}),
		module.Op("relayList.fetch", r.handleRelayListFetch),
		module.Op("participation", r.handleParticipation),
		module.Op("relayList.publish", r.handleRelayListPublish),
	}
}

// Subscriptions ingests every kind-30006 watermark the pump delivers
// (main-functions ticket 06): the follower side's wire leg. Any
// author's watermark is checked — the check itself decides relevance
// (only the current week is a detection window), and an author we do
// not follow costs one count over an already-held list.
func (r *Rendezvous) Subscriptions() []module.Subscription {
	return []module.Subscription{
		{
			Name: "watermarks",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{network.KindWatermark}}
			},
			Handle: r.ingestWatermark,
		},
		{
			// Network-pooling ticket 10: peers' kind-11004 capability
			// documents — the fourth person-document, ingested like the
			// relay lists: anyone's (no author filter; the claim boundary
			// is what makes a stranger's event safe), whole-edition
			// replaceable, written through to the view's planner map.
			Name: "capabilities",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{network.KindCapabilities}}
			},
			Handle: r.ingestCapabilitiesDoc,
		},
		{
			// Peers' NIP-65 relay lists (network-map-v2 ticket 01): the
			// wire leg that makes "which relays do the people I know
			// use" a real answer — and, as a side effect, the data
			// coverage.get needs to report anything but zero reachable
			// follows in production (nothing else in v3 ever populated
			// the view's relay lists).
			Name: "relay-lists",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{KindRelayList}}
			},
			Handle: func(mctx module.Context, evt *nostr.Event) error {
				return r.ingestRelayList(mctx, evt)
			},
		},
		{
			// Post-notice forwarding: peers' presence editions — the
			// forwarding family's liveness anchor. Recorded ungated by
			// trust (adoption is computed at read time); emission-gated
			// inside the view.
			Name: "forwarder-presence",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{network.KindPresence}}
			},
			Handle: r.ingestForwarderPresence,
		},
		{
			// Post-notice forwarding: peers' forwarder claims. Recorded
			// here raw; the covered-set gate adopts only claims whose
			// claimant is fresh, trusted, and connected where it claims
			// to be.
			Name: "forwarder-claims",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{network.KindForwarderClaim}}
			},
			Handle: r.ingestForwarderClaim,
		},
	}
}

// ingestForwarderPresence adapts one wire presence edition into the view.
// Our own edition echoing back is skipped — the local publish already
// recorded it.
func (r *Rendezvous) ingestForwarderPresence(_ module.Context, evt *nostr.Event) error {
	p, ok := network.ParsePresence(network.NoteFromEvent(*evt))
	if !ok {
		return nil // a malformed presence is not this node's error to log
	}
	if p.From == r.self {
		return nil
	}
	if os.Getenv("HYFSIM_PRESENCE_TRACE") != "" {
		fmt.Fprintf(os.Stderr, "presence-trace: self=%.8s from=%.8s\n", r.self, p.From)
	}
	r.view.RecordPresence(p)
	return nil
}

// ingestForwarderClaim adapts one wire claim (or retraction) into the
// view. Our own claims echo back skipped, same rule as presence.
func (r *Rendezvous) ingestForwarderClaim(_ module.Context, evt *nostr.Event) error {
	c, ok := network.ParseForwarderClaim(network.NoteFromEvent(*evt))
	if !ok {
		return nil
	}
	if c.From == r.self {
		return nil
	}
	if os.Getenv("HYFSIM_PRESENCE_TRACE") != "" {
		fmt.Fprintf(os.Stderr, "claim-trace: self=%.8s from=%.8s subject=%s:%.8s retracted=%v\n",
			r.self, c.From, c.SubjectType, c.SubjectID, c.Retracted)
	}
	r.view.RecordForwarderClaim(c)
	return nil
}

// ingestWatermark adapts one wire watermark into the check: parse,
// verify the signer is the author the counts belong to (From is
// stamped from the signer, never the payload), and compare. A gap
// broadcasts the gap-fill wantlist; a match is quiet. Errors are
// returned so the engine logs malformed watermarks rather than
// dropping them silently.
func (r *Rendezvous) ingestWatermark(ctx module.Context, evt *nostr.Event) error {
	note := network.NoteFromEvent(*evt)
	wm, ok := network.ParseWatermark(note)
	if !ok {
		return nil // a malformed watermark is not this node's error to log
	}
	if wm.From == r.self {
		return nil // our own watermark echoing back — the local publish already counted
	}
	_, err := r.handleWatermarkCheck(ctx, WatermarkCheckRequest{
		Author: wm.From,
		Week:   wm.Week,
		Counts: wm.Counts,
	})
	return err
}

// WatermarkPublishResponse reports what the author-side op published.
type WatermarkPublishResponse struct {
	// Week is the ISO-week tag the event's d-tag carries.
	Week string `json:"week"`
	// Counts is the per-kind count of notes published since Monday
	// UTC — the payload followers compare against.
	Counts map[string]int `json:"counts"`
}

// countKindsSince counts author's stored notes per kind since the
// given instant — the one shared body of the author-side recount
// (buildCurrentWatermark) and the follower-side seen-count
// (handleWatermarkCheck), both of which compare the same per-kind
// shape over the same Monday-UTC window.
func (r *Rendezvous) countKindsSince(ctx context.Context, author string, since time.Time) (map[string]int, error) {
	notes, err := r.notes.ListByAuthor(ctx, author)
	if err != nil {
		return nil, fmt.Errorf("rendezvous: read notes of %s: %w", author, err)
	}
	counts := map[string]int{}
	for _, n := range notes {
		if n.Timestamp.Before(since) {
			continue
		}
		counts[strconv.Itoa(n.Kind)]++
	}
	return counts, nil
}

// handleWatermarkPublish counts this node's own notes per kind since
// Monday UTC and publishes a signed kind-30006 watermark event (the
// ISO-week d-tag makes it parameterized-replaceable per week) through
// the delivery queue, to the outbox relays every note this node
// publishes goes to. The event says "I published N notes of kind K
// this week"; followers run watermark.check against it.
func (r *Rendezvous) handleWatermarkPublish(ctx context.Context, _ struct{}) (WatermarkPublishResponse, error) {
	week, counts, note, err := r.buildCurrentWatermark(ctx)
	if err != nil {
		return WatermarkPublishResponse{}, err
	}
	// Off the request path, the enqueue-not-send rule every publishing
	// module here uses: the queue's immediate attempt runs on the
	// caller's goroutine and a relay-restricted host would blow the
	// request timeout while the local decision is already made.
	go r.queue.Enqueue(note)
	return WatermarkPublishResponse{Week: week, Counts: counts}, nil
}

// buildCurrentWatermark recounts this week's own output and signs the
// watermark event, without touching the queue — the shared body of the
// watermark.publish op, the Run cadence worker, and the redelivery
// state hook (which re-pushes the watermark alongside the profile and
// follow list). A zero-count week errors, not publishes: a zero-count
// watermark would mask no gaps and mislead followers.
func (r *Rendezvous) buildCurrentWatermark(ctx context.Context) (string, map[string]int, network.Note, error) {
	if r.self == "" {
		return "", nil, network.Note{}, fmt.Errorf("rendezvous: no identity configured")
	}
	if r.notes == nil {
		return "", nil, network.Note{}, fmt.Errorf("rendezvous: no note store configured")
	}
	if r.signer == nil {
		return "", nil, network.Note{}, fmt.Errorf("rendezvous: no signer configured")
	}

	now := time.Now()
	week := network.ISOWeekTag(now)
	monday := network.WeekStart(now)

	counts, err := r.countKindsSince(ctx, r.self, monday)
	if err != nil {
		return "", nil, network.Note{}, err
	}
	if len(counts) == 0 {
		return "", nil, network.Note{}, fmt.Errorf("rendezvous: nothing published this week - a zero-count watermark would mask no gaps and mislead followers")
	}

	w := network.Watermark{Week: week, Counts: counts}
	author := social.Contact{Node: social.NewNode(r.self, "")}
	note, err := w.SignedNote(r.signer, author, now)
	if err != nil {
		return "", nil, network.Note{}, fmt.Errorf("rendezvous: sign watermark: %w", err)
	}
	return week, counts, note, nil
}

// CurrentWatermark builds this week's signed watermark note without
// enqueueing it — the redelivery path's state-revision hook (the
// re-push of a wiped relay includes the watermark alongside the
// profile and follow list, because the watermark itself is
// parameterized-replaceable and always "current"). Errors on the same
// conditions the op does (no identity, a quiet week's zero counts).
func (r *Rendezvous) CurrentWatermark(ctx context.Context) (network.Note, error) {
	_, _, note, err := r.buildCurrentWatermark(ctx)
	return note, err
}

// WatermarkCadence is how often the Run worker refreshes this week's
// watermark: daily, so the replaceable event's counts stay within a day
// of the truth while the per-kind map keeps one week's shape. A
// package-level var, not a const, so tests can shrink it before the
// engine is constructed (the same rule Rating's TrustShareDebounce
// follows).
var WatermarkCadence = 24 * time.Hour

// Run keeps this week's watermark current (relay-robustness ticket
// 06's cadence half): once at boot, then once per WatermarkCadence.
// Followers compare on seeing the event, so a stale counter means a
// follower's gap-detection window is stale too — but the publish is
// best-effort throughout: a failure (an offline week, a store error)
// logs through the return value the engine reports and retries the
// next cadence, never blocks anything.
//
// Two legs share the loop: the watermark cadence above, and the own
// relay-list debounce (relays-as-trackers ticket 01 — a module has one
// worker, so a second background goroutine would need its own lifetime
// story for no gain). Run's first pass arms the relay-list deadline with
// no window at all: a node advertises itself as its first act, and from
// then on every relay-set change coalesces into at most one kind-10002 per
// RelayListPublishDebounce.
func (r *Rendezvous) Run(ctx context.Context) error {
	cadence := WatermarkCadence
	debounce := RelayListPublishDebounce // read once, Rating's race-free rule
	t := time.NewTimer(0)                // fire once at boot
	defer t.Stop()
	fo := time.NewTimer(0) // network-pooling ticket 08: follow-observed leg
	defer fo.Stop()
	pr := time.NewTimer(0) // post-notice forwarding: presence leg
	defer pr.Stop()
	// Self's relay list, mirrored into the view before anything can plan
	// against it. Here and not in Provision because Run is the phase the
	// engine guarantees every other module — the relay module included,
	// which is the one that canonicalises and pins these URLs — has fully
	// booted (see Provision's note on this seed).
	r.syncOwnRelayListView(ctx)
	// Network-pooling ticket 10: the capabilities person-document —
	// published once at boot (module presence is process-fixed, so there
	// is no on-change and no cadence). Signed through the same seam every
	// state publication here uses; a nil signer or queue is a silent
	// skip, the relay-list leg's own degrade.
	if note, err := r.buildCapabilitiesDoc(); err == nil {
		r.deliverAsync(ctx, note)
	}
	// Network-pooling ticket 08: seed the follow-observed tracked set from
	// the live graph. TrackFollows preserves known stamps, so each cadence
	// tick's re-seed is idempotent for an unchanged set and exact for
	// follow/unfollow changes — the map stays bounded by the follow set.
	r.seedFollowObserved()
	relayListsDone := make(chan struct{})
	go func() {
		defer close(relayListsDone)
		r.runRelayListLeg(ctx, debounce)
	}()
	for {
		select {
		case <-ctx.Done():
			<-relayListsDone
			return nil
		case <-t.C:
			// A failure (a quiet week's zero counts, a store error)
			// skips this round and retries next cadence — the same
			// best-effort rule the module's own fetch paths follow.
			if _, _, note, err := r.buildCurrentWatermark(ctx); err == nil && r.queue != nil {
				// This tick runs on Run's own goroutine, whose select
				// also owns ctx.Done: a hanging publish would hide the
				// shutdown signal itself, so delivery is handed off.
				r.deliverAsync(ctx, note)
			}
			t.Reset(cadence)
		case <-fo.C:
			// Network-pooling ticket 08: re-seed the tracked set (follow
			// changes since last tick), then publish this node's
			// follow-observed report — best-effort like the watermark
			// leg: a failure skips this round and retries next cadence.
			r.seedFollowObserved()
			if note, err := r.buildFollowObservedReport(); err == nil && r.queue != nil {
				r.deliverAsync(ctx, note)
			}
			fo.Reset(FollowObservedCadence)
		case <-pr.C:
			// Post-notice forwarding: the presence edition is the
			// family's single periodic emission — claims borrow their
			// freshness from it, so this cadence IS the network's
			// liveness clock. Best-effort like every leg here: a
			// failure (nothing connected yet, no signer) skips the
			// round and retries next cadence.
			if note, err := r.buildPresence(); err == nil && r.queue != nil {
				if os.Getenv("HYFSIM_PRESENCE_TRACE") != "" {
					fmt.Fprintf(os.Stderr, "presence-leg: self=%.8s publish id=%.8s\n", r.self, note.ID)
				}
				r.deliverAsync(ctx, note)
			} else if os.Getenv("HYFSIM_PRESENCE_TRACE") != "" {
				fmt.Fprintf(os.Stderr, "presence-leg: self=%.8s SKIP err=%v queueNil=%v\n", r.self, err, r.queue == nil)
			}
			pr.Reset(PresencePublishCadence)
		}
	}
}

// FollowObservedCadence is how often the Run worker re-seeds the tracked
// set and publishes the kind-30009 report: daily, matching the watermark
// leg — the stamps are observation state, and a replaceable event stale by
// a day compares fine. A package-level var (the WatermarkCadence rule) so
// tests shrink it before the engine is constructed.
var FollowObservedCadence = 24 * time.Hour

// seedFollowObserved re-seeds the view's follow-observed tracked set from
// the live follow graph. Follows nil (a store-less host) means the set
// stays empty — the honest state, never a guessed one.
func (r *Rendezvous) seedFollowObserved() {
	if r.follows == nil {
		return
	}
	r.view.TrackFollows(r.follows.Following(r.self))
}

// buildFollowObservedReport stages this node's signed kind-30009 report
// from the view's snapshot: the followed authors' latest-observed stamps,
// truncated to FollowObservedMaxEntries. An empty follow set publishes
// nothing (there is no honest report to make), and the no-signer state
// errors like every publication path in this module.
func (r *Rendezvous) buildFollowObservedReport() (network.Note, error) {
	snap := r.view.FollowObservedSnapshot()
	if len(snap) == 0 {
		return network.Note{}, fmt.Errorf("rendezvous: no followed authors observed — nothing to report")
	}
	report := network.ReportFromSnapshot(snap)
	note := report.ToNote(social.Contact{Node: social.NewNode(r.self, "")})
	signed, err := network.SignNote(r.signer, note)
	if err != nil {
		return network.Note{}, fmt.Errorf("rendezvous: sign follow-observed report: %w", err)
	}
	return signed, nil
}

// WatermarkCheckRequest is the follower-side op's input: one author's
// watermark for one week. The engine's subscription path feeds the
// wire event here; a caller may also pass one directly.
type WatermarkCheckRequest struct {
	Author string         `json:"author"`
	Week   string         `json:"week"`
	Counts map[string]int `json:"counts"`
}

// WatermarkCheckResponse reports the follower-side comparison.
type WatermarkCheckResponse struct {
	// Gap is true when the author published more of some kind this
	// week than this node has seen.
	Gap bool `json:"gap"`
	// Kind is the kind with the shortfall (empty when no gap).
	Kind string `json:"kind,omitempty"`
	// Miss is how many notes of Kind are missing (0 when no gap).
	Miss int `json:"miss"`
	// Since is the Monday UTC the gap-fill wantlist's Since carries.
	Since int64 `json:"since"`
}

// handleWatermarkCheck compares one author's watermark against what
// this node's store actually holds from that author since the week's
// Monday UTC. A shortfall broadcasts an author-range wantlist with
// Since = Monday (the existing two-phase protocol gap-fills it); a
// match — or a watermark for a week already past, whose older events
// may be pruned and whose history the existing historical ask owns —
// reports no gap quietly. Only the current week is checked: the
// watermark covers the detection window, history is history's
// mechanism.
func (r *Rendezvous) handleWatermarkCheck(ctx context.Context, req WatermarkCheckRequest) (WatermarkCheckResponse, error) {
	if req.Author == "" || req.Week == "" || len(req.Counts) == 0 {
		return WatermarkCheckResponse{}, fmt.Errorf("rendezvous: watermark.check needs author, week, and counts")
	}
	if r.self == "" {
		return WatermarkCheckResponse{}, fmt.Errorf("rendezvous: no identity configured")
	}
	if r.notes == nil {
		return WatermarkCheckResponse{}, fmt.Errorf("rendezvous: no note store configured")
	}

	// Only the current week is a detection window. A watermark naming a
	// past week is stale or pruned history: the existing historical ask
	// (author posts from now back to time T) covers it.
	if req.Week != network.ISOWeekTag(time.Now()) {
		return WatermarkCheckResponse{Gap: false}, nil
	}

	monday := network.WeekStart(time.Now())
	seen, err := r.countKindsSince(ctx, req.Author, monday)
	if err != nil {
		return WatermarkCheckResponse{}, err
	}

	resp := WatermarkCheckResponse{Since: monday.Unix()}
	for kind, published := range req.Counts {
		if miss := published - seen[kind]; miss > 0 {
			resp.Gap = true
			resp.Kind = kind
			resp.Miss = miss
			break // one gap-fill want covers the author's whole week
		}
	}
	if !resp.Gap {
		return resp, nil
	}

	// The gap-fill: an author-range wantlist since Monday, through the
	// same two-phase protocol every historical search rides.
	w := network.WantList{
		Authors: []string{req.Author},
		Since:   monday,
	}
	w.Handle = newHandle()
	note, err := network.SignNote(r.signer, w.ToNote(social.Contact{Node: social.NewNode(r.self, "")}))
	if err != nil {
		return resp, err
	}
	go r.queue.Enqueue(note)
	return resp, nil
}

// ─── NIP-65 relay-list ingestion (network-map-v2 ticket 01) ──────────────────

// KindRelayList is NIP-65's kind 10002: a replaceable, per-author list
// of the relays they advertise reading (inbox) and writing (outbox)
// on. Picked by name here rather than importing a nostr SDK constant
// the rest of this module never uses. The kind itself moved to the
// network package (the publish planner's edition-audience leg needs it
// there); this alias keeps the module's own references short.
const KindRelayList = network.KindRelayList

// relayListRoleToRelayType maps an advertised role onto the network
// layer's RelayType. "both" degrades to Unknown — the network layer has
// no both bucket (a Relay is classified by why WE hold it), and the
// graph read goes back to the stored role string, never through here.

// maxLearnedRoutesPerPeer is the learned-route cap (relays-as-trackers
// ticket 03): how many of one peer's advertised relays enter the durable
// table and the view. A NIP-65 list is a handful of addresses in practice;
// four is the ceiling that keeps the route table bounded against a
// pathological or hostile edition without clipping an honest list.
const maxLearnedRoutesPerPeer = 4

// clipRelayListRoles cuts a peer's relay list to n entries, outbox roles
// kept first (reads — coverage, author-shaped queries — are what a route
// exists to serve), then inbox, preserving each group's claimed order so
// two nodes clipping the same edition clip it identically.
func clipRelayListRoles(relays []repository.AdvertisedRelay, n int) []repository.AdvertisedRelay {
	outbox := make([]repository.AdvertisedRelay, 0, len(relays))
	rest := make([]repository.AdvertisedRelay, 0, len(relays))
	for _, r := range relays {
		if r.Role == repository.RelayListRoleOutbox {
			outbox = append(outbox, r)
		} else {
			rest = append(rest, r)
		}
	}
	out := append(outbox, rest...)
	if len(out) > n {
		out = out[:n]
	}
	return out
}

func relayListRoleToRelayType(role repository.RelayListRole) network.RelayType {
	switch role {
	case repository.RelayListRoleInbox:
		return network.RelayInbox
	case repository.RelayListRoleOutbox:
		return network.RelayOutbox
	default:
		return network.RelayUnknown
	}
}

// ingestRelayList applies one peer's kind-10002 edition (network-map-v2
// ticket 01): parse the r-tags (read=inbox, write=outbox, no marker=
// both), persist the whole list as a guarded replacement, and mirror it
// into the live view so coverage.get and convergence's audience
// selection see it immediately. Self's own echoes are skipped, the
// follow module's own-echo rule verbatim: self's relay list has exactly
// one writer (the local relay config), and a delayed echo could
// otherwise roll the view back to an older list within the same second
// where the timestamp guard cannot tell them apart. Errors are returned
// so the engine logs malformed lists rather than dropping them.
func (r *Rendezvous) ingestRelayList(ctx context.Context, evt *nostr.Event) error {
	if evt.PubKey == r.self {
		return nil
	}
	if os.Getenv("HYFSIM_NOTICE_TRACE") != "" {
		parsed := parseRelayListTags(evt.Tags)
		ids := make([]string, 0, len(parsed))
		for _, t := range parsed {
			ids = append(ids, fmt.Sprintf("%s(%s)", t.RelayID, t.Role))
		}
		log.Printf("ingest-trace: relaylist self=%.8s author=%.8s tags=%d relays=%v",
			r.self[:8], evt.PubKey[:8], len(evt.Tags), ids)
	}
	// parseRelayListTags is the same walk our own publisher builds its
	// tags with (relays-as-trackers ticket 01 keeps the pair together for
	// exactly that reason: builder and parser round-trip, so a published
	// list can never be a shape this node would refuse to ingest).
	relays := parseRelayListTags(evt.Tags)
	// The learned-route cap (relays-as-trackers ticket 03): at most four
	// routes per peer enter the durable table and the view, outbox roles
	// kept first because reads — coverage, the author-shaped queries —
	// are what a route exists to serve. A list claiming more is either
	// misconfigured or gaming the table; either way the tail is what a
	// bounded table drops, and the signature above it stays intact.
	if len(relays) > maxLearnedRoutesPerPeer {
		relays = clipRelayListRoles(relays, maxLearnedRoutesPerPeer)
	}
	if r.nodeRelays != nil {
		if err := r.nodeRelays.ReplaceAll(ctx, evt.PubKey, relays, evt.CreatedAt.Time().Unix()); err != nil {
			return fmt.Errorf("rendezvous: store relay list of %s: %w", evt.PubKey, err)
		}
		// Counted once per ingested edition that reached the store, so the
		// snapshot's "how many 10002s did we learn" is the same event the
		// directory grew by.
		r.recorder().RecordReceived("relayList")
	}
	// View write-through even without a store: the persisted table is
	// the durability half, the view is the live half, and a store-less
	// host still learns relay topology from the wire. SetRelayList is
	// the whole view-side replaceable-list write (the relay's own
	// entry in the registry is refreshed by the same call).
	viewRelays := make([]network.Relay, len(relays))
	for i, relay := range relays {
		entry := network.Relay{
			ID:   relay.RelayID,
			Type: relayListRoleToRelayType(relay.Role),
		}
		// A NIP-65 row names the relay's URL, and the address-less shape
		// it produces is undialable: every planner leg that returns it
		// drops the row at the rank's address check, so a route learned
		// only from the wire can never be dialed — the exact gap the
		// outbox-migration showcase drove through. The URL is the
		// dialable address for the WebSocket fleet this codebase speaks
		// today (wss:// in production, ws:// for loopback test relays);
		// the foldedLocked rule's objection was blind synthesis
		// laundering a future non-WebSocket ID into the wrong transport,
		// and the scheme-guarded shape check keeps that refusal for
		// anything else while making the learned route dialable — the
		// whole point of learning it.
		if strings.HasPrefix(relay.RelayID, "wss://") || strings.HasPrefix(relay.RelayID, "ws://") {
			entry.Addresses = []network.Address{{Transport: network.TransportWSS, Addr: relay.RelayID}}
		}
		viewRelays[i] = entry
	}
	r.view.SetRelayList(evt.PubKey, viewRelays)
	return nil
}

// RelayListFetchRequest names whose kind-10002 lists to fetch from
// the network. An empty list means "the people the map shows" — the
// evidenced people set, excluding self — so boot-time backfill and
// follow changes need no caller-side bookkeeping.
type RelayListFetchRequest struct {
	Pubkeys []string `json:"pubkeys"`
}

// RelayListFetchResponse reports how many distinct authors' lists
// came back with a parseable kind-10002.
type RelayListFetchResponse struct {
	Fetched int `json:"fetched"`
}

// handleRelayListFetch asks the network for the relay lists the live
// pump can never see: the pump's subscriptions carry a since-cutoff
// (everything older is history), and a kind-10002 is a replaceable
// event published rarely — a follow's relay list is almost always
// older than this session. The profile module's fetch shape verbatim
// (network-map-v2 ticket 04): recent-mode query with the bootstrap
// fallback, results fed through the same ingest the subscription
// uses (so a stale edition loses the updated_at guard and a re-fetch
// is always safe), best-effort errors.
func (r *Rendezvous) handleRelayListFetch(ctx context.Context, req RelayListFetchRequest) (RelayListFetchResponse, error) {
	if r.conn == nil {
		return RelayListFetchResponse{}, nil
	}
	authors := req.Pubkeys
	if len(authors) == 0 {
		// The map's own people set — the graph read's derivation, shared
		// through peopleSet so the two can never drift apart (self
		// excluded: its list is the local relay config, and its echo is
		// what ingestRelayList skips anyway).
		people, _ := r.peopleSet(ctx)
		authors = make([]string, 0, len(people))
		for pk := range people {
			authors = append(authors, pk)
		}
	}
	if len(authors) == 0 {
		return RelayListFetchResponse{}, nil
	}
	notes, err := r.conn.Query(network.Filter{
		Authors:             authors,
		Kinds:               []int{KindRelayList},
		Mode:                network.QueryRecent,
		FallbackToBootstrap: true,
	})
	if err != nil {
		// Best-effort by design: an unreachable network degrades to
		// "nothing fetched", never a failed op the UI must handle.
		return RelayListFetchResponse{}, nil
	}
	fetched := 0
	for _, n := range notes {
		if n.Kind != KindRelayList {
			continue
		}
		var evt nostr.Event
		if err := json.Unmarshal(n.Raw, &evt); err != nil {
			continue
		}
		if err := r.ingestRelayList(ctx, &evt); err == nil {
			fetched++
		}
	}
	if fetched == 0 {
		// The relays we can currently reach did not know the target's
		// list. Peers that already hold it can still help, so publish the
		// author-shaped want. This is best-effort by design; the next
		// fetch/reconcile pass reads whatever it ingested.
		_ = r.requestRelayLists(ctx, authors)
	}
	return RelayListFetchResponse{Fetched: fetched}, nil
}

// ─── network graph read (network-map-v2 ticket 01) ───────────────────────────

// GraphPerson is one node of the network map: someone this node has
// social evidence about (a direct or second-hop follow, a rated author,
// or a trust target), with the axes the map and its filters slice on.
type GraphPerson struct {
	// Pubkey is the person's node identity.
	Pubkey string `json:"pubkey"`
	// Name is the stored kind-0 name, "" when nothing is ingested.
	Name string `json:"name"`
	// Followed reports whether self follows them.
	Followed bool `json:"followed"`
	// Follower reports whether they follow self (KnownFollowers).
	Follower bool `json:"follower"`
	// Trust is the overall (""-tag) trust score. TrustFound reports
	// whether any trust value exists — an absent trust is not a zero
	// trust, and the map must not tint someone it merely knows
	// nothing about.
	Trust      float64 `json:"trust"`
	TrustFound bool    `json:"trustFound"`
	// TrustTags is the per-tag self-vector scores for this person.
	TrustTags map[string]float64 `json:"trustTags"`
	// Agreement is self's own average explicit agreement with their
	// posts. AgreementFound reports whether any compass rating exists.
	// ADR 0009's rule holds: this axis is self's own stated values,
	// never peers', and a display datum only.
	Agreement      float64 `json:"agreement"`
	AgreementFound bool    `json:"agreementFound"`
}

// GraphFollowEdge reports a stored from-follows-to relation. Records
// cover self's direct follows and one hop through their stored lists.
type GraphFollowEdge struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// GraphRelay is one relay node of the network map: a relay some known
// person advertises, with the people who use it and the role each
// gave it. A relay appearing under both inbox and outbox roles (or
// "both") reports Kind "both".
type GraphRelay struct {
	// URL is the normalized relay URL (the NIP-65 tag's form).
	URL string `json:"url"`
	// Kind is "inbox", "outbox", or "both" — the union of the roles
	// the advertising people gave it.
	Kind string `json:"kind"`
	// Users lists the pubkeys advertising it.
	Users []string `json:"users"`
}

// GraphResponse is `rendezvous.graph`'s payload: the whole
// self-perspective network map in one read — the evidenced people,
// their advertised relay edges, and self's own relays. Zero people is
// a valid answer (day-zero), not an error.
type GraphResponse struct {
	// Self is the local node's pubkey ("" in a store-less host).
	Self string `json:"self"`
	// People is every directly or indirectly followed, explicitly rated,
	// or trusted pubkey, sorted by pubkey for deterministic rendering.
	People []GraphPerson `json:"people"`
	// Follows is the stored evidence behind direct and second-hop
	// relationships. It points to actual parents, not every person to self.
	Follows []GraphFollowEdge `json:"follows"`
	// Relays is every relay any person advertises.
	Relays []GraphRelay `json:"relays"`
	// SelfRelays is the local node's own relay rows (the `relays`
	// table: pins with their user classification, plus disabled
	// verdicts — a relay self turned off is still part of self's
	// network, visibly off).
	SelfRelays []GraphSelfRelay `json:"selfRelays"`
}

// GraphSelfRelay is one of self's own relays in the graph read.
type GraphSelfRelay struct {
	URL string `json:"url"`
	// Kind is "inbox", "outbox", or "general" (the relay module's
	// own classification strings).
	Kind string `json:"kind"`
	// Disabled reports the user's off-verdict, when one is recorded.
	Disabled bool `json:"disabled"`
}

// peopleSet derives the map's people set from evidence this node holds:
// direct follows, one further hop through those people's stored follow
// lists, self's explicitly rated authors, and self trust-vector targets.
// Self is excluded. One derivation is shared by the graph read and
// relayList.fetch's empty request so both learn the same people's relay
// lists. Callers with no store get a best-effort subset (direct follows
// from the live view).
func (r *Rendezvous) peopleSet(ctx context.Context) (map[string]struct{}, error) {
	people, _, err := r.peopleSetWithFollows(ctx)
	return people, err
}

func (r *Rendezvous) peopleSetWithFollows(ctx context.Context) (map[string]struct{}, []GraphFollowEdge, error) {
	people := make(map[string]struct{})
	edges := make([]GraphFollowEdge, 0)
	seenEdges := make(map[string]struct{})
	addEdge := func(from, to string) {
		if from == "" || to == "" || from == to {
			return
		}
		key := from + "\x00" + to
		if _, present := seenEdges[key]; present {
			return
		}
		seenEdges[key] = struct{}{}
		edges = append(edges, GraphFollowEdge{From: from, To: to})
	}

	var direct []string
	if r.followRepo != nil {
		if follows, err := r.followRepo.List(ctx, r.self); err == nil {
			direct = follows
		} else if r.follows != nil {
			// Best-effort fallback (the fetch path's tolerance): the
			// store read failed, the live view still knows the follows.
			direct = r.follows.Following(r.self)
		} else {
			return nil, nil, fmt.Errorf("rendezvous: list follows: %w", err)
		}
	} else if r.follows != nil {
		direct = r.follows.Following(r.self)
	}
	for _, pk := range direct {
		people[pk] = struct{}{}
		addEdge(r.self, pk)
	}
	if r.followRepo != nil {
		for _, pk := range direct {
			secondHop, err := r.followRepo.List(ctx, pk)
			if err != nil {
				continue // one unavailable list must not hide every other person
			}
			for _, second := range secondHop {
				people[second] = struct{}{}
				if second != r.self {
					addEdge(pk, second)
				}
			}
		}
	}
	if r.ratings != nil {
		agreement, err := r.ratings.AvgAgreementByAuthor(ctx, r.self)
		if err != nil {
			return nil, nil, fmt.Errorf("rendezvous: load rated authors: %w", err)
		}
		for pk := range agreement {
			people[pk] = struct{}{}
		}
	}
	if r.wotStore != nil {
		vec, err := r.wotStore.LoadSelfVector(ctx)
		if err != nil {
			return nil, nil, fmt.Errorf("rendezvous: load trust vector: %w", err)
		}
		for _, targets := range vec {
			for target := range targets {
				people[target] = struct{}{}
			}
		}
	}
	delete(people, r.self)
	scopedEdges := edges[:0]
	for _, edge := range edges {
		_, fromPresent := people[edge.From]
		_, toPresent := people[edge.To]
		if (fromPresent || edge.From == r.self) && toPresent {
			scopedEdges = append(scopedEdges, edge)
		}
	}
	return people, scopedEdges, nil
}

// handleGraph is the network map's one read. Every input is derived
// from storage this node actually holds — follows, the WoT self
// vector, self's own ratings, ingested NIP-65 lists, node names —
// so the map can never fabricate a person, a trust, or a relay the
// way the old pre-v3 graph screen's hard-coded nodes did.
func (r *Rendezvous) handleGraph(ctx context.Context) (GraphResponse, error) {
	resp := GraphResponse{
		Self:       r.self,
		People:     []GraphPerson{},
		Relays:     []GraphRelay{},
		SelfRelays: []GraphSelfRelay{},
	}
	if r.followRepo == nil || r.nodeRelays == nil {
		return GraphResponse{}, fmt.Errorf("rendezvous: graph read needs a store (follows, trust, ratings, relay lists)")
	}

	people, follows, err := r.graphPeople(ctx)
	if err != nil {
		return GraphResponse{}, err
	}
	resp.People = people
	resp.Follows = follows

	relays, err := r.graphRelayEdges(ctx)
	if err != nil {
		return GraphResponse{}, err
	}
	resp.Relays = relays

	resp.SelfRelays = r.graphSelfRelays(ctx)

	return resp, nil
}

// graphPeople builds handleGraph's People list from the shared evidence
// set (direct and second-hop follows, rated authors, and trust targets),
// joined against follow/follower/agreement/name state. Split out from
// handleGraph (code-quality review 2026-11-04) since it reads and writes
// nothing the Relays/SelfRelays sections below touch.
//
// The self vector also carries trust about tags and posts, not just
// people; the people half is every target under a tag the engine
// classifies as a person score. The empty tag ("") is overall person
// trust by the moderation module's convention; a nonempty tag's target is
// a person only when it is not a known tag-shaped value. Rather than
// re-derive that classification here, every self-vector target is
// included — a trust value about a post is still a trust value this node
// holds, and the map's people are filtered by the name join anyway (only
// targets with a stored node row, or a follow, render a person node; the
// rest are recorded open questions in the ticket).
func (r *Rendezvous) graphPeople(ctx context.Context) ([]GraphPerson, []GraphFollowEdge, error) {
	peopleSet, follows, err := r.peopleSetWithFollows(ctx)
	if err != nil {
		return nil, nil, err
	}
	followedSet := make(map[string]struct{})
	if follows, err := r.followRepo.List(ctx, r.self); err == nil {
		for _, pk := range follows {
			followedSet[pk] = struct{}{}
		}
	}
	// The raw self vector for the per-person trust axes (peopleSet
	// above consumed its targets; the values themselves are read
	// here — the map shows what THIS node stated, not the blended
	// engine scores).
	selfVector, err := r.wotStore.LoadSelfVector(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("rendezvous: load trust vector: %w", err)
	}
	followers := make(map[string]struct{})
	if known, err := r.followRepo.KnownFollowers(ctx); err == nil {
		for _, pk := range known {
			followers[pk] = struct{}{}
		}
	}

	// Trust per person: the raw self vector's per-tag values (the
	// materialized engine scores add peers' propagated opinions; the
	// map shows what THIS node itself stated — the honest floor,
	// matching the user's "some trust value [we] have about" them).
	// The overall axis reads the empty tag; per-tag axes are every
	// other tag's value for that person.
	// Agreement per person: self's own explicit compass averages.
	agreement, err := r.ratings.AvgAgreementByAuthor(ctx, r.self)
	if err != nil {
		return nil, nil, fmt.Errorf("rendezvous: load own agreements: %w", err)
	}

	// Names: one nodes-list read, the ListRatingsByRater precedent
	// (the join lives in the query so the UI doesn't do N+1
	// profile.get calls). Only stored nodes carry names; the rest
	// render the pubkey fallback client-side.
	names := make(map[string]string)
	if r.nodeRepo != nil {
		if nodes, err := r.nodeRepo.List(ctx); err == nil {
			for _, n := range nodes {
				if n.Name != "" {
					names[n.Pubkey] = n.Name
				}
			}
		}
	}

	people := make([]GraphPerson, 0, len(peopleSet))
	for pk := range peopleSet {
		_, isFollowed := followedSet[pk]
		person := GraphPerson{
			Pubkey:    pk,
			Followed:  isFollowed,
			TrustTags: map[string]float64{},
		}
		if _, ok := followers[pk]; ok {
			person.Follower = true
		}
		if avg, ok := agreement[pk]; ok {
			person.Agreement = avg
			person.AgreementFound = true
		}
		if name, ok := names[pk]; ok {
			person.Name = name
		}
		for tag, targets := range selfVector {
			if ev, ok := targets[pk]; ok {
				if tag == "" {
					person.Trust = ev.P()
					person.TrustFound = true
				} else {
					person.TrustTags[tag] = ev.P()
				}
			}
		}
		people = append(people, person)
	}
	sort.Slice(people, func(i, j int) bool {
		return people[i].Pubkey < people[j].Pubkey
	})
	sort.Slice(follows, func(i, j int) bool {
		if follows[i].From == follows[j].From {
			return follows[i].To < follows[j].To
		}
		return follows[i].From < follows[j].From
	})
	return people, follows, nil
}

// graphRelayEdges builds handleGraph's Relays list from the persisted
// advertised lists, grouped by relay.
func (r *Rendezvous) graphRelayEdges(ctx context.Context) ([]GraphRelay, error) {
	allRows, err := r.nodeRelays.ListAll(ctx)
	if err != nil {
		return nil, fmt.Errorf("rendezvous: load relay lists: %w", err)
	}
	relayUsers := make(map[string][]string)
	relayKind := make(map[string]map[string]struct{})
	for _, row := range allRows {
		relayUsers[row.Relay.RelayID] = append(relayUsers[row.Relay.RelayID], row.Pubkey)
		kinds := relayKind[row.Relay.RelayID]
		if kinds == nil {
			kinds = make(map[string]struct{})
			relayKind[row.Relay.RelayID] = kinds
		}
		kinds[string(row.Relay.Role)] = struct{}{}
	}
	relayIDs := make([]string, 0, len(relayUsers))
	for id := range relayUsers {
		relayIDs = append(relayIDs, id)
	}
	sort.Strings(relayIDs)
	relays := make([]GraphRelay, 0, len(relayIDs))
	for _, id := range relayIDs {
		kind := "inbox"
		if _, hasOutbox := relayKind[id]["outbox"]; hasOutbox {
			if _, hasInbox := relayKind[id]["inbox"]; hasInbox {
				kind = "both"
			} else {
				kind = "outbox"
			}
		}
		users := relayUsers[id]
		sort.Strings(users)
		relays = append(relays, GraphRelay{URL: id, Kind: kind, Users: users})
	}
	return relays, nil
}

// graphSelfRelays builds handleGraph's SelfRelays list: the stored rows
// (pins with classification, plus user-disabled verdicts — visible,
// honestly off). A read failure degrades to an empty list, the relay
// module's own connected-half degradation shape — so this returns no
// error, matching handleGraph's prior behavior exactly.
func (r *Rendezvous) graphSelfRelays(ctx context.Context) []GraphSelfRelay {
	selfRelays := []GraphSelfRelay{}
	if r.relayRepo == nil {
		return selfRelays
	}
	rows, err := r.relayRepo.ListAll(ctx)
	if err != nil {
		return selfRelays
	}
	for _, row := range rows {
		kind := "general"
		switch row.RelayType {
		case network.RelayInbox:
			kind = "inbox"
		case network.RelayOutbox:
			kind = "outbox"
		}
		selfRelays = append(selfRelays, GraphSelfRelay{
			URL:      row.URL,
			Kind:     kind,
			Disabled: row.UserDisabled,
		})
	}
	return selfRelays
}

// MediaCandidatePeers names the peers this node may ask for a WebRTC
// blob. The primary set is capability-holding peers in the immediate
// follow graph; the fallback is every capability-holding peer this node
// has observed. The capability document, not a transport address, is the
// gating fact — a browser peer is a valid media peer with no multiaddr
// at all. The old friend-address-only view dropped exactly those peers
// and made media that one Hyfae peer had already fetched unavailable to
// another, including two clients on the same host.
//
// The wider fallback is still p-tagged and bounded: relays learn only
// "this node might fetch blob X from these ≤16 peers", never a global
// broadcast.
func (r *Rendezvous) MediaCandidatePeers(ctx context.Context, self string, limit int) []string {
	if r.view == nil || self == "" || limit <= 0 {
		return nil
	}
	seen := map[string]struct{}{}
	add := func(peers []string) {
		for _, pk := range peers {
			if pk == "" || pk == self {
				continue
			}
			if !r.view.PeerHasCapability(pk, network.CapWebRTCMedia) {
				continue
			}
			seen[pk] = struct{}{}
		}
	}
	if r.follows != nil {
		add(r.follows.Following(self))
		add(r.follows.Followers(self))
	}
	if r.followRepo != nil {
		if followed, err := r.followRepo.List(ctx, self); err == nil {
			add(followed)
		}
	}
	// Same-relay capability discovery: the graph-shaped list can miss a
	// peer that is live and able to serve but not (yet) followed.
	add(r.view.PeerPubkeysWithCapability(network.CapWebRTCMedia))
	out := make([]string, 0, len(seen))
	for pk := range seen {
		out = append(out, pk)
	}
	sort.Strings(out)
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}
