package noticeforward_test

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	v3noticeforward "nod3zer0/hyfae-v2/backend/pkg/v3/modules/noticeforward"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/relay"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// fakeNoticeHost is the noticeforward.Host test stand-in: the queue's
// publisher records. (The Host lost Follows with the follows-based claim
// source — ticket 12 — so there is nothing left to seed.)
type fakeNoticeHost struct {
	pub     *recordingNoticePublisher
	follows *social.FollowGraph
}

func (h fakeNoticeHost) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: relay.HostID, New: func() module.Module { return h }}
}
func (h fakeNoticeHost) Follows() *social.FollowGraph {
	if h.follows == nil {
		h.follows = social.NewFollowGraph()
	}
	return h.follows
}
func (h fakeNoticeHost) Queue() *network.DeliveryQueue {
	return network.NewDeliveryQueueFunc(h.pub.publish)
}

type recordingNoticePublisher struct {
	notes []network.Note
}

func (r *recordingNoticePublisher) publish(n network.Note) error {
	r.notes = append(r.notes, n)
	return nil
}

// fakeRetention is the retention sibling's seam stand-in: the notice
// interests the claim source reads.
type fakeRetention struct {
	rows []network.SubscriptionWant
}

func (f *fakeRetention) NoticeInterests(context.Context) ([]network.SubscriptionWant, error) {
	return f.rows, nil
}

func (f *fakeRetention) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "retention", New: func() module.Module { return f }}
}

// noticeSetup boots a store-backed engine with the real module set plus
// the noticeforward module over a recording publisher — the watermark
// harness's shape — and returns the pre-resolvable module plus the
// publisher.
func noticeSetup(t *testing.T, interests []network.SubscriptionWant) (*v3noticeforward.Module, *recordingNoticePublisher, *engine.Engine, *identity.Identity) {
	t.Helper()
	id, err := identity.Generate()
	require.NoError(t, err)

	pub := &recordingNoticePublisher{}
	h := &fakeNoticeHost{pub: pub}
	store, err := sqlstore.NewStore(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { store.Close() })

	retention := &fakeRetention{rows: interests}
	nf := &v3noticeforward.Module{}
	nfInfo := nf.HyfaeModule()
	nfInfo.New = func() module.Module { return nf }
	e, err := engine.New(map[string]module.ModuleInfo{
		"relayhost":     h.HyfaeModule(),
		"retention":     retention.HyfaeModule(),
		"noticeforward": nfInfo,
	},
		engine.WithSigner(id.Signer),
		engine.WithStore(store),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = e.Shutdown(context.Background()) })
	return nf, pub, e, id
}

// deliverServeRead hands one stranger's kind-1 note to the engine through
// the ordinary delivery path — the serve-read leg's routing — so the
// module's serve-read handler records the author exactly as the wire leg
// feeds it. The pubkey is repointed AFTER signing (Sign derives it from
// the signer): filter matching and the observation read the pubkey
// field, not the signature, which the engine verifies upstream.
func deliverServeRead(t *testing.T, e *engine.Engine, id *identity.Identity, author string) {
	t.Helper()
	evt := &nostr.Event{PubKey: author, Kind: network.KindTextNote,
		Content: "serve-read observation", CreatedAt: nostr.Now()}
	require.NoError(t, id.Signer.Sign(evt))
	evt.PubKey = author
	e.DeliverEvent(evt)
}

// shrinkDeliveryPace takes the delivery queue's emission meter out of
// the equation for one test: the meter's production values pace a real
// node's bursts against real relays; this test measures the claim and
// ack emission itself.
func shrinkDeliveryPace(t *testing.T) {
	t.Helper()
	ps, burst := network.BudgetDeliveryPublishPerSecond, network.BudgetDeliveryPublishBurst
	retry, tick := network.BudgetDeliveryPublishPacedRetry, network.BudgetDeliveryQueueTick
	network.BudgetDeliveryPublishPerSecond, network.BudgetDeliveryPublishBurst = 100000, 100000
	network.BudgetDeliveryPublishPacedRetry, network.BudgetDeliveryQueueTick = time.Millisecond, 5*time.Millisecond
	t.Cleanup(func() {
		network.BudgetDeliveryPublishPerSecond, network.BudgetDeliveryPublishBurst = ps, burst
		network.BudgetDeliveryPublishPacedRetry, network.BudgetDeliveryQueueTick = retry, tick
	})
}

func TestNoticeforward_ClaimsDeriveFromObservationAndInterests(t *testing.T) {
	// The delivery queue's meter is out of scope here: the test's
	// published-count assertions measure the claim/ack emission, not
	// the meter's production pacing.
	shrinkDeliveryPace(t)

	nf, pub, e, id := noticeSetup(t,
		[]network.SubscriptionWant{
			{Kind: network.NoticeScopeTag, Value: "Mycology"},
			{Kind: network.NoticeScopeThread, Value: "root-1"},
		})
	f := nf.Forwarder()
	require.NotNil(t, f, "Provision built the forwarder from the host handles")

	// No demand yet: the live claim set is empty — capability (the
	// observed set, the interests) is not commitment, so the accessors
	// the module filters read match nothing rather than everything.
	assert.Equal(t, []string{network.NoMatchToken}, f.ClaimedAuthors())
	assert.Equal(t, []string{network.NoMatchToken}, f.ClaimedTags())
	assert.Equal(t, []string{network.NoMatchToken}, f.ClaimedThreadRoots())

	// The serve-read observes a stranger's post — ticket 12's owner
	// correction: the claim source is what the node has actually SEEN,
	// not what its follow graph says (it follows nobody here).
	deliverServeRead(t, e, id, "pk-alice")

	// The wants draw the claims: the observed author, the interest tag
	// (lowercased to Note.Tags' normalization so a claim and a post's
	// tag can never disagree about case), and the interest thread.
	for _, want := range []network.WantList{
		{From: "pk-bob", Handle: "h1", Kinds: []int{network.KindPostNotice}, Authors: []string{"pk-alice"}},
		{From: "pk-bob", Handle: "h2", Kinds: []int{network.KindPostNotice}, Tags: []string{"mycology"}},
		{From: "pk-bob", Handle: "h3", Kinds: []int{network.KindPostNotice}, RefEvents: []string{"root-1"}},
	} {
		f.ObserveNoticeWant(want)
	}
	require.Eventually(t, func() bool { return len(pub.notes) >= 6 }, 2*time.Second, 5*time.Millisecond,
		"three wants: one claim and one ack each")

	// The live claim set the filters read: the served subjects, sorted.
	assert.Equal(t, []string{"pk-alice"}, f.ClaimedAuthors())
	assert.Equal(t, []string{"mycology"}, f.ClaimedTags())
	assert.Equal(t, []string{"root-1"}, f.ClaimedThreadRoots())

	// The filters read the live claim set per event, and an empty leg
	// matches nothing rather than everything.
	subs := nf.Subscriptions()
	require.Len(t, subs, 4, "author, tag, thread and serve-read legs")
	mctx := module.NewContext(module.ContextParams{Parent: context.Background(), Log: testLogger()})
	evt := &nostr.Event{PubKey: "pk-alice", Kind: network.KindTextNote,
		Content: "hello", CreatedAt: nostr.Now()}
	// A wire event is signed and carries an ID — the ID is what the
	// notice announces. The signer here is self's, so the pubkey is
	// repointed to the claimed author afterwards: filter matching and the
	// notice's Author coordinate read the pubkey field, not the signature
	// (which the engine verifies upstream of every module handler).
	require.NoError(t, id.Signer.Sign(evt))
	evt.PubKey = "pk-alice"
	authorsLeg := legByName(subs, "claimed-author-posts")
	require.NotNil(t, authorsLeg)
	assert.True(t, authorsLeg.Filter(mctx).Matches(evt), "the claimed author's post matches the author leg")
	stranger := &nostr.Event{PubKey: "pk-nobody", Kind: network.KindTextNote,
		Content: "hello", CreatedAt: nostr.Now()}
	assert.False(t, authorsLeg.Filter(mctx).Matches(stranger), "an unclaimed author matches nothing")
	tagged := &nostr.Event{PubKey: "pk-nobody", Kind: network.KindTextNote,
		Content: "hello", Tags: nostr.Tags{{"t", "mycology"}}, CreatedAt: nostr.Now()}
	assert.True(t, legByName(subs, "claimed-tag-posts").Filter(mctx).Matches(tagged))
	reply := &nostr.Event{PubKey: "pk-nobody", Kind: network.KindComment,
		Content: "hello", Tags: nostr.Tags{{"E", "root-1"}, {"e", "post-1"}}, CreatedAt: nostr.Now()}
	assert.True(t, legByName(subs, "claimed-thread-replies").Filter(mctx).Matches(reply))
	// The serve-read leg is kinds-only: it matches any author's note —
	// it observes, it never routes into the matcher.
	assert.True(t, legByName(subs, "serve-read-firehose").Filter(mctx).Matches(stranger))

	// The matched note routes into the forwarder through Handle, and the
	// notice leaves through the host queue.
	require.NoError(t, authorsLeg.Handle(mctx, evt))
	// The emission hands off to the queue off the handler's goroutine —
	// the arrival is eventual, not immediate.
	require.Eventually(t, func() bool {
		for _, n := range pub.notes {
			if n.Kind == network.KindPostNotice {
				return true
			}
		}
		return false
	}, 2*time.Second, 5*time.Millisecond, "the claimed author's post emitted a notice")
	notice, ok := func() (network.PostNotice, bool) {
		for _, n := range pub.notes {
			if n.Kind == network.KindPostNotice {
				return network.ParsePostNotice(n)
			}
		}
		return network.PostNotice{}, false
	}()
	require.True(t, ok)
	assert.Equal(t, "pk-alice", notice.Author)
	assert.Equal(t, evt.ID, notice.PostID)
}

// legByName finds a declared subscription by name.
func legByName(subs []module.Subscription, name string) *module.Subscription {
	for i := range subs {
		if subs[i].Name == name {
			return &subs[i]
		}
	}
	return nil
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestNoticeforward_NoHostLeavesModuleInert(t *testing.T) {
	// No relayhost sibling: the module provisions inert — nil forwarder,
	// filters that match nothing — instead of failing an engine that
	// legitimately runs without the network plane.
	id, err := identity.Generate()
	require.NoError(t, err)
	store, err := sqlstore.NewStore(":memory:")
	require.NoError(t, err)
	defer store.Close()
	retention := &fakeRetention{}
	nf := &v3noticeforward.Module{}
	nfInfo := nf.HyfaeModule()
	nfInfo.New = func() module.Module { return nf }
	e, err := engine.New(map[string]module.ModuleInfo{
		"retention":     retention.HyfaeModule(),
		"noticeforward": nfInfo,
	},
		engine.WithSigner(id.Signer),
		engine.WithStore(store),
	)
	require.NoError(t, err, "an inert module is not a boot failure")
	t.Cleanup(func() { _ = e.Shutdown(context.Background()) })
	assert.Nil(t, nf.Forwarder())
}
