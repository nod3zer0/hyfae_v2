package demoseed

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
)

// The network map consumes ordinary persisted kind-3 and NIP-65 rows. Keep
// the social chapter's second hop and peer relay edges present after a cold
// boot; none of these rows relies on the seed process's in-memory engines.
func TestSeededGraphIncludesTwoHopPeopleAndSharedRelayEdges(t *testing.T) {
	demo, _ := seedAndBoot(t)
	ctx := context.Background()

	for _, tc := range []struct {
		follower string
		followed []string
	}{
		{"art", []string{"bee", "hal"}},
		{"fay", []string{"ivy", "jo"}},
		{"dee", []string{"kit", "liv"}},
	} {
		got, err := demo.store.Follows().List(ctx, castPubkey(t, tc.follower))
		if err != nil {
			t.Fatalf("list %s follows: %v", tc.follower, err)
		}
		for _, name := range tc.followed {
			want := castPubkey(t, name)
			if !slices.Contains(got, want) {
				t.Errorf("%s's stored kind-3 list does not contain %s: %v", tc.follower, name, got)
			}
		}
	}

	for _, name := range []string{"art", "fay", "dee"} {
		relays, err := demo.store.NodeRelayLists().List(ctx, castPubkey(t, name))
		if err != nil {
			t.Fatalf("list %s relay advertisements: %v", name, err)
		}
		if len(relays) != 1 || relays[0].RelayID != unreachableRelayID {
			t.Errorf("%s relay advertisements = %+v, want the pinned deterministic relay", name, relays)
		}
	}

	out, err := demo.eng.Handle(ctx, "rendezvous", "graph", []byte(`{}`))
	if err != nil {
		t.Fatalf("rendezvous.graph: %v", err)
	}
	var graph struct {
		People []struct {
			Pubkey string `json:"pubkey"`
		} `json:"people"`
		Relays []struct {
			URL   string   `json:"url"`
			Users []string `json:"users"`
		} `json:"relays"`
	}
	if err := json.Unmarshal(out, &graph); err != nil {
		t.Fatalf("decode rendezvous.graph: %v", err)
	}
	people := make(map[string]bool, len(graph.People))
	for _, person := range graph.People {
		people[person.Pubkey] = true
	}
	for _, name := range []string{"art", "fay", "dee", "bee", "hal", "ivy", "jo", "kit", "liv"} {
		if !people[castPubkey(t, name)] {
			t.Errorf("rendezvous.graph people omit two-hop fixture %s", name)
		}
	}
	var sharedRelayUsers []string
	for _, relay := range graph.Relays {
		if relay.URL == unreachableRelayID {
			sharedRelayUsers = relay.Users
		}
	}
	for _, name := range []string{"art", "fay", "dee"} {
		if !slices.Contains(sharedRelayUsers, castPubkey(t, name)) {
			t.Errorf("shared relay users omit %s: %v", name, sharedRelayUsers)
		}
	}
}
