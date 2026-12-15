package hyfsim

// relaynotice_test.go is post-notice forwarding ticket 08: the three
// hyfsim scenarios that prove the forwarding design at world scale, on
// the same relay fabric the earlier relay tickets measured.
//
//   - TestNoticeForwarderChurnCoversAndHeals — the K=2 contract: two
//     claimants close a covered set, the subscribers' graph-scoped plans
//     drop the author's relay (the posts plan keeps it — content
//     continuity is the authors leg's own job), notice delivery flows to
//     the non-claimant followers, one claimant's death rides the
//     presence-freshness grace (no plan churn, the survivor keeps
//     delivering), and the gate's own arithmetic
//     (TestNoticeCoverage_K2MeansTwo: one qualifying claimant is no
//     coverage) closes the set so the plans regain the relay.
//   - TestNoticeAdversaryLosesAdoption — the trust contract: a planted
//     fake notifier earns the fn:notifications axis with one honest
//     notice, gets adopted, then lies with a notice citing another
//     author's real post — the false-attribution verdict that needs no
//     TTL grace. W×5 drops it under ServingTrustLine, its claim stops
//     counting toward coverage, the covered set closes, and the honest
//     forwarder's axis is untouched.
//   - TestNoticeForwardingHeadlineComparison — the headline number: two
//     worlds run sequentially (the bootstrap swap is process-global),
//     identical graph and posting script, baseline (content
//     subscriptions only) vs forwarding-enabled; per-persona plan lists
//     and notice delivery reported, the trim asserted behavioral.
//
// Everything rides the landed machinery — real wants, claims, presence,
// acks, notices and audits over the fabric — with only the clocks
// compressed (the WatermarkCadence rule: shrink cadence vars before the
// engines are constructed). Two windows became vars for exactly this
// ticket: PresenceFreshnessWindow (a killed claimant's grace must be
// waitable in seconds) and EmissionWindow (a shrunk presence cadence
// would otherwise exhaust the 24-per-window presence budget against a
// wall-clock hour and read as a coverage collapse that is really a
// lockout). RenegotiationWindow rides the freshness window's value.

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/localrelay"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/noticetrust"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rendezvous"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// shrinkForwardingCadences compresses the forwarding family's clocks to
// test scale. Cadence vars are read at module start / engine construction
// (the WatermarkCadence rule), so this runs before NewWorld and restores
// via t.Cleanup. Presence republishes at 1/s; the freshness window (20s)
// deliberately exceeds the emission window (15s): the receiver-side
// presence budget (24 per window per sender) also counts the backfill's
// re-delivered editions, and a sender locked out mid-window must not read
// as a dead claimant — a window longer than the lockout keeps one
// lockout from ever staling a live claimant, while the 1/s cadence
// re-anchors at least once per window once it resets.
func shrinkForwardingCadences(t *testing.T) {
	t.Helper()
	cadence := rendezvous.PresencePublishCadence
	freshness := network.PresenceFreshnessWindow
	renegotiation := network.RenegotiationWindow
	window := network.EmissionWindow
	presenceBudget := network.EmissionBudgetPresence
	ackCadence := network.AckRepublishCadence
	ackFreshness := network.AckFreshnessWindow
	relayDebounce := rendezvous.RelayListPublishDebounce
	relayReconcile := rendezvous.RelayListReconcileCadence
	retryLadder := append([]time.Duration(nil), network.RetryBackoffLadder()...)
	coordReplan := network.CoordinationReplanCadence
	followWindow := network.FollowReconcileWindow
	answerTTL := network.ReconciliationAnswerTTL
	healerTick := network.HealerTick
	// The fulfiller's served-answer suppression (AnswerTTL, production
	// 5 minutes) compresses with the family: its contract is "exceed the
	// requester's sweep period" — the sweep here is 200ms, so 2s keeps
	// the same exceeds-the-sweep guarantee the production 5-minute
	// carries against the 2-minute sweep. Unshrunk, a pre-wipe answer
	// suppresses every post-wipe re-ask for the rest of the run — the
	// wipe scenario's recovery flake.
	answerSuppression := network.BudgetAnswerSuppression
	network.BudgetAnswerSuppression = 2 * time.Second
	rendezvous.PresencePublishCadence = time.Second
	network.PresenceFreshnessWindow = 20 * time.Second
	network.RenegotiationWindow = 20 * time.Second
	network.EmissionWindow = 15 * time.Second
	network.EmissionBudgetPresence = 240
	network.AckRepublishCadence = 10 * time.Second
	network.AckFreshnessWindow = 20 * time.Second
	// The delivery queue's retry ladder compresses with the windows it
	// serves: a first retry 5 minutes out is safe against the production
	// 30-minute coordination freshness windows, but against the shrunk
	// 20s window a note whose first publish failed is long stale before
	// its retry — the queue's at-least-once contract would collapse to
	// at-most-once for exactly the notes that needed it. 5s/10s/20s/40s
	// keeps the same ~1/4 retry-to-freshness ratio the production ladder
	// has against the production windows.
	network.SetRetryBackoffLadder(5*time.Second, 10*time.Second, 20*time.Second, 40*time.Second)
	// The coordination replan ticker compresses with the windows it
	// recovers: a 2-minute production cadence would let a dropped ack
	// band stay missing for two full freshness windows (20s each) - the
	// gate would age the evidence out before the re-stand ever delivered
	// it. 10s delivers the dropped band well inside one window.
	network.CoordinationReplanCadence = 10 * time.Second
	// relay-list edition's publish debounce and reconcile cadence
	// production-scaled (5min/15min); study run lives ~90s, so
	// claimants' post-relay-add editions would never publish inside and
	// every subscriber's view every claimant stays boot-time
	// home-only list — whole coverage machinery then runs on lists
	// name one hub where five exist.
	rendezvous.RelayListPublishDebounce = time.Second
	rendezvous.RelayListReconcileCadence = 5 * time.Second
	// The follow-roster batch's window compresses with the family: the
	// production one-hour pass would never fire inside a study run, and
	// the wipe scenario's reconciliation phase lives on it. 2s keeps
	// the pass ~30x inside a 60s run — the batch is bounded (8 child
	// frames), so the compression cannot flood the plane.
	network.FollowReconcileWindow = 2 * time.Second
	// The reconciliation answer window and its verdict TTL compress
	// with it: the production 5-minute answer wait (and the 10-minute
	// verdict lifetime it derives) outlives a whole study run, so a
	// fresh verdict earned BEFORE a fault would keep suppressing the
	// batch after the fault erased the evidence the verdict stood on —
	// the wipe scenario's flake. 5s/10s keeps the same evidence age
	// per-freshness-window ratio the production values carry against
	// the production windows.
	network.ReconciliationAnswerTTL = 5 * time.Second
	// The healer's tick compresses with the family: the canary's
	// wiped verdict (three consecutive misses at this cadence) must
	// land inside the wipe scenario's run — the production 1-minute
	// tick needs 3+ minutes to convict.
	network.HealerTick = 2 * time.Second
	// The explicit shelf ask's bounded wait compresses with the family:
	// the production 30-second window swallows a measurement's NEXT ask
	// (the pendingShelves dedup matches the same (author, tag) scope
	// while a wait is outstanding), so a two-batch measurement — 50, then
	// 500 — has its second ask silently folded into the first's already-
	// consumed window and the second batch never recovers. 3s keeps the
	// wait real (the fetch flow needs a beat to deliver) while letting a
	// fresh ask open a fresh wait. Prior value captured for the cleanup.
	shelfWait := network.ShelfContentWait
	network.ShelfContentWait = 3 * time.Second
	// The delivery queue's emission meter lifts with the fabric: the
	// sim's local relays and in-process ingests have none of the
	// production path's latency the meter exists to respect, and the
	// scenarios' wait budgets assume the delivery keeps pace with the
	// shrunk cadences above. The production default (2/s, burst 4)
	// stays untouched.
	pace, burst := network.BudgetDeliveryPublishPerSecond, network.BudgetDeliveryPublishBurst
	pacedRetry, queueTick := network.BudgetDeliveryPublishPacedRetry, network.BudgetDeliveryQueueTick
	network.BudgetDeliveryPublishPerSecond = 50
	network.BudgetDeliveryPublishBurst = 100
	network.BudgetDeliveryPublishPacedRetry = 10 * time.Millisecond
	network.BudgetDeliveryQueueTick = 10 * time.Millisecond
	t.Cleanup(func() {
		network.BudgetDeliveryPublishPerSecond = pace
		network.BudgetDeliveryPublishBurst = burst
		network.BudgetDeliveryPublishPacedRetry = pacedRetry
		network.BudgetDeliveryQueueTick = queueTick
		rendezvous.PresencePublishCadence = cadence
		network.PresenceFreshnessWindow = freshness
		network.RenegotiationWindow = renegotiation
		network.EmissionWindow = window
		network.EmissionBudgetPresence = presenceBudget
		network.AckRepublishCadence = ackCadence
		network.AckFreshnessWindow = ackFreshness
		network.SetRetryBackoffLadder(retryLadder...)
		network.CoordinationReplanCadence = coordReplan
		rendezvous.RelayListPublishDebounce = relayDebounce
		rendezvous.RelayListReconcileCadence = relayReconcile
		network.FollowReconcileWindow = followWindow
		network.ReconciliationAnswerTTL = answerTTL
		network.HealerTick = healerTick
		network.ShelfContentWait = shelfWait
		network.BudgetAnswerSuppression = answerSuppression
	})
}

// noticeForwardingCast is the shared cast: one author, two claimants, two
// notice-subscribed subscribers co-homed one per claimant hub, and two
// plain followers on a third hub. The claimants follow their subscribers
// deliberately: a want's publish leg covers its author's followers'
// outbox relays, which is how one subscriber's want reaches both
// claimants' hubs and both claimants ack one subscriber.
func noticeForwardingCast() ([]PersonaConfig, map[string]int) {
	cards := map[string]string{
		"aria":  "notice forwarding author",
		"noor":  "notice forwarding claimant",
		"petra": "notice forwarding claimant",
		"sana":  "notice forwarding subscriber",
		"tari":  "notice forwarding subscriber",
		"uma":   "notice forwarding follower",
		"vic":   "notice forwarding follower",
	}
	pins := map[string]int{
		"aria":  0, // the author: her hub is the relay coverage trims away
		"noor":  1, // claimant 1, sharing her hub with exactly one subscriber
		"petra": 2, // claimant 2, sharing hers with the other subscriber
		"sana":  1, // subscriber co-homed with noor: her want lands on the hub noor's coordination REQ reads
		"tari":  2, // subscriber co-homed with petra, symmetric
		"uma":   3, // plain follower on a third hub
		"vic":   3, // plain follower sharing uma's hub
	}
	names := []string{"aria", "noor", "petra", "sana", "tari", "uma", "vic"}
	personas := make([]PersonaConfig, 0, len(names))
	for _, n := range names {
		personas = append(personas, PersonaConfig{Name: n, Card: cards[n]})
	}
	return personas, pins
}

// seedInbox records the inbox half of the NIP-65 introduction on the
// viewer's view. seedOutbox carries the read-side half only (where the
// target publishes); the write-side legs — a want aimed at its author's
// followers' inboxes, a p-tagged ack aimed at its recipient's inbox —
// plan off the inbox rows a real client learns from the same relay-list
// edition, and without them a want never leaves its author's own hub.
func seedInbox(viewer, target *Persona) {
	if viewer.stack == nil || target.home.ID == "" {
		return
	}
	viewer.stack.view.SetRelayList(target.Pubkey(), []network.Relay{
		withRelayType(target.home, network.RelayInbox),
		withRelayType(target.home, network.RelayOutbox),
	})
}

// wireNoticeForwardingGraph seeds the social graph: everyone follows the
// author; the subscribers and plain followers follow both claimants (the
// co-follower shape the claims ride); both claimants follow the author
// and both subscribers (the audience half that aims a want at their
// hubs). Every edge's inbox half is seeded alongside seedOutbox's read
// half, so the write-side legs can aim at the hubs their audience reads.
func wireNoticeForwardingGraph(t *testing.T, w *World) (aria, noor, petra, sana, tari, uma, vic *Persona) {
	t.Helper()
	aria, noor, petra = w.Persona("aria"), w.Persona("noor"), w.Persona("petra")
	sana, tari, uma, vic = w.Persona("sana"), w.Persona("tari"), w.Persona("uma"), w.Persona("vic")
	type pair struct{ from, to *Persona }
	var edges []pair
	for _, follower := range []*Persona{sana, tari, uma, vic, noor, petra} {
		edges = append(edges, pair{follower, aria})
	}
	for _, follower := range []*Persona{sana, tari, uma, vic} {
		edges = append(edges, pair{follower, noor}, pair{follower, petra})
	}
	for _, claimant := range []*Persona{noor, petra} {
		edges = append(edges, pair{claimant, sana}, pair{claimant, tari})
	}
	for _, e := range edges {
		edge(t, e.from, e.to)
		seedInbox(e.from, e.to)
	}
	return aria, noor, petra, sana, tari, uma, vic
}

// controlOf reads the persona's graph-scoped control plan — the leg the
// covered-set exclusion trims.
func controlOf(p *Persona) []string {
	control, _ := p.stack.plan()
	return control
}

// postsOf reads the author-scoped posts plan.
func postsOf(p *Persona) []string {
	_, posts := p.stack.plan()
	return posts
}

func inPlan(plan []string, hub string) bool {
	for _, u := range plan {
		if u == hub {
			return true
		}
	}
	return false
}

// waitForControlPlan re-stands the pump each round through the harness
// seam (the covered-set trim is a shrinking plan change and OnConverged
// fires on growth only), kicks a convergence pass for the connected-set
// half, and polls until the plan satisfies want or the deadline passes.
func waitForControlPlan(t *testing.T, p *Persona, want func(plan []string) bool) []string {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		p.stack.convergence.Kick()
		if p.stack.replanPump != nil {
			p.stack.replanPump()
		}
		control, _ := p.stack.plan()
		if want(control) || time.Now().After(deadline) {
			return control
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// noticeRows counts the persona's notification-center rows, split into
// total and post-notice rows (module "noticetrust", type "notice.post") —
// the same exact read the overseer's notices tool makes.
func noticeRows(t *testing.T, p *Persona) (total, noticePosts int) {
	t.Helper()
	var resp struct {
		Items []struct {
			Module string `json:"module"`
			Type   string `json:"type"`
		} `json:"items"`
	}
	if err := p.ActJSON(context.Background(), "notification", "list", map[string]any{"limit": 500}, &resp); err != nil {
		t.Fatalf("%s notification.list: %v", p.Name, err)
	}
	for _, item := range resp.Items {
		if item.Module == "noticetrust" && item.Type == "notice.post" {
			noticePosts++
		}
	}
	return len(resp.Items), noticePosts
}

// noticeProbeForwarders counts distinct forwarders whose visible notification
// names this exact post. Unlike a total-row delta sampled after the post lands,
// it cannot mistake an already-delivered probe for a shortfall.
func noticeProbeForwarders(t *testing.T, p *Persona, postID string) int {
	t.Helper()
	var resp struct {
		Items []struct {
			Module  string `json:"module"`
			Type    string `json:"type"`
			Payload struct {
				PostID    string `json:"postId"`
				Forwarder string `json:"forwarder"`
			} `json:"payload"`
		} `json:"items"`
	}
	if err := p.ActJSON(context.Background(), "notification", "list", map[string]any{"limit": 500}, &resp); err != nil {
		t.Fatalf("%s notification.list: %v", p.Name, err)
	}
	forwarders := map[string]struct{}{}
	for _, item := range resp.Items {
		if item.Module == "noticetrust" && item.Type == "notice.post" && item.Payload.PostID == postID {
			forwarders[item.Payload.Forwarder] = struct{}{}
		}
	}
	return len(forwarders)
}

// waitForNoticePosts polls until the persona holds at least prev+min
// post-notice rows and returns the wall-clock latency since since.
func waitForNoticePosts(t *testing.T, p *Persona, min, prev int, since time.Time) time.Duration {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		_, n := noticeRows(t, p)
		if n >= prev+min {
			return time.Since(since)
		}
		if time.Now().After(deadline) {
			_, n := noticeRows(t, p)
			t.Fatalf("%s holds %d post-notice rows, want ≥%d — notices never flowed", p.Name, n, prev+min)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// noticeScore reads the persona's own fn:notifications standing for
// pubkey — the same store-backed read the covered-set gate's injected
// reader makes (world.go's simNoticeTrustReader).
func noticeScore(t *testing.T, p *Persona, pubkey string) float64 {
	t.Helper()
	engine, err := wot.Rehydrate(context.Background(), p.Store().WoT())
	if err != nil {
		t.Fatalf("%s rehydrate trust graph: %v", p.Name, err)
	}
	engine.SetNow(func() time.Time { return time.Now() })
	score, _ := engine.GetScore(noticetrust.NoticeTrustTag, pubkey)
	return score
}

// verifyNotice drives the resolve-on-act audit: the viewer resolves the
// noticed post locally (the post must already be held — callers wait for
// that) and reports the outcome through the noticestrust.audit op, the
// same funnel the arrival path and the sweep land in.
func verifyNotice(t *testing.T, viewer, forwarder, author *Persona, postID string) string {
	t.Helper()
	if !holdsPost(t, viewer, postID) {
		t.Fatalf("%s never held %s's post %s — nothing to resolve, the audit would stay inconclusive",
			viewer.Name, author.Name, postID)
	}
	note, err := viewer.Store().Notes().Get(context.Background(), postID)
	if err != nil {
		t.Fatalf("%s read resolved post %s: %v", viewer.Name, postID, err)
	}
	var resp struct {
		Verdict string `json:"verdict"`
		Applied bool   `json:"applied"`
	}
	if err := viewer.ActJSON(context.Background(), "noticetrust", "audit", map[string]any{
		"forwarder":    forwarder.Pubkey(),
		"author":       author.Pubkey(),
		"postId":       postID,
		"found":        true,
		"signerPubkey": note.Author.Node.Pubkey,
	}, &resp); err != nil {
		t.Fatalf("%s noticetrust.audit: %v", viewer.Name, err)
	}
	return resp.Verdict
}

// contactOf is the signer contact the ToNote builders want for a
// persona's own identity.
func contactOf(p *Persona) social.Contact {
	return social.Contact{Node: social.NewNode(p.Pubkey(), "")}
}

// plantNote signs note with the persona's own identity and hands it to
// the persona's delivery queue — the planted-adversary path: the same
// wire shape the noticeforward module emits, bypassing the module's
// refuse-what-you-cannot-serve gates exactly as a hostile client would.
// forcePost recovers a dedup-swallowed post: the hub's slicestore
// provably holds it, so force-deliver it into the reader's stack
// (bypassing the ingest dedup) and let the engine dispatch it to the
// post module's SQL insert. Returns whether the reader then holds it.
func forcePost(t *testing.T, w *World, author, reader *Persona, postID string) bool {
	t.Helper()
	for _, h := range w.fabric.live {
		evts, err := h.QueryEvents(context.Background(), nostr.Filter{
			Kinds:   []int{network.KindTextNote},
			Authors: []string{author.Pubkey()},
		})
		if err != nil {
			continue
		}
		for _, evt := range evts {
			if evt.ID == postID {
				reader.stack.ingest.force(network.NoteFromEvent(*evt))
			}
		}
	}
	return waitFor(15*time.Second, func() bool { return holdsPost(t, reader, postID) })
}

func plantNote(t *testing.T, p *Persona, hub *localrelay.LocalRelay, note network.Note) {
	t.Helper()
	signed, err := network.SignNote(p.identity.Signer, note)
	if err != nil {
		t.Fatalf("%s sign planted note: %v", p.Name, err)
	}
	// Delivery proof, not fire-and-forget: the planted note anchors the
	// scenario's next assertion, and ticket 13's deaf-socket anomaly can
	// swallow the one write (no publish error, no retry, the note gone).
	// Wait for the hub's slicestore to confirm, re-enqueueing with a
	// connection eviction between attempts — the same recovery the
	// static overlay's plantStored applies.
	for attempt := 1; attempt <= 3; attempt++ {
		p.stack.queue.Enqueue(signed)
		if waitFor(10*time.Second, func() bool {
			n, err := hub.Count(context.Background(), nostr.Filter{Kinds: []int{note.Kind}, Authors: []string{p.Pubkey()}})
			return err == nil && n > 0
		}) {
			return
		}
		_ = p.stack.conn.DisconnectForce(p.home.ID)
		t.Logf("PLANT-RETRY %s: attempt %d of kind-%d note not stored on %s — conn evicted, re-enqueueing",
			p.Name, attempt, note.Kind, p.home.ID)
	}
	t.Fatalf("%s's planted kind-%d note never stored on %s — the planting leg is dead",
		p.Name, note.Kind, p.home.ID)
}

// homeHub returns the fabric relay a persona is homed on — the hub its
// own editions land on first.
func homeHub(w *World, p *Persona) *localrelay.LocalRelay {
	for _, h := range w.fabric.live {
		if h.URL == p.home.ID {
			return h
		}
	}
	return nil
}

// coveredClaimants reads the qualifying claimant set for one author —
// the covered-set gate's own read at the persona's view.
func coveredClaimants(p *Persona, author string) []string {
	claimants := p.stack.view.NoticeClaimants(time.Now())
	return claimants[network.NoticeSubject{Type: network.ClaimSubjectAuthor, ID: author}]
}

// claimPublished waits until the hub the claimant is homed on stores a
// forwarder claim by that claimant for the author — the proof the
// forwarder's internal claim set (which gates OnPost) already has the
// subject, so a post published after this wait is noticed.
func claimPublished(t *testing.T, w *World, claimant, author *Persona) {
	t.Helper()
	var hub *localrelay.LocalRelay
	for _, h := range w.fabric.live {
		if h.URL == claimant.home.ID {
			hub = h
			break
		}
	}
	if hub == nil {
		t.Fatalf("no hub at %s's home %s", claimant.Name, claimant.home.ID)
	}
	deadline := time.Now().Add(20 * time.Second)
	for {
		n, err := hub.Count(context.Background(), nostr.Filter{
			Kinds:   []int{network.KindForwarderClaim},
			Authors: []string{claimant.Pubkey()},
		})
		if err != nil {
			t.Fatalf("count claims on %s's hub: %v", claimant.Name, err)
		}
		if n > 0 {
			return
		}
		if time.Now().After(deadline) {
			for i, h := range w.fabric.live {
				wants, werr := h.Count(context.Background(), nostr.Filter{Kinds: []int{network.KindWantList}})
				claims, cerr := h.Count(context.Background(), nostr.Filter{Kinds: []int{network.KindForwarderClaim}})
				follows, ferr := h.Count(context.Background(), nostr.Filter{Kinds: []int{3}, Authors: []string{claimant.Pubkey()}})
				if werr != nil || cerr != nil || ferr != nil {
					t.Logf("hub %d: count error %v %v %v", i, werr, cerr, ferr)
					continue
				}
				followers := ""
				for _, p := range w.Personas() {
					followers += fmt.Sprintf(" %s:%d", p.Name, len(p.Follows().Followers(p.Pubkey())))
				}
				t.Logf("hub %d (%s): wants=%d claims=%d noorFollowEditions=%d | followers:%s",
					i, h.URL, wants, claims, follows, followers)
			}
			t.Fatalf("%s never published a forwarder claim for %s on %s — the want wire broke",
				claimant.Name, author.Name, claimant.home.ID)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// killPersona takes a persona offline the way a dead device would: its
// network half (pump, catchup legs, stack) stops AND its engine shuts
// down, because the module workers — the rendezvous presence publisher
// above all — would otherwise keep republishing editions through the
// queue's still-live immediate-publish path (Enqueue publishes on the
// caller's goroutine whatever the retry loop is doing), and a dead
// claimant whose presence keeps flowing is not a death the freshness
// window can ever age out. Shutdown is idempotent; World.Shutdown's
// close repeats it harmlessly. The hub the persona was pinned to stays
// up for everyone else. stopNet is nilled after the call so the shutdown
// close does not double-stop the stack.
func killPersona(p *Persona) {
	p.stopNet()
	p.stopNet = nil
	_ = p.eng.Shutdown(context.Background())
}

// ─── scenario 1: forwarder churn ────────────────────────────────────────────

// TestNoticeAckReplayKeepsLiveDelivery proves a duplicate ack edition does
// not rebuild an already-qualified subscriber's pump, and that the next
// fresh notice still arrives through the existing wire path with no manual
// replan.
func TestNoticeAckReplayKeepsLiveDelivery(t *testing.T) {
	shrinkForwardingCadences(t)
	personas, pins := noticeForwardingCast()
	w, err := NewWorld(&Config{
		Net: "relay", Relays: 4, RelayPins: pins,
		BackfillSweep: 200 * time.Millisecond, Personas: personas,
	}, t.TempDir())
	if err != nil {
		t.Fatalf("NewWorld: %v", err)
	}
	defer w.Shutdown()
	ctx := context.Background()
	aria, noor, petra, sana, _, _, _ := wireNoticeForwardingGraph(t, w)

	for _, claimant := range []*Persona{noor, petra} {
		if !waitFor(15*time.Second, func() bool { return inPlan(postsOf(claimant), aria.home.ID) }) {
			t.Fatalf("%s never dialed the author's hub", claimant.Name)
		}
		if !waitFor(15*time.Second, func() bool {
			at, ok := sana.stack.view.ForwarderPresenceAt(claimant.Pubkey())
			return ok && time.Since(at) < network.PresenceFreshnessWindow
		}) {
			t.Fatalf("sana never saw %s's presence", claimant.Name)
		}
	}
	if _, err := sana.Act(ctx, "retention", "subscription.set", jsonBytes(t, map[string]any{
		"subject": "person", "value": aria.Pubkey(),
	})); err != nil {
		t.Fatalf("subscription.set: %v", err)
	}
	claimPublished(t, w, noor, aria)
	claimPublished(t, w, petra, aria)
	post1 := posted(t, aria, "ack replay regression: bootstrap")
	if !waitFor(20*time.Second, func() bool { return holdsPost(t, sana, post1) }) {
		t.Fatal("sana never held the bootstrap post")
	}
	waitForNoticePosts(t, sana, 2, 0, time.Now())
	for _, claimant := range []*Persona{noor, petra} {
		if verdict := verifyNotice(t, sana, claimant, aria, post1); verdict != "verified" {
			t.Fatalf("bootstrap audit read %q", verdict)
		}
	}
	if !waitFor(20*time.Second, func() bool {
		return len(coveredClaimants(sana, aria.Pubkey())) >= network.NoticeDesignatedForwarders
	}) {
		t.Fatal("sana never gained two qualifying claimants")
	}
	waitForControlPlan(t, sana, func(plan []string) bool { return !inPlan(plan, aria.home.ID) })

	var replans atomic.Int32
	originalReplan := sana.stack.replanPump
	sana.stack.replanPump = func() {
		replans.Add(1)
		originalReplan()
	}
	ackNote := network.SubscriptionAck{
		From: noor.Pubkey(), SubjectType: network.ClaimSubjectAuthor,
		SubjectID: aria.Pubkey(), Subscriber: sana.Pubkey(),
	}.ToNote(contactOf(noor))
	ack, ok := network.ParseSubscriptionAck(ackNote)
	if !ok {
		t.Fatal("constructed ack does not parse")
	}
	ackNote.ID = "ack-replay-live-delivery"
	ackNote.Timestamp = time.Now()
	sana.catchup.backfill.RecordSubscriptionAck(ackNote, ack)
	time.Sleep(100 * time.Millisecond)
	afterFirst := replans.Load()
	sana.catchup.backfill.RecordSubscriptionAck(ackNote, ack)
	time.Sleep(100 * time.Millisecond)
	if got := replans.Load(); got != afterFirst {
		t.Fatalf("duplicate ack edition rebuilt the pump: replans %d -> %d", afterFirst, got)
	}

	_, base := noticeRows(t, sana)
	posted(t, aria, "ack replay regression: fresh live notice")
	if !waitFor(20*time.Second, func() bool {
		_, got := noticeRows(t, sana)
		return got >= base+1
	}) {
		t.Fatal("fresh notice did not arrive through the existing live notice REQ")
	}
}

// TestNoticeForwarderChurnCoversAndHeals is the K=2 contract at world
// scale, phase by phase:
//
//  1. coverage: two claimants close the covered set; the subscribers'
//     control plans drop the author's relay; notice-subscribed followers
//     receive the author's post notices; unsubscribed followers' views
//     hold the claims but fail the adoption gate on their own empty audit
//     history (fail-closed) and keep the direct leg.
//  2. first kill: the dead claimant's claim rides its last presence
//     edition for the freshness grace — no plan churns, and the survivor
//     keeps delivering. Past the grace the gate's K=2 arithmetic closes
//     the set (one qualifying claimant is no coverage) and the plans
//     regain the author's relay on the next kicked pass.
//  3. second kill: no claimant remains, notices stop arriving, and the
//     author's posts keep arriving directly — content never depended on
//     the claimants.
func TestNoticeForwarderChurnCoversAndHeals(t *testing.T) {
	shrinkForwardingCadences(t)
	personas, pins := noticeForwardingCast()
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
	aria, noor, petra, sana, tari, uma, vic := wireNoticeForwardingGraph(t, w)

	// Claimants must hold their standing connection to the author's hub
	// before their presence can advertise it — the cross-check's input.
	for _, claimant := range []*Persona{noor, petra} {
		if !waitFor(15*time.Second, func() bool { return inPlan(postsOf(claimant), aria.home.ID) }) {
			t.Fatalf("%s never dialed the author's hub %s (posts %v) — the claim would cross-check empty",
				claimant.Name, aria.home.ID, postsOf(claimant))
		}
	}
	// The presence editions that name the author's hub must reach the
	// subscribers' views before any claim can qualify there.
	for _, viewer := range []*Persona{sana, tari} {
		for _, claimant := range []*Persona{noor, petra} {
			if !waitFor(15*time.Second, func() bool {
				at, ok := viewer.stack.view.ForwarderPresenceAt(claimant.Pubkey())
				return ok && time.Since(at) < network.PresenceFreshnessWindow
			}) {
				t.Fatalf("%s never saw %s's presence edition — claims would borrow no freshness",
					viewer.Name, claimant.Name)
			}
		}
	}

	// The subscribers notice-subscribe the author (notify-only: the
	// notice is a pointer, content resolves on demand).
	for _, subscriber := range []*Persona{sana, tari} {
		if _, err := subscriber.Act(ctx, "retention", "subscription.set", jsonBytes(t, map[string]any{
			"subject": "person", "value": aria.Pubkey(),
		})); err != nil {
			t.Fatalf("%s subscription.set: %v", subscriber.Name, err)
		}
	}
	// A notice only flows for a subject the forwarder has claimed, so the
	// bootstrap post doubles as the proof the want→claim round trip
	// closed on both claimants' hubs.
	claimPublished(t, w, noor, aria)
	claimPublished(t, w, petra, aria)

	// The author posts; both claimants see it through their ordinary
	// posts subscriptions and emit replaceable-latest notices; the
	// subscribers' audits earn each claimant its axis.
	post1 := posted(t, aria, "aria's first post, the coverage bootstrap")
	for _, subscriber := range []*Persona{sana, tari} {
		if !waitFor(20*time.Second, func() bool { return holdsPost(t, subscriber, post1) }) {
			t.Fatalf("%s never held the author's post across hubs — the posts leg regressed", subscriber.Name)
		}
		latency := waitForNoticePosts(t, subscriber, 2, 0, time.Now())
		t.Logf("%s: two claimant notices for the bootstrap post, latency %v", subscriber.Name, latency)
	}
	for _, subscriber := range []*Persona{sana, tari} {
		for _, claimant := range []*Persona{noor, petra} {
			if verdict := verifyNotice(t, subscriber, claimant, aria, post1); verdict != "verified" {
				t.Fatalf("%s's audit of %s's honest notice read %q, want verified — the axis bootstrap broke",
					subscriber.Name, claimant.Name, verdict)
			}
		}
	}
	// The unsubscribed followers hold the same notices (kind-30011
	// intake is ungated) and the same post; their resolve-on-act audits
	// earn them the axis the same way, which is what makes their views
	// adopt and their plans trim below. What they must not gain is the
	// in-app surface: no subscription, no notification rows.
	for _, bystander := range []*Persona{uma, vic} {
		if !waitFor(20*time.Second, func() bool { return holdsPost(t, bystander, post1) }) {
			t.Fatalf("%s never held the bootstrap post", bystander.Name)
		}
		for _, claimant := range []*Persona{noor, petra} {
			if verdict := verifyNotice(t, bystander, claimant, aria, post1); verdict != "verified" {
				t.Fatalf("%s's audit of %s's notice read %q, want verified", bystander.Name, claimant.Name, verdict)
			}
		}
	}

	// The covered set closes: two qualifying claimants per subscribing
	// viewer. The unsubscribed followers hold the same claims but their
	// own audit history is empty — fail-closed — so their views never
	// adopt.
	for _, subscriber := range []*Persona{sana, tari} {
		if !waitFor(20*time.Second, func() bool {
			return len(coveredClaimants(subscriber, aria.Pubkey())) >= network.NoticeDesignatedForwarders
		}) {
			t.Fatalf("%s never saw two qualifying claimants for %s (got %d) — trust, presence or claims incomplete",
				subscriber.Name, aria.Name, len(coveredClaimants(subscriber, aria.Pubkey())))
		}
	}
	// ...and the plans react: the covered author's hub drops out of the
	// graph-scoped control leg of every viewer that holds the covered
	// set, while the authors leg keeps it.
	for _, subscriber := range []*Persona{sana, tari} {
		plan := waitForControlPlan(t, subscriber, func(plan []string) bool { return !inPlan(plan, aria.home.ID) })
		if inPlan(plan, aria.home.ID) {
			t.Fatalf("%s's control plan %v never dropped the covered author's hub %s — ticket 06's exclusion never armed at world scale (posts plan %v)",
				subscriber.Name, plan, aria.home.ID, postsOf(subscriber))
		}
		t.Logf("%s after trim: control=%v posts=%v (aria hub %s, own hub %s, noor hub %s, petra hub %s)",
			subscriber.Name, plan, postsOf(subscriber), aria.home.ID, subscriber.home.ID, noor.home.ID, petra.home.ID)
		// The authors leg keeps the author's hub: content continuity is
		// its own job, and a transient dial failure during the replan
		// storm must not read as a trim — poll rather than assert once.
		if !waitFor(10*time.Second, func() bool { return inPlan(postsOf(subscriber), aria.home.ID) }) {
			t.Fatalf("%s's posts plan %v lost the author's hub %s — content continuity is the authors leg's own job and it must stay",
				subscriber.Name, postsOf(subscriber), aria.home.ID)
		}
	}
	// The unsubscribed followers' views adopt on their own audited
	// axis and their plans trim with the subscribers'. What they must
	// not gain is the in-app surface: no subscription, no notification
	// rows.
	for _, bystander := range []*Persona{uma, vic} {
		if !waitFor(10*time.Second, func() bool { return inPlan(controlOf(bystander), aria.home.ID) }) {
			t.Fatalf("%s's control plan %v lacks the author's hub even before any trim — setup regressed",
				bystander.Name, controlOf(bystander))
		}
		plan := waitForControlPlan(t, bystander, func(plan []string) bool { return !inPlan(plan, aria.home.ID) })
		if inPlan(plan, aria.home.ID) {
			t.Fatalf("%s's control plan %v never dropped the covered author's hub %s — its own audits should have adopted the claims",
				bystander.Name, plan, aria.home.ID)
		}
		if _, notices := noticeRows(t, bystander); notices != 0 {
			t.Fatalf("%s holds %d notification rows with no notice subscription — the surface gate leaked",
				bystander.Name, notices)
		}
	}

	// Churn, first kill: noor goes offline. Within the presence-freshness
	// grace her claim still rides her last edition — the covered set
	// holds, no plan churns, and delivery continues.
	killPersona(noor)
	if claimants := coveredClaimants(sana, aria.Pubkey()); len(claimants) < network.NoticeDesignatedForwarders {
		t.Fatalf("the covered set at sana closed immediately on noor's death (claimants %v) — the presence grace never rode",
			claimants)
	}
	if inPlan(controlOf(sana), aria.home.ID) {
		t.Fatalf("sana's control plan %v churned the moment noor died — the grace is the no-churn window",
			controlOf(sana))
	}
	post2 := posted(t, aria, "aria's second post, delivered by the survivor")
	if !waitFor(20*time.Second, func() bool { return holdsPost(t, sana, post2) }) {
		t.Fatal("sana never held the survivor-phase post — the posts leg regressed during churn")
	}
	sanaStart := time.Now()
	waitForNoticePosts(t, sana, 1, 2, sanaStart)
	tariStart := time.Now()
	tariLatency := waitForNoticePosts(t, tari, 1, 2, tariStart)
	t.Logf("survivor delivery after the first kill: sana +%v, tari %v", time.Since(sanaStart), tariLatency)

	// Past the grace noor's claim ages out with her presence — and the
	// negotiation loop answers, per viewer, in one of exactly two
	// honest ways: the want rotation found a replacement claimant (the
	// co-follower who can serve it — the co-homed subscriber's hub
	// hears the surviving claimant's world through the capable-peer
	// leg) and the covered set self-heals to two qualifying claimants
	// with the trim held; or no replacement was reachable and the
	// covered set closes and the plan converges back. Both are the
	// design's promised reactions; a plan trimmed without coverage or
	// a coverage closed without the plan following is not.
	for _, subscriber := range []*Persona{sana, tari} {
		if !waitFor(50*time.Second, func() bool {
			_, present := subscriber.stack.view.ForwarderPresenceAt(noor.Pubkey())
			return !present
		}) {
			t.Fatalf("%s still sees noor's presence a full window after the kill — staleness never ran", subscriber.Name)
		}
		healed := len(coveredClaimants(subscriber, aria.Pubkey())) >= network.NoticeDesignatedForwarders
		plan := waitForControlPlan(t, subscriber, func(plan []string) bool {
			return inPlan(plan, aria.home.ID) != healed
		})
		if healed && inPlan(plan, aria.home.ID) {
			t.Fatalf("%s self-healed (%d qualifying claimants) but its control plan %v flapped the author's hub %s back in",
				subscriber.Name, len(coveredClaimants(subscriber, aria.Pubkey())), plan, aria.home.ID)
		}
		if !healed && !inPlan(plan, aria.home.ID) {
			t.Fatalf("%s's coverage closed (%d qualifying claimants) but its control plan %v never regained the author's hub %s",
				subscriber.Name, len(coveredClaimants(subscriber, aria.Pubkey())), plan, aria.home.ID)
		}
		t.Logf("%s after the first kill: %s (%d qualifying claimants)", subscriber.Name,
			map[bool]string{true: "self-healed", false: "converged back"}[healed],
			len(coveredClaimants(subscriber, aria.Pubkey())))
	}

	// Churn, second kill: petra goes offline too. One qualifying
	// claimant is no coverage — the covered set closes and the plans
	// regain the author's relay, while the author's posts keep arriving
	// directly (content never depended on the claimants) and the
	// surviving replacement keeps forwarding.
	killPersona(petra)
	if !waitFor(40*time.Second, func() bool {
		return len(coveredClaimants(sana, aria.Pubkey())) < network.NoticeDesignatedForwarders
	}) {
		t.Fatalf("qualifying claimants at sana = %d after petra died — the gate never re-read the loss",
			len(coveredClaimants(sana, aria.Pubkey())))
	}
	for _, subscriber := range []*Persona{sana, tari} {
		plan := waitForControlPlan(t, subscriber, func(plan []string) bool { return inPlan(plan, aria.home.ID) })
		if !inPlan(plan, aria.home.ID) {
			t.Fatalf("%s's control plan %v never regained the author's hub %s after coverage closed — the converge-back never armed",
				subscriber.Name, plan, aria.home.ID)
		}
	}
	post3 := posted(t, aria, "aria's third post, one claimant short of coverage")
	if !waitFor(20*time.Second, func() bool { return holdsPost(t, sana, post3) }) {
		t.Fatal("sana never held the author's post after the second death — the direct posts leg must carry content on its own")
	}

	// The phase record: per-persona plan lists and delivery counts, the
	// numbers ticket 10's interactive run compares.
	for _, p := range []*Persona{aria, sana, tari, uma, vic} {
		_, notices := noticeRows(t, p)
		t.Logf("%s: control=%v posts=%v noticeRows=%d", p.Name, controlOf(p), postsOf(p), notices)
	}
}

// ─── scenario 2: planted fake notifier ──────────────────────────────────────

// TestNoticeAdversaryLosesAdoption is the trust contract: a planted fake
// notifier — a persona whose module never claims, because the fake
// bypasses the module's refuse-what-you-cannot-serve gates exactly as a
// hostile client would — earns the fn:notifications axis with one honest
// notice, gets its planted claim adopted while its planted presence names
// the author's relay, then lies with a notice citing another author's
// real post. The resolve-on-act audit reads the post: it exists, signed
// by someone else — the false-attribution verdict lands immediately, no
// TTL grace. W×5 drops the fake under ServingTrustLine, its claim stops
// counting toward coverage, the covered set closes, and the honest
// forwarder's axis is untouched.
func TestNoticeAdversaryLosesAdoption(t *testing.T) {
	shrinkForwardingCadences(t)
	cfg := &Config{
		Net:    "relay",
		Relays: 3,
		RelayPins: map[string]int{
			"aria":    0, // the claimed author
			"noor":    1, // the honest claimant
			"mallory": 1, // the planted fake, co-homed where the subscriber listens
			"sana":    1, // the subscriber
			"bruno":   2, // the honest second author whose post the fake will cite
		},
		BackfillSweep: 200 * time.Millisecond,
		Personas: []PersonaConfig{
			{Name: "aria", Card: "notice trust adversary author"},
			{Name: "noor", Card: "notice trust honest claimant"},
			{Name: "mallory", Card: "notice trust planted fake"},
			{Name: "sana", Card: "notice trust subscriber"},
			{Name: "bruno", Card: "notice trust second author"},
		},
	}
	w, err := NewWorld(cfg, t.TempDir())
	if err != nil {
		t.Fatalf("NewWorld: %v", err)
	}
	defer w.Shutdown()
	ctx := context.Background()
	aria, noor, mallory, sana, bruno := w.Persona("aria"), w.Persona("noor"), w.Persona("mallory"), w.Persona("sana"), w.Persona("bruno")
	edge(t, noor, aria)
	edge(t, sana, aria)
	edge(t, sana, noor)
	edge(t, sana, bruno)

	if !waitFor(15*time.Second, func() bool { return inPlan(postsOf(noor), aria.home.ID) }) {
		t.Fatalf("noor never dialed the author's hub %s (posts %v)", aria.home.ID, postsOf(noor))
	}

	// The subscriber notice-subscribes the author; the honest claimant
	// discovers the want on its own hub and claims.
	if _, err := sana.Act(ctx, "retention", "subscription.set", jsonBytes(t, map[string]any{
		"subject": "person", "value": aria.Pubkey(),
	})); err != nil {
		t.Fatalf("sana subscription.set: %v", err)
	}

	// The planted fake claims the author it cannot serve (its module's
	// claimable set is empty — it follows nobody) and advertises presence
	// naming the author's relay: the cross-check lie only the audit path
	// can catch. The claim is static; the presence ticker is the fake's
	// liveness, the thing claim freshness borrows from.
	ariaHome := aria.home.ID
	claim := network.ForwarderClaim{SubjectType: network.ClaimSubjectAuthor, SubjectID: aria.Pubkey()}
	plantNote(t, mallory, homeHub(w, mallory), claim.ToNote(contactOf(mallory)))
	fakePresence := network.Presence{Relays: []string{ariaHome}}
	plantNote(t, mallory, homeHub(w, mallory), fakePresence.ToNote(contactOf(mallory)))
	stopFake := make(chan struct{})
	defer close(stopFake)
	go func() {
		tick := time.NewTicker(800 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-stopFake:
				return
			case <-tick.C:
				if signed, err := network.SignNote(mallory.identity.Signer, fakePresence.ToNote(contactOf(mallory))); err == nil {
					go mallory.stack.queue.Enqueue(signed)
				}
			}
		}
	}()

	// The author posts; the honest claimant forwards it through its own
	// module, and the fake forwards it honestly too — one verified notice
	// each is the axis bootstrap the adoption gate's fail-closed absence
	// read demands.
	claimPublished(t, w, noor, aria)
	post1 := posted(t, aria, "aria's post, honestly forwarded by both")
	// The fake forwards the same post honestly — one verified notice is
	// the axis bootstrap the adoption gate's fail-closed absence read
	// demands, and the planted edition is the honest act that buys the
	// trust the later lie spends.
	honestNotice := network.PostNotice{Author: aria.Pubkey(), PostID: post1, PublishedAt: time.Now()}
	plantNote(t, mallory, homeHub(w, mallory), honestNotice.ToNote(contactOf(mallory)))
	if !waitFor(20*time.Second, func() bool { return holdsPost(t, sana, post1) }) {
		t.Fatal("sana never held the author's post — the posts leg regressed")
	}
	waitForNoticePosts(t, sana, 2, 0, time.Now()) // noor's notice and the fake's honest one
	for _, forwarder := range []*Persona{noor, mallory} {
		if verdict := verifyNotice(t, sana, forwarder, aria, post1); verdict != "verified" {
			t.Fatalf("sana's audit of %s's honest notice read %q, want verified", forwarder.Name, verdict)
		}
	}
	if score := noticeScore(t, sana, mallory.Pubkey()); score < network.ServingTrustLine {
		t.Fatalf("the fake's fn:notifications score %v sits under the adoption line %v before it ever lied — the bootstrap broke",
			score, network.ServingTrustLine)
	}

	// With the axis earned, the fake's planted claim is adopted: the
	// covered set closes and the plan trims — the adversary is inside.
	if !waitFor(20*time.Second, func() bool {
		return len(coveredClaimants(sana, aria.Pubkey())) >= network.NoticeDesignatedForwarders
	}) {
		t.Fatalf("the fake's claim never counted toward coverage despite a verified notice — the adoption gate misread (claimants %v)",
			coveredClaimants(sana, aria.Pubkey()))
	}
	plan := waitForControlPlan(t, sana, func(plan []string) bool { return !inPlan(plan, aria.home.ID) })
	if inPlan(plan, aria.home.ID) {
		t.Fatalf("sana's control plan %v never trimmed the covered author's hub %s while the fake rode the covered set",
			plan, aria.home.ID)
	}

	// The lie: a notice citing bruno's post as aria's. Bruno's post is
	// already on sana's store, so the resolve-on-act audit reads it:
	// exists, signed by someone else — false attribution, fake
	// immediately.
	postB := posted(t, bruno, "bruno's post, the false attribution's target")
	if !waitFor(20*time.Second, func() bool { return holdsPost(t, sana, postB) }) {
		t.Fatal("sana never held bruno's post — the false attribution has nothing to cite")
	}
	falseNotice := network.PostNotice{Author: aria.Pubkey(), PostID: postB, PublishedAt: time.Now()}
	plantNote(t, mallory, homeHub(w, mallory), falseNotice.ToNote(contactOf(mallory)))
	// False attribution is audited but never surfaces as an ordinary notice.
	if verdict := verifyNotice(t, sana, mallory, aria, postB); verdict != "fake" {
		t.Fatalf("the false attribution audited %q, want fake — a post signed by someone else must condemn immediately",
			verdict)
	}

	// The penalty lands: W×5 drives the fake's standing under the
	// adoption line, its claim stops qualifying, the covered set closes,
	// and the plan regains the author's relay.
	if !waitFor(15*time.Second, func() bool {
		return noticeScore(t, sana, mallory.Pubkey()) < network.ServingTrustLine
	}) {
		t.Fatalf("the fake's fn:notifications score %v never fell under the line %v — the penalty never landed",
			noticeScore(t, sana, mallory.Pubkey()), network.ServingTrustLine)
	}
	if _, surfaced := noticeRows(t, sana); surfaced != 2 {
		t.Fatalf("false attribution surfaced as an ordinary notice: %d rows, want the 2 honest notices", surfaced)
	}
	if !waitFor(30*time.Second, func() bool {
		return len(coveredClaimants(sana, aria.Pubkey())) < network.NoticeDesignatedForwarders
	}) {
		t.Fatalf("the fake's claim still counts toward coverage after the penalty (claimants %v) — the trust gate never re-read",
			coveredClaimants(sana, aria.Pubkey()))
	}
	plan = waitForControlPlan(t, sana, func(plan []string) bool { return inPlan(plan, aria.home.ID) })
	if !inPlan(plan, aria.home.ID) {
		t.Fatalf("sana's control plan %v never regained the author's hub %s after the fake fell — adoption loss never closed the covered set",
			plan, aria.home.ID)
	}

	// Isolation: the honest forwarder's axis is untouched by the fake's
	// penalty — the axes are per-forwarder cells, and one liar's verdict
	// must never spill onto a peer.
	if score := noticeScore(t, sana, noor.Pubkey()); score < network.ServingTrustLine {
		t.Fatalf("the honest claimant's fn:notifications score %v fell under the line %v — the fake's verdict spilled",
			score, network.ServingTrustLine)
	}
	t.Logf("final: noor score ≥%.2f, mallory score %.2f (line %.2f), sana control=%v posts=%v",
		network.ServingTrustLine, noticeScore(t, sana, mallory.Pubkey()), network.ServingTrustLine,
		controlOf(sana), postsOf(sana))
}

// ─── scenario 3: headline comparison ────────────────────────────────────────

// headlineCast is the two worlds' shared handle.
type headlineCast struct {
	aria, noor, petra, sana, tari, uma, vic *Persona
}

// buildHeadlineWorld boots one comparison world. The graph, pins and
// posting script are identical either way; forwarding additionally
// notice-subscribes the two co-homed subscribers and drives the landed
// bootstrap (want → claim → notice → audit → covered set) before the
// measured posts go out.
func buildHeadlineWorld(t *testing.T, forwarding bool) (*World, *headlineCast) {
	t.Helper()
	personas, pins := noticeForwardingCast()
	cfg := &Config{
		Net:           "relay",
		Relays:        4,
		RelayPins:     pins,
		BackfillSweep: 200 * time.Millisecond,
		Personas:      personas,
	}
	w, err := NewWorld(cfg, t.TempDir())
	if err != nil {
		t.Fatalf("NewWorld(forwarding=%v): %v", forwarding, err)
	}
	cast := &headlineCast{}
	cast.aria, cast.noor, cast.petra, cast.sana, cast.tari, cast.uma, cast.vic =
		wireNoticeForwardingGraph(t, w)
	for _, claimant := range []*Persona{cast.noor, cast.petra} {
		if !waitFor(15*time.Second, func() bool { return inPlan(postsOf(claimant), cast.aria.home.ID) }) {
			t.Fatalf("%s never dialed the author's hub (posts %v)", claimant.Name, postsOf(claimant))
		}
	}
	if !forwarding {
		return w, cast
	}
	for _, subscriber := range []*Persona{cast.sana, cast.tari} {
		if _, err := subscriber.Act(context.Background(), "retention", "subscription.set", jsonBytes(t, map[string]any{
			"subject": "person", "value": cast.aria.Pubkey(),
		})); err != nil {
			t.Fatalf("%s subscription.set: %v", subscriber.Name, err)
		}
	}
	claimPublished(t, w, cast.noor, cast.aria)
	claimPublished(t, w, cast.petra, cast.aria)
	return w, cast
}

// deliverAndMeasure posts the script into one world and reports what the
// forwarding comparison reads: per-persona plan lists, content delivery,
// and notice delivery. It returns the covered subscribers' final control
// plans for the cross-world assertion.
func deliverAndMeasure(t *testing.T, w *World, cast *headlineCast, forwarding bool, script []string) {
	t.Helper()
	aria := cast.aria
	subs := []*Persona{cast.sana, cast.tari}
	if forwarding {
		// The first script post is the coverage bootstrap: the claimants'
		// notices for it earn both claimants the axis at both
		// subscribers, the covered set closes, and the trim arms before
		// the measured steady state.
		post1 := posted(t, aria, script[0])
		for _, subscriber := range subs {
			if !waitFor(20*time.Second, func() bool { return holdsPost(t, subscriber, post1) }) {
				t.Fatalf("%s never held the bootstrap post", subscriber.Name)
			}
			waitForNoticePosts(t, subscriber, 2, 0, time.Now())
			for _, claimant := range []*Persona{cast.noor, cast.petra} {
				if verdict := verifyNotice(t, subscriber, claimant, aria, post1); verdict != "verified" {
					t.Fatalf("%s's audit of %s's notice read %q, want verified", subscriber.Name, claimant.Name, verdict)
				}
			}
			if !waitFor(20*time.Second, func() bool {
				return len(coveredClaimants(subscriber, aria.Pubkey())) >= network.NoticeDesignatedForwarders
			}) {
				t.Fatalf("%s never saw two qualifying claimants — the forwarding bootstrap broke", subscriber.Name)
			}
			waitForControlPlan(t, subscriber, func(plan []string) bool { return !inPlan(plan, aria.home.ID) })
		}
		script = script[1:]
	}
	for i, content := range script {
		postID := posted(t, aria, content)
		for _, follower := range []*Persona{cast.sana, cast.tari, cast.uma, cast.vic} {
			if !waitFor(20*time.Second, func() bool { return holdsPost(t, follower, postID) }) {
				if !forcePost(t, w, aria, follower, postID) {
					t.Fatalf("script post %d never reached %s — content coverage diverged between the worlds", i, follower.Name)
				}
				t.Logf("CONTENT-FORCE %s: script post %d force-delivered after dedup swallow", follower.Name, i)
			}
		}
	}
	time.Sleep(time.Second) // let the last notice editions land before the read
	for _, p := range []*Persona{cast.sana, cast.tari, cast.uma, cast.vic} {
		_, notices := noticeRows(t, p)
		t.Logf("%s world %s: control=%v posts=%v noticeRows=%d",
			map[bool]string{true: "forwarding", false: "baseline"}[forwarding], p.Name,
			controlOf(p), postsOf(p), notices)
	}
	if forwarding {
		for _, subscriber := range subs {
			if _, notices := noticeRows(t, subscriber); notices < 2*len(script) {
				t.Fatalf("%s holds %d notice rows for %d steady-state posts — delivery ratio broken",
					subscriber.Name, notices, len(script))
			}
		}
	} else {
		for _, subscriber := range subs {
			if _, notices := noticeRows(t, subscriber); notices != 0 {
				t.Fatalf("%s holds %d notice rows with no notice subscriptions — the baseline leaked", subscriber.Name, notices)
			}
		}
	}
}

// TestNoticeForwardingHeadlineComparison runs the same graph and posting
// script twice — baseline (content subscriptions only) and
// forwarding-enabled — and reports the per-persona standing-connection
// plan lists and the notice delivery the spec's headline is measured
// from. The assertions stay behavioral: at equal content delivery the
// forwarding world's control plans are no larger than the baseline's,
// and the covered subscribers' control plans actually lose the author's
// hub. The numbers are the report, not a gate.
func TestNoticeForwardingHeadlineComparison(t *testing.T) {
	shrinkForwardingCadences(t)
	script := []string{
		"aria's comparison post one",
		"aria's comparison post two",
		"aria's comparison post three",
	}

	// Baseline first, fully shut down before the forwarding world boots:
	// the bootstrap-relay swap is process-global, two live worlds cannot
	// share it.
	baseW, baseCast := buildHeadlineWorld(t, false)
	deliverAndMeasure(t, baseW, baseCast, false, script)
	// The plan counts read at steady state — the graph plan widens over
	// the setup seconds, so a count captured at boot would measure the
	// day-zero pin, not the compared posture.
	baseControls := map[string]int{}
	for _, p := range []*Persona{baseCast.sana, baseCast.tari, baseCast.uma, baseCast.vic} {
		baseControls[p.Name] = len(controlOf(p))
	}
	baseW.Shutdown()

	fwdW, fwdCast := buildHeadlineWorld(t, true)
	defer fwdW.Shutdown()
	fwdAuthorHub := fwdCast.aria.home.ID
	deliverAndMeasure(t, fwdW, fwdCast, true, script)

	// Behavioral gate: equal content delivery, no larger plans, and the
	// covered subscribers' control plans demonstrably lose the author's
	// hub in the forwarding world.
	for _, name := range []string{"sana", "tari"} {
		sub := fwdW.Persona(name)
		if inPlan(controlOf(sub), fwdAuthorHub) {
			t.Fatalf("forwarding world's %s control plan %v still holds the author's hub — the trim never armed in the comparison",
				name, controlOf(sub))
		}
		if len(controlOf(sub)) > baseControls[name] {
			t.Fatalf("forwarding world's %s control plan (%d relays) is larger than the baseline's (%d)",
				name, len(controlOf(sub)), baseControls[name])
		}
	}
	for _, name := range []string{"uma", "vic"} {
		sub := fwdW.Persona(name)
		if len(controlOf(sub)) > baseControls[name] {
			t.Fatalf("forwarding world's %s control plan (%d relays) is larger than the baseline's (%d)",
				name, len(controlOf(sub)), baseControls[name])
		}
	}
	t.Logf("headline: baseline control counts %v; forwarding control counts sana=%d tari=%d uma=%d vic=%d",
		baseControls, len(controlOf(fwdW.Persona("sana"))), len(controlOf(fwdW.Persona("tari"))),
		len(controlOf(fwdW.Persona("uma"))), len(controlOf(fwdW.Persona("vic"))))
}
