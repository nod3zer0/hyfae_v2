package dm_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/messaging"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/dm"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
)

// user bundles one identity's engine, store, and notifier — the same
// shape friendship's suite uses, so the two-identity flows read the
// same way in both files.
type user struct {
	id       *identity.Identity
	store    *sqlstore.SQLStore
	notifier *module.MemoryNotifier
	engine   *engine.Engine
}

func newUser(t *testing.T, net *enginetest.FakeNetwork, opts ...engine.Option) *user {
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
	opts = append([]engine.Option{
		engine.WithSigner(id.Signer),
		engine.WithPublisher(net),
		engine.WithStore(store),
		engine.WithNotifier(notifier),
	}, opts...)
	e, err := engine.New(map[string]module.ModuleInfo{
		"dm": (&dm.DM{}).HyfaeModule(),
	},
		opts...,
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
	out, err := u.engine.Handle(context.Background(), "dm", op, payload)
	if err != nil {
		t.Fatalf("Handle(%s): %v", op, err)
	}
	if resp != nil {
		if err := json.Unmarshal(out, resp); err != nil {
			t.Fatalf("unmarshal response: %v", err)
		}
	}
}

func (u *user) notifications() []module.Notification {
	var out []module.Notification
	for _, n := range u.notifier.All() {
		if n.For == u.pubkey() {
			out = append(out, n)
		}
	}
	return out
}

// TestDM_SendDeliversStoresNotifiesEndToEnd is the golden path: alice
// sends, bob receives through his gift-wrap subscription (FakeNetwork
// delivers synchronously), both stores hold exactly the same message
// row, and only bob was notified.
func TestDM_SendDeliversStoresNotifiesEndToEnd(t *testing.T) {
	const eventRef = "nevent1qqsqzqsrqszsvpcgpy9qkrqdpc83qygjzv2p29shrqv35xcur50p7gqpzdmhxue69uhhyetvv9ujuetcv9khqmr9qy28wumn8ghj7cnpvd4h2upwv4uxzmtsd3jsygpm7rrrljungc6q0tuh5hj7ue863q73qlheu4vywtzwhx42a7j9n5gnlhps"
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net) // bystander: sees the wrap go by, must store nothing

	var sent dm.SendResponse
	alice.handle(t, "send", dm.SendRequest{PeerPubkey: bob.pubkey(), Content: "hey bob", Refs: []string{eventRef}}, &sent)
	if sent.Message.Content != "hey bob" || sent.Message.Author != alice.pubkey() || sent.Message.Peer != bob.pubkey() || len(sent.Message.Refs) != 1 || sent.Message.Refs[0] != eventRef {
		t.Fatalf("send response = %+v", sent.Message)
	}

	// Bob's history: one message, authored by alice, content intact.
	var bobHistory dm.HistoryResponse
	bob.handle(t, "history", dm.HistoryRequest{PeerPubkey: alice.pubkey()}, &bobHistory)
	if len(bobHistory.Messages) != 1 {
		t.Fatalf("bob's history = %+v, want 1 message", bobHistory.Messages)
	}
	got := bobHistory.Messages[0]
	if got.ID != sent.Message.ID || got.Author != alice.pubkey() || got.Peer != alice.pubkey() || got.Content != "hey bob" || len(got.Refs) != 1 || got.Refs[0] != eventRef {
		t.Fatalf("bob's stored message = %+v, want alice's %s", got, sent.Message.ID)
	}

	// Alice's own history shows her sent message with bob as the peer.
	var aliceHistory dm.HistoryResponse
	alice.handle(t, "history", dm.HistoryRequest{PeerPubkey: bob.pubkey()}, &aliceHistory)
	if len(aliceHistory.Messages) != 1 || aliceHistory.Messages[0].ID != sent.Message.ID {
		t.Fatalf("alice's history = %+v, want her own sent message", aliceHistory.Messages)
	}

	// Carol, a bystander, stored and heard nothing.
	var carolHistory dm.HistoryResponse
	carol.handle(t, "history", dm.HistoryRequest{PeerPubkey: alice.pubkey()}, &carolHistory)
	if len(carolHistory.Messages) != 0 {
		t.Fatalf("carol stored %+v, want nothing", carolHistory.Messages)
	}
	if len(carol.notifications()) != 0 {
		t.Fatalf("carol was notified: %+v", carol.notifications())
	}

	// Bob — and only bob — got exactly one dm.message.received carrying
	// the sender and content.
	bobNotes := bob.notifications()
	if len(bobNotes) != 1 || bobNotes[0].Type != "dm.message.received" {
		t.Fatalf("bob's notifications = %+v, want one dm.message.received", bobNotes)
	}
	if len(alice.notifications()) != 0 {
		t.Fatalf("sender was notified for their own send: %+v", alice.notifications())
	}
}

// TestDM_ReplyAndConversations exercises the derived half: a
// conversation list that surfaces both directions of a two-way
// exchange, newest first. The engine clock is stepped by hand so the
// timestamps are strictly ordered — same-second sends make "latest"
// genuinely ambiguous, and the point here is the derivation, not the
// tiebreak.
func TestDM_ReplyAndConversations(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	clock := &steppedClock{}
	alice := newUser(t, net, engine.WithNow(clock.next))
	bob := newUser(t, net, engine.WithNow(clock.next))
	clock.step() // alice's "first" lands at t+1, not the same instant as bob's reply

	alice.handle(t, "send", dm.SendRequest{PeerPubkey: bob.pubkey(), Content: "first"}, nil)
	clock.step()
	bob.handle(t, "send", dm.SendRequest{PeerPubkey: alice.pubkey(), Content: "second"}, nil)

	// Alice's conversation list: one conversation with bob, whose latest
	// message is bob's reply (peer rows point both directions at bob from
	// alice's point of view and at alice from bob's).
	var aliceConvs dm.ConversationsResponse
	alice.handle(t, "conversations", struct{}{}, &aliceConvs)
	if len(aliceConvs.Conversations) != 1 {
		t.Fatalf("alice's conversations = %+v, want exactly one", aliceConvs.Conversations)
	}
	latest := aliceConvs.Conversations[0]
	if latest.Content != "second" || latest.Author != bob.pubkey() {
		t.Fatalf("latest message = %+v, want bob's reply", latest)
	}

	// Bob sees the same single conversation, latest also "second" but
	// authored by himself.
	var bobConvs dm.ConversationsResponse
	bob.handle(t, "conversations", struct{}{}, &bobConvs)
	if len(bobConvs.Conversations) != 1 || bobConvs.Conversations[0].Content != "second" || bobConvs.Conversations[0].Author != bob.pubkey() {
		t.Fatalf("bob's conversations = %+v", bobConvs.Conversations)
	}

	// A second conversation with a third party sorts first (most recent).
	carol := newUser(t, net, engine.WithNow(clock.next))
	clock.step()
	alice.handle(t, "send", dm.SendRequest{PeerPubkey: carol.pubkey(), Content: "to carol"}, nil)
	alice.handle(t, "conversations", struct{}{}, &aliceConvs)
	if len(aliceConvs.Conversations) != 2 {
		t.Fatalf("alice's conversations after messaging carol = %+v, want two", aliceConvs.Conversations)
	}
	if aliceConvs.Conversations[0].Peer != carol.pubkey() {
		t.Fatalf("newest conversation is with %s, want carol", aliceConvs.Conversations[0].Peer)
	}
}

// steppedClock is a hand-advanceable clock for WithNow: next is the
// engine's clock, step moves it. Sends between two steps land on
// strictly different timestamps, which is exactly what same-second
// ordering assertions need.
type steppedClock struct {
	current int64
}

func (c *steppedClock) step() { c.current++ }

func (c *steppedClock) next() time.Time {
	return time.Unix(1_700_000_000+c.current, 0)
}

// TestDM_SendRejectsEmptyContentAndPeer pins the input validation.
func TestDM_SendRejectsEmptyContentAndPeer(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	if _, err := alice.engine.Handle(context.Background(), "dm", "send", mustJSON(t, dm.SendRequest{PeerPubkey: "x", Content: ""})); err == nil {
		t.Fatal("empty content accepted")
	}
	if _, err := alice.engine.Handle(context.Background(), "dm", "send", mustJSON(t, dm.SendRequest{PeerPubkey: "", Content: "x"})); err == nil {
		t.Fatal("empty peer accepted")
	}
}

// TestDM_OwnMessageEchoStoresOnceAndNeverNotifies proves the
// idempotence design: an echo of our own send, arriving back over the
// wire (a relay we both subscribe to delivering our own gift wrap to
// us too — the FakeNetwork models exactly this by broadcasting to
// every engine including the sender's), collapses into the row
// handleSend already wrote instead of duplicating it, and never fires
// a self-notification.
func TestDM_OwnMessageEchoStoresOnceAndNeverNotifies(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	var sent dm.SendResponse
	alice.handle(t, "send", dm.SendRequest{PeerPubkey: bob.pubkey(), Content: "echo me"}, &sent)

	var history dm.HistoryResponse
	alice.handle(t, "history", dm.HistoryRequest{PeerPubkey: bob.pubkey()}, &history)
	if len(history.Messages) != 1 {
		t.Fatalf("alice's history after her own send = %+v, want exactly one row (echo collapsed)", history.Messages)
	}
	if history.Messages[0].ID != sent.Message.ID {
		t.Fatalf("stored id = %s, want the sent id %s", history.Messages[0].ID, sent.Message.ID)
	}
	if len(alice.notifications()) != 0 {
		t.Fatalf("self-echo notified the sender: %+v", alice.notifications())
	}
}

// TestDM_SendPersistsLocallyEvenIfSendFails mirrors friendship's
// equivalent: the op returns the publish error, but the local record
// survives it, so a retry is an accurate state, not a guess.
func TestDM_SendPersistsLocallyEvenIfSendFails(t *testing.T) {
	net := &failNetwork{}
	alice := newUserOn(t, net)
	bob := newUserOn(t, net)

	if _, err := alice.engine.Handle(context.Background(), "dm", "send", mustJSON(t, dm.SendRequest{PeerPubkey: bob.pubkey(), Content: "undelivered"})); err == nil {
		t.Fatal("expected send to fail when the publish fails")
	}

	var history dm.HistoryResponse
	alice.handle(t, "history", dm.HistoryRequest{PeerPubkey: bob.pubkey()}, &history)
	if len(history.Messages) != 1 || history.Messages[0].Content != "undelivered" {
		t.Fatalf("alice's history after a failed send = %+v, want the message retained locally", history.Messages)
	}
}

// failNetwork fails every publish, for proving local state survives a
// send failure.
type failNetwork struct{}

func (failNetwork) Publish(context.Context, nostr.Event) error {
	return errors.New("send failed")
}

func newUserOn(t *testing.T, net messaging.Publisher) *user {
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
		"dm": (&dm.DM{}).HyfaeModule(),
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
	return &user{id: id, store: store, notifier: notifier, engine: e}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return b
}
