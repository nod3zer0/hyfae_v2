package moderation

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sort"
)

// flaggerExclusions is one read's loaded exclusion view (moderation-ux
// ticket 05): labeler -> the scopes where their labels weigh zero.
// The empty-string key is the everywhere scope; any other key is one
// topical domain — the same string the domain leg's flag:tag/<tag>
// axis keys on. The zero value (nil map) is "nothing excluded", which
// is also what a store-less engine and a read failure degrade to: the
// gate fails open, because an exclusion is a management choice a read
// must never hard-fail over (the mute lookups' fail-open direction).
type flaggerExclusions map[string]map[string]bool

// flaggerPolicy is one read's loaded role view (moderation-standing
// ticket 04): the exclusion scopes above plus the vouch set. Vouched
// is the viewer's role grant — from their own vouch_lists row (the
// kind:11005 self edition), never from anyone else's list, because a
// role grant is the viewer's own judgment about who carries their
// endorsement, not borrowed opinion.
type flaggerPolicy struct {
	Excluded flaggerExclusions
	Vouched  map[string]bool
}

// flaggerPolicySetting is the device-local exclusion kv
// (moderation-standing ticket 04): pubkey -> "excluded". Vouch is NOT
// here — vouch is the viewer's published judgment, it lives in their
// vouch_lists row; exclusion is the private "this labeler weighs zero
// to me" switch.
const flaggerPolicySetting = "moderation.flaggerPolicy"

// loadFlaggerPolicy reads one read's whole role view — exclusions from
// the settings kv and the exclusion table, vouch from the SELF
// vouch_lists row — once per read, the same one-read-one-load rule the
// WoT engine's rehydration follows, and for the same reason: a policy
// change takes effect on the next read, never mid-read. Every failure
// degrades toward "no role" (exclusion set empty, vouch set empty): a
// management read must never hard-fail a moderation read.
func (m *Moderation) loadFlaggerPolicy(ctx context.Context) flaggerPolicy {
	return flaggerPolicy{
		Excluded: m.loadFlaggerExclusions(ctx),
		Vouched:  m.loadVouches(ctx),
	}
}

// loadVouches reads the SELF vouch_lists row (moderation-standing
// tickets 04/05): the pubkeys the viewer currently vouches for. Absent
// row, unreadable store, malformed JSON all read as "no vouches" — the
// same fail-open posture the exclusion load takes. Foreign rows are
// ignored by construction: only the viewer's own endorsement grants
// the carrier role on this device.
func (m *Moderation) loadVouches(ctx context.Context) map[string]bool {
	if m.self == "" {
		return nil
	}
	switch {
	case m.store != nil:
		row, err := m.store.Vouches().GetVouchList(ctx, m.self)
		if err != nil {
			return nil
		}
		return vouchedSet(vouchPubkeysJSON(row.Pubkeys))
	case m.vouches != nil:
		row, err := m.vouches.GetVouchList(ctx, m.self)
		if err != nil {
			return nil
		}
		return vouchedSet(vouchPubkeysJSON(row.Pubkeys))
	}
	return nil
}

// vouchedSet projects a pubkey list onto the membership set.
func vouchedSet(pubkeys []string) map[string]bool {
	if len(pubkeys) == 0 {
		return nil
	}
	out := make(map[string]bool, len(pubkeys))
	for _, pk := range pubkeys {
		if pk != "" {
			out[pk] = true
		}
	}
	return out
}

// vouchPubkeysJSON decodes a vouch row's JSON payload; malformed reads
// empty (fail-open, same as the settings kv reads).
func vouchPubkeysJSON(raw string) []string {
	out := []string{}
	if raw == "" {
		return out
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return []string{}
	}
	return out
}

// loadFlaggerExclusions reads the whole exclusion set once per read —
// the same one-read-one-load rule the WoT engine's rehydration follows,
// and for the same reason: a trust change takes effect on the next
// read, never mid-read.
func (m *Moderation) loadFlaggerExclusions(ctx context.Context) flaggerExclusions {
	// The settings-kv half (moderation-standing ticket 04) rides the
	// same single load: every kv row is an everywhere-scope exclusion.
	excl := m.loadKvExclusions(ctx)
	if m.exclusions == nil {
		return excl
	}
	rows, err := m.exclusions.ListExclusions(ctx)
	if err != nil {
		m.log.Warn("moderation: read flagger exclusions, gate fails open", slog.Any("err", err))
		return excl
	}
	if len(rows) == 0 {
		return excl
	}
	if excl == nil {
		excl = flaggerExclusions{}
	}
	for _, row := range rows {
		scopes := excl[row.LabelerPubkey]
		if scopes == nil {
			scopes = make(map[string]bool)
			excl[row.LabelerPubkey] = scopes
		}
		scopes[row.Tag] = true
	}
	return excl
}

// loadKvExclusions reads the device-local flaggerPolicy kv
// (moderation-standing ticket 04) into the exclusion view: every named
// pubkey is excluded everywhere. Absent, unreadable, malformed, or
// unknown-value rows read as nothing excluded — the settings kv's own
// fail-open direction.
func (m *Moderation) loadKvExclusions(ctx context.Context) flaggerExclusions {
	if m.settings == nil {
		return nil
	}
	raw, err := m.settings.Get(ctx, flaggerPolicySetting)
	if err != nil || raw == "" {
		return nil
	}
	var policy map[string]string
	if err := json.Unmarshal([]byte(raw), &policy); err != nil {
		return nil
	}
	out := flaggerExclusions{}
	for pubkey, role := range policy {
		if pubkey != "" && role == "excluded" {
			out[pubkey] = map[string]bool{"": true}
		}
	}
	return out
}

// handleSetFlaggerPolicy writes the device-local exclusion kv
// (moderation-standing ticket 04). The value vocabulary is exactly one
// role today — "excluded" — so the op takes a plain set of pubkeys and
// replaces the stored set wholesale: the stored map is the full current
// exclusion set, and a set operation can never leave a stale row
// behind. Vouch is deliberately not writable here: vouch is published
// judgment (the kind:11005 edition), this kv is the private switch.
type SetFlaggerPolicyRequest struct {
	// Excluded is the full set of pubkeys whose moderation influence
	// weighs zero on this device. Empty clears every exclusion.
	Excluded []string `json:"excluded"`
}

// SetFlaggerPolicyResponse echoes the stored set, sorted.
type SetFlaggerPolicyResponse struct {
	Excluded []string `json:"excluded"`
}

func (m *Moderation) handleSetFlaggerPolicy(ctx context.Context, req SetFlaggerPolicyRequest) (SetFlaggerPolicyResponse, error) {
	if m.settings == nil {
		return SetFlaggerPolicyResponse{}, fmt.Errorf("moderation: no store configured")
	}
	for _, pk := range req.Excluded {
		if pk == "" {
			return SetFlaggerPolicyResponse{}, fmt.Errorf("moderation: excluded pubkey must not be empty")
		}
		if pk == m.self {
			return SetFlaggerPolicyResponse{}, fmt.Errorf("moderation: cannot exclude your own flagging")
		}
	}
	// Sorted for a deterministic wire echo; the map keys are the whole
	// truth, so the write replaces whatever was stored.
	policy := map[string]string{}
	for _, pk := range req.Excluded {
		policy[pk] = "excluded"
	}
	raw, err := json.Marshal(policy)
	if err != nil {
		return SetFlaggerPolicyResponse{}, fmt.Errorf("moderation: marshal flagger policy: %w", err)
	}
	if err := m.settings.Save(ctx, flaggerPolicySetting, string(raw)); err != nil {
		return SetFlaggerPolicyResponse{}, fmt.Errorf("moderation: save flagger policy: %w", err)
	}
	out := make([]string, 0, len(req.Excluded))
	for pk := range policy {
		out = append(out, pk)
	}
	sort.Strings(out)
	return SetFlaggerPolicyResponse{Excluded: out}, nil
}

// handleGetFlaggerPolicy reads the device-local exclusion set back,
// sorted — the settings echo the set op returns.
type GetFlaggerPolicyRequest struct{}

type GetFlaggerPolicyResponse struct {
	Excluded []string `json:"excluded"`
}

func (m *Moderation) handleGetFlaggerPolicy(ctx context.Context, _ GetFlaggerPolicyRequest) (GetFlaggerPolicyResponse, error) {
	excl := m.loadKvExclusions(ctx)
	out := make([]string, 0, len(excl))
	for pk := range excl {
		out = append(out, pk)
	}
	sort.Strings(out)
	return GetFlaggerPolicyResponse{Excluded: out}, nil
}

// excluded reports whether labeler's influence is switched off in one
// scope: the everywhere scope shadows every tag, and a tag scope matches
// only that tag. The viewer's own labels are exempt by construction —
// self is trusted outright before any gate runs, and the set op refuses
// self-labeling, so callers may pass self here freely and stay inert.
func (fe flaggerExclusions) excluded(labeler, tag string) bool {
	if fe == nil {
		return false
	}
	scopes := fe[labeler]
	if scopes == nil {
		return false
	}
	if scopes[""] {
		return true
	}
	return tag != "" && scopes[tag]
}

// excludedForAny is the tag-scoped half of the exclusion gate over a
// post's whole tag set: the everywhere scope shadows every tag, and a
// tag scope gates the post when ANY of its domains is excluded
// (ticket 10 widened the gate's input from the first hashtag to the
// full set alongside the domain leg).
func excludedForAny(excl flaggerExclusions, who string, postTags []string) bool {
	if excl.excluded(who, "") {
		return true
	}
	for _, tag := range postTags {
		if excl.excluded(who, tag) {
			return true
		}
	}
	return false
}

// SetFlaggerExclusionRequest sets or clears one exclusion scope. Tag ''
// is everywhere; any other value is one topical domain. Excluded=false
// removes the scope (removing an absent scope is not an error — the
// resulting set is the set the user asked for either way, unmute's own
// rule).
type SetFlaggerExclusionRequest struct {
	Labeler string `json:"labeler"`
	Tag     string `json:"tag"`
	Excluded bool  `json:"excluded"`
}

// SetFlaggerExclusionResponse echoes the labeler's full exclusion scope
// set after the write — sorted, everywhere ('') first — so the UI can
// reconcile its switches in one call instead of diffing.
type SetFlaggerExclusionResponse struct {
	Tags []string `json:"tags"`
}

// handleSetFlaggerExclusion writes one gate scope. The labeler is
// normalized hex-or-npub (the mute op's accept-both idiom — the roster
// holds hex, but a pasted npub must not silently miss). Self is a loud
// client error: the viewer's own labels are trusted outright before any
// gate runs, so an own-exclusion row could only ever be dead weight that
// lies about its effect.
func (m *Moderation) handleSetFlaggerExclusion(ctx context.Context, req SetFlaggerExclusionRequest) (SetFlaggerExclusionResponse, error) {
	labeler, err := normalizeMuteKey(req.Labeler)
	if err != nil {
		return SetFlaggerExclusionResponse{}, fmt.Errorf("moderation: %w", err)
	}
	if labeler == m.self {
		return SetFlaggerExclusionResponse{}, fmt.Errorf("moderation: cannot exclude your own flagging")
	}
	tag := req.Tag
	if m.exclusions == nil {
		return SetFlaggerExclusionResponse{}, fmt.Errorf("moderation: no store configured")
	}
	if req.Excluded {
		err = m.exclusions.Exclude(ctx, labeler, tag)
	} else {
		err = m.exclusions.Unexclude(ctx, labeler, tag)
	}
	if err != nil {
		return SetFlaggerExclusionResponse{}, fmt.Errorf("moderation: set flagger exclusion: %w", err)
	}
	rows, err := m.exclusions.ListExclusionsForLabeler(ctx, labeler)
	if err != nil {
		return SetFlaggerExclusionResponse{}, fmt.Errorf("moderation: list flagger exclusions: %w", err)
	}
	tags := make([]string, 0, len(rows))
	for _, row := range rows {
		tags = append(tags, row.Tag)
	}
	sortTagsEverywhereFirst(tags)
	return SetFlaggerExclusionResponse{Tags: tags}, nil
}

// sortTagsEverywhereFirst orders an exclusion scope set for the wire:
// the everywhere scope ('') leads, the rest sort ascending for
// determinism.
func sortTagsEverywhereFirst(tags []string) {
	// Insertion sort by (tag == ""), tag: the set is tiny (the scopes
	// one flagger was excluded in), and sort.Slice's closure cost buys
	// nothing here.
	for i := 1; i < len(tags); i++ {
		for j := i; j > 0 && scopeLess(tags[j], tags[j-1]); j-- {
			tags[j], tags[j-1] = tags[j-1], tags[j]
		}
	}
}

func scopeLess(a, b string) bool {
	if (a == "") != (b == "") {
		return a == ""
	}
	return a < b
}
