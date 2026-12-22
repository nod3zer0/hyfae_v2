package moderation

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

const (
	cwSetting = "moderation.cw"
	cwPrefix  = "cw-"

	CwActionShow = "show"
	CwActionBlur = "blur"
	CwActionHide = "hide"
)

// CwSettingsRequest is the viewer-local warning policy. Actions and synonyms
// are keyed by the bare category (the part after cw-). Default applies to every
// category without an explicit action, including categories coined later.
type CwSettingsRequest struct {
	Default  string            `json:"default"`
	Actions  map[string]string `json:"actions"`
	Synonyms map[string]string `json:"synonyms"`
}

type CwSettingsResponse struct {
	Default  string            `json:"default"`
	Actions  map[string]string `json:"actions"`
	Synonyms map[string]string `json:"synonyms"`
}

type cwPolicy struct {
	Default  string
	Actions  map[string]string
	Synonyms map[string]string
}

func defaultCwPolicy() cwPolicy {
	return cwPolicy{Default: CwActionShow, Actions: map[string]string{}, Synonyms: map[string]string{}}
}

func validCwAction(action string) bool {
	return action == CwActionShow || action == CwActionBlur || action == CwActionHide
}

func normalizeCwCategory(category string) string {
	category = strings.ToLower(strings.TrimSpace(category))
	category = strings.Join(strings.Fields(category), "-")
	return strings.TrimPrefix(category, cwPrefix)
}

// CwCategory maps a label value to its bare, lowercased category.
func CwCategory(value string) string {
	if !strings.HasPrefix(value, cwPrefix) {
		return ""
	}
	return normalizeCwCategory(strings.TrimPrefix(value, cwPrefix))
}

func normalizeCwSettings(req CwSettingsRequest) (cwPolicy, error) {
	cfg := defaultCwPolicy()
	if req.Default != "" {
		if !validCwAction(req.Default) {
			return cfg, fmt.Errorf("moderation: invalid cw default %q", req.Default)
		}
		cfg.Default = req.Default
	}
	for rawCategory, action := range req.Actions {
		category := normalizeCwCategory(rawCategory)
		if category == "" || !validCwAction(action) {
			return cfg, fmt.Errorf("moderation: invalid cw action for %q", rawCategory)
		}
		cfg.Actions[category] = action
	}
	for rawAlias, rawCanonical := range req.Synonyms {
		alias := normalizeCwCategory(rawAlias)
		canonical := normalizeCwCategory(rawCanonical)
		if alias == "" || canonical == "" || alias == canonical {
			return cfg, fmt.Errorf("moderation: invalid cw synonym %q", rawAlias)
		}
		cfg.Synonyms[alias] = canonical
	}
	// Resolve chains now so a cycle cannot make every later warning read loop.
	for alias := range cfg.Synonyms {
		seen := map[string]bool{}
		current := alias
		for {
			if seen[current] {
				return cfg, fmt.Errorf("moderation: cw synonym cycle at %q", alias)
			}
			seen[current] = true
			next, ok := cfg.Synonyms[current]
			if !ok {
				break
			}
			current = next
		}
	}
	return cfg, nil
}

func (p cwPolicy) canonicalCategory(value string) string {
	category := CwCategory(value)
	if category == "" {
		category = normalizeCwCategory(value)
	}
	seen := map[string]bool{}
	for {
		if seen[category] {
			return category
		}
		seen[category] = true
		next, ok := p.Synonyms[category]
		if !ok {
			return category
		}
		category = next
	}
}

func (p cwPolicy) action(value string) string {
	if action, ok := p.Actions[p.canonicalCategory(value)]; ok {
		return action
	}
	return p.Default
}

func (p cwPolicy) response() CwSettingsResponse {
	return CwSettingsResponse{Default: p.Default, Actions: p.Actions, Synonyms: p.Synonyms}
}

func (m *Moderation) cwSettings(ctx context.Context) cwPolicy {
	cfg := defaultCwPolicy()
	if m.settings == nil {
		return cfg
	}
	raw, err := m.settings.Get(ctx, cwSetting)
	if err != nil {
		return cfg
	}
	var stored CwSettingsRequest
	if json.Unmarshal([]byte(raw), &stored) != nil {
		return cfg
	}
	cfg, err = normalizeCwSettings(stored)
	if err != nil {
		return defaultCwPolicy()
	}
	return cfg
}

func (m *Moderation) handleGetCw(ctx context.Context, _ struct{}) (CwSettingsResponse, error) {
	return m.cwSettings(ctx).response(), nil
}

func (m *Moderation) handleSetCw(ctx context.Context, req CwSettingsRequest) (CwSettingsResponse, error) {
	if m.settings == nil {
		return CwSettingsResponse{}, fmt.Errorf("moderation: no store configured")
	}
	cfg, err := normalizeCwSettings(req)
	if err != nil {
		return CwSettingsResponse{}, err
	}
	raw, err := json.Marshal(CwSettingsRequest{Default: cfg.Default, Actions: cfg.Actions, Synonyms: cfg.Synonyms})
	if err != nil {
		return CwSettingsResponse{}, fmt.Errorf("moderation: marshal cw setting: %w", err)
	}
	if err := m.settings.Save(ctx, cwSetting, string(raw)); err != nil {
		return CwSettingsResponse{}, fmt.Errorf("moderation: save cw setting: %w", err)
	}
	return cfg.response(), nil
}

// resolveCwEffect folds the viewer's warning policy into a label's ordinary
// resolved effect. An explicit per-value preference remains authoritative.
func resolveCwEffect(policy resolvedLabelPolicy, cfg cwPolicy, value string) resolvedLabelPolicy {
	if policy.Explicit || CwCategory(value) == "" {
		return policy
	}
	switch cfg.action(value) {
	case CwActionHide:
		policy.Effect = EffectHide
	case CwActionBlur:
		policy.Effect = EffectBlur
	default:
		policy.Effect = EffectBadge
	}
	return policy
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}
