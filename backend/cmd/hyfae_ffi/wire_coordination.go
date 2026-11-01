package main

// wire_coordination.go — the composition-root adapters for the
// relays-as-trackers coordination work (spec "Code shape" section: the
// network and module packages keep their seams small and host-agnostic,
// and the wiring that joins them to this binary lives here, beside
// wire_swarm.go and wire_webrtc.go, rather than in engine.go's body).
//
// Five adapters so far: making this node's own relay set public, answering a
// peer's referral question from this node's stored relay lists, pointing the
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

// wireRelayReferrer gives the fulfiller its referral directory: the answer to
// "where does this author publish", read out of the stored kind-10002 table
// (relays-as-trackers ticket 02).
//
// Three decisions live here rather than in the network layer, because all three
// are about what this binary's storage means:
//
//   - only outbox and "both" rows are referred. A referral answers where an
//     author's POSTS are, and an inbox relay is where they read: the bytes are
//     not there. A list of pure inboxes therefore refers nothing, which is the
//     honest silence rather than a hint to a dead end.
//   - the age comes from ListVersion, the version anchor, and not from the
//     clock. The freshness floor is a claim about how old the AUTHOR's edition
//     is, so a list this node synced from a backup yesterday is exactly as stale
//     as the day it was stamped. ListVersion's 0 — nothing ever stored — is
//     reported as unknown rather than as an edition at the epoch, which would
//     read as ancient-but-referable.
//   - any error reads as "unknown author". A directory that failed to answer
//     must not become a referral to nowhere; the caller's own decline tally
//     already separates "never heard of them" from "too old to say".
func wireRelayReferrer(ful *network.Fulfiller, store repository.Store) {
	ful.SetRelayReferrer(func(author string) (relays []string, seenAt time.Time, ok bool) {
		if author == "" || store == nil {
			return nil, time.Time{}, false
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		lists := store.NodeRelayLists()
		advertised, err := lists.List(ctx, author)
		if err != nil {
			log.Printf("Referral directory: %v\n", err)
			return nil, time.Time{}, false
		}
		stamp, err := lists.ListVersion(ctx, author)
		if err != nil {
			log.Printf("Referral directory age: %v\n", err)
			return nil, time.Time{}, false
		}
		if stamp == 0 {
			return nil, time.Time{}, false
		}
		for _, r := range advertised {
			if r.Role == repository.RelayListRoleInbox || r.RelayID == "" {
				continue
			}
			relays = append(relays, r.RelayID)
		}
		if len(relays) == 0 {
			return nil, time.Time{}, false
		}
		return relays, time.Unix(stamp, 0), true
	})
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
// The peer ranker is deliberately not installed on anything yet: its consumer is
// SourceSelector, which nothing in this binary constructs until ticket 04's
// direct-fetch work. Measuring before anything asks a peer directly is what lets
// that ticket inherit an ordering instead of inventing one. Until then no code
// reads the ranker, so this leg records without deciding anything.
func wireUsefulness(view *network.NetworkView, b *network.Backfill, state *network.NetState, ledger repository.ContributionRepository, follows *social.FollowGraph, self string) *network.PeerRanker {
	if view == nil || b == nil {
		return nil // a boot that never built the network layer has nothing to rank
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
	return peerRank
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
	ful.SetServing(gate, gate.Welcome())
	// The same two objects, recorded for the peer plane's DirectServer
	// (relayleg.PeerServe). This is the line that makes the welcome window one
	// window: a peer who asks over the relay plane and then over a data channel
	// spends the same allowance rather than two, which is the failure
	// PeerDeps.Serve names explicitly. A gate that was never installed leaves
	// both nil, and both rungs serve everyone — the same posture, not a
	// disagreement.
	netServe.policy, netServe.meter = gate, gate.Welcome()
	if state != nil {
		state.SetWelcomeMeter(gate.Welcome())
	}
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
