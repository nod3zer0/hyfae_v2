package hyfsim

// pescoping_test.go is the fabric proof for kind 21008 — the peer plane's signaling
// (relays-as-trackers ticket 04). It answers one question and nothing else: does a
// peer-plane handshake addressed to one pubkey reach a hub it was published to and
// still get withheld from a subscriber that is not the addressee?
//
// Deliberately absent, so the gap is auditable rather than implied: no leg is stood
// here, so nothing proves that a persona RECEIVED the note, opened a session over it,
// or fetched anything. Those need the composition (PeerManager, the ranked selector,
// the direct-fetch rung) that both the app root and this harness call, and that is
// stage 04d — a harness-written imitation of it would prove the harness, not the app.
// What this file does prove is available today, because it depends on the signed wire
// form and on khatru's own tag filtering, neither of which 04c changed.
//
// Why the watchers all sit on ONE hub, and on the stranger's hub at that: the failure
// this test must not be able to hide behind is "the note never arrived there". An
// unfiltered watcher on the same hub as the two scoped ones is what rules that out —
// and homing the stranger elsewhere so its hub simply received nothing would make the
// negative pass for a reason that has nothing to do with the p tag.

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// watchKinds is watchHub with the kind list as an argument. It is a second helper
// rather than an edit to that one because the kind is the whole subject here: a 21008
// watcher must not be able to count a 21006 event by accident, and the counter's guard
// has to name the same list the REQ did.
func watchKinds(t *testing.T, ctx context.Context, url string, kinds []int, tags nostr.TagMap) *hubWatch {
	t.Helper()
	rel, err := nostr.RelayConnect(ctx, url)
	if err != nil {
		t.Fatalf("watch connect %s: %v", url, err)
	}
	w := &hubWatch{rel: rel}
	sub, err := rel.Subscribe(ctx, nostr.Filters{{Kinds: kinds, Tags: tags}})
	if err != nil {
		t.Fatalf("watch subscribe on %s: %v", url, err)
	}
	go func() {
		defer sub.Close()
		for ev := range sub.Events {
			// go-nostr signals EOSE on the same channel; a kind guard is what keeps a
			// control watcher from counting a stranger's coordination event.
			for _, k := range kinds {
				if ev != nil && ev.Kind == k {
					w.n.Add(1)
					break
				}
			}
		}
	}()
	t.Cleanup(func() { rel.Close() })
	return w
}

func TestPeerSignalFabricPScoping(t *testing.T) {
	cfg := &Config{
		Net:    "relay",
		Relays: 3,
		RelayPins: map[string]int{
			"mira": 0, // the dialer: she authors the offer
			"ivo":  1, // the addressee
			"nils": 2, // the stranger, whose home hub is where the verdict is read
		},
		Personas: []PersonaConfig{
			{Name: "mira", Card: "peer-plane dialer"},
			{Name: "ivo", Card: "peer-plane addressee"},
			{Name: "nils", Card: "peer-plane stranger"},
		},
	}
	w, err := NewWorld(cfg, t.TempDir())
	if err != nil {
		t.Fatalf("NewWorld: %v", err)
	}
	defer w.Shutdown()

	mira, ivo, nils := w.Persona("mira"), w.Persona("ivo"), w.Persona("nils")
	// Short on purpose: a 21008 event carries expiration = now + SignalExpirationTTL
	// (60 s), so an observation that budgets minutes can end up reading an event the
	// hub has already aged out and calling the silence a scoping result.
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	hubs := w.fabric.live
	peerKinds := []int{network.KindPeerSignal}

	// Watchers before traffic, every time: an ephemeral that crosses a hub before the
	// hub has wired this subscription is gone from the observation forever, and the
	// hub-side registration race is confirmed-not-immediate (Subscribe answers when
	// the REQ was sent, not when the hub finished wiring it).
	carry := watchKinds(t, ctx, hubs[2].URL, peerKinds, nil)
	forIvo := watchKinds(t, ctx, hubs[2].URL, peerKinds, nostr.TagMap{"p": {ivo.Pubkey()}})
	forNils := watchKinds(t, ctx, hubs[2].URL, peerKinds, nostr.TagMap{"p": {nils.Pubkey()}})
	atHome := watchKinds(t, ctx, hubs[0].URL, peerKinds, nostr.TagMap{"p": {nils.Pubkey()}})
	// The same-hub control for the hub ABOVE, not just for hubs[2]: atHome reads a zero on
	// hubs[0], and hubs[0] is merely a publish target, so without a watcher there that must
	// fire, atHome == 0 would mean nothing more than "hubs[0] got nothing yet" — the exact
	// vacuous zero this test exists to avoid, relocated to the third assertion.
	ivoAtMira := watchKinds(t, ctx, hubs[0].URL, peerKinds, nostr.TagMap{"p": {ivo.Pubkey()}})

	// One offer, addressed to exactly one peer. Every hub is a publish target,
	// including the stranger's own home, so the negative below cannot be explained by
	// the note having gone nowhere.
	author := func() network.Note {
		note, err := network.PeerSignal{
			Op:         "offer",
			Handle:     fmt.Sprintf("h%d", time.Now().UnixNano()),
			SDP:        "v=0\r\n",
			Recipients: []string{ivo.Pubkey()},
		}.SignedNote(mira.identity.Signer, social.Contact{Node: social.NewNode(mira.Pubkey(), "")}, time.Now())
		if err != nil {
			t.Fatalf("sign the offer: %v", err)
		}
		return note
	}
	urls := []string{hubs[0].URL, hubs[1].URL, hubs[2].URL}

	// Re-publish until the unfiltered watcher on the stranger's hub has seen it. Each
	// pass re-authors: a duplicate event id would be deduplicated rather than
	// redelivered, and a silent no-op loop is exactly how a watcher bug reads as a
	// pass.
	// Both controls have to fire before any zero is read, because the two zeros live on
	// different hubs: this loop keeps publishing until the unfiltered watcher on hubs[2]
	// AND the addressee-scoped watcher on hubs[0] have each seen an offer.
	seen := func() bool { return carry.n.Load() > 0 && ivoAtMira.n.Load() > 0 }
	for attempt := 1; attempt <= 5 && !seen(); attempt++ {
		if err := mira.stack.conn.Fulfill([]network.Note{author()}, urls); err != nil {
			t.Fatalf("publish the offer (attempt %d): %v", attempt, err)
		}
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) && !seen() {
			time.Sleep(25 * time.Millisecond)
		}
	}
	if !seen() {
		t.Fatalf("the positive controls did not both fire (unfiltered on the stranger's hub=%d, #p=ivo on the dialer's hub=%d) — a zero below would then mean only that nothing arrived",
			carry.n.Load(), ivoAtMira.n.Load())
	}

	// A settle window before reading the zeros: the three watchers share one hub
	// connection's worth of delivery, and a negative read too early is a race, not a
	// result.
	time.Sleep(1500 * time.Millisecond)

	// 1. The addressee's filter matches on this hub. Without this, the pair below is
	// two zeros and a hope: this is what proves the hub's #p machinery is wired and
	// that THIS event carries a p tag the filter can match.
	if forIvo.n.Load() == 0 {
		t.Fatal("the addressee's own #p subscription saw no offer on a hub that demonstrably carries it")
	}
	// 2. The stranger's filter does not, on a hub that carries the very same event.
	// Same hub, same kind, one pubkey different inside the filter: no planning fact
	// can produce this difference, which is the whole point of the arrangement.
	if n := forNils.n.Load(); n != 0 {
		t.Fatalf("a 21008 addressed to somebody else reached a #p=%s subscription %d time(s) — the peer plane is not addressee-scoped", short8(nils.Pubkey()), n)
	}
	// 3. Same verdict at the dialer's own hub, which is where the bulk of any
	// conversation's traffic would be — and read only against its own control, since a
	// hub that carried nothing would produce this zero too.
	if n := ivoAtMira.n.Load(); n == 0 {
		t.Fatal("the addressee's filter saw nothing on the dialer's hub, so the zero beside it means nothing")
	}
	if n := atHome.n.Load(); n != 0 {
		t.Fatalf("a 21008 reached the stranger at the dialer's hub %d time(s)", n)
	}
	// 4. The count that makes 2 a scoping result rather than a delivery accident,
	// printed because "zero" is only meaningful next to the number it sits beside: the
	// same hub carried the note to nobody, and carried it at all.
	t.Logf("21008 on the stranger's hub: unfiltered=%d #p=ivo=%d #p=nils=%d",
		carry.n.Load(), forIvo.n.Load(), forNils.n.Load())
	t.Logf("21008 on the dialer's hub: #p=ivo=%d #p=nils=%d",
		ivoAtMira.n.Load(), atHome.n.Load())
}
