package relayleg

// peerplane.go is the peer plane's composition (relays-as-trackers ticket 04d):
// the one call that stands a leg with 21008 ears, hands its dialer to the pool
// the fetcher consults, and assembles the fetch side — in that order, because
// every other order is legal-looking and wrong.
//
// It exists because the three steps have traps that no compiler sees:
//
//   - PeerServe snapshots its four arguments into a DirectServer at
//     construction, so a root that builds the PeerManager after calling it
//     installs Peers == nil forever, and every not-held answer silently carries
//     no suggestion;
//   - PeerManager.RegisterDialer calls d.Transport() on the map key, so
//     registering the leg's dialer unconditionally is a panic on a node whose
//     plane is off, and PeerDialer's nil return is the SAME fact seen from the
//     other end;
//   - an address book wired without a registered dialer reads as "no peers"
//     forever — PeerManager.CanDial is a bare table lookup that filters every
//     announcement out of both SourceSelector.Known and DirectFetcher.addressOf,
//     with no hop, no error and no log.
//
// One function with the steps inside it cannot be performed in the wrong order,
// which is the whole argument for its existing: the alternative was a paragraph
// of ordering instructions at each call site, and there are two call sites that
// must agree (the app's root and the sim's fabric test), because a harness that
// assembled its own copy would be measuring the harness.

import (
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// Serving is the answer this node gives a peer who asks for one event, as the
// four values DirectServer decides from.
//
// A host that runs a Fulfiller on the relay plane must hand these the SAME
// policy and meter it handed that Fulfiller, not a second pair: one requester's
// welcome window is one window, spent over both rungs together. Two meters are
// not two windows — they are one limit a stranger can spend twice for identical
// bytes. PeerDeps.Serve states the rule at the field; it is restated here because
// this struct is where a root actually assembles the pair.
type Serving struct {
	Source network.ContentSource
	Policy network.ServePolicy
	Meter  network.ContentMeter
}

// PeerPlaneDeps is everything StandPeerPlane needs: the media leg's deps, and
// the peer plane's additions.
type PeerPlaneDeps struct {
	// Deps is the leg as the media tier would stand it. Its Peers field is
	// FILLED BY THIS FUNCTION and must be left nil here: a root that set it
	// itself would be standing a plane this function then cannot see, whose
	// dialer never reaches the pool.
	Deps Deps

	// Pool is the session pool the fetcher consults, and its nil-ness IS the
	// switch — the same shape PeerDeps documents for itself. nil stands an
	// ordinary media leg: 21006 ears, no 21008 traffic in either direction, no
	// dialer registered, no direct fetcher installed. That is what
	// config.mediaWebrtc.peerPlane=false, a nowebrtc build, and every node
	// before this ticket all look like, seen from here.
	Pool *network.PeerManager

	// Serving is what this node answers a peer's ask with. The zero Serving is
	// the fetch-only posture — dial and ask, serve nothing — which is a normal
	// configuration rather than a degraded one.
	Serving Serving

	// View is the address book the kind-11003 announcements live in, and
	// Score the ranking candidates are ordered by (ticket 03's
	// *PeerRanker.Score, nil-safe). View nil installs no fetch side at all: an
	// empty address book would be the same answer with an object attached, and
	// an object that can only ever say "no sources" invites a reader to trust it
	// as one.
	View  *network.NetworkView
	Score func(network.PeerID) float64

	// Backfill is where the fetcher is installed, when there is one. Fetching
	// without it is what a test that drives DirectFetcher.Fetch directly wants,
	// so the field is optional rather than required.
	Backfill *network.Backfill
}

// StandPeerPlane stands the leg and returns it with this node's direct fetcher
// (nil when no fetch side stands). The leg's Stop closes the peer plane, which
// closes the sessions its dialer opened — see Leg.PeerDialer for why that
// teardown is not a courtesy.
//
// Like Stand, it never fails synchronously: the subscription is dialled on its
// own goroutine, and a composition root must not wait on relays behind an app
// start.
func StandPeerPlane(args PeerPlaneDeps) (*Leg, *network.DirectFetcher) {
	if args.Pool != nil {
		// Deps.Peers' existence is the switch inside Stand too; PeerServe's
		// first argument is the only one of the four that a root can leave nil
		// by accident without the plane stopping to work, which is why Serving
		// bundles them rather than taking four loose parameters.
		args.Deps.Peers = &PeerDeps{
			Serve: PeerServe(args.Serving.Source, args.Serving.Policy, args.Serving.Meter, args.Pool),
			Pool:  args.Pool,
		}
	}
	leg := Stand(args.Deps)

	dialer := leg.PeerDialer()
	if dialer == nil {
		// No plane (or a root that passed a Pool with the media leg's peers
		// unset, which the branch above makes impossible). Registering nil
		// would panic, and returning a fetcher over a plane that cannot dial
		// would be worse: it answers "no direct source" after doing the work of
		// deciding there was one.
		return leg, nil
	}
	args.Pool.RegisterDialer(dialer)
	if args.View == nil {
		return leg, nil
	}
	fetcher := network.StandPeerFetch(args.Pool, args.View, network.PeerID(args.Deps.SelfPubkey), args.Score, args.Backfill)
	return leg, fetcher
}
