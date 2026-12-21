package hyfsim

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// negentropy_verification_test.go is the scripted measurement behind the
// thesis's Negentropy reconciliation numbers: the same synthetic gap in an
// author shelf, recovered two ways — the plain want/Have enumeration the
// two-phase path always had, and the kind-21009 Negentropy session a capable
// peer earns — plus the silent-capable-peer fallback. Fully scripted, no
// language model; the artifact regenerates on every run.
//
// Topology (the relaybackfill gate test's proven shape): the holder authors
// on hub 0; the reader is homed on hub 1, follows the BRIDGE (also hub 1)
// and not the holder, so the holder's posts are never delivered — the gap
// is natural and permanent, no row deletion, no ear choreography. The bridge
// follows the holder across the relay, holds every batch, and is the
// capable peer whose answers recover it: its Have/fetch/marker frames and
// the reader's wants cross hub 1 exactly as the two-phase path rides. The
// deaf peer publishes its capability document on hub 1, ingests nothing
// after it disconnects itself, and is the silence the fallback TTL prices.
//
// Every coordination kind is ephemeral and never stored, so the frame
// counts come from the counters panel (netstate's RequestCounts now counts
// the reconciliation family) and the live hub REQ watcher attached before
// any traffic. The two runs must agree on every count and byte figure;
// only wall-clock fields jitter.

type negStep struct {
	Step   string `json:"step"`
	Detail any    `json:"detail"`
}

// fallbackLocationGate declines discovery only until the fallback probe's
// opening reconciliation frame is observed. It then behaves like legacyServing,
// so the timeout's ordinary author want can be answered by the capable bridge.
type fallbackLocationGate struct{ deny *atomic.Bool }

func (g fallbackLocationGate) Decide(request network.ServeRequest) network.Decision {
	deny := g.deny.Load()
	d := network.Decision{Verdict: network.VerdictTrusted, Reason: network.ReasonTrustGate, Locations: !deny, PolicyManaged: true}
	if deny {
		d.Reason = "fallback-probe"
	}
	if request.Class == network.AskContent || request.Class == network.AskBlob {
		d.Content = network.NoLimit
	}
	return d
}

type coordinationWatch struct {
	rel    *nostr.Relay
	events chan nostr.Event
}

func watchCoordination(t *testing.T, ctx context.Context, url string, kinds []int) *coordinationWatch {
	t.Helper()
	rel, err := nostr.RelayConnect(ctx, url)
	if err != nil {
		t.Fatalf("watch connect %s: %v", url, err)
	}
	w := &coordinationWatch{rel: rel, events: make(chan nostr.Event, 4096)}
	sub, err := rel.Subscribe(ctx, nostr.Filters{{Kinds: kinds}})
	if err != nil {
		t.Fatalf("watch subscribe on %s: %v", url, err)
	}
	go func() {
		defer sub.Close()
		for ev := range sub.Events {
			if ev != nil {
				w.events <- *ev
			}
		}
	}()
	t.Cleanup(func() { rel.Close() })
	return w
}

func (w *coordinationWatch) drain(t *testing.T) (count int, bytes int, byKind map[int]int) {
	t.Helper()
	byKind = map[int]int{}
	for {
		select {
		case ev := <-w.events:
			count++
			bytes += len(ev.Serialize())
			byKind[ev.Kind]++
			if os.Getenv("HYFSIM_NEGENTROPY_DEBUG") != "" && ev.Kind == network.KindHave {
				h, ok := network.ParseHave(network.NoteFromEvent(ev))
				fmt.Fprintf(os.Stderr, "negmeas: have from=%.8s request=%.8s ids=%d ok=%v\n", ev.PubKey, h.Request, len(h.IDs), ok)
			}
		default:
			return count, bytes, byKind
		}
	}
}

func publishNPosts(t *testing.T, ctx context.Context, p *Persona, n int) []string {
	t.Helper()
	ids := make([]string, 0, n)
	for i := range n {
		var resp struct {
			Note struct {
				ID string `json:"id"`
			} `json:"note"`
		}
		if err := p.ActJSON(ctx, "post", "create", map[string]any{
			"content": "shelf measurement post " + strconv.Itoa(i),
			"tags":    []string{"negmeas"},
		}, &resp); err != nil {
			t.Fatalf("post.create %d: %v", i, err)
		}
		ids = append(ids, resp.Note.ID)
	}
	return ids
}

// waitShelfCount polls until the reader holds `want` of the holder's
// posts and returns the achieved count; the caller decides whether a
// shortfall is a failure (the artifact records the partial numbers
// either way). The poll reads the durable held-count through the bounded
// kind-scoped read, never the shelf op or the per-note tag-query path.
func waitShelfCount(ctx context.Context, p *Persona, author string, want int, deadline time.Time) int {
	polls := 0
	for {
		polls++
		limit := want
		if limit < 1 {
			limit = 1
		}
		// Kind and bound live in SQL, and the repository attaches tags in
		// batches. The old ListByAuthor path did one tag query per note on
		// every 100ms poll, starving delivery at the 500-post scale.
		notes, err := p.Store().Notes().ListByAuthorKindLimited(ctx, author, 1, limit)
		if err != nil {
			fmt.Fprintf(os.Stderr, "negmeas: poll error want=%d err=%v\n", want, err)
			return -1
		}
		got := len(notes)
		if got >= want {
			fmt.Fprintf(os.Stderr, "negmeas: poll target reached want=%d got=%d\n", want, got)
			return got
		}
		if os.Getenv("HYFSIM_NEGENTROPY_DEBUG") != "" && polls%50 == 0 {
			fmt.Fprintf(os.Stderr, "negmeas: poll progress want=%d got=%d\n", want, got)
		}
		if time.Now().After(deadline) {
			fmt.Fprintf(os.Stderr, "negmeas: poll deadline hit want=%d got=%d\n", want, got)
			return got
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func waitCapability(t *testing.T, p *Persona, peer string) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for {
		if p.stack.view.PeerHasCapability(peer, network.CapNegentropy) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s never saw %s's negentropy capability document", p.Name, peer[:12])
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func coordSnapshot(t *testing.T, ctx context.Context, p *Persona) map[string]int {
	t.Helper()
	snap := p.netState.Snapshot(ctx)
	out := map[string]int{}
	out["emitted_discovery"] = snap.Counters.Emitted.Discovery
	out["emitted_fetch"] = snap.Counters.Emitted.Fetch
	out["emitted_have"] = snap.Counters.Emitted.Have
	out["emitted_marker"] = snap.Counters.Emitted.Marker
	out["emitted_reconciliation"] = snap.Counters.Emitted.Reconciliation
	out["received_discovery"] = snap.Providing.WantsReceived.Discovery
	out["received_fetch"] = snap.Providing.WantsReceived.Fetch
	out["received_have"] = snap.Providing.WantsReceived.Have
	out["received_reconciliation"] = snap.Providing.WantsReceived.Reconciliation
	out["answered_have"] = snap.Providing.Answered.Have
	out["answered_marker"] = snap.Providing.Answered.Marker
	out["answered_reconciliation"] = snap.Providing.Answered.Reconciliation
	for reason, count := range snap.Providing.Declined {
		out["declined_"+reason] = count
	}
	return out
}

func diffCounters(after, before map[string]int) map[string]int {
	out := map[string]int{}
	for k, v := range after {
		if d := v - before[k]; d != 0 {
			out[k] = d
		}
	}
	return out
}

// TestNegentropyShelfVerificationRun measures the plain and Negentropy
// recoveries for N=50 and N=500 plus the fallback. Writes
// runs/negentropy/verification.json.
func TestNegentropyShelfVerificationRun(t *testing.T) {
	cases := []struct {
		n    int
		path string
	}{
		{50, "plain_have_enumeration_n50"},
		{500, "plain_have_enumeration_n500"},
		{50, "negentropy_session_n50"},
		{500, "negentropy_session_n500"},
		{50, "fallback_on_timeout"},
	}
	var steps []negStep
	shortfalls := 0
	for _, tc := range cases {
		tc := tc
		t.Run(tc.path, func(t *testing.T) {
			caseSteps, caseShortfalls := runNegentropyCase(t, tc.n, tc.path)
			steps = append(steps, caseSteps...)
			shortfalls += caseShortfalls
		})
	}
	writeNegentropyArtifact(t, steps, shortfalls)
}

// runNegentropyCase runs one recovery in a fresh world. No relay store,
// fulfiller delta ledger, reader backlog, or global timer leaks between
// cases, so each measurement has the same starting conditions.
func runNegentropyCase(t *testing.T, n int, path string) ([]negStep, int) {
	// The claim TTL stays at its shipped five minutes for the measured
	// sessions — the first draft shrank it globally for the fallback
	// case's sake, and every response then raced a 900 ms deadline and
	// lost, dropping the session before the second frame crossed (the
	// diagnosis run's lesson, on the record). The fallback case shrinks
	// the TTL around itself alone.

	// Install the compressed cadences before NewWorld constructs the
	// fulfillers: NewFulfiller captures BudgetAnswerSuppression at
	// construction, so shrinking it afterwards leaves five-minute
	// already-served suppression inside a 300-second measurement window.
	shrinkForwardingCadences(t)

	cfg := &Config{
		Net:    "relay",
		Relays: 3,
		RelayPins: map[string]int{
			"holder": 0, // authors on hub 0; the reader's REQs never dial hub 0
			"bridge": 1, // the capable peer: follows the holder, serves the reader
			"reader": 1, // homed on hub 1, follows the bridge only
			"deaf":   1, // capable document, then leaves the wire
		},
		BackfillSweep: time.Hour, // manual only: sweepNow's pending rerun drains late Haves; no periodic refetch flood
		Personas: []PersonaConfig{
			{Name: "holder", Card: "negentropy measurement holder"},
			{Name: "bridge", Card: "negentropy measurement bridge"},
			{Name: "reader", Card: "negentropy measurement reader"},
			{Name: "deaf", Card: "negentropy silent-capable peer"},
		},
	}
	w, err := NewWorld(cfg, t.TempDir())
	if err != nil {
		t.Fatalf("NewWorld: %v", err)
	}
	defer w.Shutdown()

	holder, bridge, reader, deaf := w.Persona("holder"), w.Persona("bridge"), w.Persona("reader"), w.Persona("deaf")
	var fallbackDeny *atomic.Bool
	if path == "fallback_on_timeout" {
		fallbackDeny = &atomic.Bool{}
		fallbackDeny.Store(true)
		bridge.catchup.fulfiller.SetServing(fallbackLocationGate{deny: fallbackDeny}, nil)
	}
	// Keep the real requester/responder machinery, but make every recovery
	// explicit. Automatic follow/tag batches would otherwise open their own
	// sessions and make the wire counters measure unrelated work.
	for _, p := range []*Persona{holder, bridge, reader, deaf} {
		p.catchup.backfill.SetCofollowers(nil)
		p.catchup.backfill.SetFollowSource(nil)
		p.catchup.backfill.SetTagSource(nil)
		p.catchup.backfill.SetSubscriptionWants(nil)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 900*time.Second)
	defer cancel()

	var steps []negStep
	rec := func(name string, d any) { steps = append(steps, negStep{Step: name, Detail: d}) }

	// The watcher rides hub 1: every measured frame, want and delivery
	// crosses it. The tag watcher proves the fetch-delivered notes'
	// fanout: the bridge's verbatim re-delivery into hub 1 either fans to
	// the tag subscribers or the hub's own dedup eats it — the asymmetry's
	// deciding observation.
	postWatch1 := watchCoordination(t, ctx, w.fabric.live[1].URL, []int{1})
	postWatch2 := watchCoordination(t, ctx, w.fabric.live[2].URL, []int{1})
	coordinationKinds := []int{
		network.KindWantList, network.KindHave, network.KindFetchRequest,
		network.KindFulfillmentMarker, network.KindReconciliation,
	}
	w1 := watchCoordination(t, ctx, w.fabric.live[1].URL, coordinationKinds)
	w2 := watchCoordination(t, ctx, w.fabric.live[2].URL, coordinationKinds)

	// The follow graph, each edge with its NIP-65 introduction (the
	// seedFollows order): the bridge learns the holder's outbox, the
	// reader learns the bridge's. The edge is BIDIRECTIONAL by need: the
	// fulfiller's direct delivery publishes a fetch's notes onto the
	// RECIPIENT's inbox relays read from the local view, and the only
	// way the bridge's view learns the reader's inbox is a follow edge
	// carrying the reader's relay-list edition — without it the delivery
	// plan is empty and the notes go nowhere (the got=0's second half).
	bridge.seedOutbox(holder)
	if err := bridge.ActJSON(ctx, "follow", "add", map[string]any{"pubkey": holder.Pubkey()}, nil); err != nil {
		t.Fatalf("bridge follow holder: %v", err)
	}
	holder.seedOutbox(bridge)
	if err := holder.ActJSON(ctx, "follow", "add", map[string]any{"pubkey": bridge.Pubkey()}, nil); err != nil {
		t.Fatalf("holder follow bridge: %v", err)
	}
	// The bridge's second relay: the reader's hub. The recovery's
	// want/fetch crosses there, and the bridge's verbatim delivery lands
	// on a hub that does not already hold the holder's posts — the same
	// content re-published into a hub that has it is deduplicated and
	// never re-fans, which is what unclosable the first draft's gap.
	if err := bridge.ActJSON(ctx, "relay", "add", map[string]any{
		"url": w.fabric.live[2].URL, "relayType": "outbox",
	}, nil); err != nil {
		t.Fatalf("bridge add hub2: %v", err)
	}
	// The bridge may answer a fetch on hub 2 (its second outbox). The
	// reader must listen there too: a response is published only on the
	// relay where the request was seen, never on an arbitrary destination.
	if err := reader.ActJSON(ctx, "relay", "add", map[string]any{
		"url": w.fabric.live[2].URL, "relayType": "inbox",
	}, nil); err != nil {
		t.Fatalf("reader add hub2 inbox: %v", err)
	}
	reader.seedOutbox(bridge)
	// Deliberately do NOT seed the holder's outbox into the reader. The
	// reader must learn these posts through the measured peer recovery,
	// never through a direct author-history relay query.
	if err := reader.ActJSON(ctx, "follow", "add", map[string]any{"pubkey": bridge.Pubkey()}, nil); err != nil {
		t.Fatalf("reader follow bridge: %v", err)
	}
	time.Sleep(500 * time.Millisecond)

	// Capability preconditions: the bridge's and the deaf peer's documents
	// both ride hub 1's boot publish.
	// The reader's tag subscription: the recovery's delivered content
	// lands on the reader's own hub and is ingested through the tag REQ
	// the subscription stands — the same surface a real reader's topic
	// follow uses. Without it the delivered notes match no REQ the
	// reader runs (its author-REQ plans the holder's hub 0, which the
	// bootstrap leg left) and the recovery's delivery has no reader.
	var sub struct{}
	if err := reader.ActJSON(ctx, "retention", "interest.set", map[string]any{
		"tags": []string{"negmeas"},
	}, &sub); err != nil {
		t.Fatalf("reader subscribe negmeas: %v", err)
	}
	// The pump's tag REQ reads SubscribedTags at stand; the subscription
	// change needs the pump's own replan seam to re-stand it — the same
	// trigger the FFI root's replanNetPump exposes to its hooks, and the
	// one the covered-set trim makes load-bearing.
	reader.stack.replanPump()
	waitCapability(t, reader, bridge.Pubkey())
	waitCapability(t, reader, deaf.Pubkey())
	rec("topology", map[string]any{
		"holder_hub": 0, "bridge_hub": 1, "reader_hub": 1, "deaf_hub": 1,
		"gap_shape":     "the holder's batches are authored on hub 0, which the reader's REQs never dial; the bridge holds every batch across the relay and is the recovery's capable peer",
		"frame_counter": "netstate RequestCounts now counts the reconciliation family; wire counts from a live hub REQ watcher",
	})

	// The deaf peer leaves the wire after its document is ingested. Removing
	// one advertised relay is insufficient: its pinned/home subscription can
	// remain live and answer the opening frame. Shut the persona down so the
	// silent-capable-peer precondition is real in every case.
	killPersona(deaf)

	// Do not start until both live pumps and coordination responders are
	// actually standing. An early failed subscription otherwise loses the
	// first ephemeral Have before its retry fires.
	for _, p := range []*Persona{holder, bridge, reader} {
		p.stack.replanPump()
		p.catchup.sub.ReplanCoordination()
		readyDeadline := time.Now().Add(15 * time.Second)
		for {
			control, posts := p.stack.plan()
			if len(control) > 0 && len(posts) > 0 {
				break
			}
			if time.Now().After(readyDeadline) {
				t.Fatalf("%s: pump did not stand control/posts subscriptions (control=%v posts=%v)", p.Name, control, posts)
			}
			time.Sleep(50 * time.Millisecond)
		}
	}

	shortfalls := 0
	// measureGap runs one measured recovery against a fresh batch: the
	// holder authors n posts the reader has never seen and never will see
	// except through the recovery path itself.
	measureGap := func(n int, path string, run func(ids []string, target int)) {
		ids := publishNPosts(t, ctx, holder, n)
		// Propagation to the capable responder is setup, not part of the
		// measured recovery. Require the exact batch, not a count that could
		// be satisfied by older notes from an earlier case.
		setupDeadline := time.Now().Add(60 * time.Second)
		for {
			held := heldIDs(t, bridge, holder.Pubkey())
			missing := 0
			for _, id := range ids {
				if !hasID(held, id) {
					missing++
				}
			}
			if missing == 0 {
				break
			}
			if time.Now().After(setupDeadline) {
				t.Fatalf("%s: bridge did not hold %d batch ids before measurement", path, missing)
			}
			time.Sleep(50 * time.Millisecond)
		}
		readerHeld := heldIDs(t, reader, holder.Pubkey())
		for _, id := range ids {
			if hasID(readerHeld, id) {
				t.Fatalf("%s: reader already held fresh id %s before recovery", path, id)
			}
		}
		base := len(readerHeld)
		target := base + n
		before := coordSnapshot(t, ctx, reader)
		bridgeBefore := coordSnapshot(t, ctx, bridge)
		w1.drain(t)
		w2.drain(t)
		postWatch1.drain(t)
		postWatch2.drain(t)
		start := time.Now()
		run(ids, target)
		// A dropped delivery can require more than the sender's 30 events/minute
		// intake allowance. Give the measurement one full reset window rather
		// than declaring a protocol backpressure stop to be a failed recovery.
		achieved := waitShelfCount(ctx, reader, holder.Pubkey(), target, start.Add(90*time.Second))
		wall := time.Since(start).Milliseconds()
		count1, bytes1, byKind := w1.drain(t)
		count2, bytes2, byKind2 := w2.drain(t)
		count, bytes := count1+count2, bytes1+bytes2
		for kind, n := range byKind2 {
			byKind[kind] += n
		}
		postCount1, _, _ := postWatch1.drain(t)
		postCount2, _, _ := postWatch2.drain(t)
		closed := achieved >= target
		if !closed {
			shortfalls++
		}
		rec(path, map[string]any{
			"gap":                   n,
			"recovered":             achieved - base,
			"closed":                closed,
			"bridge_batch_verified": true,
			"reader_gap_verified":   true,
			"tag_watch_count":       postCount1 + postCount2,
			"wall_ms":               wall,
			"reader_counters":       diffCounters(coordSnapshot(t, ctx, reader), before),
			"bridge_counters":       diffCounters(coordSnapshot(t, ctx, bridge), bridgeBefore),
			"reader_baseline":       before,
			"bridge_baseline":       bridgeBefore,
			"wire_events":           count,
			"wire_bytes":            bytes,
			"wire_by_kind":          byKind,
		})
	}

	switch path {
	case "plain_have_enumeration_n50", "plain_have_enumeration_n500":
		measureGap(n, path, func(ids []string, target int) {
			// This is the actual two-phase peer path. Do not use post.feed
			// here: its author widen/pagination can query the holder directly.
			// Each Have carries at most 64 ids. Re-ask for exactly the
			// required number of deltas; no direct relay pagination and no
			// open-ended retry flood.
			asks := (n + 63) / 64
			for range asks {
				reader.catchup.backfill.RequestAuthorSince(holder.Pubkey(), time.Time{})
				// Let each 64-id Have and its two fetch batches drain before
				// asking for the next delta. This measures reconciliation, not
				// the coordination leg's drop-oldest overload behavior.
				time.Sleep(500 * time.Millisecond)
			}
		})
	case "negentropy_session_n50", "negentropy_session_n500":
		measureGap(n, path, func(ids []string, target int) {
			// One explicit session. A completed exchange hands its missing ids
			// to the ordinary fetch path; no duplicate manual sessions or
			// fixed 20-second delay is included in the measurement.
			reader.catchup.backfill.RequestAuthorReconciliation(holder.Pubkey(), bridge.Pubkey())
		})
	case "fallback_on_timeout":
		// The deaf peer leaves no claimant. Its expiry degrades to the
		// ordinary author want, which the capable bridge answers.
		oldFallbackTTL := network.ReconciliationAnswerTTL
		network.ReconciliationAnswerTTL = 3 * time.Second
		defer func() { network.ReconciliationAnswerTTL = oldFallbackTTL }()
		measureGap(n, path, func(ids []string, target int) {
			before := coordSnapshot(t, ctx, bridge)
			reader.catchup.backfill.RequestAuthorReconciliation(holder.Pubkey(), deaf.Pubkey())
			// The capable bridge would otherwise answer the broadcast open and
			// become claimant despite the deaf p-tag. Require its deliberate
			// decline, then allow the timeout's ordinary author want. Keep the
			// probe deadline below the TTL while leaving loaded CI enough time
			// to deliver and classify the opening frame.
			deadline := time.Now().Add(2 * time.Second)
			for {
				current := coordSnapshot(t, ctx, bridge)
				if current["received_reconciliation"] > before["received_reconciliation"] &&
					current["declined_fallback-probe"] > before["declined_fallback-probe"] {
					fallbackDeny.Store(false)
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("fallback opening frame was not isolated: before=%v after=%v", before, current)
				}
				time.Sleep(time.Millisecond)
			}
		})
		rec("fallback_note", map[string]any{
			"ttl_ms":                   network.ReconciliationAnswerTTL.Milliseconds(),
			"deaf":                     "capability document ingested on hub 1; the peer then disconnected and removed the relay, so no claim could answer inside the TTL",
			"initial_decline_verified": true,
		})
	default:
		t.Fatalf("unknown negentropy measurement path %q", path)
	}

	// The wire story: the plain runs carry no reconciliation frames, the
	// sessions carry no want-less silences worth flagging — the assertion
	// that keeps the paths honestly separated.
	for _, s := range steps {
		m, ok := s.Detail.(map[string]any)
		if !ok {
			continue
		}
		k, ok := m["wire_by_kind"].(map[int]int)
		if !ok {
			continue
		}
		switch {
		case strings.HasPrefix(s.Step, "plain") && k[network.KindReconciliation] != 0:
			t.Fatalf("plain path carried %d reconciliation frames", k[network.KindReconciliation])
		case strings.HasPrefix(s.Step, "negentropy_session") && (k[network.KindWantList] != 0 || k[network.KindHave] != 0):
			t.Fatalf("%s carried plain discovery traffic: wants=%d haves=%d", s.Step, k[network.KindWantList], k[network.KindHave])
		case s.Step == "fallback_on_timeout" && (k[network.KindReconciliation] == 0 || k[network.KindWantList] == 0 || k[network.KindHave] == 0):
			t.Fatalf("fallback did not exercise every stage: recon=%d wants=%d haves=%d", k[network.KindReconciliation], k[network.KindWantList], k[network.KindHave])
		}
	}
	return steps, shortfalls
}

func writeNegentropyArtifact(t *testing.T, steps []negStep, shortfalls int) {
	t.Helper()
	// The artifact writes before any failure surfaces: a run whose
	// recoveries did not close leaves its partial numbers on the record,
	// exactly the discipline the honored-flags report bought the painful
	// way — "unmeasured" and "zero" must never look identical.
	if err := os.MkdirAll(filepath.Join("..", "..", "runs", "negentropy"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	out := map[string]any{
		"generated": time.Now().Format(time.RFC3339),
		"topology": map[string]any{
			"hubs": 3,
			"pins": map[string]int{"holder": 0, "bridge": 1, "reader": 1, "deaf": 1},
			"note": "manual reconciliation measurement; automatic follow/tag batches disabled; the reader has no seeded holder outbox; the exact bridge batch is verified before every timed recovery; wire counts are per-case deltas from a live hub REQ watcher and the counters panel; each case runs in a fresh world",
		},
		"steps": steps,
	}
	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if err := os.WriteFile(filepath.Join("..", "..", "runs", "negentropy", "verification.json"), data, 0o644); err != nil {
		t.Fatalf("write evidence: %v", err)
	}
	if shortfalls > 0 {
		t.Fatalf("%d reconciliation recoveries did not close (see the artifact's closed fields)", shortfalls)
	}
}
