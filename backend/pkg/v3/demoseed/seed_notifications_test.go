package demoseed

// The notifications surface: the seeded inbox spans the four types the
// bell renders for the wiki-less scenario - the ingest-driven
// shelf-mention, the DM, the mention, and the ratings behind comments.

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
	if len(nots) != 7 {
		t.Fatalf("notifications = %d, want the wiki-less scenario's seven", len(nots))
	}
	types := map[string]int{}
	for _, n := range nots {
		types[n.Type]++
	}
	// Exact type ledger: the original DM and mention remain, the
	// comment notification stays, and four ratings stand behind the
	// comments (the wiki revision and merge-proposal paths retired
	// with their module).
	want := map[string]int{
		"dm.message.received": 1,
		"post.mentioned":      1,
		"post.rated":          4,
		"post.commented":      1,
	}
	for kind, count := range want {
		if types[kind] != count {
			t.Errorf("notification %q = %d, want %d (full ledger: %v)", kind, types[kind], count, types)
		}
	}
	if len(types) != len(want) {
		t.Fatalf("notification types = %v, want exactly the four proven paths", types)
	}
}
