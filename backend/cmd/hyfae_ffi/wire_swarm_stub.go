//go:build nop2p

package main

import (
	"context"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/media"
	v3swarm "nod3zer0/hyfae-v2/backend/pkg/v3/modules/swarm"
)

// wireSwarm is the nop2p twin of wire_swarm.go: register the announcing
// swarm stub (same module ID, same operation names, every operation
// answering "P2P not available on this platform" in-band — the honesty
// rule) and wire nothing. There is no host to hook, so the Bitswap
// source stays in its not-yet-wired state: Fetch fails fast with
// ErrNotExist and the media walk falls straight through to HTTP, and
// SetOnPut stays nil so puts never seed a blockstore that doesn't exist.
//
// The candidate closure (ADR 0038) is nil for the same reason in
// miniature: a browser tier that ingests no peer-address events knows
// nobody to who-has, and the webrtc rung declines with the ladder's own
// ErrNotExist before anyone notices it is there. Ticket 02's ingestion
// work is what replaces this nil with a real view.
func wireSwarm(modules map[string]module.ModuleInfo, _ *media.BitswapSource, _ *media.Media) func(context.Context, string) []string {
	swarmMod := &v3swarm.Swarm{}
	swarmInfo := swarmMod.HyfaeModule()
	swarmInfo.New = func() module.Module { return swarmMod }
	modules["swarm"] = swarmInfo
	return nil
}
