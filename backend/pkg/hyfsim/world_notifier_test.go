package hyfsim

import (
	"context"
	"sync/atomic"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
)

func TestStoreNotifierDoesNotWriteAfterClose(t *testing.T) {
	closed := &atomic.Bool{}
	notifier := storeNotifier{pubkey: "self", closed: closed}
	closed.Store(true)
	if err := notifier.Notify(context.Background(), module.Notification{For: "self", Type: "post.ingested"}); err != nil {
		t.Fatalf("closed notifier returned %v, want a no-op", err)
	}
}
