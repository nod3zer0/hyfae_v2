package swarm

import (
	"context"
	"encoding/json"
	"time"

	"github.com/libp2p/go-libp2p/core/peer"
	ma "github.com/multiformats/go-multiaddr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

// UpsertPeerAddrFromPost fills in a peer's dialable libp2p multiaddr from
// one of their posts (see the "p2p" imeta field parsed at ingest time), but
// only as a fallback when we don't already know a PeerID for them — a post
// can be backfilled/historical, so its embedded info may be stale by the
// time it's ingested, and must never clobber a fresher live address from
// another source. Stops being consulted at all once any address, from
// either source, exists — that address's own periodic re-announcement/TTL
// then takes over.
func UpsertPeerAddrFromPost(ctx context.Context, store repository.Store, nostrPub, multiaddr string) {
	if multiaddr == "" {
		return
	}
	if existing, err := store.P2P().GetPeerAddr(ctx, nostrPub); err == nil && existing.PeerID != "" {
		return
	}

	addr, err := ma.NewMultiaddr(multiaddr)
	if err != nil {
		return
	}
	info, err := peer.AddrInfoFromP2pAddr(addr)
	if err != nil {
		return
	}
	addrs := make([]string, len(info.Addrs))
	for i, a := range info.Addrs {
		addrs[i] = a.String()
	}
	multiaddrsJSON, err := json.Marshal(addrs)
	if err != nil {
		return
	}

	store.P2P().SavePeerAddr(ctx, repository.P2PPeerAddr{
		NostrPub:   nostrPub,
		PeerID:     info.ID.String(),
		Multiaddrs: string(multiaddrsJSON),
		ExpiresAt:  time.Now().Add(PeerAddressTTL).Unix(),
	})
}
