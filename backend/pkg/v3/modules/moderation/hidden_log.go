package moderation

import (
	"context"
	"fmt"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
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
type HiddenLogResponse struct {
	MutedAuthors []HiddenMutedAuthor `json:"mutedAuthors"`
	BlockedTags  []HiddenBlockedTag  `json:"blockedTags"`
}

// handleHiddenLog is read-only. In particular, its undoAction strings are
// descriptive names of moderation.unmute and post.unblockTag; this handler
// never grows a second reversal path beside those existing writes.
func (m *Moderation) handleHiddenLog(ctx context.Context, _ HiddenLogRequest) (HiddenLogResponse, error) {
	out := HiddenLogResponse{
		MutedAuthors: []HiddenMutedAuthor{},
		BlockedTags:  []HiddenBlockedTag{},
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
	return out, nil
}
