package moderation

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// cw.go is the content-warning half the owner called broken: custom
// CWs exist on the wire already (the value vocabulary is open and any
// cw-<category> blurs at the applied tier), but WHICH cw categories
// blur for THIS viewer was not selectable — one global blur for every
// applied warning. This file adds the viewer's own blur selection: a
// settings map of categories the viewer does NOT want blurred, read by
// FeedEffects so the choice rides the same per-viewer verdict the
// feed already consults (never a second pass, never a global change:
// another viewer's feed is untouched).

// cwSetting is the settings row the blur selection persists under.
const cwSetting = "moderation.cw"

// cwPrefix is the value prefix that marks a content warning (the
// effectFor rule's own vocabulary — declared here so the settings op
// and the blur consult agree on the spelling).
const cwPrefix = "cw-"

// CwSettingsRequest sets the viewer's blur selection: categories
// (the part after the cw- prefix, case-insensitive) whose applied
// warnings must NOT blur content for this viewer, and — the flipped
// default's other half — categories explicitly demoted to blur. An
// absent category has no verdict and shows unblurred; only a recorded
// blur entry blurs.
type CwSettingsRequest struct {
	// Unblurred lists cw categories the viewer chose not to blur.
	Unblurred []string `json:"unblurred"`
	// Blur lists categories the viewer explicitly demoted to blur.
	Blur []string `json:"blur,omitempty"`
}

// CwSettingsResponse echoes the standing selection, both directions.
type CwSettingsResponse struct {
	Unblurred []string `json:"unblurred"`
	Blur      []string `json:"blur"`
}

// CwCategory maps one label value to its cw category: the part after
// the cw- prefix, lowercased. Non-cw values report "" (their effect is
// not the viewer's blur choice — spam hides, badges badge, and neither
// consults this setting).
func CwCategory(value string) string {
	if !strings.HasPrefix(value, cwPrefix) {
		return ""
	}
	return strings.ToLower(strings.TrimPrefix(value, cwPrefix))
}

// cwSelected reads the standing selection verbatim: the map from
// category to the viewer's verdict — true = show unblurred, false =
// blur. Absent, unreadable, or malformed rows read as empty (no
// preference anywhere), which with the flipped default means
// everything shows.
func (m *Moderation) cwSelected(ctx context.Context) map[string]bool {
	if m.settings == nil {
		return nil
	}
	raw, err := m.settings.Get(ctx, cwSetting)
	if err != nil {
		return nil
	}
	var cfg struct {
		Unblurred []string `json:"unblurred"`
		Blur      []string `json:"blur"`
	}
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return nil
	}
	out := make(map[string]bool, len(cfg.Unblurred)+len(cfg.Blur))
	for _, cat := range cfg.Unblurred {
		if cat = strings.ToLower(strings.TrimSpace(cat)); cat != "" {
			out[cat] = true
		}
	}
	for _, cat := range cfg.Blur {
		if cat = strings.ToLower(strings.TrimSpace(cat)); cat != "" {
			// A category named in both lists reads as its demotion:
			// the recorded blur wins — the read must not silently
			// resurrect a decision the viewer also recorded against.
			out[cat] = false
		}
	}
	return out
}

// cwUnblurred is cwSelected's showing half, the shape feedVerdicts
// consults: absent, unreadable, or malformed rows read as empty — with
// the flipped default (cwBlursFor), an empty selection shows
// everything unblurred. The direction the owner's "CWs are being
// blurred even when not set in settings" report chose: blur is a
// decision the viewer records, never a default that ambushes them.
func (m *Moderation) cwUnblurred(ctx context.Context) map[string]bool {
	sel := m.cwSelected(ctx)
	if sel == nil {
		return nil
	}
	out := make(map[string]bool, len(sel))
	for cat, show := range sel {
		out[cat] = show
	}
	return out
}

// cwBlurList is the blur side of the selection, for the wire: the
// categories whose warnings blur — an explicit demotion only, the
// flipped default leaves every unlisted category showing.
func (m *Moderation) cwBlurList(ctx context.Context) []string {
	sel := m.cwSelected(ctx)
	out := make([]string, 0, len(sel))
	for cat, show := range sel {
		if !show {
			out = append(out, cat)
		}
	}
	sortStrings(out)
	return out
}

// handleGetCw reads the selection, both directions.
func (m *Moderation) handleGetCw(ctx context.Context, _ struct{}) (CwSettingsResponse, error) {
	sel := m.cwSelected(ctx)
	unblurred := make([]string, 0, len(sel))
	blur := make([]string, 0, len(sel))
	for cat, show := range sel {
		if show {
			unblurred = append(unblurred, cat)
		} else {
			blur = append(blur, cat)
		}
	}
	sortStrings(unblurred)
	sortStrings(blur)
	return CwSettingsResponse{Unblurred: unblurred, Blur: blur}, nil
}

// cwNormalize dedups, lowercases, trims, and drops empties — the one
// normalization both write paths share.
func cwNormalize(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, cat := range in {
		cat = strings.ToLower(strings.TrimSpace(cat))
		if cat == "" || seen[cat] {
			continue
		}
		seen[cat] = true
		out = append(out, cat)
	}
	sortStrings(out)
	return out
}

// handleSetCw writes the selection, both directions. Normalizing here
// keeps the read side's map exact — what was saved is what shows or
// blurs, no silent spelling drift between set and get. A category the
// request names in both lists is a contradiction: the demotion wins,
// and it is dropped from the showing list so the two lists never
// disagree about one category.
func (m *Moderation) handleSetCw(ctx context.Context, req CwSettingsRequest) (CwSettingsResponse, error) {
	if m.settings == nil {
		return CwSettingsResponse{}, fmt.Errorf("moderation: no store configured")
	}
	blur := cwNormalize(req.Blur)
	demoted := map[string]bool{}
	for _, cat := range blur {
		demoted[cat] = true
	}
	unblurred := make([]string, 0, len(req.Unblurred))
	for _, cat := range cwNormalize(req.Unblurred) {
		if !demoted[cat] {
			unblurred = append(unblurred, cat)
		}
	}
	raw, err := json.Marshal(struct {
		Unblurred []string `json:"unblurred"`
		Blur      []string `json:"blur,omitempty"`
	}{Unblurred: unblurred, Blur: blur})
	if err != nil {
		return CwSettingsResponse{}, fmt.Errorf("moderation: marshal cw setting: %w", err)
	}
	if err := m.settings.Save(ctx, cwSetting, string(raw)); err != nil {
		return CwSettingsResponse{}, fmt.Errorf("moderation: save cw setting: %w", err)
	}
	return CwSettingsResponse{Unblurred: unblurred, Blur: blur}, nil
}

// handleFlagCwAuthored is the authored-CW auto-activation (the owner's
// "CWs I add should be automatically set as active unless I set it
// otherwise"): the flagger's own cw-* label on their own post is the
// viewer DECLARING a category — they are saying "this post is X", so
// their reader must not blur on X behind their back. The category
// joins the showing set on the flag's save, and only when the viewer
// has not already spoken about it: a recorded blur demotion (an
// explicit preference) is not silently reversed by a later self-label.
// Nothing here changes what OTHER viewers see: the label rides the
// tally as any other.
func (m *Moderation) handleFlagCwAuthored(ctx context.Context, value string) {
	if m.settings == nil || m.self == "" {
		return
	}
	category := CwCategory(value)
	if category == "" {
		return
	}
	sel := m.cwSelected(ctx)
	if _, spoken := sel[category]; spoken {
		return
	}
	unblurred := make([]string, 0, len(sel)+1)
	for cat, show := range sel {
		if show {
			unblurred = append(unblurred, cat)
		}
	}
	unblurred = append(unblurred, category)
	blur := make([]string, 0, len(sel))
	for cat, show := range sel {
		if !show {
			blur = append(blur, cat)
		}
	}
	unblurred = cwNormalize(unblurred)
	blur = cwNormalize(blur)
	raw, err := json.Marshal(struct {
		Unblurred []string `json:"unblurred"`
		Blur      []string `json:"blur,omitempty"`
	}{Unblurred: unblurred, Blur: blur})
	if err != nil {
		return
	}
	_ = m.settings.Save(ctx, cwSetting, string(raw))
}

// cwBlursFor is the consult FeedEffects makes per applied cw value.
// The direction flipped with the owner's report "CWs are being blurred
// even when not set in settings": blur is a DECISION — only a category
// the settings map explicitly demoted blurs; a category the viewer
// never spoke about shows unblurred. The map carries BOTH verdicts
// (cwSelected): an explicit true = the viewer chose unblur, an
// explicit false = the viewer chose blur, an absent key = no
// preference and the honest default is show — the presence check is
// what distinguishes the explicit demotion from the zero value.
// NON-cw values are outside this consult's scope entirely (nsfw hides
// or blurs by the effect table and the viewer's effect prefs — never
// by the cw category selection), which is why they return false here:
// the caller gates only cw-* values through this consult.
// Custom categories participate unchanged — the category is whatever
// follows the prefix, which is the entire custom CW mechanism (the
// flag sheet's CW affordance only has to send cw-<user text> and the
// value vocabulary carries it).
func cwBlursFor(cwVerdicts map[string]bool, value string) bool {
	cat := CwCategory(value)
	if cat == "" {
		return false
	}
	if show, spoken := cwVerdicts[cat]; spoken {
		return !show
	}
	return false
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}
