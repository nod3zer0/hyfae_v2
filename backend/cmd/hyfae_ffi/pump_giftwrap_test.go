package main

import (
	"context"
	"testing"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	v3dm "nod3zer0/hyfae-v2/backend/pkg/v3/modules/dm"
	v3post "nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// A NIP-59 gift wrap's outer created_at is deliberately backdated to obscure
// timing, so the pump's ordinary since cutoff would drop a message signed
// seconds earlier. The p-tagged 1059 REQ is private to this identity; it must
// stand without Since, while the neighboring ordinary control kind keeps its
// cutoff.
func TestStartEventPump_GiftWrapSubscriptionsCarryNoSince(t *testing.T) {
	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	store := newWatermarkStore(t)
	e, err := engine.New(map[string]module.ModuleInfo{
		"dm":   (&v3dm.DM{}).HyfaeModule(),
		"post": (&v3post.Post{}).HyfaeModule(),
	}, engine.WithSigner(id.Signer), engine.WithPublisher(&enginetest.FakeNetwork{}), engine.WithStore(store))
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { e.Shutdown(context.Background()) })

	view := network.NewNetworkView()
	view.SetTransportUsable(network.TransportWSS, true)
	view.PinRelay(network.Relay{
		ID:        "pump-r",
		Addresses: []network.Address{{Transport: network.TransportWSS, Addr: "wss://pump.test"}},
	})
	conn := &markingFeedConn{}
	mgr := network.NewConnectionManager(network.NewRendezvous(view, id.Signer.Pubkey(), nil), view)
	mgr.RegisterDialer(markingDialer{conn: conn})

	pumpDone := make(chan struct{})
	stop, _ := startEventPump(mgr, e, []int{nostr.KindGiftWrap, v3post.KindContextAttach}, id.Signer.Pubkey(), nil, pumpDone, discoverySink{}, newPumpWatermarkSet(store), nil, nil, nil, nil, store)
	t.Cleanup(func() { stop(); <-pumpDone })

	legs := conn.legs()
	if len(legs) != 2 {
		t.Fatalf("the pump stood %d control subscriptions, want 2 (broad attach + p-tagged gift wrap)", len(legs))
	}
	for _, leg := range legs {
		switch {
		case len(leg.filter.Kinds) == 1 && leg.filter.Kinds[0] == nostr.KindGiftWrap:
			if !leg.filter.Since.IsZero() {
				t.Fatalf("gift-wrap REQ since = %v, want no since cutoff", leg.filter.Since)
			}
			if got := leg.filter.TagValues["p"]; len(got) != 1 || got[0] != id.Signer.Pubkey() {
				t.Fatalf("gift-wrap REQ p tag = %v, want this identity only", got)
			}
		case len(leg.filter.Kinds) == 1 && leg.filter.Kinds[0] == v3post.KindContextAttach:
			if leg.filter.Since.IsZero() {
				t.Fatal("ordinary control REQ lost its since cutoff")
			}
		default:
			t.Fatalf("unexpected pump leg: kinds=%v tags=%v since=%v", leg.filter.Kinds, leg.filter.TagValues, leg.filter.Since)
		}
	}
}
