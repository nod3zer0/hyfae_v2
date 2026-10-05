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
	"math"
	"sort"
	"time"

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
}

// Rendezvous is the v3 module.
type Rendezvous struct {
	view     *network.NetworkView
	follows  *social.FollowGraph
	queue    *network.DeliveryQueue
	wotStore repository.WoTRepository
	ledger   repository.ContributionRepository
	self     string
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
)

// Provision pulls the composition-root handles from the sibling host
// module. A nil FollowGraph is accepted: ticket 25 (follow module) will
// build the live graph; until then coverage honestly reports zero rather
// than failing an engine that legitimately has no follow data yet.
func (r *Rendezvous) Provision(ctx module.Context) error {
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
	if r.view == nil || r.queue == nil {
		return fmt.Errorf("rendezvous: host has no NetworkView/DeliveryQueue")
	}
	// The contribution ledger's read side (ticket 05): the store-backed
	// half, optional so a host running rendezvous without the repository
	// (none today — the FFI root always configures Store) keeps coverage
	// and broadcast working while contribution reporting honestly errors.
	if ctx.Store != nil {
		r.wotStore = ctx.Store.WoT()
		r.ledger = ctx.Store.Contributions()
	}
	if ctx.Identity != nil {
		r.self = ctx.Identity.Pubkey()
	}
	return nil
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
	Peer    string  `json:"peer"`
	Served  int     `json:"served"`
	Score   float64 `json:"score"`
	LastAt  int64   `json:"lastAt"`
}

// ContributionResponse is `rendezvous.contribution`'s payload: the visible
// contribution summary the ticket's answer 5 decided on — the honest
// inputs (you served X, top serving peers), not just a rank consumed
// elsewhere. The own row is the self summary; Peers is sorted by decayed
// score, best first.
type ContributionResponse struct {
	Self   ContributionPeer   `json:"self"`
	Peers  []ContributionPeer `json:"peers"`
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
			if err := r.wotStore.SaveSelfRating(ctx, tag, peer, score); err != nil {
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
		// Kinds pins 0 (the profile-metadata kind) so the generic
		// relay leg cannot fan the query into a whole-feed request.
		if req.Query == "" {
			return BroadcastResponse{}, fmt.Errorf("rendezvous: name-search requires a query")
		}
		w = network.WantList{Query: req.Query, Kinds: []int{0}}
		queryID = "name-search:" + req.Query
	default:
		return BroadcastResponse{}, fmt.Errorf("rendezvous: unknown wantlist type %q", req.Type)
	}

	// The handle correlates Have/Fetch responses with this request before a
	// signing layer assigns note ids; it is echoed so a future push path
	// (ticket 32) can key status events on it.
	w.Handle = newHandle()
	note := w.ToNote(social.Contact{Node: social.NewNode(r.self, "")})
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
	}
}
