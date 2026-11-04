// Package standard_test proves the full path: a module registers itself
// purely by being blank-imported into the manifest (standard.go), and the
// engine built from module.Registered() dispatches to it and delivers
// events to it with no engine-level code aware any specific module exists.
//
// Each test filters module.Registered() down to just the module it's
// proving, rather than booting the whole manifest at once — the manifest
// keeps growing, and a module with a heavier lifecycle (e.g. swarm's real
// P2P startup) shouldn't become an unwanted dependency of every other
// module's registration test.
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

func registeredOnly(t *testing.T, id string) map[string]module.ModuleInfo {
	t.Helper()
	info, ok := module.Registered()[id]
	if !ok {
		t.Fatalf("%q module was not registered by importing the manifest", id)
	}
	return map[string]module.ModuleInfo{id: info}
}

func TestBazaarModule_RoundTripsThroughRealRegistration(t *testing.T) {
	infos := registeredOnly(t, "bazaar")

	e, err := engine.New(infos)
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { e.Shutdown(context.Background()) })

	out, err := e.Handle(context.Background(), "bazaar", "items.list", json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("Handle(items.list): %v", err)
	}
	if string(out) == "" {
		t.Fatal("items.list returned an empty response")
	}
}

func TestIdentityModule_RoundTripsThroughRealRegistration(t *testing.T) {
	infos := registeredOnly(t, "identity")

	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}

	e, err := engine.New(infos, engine.WithSigner(id.Signer))
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { e.Shutdown(context.Background()) })

	out, err := e.Handle(context.Background(), "identity", "whoami", json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("Handle(whoami): %v", err)
	}
	var resp struct {
		Pubkey string `json:"pubkey"`
		Npub   string `json:"npub"`
	}
	if err := json.Unmarshal(out, &resp); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if resp.Pubkey != id.Signer.Pubkey() {
		t.Fatalf("pubkey = %q, want %q", resp.Pubkey, id.Signer.Pubkey())
	}
	if resp.Npub == "" {
		t.Fatal("npub is empty")
	}
}

func TestFriendshipModule_RoundTripsThroughRealRegistration(t *testing.T) {
	infos := registeredOnly(t, "friendship")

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

func TestPostModule_RoundTripsThroughRealRegistration(t *testing.T) {
	infos := registeredOnly(t, "post")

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

	out, err := e.Handle(context.Background(), "post", "feed", json.RawMessage(`{"tag":"golang"}`))
	if err != nil {
		t.Fatalf("Handle(feed): %v", err)
	}
	// consultedRelays rides along (ticket 20): an empty local feed with no
	// discovered candidates consults nothing, so the wire shape carries
	// the routing field as an explicit empty array. pending rides along
	// too (ticket 21): false here since AskNetwork was never requested
	// and there is no relayhost wired to chase it anyway.
	if string(out) != `{"posts":[],"consultedRelays":[],"pending":false}` {
		t.Fatalf("feed output = %s, want empty posts", out)
	}
}

func TestRatingModule_RoundTripsThroughRealRegistration(t *testing.T) {
	infos := registeredOnly(t, "rating")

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

	out, err := e.Handle(context.Background(), "rating", "trust", json.RawMessage(`{"tag":"golang","person":"someone"}`))
	if err != nil {
		t.Fatalf("Handle(trust): %v", err)
	}
	if string(out) != `{"score":0,"found":false}` {
		t.Fatalf("trust output = %s, want not-found", out)
	}
}

func TestCommentModule_RoundTripsThroughRealRegistration(t *testing.T) {
	infos := registeredOnly(t, "comment")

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

	out, err := e.Handle(context.Background(), "comment", "list", json.RawMessage(`{"rootId":"nobody"}`))
	if err != nil {
		t.Fatalf("Handle(list): %v", err)
	}
	// pending rides along (ticket 21): false here since AskNetwork was
	// never requested and there is no relayhost wired to chase it anyway.
	if string(out) != `{"comments":[],"pending":false}` {
		t.Fatalf("list output = %s, want empty comments", out)
	}
}

func TestWikiModule_RoundTripsThroughRealRegistration(t *testing.T) {
	infos := registeredOnly(t, "wiki")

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

	out, err := e.Handle(context.Background(), "wiki", "feed", json.RawMessage(`{"tag":"golang"}`))
	if err != nil {
		t.Fatalf("Handle(feed): %v", err)
	}
	if string(out) != `{"revisions":[]}` {
		t.Fatalf("feed output = %s, want empty revisions", out)
	}
}

func TestSwarmModule_RoundTripsThroughRealRegistration(t *testing.T) {
	infos := registeredOnly(t, "swarm")

	e, err := engine.New(infos, engine.WithDataDir(t.TempDir()))
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { e.Shutdown(context.Background()) })

	if _, err := e.Handle(context.Background(), "swarm", "status", nil); err != nil {
		t.Fatalf("Handle(status): %v", err)
	}
}
