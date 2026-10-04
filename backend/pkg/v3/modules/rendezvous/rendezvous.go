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
	"fmt"
	"sort"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/relay"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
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
	view    *network.NetworkView
	follows *social.FollowGraph
	queue   *network.DeliveryQueue
	self    string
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

// ─── wantlist.broadcast ───────────────────────────────────────────────────────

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

// Operations exposes the module's two ops through the typed dispatch.
func (r *Rendezvous) Operations() []module.Operation {
	return []module.Operation{
		module.Op("coverage.get", func(_ context.Context, _ struct{}) (CoverageResponse, error) {
			return r.handleCoverage()
		}),
		module.Op("wantlist.broadcast", r.handleBroadcast),
	}
}
