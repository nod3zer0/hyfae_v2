package post

import (
	"context"
	"testing"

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
