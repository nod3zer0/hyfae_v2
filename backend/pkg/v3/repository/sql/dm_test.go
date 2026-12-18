package sql_test

import (
	"context"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

func TestDM_SaveIsIdempotentByContentDerivedID(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	m := repository.DM{ID: "m1", Author: "a", Peer: "p", Content: "once", Refs: []string{"nevent1abc"}, CreatedAt: 100}
	if err := store.DMs().Save(ctx, m); err != nil {
		t.Fatalf("Save: %v", err)
	}
	// The same id again — the wire echo — must neither error nor
	// duplicate.
	if err := store.DMs().Save(ctx, m); err != nil {
		t.Fatalf("Save again: %v", err)
	}

	got, err := store.DMs().History(ctx, "p")
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	if len(got) != 1 || len(got[0].Refs) != 1 || got[0].Refs[0] != "nevent1abc" {
		t.Fatalf("History = %+v, want exactly one row with its reference", got)
	}
}

func TestDM_HistoryOrdersOldestFirst(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	msgs := []repository.DM{
		{ID: "late", Author: "a", Peer: "p", Content: "late", CreatedAt: 300},
		{ID: "early", Author: "a", Peer: "p", Content: "early", CreatedAt: 100},
		{ID: "mid", Author: "p", Peer: "a", Content: "mid", CreatedAt: 200},
	}
	for _, m := range msgs {
		if err := store.DMs().Save(ctx, m); err != nil {
			t.Fatalf("Save: %v", err)
		}
	}

	// Peer "p" holds two messages from the other side of the
	// conversation; peer "a" holds one. Each history is scoped to its
	// own conversation and ordered oldest first.
	pHist, err := store.DMs().History(ctx, "p")
	if err != nil {
		t.Fatalf("History(p): %v", err)
	}
	if len(pHist) != 2 || pHist[0].ID != "early" || pHist[1].ID != "late" {
		t.Fatalf("History(p) = %+v, want [early late] oldest first", pHist)
	}
	aHist, err := store.DMs().History(ctx, "a")
	if err != nil {
		t.Fatalf("History(a): %v", err)
	}
	if len(aHist) != 1 || aHist[0].ID != "mid" {
		t.Fatalf("History(a) = %+v, want [mid]", aHist)
	}
}

func TestDM_ConversationsReturnsLatestPerPeer(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	msgs := []repository.DM{
		{ID: "b-old", Author: "b", Peer: "b", Content: "b-old", CreatedAt: 100},
		{ID: "a-1", Author: "a", Peer: "b", Content: "with b", CreatedAt: 200},
		{ID: "c-1", Author: "a", Peer: "c", Content: "with c", CreatedAt: 300},
	}
	for _, m := range msgs {
		if err := store.DMs().Save(ctx, m); err != nil {
			t.Fatalf("Save: %v", err)
		}
	}

	convs, err := store.DMs().Conversations(ctx)
	if err != nil {
		t.Fatalf("Conversations: %v", err)
	}
	if len(convs) != 2 {
		t.Fatalf("Conversations = %+v, want one row per peer (2)", convs)
	}
	if convs[0].Peer != "c" || convs[0].Content != "with c" {
		t.Fatalf("most recent conversation = %+v, want c's", convs[0])
	}
	if convs[1].Peer != "b" || convs[1].Content != "with b" {
		t.Fatalf("older conversation = %+v, want b's latest", convs[1])
	}
}

func TestDM_ConversationsTiebreaksSameSecondByID(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	// Two messages in the same conversation (same peer from this node's
	// point of view) sharing a timestamp: the pick must be one
	// deterministic row, not one row per tie.
	msgs := []repository.DM{
		{ID: "aaa", Author: "a", Peer: "p", Content: "first-tie", CreatedAt: 100},
		{ID: "zzz", Author: "p", Peer: "p", Content: "second-tie", CreatedAt: 100},
	}
	for _, m := range msgs {
		if err := store.DMs().Save(ctx, m); err != nil {
			t.Fatalf("Save: %v", err)
		}
	}

	convs, err := store.DMs().Conversations(ctx)
	if err != nil {
		t.Fatalf("Conversations: %v", err)
	}
	if len(convs) != 1 {
		t.Fatalf("Conversations = %+v, want exactly one row despite the tie", convs)
	}
	if convs[0].ID != "zzz" {
		t.Fatalf("tie pick = %+v, want the id-highest row deterministically", convs[0])
	}
}
