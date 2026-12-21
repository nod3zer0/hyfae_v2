package sharing

import (
	"context"
	"fmt"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

const mirrorCadence = time.Minute

type mirrorEnqueuer interface {
	EnqueueMirror(context.Context, string) error
}

// Run enqueues publication-rule matches on a bounded cadence. Outbox dedupe
// makes repeats cheap; audience rules never restrict the public mirror copy.
func (s *Sharing) Run(ctx context.Context) error {
	ticker := time.NewTicker(mirrorCadence)
	defer ticker.Stop()
	for {
		if err := s.mirrorOnce(ctx); err != nil {
			s.policy.ctx.Log.Error("sharing mirror pass", "error", err)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

func (s *Sharing) mirrorOnce(ctx context.Context) error {
	if s.policy == nil || s.policy.resolver == nil || s.policy.resolver.store == nil || !s.policy.Config().Enabled {
		return nil
	}
	sibling, ok := s.policy.sibling("media")
	if !ok {
		return fmt.Errorf("sharing: media module is unavailable")
	}
	enqueuer, ok := sibling.(mirrorEnqueuer)
	if !ok {
		return fmt.Errorf("sharing: media module cannot enqueue mirrors")
	}
	blobs, err := s.policy.resolver.store.Media().ListPinned(ctx)
	if err != nil {
		return err
	}
	evictable, err := s.policy.resolver.store.Media().ListEvictable(ctx)
	if err != nil {
		return err
	}
	blobs = append(blobs, evictable...)
	for _, rule := range s.policy.Config().Rules {
		if !rule.Enabled || !rule.Mirror {
			continue
		}
		for _, blob := range blobs {
			request := network.MediaServeRequest("", blob.SHA256, blob.CID, 0)
			request.Resource.Bytes = blob.Size
			request = s.policy.resolver.resolve(request)
			if request.Resource.Protected || !s.policy.resourceMatches(rule.Resource, request) {
				continue
			}
			if err := enqueuer.EnqueueMirror(ctx, blob.CID); err != nil {
				return fmt.Errorf("sharing: mirror %s: %w", blob.SHA256, err)
			}
		}
	}
	return nil
}
