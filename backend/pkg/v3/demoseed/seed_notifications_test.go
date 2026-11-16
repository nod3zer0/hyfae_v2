package demoseed

// The notifications surface: the seeded inbox spans six types the bell
// renders, including the ingest-driven shelf-mention, saved-article revisions,
// incoming merge proposals, and comments rooted at immutable wiki revisions.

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
	if len(nots) != 17 {
		t.Fatalf("notifications = %d, want the prior 16 plus the required rating behind dee's comment", len(nots))
	}
	types := map[string]int{}
	for _, n := range nots {
		types[n.Type]++
	}
	// Exact type ledger: the original DM and mention remain. Three previous
	// ratings are joined by the required rating behind dee's comment; the
	// comment and wiki revision are unchanged. Four proposals target demo's coffee
	// article, four contributors discuss its immutable revisions, and bee's
	// third mainline revision produces one more saved-article notification.
	want := map[string]int{
		"dm.message.received":    1,
		"post.mentioned":         1,
		"post.rated":             4,
		"post.commented":         5,
		"wiki.revised":           2,
		"merge.request.received": 4,
	}
	for kind, count := range want {
		if types[kind] != count {
			t.Errorf("notification %q = %d, want %d (full ledger: %v)", kind, types[kind], count, types)
		}
	}
	if len(types) != len(want) {
		t.Fatalf("notification types = %v, want exactly the six proven paths", types)
	}
}
