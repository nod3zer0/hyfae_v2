package sharing

import (
	"fmt"
	"strings"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

const (
	policySettingsKey       = "sharing.policy.v1"
	defaultQueueSize        = 64
	defaultPeerSlots        = 4
	defaultWelcomePoolItems = 256
	defaultWelcomePoolBytes = 32 << 20
)

// ResourceSelector chooses held objects. Value is required for author, tag,
// thread, event, and media; own means the interactive social identity or the
// availability node's enrolled family.
type ResourceSelector struct {
	Scope          string `json:"scope"`
	Value          string `json:"value,omitempty"`
	Plane          string `json:"plane,omitempty"`
	MaxAgeSeconds  int64  `json:"maxAgeSeconds,omitempty"`
	MaxObjectBytes int64  `json:"maxObjectBytes,omitempty"`
}

// AudienceSelector chooses the requester. People contains explicit hex pubkeys
// for kind=people. Trusted requires one topic tag and a threshold; local-group
// resolves current sync membership and its active-author trust criteria.
type AudienceSelector struct {
	Kind         string   `json:"kind"`
	Value        string   `json:"value,omitempty"`
	People       []string `json:"people,omitempty"`
	Tags         []string `json:"tags,omitempty"`
	MinimumTrust float64  `json:"minimumTrust,omitempty"`
}

// RuleLimit is one rolling allowance. PerRequester selects an independent
// allowance for each requester/family instead of one pool shared by everyone
// matching the rule. Pool* adds a second outer cap shared by all requesters,
// preventing per-key allowances from multiplying under a Sybil fan-out.
type RuleLimit struct {
	Items             int   `json:"items,omitempty"`
	Bytes             int64 `json:"bytes,omitempty"`
	WindowSeconds     int64 `json:"windowSeconds,omitempty"`
	PerRequester      bool  `json:"perRequester,omitempty"`
	PoolItems         int   `json:"poolItems,omitempty"`
	PoolBytes         int64 `json:"poolBytes,omitempty"`
	PoolWindowSeconds int64 `json:"poolWindowSeconds,omitempty"`
}

// Rule is evaluated in persisted order; the first matching resource, audience,
// and plane wins. Serve=false creates an explicit byte-denial rule.
type Rule struct {
	ID       string           `json:"id"`
	Enabled  bool             `json:"enabled"`
	Resource ResourceSelector `json:"resource"`
	Audience AudienceSelector `json:"audience"`
	Discover bool             `json:"discover"`
	Serve    bool             `json:"serve"`
	Mirror   bool             `json:"mirror,omitempty"`
	Limit    RuleLimit        `json:"limit,omitempty"`
}

// PolicyConfig is the complete persisted sharing configuration. Device
// posture and its daily meter remain the existing outer data-saver guardrails.
type PolicyConfig struct {
	Revision               int64  `json:"revision"`
	Enabled                bool   `json:"enabled"`
	MaxConcurrent          int    `json:"maxConcurrent"`
	PerRequesterConcurrent int    `json:"perRequesterConcurrent"`
	UploadBytesPerSecond   int64  `json:"uploadBytesPerSecond,omitempty"`
	Rules                  []Rule `json:"rules"`
}

// DefaultPolicyConfig reproduces the pre-rule serving posture. Unknown peers
// receive the existing 32-item/4-MiB hourly welcome allowance; discovery stays
// open, while distrusted peers receive no content bytes.
func DefaultPolicyConfig() PolicyConfig {
	return PolicyConfig{
		Enabled: true, MaxConcurrent: defaultQueueSize, PerRequesterConcurrent: defaultPeerSlots,
		Rules: []Rule{
			{ID: "default-distrusted", Enabled: true, Resource: ResourceSelector{Scope: "all"}, Audience: AudienceSelector{Kind: "distrusted"}, Discover: true},
			{ID: "default-known", Enabled: true, Resource: ResourceSelector{Scope: "all"}, Audience: AudienceSelector{Kind: "known"}, Discover: true, Serve: true},
			{ID: "default-welcome", Enabled: true, Resource: ResourceSelector{Scope: "all"}, Audience: AudienceSelector{Kind: "unknown"}, Discover: true, Serve: true, Limit: RuleLimit{
				Items: network.BudgetWelcomeItems, Bytes: network.BudgetWelcomeBytes,
				WindowSeconds: int64(network.BudgetWelcomeWindow / time.Second), PerRequester: true,
				PoolItems: defaultWelcomePoolItems, PoolBytes: defaultWelcomePoolBytes,
				PoolWindowSeconds: int64(network.BudgetWelcomeWindow / time.Second),
			}},
			{ID: "default-discovery", Enabled: true, Resource: ResourceSelector{Scope: "all"}, Audience: AudienceSelector{Kind: "everyone"}, Discover: true},
		},
	}
}

func (c PolicyConfig) Validate() error {
	if c.MaxConcurrent < 0 || c.PerRequesterConcurrent < 0 || c.UploadBytesPerSecond < 0 {
		return fmt.Errorf("sharing: concurrency and rate limits cannot be negative")
	}
	ids := map[string]bool{}
	for _, rule := range c.Rules {
		id := strings.TrimSpace(rule.ID)
		if id == "" || len(id) > 128 || ids[id] {
			return fmt.Errorf("sharing: rule IDs must be unique, non-empty, and at most 128 bytes")
		}
		ids[id] = true
		if err := validateResource(rule.Resource); err != nil {
			return fmt.Errorf("sharing: rule %s: %w", id, err)
		}
		if err := validateAudience(rule.Audience); err != nil {
			return fmt.Errorf("sharing: rule %s: %w", id, err)
		}
		limit := rule.Limit
		if limit.Items < 0 || limit.Bytes < 0 || limit.WindowSeconds < 0 ||
			limit.PoolItems < 0 || limit.PoolBytes < 0 || limit.PoolWindowSeconds < 0 {
			return fmt.Errorf("sharing: rule %s: allowance cannot be negative", id)
		}
		if (limit.Items > 0) != (limit.Bytes > 0) || (limit.Items > 0 && limit.WindowSeconds <= 0) {
			return fmt.Errorf("sharing: rule %s: item and byte caps need each other and a positive window", id)
		}
		if (limit.PoolItems > 0) != (limit.PoolBytes > 0) || (limit.PoolItems > 0 && limit.PoolWindowSeconds <= 0) {
			return fmt.Errorf("sharing: rule %s: pool item and byte caps need each other and a positive window", id)
		}
		if !limit.PerRequester && (limit.PoolItems > 0 || limit.PoolBytes > 0) {
			return fmt.Errorf("sharing: rule %s: an outer pool requires a per-requester allowance", id)
		}
	}
	return nil
}

func validateResource(r ResourceSelector) error {
	switch r.Scope {
	case "all", "own", "author", "tag", "thread", "event", "media":
	default:
		return fmt.Errorf("unknown resource scope %q", r.Scope)
	}
	if r.Scope != "all" && r.Scope != "own" && strings.TrimSpace(r.Value) == "" {
		return fmt.Errorf("resource scope %s needs a value", r.Scope)
	}
	switch r.Plane {
	case "", "events", "media":
	default:
		return fmt.Errorf("unknown resource plane %q", r.Plane)
	}
	if r.MaxAgeSeconds < 0 || r.MaxObjectBytes < 0 {
		return fmt.Errorf("resource age and size bounds cannot be negative")
	}
	return nil
}

func validateAudience(a AudienceSelector) error {
	switch a.Kind {
	case "everyone", "known", "unknown", "distrusted", "followers", "following", "mutual", "contributors", "family", "trusted", "people", "local-group", "circle":
	default:
		return fmt.Errorf("unknown audience %q", a.Kind)
	}
	switch a.Kind {
	case "local-group", "circle":
		if strings.TrimSpace(a.Value) == "" {
			return fmt.Errorf("audience %s needs an ID", a.Kind)
		}
	case "people":
		if len(a.People) == 0 {
			return fmt.Errorf("explicit audience needs at least one pubkey")
		}
		for _, pk := range a.People {
			if len(pk) != 64 {
				return fmt.Errorf("explicit audience contains an invalid pubkey")
			}
		}
	case "trusted":
		if len(a.Tags) != 1 || strings.TrimSpace(a.Tags[0]) == "" {
			return fmt.Errorf("trusted audience needs exactly one topic tag")
		}
		if a.MinimumTrust <= 0 || a.MinimumTrust > 1 {
			return fmt.Errorf("trusted audience threshold must be in (0,1]")
		}
	}
	return nil
}

// PolicyGetResponse is the read/write contract used by every operator surface.
type PolicyGetResponse struct {
	Policy PolicyConfig `json:"policy"`
}

// PolicySetRequest replaces the whole ordered policy; there is no shadow rule
// format or UI-local override to migrate later.
type PolicySetRequest struct {
	Policy PolicyConfig `json:"policy"`
}

// PolicySetResponse returns the validated persisted revision.
type PolicySetResponse struct {
	Policy PolicyConfig `json:"policy"`
}

// SimulateRequest asks for an explanation without reserving an allowance.
type SimulateRequest struct {
	Request network.ServeRequest `json:"request"`
}

// SimulateResponse includes both the decision and the matched rule, when any.
type SimulateResponse struct {
	Decision network.Decision `json:"decision"`
	Rule     *Rule            `json:"rule,omitempty"`
}
