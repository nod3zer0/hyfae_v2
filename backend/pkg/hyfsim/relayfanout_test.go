package hyfsim

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"
)

// relayfanout_test.go is relay-topology ticket 05's scripted proof: a node's
// standing control-plane subscription reads the hubs its social graph
// publishes to, and only those.
//
// The shape it exists to overturn is what relayrun (ticket 04) measured at
// 50 personas over 3014 turns: 457 attached checks (ADR 0035 kind:30007)
// published across three hubs, and none of them reaching a reader homed
// elsewhere — a kinds-only REQ names no author and no tag, so it plans
// nothing, and an empty plan is the pinned fallback: home, for the whole
// session. Here the hole is opened and closed in one run at the granularity
// where each claim separates: the plan's shape before and after the graph
// learns a hub, the delivery that shape buys, and the stranger hub the
// widening deliberately does not reach (ticket 06's pull path).
func TestRelayControlPlaneFanOut(t *testing.T) {
	cfg := &Config{
		Net:    "relay",
		Relays: 3,
		RelayPins: map[string]int{
			"mira": 0, // the followed author: her hub is the one the plan must gain
			"ivo":  1, // the reader: his own pin is all the pre-ticket plan knew
			"nils": 2, // followed by nobody: his hub must stay out of the plan
		},
		Personas: []PersonaConfig{
			{Name: "mira", Card: "relay fan-out verifier"},
			{Name: "ivo", Card: "relay fan-out verifier"},
			{Name: "nils", Card: "relay fan-out verifier"},
		},
	}
	w, err := NewWorld(cfg, t.TempDir())
	if err != nil {
		t.Fatalf("NewWorld: %v", err)
	}
	defer w.Shutdown()

	mira, ivo, nils := w.Persona("mira"), w.Persona("ivo"), w.Persona("nils")
	ctx := context.Background()

	controlPlan := func(p *Persona) []string {
		control, _ := p.stack.plan()
		return control
	}
	inPlan := func(plan []string, hub string) bool {
		for _, u := range plan {
			if u == hub {
				return true
			}
		}
		return false
	}
	// waitForPlan polls because the growth the plan records happens on
	// convergence's goroutine: the outbox fact lands, a pass runs, the pass
	// gains a hub, and only then does the replan re-stand the subscription.
	waitForPlan := func(p *Persona, want int) []string {
		t.Helper()
		deadline := time.Now().Add(15 * time.Second)
		for {
			plan := controlPlan(p)
			if len(plan) == want || time.Now().After(deadline) {
				return plan
			}
			time.Sleep(50 * time.Millisecond)
		}
	}

	// Day zero: no graph, so the control REQ plans the pin and nothing else.
	// This is the whole pre-ticket behaviour in one line — every node's
	// control ears sat on its own hub.
	if plan := controlPlan(ivo); len(plan) != 1 || plan[0] != ivo.home.ID {
		t.Fatalf("day-zero control plan = %v, want just the home hub %s", plan, ivo.home.ID)
	}

	// A follow edge alone cannot widen the plan: an author whose relay this
	// node has never seen is still not addressable. The replan fires, and
	// the plan it re-stands is the same one.
	if _, err := ivo.Act(ctx, "follow", "add", jsonBytes(t, map[string]any{"pubkey": mira.Pubkey()})); err != nil {
		t.Fatalf("ivo follow mira: %v", err)
	}
	time.Sleep(1500 * time.Millisecond)
	if plan := controlPlan(ivo); inPlan(plan, mira.home.ID) {
		t.Fatalf("control plan %v widened on a follow edge alone — the plan follows known outboxes, not wishes", plan)
	}

	// The outbox fact is the trigger, with no follow-set change after it:
	// knowledge arriving is exactly the event the OnConverged hook exists
	// for, and the one ticket 03 had to sequence around.
	ivo.seedOutbox(mira)
	plan := waitForPlan(ivo, 2)
	if !inPlan(plan, mira.home.ID) {
		t.Fatalf("control plan %v never gained the followed author's hub %s — ADR 0036's graph plan never armed", plan, mira.home.ID)
	}
	if !inPlan(plan, ivo.home.ID) {
		t.Fatalf("control plan %v dropped the reader's own hub — a pin keeps its ears whatever coverage selects", plan)
	}

	// The delivery that shape buys: mira posts, and attaches a wiki revision
	// to her own post on her own hub. The post crosses on the author-scoped
	// REQ (that path predates this ticket); the attachment is the control
	// kind that relayrun proved stays home.
	// The run's posts, one per hub, through the same op shape the LLM
	// personas drive.
	post := func(p *Persona, content string) string {
		var r struct {
			Note struct {
				ID string `json:"id"`
			} `json:"note"`
		}
		resp, err := p.Act(ctx, "post", "create", jsonBytes(t,
			map[string]any{"content": content, "tags": []string{"health"}}))
		if err != nil {
			t.Fatalf("%s post.create: %v", p.Name, err)
		}
		if err := json.Unmarshal(resp, &r); err != nil || r.Note.ID == "" {
			t.Fatalf("%s post.create response %s: %v", p.Name, resp, err)
		}
		return r.Note.ID
	}
	postID := post(mira, "mira's post, authored on hub 0")
	deadline := time.Now().Add(30 * time.Second)
	for {
		if hasID(heldIDs(t, ivo, mira.Pubkey()), postID) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("mira's post never reached ivo across hubs — the posts path regressed")
		}
		time.Sleep(50 * time.Millisecond)
	}

	var rev struct {
		Revision struct {
			ID string `json:"id"`
		} `json:"revision"`
	}
	if err := mira.ActJSON(ctx, "wiki", "publish", map[string]any{
		"dTag": "mira-facts", "title": "mira's revision", "content": "attached on her own hub", "tags": []string{"health"},
	}, &rev); err != nil {
		t.Fatalf("mira wiki.publish: %v", err)
	}
	if _, err := mira.Act(ctx, "post", "attachContext", jsonBytes(t, map[string]any{
		"postId": postID, "revisionId": rev.Revision.ID, "authorPubkey": mira.Pubkey(), "dTag": "mira-facts",
	})); err != nil {
		t.Fatalf("mira attachContext: %v", err)
	}

	// The measurement relayrun could only record as zero: the row lives on
	// mira's hub, and the reader homed elsewhere now reads it. Poll, because
	// the relay's EOSE-backed delivery is asynchronous by design.
	var contexts []json.RawMessage
	deadline = time.Now().Add(20 * time.Second)
	for {
		var gc struct {
			Contexts []json.RawMessage `json:"contexts"`
		}
		if err := ivo.ActJSON(ctx, "post", "getContext", map[string]any{"postId": postID}, &gc); err != nil {
			t.Fatalf("ivo getContext: %v", err)
		}
		contexts = gc.Contexts
		if len(contexts) > 0 || time.Now().After(deadline) {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if len(contexts) == 0 {
		t.Fatalf("ivo sees %d contexts on mira's post — the cross-hub attachment read that relayrun measured as 0/457 is still closed",
			len(contexts))
	}

	// The residual, asserted rather than hoped away: nils publishes the same
	// shape on a hub where nobody ivo follows lives, and none of it arrives.
	// The widening follows the graph; the stranger hub is ticket 06's pull
	// path, and this is the guard that it stays a separate decision.
	nilsPostID := post(nils, "nils's post, on a hub ivo has no route to")
	var nilsRev struct {
		Revision struct {
			ID string `json:"id"`
		} `json:"revision"`
	}
	if err := nils.ActJSON(ctx, "wiki", "publish", map[string]any{
		"dTag": "nils-facts", "title": "nils's revision", "content": "attached on a stranger hub", "tags": []string{"health"},
	}, &nilsRev); err != nil {
		t.Fatalf("nils wiki.publish: %v", err)
	}
	if _, err := nils.Act(ctx, "post", "attachContext", jsonBytes(t, map[string]any{
		"postId": nilsPostID, "revisionId": nilsRev.Revision.ID, "authorPubkey": nils.Pubkey(), "dTag": "nils-facts",
	})); err != nil {
		t.Fatalf("nils attachContext: %v", err)
	}
	time.Sleep(1500 * time.Millisecond) // settle: hub 2 had its chance to leak

	if got := controlPlan(ivo); inPlan(got, nils.home.ID) {
		t.Fatalf("control plan %v grew to a hub nobody in the graph publishes to — the plan went global, not graph-scoped", got)
	}
	var strangerGC struct {
		Contexts []json.RawMessage `json:"contexts"`
	}
	if err := ivo.ActJSON(ctx, "post", "getContext", map[string]any{"postId": nilsPostID}, &strangerGC); err != nil {
		t.Fatalf("ivo getContext on nils's post: %v", err)
	}
	if len(strangerGC.Contexts) > 0 {
		t.Fatalf("ivo read %d contexts off a hub outside his graph — the fan-out is wider than the graph it claims",
			len(strangerGC.Contexts))
	}

	// The hub's own store proves the publish leg worked, so the absence
	// above is a read-side scope decision and not content that never left
	// its author: exactly the distinction relayrun's hub ledger made at scale.
	var onNilsHub int64
	for _, h := range w.fabric.live {
		if h.URL != nils.home.ID {
			continue
		}
		n, err := h.Count(ctx, nostr.Filter{Kinds: []int{30007}})
		if err != nil {
			t.Fatalf("count hub 2 attachments: %v", err)
		}
		onNilsHub = n
	}
	if onNilsHub == 0 {
		t.Fatal("nils's attachment never reached his own hub's store — the publish leg regressed")
	}
}
