package moderation

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/nbd-wtf/go-nostr"
	"github.com/nbd-wtf/go-nostr/nip19"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
)

// KindMuteList is NIP-51's mute list (kind:10000): replaceable, one
// event carrying the author's complete muted set as p tags. Reused
// rather than a custom kind (ADR 0011's reuse-by-default) — standard
// clients render it natively, and the replaceable-list machinery is
// the follow module's proven pattern.
const KindMuteList = nostr.KindMuteList

// MuteRequest asks to hide one pubkey everywhere on this device.
type MuteRequest struct {
	Pubkey string `json:"pubkey"`
}

// MuteResponse echoes the wire outcome.
type MuteResponse struct {
	// Muted is the full set after the change, sorted for determinism —
	// the same wire shape moderation.mutes returns, so the UI's muted
	// list and the just-muted state are the same data.
	Pubkeys []string `json:"pubkeys"`
	// Published is true when the new kind:10000 edition was handed to
	// the publish path. The send is asynchronous (see handleMute): a
	// relay-restricted host would otherwise make the op block for
	// tens of seconds, so the field reports the enqueue, not the
	// send's outcome — the local write already made the mute real
	// either way, and a failed send is healed by the next
	// mute/unmute, both of which republish the complete set.
	Published bool `json:"published"`
}

// UnmuteRequest asks to un-hide one pubkey.
type UnmuteRequest struct {
	Pubkey string `json:"pubkey"`
}

// UnmuteResponse carries the same fields as MuteResponse.
type UnmuteResponse struct {
	Pubkeys   []string `json:"pubkeys"`
	Published bool     `json:"published"`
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
	if strings.HasPrefix(pubkey, "npub1") {
		_, decoded, err := nip19.Decode(pubkey)
		if err != nil {
			return "", fmt.Errorf("moderation: invalid npub: %w", err)
		}
		hex, ok := decoded.(string)
		if !ok {
			return "", fmt.Errorf("moderation: npub did not decode to a pubkey")
		}
		return hex, nil
	}
	return pubkey, nil
}

// sortedCopy returns a sorted copy so callers can hand slices away
// without aliasing the caller's backing array.
func sortedCopy(in []string) []string {
	out := append([]string(nil), in...)
	sort.Strings(out)
	return out
}

// handleMute applies one mute: local write FIRST (the local-first
// contract create/repost/delete already run), then the kind:10000
// complete-set edition, published off the request path (follow's
// enqueue-not-send, same reasons: a 10s WSS timeout per relay would
// read as a failed mute the frontend would surface, though the mute
// itself already stands).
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

	m.muteMu.Lock()
	defer m.muteMu.Unlock()
	muted, err := m.mutes.ListMuted(ctx)
	if err != nil {
		return MuteResponse{}, fmt.Errorf("moderation: read muted set: %w", err)
	}
	next := muted
	found := false
	for _, pk := range muted {
		if pk == target {
			found = true
			break
		}
	}
	if !found {
		next = append(append([]string(nil), muted...), target)
	}
	stamped := m.now().Unix()
	if err := m.mutes.ReplaceAll(ctx, m.self, next, stamped); err != nil {
		return MuteResponse{}, fmt.Errorf("moderation: mute: %w", err)
	}
	m.publishMuteEdition(next, stamped)
	return MuteResponse{Pubkeys: sortedCopy(next), Published: true}, nil
}

// handleUnmute removes one mute, the exact mirror of handleMute.
// Unmuting a pubkey that was never muted is not an error — the
// resulting set is the set the user asked for either way (follow's
// own remove semantics).
func (m *Moderation) handleUnmute(ctx context.Context, req UnmuteRequest) (UnmuteResponse, error) {
	target, err := normalizeMuteKey(req.Pubkey)
	if err != nil {
		return UnmuteResponse{}, err
	}

	m.muteMu.Lock()
	defer m.muteMu.Unlock()
	muted, err := m.mutes.ListMuted(ctx)
	if err != nil {
		return UnmuteResponse{}, fmt.Errorf("moderation: read muted set: %w", err)
	}
	next := make([]string, 0, len(muted))
	for _, pk := range muted {
		if pk != target {
			next = append(next, pk)
		}
	}
	stamped := m.now().Unix()
	if err := m.mutes.ReplaceAll(ctx, m.self, next, stamped); err != nil {
		return UnmuteResponse{}, fmt.Errorf("moderation: unmute: %w", err)
	}
	m.publishMuteEdition(next, stamped)
	return UnmuteResponse{Pubkeys: sortedCopy(next), Published: true}, nil
}

// handleMutes lists the muted set, sorted.
func (m *Moderation) handleMutes(ctx context.Context, _ MutesRequest) (MutesResponse, error) {
	muted, err := m.mutes.ListMuted(ctx)
	if err != nil {
		return MutesResponse{}, fmt.Errorf("moderation: list muted: %w", err)
	}
	return MutesResponse{Pubkeys: sortedCopy(muted)}, nil
}

// publishMuteEdition signs and sends one kind:10000 complete-set
// edition off the request path. The set is snapshotted by the caller
// (under m.muteMu) before this runs, so a rapid mute-mute never
// publishes a stale set and a delayed goroutine never publishes an
// older edition after a later unmute's — whichever edition lands on
// the wire last is the newest one, and any edition at all restores
// the full set (NIP-51's own convergence property, same as NIP-02's).
func (m *Moderation) publishMuteEdition(muted []string, createdAt int64) {
	go func() {
		// A fresh context, not the request's: the request ctx dies the
		// moment the op returns, but this send outlives it by design.
		m.sendMuteEdition(context.Background(), muted, createdAt)
	}()
}

// buildMuteEdition signs the wire form of one mute-list edition: the
// complete muted set as p tags, created_at = the commit's own stamp
// (follow's rule: kind:10000 is replaceable, so relay-side
// supersession orders by created_at — an unstamped event cannot
// order, and a publish goroutine reading the clock at send time
// could stamp an older op's edition newer than a later one's).
// False when no signer is configured.
func (m *Moderation) buildMuteEdition(muted []string, createdAt int64) (*nostr.Event, bool) {
	if m.identity == nil {
		return nil, false
	}
	evt := &nostr.Event{
		PubKey:    m.self,
		Kind:      KindMuteList,
		CreatedAt: nostr.Timestamp(createdAt),
	}
	for _, pk := range muted {
		evt.Tags = append(evt.Tags, nostr.Tag{"p", pk})
	}
	if err := m.identity.Sign(evt); err != nil {
		return nil, false
	}
	return evt, true
}

// sendMuteEdition is publishMuteEdition's synchronous half (test-visible).
func (m *Moderation) sendMuteEdition(ctx context.Context, muted []string, createdAt int64) bool {
	if m.identity == nil {
		return false
	}
	evt, ok := m.buildMuteEdition(muted, createdAt)
	if !ok {
		return false
	}
	return m.publish.Publish(ctx, *evt) == nil
}

// ingestMuteEdition applies this device's OWN kind:10000 edition
// (device restore, relay re-seed): the wire edition IS the complete
// set, so applying it is a replace, not a merge. No one else's mute
// list is honored — someone else's verdicts about who to hide are
// not this device's (the subscription filter is self-author-scoped
// for exactly this reason, and this guard is the belt under that
// suspender). Self is stripped from the applied set: an edition that
// names the local user never silences their own posts.
func (m *Moderation) ingestMuteEdition(ctx module.Context, evt *nostr.Event) error {
	if evt.PubKey != m.self {
		return nil
	}
	var muted []string
	for _, tag := range evt.Tags {
		if len(tag) >= 2 && tag[0] == "p" && tag[1] != m.self {
			muted = append(muted, tag[1])
		}
	}
	m.muteMu.Lock()
	defer m.muteMu.Unlock()
	// The edition's own created_at is the version — ReplaceAll's
	// guard drops anything older than the local commit's stamp (the
	// async echo of this device's own earlier edition cannot roll a
	// newer commit back; a relay re-seed of a genuinely newer edition
	// wins). An EQUAL version is refused here, above the repo guard:
	// both ops stamp m.now().Unix(), so a mute and an unmute within
	// the same second share a version, and a delayed echo of the
	// mute's edition carries that same version — inside ReplaceAll's
	// "not older" window. Left to the repo guard alone it would
	// re-apply the muted set and silently roll the unmute back (the
	// same-second hole follow.go's self-echo refusal exists for;
	// here self editions ARE applied, for device restore, so the
	// equal-version case is the one shape that cannot be proven
	// newer than the local commit — the safe direction is to drop
	// it. A restore genuinely re-delivering an old edition loses
	// nothing: its set was already the stored set at that version.)
	stored, err := m.mutes.Version(ctx, m.self)
	if err != nil {
		return fmt.Errorf("moderation: read mute list version: %w", err)
	}
	if int64(evt.CreatedAt) <= stored {
		return nil // a stale echo, or a same-second one: not provably newer
	}
	return m.mutes.ReplaceAll(ctx, m.self, muted, int64(evt.CreatedAt))
}

// muteSubscriptions returns the mute list's standing subscription: own
// editions only (the Filter below is a hint; ingestMuteEdition is the
// guard).
func (m *Moderation) muteSubscription() module.Subscription {
	return module.Subscription{
		Name: "moderation-mute-lists",
		Filter: func(module.Context) nostr.Filter {
			return nostr.Filter{
				Kinds:   []int{KindMuteList},
				Authors: []string{m.self},
			}
		},
		Handle: m.ingestMuteEdition,
	}
}
