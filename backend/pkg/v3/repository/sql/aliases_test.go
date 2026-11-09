package sql

import (
	"context"
	"path/filepath"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

func TestTagAliasHistoryAndViewerChoicesSurviveReopenAndRedelivery(t *testing.T) {
	path := filepath.Join(t.TempDir(), "aliases.db")
	store, err := NewStore(path)
	if err != nil {
		t.Fatal(err)
	}
	declaration := repository.TagAlias{EventID: "signed-declaration", TagA: "go", TagB: "golang",
		DeclarerPubkey: "alice", CreatedAt: 10, PublicationStatus: "received"}
	if err := store.Ratings().SaveAliasDeclaration(context.Background(), declaration); err != nil {
		t.Fatal(err)
	}
	if err := store.Ratings().SetAliasLocalState(context.Background(), declaration.EventID, repository.AliasStateDismissed); err != nil {
		t.Fatal(err)
	}
	withdrawal := repository.TagAliasWithdrawal{EventID: "withdrawal", OriginalEventID: declaration.EventID,
		TagA: "go", TagB: "golang", WithdrawerPubkey: "alice", CreatedAt: 11}
	if err := store.Ratings().SaveAliasWithdrawal(context.Background(), withdrawal); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	store, err = NewStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.Ratings().SaveAliasDeclaration(context.Background(), declaration); err != nil {
		t.Fatal(err)
	}
	all, err := store.Ratings().ListAliasDeclarations(context.Background())
	if err != nil || len(all) != 1 {
		t.Fatalf("replayed declaration duplicated raw history: %+v, %v", all, err)
	}
	got, err := store.Ratings().AliasDeclaration(context.Background(), declaration.EventID)
	if err != nil {
		t.Fatal(err)
	}
	if got.LocalState != repository.AliasStateDismissed || got.WithdrawnBy != withdrawal.EventID {
		t.Fatalf("redelivery/reopen changed local or withdrawal history: %+v", got)
	}
	withdrawals, err := store.Ratings().ListAliasWithdrawals(context.Background())
	if err != nil || len(withdrawals) != 1 || withdrawals[0].PublicationStatus != "received" {
		t.Fatalf("withdrawal provenance did not survive reopen: %+v, %v", withdrawals, err)
	}
}
