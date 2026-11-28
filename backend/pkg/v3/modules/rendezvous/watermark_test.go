package rendezvous_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rendezvous"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// watermarkEnv carries what a watermark test needs: the engine, the
// recording publisher the DeliveryQueue publishes through, and the
// host's view handle.
type watermarkEnv struct {
	e   *engine.Engine
	pub *recordingPublisher
	h   *host
}

// watermarkSetup is the contribution harness's shape (store-backed
// engine over the recording publisher), reused for the watermark ops.
func watermarkSetup(t *testing.T) (*watermarkEnv, *identity.Identity, repository.Store) {
	t.Helper()
	id, err := identity.Generate()
	require.NoError(t, err)
	self := id.Signer.Pubkey()

	view := network.NewNetworkView()
	view.SetTransportUsable(network.TransportWSS, true)
	conn := network.NewConnectionManager(network.NewRendezvous(view, self, nil), view)
	conn.RegisterDialer(fakeDialer{})
	follows := social.NewFollowGraph()
	pub := &recordingPublisher{}
	queue := network.NewDeliveryQueueFunc(pub.publish)

	h := &host{view: view, conn: conn, follows: follows, queue: queue, pub: pub}
	store, err := sqlstore.NewStore(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { store.Close() })
	e, err := engine.New(map[string]module.ModuleInfo{
		"relayhost":  h.HyfaeModule(),
		"rendezvous": (&rendezvous.Rendezvous{}).HyfaeModule(),
	},
		engine.WithSigner(id.Signer),
		engine.WithStore(store),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = e.Shutdown(context.Background()) })
	return &watermarkEnv{e: e, pub: pub, h: h}, id, store
}

// saveNote writes one note into the store's notes table, with the
// signed-looking Raw a redeliverable note carries.
func saveNote(t *testing.T, store repository.Store, author, id string, kind int, at time.Time) {
	t.Helper()
	err := store.Notes().Save(context.Background(), network.Note{
		ID:        id,
		Kind:      kind,
		Author:    social.Contact{Node: social.NewNode(author, "")},
		Content:   "content-" + id,
		Raw:       []byte(`{"id":"` + id + `","kind":` + strconv.Itoa(kind) + `}`),
		Timestamp: at,
	})
	require.NoError(t, err)
}

// TestWatermarkPublish_CountsOwnNotesPerKind proves the author side: the
// op counts this node's own notes per kind since Monday UTC and
// publishes a signed kind-30006 event whose d-tag is the current ISO
// week, through the same DeliveryQueue path wantlist.broadcast uses.
// shrinkDeliveryPace takes the delivery queue's emission meter out of
// the equation: the meter's production values pace a real node's bursts
// against real relays, and this file's published-count assertions
// measure the watermark publication itself. The boot's own relay-list
// edition consumes the burst, so without this the watermark publishes
// ride the paced-retry tick and the tight Eventually windows miss them.
func shrinkDeliveryPace(t *testing.T) {
	t.Helper()
	ps, burst := network.BudgetDeliveryPublishPerSecond, network.BudgetDeliveryPublishBurst
	retry, tick := network.BudgetDeliveryPublishPacedRetry, network.BudgetDeliveryQueueTick
	network.BudgetDeliveryPublishPerSecond, network.BudgetDeliveryPublishBurst = 100000, 100000
	network.BudgetDeliveryPublishPacedRetry, network.BudgetDeliveryQueueTick = time.Millisecond, 5*time.Millisecond
	t.Cleanup(func() {
		network.BudgetDeliveryPublishPerSecond, network.BudgetDeliveryPublishBurst = ps, burst
		network.BudgetDeliveryPublishPacedRetry, network.BudgetDeliveryQueueTick = retry, tick
	})
}

func TestWatermarkPublish_CountsOwnNotesPerKind(t *testing.T) {
	shrinkDeliveryPace(t)

	we, id, store := watermarkSetup(t)
	self := id.Signer.Pubkey()

	now := time.Now()
	monday := network.WeekStart(now)
	saveNote(t, store, self, "n1", 1, monday.Add(time.Hour))
	saveNote(t, store, self, "n2", 1, monday.Add(2*time.Hour))
	saveNote(t, store, self, "n3", 1111, monday.Add(3*time.Hour))
	saveNote(t, store, "stranger", "n4", 1, monday.Add(time.Hour))
	saveNote(t, store, self, "n5", 1, monday.Add(-3*7*24*time.Hour)) // three weeks back

	resp := invoke(t, we.e, "watermark.publish", struct{}{})
	var out struct {
		Week   string         `json:"week"`
		Counts map[string]int `json:"counts"`
	}
	require.NoError(t, json.Unmarshal(resp, &out))
	assert.Equal(t, network.ISOWeekTag(now), out.Week)
	assert.Equal(t, map[string]int{"1": 2, "1111": 1}, out.Counts,
		"own posts and comment this week count, per kind; strangers and old notes do not")

	// The wire note: signed kind-30006 with the ISO-week d-tag. The
	// enqueue runs on its own goroutine (the off-the-request-path
	// rule), so the arrival is eventual, not immediate — and the Run
	// worker's own boot/cadence publish may land a watermark with
	// whatever counts the store held when it fired (mid-setup, here),
	// so the search is for the op's note, not "the latest one": the
	// replaceable d-tag means any watermark is fine on the wire, this
	// assertion pins the op's own output.
	assert.Eventually(t, func() bool {
		_, ok := we.pub.findWatermark(out.Week, out.Counts, self)
		return ok
	}, 2*time.Second, 10*time.Millisecond)
	note, ok := we.pub.findWatermark(out.Week, out.Counts, self)
	require.True(t, ok)
	assert.Equal(t, network.KindWatermark, note.Kind)
	assert.Equal(t, out.Week, note.DTag)
	require.NotEmpty(t, note.Raw, "the wire form needs signed Raw bytes")
	wm, ok := network.ParseWatermark(note)
	require.True(t, ok)
	assert.Equal(t, self, wm.From)
	assert.Equal(t, out.Counts, wm.Counts)
}

// TestWatermarkPublish_SecondPublishReplaces proves the replaceable
// semantics on the author's own side: publishing again the same week
// produces a new event (the newer count), not a second weekly record —
// the d-tag address pins it and only the latest is kept current.
func TestWatermarkPublish_SecondPublishReplaces(t *testing.T) {
	shrinkDeliveryPace(t)

	we, id, store := watermarkSetup(t)
	self := id.Signer.Pubkey()

	// Both publishes are searched for by their (week, counts, author)
	// triple, never by "the latest note recorded": the Run worker's
	// own cadence publish and a still-draining earlier enqueue both
	// land watermarks on the publisher asynchronously, so latest()
	// could read a count-1 watermark after the second op (the flake
	// this test carried: first.ID == second.ID and a stale counts
	// map, ~10% under -count=3, verified pre-existing at its parent
	// commit). findWatermark is the deterministic pick — the same
	// rule the counts test above states in its own comment.
	week := network.ISOWeekTag(time.Now())
	saveNote(t, store, self, "n1", 1, network.WeekStart(time.Now()).Add(time.Hour))
	invoke(t, we.e, "watermark.publish", struct{}{})
	assert.Eventually(t, func() bool {
		_, ok := we.pub.findWatermark(week, map[string]int{"1": 1}, self)
		return ok
	}, 2*time.Second, 10*time.Millisecond)
	first, ok := we.pub.findWatermark(week, map[string]int{"1": 1}, self)
	require.True(t, ok)

	saveNote(t, store, self, "n2", 1, network.WeekStart(time.Now()).Add(2*time.Hour))
	invoke(t, we.e, "watermark.publish", struct{}{})
	assert.Eventually(t, func() bool {
		_, ok := we.pub.findWatermark(week, map[string]int{"1": 2}, self)
		return ok
	}, 2*time.Second, 10*time.Millisecond)
	second, ok := we.pub.findWatermark(week, map[string]int{"1": 2}, self)
	require.True(t, ok)

	assert.Equal(t, first.DTag, second.DTag, "same week, same address")
	assert.NotEqual(t, first.ID, second.ID, "a new count is a new event")
	wm, ok := network.ParseWatermark(second)
	require.True(t, ok)
	assert.Equal(t, map[string]int{"1": 2}, wm.Counts)
}

// watermarkCheckRequest is the follower-side op's input shape.
type watermarkCheckRequest struct {
	Author string         `json:"author"`
	Week   string         `json:"week"`
	Counts map[string]int `json:"counts"`
}

// TestWatermarkCheck_NoGapWhenCountsMatch proves the follower side's
// quiet path: when the store holds everything the watermark says the
// author published this week, the check reports no gap and broadcasts
// no wantlist.
func TestWatermarkCheck_NoGapWhenCountsMatch(t *testing.T) {
	shrinkDeliveryPace(t)

	we, _, store := watermarkSetup(t)
	author := "author-pk"

	now := time.Now()
	monday := network.WeekStart(now)
	saveNote(t, store, author, "a1", 1, monday.Add(time.Hour))
	saveNote(t, store, author, "a2", 1, monday.Add(2*time.Hour))

	resp, err := we.e.Handle(context.Background(), "rendezvous", "watermark.check",
		mustJSON(watermarkCheckRequest{
			Author: author,
			Week:   network.ISOWeekTag(now),
			Counts: map[string]int{"1": 2},
		}))
	require.NoError(t, err)
	var out struct {
		Gap  bool   `json:"gap"`
		Kind string `json:"kind"`
		Miss int    `json:"miss"`
	}
	require.NoError(t, json.Unmarshal(resp, &out))
	assert.False(t, out.Gap, "holding everything means no gap")
	assert.Empty(t, wantNotes(we.pub), "no gap means no gap-fill broadcast")
}

// TestWatermarkCheck_GapFillsViaWantlist proves the follower side's
// detection: a watermark claiming two kind-1 posts when the store holds
// one is a gap — the check reports it and broadcasts an author-range
// wantlist with Since = the week's Monday UTC.
func TestWatermarkCheck_GapFillsViaWantlist(t *testing.T) {
	shrinkDeliveryPace(t)

	we, _, store := watermarkSetup(t)
	author := "author-pk"

	now := time.Now()
	monday := network.WeekStart(now)
	saveNote(t, store, author, "a1", 1, monday.Add(time.Hour))

	resp, err := we.e.Handle(context.Background(), "rendezvous", "watermark.check",
		mustJSON(watermarkCheckRequest{
			Author: author,
			Week:   network.ISOWeekTag(now),
			Counts: map[string]int{"1": 2},
		}))
	require.NoError(t, err)
	var out struct {
		Gap   bool   `json:"gap"`
		Kind  string `json:"kind"`
		Miss  int    `json:"miss"`
		Since int64  `json:"since"`
	}
	require.NoError(t, json.Unmarshal(resp, &out))
	assert.True(t, out.Gap)
	assert.Equal(t, "1", out.Kind)
	assert.Equal(t, 1, out.Miss)

	// The gap-fill wantlist went out through the queue: an author-range
	// want, Since = the week's Monday.
	assert.Eventually(t, func() bool { return len(wantNotes(we.pub)) > 0 }, 2*time.Second, 10*time.Millisecond)
	sent := wantNotes(we.pub)[len(wantNotes(we.pub))-1]
	require.Equal(t, network.KindWantList, sent.Kind)
	w, ok := network.ParseWantList(sent)
	require.True(t, ok)
	assert.Equal(t, []string{author}, w.Authors)
	assert.True(t, w.Since.Equal(monday), "Since is the week's Monday, got %s want %s", w.Since, monday)
}

// TestWatermarkCheck_IgnoresOldWeek proves the pruning tolerance: a
// watermark for a week we have long since left is not acted on (older
// weeks may be pruned; history is the historical ask's business, not
// the weekly detection window).
func TestWatermarkCheck_IgnoresOldWeek(t *testing.T) {
	shrinkDeliveryPace(t)

	we, _, store := watermarkSetup(t)
	author := "author-pk"

	now := time.Now()
	// One note this week, but the watermark is from three weeks ago.
	saveNote(t, store, author, "a1", 1, network.WeekStart(now).Add(time.Hour))
	oldWeek := network.ISOWeekTag(now.Add(-3 * 7 * 24 * time.Hour))

	resp, err := we.e.Handle(context.Background(), "rendezvous", "watermark.check",
		mustJSON(watermarkCheckRequest{
			Author: author,
			Week:   oldWeek,
			Counts: map[string]int{"1": 5},
		}))
	require.NoError(t, err)
	var out struct {
		Gap bool `json:"gap"`
	}
	require.NoError(t, json.Unmarshal(resp, &out))
	assert.False(t, out.Gap, "a stale week is history's business, not this week's detection")
	assert.Empty(t, wantNotes(we.pub))
}

func mustJSON(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

// TestWatermarkSubscription_RunsCheckOnIngest proves the follower side's
// wire leg: a kind-30006 event the module's subscription sees flows
// into watermark.check — a gap authors' watermark exposes is detected
// and gap-filled without any caller invoking the op by hand.
func TestWatermarkSubscription_RunsCheckOnIngest(t *testing.T) {
	we, _, store := watermarkSetup(t)

	// The author is a real keypair, not our own identity: a watermark
	// signed with the local node's key would be a self-echo the ingest
	// leg correctly skips.
	authorID, err := identity.Generate()
	require.NoError(t, err)
	author := authorID.Signer.Pubkey()

	// The author published two kind-1 posts this week; we hold one.
	now := time.Now()
	monday := network.WeekStart(now)
	saveNote(t, store, author, "a1", 1, monday.Add(time.Hour))

	// Build the author's signed watermark event and deliver it as the
	// pump would: a nostr.Event through the module subscription.
	wm := network.Watermark{
		Week:   network.ISOWeekTag(now),
		Counts: map[string]int{"1": 2},
	}
	authorContact := social.Contact{Node: social.NewNode(author, "")}
	note, err := wm.SignedNote(authorID.Signer, authorContact, now)
	require.NoError(t, err)

	// The subscription path receives the raw event, exactly what the
	// pump's DeliverEvent hands a module handler.
	var evt nostr.Event
	require.NoError(t, json.Unmarshal(note.Raw, &evt))

	// Deliver through the engine so the module's own subscription
	// handler runs — the same path a live wire event takes.
	subs := we.e.SubscriptionFilters()
	assert.Contains(t, subs, network.KindWatermark, "the watermark kind must join the pump's union")

	// The module's subscription ingest runs the check: the gap-fill
	// wantlist must eventually go out.
	deliverWatermark(t, we.e, &evt)
	assert.Eventually(t, func() bool { return len(wantNotes(we.pub)) > 0 }, 2*time.Second, 10*time.Millisecond)
	sent := wantNotes(we.pub)[len(wantNotes(we.pub))-1]
	require.Equal(t, network.KindWantList, sent.Kind)
	w, ok := network.ParseWantList(sent)
	require.True(t, ok)
	assert.Equal(t, []string{author}, w.Authors)
}

// deliverWatermark drives one event through the engine's module
// dispatch — the same DeliverEvent the pump calls for every wire
// event a subscription filter matches.
func deliverWatermark(t *testing.T, e *engine.Engine, evt *nostr.Event) {
	t.Helper()
	e.DeliverEvent(evt)
}

// findWatermark scans the recorded notes for the watermark whose week,
// counts, and author are exactly the expected triple — the deterministic
// way to pin one watermark among several cadence-worker publishes.
func (p *recordingPublisher) findWatermark(week string, counts map[string]int, from string) (network.Note, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, n := range p.notes {
		if n.Kind != network.KindWatermark {
			continue
		}
		wm, ok := network.ParseWatermark(n)
		if !ok || wm.Week != week || wm.From != from {
			continue
		}
		if fmt.Sprint(wm.Counts) != fmt.Sprint(counts) {
			continue
		}
		return n, true
	}
	return network.Note{}, false
}

// TestWatermarkWorker_RefreshesOnCadence proves the Run worker keeps
// the current week's watermark flowing without any op invocation:
// the boot publish lands within the test's window (the timer fires
// immediately), and after the store gains a new note, a shrunken
// WatermarkCadence's next tick publishes the refreshed counts.
func TestWatermarkWorker_RefreshesOnCadence(t *testing.T) {
	rendezvous.WatermarkCadence = 50 * time.Millisecond
	t.Cleanup(func() { rendezvous.WatermarkCadence = 24 * time.Hour })

	we, id, store := watermarkSetup(t)
	self := id.Signer.Pubkey()
	now := time.Now()
	monday := network.WeekStart(now)

	// The boot publish: one note already in the store before the
	// worker's first timer fires, so the watermark has nonzero counts.
	saveNote(t, store, self, "n1", 1, monday.Add(time.Hour))

	// The cadence publish after the store grows: counts must update
	// from 1 to 2 within a few cadence windows.
	saveNote(t, store, self, "n2", 1, monday.Add(2*time.Hour))
	assert.Eventually(t, func() bool {
		_, ok := we.pub.findWatermark(network.ISOWeekTag(now), map[string]int{"1": 2}, self)
		return ok
	}, 2*time.Second, 10*time.Millisecond,
		"the worker must refresh the watermark as the week's counts grow")
}

// wantNotes filters the recording publisher's notes down to want-lists —
// the capabilities person-document (network-pooling ticket 10) publishes
// once at boot on the same queue, so "everything published" stopped
// meaning "the watermark's gap-fill wants" the day a second boot
// publication existed.
func wantNotes(pub *recordingPublisher) []network.Note {
	pub.mu.Lock()
	defer pub.mu.Unlock()
	out := make([]network.Note, 0, len(pub.notes))
	for _, note := range pub.notes {
		if note.Kind == network.KindWantList {
			out = append(out, note)
		}
	}
	return out
}
