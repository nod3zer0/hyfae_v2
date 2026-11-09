package engine

import (
	"context"
	"fmt"
	"testing"

	"github.com/nbd-wtf/go-nostr"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
)

type aliasFilterModule struct{}

func (aliasFilterModule) HyfaeModule() module.ModuleInfo { return module.ModuleInfo{ID: "rating"} }
func (aliasFilterModule) ResolveAliasGroup(_ context.Context, tag string) ([]string, error) {
	if tag != "go" {
		return []string{tag}, nil
	}
	group := []string{"go", "golang"}
	for i := range 110 {
		group = append(group, fmt.Sprintf("go-%03d", i))
	}
	return group, nil
}

func TestSubscriptionTagFilters_PreserveOtherLettersAndSplitAcceptedMembers(t *testing.T) {
	e := &Engine{instances: map[string]module.Module{"rating": aliasFilterModule{}}}
	got := e.expandAcceptedTagFilters(nostr.TagMap{"t": {"go"}, "p": {"person"}, "e": {"event"}})
	if len(got) != 3 {
		t.Fatalf("filter split into %d alternatives, want 3", len(got))
	}
	seen := map[string]bool{}
	for _, alternative := range got {
		if len(alternative["t"]) > maxAliasTagsPerFilter {
			t.Fatalf("oversized tag filter: %d", len(alternative["t"]))
		}
		if len(alternative["p"]) != 1 || alternative["p"][0] != "person" || alternative["e"][0] != "event" {
			t.Fatalf("non-tag filter changed: %v", alternative)
		}
		for _, tag := range alternative["t"] {
			seen[tag] = true
		}
	}
	if len(seen) != 112 {
		t.Fatalf("filter dropped or duplicated members: %d", len(seen))
	}
}

func TestSubscriptionTagFilters_NonTagAndUnaliasedRemainLiteral(t *testing.T) {
	e := &Engine{instances: map[string]module.Module{"rating": aliasFilterModule{}}}
	nonTag := nostr.TagMap{"p": {"person"}}
	got := e.expandAcceptedTagFilters(nonTag)
	if len(got) != 1 || len(got[0]["p"]) != 1 || len(got[0]["t"]) != 0 {
		t.Fatalf("non-tag filter broadened: %v", got)
	}
	got = e.expandAcceptedTagFilters(nostr.TagMap{"t": {"rust"}})
	if len(got) != 1 || len(got[0]["t"]) != 1 || got[0]["t"][0] != "rust" {
		t.Fatalf("unaliased filter changed: %v", got)
	}
}
