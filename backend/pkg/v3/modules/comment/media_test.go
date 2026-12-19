package comment_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/comment"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

func TestComment_ImageOnlyCommentPersistsAndPublishesImeta(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	var root post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "show me", Tags: []string{"art"}}, &root)
	media := network.MediaAttachment{CID: "bafy-comment", SHA256: strings.Repeat("cd", 32), MIMEType: "image/png"}
	agreement, quality := 0.5, 0.8
	var created comment.CreateResponse
	bob.handle(t, "comment", "create", comment.CreateRequest{
		RootID: root.Note.ID, Content: "", Media: []network.MediaAttachment{media},
		Agreement: &agreement, Quality: &quality,
	}, &created)
	if len(created.Comment.Media) != 1 || created.Comment.Media[0].CID != media.CID {
		t.Fatalf("created comment media = %+v", created.Comment.Media)
	}
	var wire nostr.Event
	if err := json.Unmarshal(created.Comment.Raw, &wire); err != nil {
		t.Fatal(err)
	}
	imeta := wire.Tags.Find("imeta")
	if len(imeta) < 2 || !strings.Contains(strings.Join(imeta, " "), media.CID) {
		t.Fatalf("comment imeta = %+v", imeta)
	}
	for name, user := range map[string]*user{"author": alice, "viewer": bob} {
		var listed comment.ListResponse
		user.handle(t, "comment", "list", comment.ListRequest{RootID: root.Note.ID}, &listed)
		if len(listed.Comments) != 1 || len(listed.Comments[0].Media) != 1 || listed.Comments[0].Media[0].SHA256 != media.SHA256 {
			t.Fatalf("%s comment list media = %+v", name, listed.Comments)
		}
	}
}
