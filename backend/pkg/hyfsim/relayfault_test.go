package hyfsim

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"
	"gopkg.in/yaml.v3"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

func relayFaultWorld(t *testing.T, names ...string) *World {
	t.Helper()
	pins := make(map[string]int, len(names))
	personas := make([]PersonaConfig, 0, len(names))
	for i, name := range names {
		pins[name] = i
		personas = append(personas, PersonaConfig{Name: name, Card: "relay fault verifier"})
	}
	w, err := NewWorld(&Config{
		Net: "relay", Relays: len(names), RelayPins: pins, Personas: personas,
		NoBackfill: true, // these gates measure live delivery, not peer history repair
	}, t.TempDir())
	if err != nil {
		t.Fatalf("NewWorld: %v", err)
	}
	t.Cleanup(w.Shutdown)
	for _, p := range w.Personas() {
		p.stack.conn.SubscriptionRetryBackoff = []time.Duration{20 * time.Millisecond}
	}
	return w
}

func followAcrossFaultLink(t *testing.T, reader, author *Persona) {
	t.Helper()
	edge(t, reader, author)
	if !waitFor(15*time.Second, func() bool {
		_, posts := reader.stack.plan()
		return hasID(posts, author.home.ID)
	}) {
		_, posts := reader.stack.plan()
		t.Fatalf("%s never planned %s's hub (posts plan %v)", reader.Name, author.Name, posts)
	}
}

func relayHasID(t *testing.T, w *World, hub int, id string) bool {
	t.Helper()
	n, err := w.fabric.live[hub].Count(context.Background(), nostr.Filter{IDs: []string{id}})
	if err != nil {
		t.Fatalf("hub %d count: %v", hub, err)
	}
	return n > 0
}

func TestRelayCommandDecode_DefaultsPeerToWildcard(t *testing.T) {
	var fromYAML RelayCommand
	if err := yaml.Unmarshal([]byte("operation: partition\nhub: 2\n"), &fromYAML); err != nil {
		t.Fatalf("YAML decode: %v", err)
	}
	if fromYAML.PeerHub != -1 {
		t.Fatalf("omitted YAML peerHub = %d, want wildcard -1", fromYAML.PeerHub)
	}
	var fromJSON RelayCommand
	if err := json.Unmarshal([]byte(`{"operation":"delay","hub":1,"delay":250000000}`), &fromJSON); err != nil {
		t.Fatalf("JSON decode: %v", err)
	}
	if fromJSON.PeerHub != -1 || fromJSON.Delay != 250*time.Millisecond {
		t.Fatalf("JSON command = %+v, want wildcard peer and 250ms", fromJSON)
	}
	if err := yaml.Unmarshal([]byte("operation: partition\nhub: 1\npeerHub: 0\n"), &fromYAML); err != nil {
		t.Fatalf("YAML explicit peer decode: %v", err)
	}
	if fromYAML.PeerHub != 0 {
		t.Fatalf("explicit peerHub zero was lost: %d", fromYAML.PeerHub)
	}
}

func TestRelayFaultValidation(t *testing.T) {
	w := relayFaultWorld(t, "alice", "bob")
	for _, cmd := range []RelayCommand{
		{Operation: "mystery", Hub: 0, PeerHub: -1},
		{Operation: "stop", Hub: 2, PeerHub: -1},
		{Operation: "partition", Hub: 0, PeerHub: 2},
		{Operation: "delay", Hub: 0, PeerHub: -1, Delay: -time.Second},
		{Operation: "drop", Hub: 0, PeerHub: -1, DropEvery: -1},
	} {
		if err := w.ApplyRelayCommand(cmd); err == nil {
			t.Fatalf("ApplyRelayCommand(%+v) succeeded, want validation error", cmd)
		}
	}
	fake := &World{}
	if err := fake.ApplyRelayCommand(RelayCommand{Operation: "heal"}); err == nil || !strings.Contains(err.Error(), "net: relay") {
		t.Fatalf("fake-wire fault error = %v, want net: relay", err)
	}
}

func TestRelayFaultDelayAndDropAreConsumerVisible(t *testing.T) {
	w := relayFaultWorld(t, "alice", "bob")
	alice, bob := w.Persona("alice"), w.Persona("bob")
	followAcrossFaultLink(t, bob, alice)

	// Bob's read from hub 0 is delayed, while Alice's local write to that
	// same hub is not. Seeing the event in the hub store but not Bob's store
	// separates wire latency from publication failure.
	if err := w.ApplyRelayCommand(RelayCommand{Operation: "delay", Hub: 0, PeerHub: 1, Delay: 600 * time.Millisecond}); err != nil {
		t.Fatalf("delay: %v", err)
	}
	delayedID := posted(t, alice, "delayed on the reader's real relay link")
	if !waitFor(5*time.Second, func() bool { return relayHasID(t, w, 0, delayedID) }) {
		t.Fatal("delayed read also blocked the author's untargeted local publish")
	}
	time.Sleep(50 * time.Millisecond)
	if holdsPost(t, bob, delayedID) {
		t.Fatal("reader received the event before the configured delay elapsed")
	}
	if !waitFor(5*time.Second, func() bool { return holdsPost(t, bob, delayedID) }) {
		t.Fatal("reader never received the event after the configured delay")
	}
	if err := w.ApplyRelayCommand(RelayCommand{Operation: "delay", Hub: 0, PeerHub: 1}); err != nil {
		t.Fatalf("clear delay: %v", err)
	}

	// DropEvery=1 is the unambiguous loss case on the live incoming link:
	// publication and relay storage succeed, the consumer does not ingest it.
	if err := w.ApplyRelayCommand(RelayCommand{Operation: "drop", Hub: 0, PeerHub: 1, DropEvery: 1}); err != nil {
		t.Fatalf("drop: %v", err)
	}
	droppedID := posted(t, alice, "dropped only between the relay and its reader")
	if !waitFor(5*time.Second, func() bool { return relayHasID(t, w, 0, droppedID) }) {
		t.Fatal("dropped post did not reach the author's hub")
	}
	time.Sleep(100 * time.Millisecond)
	if holdsPost(t, bob, droppedID) {
		t.Fatal("reader ingested a message whose selected link drops every event")
	}
	if err := w.ApplyRelayCommand(RelayCommand{Operation: "drop", Hub: 0, PeerHub: 1}); err != nil {
		t.Fatalf("clear drop: %v", err)
	}
	afterClearID := posted(t, alice, "delivered after deterministic loss is cleared")
	if !waitFor(10*time.Second, func() bool { return holdsPost(t, bob, afterClearID) }) {
		t.Fatal("reader did not recover after dropEvery was cleared")
	}
}

func TestRelayFaultDropEveryCountsDeterministicallyPerDirection(t *testing.T) {
	f := newRelayFaults(make([]network.Relay, 2))
	f.drops[relayLink{from: 1, to: 0}] = 2
	conn := &relayFaultConn{faults: f, from: 1, to: 0}
	for i, want := range []bool{false, true, false, true} {
		if got := conn.drop("publish"); got != want {
			t.Fatalf("publish message %d drop = %v, want %v", i+1, got, want)
		}
	}
	if conn.drop("receive") {
		t.Fatal("first received message used the publish counter; want independent direction")
	}
	if !conn.drop("receive") {
		t.Fatal("second received message was not dropped by DropEvery=2")
	}
}

// TestRelayFault_DeadHomeDeliversThroughFriendRoute is ticket 03's
// acceptance leg in the fabric world: the reader's pinned home relay dies
// mid-session, the failover trigger degrades it (two failed dials inside
// the window), and delivery continues through the followed author's hub —
// a route the reader earned from the author's own kind:10002, not from
// bootstrap (which relay mode neuters, so nothing here can silently pass
// through the seed list).
func TestRelayFault_DeadHomeDeliversThroughFriendRoute(t *testing.T) {
	// Pin order: bob (the reader) on hub 0, alice (the author) on hub 1.
	// Killing hub 0 kills the reader's home, not the author's.
	w := relayFaultWorld(t, "bob", "alice")
	bob, alice := w.Persona("bob"), w.Persona("alice")
	followAcrossFaultLink(t, bob, alice)

	if err := w.ApplyRelayCommand(RelayCommand{Operation: "stop", Hub: 0, PeerHub: -1}); err != nil {
		t.Fatalf("stop: %v", err)
	}

	// The trigger: bob's dials to his dead home accumulate, and two inside
	// the window mark the relay degraded in the view — the same state the
	// planner's fallback tier reads.
	if !waitFor(15*time.Second, func() bool {
		return bob.stack.view.Health(bob.home.ID).Degraded
	}) {
		t.Fatal("dead home relay never degraded after repeated dial failures")
	}

	// The friend route carries the session: alice publishes to her own
	// hub, and bob — whose standing plan still names that hub — receives
	// the post without his home ever coming back.
	id := posted(t, alice, "delivered through the friend's hub while home is dead")
	if !waitFor(15*time.Second, func() bool { return holdsPost(t, bob, id) }) {
		t.Fatal("reader never received the post through the friend's relay")
	}

	// The failure discarded nothing healthy: the friend's hub is still in
	// the reader's plan (partial failure keeps the healthy remainder).
	_, posts := bob.stack.plan()
	if !hasID(posts, alice.home.ID) {
		t.Fatalf("friend route left the reader's plan during the outage (posts %v)", posts)
	}
}

func TestRelayFaultStopAndRestartUsesRetainedHub(t *testing.T) {
	w := relayFaultWorld(t, "alice", "bob")
	alice, bob := w.Persona("alice"), w.Persona("bob")
	followAcrossFaultLink(t, bob, alice)

	if err := w.ApplyRelayCommand(RelayCommand{Operation: "stop", Hub: 0, PeerHub: -1}); err != nil {
		t.Fatalf("stop: %v", err)
	}
	whileDownID := posted(t, alice, "locally saved while the hub is stopped")
	time.Sleep(100 * time.Millisecond)
	if relayHasID(t, w, 0, whileDownID) {
		t.Fatal("post reached stopped hub")
	}
	if holdsPost(t, bob, whileDownID) {
		t.Fatal("reader received a post while its selected hub was stopped")
	}

	if err := w.ApplyRelayCommand(RelayCommand{Operation: "reconnect", Hub: 0, PeerHub: -1}); err != nil {
		t.Fatalf("reconnect: %v", err)
	}
	afterRestartID := posted(t, alice, "published after the hub reconnects")
	if !waitFor(15*time.Second, func() bool { return relayHasID(t, w, 0, afterRestartID) }) {
		t.Fatal("author never redialed restarted hub")
	}
	if !waitFor(15*time.Second, func() bool { return holdsPost(t, bob, afterRestartID) }) {
		t.Fatal("reader's live subscription never re-stood after hub restart")
	}
}

func TestRelayFaultPartitionIsSelectiveAndHeals(t *testing.T) {
	w := relayFaultWorld(t, "alice", "bob", "carol")
	alice, bob, carol := w.Persona("alice"), w.Persona("bob"), w.Persona("carol")
	followAcrossFaultLink(t, bob, alice)
	followAcrossFaultLink(t, carol, alice)

	if err := w.ApplyRelayCommand(RelayCommand{Operation: "partition", Hub: 0, PeerHub: 1}); err != nil {
		t.Fatalf("partition: %v", err)
	}
	partitionedID := posted(t, alice, "visible across healthy topology during partition")
	if !waitFor(15*time.Second, func() bool { return holdsPost(t, carol, partitionedID) }) {
		t.Fatal("unrelated healthy reader did not receive post during partition")
	}
	if holdsPost(t, bob, partitionedID) {
		t.Fatal("reader on the partitioned link received the post")
	}
	if err := w.ApplyRelayCommand(RelayCommand{Operation: "heal"}); err != nil {
		t.Fatalf("heal: %v", err)
	}
	if !waitFor(15*time.Second, func() bool { return holdsPost(t, bob, partitionedID) }) {
		t.Fatal("partitioned reader did not recover stored relay history after heal")
	}
}
