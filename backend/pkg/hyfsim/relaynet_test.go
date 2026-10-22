package hyfsim

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// TestRelayFabric_CrossRelayDelivery is ticket 01's smoke: two personas
// on two real localrelay hubs, no FakeNetwork anywhere in the wiring,
// and a post that must cross the wire exactly once — through the
// authors-scoped subscription the follow replan stands on the followed
// author's home relay. Before the follow edge exists the post must not
// be in the reader's store; the absence is structural (the reader's
// node is not connected to, let alone subscribed at, the author's
// relay), not a race — the settle window below only proves the wait is
// long enough to notice a leak, not to cause one.
func TestRelayFabric_CrossRelayDelivery(t *testing.T) {
	cfg := &Config{
		Net:      "relay",
		Personas: []PersonaConfig{{Name: "alice"}, {Name: "bob"}},
	}
	w, err := NewWorld(cfg, t.TempDir())
	if err != nil {
		t.Fatalf("NewWorld: %v", err)
	}
	defer w.Shutdown()
	if !w.relayMode || w.fabric == nil {
		t.Fatal("world not in relay mode")
	}

	alice, bob := w.Persona("alice"), w.Persona("bob")
	if alice.home.ID == bob.home.ID {
		t.Fatalf("both personas pinned to %s: two personas over the default two relays must land on separate hubs", alice.home.ID)
	}

	ctx := context.Background()
	var created struct {
		Note struct {
			ID string `json:"id"`
		} `json:"note"`
	}
	resp, err := bob.Act(ctx, "post", "create",
		jsonBytes(t, map[string]any{"content": "a take that has to cross a relay", "tags": []string{"sim"}}))
	if err != nil {
		t.Fatalf("bob post.create: %v", err)
	}
	if err := json.Unmarshal(resp, &created); err != nil || created.Note.ID == "" {
		t.Fatalf("bob post response %s: %v", resp, err)
	}

	// No follow edge, no route: bob's post must stay out of alice's
	// store no matter how long the pumps run.
	time.Sleep(1500 * time.Millisecond)
	if n := heldBy(t, alice, bob.Pubkey()); n > 0 {
		t.Fatalf("bob's post reached alice before any follow edge existed (%d notes): the fabric delivered like a broadcast bus", n)
	}

	// The edge, seeded the way the harness will do it in a run: outbox
	// fact first, then the follow op whose OnFollowsChanged replan puts
	// bob's relay into the subscription plan.
	alice.seedOutbox(bob)
	if _, err := alice.Act(ctx, "follow", "add",
		jsonBytes(t, map[string]any{"pubkey": bob.Pubkey()})); err != nil {
		t.Fatalf("alice follow.add: %v", err)
	}

	// Through the sockets, with a generous deadline: subscribe dials
	// bob's hub and REQs since one minute ago synchronously inside the
	// replan, so arrival should be sub-second; the budget is slack, not
	// expectation.
	deadline := time.Now().Add(30 * time.Second)
	for {
		if held := heldIDs(t, alice, bob.Pubkey()); hasID(held, created.Note.ID) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("bob's post %s never reached alice's store over the relay fabric", created.Note.ID)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// TestConfigNetValidation pins the knob's vocabulary: a typo'd net fails
// at config load, not silently at boot.
func TestConfigNetValidation(t *testing.T) {
	bad := &Config{Personas: []PersonaConfig{{Name: "a"}}, Net: "real"}
	if err := bad.Validate(); err == nil || !strings.Contains(err.Error(), "net") {
		t.Fatalf("net: real: Validate error = %v, want it to name net", err)
	}
	ok := &Config{Personas: []PersonaConfig{{Name: "a"}}, Net: "relay", Relays: 3}
	if err := ok.Validate(); err != nil {
		t.Fatalf("net: relay config rejected: %v", err)
	}
	if got := ok.relayCount(); got != 3 {
		t.Fatalf("relayCount = %d, want the configured 3", got)
	}
	if got := (&Config{}).relayCount(); got != 2 {
		t.Fatalf("default relayCount = %d, want 2", got)
	}
}

// heldBy / heldIDs read what the persona's node actually received —
// the delivery assertion is about the store the pump feeds, never
// about what a feed would choose to surface.
func heldBy(t *testing.T, p *Persona, author string) int {
	return len(heldIDs(t, p, author))
}

func heldIDs(t *testing.T, p *Persona, author string) []string {
	t.Helper()
	notes, err := p.Store().Notes().ListByAuthor(context.Background(), author)
	if err != nil {
		t.Fatalf("list notes by author: %v", err)
	}
	var out []string
	for _, n := range notes {
		if n.Kind == 1 {
			out = append(out, n.ID)
		}
	}
	return out
}

func hasID(hay []string, needle string) bool {
	for _, s := range hay {
		if s == needle {
			return true
		}
	}
	return false
}

func jsonBytes(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return b
}
