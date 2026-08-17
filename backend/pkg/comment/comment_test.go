package comment

import (
	"testing"

	"github.com/nbd-wtf/go-nostr"
)

func TestBuildParseComment_TopLevel(t *testing.T) {
	c := Comment{
		RootEventID:   "mr-event-id",
		RootKind:      818,
		RootAuthorPub: "proposer-pub",
		Content:       "Have you considered citing a primary source here?",
	}
	evt := BuildComment(c)
	evt.PubKey = "commenter-pub"
	evt.ID = "comment-event-id"

	got, err := ParseComment(&evt)
	if err != nil {
		t.Fatalf("ParseComment: %v", err)
	}
	if got.RootEventID != c.RootEventID {
		t.Errorf("RootEventID = %q, want %q", got.RootEventID, c.RootEventID)
	}
	if got.RootKind != c.RootKind {
		t.Errorf("RootKind = %d, want %d", got.RootKind, c.RootKind)
	}
	if got.RootAuthorPub != c.RootAuthorPub {
		t.Errorf("RootAuthorPub = %q, want %q", got.RootAuthorPub, c.RootAuthorPub)
	}
	if got.Content != c.Content {
		t.Errorf("Content = %q, want %q", got.Content, c.Content)
	}
	if got.AuthorPub != "commenter-pub" {
		t.Errorf("AuthorPub = %q, want %q", got.AuthorPub, "commenter-pub")
	}
	// A top-level comment's parent defaults to the root.
	if got.ParentEventID != c.RootEventID {
		t.Errorf("ParentEventID = %q, want root %q", got.ParentEventID, c.RootEventID)
	}
	if got.ParentAuthorPub != c.RootAuthorPub {
		t.Errorf("ParentAuthorPub = %q, want root %q", got.ParentAuthorPub, c.RootAuthorPub)
	}
}

func TestBuildParseComment_ThreadedReply(t *testing.T) {
	c := Comment{
		RootEventID:     "mr-event-id",
		RootKind:        818,
		RootAuthorPub:   "proposer-pub",
		ParentEventID:   "first-comment-id",
		ParentAuthorPub: "first-commenter-pub",
		Content:         "Good point, I'll add one.",
	}
	evt := BuildComment(c)
	evt.PubKey = "second-commenter-pub"
	evt.ID = "reply-event-id"

	got, err := ParseComment(&evt)
	if err != nil {
		t.Fatalf("ParseComment: %v", err)
	}
	if got.ParentEventID != "first-comment-id" {
		t.Errorf("ParentEventID = %q, want %q", got.ParentEventID, "first-comment-id")
	}
	if got.ParentAuthorPub != "first-commenter-pub" {
		t.Errorf("ParentAuthorPub = %q, want %q", got.ParentAuthorPub, "first-commenter-pub")
	}
	// Root fields still point at the original root, not the parent.
	if got.RootEventID != "mr-event-id" {
		t.Errorf("RootEventID = %q, want %q", got.RootEventID, "mr-event-id")
	}
}

func TestParseComment_WrongKind(t *testing.T) {
	evt := nostr.Event{Kind: 1, Tags: nostr.Tags{{"E", "mr-event-id"}}}
	if _, err := ParseComment(&evt); err == nil {
		t.Fatal("expected error for wrong kind")
	}
}

func TestParseComment_MissingRoot(t *testing.T) {
	evt := nostr.Event{Kind: KindComment, Tags: nostr.Tags{{"K", "818"}, {"P", "proposer-pub"}}}
	if _, err := ParseComment(&evt); err == nil {
		t.Fatal("expected error for missing E (root event) tag")
	}
}
