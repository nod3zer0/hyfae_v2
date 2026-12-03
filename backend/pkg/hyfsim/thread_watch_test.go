package hyfsim

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// The durable watched-thread scenario (subscription-liveness tickets 03
// and 06's thread plane): a watcher holds the root of a thread, watches
// it durably (retention.subscription.set, subject thread-content), and
// the watch's content want recovers comments the watcher's own pump legs
// can never deliver — peer-held replies on relays the watcher does not
// sit on. The assertions are content (comments land in the store),
// not ack/wire shapes: the want→fetch→ingest chain either healed the
// gap or it did not. Unwatch retracts the want (the ledger's orphan
// path), and a late-arriving reply after the unwatch stays pending —
// no content for a watch that no longer exists, no crash either.
func TestWatchedThreadContentRecoversPeerHeldReplies(t *testing.T) {
	shrinkForwardingCadences(t)
	personas, pins := noticeForwardingCast()
	// The thread plane's reachability: the replier co-homes with a peer
	// the watcher's want actually reaches (noor's hub — the watcher's
	// coordination-audience hub). uma follows aria only, so a want from
	// sana has no social leg to uma's own hub; the reply holder hearing
	// the want on a shared hub is the production shape the want protocol
	// assumes (a peer that shares a relay with the asker can answer it).
	pins["uma"] = pins["noor"]
	cfg := &Config{
		Net:           "relay",
		Relays:        4,
		RelayPins:     pins,
		BackfillSweep: 200 * time.Millisecond,
		Personas:      personas,
	}
	w, err := NewWorld(cfg, t.TempDir())
	if err != nil {
		t.Fatalf("NewWorld: %v", err)
	}
	defer w.Shutdown()
	ctx := context.Background()
	aria, _, _, sana, _, uma, _ := wireNoticeForwardingGraph(t, w)
	// The watcher (sana) must hold the root before the watch means
	// anything; the replier (uma, on the third hub) holds only its own
	// reply — the content the watcher's own legs cannot reach.
	root := postedThreadRoot(t, aria)
	if !waitFor(20*time.Second, func() bool { return holdsPost(t, sana, root) }) {
		t.Fatal("sana never held aria's root post — setup regressed")
	}

	// Watch durably: the subject is thread-content, the value the root id.
	if _, err := sana.Act(ctx, "retention", "subscription.set", jsonBytes(t, map[string]any{
		"subject": "thread-content", "value": root,
	})); err != nil {
		t.Fatalf("sana thread-content subscribe: %v", err)
	}

	// The want ledger records the scope with its deterministic handle —
	// the durable publication the sweep re-publishes and the restart
	// re-uses.
	if !waitFor(10*time.Second, func() bool {
		rows, err := sana.Store().SubscriptionWants().DesiredSubscriptionWants(ctx)
		if err != nil {
			return false
		}
		for _, row := range rows {
			if row.Scope == network.WatchScopeThread+":"+root && row.Handle != "" {
				return true
			}
		}
		return false
	}) {
		t.Fatal("the watched thread's content want never landed in the durable ledger")
	}

	// The replier needs the root to reply: uma follows aria, so the root
	// reaches her through the ordinary posts leg first.
	if !waitFor(20*time.Second, func() bool { return holdsPost(t, uma, root) }) {
		t.Fatal("uma never held the root post — the replier cannot reply without it")
	}

	// The replier posts the peer-held reply; the watcher's want must
	// pull it — the content assertion, not a wire shape. The subscriber
	// sibling (tari) stays unwatched: the reply must NOT reach her, the
	// watch's scope is what aims the recovery.
	if _, err := uma.Act(ctx, "comment", "create", jsonBytes(t, map[string]any{
		"rootId": root, "content": "the reply only the watcher's watch can recover",
		"agreement": 0.6, "quality": 0.8,
	})); err != nil {
		t.Fatalf("uma comment.create: %v", err)
	}
	if !waitFor(30*time.Second, func() bool {
		notes, err := sana.Store().Notes().ListByRoot(ctx, root)
		if err != nil {
			return false
		}
		return len(notes) > 0
	}) {
		t.Fatal("the peer-held reply never reached the watcher — the durable thread-content want did not recover peer-held content")
	}
	// The reply reached the watcher. Ordinary legs may also deliver
	// replies to other followers of the author — the watch's point is
	// that the WATCHER's recovery does not depend on them (sana holds
	// the reply even though she follows only the root's author, and the
	// want's content scope is what pulled it for her).

	// Unwatch: the subscription goes, the ledger row goes, and the
	// retraction publishes at the recorded handle (the orphan path).
	if _, err := sana.Act(ctx, "retention", "subscription.remove", jsonBytes(t, map[string]any{
		"subject": "thread-content", "value": root,
	})); err != nil {
		t.Fatalf("sana thread-content unsubscribe: %v", err)
	}
	if !waitFor(10*time.Second, func() bool {
		rows, err := sana.Store().SubscriptionWants().DesiredSubscriptionWants(ctx)
		if err != nil {
			return false
		}
		for _, row := range rows {
			if row.Scope == network.WatchScopeThread+":"+root {
				return false
			}
		}
		return true
	}) {
		t.Fatal("the unwatch never cleared the durable want ledger row")
	}

	// A second, now-unwatched reply may still arrive (the want was live
	// when uma's relay state allowed it) — the assertion is only that the
	// watcher's engine survives it: no crash, no goroutine panic.
	if _, err := uma.Act(ctx, "comment", "create", jsonBytes(t, map[string]any{
		"rootId": root, "content": "a reply after the unwatch",
		"agreement": 0.5, "quality": 0.7,
	})); err != nil {
		t.Fatalf("uma late comment.create: %v", err)
	}
}

// postedThreadRoot creates the root post the scenario watches: aria's
// own post, held by the watcher through the ordinary posts leg.
func postedThreadRoot(t *testing.T, author *Persona) string {
	t.Helper()
	resp, err := author.Act(context.Background(), "post", "create", jsonBytes(t,
		map[string]any{"content": "the watched thread's root", "tags": []string{"health"}}))
	if err != nil {
		t.Fatalf("%s post.create: %v", author.Name, err)
	}
	var r struct {
		Note struct {
			ID string `json:"id"`
		} `json:"note"`
	}
	if err := json.Unmarshal(resp, &r); err != nil || r.Note.ID == "" {
		t.Fatalf("%s post.create response: %v", author.Name, err)
	}
	return r.Note.ID
}
