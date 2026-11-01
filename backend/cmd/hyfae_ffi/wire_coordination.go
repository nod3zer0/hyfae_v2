package main

// wire_coordination.go — the composition-root adapters for the
// relays-as-trackers coordination work (spec "Code shape" section: the
// network and module packages keep their seams small and host-agnostic,
// and the wiring that joins them to this binary lives here, beside
// wire_swarm.go and wire_webrtc.go, rather than in engine.go's body).
//
// Two adapters so far: making this node's own relay set public, and answering a
// peer's referral question from this node's stored relay lists. More arrive with
// the following tickets — the ServePolicy adapter over WoT and the ledger, the
// WebRTC PeerDialer's registration — and each gets a named function here
// for the reason engine.go's own sprawl is the cautionary tale: a
// reviewer of the protocol should be able to read the seam, not
// reconstruct it from a 2,400-line boot path.

import (
	"context"
	"log"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/relay"
	v3rendezvous "nod3zer0/hyfae-v2/backend/pkg/v3/modules/rendezvous"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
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
