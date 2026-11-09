package rating

import (
	"context"
	"sort"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

// SetAliasGroupChangeHook installs a narrow composition-root notification for
// accepted-membership changes. It is not used for declarations, suggestions,
// display changes, or dismissed evidence that leaves membership unchanged.
func (r *Rating) SetAliasGroupChangeHook(hook func(context.Context, [][]string, [][]string) error) {
	r.mu.Lock()
	r.aliasGroupHook = hook
	r.mu.Unlock()
}

func aliasPairTags(st state, ctx context.Context, ids []string) []string {
	tags := []string{}
	for _, id := range ids {
		if declaration, err := st.ratings.AliasDeclaration(ctx, id); err == nil {
			tags = append(tags, declaration.TagA, declaration.TagB)
		}
	}
	return tags
}

// ListAcceptedAliasGroups is the storage-policy catalogue view of the same
// accepted resolver. It never includes dismissed, removed, or withdrawn edges.
func (r *Rating) ListAcceptedAliasGroups(ctx context.Context) ([][]string, error) {
	decls, err := r.snapshot().ratings.ListAliasDeclarations(ctx)
	if err != nil {
		return nil, err
	}
	groups := aliasGroups(decls, nil, nil, nil, nil)
	out := make([][]string, 0, len(groups))
	for _, group := range groups {
		out = append(out, append([]string(nil), group.Members...))
	}
	return out, nil
}

func groupsTouching(decls []repository.TagAlias, tags []string) [][]string {
	touched := map[string]bool{}
	for _, tag := range tags {
		touched[tag] = true
	}
	groups := aliasGroups(decls, nil, nil, nil, touched)
	out := make([][]string, 0, len(groups))
	for _, group := range groups {
		out = append(out, append([]string(nil), group.Members...))
	}
	sort.Slice(out, func(i, j int) bool { return aliasGroupKey(out[i]) < aliasGroupKey(out[j]) })
	return out
}

func (r *Rating) currentGroupsTouching(ctx context.Context, tags []string) ([][]string, error) {
	decls, err := r.snapshot().ratings.ListAliasDeclarations(ctx)
	if err != nil {
		return nil, err
	}
	return groupsTouching(decls, tags), nil
}

func notifyGroupMembershipChanged(ctx context.Context, hook func(context.Context, [][]string, [][]string) error, before, after [][]string) error {
	if hook == nil {
		return nil
	}
	memberships := func(groups [][]string) []string {
		keys := make([]string, 0, len(groups))
		for _, members := range groups {
			keys = append(keys, aliasGroupKey(members))
		}
		sort.Strings(keys)
		return keys
	}
	oldKeys, newKeys := memberships(before), memberships(after)
	if len(oldKeys) == len(newKeys) {
		same := true
		for i := range oldKeys {
			same = same && oldKeys[i] == newKeys[i]
		}
		if same {
			return nil
		}
	}
	return hook(ctx, before, after)
}

func (r *Rating) aliasMembershipChanged(ctx context.Context, before [][]string, tags ...string) error {
	after, err := r.currentGroupsTouching(ctx, tags)
	if err != nil {
		return err
	}
	r.mu.RLock()
	hook := r.aliasGroupHook
	r.mu.RUnlock()
	return notifyGroupMembershipChanged(ctx, hook, before, after)
}
