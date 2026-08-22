package engine

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
)

func newTestEngine(t *testing.T) *Engine {
	t.Helper()
	e, err := New(Config{DataDir: t.TempDir()})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(e.Shutdown)
	return e
}

func TestNewCreatesDatabase(t *testing.T) {
	dir := t.TempDir()
	e, err := New(Config{DataDir: dir})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer e.Shutdown()

	if _, err := os.Stat(filepath.Join(dir, "hyfae.db")); os.IsNotExist(err) {
		t.Fatalf("database file not created")
	}
}

func TestHandleUnknownModule(t *testing.T) {
	e := newTestEngine(t)
	if _, err := e.Handle("nonexistent", "op", nil); err == nil {
		t.Fatal("expected error for unknown module")
	}
}

func TestHandleDispatchesToModule(t *testing.T) {
	e := newTestEngine(t)
	res, err := e.Handle("identity", "generate", nil)
	if err != nil {
		t.Fatalf("identity.generate: %v", err)
	}
	var out map[string]any
	if err := json.Unmarshal(res, &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if out["nostrNpub"] == nil {
		t.Fatalf("expected nostrNpub in result, got %v", out)
	}
}

func TestSubscribeReceivesPushEvents(t *testing.T) {
	e := newTestEngine(t)
	got := make(chan EngineEvent, 1)
	unsub := e.Subscribe(func(evt EngineEvent) { got <- evt })
	defer unsub()

	e.emit("push", "test", "ping", []byte(`{}`))
	select {
	case evt := <-got:
		if evt.Module != "test" || evt.Operation != "ping" {
			t.Fatalf("unexpected event: %+v", evt)
		}
	default:
		t.Fatal("subscriber did not receive event")
	}
}

func TestContactStorePersists(t *testing.T) {
	e := newTestEngine(t)
	if _, err := e.Handle("identity", "generate", nil); err != nil {
		t.Fatalf("identity.generate: %v", err)
	}

	me, err := e.DB().Q.GetUser(context.Background())
	if err != nil {
		t.Fatalf("GetUser: %v", err)
	}

	c, err := e.Contact(me.NostrPub)
	if err != nil {
		t.Fatalf("Contact: %v", err)
	}
	if err := c.Store(context.Background(), "hello"); err != nil {
		t.Fatalf("Store: %v", err)
	}

	msgs, err := e.DB().Q.GetMessagesWithNode(context.Background(), dbgen.GetMessagesWithNodeParams{
		SenderPub:   me.NostrPub,
		ReceiverPub: me.NostrPub,
	})
	if err != nil {
		t.Fatalf("GetMessagesWithNode: %v", err)
	}
	if len(msgs) != 1 {
		t.Fatalf("expected 1 stored message, got %d", len(msgs))
	}
}
