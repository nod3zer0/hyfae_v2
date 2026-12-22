package post

import (
	"context"
	"fmt"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// GeoFeedRequest asks for the bounded local slice of geolocated posts.
// It is deliberately separate from the removed unscoped home feed.
type GeoFeedRequest struct {
	Limit int `json:"limit"`
}

// handleGeoFeed returns held kind-1 posts carrying a valid NIP-52 g tag,
// newest first, with the same moderation and engagement reads as other
// local slices. It never asks the network or marks posts as read.
func (p *Post) handleGeoFeed(ctx context.Context, req GeoFeedRequest) (FeedResponse, error) {
	held, err := p.notes.ListByKind(ctx, 1)
	if err != nil {
		return FeedResponse{}, fmt.Errorf("post: geo feed: %w", err)
	}
	notes := make([]network.Note, 0, len(held))
	for _, note := range held {
		if network.ValidGeohash(note.Geohash) {
			notes = append(notes, note)
		}
	}
	hidden, err := p.newFeedHidden(ctx, nil)
	if err != nil {
		return FeedResponse{}, err
	}
	notes, blurred, collapsed, verdictHidden := p.moderateUntagged(ctx, notes, true)
	hidden.addVerdicts(verdictHidden)
	notes = capFeed(notes, req.Limit)
	engaged, err := p.attachEngagement(ctx, notes)
	if err != nil {
		return FeedResponse{}, err
	}
	markBlurred(engaged, blurred)
	markCollapsed(engaged, collapsed)
	return FeedResponse{Posts: engaged, Hidden: hidden.response()}, nil
}
