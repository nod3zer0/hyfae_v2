// Package demo is a throwaway module proving the module contract's shape
// end to end: one operation, one subscription, one notification. Ticket
// 01 in .scratch/lvp-implementation/issues/ calls for its own deletion
// once a real module (friendship, ticket 06) exercises the same paths.
package demo

import (
	"context"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
)

func init() {
	module.Register(&Demo{})
}

// Demo needs no state of its own: Subscriptions' Handle receives the same
// module.Context Provision would have, so there's nothing to capture.
type Demo struct{}

func (*Demo) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{
		ID:  "demo",
		New: func() module.Module { return &Demo{} },
	}
}

var (
	_ module.Handler    = (*Demo)(nil)
	_ module.Subscriber = (*Demo)(nil)
)

// EchoRequest is demo.echo's request shape.
type EchoRequest struct {
	Message string `json:"message"`
}

// EchoResponse is demo.echo's response shape.
type EchoResponse struct {
	Message string `json:"message"`
}

func (*Demo) Operations() []module.Operation {
	return []module.Operation{
		module.Op("echo", func(_ context.Context, req EchoRequest) (EchoResponse, error) {
			return EchoResponse{Message: req.Message}, nil
		}),
	}
}

func (*Demo) Subscriptions() []module.Subscription {
	return []module.Subscription{
		{
			Name: "kind1",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{1}}
			},
			Handle: func(ctx module.Context, evt *nostr.Event) error {
				return ctx.Notify.Notify(ctx, module.Notification{
					Type:    "demo.event.seen",
					For:     evt.PubKey,
					Payload: evt.Content,
				})
			},
		},
	}
}
