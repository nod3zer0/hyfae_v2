package sharing

import (
	"context"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/family"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// Subscriptions learns signed family rosters, presence, and capabilities. The
// same documents used by rendezvous are verified here against family enrollment.
func (s *Sharing) Subscriptions() []module.Subscription {
	return []module.Subscription{{
		Name: "family-availability-resources",
		Filter: func(module.Context) nostr.Filter {
			return nostr.Filter{Kinds: []int{family.KindDeviceList, network.KindPresence, network.KindCapabilities}}
		},
		Handle: func(_ module.Context, event *nostr.Event) error {
			if event.Kind == family.KindDeviceList {
				// A stale or malformed roster cannot revoke or enroll anything.
				_ = s.policy.ApplyDeviceList(*event)
				return nil
			}
			if event.Kind == network.KindPresence || event.Kind == network.KindCapabilities {
				s.status.recordResourceEvent(*event)
			}
			return nil
		},
	}}
}

func (s *Sharing) handleCreatorGet(_ context.Context, req CreatorRequest) (CreatorAvailability, error) {
	if err := s.status.validateCreator(req.Pubkey); err != nil {
		return CreatorAvailability{}, err
	}
	return s.status.CreatorAvailability(req.Pubkey)
}
