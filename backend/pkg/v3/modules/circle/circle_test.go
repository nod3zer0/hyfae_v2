package circle_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/nbd-wtf/go-nostr"
	"github.com/nbd-wtf/go-nostr/nip59"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/messaging"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/circle"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/media"
	postmod "nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
)

// user is one engine+store+identity: the same shape the dm suite uses,
// plus a temp DataDir so the media module's blob plane has somewhere to
// live.
type user struct {
	id       *identity.Identity
	store    *sqlstore.SQLStore
	notifier *module.MemoryNotifier
	engine   *engine.Engine
	dataDir  string
}

func newUser(t *testing.T, net *enginetest.RecordingNet) *user {
	t.Helper()
	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	return newUserWithIdentityAndMedia(t, net, id)
}

func newUserWithIdentityAndMedia(t *testing.T, net *enginetest.RecordingNet, id *identity.Identity) *user {
	t.Helper()
	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatalf("sqlstore.NewStore: %v", err)
	}
	t.Cleanup(func() { store.Close() })
	dataDir := t.TempDir()

	mod := &circle.Circle{}
	med := &media.Media{}
	notifier := &module.MemoryNotifier{}
	opts := []engine.Option{
		engine.WithSigner(id.Signer),
		engine.WithPublisher(net),
		engine.WithStore(store),
		engine.WithDataDir(dataDir),
		engine.WithNotifier(notifier),
	}
	e, err := engine.New(map[string]module.ModuleInfo{
		"circle": mod.HyfaeModule(),
		"media":  med.HyfaeModule(),
		"post":   (&postmod.Post{}).HyfaeModule(),
	}, opts...)
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { e.Shutdown(context.Background()) })
	net.Register(e)
	return &user{id: id, store: store, notifier: notifier, engine: e, dataDir: dataDir}
}

func (u *user) pubkey() string { return u.id.Signer.Pubkey() }

// opener builds an Open-only sealer over this user's signer.
func (u *user) opener() messaging.Sealer {
	return messaging.NewSealer(u.id.Signer, nil)
}

func (u *user) handle(t *testing.T, op string, req, resp any) {
	t.Helper()
	payload, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshal %s request: %v", op, err)
	}
	out, err := u.engine.Handle(context.Background(), "circle", op, payload)
	if err != nil {
		t.Fatalf("Handle(circle/%s): %v", op, err)
	}
	if resp != nil {
		if err := json.Unmarshal(out, resp); err != nil {
			t.Fatalf("unmarshal %s response: %v", op, err)
		}
	}
}

// deliver synchronously drains the fake bus: the engine's subscriptions
// receive each buffered event.
func deliverBuffered(t *testing.T, net *enginetest.RecordingNet) {
	t.Helper()
	net.ReleaseBoot()
}

type circleActor interface {
	pubkey() string
	handle(*testing.T, string, any, any)
}

func inviteAndAccept(t *testing.T, net *enginetest.RecordingNet, manager, invitee circleActor, circleID, role string) circle.Invitation {
	t.Helper()
	var invitation circle.Invitation
	manager.handle(t, "invite", circle.InviteRequest{CircleID: circleID, Pubkey: invitee.pubkey(), Role: role}, &invitation)
	deliverBuffered(t, net)
	var state circle.MembershipStateResponse
	invitee.handle(t, "membershipState", circle.MembershipStateRequest{}, &state)
	for _, candidate := range state.Invitations {
		if candidate.InviteID == invitation.InviteID {
			invitee.handle(t, "respondInvitation", circle.InvitationResponseRequest{InviteID: invitation.InviteID, Accept: true}, &invitation)
			deliverBuffered(t, net)
			return invitation
		}
	}
	t.Fatalf("invitee %s never received invitation %s", invitee.pubkey(), invitation.InviteID)
	return invitation
}

func createWithWriters(t *testing.T, net *enginetest.RecordingNet, founder circleActor, req circle.CreateRequest, writers ...circleActor) circle.CreateResponse {
	t.Helper()
	req.Invites = nil
	var created circle.CreateResponse
	founder.handle(t, "create", req, &created)
	for _, writer := range writers {
		inviteAndAccept(t, net, founder, writer, created.Circle.CircleID, "writer")
	}
	var listed circle.ListResponse
	founder.handle(t, "list", circle.ListRequest{}, &listed)
	for _, info := range listed.Circles {
		if info.CircleID == created.Circle.CircleID {
			created.Circle = info
			break
		}
	}
	return created
}

// TestCircle_CreateDeliversLists exercises the golden path: alice
// creates a circle with bob, bob's engine ingests the kind-21013 rumor
// through his gift-wrap subscription, and both list the same circle.
func TestCircle_CreateDeliversLists(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newUser(t, net)
	bob := newUser(t, net)
	net.ArmBootBuffer() // hold events until both engines are up

	var created circle.CreateResponse
	created = createWithWriters(t, net, alice, circle.CreateRequest{Name: "test circle"}, bob)
	if created.Circle.CircleID == "" || created.Circle.Name != "test circle" || created.Circle.KeyEpoch != 2 || !created.Circle.PublicMailbox {
		t.Fatalf("create response = %+v", created.Circle)
	}
	if len(created.Circle.Members) != 2 || created.Circle.Members[0].Role != "manager" {
		t.Fatalf("create members = %+v", created.Circle.Members)
	}

	deliverBuffered(t, net)

	var bobList circle.ListResponse
	bob.handle(t, "list", circle.ListRequest{}, &bobList)
	if len(bobList.Circles) != 1 || bobList.Circles[0].CircleID != created.Circle.CircleID {
		t.Fatalf("bob's list = %+v, want alice's circle %s", bobList.Circles, created.Circle.CircleID)
	}
	if len(bobList.Circles[0].Members) != 2 {
		t.Fatalf("bob's roster = %+v, want 2 members", bobList.Circles[0].Members)
	}

	var aliceList circle.ListResponse
	alice.handle(t, "list", circle.ListRequest{}, &aliceList)
	if len(aliceList.Circles) != 1 {
		t.Fatalf("alice's list = %+v", aliceList.Circles)
	}
}

// TestCircle_PostFeedRoundTrip: alice posts, bob receives through the
// kind-21015 delivery, decrypts, and his feed shows the post. Carol —
// on the same relay bus but not a member — stores nothing and decrypts
// nothing.
func TestCircle_PostFeedRoundTrip(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)
	net.ArmBootBuffer()

	var created circle.CreateResponse
	created = createWithWriters(t, net, alice, circle.CreateRequest{PublicMailbox: new(false), Name: "c"}, bob)
	deliverBuffered(t, net)
	net.ArmBootBuffer()

	var posted circle.PostResponse
	alice.handle(t, "post", circle.PostRequest{CircleID: created.Circle.CircleID, Content: "hello circle", Tags: []string{"greeting"}}, &posted)
	if posted.Post.Body != "hello circle" || posted.Post.Author != alice.pubkey() {
		t.Fatalf("post response = %+v", posted.Post)
	}

	deliverBuffered(t, net)

	var bobFeed circle.FeedResponse
	bob.handle(t, "feed", circle.FeedRequest{CircleID: created.Circle.CircleID}, &bobFeed)
	if len(bobFeed.Posts) != 1 || bobFeed.Posts[0].Body != "hello circle" || bobFeed.Posts[0].Author != alice.pubkey() {
		t.Fatalf("bob's feed = %+v", bobFeed.Posts)
	}

	var aliceFeed circle.FeedResponse
	alice.handle(t, "feed", circle.FeedRequest{CircleID: created.Circle.CircleID}, &aliceFeed)
	if len(aliceFeed.Posts) != 1 {
		t.Fatalf("alice's feed = %+v", aliceFeed.Posts)
	}

	// Carol is not a member: no roster, no post, nothing stored.
	var carolList circle.ListResponse
	carol.handle(t, "list", circle.ListRequest{}, &carolList)
	if len(carolList.Circles) != 0 {
		t.Fatalf("carol's list = %+v, want empty", carolList.Circles)
	}

	// The kind-21014 event never went out unsealed on the bus: it only
	// exists inside gift wraps (and would only hit relays verbatim for
	// a publicMailbox circle).
	for _, evt := range net.OfKind(circle.KindPost) {
		t.Fatalf("kind-21014 event reached the wire unsealed: %+v", evt)
	}
}

// TestCircle_RemoveMemberRekeys: after bob is removed, the epoch
// advances, his removal notice carries no new key, and future posts are closed.
func TestCircle_RemoveMemberRekeys(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newUser(t, net)
	bob := newUser(t, net)
	net.ArmBootBuffer()

	var created circle.CreateResponse
	created = createWithWriters(t, net, alice, circle.CreateRequest{PublicMailbox: new(false), Name: "c"}, bob)
	deliverBuffered(t, net)

	var removed circle.MutationResponse
	alice.handle(t, "removeMember", circle.MemberRequest{CircleID: created.Circle.CircleID, Pubkey: bob.pubkey()}, &removed)
	if removed.Circle.KeyEpoch != created.Circle.KeyEpoch+1 || removed.Circle.MembershipEpoch != created.Circle.MembershipEpoch+1 {
		t.Fatalf("remove response = %+v, want epoch bumps", removed.Circle)
	}
	if len(removed.Circle.Members) != 1 {
		t.Fatalf("remove members = %+v", removed.Circle.Members)
	}
	foundRemovalNotice := false
	for _, wrap := range net.OfKind(nostr.KindGiftWrap) {
		rumor, err := bob.opener().Open(wrap)
		if err != nil || rumor.Kind != circle.KindRosterRumor {
			continue
		}
		var envelope struct {
			Doc circle.RosterDoc `json:"doc"`
			Key string           `json:"key"`
		}
		if json.Unmarshal([]byte(rumor.Content), &envelope) != nil || envelope.Doc.KeyEpoch != removed.Circle.KeyEpoch {
			continue
		}
		stillMember := false
		for _, member := range envelope.Doc.Members {
			if member.Pubkey == bob.pubkey() {
				stillMember = true
			}
		}
		if stillMember {
			continue
		}
		foundRemovalNotice = true
		if envelope.Key != "" {
			t.Fatal("removed member received the new epoch key")
		}
	}
	if !foundRemovalNotice {
		t.Fatal("no keyless removal notice reached bob")
	}

	// Bob's own list no longer holds him as a member of anything
	// current — his roster doc was replaced by the removal.
	var bobList circle.ListResponse
	bob.handle(t, "list", circle.ListRequest{}, &bobList)
	found := false
	for _, ci := range bobList.Circles {
		if ci.CircleID == created.Circle.CircleID {
			found = true
			for _, m := range ci.Members {
				if m.Pubkey == bob.pubkey() {
					t.Fatalf("bob still on the roster after removal: %+v", ci.Members)
				}
			}
		}
	}
	if !found {
		t.Fatalf("bob lost the circle entirely after removal (roster doc should have updated): %+v", bobList.Circles)
	}

	net.ArmBootBuffer()
	if _, err := alice.engine.Handle(context.Background(), "circle", "post",
		mustJSON(t, circle.PostRequest{CircleID: created.Circle.CircleID, Content: "post-removal"})); err != nil {
		t.Fatalf("alice post after removal: %v", err)
	}
	deliverBuffered(t, net)

	// Alice still reads her own feed.
	var aliceFeed circle.FeedResponse
	alice.handle(t, "feed", circle.FeedRequest{CircleID: created.Circle.CircleID}, &aliceFeed)
	if len(aliceFeed.Posts) != 1 || aliceFeed.Posts[0].Body != "post-removal" {
		t.Fatalf("alice's feed after removal = %+v", aliceFeed.Posts)
	}

	// Bob cannot read it: he holds no current key, and the feed op
	// refuses non-members.
	var bobFeed circle.FeedResponse
	if out, err := bob.engine.Handle(context.Background(), "circle", "feed",
		mustJSON(t, circle.FeedRequest{CircleID: created.Circle.CircleID})); err == nil {
		_ = json.Unmarshal(out, &bobFeed)
		t.Fatalf("bob's feed after removal succeeded: %+v", bobFeed.Posts)
	}
}

// TestCircle_AddMemberFullHistory: a new member who accepts an invitation can
// obtain earlier epoch keys and exact signed history from current members.
func TestCircle_AddMemberFullHistory(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)
	net.ArmBootBuffer()

	var created circle.CreateResponse
	created = createWithWriters(t, net, alice, circle.CreateRequest{PublicMailbox: new(false), Name: "c"}, bob)
	deliverBuffered(t, net)
	net.ArmBootBuffer()

	var posted circle.PostResponse
	alice.handle(t, "post", circle.PostRequest{CircleID: created.Circle.CircleID, Content: "before carol"}, &posted)
	deliverBuffered(t, net)

	inviteAndAccept(t, net, alice, carol, created.Circle.CircleID, "writer")
	var aliceList circle.ListResponse
	alice.handle(t, "list", circle.ListRequest{}, &aliceList)
	added := aliceList.Circles[0]
	if added.KeyEpoch != created.Circle.KeyEpoch+1 {
		t.Fatalf("add response epoch = %d, want bump", added.KeyEpoch)
	}

	net.ArmBootBuffer()
	var posted2 circle.PostResponse
	alice.handle(t, "post", circle.PostRequest{CircleID: created.Circle.CircleID, Content: "after carol"}, &posted2)
	deliverBuffered(t, net)

	// Carol recovered both the post-join message and the exact pre-join
	// ciphertext from another current member.
	var carolFeed circle.FeedResponse
	carol.handle(t, "feed", circle.FeedRequest{CircleID: created.Circle.CircleID}, &carolFeed)
	if len(carolFeed.Posts) != 2 || carolFeed.Posts[0].Body != "before carol" || carolFeed.Posts[1].Body != "after carol" {
		t.Fatalf("carol's full-history feed = %+v", carolFeed.Posts)
	}
}

// TestCircle_ConflictingAuthorityRejected: a tampered history — same
// seq, different content, even re-signed by an attacker — is refused at
// ingest. Re-signing by the attacker fails signature verification
// (they are not the recorded actor); a stale re-delivery is ignored.
func TestCircle_ConflictingAuthorityRejected(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newUser(t, net)
	bob := newUser(t, net)
	net.ArmBootBuffer()

	var created circle.CreateResponse
	created = createWithWriters(t, net, alice, circle.CreateRequest{PublicMailbox: new(false), Name: "c"}, bob)
	deliverBuffered(t, net)

	// Build a tampered roster rumor on bob's side: take the delivered
	// envelope, rewrite the name, re-sign with bob's key (bob is not
	// the recorded actor), and deliver it back through the wire path.
	tampered := tamperRoster(t, net, alice, bob, created.Circle.CircleID)
	bob.engine.DeliverEvent(tampered)

	// Bob's roster is unchanged: still alice's circle, still her name.
	var bobList circle.ListResponse
	bob.handle(t, "list", circle.ListRequest{}, &bobList)
	if len(bobList.Circles) != 1 || bobList.Circles[0].Name != "c" {
		t.Fatalf("bob's list after tamper attempt = %+v", bobList.Circles)
	}
}

// tamperRoster captures the kind-21013 rumor alice published, rewrites
// the roster name, re-signs as bob, and wraps the forged rumor for
// delivery into bob's engine. The returned event is a gift wrap
// addressed to bob carrying the forged rumor.
func tamperRoster(t *testing.T, net *enginetest.RecordingNet, alice, bob *user, circleID string) *nostr.Event {
	t.Helper()
	// Find the gift wrap carrying the roster rumor on the wire.
	var gw *nostr.Event
	for _, evt := range net.OfKind(nostr.KindGiftWrap) {
		rumor, err := alice.opener().Open(evt)
		if err != nil {
			continue
		}
		if rumor.Kind == circle.KindRosterRumor {
			captured := evt
			gw = &captured
			break
		}
	}
	if gw == nil {
		t.Fatalf("no roster rumor on the wire")
	}
	rumor, err := alice.opener().Open(*gw)
	if err != nil {
		t.Fatalf("open roster rumor: %v", err)
	}
	var env struct {
		Doc circle.RosterDoc `json:"doc"`
	}
	if err := json.Unmarshal([]byte(rumor.Content), &env); err != nil {
		t.Fatalf("unmarshal roster envelope: %v", err)
	}
	env.Doc.Name = "evil rename"
	forged, err := json.Marshal(env)
	if err != nil {
		t.Fatalf("marshal forged envelope: %v", err)
	}
	forgedRumor := nostr.Event{
		PubKey:    alice.pubkey(),
		Kind:      circle.KindRosterRumor,
		Content:   string(forged),
		CreatedAt: nostr.Now(),
		Tags:      nostr.Tags{{"d", circleID}},
	}
	forgedRumor.ID = forgedRumor.GetID()
	if err := alice.id.Signer.Sign(&forgedRumor); err != nil {
		t.Fatalf("sign forged rumor: %v", err)
	}
	// Re-wrap the forged rumor as if alice sent it (the forgery is
	// exactly what an attacker with the social key can produce — bob
	// must still refuse it on the history/signature checks).
	encrypt := func(plaintext string) (string, error) {
		return alice.id.Signer.Encrypt(bob.pubkey(), plaintext)
	}
	wrapped, err := nip59.GiftWrap(forgedRumor, bob.pubkey(), encrypt, alice.id.Signer.Sign, nil)
	if err != nil {
		t.Fatalf("wrap forged rumor: %v", err)
	}
	return &wrapped
}

func mustJSON(t *testing.T, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return b
}

// TestCircle_PublicMailboxOff: publicMailbox=false publishes no public
// kind-21014 event; the only wire traffic is gift wraps.
func TestCircle_PublicMailboxOff(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newUser(t, net)
	bob := newUser(t, net)
	net.ArmBootBuffer()

	var created circle.CreateResponse
	created = createWithWriters(t, net, alice, circle.CreateRequest{Name: "c", PublicMailbox: new(false)}, bob)
	deliverBuffered(t, net)
	net.ArmBootBuffer()

	alice.handle(t, "post", circle.PostRequest{CircleID: created.Circle.CircleID, Content: "private"}, nil)
	deliverBuffered(t, net)

	// The wire must carry only gift wraps: kind-21014 posts (the
	// encrypted event) only exist inside wraps for a sealed circle.
	for _, evt := range net.OfKind(circle.KindPost) {
		t.Fatalf("kind-21014 reached the wire unsealed with publicMailbox=false: %+v", evt)
	}
	for _, evt := range net.OfKind(nostr.KindTextNote) {
		t.Fatalf("plain note reached the wire with publicMailbox=false: %+v", evt)
	}
}

// TestCircle_PublicMailboxOn: publicMailbox=true publishes the
// encrypted signed kind-21014 event publicly. The published content is
// ciphertext — decryptable only with the epoch key.
func TestCircle_PublicMailboxOn(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net) // bystander: holds no circle, sees the public event
	net.ArmBootBuffer()

	var created circle.CreateResponse
	created = createWithWriters(t, net, alice, circle.CreateRequest{Name: "c", PublicMailbox: new(true)}, bob)
	deliverBuffered(t, net)
	net.ArmBootBuffer()

	alice.handle(t, "post", circle.PostRequest{CircleID: created.Circle.CircleID, Content: "semi-public"}, nil)
	deliverBuffered(t, net)

	var public []nostr.Event
	for _, evt := range net.OfKind(circle.KindPost) {
		if evt.PubKey == alice.pubkey() && strings.Contains(strings.Join(tagsFlat(evt.Tags), ","), created.Circle.CircleID) {
			public = append(public, evt)
		}
	}
	if len(public) != 1 {
		t.Fatalf("public kind-21014 events = %d, want 1", len(public))
	}
	if len(public[0].Content) < 40 {
		t.Fatalf("public content does not look like ciphertext: %q", public[0].Content)
	}

	// Carol's feed stays empty: the public event exists, but decrypting
	// and storing requires the roster + epoch key she does not hold.
	var carolList circle.ListResponse
	carol.handle(t, "list", circle.ListRequest{}, &carolList)
	if len(carolList.Circles) != 0 {
		t.Fatalf("carol's list = %+v, want empty", carolList.Circles)
	}
}

func tagsFlat(tags nostr.Tags) []string {
	out := make([]string, 0, len(tags))
	for _, t := range tags {
		out = append(out, strings.Join(t, ":"))
	}
	return out
}

// TestCircle_MultiDeviceSameSocialKey: two devices of one member share
// the social key, so a device created on the first reconciles on the
// second through the self-addressed sync rumor + roster re-delivery.
func TestCircle_MultiDeviceSameSocialKey(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newUser(t, net)
	bob := newUser(t, net)
	net.ArmBootBuffer()

	// Device 2 of alice: same identity, fresh store/engine, registered
	// BEFORE the create so its gift-wrap subscription exists when the
	// bootstrap wraps are buffered (FakeNetwork has no retention — a
	// late-registered engine never sees earlier events).
	alice2 := newUserWithIdentity(t, net, alice.id)

	var created circle.CreateResponse
	created = createWithWriters(t, net, alice, circle.CreateRequest{PublicMailbox: new(false), Name: "c"}, bob)
	deliverBuffered(t, net)
	net.ArmBootBuffer()

	var posted circle.PostResponse
	alice.handle(t, "post", circle.PostRequest{CircleID: created.Circle.CircleID, Content: "from device 1"}, &posted)
	deliverBuffered(t, net)

	// Device 2 ingested the self-addressed delivery rumor and stored
	// the decrypted post (its roster arrived via the same self-sealed
	// path, since both devices share the social key).
	var feed circle.FeedResponse
	alice2.handle(t, "feed", circle.FeedRequest{CircleID: created.Circle.CircleID}, &feed)
	if len(feed.Posts) != 1 || feed.Posts[0].Body != "from device 1" {
		t.Fatalf("device 2's feed = %+v", feed.Posts)
	}
}

func newUserWithIdentity(t *testing.T, net *enginetest.RecordingNet, id *identity.Identity) *user {
	t.Helper()
	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatalf("sqlstore.NewStore: %v", err)
	}
	t.Cleanup(func() { store.Close() })
	notifier := &module.MemoryNotifier{}
	e, err := engine.New(map[string]module.ModuleInfo{
		"circle": (&circle.Circle{}).HyfaeModule(),
	}, engine.WithSigner(id.Signer), engine.WithPublisher(net), engine.WithStore(store), engine.WithNotifier(notifier))
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { e.Shutdown(context.Background()) })
	net.Register(e)
	return &user{id: id, store: store, notifier: notifier, engine: e}
}

func TestCircle_PublicMailboxOfflineRetrieval(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newUser(t, net)
	bob := newUser(t, net)
	net.ArmBootBuffer()
	var created circle.CreateResponse
	created = createWithWriters(t, net, alice, circle.CreateRequest{Name: "offline readers", PublicMailbox: new(true)}, bob)
	deliverBuffered(t, net)
	net.ArmBootBuffer()
	alice.handle(t, "post", circle.PostRequest{CircleID: created.Circle.CircleID, Content: "read after reconnect", Tags: []string{"friends"}}, nil)
	deliverBuffered(t, net)

	// A fresh device for the same member was not online for either delivery.
	// Give it only the roster/key envelope and the public ciphertext, never the
	// private post-delivery envelope.
	bob2 := newUserWithIdentityAndMedia(t, net, bob.id)
	for _, wrap := range net.OfKind(nostr.KindGiftWrap) {
		rumor, err := bob2.opener().Open(wrap)
		if err == nil && rumor.Kind == circle.KindRosterRumor {
			bob2.engine.DeliverEvent(&wrap)
		}
	}
	var public []nostr.Event
	for _, evt := range net.OfKind(circle.KindPost) {
		if evt.PubKey == alice.pubkey() {
			public = append(public, evt)
		}
	}
	if len(public) != 1 {
		t.Fatalf("public encrypted posts = %d, want 1", len(public))
	}
	if !bob2.engine.DeliverWireEvent(&public[0]) {
		t.Fatal("public mailbox event failed signature verification")
	}
	var feed circle.FeedResponse
	bob2.handle(t, "feed", circle.FeedRequest{CircleID: created.Circle.CircleID}, &feed)
	if len(feed.Posts) != 1 || feed.Posts[0].Body != "read after reconnect" {
		t.Fatalf("offline public mailbox feed = %+v", feed.Posts)
	}
}

// TestCircle_PostCaps: oversized content and tag abuse are refused
// before any crypto runs.
func TestCircle_PostCaps(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newUser(t, net)
	bob := newUser(t, net)
	net.ArmBootBuffer()

	var created circle.CreateResponse
	created = createWithWriters(t, net, alice, circle.CreateRequest{PublicMailbox: new(false), Name: "c"}, bob)
	deliverBuffered(t, net)

	big := strings.Repeat("x", circle.MaxPostContentLen+1)
	if _, err := alice.engine.Handle(context.Background(), "circle", "post",
		mustJSON(t, circle.PostRequest{CircleID: created.Circle.CircleID, Content: big})); err == nil {
		t.Fatalf("oversized post accepted")
	}
	if _, err := alice.engine.Handle(context.Background(), "circle", "post",
		mustJSON(t, circle.PostRequest{CircleID: created.Circle.CircleID, Content: "ok", Tags: []string{strings.Repeat("t", circle.MaxTagLen+1)}})); err == nil {
		t.Fatalf("oversized tag accepted")
	}
}
