package network

import (
	"sync"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// noticeSource builds a claim source over a fixed subject set — the
// stand-in for the composition root's follows+interests read.
func noticeSource(subjects ...NoticeSubject) func() ([]NoticeSubject, error) {
	return func() ([]NoticeSubject, error) {
		out := make([]NoticeSubject, 0, len(subjects))
		out = append(out, subjects...)
		return out, nil
	}
}

// newNoticeForwarder builds a forwarder over a recording publisher and a
// claimable set, with claims refreshed so the snapshot is live.
func newNoticeForwarder(t *testing.T, published *[]Note, subjects ...NoticeSubject) *NoticeForwarder {
	t.Helper()
	// The emission goroutines (one per want) publish concurrently; the
	// append needs the mutex or two racing writers lose notes and the
	// count assertions flake.
	var mu sync.Mutex
	q := NewDeliveryQueueFunc(func(n Note) error {
		mu.Lock()
		*published = append(*published, n)
		mu.Unlock()
		return nil
	})
	f := NewNoticeForwarder(contact("fwd"), q)
	f.SetClaimSource(noticeSource(subjects...))
	f.RefreshClaims()
	return f
}

// publishedKinds returns the kinds published so far.
func publishedKinds(published []Note) []int {
	out := make([]int, 0, len(published))
	for _, n := range published {
		out = append(out, n.Kind)
	}
	return out
}

func TestNoticeForwarder_WantObservationClaimsAndAcks(t *testing.T) {
	var published []Note
	f := newNoticeForwarder(t, &published,
		NoticeSubject{Type: ClaimSubjectAuthor, ID: "pk-alice"},
		NoticeSubject{Type: ClaimSubjectThread, ID: "root-1"},
	)

	// The two-node flow's forwarder half: a peer's notice want for a
	// subject this node can serve is answered with the public claim and
	// the addressed ack, once.
	f.ObserveNoticeWant(WantList{From: "pk-bob", Handle: "h1",
		Kinds: []int{KindPostNotice}, Authors: []string{"pk-alice"}})
	require.Eventually(t, func() bool {
		return len(published) >= 2
	}, 2*time.Second, 5*time.Millisecond, "want observed: claim and ack both emitted")
	claimNote, claimFound := wantFinder(published, KindForwarderClaim)
	require.True(t, claimFound)
	claim, ok := ParseForwarderClaim(claimNote)
	require.True(t, ok)
	assert.Equal(t, ClaimSubjectAuthor, claim.SubjectType)
	assert.Equal(t, "pk-alice", claim.SubjectID)
	assert.Equal(t, "fwd", claim.From, "From is the signed forwarder")
	assert.Equal(t, ClaimDTag(ClaimSubjectAuthor, "pk-alice"), claimNote.DTag)
	ackNote, ackFound := wantFinder(published, KindSubscriptionAck)
	require.True(t, ackFound)
	ack, ok := ParseSubscriptionAck(ackNote)
	require.True(t, ok)
	assert.Equal(t, "pk-bob", ack.Subscriber, "the ack addresses the want's sender")
	assert.Equal(t, ClaimSubjectAuthor, ack.SubjectType)
	assert.Equal(t, "pk-alice", ack.SubjectID)
	assert.Equal(t, "fwd", ack.From)

	// A retransmitted edition of the same want (new note, same handle)
	// re-acks nothing — the ack tier is one assertion per want handle.
	before := len(published)
	f.ObserveNoticeWant(WantList{From: "pk-bob", Handle: "h1",
		Kinds: []int{KindPostNotice}, Authors: []string{"pk-alice"}})
	require.Eventually(t, func() bool {
		return len(published) == before
	}, 200*time.Millisecond, 5*time.Millisecond, "same-handle want re-acks nothing")

	// A renegotiated want — fresh handle, the subscriber's own rotation —
	// draws exactly one new ack and no second claim: the relationship is
	// unchanged, only the want edition is.
	f.ObserveNoticeWant(WantList{From: "pk-bob", Handle: "h2",
		Kinds: []int{KindPostNotice}, Authors: []string{"pk-alice"}})
	require.Eventually(t, func() bool {
		return len(published) == before+1
	}, 2*time.Second, 5*time.Millisecond, "fresh handle re-acks exactly once")
	assert.Equal(t, KindSubscriptionAck, published[before].Kind)
	assert.Contains(t, publishedKinds(published), KindForwarderClaim)
	assert.Len(t, published, before+1, "and nothing else: no second claim edition")
}

func TestNoticeForwarder_WantRejectionsAreQuiet(t *testing.T) {
	var published []Note
	f := newNoticeForwarder(t, &published, NoticeSubject{Type: ClaimSubjectAuthor, ID: "pk-alice"})

	// A subject this node cannot serve: the lie the covered-set gate
	// would otherwise have to catch on the reader's side never reaches
	// the wire.
	f.ObserveNoticeWant(WantList{From: "pk-bob", Handle: "h1",
		Kinds: []int{KindPostNotice}, Authors: []string{"pk-stranger"}})
	// A want naming two subjects: one ask cannot mint two claims.
	f.ObserveNoticeWant(WantList{From: "pk-bob", Handle: "h2",
		Kinds: []int{KindPostNotice}, Authors: []string{"pk-alice", "pk-carol"}})
	// A content want is not a notice want.
	f.ObserveNoticeWant(WantList{From: "pk-bob", Handle: "h3", Kinds: []int{KindTextNote}})
	// Our own want echoing back.
	f.ObserveNoticeWant(WantList{From: "fwd", Handle: "h4",
		Kinds: []int{KindPostNotice}, Authors: []string{"pk-alice"}})
	// A retraction names no subject.
	f.ObserveNoticeWant(WantList{From: "pk-bob", Handle: "h5", Retracted: true})

	require.Eventually(t, func() bool {
		return len(published) == 0
	}, 200*time.Millisecond, 5*time.Millisecond, "none of these is a servable ask")
}

func TestNoticeForwarder_PostEmitsNoticeWithSubjectCoordinates(t *testing.T) {
	shrinkDeliveryPace(t)
	var published []Note
	f := newNoticeForwarder(t, &published,
		NoticeSubject{Type: ClaimSubjectAuthor, ID: "pk-alice"},
		NoticeSubject{Type: ClaimSubjectTag, ID: "mycology"},
		NoticeSubject{Type: ClaimSubjectThread, ID: "root-1"},
	)
	at := time.Now().Add(-time.Minute).Truncate(time.Second)

	// Claims are demand-driven (ticket 12): the emission gate is the live
	// claim set, so the three subjects need their wants observed before
	// any post emits. One want per shape — author, tag, thread.
	for _, want := range []WantList{
		{From: "pk-bob", Handle: "h1", Kinds: []int{KindPostNotice}, Authors: []string{"pk-alice"}},
		{From: "pk-bob", Handle: "h2", Kinds: []int{KindPostNotice}, Tags: []string{"mycology"}},
		{From: "pk-bob", Handle: "h3", Kinds: []int{KindPostNotice}, RefEvents: []string{"root-1"}},
	} {
		f.ObserveNoticeWant(want)
	}
	require.Eventually(t, func() bool { return len(published) >= 6 }, 10*time.Second, 5*time.Millisecond,
		"three wants: one claim and one ack each")

	// A claimed author's post announces itself: d-tag = author (the
	// replaceable-latest coordinate), the post's own tags projected as
	// t-tags so a tag-subscription want matches the notice without
	// fetching it.
	f.OnPost(Note{ID: "post-1", Kind: KindTextNote, Timestamp: at,
		Author: contact("pk-alice"), Tags: []string{"mycology"}})
	require.Eventually(t, func() bool {
		_, found := wantFinder(published, KindPostNotice)
		return found
	}, 2*time.Second, 5*time.Millisecond, "the claimed author's post emitted a notice")
	noticeNote, noticeFound := wantFinder(published, KindPostNotice)
	require.True(t, noticeFound)
	notice, ok := ParsePostNotice(noticeNote)
	require.True(t, ok)
	assert.Equal(t, "pk-alice", notice.Author)
	assert.Equal(t, "post-1", notice.PostID)
	assert.Equal(t, KindTextNote, notice.NoteKind)
	assert.Equal(t, []string{"mycology"}, notice.Tags)
	assert.Equal(t, at, notice.PublishedAt)
	assert.Equal(t, "pk-alice", noticeNote.DTag)
	assert.Empty(t, notice.RootID, "a top-level post's notice names no thread")

	// A reply inside a claimed thread — from an author nothing claims —
	// announces with the thread root, and a thread-subscription want
	// matches the notice through the reference the ToNote projection
	// carries. This is the ticket's open question, answered: the root is
	// what makes RefEvents=[rootId] wants match.
	f.OnPost(Note{ID: "reply-1", Kind: KindComment,
		Author:    contact("pk-stranger"),
		ExtraTags: replyTags("root-1", "parent-1")})
	require.Eventually(t, func() bool {
		_, found := findNoticeByRoot(t, published, "root-1")
		return found
	}, 2*time.Second, 5*time.Millisecond, "the claimed thread's reply emitted a notice")
	threadNote, threadFound := findNoticeByRoot(t, published, "root-1")
	require.True(t, threadFound)
	threadNotice, threadOK := ParsePostNotice(threadNote)
	require.True(t, threadOK)
	assert.Equal(t, "root-1", threadNotice.RootID)

	threadWant := WantList{Kinds: []int{KindPostNotice}, RefEvents: []string{"root-1"}}
	assert.True(t, threadWant.Match(threadNote))
	assert.True(t, threadWant.Match(threadNote),
		"the thread want matches the notice note through its root reference")

	// A claimed tag's post by an unclaimed author announces too — the tag
	// claim is what made the forwarder able to see it.
	f.OnPost(Note{ID: "post-2", Kind: KindTextNote, Author: contact("pk-other"),
		Tags: []string{"mycology"}})
	var tagNote Note
	require.Eventually(t, func() bool {
		var found bool
		tagNote, found = findNoticeByPostID(published, "post-2")
		return found
	}, 2*time.Second, 5*time.Millisecond, "the claimed tag's post emitted a notice")
	tagNotice, ok := ParsePostNotice(tagNote)
	require.True(t, ok)
	assert.Equal(t, "pk-other", tagNotice.Author)
	tagWant := WantList{Kinds: []int{KindPostNotice}, Tags: []string{"mycology"}}
	assert.True(t, tagWant.Match(tagNote),
		"the tag want matches the notice note through its t-tag projection")

	// Nothing claimed: no notice, no emission.
	before := len(published)
	f.OnPost(Note{ID: "post-3", Kind: KindTextNote, Author: contact("pk-nobody"), Tags: []string{"unrelated"}})
	f.OnPost(Note{ID: "post-4", Kind: KindTextNote, Author: contact("fwd")}) // own post
	require.Eventually(t, func() bool { return len(published) == before }, 200*time.Millisecond, 5*time.Millisecond,
		"unclaimed subjects and our own posts emit nothing")
}

func TestNoticeForwarder_NoticeTagsClampToBudget(t *testing.T) {
	var published []Note
	f := newNoticeForwarder(t, &published, NoticeSubject{Type: ClaimSubjectAuthor, ID: "pk-alice"})
	f.ObserveNoticeWant(WantList{From: "pk-bob", Handle: "h1",
		Kinds: []int{KindPostNotice}, Authors: []string{"pk-alice"}})
	require.Eventually(t, func() bool { return len(published) >= 2 }, 2*time.Second, 5*time.Millisecond,
		"the want drew the claim and the ack")
	tags := make([]string, 0, BudgetNoticeTags+4)
	for i := range BudgetNoticeTags + 4 {
		tags = append(tags, "tag"+string(rune('a'+i)))
	}
	f.OnPost(Note{ID: "post-1", Kind: KindTextNote, Author: contact("pk-alice"), Tags: tags})
	var noticeNote Note
	var noticeFound bool
	require.Eventually(t, func() bool {
		noticeNote, noticeFound = findNoticeByPostID(published, "post-1")
		return noticeFound
	}, 2*time.Second, 5*time.Millisecond)
	notice, ok := ParsePostNotice(noticeNote)
	require.True(t, ok)
	assert.Len(t, notice.Tags, BudgetNoticeTags, "the honest prefix is the whole notice's tag budget")
}

// replyTags builds the e/E tag pair a kind-1111 reply carries (NIP-22: E
// names the root, e the parent) for the thread-root derivation tests.
func replyTags(root, parent string) nostr.Tags {
	return nostr.Tags{{"E", root}, {"e", parent}}
}

func TestNoticeForwarder_ThreadRootDerivation(t *testing.T) {
	// A note that already carries a ReplyTo answers from it.
	withRef := Note{Kind: KindTextNote, ReplyTo: &NoteRef{ID: "parent-1", Root: "root-1"}}
	assert.Equal(t, "root-1", noticeThreadRoot(withRef))
	// A reply whose root is unknown answers with no root — no guessing.
	noRoot := Note{Kind: KindTextNote, ReplyTo: &NoteRef{ID: "parent-1"}}
	assert.Equal(t, "", noticeThreadRoot(noRoot))
	// A wire-observed kind-1111 comment derives from its E tag.
	comment := Note{Kind: KindComment, ExtraTags: replyTags("root-1", "parent-1")}
	assert.Equal(t, "root-1", noticeThreadRoot(comment))
	// A kind-1 reply derives from the NIP-10 root marker.
	marked := Note{Kind: KindTextNote, ExtraTags: nostr.Tags{
		{"e", "root-1", "", "root"}, {"e", "parent-1", "", "reply"}}}
	assert.Equal(t, "root-1", noticeThreadRoot(marked))
	// A lone unmarked e tag is both parent and root (NIP-10 legacy).
	lone := Note{Kind: KindTextNote, ExtraTags: nostr.Tags{{"e", "root-1"}}}
	assert.Equal(t, "root-1", noticeThreadRoot(lone))
	// Several unmarked tags are not guessed at.
	ambiguous := Note{Kind: KindTextNote, ExtraTags: nostr.Tags{{"e", "a"}, {"e", "b"}}}
	assert.Equal(t, "", noticeThreadRoot(ambiguous))
	// A top-level post has no root.
	topLevel := Note{Kind: KindTextNote}
	assert.Equal(t, "", noticeThreadRoot(topLevel))
}

func TestNoticeForwarder_RefreshClaimsRetractsEndedCapability(t *testing.T) {
	var published []Note
	source := noticeSource(NoticeSubject{Type: ClaimSubjectAuthor, ID: "pk-alice"})
	q := NewDeliveryQueueFunc(func(n Note) error {
		published = append(published, n)
		return nil
	})
	f := NewNoticeForwarder(contact("fwd"), q)
	f.SetClaimSource(source)
	f.RefreshClaims()
	f.ObserveNoticeWant(WantList{From: "pk-bob", Handle: "h1",
		Kinds: []int{KindPostNotice}, Authors: []string{"pk-alice"}})
	require.Eventually(t, func() bool { return len(published) >= 2 }, 2*time.Second, 5*time.Millisecond)

	// The capability ends (an unfollow): the next reconcile publishes the
	// Retracted edition at the same d-tag — the supersede mechanism — and
	// drops the subject from every downstream surface.
	f.SetClaimSource(noticeSource())
	claimsChanged := 0
	f.SetOnClaimsChanged(func() { claimsChanged++ })
	f.RefreshClaims()

	require.Eventually(t, func() bool { return len(published) >= 3 }, 2*time.Second, 5*time.Millisecond)
	assert.Equal(t, KindForwarderClaim, published[2].Kind)
	assert.Equal(t, ClaimDTag(ClaimSubjectAuthor, "pk-alice"), published[2].DTag,
		"the retraction supersedes the live claim at its own d-tag")
	got, ok := ParseForwarderClaim(published[2])
	require.True(t, ok)
	assert.True(t, got.Retracted)
	assert.Equal(t, []string{NoMatchToken}, f.ClaimedAuthors(), "the empty claim set matches nothing")
	assert.Equal(t, 1, claimsChanged, "the retraction fired the claims-changed hook once")

	// A source error keeps the previous snapshot — a transient read
	// failure must not trade live claims for silence.
	f.SetClaimSource(func() ([]NoticeSubject, error) {
		return nil, errTestSource
	})
	before := len(published)
	f.RefreshClaims()
	assert.Equal(t, []string{NoMatchToken}, f.ClaimedAuthors(),
		"the error path left the reconciled (empty) snapshot standing")
	require.Eventually(t, func() bool { return len(published) == before }, 200*time.Millisecond, 5*time.Millisecond,
		"the failed reconcile emitted nothing new")
}

var errTestSource = assert.AnError

// wantFinder picks the first note of the given kind from a published list.
func wantFinder(published []Note, kind int) (Note, bool) {
	for _, n := range published {
		if n.Kind == kind {
			return n, true
		}
	}
	return Note{}, false
}

// findNoticeByRoot picks the first post notice whose RootID is root.
func findNoticeByRoot(t *testing.T, published []Note, root string) (Note, bool) {
	t.Helper()
	for _, n := range published {
		if n.Kind != KindPostNotice {
			continue
		}
		if p, ok := ParsePostNotice(n); ok && p.RootID == root {
			return n, true
		}
	}
	return Note{}, false
}

// findNoticeByPostID picks the first post notice announcing postID.
func findNoticeByPostID(published []Note, postID string) (Note, bool) {
	for _, n := range published {
		if n.Kind != KindPostNotice {
			continue
		}
		if p, ok := ParsePostNotice(n); ok && p.PostID == postID {
			return n, true
		}
	}
	return Note{}, false
}

// noteCollector is a mutex-guarded recording publisher: the flow test's
// emissions arrive from more than one goroutine (two wants ingested
// back-to-back), so bare slice appends would race.
type noteCollector struct {
	mu    sync.Mutex
	notes []Note
}

func (c *noteCollector) publish(n Note) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.notes = append(c.notes, n)
	return nil
}

func (c *noteCollector) all() []Note {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]Note(nil), c.notes...)
}

func (c *noteCollector) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.notes)
}

// TestNoticeNegotiation_TwoNodeFlow runs the ticket's acceptance chain
// over two full subscriber/forwarder stacks in one process: the
// subscriber publishes its want (the ticket-03 ledger path), the want
// crosses to the forwarder through the Subscriber's ordinary want case
// (no REQ of its own), the forwarder claims and acks, the ack crosses
// back and becomes coverage evidence, the subscriber renegotiates when
// its designated set falls short, and a post on a claimed subject (and a
// claimed thread's reply) emits the notice whose coordinates match the
// subscriber's wants.
// shrinkDeliveryPace takes the delivery queue's emission meter out of
// the equation for one test: the meter's production values pace a real
// node's bursts against real relays, and a unit test's published-count
// assertions measure the forwarder's behavior, not the meter.
func shrinkDeliveryPace(t *testing.T) {
	t.Helper()
	ps, burst := BudgetDeliveryPublishPerSecond, BudgetDeliveryPublishBurst
	retry, tick := BudgetDeliveryPublishPacedRetry, BudgetDeliveryQueueTick
	BudgetDeliveryPublishPerSecond, BudgetDeliveryPublishBurst = 100000, 100000
	BudgetDeliveryPublishPacedRetry, BudgetDeliveryQueueTick = time.Millisecond, 5*time.Millisecond
	t.Cleanup(func() {
		BudgetDeliveryPublishPerSecond, BudgetDeliveryPublishBurst = ps, burst
		BudgetDeliveryPublishPacedRetry, BudgetDeliveryQueueTick = retry, tick
	})
}

func TestNoticeNegotiation_TwoNodeFlow(t *testing.T) {
	shrinkDeliveryPace(t)

	// Bob: the subscriber. His notice-subscription ledger is the only
	// state the want projection needs.
	bobPublished := &noteCollector{}
	ledger := newFakeSubscriptionLedger()
	ledger.desired = []SubscriptionWant{
		{Scope: "person-notice:alice", Kind: NoticeScopePerson, Value: "alice"},
		{Scope: "thread:root-1", Kind: NoticeScopeThread, Value: "root-1"},
	}
	bobView := NewNetworkView()
	bobMgr := NewConnectionManager(NewRendezvous(bobView, "bob", nil), bobView)
	bobQueue := NewDeliveryQueueFunc(bobPublished.publish)
	bobStore := NewNoteStore(8)
	bob := NewBackfill(bobMgr, bobStore, bobStore, contact("bob"), bobQueue)
	bob.SetSubscriptionWants(ledger)
	clock := time.Now()
	bob.now = func() time.Time { return clock }
	bobSub := NewSubscriber(bobMgr)
	bobSub.SetSubscriptionAckHandler(bob)

	// The forwarder: claimable set is alice and the thread, the subscriber
	// seam routes wants into it.
	fwdPublished := &noteCollector{}
	fwdQueue := NewDeliveryQueueFunc(fwdPublished.publish)
	fwd := NewNoticeForwarder(contact("fwd"), fwdQueue)
	fwd.SetClaimSource(noticeSource(
		NoticeSubject{Type: ClaimSubjectAuthor, ID: "alice"},
		NoticeSubject{Type: ClaimSubjectThread, ID: "root-1"},
	))
	fwd.RefreshClaims()
	fwdView := NewNetworkView()
	fwdMgr := NewConnectionManager(NewRendezvous(fwdView, "fwd", nil), fwdView)
	fwdSub := NewSubscriber(fwdMgr)
	fwdSub.SetNoticeWantObserver(fwd)

	// 1. Subscribe: the want projection publishes once per scope.
	bob.RefreshSubscriptionWants()
	require.Len(t, bobPublished.all(), 2, "one want per subscribed scope")
	personWant, ok := ParseWantList(bobPublished.all()[0])
	require.True(t, ok)
	assert.Equal(t, []string{"alice"}, personWant.Authors)

	// 2. Discovery through the existing want path: the forwarder's
	// Subscriber ingests the wire want and the matcher answers.
	bobNotes := bobPublished.all()
	fwdSub.ingest(bobNotes[0])
	fwdSub.ingest(bobNotes[1])
	require.Eventually(t, func() bool { return fwdPublished.count() >= 4 }, 2*time.Second, 5*time.Millisecond,
		"both wants answered: two claims, two acks")
	_, claimOK := wantFinder(fwdPublished.all(), KindForwarderClaim)
	require.True(t, claimOK)
	ack, ackOK := wantFinder(fwdPublished.all(), KindSubscriptionAck)
	require.True(t, ackOK)
	ackParsed, ok := ParseSubscriptionAck(ack)
	require.True(t, ok)
	assert.Equal(t, "bob", ackParsed.Subscriber)

	// 3. The ack crosses back and becomes coverage evidence.
	bobSub.ingest(ack)
	fresh := bob.freshNoticeClaimants(
		NoticeSubject{Type: ackParsed.SubjectType, ID: ackParsed.SubjectID}, clock)
	require.Len(t, fresh, 1, "the acked claimant is in the designated set")

	// 4. A short designated set past the window renegotiates: the
	// superseded handle retracts, a fresh handle publishes.
	oldHandle := ledger.recordedHandle("person-notice:alice")
	clock = clock.Add(RenegotiationWindow + time.Minute)
	bob.RefreshSubscriptionWants()
	require.Eventually(t, func() bool { return bobPublished.count() >= 6 }, 2*time.Second, 5*time.Millisecond,
		"the rotation published a retraction and a fresh want per short subject")
	// Both subscribed subjects renegotiate here — the person subject holds
	// one ack of two, the thread subject none — which is exactly the
	// budgeted behavior: one rotation each, not one per sweep tick.
	var personRetract, personFresh Note
	retracts, freshWants := 0, 0
	for _, n := range bobPublished.all()[2:] {
		w, ok := ParseWantList(n)
		if !ok {
			continue
		}
		if w.Retracted {
			if n.DTag == oldHandle {
				personRetract = n
			}
			retracts++
		} else {
			if len(w.Authors) == 1 && w.Authors[0] == "alice" {
				personFresh = n
			}
			freshWants++
		}
	}
	require.Equal(t, 2, retracts, "each short subject retracted its superseded handle")
	require.Equal(t, 2, freshWants, "each short subject republished at a fresh handle")
	require.NotEmpty(t, personRetract.DTag)
	assert.Equal(t, oldHandle, personRetract.DTag, "the retraction supersedes the recorded handle")
	assert.NotEqual(t, oldHandle, personFresh.DTag, "the fresh want carries a fresh handle")
	assert.Equal(t, personFresh.DTag, ledger.recordedHandle("person-notice:alice"),
		"the rotation is recorded in the ledger")

	// 5. Once per window: the same clock re-read reconciles nothing.
	before := bobPublished.count()
	bob.RefreshSubscriptionWants()
	assert.Equal(t, before, bobPublished.count(), "the rotated edition is outstanding, not re-emitted")

	// 6. The fresh want crosses to the forwarder: a fresh handle draws a
	// fresh ack, no second claim.
	fwdSub.ingest(personFresh)
	require.Eventually(t, func() bool {
		count := 0
		for _, n := range fwdPublished.all() {
			if n.Kind == KindSubscriptionAck {
				count++
			}
		}
		return count >= 3
	}, 2*time.Second, 5*time.Millisecond, "the rotated want re-acked")

	// 7. The forwarder's post leg: alice posts, the notice announces it;
	// a reply in the claimed thread announces with the root, and the
	// subscriber's thread want matches it through that reference.
	fwd.OnPost(Note{ID: "post-9", Kind: KindTextNote, Author: contact("alice"),
		Tags: []string{"golang"}, Timestamp: clock})
	require.Eventually(t, func() bool {
		_, ok := wantFinder(fwdPublished.all(), KindPostNotice)
		return ok
	}, 2*time.Second, 5*time.Millisecond, "the claimed author's post emitted a notice")
	noticeNote, _ := wantFinder(fwdPublished.all(), KindPostNotice)
	parsed, ok := ParsePostNotice(noticeNote)
	require.True(t, ok)
	assert.Equal(t, "alice", parsed.Author)
	assert.Equal(t, "post-9", parsed.PostID)

	fwd.OnPost(Note{ID: "reply-9", Kind: KindComment, Author: contact("stranger"),
		ExtraTags: replyTags("root-1", "post-9")})
	require.Eventually(t, func() bool {
		_, ok := findNoticeByRoot(t, fwdPublished.all(), "root-1")
		return ok
	}, 2*time.Second, 5*time.Millisecond, "the claimed thread's reply emitted a notice with the root")
	threadNote, found := findNoticeByRoot(t, fwdPublished.all(), "root-1")
	require.True(t, found)
	threadWant := WantList{Kinds: []int{KindPostNotice}, RefEvents: []string{"root-1"}}
	assert.True(t, threadWant.Match(threadNote),
		"the thread-subscription want matches the thread notice")
}

// TestSubscriber_WantObserverSeam pins the seam itself: the parsed want
// reaches the observer on the same ingest the fulfiller already rides,
// malformed wants reach nothing, and a nil observer is the pre-ticket
// behavior.
type recordingWantObserver struct {
	mu    sync.Mutex
	got   []WantList
	panic func(WantList)
}

func (r *recordingWantObserver) ObserveNoticeWant(want WantList) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.got = append(r.got, want)
}

func TestSubscriber_WantObserverSeam(t *testing.T) {
	view := NewNetworkView()
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	sub := NewSubscriber(mgr)
	obs := &recordingWantObserver{}
	sub.SetNoticeWantObserver(obs)

	// The observation runs OFF the ingest loop (the forwarder's claim
	// source re-read is publish-latency work; the ingest loop is the
	// pump chain's drain), so the seam's contract is eventual: the want
	// reaches the observer shortly after the ingest, not within it.
	wantSeen := func() int {
		obs.mu.Lock()
		defer obs.mu.Unlock()
		return len(obs.got)
	}
	waitForObs := func(d time.Duration, n int) bool {
		deadline := time.Now().Add(d)
		for {
			obs.mu.Lock()
			got := len(obs.got)
			obs.mu.Unlock()
			if got >= n {
				return true
			}
			if time.Now().After(deadline) {
				return false
			}
			time.Sleep(10 * time.Millisecond)
		}
	}

	want := WantList{From: "peer", Handle: "h1", Kinds: []int{KindPostNotice}, Authors: []string{"alice"}}
	sub.ingest(want.ToNote(contact("peer")))
	require.True(t, waitForObs(time.Second, 1), "the parsed want reached the observer")
	obs.mu.Lock()
	assert.Equal(t, "peer", obs.got[0].From)
	assert.Equal(t, []string{"alice"}, obs.got[0].Authors)
	obs.mu.Unlock()

	// A malformed want (no selective constraint, no retraction) parses
	// false and reaches nothing.
	sub.ingest(Note{Kind: KindWantList, Content: `{}`})
	time.Sleep(50 * time.Millisecond)
	assert.Equal(t, 1, wantSeen(), "the malformed want was not offered")

	// The seam is nil-safe by construction: clearing it restores the
	// pre-ticket behavior.
	sub.SetNoticeWantObserver(nil)
	sub.ingest(want.ToNote(contact("peer")))
	time.Sleep(50 * time.Millisecond)
	assert.Equal(t, 1, wantSeen())
}
