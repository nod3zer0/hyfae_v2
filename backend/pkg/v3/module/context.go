package module

import (
	"context"
	"log/slog"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/messaging"
)

// Notifier delivers an author-aware Notification. A module never notifies
// as another module — the host fills in Notification.Module itself.
type Notifier interface {
	Notify(ctx context.Context, n Notification) error
}

// Context is everything the host hands a module. It embeds
// context.Context, so a module never writes context.Background() itself.
//
// Every field is concretely typed rather than an untyped bag, because
// each dependency is first-party and fixed. The one deliberate exception
// is Module, since resolving a sibling module is genuinely open-ended.
//
// Context grows as later tickets land: storage and trust scoring are not
// wired in yet.
type Context struct {
	context.Context

	// Identity signs on behalf of the running node. A module reaches key
	// material only through this — never by reading storage directly.
	Identity identity.Signer
	// Seal gift-wraps and publishes an encrypted event to a recipient (or
	// reverses that), replacing every module's own hand-rolled sequence.
	// Nil until both a signer and a publisher are configured.
	Seal messaging.Sealer
	// Notify is pre-bound to the owning module's ID.
	Notify Notifier
	// Log is pre-tagged with the owning module's ID. No module ever
	// constructs or names its own logger.
	Log *slog.Logger
	Now func() time.Time

	resolve func(id string) (any, error)
}

// ContextParams supplies the per-module dependencies NewContext wires
// into a Context. Intended for host code (the engine), not modules.
type ContextParams struct {
	Parent   context.Context
	Identity identity.Signer
	Seal     messaging.Sealer
	Notify   Notifier
	Log      *slog.Logger
	Now      func() time.Time
	Resolve  func(id string) (any, error)
}

// NewContext constructs a Context for a specific module. Called by the
// host; module code never calls this directly.
func NewContext(p ContextParams) Context {
	now := p.Now
	if now == nil {
		now = time.Now
	}
	return Context{
		Context:  p.Parent,
		Identity: p.Identity,
		Seal:     p.Seal,
		Notify:   p.Notify,
		Log:      p.Log,
		Now:      now,
		resolve:  p.Resolve,
	}
}

// Module resolves a sibling module by ID, refusable by the host. This is
// the only sanctioned dynamic lookup in the contract, used instead of one
// feature module importing another's package directly.
func (c Context) Module(id string) (any, error) {
	return c.resolve(id)
}
