package sql_test

import (
	"context"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

func TestBoostedTargetsAndAttributionStayTargetShaped(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	for _, note := range []network.Note{
		{ID: "p1", Kind: 1, Content: "first", Author: social.Contact{Node: social.NewNode("author-a", "")}, Timestamp: time.Unix(100, 0)},
		{ID: "p2", Kind: 1, Content: "second", Author: social.Contact{Node: social.NewNode("author-b", "")}, Timestamp: time.Unix(200, 0)},
		{ID: "event", Kind: network.KindCalendarEvent, Content: "event", Author: social.Contact{Node: social.NewNode("author-e", "")}, Timestamp: time.Unix(300, 0)},
		{ID: "wrapper", Kind: network.KindRepost, Content: "wrapper", Author: social.Contact{Node: social.NewNode("alice", "")}, Timestamp: time.Unix(400, 0)},
	} {
		if err := store.Notes().Save(ctx, note); err != nil {
			t.Fatal(err)
		}
	}
	for _, boost := range []repository.Repost{
		{PostID: "p1", ReposterPubkey: "alice", RepostEventID: "a1", CreatedAt: 10},
		{PostID: "p1", ReposterPubkey: "bob", RepostEventID: "b1", CreatedAt: 20},
		{PostID: "p2", ReposterPubkey: "bob", RepostEventID: "b2", CreatedAt: 30},
		{PostID: "event", ReposterPubkey: "alice", RepostEventID: "a2", CreatedAt: 40},
		{PostID: "wrapper", ReposterPubkey: "alice", RepostEventID: "a3", CreatedAt: 50},
	} {
		if err := store.Reposts().Save(ctx, boost); err != nil {
			t.Fatal(err)
		}
	}

	reader := store.Notes().(repository.BoostedNoteRepository)
	got, err := reader.ListBoosted(ctx, []string{"alice"}, 10)
	if err != nil || len(got) != 1 || got[0].ID != "p1" {
		t.Fatalf("alice targets = %+v, %v; want only the kind-1 target", got, err)
	}
	got, err = reader.ListBoosted(ctx, []string{"alice", "bob", "bob"}, 10)
	if err != nil || len(got) != 2 || got[0].ID != "p2" || got[1].ID != "p1" {
		t.Fatalf("deduplicated targets = %+v, %v", got, err)
	}

	attribution := store.Reposts().(repository.RepostAttributionRepository)
	rows, err := attribution.RepostersForPosts(ctx, []string{"p1", "missing"})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows["p1"]) != 2 || rows["p1"][0].ReposterPubkey != "bob" || rows["p1"][1].ReposterPubkey != "alice" {
		t.Fatalf("p1 attribution = %+v", rows["p1"])
	}
	if _, present := rows["missing"]; present {
		t.Fatal("unknown target gained attribution")
	}
}
