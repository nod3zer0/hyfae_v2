package retention

import (
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/acceptedgroup"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

func TestAcceptedGroupMediaCaps_LeastRestrictiveOverlappingScope(t *testing.T) {
	members := []string{"music18", "tunes18"}
	group := acceptedgroup.Group{ID: acceptedgroup.Key(members), Members: members}
	payload := int64(100)
	media := repository.MediaObject{CID: "unique-media", SHA256: "sha", LogicalSize: payload, ActualBytes: &payload,
		References: []repository.MediaReference{{ReferenceID: "held-root", Author: "foreign", Tags: []string{"music18"}, AuthoredAt: 100}}}
	for _, test := range []struct {
		name       string
		groupLimit int64
		exactLimit int64
	}{
		{"strict-group-admitted-by-exact", 0, 1000},
		{"strict-exact-admitted-by-group", 1000, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := &Retention{now: func() time.Time { return time.Unix(200, 0) }}
			cfg := DefaultRetentionConfig()
			global := int64(100000)
			cfg.Global.MaxEvictableMediaBytes = &global
			cfg.Scopes[acceptedgroup.Scope(members)] = RetentionLimits{MaxEvictableMediaBytes: &test.groupLimit}
			cfg.Scopes["exact-tag:music18"] = RetentionLimits{MaxEvictableMediaBytes: &test.exactLimit}
			env := environment{groups: map[string]acceptedgroup.Group{group.ID: group}, followed: map[string]bool{}, subscribed: map[string]bool{}, activity: map[string]int64{}}
			plan := r.mediaPolicyFromSnapshot(repository.StorageSnapshot{Media: []repository.MediaObject{media}}, cfg, env)
			if len(plan.Selected) != 0 {
				t.Fatalf("one scope vetoed another admitting scope: %+v", plan.Selected)
			}
		})
	}
}

func TestAcceptedGroupResolverFailure_DoesNotInventGroupAdmission(t *testing.T) {
	env := environment{groups: map[string]acceptedgroup.Group{}}
	cfg := DefaultRetentionConfig()
	cfg.Scopes[acceptedgroup.Scope([]string{"a", "b"})] = RetentionLimits{MaxUniqueItems: new(0)}
	if got := groupCandidates([]string{"a"}, cfg, env); len(got) != 0 {
		t.Fatalf("unavailable group data invented admission: %+v", got)
	}
}
