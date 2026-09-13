package engine_test

import (
	"context"
	"testing"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/messaging"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
)

// publishModule proves a module reaches the network only through
// module.Context.Publish, exercising it the same way senderModule
// (sealer_test.go) exercises Seal.
type publishModule struct {
	publish messaging.Publisher
}

func (m *publishModule) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "publish-user", New: func() module.Module { return m }}
}

func (m *publishModule) Provision(ctx module.Context) error {
	m.publish = ctx.Publish
	return nil
}

func TestEngine_ModuleReceivesTheConfiguredPublisherThroughContext(t *testing.T) {
	var published []nostr.Event
	pub := messaging.PublisherFunc(func(_ context.Context, evt nostr.Event) error {
		published = append(published, evt)
		return nil
	})

	m := &publishModule{}
	e, err := engine.New(map[string]module.ModuleInfo{
		"publish-user": m.HyfaeModule(),
	}, engine.WithPublisher(pub))
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { e.Shutdown(context.Background()) })

	if m.publish == nil {
		t.Fatal("module did not see a non-nil Context.Publish despite WithPublisher")
	}
	if err := m.publish.Publish(context.Background(), nostr.Event{Kind: 1, Content: "hi"}); err != nil {
		t.Fatalf("Publish: %v", err)
	}
	if len(published) != 1 || published[0].Content != "hi" {
		t.Fatalf("published = %+v, want exactly one event with content %q", published, "hi")
	}
}

func TestEngine_WithoutWithPublisherContextPublishIsNil(t *testing.T) {
	m := &publishModule{}
	e, err := engine.New(map[string]module.ModuleInfo{
		"publish-user": m.HyfaeModule(),
	})
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { e.Shutdown(context.Background()) })

	if m.publish != nil {
		t.Fatal("module saw a non-nil Context.Publish despite no WithPublisher option")
	}
}
