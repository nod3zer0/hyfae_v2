package hyfsim

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rendezvous"
)

// TestRelayMigrationReplicatesHistorySelectively changes the author's relay
// set through the real relay.add/remove operations, rather than editing the
// view. The old post is copied verbatim to the new outbox; the reader learns
// the replacement NIP-65 list through the ordinary pump and reads the old post
// from that new outbox through post.feed's real network/backfill path.
func TestRelayMigrationReplicatesHistorySelectively(t *testing.T) {
	oldDebounce := rendezvous.RelayListPublishDebounce
	rendezvous.RelayListPublishDebounce = 20 * time.Millisecond
	t.Cleanup(func() { rendezvous.RelayListPublishDebounce = oldDebounce })

	cfg := &Config{
		Net:           "relay",
		Relays:        3,
		RelayPins:     map[string]int{"alice": 0, "bob": 1, "carol": 2},
		BackfillSweep: 250 * time.Millisecond,
		Personas: []PersonaConfig{
			{Name: "alice", Card: "author migrating outboxes"},
			{Name: "bob", Card: "reader on the destination outbox"},
			{Name: "carol", Card: "unrelated reader on an unselected hub"},
		},
	}
	w, err := NewWorld(cfg, t.TempDir())
	if err != nil {
		t.Fatalf("NewWorld: %v", err)
	}
	defer w.Shutdown()
	alice, bob, carol := w.Persona("alice"), w.Persona("bob"), w.Persona("carol")
	ctx := context.Background()

	oldPostID := posted(t, alice, "written before the author changed outboxes")
	if !waitFor(10*time.Second, func() bool { return relayHasID(t, w, 0, oldPostID) }) {
		t.Fatal("initial post never reached the original outbox")
	}
	if relayHasID(t, w, 1, oldPostID) || relayHasID(t, w, 2, oldPostID) {
		t.Fatal("initial publication was not selective to the author's original outbox")
	}
	if holdsPost(t, bob, oldPostID) || holdsPost(t, carol, oldPostID) {
		t.Fatal("a reader held the pre-migration post without any route to its author")
	}

	if err := alice.ActJSON(ctx, "relay", "add", map[string]any{
		"url": w.fabric.relays[1].ID, "relayType": "outbox",
	}, nil); err != nil {
		t.Fatalf("alice relay.add destination: %v", err)
	}
	// relay.add's migration is ordinary verbatim Redeliverer/Fulfill traffic:
	// the new hub has history before any reader follows or queries it.
	if !waitFor(15*time.Second, func() bool { return relayHasID(t, w, 1, oldPostID) }) {
		t.Fatal("relay.add did not replicate the author's older signed post to the new outbox")
	}
	if relayHasID(t, w, 2, oldPostID) {
		t.Fatal("migration leaked the old post to an unrelated third hub")
	}
	if !relayHasID(t, w, 0, oldPostID) {
		t.Fatal("copying to the destination destroyed the original outbox's history")
	}

	if err := alice.ActJSON(ctx, "relay", "remove", map[string]any{
		"url": w.fabric.relays[0].ID,
	}, nil); err != nil {
		t.Fatalf("alice relay.remove original: %v", err)
	}
	// Bob does not follow Alice yet. His control subscription still learns
	// her list because kind:10002 is on his own destination hub. Waiting for
	// the revocation removes the old hub from every subsequent read plan.
	if !waitFor(20*time.Second, func() bool {
		relays := bob.stack.view.OutboxRelays(alice.Pubkey())
		return len(relays) == 1 && relays[0].ID == w.fabric.relays[1].ID
	}) {
		relays := bob.stack.view.OutboxRelays(alice.Pubkey())
		t.Fatalf("reader did not learn the migrated relay list over the real pump: %v", relays)
	}
	// Learning Alice's kind-10002 also creates an author gap, so the ordinary
	// background backfill may already have recovered the old post from the
	// destination before this explicit read. That is valid: the assertions
	// below pin the consulted relay set and carol's isolation, not a false
	// requirement that no background history read can precede the user's one.

	// Widen is the post module's actual historical relay query. AskNetwork
	// additionally stands the normal shelf backfill request. Both must plan
	// the new outbox only; neither may redial the removed original.
	var feed struct {
		ConsultedRelays []string `json:"consultedRelays"`
	}
	if err := bob.ActJSON(ctx, "post", "feed", map[string]any{
		"authors": []string{alice.Pubkey()}, "widen": true, "askNetwork": true, "limit": 10,
	}, &feed); err != nil {
		t.Fatalf("bob historical author feed: %v", err)
	}
	// Author widen deliberately runs off the read goroutine. The first
	// response starts the work; LastConsulted is reported by a later read
	// after the queued fetch has run. Poll that reporting contract instead
	// of requiring the first response to name relays it has not contacted.
	if !waitFor(15*time.Second, func() bool {
		feed.ConsultedRelays = nil
		if err := bob.ActJSON(ctx, "post", "feed", map[string]any{
			"authors": []string{alice.Pubkey()}, "limit": 10,
		}, &feed); err != nil {
			return false
		}
		return hasID(feed.ConsultedRelays, w.fabric.relays[1].ID)
	}) {
		t.Fatalf("historical read consulted %v, want destination %s", feed.ConsultedRelays, w.fabric.relays[1].ID)
	}
	if hasID(feed.ConsultedRelays, w.fabric.relays[0].ID) {
		t.Fatalf("historical read still consulted removed original outbox: %v", feed.ConsultedRelays)
	}
	if !waitFor(15*time.Second, func() bool { return holdsPost(t, bob, oldPostID) }) {
		t.Fatal("reader never ingested the older post recovered from the new topology")
	}
	if holdsPost(t, carol, oldPostID) || relayHasID(t, w, 2, oldPostID) {
		t.Fatal("historical retrieval broadcast content to the unrelated hub or reader")
	}

	// A later follow is also a real graph/replan operation. Its post plan
	// must select the migrated outbox, never the removed one.
	if err := bob.ActJSON(ctx, "follow", "add", map[string]any{"pubkey": alice.Pubkey()}, nil); err != nil {
		t.Fatalf("bob follow.add after migration: %v", err)
	}
	if !waitFor(15*time.Second, func() bool {
		_, posts := bob.stack.plan()
		return hasID(posts, w.fabric.relays[1].ID) && !hasID(posts, w.fabric.relays[0].ID)
	}) {
		_, posts := bob.stack.plan()
		t.Fatalf("follow-driven post plan did not cut over to destination: %v", posts)
	}

	rf := buildRelayMetrics(ctx, w, nil, nil)
	if got := rf.PostPlan["bob"]; !hasID(got, w.fabric.relays[1].ID) || hasID(got, w.fabric.relays[0].ID) {
		t.Fatalf("report post plan = %v, want only migrated destination", got)
	}
	for hub, count := range map[int]int64{
		0: relayPostCount(t, w, 0, oldPostID),
		1: relayPostCount(t, w, 1, oldPostID),
		2: relayPostCount(t, w, 2, oldPostID),
	} {
		want := int64(0)
		if hub != 2 {
			want = 1
		}
		if count != want {
			t.Fatalf("old post count on hub %d = %d, want %d", hub, count, want)
		}
	}
	if md := renderRelay(&Metrics{Relay: rf}); !strings.Contains(md, "post-plane fan-out") {
		t.Fatal("relay report omits the measured post subscription plan")
	}

	// New writes after removal remain just as selective: destination stores
	// the post; neither the removed original nor the stranger gets a copy.
	newPostID := posted(t, alice, "written after the relay-set cutover")
	if !waitFor(10*time.Second, func() bool { return relayHasID(t, w, 1, newPostID) }) {
		t.Fatal("post after migration did not reach destination outbox")
	}
	time.Sleep(100 * time.Millisecond)
	if relayHasID(t, w, 0, newPostID) || relayHasID(t, w, 2, newPostID) {
		t.Fatal("post-migration publication fanned out beyond the selected relay set")
	}
}

func relayPostCount(t *testing.T, w *World, hub int, id string) int64 {
	t.Helper()
	n, err := w.fabric.live[hub].Count(context.Background(), nostr.Filter{IDs: []string{id}})
	if err != nil {
		t.Fatalf("hub %d count: %v", hub, err)
	}
	return n
}

// TestRelayScriptedFollowChurnReplans runs the actual driver, not direct op
// helpers: follow.remove and follow.add are persona script actions. The final
// post crosses the real relay fabric only if the remove/re-add sequence tears
// down and re-stands the reader's author subscription correctly.
func TestRelayScriptedFollowChurnReplans(t *testing.T) {
	cfg := &Config{
		Net: "relay", Relays: 2, MaxTurns: 6, TurnInterval: 250 * time.Millisecond,
		NoBackfill: true,
		RelayPins:  map[string]int{"alice": 0, "bob": 1},
		Personas: []PersonaConfig{
			{Name: "alice", Card: "scripted author", Script: []ScriptedAction{
				{}, {},
				{Module: "post", Op: "create", Request: jsonBytes(t, map[string]any{
					"content": "posted after the scripted remove/re-add", "tags": []string{"migration"},
				})},
			}},
			{Name: "bob", Card: "scripted reader", Script: []ScriptedAction{
				{Module: "follow", Op: "remove", Request: jsonBytes(t, map[string]any{"pubkey": "@pk:alice"})},
				{Module: "follow", Op: "add", Request: jsonBytes(t, map[string]any{"pubkey": "@pk:alice"})},
				{Module: "post", Op: "feed", Request: jsonBytes(t, map[string]any{"limit": 10, "authors": []string{"@pk:alice"}})},
			}},
		},
		SeedFollows: [][2]string{{"bob", "alice"}}, // supplies the initial NIP-65 introduction
	}
	world, driver, log, err := PrepareRun(RunConfig{Config: cfg, RunDir: t.TempDir()})
	if err != nil {
		t.Fatalf("PrepareRun: %v", err)
	}
	defer ShutdownRun(world, log)
	driver.Run(context.Background())

	postID := world.postBy("alice", 0)
	if postID == "" {
		t.Fatal("scripted author created no post")
	}
	bob := world.Persona("bob")
	if !waitFor(15*time.Second, func() bool { return holdsPost(t, bob, postID) }) {
		_, posts := bob.stack.plan()
		t.Fatalf("scripted follow remove/re-add never restored real relay delivery (plan %v)", posts)
	}
	if relayHasID(t, world, 1, postID) {
		t.Fatal("read-side replan copied the publication onto the reader's hub; publish fan-out widened unexpectedly")
	}
}
