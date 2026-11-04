package main

// netstate_host.go — the read side of the coordination snapshot
// (relays-as-trackers ticket 08): `net.state`, answered from the one
// NetState this init cycle built.
//
// The ticket named this read `hy_net_state()`. That is not how this ABI
// works: the C surface is a fixed seven symbols (main.go:24-83) and every
// read rides the `hy_send_json` module/operation envelope — adding an export
// per read would mean re-shipping the Dart FFI bindings for each new panel.
// So the read is an operation, which is what the diagnostics screen calls
// anyway, and the deviation is recorded on the ticket.
//
// Registered as its own host module in the suggesthost/relayhost idiom
// because the snapshot spans three modules (rendezvous, the relay module, and
// the network layer's fulfiller/backfill, which are not modules at all): no
// existing module may claim the others' figures, and the spec's Code-shape
// rule says this counting lives in one place.
//
// On demand only. There is deliberately no ticker here and no re-emission on
// change: a periodic dump of the same struct is log spam in a simulation and
// flake bait in a test, and the screen polls when it is open.

import (
	"context"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

// netStateHost is the module carrying the net.state op.
type netStateHost struct{}

func (netStateHost) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "net", New: func() module.Module { return netStateHost{} }}
}

func (netStateHost) Operations() []module.Operation {
	return []module.Operation{
		module.Op("state", handleNetState),
		module.Op("peers", handlePeerBook),
		module.Op("cancelRequest", handleCancelRequest),
	}
}

// cancelRequestArgs names one outstanding on-demand request from
// PendingReadout's OnDemandIDs/OnDemandProfiles/OnDemandReplies — the
// standing-requests screen's "stop waiting on this" action (relays-as-
// trackers ticket 14). Kind picks which of Backfill's three pending maps ID
// is looked up in; an unrecognized Kind is a no-op, the same as an ID that
// was never pending (CancelOnDemand* already answers both cases alike).
type cancelRequestArgs struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
}

// handleCancelRequest answers an empty ack rather than an error for every
// outcome (unknown kind, nonexistent id, no backfill running at all) — same
// posture as handleNetState's "a node booted without the network layer
// answers the empty snapshot, not an error" rule just above: cancelling
// something that is not there is not a failure, it is already true.
func handleCancelRequest(_ context.Context, req cancelRequestArgs) (struct{}, error) {
	if netBackfill == nil {
		return struct{}{}, nil
	}
	switch req.Kind {
	case "id":
		netBackfill.CancelOnDemandID(req.ID)
	case "profile":
		netBackfill.CancelOnDemandProfile(req.ID)
	case "replies":
		netBackfill.CancelOnDemandReplies(req.ID)
	}
	return struct{}{}, nil
}

// handleNetState answers with the live snapshot. A node booted without the
// network layer (a build where the publisher never ran) answers the empty
// snapshot rather than an error: the screen renders an empty panel, which is
// a true statement, instead of an error banner over a working app.
func handleNetState(ctx context.Context, _ struct{}) (network.CoordSnapshot, error) {
	return netState.Snapshot(ctx), nil
}

// peerBookRow is the wire shape of one announced address. The words are set
// here rather than inherited from network.PeerAddr, whose fields carry no
// json tags (Go names would leak across the ABI) and whose Transport is an
// int — the payload words are the transport's own String, which is the same
// vocabulary the wire kinds use.
type peerBookRow struct {
	Peer      string `json:"peer"`
	Transport string `json:"transport"`
	Addr      string `json:"addr"`
}

type peerBookAnswer struct {
	Peers []peerBookRow `json:"peers"`
}

// handlePeerBook answers the peer plane's address book (relays-as-trackers
// tickets 04d/10) as this node's dialer would read it — AnnouncedPeers over
// this init cycle's view, via NetState.PeerBook, so the author-row mark and
// the node-status panel cannot say anything a fetch would not actually act
// on. Self is excluded by that read's own rule: the question here is "who
// could I ask", and a list that includes the asker answers a different one.
//
// The empty case is the true case, same rule as handleNetState: a node with
// the peer plane off — or with no announcement still inside the freshness
// floor — answers an empty list, not an error, and the key is present
// either way so a client never rereads an ack-as-no-data as loading.
func handlePeerBook(_ context.Context, _ struct{}) (peerBookAnswer, error) {
	rows := []peerBookRow{}
	for _, a := range netState.PeerBook(network.PeerID(selfPubkey)) {
		rows = append(rows, peerBookRow{
			Peer:      string(a.Peer),
			Transport: a.Transport.String(),
			Addr:      a.Addr,
		})
	}
	return peerBookAnswer{Peers: rows}, nil
}

// storeIndexReader is the durability half of the Indexing panel: what the
// store, rather than the live view, knows. It exists here rather than in
// pkg/v3/network because that package sits below the store in every
// production build, and a diagnostics read is no reason to invert that.
type storeIndexReader struct {
	store repository.Store
}

// ReadIndexing counts the NIP-65 directory. One read of every row, which is
// acceptable because the op is on-demand (see the header): a screen that is
// open polls, a simulation exports per turn, and nothing ticks.
//
// Two fields the ticket asked for stay unanswered, each for the same reason —
// the read does not exist yet and an invented number is worse than an absent
// one:
//
//   - NewestListAgeSeconds stays -1 (unknown). The newest edition's stamp
//     lives in node_relay_list_versions, which NodeRelayListRepository does
//     not expose; answering it needs a query, and a query in the generated
//     layer is its own change.
//   - HeldAuthors stays 0. The ticket's definition is "authors with ≥1 held
//     item" (SeenOn coverage), which is a distinct-author count over the note
//     table — also not a read today.
//
// Both are recorded on the ticket as follow-ups rather than approximated from
// the live view, which knows only about relays we are currently touching.
func (r storeIndexReader) ReadIndexing(ctx context.Context, now time.Time) (network.IndexingPanel, error) {
	rows, err := r.store.NodeRelayLists().ListAll(ctx)
	if err != nil {
		return network.IndexingPanel{}, err
	}
	holders := make(map[string]struct{}, len(rows))
	for _, row := range rows {
		holders[row.Pubkey] = struct{}{}
	}
	return network.IndexingPanel{
		NodeRelayRows:        len(rows),
		NodeRelayHolders:     len(holders),
		NewestListAgeSeconds: -1,
	}, nil
}
