package moderation

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"

	labelspkg "nod3zer0/hyfae-v2/backend/pkg/v3/labels"
)

const communityTagPrefix = "tag/"

// TagPostRequest adds one public, e-targeted community tag proposal. It is a
// viewer's claim, not a mutation of the post author's stored tag list.
type TagPostRequest struct {
	PostID string `json:"postId"`
	Tag    string `json:"tag"`
	Reason string `json:"reason,omitempty"`
}

// handleTagPost narrows the ordinary flag operation to the community-tag
// convention. There is deliberately no author self-tag ban: the author's own
// proposal is redundant but harmless, and ordinary per-viewer trust evaluates
// every other labeler. Deduction, publication, and failure semantics stay in
// handleFlag rather than growing a second wire implementation.
func (m *Moderation) handleTagPost(ctx context.Context, req TagPostRequest) (FlagResponse, error) {
	tag := strings.ToLower(strings.TrimSpace(req.Tag))
	if tag == "" {
		return FlagResponse{}, fmt.Errorf("moderation: tag is required")
	}
	return m.handleFlag(ctx, FlagRequest{
		PostID:    req.PostID,
		Namespace: labelspkg.NamespaceAnnotation,
		Value:     communityTagPrefix + tag,
		Reason:    req.Reason,
	})
}

// CommunityTagContributors is post's batched per-viewer community-tag read.
// Each returned post maps normalized tags to their strongest contributor.
// Tags below the ordinary fused apply cut are absent. Store or trust failures
// degrade to an empty enrichment rather than failing an otherwise valid feed.
func (m *Moderation) CommunityTagContributors(ctx context.Context, notes []network.Note, engine *wot.WoTEngine) map[string]map[string]string {
	out, _, err := m.deriveAppliedTags(ctx, notes, engine)
	if err != nil {
		return make(map[string]map[string]string, 0)
	}
	return out
}

// AppliedTagsForPosts is the rating seam's read (the community tag's
// rating leg): one post id batch mapped to the per-viewer applied
// community tags — the same derivation CommunityTagContributors runs,
// without the contributor attribution rating has no use for. An error
// is returned, not swallowed: the rating op wants to know its credited
// set is partial rather than silently rating author tags only.
func (m *Moderation) AppliedTagsForPosts(ctx context.Context, postIDs []string) (map[string][]string, error) {
	if len(postIDs) == 0 {
		return map[string][]string{}, nil
	}
	// The rating path's whole batch is one post; a sequential fetch
	// stays within the NoteRepository shape (Get is the per-id read
	// with tags attached). Missing ids simply contribute nothing.
	notes := make([]network.Note, 0, len(postIDs))
	for _, id := range postIDs {
		note, err := m.notes.Get(ctx, id)
		if err != nil {
			continue
		}
		notes = append(notes, note)
	}
	if len(notes) == 0 {
		return map[string][]string{}, nil
	}
	_, byPost, err := m.deriveAppliedTags(ctx, notes, nil)
	if err != nil {
		return nil, err
	}
	out := make(map[string][]string, len(byPost))
	for id, tags := range byPost {
		keys := make([]string, 0, len(tags))
		for tag := range tags {
			keys = append(keys, tag)
		}
		sort.Strings(keys)
		out[id] = keys
	}
	return out, nil
}

// deriveAppliedTags is the shared cut behind both reads: the feed
// enrichment wants post -> tag -> strongest contributor; the rating
// seam wants post -> tag set. Notes nil in the engine rehydrate; the
// contributor map is nil when attribution was not derivable.
func (m *Moderation) deriveAppliedTags(ctx context.Context, notes []network.Note, engine *wot.WoTEngine) (map[string]map[string]string, map[string]map[string]string, error) {
	out := make(map[string]map[string]string, len(notes))
	applied := make(map[string]map[string]string, len(notes))
	if len(notes) == 0 {
		return out, applied, nil
	}
	ids := make([]string, 0, len(notes))
	for _, note := range notes {
		ids = append(ids, note.ID)
	}
	rows, err := m.notes.ListLabelsForPosts(ctx, ids)
	if err != nil {
		return out, nil, fmt.Errorf("moderation: applied tag labels: %w", err)
	}
	// The caller-supplied engine (the sweep's performance M4): nil
	// rehydrates here, the pre-threading shape.
	if engine == nil && m.wotStore != nil {
		var err error
		engine, err = m.wotCacheOrInit().Get(ctx, m.wotStore)
		if err != nil {
			return out, nil, fmt.Errorf("moderation: applied tag engine: %w", err)
		}
	}
	graph := m.followGraph(ctx)
	// The gate rides every weighting read (moderation-ux ticket 05):
	// loaded once for this pass, passed to each contribution call.
	excl := m.loadFlaggerPolicy(ctx).Excluded
	byPost := make(map[string][]repository.PostLabel)
	for _, row := range rows {
		if row.Namespace == labelspkg.NamespaceAnnotation && strings.HasPrefix(row.Value, communityTagPrefix) {
			byPost[row.PostID] = append(byPost[row.PostID], row)
		}
	}
	for _, note := range notes {
		labels := byPost[note.ID]
		if len(labels) == 0 {
			continue
		}
		postTags := note.Tags
		author := note.Author.Node.Pubkey
		tallies := map[[2]string]*tallyRow{}
		believerKeys := map[[2]string][]string{}
		for _, label := range labels {
			tag := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(label.Value, communityTagPrefix)))
			if tag == "" {
				continue
			}
			key := [2]string{labelspkg.NamespaceAnnotation, communityTagPrefix + tag}
			row := tallies[key]
			if row == nil {
				row = &tallyRow{applied: AppliedLabel{Namespace: labelspkg.NamespaceAnnotation, Value: communityTagPrefix + tag}}
				tallies[key] = row
			}
			contribution := m.labelEvidenceFor(excl, engine, graph, label, author, postTags)
			row.evidence = row.evidence.Add(contribution.ev)
			if contribution.bodMass == 0 && contribution.ev.R > 0 &&
				(label.LabelerPubkey == m.self || flaggerCarriesBelief(engine, label.LabelerPubkey, label.Value, postTags)) {
				row.scoredBeliever = true
				// The gate's own-voice leg (ticket 03): the viewer's own
				// tag proposal is their own reading of the post.
				if label.LabelerPubkey == m.self {
					row.viewerBeliever = true
				}
				believerKeys[key] = append(believerKeys[key], label.LabelerPubkey)
			}
			row.applied.FlagCount++
			if label.LabelerPubkey == author && author != "" {
				row.applied.SelfLabel = true
			}
		}
		for _, row := range tallies {
			row.applied.Tally = row.evidence.P()
		}
		// The gate pass (ticket 03), the same one the post tally runs:
		// one camp's tag word tops out at prompt — the viewer's own
		// proposal, or a pair of believers whose co-flag history shows
		// habitual dissent, opens the gate. Community tags label posts
		// through the ordinary flag op, so the pair statistics are the
		// same post_labels co-flag history the post tally consults; this
		// pass runs no carrier fusion to memoize pairs, so the lookup
		// fetches store stats on demand behind a per-read memo.
		pairMemo := map[[2]string][2]int{}
		m.crossCampGate(tallies, believerKeys, func(a, b string) ([2]int, bool) {
			if stats, ok := pairMemo[[2]string{a, b}]; ok {
				return stats, true
			}
			coRated, conflicts, err := m.notes.CoFlagStats(ctx, a, b)
			if err != nil {
				return [2]int{}, false
			}
			pairMemo[[2]string{a, b}] = [2]int{coRated, conflicts}
			return pairMemo[[2]string{a, b}], true
		})
		for key, row := range tallies {
			tag := strings.TrimPrefix(key[1], communityTagPrefix)
			if !appliesTally(row) {
				continue
			}
			strongest := ""
			strongestWeight := -1.0
			for _, label := range labels {
				candidate := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(label.Value, communityTagPrefix)))
				if candidate != tag {
					continue
				}
				weight := m.labelEvidenceFor(excl, engine, graph, label, author, postTags).weight
				if weight > strongestWeight {
					strongest = label.LabelerPubkey
					strongestWeight = weight
				}
			}
			if strongest == "" {
				continue
			}
			if out[note.ID] == nil {
				out[note.ID] = map[string]string{}
			}
			out[note.ID][tag] = strongest
			if applied[note.ID] == nil {
				applied[note.ID] = map[string]string{}
			}
			applied[note.ID][tag] = strongest
		}
	}
	return out, applied, nil
}

// HeldNotesWithAnnotationTags is the tag feed's by-value read
// (feature-gap ticket 04): every HELD post carrying a standing
// annotation:tag/<name> label naming one of the requested tags. The
// feed unions these with its literal note_tags rows, so a community
// tag behaves as any other tag — the applied tag's slice includes the
// posts the label put there. Distrust gating is the caller's read-side
// concern (the same engine that weights CommunityTagContributors
// weighs the union's rendering); this method is the standing-label
// lookup and nothing more. Nil notes degrade to an empty answer, the
// store-less module shape.
func (m *Moderation) HeldNotesWithAnnotationTags(ctx context.Context, tags []string) ([]network.Note, error) {
	if m.notes == nil || len(tags) == 0 {
		return []network.Note{}, nil
	}
	ids := make(map[string]struct{})
	for _, raw := range tags {
		tag := strings.ToLower(strings.TrimSpace(raw))
		if tag == "" {
			continue
		}
		rows, err := m.notes.ListPostLabelsByNamespaceValue(
			ctx, labelspkg.NamespaceAnnotation, communityTagPrefix+tag,
		)
		if err != nil {
			return nil, fmt.Errorf("moderation: annotation-tag lookup %q: %w", tag, err)
		}
		for _, row := range rows {
			ids[row.PostID] = struct{}{}
		}
	}
	out := make([]network.Note, 0, len(ids))
	for id := range ids {
		note, err := m.notes.Get(ctx, id)
		if err != nil {
			// A label naming an unheld (or since-purged) post is not an
			// error: the feed simply cannot render what the store does
			// not hold.
			continue
		}
		out = append(out, note)
	}
	return out, nil
}
