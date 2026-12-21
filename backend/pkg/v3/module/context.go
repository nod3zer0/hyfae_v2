package module

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/messaging"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

// Notifier delivers an author-aware Notification. A module never notifies
// as another module — the host fills in Notification.Module itself.
type Notifier interface {
	Notify(ctx context.Context, n Notification) error
}

// OutboxRecorder is the sync module's signed-public-event seam. Authoring
// modules hand it exact signed JSON; sync carries it in self-encrypted records
// and republishes the same event without inventing a second authoring path.
type OutboxRecorder interface {
	RecordOutbox(ctx context.Context, rawEvent string) error
}

// Context is everything the host hands a module. It embeds
// context.Context, so a module never writes context.Background() itself.
//
// Every field is concretely typed rather than an untyped bag, because
// each dependency is first-party and fixed. The one deliberate exception
// is Module, since resolving a sibling module is genuinely open-ended.
//
// Context grows as later tickets land: trust scoring is not wired in yet.
type Context struct {
	context.Context

	// Identity signs on behalf of the running node. A module reaches key
	// material only through this — never by reading storage directly.
	Identity identity.Signer
	// Seal gift-wraps and publishes an encrypted event to a recipient (or
	// reverses that), replacing every module's own hand-rolled sequence.
	// Nil until both a signer and a publisher are configured.
	//
	// Seal and Publish are deliberately two separate fields rather than
	// one "send" primitive with an encrypt flag: nothing but the field a
	// module chooses decides whether content goes out world-readable or
	// gift-wrapped, so reach for Seal by default and use Publish only for
	// content that is meant to be public — never the reverse.
	Seal messaging.Sealer
	// Publish sends a plain, unencrypted, already-signed event to the
	// network — for public content (e.g. a tagged post) meant to be
	// readable by any standard Nostr client, not just one holding the
	// right key like Seal's gift-wrapped messages. Nil until a publisher
	// is configured. See Seal's doc comment: picking the wrong one of
	// these two fields is not caught by the compiler.
	Publish messaging.Publisher
	// Store is the node's persistent storage. Nil until the host is
	// configured with one — a module that needs storage should fail its
	// own Validate rather than nil-dereference on first use.
	Store repository.Store
	// DataDir is the node's data directory, for a module that needs a
	// filesystem path of its own (e.g. a separate on-disk store predating
	// Store, or blob storage) rather than a nil-vs-unset check. Empty means
	// unset, not necessarily invalid — a module decides what that means for
	// itself, the same way an empty DataDir has always meant "current
	// working directory" for the pre-v3 engine.
	DataDir string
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
	Publish  messaging.Publisher
	Store    repository.Store
	DataDir  string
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
		Publish:  p.Publish,
		Store:    p.Store,
		DataDir:  p.DataDir,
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
	if c.resolve == nil {
		return nil, fmt.Errorf("module %q: resolver unavailable", id)
	}
	return c.resolve(id)
}
