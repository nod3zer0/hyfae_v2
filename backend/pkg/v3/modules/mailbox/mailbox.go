// Package mailbox retains family-addressed encrypted envelopes without taking
// custody of the social key or attempting decryption. It is intended for
// independently keyed availability devices.
package mailbox

import (
	"context"
	"fmt"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

func init() { module.Register(&Mailbox{}) }

type Mailbox struct {
	notes  repository.NoteRepository
	pins   repository.PinRepository
	family string
	now    func() time.Time
}

func (*Mailbox) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "mailbox", New: func() module.Module { return &Mailbox{} }}
}

var (
	_ module.Provisioner = (*Mailbox)(nil)
	_ module.Validator   = (*Mailbox)(nil)
	_ module.Handler     = (*Mailbox)(nil)
	_ module.Subscriber  = (*Mailbox)(nil)
)

func (m *Mailbox) Provision(ctx module.Context) error {
	m.now = ctx.Now
	if ctx.Store != nil {
		m.notes = ctx.Store.Notes()
		m.pins = ctx.Store.Pins()
	}
	return nil
}

func (m *Mailbox) Validate() error {
	if m.notes == nil || m.pins == nil {
		return fmt.Errorf("mailbox: no note/pin store configured")
	}
	return nil
}

type ConfigureRequest struct {
	Family string `json:"family"`
}

type ConfigureResponse struct {
	Family string `json:"family"`
}

func (m *Mailbox) Operations() []module.Operation {
	return []module.Operation{
		module.Op("configure", func(_ context.Context, req ConfigureRequest) (ConfigureResponse, error) {
			if len(req.Family) != 64 {
				return ConfigureResponse{}, fmt.Errorf("mailbox: family must be a social pubkey")
			}
			m.family = req.Family
			return ConfigureResponse{Family: m.family}, nil
		}),
	}
}

func (m *Mailbox) Subscriptions() []module.Subscription {
	return []module.Subscription{{
		Name: "family-envelopes",
		Filter: func(module.Context) nostr.Filter {
			if m.family == "" {
				return nostr.Filter{Kinds: []int{-1}}
			}
			return nostr.Filter{Kinds: []int{nostr.KindGiftWrap}, Tags: nostr.TagMap{"p": []string{m.family}}}
		},
		Handle: func(ctx module.Context, evt *nostr.Event) error {
			if m.family == "" || evt.Kind != nostr.KindGiftWrap || !evt.CheckID() {
				return nil
			}
			ok, err := evt.CheckSignature()
			if err != nil || !ok {
				return nil
			}
			if err := ctx.Store.Notes().Save(ctx, network.NoteFromEvent(*evt)); err != nil {
				return fmt.Errorf("mailbox: save encrypted envelope: %w", err)
			}
			// Envelope authors are ephemeral, so person:family retention cannot
			// protect them. An evidence pin names the actual custodianship.
			return ctx.Store.Pins().Pin(ctx, evt.ID, repository.PinScopeEvidence, "family-mailbox", m.family, m.now().Unix())
		},
	}}
}
