package network

import (
	"context"
	"sync"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/localrelay"

	"github.com/nbd-wtf/go-nostr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// healer_signing_relay_test.go — relay-robustness ticket 06.
//
// The healer was the last coordination publisher still building unsigned
// notes (finding RL-S 8): on a real relay the WSS publish path refuses an
// unsigned note ("cannot publish a note with no signed Raw form"), so an
// unsigned congestion notice or relay migration was wire-dead while
// invisible on every in-memory test net. These gates run the healer
// against live khatru hubs on loopback, so the evidence is the event
// arriving signed on the far side — and, because a failed inline publish
// lands in the delivery queue's retry list instead of vanishing, an
// empty q.Pending() right after heal() distinguishes "published" from
// "refused and queued" at a glance.

// hubRelay builds a relay whose single WSS address is a live local hub.
func hubRelay(id string, typ RelayType, hub *localrelay.LocalRelay) Relay {
	return Relay{
		ID:        id,
		Type:      typ,
		Addresses: []Address{{Transport: TransportWSS, Addr: hub.URL}},
	}
}

// captureKinds subscribes to hub for the given kinds and records what
// crosses it live — the same measurement note as hyfsim's ephemeralCapture
// (ledger finding 2): kinds 20000-30000 are forwarded to live subscribers
// and never stored, so a post-hoc store count reads zero on a hub where
// the event demonstrably crossed. seen() snapshots what arrived so far.
func captureKinds(t *testing.T, hub *localrelay.LocalRelay, kinds []int) func() []nostr.Event {
	t.Helper()
	relay, err := nostr.RelayConnect(context.Background(), hub.URL)
	require.NoError(t, err, "capture dial %s", hub.URL)
	sub, err := relay.Subscribe(context.Background(), nostr.Filters{{Kinds: kinds}})
	require.NoError(t, err, "capture subscribe %s", hub.URL)

	var mu sync.Mutex
	var got []nostr.Event
	done := make(chan struct{})
	captureExited := make(chan struct{})
	go func() {
		defer close(captureExited)
		for {
			select {
			case <-done:
				return
			case evt := <-sub.Events:
				if evt == nil {
					return
				}
				mu.Lock()
				got = append(got, *evt)
				mu.Unlock()
			}
		}
	}()
	t.Cleanup(func() {
		close(done)
		// Wait for the capture goroutine itself before closing the relay:
		// relay.Context().Done() is closed BY relay.Close, so waiting for
		// it first can never return and takes the whole package down at
		// go test's timeout.
		<-captureExited
		_ = relay.Close()
	})
	return func() []nostr.Event {
		mu.Lock()
		defer mu.Unlock()
		return append([]nostr.Event(nil), got...)
	}
}

// verifyCrossed asserts the captured event is exactly what crossed: id
// matches its bytes, the signature verifies against the claimed author,
// and the author is the healer's identity — a relay only forwards events
// it accepted, and only the author's own key can produce this pubkey.
func verifyCrossed(t *testing.T, evt nostr.Event, wantKind int, author string) {
	t.Helper()
	require.True(t, evt.CheckID(), "event id does not match its content")
	ok, err := evt.CheckSignature()
	require.NoError(t, err)
	require.True(t, ok, "captured event signature does not verify")
	assert.Equal(t, wantKind, evt.Kind)
	assert.Equal(t, author, evt.PubKey, "author must be the signer's pubkey, never a payload-supplied value")
}

// TestHealer_CongestionNoticeCrossesRealHubSigned is ticket 06's DoD case
// for the ephemeral branch: a crowded temp relay draws a CongestionNotice
// (kind 21002) that crosses a live hub, signed. Before the fix the note
// carried no Raw, wssConn.Publish refused it, and the capture — stood
// before heal() runs — stayed empty forever.
func TestHealer_CongestionNoticeCrossesRealHubSigned(t *testing.T) {
	hub, err := localrelay.Start("127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = hub.Stop() })

	signer := newTestSigner(t)
	self := contact(signer.Pubkey())

	// Self's list: an outbox on the hub (so Publish has a live home to
	// send through), the temp relay that will read congested (also on
	// the hub, so the notice crosses visibly), and a cheaper
	// alternative — latency-recorded lowest, so BestAlternative picks it
	// deterministically out of the registry.
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	view.SetRelayList(self.Node.Pubkey, []Relay{
		hubRelay("r-hub", RelayOutbox, hub),
		hubRelay("r-temp", RelayTemp, hub),
		{ID: "r-alt", Type: RelayTemp, Addresses: []Address{{Transport: TransportWSS, Addr: "wss://r-alt.invalid"}}},
	})
	view.RecordLatency("r-alt", 5)
	view.RecordLatency("r-hub", 7)
	view.RecordLatency("r-temp", 900)

	conn := NewConnectionManager(NewRendezvous(view, self.Node.Pubkey, nil), view)
	conn.RegisterDialer(&WSSDialer{})

	seen := captureKinds(t, hub, []int{KindRelayCongestion})

	q := NewDeliveryQueue(conn)
	require.NoError(t, q.Start())
	t.Cleanup(func() { _ = q.Stop() })

	h := NewHealer(conn, self, q)
	h.Signer = signer
	// Every probed relay reads congested: the point is reroute's output,
	// and latency itself is not the measurement here. Only r-temp is
	// pooled, so only it gets probed, so only the congestion branch runs.
	h.LatencyThresholdMS = -1
	require.NoError(t, conn.Connect(hubRelay("r-temp", RelayTemp, hub)))

	h.heal()

	// Enqueue's immediate attempt ran on this goroutine: pending == 0
	// means the hub's WSS accepted the note, not that the queue is
	// nursing a refusal toward its retry tick.
	assert.Equal(t, 0, q.Pending(), "notice must publish inline; a refusal queues for retry")

	var got []nostr.Event
	require.Eventually(t, func() bool {
		got = seen()
		return len(got) >= 1
	}, 5*time.Second, 20*time.Millisecond, "no kind-%d event ever crossed the hub", KindRelayCongestion)

	verifyCrossed(t, got[0], KindRelayCongestion, self.Node.Pubkey)
	n, ok := ParseCongestion(NoteFromEvent(got[0]))
	require.True(t, ok, "captured event must parse as a congestion notice")
	assert.Equal(t, "r-temp", n.CrowdedRelay)
	assert.Equal(t, "r-alt", n.SuggestedRelay)
	assert.Equal(t, self.Node.Pubkey, n.From, "From must reflect the signer, not the payload")
}

// TestHealer_RelayMigrationCrossesRealHubSigned covers the durable
// branch: the congested relay is our own outbox, so reroute migrates the
// list and publishes a RelayMigration (kind 11002 — replaceable, so it
// outlives the moment and can be read back from the store). The event is
// addressed to the NEW home: reroute applies the migration before
// enqueueing, and the author's outbox at publish time is already the
// alternative. That is where peers following the move will look.
func TestHealer_RelayMigrationCrossesRealHubSigned(t *testing.T) {
	oldHub, err := localrelay.Start("127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = oldHub.Stop() })
	newHub, err := localrelay.Start("127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = newHub.Stop() })

	signer := newTestSigner(t)
	self := contact(signer.Pubkey())

	oldOut := hubRelay("r-old", RelayOutbox, oldHub)
	newOut := hubRelay("r-new", RelayOutbox, newHub)

	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	view.SetRelayList(self.Node.Pubkey, []Relay{oldOut, newOut})
	view.RecordLatency("r-new", 5)

	conn := NewConnectionManager(NewRendezvous(view, self.Node.Pubkey, nil), view)
	conn.RegisterDialer(&WSSDialer{})

	q := NewDeliveryQueue(conn)
	require.NoError(t, q.Start())
	t.Cleanup(func() { _ = q.Stop() })

	h := NewHealer(conn, self, q)
	h.Signer = signer
	h.LatencyThresholdMS = -1
	// Pool only the old outbox — the relay that will read congested.
	require.NoError(t, conn.Connect(oldOut))

	h.heal()

	assert.Equal(t, 0, q.Pending(), "migration must publish inline; a refusal queues for retry")

	// Read the event back where it belongs: 11002 is replaceable, not
	// ephemeral, so the hub stores it — the new hub holds exactly one,
	// the old one never saw it.
	ctx := context.Background()
	relay, err := nostr.RelayConnect(ctx, newHub.URL)
	require.NoError(t, err)
	defer func() { _ = relay.Close() }()
	var evts []*nostr.Event
	require.Eventually(t, func() bool {
		evts, err = relay.QuerySync(ctx, nostr.Filter{
			Kinds:   []int{KindRelayMigration},
			Authors: []string{self.Node.Pubkey},
		})
		return err == nil && len(evts) == 1
	}, 5*time.Second, 20*time.Millisecond, "the migration never landed on the new home's store")

	verifyCrossed(t, *evts[0], KindRelayMigration, self.Node.Pubkey)
	m, ok := ParseMigration(NoteFromEvent(*evts[0]))
	require.True(t, ok, "stored event must parse as a relay migration")
	assert.Equal(t, "r-old", m.OldRelay)
	assert.Equal(t, "r-new", m.NewRelay)
	assert.Equal(t, RelayOutbox, m.Type)

	n, err := oldHub.Count(ctx, nostr.Filter{Kinds: []int{KindRelayMigration}})
	require.NoError(t, err)
	assert.Equal(t, int64(0), n, "the abandoned relay must not be the move's announcement channel")
}
