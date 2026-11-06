//go:build !nop2p

package swarm

import "context"

// LivePeerPubs answers "which followed author's address do I hold that has
// not expired", preserving store order and applying limit after empty keys
// are skipped. The p-tag list is a privacy surface, so the public follow
// graph supplies its cohort. A nil or unprovisioned store answers empty.
func (s *Swarm) LivePeerPubs(ctx context.Context, limit int) []string {
	s.mu.RLock()
	store := s.store
	self := s.self
	s.mu.RUnlock()
	if store == nil || limit <= 0 {
		return nil
	}
	rows, err := store.P2P().ListPeerAddrsLive(ctx)
	if err != nil {
		return nil
	}
	followed, err := store.Follows().List(ctx, self)
	if err != nil {
		return nil
	}
	followedSet := make(map[string]struct{}, len(followed))
	for _, pubkey := range followed {
		followedSet[pubkey] = struct{}{}
	}
	var out []string
	for _, r := range rows {
		if _, ok := followedSet[r.NostrPub]; !ok {
			continue
		}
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
