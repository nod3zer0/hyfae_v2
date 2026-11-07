package sql_test

import (
	"context"
	"testing"
)

func TestImpactDigestSnapshotUpsertsAndScopesToIdentity(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	notifications := store.Notifications()
	if err := notifications.SaveImpactDigestSnapshot(ctx, "alice", "post\000p\000ugc\000cw", 1); err != nil {
		t.Fatal(err)
	}
	if err := notifications.SaveImpactDigestSnapshot(ctx, "alice", "post\000p\000ugc\000cw", 2); err != nil {
		t.Fatal(err)
	}
	if err := notifications.SaveImpactDigestSnapshot(ctx, "bob", "post\000p\000ugc\000cw", 9); err != nil {
		t.Fatal(err)
	}
	alice, err := notifications.ImpactDigestSnapshot(ctx, "alice")
	if err != nil {
		t.Fatal(err)
	}
	if len(alice) != 1 || alice["post\000p\000ugc\000cw"] != 2 {
		t.Fatalf("alice snapshot = %+v, want one row upserted to 2", alice)
	}
	bob, err := notifications.ImpactDigestSnapshot(ctx, "bob")
	if err != nil {
		t.Fatal(err)
	}
	if len(bob) != 1 || bob["post\000p\000ugc\000cw"] != 9 {
		t.Fatalf("bob snapshot = %+v, want independent row at 9", bob)
	}
}
