package moderation

import (
	"context"
	"fmt"
	"strings"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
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
		Namespace: NamespaceAnnotation,
		Value:     communityTagPrefix + tag,
		Reason:    req.Reason,
	})
}

// CommunityTagContributors is post's batched per-viewer community-tag read.
// Each returned post maps normalized tags to their strongest contributor.
// Tags below the ordinary fused apply cut are absent. Store or trust failures
// degrade to an empty enrichment rather than failing an otherwise valid feed.
func (m *Moderation) CommunityTagContributors(ctx context.Context, notes []network.Note, engine *wot.WoTEngine) map[string]map[string]string {
	out := make(map[string]map[string]string, len(notes))
	if len(notes) == 0 {
		return out
	}
	ids := make([]string, 0, len(notes))
	for _, note := range notes {
		ids = append(ids, note.ID)
	}
	rows, err := m.notes.ListLabelsForPosts(ctx, ids)
	if err != nil {
		return out
	}
	// The caller-supplied engine (the sweep's performance M4): nil
	// rehydrates here, the pre-threading shape.
	if engine == nil && m.wotStore != nil {
		var err error
		engine, err = wot.Rehydrate(ctx, m.wotStore)
		if err != nil {
			return out
		}
	}
	graph := m.followGraph(ctx)
	// The gate rides every weighting read (moderation-ux ticket 05):
	// loaded once for this pass, passed to each contribution call.
	excl := m.loadFlaggerExclusions(ctx)
	byPost := make(map[string][]repository.PostLabel)
	for _, row := range rows {
		if row.Namespace == NamespaceAnnotation && strings.HasPrefix(row.Value, communityTagPrefix) {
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
		tallies := map[string]*tallyRow{}
		for _, label := range labels {
			tag := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(label.Value, communityTagPrefix)))
			if tag == "" {
				continue
			}
			row := tallies[tag]
			if row == nil {
				row = &tallyRow{applied: AppliedLabel{Namespace: NamespaceAnnotation, Value: communityTagPrefix + tag}}
				tallies[tag] = row
			}
			contribution := m.labelEvidenceFor(excl, engine, graph, label, author, postTags)
			row.evidence = row.evidence.Add(contribution.ev)
			if contribution.bodMass == 0 && contribution.ev.R > 0 &&
				(label.LabelerPubkey == m.self || flaggerCarriesBelief(engine, label.LabelerPubkey, label.Value, postTags)) {
				row.scoredBeliever = true
			}
			row.applied.FlagCount++
			if label.LabelerPubkey == author && author != "" {
				row.applied.SelfLabel = true
			}
		}
		for tag, row := range tallies {
			row.applied.Tally = row.evidence.P()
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
		}
	}
	return out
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
			ctx, NamespaceAnnotation, communityTagPrefix+tag,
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
