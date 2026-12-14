package network

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeSubscriptionLedger is SubscriptionWantLedger's test stand-in: desired
// subscriptions and orphaned ledger rows are plain fields the test mutates
// between reconciles, and Record/Clear writes land in maps the assertions
// read back. Record times are kept too (ticket 05): UpdatedAt is the
// renegotiation window's anchor, so the stand-in returns what the SQL
// implementation does.
type fakeSubscriptionLedger struct {
	mu      sync.Mutex
	desired []SubscriptionWant
	orphans []SubscriptionWant
	handles map[string]string
	times   map[string]int64
	cleared []string
}

func newFakeSubscriptionLedger() *fakeSubscriptionLedger {
	return &fakeSubscriptionLedger{handles: map[string]string{}, times: map[string]int64{}}
}

func (f *fakeSubscriptionLedger) DesiredSubscriptionWants(context.Context) ([]SubscriptionWant, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]SubscriptionWant, 0, len(f.desired))
	for _, w := range f.desired {
		w := w
		w.Handle = f.handles[w.Scope]
		w.UpdatedAt = f.times[w.Scope]
		out = append(out, w)
	}
	return out, nil
}

func (f *fakeSubscriptionLedger) OrphanedSubscriptionWants(context.Context) ([]SubscriptionWant, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]SubscriptionWant(nil), f.orphans...), nil
}

func (f *fakeSubscriptionLedger) RecordSubscriptionWant(_ context.Context, scope, handle string, at int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.handles[scope] = handle
	f.times[scope] = at
	return nil
}

func (f *fakeSubscriptionLedger) ClearSubscriptionWant(_ context.Context, scope string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.handles, scope)
	f.cleared = append(f.cleared, scope)
	return nil
}

func (f *fakeSubscriptionLedger) recordedHandle(scope string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.handles[scope]
}

func newSubscriptionBackfill(t *testing.T, published *[]Note, ledger *fakeSubscriptionLedger) *Backfill {
	t.Helper()
	view := NewNetworkView()
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	store := NewNoteStore(8)
	q := NewDeliveryQueueFunc(func(n Note) error {
		*published = append(*published, n)
		return nil
	})
	b := NewBackfill(mgr, store, store, contact("self"), q)
	if ledger != nil {
		b.SetSubscriptionWants(ledger)
	}
	return b
}

// TestBackfill_SubscriptionWantPublishesOncePerScope covers the ticket's core
// lifecycle: a subscribed notice scope's want goes out exactly once — the
// first reconcile publishes and records the handle, later reconciles (the
// change hook firing again, the sweep tick running) see the recorded handle
// and emit nothing.
func TestBackfill_SubscriptionWantPublishesOncePerScope(t *testing.T) {
	var published []Note
	ledger := newFakeSubscriptionLedger()
	ledger.desired = []SubscriptionWant{{Scope: "person-notice:alice", Kind: NoticeScopePerson, Value: "alice"}}
	b := newSubscriptionBackfill(t, &published, ledger)

	b.RefreshSubscriptionWants()
	require.Len(t, published, 1, "the first reconcile publishes the want")

	want, ok := ParseWantList(published[0])
	require.True(t, ok, "published note parses as a want-list")
	assert.Equal(t, []int{KindPostNotice}, want.Kinds, "the want asks for post notices only")
	assert.Equal(t, []string{"alice"}, want.Authors, "person-notice scopes by author")
	assert.False(t, want.Retracted)
	handle := ledger.recordedHandle("person-notice:alice")
	require.NotEmpty(t, handle, "the published handle is recorded in the ledger")
	assert.Equal(t, handle, published[0].DTag, "the want's d-tag is the recorded handle")

	// Sweeps and repeat changes re-publish nothing: the ledger row is the
	// outstanding marker, and each re-publication would burn
	// EmissionBudgetDiscovery at every responder.
	b.sweep()
	b.RefreshSubscriptionWants()
	assert.Len(t, published, 1, "an outstanding want is never re-emitted")
}

// TestBackfill_SubscriptionWantRetractsOnUnsubscribe covers the supersede
// half of the lifecycle: a ledger row whose subscription is gone — the
// unsubscribe landed while the node was down — is answered with a Retracted
// edition at the recorded handle, and the row is cleared so nothing is
// re-published afterwards.
func TestBackfill_SubscriptionWantRetractsOnUnsubscribe(t *testing.T) {
	var published []Note
	ledger := newFakeSubscriptionLedger()
	ledger.desired = []SubscriptionWant{{Scope: "person-notice:alice", Kind: NoticeScopePerson, Value: "alice"}}
	b := newSubscriptionBackfill(t, &published, ledger)

	b.RefreshSubscriptionWants()
	require.Len(t, published, 1)
	handle := ledger.recordedHandle("person-notice:alice")
	require.NotEmpty(t, handle)

	// The subscription disappeared while the want stayed recorded.
	ledger.desired = nil
	ledger.orphans = []SubscriptionWant{{Scope: "person-notice:alice", Handle: handle}}
	b.RefreshSubscriptionWants()
	require.Len(t, published, 2, "the superseded edition is retracted")

	retraction, ok := ParseWantList(published[1])
	require.True(t, ok, "the retraction parses as a want-list")
	assert.True(t, retraction.Retracted, "the supersede edition is the Retracted kind")
	assert.Equal(t, handle, published[1].DTag, "the retraction reuses the recorded handle verbatim")
	assert.Contains(t, ledger.cleared, "person-notice:alice", "the ledger row is cleared after the retraction")

	ledger.orphans = nil
	b.RefreshSubscriptionWants()
	assert.Len(t, published, 2, "a cleared ledger row publishes nothing further")
}

// TestBackfill_SubscriptionWantShapes cover the two remaining scope shapes:
// an exact-tag notice want asks by topic tag, a thread want asks by the root
// the notices reference — the WantList.Match shapes that already exist.
func TestBackfill_SubscriptionWantShapes(t *testing.T) {
	var published []Note
	ledger := newFakeSubscriptionLedger()
	ledger.desired = []SubscriptionWant{
		{Scope: "exact-tag-notice:music", Kind: NoticeScopeTag, Value: "music"},
		{Scope: "thread:root-1", Kind: NoticeScopeThread, Value: "root-1"},
		{Scope: "thread-content:root-1", Kind: WatchScopeThread, Value: "root-1"},
	}
	b := newSubscriptionBackfill(t, &published, ledger)

	b.RefreshSubscriptionWants()
	require.Len(t, published, 3)

	byDTag := map[string]WantList{}
	for _, note := range published {
		want, ok := ParseWantList(note)
		require.True(t, ok)
		byDTag[note.DTag] = want
	}

	tagWant := byDTag[ledger.recordedHandle("exact-tag-notice:music")]
	require.NotNil(t, tagWant)
	assert.Equal(t, []int{KindPostNotice}, tagWant.Kinds)
	assert.Equal(t, []string{"music"}, tagWant.Tags, "exact-tag-notice scopes by tag")

	threadWant := byDTag[ledger.recordedHandle("thread:root-1")]
	require.NotNil(t, threadWant)
	assert.Equal(t, []int{KindPostNotice}, threadWant.Kinds)
	assert.Equal(t, []string{"root-1"}, threadWant.RefEvents, "thread scopes by the root the notices reference")

	contentWant := byDTag[ledger.recordedHandle("thread-content:root-1")]
	require.NotNil(t, contentWant)
	assert.Equal(t, []int{KindTextNote, KindComment}, contentWant.Kinds,
		"thread-content is an actual content watch, not a notice hint")
	assert.Equal(t, []string{"root-1"}, contentWant.RefEvents)
}

// TestBackfill_SubscriptionWantWithRecordedHandleStaysOutstanding pins the
// restart case: a ledger row that survived the process (the handle persisted)
// means the want is still standing on the relays — the first reconcile after
// restart must not mint a second edition for it.
func TestBackfill_SubscriptionWantWithRecordedHandleStaysOutstanding(t *testing.T) {
	var published []Note
	ledger := newFakeSubscriptionLedger()
	ledger.desired = []SubscriptionWant{{Scope: "person-notice:alice", Kind: NoticeScopePerson, Value: "alice"}}
	ledger.handles["person-notice:alice"] = "pre-restart-handle"
	b := newSubscriptionBackfill(t, &published, ledger)

	b.sweep()
	assert.Empty(t, published, "a want recorded before the restart is not re-published")
}

// TestBackfill_SubscriptionWantsNilLedgerIsNoop: without the seam wired (the
// default, and every network-less test build) the leg is skipped entirely.
func TestBackfill_SubscriptionWantsNilLedgerIsNoop(t *testing.T) {
	var published []Note
	b := newSubscriptionBackfill(t, &published, nil)

	b.RefreshSubscriptionWants()
	b.sweep()
	assert.Empty(t, published)
}

// ─── renegotiation (post-notice forwarding ticket 05) ─────────────────────────

// ackFor builds an ack note/payload pair the handler accepts.
func ackFor(from, subjectType, subjectID string) (Note, SubscriptionAck) {
	return Note{Kind: KindSubscriptionAck, Author: contact(from)},
		SubscriptionAck{From: from, SubjectType: subjectType, SubjectID: subjectID, Subscriber: "self"}
}

func TestBackfill_RecordSubscriptionAckDeduplicatesAndRejectsStaleEditions(t *testing.T) {
	var published []Note
	b := newSubscriptionBackfill(t, &published, newFakeSubscriptionLedger())
	base := time.Now()
	sinkCalls := 0
	b.SetNoticeAckSink(func(NoticeSubject, string, time.Time) { sinkCalls++ })

	note, ack := ackFor("fwd-a", ClaimSubjectAuthor, "alice")
	note.ID = "ack-edition-1"
	note.Timestamp = base
	b.RecordSubscriptionAck(note, ack)
	b.RecordSubscriptionAck(note, ack)
	assert.Equal(t, 1, sinkCalls, "the broker/subscriber duplicate is recorded once")

	fresh := note
	fresh.ID = "ack-edition-2"
	fresh.Timestamp = base.Add(time.Second)
	b.RecordSubscriptionAck(fresh, ack)
	assert.Equal(t, 2, sinkCalls)

	stale := note
	stale.ID = "ack-edition-3"
	stale.Timestamp = base.Add(-time.Second)
	b.RecordSubscriptionAck(stale, ack)
	assert.Equal(t, 2, sinkCalls, "a late older edition is not new evidence")
	b.mu.Lock()
	got := b.noticeAcks[ClaimDTag(ClaimSubjectAuthor, "alice")]["fwd-a"]
	b.mu.Unlock()
	assert.Equal(t, fresh.Timestamp, got, "a stale edition cannot move freshness backwards")
}

// TestBackfill_RenegotiationOncePerWindow pins the renegotiation loop's
// budget: a subject whose designated set fell short rotates its want at a
// fresh handle exactly once per RenegotiationWindow — the ledger's
// updated_at is the clock, so neither sweep ticks nor repeated change-hook
// fires can tighten it.
func TestBackfill_RenegotiationOncePerWindow(t *testing.T) {
	var published []Note
	ledger := newFakeSubscriptionLedger()
	ledger.desired = []SubscriptionWant{{Scope: "person-notice:alice", Kind: NoticeScopePerson, Value: "alice"}}
	b := newSubscriptionBackfill(t, &published, ledger)
	base := time.Now()
	clock := base
	b.now = func() time.Time { return clock }

	b.RefreshSubscriptionWants()
	require.Len(t, published, 1, "the first reconcile publishes the want")
	firstHandle := ledger.recordedHandle("person-notice:alice")
	require.NotEmpty(t, firstHandle)

	// One ack of two: the designated set is short, but the window has not
	// aged — the floor holds, nothing is emitted.
	note, ack := ackFor("fwd-a", ClaimSubjectAuthor, "alice")
	b.RecordSubscriptionAck(note, ack)
	clock = base.Add(RenegotiationWindow - time.Minute)
	b.RefreshSubscriptionWants()
	assert.Len(t, published, 1, "inside the window even a short set holds still")

	// Past the window: one retraction at the recorded handle, one fresh
	// want, the rotation recorded.
	clock = base.Add(RenegotiationWindow + time.Minute)
	b.RefreshSubscriptionWants()
	require.Len(t, published, 3, "retraction and fresh want, nothing else")
	retraction, ok := ParseWantList(published[1])
	require.True(t, ok)
	assert.True(t, retraction.Retracted)
	assert.Equal(t, firstHandle, retraction.Handle, "the superseded handle is retracted first")
	fresh, ok := ParseWantList(published[2])
	require.True(t, ok)
	assert.False(t, fresh.Retracted)
	assert.NotEqual(t, firstHandle, fresh.Handle)
	assert.Equal(t, fresh.Handle, ledger.recordedHandle("person-notice:alice"))

	// The same clock again: the rotation's own record is the new anchor,
	// so the next window is a full window away.
	b.RefreshSubscriptionWants()
	assert.Len(t, published, 3, "once per subject per window, never per sweep tick")
}

// TestBackfill_SteadyStateNeverRotates pins the steady-state half: a
// subject whose designated set is full keeps its want standing through
// every sweep, however far the clock runs.
func TestBackfill_SteadyStateNeverRotates(t *testing.T) {
	var published []Note
	ledger := newFakeSubscriptionLedger()
	ledger.desired = []SubscriptionWant{{Scope: "person-notice:alice", Kind: NoticeScopePerson, Value: "alice"}}
	b := newSubscriptionBackfill(t, &published, ledger)
	base := time.Now()
	clock := base
	b.now = func() time.Time { return clock }

	b.RefreshSubscriptionWants()
	require.Len(t, published, 1)
	// Both claimants stay alive — presence keeps flowing — which is the
	// whole reason the designated set never goes stale in steady state:
	// the acks borrow that liveness instead of re-acking on a timer.
	alive := map[string]bool{"fwd-a": true, "fwd-b": true}
	b.SetNoticePresenceReader(func(pubkey string) (time.Time, bool) {
		if alive[pubkey] {
			return clock.Add(-time.Minute), true
		}
		return time.Time{}, false
	})
	for _, claimant := range []string{"fwd-a", "fwd-b"} {
		note, ack := ackFor(claimant, ClaimSubjectAuthor, "alice")
		b.RecordSubscriptionAck(note, ack)
	}
	clock = base.Add(RenegotiationWindow + time.Hour)
	b.RefreshSubscriptionWants()
	assert.Len(t, published, 1, "two alive claimants: the want is standing, nothing rotates")
}

// TestBackfill_AckFreshnessBorrowsPresence pins the borrowed freshness
// rule: an ack's credibility rides the claimant's presence — alive means
// fresh however old the ack, quiet means stale however recent the ack.
func TestBackfill_AckFreshnessBorrowsPresence(t *testing.T) {
	var published []Note
	ledger := newFakeSubscriptionLedger()
	ledger.desired = []SubscriptionWant{{Scope: "person-notice:alice", Kind: NoticeScopePerson, Value: "alice"}}
	b := newSubscriptionBackfill(t, &published, ledger)
	base := time.Now()
	clock := base
	b.now = func() time.Time { return clock }

	presence := map[string]time.Time{}
	b.SetNoticePresenceReader(func(pubkey string) (time.Time, bool) {
		at, ok := presence[pubkey]
		return at, ok
	})
	subject := NoticeSubject{Type: ClaimSubjectAuthor, ID: "alice"}

	// An ack with no presence at all stands on its own receipt for one
	// window.
	note, ack := ackFor("fwd-a", ClaimSubjectAuthor, "alice")
	b.RecordSubscriptionAck(note, ack)
	clock = base.Add(PresenceFreshnessWindow - time.Minute)
	assert.Len(t, b.freshNoticeClaimants(subject, clock), 1, "recent ack, no presence: fresh on its own")
	clock = base.Add(PresenceFreshnessWindow + time.Minute)
	assert.Empty(t, b.freshNoticeClaimants(subject, clock), "aged ack, no presence: stale")

	// Presence flowing keeps the ack fresh far beyond its own receipt —
	// the family's borrowed-freshness rule, which is what keeps steady
	// state silent. The presence edition the reader returns is the one
	// that just arrived, so the freshness anchor is presence, not the ack.
	clock = base.Add(PresenceFreshnessWindow + time.Hour)
	presence["fwd-a"] = clock.Add(-time.Minute)
	assert.Len(t, b.freshNoticeClaimants(subject, clock), 1,
		"presence kept flowing: the ack rides it, no re-ack needed")
	// The claimant goes quiet: the last presence edition ages out with the
	// ack riding it.
	presence["fwd-a"] = clock.Add(-PresenceFreshnessWindow - time.Minute)
	assert.Empty(t, b.freshNoticeClaimants(subject, clock), "presence stale: the ack is stale with it")
}

// TestBackfill_AckIngestGate pins the ack's ingest seam: only the
// addressed subscriber's handler records evidence, the sender's
// coordination tier bounds the flood, and a trusted sender is uncapped.
func TestBackfill_AckIngestGate(t *testing.T) {
	var published []Note
	ledger := newFakeSubscriptionLedger()
	ledger.desired = []SubscriptionWant{{Scope: "person-notice:alice", Kind: NoticeScopePerson, Value: "alice"}}
	b := newSubscriptionBackfill(t, &published, ledger)
	clock := time.Now()
	b.now = func() time.Time { return clock }
	subject := NoticeSubject{Type: ClaimSubjectAuthor, ID: "alice"}

	// Not addressed to us: no evidence, no budget spent.
	note, ack := ackFor("fwd-a", ClaimSubjectAuthor, "alice")
	ack.Subscriber = "someone-else"
	b.RecordSubscriptionAck(note, ack)
	assert.Empty(t, b.freshNoticeClaimants(subject, clock))

	// An unknown sender's acks meter at EmissionBudgetCoordinationSignal
	// per EmissionWindow — the fourth in the window is declined.
	ack.Subscriber = "self"
	for range EmissionBudgetCoordinationSignal {
		b.RecordSubscriptionAck(note, ack)
	}
	assert.Len(t, b.freshNoticeClaimants(subject, clock), 1,
		"repeated acks are one evidence entry per claimant")
	// A second stranger's budget is its own (the gate keys by sender).
	note2, ack2 := ackFor("fwd-stranger", ClaimSubjectAuthor, "alice")
	b.RecordSubscriptionAck(note2, ack2)
	assert.Len(t, b.freshNoticeClaimants(subject, clock), 2,
		"per-sender budgets: the second stranger's first ack is its own")
	clock = clock.Add(time.Hour)
	note3, ack3 := ackFor("fwd-stranger", ClaimSubjectAuthor, "alice")
	b.RecordSubscriptionAck(note3, ack3)
	assert.Len(t, b.freshNoticeClaimants(subject, clock), 1,
		"the window rolled: the stranger is metered, not banned")

	// A trusted sender is uncapped: the family's own arithmetic ("a
	// popular forwarder is trusted by the peers it serves"). Fifty acks
	// still collapse into the one evidence entry the claimant owns.
	b.SetNoticeAckTrust(func(pubkey string) Verdict { return VerdictTrusted })
	for range 50 {
		b.RecordSubscriptionAck(note3, ack3)
	}
	assert.Len(t, b.freshNoticeClaimants(subject, clock), 1,
		"trust lifts the cap, never multiplies the evidence")
}
