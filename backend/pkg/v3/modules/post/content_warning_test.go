package post_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/nbd-wtf/go-nostr"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
)

func TestPost_CreatePublishesNativeContentWarnings(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	var created post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{
		Content: "flashing and gore", Tags: []string{"art"},
		ContentWarnings: []string{" Flashing ", "cw-gore", "flashing"},
	}, &created)
	want := []string{"flashing", "gore"}
	if !reflect.DeepEqual(created.Note.ContentWarnings, want) {
		t.Fatalf("note warnings = %v, want %v", created.Note.ContentWarnings, want)
	}
	var evt nostr.Event
	if err := json.Unmarshal(created.Note.Raw, &evt); err != nil {
		t.Fatalf("decode created event: %v", err)
	}
	if evt.Tags.Find("content-warning") == nil {
		t.Fatal("signed post has no NIP-36 marker")
	}
}
