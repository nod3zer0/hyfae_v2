package retention

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/acceptedgroup"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

const (
	tierOrphanRebuildable = "orphan-unreferenced-rebuildable"
	tierLRUOutsideActive  = "least-recently-used-outside-active-interest"
	tierInactiveRare      = "older-inactive-rare-scope"
	tierOldActive         = "old-active-content"
	tierNewestActive      = "newest-active-subscription-window"
)

type environment struct {
	snapshot   repository.StorageSnapshot
	interests  []repository.ActiveInterest
	followed   map[string]bool
	subscribed map[string]bool
	// subscribedObjects carries the object subscriptions (the objects
	// feature) keyed by the LogicalObject scope form — "url:<value>",
	// "sha256:<value>" — so admission treats a subscribed link or media
	// hash exactly like a subscribed tag.
	subscribedObjects map[string]bool
	activity          map[string]int64
	groups            map[string]acceptedgroup.Group
	groupErrors       []string
}

type objectState struct {
	object repository.LogicalObject
	active bool
	tier   string
}

type evaluation struct {
	plan        Plan
	objects     []repository.LogicalObject
	orphans     []repository.OrphanAnnotation
	rebuildable []string
	environment environment
}

func (r *Retention) environment(ctx context.Context) (environment, error) {
	accountingStore, ok := any(r.store).(repository.StorageAccountingStore)
	if !ok || accountingStore.StorageAccounting() == nil {
		return environment{}, fmt.Errorf("retention: storage accounting unavailable")
	}
	snapshot, err := accountingStore.StorageAccounting().Snapshot(ctx, repository.AccountingScope{SelfPubkey: r.self, DataDir: r.dataDir})
	if err != nil {
		return environment{}, fmt.Errorf("retention: storage snapshot: %w", err)
	}
	env := environment{snapshot: snapshot, followed: map[string]bool{}, subscribed: map[string]bool{}, subscribedObjects: map[string]bool{}, activity: map[string]int64{}}
	follows, err := r.follows.List(ctx, r.self)
	if err != nil {
		return environment{}, fmt.Errorf("retention: list follows: %w", err)
	}
	for _, person := range follows {
		env.followed[person] = true
		env.activity["person:"+person] = r.now().Unix()
	}
	r.resolveEnvironmentGroups(ctx, &env)
	if r.retentionStore != nil {
		env.interests, err = r.retentionStore.ListActiveInterests(ctx)
		if err != nil {
			return environment{}, fmt.Errorf("retention: active interests: %w", err)
		}
		for _, interest := range env.interests {
			if interest.Kind == "exact-tag" && interest.Subscribed {
				env.subscribed[interest.Value] = true
			}
			if interest.Subscribed && (interest.Kind == "url" || interest.Kind == "sha256") && interest.Value != "" {
				env.subscribedObjects[interest.Kind+":"+interest.Value] = true
			}
			env.activity[interest.Scope] = interest.LastActivity
		}
	}
	return env, nil
}

func mergeLimits(layers ...RetentionLimits) RetentionLimits {
	var out RetentionLimits
	for _, layer := range layers {
		if layer.MaxAuthoredAgeSeconds != nil {
			out.MaxAuthoredAgeSeconds = layer.MaxAuthoredAgeSeconds
		}
		if layer.MaxUniqueItems != nil {
			out.MaxUniqueItems = layer.MaxUniqueItems
		}
		if layer.MaxEvictableMediaBytes != nil {
			out.MaxEvictableMediaBytes = layer.MaxEvictableMediaBytes
		}
		if layer.MaxEvictableBytes != nil {
			out.MaxEvictableBytes = layer.MaxEvictableBytes
		}
	}
	return out
}

func ageAdmits(limits RetentionLimits, authoredAt int64, now time.Time) bool {
	if limits.MaxAuthoredAgeSeconds == nil {
		return true
	}
	age := *limits.MaxAuthoredAgeSeconds
	if age <= 0 {
		return false
	}
	return authoredAt >= now.Add(-time.Duration(age)*time.Second).Unix()
}

func objectTier(object repository.LogicalObject, followed map[string]bool, subscribed map[string]bool, subscribedObjects map[string]bool, activity map[string]int64, now time.Time) (string, bool) {
	active := followed[object.Author]
	scopes := []string{"person:" + object.Author}
	for _, tag := range object.Tags {
		if subscribed[tag] {
			active = true
		}
		scopes = append(scopes, "exact-tag:"+tag)
	}
	// Object subscriptions (the objects feature): a note carrying a
	// subscribed link or media hash is active content exactly like a
	// subscribed tag's, and its object scopes ride the same activity
	// window math.
	for _, scope := range object.Objects {
		if subscribedObjects[scope] {
			active = true
		}
		scopes = append(scopes, scope)
	}
	newest := false
	if active {
		newest = object.AuthoredAt >= now.Add(-ActiveInterestWindow).Unix()
		for _, scope := range scopes {
			if activity[scope] > 0 && object.AuthoredAt >= time.Unix(activity[scope], 0).Add(-ActiveInterestWindow).Unix() && object.AuthoredAt >= now.Add(-ActiveInterestWindow).Unix() {
				newest = true
			}
		}
	}
	if newest {
		return tierNewestActive, true
	}
	if active {
		return tierOldActive, true
	}
	if object.LastAccess > 0 {
		return tierInactiveRare, false
	}
	for _, scope := range scopes {
		if activity[scope] > 0 {
			return tierInactiveRare, false
		}
	}
	return tierLRUOutsideActive, false
}

func higherRetentionPriority(a, b objectState) bool {
	rank := map[string]int{tierLRUOutsideActive: 0, tierInactiveRare: 1, tierOldActive: 2, tierNewestActive: 3}
	if rank[a.tier] != rank[b.tier] {
		return rank[a.tier] > rank[b.tier]
	}
	if a.object.AuthoredAt != b.object.AuthoredAt {
		return a.object.AuthoredAt > b.object.AuthoredAt
	}
	if a.object.LastAccess != b.object.LastAccess {
		return a.object.LastAccess > b.object.LastAccess
	}
	return a.object.ObjectID < b.object.ObjectID
}

func higherEvictionPriority(a, b Candidate) bool {
	rank := map[string]int{tierOrphanRebuildable: 0, tierLRUOutsideActive: 1, tierInactiveRare: 2, tierOldActive: 3, tierNewestActive: 4}
	if rank[a.Tier] != rank[b.Tier] {
		return rank[a.Tier] < rank[b.Tier]
	}
	if a.AuthoredAt != b.AuthoredAt {
		return a.AuthoredAt < b.AuthoredAt
	}
	return a.ObjectID < b.ObjectID
}

// applyGlobalTotalCap spends the combined byte ceiling on media first, then
// evicts retained signed content by the existing retention priority. Objects
// already removed by age/count policy are not charged a second time.
func applyGlobalTotalCap(plan *Plan, cfg RetentionConfig, states []objectState, admissions map[string][]string, media repository.MediaPolicyPlan) {
	if cfg.Global.MaxEvictableBytes == nil {
		return
	}
	limit := *cfg.Global.MaxEvictableBytes
	if limit < 0 {
		limit = 0
	}
	retainedMedia := media.CurrentUniqueBytes - media.ExcessUniqueBytes
	contentBudget := limit - retainedMedia
	if contentBudget < 0 {
		contentBudget = 0
	}
	candidates := make([]Candidate, 0, len(states))
	var remaining int64
	for _, state := range states {
		object := state.object
		if object.Protected || len(admissions[object.ObjectID]) == 0 {
			continue
		}
		bytes := object.ContentBytes
		if bytes < 0 {
			bytes = 0
		}
		remaining += bytes
		candidates = append(candidates, Candidate{
			ObjectID: object.ObjectID, Kind: object.Kind, Author: object.Author, Tags: object.Tags,
			AuthoredAt: object.AuthoredAt, Tier: state.tier, LikelyRefetch: state.active,
			Bytes: bytes, ControllingScopes: admissions[object.ObjectID],
		})
	}
	if remaining <= contentBudget {
		return
	}
	sort.SliceStable(candidates, func(i, j int) bool { return higherEvictionPriority(candidates[i], candidates[j]) })
	selected := map[string]bool{}
	for _, candidate := range candidates {
		if remaining <= contentBudget {
			break
		}
		selected[candidate.ObjectID] = true
		remaining -= candidate.Bytes
	}
	reported := plan.Reported[:0]
	for _, candidate := range plan.Reported {
		if !selected[candidate.ObjectID] {
			reported = append(reported, candidate)
			continue
		}
		candidate.Status = "selected"
		candidate.Reason = "global-combined-evictable-byte-cap"
		candidate.ControllingScopes = nil
		plan.Selected = append(plan.Selected, candidate)
	}
	plan.Reported = reported
	for i := range plan.Scopes {
		if plan.Scopes[i].Scope == "global" {
			plan.Scopes[i].OutOfCap = true
			plan.Scopes[i].Status = "over-limit"
		}
	}
}

func scopesFor(state objectState, cfg RetentionConfig, env environment) []struct {
	name     string
	limits   RetentionLimits
	explicit bool
} {
	explicit := []struct {
		name     string
		limits   RetentionLimits
		explicit bool
	}{}
	candidates := []string{"person:" + state.object.Author}
	kindDefault := cfg.PersonDefaults
	for _, tag := range state.object.Tags {
		candidates = append(candidates, "exact-tag:"+tag)
	}
	// Object scopes (the objects feature): a configured per-object
	// limit rides the same explicit-candidate walk as the tag scopes.
	candidates = append(candidates, state.object.Objects...)
	seen := map[string]bool{}
	for _, scope := range candidates {
		policy, found := cfg.Scopes[scope]
		if !found || seen[scope] {
			continue
		}
		seen[scope] = true
		base := kindDefault
		if strings.HasPrefix(scope, "exact-tag:") || strings.HasPrefix(scope, "url:") || strings.HasPrefix(scope, "sha256:") {
			base = cfg.TagDefaults
		}
		explicit = append(explicit, struct {
			name     string
			limits   RetentionLimits
			explicit bool
		}{scope, mergeLimits(base, policy), true})
	}
	for _, group := range groupCandidates(state.object.Tags, cfg, env) {
		if seen[group.name] {
			continue
		}
		seen[group.name] = true
		explicit = append(explicit, struct {
			name     string
			limits   RetentionLimits
			explicit bool
		}{group.name, group.limits, true})
	}
	if len(explicit) > 0 {
		return explicit
	}
	defaults := []struct {
		name     string
		limits   RetentionLimits
		explicit bool
	}{}
	if env.followed[state.object.Author] {
		defaults = append(defaults, struct {
			name     string
			limits   RetentionLimits
			explicit bool
		}{"person:" + state.object.Author, mergeLimits(cfg.Global, cfg.PersonDefaults), false})
	}
	for _, tag := range state.object.Tags {
		if env.subscribed[tag] {
			defaults = append(defaults, struct {
				name     string
				limits   RetentionLimits
				explicit bool
			}{"exact-tag:" + tag, mergeLimits(cfg.Global, cfg.TagDefaults), false})
		}
	}
	// Object subscriptions (the objects feature): a subscribed object's
	// carriers admit under its own scope, merged over the tag defaults'
	// base.
	for _, scope := range state.object.Objects {
		if !env.subscribedObjects[scope] {
			continue
		}
		defaults = append(defaults, struct {
			name     string
			limits   RetentionLimits
			explicit bool
		}{scope, mergeLimits(cfg.Global, cfg.TagDefaults), false})
	}
	if len(defaults) > 0 {
		return defaults
	}
	return []struct {
		name     string
		limits   RetentionLimits
		explicit bool
	}{{name: "global", limits: cfg.Global}}
}

func (r *Retention) evaluate(ctx context.Context, cfg RetentionConfig, suppliedID string) (evaluation, error) {
	r.planMu.Lock()
	defer r.planMu.Unlock()
	env, err := r.environment(ctx)
	if err != nil {
		return evaluation{}, err
	}
	return r.evaluateEnvironment(cfg, suppliedID, env), nil
}

func (r *Retention) evaluateEnvironment(cfg RetentionConfig, suppliedID string, env environment) evaluation {
	cfg = repository.NormalizeRetentionConfig(cfg)
	id := suppliedID
	if id == "" {
		id = planID(cfg)
	}
	plan := Plan{PlanID: id, Status: "prepared-but-unapplied", PreparedAt: r.now().Unix(), ProposedConfig: cfg,
		Selected: []Candidate{}, Removed: []Candidate{}, Reported: []Candidate{}, RetainSkips: []repository.RetainSkip{}, Scopes: []ScopeStatus{}, MediaSelected: []repository.MediaEviction{}}
	for _, tag := range env.groupErrors {
		plan.RetainSkips = append(plan.RetainSkips, repository.RetainSkip{ObjectID: "tag:" + tag, Kind: "accepted-group-resolution", Reason: "accepted-group-resolution-failed; exact-tag admission used", Scope: "exact-tag:" + tag, Status: "exact-tag-fallback"})
	}
	states := make([]objectState, 0, len(env.snapshot.LogicalObjects))
	byID := map[string]repository.LogicalObject{}
	scopeStates := map[string][]objectState{}
	limitsByScope := map[string]RetentionLimits{}
	explicitByScope := map[string]bool{}
	admissions := map[string][]string{}
	expiredOrphans := map[string]bool{}
	for _, orphan := range env.snapshot.Orphans {
		if !orphan.Protected && orphan.MissingRoot && r.now().Sub(time.Unix(orphan.AuthoredAt, 0)) >= OrphanMinimumAge {
			expiredOrphans[fmt.Sprintf("%s:%d", orphan.SourceTable, orphan.RowID)] = true
		}
	}
	for _, object := range env.snapshot.LogicalObjects {
		if expiredOrphans[fmt.Sprintf("%s:%d", object.SourceTable, object.RowID)] {
			continue
		}
		state := objectState{object: object}
		state.tier, state.active = objectTier(object, env.followed, env.subscribed, env.subscribedObjects, env.activity, r.now())
		states = append(states, state)
		byID[object.ObjectID] = object
		if object.Protected {
			continue
		}
		for _, scope := range scopesFor(state, cfg, env) {
			scopeStates[scope.name] = append(scopeStates[scope.name], state)
			limitsByScope[scope.name] = scope.limits
			explicitByScope[scope.name] = explicitByScope[scope.name] || scope.explicit
		}
	}
	// Each applicable scope runs its own unique count. The union of admitting
	// scopes is retained; a stricter overlapping scope can never veto it.
	for scope, objects := range scopeStates {
		limits := limitsByScope[scope]
		sort.SliceStable(objects, func(i, j int) bool { return higherRetentionPriority(objects[i], objects[j]) })
		used := 0
		status := ScopeStatus{Scope: scope, Kind: scopeKind(scope), Explicit: explicitByScope[scope], Limits: limits, UniqueItems: len(objects), Status: "admitting"}
		for _, state := range objects {
			if state.object.Protected {
				continue
			}
			status.EligibleItems++
			allowed := ageAdmits(limits, state.object.AuthoredAt, r.now())
			if allowed && limits.MaxUniqueItems != nil {
				allowed = used < *limits.MaxUniqueItems
				if allowed {
					used++
				}
			} else if allowed {
				used++
			}
			if allowed {
				admissions[state.object.ObjectID] = append(admissions[state.object.ObjectID], scope)
				status.RetainedItems++
			} else {
				status.OutOfCap = true
				status.Status = "over-limit"
			}
		}
		plan.Scopes = append(plan.Scopes, status)
	}
	seenScopes := map[string]bool{}
	for _, status := range plan.Scopes {
		seenScopes[status.Scope] = true
	}
	ensureScope := func(scope string, limits RetentionLimits, explicit bool) {
		if seenScopes[scope] {
			return
		}
		seenScopes[scope] = true
		plan.Scopes = append(plan.Scopes, ScopeStatus{Scope: scope, Kind: scopeKind(scope), Explicit: explicit, Limits: limits, Status: "admitting"})
	}
	ensureScope("global", cfg.Global, false)
	ensureScope("default:person", mergeLimits(cfg.Global, cfg.PersonDefaults), false)
	ensureScope("default:exact-tag", mergeLimits(cfg.Global, cfg.TagDefaults), false)
	for scope, configured := range cfg.Scopes {
		base := cfg.PersonDefaults
		if strings.HasPrefix(scope, "exact-tag:") || strings.HasPrefix(scope, "group:") {
			base = cfg.TagDefaults
		}
		ensureScope(scope, mergeLimits(base, configured), true)
	}
	for _, state := range states {
		object := state.object
		candidate := Candidate{ObjectID: object.ObjectID, Kind: object.Kind, Author: object.Author, Tags: object.Tags,
			AuthoredAt: object.AuthoredAt, Tier: state.tier, LikelyRefetch: state.active, Protected: object.Protected,
			Bytes: object.ContentBytes, ControllingScopes: admissions[object.ObjectID]}
		if object.Protected {
			candidate.Status, candidate.Reason = "reported", "protected-outside-cache-budget"
			plan.Reported = append(plan.Reported, candidate)
			continue
		}
		if len(admissions[object.ObjectID]) > 0 {
			candidate.Status = "reported"
			candidate.Reason = "retained-by-least-restrictive-applicable-scope"
			plan.Reported = append(plan.Reported, candidate)
			continue
		}
		for _, applicable := range scopesFor(state, cfg, env) {
			candidate.ControllingScopes = append(candidate.ControllingScopes, applicable.name)
		}
		candidate.Status, candidate.Reason = "selected", "authored-age-or-unique-count"
		if len(scopeStates) == 0 {
			candidate.Reason = "global-cache-limit"
		}
		plan.Selected = append(plan.Selected, candidate)
	}
	for _, orphan := range env.snapshot.Orphans {
		if orphan.Protected || !orphan.MissingRoot || r.now().Sub(time.Unix(orphan.AuthoredAt, 0)) < OrphanMinimumAge {
			continue
		}
		plan.Selected = append(plan.Selected, Candidate{ObjectID: "annotation:" + orphan.Kind + ":" + orphan.ReferenceID, Kind: orphan.Kind,
			Author: orphan.Author, AuthoredAt: orphan.AuthoredAt, Status: "selected", Reason: "orphan-expired-missing-local-root",
			Tier: tierOrphanRebuildable, Bytes: orphan.LogicalBytes})
	}
	overContent := len(plan.Selected) > 0
	if overContent {
		for _, artifact := range env.snapshot.Rebuildable {
			if artifact.ObjectCount == 0 {
				continue
			}
			candidate := Candidate{ObjectID: "rebuildable:" + artifact.Kind, Kind: artifact.Kind,
				Reason: "rebuildable-before-retained-content", Tier: tierOrphanRebuildable}
			if artifact.Kind == "notes_fts" || artifact.Kind == "wiki_revisions_fts" {
				candidate.Status = "reported"
				candidate.Reason = "external-content-index-remains-synchronized-by-source-triggers"
				plan.Reported = append(plan.Reported, candidate)
				continue
			}
			candidate.Status = "selected"
			plan.Selected = append(plan.Selected, candidate)
		}
	}
	media := r.mediaPolicyFromSnapshot(env.snapshot, cfg, env)
	plan.CurrentEvictableMediaBytes, plan.TargetEvictableMediaBytes = media.CurrentUniqueBytes, media.TargetUniqueBytes
	plan.ExcessEvictableMediaBytes, plan.MediaSelected = media.ExcessUniqueBytes, media.Selected
	applyGlobalTotalCap(&plan, cfg, states, admissions, media)
	for i := range plan.Scopes {
		status := &plan.Scopes[i]
		if strings.HasPrefix(status.Scope, "default:") {
			status.MediaAttribution = "not-a-specific-attribution-row"
			continue
		}
		seenMedia := map[string]bool{}
		var mediaUsage int64
		for _, object := range env.snapshot.Media {
			if object.Pinned {
				continue
			}
			key := object.SHA256
			if key == "" {
				key = object.CID
			}
			if seenMedia[key] {
				continue
			}
			matches := status.Scope == "global"
			for _, ref := range object.References {
				if status.Scope == "person:"+ref.Author {
					matches = true
				}
				for _, tag := range ref.Tags {
					if status.Scope == "exact-tag:"+tag {
						matches = true
					}
				}
				if strings.HasPrefix(status.Scope, "group:") {
					for _, candidate := range groupCandidates(ref.Tags, cfg, env) {
						if candidate.name == status.Scope {
							matches = true
						}
					}
				}
			}
			if matches {
				seenMedia[key] = true
				mediaUsage += mediaBytes(object)
			}
		}
		status.EvictableMediaBytes = &mediaUsage
		status.MediaAttribution = "unique-evictable-non-additive"
		if status.Limits.MaxEvictableMediaBytes != nil && mediaUsage > *status.Limits.MaxEvictableMediaBytes {
			status.OutOfCap = true
			status.Status = "over-limit"
		}
	}
	for _, item := range media.Selected {
		plan.Selected = append(plan.Selected, Candidate{ObjectID: "media:" + item.CID, Kind: "media", Status: "selected",
			Reason: "evictable-media-byte-cap", Tier: item.Tier, Bytes: item.Bytes, ControllingScopes: []string{item.Scope}})
	}
	sort.SliceStable(plan.Selected, func(i, j int) bool { return higherEvictionPriority(plan.Selected[i], plan.Selected[j]) })
	sort.SliceStable(plan.Scopes, func(i, j int) bool { return plan.Scopes[i].Scope < plan.Scopes[j].Scope })
	plan.UniqueCandidateCount = uniqueSelectionCount(plan.Selected)
	plan.ExcessUniqueItems = 0
	for _, selected := range plan.Selected {
		if selected.Kind != "media" && !strings.HasPrefix(selected.Kind, "rebuildable") && !strings.HasPrefix(selected.ObjectID, "rebuildable:") && selected.Tier != tierOrphanRebuildable {
			plan.ExcessUniqueItems++
		}
	}
	plan.RequiresConfirmation = len(plan.Selected) > 0
	if len(media.Selected) > 0 {
		plan.MediaState = "selected-not-applied"
	} else {
		plan.MediaState = "within-cap"
	}
	out := evaluation{plan: plan, environment: env}
	if overContent {
		for _, selected := range plan.Selected {
			if object, ok := byID[selected.ObjectID]; ok && !object.Protected {
				out.objects = append(out.objects, object)
			}
		}
		for _, orphan := range env.snapshot.Orphans {
			if !orphan.Protected && orphan.MissingRoot && r.now().Sub(time.Unix(orphan.AuthoredAt, 0)) >= OrphanMinimumAge {
				out.orphans = append(out.orphans, orphan)
			}
		}
		for _, artifact := range env.snapshot.Rebuildable {
			if artifact.ObjectCount > 0 && artifact.Kind != "notes_fts" && artifact.Kind != "wiki_revisions_fts" {
				out.rebuildable = append(out.rebuildable, artifact.Kind)
			}
		}
	}
	return out
}

func uniqueSelectionCount(selected []Candidate) int {
	seen := map[string]bool{}
	for _, item := range selected {
		seen[item.ObjectID] = true
	}
	return len(seen)
}

func scopeKind(scope string) string {
	if strings.HasPrefix(scope, "group:") {
		return "accepted-group"
	}
	if scope == "default:person" {
		return "person-default"
	}
	if scope == "default:exact-tag" {
		return "exact-tag-default"
	}
	if strings.HasPrefix(scope, "person:") {
		return "person"
	}
	if strings.HasPrefix(scope, "exact-tag:") {
		return "exact-tag"
	}
	if strings.HasPrefix(scope, "url:") {
		return "url"
	}
	if strings.HasPrefix(scope, "sha256:") {
		return "sha256"
	}
	return "global"
}

func (r *Retention) buildPlan(ctx context.Context, cfg RetentionConfig, suppliedID string) (Plan, error) {
	evaluation, err := r.evaluate(ctx, cfg, suppliedID)
	return evaluation.plan, err
}

func (r *Retention) executeCurrent(ctx context.Context) (Plan, error) {
	evaluation, err := r.evaluate(ctx, r.config(ctx), "")
	if err != nil {
		return Plan{}, err
	}
	plan := evaluation.plan
	pendingContent := len(evaluation.objects) + len(evaluation.orphans) + len(evaluation.rebuildable)
	if pendingContent > 0 && r.retentionStore == nil {
		plan.Status = "pending-repository"
		return plan, nil
	}
	if pendingContent > 0 {
		execution, err := r.retentionStore.ApplyEvictions(ctx, r.self, evaluation.objects, evaluation.orphans, evaluation.rebuildable)
		if err != nil {
			return plan, err
		}
		plan.Execution = execution
	}
	removedIDs := map[string]bool{}
	for _, id := range plan.Execution.RemovedObjectIDs {
		removedIDs[id] = true
	}
	for _, candidate := range plan.Selected {
		if candidate.Kind == "media" || !removedIDs[candidate.ObjectID] {
			continue
		}
		candidate.Status = "removed"
		candidate.Reason = "confirmed-or-automatic-retention-pass"
		plan.Removed = append(plan.Removed, candidate)
	}
	plan.MediaState = "within-cap"
	if len(plan.MediaSelected) > 0 {
		r.mediaMu.RLock()
		enforcer := r.mediaEnforcer
		r.mediaMu.RUnlock()
		if enforcer == nil {
			plan.MediaState = "pending-media-enforcer"
		} else {
			removed, err := enforcer(ctx)
			if err != nil {
				plan.MediaState = "partial"
				return plan, fmt.Errorf("retention: media cleanup: %w", err)
			}
			plan.MediaRemovedBytes = removed
			plan.MediaState = "applied"
			for _, candidate := range plan.Selected {
				if candidate.Kind == "media" {
					candidate.Status = "removed"
					plan.Removed = append(plan.Removed, candidate)
				}
			}
		}
	}
	plan.Status = "applied"
	if plan.Execution.SkippedProtected > 0 || plan.MediaState == "pending-media-enforcer" {
		plan.Status = "partial"
	}
	return plan, nil
}

func (r *Retention) AdmitNote(ctx context.Context, note network.Note, purpose repository.AdmissionPurpose) (repository.AdmissionDecision, error) {
	exists := false
	if _, err := r.notes.Get(ctx, note.ID); err == nil {
		exists = true
	}
	object := repository.LogicalObject{ObjectID: fmt.Sprintf("note:kind-%d:%s", note.Kind, note.ID), Kind: fmt.Sprintf("note:kind-%d", note.Kind),
		Author: note.Author.Node.Pubkey, Tags: append([]string{}, note.Tags...), AuthoredAt: note.Timestamp.Unix(), ContentBytes: int64(len(note.Content))}
	// Object memberships (the objects feature): the note's link
	// objects and attachment hashes ride the admission as scopes, so a
	// subscribed object's carriers admit like a subscribed tag's.
	for _, link := range note.URLs {
		object.Objects = append(object.Objects, "url:"+link)
	}
	for _, attachment := range note.Media {
		if attachment.SHA256 != "" {
			object.Objects = append(object.Objects, "sha256:"+attachment.SHA256)
		}
	}
	return r.admitLogicalObject(ctx, object, exists, purpose)
}

func (r *Retention) admitLogicalObject(ctx context.Context, object repository.LogicalObject, exists bool, purpose repository.AdmissionPurpose) (repository.AdmissionDecision, error) {
	r.admissionMu.Lock()
	defer r.admissionMu.Unlock()
	if object.Author == r.self || exists {
		return repository.AdmissionDecision{Allowed: true}, nil
	}
	// The serving plane's claim source (ticket 12): an author this
	// node's serve-read has observed is content this node volunteered
	// to hold and serve. The retention's scopes name what the reader's
	// own interests cover; the serve-read's authors are the service's
	// inventory, and refusing their storage at the admission gate
	// destroyed the serve-read's whole value - the claimant ingested
	// the post, the retention refused the row, and every later replay
	// re-ran the same refusal. The observed set is the admission's
	// spare tier, not a scope: the served author's content is retained
	// outside the reader-interest budgets.
	if observed := r.observedSet(); len(observed) > 0 {
		if _, isObserved := observed[object.Author]; isObserved {
			return repository.AdmissionDecision{Allowed: true}, nil
		}
	}
	// Build against the actual shared snapshot with the prospective object added.
	accountingStore, ok := any(r.store).(repository.StorageAccountingStore)
	if !ok {
		return repository.AdmissionDecision{}, fmt.Errorf("retention: admission snapshot unavailable")
	}
	snapshot, err := accountingStore.StorageAccounting().Snapshot(ctx, repository.AccountingScope{SelfPubkey: r.self, DataDir: r.dataDir})
	if err != nil {
		return repository.AdmissionDecision{}, err
	}
	snapshot.LogicalObjects = append(snapshot.LogicalObjects, object)
	evaluation, err := r.evaluateWithSnapshot(ctx, r.config(ctx), snapshot, "")
	if err != nil {
		return repository.AdmissionDecision{}, err
	}
	candidateSelected := false
	reason, controllingScope := "cache-limit", ""
	for _, selected := range evaluation.plan.Selected {
		if selected.ObjectID == object.ObjectID {
			candidateSelected = true
			reason = selected.Reason
			if len(selected.ControllingScopes) > 0 {
				controllingScope = selected.ControllingScopes[0]
			}
			break
		}
	}
	if candidateSelected {
		r.RecordRetentionDiagnostic(ctx, repository.RetentionDiagnostic{Kind: "retain-skip", ObjectID: object.ObjectID, Scope: controllingScope, Reason: reason, Detail: StatusDetail(purpose), CreatedAt: r.now().Unix()})
		return repository.AdmissionDecision{Allowed: false, Transient: purpose == repository.AdmissionExplicit, Reason: reason, Scope: controllingScope}, nil
	}
	// Make space before the caller's Save. No new object is deleted here.
	if len(evaluation.objects) > 0 {
		if r.retentionStore == nil {
			return repository.AdmissionDecision{}, fmt.Errorf("retention: enforcement repository unavailable")
		}
		if _, err := r.retentionStore.ApplyEvictions(ctx, r.self, evaluation.objects, nil, nil); err != nil {
			return repository.AdmissionDecision{}, err
		}
	}
	return repository.AdmissionDecision{Allowed: true}, nil
}

// evaluateWithSnapshot shares evaluate's full policy path while allowing an
// as-yet unsaved admission candidate into the same unique-object inventory.
func (r *Retention) evaluateWithSnapshot(ctx context.Context, cfg RetentionConfig, snapshot repository.StorageSnapshot, suppliedID string) (evaluation, error) {
	base, err := r.environment(ctx)
	if err != nil {
		return evaluation{}, err
	}
	base.snapshot = snapshot
	return r.evaluateEnvironment(cfg, suppliedID, base), nil
}

func StatusDetail(purpose repository.AdmissionPurpose) string {
	if purpose == repository.AdmissionExplicit {
		return "explicit-transient-not-kept"
	}
	return "background-retain-skip"
}

func (r *Retention) StoreTransientNote(note network.Note, reason string) bool {
	r.transientMu.Lock()
	defer r.transientMu.Unlock()
	now := r.now()
	for id, item := range r.transient {
		if !item.expires.After(now) {
			delete(r.transient, id)
		}
	}
	if len(r.transient) >= maxTransientNotes {
		var oldestID string
		var oldest time.Time
		for id, item := range r.transient {
			if oldestID == "" || item.expires.Before(oldest) {
				oldestID, oldest = id, item.expires
			}
		}
		delete(r.transient, oldestID)
	}
	r.transient[note.ID] = transientNote{note: note, reason: reason, expires: now.Add(repository.TransientNoteExpiry), sequence: uint64(now.UnixNano())}
	return true
}
func (r *Retention) TransientNote(id string) (network.Note, string, bool) {
	r.transientMu.Lock()
	defer r.transientMu.Unlock()
	item, ok := r.transient[id]
	if !ok || !item.expires.After(r.now()) {
		delete(r.transient, id)
		return network.Note{}, "", false
	}
	return item.note, item.reason, true
}
func (r *Retention) purgeTransient(now time.Time) {
	r.transientMu.Lock()
	defer r.transientMu.Unlock()
	for id, item := range r.transient {
		if !item.expires.After(now) {
			delete(r.transient, id)
		}
	}
}

func (r *Retention) RecordRetentionDiagnostic(ctx context.Context, d repository.RetentionDiagnostic) {
	if d.CreatedAt == 0 {
		d.CreatedAt = r.now().Unix()
	}
	key := fmt.Sprintf("%s\x00%s\x00%s", d.Kind, d.ObjectID, d.Reason)
	r.diagnosticMu.Lock()
	if previous, ok := r.diagnosticKeys[key]; ok && r.now().Sub(previous) < time.Minute {
		r.diagnosticMu.Unlock()
		return
	}
	r.diagnosticKeys[key] = r.now()
	d.ID = int64(len(r.diagnostics) + 1)
	r.diagnostics = append([]repository.RetentionDiagnostic{d}, r.diagnostics...)
	if len(r.diagnostics) > 500 {
		r.diagnostics = r.diagnostics[:500]
	}
	r.diagnosticMu.Unlock()
	if r.retentionStore != nil {
		_ = r.retentionStore.RecordDiagnostic(ctx, d)
	}
}
func (r *Retention) localDiagnostics(limit int) []repository.RetentionDiagnostic {
	r.diagnosticMu.Lock()
	defer r.diagnosticMu.Unlock()
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	if len(r.diagnostics) < limit {
		limit = len(r.diagnostics)
	}
	return append([]repository.RetentionDiagnostic{}, r.diagnostics[:limit]...)
}
func mergeDiagnostics(primary, fallback []repository.RetentionDiagnostic, limit int) []repository.RetentionDiagnostic {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	seen := map[string]bool{}
	out := make([]repository.RetentionDiagnostic, 0, limit)
	for _, group := range [][]repository.RetentionDiagnostic{primary, fallback} {
		for _, d := range group {
			key := fmt.Sprintf("%s\x00%s\x00%s\x00%d", d.Kind, d.ObjectID, d.Reason, d.CreatedAt)
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, d)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].CreatedAt != out[j].CreatedAt {
			return out[i].CreatedAt > out[j].CreatedAt
		}
		return out[i].ID > out[j].ID
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

func (r *Retention) SetMediaEnforcer(enforcer func(context.Context) (int64, error)) {
	r.mediaMu.Lock()
	r.mediaEnforcer = enforcer
	r.mediaMu.Unlock()
}
