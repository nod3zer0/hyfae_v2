//go:build nop2p

package main

import (
	v3swarm "nod3zer0/hyfae-v2/backend/pkg/v3/modules/swarm"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/media"
)

// wireSwarm is the nop2p twin of wire_swarm.go: register the announcing
// swarm stub (same module ID, same operation names, every operation
// answering "P2P not available on this platform" in-band — the honesty
// rule) and wire nothing. There is no host to hook, so the Bitswap
// source stays in its not-yet-wired state: Fetch fails fast with
// ErrNotExist and the media walk falls straight through to HTTP, and
// SetOnPut stays nil so puts never seed a blockstore that doesn't exist.
func wireSwarm(modules map[string]module.ModuleInfo, _ *media.BitswapSource, _ *media.Media) {
	swarmMod := &v3swarm.Swarm{}
	swarmInfo := swarmMod.HyfaeModule()
	swarmInfo.New = func() module.Module { return swarmMod }
	modules["swarm"] = swarmInfo
}
