package profile_test

import (
	"context"
	"encoding/json"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/profile"
)

func TestProfileAboutWebsiteSurviveSetIngestAndCurrentMetadata(t *testing.T) {
	net := enginetest.NewRecordingNet()
	u := newTestUser(t, net, nil)
	u.call(t, "set", profile.SetRequest{
		Name: "Artist", About: "Comics from Brno", Website: "https://artist.example",
	}, &profile.SetResponse{})
	var got profile.GetResponse
	u.call(t, "get", profile.GetRequest{Pubkey: u.pubkey()}, &got)
	if got.About != "Comics from Brno" || got.Website != "https://artist.example" {
		t.Fatalf("profile.get = %+v", got)
	}
	node, err := u.store.Nodes().Get(context.Background(), u.pubkey())
	if err != nil || node.Description != got.About || node.Website != got.Website {
		t.Fatalf("stored node = %+v, err=%v", node, err)
	}
	ids, err := u.store.Nodes().SearchEventIDs(context.Background(), "Artist", 10)
	if err != nil || len(ids) != 1 {
		t.Fatalf("own kind-0 ids = %v, err=%v", ids, err)
	}
	note, err := u.store.Notes().Get(context.Background(), ids[0])
	if err != nil {
		t.Fatal(err)
	}
	var meta profile.Metadata
	if err := json.Unmarshal([]byte(note.Content), &meta); err != nil {
		t.Fatal(err)
	}
	if meta.About != got.About || meta.Website != got.Website {
		t.Fatalf("CurrentMetadata = %+v", meta)
	}

	other, _ := identity.Generate()
	u.engine.DeliverEvent(metaEvent(other.Signer.Pubkey(), `{"about":"Trail photos from Jeseníky","website":"https://trails.example"}`, 200))
	u.call(t, "get", profile.GetRequest{Pubkey: other.Signer.Pubkey()}, &got)
	if got.About != "Trail photos from Jeseníky" || got.Website != "https://trails.example" {
		t.Fatalf("ingested about/website = %+v", got)
	}
}

func TestProfileSetRejectsUnsafeWebsite(t *testing.T) {
	net := enginetest.NewRecordingNet()
	u := newTestUser(t, net, nil)
	payload, _ := json.Marshal(profile.SetRequest{Website: "javascript:alert(1)"})
	if _, err := u.engine.Handle(context.Background(), "profile", "set", payload); err == nil {
		t.Fatal("javascript URL accepted as a profile website")
	}
}
