package sql_test

import (
	"context"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

func TestReposts_SaveThenCountForSinglePost(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	if err := store.Reposts().Save(ctx, repository.Repost{PostID: "p1", ReposterPubkey: "alice", RepostEventID: "e1", CreatedAt: 1}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	counts, err := store.Reposts().CountForPosts(ctx, []string{"p1"})
	if err != nil {
		t.Fatalf("CountForPosts: %v", err)
	}
	if counts["p1"] != 1 {
		t.Fatalf("CountForPosts[p1] = %d, want 1", counts["p1"])
	}
}

func TestReposts_SaveTwiceByTheSameReposterDoesNotDoubleCount(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	r := repository.Repost{PostID: "p1", ReposterPubkey: "alice", RepostEventID: "e1", CreatedAt: 1}
	if err := store.Reposts().Save(ctx, r); err != nil {
		t.Fatalf("Save: %v", err)
	}
	// A replay of the same repost event (e.g. the reposter's own echo back
	// from the network) must not inflate the count.
	if err := store.Reposts().Save(ctx, repository.Repost{PostID: "p1", ReposterPubkey: "alice", RepostEventID: "e2", CreatedAt: 2}); err != nil {
		t.Fatalf("Save (repost-twice): %v", err)
	}
	counts, err := store.Reposts().CountForPosts(ctx, []string{"p1"})
	if err != nil {
		t.Fatalf("CountForPosts: %v", err)
	}
	if counts["p1"] != 1 {
		t.Fatalf("CountForPosts[p1] = %d, want 1 after duplicate repost", counts["p1"])
	}

	// But a different reposter does count separately.
	if err := store.Reposts().Save(ctx, repository.Repost{PostID: "p1", ReposterPubkey: "bob", RepostEventID: "e3", CreatedAt: 3}); err != nil {
		t.Fatalf("Save (bob): %v", err)
	}
	counts, _ = store.Reposts().CountForPosts(ctx, []string{"p1"})
	if counts["p1"] != 2 {
		t.Fatalf("CountForPosts[p1] = %d, want 2", counts["p1"])
	}
}

func TestReposts_CountForPostsBatchesAndSkipsEmpty(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	mustRepost := func(r repository.Repost) {
		if err := store.Reposts().Save(ctx, r); err != nil {
			t.Fatalf("Save: %v", err)
		}
	}
	mustRepost(repository.Repost{PostID: "a", ReposterPubkey: "u1", RepostEventID: "e1", CreatedAt: 1})
	mustRepost(repository.Repost{PostID: "a", ReposterPubkey: "u2", RepostEventID: "e2", CreatedAt: 2})
	mustRepost(repository.Repost{PostID: "b", ReposterPubkey: "u1", RepostEventID: "e3", CreatedAt: 3})

	counts, err := store.Reposts().CountForPosts(ctx, []string{"a", "b", "c"})
	if err != nil {
		t.Fatalf("CountForPosts: %v", err)
	}
	if counts["a"] != 2 {
		t.Errorf("counts[a] = %d, want 2", counts["a"])
	}
	if counts["b"] != 1 {
		t.Errorf("counts[b] = %d, want 1", counts["b"])
	}
	if _, present := counts["c"]; present {
		t.Errorf("counts[c] present, want absent — nobody reposted c")
	}
}

func TestReposts_RepostedBy(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	if err := store.Reposts().Save(ctx, repository.Repost{PostID: "p1", ReposterPubkey: "alice", RepostEventID: "e1", CreatedAt: 1}); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got, err := store.Reposts().RepostedBy(ctx, []string{"p1"}, "alice")
	if err != nil {
		t.Fatalf("RepostedBy: %v", err)
	}
	if !got["p1"] {
		t.Error("RepostedBy([p1], alice) missing p1, want present")
	}

	got, err = store.Reposts().RepostedBy(ctx, []string{"p1"}, "bob")
	if err != nil {
		t.Fatalf("RepostedBy (bob): %v", err)
	}
	if got["p1"] {
		t.Error("RepostedBy([p1], bob) = true, want absent — bob never reposted")
	}

	// An entirely unknown post id is absent, never an error.
	got, err = store.Reposts().RepostedBy(ctx, []string{"p1", "nobody"}, "alice")
	if err != nil {
		t.Fatalf("RepostedBy (mixed): %v", err)
	}
	if !got["p1"] || got["nobody"] {
		t.Errorf("RepostedBy([p1 nobody], alice) = %v, want only p1", got)
	}
}

// A repost can point at a post this node doesn't know about yet (backfill
// ordering): the row must still store — the post_id FK is deliberately
// absent for this reason.
func TestReposts_SaveForAnUnknownPostStillStores(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	if err := store.Reposts().Save(ctx, repository.Repost{PostID: "never-seen", ReposterPubkey: "alice", RepostEventID: "e1", CreatedAt: 1}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	counts, err := store.Reposts().CountForPosts(ctx, []string{"never-seen"})
	if err != nil {
		t.Fatalf("CountForPosts: %v", err)
	}
	if counts["never-seen"] != 1 {
		t.Errorf("CountForPosts[never-seen] = %d, want 1", counts["never-seen"])
	}
}
