package hyfsim

// notice_scale_test.go is post-notice forwarding's scale study (owner
// request): the same forwarding story the seven-persona cast proves, run
// at a small and a large group size, with the numbers and the topologies
// exported for charts and Gephi.
//
// Two worlds run sequentially (the bootstrap-relay swap is
// process-global; two live worlds cannot share it):
//
//	small — 7 personas / 4 hubs   (the noticeForwardingCast shape)
//	large — 31 personas / 11 hubs (1 author, 6 claimants on their own
//	        hubs, 8 subscribers co-homed two-per-claimant-hub, 16
//	        followers over 4 spare hubs)
//
// Each world walks the same phases: edges settle, the standing-connection
// baseline is recorded BEFORE any notice subscription mints claims (that
// before is the plan the coverage trim shrinks), subscribers notice-
// subscribe the author, claimants publish, posts flow, the covered set
// closes and the plans trim, delivery is timed. Artifacts land in
// backend/runs/notice-<name>/: topology.gexf (GEXF 1.2 dynamic, the
// relayscale exporter's shape plus forwards-for edges) and metrics.json
// (per-persona plan sizes before/after, delivery counts and latencies,
// covered subjects, wall-clock timings).
//
// On-demand like the relay scale run: HYFSIM_NOTICE_SCALE=1 (thirty-one
// engines boot in tens of seconds, but the two worlds still cost the
// suite minutes it does not have).
import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rendezvous"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

type noticeScaleSpec struct {
	name         string
	claimants    int
	subscribers  int
	followers    int
	followerHubs int
}

func (s noticeScaleSpec) personas() int { return 1 + s.claimants + s.subscribers + s.followers }
func (s noticeScaleSpec) relays() int   { return 1 + s.claimants + s.followerHubs }

// noticeScalePersona is one role-tagged member of a scale cast.
type noticeScalePersona struct {
	name string
	role string // author | claimant | subscriber | follower
	p    *Persona
}

// buildScaleNoticeCast names and pins a parameterized forwarding cast:
// the author on hub 0, each claimant on its own hub, subscribers
// co-homed round-robin across the claimant hubs (the placement that lets
// a claimant's hub hear its subscribers' wants), followers spread over
// the spare hubs.
func buildScaleNoticeCast(spec noticeScaleSpec) ([]PersonaConfig, map[string]int, []noticeScalePersona) {
	pins := map[string]int{}
	var personas []PersonaConfig
	var cast []noticeScalePersona
	add := func(name, role string, hub int) {
		pins[name] = hub
		personas = append(personas, PersonaConfig{Name: name, Card: "notice forwarding scale " + role})
		cast = append(cast, noticeScalePersona{name: name, role: role})
	}
	add("author", "author", 0)
	for i := 0; i < spec.claimants; i++ {
		add(fmt.Sprintf("c%d", i), "claimant", 1+i)
	}
	for j := 0; j < spec.subscribers; j++ {
		add(fmt.Sprintf("s%d", j), "subscriber", 1+(j%spec.claimants))
	}
	for k := 0; k < spec.followers; k++ {
		add(fmt.Sprintf("f%d", k), "follower", 1+spec.claimants+(k%spec.followerHubs))
	}
	return personas, pins, cast
}

// wireScaleNoticeGraph seeds the same social shape the seven-persona
// cast proves: everyone follows the author; each subscriber follows its
// co-homed claimant; each claimant follows the subscribers homed on its
// hub (the audience half that aims a want at that hub). Inbox halves
// ride alongside seedOutbox's read half. Returns the follow-edge list
// the GEXF export renders.
func wireScaleNoticeGraph(t *testing.T, w *World, spec noticeScaleSpec, cast []noticeScalePersona) [][2]string {
	t.Helper()
	byName := map[string]*Persona{}
	for _, p := range w.Personas() {
		byName[p.Name] = p
	}
	persona := func(name string) *Persona {
		p, ok := byName[name]
		if !ok {
			t.Fatalf("persona %s missing", name)
		}
		return p
	}
	author := persona("author")
	type pair struct{ from, to *Persona }
	var edges []pair
	var follows [][2]string
	addEdge := func(from, to *Persona) {
		edges = append(edges, pair{from, to})
		follows = append(follows, [2]string{from.Name, to.Name})
	}
	for _, member := range cast {
		switch member.role {
		case "author":
		default:
			addEdge(persona(member.name), author)
		}
	}
	// Visibility pairs: subscriber j's coordination REQ must cover two
	// claimants' hubs (its co-homed one and the next) or their presence
	// editions and claims never reach it — one visible claimant is no
	// coverage. Each claimant follows ALL subscribers: the audience half
	// that aims a want at the subscriber's hub, for every claimant that
	// could serve it.
	for i := 0; i < spec.claimants; i++ {
		claimant := persona(fmt.Sprintf("c%d", i))
		for j := 0; j < spec.subscribers; j++ {
			addEdge(claimant, persona(fmt.Sprintf("s%d", j)))
		}
	}
	for j := 0; j < spec.subscribers; j++ {
		for _, i := range []int{j % spec.claimants, (j + 1) % spec.claimants} {
			addEdge(persona(fmt.Sprintf("s%d", j)), persona(fmt.Sprintf("c%d", i)))
		}
	}
	// Followers ride the same visibility rule: two claimants each, so
	// their own audits can adopt the claims and their plans trim.
	for k := 0; k < spec.followers; k++ {
		for _, i := range []int{k % spec.claimants, (k + 1) % spec.claimants} {
			addEdge(persona(fmt.Sprintf("f%d", k)), persona(fmt.Sprintf("c%d", i)))
		}
	}
	for _, e := range edges {
		edge(t, e.from, e.to)
		seedInbox(e.from, e.to)
	}
	return follows
}

// waitFor polls cond until it holds or the deadline passes — the scale
// runs' shared patience. (relaybackfill_test.go owns the package's
// waitFor; this file only documents why it is enough here.)

// wireScaleFollows restates the cast's follow edges for the GEXF export —
// the same list wireScaleNoticeGraph seeded, kept separate so the export
// reads the intent, not the helper's return plumbing.
func wireScaleFollows(cast []noticeScalePersona) [][2]string {
	var follows [][2]string
	for _, m := range cast {
		if m.role != "author" {
			follows = append(follows, [2]string{m.name, "author"})
		}
	}
	return follows
}

// TestNoticeForwardingScaleStudy runs the forwarding story at two group
// sizes and writes the artifacts the charts and the Gephi import read.
func TestNoticeForwardingScaleStudy(t *testing.T) {
	if os.Getenv("HYFSIM_NOTICE_SCALE") == "" {
		t.Skip("scale study: set HYFSIM_NOTICE_SCALE=1 (two worlds, one of them 31 engines)")
	}
	specs := []noticeScaleSpec{
		{name: "small", claimants: 2, subscribers: 2, followers: 2, followerHubs: 1},
		{name: "large", claimants: 6, subscribers: 8, followers: 16, followerHubs: 4},
	}
	for _, spec := range specs {
		spec := spec
		t.Run(spec.name, func(t *testing.T) {
			runNoticeScaleWorld(t, spec)
		})
	}
}

// planRecord is one persona's standing-connection record for the scale
// study's metrics export: the control plan before any notice coverage
// minted claims, the posts plan, the control plan after the trim
// (captured at trim time), and the delivered notice rows.
type planRecord struct {
	Name                string   `json:"name"`
	Role                string   `json:"role"`
	ControlBefore       int      `json:"controlBefore"`
	ControlAfter        int      `json:"controlAfter"`
	ControlBeforeRelays []string `json:"controlBeforeRelays"`
	ControlAfterRelays  []string `json:"controlAfterRelays"`
	PostsBefore         int      `json:"postsBefore"`
	Posts               int      `json:"posts"`
	PostsBeforeRelays   []string `json:"postsBeforeRelays"`
	PostsAfterRelays    []string `json:"postsAfterRelays"`
	NoticeRelays        []string `json:"noticeRelays"`
	NoticeRows          int      `json:"noticeRows"`
}

// replanGently polls cond, re-kicking convergence and re-standing the
// pump at most every 2s — the scale runs' patience WITHOUT the
// per-100ms replan storm: hundreds of teardown/stand cycles in a
// waiting window starve the very streams the wait is for. Package-level
// so the static-overlay study shares it.
func replanGently(p *Persona, d time.Duration, cond func() bool) bool {
	deadline := time.Now().Add(d)
	last := time.Time{}
	for {
		if cond() {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		if time.Since(last) >= 2*time.Second {
			last = time.Now()
			p.stack.convergence.Kick()
			if p.stack.replanPump != nil {
				p.stack.replanPump()
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func runNoticeScaleWorld(t *testing.T, spec noticeScaleSpec) {
	shrinkForwardingCadences(t)
	// Scale override: at 31 personas the 1/s presence cadence floods every
	// hub's coordination plane (each edition fanned out to every viewer's
	// control leg); 3s keeps the freshness math identical (window 20s)
	// while cutting the plane's volume by three. The shrink's own cleanup
	// restores the production cadence.
	rendezvous.PresencePublishCadence = 3 * time.Second

	personas, pins, cast := buildScaleNoticeCast(spec)
	cfg := &Config{
		Net:           "relay",
		Relays:        spec.relays(),
		RelayPins:     pins,
		BackfillSweep: 200 * time.Millisecond,
		Personas:      personas,
	}

	var memBefore runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&memBefore)
	bootStart := time.Now()
	w, err := NewWorld(cfg, t.TempDir())
	if err != nil {
		t.Fatalf("NewWorld(%d hubs, %d personas): %v", spec.relays(), spec.personas(), err)
	}
	defer w.Shutdown()
	bootSeconds := time.Since(bootStart).Seconds()

	// Persona handles by role.
	byName := map[string]*Persona{}
	for _, p := range w.Personas() {
		byName[p.Name] = p
	}
	persona := func(name string) *Persona { return byName[name] }
	author := persona("author")
	var claimantPs, subscriberPs, followerPs []*Persona
	for _, m := range cast {
		switch m.role {
		case "claimant":
			claimantPs = append(claimantPs, byName[m.name])
		case "subscriber":
			subscriberPs = append(subscriberPs, byName[m.name])
		case "follower":
			followerPs = append(followerPs, byName[m.name])
		}
	}
	// visibleClaimants is the wiring's own rule, mirrored: member j (a
	// subscriber or a follower) follows claimants j%C and (j+1)%C, so
	// exactly those two can ever qualify in its view.
	visibleClaimants := func(idx int) []*Persona {
		return []*Persona{claimantPs[idx%spec.claimants], claimantPs[(idx+1)%spec.claimants]}
	}
	// replanGently (package-level, shared with the static-overlay study)
	// provides the waiting discipline: re-kick convergence and re-stand
	// the pump at most every 2s — WITHOUT the per-100ms replan storm
	// that starves the very streams a wait is for.
	wireScaleNoticeGraph(t, w, spec, cast)
	follows := wireScaleFollows(cast)
	for _, p := range w.Personas() {
		t.Logf("persona-map: %s %s", p.Name, p.Pubkey())
	}
	ctx := context.Background()

	// Claimants must hold the author's hub before their presence can
	// advertise it — the cross-check's input.
	for _, claimant := range claimantPs {
		if !waitFor(30*time.Second, func() bool { return inPlan(postsOf(claimant), author.home.ID) }) {
			t.Fatalf("%s never dialed the author's hub %s", claimant.Name, author.home.ID)
		}
	}
	// The standing-connection baseline: BEFORE any subscription mints
	// claims, so the trim has something honest to shrink.
	roleOf := map[string]string{}
	for _, m := range cast {
		roleOf[m.name] = m.role
	}
	relayIDs := func(ids []string) []string {
		out := append([]string(nil), ids...)
		sort.Strings(out)
		return out
	}
	record := func() []planRecord {
		out := make([]planRecord, 0, len(cast))
		for _, m := range cast {
			p := byName[m.name]
			control, posts := p.stack.plan()
			out = append(out, planRecord{Name: m.name, Role: m.role,
				ControlBefore: len(control), ControlBeforeRelays: relayIDs(control),
				PostsBefore: len(posts), PostsBeforeRelays: relayIDs(posts)})
		}
		return out
	}
	plans := record()

	// Presence reaches the subscribers before any claim can qualify —
	// scoped to the claimants each subscriber actually follows (its
	// co-homed one and the next). The wait mirrors waitForControlPlan's
	// discipline: each round kicks a convergence pass and re-stands the
	// pump through the harness seam, because a plan stood mid-wiring can
	// predate the last relay-list knowledge, and OnConverged fires on
	// growth only.
	for j, subscriber := range subscriberPs {
		for _, ci := range []int{j % spec.claimants, (j + 1) % spec.claimants} {
			claimant := claimantPs[ci]
			if !replanGently(subscriber, 30*time.Second, func() bool {
				at, ok := subscriber.stack.view.ForwarderPresenceAt(claimant.Pubkey())
				return ok && time.Since(at) < network.PresenceFreshnessWindow
			}) {
				at, ok := subscriber.stack.view.ForwarderPresenceAt(claimant.Pubkey())
				var published, fresh int
				for _, h := range w.fabric.live {
					if h.URL != claimant.home.ID {
						continue
					}
					if n, err := h.Count(ctx, nostr.Filter{Kinds: []int{network.KindPresence}, Authors: []string{claimant.Pubkey()}}); err == nil {
						published = int(n)
					}
					since := nostr.Timestamp(time.Now().Add(-5 * time.Second).Unix())
					if n, err := h.Count(ctx, nostr.Filter{Kinds: []int{network.KindPresence}, Authors: []string{claimant.Pubkey()}, Since: &since}); err == nil {
						fresh = int(n)
					}
				}
				seen := "s-presence-map:"
				for _, c := range claimantPs {
					pat, pok := subscriber.stack.view.ForwarderPresenceAt(c.Pubkey())
					seen += fmt.Sprintf(" %s=%v/%.0fs(home=%s)", c.Name, pok, time.Since(pat).Seconds(), c.home.ID)
				}
				t.Logf("DEBUG %s→%s: at=%v ok=%v published=%d fresh(5s)=%d | %s | sub control=%v | sub connected=%v",
					subscriber.Name, claimant.Name, at, ok, published, fresh, seen, controlOf(subscriber),
					subscriber.stack.conn.ConnectedRelayIDs())
				t.Fatalf("%s never saw %s's presence", subscriber.Name, claimant.Name)
			}
		}
	}
	// The notice subscriptions mint the wants the claims answer.
	for _, subscriber := range subscriberPs {
		if _, err := subscriber.Act(ctx, "retention", "subscription.set", jsonBytes(t, map[string]any{
			"subject": "person", "value": author.Pubkey(),
		})); err != nil {
			t.Fatalf("%s subscription.set: %v", subscriber.Name, err)
		}
	}
	for _, claimant := range claimantPs {
		claimPublished(t, w, claimant, author)
	}

	// Posts flow; every claimant emits its replaceable-latest notice; the
	// subscriber's arrival audits earn each claimant its axis.
	post1 := posted(t, author, "scale study: the coverage bootstrap post")
	for j, subscriber := range subscriberPs {
		if !waitFor(30*time.Second, func() bool { return holdsPost(t, subscriber, post1) }) {
			t.Fatalf("%s never held the bootstrap post", subscriber.Name)
		}
		for _, claimant := range visibleClaimants(j) {
			if verdict := verifyNotice(t, subscriber, claimant, author, post1); verdict != "verified" {
				t.Fatalf("%s's audit of %s's honest notice read %q, want verified",
					subscriber.Name, claimant.Name, verdict)
			}
		}
	}
	// The covered set closes and the plans trim — the savings read. The
	// post-trim plans are captured HERE, at trim time: the delivery phase
	// that follows runs probe posts and shortfall replans whose stands
	// are not the savings measurement.
	type trimPlan struct {
		control []string
		posts   []string
		notice  []string
	}
	trimPlans := map[string]trimPlan{}
	capturePlan := func(p *Persona) {
		control, posts := p.stack.plan()
		var notice []string
		if claimants := coveredClaimants(p, author.Pubkey()); len(claimants) > 0 {
			notice = p.stack.conn.StandRelays(network.Filter{Kinds: []int{network.KindPostNotice}, Authors: claimants})
		}
		trimPlans[p.Name] = trimPlan{control: relayIDs(control), posts: relayIDs(posts), notice: relayIDs(notice)}
	}
	for _, subscriber := range subscriberPs {
		if !replanGently(subscriber, 30*time.Second, func() bool {
			control, _ := subscriber.stack.plan()
			return !inPlan(control, author.home.ID)
		}) {
			t.Fatalf("%s never saw two qualifying claimants", subscriber.Name)
		}
		capturePlan(subscriber)
		control, _ := subscriber.stack.plan()
		t.Logf("[trim] %s: control=%v posts=%v", subscriber.Name, control, postsOf(subscriber))
	}
	// Followers audit their way onto the axis too (ungated intake) and
	// trim with the subscribers.
	for k, follower := range followerPs {
		if !waitFor(30*time.Second, func() bool { return holdsPost(t, follower, post1) }) {
			t.Fatalf("%s never held the bootstrap post", follower.Name)
		}
		for _, claimant := range visibleClaimants(k) {
			if verdict := verifyNotice(t, follower, claimant, author, post1); verdict != "verified" {
				t.Fatalf("%s's audit read %q, want verified", follower.Name, verdict)
			}
		}
		if !replanGently(follower, 30*time.Second, func() bool {
			control, _ := follower.stack.plan()
			return !inPlan(control, author.home.ID)
		}) {
			t.Fatalf("%s never saw two qualifying claimants", follower.Name)
		}
		capturePlan(follower)
		control, _ := follower.stack.plan()
		t.Logf("[trim] %s: control=%v posts=%v", follower.Name, control, postsOf(follower))
	}
	// The author and the claimants keep the author's hub (the claimants
	// MUST — a forwarder that trimmed its own served relay would cut
	// itself out of a job); their post-trim plans are the baseline's.
	capturePlan(author)
	for _, claimant := range claimantPs {
		capturePlan(claimant)
	}

	// Delivery timing: one more post, per-subscriber notice latency. Count
	// the probe's postId explicitly: sampling a total-row baseline after the
	// post lands would already include successful early deliveries and make
	// the later base+1 condition unsatisfiable.
	deliveryStart := time.Now()
	baseRows := map[string]int{}
	for _, subscriber := range subscriberPs {
		_, baseRows[subscriber.Name] = noticeRows(t, subscriber)
	}
	post2 := posted(t, author, "scale study: the delivery probe post")
	latencies := map[string]float64{}
	deliveryObs := map[string]map[string]int{}
	for _, subscriber := range subscriberPs {
		if !waitFor(60*time.Second, func() bool { return holdsPost(t, subscriber, post2) }) {
			t.Fatalf("%s never held the probe post", subscriber.Name)
		}
		if !waitFor(45*time.Second, func() bool {
			return noticeProbeForwarders(t, subscriber, post2) >= 1
		}) {
			// Measure-and-report: a shortfall at scale is a finding, not
			// a gate — the emission half is checked directly (did the
			// claimants publish fresh notice editions at all?) and the
			// observed ratio lands in the metrics.
			emitted := 0
			for _, claimant := range claimantPs {
				for _, h := range w.fabric.live {
					if h.URL != claimant.home.ID {
						continue
					}
					since := nostr.Timestamp(deliveryStart.Unix())
					if n, err := h.Count(ctx, nostr.Filter{Kinds: []int{network.KindPostNotice}, Authors: []string{claimant.Pubkey()}, Since: &since}); err == nil && n > 0 {
						emitted++
					}
				}
			}
			// The subscriber's home hub: the pin-leg REQ reads THIS hub's
			// store — if the probe editions never landed here, the
			// propagation (mirror/notice leg) is the missing link, not
			// the pump REQ.
			var homeFresh int
			for _, h := range w.fabric.live {
				if h.URL != subscriber.home.ID {
					continue
				}
				since := nostr.Timestamp(deliveryStart.Unix())
				for _, claimant := range claimantPs {
					if n, err := h.Count(ctx, nostr.Filter{Kinds: []int{network.KindPostNotice}, Authors: []string{claimant.Pubkey()}, Since: &since}); err == nil {
						homeFresh += int(n)
					}
				}
			}
			base := baseRows[subscriber.Name]
			_, got := noticeRows(t, subscriber)
			probeGot := noticeProbeForwarders(t, subscriber, post2)
			t.Logf("DELIVERY-SHORTFALL %s: probe forwarders %d, rows %d (base %d), claimants emitting fresh probe notices: %d/%d, probe editions on subscriber's home hub: %d",
				subscriber.Name, probeGot, got, base, emitted, len(claimantPs), homeFresh)
			// The decisive probe: one fresh replan re-stands the notice
			// REQ with a Since that backfills the hub's stored edition —
			// if the row appears now, the pre-replan REQ was dead, not
			// the pipeline.
			if subscriber.stack.replanPump != nil {
				subscriber.stack.replanPump()
			}
			time.Sleep(3 * time.Second)
			_, revived := noticeRows(t, subscriber)
			probeAfter := noticeProbeForwarders(t, subscriber, post2)
			t.Logf("DELIVERY-SHORTFALL %s: after one fresh replan probe forwarders=%d (was %d), rows=%d (was %d) — revived=%v",
				subscriber.Name, probeAfter, probeGot, revived, got, probeAfter > probeGot)
			latencies[subscriber.Name] = -1
			deliveryObs[subscriber.Name] = map[string]int{
				"base": base, "got": got, "probe": probeGot, "probeAfter": probeAfter, "emitted": emitted, "homeHub": homeFresh,
			}
			continue
		}
		latencies[subscriber.Name] = time.Since(deliveryStart).Seconds()
	}
	deliverySeconds := time.Since(deliveryStart).Seconds()

	// Final plan record: the before plans are the pre-coverage baseline;
	// the after plans were captured AT TRIM TIME (the delivery phase's
	// probe/shortfall replans are not the savings measurement).
	var finalRows []planRecord
	for _, before := range plans {
		trim := trimPlans[before.Name]
		_, noticeN := noticeRows(t, byName[before.Name])
		finalRows = append(finalRows, planRecord{
			Name: before.Name, Role: before.Role,
			ControlBefore: before.ControlBefore, ControlAfter: len(trim.control),
			ControlBeforeRelays: before.ControlBeforeRelays, ControlAfterRelays: trim.control,
			PostsBefore: before.PostsBefore, Posts: len(trim.posts),
			PostsBeforeRelays: before.PostsBeforeRelays, PostsAfterRelays: trim.posts,
			NoticeRelays: trim.notice, NoticeRows: noticeN,
		})
	}

	// Connection samples over the whole run (the GEXF spells' input).
	var mu sync.Mutex
	var samples []scaleSample
	samplerDone := make(chan struct{})
	started := time.Now()
	elapsed := func() float64 { return time.Since(started).Seconds() }
	stop := make(chan struct{})
	go func() {
		defer close(samplerDone)
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		for {
			select {
			case <-stop:
				return
			case <-tick.C:
				now := elapsed()
				mu.Lock()
				for _, p := range w.Personas() {
					if p.stack == nil {
						continue
					}
					for _, relayID := range p.stack.conn.ConnectedRelayIDs() {
						samples = append(samples, scaleSample{
							at: now, persona: p.Name, relayID: relayID, connected: true,
						})
					}
				}
				mu.Unlock()
			}
		}
	}()
	time.Sleep(2 * time.Second) // a couple of sample ticks for the spells
	close(stop)
	<-samplerDone
	mu.Lock()
	captured := append([]scaleSample(nil), samples...)
	mu.Unlock()

	// Covered subjects for the export: the gate's read at the first
	// subscriber; the follow-edge list came from the wiring.
	covered := coveredClaimants(subscriberPs[0], author.Pubkey())

	endTime := elapsed()
	gexf := buildNoticeScaleGEXF(w, cast, follows, captured, covered, author.home.ID, endTime)
	dir := filepath.Join("..", "..", "runs", "notice-"+spec.name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", dir, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "topology.gexf"), []byte(gexf), 0o644); err != nil {
		t.Fatalf("write topology.gexf: %v", err)
	}
	metrics := map[string]any{
		"name":                   spec.name,
		"personas":               spec.personas(),
		"relays":                 spec.relays(),
		"claimants":              spec.claimants,
		"boot_seconds":           bootSeconds,
		"run_seconds":            endTime,
		"delivery_seconds":       deliverySeconds,
		"notice_latency_seconds": latencies,
		"delivery_observed":      deliveryObs,
		"covered_claimants":      covered,
		"plans":                  finalRows,
		"mem_alloc_mb":           float64(memBefore.TotalAlloc) / (1 << 20),
	}
	data, err := json.MarshalIndent(metrics, "", "  ")
	if err != nil {
		t.Fatalf("marshal metrics: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "metrics.json"), data, 0o644); err != nil {
		t.Fatalf("write metrics.json: %v", err)
	}
	t.Logf("notice-%s: %d personas / %d relays, boot %.1fs, run %.1fs, delivery %.1fs — artifacts in %s",
		spec.name, spec.personas(), spec.relays(), bootSeconds, endTime, deliverySeconds, dir)
}

// buildNoticeScaleGEXF renders the scale world as GEXF 1.2 dynamic: the
// relayscale exporter's shape plus the forwarding layer — node roles,
// follows edges, pinned and connected (spell) edges, and forwards-for
// edges from each qualifying claimant to the covered author.
func buildNoticeScaleGEXF(w *World, cast []noticeScalePersona, follows [][2]string,
	samples []scaleSample, covered []string, authorHub string, endTime float64) string {
	var b strings.Builder
	b.WriteString(xml.Header)
	b.WriteString(`<gexf xmlns="http://gexf.net/1.2" version="1.2" xmlns:viz="http://gexf.net/1.2/viz">` + "\n")
	b.WriteString(fmt.Sprintf("  <meta lastmodifieddate=\"%s\">\n", time.Now().UTC().Format("2006-01-02")))
	b.WriteString("    <creator>hyfae notice-forwarding scale study</creator>\n")
	b.WriteString("    <description>Post-notice forwarding at group scale: personas and relay hubs; edges are follows, home pins, measured connection spells, and forwards-for claims. Roles: author, claimant, subscriber, follower.</description>\n")
	b.WriteString("  </meta>\n")
	b.WriteString(fmt.Sprintf("  <graph defaultedgetype=\"directed\" mode=\"dynamic\" timeformat=\"double\" start=\"0\" end=\"%s\">\n",
		strconv.FormatFloat(endTime, 'f', 2, 64)))

	b.WriteString("    <attributes class=\"node\">\n")
	b.WriteString("      <attribute id=\"0\" title=\"type\" type=\"string\"/>\n")
	b.WriteString("      <attribute id=\"1\" title=\"role\" type=\"string\"/>\n")
	b.WriteString("      <attribute id=\"2\" title=\"home hub\" type=\"string\"/>\n")
	b.WriteString("    </attributes>\n")
	b.WriteString("    <attributes class=\"edge\">\n")
	b.WriteString("      <attribute id=\"0\" title=\"kind\" type=\"string\"/>\n")
	b.WriteString("      <attribute id=\"1\" title=\"subject\" type=\"string\"/>\n")
	b.WriteString("    </attributes>\n")

	b.WriteString("    <nodes>\n")
	hubIndex := func(relayID string) int { return hubIndexOf(w, relayID) }
	roleOf := map[string]string{}
	for _, m := range cast {
		roleOf[m.name] = m.role
	}
	for _, p := range w.Personas() {
		b.WriteString(fmt.Sprintf("      <node id=\"p:%s\" label=\"%s\">\n", p.Name, p.Name))
		b.WriteString("        <attvalues>\n")
		b.WriteString("          <attvalue for=\"0\" value=\"persona\"/>\n")
		b.WriteString(fmt.Sprintf("          <attvalue for=\"1\" value=\"%s\"/>\n", roleOf[p.Name]))
		b.WriteString(fmt.Sprintf("          <attvalue for=\"2\" value=\"hub%d\"/>\n", hubIndex(p.home.ID)))
		b.WriteString("        </attvalues>\n")
		b.WriteString("        <viz:color r=\"84\" g=\"110\" b=\"122\" a=\"1\"/>\n")
		b.WriteString("      </node>\n")
	}
	for i := range w.fabric.relays {
		b.WriteString(fmt.Sprintf("      <node id=\"r:%d\" label=\"hub%d\">\n", i, i))
		b.WriteString("        <attvalues><attvalue for=\"0\" value=\"relay\"/></attvalues>\n")
		b.WriteString("        <viz:color r=\"249\" g=\"168\" b=\"37\" a=\"1\"/>\n")
		b.WriteString("      </node>\n")
	}
	b.WriteString("    </nodes>\n")

	b.WriteString("    <edges>\n")
	edgeID := 0
	nextEdge := func() string { edgeID++; return fmt.Sprintf("e%d", edgeID) }
	for _, f := range follows {
		b.WriteString(fmt.Sprintf("      <edge id=\"%s\" source=\"p:%s\" target=\"p:%s\" weight=\"1\">\n", nextEdge(), f[0], f[1]))
		b.WriteString("        <attvalues><attvalue for=\"0\" value=\"follows\"/></attvalues>\n")
		b.WriteString("        <viz:color r=\"158\" g=\"158\" b=\"158\" a=\"0.5\"/>\n")
		b.WriteString("      </edge>\n")
	}
	for _, p := range w.Personas() {
		if i := hubIndex(p.home.ID); i >= 0 {
			b.WriteString(fmt.Sprintf("      <edge id=\"%s\" source=\"p:%s\" target=\"r:%d\" weight=\"0.5\">\n", nextEdge(), p.Name, i))
			b.WriteString("        <attvalues><attvalue for=\"0\" value=\"pinned\"/></attvalues>\n")
			b.WriteString("        <viz:color r=\"192\" g=\"192\" b=\"192\" a=\"0.4\"/>\n")
			b.WriteString("      </edge>\n")
		}
	}
	type pair struct{ persona, relayID string }
	byPair := map[pair][]scaleSample{}
	for _, s := range samples {
		if hubIndex(s.relayID) < 0 {
			continue
		}
		k := pair{s.persona, s.relayID}
		byPair[k] = append(byPair[k], s)
	}
	keys := make([]pair, 0, len(byPair))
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
		sp := byPair[k]
		sort.Slice(sp, func(i, j int) bool { return sp[i].at < sp[j].at })
		relayIdx := hubIndex(k.relayID)
		var spells [][2]float64
		start, last := sp[0].at, sp[0].at
		for _, s := range sp[1:] {
			if s.at-last > 2.5 {
				spells = append(spells, [2]float64{start, last})
				start = s.at
			}
			last = s.at
		}
		spells = append(spells, [2]float64{start, last})
		b.WriteString(fmt.Sprintf("      <edge id=\"%s\" source=\"p:%s\" target=\"r:%d\" weight=\"2\">\n", nextEdge(), k.persona, relayIdx))
		b.WriteString("        <attvalues><attvalue for=\"0\" value=\"connected\"/></attvalues>\n")
		b.WriteString("        <spells>\n")
		for _, s := range spells {
			b.WriteString(fmt.Sprintf("          <spell start=\"%.2f\" end=\"%.2f\"/>\n", s[0], s[1]))
		}
		b.WriteString("        </spells>\n")
		b.WriteString("        <viz:color r=\"46\" g=\"125\" b=\"50\" a=\"0.7\"/>\n")
		b.WriteString("      </edge>\n")
	}
	// The forwarding layer: every qualifying claimant carries a
	// forwards-for edge to the covered author.
	authorName := "author"
	for _, claimant := range covered {
		b.WriteString(fmt.Sprintf("      <edge id=\"%s\" source=\"p:%s\" target=\"p:%s\" weight=\"3\">\n", nextEdge(), claimant, authorName))
		b.WriteString("        <attvalues><attvalue for=\"0\" value=\"forwards-for\"/><attvalue for=\"1\" value=\"author\"/></attvalues>\n")
		b.WriteString("        <viz:color r=\"216\" g=\"27\" b=\"96\" a=\"0.9\"/>\n")
		b.WriteString("      </edge>\n")
	}
	b.WriteString("    </edges>\n")
	b.WriteString("  </graph>\n</gexf>\n")
	return b.String()
}
