//go:build !nop2p

package swarm

import (
	"context"
)

// LivePeerPubs answers "whose address do I hold that hasn't expired" —
// accepted friends only (the friend_request join is the trust edge; a
// stranger's 10094 never enters this set), non-expired rows only (the
// SQL's expires_at predicate; staleness is the record's, not the
// caller's to re-check). Order is the store's; limit caps the answer.
//
// Today's caller is the composition root's WebRTC candidate closure
// (ADR 0038): the who-has's p-tag list is a privacy surface — it names
// to the relays whom this node suspects holds a blob — so it is bounded
// to friends, which is also exactly the cohort trust model the NIP
// assumes. A nil database (the nop2p tier's announce-only stub never
// Provisioned one, and anything calling before Provision is answered by
// the module's inert state) answers empty rather than panicking: "I
// know nobody reachable" is a fact about this node, not a bug.
func (s *Swarm) LivePeerPubs(ctx context.Context, limit int) []string {
	s.mu.RLock()
	db := s.db
	s.mu.RUnlock()
	if db == nil || limit <= 0 {
		return nil
	}
	rows, err := db.Q.GetFriendAddrs(ctx)
	if err != nil {
		return nil
	}
	var out []string
	seen := make(map[string]bool, len(rows))
	for _, r := range rows {
		if r.NostrPub == "" || seen[r.NostrPub] {
			continue
		}
		seen[r.NostrPub] = true
		out = append(out, r.NostrPub)
		if len(out) == limit {
			break
		}
	}
	return out
}
