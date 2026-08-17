package engine

import (
	"encoding/json"
	"fmt"

	uchat "nod3zer0/hyfae-v2/backend/pkg/chat"
	"nod3zer0/hyfae-v2/backend/pkg/comment"
	"nod3zer0/hyfae-v2/backend/pkg/friendship"
	"nod3zer0/hyfae-v2/backend/pkg/network"
	"nod3zer0/hyfae-v2/backend/pkg/relay"
	"nod3zer0/hyfae-v2/backend/pkg/rendezvous"
	"nod3zer0/hyfae-v2/backend/pkg/swarm"
	"nod3zer0/hyfae-v2/backend/pkg/twitter"
	"nod3zer0/hyfae-v2/backend/pkg/wiki"
)

// StartRelaySync wires this engine's services into a live relay Manager,
// mirroring the sequence cmd/hyfae_ffi/engine.go performs in production:
// create a pool + registry, let each module register its subscriptions,
// connect to configured relays (via the engine's own relay.Service config),
// then hand the resulting Manager/pool to each service that needs to
// publish or query relay state. The unnamed onUiEvent func type (rather
// than a package-specific named type) is assignable to every module's
// RegisterSync signature without conversion.
func (e *Engine) StartRelaySync(onUiEvent func(typ, mod, op string, payload []byte)) *relay.Manager {
	registry := relay.NewRegistry()
	pool := relay.InitPool(e.ctx)

	network.RegisterSync(e.ctx, e.db, registry)
	twitter.RegisterSync(e.ctx, e.db, registry, pool, onUiEvent)
	uchat.RegisterSync(e.ctx, e.db, registry, pool, onUiEvent)
	friendship.RegisterSync(e.ctx, e.db, registry, onUiEvent)
	swarm.RegisterSync(e.ctx, e.db, registry, onUiEvent)
	rendezvous.RegisterSync(e.ctx, e.db, registry)
	rendezvous.RegisterWantlistSync(e.ctx, e.db, registry, onUiEvent)
	rendezvous.RegisterFulfillmentSync(e.ctx, e.db, registry)
	wiki.RegisterSync(e.ctx, e.db, registry, onUiEvent)
	comment.RegisterSync(e.ctx, e.db, registry, onUiEvent)

	mgr := relay.StartupSync(e.ctx, e.db, pool, registry)

	e.relaySvc.SetManager(mgr)
	e.twitterSvc.SetManager(mgr)
	e.networkSvc.SetManager(mgr)
	e.chatSvc.SetPool(pool)
	e.friendshipSvc.SetManager(mgr)
	e.wikiSvc.SetManager(mgr)
	e.commentSvc.SetManager(mgr)
	if sw, ok := e.swarmSvc.(*swarm.Service); ok {
		sw.SetManager(mgr)
	}

	// Wires the manager + evaluator into bridge.go/wantlist.go/gossip_sync.go's
	// singletons (their subscriptions were already registered above, before mgr
	// existed) — mirrors cmd/hyfae_ffi/engine.go's production sequence. Without
	// this, relay bridging and wantlist fulfillment are registered but inert.
	e.rendezvousSvc = rendezvous.NewService(e.db, mgr)
	e.rendezvousSvc.StartEvaluator(e.ctx, onUiEvent)

	return mgr
}

// ConfigureRelay registers a relay URL for this engine and assigns it a
// role (inbox/outbox/general/topic), going through relay.Service.Handle
// exactly as the production RPC path does (URL scheme validation included).
func (e *Engine) ConfigureRelay(url, relayType string) error {
	addPayload, err := json.Marshal(map[string]any{"url": url, "isCustom": true})
	if err != nil {
		return err
	}
	if _, err := e.relaySvc.Handle("add", addPayload); err != nil {
		return fmt.Errorf("add relay: %w", err)
	}

	setPayload, err := json.Marshal(map[string]string{"url": url, "relayType": relayType})
	if err != nil {
		return err
	}
	if _, err := e.relaySvc.Handle("set_type", setPayload); err != nil {
		return fmt.Errorf("set relay type: %w", err)
	}
	return nil
}
