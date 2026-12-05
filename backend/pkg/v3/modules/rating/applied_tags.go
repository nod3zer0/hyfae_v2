package rating

import (
	"context"
	"strings"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
)

// The community tag's rating leg (the owner's unification ask): an
// applied community tag must behave as any other tag — a post's
// community tags are rateable like its author tags, and a rating
// credits the author's trust under them.
//
// The applied tag set is THIS VIEWER's reading, not a global one: the
// moderation module derives it from the post's standing
// annotation:tag/<name> labels weighted by this node's own trust in
// each labeler (CommunityTagContributors, the same cut the feed's
// community-tag chips render). Rating consumes the derived set through
// this seam; it never re-derives the cut itself, because the
// derivation (which label values count, whose weight clears the apply
// line) belongs to one module — the same one-module rule the
// quarantine seam follows.
//
// The interface is declared local so rating never imports moderation's
// package; a host that registers no moderation leaves the seam nil and
// ratings credit author tags only, the pre-unification shape.
type appliedTagSource interface {
	// AppliedTagsForPosts batches one engagement-sized set of posts
	// into their per-viewer applied community tags: post id -> tag set
	// (normalized, lowercase). The single post is the rating path's
	// whole batch.
	AppliedTagsForPosts(ctx context.Context, postIDs []string) (map[string][]string, error)
}

// resolveAppliedTags looks the sibling up at Provision time, when
// sibling modules are reachable; a host that registers no moderation
// leaves the seam nil.
func resolveAppliedTags(ctx module.Context) appliedTagSource {
	anyMod, err := ctx.Module("moderation")
	if err != nil {
		return nil
	}
	a, ok := anyMod.(appliedTagSource)
	if !ok {
		return nil
	}
	return a
}

// creditedTags is the tag set one rating credits: the post's author
// tags plus this viewer's applied community tags, deduplicated and
// lowercased (the community op already normalizes; the defense here is
// cheap and keeps the merge total). Order is stable — author tags
// first, then applied tags sorted — so the signed rating event's `t`
// tags do not flip between builds of the same set.
func creditedTags(postTags []string, applied []string) []string {
	seen := make(map[string]struct{}, len(postTags)+len(applied))
	out := make([]string, 0, len(postTags)+len(applied))
	add := func(tag string) {
		tag = strings.ToLower(strings.TrimSpace(tag))
		if tag == "" {
			return
		}
		if _, dup := seen[tag]; dup {
			return
		}
		seen[tag] = struct{}{}
		out = append(out, tag)
	}
	for _, tag := range postTags {
		add(tag)
	}
	for _, tag := range applied {
		add(tag)
	}
	return out
}
