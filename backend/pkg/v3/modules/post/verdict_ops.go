package post

import (
	"context"
	"fmt"
	"strings"

	"github.com/nbd-wtf/go-nostr/nip19"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

// The block-and-report ticket 03 verdict ops: the author block (store
// tier for a person), the tag mute (reading tier for a topic), and the
// per-author tag cross of both tiers. They sit beside blockTag (the
// tag verdict's store tier, ticket 03 of wayfinder) and
// moderation.mute (the person verdict's reading tier, block-and-report
// ticket 01), completing the two-tier cross the block/mute sheet
// offers from a post's options.
//
// Nil store degrade: the verdict repository is resolved at Provision
// the same way mutes is. A module without a store (a directly-built
// test shape) answers the ops with an error rather than pretending the
// verdict was taken — a fake ok would be a lie the reader acts on.

// normalizeAuthorKey accepts hex or npub (the follow module's
// accept-both idiom): the sheet holds the hex pubkey, a test can paste
// an npub, and both must name the same verdict.
func normalizeAuthorKey(pubkey string) (string, error) {
	pubkey = strings.TrimSpace(pubkey)
	if pubkey == "" {
		return "", fmt.Errorf("post: pubkey is required")
	}
	if len(pubkey) == 64 {
		return pubkey, nil
	}
	if strings.HasPrefix(pubkey, "npub1") {
		if _, data, err := nip19.Decode(pubkey); err == nil {
			if hexKey, ok := data.(string); ok {
				return hexKey, nil
			}
		}
		return "", fmt.Errorf("post: invalid npub %q", pubkey)
	}
	return "", fmt.Errorf("post: invalid pubkey %q", pubkey)
}

// ─── author blocks ────────────────────────────────────────────────────────

// BlockAuthorRequest asks to never store anything from this pubkey on
// this device. The response echoes the purge the verdict triggered.
type BlockAuthorRequest struct {
	Pubkey string `json:"pubkey"`
}

// BlockAuthorResponse reports the purge, BlockTagResponse's shape: how
// many held notes (posts and comments) the block deleted.
type BlockAuthorResponse struct {
	Purged int `json:"purged"`
}

// UnblockAuthorRequest removes the verdict. Lossy like unblockTag.
type UnblockAuthorRequest struct {
	Pubkey string `json:"pubkey"`
}

// UnblockAuthorResponse is empty today — unblocking's visible effect is
// the author's absence from the blocked list — but the op keeps a typed
// response so a future need does not change the wire shape.
type UnblockAuthorResponse struct{}

// BlockedAuthorsRequest asks for the standing author verdicts.
type BlockedAuthorsRequest struct{}

// BlockedAuthorsResponse lists the blocked pubkeys, newest first — the
// same wire shape moderation.mutes returns, so the UI's blocked list
// and the just-blocked state are the same data.
type BlockedAuthorsResponse struct {
	Pubkeys []string `json:"pubkeys"`
}

// BlockedAuthorVerdictsRequest asks for the verdicts with their
// tombstone counts (the hidden-content log's shape).
type BlockedAuthorVerdictsRequest struct{}

// BlockedAuthorVerdictsResponse is the author half of the log: one row
// per standing verdict with the count of notes its surviving
// tombstones account for.
type BlockedAuthorVerdictsResponse struct {
	Verdicts []repository.AuthorBlockVerdict `json:"verdicts"`
}

func (p *Post) verdicts() (repository.VerdictRepository, error) {
	if p.verdictStore == nil {
		return nil, fmt.Errorf("post: no store holds verdicts")
	}
	return p.verdictStore, nil
}

func (p *Post) handleBlockAuthor(ctx context.Context, req BlockAuthorRequest) (BlockAuthorResponse, error) {
	pubkey, err := normalizeAuthorKey(req.Pubkey)
	if err != nil {
		return BlockAuthorResponse{}, err
	}
	if pubkey == p.self {
		return BlockAuthorResponse{}, fmt.Errorf("post: cannot block yourself")
	}
	store, err := p.verdicts()
	if err != nil {
		return BlockAuthorResponse{}, err
	}
	purged, err := store.BlockAuthor(ctx, pubkey)
	if err != nil {
		return BlockAuthorResponse{}, fmt.Errorf("post: block author: %w", err)
	}
	return BlockAuthorResponse{Purged: purged}, nil
}

func (p *Post) handleUnblockAuthor(ctx context.Context, req UnblockAuthorRequest) (UnblockAuthorResponse, error) {
	pubkey, err := normalizeAuthorKey(req.Pubkey)
	if err != nil {
		return UnblockAuthorResponse{}, err
	}
	store, err := p.verdicts()
	if err != nil {
		return UnblockAuthorResponse{}, err
	}
	if err := store.UnblockAuthor(ctx, pubkey); err != nil {
		return UnblockAuthorResponse{}, fmt.Errorf("post: unblock author: %w", err)
	}
	return UnblockAuthorResponse{}, nil
}

func (p *Post) handleBlockedAuthors(ctx context.Context, _ BlockedAuthorsRequest) (BlockedAuthorsResponse, error) {
	store, err := p.verdicts()
	if err != nil {
		return BlockedAuthorsResponse{}, err
	}
	pubkeys, err := store.BlockedAuthors(ctx)
	if err != nil {
		return BlockedAuthorsResponse{}, fmt.Errorf("post: list blocked authors: %w", err)
	}
	if pubkeys == nil {
		pubkeys = []string{}
	}
	return BlockedAuthorsResponse{Pubkeys: pubkeys}, nil
}

func (p *Post) handleBlockedAuthorVerdicts(ctx context.Context, _ BlockedAuthorVerdictsRequest) (BlockedAuthorVerdictsResponse, error) {
	store, err := p.verdicts()
	if err != nil {
		return BlockedAuthorVerdictsResponse{}, err
	}
	verdicts, err := store.BlockedAuthorVerdicts(ctx)
	if err != nil {
		return BlockedAuthorVerdictsResponse{}, fmt.Errorf("post: blocked author verdicts: %w", err)
	}
	if verdicts == nil {
		verdicts = []repository.AuthorBlockVerdict{}
	}
	return BlockedAuthorVerdictsResponse{Verdicts: verdicts}, nil
}

// ─── tag mutes ────────────────────────────────────────────────────────────

// MuteTagRequest asks to stop reading one tag on this device. The
// reading tier: arrivals refused, held rows read-excluded, nothing
// purged, no tombstone — the un-mute is not lossy.
type MuteTagRequest struct {
	Tag string `json:"tag"`
}

// MuteTagResponse is empty today — the visible effect is the tag's
// membership in the muted list — but the op keeps a typed response so
// a future need does not change the wire shape.
type MuteTagResponse struct{}

// UnmuteTagRequest removes the verdict.
type UnmuteTagRequest struct {
	Tag string `json:"tag"`
}

// UnmuteTagResponse is empty today.
type UnmuteTagResponse struct{}

// MutedTagsRequest asks for the standing tag mutes.
type MutedTagsRequest struct{}

// MutedTagsResponse lists the muted tags, newest first.
type MutedTagsResponse struct {
	Tags []string `json:"tags"`
}

func (p *Post) handleMuteTag(ctx context.Context, req MuteTagRequest) (MuteTagResponse, error) {
	tag := normalizeTag(req.Tag)
	if tag == "" {
		return MuteTagResponse{}, fmt.Errorf("post: mute tag: tag is required")
	}
	store, err := p.verdicts()
	if err != nil {
		return MuteTagResponse{}, err
	}
	if err := store.MuteTag(ctx, tag); err != nil {
		return MuteTagResponse{}, fmt.Errorf("post: mute tag: %w", err)
	}
	return MuteTagResponse{}, nil
}

func (p *Post) handleUnmuteTag(ctx context.Context, req UnmuteTagRequest) (UnmuteTagResponse, error) {
	tag := normalizeTag(req.Tag)
	if tag == "" {
		return UnmuteTagResponse{}, fmt.Errorf("post: unmute tag: tag is required")
	}
	store, err := p.verdicts()
	if err != nil {
		return UnmuteTagResponse{}, err
	}
	if err := store.UnmuteTag(ctx, tag); err != nil {
		return UnmuteTagResponse{}, fmt.Errorf("post: unmute tag: %w", err)
	}
	return UnmuteTagResponse{}, nil
}

func (p *Post) handleMutedTags(ctx context.Context, _ MutedTagsRequest) (MutedTagsResponse, error) {
	store, err := p.verdicts()
	if err != nil {
		return MutedTagsResponse{}, err
	}
	tags, err := store.MutedTags(ctx)
	if err != nil {
		return MutedTagsResponse{}, fmt.Errorf("post: list muted tags: %w", err)
	}
	if tags == nil {
		tags = []string{}
	}
	return MutedTagsResponse{Tags: tags}, nil
}

// ─── the (author, tag) cross ──────────────────────────────────────────────

// AuthorTagRequest names one cross cell: this author, this tag.
type AuthorTagRequest struct {
	Pubkey string `json:"pubkey"`
	Tag    string `json:"tag"`
}

// AuthorTagResponse reports the purge a block verdict triggered.
type AuthorTagResponse struct {
	Purged int `json:"purged"`
}

// AuthorTagVerdictsRequest asks for every standing (author, tag)
// verdict, both tiers.
type AuthorTagVerdictsRequest struct{}

// AuthorTagVerdictsResponse lists the rows, newest first.
type AuthorTagVerdictsResponse struct {
	Verdicts []repository.AuthorTagVerdictRow `json:"verdicts"`
}

func (p *Post) handleBlockTagFrom(ctx context.Context, req AuthorTagRequest) (AuthorTagResponse, error) {
	pubkey, err := normalizeAuthorKey(req.Pubkey)
	if err != nil {
		return AuthorTagResponse{}, err
	}
	tag := normalizeTag(req.Tag)
	if tag == "" {
		return AuthorTagResponse{}, fmt.Errorf("post: block tag from: tag is required")
	}
	if pubkey == p.self {
		return AuthorTagResponse{}, fmt.Errorf("post: cannot block yourself")
	}
	store, err := p.verdicts()
	if err != nil {
		return AuthorTagResponse{}, err
	}
	purged, err := store.BlockTagFrom(ctx, pubkey, tag)
	if err != nil {
		return AuthorTagResponse{}, fmt.Errorf("post: block tag from: %w", err)
	}
	return AuthorTagResponse{Purged: purged}, nil
}

func (p *Post) handleUnblockTagFrom(ctx context.Context, req AuthorTagRequest) (AuthorTagResponse, error) {
	pubkey, err := normalizeAuthorKey(req.Pubkey)
	if err != nil {
		return AuthorTagResponse{}, err
	}
	store, err := p.verdicts()
	if err != nil {
		return AuthorTagResponse{}, err
	}
	if err := store.UnblockTagFrom(ctx, pubkey, normalizeTag(req.Tag)); err != nil {
		return AuthorTagResponse{}, fmt.Errorf("post: unblock tag from: %w", err)
	}
	return AuthorTagResponse{}, nil
}

func (p *Post) handleMuteTagFrom(ctx context.Context, req AuthorTagRequest) (AuthorTagResponse, error) {
	pubkey, err := normalizeAuthorKey(req.Pubkey)
	if err != nil {
		return AuthorTagResponse{}, err
	}
	tag := normalizeTag(req.Tag)
	if tag == "" {
		return AuthorTagResponse{}, fmt.Errorf("post: mute tag from: tag is required")
	}
	if pubkey == p.self {
		return AuthorTagResponse{}, fmt.Errorf("post: cannot mute yourself")
	}
	store, err := p.verdicts()
	if err != nil {
		return AuthorTagResponse{}, err
	}
	if err := store.MuteTagFrom(ctx, pubkey, tag); err != nil {
		return AuthorTagResponse{}, fmt.Errorf("post: mute tag from: %w", err)
	}
	return AuthorTagResponse{}, nil
}

func (p *Post) handleUnmuteTagFrom(ctx context.Context, req AuthorTagRequest) (AuthorTagResponse, error) {
	pubkey, err := normalizeAuthorKey(req.Pubkey)
	if err != nil {
		return AuthorTagResponse{}, err
	}
	store, err := p.verdicts()
	if err != nil {
		return AuthorTagResponse{}, err
	}
	if err := store.UnmuteTagFrom(ctx, pubkey, normalizeTag(req.Tag)); err != nil {
		return AuthorTagResponse{}, fmt.Errorf("post: unmute tag from: %w", err)
	}
	return AuthorTagResponse{}, nil
}

func (p *Post) handleAuthorTagVerdicts(ctx context.Context, _ AuthorTagVerdictsRequest) (AuthorTagVerdictsResponse, error) {
	store, err := p.verdicts()
	if err != nil {
		return AuthorTagVerdictsResponse{}, err
	}
	verdicts, err := store.AuthorTagVerdicts(ctx)
	if err != nil {
		return AuthorTagVerdictsResponse{}, fmt.Errorf("post: author tag verdicts: %w", err)
	}
	if verdicts == nil {
		verdicts = []repository.AuthorTagVerdictRow{}
	}
	return AuthorTagVerdictsResponse{Verdicts: verdicts}, nil
}
