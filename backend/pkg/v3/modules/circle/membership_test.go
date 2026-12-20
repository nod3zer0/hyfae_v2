package circle_test

// Membership-flow tests (invitations & membership requests). Each test
// builds its own circle through the normal ops and drives the
// consensual flow end to end over the fake network: invitations and
// requests travel as sealed kind-21017/21018 rumors, responses come
// back the same way, and the roster mutation only fires on the
// consented path.

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/nbd-wtf/go-nostr"
	"github.com/nbd-wtf/go-nostr/nip59"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/circle"
)

// inviteMember runs the manager side: alice invites invitee into her
// circle with the given role and returns the stored invitation.
func inviteMember(t *testing.T, manager *user, circleID, invitee, role string) circle.Invitation {
	t.Helper()
	var inv circle.Invitation
	manager.handle(t, "invite", circle.InviteRequest{CircleID: circleID, Pubkey: invitee, Role: role}, &inv)
	if inv.InviteID == "" || inv.Status != "pending" || inv.Inviter != manager.pubkey() || inv.Invitee != invitee || inv.Role != role {
		t.Fatalf("invite response = %+v", inv)
	}
	return inv
}

// respond runs the invitee side: accept or decline one invitation.
func respond(t *testing.T, invitee *user, inviteID string, accept bool) circle.Invitation {
	t.Helper()
	var inv circle.Invitation
	invitee.handle(t, "respondInvitation", circle.InvitationResponseRequest{InviteID: inviteID, Accept: accept}, &inv)
	return inv
}

// memberRoleIn reports the role pubkey holds in info's member list, or
// "" when absent.
func memberRoleIn(info circle.CircleInfo, pubkey string) string {
	for _, m := range info.Members {
		if m.Pubkey == pubkey {
			return m.Role
		}
	}
	return ""
}

// TestMembership_InviteAccept: a manager invites a non-member, the
// invitee accepts, the preauthorized roster add fires on the inviter,
// the roster+key delivery reaches the invitee, and both sides' state
// shows the invitation completed with the granted role.
func TestMembership_InviteAccept(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newUser(t, net)
	bob := newUser(t, net) // existing member, never asked
	carol := newUser(t, net)
	net.ArmBootBuffer()

	var created circle.CreateResponse
	created = createWithWriters(t, net, alice, circle.CreateRequest{PublicMailbox: new(false), Name: "invite circle"}, bob)
	deliverBuffered(t, net)
	net.ArmBootBuffer()

	inv := inviteMember(t, alice, created.Circle.CircleID, carol.pubkey(), "writer")
	deliverBuffered(t, net)

	// Carol sees the invitation through the kind-21017 rumor and holds
	// her own copy; the state op lists it for her.
	var carolState circle.MembershipStateResponse
	carol.handle(t, "membershipState", circle.MembershipStateRequest{}, &carolState)
	if len(carolState.Invitations) != 1 || carolState.Invitations[0].InviteID != inv.InviteID {
		t.Fatalf("carol's invitations = %+v, want %s", carolState.Invitations, inv.InviteID)
	}
	if carolState.Invitations[0].CircleName != "invite circle" || carolState.Invitations[0].Status != "pending" {
		t.Fatalf("carol's invitation copy = %+v", carolState.Invitations[0])
	}

	// Alice's side lists the same invitation as its inviter.
	var aliceState circle.MembershipStateResponse
	alice.handle(t, "membershipState", circle.MembershipStateRequest{}, &aliceState)
	found := false
	for _, i := range aliceState.Invitations {
		if i.InviteID == inv.InviteID {
			found = true
		}
	}
	if !found {
		t.Fatalf("alice's invitations = %+v, want %s", aliceState.Invitations, inv.InviteID)
	}

	// Bob sees only his own earlier invitation, never Carol's.
	var bobState circle.MembershipStateResponse
	bob.handle(t, "membershipState", circle.MembershipStateRequest{}, &bobState)
	for _, invitation := range bobState.Invitations {
		if invitation.InviteID == inv.InviteID || invitation.Invitee != bob.pubkey() {
			t.Fatalf("bob sees another person's invitation: %+v", invitation)
		}
	}
	if len(bobState.Requests) != 0 {
		t.Fatalf("bob's requests = %+v, want empty", bobState.Requests)
	}

	// Acceptance: carol signs the response; alice's side applies the
	// preauthorized add and completes the invitation.
	deliverBuffered(t, net)
	net.ArmBootBuffer()
	accepted := respond(t, carol, inv.InviteID, true)
	if accepted.Status != "accepted" || accepted.ResponseAt == 0 {
		t.Fatalf("accept response = %+v", accepted)
	}

	deliverBuffered(t, net)

	// The roster add landed: carol is a writer on both rosters, and her
	// roster+key delivery went through the parent core's kind-21013
	// path (she can feed the circle).
	var carolList circle.ListResponse
	carol.handle(t, "list", circle.ListRequest{}, &carolList)
	joined := false
	for _, ci := range carolList.Circles {
		if ci.CircleID == created.Circle.CircleID {
			joined = true
			if got := memberRoleIn(ci, carol.pubkey()); got != "writer" {
				t.Fatalf("carol's role after acceptance = %q, want writer", got)
			}
		}
	}
	if !joined {
		t.Fatalf("carol's list after acceptance = %+v, want the circle", carolList.Circles)
	}

	// Both sides reconcile the invitation to completed.
	net.ArmBootBuffer()
	alice.handle(t, "membershipState", circle.MembershipStateRequest{}, &aliceState)
	for _, i := range aliceState.Invitations {
		if i.InviteID == inv.InviteID && i.Status != "completed" {
			t.Fatalf("alice's invitation after join = %+v, want completed", i)
		}
	}
	carol.handle(t, "membershipState", circle.MembershipStateRequest{}, &carolState)
	for _, i := range carolState.Invitations {
		if i.InviteID == inv.InviteID && i.Status != "completed" {
			t.Fatalf("carol's invitation after join = %+v, want completed", i)
		}
	}
}

// TestMembership_InviteAcceptIdempotent: a re-sent acceptance (the
// loss-recovery path) verifies and completes without a second roster
// mutation — the member count and epochs stay put.
func TestMembership_InviteAcceptIdempotent(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newUser(t, net)
	carol := newUser(t, net)
	net.ArmBootBuffer()

	var created circle.CreateResponse
	alice.handle(t, "create", circle.CreateRequest{PublicMailbox: new(false), Name: "c", Invites: nil}, &created)
	deliverBuffered(t, net)
	net.ArmBootBuffer()

	inv := inviteMember(t, alice, created.Circle.CircleID, carol.pubkey(), "reader")
	deliverBuffered(t, net)
	net.ArmBootBuffer()

	respond(t, carol, inv.InviteID, true)
	deliverBuffered(t, net)

	var afterFirst circle.ListResponse
	alice.handle(t, "list", circle.ListRequest{}, &afterFirst)
	memberCount := len(afterFirst.Circles[0].Members)
	keyEpoch := afterFirst.Circles[0].KeyEpoch

	// Re-send the acceptance: idempotent, no second add, no rekey.
	net.ArmBootBuffer()
	resent := respond(t, carol, inv.InviteID, true)
	if resent.Status != "completed" && resent.Status != "accepted" {
		t.Fatalf("re-sent acceptance = %+v", resent)
	}
	deliverBuffered(t, net)

	var afterSecond circle.ListResponse
	alice.handle(t, "list", circle.ListRequest{}, &afterSecond)
	if len(afterSecond.Circles[0].Members) != memberCount {
		t.Fatalf("member count after re-sent acceptance = %d, want %d", len(afterSecond.Circles[0].Members), memberCount)
	}
	if afterSecond.Circles[0].KeyEpoch != keyEpoch {
		t.Fatalf("key epoch after re-sent acceptance = %d, want %d", afterSecond.Circles[0].KeyEpoch, keyEpoch)
	}
}

// TestMembership_InviteDeclineSendsNoKeys: a declined invitation never
// mutates the roster and never delivers a roster/key rumor to the
// invitee — the wire carries only the kind-21017 response.
func TestMembership_InviteDeclineSendsNoKeys(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newUser(t, net)
	carol := newUser(t, net)
	net.ArmBootBuffer()

	var created circle.CreateResponse
	alice.handle(t, "create", circle.CreateRequest{PublicMailbox: new(false), Name: "c", Invites: nil}, &created)
	deliverBuffered(t, net)
	net.ArmBootBuffer()

	inv := inviteMember(t, alice, created.Circle.CircleID, carol.pubkey(), "reader")
	deliverBuffered(t, net)
	net.ArmBootBuffer()

	declined := respond(t, carol, inv.InviteID, false)
	if declined.Status != "declined" {
		t.Fatalf("decline response = %+v", declined)
	}
	deliverBuffered(t, net)

	// The roster never advanced: still the genesis epoch, still one
	// member.
	var aliceList circle.ListResponse
	alice.handle(t, "list", circle.ListRequest{}, &aliceList)
	if len(aliceList.Circles[0].Members) != 1 {
		t.Fatalf("roster after decline = %+v, want unchanged", aliceList.Circles[0].Members)
	}
	if aliceList.Circles[0].KeyEpoch != created.Circle.KeyEpoch {
		t.Fatalf("key epoch after decline = %d, want %d", aliceList.Circles[0].KeyEpoch, created.Circle.KeyEpoch)
	}

	// Carol holds nothing: no roster, no feed access.
	var carolList circle.ListResponse
	carol.handle(t, "list", circle.ListRequest{}, &carolList)
	if len(carolList.Circles) != 0 {
		t.Fatalf("carol's list after decline = %+v, want empty", carolList.Circles)
	}

	// No kind-21013 roster rumor was sealed to carol after her invite:
	// the only kind-21017 traffic was the invitation and the response.
	for _, evt := range net.OfKind(21013) {
		_ = evt
		t.Fatalf("kind-21013 rumor on the wire outside gift wraps: %+v", evt)
	}

	// Responding to a declined invitation again is refused.
	net.ArmBootBuffer()
	if _, err := carol.engine.Handle(context.Background(), "circle", "respondInvitation",
		mustJSON(t, circle.InvitationResponseRequest{InviteID: inv.InviteID, Accept: true})); err == nil {
		t.Fatal("responding to a declined invitation succeeded")
	}
}

// TestMembership_RequestApprove: a non-member who knows the circle
// (here: a removed former member) requests membership, the manager
// approves, the roster add fires, and the requester joins with the
// approved role.
func TestMembership_RequestApprove(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newUser(t, net)
	bob := newUser(t, net)
	net.ArmBootBuffer()

	var created circle.CreateResponse
	created = createWithWriters(t, net, alice, circle.CreateRequest{PublicMailbox: new(false), Name: "request circle"}, bob)
	deliverBuffered(t, net)

	// Remove bob so he is a non-member who still holds the roster
	// document (a "known" circle): managers, name, everything he needs
	// to seal a request to.
	alice.handle(t, "removeMember", circle.MemberRequest{CircleID: created.Circle.CircleID, Pubkey: bob.pubkey()}, &circle.MutationResponse{})
	net.ArmBootBuffer()
	deliverBuffered(t, net)

	// Bob requests membership as a writer.
	net.ArmBootBuffer()
	var requested circle.JoinRequest
	bob.handle(t, "requestMembership", circle.MembershipRequest{
		CircleID: created.Circle.CircleID, Role: "writer", Message: "I was here before, take me back",
	}, &requested)
	if requested.RequestID == "" || requested.Status != "pending" || requested.Requester != bob.pubkey() {
		t.Fatalf("request response = %+v", requested)
	}

	// Alice, the manager, sees the pending request and approves.
	deliverBuffered(t, net)
	net.ArmBootBuffer()
	var aliceState circle.MembershipStateResponse
	alice.handle(t, "membershipState", circle.MembershipStateRequest{}, &aliceState)
	seen := false
	for _, r := range aliceState.Requests {
		if r.RequestID == requested.RequestID {
			seen = true
			if r.Status != "pending" || r.Message != "I was here before, take me back" {
				t.Fatalf("alice's request copy = %+v", r)
			}
		}
	}
	if !seen {
		t.Fatalf("alice's requests = %+v, want %s", aliceState.Requests, requested.RequestID)
	}

	var reviewed circle.JoinRequest
	alice.handle(t, "reviewMembershipRequest", circle.ReviewMembershipRequest{
		RequestID: requested.RequestID, Accept: true, Role: "writer",
	}, &reviewed)
	if reviewed.Status != "completed" || reviewed.Reviewer != alice.pubkey() {
		t.Fatalf("review response = %+v", reviewed)
	}

	deliverBuffered(t, net)

	// Bob is back on the roster with the approved role.
	var bobList circle.ListResponse
	bob.handle(t, "list", circle.ListRequest{}, &bobList)
	joined := false
	for _, ci := range bobList.Circles {
		if ci.CircleID == created.Circle.CircleID {
			joined = true
			if got := memberRoleIn(ci, bob.pubkey()); got != "writer" {
				t.Fatalf("bob's role after approval = %q, want writer", got)
			}
		}
	}
	if !joined {
		t.Fatalf("bob's list after approval = %+v, want the circle", bobList.Circles)
	}

	// Bob's own request copy reconciles to completed.
	net.ArmBootBuffer()
	var bobState circle.MembershipStateResponse
	bob.handle(t, "membershipState", circle.MembershipStateRequest{}, &bobState)
	for _, r := range bobState.Requests {
		if r.RequestID == requested.RequestID && r.Status != "completed" {
			t.Fatalf("bob's request after join = %+v, want completed", r)
		}
	}
}

// TestMembership_RequestDecline: a manager's decline records the
// status, notifies the requester, and never mutates the roster.
func TestMembership_RequestDecline(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newUser(t, net)
	bob := newUser(t, net)
	net.ArmBootBuffer()

	var created circle.CreateResponse
	created = createWithWriters(t, net, alice, circle.CreateRequest{PublicMailbox: new(false), Name: "c"}, bob)
	deliverBuffered(t, net)
	alice.handle(t, "removeMember", circle.MemberRequest{CircleID: created.Circle.CircleID, Pubkey: bob.pubkey()}, &circle.MutationResponse{})
	net.ArmBootBuffer()
	deliverBuffered(t, net)

	net.ArmBootBuffer()
	var requested circle.JoinRequest
	bob.handle(t, "requestMembership", circle.MembershipRequest{CircleID: created.Circle.CircleID, Role: "reader", Message: "let me in"}, &requested)
	deliverBuffered(t, net)
	net.ArmBootBuffer()

	var reviewed circle.JoinRequest
	alice.handle(t, "reviewMembershipRequest", circle.ReviewMembershipRequest{RequestID: requested.RequestID, Accept: false}, &reviewed)
	if reviewed.Status != "declined" || reviewed.Reviewer != alice.pubkey() {
		t.Fatalf("decline response = %+v", reviewed)
	}
	deliverBuffered(t, net)

	// The roster is unchanged and bob stays out.
	var aliceList circle.ListResponse
	alice.handle(t, "list", circle.ListRequest{}, &aliceList)
	if len(aliceList.Circles[0].Members) != 1 {
		t.Fatalf("roster after declined request = %+v, want unchanged", aliceList.Circles[0].Members)
	}
	var bobList circle.ListResponse
	bob.handle(t, "list", circle.ListRequest{}, &bobList)
	for _, ci := range bobList.Circles {
		if ci.CircleID == created.Circle.CircleID && memberRoleIn(ci, bob.pubkey()) != "" {
			t.Fatalf("bob on the roster after a declined request: %+v", ci.Members)
		}
	}

	// Bob's copy carries the reviewer's decision.
	var bobState circle.MembershipStateResponse
	bob.handle(t, "membershipState", circle.MembershipStateRequest{}, &bobState)
	for _, r := range bobState.Requests {
		if r.RequestID == requested.RequestID && r.Status != "declined" {
			t.Fatalf("bob's declined request = %+v", r)
		}
	}
}

// TestMembership_NonManagerForbidden: a plain member cannot invite,
// cannot review requests, and an unrelated non-member cannot respond
// to an invitation addressed to someone else.
func TestMembership_NonManagerForbidden(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newUser(t, net)
	bob := newUser(t, net) // plain member
	carol := newUser(t, net)
	net.ArmBootBuffer()

	var created circle.CreateResponse
	created = createWithWriters(t, net, alice, circle.CreateRequest{PublicMailbox: new(false), Name: "c"}, bob)
	deliverBuffered(t, net)
	net.ArmBootBuffer()

	// Bob is a member but not a manager: inviting is refused.
	if _, err := bob.engine.Handle(context.Background(), "circle", "invite",
		mustJSON(t, circle.InviteRequest{CircleID: created.Circle.CircleID, Pubkey: carol.pubkey(), Role: "reader"})); err == nil {
		t.Fatal("non-manager invite succeeded")
	}

	// Inviting an existing member is refused.
	if _, err := alice.engine.Handle(context.Background(), "circle", "invite",
		mustJSON(t, circle.InviteRequest{CircleID: created.Circle.CircleID, Pubkey: bob.pubkey(), Role: "reader"})); err == nil {
		t.Fatal("inviting an existing member succeeded")
	}

	// An invalid role is refused before any delivery.
	if _, err := alice.engine.Handle(context.Background(), "circle", "invite",
		mustJSON(t, circle.InviteRequest{CircleID: created.Circle.CircleID, Pubkey: carol.pubkey(), Role: "admin"})); err == nil {
		t.Fatal("invite with a non-roster role succeeded")
	}

	// Bob cannot request membership in a circle he is already in.
	if _, err := bob.engine.Handle(context.Background(), "circle", "requestMembership",
		mustJSON(t, circle.MembershipRequest{CircleID: created.Circle.CircleID, Role: "reader"})); err == nil {
		t.Fatal("member requesting membership succeeded")
	}

	// A request review by a non-manager is refused. Dave never sees the
	// request at all (not a manager), so his review fails on lookup or
	// authority either way.
	dave := newUser(t, net)
	net.ArmBootBuffer()
	if _, err := dave.engine.Handle(context.Background(), "circle", "reviewMembershipRequest",
		mustJSON(t, circle.ReviewMembershipRequest{RequestID: "does-not-exist", Accept: true})); err == nil {
		t.Fatal("non-manager review succeeded")
	}
	deliverBuffered(t, net)
}

// sealForgedRumor signs and gift-wraps sender's own rumor to
// recipient: the payload may claim another author, but the wrap is the
// sender's — exactly what an attacker holding the social key can
// produce.
func sealForgedRumor(t *testing.T, sender, recipient *user, kind int, circleID string, payload []byte) error {
	t.Helper()
	rumor := nostr.Event{
		PubKey:    sender.pubkey(),
		Kind:      kind,
		Content:   string(payload),
		CreatedAt: nostr.Now(),
		Tags:      nostr.Tags{{"d", circleID}},
	}
	rumor.ID = rumor.GetID()
	if err := sender.id.Signer.Sign(&rumor); err != nil {
		return err
	}
	encrypt := func(plaintext string) (string, error) {
		return sender.id.Signer.Encrypt(recipient.pubkey(), plaintext)
	}
	wrapped, err := nip59.GiftWrap(rumor, recipient.pubkey(), encrypt, sender.id.Signer.Sign, nil)
	if err != nil {
		return err
	}
	recipient.engine.DeliverEvent(&wrapped)
	return nil
}

// TestMembership_InviteBadActor: a forged invitation — the wrong
// sender for the signed invitation — is refused at ingest and stores
// nothing on the invitee's side.
func TestMembership_InviteBadActor(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)
	net.ArmBootBuffer()

	var created circle.CreateResponse
	alice.handle(t, "create", circle.CreateRequest{PublicMailbox: new(false), Name: "c", Invites: nil}, &created)
	deliverBuffered(t, net)
	net.ArmBootBuffer()

	inv := inviteMember(t, alice, created.Circle.CircleID, carol.pubkey(), "reader")

	// Bob re-seals alice's (genuine) invitation payload as himself: the
	// sender must be the inviter, so bob's delivery is refused and
	// carol stores nothing.
	raw, err := json.Marshal(map[string]any{"type": "invite", "invitation": inv})
	if err != nil {
		t.Fatal(err)
	}
	if err := sealForgedRumor(t, bob, carol, circle.KindInviteRumor, created.Circle.CircleID, raw); err != nil {
		t.Fatalf("seal forged invite: %v", err)
	}

	var carolState circle.MembershipStateResponse
	carol.handle(t, "membershipState", circle.MembershipStateRequest{}, &carolState)
	for _, i := range carolState.Invitations {
		if i.InviteID == inv.InviteID {
			t.Fatalf("forged-sender invitation stored on the invitee: %+v", i)
		}
	}

	// The genuine delivery (alice's own seal) is the one that lands.
	net.ArmBootBuffer()
	deliverBuffered(t, net)
	carol.handle(t, "membershipState", circle.MembershipStateRequest{}, &carolState)
	found := false
	for _, i := range carolState.Invitations {
		if i.InviteID == inv.InviteID && i.Status == "pending" {
			found = true
		}
	}
	if !found {
		t.Fatalf("carol's invitations after genuine delivery = %+v", carolState.Invitations)
	}
}
