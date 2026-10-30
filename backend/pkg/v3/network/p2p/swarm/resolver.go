package swarm

import (
	"context"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

// ResolveBlock's synchronous on-demand local-cache + Blossom resolution died
// with the pre-v3 feed path (its only callers were its own tests): that feed
// pipeline no longer runs, and the media module owns attachment source
// resolution now, including its own Blossom gating.

// blossomEnabled reports whether the "blossom.enabled" setting allows
// falling back to Blossom. Default true when unset, matching the media
// module's own isBlossomEnabled.
func blossomEnabled(ctx context.Context, store repository.Store) bool {
	val, err := store.Settings().Get(ctx, "blossom.enabled")
	if err != nil || val == "" {
		return true
	}
	return val != "false"
}
