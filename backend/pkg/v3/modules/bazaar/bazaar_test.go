package bazaar_test

import (
	"context"
	"encoding/json"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	bazaar "nod3zer0/hyfae-v2/backend/pkg/v3/modules/bazaar"
)

func newEngine(t *testing.T) *engine.Engine {
	t.Helper()
	e, err := engine.New(map[string]module.ModuleInfo{
		"bazaar": (&bazaar.Bazaar{}).HyfaeModule(),
	})
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { e.Shutdown(context.Background()) })
	return e
}

func TestBazaar_NeedsNoIdentityPublisherOrStoreToBoot(t *testing.T) {
	// The point of this module: engine.New succeeds with zero options at
	// all, since Bazaar implements neither Provisioner nor Validator.
	newEngine(t)
}

func TestBazaar_ListItemsReturnsTheDemoCatalogue(t *testing.T) {
	e := newEngine(t)

	out, err := e.Handle(context.Background(), "bazaar", "items.list", json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("Handle(items.list): %v", err)
	}
	var resp bazaar.ListItemsResponse
	if err := json.Unmarshal(out, &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(resp.Items) != 2 {
		t.Fatalf("Items = %+v, want 2 demo listings", resp.Items)
	}
	if resp.Items[0].Title != "Power Drill" || resp.Items[1].Title != "Garden Hose (50ft)" {
		t.Fatalf("Items = %+v, want the fixed demo catalogue", resp.Items)
	}
}

func TestBazaar_CreateItemAcknowledgesWithoutPersisting(t *testing.T) {
	e := newEngine(t)

	out, err := e.Handle(context.Background(), "bazaar", "items.create", json.RawMessage(`{"title":"Ladder","description":"6ft aluminum","type":"available"}`))
	if err != nil {
		t.Fatalf("Handle(items.create): %v", err)
	}
	var created bazaar.CreateItemResponse
	if err := json.Unmarshal(out, &created); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if created.Status != "created" || created.ID == "" {
		t.Fatalf("CreateItem response = %+v, want a created acknowledgement", created)
	}

	// The demo module never persists — a subsequent list call must
	// return exactly the same fixed catalogue, not the just-created item.
	out, err = e.Handle(context.Background(), "bazaar", "items.list", json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("Handle(items.list): %v", err)
	}
	var list bazaar.ListItemsResponse
	if err := json.Unmarshal(out, &list); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(list.Items) != 2 {
		t.Fatalf("Items after create = %+v, want the unchanged demo catalogue", list.Items)
	}
}
