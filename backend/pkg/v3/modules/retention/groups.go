package retention

import (
	"context"
	"encoding/json"
	"reflect"
	"sort"
	"strings"

	"nod3zer0/hyfae-v2/backend/pkg/v3/acceptedgroup"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

// GroupPolicyStatus exposes explicit policy and exact-membership lineage. An
// inherited policy is effective only when every related predecessor agrees.
// Conflicting predecessors never silently become one lexical winner.
type GroupPolicyStatus struct {
	GroupKey            string              `json:"groupKey"`
	Members             []string            `json:"members"`
	Scope               string              `json:"scope"`
	EffectiveLimits     RetentionLimits     `json:"effectiveLimits"`
	Current             bool                `json:"current"`
	Explicit            bool                `json:"explicit"`
	Inherited           bool                `json:"inherited"`
	InheritedFromScopes []string            `json:"inheritedFromScopes,omitempty"`
	ConflictingScopes   []string            `json:"conflictingScopes,omitempty"`
	Reason              string              `json:"reason,omitempty"`
	MemberScopes        []GroupMemberScope  `json:"memberScopes"`
	SourcePolicies      []GroupPolicySource `json:"sourcePolicies"`
}

// GroupPolicySource names a predecessor without choosing it as the new identity.
type GroupPolicySource struct {
	Scope  string          `json:"scope"`
	Limits RetentionLimits `json:"limits"`
}

// GroupMemberScope keeps exact-member overrides inspectable beside the group.
type GroupMemberScope struct {
	Tag        string          `json:"tag"`
	Scope      string          `json:"scope"`
	Configured bool            `json:"configured"`
	Limits     RetentionLimits `json:"limits"`
}

// GroupPoliciesResponse is the independent, cheap read used by alias storage
// management. It does not expand wants or turn retention into deletion.
type GroupPoliciesResponse struct {
	Policies         []GroupPolicyStatus `json:"policies"`
	ResolutionErrors []string            `json:"resolutionErrors,omitempty"`
}

func groupLimitsEqual(a, b RetentionLimits) bool { return reflect.DeepEqual(a, b) }

func subsetOrSuperset(a, b []string) bool {
	as, bs := map[string]bool{}, map[string]bool{}
	for _, member := range a {
		as[member] = true
	}
	for _, member := range b {
		bs[member] = true
	}
	aInB, bInA := true, true
	for member := range as {
		aInB = aInB && bs[member]
	}
	for member := range bs {
		bInA = bInA && as[member]
	}
	return aInB || bInA
}

// SetAliasGroupResolver wires the one rating-owned accepted graph. Existing
// exact-only fixtures that do not install it keep their original behavior.
func (r *Retention) SetAliasGroupResolver(resolver acceptedgroup.Resolver) { r.aliases = resolver }

func (r *Retention) resolveEnvironmentGroups(ctx context.Context, env *environment) {
	env.groups = map[string]acceptedgroup.Group{}
	if r.aliases == nil {
		return
	}
	if catalog, ok := r.aliases.(acceptedgroup.CatalogResolver); ok {
		memberships, err := catalog.ListAcceptedAliasGroups(ctx)
		if err != nil {
			env.groupErrors = append(env.groupErrors, "accepted-group-catalogue")
		} else {
			for _, members := range memberships {
				members = acceptedgroup.Normalize(members)
				if len(members) < 2 {
					continue
				}
				env.groups[acceptedgroup.Key(members)] = acceptedgroup.Group{ID: acceptedgroup.Key(members), Members: members}
			}
			return
		}
	}
	tags := map[string]bool{}
	for _, object := range env.snapshot.LogicalObjects {
		for _, tag := range object.Tags {
			tags[tag] = true
		}
	}
	for _, media := range env.snapshot.Media {
		for _, ref := range media.References {
			for _, tag := range ref.Tags {
				tags[tag] = true
			}
		}
	}
	ordered := make([]string, 0, len(tags))
	for tag := range tags {
		ordered = append(ordered, tag)
	}
	sort.Strings(ordered)
	for _, tag := range ordered {
		group, err := acceptedgroup.Resolve(ctx, r.aliases, tag)
		if err != nil {
			env.groupErrors = append(env.groupErrors, tag)
			continue
		}
		// Exact fallback for a resolver that accidentally omits its input.
		if len(group.Members) == 0 {
			group = acceptedgroup.Group{ID: acceptedgroup.Key([]string{tag}), Members: []string{tag}}
		}
		env.groups[group.ID] = group
	}
}

type groupPolicyCandidate struct {
	name      string
	limits    RetentionLimits
	explicit  bool
	inherited []string
	conflicts []string
}

func groupCandidates(tags []string, cfg RetentionConfig, env environment) []groupPolicyCandidate {
	current := map[string]acceptedgroup.Group{}
	for _, tag := range tags {
		for _, group := range env.groups {
			for _, member := range group.Members {
				if member == tag {
					current[group.ID] = group
				}
			}
		}
	}
	out := make([]groupPolicyCandidate, 0, len(current))
	for id, group := range current {
		if len(group.Members) < 2 {
			continue
		}
		scope := acceptedgroup.Scope(group.Members)
		candidate := groupPolicyCandidate{name: scope, explicit: true}
		limits, explicit := cfg.Scopes[scope]
		lineage := cfg.GroupLineage[id]
		if explicit || len(lineage.ConflictingScopes) == 0 {
			candidate.limits = mergeLimits(cfg.TagDefaults, limits)
			if !explicit && len(lineage.InheritedFromScopes) > 0 {
				candidate.limits = mergeLimits(cfg.TagDefaults, cfg.Scopes[lineage.InheritedFromScopes[0]])
				candidate.inherited = lineage.InheritedFromScopes
			}
			candidate.explicit = explicit || len(candidate.inherited) > 0
			candidate.conflicts = lineage.ConflictingScopes
			if !candidate.explicit {
				continue
			}
			out = append(out, candidate)
		}
	}
	return out
}

func (r *Retention) groupPolicies(ctx context.Context, cfg RetentionConfig) ([]GroupPolicyStatus, error) {
	env, err := r.environment(ctx)
	if err != nil {
		return nil, err
	}
	return groupPoliciesFor(cfg, env), nil
}

func groupPoliciesFor(cfg RetentionConfig, env environment) []GroupPolicyStatus {
	ids := map[string]bool{}
	for id := range env.groups {
		ids[id] = true
	}
	for id := range cfg.GroupLineage {
		ids[id] = true
	}
	for scope := range cfg.Scopes {
		if strings.HasPrefix(scope, "group:") {
			ids[strings.TrimPrefix(scope, "group:")] = true
		}
	}
	out := make([]GroupPolicyStatus, 0, len(ids))
	for id := range ids {
		group, current := env.groups[id]
		members := group.Members
		if len(members) == 0 {
			var decoded []string
			_ = json.Unmarshal([]byte(id), &decoded)
			members = acceptedgroup.Normalize(decoded)
		}
		scope := acceptedgroup.Scope(members)
		lineage := cfg.GroupLineage[id]
		limits, explicit := cfg.Scopes[scope]
		inherited := false
		if !explicit && current && len(lineage.InheritedFromScopes) >= 1 && len(lineage.ConflictingScopes) == 0 {
			limits = cfg.Scopes[lineage.InheritedFromScopes[0]]
			inherited = true
		}
		row := GroupPolicyStatus{GroupKey: id, Members: members, Scope: scope,
			EffectiveLimits: mergeLimits(cfg.TagDefaults, limits), Current: current,
			Explicit: explicit, Inherited: inherited, InheritedFromScopes: lineage.InheritedFromScopes,
			ConflictingScopes: lineage.ConflictingScopes, Reason: lineage.Reason, MemberScopes: []GroupMemberScope{}, SourcePolicies: []GroupPolicySource{}}
		for _, sourceScope := range append(append([]string(nil), lineage.InheritedFromScopes...), lineage.ConflictingScopes...) {
			limits, exists := cfg.Scopes[sourceScope]
			if exists {
				row.SourcePolicies = append(row.SourcePolicies, GroupPolicySource{Scope: sourceScope, Limits: mergeLimits(cfg.TagDefaults, limits)})
			}
		}
		for _, member := range members {
			memberScope := "exact-tag:" + member
			memberLimits, configured := cfg.Scopes[memberScope]
			row.MemberScopes = append(row.MemberScopes, GroupMemberScope{Tag: member, Scope: memberScope,
				Configured: configured, Limits: mergeLimits(cfg.TagDefaults, memberLimits)})
		}
		out = append(out, row)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].GroupKey < out[j].GroupKey })
	return out
}

func (r *Retention) handleGroupPolicies(ctx context.Context, _ struct{}) (GroupPoliciesResponse, error) {
	env, err := r.environment(ctx)
	if err != nil {
		return GroupPoliciesResponse{}, err
	}
	return GroupPoliciesResponse{Policies: groupPoliciesFor(r.config(ctx), env), ResolutionErrors: append([]string(nil), env.groupErrors...)}, nil
}

// ReconcileAcceptedAliasGroups persists lineage, then synchronously re-runs
// full unique-object/media policy. Running full rather than assuming which
// scopes changed protects overlapping person/exact/group admissions. Failures
// are returned to the caller and also recorded for the storage diagnostics UI.
func (r *Retention) ReconcileAcceptedAliasGroups(ctx context.Context, before, after [][]string) (Plan, error) {
	r.groupMu.Lock()
	defer r.groupMu.Unlock()
	cfg := r.config(ctx)
	oldGroups := append([][]string(nil), before...)
	newGroups := append([][]string(nil), after...)
	for _, members := range newGroups {
		members = acceptedgroup.Normalize(members)
		if len(members) < 2 {
			continue
		}
		id := acceptedgroup.Key(members)
		sourceScopes := []string{}
		for _, old := range oldGroups {
			old = acceptedgroup.Normalize(old)
			if len(old) < 2 || acceptedgroup.Key(old) == id || !subsetOrSuperset(old, members) {
				continue
			}
			scope := acceptedgroup.Scope(old)
			if _, ok := cfg.Scopes[scope]; ok {
				sourceScopes = append(sourceScopes, scope)
			}
		}
		sort.Strings(sourceScopes)
		if len(sourceScopes) == 0 {
			continue
		}
		lineage := repository.GroupLineage{InheritedFromScopes: sourceScopes}
		first := cfg.Scopes[sourceScopes[0]]
		for _, scope := range sourceScopes[1:] {
			if !groupLimitsEqual(first, cfg.Scopes[scope]) {
				lineage.ConflictingScopes = append([]string(nil), sourceScopes...)
				lineage.Reason = "conflicting exact-member predecessor policies; group policy needs owner review"
				lineage.InheritedFromScopes = nil
				break
			}
		}
		if lineage.Reason == "" && len(sourceScopes) > 1 {
			lineage.Reason = "identical predecessor policies inherited; source scopes preserved"
		} else if lineage.Reason == "" {
			lineage.Reason = "exact-membership predecessor inherited; source scope preserved"
		}
		cfg.GroupLineage[id] = lineage
	}
	if err := r.saveConfig(ctx, cfg); err != nil {
		r.RecordRetentionDiagnostic(ctx, repository.RetentionDiagnostic{Kind: "accepted-group-policy", Reason: "lineage-save-failed", Detail: "alias state changed but group policy lineage could not be saved"})
		return Plan{}, err
	}
	plan, err := r.executeCurrent(ctx)
	if err != nil {
		r.RecordRetentionDiagnostic(ctx, repository.RetentionDiagnostic{Kind: "accepted-group-policy", Reason: "policy-reevaluation-failed", Detail: "alias state and raw evidence remain saved; group policy re-evaluation did not complete"})
		return plan, err
	}
	return plan, nil
}

func (r *Retention) AcceptedAliasGroupsChanged(ctx context.Context, before, after [][]string) error {
	_, err := r.ReconcileAcceptedAliasGroups(ctx, before, after)
	return err
}
