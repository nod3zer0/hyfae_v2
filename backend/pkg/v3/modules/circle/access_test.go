package circle_test

import (
	"context"
	"fmt"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/circle"
)

func TestCircle_PublicReadRestrictedWriteAndRequest(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)
	net.ArmBootBuffer()
	var created circle.CreateResponse
	alice.handle(t, "create", circle.CreateRequest{Name: "public circle", Visibility: "public", Invites: nil}, &created)
	deliverBuffered(t, net)

	var carolList circle.ListResponse
	carol.handle(t, "list", circle.ListRequest{}, &carolList)
	if len(carolList.Circles) != 1 || carolList.Circles[0].Visibility != "public" {
		t.Fatalf("carol's public circle discovery = %+v", carolList.Circles)
	}
	var empty circle.FeedResponse
	carol.handle(t, "feed", circle.FeedRequest{CircleID: created.Circle.CircleID}, &empty)
	if len(empty.Posts) != 0 {
		t.Fatalf("new public feed = %+v", empty.Posts)
	}
	if _, err := carol.engine.Handle(context.Background(), "circle", "post", mustJSON(t, circle.PostRequest{
		CircleID: created.Circle.CircleID, Content: "not authorized", Tags: []string{"public"},
	})); err == nil {
		t.Fatal("nonmember wrote to public circle")
	}

	inviteAndAccept(t, net, alice, bob, created.Circle.CircleID, "writer")
	net.ArmBootBuffer()
	alice.handle(t, "post", circle.PostRequest{CircleID: created.Circle.CircleID, Content: "readable by everyone", Tags: []string{"public"}}, nil)
	deliverBuffered(t, net)
	var publicFeed circle.FeedResponse
	carol.handle(t, "feed", circle.FeedRequest{CircleID: created.Circle.CircleID}, &publicFeed)
	if len(publicFeed.Posts) != 1 || publicFeed.Posts[0].Body != "readable by everyone" {
		t.Fatalf("nonmember public feed = %+v", publicFeed.Posts)
	}

	net.ArmBootBuffer()
	var request circle.JoinRequest
	carol.handle(t, "requestMembership", circle.MembershipRequest{CircleID: created.Circle.CircleID, Role: "writer", Message: "let me write"}, &request)
	deliverBuffered(t, net)
	var state circle.MembershipStateResponse
	alice.handle(t, "membershipState", circle.MembershipStateRequest{}, &state)
	if len(state.Requests) != 1 || state.Requests[0].RequestID != request.RequestID {
		t.Fatalf("manager requests = %+v", state.Requests)
	}
	alice.handle(t, "reviewMembershipRequest", circle.ReviewMembershipRequest{RequestID: request.RequestID, Accept: true, Role: "writer"}, &circle.JoinRequest{})
	deliverBuffered(t, net)
	carol.handle(t, "comment", circle.PostRequest{CircleID: created.Circle.CircleID, ParentID: publicFeed.Posts[0].ID, Content: "now I can participate"}, &circle.PostResponse{})
	var aliceFeed circle.FeedResponse
	alice.handle(t, "feed", circle.FeedRequest{CircleID: created.Circle.CircleID}, &aliceFeed)
	if len(aliceFeed.Posts) != 2 || aliceFeed.Posts[1].ParentID != publicFeed.Posts[0].ID {
		t.Fatalf("public member comment = %+v", aliceFeed.Posts)
	}
}

func TestCircle_RolesAndMembershipManagers(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)
	net.ArmBootBuffer()
	var created circle.CreateResponse
	alice.handle(t, "create", circle.CreateRequest{Name: "roles", Invites: nil}, &created)
	inviteAndAccept(t, net, alice, bob, created.Circle.CircleID, "reader")

	if _, err := bob.engine.Handle(context.Background(), "circle", "post", mustJSON(t, circle.PostRequest{
		CircleID: created.Circle.CircleID, Content: "reader cannot write",
	})); err == nil {
		t.Fatal("reader wrote a post")
	}
	if _, err := bob.engine.Handle(context.Background(), "circle", "setRole", mustJSON(t, circle.MemberRequest{
		CircleID: created.Circle.CircleID, Pubkey: bob.pubkey(), Role: "writer",
	})); err == nil {
		t.Fatal("reader promoted itself")
	}
	alice.handle(t, "setRole", circle.MemberRequest{CircleID: created.Circle.CircleID, Pubkey: bob.pubkey(), Role: "writer"}, &circle.MutationResponse{})
	bob.handle(t, "post", circle.PostRequest{CircleID: created.Circle.CircleID, Content: "writer can write"}, &circle.PostResponse{})
	alice.handle(t, "setRole", circle.MemberRequest{CircleID: created.Circle.CircleID, Pubkey: bob.pubkey(), Role: "manager"}, &circle.MutationResponse{})
	inviteAndAccept(t, net, bob, carol, created.Circle.CircleID, "writer")
	var feed circle.FeedResponse
	carol.handle(t, "feed", circle.FeedRequest{CircleID: created.Circle.CircleID}, &feed)
	if len(feed.Posts) != 1 || feed.Posts[0].Body != "writer can write" {
		t.Fatalf("new manager's invitee feed = %+v", feed.Posts)
	}
}

func TestCircle_KeyRecoveryAndPolicyDoesNotRotate(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newUser(t, net)
	bob := newUser(t, net)
	net.ArmBootBuffer()
	created := createWithWriters(t, net, alice, circle.CreateRequest{Name: "recovery", PublicMailbox: new(false)}, bob)
	circleID := created.Circle.CircleID
	before := created.Circle
	alice.handle(t, "setOutboundSharing", circle.OutboundSharingRequest{CircleID: circleID, OutboundSharing: "circles"}, &circle.MutationResponse{})
	var afterPolicy circle.ListResponse
	alice.handle(t, "list", circle.ListRequest{}, &afterPolicy)
	if afterPolicy.Circles[0].KeyEpoch != before.KeyEpoch || afterPolicy.Circles[0].MembershipEpoch != before.MembershipEpoch {
		t.Fatalf("policy rotated access epochs: before=%+v after=%+v", before, afterPolicy.Circles[0])
	}

	if err := bob.store.Documents().Delete(context.Background(), circle.RosterNamespace+circleID, fmt.Sprintf("%s/key/%d", circleID, afterPolicy.Circles[0].KeyEpoch)); err != nil {
		t.Fatal(err)
	}
	var feed circle.FeedResponse
	bob.handle(t, "feed", circle.FeedRequest{CircleID: circleID}, &feed)
	if _, err := bob.store.Documents().Get(context.Background(), circle.RosterNamespace+circleID, fmt.Sprintf("%s/key/%d", circleID, afterPolicy.Circles[0].KeyEpoch)); err != nil {
		t.Fatalf("member-to-member key recovery failed: %v", err)
	}

	alice.handle(t, "removeMember", circle.MemberRequest{CircleID: circleID, Pubkey: bob.pubkey()}, &circle.MutationResponse{})
	if _, err := bob.engine.Handle(context.Background(), "circle", "requestKey", mustJSON(t, circle.KeyRequest{
		CircleID: circleID, Epoch: afterPolicy.Circles[0].KeyEpoch,
	})); err == nil {
		t.Fatal("removed member could request a historical key")
	}
}
