package relay

import (
	"context"
	"sort"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// Network map readout (network-pooling ticket 05): one read-only op
// aggregating everything the map surface needs — known relays with health,
// facts, and peer verdicts; the tag atlas with its observed-vs-adopted
// distinction; own node state. No emissions, no writes; the honesty rule
// for the surface that renders it: this is what THIS node knows, never a
// global claim.

// MapRelay is one relay as the map renders it.
type MapRelay struct {
	ID        string   `json:"id"`
	Addresses []string `json:"addresses,omitempty"`
	Type      string   `json:"type,omitempty"`
	Connected bool     `json:"connected"`
	Pinned    bool     `json:"pinned"`
	// Health from the view's own probes and dials.
	Alive      bool `json:"alive"`
	LatencyMS  int  `json:"latencyMs"`
	SubCount   int  `json:"subCount"`
	Congested  bool `json:"congested"`
	WipedForMe bool `json:"wipedForMe"`
	// UserDisabled marks a relay the reader switched off themselves: it
	// still lists and still shows here, flagged, so the verdict stays
	// visible and reversible (the list op's own rule).
	UserDisabled bool `json:"userDisabled"`
	// Facts holds the relay's NIP-11 document when fetched; nil never means
	// "no limits" — it means "not fetched".
	Facts *network.RelayFacts `json:"facts,omitempty"`
	// MonitorTopics is the monitor-consensus topic list (NIP-66 t tags).
	MonitorTopics []string `json:"monitorTopics,omitempty"`
	// PeerVerdicts is reporter → verdict: the evidence behind any demotion,
	// never just the demotion itself.
	PeerVerdicts map[string]string `json:"peerVerdicts,omitempty"`
	// Pressure is the relay's AIMD request-allowance state: the detail
	// page shows whether this node is pacing itself against this relay.
	Pressure *network.RelayPressure `json:"pressure,omitempty"`
	// LastErr is the view's "why is this relay not working" answer, kept
	// exactly as the engine produced it.
	LastErr string `json:"lastErr,omitempty"`
	// LastSeen/LastAlive are unix seconds: the last dial attempt and the
	// last successful one (0 = never dialled / never succeeded).
	LastSeen  int64 `json:"lastSeen,omitempty"`
	LastAlive int64 `json:"lastAlive,omitempty"`
}

// MapTagSource is one relay behind one tag, with the distinction the map
// must render honestly: observed means this node watched traffic; adopted
// means a peer signal or monitor report brought it in.
type MapTagSource struct {
	Relay      string  `json:"relay"`
	Kind       string  `json:"kind"`                 // "observed" | "adopted"
	Score      float64 `json:"score"`                // decayed observation count; 0 for adopted
	AdoptedVia string  `json:"adoptedVia,omitempty"` // signaler or monitor pubkey
}

// MapTag is the atlas's one tag row.
type MapTag struct {
	Tag     string         `json:"tag"`
	Sources []MapTagSource `json:"sources"`
}

// MapSelf is the node's own footprint on the map.
type MapSelf struct {
	Pubkey         string   `json:"pubkey"`
	PublishTargets []string `json:"publishTargets"`
	Pins           []string `json:"pins"`
}

// MapPeer is one pubkey with a published capabilities document — the
// map surface's people axis (network-pooling ticket 10): the peers a
// planner can branch on, with the protocol set they published.
type MapPeer struct {
	Pubkey    string   `json:"pubkey"`
	Protocols []string `json:"protocols"`
}

// MapResponse is the whole readout.
type MapResponse struct {
	Self   MapSelf    `json:"self"`
	Relays []MapRelay `json:"relays"`
	Tags   []MapTag   `json:"tags"`
	Peers  []MapPeer  `json:"peers"`
}

// handleMap builds the readout from the view and connection manager:
// deterministic ordering everywhere (IDs, then tags), zero emissions,
// zero writes.
func (r *Relay) handleMap(_ context.Context, _ struct{}) (MapResponse, error) {
	out := MapResponse{
		Self: MapSelf{
			Pubkey:         r.self,
			PublishTargets: r.view.PublishTargetRelays(),
			Pins:           relayIDs(r.view.PinnedRelays()),
		},
		Relays: []MapRelay{},
		Tags:   []MapTag{},
		Peers:  []MapPeer{},
	}

	connected := make(map[string]bool)
	for _, id := range r.conn.ConnectedRelayIDs() {
		connected[id] = true
	}

	// The ID universe is the union of every surface that can name a relay:
	// the registry (lists, pins, dials), the tag atlas (bare IDs observed
	// through traffic), the verdict store, and the facts store. A relay the
	// node only ever saw traffic on is as much of the map as one it dialed.
	ids := map[string]struct{}{}
	for _, id := range r.view.KnownRelayIDs() {
		ids[id] = struct{}{}
	}
	for id := range r.view.RelayVerdictsSnapshot() {
		ids[id] = struct{}{}
	}
	for id := range r.view.RelayFactsSnapshot() {
		ids[id] = struct{}{}
	}
	// Monitor-known relays (NIP-66 30166 facts) — a relay the node knows
	// only through a monitor's report is as much of the map as one it
	// dialed; without this the day-zero map hides the wider landscape the
	// monitors publish.
	for _, id := range r.view.MonitorFactRelayIDs() {
		ids[id] = struct{}{}
	}
	for _, tag := range r.view.TagActivityTags() {
		for _, relay := range r.view.RelaysByTagActivity(tag, 0) {
			ids[relay.ID] = struct{}{}
		}
	}
	sortedIDs := make([]string, 0, len(ids))
	for id := range ids {
		sortedIDs = append(sortedIDs, id)
	}
	sort.Strings(sortedIDs)

	for _, id := range sortedIDs {
		relay, ok := r.view.RelayByID(id)
		if !ok {
			// A relay named only by traffic or a peer carries no registry
			// entry — render it as a bare node, not as nothing.
			relay = network.Relay{ID: id}
		}
		row := MapRelay{
			ID:        id,
			Connected: connected[id],
		}
		switch relay.Type {
		case network.RelayInbox:
			row.Type = "inbox"
		case network.RelayOutbox:
			row.Type = "outbox"
		case network.RelayTemp:
			row.Type = "temp"
		}
		for _, addr := range relay.Addresses {
			row.Addresses = append(row.Addresses, addr.Addr)
		}
		for _, pin := range r.view.PinnedRelays() {
			if pin.ID == id {
				row.Pinned = true
			}
		}
		row.UserDisabled = r.view.IsUserDisabled(id)
		h := r.view.Health(id)
		row.Alive, row.LatencyMS, row.SubCount = h.Alive, h.LatencyMS, h.SubCount
		row.Congested, row.WipedForMe = h.Congested, h.WipedForMe
		if facts, ok := r.view.RelayFact(id); ok {
			row.Facts = &facts
		}
		if consensus, ok := r.view.MonitorConsensus(id); ok {
			topics := append([]string(nil), consensus.Topics...)
			sort.Strings(topics)
			row.MonitorTopics = topics
		}
		if verdicts := r.view.RelayVerdictsSnapshot()[id]; len(verdicts) > 0 {
			row.PeerVerdicts = map[string]string{}
			for reporter, verdict := range verdicts {
				row.PeerVerdicts[reporter] = verdict.Verdict
			}
		}
		if r.conn != nil {
			p := r.conn.RelayPressureSnapshot(id)
			row.Pressure = &p
		}
		// RelayHealth already carries the liveness timestamps and the last
		// error - the map row lifts them verbatim for the detail page.
		row.LastSeen = h.LastSeen.Unix()
		if !h.LastAlive.IsZero() {
			row.LastAlive = h.LastAlive.Unix()
		}
		row.LastErr = h.LastErr
		out.Relays = append(out.Relays, row)
	}

	// The tag atlas: observed rows from decayed scores, adopted rows from
	// the discovered surface, one source per relay with observed winning
	// (a relay we watch outranks one we were told about — the layering
	// contract rendered, not just enforced).
	for _, tag := range r.view.TagActivityTags() {
		row := MapTag{Tag: tag, Sources: []MapTagSource{}}
		seen := map[string]struct{}{}
		for _, relay := range r.view.RelaysByTagActivity(tag, 0) {
			row.Sources = append(row.Sources, MapTagSource{
				Relay: relay.ID,
				Kind:  "observed",
			})
			seen[relay.ID] = struct{}{}
		}
		for _, relay := range r.view.DiscoveredRelaysByTag(tag, 0) {
			if _, ok := seen[relay.ID]; ok {
				continue
			}
			row.Sources = append(row.Sources, MapTagSource{
				Relay: relay.ID,
				Kind:  "adopted",
			})
		}
		if len(row.Sources) > 0 {
			out.Tags = append(out.Tags, row)
		}
	}
	// The peers axis: every pubkey with a published capabilities
	// document, protocol names sorted for determinism.
	for pubkey, protocols := range r.view.PeerCapabilitiesSnapshot() {
		out.Peers = append(out.Peers, MapPeer{
			Pubkey:    pubkey,
			Protocols: network.SortedProtocolNames(protocols),
		})
	}
	sort.Slice(out.Peers, func(i, j int) bool { return out.Peers[i].Pubkey < out.Peers[j].Pubkey })
	return out, nil
}

func relayIDs(relays []network.Relay) []string {
	out := make([]string, 0, len(relays))
	for _, r := range relays {
		out = append(out, r.ID)
	}
	return out
}
