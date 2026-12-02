package noticetrust

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// recordingNotifier is safe for genuinely asynchronous resolution.
type recordingNotifier struct {
	mu    sync.Mutex
	notes []module.Notification
}

func (r *recordingNotifier) Notify(ctx context.Context, n module.Notification) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.notes = append(r.notes, n)
	return nil
}

func (r *recordingNotifier) all() []module.Notification {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]module.Notification(nil), r.notes...)
}

// fakeInterests answers NoticeInterests from a fixed set.
type fakeInterests struct {
	wants []network.SubscriptionWant
	err   error
}

func (f *fakeInterests) NoticeInterests(ctx context.Context) ([]network.SubscriptionWant, error) {
	return f.wants, f.err
}

type noticeResolverFunc func(ctx context.Context, author, postID string) (network.Note, bool, error)

func (f noticeResolverFunc) ResolvePost(ctx context.Context, author, postID string) (network.Note, bool, error) {
	return f(ctx, author, postID)
}

func localNote(author, postID string) network.Note {
	return network.Note{ID: postID, Author: social.Contact{Node: social.NewNode(author, "")}}
}

func surfaceFixture(t *testing.T, notifier module.Notifier, interests noticeInterestsHost) (*NoticeTrust, module.Context) {
	t.Helper()
	n := &NoticeTrust{
		self: "pk-self", interests: interests, held: make(map[string]*heldNotice),
		now: func() time.Time { return time.Unix(1000, 0) },
	}
	n.resolve = noticeResolverFunc(func(ctx context.Context, author, postID string) (network.Note, bool, error) {
		return localNote(author, postID), true, nil
	})
	mctx := module.Context{Context: context.Background(), Notify: notifier}
	t.Cleanup(n.stopNoticeDelivery)
	return n, mctx
}

func deliverSurfaceNotice(n *NoticeTrust, mctx module.Context, notice network.PostNotice) {
	at := time.Unix(1000, 0)
	n.Hold(notice, at)
	n.surfaceAt(mctx, notice, at)
}

func TestSurface_PersonNoticeNotifiesOnlyAfterContentResolves(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	notifier := &recordingNotifier{}
	n, mctx := surfaceFixture(t, notifier, &fakeInterests{wants: []network.SubscriptionWant{
		{Kind: network.NoticeScopePerson, Value: "pk-alice"},
		{Kind: network.NoticeScopeTag, Value: "mycology"},
	}})
	n.resolve = noticeResolverFunc(func(ctx context.Context, author, postID string) (network.Note, bool, error) {
		close(started)
		<-release
		return localNote(author, postID), true, nil
	})

	deliverSurfaceNotice(n, mctx, network.PostNotice{From: "fwd-a", Author: "pk-alice", PostID: "p1"})
	<-started
	assert.Empty(t, notifier.all(), "receipt of a pointer is not notification of local content")
	close(release)
	require.Eventually(t, func() bool { return len(notifier.all()) == 1 }, time.Second, time.Millisecond)
	assert.Equal(t, "notice.post", notifier.all()[0].Type)
	assert.Equal(t, "pk-self", notifier.all()[0].For, "the notification concerns the subscriber")
}

func TestSurface_TagAndThreadHintsMatchTheirSubscriptions(t *testing.T) {
	notifier := &recordingNotifier{}
	n, mctx := surfaceFixture(t, notifier, &fakeInterests{wants: []network.SubscriptionWant{
		{Kind: network.NoticeScopeTag, Value: "mycology"},
		{Kind: network.NoticeScopeThread, Value: "root-1"},
	}})

	deliverSurfaceNotice(n, mctx, network.PostNotice{From: "fwd-a", Author: "pk-stranger",
		PostID: "p1", Tags: []string{"art", "mycology"}})
	deliverSurfaceNotice(n, mctx, network.PostNotice{From: "fwd-b", Author: "pk-commenter",
		PostID: "comment-1", RootID: "root-1"})
	require.Eventually(t, func() bool { return len(notifier.all()) == 2 }, time.Second, time.Millisecond)
}

func TestSurface_UnmatchedInterestsDoNotResolveOrNotify(t *testing.T) {
	notifier := &recordingNotifier{}
	n, mctx := surfaceFixture(t, notifier, &fakeInterests{wants: []network.SubscriptionWant{
		{Kind: network.NoticeScopePerson, Value: "pk-alice"},
	}})
	var calls atomic.Int32
	n.resolve = noticeResolverFunc(func(ctx context.Context, author, postID string) (network.Note, bool, error) {
		calls.Add(1)
		return localNote(author, postID), true, nil
	})

	deliverSurfaceNotice(n, mctx, network.PostNotice{From: "fwd-a", Author: "pk-bob", PostID: "p1", Tags: []string{"art"}})
	// Several matching scopes share one resolution and one notification.
	deliverSurfaceNotice(n, mctx, network.PostNotice{From: "fwd-a", Author: "pk-alice", PostID: "p2", Tags: []string{"mycology"}})
	require.Eventually(t, func() bool { return len(notifier.all()) == 1 }, time.Second, time.Millisecond)
	assert.Equal(t, int32(1), calls.Load(), "the unrelated hint never asked the network")
}

func TestSurface_UnwatchBeforeResolutionSuppressesNotification(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	interests := &fakeInterests{wants: []network.SubscriptionWant{{Kind: network.NoticeScopePerson, Value: "pk-alice"}}}
	notifier := &recordingNotifier{}
	n, mctx := surfaceFixture(t, notifier, interests)
	n.resolve = noticeResolverFunc(func(ctx context.Context, author, postID string) (network.Note, bool, error) {
		close(started)
		<-release
		return localNote(author, postID), true, nil
	})
	deliverSurfaceNotice(n, mctx, network.PostNotice{From: "fwd-a", Author: "pk-alice", PostID: "p1"})
	<-started
	interests.wants = nil
	close(release)
	require.Eventually(t, func() bool {
		n.delivery.mu.Lock()
		defer n.delivery.mu.Unlock()
		return len(n.delivery.waiting) == 0 && len(n.delivery.inflight) == 0
	}, time.Second, time.Millisecond)
	assert.Empty(t, notifier.all(), "unwatch before completion must not leave a late subscription notification")
}

func TestSurface_DuplicatesShareResolutionWithoutMergingForwarders(t *testing.T) {
	notifier := &recordingNotifier{}
	n, mctx := surfaceFixture(t, notifier, &fakeInterests{wants: []network.SubscriptionWant{{Kind: network.NoticeScopePerson, Value: "pk-alice"}}})
	started := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	var calls atomic.Int32
	n.resolve = noticeResolverFunc(func(ctx context.Context, author, postID string) (network.Note, bool, error) {
		calls.Add(1)
		once.Do(func() { close(started) })
		<-release
		return localNote(author, postID), true, nil
	})
	notice := network.PostNotice{From: "fwd-a", Author: "pk-alice", PostID: "p1"}
	deliverSurfaceNotice(n, mctx, notice)
	<-started
	deliverSurfaceNotice(n, mctx, notice)
	deliverSurfaceNotice(n, mctx, network.PostNotice{From: "fwd-b", Author: "pk-alice", PostID: "p1"})
	close(release)
	require.Eventually(t, func() bool { return len(notifier.all()) == 2 }, time.Second, time.Millisecond)
	assert.Equal(t, int32(1), calls.Load(), "one shared fulfill supplies both independent forwarder notifications")
}

func TestSurface_NilInterestsAndReadErrorResolveNothing(t *testing.T) {
	notifier := &recordingNotifier{}
	n, mctx := surfaceFixture(t, notifier, nil)
	n.surface(mctx, network.PostNotice{From: "fwd-a", Author: "pk-alice", PostID: "p1"})
	assert.Empty(t, notifier.all())

	broken := &recordingNotifier{}
	n2, mctx2 := surfaceFixture(t, broken, &fakeInterests{err: assert.AnError})
	n2.surface(mctx2, network.PostNotice{From: "fwd-a", Author: "pk-alice", PostID: "p1"})
	assert.Empty(t, broken.all(), "an interests read error is not a match failure")
}
