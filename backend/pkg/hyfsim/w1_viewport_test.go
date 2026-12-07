package hyfsim_test

import (
	"context"
	"encoding/json"
	"testing"
)

// W1 (Verenia SPEC): a persona who subscribes to tags via
// retention.interest.set gets a tags:[...] viewport from
// composedFeedRequest — the subscription routes the feed, the
// circular starvation is gone. A persona with no subscriptions keeps
// the strongestTag fallback (today's shape).
func TestComposedFeedRequest_SubscriptionsRouteViewport(t *testing.T) {
	_, world, _, shutdown := bootComposedWorld(t)
	defer shutdown()
	alice := world.Persona("alice")
	if alice == nil {
		t.Fatalf("alice missing")
	}

	// Subscribe alice to mycology via interest.set (the same op the
	// Verenia audience pre-seeding beats will use).
	if _, err := alice.Act(context.Background(), "retention", "interest.set",
		json.RawMessage(`{"tags":["mycology"]}`)); err != nil {
		t.Fatalf("interest.set mycology: %v", err)
	}

	req, composed := alice.ComposedFeedRequestForTest(context.Background())
	if composed != "mycology" {
		t.Fatalf("composed tag = %q, want the subscribed tag mycology", composed)
	}
	tags, _ := req["tags"].([]string)
	if len(tags) != 1 || tags[0] != "mycology" {
		raw, _ := json.Marshal(req["tags"])
		t.Fatalf("request tags = %s, want [mycology]", raw)
	}
	if _, has := req["tag"]; has {
		t.Fatalf("request still carries the single-tag field alongside tags")
	}

	// The fallback: a persona with no subscriptions composes from
	// strongestTag. Subscribe alice to nothing by clearing (tags:
	// []) — an empty set unsubscribes all.
	if _, err := alice.Act(context.Background(), "retention", "interest.set",
		json.RawMessage(`{"tags":[]}`)); err != nil {
		t.Fatalf("interest.set clear: %v", err)
	}
	_, composed2 := alice.ComposedFeedRequestForTest(context.Background())
	if composed2 == "mycology" {
		t.Fatalf("cleared subscription still routes the viewport")
	}
}
