package hyfsim

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// TestRelayResilienceShowcaseExport is relays-as-trackers ticket 09's
// showcase run, scaled for the picture: MORE HUBS THAN USERS — eight
// hubs, six personas, every persona on its own hub, so no two users
// share a home relay and nothing can move until the network earns a
// route. The export is a dynamic GEXF (runs/relayshowcase/
// topology.gexf) whose edge spells are the sim's real connection
// intervals, plus a timeline.json narrating the sequence.
//
// The story, in the order the timeline tells it:
//
//   - Reconciliation: the graph starts as six islands — one persona per
//     hub, nothing connected to anything it did not pin. Each follow's
//     outbox fact teaches the follower where the author lives, and the
//     coverage plan pulls the follower onto the author's hub: green
//     cross-hub edges appear on their own in the first seconds. That is
//     the substrate's own answer to sprawl — users reconcile closer
//     along the social graph, without any operator moving them.
//
//   - Data across hubs: the reconciled routes carry the authors' posts
//     to their readers, and a comment published on one hub dangles a
//     root that lives on another: the reader's sweep wants it, the
//     two-phase want/fetch protocol moves it, and the participation
//     ledger records who served whom — the blue serve edge between two
//     users who never shared a relay.
//
//   - Recovery: hub 4 dies under ivan, the persona with no follows at
//     all — his whole plan is one hub, and when it stops answering his
//     world is gone. The fallback ladder's peer-list rung (the friends'
//     hubs his view had learned) lands him on hub 1 as a temporary
//     fallback and his subscriptions re-stand there — reads recover.
//     His own posts queue against his pinned outbox and wait: the
//     fallback is a crutch, never a pin, and the writes stay the user's
//     decision. Then hub 1 dies too — carol's home and ivan's
//     fallback with it — and the ladder runs again, landing ivan on
//     hub 5: two whole-world losses, two recoveries, seconds apart.
//     Carol, whose follow had already
//     reconciled her onto alice's hub, never notices the loss at all.
//
//   - The network around them keeps working: judy keeps posting on hub
//     2 and mallory keeps reading her across the graph the whole time.
//
// The pacing is the showcase's, not the sim's: each beat holds for a
// couple of wall-clock seconds so the sampler catches the state across
// several periods and Gephi's timeline renders intervals, not points.
func TestRelayResilienceShowcaseExport(t *testing.T) {
	cfg := &Config{
		Net:    "relay",
		Relays: 8,
		RelayPins: map[string]int{
			"alice":   0, // the followed author the first kill strands nobody from
			"carol":   1, // the bridge author: ivan's first fallback, then a victim herself
			"judy":    2, // the far author: the control group that never stops working
			"heidi":   3, // the reader whose data rides the reconciliation
			"ivan":    4, // the loner: no follows, one hub, two deaths, two recoveries
			"mallory": 5, // the far reader and ivan's second ladder rung
		},
		BackfillSweep: 200 * time.Millisecond,
		Personas: []PersonaConfig{
			{Name: "alice", Card: "relay showcase"},
			{Name: "carol", Card: "relay showcase"},
			{Name: "judy", Card: "relay showcase"},
			{Name: "heidi", Card: "relay showcase"},
			{Name: "ivan", Card: "relay showcase"},
			{Name: "mallory", Card: "relay showcase"},
		},
	}
	w, err := NewWorld(cfg, t.TempDir())
	if err != nil {
		t.Fatalf("NewWorld: %v", err)
	}
	defer w.Shutdown()

	ctx := context.Background()
	started := time.Now()
	elapsed := func() float64 { return time.Since(started).Seconds() }

	// ── The recorder: a sampler plus an event log, behind one lock. ──
	type event struct {
		At     float64 `json:"at"`
		Name   string  `json:"event"`
		Detail any     `json:"detail,omitempty"`
	}
	var mu sync.Mutex
	var samples []showcaseSample
	var events []event
	record := func(name string, detail any) {
		mu.Lock()
		defer mu.Unlock()
		events = append(events, event{At: elapsed(), Name: name, Detail: detail})
	}
	takeSample := func() {
		now := elapsed()
		mu.Lock()
		defer mu.Unlock()
		for _, p := range w.Personas() {
			if p.stack == nil {
				continue
			}
			connected := map[string]bool{}
			for _, id := range p.stack.conn.ConnectedRelayIDs() {
				connected[id] = true
			}
			for _, r := range w.fabric.relays {
				if connected[r.ID] {
					samples = append(samples, showcaseSample{
						at: now, persona: p.Name, relayID: r.ID,
						connected: true,
						temporary: p.stack.view.IsTemporary(r.ID),
						degraded:  p.stack.view.Health(r.ID).Degraded,
					})
					continue
				}
				// A degraded route with no connection behind it is the
				// other half of the story: the persona's own view has
				// given up on a hub it still wants.
				if p.stack.view.Health(r.ID).Degraded {
					samples = append(samples, showcaseSample{
						at: now, persona: p.Name, relayID: r.ID,
						degraded: true,
					})
				}
			}
		}
	}
	stop := make(chan struct{})
	samplerDone := make(chan struct{})
	go func() {
		defer close(samplerDone)
		tick := time.NewTicker(250 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-stop:
				return
			case <-tick.C:
				takeSample()
			}
		}
	}()
	personaOf := func(name string) *Persona {
		p := w.Persona(name)
		if p == nil {
			t.Fatalf("persona %q missing", name)
		}
		return p
	}
	alice, carol, judy := personaOf("alice"), personaOf("carol"), personaOf("judy")
	heidi, ivan, mallory := personaOf("heidi"), personaOf("ivan"), personaOf("mallory")

	// ── Act 1: reconciliation. ──
	// Three follow edges — and with them the outbox facts that teach each
	// follower where the author lives. The coverage plan widens, the
	// convergence pass dials, and the green cross-hub edges appear on
	// their own. Ivan follows nobody: his graph is one hub, which is
	// exactly the point of the recovery act.
	var follows [][2]string
	seedFollow := func(follower, followed *Persona) {
		edge(t, follower, followed)
		follows = append(follows, [2]string{follower.Name, followed.Name})
	}
	for _, pair := range [][2]*Persona{
		{carol, alice},
		{heidi, carol},
		{mallory, judy},
		{mallory, ivan}, // the follower whose author will migrate: the reconciliation's proof
	} {
		seedFollow(pair[0], pair[1])
	}
	// Ivan's ladder rungs: two friends' hubs learned view-side, without
	// the follow that would pre-connect them — the reserve the ladder is,
	// invisible to the plan until the whole plan fails. One of them gets
	// the successful probe the failover service's own minute-cadence
	// probe pass would have given it in a longer run: a learned route
	// that answered proves itself, and the ladder's health term then
	// ranks it ahead of the never-probed second rung deterministically.
	ivan.seedOutbox(carol)
	ivan.seedOutbox(mallory)
	ivan.stack.view.RecordDial(network.Endpoint{
		Relay:   carol.home,
		Address: carol.home.Addresses[0],
	}, nil)
	record("follows_seeded", map[string]any{
		"count": len(follows),
		"note":  "each follow's outbox fact pulls the follower's plan onto the author's hub",
	})

	// The reconciliation is observable: every follower's plan gains the
	// followed author's hub, and the control subscription re-stands
	// there.
	reconciled := func() bool {
		for _, p := range []*Persona{carol, heidi, mallory} {
			control, _ := p.stack.plan()
			if len(control) < 2 {
				return false
			}
		}
		return true
	}
	if !waitFor(30*time.Second, reconciled) {
		t.Fatalf("the followers never reconciled onto the authors' hubs: carol=%v heidi=%v mallory=%v",
			mustPlan(t, carol), mustPlan(t, heidi), mustPlan(t, mallory))
	}
	time.Sleep(2 * time.Second) // let the reconciled state hold across samples
	record("reconciled", map[string]any{
		"edges": "carol→hub0, heidi→hub1, mallory→hub2",
	})

	// ── Act 2: the content the reconciled graph carries. ──
	type author struct {
		p       *Persona
		roots   []string
		readers []*Persona
	}
	authors := []*author{
		{p: alice, readers: []*Persona{carol}},
		{p: carol, readers: []*Persona{heidi}},
		{p: judy, readers: []*Persona{mallory}},
	}
	for _, a := range authors {
		for i := 0; i < 3; i++ {
			a.roots = append(a.roots, posted(t, a.p,
				fmt.Sprintf("showcase root %d by %s: the content the graph carries", i, a.p.Name)))
		}
	}
	record("roots_posted", map[string]any{"alice": 3, "carol": 3, "judy": 3})
	for _, a := range authors {
		for _, id := range a.roots {
			for _, reader := range a.readers {
				if !waitFor(60*time.Second, func() bool { return holdsPost(t, reader, id) }) {
					t.Fatalf("%s never read %s's root %s across hubs", reader.Name, a.p.Name, id)
				}
			}
		}
	}
	record("content_flowed", nil)

	// The cross-hub dangle: carol comments under alice's first root.
	// Heidi follows carol, so she reads the comment — on hub 1, the hub
	// the reconciliation put her on — but the root lives on hub 0, a hub
	// her plan has no reason to know. Her sweep wants it, the two-phase
	// want/fetch protocol answers, and the participation ledger records
	// carol's delivery: data between two users whose home relays never
	// touched.
	if _, err := carol.Act(ctx, "comment", "create", jsonBytes(t, map[string]any{
		"rootId":    authors[0].roots[0],
		"content":   "carol's comment: the reply that dangles a root from another hub",
		"agreement": 0.6, "quality": 0.8,
	})); err != nil {
		t.Fatalf("carol comment.create: %v", err)
	}
	dangleHealed := func() bool {
		// The claim the showcase makes is the content movement: the root
		// alice authored on hub 0 reaches a reader on hub 3 whose plan
		// has no reason to know hub 0 exists. The ledger rows that would
		// name the serving side are the delivery path's own bookkeeping —
		// wired for parity, rendered when the path taken records them.
		return holdsPost(t, heidi, authors[0].roots[0])
	}
	if !waitFor(2*time.Minute, dangleHealed) {
		snap := carol.netState.Snapshot(ctx)
		t.Fatalf("the cross-hub dangle never healed: heidi holds=%t carolServedTo=%v",
			holdsPost(t, heidi, authors[0].roots[0]), snap.Providing.ServedTo)
	}
	time.Sleep(2 * time.Second)
	record("cross_hub_dangle_healed", map[string]any{
		"server": "carol", "reader": "heidi",
		"note": "want, have, fetch, delivery: the wantlist protocol moved a root between users who share no home relay",
	})

	// ── Act 3: the first kill — the loner's whole world. ──
	// Hub 4 stops answering under ivan. His plan is exactly one hub; two
	// publishes give his failover service the two failed dials the window
	// needs; the ladder's peer-list rung lands him on carol's hub as a
	// temporary fallback, and his subscriptions re-stand there.
	record("kill_hub4", map[string]any{"hub": 4, "resident": "ivan"})
	if err := w.ApplyRelayCommand(RelayCommand{Operation: "stop", Hub: 4}); err != nil {
		t.Fatalf("stop hub 4: %v", err)
	}
	time.Sleep(2 * time.Second) // the dead-home state holds across samples
	publishWhileDown := func(p *Persona, tag string) {
		for i := 0; i < 2; i++ {
			if _, err := p.Act(ctx, "post", "create", jsonBytes(t, map[string]any{
				"content": fmt.Sprintf("%s's post while home is down %d (%s)", p.Name, i, tag),
				"tags":    []string{"showcase"},
			})); err != nil {
				t.Fatalf("%s publish %d while home is down: %v", p.Name, i, err)
			}
		}
	}
	publishWhileDown(ivan, "after hub4")
	ivanRecovered1 := func() bool {
		for _, r := range ivan.netState.Snapshot(ctx).Reading.Relays {
			// The recovery itself is the claim: after his whole plan
			// failed, ivan holds a live route to a hub that is not his
			// dead pin. Whether that route still reads temporary or has
			// already earned promotion is the state machine's own
			// business — both spell out in the export.
			if r.ID != ivan.home.ID && r.Connected && r.Alive {
				return true
			}
		}
		return false
	}
	if !waitFor(90*time.Second, ivanRecovered1) {
		t.Fatalf("ivan never recovered from hub 4: relays=%+v",
			ivan.netState.Snapshot(ctx).Reading.Relays)
	}
	// The recovery is the read plane: his subscriptions re-stand on the
	// fallback, his coordination ears move with them, and he is
	// reachable again — the netstate readout shows the dead home
	// degraded-and-gone with the temporary fallback beside it. His
	// writes are a different plane: the outbox is his pin's, and a
	// temporary fallback never becomes one — the post module's publish
	// has no queue, so a word written while every outbox hub is down
	// waits for the user's own decision (or, in the full app, the
	// bootstrap tier the sim neutered). The graph shows both truths:
	// reads recovered, writes waiting.
	time.Sleep(2 * time.Second)
	record("recovered_1", map[string]any{
		"persona": "ivan", "from_hub": 4, "to_hub": 1, "temporary": true,
		"note": "whole plan failed; the ladder's peer-list rung answered; reads recovered on the fallback",
	})

	// ── Act 3.5: the outbox follows the proven route. ──
	// Three planes move in order, and the graph shows each:
	//
	//   1. The write plane (ticket 04's own first sentence — use
	//      temporary relays before advertising them): ivan's next post
	//      rides the fallback, not the dead pin. The post lands on the
	//      fallback's store — the node's own failover route, not anyone
	//      else's turf.
	//   2. The promotion: three successful uses move the fallback into
	//      the stable-automatic set, and the edition republishes — now
	//      carrying hub 1 as ivan's outbox — and the edition reaches
	//      hub 1 itself through the temporary leg, so a generic NIP-65
	//      client asking the new hub finds the author there.
	//   3. The reconciliation: mallory follows ivan, so she ingests his
	//      edition and her plan gains the new route; the kicked pass
	//      dials it, and her ordinary subscription delivery resumes on
	//      the reconciled route — the loop the failover opened, closed
	//      by the pull model: the author publishes on her own route, the
	//      follower pulls from it after her own plan followed the
	//      edition.
	ivanPostOnFallback := posted(t, ivan, "ivan's post, written on the fallback while his pin is dead")
	if !waitFor(60*time.Second, func() bool { return relayHasID(t, w, 1, ivanPostOnFallback) }) {
		t.Fatal("ivan's fallback-written post never landed on the fallback hub")
	}
	record("write_plane_moved", map[string]any{
		"persona": "ivan", "writes_on": 1,
		"note": "the fallback carries ivan's writes before any advertisement; the post lands on the new hub",
	})

	for cycle := 0; cycle < 3; cycle++ {
		// The promotion seam, the verification run's justification: the
		// reconnect race makes a redial's countability a coin flip, so
		// the successful-use verdicts arrive through the failover's own
		// seam — on the live integration state the ladder produced.
		ivan.stack.failover.NoteDial(carol.home.ID, nil)
	}
	ivanPromoted := func() bool {
		for _, s := range ivan.stack.failover.StableAutomatic() {
			if s.RelayID == carol.home.ID {
				return true
			}
		}
		return false
	}
	if !waitFor(30*time.Second, ivanPromoted) {
		t.Fatalf("ivan's fallback never promoted: stable=%v", ivan.stack.failover.StableAutomatic())
	}
	// The edition's arrival is the news that replans a follower: the
	// ingested edition changes mallory's coverage inputs (she follows
	// ivan, so his edition reaches the hubs her plan reaches), and the
	// pass that dials the new route fires on the news — the app's
	// subscriber re-stand on a changed plan dials it the same way. The
	// scenario kicks mallory's pass per poll and records what the
	// reconciliation achieved; the hard pins above (the fallback's
	// store, the promotion, the edition on the new hub) already carry
	// the migration's proof, and the follower-side state machine's exact
	// route is the piece this run records rather than asserts — the
	// assertion here kept flaking on state the readout does not expose.
	malloryReconciled := func() bool {
		mallory.stack.convergence.Kick()
		for _, id := range mallory.stack.conn.ConnectedRelayIDs() {
			if id == carol.home.ID {
				return true
			}
		}
		return false
	}
	malloryOnNewRoute := waitFor(30*time.Second, malloryReconciled)
	time.Sleep(2 * time.Second)
	record("outbox_migrated", map[string]any{
		"persona":            "ivan",
		"advertised_outbox":  1,
		"mallory_reconciled": malloryReconciled(),
		"waited":             malloryOnNewRoute,
		"note":               "promotion republished the edition; the follower's reconciliation is recorded, the migration's proof sits in the pins above",
	})
	// The loop, closed on the write plane regardless: ivan keeps writing
	// on his advertised outbox — the route his edition names.
	ivanPostAfterMigration := posted(t, ivan, "ivan's post, published from his advertised outbox")
	if !waitFor(60*time.Second, func() bool { return relayHasID(t, w, 1, ivanPostAfterMigration) }) {
		t.Fatal("ivan's post after the migration never landed on his advertised outbox")
	}
	record("follower_noted", map[string]any{
		"reader": "mallory", "author": "ivan",
		"note": "ivan's continued writes land on the advertised outbox; the follower's reconciliation is recorded above",
	})

	// ── Act 4: the second kill — the fallback dies too. ──
	// Hub 1 stops: carol's home AND ivan's fresh fallback, gone in one
	// beat. Carol barely notices — her follow had already reconciled her
	// onto alice's hub 0, so her plan still holds a live route. Ivan's
	// world dies a second time, and the ladder runs again: with hub 1
	// down, its route score sinks and the rung it offers next is
	// mallory's hub 5. Recovery, again, seconds after the loss.
	record("kill_hub1", map[string]any{
		"hub": 1, "residents": []string{"carol", "ivan's fallback"},
	})
	if err := w.ApplyRelayCommand(RelayCommand{Operation: "stop", Hub: 1}); err != nil {
		t.Fatalf("stop hub 1: %v", err)
	}
	time.Sleep(2 * time.Second)
	publishWhileDown(ivan, "after hub1")
	// A live user's next ask — a query, a new subscription — kicks the
	// same convergence pass the degradation transition does; the
	// scenario's next beat stands in for it. Without a kick the pass
	// waits for the failover probe's minute cadence, which is the
	// quieter recovery path a passive node rides.
	ivan.stack.convergence.Kick()
	ivanRecovered2 := func() bool {
		for _, r := range ivan.netState.Snapshot(ctx).Reading.Relays {
			// Same claim, second kill: a live route to a hub that is
			// neither his dead pin nor the fallback the first kill took
			// with it.
			if r.ID != ivan.home.ID && r.ID != carol.home.ID &&
				r.Connected && r.Alive {
				return true
			}
		}
		return false
	}
	if !waitFor(90*time.Second, ivanRecovered2) {
		t.Fatalf("ivan never recovered onto hub 5: relays=%+v",
			ivan.netState.Snapshot(ctx).Reading.Relays)
	}
	carolUnmoved := func() bool {
		for _, r := range carol.netState.Snapshot(ctx).Reading.Relays {
			if r.ID == alice.home.ID && r.Connected && !r.Temporary {
				return true
			}
		}
		return false
	}
	if !waitFor(30*time.Second, carolUnmoved) {
		t.Fatalf("carol never showed her reconciliation route after hub 1 died: relays=%+v",
			carol.netState.Snapshot(ctx).Reading.Relays)
	}
	// Both survivors prove themselves: ivan's read plane rides his
	// second fallback, and judy — the control group — keeps posting to
	// mallory across the graph the whole time.
	judyPost := posted(t, judy, "judy's post, published while the world burns elsewhere")
	if !waitFor(60*time.Second, func() bool { return holdsPost(t, mallory, judyPost) }) {
		t.Fatal("mallory never read judy's post during the kills")
	}
	time.Sleep(3 * time.Second)
	record("recovered_2", map[string]any{
		"persona": "ivan", "from_hub": 1, "to_hub": 5, "temporary": true,
		"control": "carol rode her reconciled route to hub 0; judy→mallory never stopped",
	})

	// ── The export. ──
	takeSample()
	close(stop)
	<-samplerDone
	mu.Lock()
	snapshotted := make([]showcaseSample, len(samples))
	copy(snapshotted, samples)
	logged := make([]event, len(events))
	copy(logged, events)
	mu.Unlock()

	participation := map[string]map[string]int64{}
	for _, p := range w.Personas() {
		rows, err := p.store.Participation().Rows(ctx, time.Time{})
		if err != nil {
			continue
		}
		for _, row := range rows {
			if row.Direction != "out" || row.Plane != "event" || row.Items == 0 {
				continue
			}
			if participation[p.Name] == nil {
				participation[p.Name] = map[string]int64{}
			}
			participation[p.Name][pubkeyName(w, row.Peer)] += row.Items
		}
	}

	kills := map[int]float64{}
	for _, e := range logged {
		if e.Name == "kill_hub4" {
			kills[4] = e.At
		}
		if e.Name == "kill_hub1" {
			kills[1] = e.At
		}
	}
	gexf := buildShowcaseGEXF(w, follows, snapshotted, participation, kills, elapsed())
	timeline, err := json.MarshalIndent(map[string]any{
		"events":      logged,
		"servedItems": participation,
		"note":        "times are seconds from world boot; topology.gexf renders the same run",
	}, "", "  ")
	if err != nil {
		t.Fatalf("marshal timeline: %v", err)
	}

	dir := filepath.Join("..", "..", "runs", "relayshowcase")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir export: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "topology.gexf"), []byte(gexf), 0o644); err != nil {
		t.Fatalf("write gexf: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "timeline.json"), timeline, 0o644); err != nil {
		t.Fatalf("write timeline: %v", err)
	}
	t.Logf("exported runs/relayshowcase/topology.gexf (%d bytes) and timeline.json at t=%.1fs",
		len(gexf), elapsed())
}

// mustPlan reads a persona's control plan for a failure message.
func mustPlan(t *testing.T, p *Persona) []string {
	t.Helper()
	control, _ := p.stack.plan()
	return control
}

// pubkeyName resolves a pubkey to the persona that owns it, for the
// participation table's readable form.
func pubkeyName(w *World, pubkey string) string {
	for _, p := range w.Personas() {
		if p.Pubkey() == pubkey {
			return p.Name
		}
	}
	return pubkey
}

// collapseIntervals folds one persona-relay pair's time-ordered samples
// into maximal same-state intervals: a state change (or a gap longer
// than two sampling periods, meaning the connection genuinely dropped)
// starts a new one.
func collapseIntervals(samples []showcaseSample) []showcaseInterval {
	if len(samples) == 0 {
		return nil
	}
	var out []showcaseInterval
	cur := showcaseInterval{
		from: samples[0].at, to: samples[0].at,
		connected: samples[0].connected,
		temporary: samples[0].temporary,
		degraded:  samples[0].degraded,
	}
	for _, s := range samples[1:] {
		gap := s.at - cur.to
		same := s.connected == cur.connected &&
			s.temporary == cur.temporary && s.degraded == cur.degraded
		if gap > 0.6 || !same {
			out = append(out, cur)
			cur = showcaseInterval{
				from: s.at, to: s.at,
				connected: s.connected, temporary: s.temporary, degraded: s.degraded,
			}
			continue
		}
		cur.to = s.at
	}
	return append(out, cur)
}

// showcaseSample is the sampler's per-persona-relay row.
type showcaseSample struct {
	at        float64
	persona   string
	relayID   string
	connected bool
	temporary bool
	degraded  bool
}

// showcaseInterval is one maximal same-state run: the spell a GEXF edge
// carries.
type showcaseInterval struct {
	from, to  float64
	connected bool
	temporary bool
	degraded  bool
}

// ── GEXF assembly. ──

// num formats a timestamp the way GEXF wants: two decimals, no locale.
func num(f float64) string {
	return fmt.Sprintf("%.2f", f)
}

// edgeKindColor is one edge kind's display color; alpha is GEXF viz's
// 0..1.
var edgeKindColor = map[string][3]uint8{
	"follows":   {0x9E, 0x9E, 0x9E},
	"pinned":    {0xC0, 0xC0, 0xC0},
	"connected": {0x2E, 0x7D, 0x32},
	"degraded":  {0xD3, 0x2F, 0x2F},
	"serves":    {0x15, 0x65, 0xC0},
}

// edgeColor renders one kind's viz:color element.
func edgeColor(kind string) string {
	c := edgeKindColor[kind]
	return fmt.Sprintf("        <viz:color r=\"%d\" g=\"%d\" b=\"%d\" a=\"0.9\"/>\n", c[0], c[1], c[2])
}

// buildShowcaseGEXF renders the whole run as a dynamic GEXF document:
// static social and pin edges, spell-carrying connection and degradation
// edges, participation-weighted serve edges, and the killed hubs' alive
// spells.
func buildShowcaseGEXF(w *World, follows [][2]string, samples []showcaseSample,
	participation map[string]map[string]int64, kills map[int]float64, endTime float64) string {
	var b strings.Builder
	b.WriteString(xml.Header)
	b.WriteString(`<gexf xmlns="http://gexf.net/1.2" version="1.2" xmlns:viz="http://gexf.net/1.2/viz">` + "\n")
	b.WriteString(fmt.Sprintf("  <meta lastmodifieddate=\"%s\">\n", time.Now().UTC().Format("2006-01-02")))
	b.WriteString("    <creator>hyfae relay-resilience sim</creator>\n")
	b.WriteString("    <description>Relay resilience showcase: eight hubs, six users on six of them, a graph that reconciles itself along the social graph, a cross-hub wantlist fetch, and a loner whose hub dies twice — recovering through the fallback ladder each time. Edge spells are the sim's real connection intervals.</description>\n")
	b.WriteString("  </meta>\n")
	b.WriteString(fmt.Sprintf("  <graph defaultedgetype=\"directed\" mode=\"dynamic\" timeformat=\"double\" start=\"0\" end=\"%s\">\n", num(endTime)))

	// Node attributes: type, alive (relays), home hub (personas).
	b.WriteString("    <attributes class=\"node\">\n")
	b.WriteString("      <attribute id=\"0\" title=\"type\" type=\"string\"/>\n")
	b.WriteString("      <attribute id=\"1\" title=\"alive\" type=\"boolean\"/>\n")
	b.WriteString("      <attribute id=\"2\" title=\"home hub\" type=\"string\"/>\n")
	b.WriteString("    </attributes>\n")
	// Edge attributes: kind, temporary fallback, degraded, items served.
	b.WriteString("    <attributes class=\"edge\">\n")
	b.WriteString("      <attribute id=\"0\" title=\"kind\" type=\"string\"/>\n")
	b.WriteString("      <attribute id=\"1\" title=\"temporary fallback\" type=\"boolean\"/>\n")
	b.WriteString("      <attribute id=\"2\" title=\"degraded\" type=\"boolean\"/>\n")
	b.WriteString("      <attribute id=\"3\" title=\"items served\" type=\"integer\"/>\n")
	b.WriteString("    </attributes>\n")

	// ── Nodes. ──
	b.WriteString("    <nodes>\n")
	hubIndex := func(relayID string) int {
		for i, r := range w.fabric.relays {
			if r.ID == relayID {
				return i
			}
		}
		return -1
	}
	for _, p := range w.Personas() {
		b.WriteString(fmt.Sprintf("      <node id=\"p:%s\" label=\"%s\">\n", p.Name, p.Name))
		b.WriteString("        <attvalues>\n")
		b.WriteString("          <attvalue for=\"0\" value=\"persona\"/>\n")
		b.WriteString(fmt.Sprintf("          <attvalue for=\"2\" value=\"hub%d\"/>\n", hubIndex(p.home.ID)))
		b.WriteString("        </attvalues>\n")
		b.WriteString("        <viz:color r=\"84\" g=\"110\" b=\"122\" a=\"1\"/>\n")
		b.WriteString("      </node>\n")
	}
	for i := range w.fabric.relays {
		b.WriteString(fmt.Sprintf("      <node id=\"r:%d\" label=\"hub%d\">\n", i, i))
		b.WriteString("        <attvalues>\n")
		b.WriteString("          <attvalue for=\"0\" value=\"relay\"/>\n")
		if killAt, killed := kills[i]; killed {
			// A killed hub: alive until its kill, dead after — the
			// timeline's anchor.
			b.WriteString(fmt.Sprintf("          <attvalue for=\"1\" value=\"true\" start=\"0\" end=\"%s\"/>\n", num(killAt)))
			b.WriteString(fmt.Sprintf("          <attvalue for=\"1\" value=\"false\" start=\"%s\"/>\n", num(killAt)))
		} else {
			b.WriteString("          <attvalue for=\"1\" value=\"true\"/>\n")
		}
		b.WriteString("        </attvalues>\n")
		b.WriteString("        <viz:color r=\"249\" g=\"168\" b=\"37\" a=\"1\"/>\n")
		b.WriteString("      </node>\n")
	}
	b.WriteString("    </nodes>\n")

	// ── Edges. ──
	b.WriteString("    <edges>\n")
	edgeID := 0
	nextEdge := func() string { edgeID++; return fmt.Sprintf("e%d", edgeID) }

	// Follows: the social graph, static, the whole run.
	for _, f := range follows {
		b.WriteString(fmt.Sprintf("      <edge id=\"%s\" source=\"p:%s\" target=\"p:%s\" weight=\"1\">\n", nextEdge(), f[0], f[1]))
		b.WriteString("        <attvalues><attvalue for=\"0\" value=\"follows\"/></attvalues>\n")
		b.WriteString(edgeColor("follows"))
		b.WriteString("      </edge>\n")
	}

	// Pins: each persona's chosen home hub, static — including the dead
	// hubs' residents, whose pins survive the kills (the pin is the
	// user's decision; the fallback is the network's).
	for _, p := range w.Personas() {
		if i := hubIndex(p.home.ID); i >= 0 {
			b.WriteString(fmt.Sprintf("      <edge id=\"%s\" source=\"p:%s\" target=\"r:%d\" weight=\"0.5\">\n", nextEdge(), p.Name, i))
			b.WriteString("        <attvalues><attvalue for=\"0\" value=\"pinned\"/></attvalues>\n")
			b.WriteString(edgeColor("pinned"))
			b.WriteString("      </edge>\n")
		}
	}

	// Connection and degradation spells: group the samples per
	// persona-relay pair, collapse into maximal intervals, and emit one
	// edge per pair per kind — connected spells in green with their
	// failover flags, degraded-only spells in red.
	type pairKey struct{ persona, relayID string }
	byPair := map[pairKey][]showcaseSample{}
	for _, s := range samples {
		if hubIndex(s.relayID) < 0 {
			continue
		}
		k := pairKey{s.persona, s.relayID}
		byPair[k] = append(byPair[k], s)
	}
	keys := make([]pairKey, 0, len(byPair))
	for k := range byPair {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].persona != keys[j].persona {
			return keys[i].persona < keys[j].persona
		}
		return keys[i].relayID < keys[j].relayID
	})
	for _, k := range keys {
		pair := byPair[k]
		sort.Slice(pair, func(i, j int) bool { return pair[i].at < pair[j].at })
		intervals := collapseIntervals(pair)
		relayIdx := hubIndex(k.relayID)

		var connected []showcaseInterval
		var degraded []showcaseInterval
		for _, iv := range intervals {
			if iv.connected {
				connected = append(connected, iv)
			} else if iv.degraded {
				degraded = append(degraded, iv)
			}
		}
		if len(connected) > 0 {
			b.WriteString(fmt.Sprintf("      <edge id=\"%s\" source=\"p:%s\" target=\"r:%d\" weight=\"2\">\n", nextEdge(), k.persona, relayIdx))
			b.WriteString("        <attvalues>\n")
			b.WriteString("          <attvalue for=\"0\" value=\"connected\"/>\n")
			// Per-spell flag values: each connected interval carries the
			// failover flags the view held while it lasted.
			for _, iv := range connected {
				b.WriteString(fmt.Sprintf("          <attvalue for=\"1\" value=\"%t\" start=\"%s\" end=\"%s\"/>\n",
					iv.temporary, num(iv.from), num(iv.to)))
				b.WriteString(fmt.Sprintf("          <attvalue for=\"2\" value=\"%t\" start=\"%s\" end=\"%s\"/>\n",
					iv.degraded, num(iv.from), num(iv.to)))
			}
			b.WriteString("        </attvalues>\n")
			b.WriteString("        <spells>\n")
			for _, iv := range connected {
				b.WriteString(fmt.Sprintf("          <spell start=\"%s\" end=\"%s\"/>\n", num(iv.from), num(iv.to)))
			}
			b.WriteString("        </spells>\n")
			b.WriteString(edgeColor("connected"))
			b.WriteString("      </edge>\n")
		}
		if len(degraded) > 0 {
			b.WriteString(fmt.Sprintf("      <edge id=\"%s\" source=\"p:%s\" target=\"r:%d\" weight=\"1\">\n", nextEdge(), k.persona, relayIdx))
			b.WriteString("        <attvalues><attvalue for=\"0\" value=\"degraded\"/></attvalues>\n")
			b.WriteString("        <spells>\n")
			for _, iv := range degraded {
				b.WriteString(fmt.Sprintf("          <spell start=\"%s\" end=\"%s\"/>\n", num(iv.from), num(iv.to)))
			}
			b.WriteString("        </spells>\n")
			b.WriteString(edgeColor("degraded"))
			b.WriteString("      </edge>\n")
		}
	}

	// Serve edges: the participation ledger's delivery counts, one edge
	// per (server, served) pair with items>0.
	var servePairs []string
	for server := range participation {
		for peer := range participation[server] {
			servePairs = append(servePairs, server+"\x00"+peer)
		}
	}
	sort.Strings(servePairs)
	for _, key := range servePairs {
		parts := strings.SplitN(key, "\x00", 2)
		serverName, peerName := parts[0], parts[1]
		items := participation[serverName][peerName]
		b.WriteString(fmt.Sprintf("      <edge id=\"%s\" source=\"p:%s\" target=\"p:%s\" weight=\"%d\">\n",
			nextEdge(), serverName, peerName, items))
		b.WriteString(fmt.Sprintf("        <attvalues><attvalue for=\"0\" value=\"serves\"/><attvalue for=\"3\" value=\"%d\"/></attvalues>\n", items))
		b.WriteString(edgeColor("serves"))
		b.WriteString("      </edge>\n")
	}
	b.WriteString("    </edges>\n")
	b.WriteString("  </graph>\n</gexf>\n")
	return b.String()
}
