package post_test

import (
	"context"
	"encoding/json"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// Regression for the user-visible misclassification: quote text used
// to become a kind-1111 response under the source. The required shape
// is a standalone post with NIP-18 q metadata, preserved through a
// repository read and NOT part of the original's comment thread.
func TestPost_CreateQuoteIsAnOrdinaryPostNotAnOriginalThreadComment(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newUser(t, net)

	var original post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{
		Content: "the quoted sentence", Tags: []string{"mycology"},
	}, &original)
	var quote post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{
		Content: "this adds my commentary", Tags: []string{"mycology"},
		QuoteID: original.Note.ID,
	}, &quote)

	if !quote.Published || quote.Note.Kind != post.Kind {
		t.Fatalf("quote = %+v, want an ordinary published kind-1 note", quote)
	}
	if quote.Note.QuoteID != original.Note.ID {
		t.Fatalf("quote id = %q, want %q", quote.Note.QuoteID, original.Note.ID)
	}
	if quote.Note.ReplyTo != nil {
		t.Fatalf("quote ReplyTo = %+v, want no thread parent", quote.Note.ReplyTo)
	}
	if len(net.OfKind(network.KindComment)) != 0 {
		t.Fatal("a quote must not create a thread comment")
	}

	var evtTags []string
	publishedID := ""
	for _, evt := range net.OfKind(post.Kind) {
		if evt.Content != quote.Note.Content {
			continue
		}
		if tag := evt.Tags.Find("q"); len(tag) >= 2 {
			evtTags = append(evtTags, tag[1])
		}
		publishedID = evt.ID
	}
	if publishedID != quote.Note.ID {
		t.Fatalf("published quote id = %q, want %q", publishedID, quote.Note.ID)
	}
	if len(evtTags) != 1 || evtTags[0] != original.Note.ID {
		t.Fatalf("published q tags = %v, want [%q]", evtTags, original.Note.ID)
	}

	// A repository reconstruction from the signed bytes retains the q
	// target too, so reopening the app does not turn it into a plain post.
	twice, err := alice.store.Notes().Get(context.Background(), quote.Note.ID)
	if err != nil {
		t.Fatal(err)
	}
	if twice.QuoteID != original.Note.ID {
		t.Fatalf("quote after repository read = %q, want %q", twice.QuoteID, original.Note.ID)
	}
	comments, err := alice.store.Notes().ListByRoot(context.Background(), original.Note.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, comment := range comments {
		if comment.ID == quote.Note.ID {
			t.Fatalf("quote appears in the source comment thread: %+v", comments)
		}
	}
}

func TestPost_CreateQuoteRequiresHeldPost(t *testing.T) {
	alice := newUser(t, enginetest.NewRecordingNet())
	// Exists validation cannot look up an arbitrary event ID, so quoting
	// a missing reference is an error rather than embedding ghost bytes.
	payload, err := json.Marshal(post.CreateRequest{
		Content: "dangling reference", Tags: []string{"test"},
		QuoteID: "0000000000000000000000000000000000000000000000000000000000000000",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := alice.engine.Handle(context.Background(), "post", "create", payload); err == nil {
		t.Fatal("an unheld quote target must be rejected")
	}
}
