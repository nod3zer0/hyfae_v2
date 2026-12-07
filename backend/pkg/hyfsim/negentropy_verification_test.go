package hyfsim

import (
	"fmt"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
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
// either way). The poll reads the durable held-count (ListByAuthor),
// never the shelf op: the shelf renders every held post with full
// engagement attachment — one EditionGroup walk per note — and a
// 500-post shelf makes each poll cost thousands of queries, which at
// the 100ms cadence starves the very delivery goroutines the
// measurement is trying to observe (the 2026-12-06 4-minute timeout
// with zero negmeas prints after got=50).
func waitShelfCount(ctx context.Context, p *Persona, author string, want int, deadline time.Time) int {
	for {
		notes, err := p.Store().Notes().ListByAuthor(ctx, author)
		if err != nil {
			fmt.Fprintf(os.Stderr, "negmeas: poll error want=%d err=%v\n", want, err)
			return -1
		}
		got := 0
		for _, n := range notes {
			if n.Kind == 1 {
				got++
			}
		}
		if got >= want {
			fmt.Fprintf(os.Stderr, "negmeas: poll target reached want=%d got=%d\n", want, got)
			return got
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
	// The claim TTL stays at its shipped five minutes for the measured
	// sessions — the first draft shrank it globally for the fallback
	// case's sake, and every response then raced a 900 ms deadline and
	// lost, dropping the session before the second frame crossed (the
	// diagnosis run's lesson, on the record). The fallback case shrinks
	// the TTL around itself alone.

	cfg := &Config{
		Net:    "relay",
		Relays: 3,
		RelayPins: map[string]int{
			"holder": 0, // authors on hub 0; the reader's REQs never dial hub 0
			"bridge": 1, // the capable peer: follows the holder, serves the reader
			"reader": 1, // homed on hub 1, follows the bridge only
			"deaf":   1, // capable document, then leaves the wire
		},
		BackfillSweep: 10 * time.Second, // the sweep re-emits the gap want each tick; a 3s tick floods the peer's answer budget and starves the fetch emission behind it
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
	ctx, cancel := context.WithTimeout(context.Background(), 900*time.Second)
	defer cancel()

	var steps []negStep
	rec := func(name string, d any) { steps = append(steps, negStep{Step: name, Detail: d}) }

	// The watcher rides hub 1: every measured frame, want and delivery
	// crosses it. The tag watcher proves the fetch-delivered notes'
	// fanout: the bridge's verbatim re-delivery into hub 1 either fans to
	// the tag subscribers or the hub's own dedup eats it — the asymmetry's
	// deciding observation.
	tagWatch := watchHub(t, ctx, w.fabric.live[1].URL, nostr.TagMap{"t": {"negmeas"}})
	w1 := watchCoordination(t, ctx, w.fabric.live[1].URL, []int{
		network.KindWantList, network.KindHave, network.KindFetchRequest,
		network.KindFulfillmentMarker, network.KindReconciliation,
	})

	// The measurement's windows assume the shrunk forwarding cadences
	// (the shrinkForwardingCadences family): the production 5-minute
	// delivery-retry ladder and 5-minute served-answer suppression both
	// outlive the 300s recovery window, so a fetch whose first publish
	// failed (or whose answer was suppressed) can never complete inside
	// the measured budget — the 2026-12-06 got=0 wedges. The sweep is
	// 10s, so a 2s suppression keeps the exceeds-the-sweep guarantee.
	shrinkForwardingCadences(t)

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
	reader.seedOutbox(bridge)
	// The reader's shelf-history walk (RequestShelfHistory's paginate)
	// queries GetHistoricalRelays([holder]) = the holder's outbox from
	// the READER's own view. The bridge's edge only seeds the bridge's
	// fact; without this, the walk's plan is empty and it answers zero
	// silently — recordAuthorGapFloor closes the gap and the recovery
	// never starts (the A500 stall: want delivered 50 via the relay-
	// mediated flow, the direct walk delivered nothing).
	reader.seedOutbox(holder)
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

	// The deaf peer leaves the wire after its document is ingested: the
	// frames the fallback aims at it find no ears, and the silence is real.
	_ = deaf.stack.conn.Disconnect(w.fabric.live[1].URL)
	if err := deaf.ActJSON(ctx, "relay", "remove", map[string]any{
		"url": w.fabric.live[1].URL,
	}, nil); err != nil {
		t.Fatalf("deaf detach hub1: %v", err)
	}
	deaf.stack.convergence.Kick()
	time.Sleep(300 * time.Millisecond)

	shortfalls := 0
	// measureGap runs one measured recovery against a fresh batch: the
	// holder authors n posts the reader has never seen and never will see
	// except through the recovery path itself.
	measureGap := func(n int, path string, run func(ids []string, target int)) {
		base := len(heldIDs(t, reader, holder.Pubkey()))
		before := coordSnapshot(t, ctx, reader)
		bridgeBefore := coordSnapshot(t, ctx, bridge)
		w1.drain(t)
		ids := publishNPosts(t, ctx, holder, n)
		target := base + n
		start := time.Now()
		run(ids, target)
		// The sweep fetches the recovery in 32-id batches each tick; a
		// 500-id batch needs more ticks than a two-minute window holds.
		achieved := waitShelfCount(ctx, reader, holder.Pubkey(), base+n, start.Add(300*time.Second))
		wall := time.Since(start).Milliseconds()
		count, bytes, byKind := w1.drain(t)
		closed := achieved >= base+n
		if !closed && !strings.HasPrefix(path, "plain") {
			// The reconciliation sessions and the fallback close; the
			// plain path's delivered-note ingest is the recorded open
			// finding (the artifact's closed field carries it; the
			// session file and the retired-context ticket track it).
			shortfalls++
		}
		rec(path, map[string]any{
			"gap":             n,
			"recovered":       achieved - base,
			"closed":          closed,
			"tag_watch_count": tagWatch.n.Load(),
			"wall_ms":         wall,
			"reader_counters": diffCounters(coordSnapshot(t, ctx, reader), before),
			"bridge_counters": diffCounters(coordSnapshot(t, ctx, bridge), bridgeBefore),
			"wire_events":     count,
			"wire_bytes":      bytes,
			"wire_by_kind":    byKind,
		})
	}

	// ---- Path A: plain want/Have enumeration, N=50 and N=500. A big
	// batch's fetch can exceed one event's id budget; the gap flow's own
	// sweep re-asks for the remainder, and the measurement records every
	// round it took.
	for _, n := range []int{50, 500} {
		n := n
		measureGap(n, "plain_have_enumeration_n"+strconv.Itoa(n), func(ids []string, target int) {
			for range 4 {
				var feed struct {
					Posts []struct {
						ID string `json:"id"`
					} `json:"posts"`
				}
				if err := reader.ActJSON(ctx, "post", "feed", map[string]any{
					"authors":    []string{holder.Pubkey()},
					"askNetwork": true,
				}, &feed); err != nil {
					t.Fatalf("path A feed ask (n=%d): %v", n, err)
				}
				time.Sleep(4 * time.Second)
				if len(heldIDs(t, reader, holder.Pubkey())) >= target {
					return
				}
			}
		})
	}

	// ---- Path B: kind-21009 Negentropy session, N=50 and N=500. One
	// session per (author, peer); a concluded session frees the pair, so
	// a truncated delivery is followed by a fresh session — the same
	// re-ask the gap flow's sweep performs.
	for _, n := range []int{50, 500} {
		n := n
		measureGap(n, "negentropy_session_n"+strconv.Itoa(n), func(ids []string, target int) {
			// One session per (author, peer); a concluded session frees
			// the pair, so a truncated delivery is followed by a fresh
			// session — the same re-ask the gap flow's sweep performs.
			// The tail wait lets the last session's exchange conclude
			// before the next measured case opens its own: a still-pending
			// entry silently swallows the next session's open (recorded in
			// the grilling session).
			for range 3 {
				reader.catchup.backfill.RequestAuthorReconciliation(holder.Pubkey(), bridge.Pubkey())
				time.Sleep(5 * time.Second)
			}
			time.Sleep(5 * time.Second)
		})
	}

	// ---- Fallback: the frames aim at the deaf peer, whose ears left the
	// wire after its document was ingested — the silence is real, the TTL
	// degrades once to the plain author want, and the bridge answers it.
	// The TTL shrinks around this case alone: the shipped five minutes
	// would spend the window waiting for a silence that is already known.
	oldFallbackTTL := network.ReconciliationAnswerTTL
	network.ReconciliationAnswerTTL = 900 * time.Millisecond
	defer func() { network.ReconciliationAnswerTTL = oldFallbackTTL }()
	measureGap(50, "fallback_on_timeout", func(ids []string, target int) {
		reader.catchup.backfill.RequestAuthorReconciliation(holder.Pubkey(), deaf.Pubkey())
	})
	rec("fallback_note", map[string]any{
		"ttl_ms": network.ReconciliationAnswerTTL.Milliseconds(),
		"deaf":   "capability document ingested on hub 1; the peer then disconnected and removed the relay, so no claim could answer inside the TTL",
	})

	// The wire story: the plain runs carry no reconciliation frames, the
	// sessions carry no want-less silences worth flagging — the assertion
	// that keeps the paths honestly separated.
	for _, s := range steps {
		if m, ok := s.Detail.(map[string]any); ok {
			if k, ok := m["wire_by_kind"].(map[int]int); ok && strings.HasPrefix(s.Step, "plain") && k[network.KindReconciliation] != 0 {
				t.Fatalf("plain path carried %d reconciliation frames", k[network.KindReconciliation])
			}
		}
	}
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
			"pins": cfg.RelayPins,
			"note": "deterministic scripted measurement; natural gaps (the holder's hub is unreachable to the reader's REQs); wire counts from a live hub REQ watcher and the counters panel",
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
