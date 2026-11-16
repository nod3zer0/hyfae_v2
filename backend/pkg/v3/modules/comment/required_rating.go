package comment

import (
	"context"
	"encoding/json"
	"fmt"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
)

// rateWrite delegates the commenter's mandatory compass vote to the
// SAME operation the post composer uses. The vote target is the
// immediate reply target (root when top-level, nested parent when
// replying below it), matching the existing frontend's behavior.
// Committing it before the comment means a rejected rating cannot
// appear as a comment without a visible stance.
func (c *Comment) rateWrite(
	parent context.Context, targetID string, agreement, quality float64,
) error {
	ctx := c.operation
	ctx.Context = parent
	sibling, err := ctx.Module("rating")
	if err != nil {
		return fmt.Errorf("comment: rating module is required for a post comment: %w", err)
	}
	handler, ok := sibling.(module.Handler)
	if !ok {
		return fmt.Errorf("comment: rating module does not expose rate")
	}
	raw, err := json.Marshal(struct {
		PostID    string  `json:"postId"`
		Agreement float64 `json:"agreement"`
		Quality   float64 `json:"quality"`
	}{PostID: targetID, Agreement: agreement, Quality: quality})
	if err != nil {
		return fmt.Errorf("comment: encode rating: %w", err)
	}
	for _, op := range handler.Operations() {
		if op.Name != "rate" {
			continue
		}
		if _, err := op.Invoke(ctx, raw); err != nil {
			return fmt.Errorf("comment: rating: %w", err)
		}
		return nil
	}
	return fmt.Errorf("comment: rating module has no rate operation")
}

func (c *Comment) ratingFor(
	ctx context.Context, targetID, raterPubkey string,
) (float64, bool) {
	if c.ratings == nil {
		return 0, false
	}
	rating, err := c.ratings.Get(ctx, targetID, raterPubkey)
	if err != nil {
		// Legacy comments and implicit endorsement accumulators are not
		// proof that this commenter voted here. Do not falsify one.
		return 0, false
	}
	if rating.Source != "compass" {
		return 0, false
	}
	return rating.Agreement, true
}
