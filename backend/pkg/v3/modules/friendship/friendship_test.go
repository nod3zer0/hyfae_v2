package friendship_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/friendship"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
)

// user bundles one identity's engine, store, and notifier — this is what
// "a user" is, end-to-end, on the new substrate.
type user struct {
	id       *identity.Identity
	store    *sqlstore.SQLStore
	notifier *module.MemoryNotifier
	engine   *engine.Engine
}

func newUser(t *testing.T, net *enginetest.FakeNetwork) *user {
	t.Helper()
	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatalf("sqlstore.NewStore: %v", err)
	}
	t.Cleanup(func() { store.Close() })

	notifier := &module.MemoryNotifier{}
	e, err := engine.New(map[string]module.ModuleInfo{
		"friendship": (&friendship.Friendship{}).HyfaeModule(),
	},
		engine.WithSigner(id.Signer),
		engine.WithPublisher(net),
		engine.WithStore(store),
		engine.WithNotifier(notifier),
	)
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { e.Shutdown(context.Background()) })
	net.Register(e)

	return &user{id: id, store: store, notifier: notifier, engine: e}
}

func (u *user) pubkey() string { return u.id.Signer.Pubkey() }

func (u *user) handle(t *testing.T, op string, req, resp any) {
	t.Helper()
	payload, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	out, err := u.engine.Handle(context.Background(), "friendship", op, payload)
	if err != nil {
		t.Fatalf("Handle(%s): %v", op, err)
	}
	if resp != nil {
		if err := json.Unmarshal(out, resp); err != nil {
			t.Fatalf("unmarshal response: %v", err)
		}
	}
}

// notificationTypes returns the Type of every notification for pubkey, in
// delivery order.
func notificationTypes(all []module.Notification, pubkey string) []string {
	var out []string
	for _, n := range all {
		if n.For == pubkey {
			out = append(out, n.Type)
		}
	}
	return out
}

func TestFriendship_FullRequestAcceptFlowEndToEnd(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	// Alice sends Bob a friend request.
	var reqResp friendship.RequestResponse
	alice.handle(t, "request", friendship.RequestRequest{PeerPubkey: bob.pubkey()}, &reqResp)
	if reqResp.Friendship.Status != repository.FriendshipPending || reqResp.Friendship.Direction != repository.FriendshipOutgoing {
		t.Fatalf("alice's local record after requesting = %+v, want outgoing/pending", reqResp.Friendship)
	}

	// Bob sees it as an incoming pending request (delivered synchronously by
	// fakeNetwork.Publish, so this is already true by the time Handle returns).
	var bobGet friendship.GetResponse
	bob.handle(t, "get", friendship.GetRequest{PeerPubkey: alice.pubkey()}, &bobGet)
	if bobGet.Friendship.Status != repository.FriendshipPending || bobGet.Friendship.Direction != repository.FriendshipIncoming {
		t.Fatalf("bob's record after receiving the request = %+v, want incoming/pending", bobGet.Friendship)
	}
	if got := notificationTypes(bob.notifier.All(), bob.pubkey()); len(got) != 1 || got[0] != "friendship.request.received" {
		t.Fatalf("bob's notifications = %v, want exactly [friendship.request.received]", got)
	}

	// Bob accepts.
	var respResp friendship.RespondResponse
	bob.handle(t, "respond", friendship.RespondRequest{PeerPubkey: alice.pubkey(), Accept: true}, &respResp)
	if respResp.Friendship.Status != repository.FriendshipAccepted {
		t.Fatalf("bob's local record after accepting = %+v, want accepted", respResp.Friendship)
	}

	// Both sides now show accepted, queryable through the module.
	var aliceGet friendship.GetResponse
	alice.handle(t, "get", friendship.GetRequest{PeerPubkey: bob.pubkey()}, &aliceGet)
	if aliceGet.Friendship.Status != repository.FriendshipAccepted {
		t.Fatalf("alice's record after bob accepted = %+v, want accepted", aliceGet.Friendship)
	}
	bob.handle(t, "get", friendship.GetRequest{PeerPubkey: alice.pubkey()}, &bobGet)
	if bobGet.Friendship.Status != repository.FriendshipAccepted {
		t.Fatalf("bob's own record after accepting = %+v, want accepted", bobGet.Friendship)
	}

	// Both users received the notification appropriate to their side of
	// the exchange.
	if got := notificationTypes(alice.notifier.All(), alice.pubkey()); len(got) != 1 || got[0] != "friendship.request.accepted" {
		t.Fatalf("alice's notifications = %v, want exactly [friendship.request.accepted]", got)
	}
	if got := notificationTypes(bob.notifier.All(), bob.pubkey()); len(got) != 1 || got[0] != "friendship.request.received" {
		t.Fatalf("bob's notifications after accepting (his own action fires no self-notification) = %v, want exactly [friendship.request.received]", got)
	}
}

func TestFriendship_RejectFlowEndToEnd(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	alice.handle(t, "request", friendship.RequestRequest{PeerPubkey: bob.pubkey()}, nil)

	var respResp friendship.RespondResponse
	bob.handle(t, "respond", friendship.RespondRequest{PeerPubkey: alice.pubkey(), Accept: false}, &respResp)
	if respResp.Friendship.Status != repository.FriendshipRejected {
		t.Fatalf("bob's local record after rejecting = %+v, want rejected", respResp.Friendship)
	}

	var aliceGet friendship.GetResponse
	alice.handle(t, "get", friendship.GetRequest{PeerPubkey: bob.pubkey()}, &aliceGet)
	if aliceGet.Friendship.Status != repository.FriendshipRejected {
		t.Fatalf("alice's record after bob rejected = %+v, want rejected", aliceGet.Friendship)
	}
	if got := notificationTypes(alice.notifier.All(), alice.pubkey()); len(got) != 1 || got[0] != "friendship.request.rejected" {
		t.Fatalf("alice's notifications = %v, want exactly [friendship.request.rejected]", got)
	}
}

func TestFriendship_RespondFailsWithNoPendingIncomingRequest(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	payload, _ := json.Marshal(friendship.RespondRequest{PeerPubkey: alice.pubkey(), Accept: true})
	_, err := bob.engine.Handle(context.Background(), "friendship", "respond", payload)
	if err == nil {
		t.Fatal("expected respond to fail when there is no pending incoming request")
	}
}

func TestFriendship_RespondFailsOnAnOutgoingRequestNotYetAnswered(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	alice.handle(t, "request", friendship.RequestRequest{PeerPubkey: bob.pubkey()}, nil)

	// Alice cannot "respond" to her own outgoing request — only bob, the
	// recipient, holds an incoming pending record.
	payload, _ := json.Marshal(friendship.RespondRequest{PeerPubkey: bob.pubkey(), Accept: true})
	_, err := alice.engine.Handle(context.Background(), "friendship", "respond", payload)
	if err == nil {
		t.Fatal("expected respond to fail against alice's own outgoing request")
	}
}

func TestFriendship_ListReturnsEveryRecord(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)

	alice.handle(t, "request", friendship.RequestRequest{PeerPubkey: bob.pubkey()}, nil)
	alice.handle(t, "request", friendship.RequestRequest{PeerPubkey: carol.pubkey()}, nil)

	var listResp friendship.ListResponse
	alice.handle(t, "list", struct{}{}, &listResp)
	if len(listResp.Friendships) != 2 {
		t.Fatalf("alice's list = %+v, want 2 records", listResp.Friendships)
	}
}

func TestFriendship_ValidateFailsWithoutStore(t *testing.T) {
	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	net := &enginetest.FakeNetwork{}
	_, err = engine.New(map[string]module.ModuleInfo{
		"friendship": (&friendship.Friendship{}).HyfaeModule(),
	}, engine.WithSigner(id.Signer), engine.WithPublisher(net))
	if err == nil {
		t.Fatal("expected engine.New to fail Validate with no store configured")
	}
}

func TestFriendship_ValidateFailsWithoutIdentity(t *testing.T) {
	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatalf("sqlstore.NewStore: %v", err)
	}
	defer store.Close()

	net := &enginetest.FakeNetwork{}
	_, err = engine.New(map[string]module.ModuleInfo{
		"friendship": (&friendship.Friendship{}).HyfaeModule(),
	}, engine.WithPublisher(net), engine.WithStore(store))
	if err == nil {
		t.Fatal("expected engine.New to fail Validate with no identity configured")
	}
}

func TestFriendship_BystanderNeverSeesAFriendRequestNotAddressedToThem(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)

	alice.handle(t, "request", friendship.RequestRequest{PeerPubkey: bob.pubkey()}, nil)

	var carolList friendship.ListResponse
	carol.handle(t, "list", struct{}{}, &carolList)
	if len(carolList.Friendships) != 0 {
		t.Fatalf("carol's list = %+v, want nothing — the request was not addressed to her", carolList.Friendships)
	}
	if got := notificationTypes(carol.notifier.All(), carol.pubkey()); len(got) != 0 {
		t.Fatalf("carol's notifications = %v, want none", got)
	}
}

// failPublisher always fails to send, for proving local state survives a
// send failure rather than being lost or left inconsistent with it.
type failPublisher struct{}

func (failPublisher) Publish(context.Context, nostr.Event) error {
	return errors.New("send failed")
}

func TestFriendship_RequestPersistsLocallyEvenIfSendFails(t *testing.T) {
	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatalf("sqlstore.NewStore: %v", err)
	}
	defer store.Close()

	e, err := engine.New(map[string]module.ModuleInfo{
		"friendship": (&friendship.Friendship{}).HyfaeModule(),
	}, engine.WithSigner(id.Signer), engine.WithPublisher(failPublisher{}), engine.WithStore(store))
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	defer e.Shutdown(context.Background())

	payload, _ := json.Marshal(friendship.RequestRequest{PeerPubkey: "some-peer"})
	if _, err := e.Handle(context.Background(), "friendship", "request", payload); err == nil {
		t.Fatal("expected request to fail when the send fails")
	}

	out, err := e.Handle(context.Background(), "friendship", "get", mustMarshal(t, friendship.GetRequest{PeerPubkey: "some-peer"}))
	if err != nil {
		t.Fatalf("get after failed send: %v", err)
	}
	var got friendship.GetResponse
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got.Friendship.Status != repository.FriendshipPending || got.Friendship.Direction != repository.FriendshipOutgoing {
		t.Fatalf("local record after a failed send = %+v, want outgoing/pending persisted despite the send failure", got.Friendship)
	}
}

func TestFriendship_RespondPersistsLocallyEvenIfSendFails(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	alice.handle(t, "request", friendship.RequestRequest{PeerPubkey: bob.pubkey()}, nil)

	// Swap bob's publisher for one that always fails, then re-provision so
	// his module picks it up — this is what SetPublisher+Restart is for.
	bob.engine.SetPublisher(failPublisher{})
	if err := bob.engine.Restart(context.Background(), "friendship"); err != nil {
		t.Fatalf("Restart: %v", err)
	}

	payload, _ := json.Marshal(friendship.RespondRequest{PeerPubkey: alice.pubkey(), Accept: true})
	if _, err := bob.engine.Handle(context.Background(), "friendship", "respond", payload); err == nil {
		t.Fatal("expected respond to fail when the send fails")
	}

	var bobGet friendship.GetResponse
	bob.handle(t, "get", friendship.GetRequest{PeerPubkey: alice.pubkey()}, &bobGet)
	if bobGet.Friendship.Status != repository.FriendshipAccepted {
		t.Fatalf("bob's local record after a failed send = %+v, want accepted persisted despite the send failure — otherwise he could \"respond\" twice", bobGet.Friendship)
	}
}

func TestFriendship_ValidateReportsMissingIdentityRatherThanAStaleSealerErrorAfterIdentityCleared(t *testing.T) {
	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatalf("sqlstore.NewStore: %v", err)
	}
	defer store.Close()

	net := &enginetest.FakeNetwork{}
	e, err := engine.New(map[string]module.ModuleInfo{
		"friendship": (&friendship.Friendship{}).HyfaeModule(),
	}, engine.WithSigner(id.Signer), engine.WithPublisher(net), engine.WithStore(store))
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	defer e.Shutdown(context.Background())

	e.SetSigner(nil)
	err = e.Restart(context.Background(), "friendship")
	if err == nil {
		t.Fatal("expected Restart to fail Validate once identity is cleared")
	}
	if !strings.Contains(err.Error(), "no identity configured") {
		t.Fatalf("error = %v, want it to report the missing identity — not a stale self left over from before it was cleared, masked behind a misleading \"no sealer configured\"", err)
	}
}

func mustMarshal(t *testing.T, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	return b
}
