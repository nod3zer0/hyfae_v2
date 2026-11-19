package rendezvous

import (
	"context"
	"fmt"
	"slices"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// maxRelayListAskAuthors bounds one peer-relay-list ask. A peer can only
// name a bounded set of authors it is actually trying to reach; unbounded
// author lists would let a single op turn into an oversized wire event.
const maxRelayListAskAuthors = 16

// requestRelayLists publishes the peer-discovery half of relay-list lookup.
//
// The direct relay REQ in handleRelayListFetch is the fast path, but it only
// works while the target's relay is reachable. This ask is the fallback: peers
// that already hold the target's kind:10002 answer with a Have naming its id,
// and the requester fetches the author-signed event verbatim. No new wire kind
// is needed: a relay-list ask is just a WantList with Kinds=[10002] and the
// target author.
func (r *Rendezvous) requestRelayLists(_ context.Context, authors []string) error {
	if r.self == "" {
		return fmt.Errorf("rendezvous: no identity configured")
	}
	if r.queue == nil {
		return fmt.Errorf("rendezvous: no delivery queue configured")
	}
	if r.signer == nil {
		return fmt.Errorf("rendezvous: no signer configured")
	}

	authors = dedupeAuthors(authors)
	if len(authors) == 0 {
		return nil
	}
	if len(authors) > maxRelayListAskAuthors {
		authors = authors[:maxRelayListAskAuthors]
	}

	want := network.WantList{
		Authors: authors,
		Kinds:   []int{KindRelayList},
	}
	want.Handle = newHandle()
	note, err := network.SignNote(r.signer, want.ToNote(social.Contact{Node: social.NewNode(r.self, "")}))
	if err != nil {
		return err
	}
	r.recorder().RecordEmitted("discovery")
	// Same handoff rule as wantlist.broadcast: Enqueue's immediate attempt
	// can block on an unreachable relay, and this call is best-effort.
	go r.queue.Enqueue(note)
	return nil
}

func dedupeAuthors(authors []string) []string {
	out := make([]string, 0, len(authors))
	seen := make(map[string]struct{}, len(authors))
	for _, author := range authors {
		if author == "" {
			continue
		}
		if _, dup := seen[author]; dup {
			continue
		}
		seen[author] = struct{}{}
		out = append(out, author)
	}
	slices.Sort(out)
	return out
}
