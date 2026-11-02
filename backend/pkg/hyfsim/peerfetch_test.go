package hyfsim

// peerfetch_test.go is ADR 0017's fabric proof — the fetch half of the peer
// plane (relays-as-trackers ticket 04d). webrtc_test.go proved a media blob
// crosses a data channel stood by relayleg.Stand; this file proves an EVENT
// does, through the composition both roots now share (relayleg.StandPeerPlane
// → network.StandPeerFetch), asked by the rung that asks in production:
// Backfill's direct mode. The questions it answers:
//
//   - can a persona who holds a note serve it to a persona who does not,
//     over 21008 and a pion data channel, with no relay performing the
//     answer's content lookup?
//   - is the handshake readable only where the parties' plans put it (the
//     stranger sees nothing, as in the 21006 and 21008 signaling proofs)?
//
// And one boundary it measures precisely rather than assumes: a peer-plane
// OFFER is a conversation starter, and conversation starters fan out over
// the DIALLER's own subscription relays (peerFallbackRelays — replies ride
// SeenOn, an opener has none). An offer therefore crosses to a hub only if
// the dialler's plan already covers it. Holder and fetcher share a hub here
// because that is the shape the wire supports for strangers; the cross-hub
// shape is the follow graph's (the media fabric test widens ivo's plan onto
// the holder's hub for exactly this reason), and widened plans are what
// NIP-65 outboxes are for — not the announcement, which names where the
// author reads, not where a stranger may publish uninvited.
//
// Attribution of the fetch, stated because the test leans on it: ivo never
// follows mira, and the sim's pump REQs are author-scoped, so nothing of
// hers flows to his engine through subscriptions (the store-empty guard
// below proves it), and his wantlist fallback plans only his own home hub —
// which for the direct fetch to be excused must hold nothing of hers...
// except that on a shared hub it would. So the fetch is asserted at the one
// place that cannot take the relay path: Backfill's direct rung answers
// before any wantlist is even built (backfill.go's RequestByID), and a
// direct answer can only come from a session that served the bytes.
//
// Two harness deviations from the app root, both declared: ICE pinned
// loopback (fabricRTC, as the media proof) and the serving gate nil — the
// sim's own posture (its Fulfiller runs a nil trust oracle), which the
// DirectServer documents as the legacy serve-everyone posture; the app's
// one-window composition (Fulfiller gate shared with the peer plane) is
// asserted at its own root, not re-asserted here.

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/rtc/relayleg"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network/repobridge"
)

// standPeerPlane is the fabric mirror of the FFI root's startWebrtcTier call:
// one persona's peer plane stood through the same relayleg.StandPeerPlane the
// root calls, over the persona's production stack handles. Nil serving
// policy/meter (the declared harness deviation above); the persona's own catchup
// Backfill, because a second one would fetch into a sink no module reads.
func standPeerPlane(t *testing.T, p *Persona) (*relayleg.Leg, *network.DirectFetcher) {
	t.Helper()
	if p.stack == nil || p.catchup == nil {
		t.Fatalf("persona %s has no relay stack or catchup — the peer plane proof needs the relay fabric with backfill", p.Name)
	}
	pool := network.NewPeerManager()
	leg, fetcher := relayleg.StandPeerPlane(relayleg.PeerPlaneDeps{
		Deps: relayleg.Deps{
			Conn:       p.stack.conn,
			Signer:     p.identity.Signer,
			SelfPubkey: p.Pubkey(),
			Media:      p.media,
			Source:     p.webrtcSrc,
			// Candidates is the MEDIA plane's who-has lookup, not the peer
			// plane's: a direct event ask finds its addressee through the
			// announcement in the view, never through a blob query.
			Candidates: func(context.Context, string) []string { return nil },
			Config:     fabricRTC(),
		},
		Pool: pool,
		Serving: relayleg.Serving{
			Source: repobridge.New(p.store),
		},
		View:     p.stack.view,
		Backfill: p.catchup.backfill,
	})
	t.Cleanup(leg.Stop)
	if !pool.CanDial(network.TransportWebRTC) {
		t.Fatalf("peer plane stood but the pool cannot dial %s — the zero-transport trap reading as a direct tier that never engages", network.TransportWebRTC)
	}
	return leg, fetcher
}

func TestPeerPlaneFabricFetch(t *testing.T) {
	cfg := &Config{
		Net:    "relay",
		Relays: 2,
		RelayPins: map[string]int{
			"mira": 0, // the holder: the shared hub carries the whole handshake
			"ivo":  0, // the fetcher: same hub — see the fan-out boundary above
			"nils": 1, // the stranger: nothing may arrive where he could read
		},
		Personas: []PersonaConfig{
			{Name: "mira", Card: "peer-plane event holder"},
			{Name: "ivo", Card: "peer-plane event fetcher"},
			{Name: "nils", Card: "peer-plane stranger"},
		},
	}
	w, err := NewWorld(cfg, t.TempDir())
	if err != nil {
		t.Fatalf("NewWorld: %v", err)
	}
	defer w.Shutdown()

	mira, ivo := w.Persona("mira"), w.Persona("ivo")
	nils := w.Persona("nils")
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	// Watchers first — before any plane stands, so no offer can cross ahead
	// of the observation. Ephemeral kinds are not stored, so every hub-side
	// assertion uses a live REQ attached before the traffic (the signedcoord
	// lesson, kept by watchHub's own doc).
	hubs := w.fabric.live
	kind := []int{network.KindPeerSignal}
	wShared := watchKinds(t, ctx, hubs[0].URL, kind, nil)
	// The p-scoped witness on the busy hub: every event there passes the
	// hub-side #p filter, and none of them is addressed to nils.
	wNil := watchKinds(t, ctx, hubs[0].URL, kind, nostr.TagMap{"p": {nils.Pubkey()}})
	wStranger := watchKinds(t, ctx, hubs[1].URL, kind, nil)

	// mira authors and therefore HOLDS the note (her post op persists it;
	// her serving source reads the same store rows the sim's Fulfiller
	// reads).
	var posted struct {
		Note struct {
			ID string `json:"id"`
		} `json:"note"`
	}
	resp, err := mira.Act(ctx, "post", "create", jsonBytes(t,
		map[string]any{"content": "mira's post, authored and held on the shared hub", "tags": []string{"health"}}))
	if err != nil {
		t.Fatalf("mira post.create: %v", err)
	}
	if err := json.Unmarshal(resp, &posted); err != nil || posted.Note.ID == "" {
		t.Fatalf("mira post.create response %s: %v", resp, err)
	}

	// Both planes stand. mira's fetcher side goes unused; the other
	// direction (the peer who dialled us is askable back) is the accept
	// hook's own unit test, not a fabric question.
	standPeerPlane(t, mira)
	_, ivoFetch := standPeerPlane(t, ivo)

	// The address book entry a real client would hold after reading mira's
	// 11003 off its subscription plan — seeded harness-side, with the same
	// excuse seedOutbox documents; the wire-level discovery that produces
	// this fact is the other test in this file.
	ivo.seedPeerCapability(mira)

	// Legs subscribe asynchronously; an offer published before mira's 21008
	// ears attach is gone (ephemeral kinds are not retained), so give both
	// legs their dial window before the fetch depends on them (the media
	// proof's own rule).
	time.Sleep(500 * time.Millisecond)

	// Vacuous-proof guard: the fetcher's store must NOT already hold the
	// note, or every arrival claim below passes against nothing.
	if hasID(heldIDs(t, ivo, mira.Pubkey()), posted.Note.ID) {
		t.Fatal("ivo already held mira's post before any fetch — the direct-path attribution below is unproven")
	}

	// The direct fetch itself: a DirectFetcher is answered only by a
	// session that served the bytes, so this alone is the 21008 proof.
	fetched, err := ivoFetch.Fetch(posted.Note.ID)
	if err != nil {
		t.Fatalf("direct fetch of mira's post failed: %v", err)
	}
	if fetched.ID != posted.Note.ID {
		t.Fatalf("direct fetch returned %s, want %s", fetched.ID, posted.Note.ID)
	}

	// And through the production ask: the backfill's direct rung is tried
	// before any wantlist is built, so the note landing in the store after
	// this call is the rung wiring working end to end (StandPeerFetch's
	// SetDirectFetcher), not a relay path rescuing a failed dial.
	ivo.catchup.backfill.RequestByID(posted.Note.ID)
	deadline := time.Now().Add(30 * time.Second)
	for !hasID(heldIDs(t, ivo, mira.Pubkey()), posted.Note.ID) {
		if time.Now().After(deadline) {
			t.Fatal("mira's post never landed on ivo through the backfill rung, though the direct fetch above succeeded")
		}
		time.Sleep(50 * time.Millisecond)
	}

	// The scoping verdict, read off the watchers:
	//   - the shared hub carried the handshake (the control that the
	//     watchers work — an offer nobody could observe and a quiet
	//     stranger would look identical without it);
	//   - nothing there was addressed to the stranger (the hub-side #p
	//     filter is the wire form of "not for him");
	//   - the stranger's hub saw nothing at all.
	if n := wShared.n.Load(); n == 0 {
		t.Fatal("no 21008 observed on the shared hub — watcher or handshake is dead, positive assertions unproven")
	}
	if n := wNil.n.Load(); n != 0 {
		t.Fatalf("hub delivered %d peer-plane events p-tagged to the stranger — p-scoping on the wire is broken", n)
	}
	if n := wStranger.n.Load(); n != 0 {
		t.Fatalf("stranger hub saw %d kind-%d events; the handshake leaked outside the parties' plans", n, network.KindPeerSignal)
	}
}

// TestPeerCapabilityFabricDiscovery is ticket 10's announcement where it
// actually lives: two personas who share only a bootstrap hub, both with the
// app root's switch installed (PersonaConfig.PeerPlane), each learning the
// other runs hyfae — from the wire, not from a seed. Kind 11003 is
// replaceable, so the hub retains it and the catchup subscriber's
// coordination REQ (planned over the pinned home) picks it up whenever it
// attaches; there is no boot-race to manage here.
func TestPeerCapabilityFabricDiscovery(t *testing.T) {
	cfg := &Config{
		Net:    "relay",
		Relays: 1, // one hub: the bootstrap shape — everyone's plan is their pinned home
		Personas: []PersonaConfig{
			{Name: "mira", Card: "announcing node", PeerPlane: true},
			{Name: "ivo", Card: "announcing node", PeerPlane: true},
		},
	}
	w, err := NewWorld(cfg, t.TempDir())
	if err != nil {
		t.Fatalf("NewWorld: %v", err)
	}
	defer w.Shutdown()

	mira, ivo := w.Persona("mira"), w.Persona("ivo")

	// Discovery in BOTH directions: each persona's boot leg publishes its
	// 11003 on its home hub, and each peer's subscriber ingests the other's.
	deadline := time.Now().Add(30 * time.Second)
	for {
		_, miraKnown := ivo.stack.view.PeerCapabilityOf(mira.Pubkey())
		_, ivoKnown := mira.stack.view.PeerCapabilityOf(ivo.Pubkey())
		if (miraKnown && ivoKnown) || time.Now().After(deadline) {
			if !miraKnown || !ivoKnown {
				t.Fatalf("discovery incomplete after deadline: ivo-knows-mira=%v mira-knows-ivo=%v", miraKnown, ivoKnown)
			}
			break
		}
		time.Sleep(50 * time.Millisecond)
	}

	// What was learned is a DIALABLE address, and it is the home hub the
	// publisher read off its own relay plan — the bootstrap-fallback claim
	// (a pin-and-bootstrap node has exactly one relay to name). It is the
	// seeded fact the fetch test starts from, produced by the wire this
	// time.
	claim, ok := ivo.stack.view.PeerCapabilityOf(mira.Pubkey())
	if !ok {
		t.Fatal("mira's announcement vanished between the poll and the read")
	}
	found := false
	for _, addr := range claim.DialAddrs() {
		if addr.Peer == network.PeerID(mira.Pubkey()) && addr.Transport == network.TransportWebRTC && addr.Addr == mira.home.ID {
			found = true
		}
	}
	if !found {
		t.Fatalf("mira's claim dials %v, want %s over %s", claim.DialAddrs(), mira.home.ID, network.TransportWebRTC)
	}
	var peers []network.PeerAddr
	for _, addr := range network.AnnouncedPeers(ivo.stack.view, network.PeerID(ivo.Pubkey()))() {
		if addr.Peer == network.PeerID(mira.Pubkey()) {
			peers = append(peers, addr)
		}
		if addr.Peer == network.PeerID(ivo.Pubkey()) {
			t.Fatal("the address book offered ivo his own pubkey to dial — self-exclusion regressed")
		}
	}
	if len(peers) == 0 {
		t.Fatal("AnnouncedPeers finds no mira in ivo's view — the fetch side does not read the discovery the view recorded")
	}
}

// TestPeerCapabilityFabricDiscoveryWasCounted is the recorder half of
// the discovery above (relays-as-trackers ticket 07, milestone-run
// finding 2026-11-02): the wire proves emission, this read proves the
// emission was COUNTED into the persona's own exported snapshot. The
// first run of ticket 07's milestone world read peers in every address
// book while counters.emitted.peerCapabilities sat at zero for every
// persona — the sim's composition root never installed the recorder
// the FFI root's wire_coordination.go installs, so rendezvous legs
// counted into the nil-safe zero. An assertion that recounts hub
// traffic instead of reading the counter would pin the traffic, not
// the instrument; the milestone reads netstate.jsonl, so this pins
// netstate.jsonl.
func TestPeerCapabilityFabricDiscoveryWasCounted(t *testing.T) {
	cfg := &Config{
		Net:    "relay",
		Relays: 1,
		Personas: []PersonaConfig{
			{Name: "mira", Card: "announcing node", PeerPlane: true},
			{Name: "ivo", Card: "announcing node", PeerPlane: true},
		},
	}
	w, err := NewWorld(cfg, t.TempDir())
	if err != nil {
		t.Fatalf("NewWorld: %v", err)
	}
	defer w.Shutdown()

	mira, ivo := w.Persona("mira"), w.Persona("ivo")
	deadline := time.Now().Add(30 * time.Second)
	for {
		_, miraKnown := ivo.stack.view.PeerCapabilityOf(mira.Pubkey())
		_, ivoKnown := mira.stack.view.PeerCapabilityOf(ivo.Pubkey())
		if (miraKnown && ivoKnown) || time.Now().After(deadline) {
			if !miraKnown || !ivoKnown {
				t.Fatalf("discovery incomplete after deadline: ivo-knows-mira=%v mira-knows-ivo=%v", miraKnown, ivoKnown)
			}
			break
		}
		time.Sleep(50 * time.Millisecond)
	}

	for _, p := range []*Persona{mira, ivo} {
		if p.netState == nil {
			t.Fatalf("%s stands no recorder — the catchup install regressed before the module's did", p.Name)
		}
		snap := p.netState.Snapshot(context.Background())
		if snap.Counters.Emitted.PeerCapabilities == 0 {
			t.Fatalf("%s was discovered by her peer but her own snapshot counts zero capability editions — the recorder install ticket 07 added regressed", p.Name)
		}
	}
}
