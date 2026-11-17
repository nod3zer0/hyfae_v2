package moderation

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/nbd-wtf/go-nostr/nip19"
)

// The personal mute ops (block-and-report ticket 01), as revised by
// moderation-ux ticket 08: the mute is this device's reading choice and
// NOTHING is published about it. The original design mirrored the set
// into a published kind:10000 edition for backup/portability; the owner
// reversed that (grilling 2026-11-17, verbatim: "we should not publish
// mutes") — the same locality the flagger exclusions took (ticket 05).
// The local table is the whole truth; a restored device starts
// unmuted, and nothing on the wire ever names a muted person.

// MuteRequest asks to hide one pubkey everywhere on this device.
type MuteRequest struct {
	Pubkey string `json:"pubkey"`
}

// MuteResponse echoes the resulting set.
type MuteResponse struct {
	// Pubkeys is the full set after the change, sorted for determinism —
	// the same wire shape moderation.mutes returns, so the UI's muted
	// list and the just-muted state are the same data.
	Pubkeys []string `json:"pubkeys"`
}

// UnmuteRequest asks to un-hide one pubkey.
type UnmuteRequest struct {
	Pubkey string `json:"pubkey"`
}

// UnmuteResponse carries the same fields as MuteResponse.
type UnmuteResponse struct {
	Pubkeys []string `json:"pubkeys"`
}

// MutesRequest asks for the muted set.
type MutesRequest struct{}

// MutesResponse lists the muted pubkeys, sorted for determinism.
type MutesResponse struct {
	Pubkeys []string `json:"pubkeys"`
}

// normalizeMuteKey accepts hex or npub (the follow module's
// accept-both idiom) — the profile UI holds hex, but a pasted npub
// must not silently fail to match a hex-keyed verdict.
func normalizeMuteKey(pubkey string) (string, error) {
	if pubkey == "" {
		return "", fmt.Errorf("moderation: pubkey is required")
	}
	if len(pubkey) == 64 {
		return pubkey, nil
	}
	if strings.HasPrefix(pubkey, "npub1") {
		_, data, err := nip19.Decode(pubkey)
		if err != nil {
			return "", fmt.Errorf("moderation: invalid npub: %w", err)
		}
		if hexKey, ok := data.(string); ok {
			return hexKey, nil
		}
	}
	return "", fmt.Errorf("moderation: invalid pubkey %q", pubkey)
}

// sortedCopy returns a sorted copy so callers can hand slices away
// without aliasing the caller's backing array.
func sortedCopy(in []string) []string {
	out := append([]string(nil), in...)
	sort.Strings(out)
	return out
}

// handleMute applies one mute: the local-authoritative insert, then the
// resulting set echoed back. Idempotent — muting an already-muted
// pubkey is the set the user asked for either way.
func (m *Moderation) handleMute(ctx context.Context, req MuteRequest) (MuteResponse, error) {
	target, err := normalizeMuteKey(req.Pubkey)
	if err != nil {
		return MuteResponse{}, err
	}
	// Self-mute is a loud client error, not a silent no-op: the local
	// user cannot mute themselves (their own posts are the one thing
	// the mute's feed exclusion could never touch, and the gates
	// would otherwise hold a verdict that contradicts every read's
	// own-content exception).
	if target == m.self {
		return MuteResponse{}, fmt.Errorf("moderation: cannot mute yourself")
	}
	if err := m.mutes.Mute(ctx, target); err != nil {
		return MuteResponse{}, fmt.Errorf("moderation: mute: %w", err)
	}
	muted, err := m.mutes.ListMuted(ctx)
	if err != nil {
		return MuteResponse{}, fmt.Errorf("moderation: read muted set: %w", err)
	}
	return MuteResponse{Pubkeys: sortedCopy(muted)}, nil
}

// handleUnmute removes one mute, the exact mirror of handleMute.
// Unmuting a pubkey that was never muted is not an error — the
// resulting set is the set the user asked for either way.
func (m *Moderation) handleUnmute(ctx context.Context, req UnmuteRequest) (UnmuteResponse, error) {
	target, err := normalizeMuteKey(req.Pubkey)
	if err != nil {
		return UnmuteResponse{}, err
	}
	if err := m.mutes.Unmute(ctx, target); err != nil {
		return UnmuteResponse{}, fmt.Errorf("moderation: unmute: %w", err)
	}
	muted, err := m.mutes.ListMuted(ctx)
	if err != nil {
		return UnmuteResponse{}, fmt.Errorf("moderation: read muted set: %w", err)
	}
	return UnmuteResponse{Pubkeys: sortedCopy(muted)}, nil
}

// handleMutes lists the muted set, sorted.
func (m *Moderation) handleMutes(ctx context.Context, _ MutesRequest) (MutesResponse, error) {
	muted, err := m.mutes.ListMuted(ctx)
	if err != nil {
		return MutesResponse{}, fmt.Errorf("moderation: list muted: %w", err)
	}
	return MutesResponse{Pubkeys: sortedCopy(muted)}, nil
}
