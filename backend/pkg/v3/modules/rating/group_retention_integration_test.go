//go:build !js

package rating_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/acceptedgroup"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	rating "nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
	retention "nod3zer0/hyfae-v2/backend/pkg/v3/modules/retention"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

func setAnyRetentionScope(t *testing.T, u *user, scope string, limits retention.RetentionLimits) {
	t.Helper()
	var response retention.SetResponse
	u.handle(t, "retention", "set", retention.SetRequest{Scope: scope, Limits: &limits}, &response)
	if response.Status == "pending-confirmation" {
		u.handle(t, "retention", "apply", retention.ApplyRequest{PlanID: response.Plan.PlanID, Confirm: true}, &retention.Plan{})
	}
}

func TestAcceptedGroupRetention_MergeSplitAndPolicyConflicts(t *testing.T) {
	u, _ := newGroupStorageUser(t, enginetest.NewRecordingNet())
	ab := declareTestAlias(t, u, "a18", "b18")
	declareTestAlias(t, u, "c18", "d18")
	setGroupLimits(t, u, []string{"a18", "b18"}, retention.RetentionLimits{MaxUniqueItems: new(10)})
	setGroupLimits(t, u, []string{"c18", "d18"}, retention.RetentionLimits{MaxUniqueItems: new(20)})
	bridge := declareTestAlias(t, u, "b18", "c18")
	policy := groupPolicy(t, u, []string{"a18", "b18", "c18", "d18"})
	if policy.Explicit || policy.Inherited || len(policy.ConflictingScopes) != 2 {
		t.Fatalf("lexical winner or silent merge: %+v", policy)
	}
	var current retention.GetResponse
	u.handle(t, "retention", "get", struct{}{}, &current)
	if _, ok := current.Config.Scopes[acceptedgroup.Scope([]string{"a18", "b18"})]; !ok {
		t.Fatal("old exact-member settings erased by merge")
	}
	if _, ok := current.Config.Scopes[acceptedgroup.Scope([]string{"c18", "d18"})]; !ok {
		t.Fatal("second exact-member settings erased by merge")
	}
	u.handle(t, "rating", "removeAliases", rating.AliasPairActionRequest{EventIDs: []string{bridge.Alias.EventID}}, nil)
	left := groupPolicy(t, u, []string{"a18", "b18"})
	right := groupPolicy(t, u, []string{"c18", "d18"})
	if !left.Explicit || !right.Explicit || !left.Current || !right.Current {
		t.Fatal("original exact-member scopes were not preserved through split")
	}
	// Preserve accepted/dismissed evidence even after the old groups have split.
	u.handle(t, "rating", "removeAliases", rating.AliasPairActionRequest{EventIDs: []string{ab.Alias.EventID}}, nil)
	if _, err := u.store.Ratings().AliasDeclaration(context.Background(), ab.Alias.EventID); err != nil {
		t.Fatal("regrouping erased signed alias evidence")
	}
}

func TestAcceptedGroupRetention_SinglePredecessorInheritedAcrossSplit(t *testing.T) {
	u, _ := newGroupStorageUser(t, enginetest.NewRecordingNet())
	declareTestAlias(t, u, "left18", "middle18")
	bridge := declareTestAlias(t, u, "middle18", "right18")
	declareTestAlias(t, u, "right18", "outer18")
	setGroupLimits(t, u, []string{"left18", "middle18", "outer18", "right18"}, retention.RetentionLimits{MaxUniqueItems: new(15)})
	u.handle(t, "rating", "removeAliases", rating.AliasPairActionRequest{EventIDs: []string{bridge.Alias.EventID}}, nil)
	for _, members := range [][]string{{"left18", "middle18"}, {"outer18", "right18"}} {
		policy := groupPolicy(t, u, members)
		if !policy.Inherited || policy.Explicit || len(policy.ConflictingScopes) != 0 {
			t.Fatalf("single predecessor was not inherited explicitly and transparently: %+v", policy)
		}
		if len(policy.MemberScopes) != 2 || policy.MemberScopes[0].Tag == policy.MemberScopes[1].Tag {
			t.Fatalf("exact-member settings not inspectable: %+v", policy)
		}
	}
}

func TestAcceptedGroupRetention_LeastRestrictivePersonExactAndGroup(t *testing.T) {
	u, _ := newGroupStorageUser(t, enginetest.NewRecordingNet())
	declareTestAlias(t, u, "music18", "tunes18")
	group := []string{"music18", "tunes18"}
	setGroupLimits(t, u, group, retention.RetentionLimits{MaxUniqueItems: new(0)})
	setAnyRetentionScope(t, u, "exact-tag:music18", retention.RetentionLimits{MaxUniqueItems: new(2)})
	groupNote(t, u, "admitted-by-exact", []string{"music18"})
	isolated := network.Note{ID: "isolated-by-group", Kind: 1, Content: "capped", Timestamp: time.Unix(100, 0), Tags: []string{"tunes18"},
		Author: social.Contact{Node: social.NewNode("foreign-author", "")}}
	if err := u.store.Notes().Save(context.Background(), isolated); !errors.Is(err, repository.ErrRetentionLimit) {
		t.Fatalf("zero group cap failed to refuse an isolated member with no admitting scope: %v", err)
	}
	if !noteExistsGroup(u, "admitted-by-exact") {
		t.Fatal("strict group vetoed explicit exact-tag admission")
	}

	setGroupLimits(t, u, group, retention.RetentionLimits{MaxUniqueItems: new(10)})
	setAnyRetentionScope(t, u, "exact-tag:music18", retention.RetentionLimits{MaxUniqueItems: new(0)})
	groupNote(t, u, "admitted-by-permissive-group", []string{"music18"})
	if !noteExistsGroup(u, "admitted-by-permissive-group") {
		t.Fatal("strict exact-tag scope vetoed permissive group")
	}

	setGroupLimits(t, u, group, retention.RetentionLimits{MaxAuthoredAgeSeconds: new(int64(24 * 60 * 60))})
	setAnyRetentionScope(t, u, "person:foreign-author", retention.RetentionLimits{MaxAuthoredAgeSeconds: new(int64(90 * 24 * 60 * 60))})
	old := network.Note{ID: "old-but-person-admitted", Kind: 1, Content: "old", Timestamp: time.Now().Add(-48 * time.Hour), Tags: []string{"tunes18"},
		Author: social.Contact{Node: social.NewNode("foreign-author", "")}}
	if err := u.store.Notes().Save(context.Background(), old); err != nil {
		t.Fatalf("permissive person did not admit old object: %v", err)
	}
	var preview retention.Plan
	u.handle(t, "retention", "preview", retention.SetRequest{}, &preview)
	if preview.UniqueCandidateCount != 0 {
		t.Fatalf("stored least-restrictive-admission object became eviction candidate: %+v", preview.Selected)
	}
}

func noteExistsGroup(u *user, id string) bool {
	_, err := u.store.Notes().Get(context.Background(), id)
	return err == nil
}
