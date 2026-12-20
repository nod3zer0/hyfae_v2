package circle_test

import (
	"context"
	"encoding/json"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/circle"
	postmod "nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

func TestCircle_OutboundSharingPolicyAndDestinations(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newUser(t, net)
	net.ArmBootBuffer()
	var source circle.CreateResponse
	alice.handle(t, "create", circle.CreateRequest{Name: "source", Invites: nil}, &source)
	var destination circle.CreateResponse
	alice.handle(t, "create", circle.CreateRequest{Name: "destination", Invites: nil}, &destination)
	if source.Circle.OutboundSharing != circle.OutboundDisabled {
		t.Fatalf("default outbound policy = %q", source.Circle.OutboundSharing)
	}
	var posted circle.PostResponse
	alice.handle(t, "post", circle.PostRequest{
		CircleID: source.Circle.CircleID, Content: "forward me", Tags: []string{"gardening"}, Lang: "en",
		Translations: []circle.PostTranslation{{Lang: "cs", Content: "přepošli"}},
	}, &posted)

	if _, err := alice.engine.Handle(context.Background(), "circle", "share", mustJSON(t, circle.ShareRequest{
		SourceCircleID: source.Circle.CircleID, PostID: posted.Post.ID,
		DestinationCircleID: destination.Circle.CircleID,
	})); err == nil {
		t.Fatal("share succeeded with default disabled policy")
	}

	alice.handle(t, "setOutboundSharing", circle.OutboundSharingRequest{
		CircleID: source.Circle.CircleID, OutboundSharing: circle.OutboundCircles,
	}, &circle.MutationResponse{})
	var shared circle.ShareResponse
	alice.handle(t, "share", circle.ShareRequest{
		SourceCircleID: source.Circle.CircleID, PostID: posted.Post.ID,
		DestinationCircleID: destination.Circle.CircleID,
	}, &shared)
	if shared.Post == nil || shared.Post.GroupID != destination.Circle.CircleID || shared.Post.Body != "forward me" {
		t.Fatalf("circle share = %+v", shared)
	}
	if len(shared.Post.Translations) != 1 || shared.Post.Translations[0].Content != "přepošli" {
		t.Fatalf("shared translations = %+v", shared.Post.Translations)
	}
	var openDestination circle.CreateResponse
	alice.handle(t, "create", circle.CreateRequest{Name: "open destination", Visibility: "public", Invites: nil}, &openDestination)
	if _, err := alice.engine.Handle(context.Background(), "circle", "share", mustJSON(t, circle.ShareRequest{
		SourceCircleID: source.Circle.CircleID, PostID: posted.Post.ID,
		DestinationCircleID: openDestination.Circle.CircleID,
	})); err == nil {
		t.Fatal("private post entered a public destination without public permission")
	}

	alice.handle(t, "setOutboundSharing", circle.OutboundSharingRequest{
		CircleID: source.Circle.CircleID, OutboundSharing: circle.OutboundPublic,
	}, &circle.MutationResponse{})
	var publicShare circle.ShareResponse
	alice.handle(t, "share", circle.ShareRequest{
		SourceCircleID: source.Circle.CircleID, PostID: posted.Post.ID,
	}, &publicShare)
	if publicShare.PublicPostID == "" || !publicShare.Published {
		t.Fatalf("public share = %+v", publicShare)
	}
	note, err := alice.store.Notes().Get(context.Background(), publicShare.PublicPostID)
	if err != nil || note.Content != "forward me" {
		t.Fatalf("public shared note = %+v, %v", note, err)
	}
	for _, tag := range note.ExtraTags {
		if len(tag) > 0 && (tag[0] == "d" || tag[0] == "h") {
			t.Fatalf("public share leaked circle metadata: %+v", note.ExtraTags)
		}
	}
	var openShare circle.ShareResponse
	alice.handle(t, "share", circle.ShareRequest{
		SourceCircleID: source.Circle.CircleID, PostID: posted.Post.ID,
		DestinationCircleID: openDestination.Circle.CircleID,
	}, &openShare)
	if openShare.Post == nil || openShare.Post.GroupID != openDestination.Circle.CircleID {
		t.Fatalf("public destination share = %+v", openShare)
	}

	var publicOriginal postmod.CreateResponse
	out, err := alice.engine.Handle(context.Background(), "post", "create", mustJSON(t, postmod.CreateRequest{
		Content: "public original", Tags: []string{"gardening"},
	}))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(out, &publicOriginal); err != nil {
		t.Fatal(err)
	}
	var forwarded circle.ShareResponse
	alice.handle(t, "share", circle.ShareRequest{
		PostID: publicOriginal.Note.ID, DestinationCircleID: destination.Circle.CircleID,
	}, &forwarded)
	if forwarded.Post == nil || forwarded.Post.Body != "public original" {
		t.Fatalf("public-to-circle share = %+v", forwarded)
	}
}

func TestCircle_ReplyAndMentionNotificationsRequireSubscription(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newUser(t, net)
	bob := newUser(t, net)
	net.ArmBootBuffer()
	var created circle.CreateResponse
	created = createWithWriters(t, net, alice, circle.CreateRequest{Name: "alerts"}, bob)
	deliverBuffered(t, net)
	net.ArmBootBuffer()
	var root circle.PostResponse
	bob.handle(t, "post", circle.PostRequest{
		CircleID: created.Circle.CircleID, Content: "root", MentionPubkeys: []string{bob.pubkey()},
	}, &root)
	deliverBuffered(t, net)
	if len(bob.notifier.All()) != 0 {
		t.Fatal("mention alerted before circle-replies subscription")
	}
	if err := bob.store.Retention().SubscribeNoticeInterest(context.Background(), struct {
		Kind  string `json:"kind"`
		Value string `json:"value"`
	}{Kind: network.NoticeScopeCircleReplies, Value: created.Circle.CircleID}, 1); err != nil {
		t.Fatal(err)
	}
	net.ArmBootBuffer()
	alice.handle(t, "comment", circle.PostRequest{
		CircleID: created.Circle.CircleID, ParentID: root.Post.ID, Content: "reply",
	}, &circle.PostResponse{})
	deliverBuffered(t, net)
	notifications := bob.notifier.All()
	if len(notifications) != 1 || notifications[0].Type != "circle.comment" {
		t.Fatalf("reply notifications = %+v", notifications)
	}
	net.ArmBootBuffer()
	alice.handle(t, "post", circle.PostRequest{
		CircleID: created.Circle.CircleID, Content: "mention", MentionPubkeys: []string{bob.pubkey()},
	}, &circle.PostResponse{})
	deliverBuffered(t, net)
	notifications = bob.notifier.All()
	if len(notifications) != 2 || notifications[1].Type != "circle.mentioned" {
		t.Fatalf("mention notifications = %+v", notifications)
	}
}
