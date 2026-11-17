package moderation

import (
	"context"
	"fmt"
	"log/slog"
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

// loadFlaggerExclusions reads the whole exclusion set once per read —
// the same one-read-one-load rule the WoT engine's rehydration follows,
// and for the same reason: a trust change takes effect on the next
// read, never mid-read.
func (m *Moderation) loadFlaggerExclusions(ctx context.Context) flaggerExclusions {
	if m.exclusions == nil {
		return nil
	}
	rows, err := m.exclusions.ListExclusions(ctx)
	if err != nil {
		m.log.Warn("moderation: read flagger exclusions, gate fails open", slog.Any("err", err))
		return nil
	}
	if len(rows) == 0 {
		return nil
	}
	out := make(flaggerExclusions, len(rows))
	for _, row := range rows {
		scopes := out[row.LabelerPubkey]
		if scopes == nil {
			scopes = make(map[string]bool)
			out[row.LabelerPubkey] = scopes
		}
		scopes[row.Tag] = true
	}
	return out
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
