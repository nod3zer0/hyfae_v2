package notification_test

import (
	"context"
	"encoding/json"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	notification "nod3zer0/hyfae-v2/backend/pkg/v3/modules/notification"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
)

type user struct {
	pubkey string
	engine *engine.Engine
	store  *sqlstore.SQLStore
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
	e, err := engine.New(map[string]module.ModuleInfo{
		"notification": (&notification.Notification{}).HyfaeModule(),
	}, engine.WithSigner(id.Signer), engine.WithPublisher(net), engine.WithStore(store))
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { e.Shutdown(context.Background()) })
	net.Register(e)
	return &user{pubkey: id.Signer.Pubkey(), engine: e, store: store}
}

func (u *user) handle(t *testing.T, op string, req, resp any) {
	t.Helper()
	payload, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	out, err := u.engine.Handle(context.Background(), "notification", op, payload)
	if err != nil {
		t.Fatalf("Handle(notification.%s): %v", op, err)
	}
	if resp != nil {
		if err := json.Unmarshal(out, resp); err != nil {
			t.Fatalf("unmarshal response: %v", err)
		}
	}
}

// seed saves rows through the engine's own store — the write side is the
// host's storing notifier, not a module op, so tests inject at exactly
// the boundary production writes through.
func (u *user) seed(t *testing.T, rows ...repository.StoredNotification) {
	t.Helper()
	for _, n := range rows {
		if _, err := u.store.Notifications().Save(context.Background(), n); err != nil {
			t.Fatalf("Save %s: %v", n.ID, err)
		}
	}
}

func TestNotification_ListShowsOnlyOwnRowsNewestFirstWithUnreadCount(t *testing.T) {
	u := newUser(t, &enginetest.FakeNetwork{})

	u.seed(t,
		repository.StoredNotification{ID: "old", Module: "dm", Type: "dm.message.received", ForPubkey: u.pubkey, Payload: `{"from":"bob"}`, CreatedAt: 100},
		repository.StoredNotification{ID: "new", Module: "comment", Type: "post.commented", ForPubkey: u.pubkey, Payload: `{"author":"carol"}`, CreatedAt: 300},
		repository.StoredNotification{ID: "foreign", Module: "dm", Type: "dm.message.received", ForPubkey: "someone-else", Payload: `{}`, CreatedAt: 400},
	)

	var list notification.ListResponse
	u.handle(t, "list", notification.ListRequest{}, &list)
	if len(list.Items) != 2 {
		t.Fatalf("items = %+v, want only the two rows addressed to this identity", list.Items)
	}
	if list.Items[0].ID != "new" || list.Items[1].ID != "old" {
		t.Fatalf("items = %+v, want newest first", list.Items)
	}
	if list.UnreadCount != 2 {
		t.Fatalf("UnreadCount = %d, want 2", list.UnreadCount)
	}
	if string(list.Items[0].Payload) != `{"author":"carol"}` {
		t.Fatalf("payload = %s, want the emitting module's JSON passed through verbatim", list.Items[0].Payload)
	}
}

func TestNotification_ListUnreadOnly(t *testing.T) {
	u := newUser(t, &enginetest.FakeNetwork{})

	u.seed(t,
		repository.StoredNotification{ID: "read-1", Module: "dm", Type: "dm.message.received", ForPubkey: u.pubkey, Payload: `{}`, CreatedAt: 100},
		repository.StoredNotification{ID: "unread-1", Module: "dm", Type: "dm.message.received", ForPubkey: u.pubkey, Payload: `{}`, CreatedAt: 200},
	)
	// Save always inserts read_at NULL (a new notification is unread by
	// definition), so read-1 becomes read through the same action the
	// center's UI would take.
	if err := u.store.Notifications().MarkRead(context.Background(), u.pubkey, []string{"read-1"}); err != nil {
		t.Fatalf("MarkRead: %v", err)
	}

	var list notification.ListResponse
	u.handle(t, "list", notification.ListRequest{UnreadOnly: true}, &list)
	if len(list.Items) != 1 || list.Items[0].ID != "unread-1" {
		t.Fatalf("unreadOnly items = %+v, want exactly the unread row", list.Items)
	}
	if list.Items[0].Read {
		t.Fatal("unread row reports read=true")
	}
}

func TestNotification_MarkReadDrivesTheBadge(t *testing.T) {
	u := newUser(t, &enginetest.FakeNetwork{})

	u.seed(t,
		repository.StoredNotification{ID: "n1", Module: "dm", Type: "dm.message.received", ForPubkey: u.pubkey, Payload: `{}`, CreatedAt: 100},
		repository.StoredNotification{ID: "n2", Module: "dm", Type: "dm.message.received", ForPubkey: u.pubkey, Payload: `{}`, CreatedAt: 200},
	)

	var marked notification.MarkReadResponse
	u.handle(t, "markRead", notification.MarkReadRequest{IDs: []string{"n1"}}, &marked)
	if marked.UnreadCount != 1 {
		t.Fatalf("UnreadCount after marking n1 = %d, want 1", marked.UnreadCount)
	}

	var all notification.MarkReadResponse
	u.handle(t, "markRead", notification.MarkReadRequest{}, &all)
	if all.UnreadCount != 0 {
		t.Fatalf("UnreadCount after mark-all = %d, want 0", all.UnreadCount)
	}
}

// TestNotification_RaiseFilesLocallyRaisedRow pins the raise op (the
// follow-timeout ticket): the frontend files its failed actions here —
// the class of event no module ever sees, because the action never
// reached a module handler. The row must list like any module-emitted
// notification, count toward the unread badge, and be idempotent (a
// retried raise of the same failure files one row, not two).
func TestNotification_RaiseFilesLocallyRaisedRow(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	var raised notification.RaiseResponse
	alice.handle(t, "raise", notification.RaiseRequest{
		Type:    "action.failed",
		Payload: json.RawMessage(`{"action":"follow","target":"bob","reason":"relay unreachable"}`),
	}, &raised)
	if raised.ID == "" {
		t.Fatal("raise returned no id")
	}

	var list notification.ListResponse
	alice.handle(t, "list", notification.ListRequest{}, &list)
	if len(list.Items) != 1 {
		t.Fatalf("list = %d items, want the raised row", len(list.Items))
	}
	row := list.Items[0]
	if row.Module != "notification" || row.Type != "action.failed" {
		t.Fatalf("raised row = %s.%s, want notification.action.failed", row.Module, row.Type)
	}
	// The payload is stored verbatim — the center's renderer reads its
	// keys at the top level (n.payload['action']), so a wrapper here
	// would render every action.failed detail line blank.
	var raisedPayload struct {
		Action string `json:"action"`
		Target string `json:"target"`
	}
	if err := json.Unmarshal(row.Payload, &raisedPayload); err != nil {
		t.Fatalf("raised payload is not a readable object: %v (%s)", err, row.Payload)
	}
	if raisedPayload.Action != "follow" || raisedPayload.Target != "bob" {
		t.Fatalf("raised payload = %+v, want the caller's verbatim {action:follow, target:bob}", raisedPayload)
	}
	if list.UnreadCount != 1 {
		t.Fatalf("unread = %d, want 1 (the raised row is unread)", list.UnreadCount)
	}

	// Idempotent: the same failure raised twice is one row.
	alice.handle(t, "raise", notification.RaiseRequest{
		Type:    "action.failed",
		Payload: json.RawMessage(`{"action":"follow","target":"bob","reason":"relay unreachable"}`),
	}, &raised)
	alice.handle(t, "list", notification.ListRequest{}, &list)
	if len(list.Items) != 1 {
		t.Fatalf("duplicate raise = %d items, want 1 (content-derived id)", len(list.Items))
	}

	// markRead clears it like any other row.
	alice.handle(t, "markRead", notification.MarkReadRequest{}, nil)
	alice.handle(t, "list", notification.ListRequest{UnreadOnly: true}, &list)
	if len(list.Items) != 0 {
		t.Fatalf("unread-only list after markRead = %d items, want 0", len(list.Items))
	}
}

// TestNotification_RaiseRequiresType pins the request error shape: a
// typeless raise is a malformed request, not a silently-typed row.
func TestNotification_RaiseRequiresType(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	payload, _ := json.Marshal(notification.RaiseRequest{Type: ""})
	if _, err := alice.engine.Handle(context.Background(), "notification", "raise", payload); err == nil {
		t.Fatal("empty type must be refused")
	}
}
