package demoseed

// The notifications surface: the seeded inbox spans the types the
// bell renders, including the ingest-driven ones (post.mentioned from
// fay's shelf-mention, wiki.revised from the demo's saved article).

import (
	"context"
	"testing"
)

func TestSeededNotificationsSpanTypes(t *testing.T) {
	demo, _ := seedAndBoot(t)
	nots, err := demo.store.Notifications().List(context.Background(), demo.pubkey(), false, 1<<20)
	if err != nil {
		t.Fatalf("list notifications: %v", err)
	}
	if len(nots) < 5 {
		t.Fatalf("notifications = %d, want at least 5", len(nots))
	}
	types := map[string]int{}
	for _, n := range nots {
		types[n.Type]++
	}
	// The four load-bearing types: the DM reply, the comment on the
	// demo's own post, the shelf-mention, and the wiki revision of
	// the saved article.
	for _, want := range []string{"dm.message.received", "post.commented", "post.mentioned", "wiki.revised"} {
		if types[want] == 0 {
			t.Fatalf("notification types = %v, missing %q", types, want)
		}
	}
	if len(types) < 4 {
		t.Fatalf("distinct notification types = %d, want at least 4: %v", len(types), types)
	}
}
