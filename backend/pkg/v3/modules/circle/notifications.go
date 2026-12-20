package circle

import (
	"context"
	"strings"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// notifyCirclePost emits only explicitly subscribed reply/mention alerts.
// Digest/Home activity is a separate circle-notice subscription and never
// produces a notification-center row for every post.
func (c *Circle) notifyCirclePost(ctx context.Context, circleID string, envelope postEnvelope) error {
	if c.notify == nil || c.retention == nil || envelope.Author == c.self {
		return nil
	}
	interests, err := c.retention.ListActiveInterests(ctx)
	if err != nil {
		return err
	}
	subscribed := false
	for _, interest := range interests {
		if interest.Kind == network.NoticeScopeCircleReplies && interest.Value == circleID && interest.Subscribed {
			subscribed = true
			break
		}
	}
	if !subscribed {
		return nil
	}
	doc, _, err := c.loadRoster(ctx, circleID)
	if err != nil {
		return err
	}
	excerpt := envelope.Body
	if len(excerpt) > 160 {
		excerpt = excerpt[:160]
	}
	if envelope.ParentID != "" {
		if parent, err := c.findCirclePost(ctx, circleID, envelope.ParentID); err == nil && parent.Author == c.self {
			return c.notify.Notify(ctx, module.Notification{
				Type: "circle.comment",
				For:  c.self,
				Payload: struct {
					CircleID   string `json:"circleId"`
					CircleName string `json:"circleName"`
					PostID     string `json:"postId"`
					ParentID   string `json:"parentId"`
					Author     string `json:"author"`
					Excerpt    string `json:"excerpt"`
				}{circleID, doc.Name, envelope.ID, envelope.ParentID, envelope.Author, excerpt},
			})
		}
	}
	for _, mentioned := range envelope.MentionPubkeys {
		if mentioned == c.self {
			return c.notify.Notify(ctx, module.Notification{
				Type: "circle.mentioned",
				For:  c.self,
				Payload: struct {
					CircleID   string `json:"circleId"`
					CircleName string `json:"circleName"`
					PostID     string `json:"postId"`
					Author     string `json:"author"`
					Excerpt    string `json:"excerpt"`
				}{circleID, doc.Name, envelope.ID, envelope.Author, strings.TrimSpace(excerpt)},
			})
		}
	}
	return nil
}
