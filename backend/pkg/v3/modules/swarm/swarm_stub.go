//go:build nop2p

// Package swarm carries the existing P2P layer (pkg/swarm: Yggdrasil
// transport, libp2p, Bitswap content exchange) into the new module
// contract. On a nop2p build there is no P2P layer to carry: this stub
// registers the same module ID with the same operation names, so the
// engine boots and the frontend's operation vocabulary is unchanged,
// but every operation answers with an announced-unavailable response
// instead of forwarding to a real host. The honesty rule (tickets
// 25/35) applies: P2P being off this platform is stated in-band, never
// implied by an operation silently missing.
//
// Unlike pkg/swarm's own service_stub.go, this twin imports nothing
// from pkg/swarm or pkg/store — a js/wasm build (the reason nop2p
// matters for the browser tier) must not drag the legacy stack in at
// all, and a nop2p linux build gains nothing from stubbing a database
// the answers never read.
package swarm

import (
	"context"
	"encoding/json"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
)

func init() {
	module.Register(&Swarm{})
}

// Swarm is the module. On this platform it owns nothing — no database,
// no host, no worker — so there is no Provision/Cleanup lifecycle to
// run either; the module is inert except for answering operations.
type Swarm struct{}

// LivePeerPubs matches the native module's zero-state answer. Direct peer
// discovery is unavailable on this tier, so it never supplies candidates.
func (*Swarm) LivePeerPubs(context.Context, int) []string {
	return nil
}

func (*Swarm) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{
		ID:  "swarm",
		New: func() module.Module { return &Swarm{} },
	}
}

var (
	_ module.Handler = (*Swarm)(nil)
)

// unavailable is the one in-band answer every operation gives on this
// platform. Kept shape-compatible with the real build's responses
// (status keys, list shapes) so a frontend rendering the real swarm
// panel degrades to zeros and the message, never to a parse error.
func unavailable(operation string) (json.RawMessage, error) {
	switch operation {
	case "status":
		return json.Marshal(map[string]any{
			"running": false,
			"p2p":     false,
			"message": "P2P not available on this platform",
		})
	case "config.get":
		return json.Marshal(map[string]any{
			"p2p":     false,
			"message": "P2P not available on this platform",
		})
	case "peers.list":
		return json.Marshal([]any{})
	case "stats.local", "stats.community":
		return json.Marshal(map[string]any{
			"bytesSent": 0, "bytesReceived": 0,
			"blocksSent": 0, "blocksReceived": 0,
			"peerCount": 0, "localBlocks": 0,
		})
	case "peers.addrs", "routes.list":
		return json.Marshal([]any{})
	case "routes.stats":
		return json.Marshal(map[string]any{
			"totalRoutes":   0,
			"peersWithAddr": 0,
		})
	case "seeders.find":
		return json.Marshal([]any{})
	case "ygg.status":
		return json.Marshal(map[string]any{"available": false})
	default:
		// start, stop, peers.connect, config.set, media.cached and any
		// future operation without a read-only shape: a plain
		// unavailable status, the same shape pkg/swarm's service_stub
		// answers with.
		return json.Marshal(map[string]any{
			"status":  "unavailable",
			"message": "P2P not available on this platform",
		})
	}
}

func (s *Swarm) Operations() []module.Operation {
	ops := make([]module.Operation, len(operations))
	for i, name := range operations {
		name := name
		ops[i] = module.Operation{
			Name: name,
			Invoke: func(_ context.Context, payload json.RawMessage) (json.RawMessage, error) {
				return unavailable(name)
			},
		}
	}
	return ops
}
