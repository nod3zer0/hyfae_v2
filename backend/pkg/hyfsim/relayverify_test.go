package hyfsim

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"
)

// TestRelayRendezvousVerificationRun is relay-topology ticket 03: the
// scripted run that answers, with numbers, what the substrate actually
// earns — and, just as honestly, what it does not yet deliver. Five
// personas on three hubs (two authors + the control reader on shared
// hubs, one foreign-hub stranger, one bridging reader), each measurement
// taken at the exact boundary its question is about: the coverage
// scoreboard around a follow, delivery through the authors-scoped REQ,
// non-delivery by two distinct causes (same-hub unfollowed vs foreign
// hub), the non-post kinds' cross-hub asymmetry (delivered to a reader
// inside the author's graph, absent for one outside it — ticket 05), the
// thin tag feed's routing report, and the wantlist op. It regenerates runs/relayverification/
// verification.json on every run — the evidence is reproducible by
// construction, and the assertions below are what make the day it stops
// being true a test failure, not a silent report change.
func TestRelayRendezvousVerificationRun(t *testing.T) {
	cfg := &Config{
		Net:    "relay",
		Relays: 3,
		RelayPins: map[string]int{
			"lena": 0, "tomas": 0, // community A's hub
			"kaya": 1,             // foreign hub
			"eva":  2, "david": 2, // bridge hub: the reader and a control
		},
		Personas: []PersonaConfig{
			{Name: "lena", Card: "relay verifier"},
			{Name: "tomas", Card: "relay verifier"},
			{Name: "kaya", Card: "relay verifier"},
			{Name: "eva", Card: "relay verifier"},
			{Name: "david", Card: "relay verifier"},
		},
	}
	w, err := NewWorld(cfg, t.TempDir())
	if err != nil {
		t.Fatalf("NewWorld: %v", err)
	}
	defer w.Shutdown()

	eva, lena, tomas, kaya := w.Persona("eva"), w.Persona("lena"), w.Persona("tomas"), w.Persona("kaya")
	ctx := context.Background()

	type step struct {
		Step   string `json:"step"`
		Detail any    `json:"detail"`
	}
	var steps []step
	rec := func(name string, d any) { steps = append(steps, step{Step: name, Detail: d}) }

	coverage := func(p *Persona) map[string]any {
		var c struct {
			TotalFollows     int     `json:"totalFollows"`
			ReachableFollows int     `json:"reachableFollows"`
			CoverageRatio    float64 `json:"coverageRatio"`
		}
		if err := p.ActJSON(ctx, "rendezvous", "coverage.get", nil, &c); err != nil {
			t.Fatalf("coverage.get: %v", err)
		}
		return map[string]any{"total": c.TotalFollows, "reachable": c.ReachableFollows, "ratio": c.CoverageRatio}
	}

	// Q1 "before the outbox fact": coverage with zero follows.
	rec("coverage_before_any_follow", coverage(eva))

	// Q1 around the follow, deliberately split: the follow edge lands
	// first (as it would via a client that followed without ever having
	// fetched the author's relay list), the outbox fact only after.
	if _, err := eva.Act(ctx, "follow", "add", jsonBytes(t, map[string]any{"pubkey": lena.Pubkey()})); err != nil {
		t.Fatalf("eva follow lena: %v", err)
	}
	covPre := coverage(eva)
	rec("coverage_after_follow_no_outbox_fact", covPre)
	if total, _ := covPre["total"].(int); total != 1 {
		t.Fatalf("coverage total = %v, want the follow edge to count 1", covPre["total"])
	}
	if reach, _ := covPre["reachable"].(int); reach != 0 {
		t.Fatalf("coverage reachable = %v before the outbox fact, want 0 — an author with no known relay must not count as addressable", covPre["reachable"])
	}

	eva.seedOutbox(lena) // the NIP-65-introduction stand-in + convergence Kick
	covPost := coverage(eva)
	rec("coverage_after_outbox_fact", covPost)
	if reach, _ := covPost["reachable"].(int); reach != 1 {
		t.Fatalf("coverage reachable = %v after the outbox fact, want 1 — follow-driven addressing never armed", covPost["reachable"])
	}

	// A follow-set change replans the pump. It is no longer the only
	// trigger — Convergence.OnConverged re-plans when the graph gains a hub
	// (ticket 05) — but the sequencing stays deliberate: this follow is what
	// makes the posts REQ carry lena at the moment her post is published, so
	// the delivery measured below is the follow trigger's, not the
	// convergence one's (which relayfanout_test.go measures on its own).
	if _, err := eva.Act(ctx, "follow", "add", jsonBytes(t, map[string]any{"pubkey": w.Persona("david").Pubkey()})); err != nil {
		t.Fatalf("eva follow david (replan trigger): %v", err)
	}

	// The three posts, one per hub, all tag:health.
	post := func(p *Persona, content string) string {
		var r struct {
			Note struct {
				ID string `json:"id"`
			} `json:"note"`
		}
		resp, err := p.Act(ctx, "post", "create", jsonBytes(t,
			map[string]any{"content": content, "tags": []string{"health"}}))
		if err != nil {
			t.Fatalf("%s post: %v", p.Name, err)
		}
		if err := json.Unmarshal(resp, &r); err != nil || r.Note.ID == "" {
			t.Fatalf("%s post response %s: %v", p.Name, resp, err)
		}
		return r.Note.ID
	}
	publishedAt := time.Now()
	pLena := post(lena, "lena cross-hub target post")
	pTomas := post(tomas, "tomas same-hub unfollowed control post")
	pKaya := post(kaya, "kaya foreign-hub unfollowed control post")

	// Q2: lena's post must cross; the two controls must not arrive —
	// for two different reasons (hub 0 REQ authors filter vs relay B
	// isolation), which is what distinguishes rendezvous from a bus.
	var arrivedAt time.Time
	deadline := time.Now().Add(30 * time.Second)
	for {
		if hasID(heldIDs(t, eva, lena.Pubkey()), pLena) {
			arrivedAt = time.Now()
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("lena's post never reached eva across hubs even after the replan")
		}
		time.Sleep(50 * time.Millisecond)
	}
	lagMs := arrivedAt.Sub(publishedAt).Milliseconds()
	rec("cross_hub_delivery", map[string]any{
		"post": pLena, "author": "lena", "reader": "eva",
		"authorHub": 0, "readerHub": 2, "lagMs": lagMs,
	})
	time.Sleep(1500 * time.Millisecond) // settle: controls had their chance to leak
	if hasID(heldIDs(t, eva, tomas.Pubkey()), pTomas) {
		t.Fatal("tomas's post reached eva despite the authors filter — REQ authors scoping is not holding")
	}
	if hasID(heldIDs(t, eva, kaya.Pubkey()), pKaya) {
		t.Fatal("kaya's post reached eva despite hub 1 never being in her plan — the fabric is a bus")
	}
	rec("non_delivery_controls", map[string]any{
		"sameHubUnfollowed_absent":    !hasID(heldIDs(t, eva, tomas.Pubkey()), pTomas),
		"foreignHubUnfollowed_absent": !hasID(heldIDs(t, eva, kaya.Pubkey()), pKaya),
	})

	// The non-post kinds, measured in both directions, which ADR 0036 made
	// asymmetric rather than symmetric-and-empty: eva FOLLOWS lena, so her
	// control REQ now plans lena's hub as soon as the outbox fact lands, and
	// lena's wiki revision + attachment surface on eva's reads (the reading
	// relayrun could only record as 0 of 457); lena follows nobody, so eva's
	// check vote lands on hub 2's store and stays invisible to her —
	// graph-scoped by construction, with the stranger hub left to the pull
	// path (ticket 06). The asymmetry is the claim: the fan-out is the graph,
	// not the world. (Community notes, kind 30005, were this probe's
	// original non-post kind; ticket 11 retired them in favor of
	// attachment check votes, kind 8823 — the graph-scoping question is
	// the same, asked of whichever non-post kind exists now.)
	var rev struct {
		Revision struct {
			ID string `json:"id"`
		} `json:"revision"`
	}
	if err := lena.ActJSON(ctx, "wiki", "publish", map[string]any{
		"dTag": "fluoride-facts", "title": "the facts", "content": "what the evidence says", "tags": []string{"health"},
	}, &rev); err != nil {
		t.Fatalf("lena wiki.publish: %v", err)
	}
	if _, err := lena.Act(ctx, "post", "attachContext", jsonBytes(t, map[string]any{
		"postId": pLena, "revisionId": rev.Revision.ID, "authorPubkey": lena.Pubkey(), "dTag": "fluoride-facts",
	})); err != nil {
		t.Fatalf("lena attachContext: %v", err)
	}
	// eva must hold lena's attachment locally before she can vote on it
	// (checkExists) — the direction ticket 05 opened, polled rather than
	// snapshot-read: cross-hub control delivery is a relay's asynchronous
	// stream, not the fake bus's synchronous handoff.
	var gc struct {
		Contexts []json.RawMessage `json:"contexts"`
	}
	if err := eva.ActJSON(ctx, "post", "getContext", map[string]any{"postId": pLena}, &gc); err != nil {
		t.Fatalf("eva getContext: %v", err)
	}
	if len(gc.Contexts) == 0 {
		settled := time.Now().Add(20 * time.Second)
		for time.Now().Before(settled) {
			time.Sleep(100 * time.Millisecond)
			if err := eva.ActJSON(ctx, "post", "getContext", map[string]any{"postId": pLena}, &gc); err != nil {
				t.Fatalf("eva getContext (cross-hub retry): %v", err)
			}
			if len(gc.Contexts) > 0 {
				break
			}
		}
	}
	if len(gc.Contexts) == 0 {
		t.Fatal("eva never read lena's cross-hub attachment — the graph-scoped control read (ADR 0036) never armed")
	}

	// The reverse direction too: eva holds P1 and its attachment (just
	// confirmed above) and answers it with a check vote — 8823 out on
	// her hub. The author's node, whose pump's kinds-only REQ knows
	// only hub 0, is the reader-side mirror of the same gap.
	if _, err := eva.Act(ctx, "community", "vote", jsonBytes(t, map[string]any{
		"postId": pLena, "target": "attachment", "checkAuthor": lena.Pubkey(),
		"attacher": lena.Pubkey(), "dTag": "fluoride-facts", "agree": false,
	})); err != nil {
		t.Fatalf("eva community.vote: %v", err)
	}
	time.Sleep(1500 * time.Millisecond)
	hubAtt, hubVotes := int64(0), int64(0)
	for _, h := range w.fabric.live {
		if h.URL == lena.home.ID {
			if n, err := h.Count(ctx, nostr.Filter{Kinds: []int{30007}}); err == nil {
				hubAtt = n
			}
		}
		if h.URL == eva.home.ID {
			if n, err := h.Count(ctx, nostr.Filter{Kinds: []int{8823}}); err == nil {
				hubVotes = n
			}
		}
	}
	var lenaView struct {
		Contexts []struct {
			Tally float64 `json:"tally"`
			Tier  string  `json:"tier"`
		} `json:"contexts"`
	}
	if err := lena.ActJSON(ctx, "post", "getContext", map[string]any{"postId": pLena}, &lenaView); err != nil {
		t.Fatalf("lena getContext: %v", err)
	}
	// The direction that stays shut, asserted so the widening can never
	// quietly become global: lena's graph is empty, so hub 2 is not in her
	// plan and eva's vote never reaches her node — her own tally on her own
	// article stays at the unvoted baseline (0, no tier).
	if len(lenaView.Contexts) != 1 || lenaView.Contexts[0].Tally != 0 || lenaView.Contexts[0].Tier != "" {
		t.Fatalf("lena's view = %+v, want the unvoted baseline — eva's vote off a hub outside her graph outran it", lenaView.Contexts)
	}
	rec("nonpost_kinds_cross_hub", map[string]any{
		"hub0_30007_events":       hubAtt,
		"hub2_8823_events":        hubVotes,
		"eva_visible_contexts":    len(gc.Contexts),
		"lena_tally_unchanged":    len(lenaView.Contexts) == 1 && lenaView.Contexts[0].Tally == 0,
		"reader_knows_author_hub": covPost["reachable"] == 1,
	})
	if hubAtt == 0 {
		t.Fatal("the 30007 never reached hub 0's store — ADR 0035's publish leg is broken")
	}

	// Q3: the thin tag feed's routing decision, observed.
	var tagged struct {
		Posts []struct {
			ID string `json:"id"`
		} `json:"posts"`
		ConsultedRelays []string `json:"consultedRelays"`
	}
	if err := eva.ActJSON(ctx, "post", "feed", map[string]any{"tag": "health", "limit": 10}, &tagged); err != nil {
		t.Fatalf("eva tag feed: %v", err)
	}
	rec("thin_tag_feed_routing", map[string]any{
		"consulted_relays":   tagged.ConsultedRelays,
		"feed_posts":         len(tagged.Posts),
		"bootstrap_neutered": true,
	})

	// Q4: the wantlist op is client-driven — nothing in a sim run
	// self-generates it; record what one explicit call does.
	wlResp, wlErr := eva.Act(ctx, "rendezvous", "wantlist.broadcast",
		jsonBytes(t, map[string]any{"tags": []string{"health"}}))
	rec("wantlist_broadcast", map[string]any{
		"response": json.RawMessage(wlResp),
		"error": func() string {
			if wlErr != nil {
				return wlErr.Error()
			}
			return ""
		}(),
	})

	// Hub ledgers, end of run.
	var hubs []map[string]any
	for i, h := range w.fabric.live {
		row := map[string]any{"index": i, "url": h.URL}
		if n, err := h.Count(ctx, nostr.Filter{}); err == nil {
			row["stored"] = n
		}
		hubs = append(hubs, row)
	}
	rec("hub_ledgers_end", hubs)

	// The evidence file.
	out := map[string]any{
		"generated": time.Now().Format(time.RFC3339),
		"topology": map[string]any{
			"hubs": 3,
			"pins": cfg.RelayPins,
			"note": "two community hubs + bridge; eva follows lena (hub 0) and david (own hub); tomas shares lena's hub unfollowed; kaya is on a foreign hub unfollowed",
		},
		"steps": steps,
	}
	dir := filepath.Join("..", "..", "runs", "relayverification")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir evidence: %v", err)
	}
	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		t.Fatalf("marshal evidence: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "verification.json"), data, 0o644); err != nil {
		t.Fatalf("write evidence: %v", err)
	}
}
