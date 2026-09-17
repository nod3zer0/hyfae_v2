// Package module defines the contract a Hyfae backend module implements.
//
// A module implements exactly one required method, HyfaeModule, and any
// number of optional capabilities, detected by the host via interface
// satisfaction. Adding a module to the running system never requires a
// change to host code — only a registration entry (see Register) and a
// blank import from the module manifest.
package module

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"

	"github.com/nbd-wtf/go-nostr"
)

// ErrInvalidRequest is returned (wrapped) when an operation's payload
// cannot be unmarshaled into its declared request type.
var ErrInvalidRequest = errors.New("module: invalid request")

// Module is the entire mandatory contract. Everything else is opt-in.
type Module interface {
	// HyfaeModule returns this module's identity and constructor. It must
	// not have side effects — it is called once, at registration, before
	// the module is ever constructed.
	HyfaeModule() ModuleInfo
}

// ModuleInfo names a module and provides its constructor.
type ModuleInfo struct {
	// ID is the module's routing key — used for operation dispatch, log
	// tagging, and subscription ownership. Must be unique across every
	// registered module.
	ID string
	// New returns a fresh, zero-configured instance. It must not have
	// side effects; real setup happens in Provision.
	New func() Module
}

// Provisioner is implemented by a module that needs the host's substrate
// before it can do anything. A module that doesn't implement Provisioner
// is used exactly as New() returned it.
type Provisioner interface {
	Provision(Context) error
}

// Validator is implemented by a module that wants to reject a bad
// configuration before the engine finishes booting. A Validate error
// aborts startup before any subscription is connected and before any
// other module's background work begins.
type Validator interface {
	Validate() error
}

// Handler is implemented by a module that exposes operations through the
// engine's dispatch path.
type Handler interface {
	Operations() []Operation
}

// Subscriber is implemented by a module that wants a live stream of Nostr
// events matching a filter. The host owns starting, restarting, and
// stopping delivery — a module never spawns its own goroutine for this.
type Subscriber interface {
	Subscriptions() []Subscription
}

// Worker is implemented by a module with background work that doesn't fit
// the declared-subscription shape. The host runs Run in a supervised
// goroutine and expects it to return promptly once ctx is done.
type Worker interface {
	Run(ctx context.Context) error
}

// CleanerUpper is implemented by a module holding a resource that needs
// explicit release. Cleanup runs once, after Run (if any) has returned.
type CleanerUpper interface {
	Cleanup() error
}

// Operation is one named request/response pair a module exposes. Callers
// never construct an Operation by hand — use Op.
type Operation struct {
	Name   string
	Invoke func(context.Context, json.RawMessage) (json.RawMessage, error)
	// ReqType and RespType are the concrete Req/Resp types Op was
	// instantiated with — carried through for reflection-based tooling
	// (e.g. generating API documentation from the module registry) that
	// has no other way to recover them, since Invoke itself only closes
	// over json.RawMessage. Never nil for an Operation built via Op.
	ReqType, RespType reflect.Type
}

// Op adapts a typed handler into an Operation. It owns unmarshaling the
// request, marshaling the response, and reporting a malformed request as
// ErrInvalidRequest rather than a raw JSON error reaching the caller.
func Op[Req, Resp any](name string, fn func(context.Context, Req) (Resp, error)) Operation {
	return Operation{
		Name:     name,
		ReqType:  reflect.TypeOf(*new(Req)),
		RespType: reflect.TypeOf(*new(Resp)),
		Invoke: func(ctx context.Context, payload json.RawMessage) (json.RawMessage, error) {
			var req Req
			if len(payload) > 0 {
				if err := json.Unmarshal(payload, &req); err != nil {
					return nil, fmt.Errorf("%w: %s: %v", ErrInvalidRequest, name, err)
				}
			}
			resp, err := fn(ctx, req)
			if err != nil {
				return nil, err
			}
			out, err := json.Marshal(resp)
			if err != nil {
				return nil, fmt.Errorf("%s: marshal response: %w", name, err)
			}
			return out, nil
		},
	}
}

// Subscription declares a module's interest in a live stream of events.
// Filter is a closure, not a value, so it can be re-evaluated when the
// host's identity or configuration changes. The host keys installed
// subscriptions by ModuleID+"/"+Name, so re-collecting a module's
// subscriptions replaces its entries rather than accumulating duplicates.
type Subscription struct {
	// Name is unique within the module.
	Name string
	// Namespace optionally names a NIP-32 label namespace this
	// subscription owns; the host arbitrates namespace collisions at
	// registration time instead of leaving modules to guess at runtime.
	Namespace string
	Filter    func(Context) nostr.Filter
	// Handle receives the same Context Filter was evaluated against, not
	// a bare context.Context — a handler almost always needs to notify or
	// look up a sibling module, and the host has already built the
	// Context by the time it dispatches here.
	Handle func(Context, *nostr.Event) error
}

// Notification is an author-aware event delivered through the host's
// notifier — distinct from a generic "something changed" signal, which
// has no addressee. A Notification always names who it's for.
type Notification struct {
	// Module is filled in by the host from the sending module's ID; a
	// module cannot notify as another module.
	Module string
	// Type names the notification within the sending module's own
	// vocabulary, e.g. "comment.received".
	Type string
	// For identifies who the notification concerns.
	For     string
	Payload any
}
