package main

// wire_coordination.go — the composition-root adapters for the
// relays-as-trackers coordination work (spec "Code shape" section: the
// network and module packages keep their seams small and host-agnostic,
// and the wiring that joins them to this binary lives here, beside
// wire_swarm.go and wire_webrtc.go, rather than in engine.go's body).
//
// Four adapters so far: making this node's own relay set public, pointing the
// coordination components at one snapshot recorder, installing the
// measured-usefulness ranking over the network view and the ledger, and
// installing the serving gate over the follow graph, that same ranking and the
// trust store. One more arrives with a later ticket — the WebRTC PeerDialer's
// registration — and each gets a named function here for the reason engine.go's
// own sprawl is the cautionary tale: a reviewer of the protocol should be able to
// read the seam, not reconstruct it from a 2,400-line boot path.

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/relay"
	v3rendezvous "nod3zer0/hyfae-v2/backend/pkg/v3/modules/rendezvous"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// wireCoordinationTelemetry points the rendezvous module's coordination
// events at this node's snapshot recorder, and gives the snapshot its
// store-backed half (relays-as-trackers ticket 08).
//
// The recorder is installed rather than constructed here because it is one
// object shared by three owners — the fulfiller and the backfill take it in
// startBackfill, this module takes it here — and two recorders would mean two
// snapshots, which is the drift the single-source rule exists to prevent.
func wireCoordinationTelemetry(rendezvousMod *v3rendezvous.Rendezvous, state *network.NetState, store repository.Store) {
	if state == nil {
		return // a boot that never built the network layer has nothing to report
	}
	rendezvousMod.SetCoordRecorder(state)
	state.SetIndexReader(storeIndexReader{store: store})
}

// wireOwnRelayList connects the one signal the relay module offers for
// "our relay set changed" (OnPinsChanged, fired on a successful add or
// remove) to the rendezvous module's debounced publisher.
//
// The registration belongs to the composition root and not to either
// module because neither may know the other: the relay module owns pins
// and dials, the rendezvous module owns NIP-65, and the module contract
// has them both resolve the host, not each other. The module coalesces
// the burst itself (RelayListPublishDebounce) and re-reads the set on its
// own cadence for the two changes this signal cannot report — a
// relay.set_type role flip, which never fires it, and a relay.add whose
// dial failed, which returns before the fire (relay.go:586 vs :594) — so
// this adapter is deliberately a bare listener registration with no logic
// of its own.
//
// It returns the unregister func rather than dropping it: a caller that
// later wants the pin hook torn down with the rest of an Init cycle has it
// in hand. Today's only caller lets the listener live for the process,
// which is what the pump's own pin hook does.
func wireOwnRelayList(relayMod *relay.Relay, rendezvousMod *v3rendezvous.Rendezvous) func() {
	return relayMod.OnPinsChanged(rendezvousMod.RelayListChanged)
}

// wireUsefulness installs this node's measured-usefulness ranking: which relays
// and which peers actually deliver for us, measured from the fetches this node
// ran (relays-as-trackers ticket 03).
//
// Four legs of one measurement, so that no component has its own private
// opinion about who serves us:
//
//   - the backfill writes relay credit — a note it went and dug for, that it did
//     not already hold, credits the relay its own query asked;
//   - the view reads that credit as the tie-break between relays covering the
//     same people. Installed once, here, because Convergence and the rendezvous'
//     read and publish targets all consult the same field;
//   - the snapshot recorder reads the same ranker, so each relay's row in
//     net.state carries the credit the selection was comparing;
//   - the peer ranker is returned for the caller to feed from the contribution
//     ledger's requester hook, and is seeded here from the rows an earlier
//     session wrote.
//
// The peer ranker supplies measured contribution credit to relay serving policy.
// It does not select or dial direct event sessions; that transport is retired
// (ADR 0051).
//
// The relay ranker is returned alongside the peer ranker so the failover
// service's participation term (relays-as-trackers ticket 03) reads the same
// one measurement — the 5% route-rank input is this file's credit, not a
// second opinion about who delivers.
func wireUsefulness(view *network.NetworkView, b *network.Backfill, state *network.NetState, ledger repository.ContributionRepository, follows *social.FollowGraph, self string) (*network.PeerRanker, *network.RelayRanker) {
	if view == nil || b == nil {
		return nil, nil // a boot that never built the network layer has nothing to rank
	}
	relayRank := network.NewRelayRanker()
	b.SetRelayRanker(relayRank)
	view.SetRelayPreference(relayRank.Preference())
	if state != nil {
		// The same numbers, on the screen: reading the panel and reading the
		// selector's inputs has to be one act.
		state.SetRelayRanker(relayRank)
	}

	peerRank := network.NewPeerRanker(func(p network.PeerID) bool {
		return follows != nil && self != "" && follows.IsFollowing(self, string(p))
	})
	seedPeerRank(ledger, peerRank, self)
	return peerRank, relayRank
}

// seedPeerRank folds this node's own contribution ledger into the peer ranker at
// boot, so a restart does not flatten a ranking the last session earned: the
// ledger is the only durable copy of "this peer answered my fetches".
//
// Two things it does not do. It does not skip old rows — the ranker's own
// horizon (a day, not the ledger's week) ages them out, which is why a month of
// silence reads as no evidence here while the same rows still count as
// reputation on the WoT axis. And it does not record our own serving: the
// responder-side writer files those rows under our own pubkey, and our own
// serving is the one entry in the table that is not evidence about a peer we
// might ask.
//
// A failed read leaves the ranker empty, which is the pre-ticket posture and not
// a fetch-path failure: ranking is the first thing in this boot path that is
// allowed to be missing.
func seedPeerRank(ledger repository.ContributionRepository, rank *network.PeerRanker, self string) {
	if ledger == nil || rank == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	entries, err := ledger.ListContributions(ctx)
	if err != nil {
		log.Printf("Peer-rank seed: %v\n", err)
		return
	}
	for _, e := range entries {
		if e.Peer == "" || e.Peer == self {
			continue
		}
		rank.Seed(network.PeerID(e.Peer), len(servedIDs(e)), time.Unix(e.ServedAt, 0))
	}
}

// servingGateEnabled resolves the trust-gating config's three-state answer: an
// absent section or an absent enabled flag both mean the default — gated. The
// asymmetry is deliberate and copies webrtcTierEnabled's shape: the gate is the
// shipped behaviour, and this field is the escape hatch a tester or a lab run
// reaches for, not an opt-in a fresh node has to find.
func servingGateEnabled(config engineConfigSpec) bool {
	if config.TrustGating == nil || config.TrustGating.Enabled == nil {
		return true
	}
	return *config.TrustGating.Enabled
}

// servingInputs maps this binary's state onto the gate's four questions.
//
// It is a function of its arguments and nothing else — no install, no log line,
// no clock started — because the mapping is where the quiet errors live. A peer
// that follows us and a peer we follow are the same call with two arguments
// swapped, and both earn VerdictTrusted, so a swap changes no emission: the only
// thing it changes is the reason a screen names, which is the whole value of
// having reasons. A mapping that can be called without a Fulfiller is a mapping
// that can be tested on the reason it produces.
//
// The four, in the order the gate weighs them:
//
//   - follows-me and i-follow, both from the live follow graph. Both go through
//     IsFollowing rather than the Followers/Following accessors because those
//     return a fresh slice per call: this runs on an inbound-request path, where
//     copying our whole follower set to answer one question is a cost the
//     requester chooses.
//   - served-us, which is ticket 03's *PeerRanker.Credit — the same tally the
//     peer ranking already ranks fetch candidates by, deliberately not a second
//     opinion about who has helped us.
//   - the WoT projection, behind servingTrust's cache (see that file for why this
//     leg cannot be a plain read).
//
// A missing host facility stays a nil input rather than becoming a closure that
// says "no" or says "unknown": the gate's documented posture for a nil input is
// "this host cannot tell me", which falls through to the next signal, while a
// closure returning zero means "this host looked and found nothing" — a different
// sentence on the Diagnostics panel and, for the WoT leg, a different verdict.
func servingInputs(follows *social.FollowGraph, rank *network.PeerRanker, wotStore wot.WoTStore, self string) (network.ServingInputs, *servingTrust) {
	in := network.ServingInputs{}
	if follows != nil && self != "" {
		in.FollowsMe = func(pk string) bool { return follows.IsFollowing(pk, self) }
		in.IFollow = func(pk string) bool { return follows.IsFollowing(self, pk) }
	}
	if rank != nil {
		in.ServedUs = func(pk string) float64 { return rank.Credit(network.PeerID(pk)) }
	}
	var reader *servingTrust
	if wotStore != nil {
		// A host with no trust storage leaves the input nil rather than installing
		// a reader that always says unknown: "this binary has no trust graph" and
		// "this graph holds nothing on you" are different answers, and the gate
		// reports them under different reasons.
		reader = newServingTrust(wotStore, nil)
		reader.warm()
		in.Trust = reader.Trust
	}
	return in, reader
}

// wireServePolicy installs this node's serving gate: which peers it answers at
// all, and how much of each (relays-as-trackers ticket 05). Nothing in
// pkg/v3/network decides this on its own — the inputs live in the follow graph,
// the contribution ledger and the trust store, none of which the network package
// is allowed to know about — so the mapping is over there and the install is here.
//
// One object goes three places: the gate onto the fulfiller as its policy, the
// gate's own welcome allowance onto the fulfiller as its content meter, and that
// same allowance onto the snapshot recorder. The last hop is why this function
// takes the recorder at all — a gate whose spending no panel can see is a gate
// nobody can explain, and two ledgers of who was given what is the drift this
// whole seam exists to prevent.
//
// It returns the reader for the tests and for nothing else: nothing reads it back
// at runtime. A disabled gate installs nothing at all and returns nil, which is
// the pre-ticket posture — NewFulfiller's nil trust, nil oracle — byte for byte,
// decline string included.
// netServeGate is the trust gate wireServePolicy built for this cycle.
// startWebrtcTier attaches it to the leg AFTER relayleg.Stand: the
// wiring order (startBackfill's wireServePolicy runs before the tier
// stands) made every wiring-time `netWebrtcLeg != nil` attach dead on
// every boot. Declared here (not in wire_webrtc.go) because
// wireServePolicy writes it in every build shape.
var netServeGate *network.TrustGated

func wireServePolicy(ful *network.Fulfiller, state *network.NetState, follows *social.FollowGraph, rank *network.PeerRanker, wotStore wot.WoTStore, self string, config engineConfigSpec) *servingTrust {
	if ful == nil {
		return nil // a boot that never built the fulfiller has nothing to gate
	}
	if !servingGateEnabled(config) {
		// Loud once, because the posture is a network-wide fact about this node
		// and a silent config typo would otherwise read as "the gate does not
		// work" in every log after it.
		log.Printf("Serving gate off: this node answers every peer that asks\n")
		return nil
	}

	in, reader := servingInputs(follows, rank, wotStore, self)
	gate := network.NewTrustGated(in)
	// The fair serving queue (relays-as-trackers ticket 06) wraps the
	// gate: the gate still owns who may be served and what the welcome
	// window holds, the queue adds the scarcity arithmetic — class
	// shares, the blob plane cap, the junk demotion. The queue is ALSO
	// the event plane's in-flight counter (the fulfiller's Begin/End
	// hooks), so its share arithmetic reads what is actually being
	// served; the blob side's counter is the rtc manager's own.
	queue := network.NewServeQueue(gate, network.BudgetServeQueueCapacity)
	queue.SetTrusted(func(peer string) bool {
		return follows != nil && self != "" && follows.IsFollowing(self, peer)
	})
	queue.SetBlobLoad(func() int {
		if netWebrtcLeg != nil {
			return netWebrtcLeg.ActiveBlobServes()
		}
		return 0
	})
	ful.SetServing(queue, gate.Welcome())
	ful.SetServeQueue(queue)
	netServeQueue = queue
	// Same allowance supplies relay serving and diagnostics; no
	// second direct-event server with its own spending window.
	if state != nil {
		state.SetWelcomeMeter(gate.Welcome())
	}
	// The leg (if this cycle stands one) attaches this gate and its
	// welcome in startWebrtcTier, after relayleg.Stand — this function
	// runs before the tier stands, so any attach here was dead code.
	netServeGate = gate
	return reader
}

// servedIDs is how many wants one ledger row attributes. The count lives inside
// the row's note_ids blob — the ledger has no count column — and the non-JSON
// fallback is rendezvous.go's decay's, kept identical on purpose: a hand-seeded
// row counts as one served id in both readers. Counting rows in one reader and
// ids in the other would give the same ledger rows two different weights, and
// the two scores built from them would stop being comparable.
func servedIDs(e repository.ContributionEntry) []string {
	var ids []string
	if err := json.Unmarshal([]byte(e.NoteIDs), &ids); err != nil {
		return []string{e.NoteIDs}
	}
	return ids
}
