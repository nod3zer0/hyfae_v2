package hyfsim

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rendezvous"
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

// TestRelayFabric_OwnRelayListReachesTheHub pins ticket 01's leg in the
// fabric world: a relay-mode persona's boot must publish her advertised
// relay set (kind 10002) onto her pinned hub, not merely stand the
// machinery. Ticket 07's 2026-11-02 milestone run measured 615 turns of
// zero 10002s because the sim seeded no store relay row for the leg to
// advertise — peers' views were live while the NIP-65 directory stayed
// empty, and with it the referral traffic the directory feeds. Both
// reads the ticket 07 analyzer makes are pinned here: the stage (the
// emitted counter) and the delivery (stored on the hub).
func TestRelayFabric_OwnRelayListReachesTheHub(t *testing.T) {
	cfg := &Config{
		Net:      "relay",
		Relays:   1,
		Personas: []PersonaConfig{{Name: "mira"}},
	}
	w, err := NewWorld(cfg, t.TempDir())
	if err != nil {
		t.Fatalf("NewWorld: %v", err)
	}
	defer w.Shutdown()
	mira := w.Persona("mira")
	if mira.netState == nil {
		t.Fatal("mira stands no recorder — the catchup install regressed")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	hub := w.fabric.live[0]
	for {
		staged := mira.netState.Snapshot(context.Background()).Counters.Emitted.RelayLists
		stored, err := hub.Count(ctx, nostr.Filter{
			Kinds:   []int{rendezvous.KindRelayList},
			Authors: []string{mira.Pubkey()},
		})
		if err != nil {
			t.Fatalf("hub count: %v", err)
		}
		if staged > 0 && stored > 0 {
			break
		}
		if ctx.Err() != nil {
			t.Fatalf("mira's relay list never published: staged=%d stored=%d (the store-row seed regressed)", staged, stored)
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
	ghost := &Config{Personas: []PersonaConfig{{Name: "a"}}, Net: "relay",
		RelayPins: map[string]int{"nobody": 0}}
	if err := ghost.Validate(); err == nil || !strings.Contains(err.Error(), "relayPin") {
		t.Fatalf("relayPin on unknown persona: Validate error = %v, want it to name relayPin", err)
	}
	oob := &Config{Personas: []PersonaConfig{{Name: "a"}}, Net: "relay",
		RelayPins: map[string]int{"a": 5}}
	if err := oob.Validate(); err == nil || !strings.Contains(err.Error(), "outside") {
		t.Fatalf("relayPin hub out of range: Validate error = %v, want it to name the fabric bound", err)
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

// TestRelayDefaultTopologyTemplate parses the shipped default topology
// (cmd/hyfsim/relaydefault.yaml) through the real loader: it must be a
// valid 3-hub relay config over the factcheck cast, and the bridge
// pins must actually make some seed follow edge cross hubs — a
// topology where everyone follows their own hub measures nothing.
func TestRelayDefaultTopologyTemplate(t *testing.T) {
	cfg, err := LoadConfig(filepath.Join("..", "..", "cmd", "hyfsim", "relaydefault.yaml"))
	if err != nil {
		t.Fatalf("relaydefault.yaml: %v", err)
	}
	if !cfg.relayMode() || cfg.relayCount() != 3 {
		t.Fatalf("template is not a 3-hub relay config (net=%q relays=%d)", cfg.Net, cfg.Relays)
	}
	if len(cfg.Personas) != 50 {
		t.Fatalf("template cast = %d personas, want the factcheck cast's 50", len(cfg.Personas))
	}
	hubOf := func(name string) int {
		for i := range cfg.Personas {
			if personaName(cfg, i) == name {
				if h, ok := cfg.RelayPins[name]; ok {
					return h
				}
				return i % cfg.relayCount()
			}
		}
		t.Fatalf("seedFollow references persona %q absent from the cast", name)
		return -1
	}
	if h := hubOf("petr"); h != 2 {
		t.Fatalf("bridge persona petr pinned to hub %d, want 2", h)
	}
	crossing := 0
	for _, edge := range cfg.SeedFollows {
		if hubOf(edge[0]) != hubOf(edge[1]) {
			crossing++
		}
	}
	if crossing == 0 {
		t.Fatal("no seed follow edge crosses hubs: the default topology never exercises cross-relay delivery")
	}
}

// TestFabricHomeForPins pins the ticket-02 topology rule: a named pin
// places that persona on its hub, everyone else round-robins.
func TestFabricHomeForPins(t *testing.T) {
	f, err := startRelayFabric(3)
	if err != nil {
		t.Fatalf("startRelayFabric: %v", err)
	}
	defer f.Close()
	cfg := &Config{Net: "relay", Relays: 3, RelayPins: map[string]int{"bridgey": 2}}
	if got := f.homeFor(cfg, "bridgey", 0); got.ID != f.relays[2].ID {
		t.Fatalf("pinned persona home = %s, want hub 2 (%s)", got.ID, f.relays[2].ID)
	}
	if got := f.homeFor(cfg, "unpinned", 1); got.ID != f.relays[1].ID {
		t.Fatalf("unpinned persona home = %s, want round-robin hub 1 (%s)", got.ID, f.relays[1].ID)
	}
}

// TestRelayFabric_ReportSection is ticket 02's second test: a scripted
// run over the fabric renders the relay section with populated hub
// ledgers, follow-driven coverage, and lag numbers that are sane
// (never-sighted reads -1, sighted reads non-negative).
func TestRelayFabric_ReportSection(t *testing.T) {
	cfg := &Config{
		Net:          "relay",
		Relays:       2,
		MaxTurns:     4,
		TurnInterval: 5 * time.Millisecond,
		// Snapshot on every boundary so the crossings section has
		// sightings to measure lag against even in a four-turn run.
		SnapshotEvery: 1,
		Personas: []PersonaConfig{
			{Name: "alice", Card: "relay report test", Script: []ScriptedAction{
				{Module: "post", Op: "create", Request: jsonBytes(t,
					map[string]any{"content": "alice hub-side post", "tags": []string{"sim"}})},
			}},
			{Name: "bob", Card: "relay report test", Script: []ScriptedAction{
				{Module: "post", Op: "create", Request: jsonBytes(t,
					map[string]any{"content": "bob hub-side post", "tags": []string{"sim"}})},
			}},
		},
		SeedFollows: [][2]string{{"alice", "bob"}, {"bob", "alice"}},
	}
	runDir := t.TempDir()
	world, driver, log, err := PrepareRun(RunConfig{Config: cfg, RunDir: runDir})
	if err != nil {
		t.Fatalf("PrepareRun: %v", err)
	}
	driver.Run(context.Background())
	// The report reads live stores — write it before the shutdown.
	if err := WriteReport(context.Background(), world, cfg, runDir); err != nil {
		t.Fatalf("WriteReport: %v", err)
	}
	ShutdownRun(world, log)

	b, err := os.ReadFile(filepath.Join(runDir, "metrics.json"))
	if err != nil {
		t.Fatalf("read metrics: %v", err)
	}
	var m Metrics
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("unmarshal metrics: %v", err)
	}
	if m.Relay == nil {
		t.Fatal("metrics.relay nil on a net: relay run")
	}
	if len(m.Relay.Hubs) != 2 {
		t.Fatalf("relay hubs = %d, want the configured 2", len(m.Relay.Hubs))
	}
	// Each persona posted on its own hub (round-robin: alice hub 0,
	// bob hub 1), so every hub's ledger shows at least one post.
	for _, h := range m.Relay.Hubs {
		if h.Posts < 1 {
			t.Fatalf("hub %s ledger shows %d posts, want at least 1 — a persona's own publish never reached its pinned hub", h.URL, h.Posts)
		}
	}
	// Follow-driven coverage: alice follows bob, whose seeded outbox
	// fact the view still holds at report time — her full audience is
	// addressable.
	cov, ok := m.Relay.Coverage["alice"]
	if !ok {
		t.Fatal("no coverage entry for alice")
	}
	if cov.TotalFollows != 1 || cov.ReachableFollows != 1 {
		t.Fatalf("alice coverage = %d/%d, want 1/1 — the seeded outbox fact did not reach the coverage read",
			cov.ReachableFollows, cov.TotalFollows)
	}
	// Cross-hub lag sanity: -1 (never sighted) or >= 0 (sighting turn
	// minus authoring turn). The scripted run may or may not snapshot
	// between publish and sighting — both readings are honest, a
	// negative lag is not.
	for _, cr := range m.Relay.Crossings {
		for viewer, lag := range cr.LagByViewer {
			if lag < -1 {
				t.Fatalf("post %s viewer %s lag = %d, want -1 or >= 0", cr.Post[:8], viewer, lag)
			}
		}
	}

	md, err := os.ReadFile(filepath.Join(runDir, "report.md"))
	if err != nil {
		t.Fatalf("read report: %v", err)
	}
	if !strings.Contains(string(md), "## Relay fabric") {
		t.Fatal("report.md missing the relay section")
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
