// Package standard_test proves the full path: a module registers itself
// purely by being blank-imported into the manifest (standard.go), and the
// engine built from module.Registered() dispatches to it and delivers
// events to it with no engine-level code aware "demo" exists.
package standard_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	_ "nod3zer0/hyfae-v2/backend/pkg/v3/modules/standard"
)

func TestDemoModule_RoundTripsThroughRealRegistration(t *testing.T) {
	infos := module.Registered()
	if _, ok := infos["demo"]; !ok {
		t.Fatal("demo module was not registered by importing the manifest")
	}

	notifier := &module.MemoryNotifier{}
	e, err := engine.New(infos, engine.WithNotifier(notifier))
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { e.Shutdown(context.Background()) })

	out, err := e.Handle(context.Background(), "demo", "echo", json.RawMessage(`{"message":"hello"}`))
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if string(out) != `{"message":"hello"}` {
		t.Fatalf("echo output = %s, want %s", out, `{"message":"hello"}`)
	}

	e.DeliverEvent(&nostr.Event{Kind: 1, PubKey: "npub-under-test", Content: "hi"})

	notifs := notifier.All()
	if len(notifs) != 1 {
		t.Fatalf("notifications = %d, want 1", len(notifs))
	}
	if notifs[0].Module != "demo" {
		t.Fatalf("notification.Module = %q, want %q", notifs[0].Module, "demo")
	}
	if notifs[0].For != "npub-under-test" {
		t.Fatalf("notification.For = %q, want %q", notifs[0].For, "npub-under-test")
	}
}
