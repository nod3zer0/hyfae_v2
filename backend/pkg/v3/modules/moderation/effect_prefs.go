package moderation

import (
	"context"
	"encoding/json"
	"fmt"
)

// effect_prefs.go is ticket 14's per-value effect preferences: the
// viewer's own tri-state (hide / blur / none) per acting label value,
// read by FeedEffects ahead of the value→effect default table. The
// kill-switch (moderation.effects) stays the master off; the cw blur
// selection (moderation.cw) folds in as the cw-* rows' "none" side, so
// the two settings compose instead of colliding: an explicit pref wins,
// cw-* values otherwise keep their unblurred-selection gate, and
// everything absent reads effectFor exactly as before.
const effectPrefsSetting = "moderation.effectPrefs"

// The preference vocabulary. "blur" on an off-topic value is badge-only
// (the UI copy spells the mapping: off-topic's acting class is detach,
// which the "hide" choice keeps).
const (
	prefHide = "hide"
	prefBlur = "blur"
	prefNone = "none"
)

func validEffectPref(pref string) bool {
	switch pref {
	case prefHide, prefBlur, prefNone, EffectCollapse, EffectHideAuthor, EffectHideAuthorTag, EffectDetach, EffectBadge:
		return true
	default:
		return false
	}
}

// EffectPrefsRequest sets the viewer's per-value preferences. Values not
// named here read the defaults (effectFor); an empty map is the stock
// behavior.
type EffectPrefsRequest struct {
	Prefs  map[string]string   `json:"prefs"`
	Scopes map[string][]string `json:"scopes,omitempty"`
}

// EffectPrefsResponse echoes the standing preferences.
type EffectPrefsResponse struct {
	Prefs  map[string]string   `json:"prefs"`
	Scopes map[string][]string `json:"scopes"`
}

func (m *Moderation) handleGetEffectPrefs(ctx context.Context, _ EffectPrefsRequest) (EffectPrefsResponse, error) {
	return EffectPrefsResponse{Prefs: m.effectPrefs(ctx), Scopes: m.effectScopes(ctx)}, nil
}

func (m *Moderation) handleSetEffectPrefs(ctx context.Context, req EffectPrefsRequest) (EffectPrefsResponse, error) {
	if m.settings == nil {
		return EffectPrefsResponse{}, fmt.Errorf("moderation: no store configured")
	}
	for value, pref := range req.Prefs {
		if value == "" {
			return EffectPrefsResponse{}, fmt.Errorf("moderation: preference value must not be empty")
		}
		if !validEffectPref(pref) {
			return EffectPrefsResponse{}, fmt.Errorf("moderation: preference must be hide, blur, or none, got %q", pref)
		}
	}
	scopes := map[string][]string{}
	for value, tags := range req.Scopes {
		if value == "" {
			return EffectPrefsResponse{}, fmt.Errorf("moderation: scope value must not be empty")
		}
		scopes[value] = normalizedTagScopes(tags)
	}
	raw, err := json.Marshal(struct {
		Prefs  map[string]string   `json:"prefs"`
		Scopes map[string][]string `json:"scopes"`
	}{Prefs: req.Prefs, Scopes: scopes})
	if err != nil {
		return EffectPrefsResponse{}, fmt.Errorf("moderation: marshal effect prefs: %w", err)
	}
	if err := m.settings.Save(ctx, effectPrefsSetting, string(raw)); err != nil {
		return EffectPrefsResponse{}, fmt.Errorf("moderation: save effect prefs: %w", err)
	}
	return EffectPrefsResponse{Prefs: req.Prefs, Scopes: scopes}, nil
}

// effectPrefs reads the standing per-value preferences; absent,
// unreadable, or malformed rows read as empty (the defaults), the same
// fail-open direction the kill-switch and the cw selection chose.
func (m *Moderation) effectPrefsDocument(ctx context.Context) (map[string]string, map[string][]string) {
	prefs := map[string]string{}
	scopes := map[string][]string{}
	if m.settings == nil {
		return prefs, scopes
	}
	raw, err := m.settings.Get(ctx, effectPrefsSetting)
	if err != nil || raw == "" {
		return prefs, scopes
	}
	var document struct {
		Prefs  map[string]string   `json:"prefs"`
		Scopes map[string][]string `json:"scopes"`
	}
	if err := json.Unmarshal([]byte(raw), &document); err != nil {
		return prefs, scopes
	}
	for value, pref := range document.Prefs {
		if value != "" && validEffectPref(pref) {
			prefs[value] = pref
		}
	}
	for value, tags := range document.Scopes {
		if value != "" {
			scopes[value] = normalizedTagScopes(tags)
		}
	}
	return prefs, scopes
}

func (m *Moderation) effectPrefs(ctx context.Context) map[string]string {
	prefs, _ := m.effectPrefsDocument(ctx)
	return prefs
}

func (m *Moderation) effectScopes(ctx context.Context) map[string][]string {
	_, scopes := m.effectPrefsDocument(ctx)
	return scopes
}
