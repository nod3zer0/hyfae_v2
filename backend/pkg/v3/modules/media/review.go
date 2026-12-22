package media

import "context"

type mediaReviewPolicy interface {
	MediaReviewRequired(ctx context.Context, sha256 string) bool
}

// reviewRequired resolves moderation through the sibling seam rather than
// importing it. Without moderation, or without a usable hash, media keeps its
// ordinary retrieval behavior.
func (m *Media) reviewRequired(ctx context.Context, sha256 string) bool {
	if sha256 == "" {
		return false
	}
	sibling, err := m.lifecycleCtx.Module("moderation")
	if err != nil {
		return false
	}
	policy, ok := sibling.(mediaReviewPolicy)
	return ok && policy.MediaReviewRequired(ctx, sha256)
}
