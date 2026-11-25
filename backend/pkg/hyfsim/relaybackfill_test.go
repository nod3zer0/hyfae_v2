package hyfsim

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/localrelay"
)

// relaybackfill_test.go is the scripted gate for the backfiller on the
// relay fabric: the dangling-thread shape the fake-bus boot race produced
// at one engine in fifty (the radek finding — a comment whose parent post
// this node never subscribed to, and a ratings trail that FK-drops against
// it), rebuilt deliberately on the real substrate and then required to
// heal through the two-layer path ADR 0015 specifies. Early ratings now remain
// bounded foreign orphans: retained, explicitly root-missing and adopted on
// root arrival rather than mistaken for verified or complete trust evidence.
//
// The topology is the minimum that forces the two layers apart: alice
// authors on hub 0; bob is homed on hub 1, follows carol (also hub 1) and
// NOT alice. bob's posts REQ authors {bob, carol} therefore never dials
// hub 0 for alice's kind-1, and his control REQ (kinds-only, graph-planned
// to hub 1) delivers carol's kind-1111 comment under it. The parent is
// gap-detectable and unfillable from bob's own read set: Layer 1's by-id
// query plans bob's hub, which does not hold it; only the relay fetch-request
// layer — FetchRequest on bob's hub, carol's Fulfiller answering verbatim into
// that same hub, the next sweep's Layer 1 finding what the delivery
// dropped there — can close it. The follow/unfollow test rides the same
// fabric to pin the other half of the user-visible contract: follow edges
// open the authors-scoped dial, unfollows close it again, and the
// backfill's presence must not leak the closed one open.

// backfillGateWorld boots the three-persona cross-hub cast with a
// compressed sweep so a gap-to-fill round lands in seconds; the sweep
// knob is cadence-only (Backfill.SweepInterval), every protocol step
// inside a sweep is the app's.
func backfillGateWorld(t *testing.T, mutate func(*Config)) (*World, func()) {
	t.Helper()
	cfg := &Config{
		Net:    "relay",
		Relays: 2,
		RelayPins: map[string]int{
			"alice": 0, // the unreachable-to-bob author: bob's REQs never dial hub 0 for her kind-1
			"carol": 1, // the bridge: followed by bob, holds alice's post, can serve it
			"bob":   1, // the reader with the dangling thread
		},
		BackfillSweep: 200 * time.Millisecond,
		Personas: []PersonaConfig{
			{Name: "alice", Card: "relay backfill verifier"},
			{Name: "carol", Card: "relay backfill verifier"},
			{Name: "bob", Card: "relay backfill verifier"},
		},
	}
	if mutate != nil {
		mutate(cfg)
	}
	w, err := NewWorld(cfg, t.TempDir())
	if err != nil {
		t.Fatalf("NewWorld: %v", err)
	}
	return w, func() { w.Shutdown() }
}

// edge seeds one follow with its NIP-65 introduction, the same order
// seedFollows uses: the outbox fact first, so the follow.add's pump replan
// plans with it already in the view.
func edge(t *testing.T, follower, followed *Persona) {
	t.Helper()
	follower.seedOutbox(followed)
	if _, err := follower.Act(context.Background(), "follow", "add",
		jsonBytes(t, map[string]any{"pubkey": followed.Pubkey()})); err != nil {
		t.Fatalf("%s follow %s: %v", follower.Name, followed.Name, err)
	}
}

// posted authors a post and returns its id.
func posted(t *testing.T, p *Persona, content string) string {
	t.Helper()
	var r struct {
		Note struct {
			ID string `json:"id"`
		} `json:"note"`
	}
	if err := p.ActJSON(context.Background(), "post", "create",
		map[string]any{"content": content, "tags": []string{"backfillgate"}}, &r); err != nil {
		t.Fatalf("%s post.create: %v", p.Name, err)
	}
	if r.Note.ID == "" {
		t.Fatalf("%s post.create response missing note id", p.Name)
	}
	return r.Note.ID
}

// holdsPost asks the post module itself — the engine's view, not the raw
// store — whether this persona holds the post.
func holdsPost(t *testing.T, p *Persona, postID string) bool {
	t.Helper()
	err := p.ActJSON(context.Background(), "post", "get", map[string]any{"postId": postID}, &json.RawMessage{})
	if err != nil && os.Getenv("HYFSIM_NOTICE_STATIC") != "" {
		trimmed := postID
		if len(trimmed) > 8 {
			trimmed = trimmed[:8]
		}
		t.Logf("HOLDSDIAG %s post.get %s: %v", p.Name, trimmed, err)
	}
	return err == nil
}

// ratedHere asks the rating repository directly: a row proves rating ingest
// retained the rater's annotation, not that its target root is held or verified.
// requireRatingOrphan distinguishes that pending state from later root adoption.
func ratedHere(t *testing.T, p *Persona, postID, raterPubkey string) bool {
	t.Helper()
	_, err := p.store.Ratings().Get(context.Background(), postID, raterPubkey)
	return err == nil
}

// pendingRatingOrphan reads the same public inventory as the adoption proof.
// It never treats relay storage, transport delivery, or a raw cache as evidence
// that this persona's rating module has adopted the pending annotation.
func pendingRatingOrphan(t *testing.T, p *Persona, postID, raterPubkey string) bool {
	t.Helper()
	if !ratedHere(t, p, postID, raterPubkey) {
		return false
	}
	var response struct {
		Rows []struct {
			Kind         string `json:"kind"`
			ReferenceID  string `json:"referenceId"`
			MissingRoot  bool   `json:"missingRoot"`
			RootState    string `json:"rootState"`
			NetworkState string `json:"networkState"`
			Protected    bool   `json:"protected"`
		} `json:"rows"`
	}
	if err := p.ActJSON(context.Background(), "storage", "orphans", map[string]any{}, &response); err != nil {
		return false
	}
	wantID := postID + ":" + raterPubkey
	for _, row := range response.Rows {
		if row.Kind == "orphan:rating" && row.ReferenceID == wantID {
			return row.MissingRoot && row.RootState == "missing-locally" && row.NetworkState == "unknown" && !row.Protected
		}
	}
	return false
}

// requireRatingOrphan uses the public storage inventory to prove whether the
// retained rating is pending behind a missing local root. Missing locally never
// means absent from the network, verified locally, or complete per-tag evidence.
func requireRatingOrphan(t *testing.T, p *Persona, postID, raterPubkey string, wantMissing bool) {
	t.Helper()
	var response struct {
		Rows []struct {
			Kind         string `json:"kind"`
			ReferenceID  string `json:"referenceId"`
			MissingRoot  bool   `json:"missingRoot"`
			RootState    string `json:"rootState"`
			NetworkState string `json:"networkState"`
			Protected    bool   `json:"protected"`
		} `json:"rows"`
	}
	if err := p.ActJSON(context.Background(), "storage", "orphans", map[string]any{}, &response); err != nil {
		t.Fatalf("%s storage.orphans: %v", p.Name, err)
	}
	wantID := postID + ":" + raterPubkey
	for _, row := range response.Rows {
		if row.Kind != "orphan:rating" || row.ReferenceID != wantID {
			continue
		}
		if !wantMissing {
			t.Fatalf("%s kept %s marked as root-missing after root adoption: %+v", p.Name, wantID, row)
		}
		if !row.MissingRoot || row.RootState != "missing-locally" || row.NetworkState != "unknown" || row.Protected {
			t.Fatalf("%s retained rating masquerades as verified/protected evidence: %+v", p.Name, row)
		}
		return
	}
	if wantMissing {
		t.Fatalf("%s has no pending foreign-orphan inventory row for %s", p.Name, wantID)
	}
}

// commentIDs lists the comment ids the persona's comment module holds for
// the root.
func commentIDs(t *testing.T, p *Persona, rootID string) []string {
	t.Helper()
	var resp struct {
		Comments []struct {
			ID string `json:"id"`
		} `json:"comments"`
	}
	if err := p.ActJSON(context.Background(), "comment", "list", map[string]any{"rootId": rootID}, &resp); err != nil {
		t.Fatalf("%s comment.list: %v", p.Name, err)
	}
	out := make([]string, len(resp.Comments))
	for i, c := range resp.Comments {
		out[i] = c.ID
	}
	return out
}

// ephemeralCapture subscribes to hub for the given kinds and records what
// crosses it live. The capture — not a store count — is the only faithful
// measurement of a coordination event's passage: most of the protocol's
// kinds (21001/21003/21004/21005) fall in the 20000-30000 ephemeral range
// (the want-list leg, 30008, moved out of it under relays-as-trackers
// ticket 12), and a khatru relay routes ephemeral events to its live subscribers
// without ever storing them. An after-the-fact Count of kind 21004 reads
// zero on a hub where the FetchRequest demonstrably crossed — the rows
// were never going to exist; the events exist only in the moment of
// forwarding. Start the capture before the scenario can produce the event
// class; returned seen() snapshots what arrived so far.
func ephemeralCapture(t *testing.T, hub *localrelay.LocalRelay, kinds []int) func() []nostr.Event {
	t.Helper()
	relay, err := nostr.RelayConnect(context.Background(), hub.URL)
	if err != nil {
		t.Fatalf("capture dial %s: %v", hub.URL, err)
	}
	sub, err := relay.Subscribe(context.Background(), nostr.Filters{{Kinds: kinds}})
	if err != nil {
		_ = relay.Close()
		t.Fatalf("capture subscribe %s: %v", hub.URL, err)
	}
	var mu sync.Mutex
	var got []nostr.Event
	done := make(chan struct{})
	go func() {
		for {
			select {
			case <-done:
				return
			case evt := <-sub.Events:
				if evt == nil {
					return
				}
				mu.Lock()
				got = append(got, *evt)
				mu.Unlock()
			}
		}
	}()
	t.Cleanup(func() {
		close(done)
		sub.Unsub()
		_ = relay.Close()
	})
	return func() []nostr.Event {
		mu.Lock()
		defer mu.Unlock()
		out := make([]nostr.Event, len(got))
		copy(out, got)
		return out
	}
}

// waitFor polls cond until true or the deadline; returns the last reading.
func waitFor(d time.Duration, cond func() bool) bool {
	deadline := time.Now().Add(d)
	for {
		if cond() {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// TestRelayBackfillHealsDanglingThread is the positive gate: the thread
// breaks for bob exactly the way radek broke, and the backfill closes it —
// Layer 2 (not Layer 1, not a lucky subscription) doing the carrying, and
// bob's modules (not just a cache entry) ending up with both halves.
func TestRelayBackfillHealsDanglingThread(t *testing.T) {
	w, done := backfillGateWorld(t, nil)
	defer done()
	ctx := context.Background()
	alice, carol, bob := w.Persona("alice"), w.Persona("carol"), w.Persona("bob")

	edge(t, carol, alice) // carol can reach hub 0 for alice's kind-1
	edge(t, bob, carol)   // bob's read set: his hub, and carol's hub — the same hub

	// The protocol-evidence capture, stood before any content exists: the
	// FetchRequest and its answers are ephemeral-kind events (20000-30000),
	// which the relay forwards to subscribers and never stores, so the
	// passage has to be recorded live. See ephemeralCapture.
	bobHub := hubAt(t, w, bob.home.ID)
	seen := ephemeralCapture(t, bobHub, []int{21001, 21003, 21004})

	rootID := posted(t, alice, "alice's root, authored where bob cannot read it")
	// Carol must hold the root before commenting through it: her author-REQ
	// dial of hub 0 is the fact that makes her a serving peer.
	if !waitFor(30*time.Second, func() bool { return holdsPost(t, carol, rootID) }) {
		t.Fatal("carol never read alice's root across hubs — the author-REQ path is broken before the gate starts")
	}

	var cmt struct {
		Comment struct {
			ID string `json:"id"`
		} `json:"comment"`
	}
	if err := carol.ActJSON(ctx, "comment", "create",
		map[string]any{"rootId": rootID, "content": "carol's comment, landing where bob can read it", "agreement": 0.6, "quality": 0.8}, &cmt); err != nil {
		t.Fatalf("carol comment.create: %v", err)
	}
	// radek's OTHER half: a rating, which lands on bob like the comment
	// does (kind 8801 crosses his hub) before the missing post row exists.
	// It remains bounded pending evidence rather than the retired FK-drop.
	if err := carol.ActJSON(ctx, "rating", "rate",
		map[string]any{"postId": rootID, "agreement": 0.6, "quality": 0.8}, &json.RawMessage{}); err != nil {
		t.Fatalf("carol rating.rate: %v", err)
	}

	// The radek shape, reproduced: bob's control REQ delivers the comment's
	// event (it is a control kind) while the parent stays unreachable — so
	// the comment module refuses the row. Bob has neither the root nor its
	// comment, while the rating is present only as pending foreign-orphan
	// evidence. Checked just after publish, before a fetch round (two sweep
	// intervals, responder jitter and relay hops) could complete: root/comment
	// adoption is the positive proof, and NoBackfill is the timed control.
	if !waitFor(10*time.Second, func() bool { return pendingRatingOrphan(t, bob, rootID, carol.Pubkey()) }) {
		t.Fatalf("carol's kind-8801 rating did not become bounded pending root-missing evidence (held rating=%t root=%t comments=%d)",
			ratedHere(t, bob, rootID, carol.Pubkey()), holdsPost(t, bob, rootID), len(commentIDs(t, bob, rootID)))
	}
	if holdsPost(t, bob, rootID) || len(commentIDs(t, bob, rootID)) > 0 {
		t.Fatal("bob holds the thread from the start — the topology failed to reproduce the dangling shape")
	}
	if !ratedHere(t, bob, rootID, carol.Pubkey()) {
		t.Fatal("carol's foreign rating was not retained as bounded pending evidence before its root existed")
	}
	requireRatingOrphan(t, bob, rootID, carol.Pubkey(), true)

	// The heal, end to end: the fetched root landing in bob's repository is
	// Layer 2's completion (carol's Fulfiller answering his FetchRequest by
	// publishing it verbatim into his own hub, his next sweep's Layer 1
	// query reading it back); the comment reappearing is the harness's
	// replay of its delivery cache against the now-present parent — the
	// stand-in for the app pump's persisted-since re-read.
	if !waitFor(60*time.Second, func() bool { return holdsPost(t, bob, rootID) }) {
		t.Fatal("bob never got alice's root through the backfill — the two-layer fill is not working on the fabric")
	}
	if !waitFor(15*time.Second, func() bool { return hasID(commentIDs(t, bob, rootID), cmt.Comment.ID) }) {
		t.Fatal("bob got the root but the refused comment never reattached — the delivery-cache replay is not healing modules")
	}
	if !waitFor(15*time.Second, func() bool { return ratedHere(t, bob, rootID, carol.Pubkey()) }) {
		t.Fatal("the root healed but carol's rating is no longer held by bob's rating module")
	}
	requireRatingOrphan(t, bob, rootID, carol.Pubkey(), false)

	// Protocol evidence, so the heal is proven to have taken the Layer-2
	// route rather than some widened subscription. The coordination kinds
	// are ephemeral — the relay forwards them and stores nothing — so the
	// evidence is this hub's live capture, not a store count that could
	// never hold one: bob's own FetchRequest naming the root must have
	// crossed it, and carol's answer (a Have or the fulfillment marker)
	// must have crossed it on its way to him. What is durable — alice's
	// root itself, kind 1, stored on bob's hub — a count can still prove:
	// content that only ever left alice's hub via carol's verbatim delivery.
	var sawFetch, sawAnswer bool
	for _, evt := range seen() {
		switch evt.Kind {
		case 21004:
			if evt.PubKey == bob.Pubkey() && strings.Contains(evt.Content, rootID) {
				sawFetch = true
			}
		case 21001, 21003:
			if evt.PubKey == carol.Pubkey() {
				sawAnswer = true
			}
		}
	}
	if !sawFetch {
		t.Fatalf("no FetchRequest for the root ever crossed bob's hub — the fill skipped the peer-fetch layer")
	}
	if !sawAnswer {
		t.Fatalf("bob asked but carol never answered on his hub — the responder leg is not serving")
	}
	if n, err := bobHub.Count(ctx, nostr.Filter{IDs: []string{rootID}}); err != nil || n == 0 {
		t.Fatalf("alice's root sits on bob's hub %d times (err %v) after the heal — delivery did not route through it", n, err)
	}
}

// TestRelayBackfillControlStaysBroken is the A/B control: the identical
// scenario with Config.NoBackfill, where the pump's one-minute window is
// the whole history model — exactly the sim-physics that made the fake-bus
// race permanent. bob must stay blind, so the positive test's pass is on
// the backfill's record and not on topology luck.
func TestRelayBackfillControlStaysBroken(t *testing.T) {
	w, done := backfillGateWorld(t, func(c *Config) { c.NoBackfill = true })
	defer done()
	alice, carol, bob := w.Persona("alice"), w.Persona("carol"), w.Persona("bob")

	edge(t, carol, alice)
	edge(t, bob, carol)
	rootID := posted(t, alice, "alice's root, authored where bob cannot read it")
	if !waitFor(30*time.Second, func() bool { return holdsPost(t, carol, rootID) }) {
		t.Fatal("carol never read alice's root across hubs — the author-REQ path is broken before the control starts")
	}
	if err := carol.ActJSON(context.Background(), "comment", "create",
		map[string]any{"rootId": rootID, "content": "carol's comment, orphaned for bob", "agreement": 0.6, "quality": 0.8}, &json.RawMessage{}); err != nil {
		t.Fatalf("carol comment.create: %v", err)
	}
	if err := carol.ActJSON(context.Background(), "rating", "rate",
		map[string]any{"postId": rootID, "agreement": 0.6, "quality": 0.8}, &json.RawMessage{}); err != nil {
		t.Fatalf("carol rating.rate: %v", err)
	}

	// Longer than several sweep intervals and the delivery jitter: without
	// the backfill legs there is nothing to run, so anything arriving here
	// would mean the positive test was leaking through a path NoBackfill
	// does not actually close.
	time.Sleep(20 * time.Second)
	if holdsPost(t, bob, rootID) {
		t.Fatal("bob read the cross-hub root with NoBackfill set — something other than the backfill is healing this")
	}
	if len(commentIDs(t, bob, rootID)) > 0 {
		t.Fatal("bob's comment module holds the orphaned comment with NoBackfill set — the FK-refused row is not being refused")
	}
	if !ratedHere(t, bob, rootID, carol.Pubkey()) {
		t.Fatal("NoBackfill discarded the bounded foreign rating instead of retaining it as pending evidence")
	}
	requireRatingOrphan(t, bob, rootID, carol.Pubkey(), true)
}

// TestRelayFollowUnfollowCutOver is follows/unfollows on the live fabric:
// the follow edge (with its introduction) opens the authors-scoped dial to
// the followed author's hub, posts land; the unfollow replans the dial
// shut, and posts stop — the backfill, running throughout, must not
// launder the closed edge back open.
func TestRelayFollowUnfollowCutOver(t *testing.T) {
	cfg := &Config{
		Net:    "relay",
		Relays: 2,
		RelayPins: map[string]int{
			"alice": 0, // author on hub 0
			"bob":   1, // reader on hub 1: every arrival of hers must ride the authors-scoped dial
		},
		BackfillSweep: 200 * time.Millisecond,
		Personas: []PersonaConfig{
			{Name: "alice", Card: "relay follow-cutover verifier"},
			{Name: "bob", Card: "relay follow-cutover verifier"},
		},
	}
	w, err := NewWorld(cfg, t.TempDir())
	if err != nil {
		t.Fatalf("NewWorld: %v", err)
	}
	defer w.Shutdown()
	ctx := context.Background()
	alice, bob := w.Persona("alice"), w.Persona("bob")

	edge(t, bob, alice)
	if !waitFor(15*time.Second, func() bool {
		_, posts := bob.stack.plan()
		return hasID(posts, alice.home.ID)
	}) {
		posts, _ := bob.stack.plan()
		t.Fatalf("bob's posts subscription never planned alice's hub %s (plan %v) — the follow-replan is not arming", alice.home.ID, posts)
	}

	followedID := posted(t, alice, "posted while followed")
	if !waitFor(30*time.Second, func() bool { return holdsPost(t, bob, followedID) }) {
		t.Fatal("bob never read alice's post while following her — the authors-scoped cross-hub delivery is broken")
	}

	if _, err := bob.Act(ctx, "follow", "remove", jsonBytes(t, map[string]any{"pubkey": alice.Pubkey()})); err != nil {
		t.Fatalf("bob follow.remove alice: %v", err)
	}
	if !waitFor(15*time.Second, func() bool {
		_, posts := bob.stack.plan()
		return !hasID(posts, alice.home.ID)
	}) {
		posts, _ := bob.stack.plan()
		t.Fatalf("bob's posts subscription still dials the unfollowed author's hub %s (plan %v) — the unfollow-replan never closed it", alice.home.ID, posts)
	}

	// One wall-clock second past the unfollow, deliberately: nostr
	// timestamps are whole seconds and the backfill's author-gap cursor is
	// inclusive at second precision, so content published in the SAME
	// second as bob's oldest held note from alice would pass the cursor's
	// wire filter (until = oldest, inclusive). That boundary case is now
	// closed client-side too — paginate delivers only notes strictly older
	// than the cursor (relay-robustness ticket 02,
	// TestBackfill_PaginateHoldsTheCursorSecond pins it) — but the spacing
	// stays so this window measures the WIRE filter's exclusion rather than
	// the client-side one: pump, Layer 1, Layer 2 — all closed, all swept.
	time.Sleep(1200 * time.Millisecond)
	unfollowedID := posted(t, alice, "posted after the unfollow")
	// A negative that must be given time: sweeps run throughout this window
	// (200 ms apart), so an author gap or a leak would have ample ticks to
	// carry the post to bob. What he keeps is the pre-unfollow history.
	time.Sleep(5 * time.Second)
	if holdsPost(t, bob, unfollowedID) {
		t.Fatal("bob read alice's post after unfollowing her — the closed edge is still a delivery path")
	}
	if !holdsPost(t, bob, followedID) {
		t.Fatal("the unfollow cut bob's history away — replan tore content it should have left alone")
	}
}

// hubAt returns the live hub by URL.
func hubAt(t *testing.T, w *World, url string) *localrelay.LocalRelay {
	t.Helper()
	for _, h := range w.fabric.live {
		if h.URL == url {
			return h
		}
	}
	t.Fatalf("no hub with URL %s", url)
	return nil
}
