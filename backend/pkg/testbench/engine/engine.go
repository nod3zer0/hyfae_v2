package engine

import (
	"context"
	"fmt"
	"path/filepath"

	"nod3zer0/hyfae-v2/backend/pkg/chat"
	"nod3zer0/hyfae-v2/backend/pkg/comment"
	"nod3zer0/hyfae-v2/backend/pkg/friendship"
	"nod3zer0/hyfae-v2/backend/pkg/identity"
	"nod3zer0/hyfae-v2/backend/pkg/network"
	"nod3zer0/hyfae-v2/backend/pkg/relay"
	"nod3zer0/hyfae-v2/backend/pkg/rendezvous"
	"nod3zer0/hyfae-v2/backend/pkg/router"
	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/swarm"
	"nod3zer0/hyfae-v2/backend/pkg/twitter"
	"nod3zer0/hyfae-v2/backend/pkg/wiki"
)

type Engine struct {
	db            *store.DB
	ctx           context.Context
	identitySvc   *identity.Service
	twitterSvc    *twitter.Service
	networkSvc    *network.Service
	chatSvc       *chat.Service
	relaySvc      *relay.Service
	swarmSvc      router.Module
	friendshipSvc *friendship.Service
	rendezvousSvc *rendezvous.Service
	wikiSvc       *wiki.Service
	commentSvc    *comment.Service
}

// NewEngine creates a new testbench engine with the specified database path.
// Use ":memory:" for ephemeral testing or a file path for persistent scenarios.
func NewEngine(dbPath string) (*Engine, error) {
	// Open database
	db, err := store.Open(dbPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	ctx := context.Background()

	// Initialize services in the same order as hyfae_ffi/engine.go
	// Network service first (dependency for twitter/reddit)
	networkSvc := network.NewService(db)

	// Twitter service depends on network for WoT scoring
	twitterSvc := twitter.NewService(db, networkSvc)

	// Identity service for account generation
	identitySvc := identity.NewService(db)

	// Relay service for connection management
	relaySvc := relay.NewService(db)

	// Chat service (no event emitter needed for testbench)
	emitFunc := func(typ, mod, op string, payload []byte) {
		// No-op for testbench - we don't need UI events
	}
	chatSvc := chat.NewService(db, emitFunc)

	// Friendship service (NIP-59 gift-wrapped friend requests)
	friendshipSvc := friendship.NewService(db, emitFunc)

	// Swarm service — dataDir is the directory containing the database
	dataDir := filepath.Dir(dbPath)
	if dbPath == ":memory:" {
		dataDir = "."
	}
	swarmSvc := swarm.NewService(db, dataDir)

	// Wiki service depends on network for WoT scoring, same as twitter/reddit
	wikiSvc := wiki.NewService(db, networkSvc)

	// Comment service - generic, no dependency on any other module's scoring.
	commentSvc := comment.NewService(db)

	return &Engine{
		db:            db,
		ctx:           ctx,
		identitySvc:   identitySvc,
		twitterSvc:    twitterSvc,
		networkSvc:    networkSvc,
		chatSvc:       chatSvc,
		relaySvc:      relaySvc,
		swarmSvc:      swarmSvc,
		friendshipSvc: friendshipSvc,
		wikiSvc:       wikiSvc,
		commentSvc:    commentSvc,
	}, nil
}

// Close closes the database connection
func (e *Engine) Close() error {
	if e.db != nil {
		return e.db.Close()
	}
	return nil
}

// DB returns the database connection for direct access
func (e *Engine) DB() *store.DB {
	return e.db
}

// IdentityService returns the identity service
func (e *Engine) IdentityService() *identity.Service {
	return e.identitySvc
}

// TwitterService returns the twitter service
func (e *Engine) TwitterService() *twitter.Service {
	return e.twitterSvc
}

// NetworkService returns the network service
func (e *Engine) NetworkService() *network.Service {
	return e.networkSvc
}

// ChatService returns the chat service
func (e *Engine) ChatService() *chat.Service {
	return e.chatSvc
}

// RelayService returns the relay service
func (e *Engine) RelayService() *relay.Service {
	return e.relaySvc
}

// SwarmService returns the swarm service as a router.Module
func (e *Engine) SwarmService() router.Module {
	return e.swarmSvc
}

// FriendshipService returns the friendship service
func (e *Engine) FriendshipService() *friendship.Service {
	return e.friendshipSvc
}

// Context returns the engine context
func (e *Engine) Context() context.Context {
	return e.ctx
}

// RendezvousService returns the rendezvous service. Only non-nil after
// StartRelaySync has run (mirrors production's ordering — the service needs a live
// relay.Manager to construct).
func (e *Engine) RendezvousService() *rendezvous.Service {
	return e.rendezvousSvc
}

// WikiService returns the wiki service
func (e *Engine) WikiService() *wiki.Service {
	return e.wikiSvc
}

// CommentService returns the generic NIP-22 comment service.
func (e *Engine) CommentService() *comment.Service {
	return e.commentSvc
}
