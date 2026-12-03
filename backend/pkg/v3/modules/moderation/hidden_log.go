package moderation

import (
	"context"
	"fmt"
	"sort"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// HiddenLogRequest reads the local user's standing, reversible exclusions.
type HiddenLogRequest struct{}

// HiddenMutedAuthor carries one verdict and the existing operation that
// reverses it. MutedAt is unix seconds; zero means a lightweight repository
// cannot supply the timestamp, never a fabricated epoch claim in the UI.
type HiddenMutedAuthor struct {
	Pubkey     string `json:"pubkey"`
	MutedAt    int64  `json:"mutedAt"`
	UndoAction string `json:"undoAction"`
}

// HiddenBlockedTag carries the standing tag verdict and the count of note ids
// accounted for by its tombstones. This is local evidence, not global reach.
type HiddenBlockedTag struct {
	Tag        string `json:"tag"`
	BlockedAt  int64  `json:"blockedAt"`
	Tombstones int    `json:"tombstones"`
	UndoAction string `json:"undoAction"`
}

// HiddenLogResponse contains only verdict kinds that have landed. Media-flag
// exclusions and notification-flood rows remain their own tickets' follow-in.
// The applied-tier section (ticket 12) lists the community verdicts
// currently acting on this viewer — the "why am I not seeing this" answer
// the applied hide never had — and the suppressions section lists the
// viewer's own standing show-anyaway overrides with their undo.
type HiddenLogResponse struct {
	MutedAuthors []HiddenMutedAuthor    `json:"mutedAuthors"`
	BlockedTags  []HiddenBlockedTag     `json:"blockedTags"`
	Applied      []HiddenAppliedVerdict `json:"applied"`
	Suppressions []HiddenSuppression    `json:"suppressions"`
}

// handleHiddenLog is read-only. In particular, its undoAction strings are
// descriptive names of moderation.unmute and post.unblockTag; this handler
// never grows a second reversal path beside those existing writes.
func (m *Moderation) handleHiddenLog(ctx context.Context, _ HiddenLogRequest) (HiddenLogResponse, error) {
	out := HiddenLogResponse{
		MutedAuthors: []HiddenMutedAuthor{},
		BlockedTags:  []HiddenBlockedTag{},
		Applied:      []HiddenAppliedVerdict{},
		Suppressions: []HiddenSuppression{},
	}
	if detailed, ok := m.mutes.(repository.MuteDetailRepository); ok {
		rows, err := detailed.ListMutedDetails(ctx)
		if err != nil {
			return HiddenLogResponse{}, fmt.Errorf("moderation: hidden log mutes: %w", err)
		}
		for _, row := range rows {
			out.MutedAuthors = append(out.MutedAuthors, HiddenMutedAuthor{
				Pubkey: row.Pubkey, MutedAt: row.MutedAt, UndoAction: "unmute",
			})
		}
	} else if m.mutes != nil {
		keys, err := m.mutes.ListMuted(ctx)
		if err != nil {
			return HiddenLogResponse{}, fmt.Errorf("moderation: hidden log mutes: %w", err)
		}
		for _, key := range keys {
			out.MutedAuthors = append(out.MutedAuthors, HiddenMutedAuthor{Pubkey: key, UndoAction: "unmute"})
		}
	}

	if verdicts, ok := m.notes.(repository.HiddenVerdictRepository); ok {
		rows, err := verdicts.ListBlockedTagVerdicts(ctx)
		if err != nil {
			return HiddenLogResponse{}, fmt.Errorf("moderation: hidden log blocked tags: %w", err)
		}
		for _, row := range rows {
			out.BlockedTags = append(out.BlockedTags, HiddenBlockedTag{
				Tag: row.Tag, BlockedAt: row.BlockedAt, Tombstones: row.Tombstones, UndoAction: "unblockTag",
			})
		}
	} else if m.notes != nil {
		tags, err := m.notes.ListBlockedTags(ctx)
		if err != nil {
			return HiddenLogResponse{}, fmt.Errorf("moderation: hidden log blocked tags: %w", err)
		}
		for _, tag := range tags {
			out.BlockedTags = append(out.BlockedTags, HiddenBlockedTag{Tag: tag, UndoAction: "unblockTag"})
		}
	}

	// The suppressions section (ticket 12): the viewer's own standing
	// show-anyaway overrides, newest first, each with its undo action.
	if m.notes != nil {
		rows, err := m.notes.ListLabelSuppressions(ctx, hiddenSuppressionCap)
		if err != nil {
			return HiddenLogResponse{}, fmt.Errorf("moderation: hidden log suppressions: %w", err)
		}
		for _, row := range rows {
			out.Suppressions = append(out.Suppressions, HiddenSuppression{
				PostID: row.PostID, Namespace: row.Namespace, Value: row.Value,
				SuppressedAt: row.SuppressedAt, UndoAction: "unsetLabelSuppression",
			})
		}
	}

	// The applied-tier sweep (ticket 12): recently-labeled posts,
	// tallied with one shared engine and one exclusion load, collecting
	// every verdict currently acting on this viewer. The suppressed rows
	// are excluded here — their log row lives in the suppressions
	// section above, which is the surface that can undo them.
	if m.notes == nil {
		return out, nil
	}
	labels, err := m.notes.ListAllPostLabels(ctx)
	if err != nil {
		return HiddenLogResponse{}, fmt.Errorf("moderation: hidden log applied: %w", err)
	}
	if len(labels) == 0 {
		return out, nil
	}
	excl := m.loadFlaggerPolicy(ctx).Excluded
	engine, err := wot.Rehydrate(ctx, m.wotStore)
	if err != nil {
		return HiddenLogResponse{}, fmt.Errorf("moderation: hidden log rehydrate: %w", err)
	}
	// One follow graph and one pair memo per log pass (the sweep's
	// performance H4/H5): the same hoist FeedEffectsBatch uses.
	graph := m.followGraph(ctx)
	pairMemo := map[[2]string][2]int{}
	byPost := map[string][]repository.PostLabel{}
	newest := map[string]int64{}
	for _, label := range labels {
		byPost[label.PostID] = append(byPost[label.PostID], label)
		if label.CreatedAt > newest[label.PostID] {
			newest[label.PostID] = label.CreatedAt
		}
		if len(byPost) > hiddenAppliedPostCap {
			break
		}
	}
	for postID := range byPost {
		tallies, _, _, err := m.tallyLabelsWith(ctx, excl, engine, graph, pairMemo, postID)
		if err != nil {
			continue // one post's tally failure never fails the log
		}
		postSuppressions := m.labelSuppressionsFor(ctx, postID)
		for key, row := range tallies {
			if !appliesTally(row) || postSuppressions[key] {
				continue
			}
			out.Applied = append(out.Applied, HiddenAppliedVerdict{
				PostID: postID, Namespace: key[0], Value: key[1],
				FlagCount: row.applied.FlagCount, Tally: row.applied.Tally,
				DisagreeCount: row.applied.DisagreeCount,
			})
			if len(out.Applied) >= hiddenAppliedRowCap {
				break
			}
		}
		if len(out.Applied) >= hiddenAppliedRowCap {
			break
		}
	}
	sort.Slice(out.Applied, func(i, j int) bool {
		return newest[out.Applied[i].PostID] > newest[out.Applied[j].PostID]
	})
	return out, nil
}

// SetLabelSuppressionRequest sets or clears one suppressed (post,
// namespace, value) verdict — the show-anyaway disagree's deterministic
// consequence (moderation-ux ticket 12): the label stops acting for this
// viewer regardless of the tally, while the disagree vote itself is the
// ordinary kind:8825 op. Suppressed=false is the undo; clearing an
// absent suppression is the set the user asked for either way.
type SetLabelSuppressionRequest struct {
	PostID     string `json:"postId"`
	Namespace  string `json:"namespace"`
	Value      string `json:"value"`
	Suppressed bool   `json:"suppressed"`
}

// SetLabelSuppressionResponse echoes the resulting state.
type SetLabelSuppressionResponse struct {
	Suppressed bool `json:"suppressed"`
}

func (m *Moderation) handleSetLabelSuppression(ctx context.Context, req SetLabelSuppressionRequest) (SetLabelSuppressionResponse, error) {
	if req.PostID == "" || req.Value == "" {
		return SetLabelSuppressionResponse{}, fmt.Errorf("moderation: postId and value are required")
	}
	if !validNamespace(req.Namespace) {
		return SetLabelSuppressionResponse{}, fmt.Errorf("moderation: namespace must be ugc, annotation, or appreciation, got %q", req.Namespace)
	}
	if req.Suppressed {
		if err := m.notes.SaveLabelSuppression(ctx, repository.LabelSuppression{
			PostID:       req.PostID,
			Namespace:    req.Namespace,
			Value:        req.Value,
			SuppressedAt: m.now().Unix(),
		}); err != nil {
			return SetLabelSuppressionResponse{}, fmt.Errorf("moderation: save label suppression: %w", err)
		}
	} else if err := m.notes.DeleteLabelSuppression(ctx, req.PostID, req.Namespace, req.Value); err != nil {
		return SetLabelSuppressionResponse{}, fmt.Errorf("moderation: delete label suppression: %w", err)
	}
	return SetLabelSuppressionResponse{Suppressed: req.Suppressed}, nil
}

// HiddenAppliedVerdict is one applied-tier verdict currently acting on
// this viewer: what was hidden (or blurred/detached), by how many
// carriers, at what fused standing. The carriers' identities and trusts
// stay one link away on the post's own postLabels read — the log row is
// the "why am I not seeing this" answer, not a second carrier browser.
type HiddenAppliedVerdict struct {
	PostID        string  `json:"postId"`
	Namespace     string  `json:"namespace"`
	Value         string  `json:"value"`
	FlagCount     int     `json:"flagCount"`
	Tally         float64 `json:"tally"`
	DisagreeCount int     `json:"disagreeCount"`
}

// HiddenSuppression is one standing "this verdict stops acting for me"
// row with its undo action name (moderation.setLabelSuppression with
// suppressed=false).
type HiddenSuppression struct {
	PostID       string `json:"postId"`
	Namespace    string `json:"namespace"`
	Value        string `json:"value"`
	SuppressedAt int64  `json:"suppressedAt"`
	UndoAction   string `json:"undoAction"`
}

// Hidden-log bounds: the applied sweep tallies at most this many
// recently-labeled posts (one rehydrate, one exclusion load) and lists
// at most this many rows and suppressions.
const (
	hiddenAppliedPostCap = 100
	hiddenAppliedRowCap  = 100
	hiddenSuppressionCap = 100
)
