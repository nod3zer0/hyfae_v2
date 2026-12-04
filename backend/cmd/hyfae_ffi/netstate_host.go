package main

// netstate_host.go — the read side of the coordination snapshot
// (relays-as-trackers ticket 08): `net.state`, answered from the one
// NetState this init cycle built.
//
// The ticket named this read `hy_net_state()`. That is not how this ABI
// works: the C surface is the nine hy_* exports main.go declares and every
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
	"errors"
	"fmt"
	"time"

	v3engine "nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network/resourcepolicy"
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
		module.Op("cancelRequest", handleCancelRequest),
		module.Op("surfaceStand", handleSurfaceStand),
		module.Op("surfaceDrop", handleSurfaceDrop),
		// Focus mode's registry introspection (the focus-mode spec's
		// settled design): the ONE source of truth for "what is
		// standing" — the frontend consults this once at boot to hide
		// disabled modules' entry points; a config passthrough would be
		// a second copy of the same fact that can drift.
		module.Op("modules", handleModuleList),
		// The resource policy's read/write (the data-saver spec): the
		// settings screen's get/set, and the host's condition push —
		// metered/charging/battery observations arrive from the device,
		// never guessed by the engine.
		module.Op("dataSaver.get", dataSaverGet),
		module.Op("dataSaver.set", dataSaverSet),
		module.Op("hostState", resourceHostState),
	}
}

// resourceHostStateRequest is net.hostState's payload: the device
// observation the frontend pushes on change and on resume. Unknown
// readings stay their zero values and fall open.
type resourceHostStateRequest struct {
	resourcepolicy.Condition
}

// resourceHostState applies the device observation and answers the
// resulting posture — the pusher learns whether its condition changed
// anything.
func resourceHostState(_ context.Context, req resourceHostStateRequest) (resourcepolicy.Posture, error) {
	return resourceConditionPush(req.Condition), nil
}

// moduleListRef is the engine the net host's modules op reads — set by
// InitEngine the moment the engine is built (before any op can be
// reached), nil only in a store-less test shape that answers empty.
var moduleListRef *v3engine.Engine

// handleModuleList answers the engine's standing module IDs — a
// disabled module (focus mode's disabledModules gate) is absent from
// the engine, so it is absent from this answer by construction.
func handleModuleList(_ context.Context, _ struct{}) ([]string, error) {
	if moduleListRef == nil {
		return []string{}, nil
	}
	return moduleListRef.ModuleIDs(), nil
}

// cancelRequestArgs names one outstanding on-demand request from
// PendingReadout's OnDemandIDs/OnDemandProfiles/OnDemandReplies — the
// standing-requests screen's "stop waiting on this" action (relays-as-
// trackers ticket 14). Kind picks which of Backfill's pending maps ID
// is looked up in; an unrecognized Kind is a no-op, the same as an ID that
// was never pending (CancelOnDemand* already answers both cases alike).
//
// Kind "search" (the standing-queries ticket) names a live user-initiated
// search want instead: ID is the want handle and Query is the query text
// the readout row the frontend holds carries. The query rides along so a
// stale screen cannot retract a different want that came to sit at the
// same handle — RetractSearchWant cancels only when both match; Query is
// empty for every other kind.
type cancelRequestArgs struct {
	Kind  string `json:"kind"`
	ID    string `json:"id"`
	Query string `json:"query,omitempty"`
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
	case "search":
		netBackfill.RetractSearchWant(req.ID, req.Query)
	}
	return struct{}{}, nil
}

// surfaceStandRequest names one surface-scoped leg: a screen the reader
// is looking at and the realtime REQ that should live exactly as long as
// that screen does. Kinds are the wire kinds to ask for; Tags are the
// topic tags (the planner routes them by tag activity); Authors are the
// profile surfaces (the planner routes them by the authors' outboxes);
// Refs are the referenced note ids the leg asks ABOUT (the planner routes
// them to the thread-home relays via the note's own provenance). The id
// is the screen's token: a re-stand with the same id replaces the leg,
// the drop tears it down.
type surfaceStandRequest struct {
	ID       string   `json:"id"`
	Kinds    []int    `json:"kinds"`
	Tags     []string `json:"tags,omitempty"`
	Authors  []string `json:"authors,omitempty"`
	Refs     []string `json:"refs,omitempty"`
	SinceSec int64    `json:"sinceSec,omitempty"`
}

// handleSurfaceStand stands one surface leg. The relay hints for the
// refs resolve here - the pump owns the store, and a referenced note's
// provenance is the note_origins rows the pump's own deliveries wrote.
func handleSurfaceStand(_ context.Context, req surfaceStandRequest) (network.SurfaceStandResult, error) {
	var result network.SurfaceStandResult
	if netSurface == nil {
		return result, fmt.Errorf("surface %s: network surface manager unavailable", req.ID)
	}
	filter := network.Filter{Kinds: req.Kinds, Tags: req.Tags, Authors: req.Authors}
	if len(req.Refs) > 0 {
		filter.TagValues = map[string][]string{"e": append([]string{}, req.Refs...)}
		for _, ref := range req.Refs {
			if netSurfaceOriginsFor == nil {
				continue
			}
			origins, err := netSurfaceOriginsFor(ref)
			if err != nil {
				result.SourceErrors = append(result.SourceErrors, fmt.Sprintf("%s: %v", ref, err))
				continue
			}
			filter.RelayHints = append(filter.RelayHints, origins...)
		}
	}
	if req.SinceSec > 0 {
		filter.Since = time.Now().Add(-time.Duration(req.SinceSec) * time.Second)
	}
	var deliver func(network.Note)
	if netSurfaceDeliverFor != nil {
		deliver = netSurfaceDeliverFor(req.ID)
	}
	if deliver == nil {
		return result, fmt.Errorf("surface %s: shared ingestion unavailable", req.ID)
	}
	sub, err := netSurface.Stand(req.ID, filter, deliver)
	if err != nil {
		var standErr *network.RelaySubscribeError
		if errors.As(err, &standErr) {
			result.Attempted = standErr.Attempted
			result.Failed = standErr.Failed
		}
		return result, err
	}
	result.Accepted = append(result.Accepted, sub.Relays...)
	result.Attempted = append(result.Attempted, sub.Attempted...)
	result.Failed = append(result.Failed, sub.Failed...)
	result.Fallback = sub.Fallback
	return result, nil
}

// handleSurfaceDrop tears one surface leg down by its screen token.
func handleSurfaceDrop(_ context.Context, req cancelRequestArgs) (struct{}, error) {
	if netSurface != nil {
		netSurface.Drop(req.ID)
	}
	return struct{}{}, nil
}

var netSurfaceRelayListUnregister func()

// watchSurfaceRelayLists is the composition-root observer for late source
// discovery. It shares the surface's delivery path and current read planner,
// and removes itself before the surface manager is torn down.
func watchSurfaceRelayLists(conn *network.ConnectionManager) func() {
	if conn == nil || netView == nil {
		return func() {}
	}
	return netView.OnRelayListChanged(func(author string) {
		manager, deliver := netSurface, netSurfaceDeliverFor
		if manager == nil || deliver == nil {
			return
		}
		manager.ReplanAuthors(author, deliver, conn.StandRelays)
	})
}

// handleNetState answers with the live snapshot. A node booted without the
// network layer (a build where the publisher never ran) answers the empty
// snapshot rather than an error: the screen renders an empty panel, which is
// a true statement, instead of an error banner over a working app.
func handleNetState(ctx context.Context, _ struct{}) (network.CoordSnapshot, error) {
	return netState.Snapshot(ctx), nil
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
