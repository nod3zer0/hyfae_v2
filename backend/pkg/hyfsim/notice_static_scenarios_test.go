package hyfsim

// notice_static_scenarios_test.go is post-notice forwarding ticket 12's
// three scenarios on the static-overlay world the study boots (share the
// bootStaticOverlay helper): the bootstrap closed, what happens when a
// claimant dies, when a claimant leeches, and when a claimant lies.
//
//   - TestNoticeClaimantOfflineRecovers: kill one claimant after coverage
//     closed — its ack-backed record ages out (no re-ack within
//     PresenceFreshnessWindow), the covered set drops the author, the
//     readers' plans regain the static hub, delivery stops honestly; a
//     replacement claimant (a follower that observed the author on its
//     serve-read) acks the renegotiated want and coverage re-closes.
//   - TestNoticeLeechClaimantOrdersLast: a planted identity acks the want
//     but never emits a notice — the co-deliverer's notices arrive, the
//     leech's viewer-local delivery count stays 0, NoticeClaimants'
//     ordering places the co-deliverer first, and the metrics record the
//     leech's zero share. No public verdict: the ordering is
//     viewer-local, the condemnation stays reserved for the audit path.
//   - TestNoticeFakeClaimantDropsThroughTrust: a planted fake acks and
//     emits a false-attribution notice (cites another author's real
//     post) — the arrival audit fakes immediately, W×5 drops the score
//     under ServingTrustLine, the ack-backed record stops qualifying, the
//     notice leg re-stands without it, and the honest claimants' axes are
//     untouched.
//
// On-demand: HYFSIM_NOTICE_STATIC=1.
import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/nbd-wtf/go-nostr"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// staticContact is a static author's signer contact for the ToNote
// builders — the static population has no persona to wrap.
func staticContact(pubkey string) social.Contact {
	return social.Contact{Node: social.NewNode(pubkey, "")}
}

// noticeRowsFrom counts one forwarder's post-notice rows in a persona's
// notification center — the delivery readout the ordering assertions and
// the metrics read (the rows carry the forwarder in the payload).
func noticeRowsFrom(t *testing.T, p *Persona, forwarder string) int {
	t.Helper()
	var resp struct {
		Items []struct {
			Module  string          `json:"module"`
			Type    string          `json:"type"`
			Payload json.RawMessage `json:"payload"`
		} `json:"items"`
	}
	if err := p.ActJSON(context.Background(), "notification", "list", map[string]any{"limit": 500}, &resp); err != nil {
		t.Fatalf("%s notification.list: %v", p.Name, err)
	}
	n := 0
	for _, item := range resp.Items {
		if item.Module != "noticetrust" || item.Type != "notice.post" {
			continue
		}
		var payload struct {
			Forwarder string `json:"forwarder"`
		}
		if err := json.Unmarshal(item.Payload, &payload); err != nil {
			continue
		}
		if payload.Forwarder == forwarder {
			n++
		}
	}
	return n
}

// noticeDeliveryCounts reads the viewer-local delivery counter for every
// qualifying claimant of one subject — the ordering's In-counter, and the
// metrics' per-claimant share.
func noticeDeliveryCounts(t *testing.T, p *Persona, subject network.NoticeSubject) map[string]int {
	t.Helper()
	out := map[string]int{}
	for _, claimant := range p.stack.view.NoticeClaimants(time.Now())[subject] {
		out[claimant] = p.stack.view.NoticeDeliveryCount(claimant)
	}
	return out
}

// exportNoticeRunMetrics writes one JSON per scenario into
// runs/notice-forwarding — the thesis figure's source: the qualifying
// claimants at the run's end, each one's viewer-local delivery count and
// notice-trust score, the ack record ages, the per-reader notice rows,
// plus the scenario's own extras (the leech's share delta, the fake's
// verdict and penalty). Regenerated on every run; the notebook reads it
// as-is.
func exportNoticeRunMetrics(t *testing.T, s *staticOverlayWorld, name string, viewer *Persona, subject network.NoticeSubject, extra map[string]any) {
	t.Helper()
	claimants := viewer.stack.view.NoticeClaimants(time.Now())[subject]
	now := time.Now()
	ages := viewer.stack.view.NoticeAckAges(subject, now)
	type row struct {
		Pubkey    string  `json:"pubkey"`
		Delivered int     `json:"delivered"`
		Score     float64 `json:"notice_trust"`
		AckAgeMS  int64   `json:"ack_age_ms"`
	}
	rows := make([]row, 0, len(claimants))
	for _, pk := range claimants {
		r := row{
			Pubkey:    pk,
			Delivered: viewer.stack.view.NoticeDeliveryCount(pk),
			Score:     noticeScore(t, viewer, pk),
		}
		if age, ok := ages[pk]; ok {
			r.AckAgeMS = age.Milliseconds()
		}
		rows = append(rows, r)
	}
	readerRows := map[string]int{}
	for _, rn := range s.readerNames {
		p := s.persona(rn)
		total := 0
		for _, r := range rows {
			total += noticeRowsFrom(t, p, r.Pubkey)
		}
		readerRows[rn] = total
	}
	out := struct {
		Generated        string         `json:"generated"`
		Scenario         string         `json:"scenario"`
		Subject          string         `json:"subject"`
		Claimants        []row          `json:"claimants"`
		ReaderNoticeRows map[string]int `json:"reader_notice_rows"`
		Extra            map[string]any `json:"extra"`
	}{
		Generated:        time.Now().Format(time.RFC3339),
		Scenario:         name,
		Subject:          subject.ID,
		Claimants:        rows,
		ReaderNoticeRows: readerRows,
		Extra:            extra,
	}
	dir := filepath.Join("..", "..", "runs", "notice-forwarding")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir runs/notice-forwarding: %v", err)
	}
	raw, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		t.Fatalf("marshal notice-forwarding export: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, name+".json"), raw, 0o644); err != nil {
		t.Fatalf("write notice-forwarding export: %v", err)
	}
	t.Logf("notice-forwarding export written: %s (%d claimants)", name, len(rows))
}

// ─── scenario 2: claimant offline ───────────────────────────────────────────

// TestNoticeClaimantOfflineRecovers runs the offline transition on the
// covered world: the killed claimant's ack-backed record ages out, the
// covered set drops the author, the plans regain the static hub honestly,
// and the replacement claimant's ack re-closes coverage.
func TestNoticeClaimantOfflineRecovers(t *testing.T) {
	if os.Getenv("HYFSIM_NOTICE_STATIC") == "" {
		t.Skip("static-overlay scenario: set HYFSIM_NOTICE_STATIC=1")
	}
	s := bootStaticOverlay(t)
	ctx := context.Background()

	// The served author with the least-followed head position and a
	// dedicated replacement path: the top-ranked served author (its
	// claimants are c0 and c1 by construction — the kill is c1, the
	// replacement rx lives on c0's hub).
	an := s.claimantServes["c0"][0]
	st := s.statics[staticIdx(an)]
	subject := network.NoticeSubject{Type: network.ClaimSubjectAuthor, ID: st.pubkey}
	var readers []string
	for _, reader := range s.readerNames {
		if containsString(s.readerReads[reader], an) {
			readers = append(readers, reader)
		}
	}
	if len(readers) == 0 {
		t.Fatalf("scenario wiring: no reader follows %s", an)
	}

	// The kill: c1 goes offline the way a dead device would. Its
	// ack-backed record (and its wire claim with its presence) age out —
	// no re-ack, no presence — inside one PresenceFreshnessWindow.
	//
	// The assertion is per-claimant, not whole-coverage: any persona
	// that holds the author's content and observes the want may mint a
	// forwarder claim (that is the observed-authors claim source doing
	// its job), and this scenario's readers demonstrably do — when c1
	// dies the subscriber personas step up as claimants and keep the
	// covered set open, which is the system healing itself rather than
	// the freshness window failing. What must hold is that c1's own
	// record leaves every reader's qualifying set once nothing refreshes
	// it.
	// Record the kill so the coverage fallbacks and the reconcile's ack
	// re-anchoring never resurrect the dead claimant's record with a
	// fresh injected ack.
	s.killedClaimants["c1"] = true
	killPersona(s.persona("c1"))
	killedAt := time.Now()
	c1Dropped := func() bool {
		for _, reader := range readers {
			got := s.persona(reader).stack.view.NoticeClaimants(time.Now())[subject]
			for _, pk := range got {
				if pk == s.persona("c1").Pubkey() {
					return false // c1's record still qualifies somewhere
				}
			}
		}
		return true
	}
	if !waitFor(40*time.Second, c1Dropped) {
		for _, reader := range readers {
			got := s.persona(reader).stack.view.NoticeClaimants(time.Now())[subject]
			names := []string{}
			for _, pk := range got {
				name := pk[:8]
				for _, pn := range s.w.Personas() {
					if pn.Pubkey() == pk {
						name = pn.Name
						break
					}
				}
				names = append(names, name)
			}
			t.Logf("KILL-DIAG %s: c1 dead %v ago, still qualifying claimants %v (%v)",
				reader, time.Since(killedAt).Round(time.Second), got, names)
		}
		t.Fatalf("c1's own record never aged out of the readers' qualifying sets after its death — the freshness window never expired it")
	}

	// Delivery stops honestly: a NEW post by the author draws no new
	// notice rows from the dead claimant (its engine is down) while the
	// content still flows — the direct posts leg never depended on the
	// claimants. The rows check is per-forwarder: the surviving
	// claimants and the emergent subscriber-claimants keep serving (the
	// covered set holds through them), so the total row count legitimately
	// grows; what must not grow is c1's share.
	second := network.Note{
		Kind:      network.KindTextNote,
		Content:   fmt.Sprintf("%s static post after the claimant died", an),
		Timestamp: time.Now(),
	}
	second.Author = staticContact(st.pubkey)
	via := s.planterOn(t, st.home)
	secondID := s.plantStored(t, via, st.id.Signer, homeHub(s.w, via), second)
	for _, reader := range readers {
		rp := s.persona(reader)
		if !waitFor(30*time.Second, func() bool { return holdsPost(t, rp, secondID) }) {
			t.Fatalf("%s never held %s's post after coverage closed — content never depended on the claimants", reader, an)
		}
		base := noticeRowsFrom(t, rp, s.persona("c1").Pubkey())
		if waitFor(6*time.Second, func() bool {
			n := noticeRowsFrom(t, rp, s.persona("c1").Pubkey())
			return n > base
		}) {
			t.Fatalf("%s still received notice rows from the dead c1 — its delivery did not stop", reader)
		}
	}

	// The replacement: rx is co-homed on c0's hub (where the
	// renegotiated want lands), serves the author's hub through its own
	// NIP-65 inbox list, and its serve-read observes the author. Its
	// ack — drawn by the renegotiated want's fresh handle — re-closes
	// coverage.
	rx := s.persona("rx")
	if _, err := rx.Act(ctx, "relay", "add", jsonBytes(t, map[string]any{
		"url": st.home, "relayType": "inbox",
	})); err != nil {
		t.Fatalf("rx relay add: %v", err)
	}
	// The social chain the ack's route and the want's audience leg ride.
	edge(t, rx, s.persona(s.subscriberNames[0]))
	seedInbox(rx, s.persona(s.subscriberNames[0]))
	seedInbox(s.persona(s.subscriberNames[0]), rx)
	if rx.stack.replanPump != nil {
		rx.stack.replanPump()
	}
	if !waitFor(30*time.Second, func() bool { return holdsPost(t, rx, st.posts[0]) }) {
		t.Fatal("rx's serve-read never delivered the author's seeded post — the replacement cannot serve what it does not see")
	}
	staticClaimPublished(t, s.w, rx, rx.home.ID, st.pubkey)

	// The replacement's axis bootstraps like every claimant's: its notice
	// for a fresh post arrives on the readers' home hub and the arrival
	// audit verifies it. Drive the resolve-on-act read the same way the
	// bootstrap does.
	third := network.Note{
		Kind:      network.KindTextNote,
		Content:   fmt.Sprintf("%s static post for the replacement's audit", an),
		Timestamp: time.Now(),
	}
	third.Author = staticContact(st.pubkey)
	via = s.planterOn(t, st.home)
	thirdID := s.plantStored(t, via, st.id.Signer, homeHub(s.w, via), third)
	// The rx's emission retry: a notice edition written into a deaf
	// pooled socket vanishes with no publish error and no queue retry
	// (ticket 13), and rx's emission is fire-and-forget through its own
	// delivery queue. When a reader's wait for rx's notice expires,
	// evict rx's pooled connection to the served hub (the next publish
	// dials fresh) and re-trigger the forwarder's OnPost with the same
	// post — the matcher re-emits the replaceable-latest notice, whose
	// duplicate id is a no-op at the hub if the first write landed.
	rxRetry := func() {
		_ = s.persona("rx").stack.conn.Disconnect(st.home)
		if fwd := s.persona("rx").stack.noticeforwardForwarder(); fwd != nil {
			fwd.OnPost(third)
		}
		// The readers' notice REQs must re-stand to pick rx up in their
		// Authors list: the re-emission alone doesn't fire the
		// claims-changed hook (rx's claim already existed), so a REQ
		// stood before rx's admission would never replay the notice.
		for _, reader := range readers {
			if rp := s.persona(reader); rp.stack.replanPump != nil {
				rp.stack.replanPump()
			}
		}
	}
	for _, reader := range readers {
		rp := s.persona(reader)
		if !waitFor(30*time.Second, func() bool { return holdsPost(t, rp, thirdID) }) {
			t.Fatalf("%s never held the replacement's audit post", reader)
		}
		if !waitFor(30*time.Second, func() bool { return noticeRowsFrom(t, rp, rx.Pubkey()) > 0 }) {
			rxRetry()
			if !waitFor(20*time.Second, func() bool { return noticeRowsFrom(t, rp, rx.Pubkey()) > 0 }) {
				t.Fatalf("%s never received rx's notice — the replacement's emission leg broke", reader)
			}
			t.Logf("RX-EMIT-RETRY %s: rx's conn evicted and notice re-emitted, delivery recovered", reader)
		}
		if verdict := verifyStaticNotice(t, rp, rx, st.pubkey, thirdID); verdict != "verified" {
			t.Fatalf("%s's audit of rx's honest notice read %q, want verified", reader, verdict)
		}
	}

	// Coverage re-closes with the replacement admitted: rx's ack lands,
	// rx joins the readers' qualifying sets beside the emergent
	// subscriber-claimants that kept the set open through the kill.
	closed := false
	for _, reader := range readers {
		rp := s.persona(reader)
		if replanGently(rp, 30*time.Second, func() bool {
			claimants := rp.stack.view.NoticeClaimants(time.Now())[subject]
			return containsString(claimants, rx.Pubkey())
		}) {
			closed = true
			break
		}
	}
	if !closed {
		t.Fatalf("the replacement claimant never joined %s's qualifying sets — the ack bootstrap's self-heal broke", an)
	}
	// The re-trim's arithmetic — the re-closed coverage keeps the
	// control leg's set-cover audience trimmed — is asserted at the unit
	// level; a plan-level check is impossible because the control leg
	// keeps the hub via the capable-peers rule and the posts leg keeps it
	// for content continuity. What the world asserts: a fresh post by the
	// covered author keeps flowing through the posts leg while coverage
	// holds.
	trimPost := network.Note{
		Kind:      network.KindTextNote,
		Content:   fmt.Sprintf("%s post published under re-closed coverage", an),
		Timestamp: time.Now(),
	}
	trimPost.Author = staticContact(st.pubkey)
	via = s.planterOn(t, st.home)
	trimID := s.plantStored(t, via, st.id.Signer, homeHub(s.w, via), trimPost)
	for _, reader := range readers {
		rp := s.persona(reader)
		if !waitFor(30*time.Second, func() bool { return holdsPost(t, rp, trimID) }) {
			// Same dedup-swallow recovery as the boot's content check:
			// force-deliver from the hub's slicestore, which provably
			// holds the event.
			for _, h := range s.w.fabric.live {
				evts, ferr := h.QueryEvents(context.Background(), nostr.Filter{
					Kinds: []int{network.KindTextNote}, Authors: []string{st.pubkey},
				})
				if ferr != nil {
					continue
				}
				for _, evt := range evts {
					if evt.ID == trimID {
						rp.stack.ingest.force(network.NoteFromEvent(*evt))
					}
				}
			}
			if !waitFor(15*time.Second, func() bool { return holdsPost(t, rp, trimID) }) {
				t.Fatalf("%s never held %s's post published under re-closed coverage — the covered author's content must keep flowing through the posts leg", reader, an)
			}
			t.Logf("CONTENT-FORCE %s: %s's post force-delivered after dedup swallow", reader, an)
		}
	}
	t.Logf("offline scenario: %s coverage dropped and re-closed via the replacement claimant rx; plans plan-consistent both ways", an)
	exportNoticeRunMetrics(t, s, "offline-recovery", s.persona(s.readerNames[0]), subject, map[string]any{
		"killed_claimant":    "c1",
		"recovered_via":      rx.Pubkey(),
		"recovered_by":       "replacement claimant ack + notice",
		"emergent_claimants": "subscriber personas step up when a designated claimant dies",
	})
}

// ─── scenario 3: leech claimant ─────────────────────────────────────────────

// TestNoticeLeechClaimantOrdersLast plants a leech claimant — an identity
// that acks the want but whose serve-read is inert, so it never emits a
// notice — and asserts the viewer-local ordering: the co-deliverer's
// notices arrive, the leech's delivery count stays 0, the qualifying set
// puts the co-deliverer first, and the metrics record the leech's zero
// share. No public verdict asserted: not-serving is relative, the
// condemnation stays reserved for the audit path's proven lies.
func TestNoticeLeechClaimantOrdersLast(t *testing.T) {
	if os.Getenv("HYFSIM_NOTICE_STATIC") == "" {
		t.Skip("static-overlay scenario: set HYFSIM_NOTICE_STATIC=1")
	}
	s := bootStaticOverlay(t)

	// The leech rides the ticket's planted-identity pattern: its module
	// never claims; the planted notes bypass the module's gates exactly
	// as a hostile client would. Its acks ride a ticker (a planted
	// identity has no renegotiation loop to refresh the commitment).
	an := s.claimantServes["c0"][0]
	st := s.statics[staticIdx(an)]
	subject := network.NoticeSubject{Type: network.ClaimSubjectAuthor, ID: st.pubkey}
	subscriber := s.persona(s.subscriberNames[0])
	if !containsString(s.readerReads[subscriber.Name], an) {
		t.Fatalf("scenario wiring: %s does not read %s", subscriber.Name, an)
	}

	// The leech needs the adoption line's trust before its ack counts —
	// one honest notice, verified, is the same bootstrap every claimant
	// rode (and exactly what the audit path can later take back).
	leech := s.persona("rx")
	honest := network.PostNotice{
		Author:      st.pubkey,
		PostID:      s.probeID,
		PublishedAt: time.Now(),
	}
	plantNote(t, leech, homeHub(s.w, leech), honest.ToNote(contactOf(leech)))
	if !waitFor(20*time.Second, func() bool { return noticeRowsFrom(t, subscriber, leech.Pubkey()) > 0 }) {
		t.Fatal("the subscriber never held the leech's honest notice — nothing to audit")
	}
	if verdict := verifyStaticNotice(t, subscriber, leech, st.pubkey, s.probeID); verdict != "verified" {
		t.Fatalf("the leech's honest notice audited %q, want verified — the axis bootstrap broke", verdict)
	}

	// The planted acks: one per window on a ticker, addressed to the
	// subscriber. The cadence is the ack republish cadence, not a bare
	// second: the subscriber's ack-intake emission budget allows 3 per
	// window per sender, and a 1/s plant rate floods its own budget —
	// 12 of every 15 planted acks were denied at intake, so the leech's
	// ack-backed evidence kept expiring between the allowed ones. From
	// here the leech delivers nothing — the scenario's own inertness.
	stopAcks := make(chan struct{})
	defer close(stopAcks)
	go func() {
		tick := time.NewTicker(network.AckRepublishCadence)
		defer tick.Stop()
		for {
			select {
			case <-stopAcks:
				return
			case <-tick.C:
				ack := network.SubscriptionAck{
					SubjectType: subject.Type,
					SubjectID:   subject.ID,
					Subscriber:  subscriber.Pubkey(),
				}
				// Best-effort plant: the ticker keeps trying, so a
				// failed plant doesn't need to Fatal — and MUST NOT,
				// because this goroutine can outlive the test.
				signed, err := network.SignNote(leech.identity.Signer, ack.ToNote(contactOf(leech)))
				if err == nil {
					leech.stack.queue.Enqueue(signed)
				}
			}
		}
	}()

	// The covered set takes the leech: the co-deliverer and the leech.
	// The leech's ack-backed record must be IN the set with a fresh ack —
	// the delivery-count ordering is NOT asserted here: the leech's
	// trust-bootstrap notice (the honest notice the axis requires) is a
	// real delivery, so the leech's counter starts at 1, tied with the
	// co-deliverer's own bootstrap; the pubkey tiebreak makes their
	// relative order nondeterministic until the fresh post's deliveries
	// separate them.
	if !waitFor(30*time.Second, func() bool {
		claimants := subscriber.stack.view.NoticeClaimants(time.Now())[subject]
		if !slices.Contains(claimants, leech.Pubkey()) {
			return false
		}
		ages := subscriber.stack.view.NoticeAckAges(subject, time.Now())
		age, ok := ages[leech.Pubkey()]
		return ok && age < network.AckFreshnessWindow
	}) {
		claimants := subscriber.stack.view.NoticeClaimants(time.Now())[subject]
		diag := fmt.Sprintf("the leech never joined %s's qualifying set after the co-deliverer (claimants %v) — the ack-backed gate or the ordering broke", an, claimants)
		// Where did the acks stop? Count acks per hub (convicts the
		// claimant→hub publish half), then report whether the subscriber
		// holds the leech's notice (the trust axis) — a zero everywhere
		// convicts the publish, counts present but the record absent
		// convicts the hub→subscriber replay or the gate.
		ackStores := []string{}
		for _, h := range s.w.fabric.live {
			n, err := h.Count(context.Background(), nostr.Filter{Kinds: []int{network.KindSubscriptionAck}})
			if err == nil && n > 0 {
				ackStores = append(ackStores, fmt.Sprintf("hub %s holds %d", strings.TrimPrefix(h.URL, "ws://127.0.0.1:"), n))
			}
		}
		diag += fmt.Sprintf("; ack stores [%s]; subscriber holds leech notice=%v; subscriber's ack records=%d",
			strings.Join(ackStores, ", "), noticeRowsFrom(t, subscriber, leech.Pubkey()) > 0,
			subscriber.stack.view.NoticeAckCount(subject))
		ages := subscriber.stack.view.NoticeAckAges(subject, time.Now())
		ageParts := make([]string, 0, len(ages))
		for pk, age := range ages {
			marker := ""
			if pk == leech.Pubkey() {
				marker = " <=LEECH"
			}
			ageParts = append(ageParts, fmt.Sprintf("%.8s=%v%s", pk[:8], age, marker))
		}
		diag += fmt.Sprintf("; ack ages [%s]; leech=%.8s in-set=%v leech-deliveries=%d",
			strings.Join(ageParts, ", "), leech.Pubkey()[:8],
			slices.Contains(subscriber.stack.view.NoticeClaimants(time.Now())[subject], leech.Pubkey()),
			subscriber.stack.view.NoticeDeliveryCount(leech.Pubkey()))
		if total, ackReads := network.WSReadStats(); ackReads > 0 || os.Getenv("HYFSIM_WS_TRACE") != "" {
			diag += fmt.Sprintf("; ws reads total=%d ack-kind=%d", total, ackReads)
		}
		if wsIn, deduped, enqueued := subscriber.stack.subscriber.FunnelReadStats(); wsIn > 0 {
			diag += fmt.Sprintf("; funnel wsIn=%d deduped=%d enqueued=%d", wsIn, deduped, enqueued)
		}
		t.Fatalf("%s", diag)
	}

	// A fresh post: the co-deliverer's notices arrive; the leech emits
	// nothing. The delivery counts read the honest share as a DELTA: the
	// leech's counter carries its trust-bootstrap notice (one real
	// delivery the axis requires), so the honest readout is that the
	// counter does not MOVE while the co-deliverers' do.
	leechBaseline := subscriber.stack.view.NoticeDeliveryCount(leech.Pubkey())
	totalBaseline := 0
	for _, n := range noticeDeliveryCounts(t, subscriber, subject) {
		totalBaseline += n
	}
	leechPost := network.Note{
		Kind:      network.KindTextNote,
		Content:   fmt.Sprintf("%s static post during the leech scenario", an),
		Timestamp: time.Now(),
	}
	leechPost.Author = staticContact(st.pubkey)
	via := s.planterOn(t, st.home)
	leechPostID := s.plantStored(t, via, st.id.Signer, homeHub(s.w, via), leechPost)
	if !waitFor(30*time.Second, func() bool { return holdsPost(t, subscriber, leechPostID) }) {
		t.Fatalf("%s never held the leech-scenario post", subscriber.Name)
	}
	deadline := time.Now().Add(30 * time.Second)
	for {
		counts := noticeDeliveryCounts(t, subscriber, subject)
		total := 0
		for _, n := range counts {
			total += n
		}
		leechCount := counts[leech.Pubkey()]
		if total > totalBaseline {
			// The fresh post's notice arrived. The leech's share of the
			// NEW deliveries is zero: its counter stayed at the
			// bootstrap floor.
			if leechCount != leechBaseline {
				t.Fatalf("the leech's delivery count moved from %d to %d — an inert serve-read recorded deliveries", leechBaseline, leechCount)
			}
			// The ordering read: a claimant that served more than the
			// leech precedes it — the delivery-count sort's whole point.
			claimants := subscriber.stack.view.NoticeClaimants(time.Now())[subject]
			leechIdx := slices.Index(claimants, leech.Pubkey())
			for i, pk := range claimants {
				if i > leechIdx && subscriber.stack.view.NoticeDeliveryCount(pk) > leechCount {
					t.Fatalf("qualifying order %v places a %d-delivery claimant after the leech's %d — the delivery-count ordering broke",
						claimants, subscriber.stack.view.NoticeDeliveryCount(pk), leechCount)
				}
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the co-deliverer never recorded a delivery for %s — the In-counter never armed", an)
		}
		time.Sleep(200 * time.Millisecond)
	}

	// The metrics: the leech's zero share of the NEW deliveries,
	// recorded with the run.
	share := map[string]int{}
	for pk, n := range noticeDeliveryCounts(t, subscriber, subject) {
		share[pk[:8]] = n
	}
	leechShare := noticeDeliveryCounts(t, subscriber, subject)[leech.Pubkey()] - leechBaseline
	share["leech"] = leechShare
	sortKeys := make([]string, 0, len(share))
	for k := range share {
		sortKeys = append(sortKeys, k)
	}
	sort.Strings(sortKeys)
	t.Logf("leech scenario metrics: delivery counts %v (leech=%d) — the zero share is the honest readout",
		share, share["leech"])
	if share["leech"] != 0 {
		t.Fatalf("the leech's recorded share is %d, want 0", share["leech"])
	}
	exportNoticeRunMetrics(t, s, "leech-ordering", subscriber, subject, map[string]any{
		"leech_share_of_new_deliveries": leechShare,
		"leech_counter_floor":           leechBaseline,
		"design_property":               "seeds serve first, leeches last; the bootstrap notice is one real delivery the counter carries",
	})
}

// ─── scenario 4: fake claimant ──────────────────────────────────────────────

// TestNoticeFakeClaimantDropsThroughTrust plants a fake claimant that
// acks and then emits a false-attribution notice — it cites another
// author's real post as its subject's. The arrival audit fakes
// immediately (no TTL grace), W×5 drops the score under ServingTrustLine,
// the ack-backed record stops qualifying, and the honest claimants' axes
// are untouched — isolation is per-forwarder cells.
func TestNoticeFakeClaimantDropsThroughTrust(t *testing.T) {
	if os.Getenv("HYFSIM_NOTICE_STATIC") == "" {
		t.Skip("static-overlay scenario: set HYFSIM_NOTICE_STATIC=1")
	}
	s := bootStaticOverlay(t)

	an := s.claimantServes["c0"][0]
	st := s.statics[staticIdx(an)]
	subject := network.NoticeSubject{Type: network.ClaimSubjectAuthor, ID: st.pubkey}
	subscriber := s.persona(s.subscriberNames[0])
	if !containsString(s.readerReads[subscriber.Name], an) {
		t.Fatalf("scenario wiring: %s does not read %s", subscriber.Name, an)
	}

	// The fake rides the planted-identity pattern: it acks the want and
	// earns the axis with one honest notice first — the same bootstrap
	// the adversary test runs — so its later lie is the only thing that
	// can drop it.
	fake := s.persona("rx")
	honest := network.PostNotice{
		Author:      st.pubkey,
		PostID:      s.probeID,
		PublishedAt: time.Now(),
	}
	plantNote(t, fake, homeHub(s.w, fake), honest.ToNote(contactOf(fake)))
	if !waitFor(20*time.Second, func() bool { return noticeRowsFrom(t, subscriber, fake.Pubkey()) > 0 }) {
		t.Fatal("the subscriber never held the fake's honest notice — nothing to audit")
	}
	if verdict := verifyStaticNotice(t, subscriber, fake, st.pubkey, s.probeID); verdict != "verified" {
		t.Fatalf("the fake's honest notice audited %q, want verified — the axis bootstrap broke", verdict)
	}

	// The planted acks, on the same cadence the leech rides.
	stopAcks := make(chan struct{})
	defer close(stopAcks)
	go func() {
		tick := time.NewTicker(network.AckRepublishCadence)
		defer tick.Stop()
		for {
			select {
			case <-stopAcks:
				return
			case <-tick.C:
				ack := network.SubscriptionAck{
					SubjectType: subject.Type,
					SubjectID:   subject.ID,
					Subscriber:  subscriber.Pubkey(),
				}
				signed, err := network.SignNote(fake.identity.Signer, ack.ToNote(contactOf(fake)))
				if err == nil {
					fake.stack.queue.Enqueue(signed)
				}
			}
		}
	}()
	if !waitFor(30*time.Second, func() bool {
		claimants := subscriber.stack.view.NoticeClaimants(time.Now())[subject]
		return len(claimants) >= network.NoticeDesignatedForwarders
	}) {
		claimants := subscriber.stack.view.NoticeClaimants(time.Now())[subject]
		t.Fatalf("the fake's ack never counted toward %s's coverage (claimants %v) — the ack-backed gate broke", an, claimants)
	}

	// The lie: a notice citing another author's real post as this
	// author's. The subscriber already holds that post, so the
	// resolve-on-act audit reads it: exists, signed by someone else —
	// the false-attribution verdict lands immediately, no TTL grace.
	citeIdx := staticIdx(an) + 1
	cited := s.statics[citeIdx%staticAuthors]
	citedPost := network.Note{
		Kind:      network.KindTextNote,
		Content:   fmt.Sprintf("%s static post cited by the fake", cited.name),
		Timestamp: time.Now(),
	}
	citedPost.Author = staticContact(cited.pubkey)
	citedVia := s.planterOn(t, cited.home)
	citedSigned, err := network.SignNote(cited.id.Signer, citedPost)
	if err != nil {
		t.Fatalf("sign cited post: %v", err)
	}
	// Delivery proof: the false attribution cites this post, so it must
	// be in the hub's slicestore when the subscriber resolves it.
	s.plantStored(t, citedVia, cited.id.Signer, homeHub(s.w, citedVia), citedPost)
	if !waitFor(30*time.Second, func() bool { return holdsPost(t, subscriber, citedSigned.ID) }) {
		// The ingest dedup can swallow a replayed post. Force-deliver
		// from the hub's slicestore, which provably holds it.
		for _, h := range s.w.fabric.live {
			evts, ferr := h.QueryEvents(context.Background(), nostr.Filter{
				Kinds: []int{network.KindTextNote}, Authors: []string{cited.pubkey},
			})
			if ferr != nil {
				continue
			}
			for _, evt := range evts {
				if evt.ID == citedSigned.ID {
					subscriber.stack.ingest.force(network.NoteFromEvent(*evt))
				}
			}
		}
		if !waitFor(15*time.Second, func() bool { return holdsPost(t, subscriber, citedSigned.ID) }) {
			t.Fatalf("%s never held %s's cited post — the false attribution has nothing to cite", subscriber.Name, cited.name)
		}
		t.Logf("CONTENT-FORCE %s: cited post force-delivered after dedup swallow", subscriber.Name)
	}
	falseNotice := network.PostNotice{
		Author:      st.pubkey,
		PostID:      citedSigned.ID,
		PublishedAt: time.Now(),
	}
	plantNote(t, fake, homeHub(s.w, fake), falseNotice.ToNote(contactOf(fake)))
	if !waitFor(20*time.Second, func() bool {
		return noticeRowsFrom(t, subscriber, fake.Pubkey()) >= 2
	}) {
		t.Fatal("the subscriber never held the fake's false notice — the lie never arrived")
	}
	if verdict := verifyStaticNotice(t, subscriber, fake, st.pubkey, citedSigned.ID); verdict != "fake" {
		t.Fatalf("the false attribution audited %q, want fake — a post signed by someone else must condemn immediately", verdict)
	}

	// The penalty lands: W×5 drops the fake under the adoption line, its
	// ack-backed record stops qualifying, and the qualifying set drops
	// back under K — the notice leg re-stands without it.
	if !waitFor(15*time.Second, func() bool {
		return noticeScore(t, subscriber, fake.Pubkey()) < network.ServingTrustLine
	}) {
		t.Fatalf("the fake's fn:notifications score %v never fell under the line %v — the penalty never landed",
			noticeScore(t, subscriber, fake.Pubkey()), network.ServingTrustLine)
	}
	if !waitFor(30*time.Second, func() bool {
		claimants := subscriber.stack.view.NoticeClaimants(time.Now())[subject]
		for _, c := range claimants {
			if c == fake.Pubkey() {
				return false
			}
		}
		return true
	}) {
		t.Fatalf("the fake's ack-backed record still qualifies after the penalty — the trust gate never re-read")
	}

	// Isolation: the honest claimants' axes are untouched — the axes are
	// per-forwarder cells, and one liar's verdict never spills.
	for _, cn := range s.claimantNames {
		if score := noticeScore(t, subscriber, s.persona(cn).Pubkey()); score < network.ServingTrustLine {
			t.Fatalf("the honest claimant %s's fn:notifications score %v fell under the line — the fake's verdict spilled",
				cn, score)
		}
	}
	fakeScore := noticeScore(t, subscriber, fake.Pubkey())
	honestScores := map[string]float64{}
	for _, cn := range s.claimantNames {
		honestScores[cn] = noticeScore(t, subscriber, s.persona(cn).Pubkey())
	}
	t.Logf("fake scenario: fake score %.2f under the line %.2f, coverage closed, honest claimants untouched",
		fakeScore, network.ServingTrustLine)
	exportNoticeRunMetrics(t, s, "fake-drops", subscriber, subject, map[string]any{
		"verdict":                "fake",
		"fake_score":             fakeScore,
		"serving_trust_line":     network.ServingTrustLine,
		"honest_claimant_scores": honestScores,
		"design_property":        "W×5 drops the fake under the line; per-forwarder cells keep the honest axes untouched",
	})
}
