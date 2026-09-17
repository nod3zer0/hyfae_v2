package network_test

import (
	"sync"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// TestBackfill_SetDirectFetcherIsSafeForConcurrentUseWithRequestByID is a
// -race regression test: SetDirectFetcher and RequestByID both touch
// Backfill.direct, and without a shared lock `go test -race` flags this
// as a data race.
func TestBackfill_SetDirectFetcherIsSafeForConcurrentUseWithRequestByID(t *testing.T) {
	view := network.NewNetworkView()
	mgr := network.NewConnectionManager(network.NewRendezvous(view, "self", nil), view)
	store := network.NewNoteStore(8)
	q := network.NewDeliveryQueueFunc(func(network.Note) error { return nil })
	b := network.NewBackfill(mgr, store, store, social.Contact{Node: social.NewNode("self", "")}, q)
	peers := network.NewPeerManager()
	direct := network.NewDirectFetcher(peers, network.NewSourceSelector(peers))

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 50; i++ {
			b.SetDirectFetcher(direct)
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 50; i++ {
			b.RequestByID("some-id")
		}
	}()
	wg.Wait()
}

func TestBackfill_RequestByIDTriesDirectModeBeforeFallingBackToRelay(t *testing.T) {
	evt, raw := signedEvent(t, "hi")
	peers := network.NewPeerManager()
	peers.Register(&scriptedPeerConn{peer: "bob", body: raw})
	direct := network.NewDirectFetcher(peers, network.NewSourceSelector(peers))

	view := network.NewNetworkView()
	mgr := network.NewConnectionManager(network.NewRendezvous(view, "self", nil), view)
	store := network.NewNoteStore(8)
	q := network.NewDeliveryQueueFunc(func(network.Note) error {
		t.Fatal("a relay fetch must not be issued when direct mode already satisfied the request")
		return nil
	})
	b := network.NewBackfill(mgr, store, store, social.Contact{Node: social.NewNode("self", "")}, q)
	b.SetDirectFetcher(direct)

	b.RequestByID(evt.ID)

	if !store.Has(evt.ID) {
		t.Fatal("RequestByID did not land the directly-fetched note in the store")
	}
	if b.IsPending(evt.ID) {
		t.Fatal("IsPending = true, want false — a successful direct fetch resolves immediately, nothing to wait on")
	}
}

func TestBackfill_RequestByIDFallsBackToRelayWhenDirectModeFails(t *testing.T) {
	peers := network.NewPeerManager() // no connected peers at all
	direct := network.NewDirectFetcher(peers, network.NewSourceSelector(peers))

	view := network.NewNetworkView()
	mgr := network.NewConnectionManager(network.NewRendezvous(view, "self", nil), view)
	store := network.NewNoteStore(8)
	var published []network.Note
	q := network.NewDeliveryQueueFunc(func(n network.Note) error { published = append(published, n); return nil })
	b := network.NewBackfill(mgr, store, store, social.Contact{Node: social.NewNode("self", "")}, q)
	b.SetDirectFetcher(direct)

	b.RequestByID("wanted-id")

	if len(published) != 1 {
		t.Fatalf("published = %+v, want exactly one relay FetchRequest once direct mode found nobody", published)
	}
	if !b.IsPending("wanted-id") {
		t.Fatal("IsPending = false, want true — the relay fallback is now in flight")
	}
}

func TestBackfill_RequestByIDWithNoDirectFetcherConfiguredGoesStraightToRelay(t *testing.T) {
	view := network.NewNetworkView()
	mgr := network.NewConnectionManager(network.NewRendezvous(view, "self", nil), view)
	store := network.NewNoteStore(8)
	var published []network.Note
	q := network.NewDeliveryQueueFunc(func(n network.Note) error { published = append(published, n); return nil })
	b := network.NewBackfill(mgr, store, store, social.Contact{Node: social.NewNode("self", "")}, q)
	// SetDirectFetcher deliberately never called — matches ticket 13's
	// original behavior exactly.

	b.RequestByID("wanted-id")

	if len(published) != 1 {
		t.Fatalf("published = %+v, want exactly one relay FetchRequest", published)
	}
}
