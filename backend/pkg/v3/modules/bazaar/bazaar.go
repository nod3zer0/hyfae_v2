// Package bazaar is a deliberately trivial module kept purely as a
// demonstration of the module contract's own modularity (ticket 17):
// unlike every other v3 module, it needs no identity, no publisher, and
// no store — it implements nothing but Module and Handler, proving
// those two are the only capabilities the contract actually requires.
// Its data is intentionally canned, matching the pre-v3 pkg/bazaar's own
// scope exactly (a demo, never a real marketplace).
//
// The pre-v3 backend/pkg/bazaar this was ported from used to sit beside it,
// reachable only via cmd/httpapi -> pkg/engine, and was kept because the
// Flutter app still talked to that engine until the cutover. The cutover
// happened and both of those packages are gone, so this module is the only
// bazaar left — the demo catalogue it ported is no longer duplicated.
package bazaar

import (
	"context"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
)

func init() {
	module.Register(&Bazaar{})
}

// Bazaar is the module. It carries no state: every operation's output is
// fixed, by design.
type Bazaar struct{}

func (*Bazaar) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{
		ID:  "bazaar",
		New: func() module.Module { return &Bazaar{} },
	}
}

var _ module.Handler = (*Bazaar)(nil)

// Item is one bazaar listing.
type Item struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Owner       string `json:"owner"`
	// Type is "available" (the owner is offering it) or "needed" (the
	// owner is looking for it).
	Type  string  `json:"type"`
	Trust float64 `json:"trust"`
}

type ListItemsRequest struct{}

type ListItemsResponse struct {
	Items []Item `json:"items"`
}

type CreateItemRequest struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Type        string `json:"type"`
}

// CreateItemResponse acknowledges a listing without ever persisting one —
// see handleCreateItem's own doc comment for why that's the intended
// behavior, not an unfinished stub.
type CreateItemResponse struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

func (b *Bazaar) Operations() []module.Operation {
	return []module.Operation{
		module.Op("items.list", b.handleListItems),
		module.Op("items.create", b.handleCreateItem),
	}
}

// handleListItems returns fixed demo data, ported verbatim from the
// pre-v3 pkg/bazaar, which never touched real storage either.
func (b *Bazaar) handleListItems(context.Context, ListItemsRequest) (ListItemsResponse, error) {
	return ListItemsResponse{
		Items: []Item{
			{ID: "1", Title: "Power Drill", Description: "Cordless 20V drill, borrowing allowed for 3 days.", Owner: "npub1...gardener", Type: "available", Trust: 0.92},
			{ID: "2", Title: "Garden Hose (50ft)", Description: "Looking for a garden hose to use this weekend.", Owner: "npub1...neighbor", Type: "needed", Trust: 0.85},
		},
	}, nil
}

// handleCreateItem acknowledges a listing without persisting it,
// matching the pre-v3 module's own dummy behavior exactly: bazaar exists
// to demonstrate that the module contract needs nothing more than
// Module+Handler to be real and dispatchable, not to be an actual
// marketplace.
func (b *Bazaar) handleCreateItem(context.Context, CreateItemRequest) (CreateItemResponse, error) {
	return CreateItemResponse{ID: "3", Status: "created"}, nil
}
