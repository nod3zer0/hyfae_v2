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
// warnings must NOT blur content for this viewer. An empty list is
// the default blur-everything behavior; an absent map on a fresh
// install reads the same as empty.
type CwSettingsRequest struct {
	// Unblurred lists cw categories the viewer chose not to blur.
	Unblurred []string `json:"unblurred"`
}

// CwSettingsResponse echoes the standing selection.
type CwSettingsResponse struct {
	Unblurred []string `json:"unblurred"`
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

// cwUnblurred reads the standing selection; absent, unreadable, or
// malformed rows read as the default (nothing unblurred — every
// applied warning blurs), the same fail-open direction the effects
// kill-switch chose: a settings failure must not silently undefend a
// viewer who asked for warnings.
func (m *Moderation) cwUnblurred(ctx context.Context) map[string]bool {
	if m.settings == nil {
		return nil
	}
	raw, err := m.settings.Get(ctx, cwSetting)
	if err != nil {
		return nil
	}
	var cfg struct {
		Unblurred []string `json:"unblurred"`
	}
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return nil
	}
	out := make(map[string]bool, len(cfg.Unblurred))
	for _, cat := range cfg.Unblurred {
		if cat = strings.ToLower(strings.TrimSpace(cat)); cat != "" {
			out[cat] = true
		}
	}
	return out
}

// handleGetCw reads the selection.
func (m *Moderation) handleGetCw(ctx context.Context, _ struct{}) (CwSettingsResponse, error) {
	unblurred := m.cwUnblurred(ctx)
	out := make([]string, 0, len(unblurred))
	for cat := range unblurred {
		out = append(out, cat)
	}
	sortStrings(out)
	return CwSettingsResponse{Unblurred: out}, nil
}

// handleSetCw writes it. Normalizing here (lowercase, trimmed, empty
// dropped) keeps the read side's map exact — what was saved is what
// blurs, no silent spelling drift between set and get.
func (m *Moderation) handleSetCw(ctx context.Context, req CwSettingsRequest) (CwSettingsResponse, error) {
	if m.settings == nil {
		return CwSettingsResponse{}, fmt.Errorf("moderation: no store configured")
	}
	normalized := make([]string, 0, len(req.Unblurred))
	seen := map[string]bool{}
	for _, cat := range req.Unblurred {
		cat = strings.ToLower(strings.TrimSpace(cat))
		if cat == "" || seen[cat] {
			continue
		}
		seen[cat] = true
		normalized = append(normalized, cat)
	}
	sortStrings(normalized)
	raw, err := json.Marshal(struct {
		Unblurred []string `json:"unblurred"`
	}{Unblurred: normalized})
	if err != nil {
		return CwSettingsResponse{}, fmt.Errorf("moderation: marshal cw setting: %w", err)
	}
	if err := m.settings.Save(ctx, cwSetting, string(raw)); err != nil {
		return CwSettingsResponse{}, fmt.Errorf("moderation: save cw setting: %w", err)
	}
	return CwSettingsResponse{Unblurred: normalized}, nil
}

// cwBlursFor is the consult FeedEffects makes per applied cw value:
// true unless the viewer's selection names this category as one they
// do not want blurred. Custom categories participate unchanged — the
// category is whatever follows the prefix, which is the entire custom
// CW mechanism (the flag sheet's CW affordance only has to send
// cw-<user text> and the value vocabulary carries it).
func cwBlursFor(unblurred map[string]bool, value string) bool {
	if cat := CwCategory(value); cat != "" && unblurred[cat] {
		return false
	}
	return true
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}
