package network

import (
	"context"
	"testing"
	"time"
)

func TestBackfill_TagWantsExpandAllAcceptedMembersAndPreserveFilters(t *testing.T) {
	var published []Note
	queue := NewDeliveryQueueFunc(func(note Note) error {
		published = append(published, note)
		return nil
	})
	store := NewNoteStore(10)
	b := NewBackfill(nil, store, store, contact("self"), queue)
	expandedCalls := 0
	b.SetTagExpander(func(_ context.Context, tag string) ([]string, error) {
		expandedCalls++
		if tag == "go" {
			tags := []string{"go", "golang"}
			for i := range 120 {
				tags = append(tags, "go-variant-"+time.Unix(int64(i), 0).Format("150405"))
			}
			return tags, nil
		}
		return []string{tag}, nil
	})
	since := time.Unix(100, 0)
	until := time.Unix(200, 0)
	b.emitWant(WantList{Handle: "query-identity", Authors: []string{"author"}, Kinds: []int{1, 1111},
		RefEvents: []string{"event"}, RefPubkeys: []string{"person"}, Tags: []string{"go"},
		Since: since, Until: until, Limit: 23})
	if len(published) != 3 {
		t.Fatalf("large group emitted %d wants, want 3 bounded requests", len(published))
	}
	allTags := map[string]bool{}
	for i, note := range published {
		want, ok := ParseWantList(note)
		if !ok {
			t.Fatalf("want %d not parseable", i)
		}
		if len(want.Tags) > maxAliasTagsPerWant {
			t.Fatalf("oversized tag filter: %d", len(want.Tags))
		}
		if len(want.Authors) != 1 || want.Authors[0] != "author" || len(want.Kinds) != 2 ||
			len(want.RefEvents) != 1 || len(want.RefPubkeys) != 1 ||
			!want.Since.Equal(since) || !want.Until.Equal(until) || want.Limit != 23 {
			t.Fatalf("non-tag filters changed: %+v", want)
		}
		if i == 0 && want.Handle != "query-identity" {
			t.Fatalf("original query identity changed: %q", want.Handle)
		}
		for _, tag := range want.Tags {
			if allTags[tag] {
				t.Fatalf("duplicate member %q across split wants", tag)
			}
			allTags[tag] = true
		}
	}
	if len(allTags) != 122 || !allTags["go"] || !allTags["golang"] || expandedCalls != 1 {
		t.Fatalf("member loss or unexpected expansion: %d tags, %d resolver calls", len(allTags), expandedCalls)
	}
}

func TestBackfill_NonTagWantIsNotExpanded(t *testing.T) {
	var published []Note
	queue := NewDeliveryQueueFunc(func(note Note) error {
		published = append(published, note)
		return nil
	})
	store := NewNoteStore(10)
	b := NewBackfill(nil, store, store, contact("self"), queue)
	b.SetTagExpander(func(context.Context, string) ([]string, error) {
		t.Fatal("non-tag want invoked tag resolver")
		return nil, nil
	})
	b.emitWant(WantList{Handle: "non-tag", Query: "literal search", Kinds: []int{1}})
	if len(published) != 1 {
		t.Fatalf("non-tag want count = %d", len(published))
	}
	want, ok := ParseWantList(published[0])
	if !ok || want.Query != "literal search" || len(want.Tags) != 0 || want.Handle != "non-tag" {
		t.Fatalf("non-tag request broadened: %+v", want)
	}
}
