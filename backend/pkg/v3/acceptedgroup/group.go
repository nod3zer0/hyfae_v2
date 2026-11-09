// Package acceptedgroup is the small composition-root adapter between the
// rating module's owner-approved alias graph and storage policy. It has no
// database, naming, moderation, or deletion authority of its own.
package acceptedgroup

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
)

// Resolver is implemented by rating.Rating. Accepted, locally removed,
// dismissed, and withdrawn decisions are resolved there, never re-derived here.
type Resolver interface {
	ResolveAliasGroup(context.Context, string) ([]string, error)
}

// CatalogResolver is the same rating authority's complete accepted catalogue.
// It keeps policy visible even when no object or media currently uses a group.
type CatalogResolver interface {
	Resolver
	ListAcceptedAliasGroups(context.Context) ([][]string, error)
}

// Group identifies exactly one accepted membership. Display names deliberately
// have no representation in this type.
type Group struct {
	ID      string
	Members []string
}

// Normalize returns the same normalized, sorted, duplicate-free membership
// array used by rating's accepted-group resolver.
func Normalize(members []string) []string {
	out := make([]string, 0, len(members))
	seen := make(map[string]struct{}, len(members))
	for _, member := range members {
		member = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(member), "#")))
		if member == "" {
			continue
		}
		if _, ok := seen[member]; ok {
			continue
		}
		seen[member] = struct{}{}
		out = append(out, member)
	}
	sort.Strings(out)
	return out
}

// Key is the canonical membership-array key. It is not a stable identity for
// an arbitrary merged or split group; changing membership changes the key.
func Key(members []string) string {
	encoded, _ := json.Marshal(Normalize(members))
	return string(encoded)
}

// Scope is the retention policy scope for an exact accepted membership.
func Scope(members []string) string { return "group:" + Key(members) }

// Resolve delegates acceptance/withdrawal semantics to the rating resolver and
// only adapts its result to storage's membership identity.
func Resolve(ctx context.Context, resolver Resolver, exactTag string) (Group, error) {
	members, err := resolver.ResolveAliasGroup(ctx, exactTag)
	if err != nil {
		return Group{}, err
	}
	members = Normalize(members)
	if len(members) == 0 {
		members = Normalize([]string{exactTag})
	}
	return Group{ID: Key(members), Members: members}, nil
}
