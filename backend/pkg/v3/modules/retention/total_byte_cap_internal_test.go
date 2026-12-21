package retention

import (
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

func TestCombinedByteCapCountsMediaAndEventContent(t *testing.T) {
	limit := int64(1300)
	cfg := DefaultRetentionConfig()
	cfg.Global.MaxEvictableBytes = &limit
	env := environment{snapshot: repository.StorageSnapshot{
		LogicalObjects: []repository.LogicalObject{
			{ObjectID: "note:kind-1:old", Kind: "note:kind-1", Author: "old", ContentBytes: 600, AuthoredAt: 100},
			{ObjectID: "note:kind-1:new", Kind: "note:kind-1", Author: "new", ContentBytes: 600, AuthoredAt: 200},
			{ObjectID: "note:kind-1:protected", Kind: "note:kind-1", Author: "self", ContentBytes: 5000, AuthoredAt: 50, Protected: true},
		},
		Media: []repository.MediaObject{
			{SHA256: "media", LogicalSize: 700},
			{SHA256: "pinned", LogicalSize: 5000, Pinned: true},
		},
	}}
	r := &Retention{self: "self", now: func() time.Time { return time.Unix(1000, 0) }}
	plan := r.evaluateEnvironment(cfg, "", env).plan
	selected := map[string]Candidate{}
	for _, candidate := range plan.Selected {
		selected[candidate.ObjectID] = candidate
	}
	if selected["note:kind-1:old"].Reason != "global-combined-evictable-byte-cap" {
		t.Fatalf("old note was not evicted by combined media+event cap: %+v", plan.Selected)
	}
	if _, found := selected["note:kind-1:new"]; found {
		t.Fatal("newest note did not fit the 600-byte remainder")
	}
	if _, found := selected["note:kind-1:protected"]; found {
		t.Fatal("protected note entered combined cache eviction")
	}
	if len(plan.MediaSelected) != 0 {
		t.Fatalf("700-byte media fits the 1300-byte combined cap: %+v", plan.MediaSelected)
	}
}

func TestZeroCombinedByteCapEvictsOnlyUnprotectedCache(t *testing.T) {
	limit := int64(0)
	cfg := DefaultRetentionConfig()
	cfg.Global.MaxEvictableBytes = &limit
	env := environment{snapshot: repository.StorageSnapshot{
		LogicalObjects: []repository.LogicalObject{
			{ObjectID: "note:kind-1:cache", Kind: "note:kind-1", ContentBytes: 100, AuthoredAt: 100},
			{ObjectID: "note:kind-1:protected", Kind: "note:kind-1", ContentBytes: 100, AuthoredAt: 100, Protected: true},
		},
		Media: []repository.MediaObject{{SHA256: "media", LogicalSize: 100}},
	}}
	r := &Retention{self: "self", now: func() time.Time { return time.Unix(1000, 0) }}
	plan := r.evaluateEnvironment(cfg, "", env).plan
	if len(plan.MediaSelected) != 1 {
		t.Fatalf("zero combined cap did not evict media: %+v", plan.MediaSelected)
	}
	cacheSelected := false
	for _, candidate := range plan.Selected {
		if candidate.ObjectID == "note:kind-1:cache" {
			cacheSelected = true
		}
		if candidate.Protected {
			t.Fatalf("protected content entered eviction: %+v", candidate)
		}
	}
	if !cacheSelected {
		t.Fatalf("zero combined cap selected = %+v", plan.Selected)
	}
	if len(plan.Reported) != 1 || !plan.Reported[0].Protected {
		t.Fatalf("protected content was not preserved: %+v", plan.Reported)
	}
}
