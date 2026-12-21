package retention

import (
	"context"
	"sort"
	"strings"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

type mediaState struct {
	media     repository.MediaObject
	bytes     int64
	key       string
	tier      string
	active    bool
	newest    int64
	admitting []string
}

func mediaBytes(object repository.MediaObject) int64 {
	if object.ActualBytes != nil {
		return *object.ActualBytes
	}
	return object.LogicalSize
}

func mediaKey(object repository.MediaObject) string {
	if object.CID != "" {
		return object.CID
	}
	return "sha256:" + object.SHA256
}

func mediaStateFor(object repository.MediaObject, env environment, now int64) mediaState {
	state := mediaState{media: object, bytes: mediaBytes(object), key: mediaKey(object)}
	state.tier, state.active = tierLRUOutsideActive, false
	// Object subscriptions (the objects feature): a subscribed media
	// hash protects its own blob, even with no held reference left —
	// the subscription is on the bytes, not on any post carrying them.
	if env.subscribedObjects["sha256:"+object.SHA256] {
		state.active = true
		state.tier = tierOldActive
		if object.LastAccess >= now-int64(ActiveInterestWindow.Seconds()) {
			state.tier = tierNewestActive
		}
		return state
	}
	for _, ref := range object.References {
		active := env.followed[ref.Author]
		for _, tag := range ref.Tags {
			if env.subscribed[tag] {
				active = true
			}
		}
		if !active {
			if state.tier == tierLRUOutsideActive && ref.AuthoredAt > 0 {
				state.tier = tierInactiveRare
			}
			continue
		}
		state.active = true
		state.tier = tierOldActive
		if ref.AuthoredAt >= now-int64(ActiveInterestWindow.Seconds()) {
			state.tier = tierNewestActive
		}
		if ref.AuthoredAt > state.newest {
			state.newest = ref.AuthoredAt
		}
	}
	return state
}

func mediaEvictionBefore(a, b mediaState) bool {
	rank := map[string]int{tierLRUOutsideActive: 0, tierInactiveRare: 1, tierOldActive: 2, tierNewestActive: 3}
	if rank[a.tier] != rank[b.tier] {
		return rank[a.tier] < rank[b.tier]
	}
	if a.media.LastAccess != b.media.LastAccess {
		return a.media.LastAccess < b.media.LastAccess
	}
	if a.newest != b.newest {
		return a.newest < b.newest
	}
	return a.key < b.key
}

func explicitMediaScopes(state mediaState, cfg RetentionConfig, env environment) []struct {
	name  string
	limit int64
} {
	out := []struct {
		name  string
		limit int64
	}{}
	seen := map[string]bool{}
	for _, ref := range state.media.References {
		scopes := []string{"person:" + ref.Author}
		for _, tag := range ref.Tags {
			scopes = append(scopes, "exact-tag:"+tag)
		}
		for _, scope := range scopes {
			limits, ok := cfg.Scopes[scope]
			if !ok || seen[scope] {
				continue
			}
			seen[scope] = true
			base := cfg.PersonDefaults
			if strings.HasPrefix(scope, "exact-tag:") {
				base = cfg.TagDefaults
			}
			effective := mergeLimits(base, limits)
			if effective.MaxEvictableMediaBytes != nil {
				limit := *effective.MaxEvictableMediaBytes
				if limit < 0 {
					limit = 0
				}
				out = append(out, struct {
					name  string
					limit int64
				}{scope, limit})
			}
		}
	}
	for _, ref := range state.media.References {
		for _, group := range groupCandidates(ref.Tags, cfg, env) {
			if seen[group.name] || group.limits.MaxEvictableMediaBytes == nil {
				continue
			}
			seen[group.name] = true
			limit := *group.limits.MaxEvictableMediaBytes
			if limit < 0 {
				limit = 0
			}
			out = append(out, struct {
				name  string
				limit int64
			}{group.name, limit})
		}
	}
	return out
}

func mediaEviction(state mediaState, scope string, global bool) repository.MediaEviction {
	if global {
		scope = "global"
	}
	return repository.MediaEviction{CID: state.media.CID, SHA256: state.media.SHA256, Bytes: state.bytes, Tier: state.tier, Scope: scope}
}

func (r *Retention) mediaPolicyFromSnapshot(snapshot repository.StorageSnapshot, cfg RetentionConfig, env environment) repository.MediaPolicyPlan {
	cfg = repository.NormalizeRetentionConfig(cfg)
	states := make([]mediaState, 0, len(snapshot.Media))
	byKey := map[string]int{}
	seenSHA := map[string]bool{}
	var current int64
	for _, object := range snapshot.Media {
		if object.Pinned {
			continue
		}
		state := mediaStateFor(object, env, r.now().Unix())
		if object.SHA256 != "" && seenSHA[object.SHA256] {
			continue
		}
		if _, ok := byKey[state.key]; ok {
			continue
		}
		if object.SHA256 != "" {
			seenSHA[object.SHA256] = true
		}
		byKey[state.key] = len(states)
		states = append(states, state)
		current += state.bytes
	}
	plan := repository.MediaPolicyPlan{CurrentUniqueBytes: current, TargetUniqueBytes: current, Selected: []repository.MediaEviction{}}
	selected := map[string]repository.MediaEviction{}
	// Scoped caps are non-additive partitions. A media object survives a strict
	// scope when another explicitly configured admitting scope retains it.
	scoped := map[string][]int{}
	limits := map[string]int64{}
	for i, state := range states {
		for _, scope := range explicitMediaScopes(state, cfg, env) {
			scoped[scope.name] = append(scoped[scope.name], i)
			limits[scope.name] = scope.limit
		}
	}
	admitting := map[int][]string{}
	for scope, indexes := range scoped {
		sort.SliceStable(indexes, func(i, j int) bool { return mediaEvictionBefore(states[indexes[j]], states[indexes[i]]) })
		var used int64
		for _, index := range indexes {
			if used+states[index].bytes <= limits[scope] {
				used += states[index].bytes
				admitting[index] = append(admitting[index], scope)
			}
		}
	}
	for scope, indexes := range scoped {
		var used int64
		for _, index := range indexes {
			used += states[index].bytes
		}
		if used <= limits[scope] {
			continue
		}
		remaining := used
		sort.SliceStable(indexes, func(i, j int) bool { return mediaEvictionBefore(states[indexes[i]], states[indexes[j]]) })
		for _, index := range indexes {
			if remaining <= limits[scope] {
				break
			}
			if len(admitting[index]) > 0 {
				continue
			}
			item := mediaEviction(states[index], scope, false)
			if _, exists := selected[states[index].key]; !exists {
				selected[states[index].key] = item
			}
			remaining -= states[index].bytes
		}
	}
	// Unlike content defaults, the global media cap is always a unique physical
	// ceiling, even when an explicit scoped cap admits an object.
	globalLimit := current
	if cfg.Global.MaxEvictableMediaBytes != nil {
		globalLimit = *cfg.Global.MaxEvictableMediaBytes
		if globalLimit < 0 {
			globalLimit = 0
		}
	}
	// The combined event+media cap is an outer ceiling: media alone may not
	// consume more than it, and the content planner receives what remains.
	if cfg.Global.MaxEvictableBytes != nil && *cfg.Global.MaxEvictableBytes < globalLimit {
		globalLimit = *cfg.Global.MaxEvictableBytes
		if globalLimit < 0 {
			globalLimit = 0
		}
	}
	plan.TargetUniqueBytes = globalLimit
	if current > globalLimit {
		remaining := current
		order := make([]int, len(states))
		for i := range states {
			order[i] = i
		}
		sort.SliceStable(order, func(i, j int) bool { return mediaEvictionBefore(states[order[i]], states[order[j]]) })
		for _, index := range order {
			if remaining <= globalLimit {
				break
			}
			item := mediaEviction(states[index], "global", true)
			if _, exists := selected[states[index].key]; !exists {
				selected[states[index].key] = item
			}
			remaining -= states[index].bytes
		}
	}
	for _, item := range selected {
		plan.Selected = append(plan.Selected, item)
	}
	sort.SliceStable(plan.Selected, func(i, j int) bool {
		rank := map[string]int{tierLRUOutsideActive: 0, tierInactiveRare: 1, tierOldActive: 2, tierNewestActive: 3}
		if rank[plan.Selected[i].Tier] != rank[plan.Selected[j].Tier] {
			return rank[plan.Selected[i].Tier] < rank[plan.Selected[j].Tier]
		}
		if plan.Selected[i].CID != plan.Selected[j].CID {
			return plan.Selected[i].CID < plan.Selected[j].CID
		}
		return plan.Selected[i].SHA256 < plan.Selected[j].SHA256
	})
	for _, item := range plan.Selected {
		plan.ExcessUniqueBytes += item.Bytes
	}
	return plan
}

func (r *Retention) MediaPolicy(ctx context.Context) (repository.MediaPolicyPlan, error) {
	r.admissionMu.Lock()
	defer r.admissionMu.Unlock()
	env, err := r.environment(ctx)
	if err != nil {
		return repository.MediaPolicyPlan{}, err
	}
	return r.mediaPolicyFromSnapshot(env.snapshot, r.config(ctx), env), nil
}

func (r *Retention) AdmitMedia(ctx context.Context, admission repository.MediaAdmission) (repository.AdmissionDecision, error) {
	r.admissionMu.Lock()
	defer r.admissionMu.Unlock()
	env, err := r.environment(ctx)
	if err != nil {
		return repository.AdmissionDecision{}, err
	}
	object := repository.MediaObject{SHA256: admission.SHA256, CID: admission.CID, LogicalSize: admission.Size, LastAccess: r.now().Unix()}
	if admission.Author != "" || len(admission.Tags) > 0 {
		object.References = []repository.MediaReference{{Author: admission.Author, Tags: append([]string{}, admission.Tags...), AuthoredAt: admission.AuthoredAt}}
	}
	env.snapshot.Media = append(env.snapshot.Media, object)
	plan := r.mediaPolicyFromSnapshot(env.snapshot, r.config(ctx), env)
	key := mediaKey(object)
	decision := repository.AdmissionDecision{Allowed: true, SelectedMedia: []repository.MediaEviction{}}
	for _, selected := range plan.Selected {
		if mediaKey(repository.MediaObject{CID: selected.CID, SHA256: selected.SHA256}) == key || (admission.SHA256 != "" && selected.SHA256 == admission.SHA256) {
			decision.Allowed = false
			decision.Transient = admission.Purpose == repository.AdmissionExplicit
			decision.Reason = "evictable-media-byte-cap"
			decision.Scope = selected.Scope
			continue
		}
		decision.SelectedMedia = append(decision.SelectedMedia, selected)
	}
	if !decision.Allowed {
		r.RecordRetentionDiagnostic(ctx, repository.RetentionDiagnostic{Kind: "retain-skip", ObjectID: mediaKey(object), Scope: decision.Scope,
			Reason: decision.Reason, Detail: StatusDetail(admission.Purpose), CreatedAt: r.now().Unix()})
	}
	return decision, nil
}
