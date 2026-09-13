// Package standard_test proves the full path: a module registers itself
// purely by being blank-imported into the manifest (standard.go), and the
// engine built from module.Registered() dispatches to it and delivers
// events to it with no engine-level code aware "friendship" exists.
package standard_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/messaging"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"

	_ "nod3zer0/hyfae-v2/backend/pkg/v3/modules/standard"
)

func TestFriendshipModule_RoundTripsThroughRealRegistration(t *testing.T) {
	infos := module.Registered()
	if _, ok := infos["friendship"]; !ok {
		t.Fatal("friendship module was not registered by importing the manifest")
	}

	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatalf("sqlstore.NewStore: %v", err)
	}
	t.Cleanup(func() { store.Close() })

	e, err := engine.New(infos,
		engine.WithSigner(id.Signer),
		engine.WithPublisher(messaging.PublisherFunc(func(context.Context, nostr.Event) error { return nil })),
		engine.WithStore(store),
	)
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { e.Shutdown(context.Background()) })

	out, err := e.Handle(context.Background(), "friendship", "list", json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("Handle(list): %v", err)
	}
	if string(out) != `{"friendships":[]}` {
		t.Fatalf("list output = %s, want empty friendships", out)
	}

	// A bare kind-1 event doesn't even match the module's gift-wrap filter,
	// so delivering it must be a safe no-op rather than an error.
	e.DeliverEvent(&nostr.Event{Kind: 1, PubKey: "someone", Content: "hi"})
}
