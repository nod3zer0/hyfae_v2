package noticetrust

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// recordingNotifier captures surfaced notifications.
type recordingNotifier struct {
	notes []module.Notification
}

func (r *recordingNotifier) Notify(ctx context.Context, n module.Notification) error {
	r.notes = append(r.notes, n)
	return nil
}

// fakeInterests answers NoticeInterests from a fixed set.
type fakeInterests struct {
	wants []network.SubscriptionWant
	err   error
}

func (f *fakeInterests) NoticeInterests(ctx context.Context) ([]network.SubscriptionWant, error) {
	return f.wants, f.err
}

func surfaceFixture(notifier module.Notifier, interests noticeInterestsHost) (*NoticeTrust, module.Context) {
	n := &NoticeTrust{self: "pk-self", interests: interests}
	return n, module.Context{Notify: notifier}
}

func TestSurface_PersonNoticeMatchesSubscribedAuthor(t *testing.T) {
	notifier := &recordingNotifier{}
	n, mctx := surfaceFixture(notifier, &fakeInterests{wants: []network.SubscriptionWant{
		{Kind: network.NoticeScopePerson, Value: "pk-alice"},
		{Kind: network.NoticeScopeTag, Value: "mycology"},
	}})

	n.surface(mctx, network.PostNotice{From: "fwd-a", Author: "pk-alice", PostID: "p1"})
	require.Len(t, notifier.notes, 1, "a notice for a subscribed person is news for this node")
	assert.Equal(t, "notice.post", notifier.notes[0].Type)
	assert.Equal(t, "pk-self", notifier.notes[0].For, "the notification concerns the subscriber")
}

func TestSurface_TagNoticeMatchesAnyHint(t *testing.T) {
	notifier := &recordingNotifier{}
	n, mctx := surfaceFixture(notifier, &fakeInterests{wants: []network.SubscriptionWant{
		{Kind: network.NoticeScopeTag, Value: "mycology"},
	}})

	n.surface(mctx, network.PostNotice{From: "fwd-a", Author: "pk-stranger",
		PostID: "p1", Tags: []string{"art", "mycology"}})
	require.Len(t, notifier.notes, 1, "a tag-subscription notice matches on any tag hint")
}

func TestSurface_UnsubscribedSubjectSurfacesNothing(t *testing.T) {
	notifier := &recordingNotifier{}
	n, mctx := surfaceFixture(notifier, &fakeInterests{wants: []network.SubscriptionWant{
		{Kind: network.NoticeScopePerson, Value: "pk-alice"},
	}})

	n.surface(mctx, network.PostNotice{From: "fwd-a", Author: "pk-bob", PostID: "p1",
		Tags: []string{"art"}})
	assert.Empty(t, notifier.notes, "a notice outside the subscriptions is not news")

	// one notification per notice even when several scopes match
	n.surface(mctx, network.PostNotice{From: "fwd-a", Author: "pk-alice", PostID: "p2",
		Tags: []string{"mycology"}})
	assert.Len(t, notifier.notes, 1, "several matching scopes still surface one notification")
}

func TestSurface_NilSeamAndReadErrorSurfaceNothing(t *testing.T) {
	notifier := &recordingNotifier{}
	n, mctx := surfaceFixture(notifier, nil)
	n.surface(mctx, network.PostNotice{From: "fwd-a", Author: "pk-alice", PostID: "p1"})
	assert.Empty(t, notifier.notes, "no interests seam, nothing surfaces — display degradation, never a panic")

	broken := &recordingNotifier{}
	n2, mctx2 := surfaceFixture(broken, &fakeInterests{err: assert.AnError})
	n2.surface(mctx2, network.PostNotice{From: "fwd-a", Author: "pk-alice", PostID: "p1"})
	assert.Empty(t, broken.notes, "an interests read error is not a match failure")
}
