//go:build !nop2p

package swarm

import (
	"context"

	p2pswarm "nod3zer0/hyfae-v2/backend/pkg/v3/network/p2p/swarm"
)

// LivePeerPubs answers "whose address do I hold that hasn't expired" —
// accepted friends only (the accepted-friendship trust edge; a stranger's
// 10094 never enters this set), non-expired rows only (staleness is the
// record's, not the caller's to re-check). Order is the store's; limit
// caps the answer.
//
// Today's caller is the composition root's WebRTC candidate closure
// (ADR 0038): the who-has's p-tag list is a privacy surface — it names
// to the relays whom this node suspects holds a blob — so it is bounded
// to friends, which is also exactly the cohort trust model the NIP
// assumes. A nil store (the nop2p tier's announce-only stub never
// Provisioned one, and anything calling before Provision is answered by
// the module's inert state) answers empty rather than panicking: "I
// know nobody reachable" is a fact about this node, not a bug.
func (s *Swarm) LivePeerPubs(ctx context.Context, limit int) []string {
	s.mu.RLock()
	store := s.store
	s.mu.RUnlock()
	if store == nil || limit <= 0 {
		return nil
	}
	rows, err := p2pswarm.FriendPeerAddrs(ctx, store)
	if err != nil {
		return nil
	}
	var out []string
	for _, r := range rows {
		if r.NostrPub == "" {
			continue
		}
		out = append(out, r.NostrPub)
		if len(out) == limit {
			break
		}
	}
	return out
}
