package circle

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

func validateRichMetadata(req PostRequest) error {
	if len(req.Lang) > maxLangLen {
		return fmt.Errorf("circle: language exceeds the %d-byte cap", maxLangLen)
	}
	if len(req.Translations) > 8 {
		return fmt.Errorf("circle: %d translations exceeds the 8 cap", len(req.Translations))
	}
	for _, translation := range req.Translations {
		if translation.Lang == "" || len(translation.Lang) > maxLangLen || translation.Content == "" || len(translation.Content) > MaxPostContentLen {
			return fmt.Errorf("circle: invalid translation")
		}
	}
	if len(req.MentionPubkeys) > maxMentionsPerPost {
		return fmt.Errorf("circle: %d mentions exceeds the %d cap", len(req.MentionPubkeys), maxMentionsPerPost)
	}
	for _, pubkey := range req.MentionPubkeys {
		if err := validatePubkey(pubkey); err != nil {
			return err
		}
	}
	if len(req.Geohash) > maxGeohashLen {
		return fmt.Errorf("circle: geohash exceeds the %d-char cap", maxGeohashLen)
	}
	for _, r := range strings.ToLower(req.Geohash) {
		if !strings.ContainsRune("0123456789bcdefghjkmnpqrstuvwxyz", r) {
			return fmt.Errorf("circle: invalid geohash")
		}
	}
	if len(req.EventCoordinate) > 300 {
		return fmt.Errorf("circle: event coordinate exceeds the cap")
	}
	if req.QuoteID != "" && req.RepostOf != "" {
		return fmt.Errorf("circle: quote and repost are mutually exclusive")
	}
	if req.ParentID != "" && (req.QuoteID != "" || req.RepostOf != "") {
		return fmt.Errorf("circle: a comment cannot also quote or repost")
	}
	return nil
}

func (c *Circle) handleComment(ctx context.Context, req PostRequest) (PostResponse, error) {
	if req.ParentID == "" {
		return PostResponse{}, fmt.Errorf("circle: parentId is required")
	}
	if strings.TrimSpace(req.Content) == "" {
		return PostResponse{}, fmt.Errorf("circle: comment content is required")
	}
	return c.handlePost(ctx, req)
}

func (c *Circle) handleBoost(ctx context.Context, req PostRequest) (PostResponse, error) {
	if req.PostID == "" {
		return PostResponse{}, fmt.Errorf("circle: postId is required")
	}
	if _, err := c.findCirclePost(ctx, req.CircleID, req.PostID); err != nil {
		return PostResponse{}, err
	}
	req.ParentID = ""
	req.QuoteID = ""
	req.RepostOf = ""
	if strings.TrimSpace(req.Content) == "" {
		req.RepostOf = req.PostID
	} else {
		req.QuoteID = req.PostID
	}
	return c.handlePost(ctx, req)
}

func (c *Circle) handleRate(ctx context.Context, req RatingRequest) (RatingSummary, error) {
	if req.Agreement < -1 || req.Agreement > 1 {
		return RatingSummary{}, fmt.Errorf("circle: agreement must be between -1 and 1")
	}
	if req.Quality < 0 || req.Quality > 1 {
		return RatingSummary{}, fmt.Errorf("circle: quality must be between 0 and 1")
	}
	if _, err := c.findCirclePost(ctx, req.CircleID, req.PostID); err != nil {
		return RatingSummary{}, err
	}
	_, err := c.handlePost(ctx, PostRequest{
		CircleID: req.CircleID,
		Rating: &RatingPayload{
			TargetID:  req.PostID,
			Agreement: req.Agreement,
			Quality:   req.Quality,
		},
	})
	if err != nil {
		return RatingSummary{}, err
	}
	return c.ratingSummary(ctx, req.CircleID, req.PostID)
}

func (c *Circle) findCirclePost(ctx context.Context, circleID, postID string) (postEnvelope, error) {
	if postID == "" {
		return postEnvelope{}, fmt.Errorf("circle: target post id is required")
	}
	if c.docs == nil {
		return postEnvelope{}, fmt.Errorf("circle: no document store configured")
	}
	d, err := c.docs.Get(ctx, RosterNamespace+circleID, postsDocID(circleID))
	if err != nil {
		return postEnvelope{}, fmt.Errorf("circle: target post %s is not held in this circle", postID)
	}
	var body postsBody
	if err := json.Unmarshal([]byte(d.Body), &body); err != nil {
		return postEnvelope{}, fmt.Errorf("circle: posts document corrupt: %w", err)
	}
	for _, post := range body.Posts {
		if post.ID == postID {
			return post, nil
		}
	}
	return postEnvelope{}, fmt.Errorf("circle: target post %s is not held in this circle", postID)
}

func ratingsDocID(circleID string) string { return circleID + "/ratings" }

type ratingsBody struct {
	Rev     int64                    `json:"rev"`
	Ratings map[string]RatingPayload `json:"ratings"`
}

func circleRatingKey(postID, rater string) string { return postID + "/" + rater }

func (c *Circle) storeCircleRating(ctx context.Context, circleID, rater string, rating RatingPayload) error {
	if c.docs == nil {
		return fmt.Errorf("circle: no document store configured")
	}
	d, err := c.docs.Get(ctx, RosterNamespace+circleID, ratingsDocID(circleID))
	if err != nil && !errors.Is(err, repository.ErrNotFound) {
		return err
	}
	body := ratingsBody{Ratings: map[string]RatingPayload{}}
	rev := int64(1)
	if err == nil {
		if err := json.Unmarshal([]byte(d.Body), &body); err != nil {
			return fmt.Errorf("circle: ratings document corrupt: %w", err)
		}
		if body.Ratings == nil {
			body.Ratings = map[string]RatingPayload{}
		}
		rev = d.Revision + 1
	}
	body.Ratings[circleRatingKey(rating.TargetID, rater)] = rating
	body.Rev = rev
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	return c.docs.Put(ctx, repository.Document{
		Namespace: RosterNamespace + circleID,
		ID:        ratingsDocID(circleID),
		Body:      string(raw),
		Revision:  rev,
	})
}

func (c *Circle) ratingSummary(ctx context.Context, circleID, postID string) (RatingSummary, error) {
	if c.docs == nil {
		return RatingSummary{}, nil
	}
	d, err := c.docs.Get(ctx, RosterNamespace+circleID, ratingsDocID(circleID))
	if errors.Is(err, repository.ErrNotFound) {
		return RatingSummary{}, nil
	}
	if err != nil {
		return RatingSummary{}, err
	}
	var body ratingsBody
	if err := json.Unmarshal([]byte(d.Body), &body); err != nil {
		return RatingSummary{}, fmt.Errorf("circle: ratings document corrupt: %w", err)
	}
	var summary RatingSummary
	prefix := postID + "/"
	for key, rating := range body.Ratings {
		if !strings.HasPrefix(key, prefix) {
			continue
		}
		summary.NumRaters++
		summary.AvgQuality += rating.Quality
		summary.AvgAgreement += rating.Agreement
	}
	if summary.NumRaters > 0 {
		summary.AvgQuality /= float64(summary.NumRaters)
		summary.AvgAgreement /= float64(summary.NumRaters)
	}
	return summary, nil
}

func (c *Circle) decorateRatings(ctx context.Context, circleID string, posts []postEnvelope) error {
	for i := range posts {
		summary, err := c.ratingSummary(ctx, circleID, posts[i].ID)
		if err != nil {
			return err
		}
		posts[i].NumRaters = summary.NumRaters
		posts[i].AvgQuality = summary.AvgQuality
		posts[i].AvgAgreement = summary.AvgAgreement
	}
	return nil
}
