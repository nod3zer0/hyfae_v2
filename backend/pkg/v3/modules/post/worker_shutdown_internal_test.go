package post

import (
	"context"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
)

type countingNotifier struct{ calls int }

func (n *countingNotifier) Notify(context.Context, module.Notification) error {
	n.calls++
	return nil
}

func TestNotificationContextIsNeverNil(t *testing.T) {
	post := &Post{}
	if ctx := post.notificationContext(); ctx.Context == nil {
		t.Fatal("notificationContext returned a nil embedded context")
	}
}

func TestNoteArrivedDoesNotNotifyAfterProvisionContextCancel(t *testing.T) {
	notifier := &countingNotifier{}
	ctx, cancel := context.WithCancel(context.Background())
	post := &Post{notify: notifier, lifecycleCtx: ctx}
	cancel()
	post.noteArrived(module.Context{})
	if notifier.calls != 0 {
		t.Fatalf("notifications after provision context cancellation = %d, want 0", notifier.calls)
	}
}

func TestNoteAttentionRetiresOnlyThePreviousOwner(t *testing.T) {
	post := &Post{QueuedWiden: &QueuedWidenState{
		Pending:  make(map[string][]WidenJob),
		Inflight: make(map[string]bool),
		LastDone: make(map[string]time.Time),
	}}
	gamesCtx := post.noteAttention("feed:games")
	post.QueuedWiden.Pending["games"] = []WidenJob{{
		IntentKey: "feed:games", AttentionCtx: gamesCtx,
	}}
	post.QueuedWiden.Pending["durable"] = []WidenJob{{}}

	newsCtx := post.noteAttention("feed:news")
	t.Cleanup(post.QueuedWiden.attentionCancel)
	if gamesCtx.Err() == nil {
		t.Fatal("games attention context was not retired by the news owner")
	}
	if newsCtx.Err() != nil {
		t.Fatal("news attention context started cancelled")
	}
	if _, ok := post.QueuedWiden.Pending["games"]; ok {
		t.Fatal("games-only pending job survived the owner change")
	}
	if _, ok := post.QueuedWiden.Pending["durable"]; !ok {
		t.Fatal("durable maintenance job was retired with the visible owner")
	}
	if same := post.noteAttention("feed:news"); same != newsCtx {
		t.Fatal("same-scope read did not reuse its attention context")
	}
}
